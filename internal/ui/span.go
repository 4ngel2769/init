// Package ui contains the drawing primitives init is built from: styled spans,
// bracket markup, boxes, lists, pickers, task lists and the shared widgets.
package ui

import (
	"strings"

	"init/internal/theme"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// Span is a run of text with one visual style.
type Span struct {
	Text       string
	Color      string
	Background string
	Bold       bool
	Underline  bool
}

// Render turns spans into an ANSI string.
func Render(spans []Span) string {
	var b strings.Builder
	for _, s := range spans {
		if s.Text == "" {
			continue
		}
		style := lipgloss.NewStyle().Foreground(lipgloss.Color(s.Color))
		if s.Background != "" {
			style = style.Background(lipgloss.Color(s.Background))
		}
		if s.Bold {
			style = style.Bold(true)
		}
		if s.Underline {
			style = style.Underline(true)
		}
		b.WriteString(style.Render(s.Text))
	}
	return b.String()
}

// Plain returns the un-styled text of a span run.
func Plain(spans []Span) string {
	var b strings.Builder
	for _, s := range spans {
		b.WriteString(s.Text)
	}
	return b.String()
}

// Fade blends every span toward bg. Used by the top and bottom of scrollable
// lists so content that continues past the viewport reads as "more below".
func Fade(spans []Span, bg string, t float64) []Span {
	if t <= 0 {
		return spans
	}
	out := make([]Span, len(spans))
	for i, s := range spans {
		s.Color = theme.Blend(s.Color, bg, t)
		out[i] = s
	}
	return out
}

// Width returns the printable width of a styled string.
func Width(s string) int { return lipgloss.Width(s) }

// Truncate cuts a styled string to width, appending an ellipsis when needed.
func Truncate(s string, width int) string {
	if width <= 0 {
		return ""
	}
	if ansi.StringWidth(s) <= width {
		return s
	}
	return ansi.Truncate(s, width, "…")
}

// Strip removes ANSI sequences; used by tests and plain output.
func Strip(s string) string { return ansi.Strip(s) }

// Pad right-pads a styled string to width (no truncation).
func Pad(s string, width int) string {
	gap := width - Width(s)
	if gap <= 0 {
		return s
	}
	return s + strings.Repeat(" ", gap)
}

// Center centers a styled string in width.
func Center(s string, width int) string {
	gap := width - Width(s)
	if gap <= 0 {
		return s
	}
	left := gap / 2
	return strings.Repeat(" ", left) + s + strings.Repeat(" ", gap-left)
}
