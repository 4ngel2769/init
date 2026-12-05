package ui

import (
	"fmt"
	"strings"

	"init/internal/theme"

	"github.com/charmbracelet/lipgloss"
	"github.com/lrstanley/bubblezone"
)

// SpinnerFrames come from simeg/bash-cli-spinners (the braille set).
var SpinnerFrames = []string{"⣾", "⣽", "⣻", "⢿", "⡿", "⣟", "⣯", "⣷"}

// Spinner returns one frame of the action spinner.
func Spinner(frame int) string {
	if len(SpinnerFrames) == 0 {
		return ""
	}
	return SpinnerFrames[((frame%len(SpinnerFrames))+len(SpinnerFrames))%len(SpinnerFrames)]
}

// TaskStatus is the state of one line in a task list.
type TaskStatus int

const (
	TaskPending TaskStatus = iota
	TaskRunning
	TaskDone
	TaskFailed
	TaskSkipped
)

// Task is one line of the progress display.
type Task struct {
	Title    string
	Detail   string
	Status   TaskStatus
	Progress float64 // 0..1 for a running step with known byte progress; -1 unknown
}

// RenderTasks draws the task list used by the install screen.
func RenderTasks(p theme.Palette, tasks []Task, frame, width int) string {
	lines := make([]string, 0, len(tasks))
	for _, t := range tasks {
		var spans []Span
		switch t.Status {
		case TaskDone:
			spans = append(spans, Span{Text: "✔", Color: p.Success, Bold: true})
		case TaskRunning:
			spans = append(spans, Span{Text: Spinner(frame), Color: p.Selectable, Bold: true})
		case TaskFailed:
			spans = append(spans, Span{Text: "✖", Color: p.Error, Bold: true})
		case TaskSkipped:
			spans = append(spans, Span{Text: "–", Color: p.Subtle})
		default:
			spans = append(spans, Span{Text: "○", Color: p.Muted})
		}
		spans = append(spans, Span{Text: " "})

		titleColor := p.Text
		if t.Status == TaskPending || t.Status == TaskSkipped {
			titleColor = p.Muted
		}
		if t.Status == TaskFailed {
			titleColor = p.Error
		}
		spans = append(spans, Span{Text: t.Title, Color: titleColor})
		if t.Detail != "" {
			spans = append(spans, MarkupOn(p, " "+t.Detail, p.Muted)...)
		}
		line := Render(spans)
		if t.Status == TaskRunning && t.Progress >= 0 {
			right := fmt.Sprintf("%3.0f%%", t.Progress*100)
			line = Pad(line, width-Width(right)-1) + p.Style(p.Selectable).Render(right)
		}
		lines = append(lines, Truncate(line, width))
	}
	return strings.Join(lines, "\n")
}

// ProgressBar is the linear loader from ascii.rest, in block form.
func ProgressBar(p theme.Palette, width int, fraction float64) string {
	if fraction < 0 {
		fraction = 0
	}
	if fraction > 1 {
		fraction = 1
	}
	if width < 10 {
		width = 10
	}
	inner := width - 2
	filled := int(fraction * float64(inner))
	if filled > inner {
		filled = inner
	}
	bar := p.Style(p.Selectable).Render(strings.Repeat("█", filled)) +
		p.Style(p.Subtle).Render(strings.Repeat("░", inner-filled))
	return p.Style(p.Border).Render("[") + bar + p.Style(p.Border).Render("]")
}

// Button is a mouse-friendly prompt action such as [c]ontinue or [b]ack.
type Button struct {
	Key     string // text inside the brackets, e.g. "c"
	Label   string // rest of the word, e.g. "ontinue"
	Color   string
	Focused bool
	ZoneID  string
	Zone    bool
}

// RenderButton draws a button. Bracketed keys are always bold and brighter.
func RenderButton(p theme.Palette, b Button) string {
	color := b.Color
	if color == "" {
		color = p.Secondary
	}
	spans := []Span{
		{Text: "[" + b.Key + "]", Color: p.Bright(color), Bold: true},
		{Text: b.Label, Color: color},
	}
	if b.Focused {
		// A background works for mouse users without adding chrome to the row.
		out := renderOn(spans, p, p.Surface)
		if b.Zone && b.ZoneID != "" {
			return zone.Mark(b.ZoneID, out)
		}
		return out
	}
	out := Render(spans)
	if b.Zone && b.ZoneID != "" {
		return zone.Mark(b.ZoneID, out)
	}
	return out
}

// renderOn paints a span run on a background, used for the focused action.
func renderOn(spans []Span, p theme.Palette, bg string) string {
	var b strings.Builder
	for _, s := range spans {
		style := p.Style(s.Color).Background(lipgloss.Color(bg))
		if s.Bold {
			style = style.Bold(true)
		}
		b.WriteString(style.Render(s.Text))
	}
	return b.String()
}

// RenderChoice draws the mandatory yes/no prompt. The bracketed letters keep
// their success/error colours; when the user has engaged the arrow keys the
// highlighted option also gets a surface behind it.
func RenderChoice(p theme.Palette, active int, highlighted bool) string {
	yes := RenderChoiceOption(p, "y", "es", p.Yes, active == 0, highlighted)
	no := RenderChoiceOption(p, "n", "o", p.No, active == 1, highlighted)
	return yes + p.Style(p.Border).Render(" / ") + no
}

// RenderChoiceOption draws one side of the yes/no prompt so callers can wrap
// each option in its own mouse zone.
func RenderChoiceOption(p theme.Palette, letter, rest, color string, chosen, highlighted bool) string {
	spans := []Span{
		{Text: "[" + letter + "]", Color: p.Bright(color), Bold: true},
		{Text: rest, Color: color},
	}
	if chosen && highlighted {
		return renderOn(spans, p, p.Surface)
	}
	return Render(spans)
}

// Hint is one key/label pair in the footer.
type Hint struct {
	Key   string
	Label string
}

// RenderHints draws the footer, e.g. "[↑↓] move  [space] select".
func RenderHints(p theme.Palette, hints []Hint, sep string, width int) string {
	if sep == "" {
		sep = "  "
	}
	parts := make([]string, 0, len(hints))
	for _, h := range hints {
		parts = append(parts, MarkupText(p, "{key:"+h.Key+"} {muted:"+h.Label+"}"))
	}
	line := strings.Join(parts, p.Style(p.Subtle).Render(sep))
	return Truncate(line, width)
}

// PickerOptions configures the horizontal single-choice picker.
type PickerOptions struct {
	Prefix    string
	Items     []string
	Cursor    int
	Open      string // "" for no brackets
	Close     string
	Separator string
	Width     int
	Focused   bool
	Zones     bool
}

// RenderPicker draws the horizontal choice picker used for the platform step.
func RenderPicker(p theme.Palette, o PickerOptions) string {
	sep := " / "
	if o.Separator != "" {
		sep = " " + strings.TrimSpace(o.Separator) + " "
	}
	var b strings.Builder
	brackets := p.Style(p.Border)
	if o.Open != "" {
		b.WriteString(brackets.Render(o.Open))
		b.WriteString(" ")
	}
	for i, item := range o.Items {
		if i > 0 {
			b.WriteString(brackets.Render(sep))
		}
		style := p.Style(p.Muted)
		if i == o.Cursor {
			style = p.BoldStyle(p.Selectable)
		}
		rendered := style.Render(item)
		if o.Zones && o.Prefix != "" {
			rendered = zone.Mark(o.Prefix+":item:"+fmt.Sprint(i), rendered)
		}
		b.WriteString(rendered)
	}
	if o.Close != "" {
		b.WriteString(" ")
		b.WriteString(brackets.Render(o.Close))
	}
	return Truncate(b.String(), o.Width)
}

// Cursor is the blinking block used in CLI prompts.
func Cursor(p theme.Palette, on bool) string {
	if !on {
		return " "
	}
	return p.Style(p.Selectable).Render("▌")
}

// Caret is a static prompt caret.
func Caret(p theme.Palette) string {
	return p.Style(p.Key).Render("›")
}
