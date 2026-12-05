package ui

import (
	"fmt"
	"strconv"
	"strings"

	"init/internal/theme"

	"github.com/lrstanley/bubblezone"
)

const (
	// MaxVisible is the hard ceiling from the design brief.
	MaxVisible = 15
	// FadeRows is how many rows at each edge fade when the list continues.
	FadeRows = 3
	// ScrollPad keeps the selector this far from the scrolling edge.
	ScrollPad = 5
)

// ListState is the scroll position of a list.
type ListState struct {
	Cursor int
	Offset int
}

// Move advances the cursor by delta and re-applies the scroll rules.
func (l *ListState) Move(delta, total, visible int) {
	if total == 0 {
		l.Cursor, l.Offset = 0, 0
		return
	}
	l.Cursor += delta
	if l.Cursor < 0 {
		l.Cursor = 0
	}
	if l.Cursor > total-1 {
		l.Cursor = total - 1
	}
	l.Clamp(total, visible)
}

// Jump moves the cursor to an absolute index.
func (l *ListState) Jump(index, total, visible int) {
	l.Cursor = index
	l.Clamp(total, visible)
}

// Clamp applies the brief's scroll model:
//
//   - the viewport never grows past 15 rows;
//   - scrolling starts five rows above the bottom edge and keeps the selector
//     pinned there until the list itself bottoms out;
//   - the same padding applies when moving back up;
//   - at the end of the list the selector is allowed to reach the last row.
func (l *ListState) Clamp(total, visible int) {
	if total <= 0 {
		l.Cursor, l.Offset = 0, 0
		return
	}
	if visible > total {
		visible = total
	}
	if visible < 1 {
		visible = 1
	}
	if l.Cursor < 0 {
		l.Cursor = 0
	}
	if l.Cursor >= total {
		l.Cursor = total - 1
	}
	maxOffset := total - visible
	if maxOffset < 0 {
		maxOffset = 0
	}
	pad := ScrollPad
	if pad > visible/2 {
		pad = visible / 2
	}
	if l.Cursor-l.Offset > visible-1-pad {
		l.Offset = l.Cursor - (visible - 1 - pad)
	}
	if l.Cursor-l.Offset < pad {
		l.Offset = l.Cursor - pad
	}
	if l.Offset > maxOffset {
		l.Offset = maxOffset
	}
	if l.Offset < 0 {
		l.Offset = 0
	}
	// Safety net for jumps and resizes.
	if l.Cursor < l.Offset {
		l.Offset = l.Cursor
	}
	if l.Cursor >= l.Offset+visible {
		l.Offset = l.Cursor - visible + 1
	}
}

// Window returns the first and last visible item indexes, end exclusive.
func (l ListState) Window(total, visible int) (int, int) {
	if visible > total {
		visible = total
	}
	start := l.Offset
	if start < 0 {
		start = 0
	}
	end := start + visible
	if end > total {
		end = total
	}
	return start, end
}

// ListItem is one selectable row.
type ListItem struct {
	ID        string
	Name      string
	Meta      string // e.g. github.com/user/repo, drawn in brackets
	Desc      string
	Suffix    string // muted note, e.g. "unavailable"
	NameColor string
	Disabled  bool
}

// ListOptions configures a rendered list.
type ListOptions struct {
	Prefix   string // zone id prefix, must be unique per screen
	Items    []ListItem
	State    ListState
	Selected map[string]bool // nil for single-choice lists
	Visible  int
	Width    int
	Fade     bool
	Focused  bool
	Single   bool
	ShowMeta bool
	Zones    bool
}

// RenderList draws the visible window of a list.
func RenderList(p theme.Palette, o ListOptions) string {
	if o.Visible < 1 {
		o.Visible = 1
	}
	if o.Visible > MaxVisible {
		o.Visible = MaxVisible
	}
	total := len(o.Items)
	start, end := o.State.Window(total, o.Visible)
	moreAbove := start > 0
	moreBelow := end < total
	lines := make([]string, 0, o.Visible)

	for idx := start; idx < end; idx++ {
		item := o.Items[idx]
		row := idx - start
		cursor := idx == o.State.Cursor
		selected := o.Selected != nil && o.Selected[item.ID]

		var spans []Span
		switch {
		case o.Single:
			marker := " "
			if cursor {
				marker = "›"
			}
			spans = append(spans, Span{Text: marker, Color: p.Selectable, Bold: cursor})
			spans = append(spans, Span{Text: " "})
		default:
			icon, iconColor := "○", p.Muted
			if selected {
				icon, iconColor = "●", p.Success
			}
			spans = append(spans, Span{Text: icon, Color: iconColor})
			spans = append(spans, Span{Text: " "})
		}

		nameColor := item.NameColor
		if nameColor == "" {
			nameColor = p.Text
		}
		descColor := p.Text
		if cursor {
			nameColor, descColor = p.Selectable, p.Selectable
		} else if selected {
			nameColor, descColor = p.Selected, p.Selected
		}
		if item.Disabled {
			nameColor, descColor = p.Subtle, p.Subtle
		}
		boldName := cursor
		spans = append(spans, Span{Text: item.Name, Color: nameColor, Bold: boldName})
		if o.ShowMeta && item.Meta != "" {
			spans = append(spans, Span{Text: " - ", Color: p.Border})
			spans = append(spans, Span{Text: "[" + item.Meta + "]", Color: p.Muted})
		}
		if item.Desc != "" {
			spans = append(spans, Span{Text: " - ", Color: p.Border})
			spans = append(spans, Span{Text: item.Desc, Color: descColor})
		}
		if item.Suffix != "" {
			spans = append(spans, Span{Text: " (" + item.Suffix + ")", Color: p.Subtle})
		}

		if o.Fade {
			t := fadeAmount(row, o.Visible, cursor, moreAbove, moreBelow)
			if t > 0 {
				spans = Fade(spans, p.Bg, t)
			}
		}

		line := Truncate(Render(spans), o.Width)
		if o.Zones && o.Prefix != "" {
			line = zone.Mark(o.Prefix+":row:"+strconv.Itoa(idx), line)
		}
		lines = append(lines, line)
	}

	// Keep the viewport a stable height so the card does not jump while scrolling.
	for len(lines) < o.Visible {
		lines = append(lines, "")
	}
	return strings.Join(lines, "\n")
}

func fadeAmount(row, visible int, cursor, moreAbove, moreBelow bool) float64 {
	if cursor {
		return 0
	}
	if moreBelow && row >= visible-FadeRows {
		d := row - (visible - FadeRows) // 0..FadeRows-1
		return []float64{0.15, 0.35, 0.6}[min(d, FadeRows-1)]
	}
	if moreAbove && row < FadeRows {
		d := FadeRows - 1 - row
		return []float64{0.15, 0.35, 0.6}[min(d, FadeRows-1)]
	}
	return 0
}

// ListCount is the "showing 1-15 of 32" label used next to list titles.
func ListCount(state ListState, total, visible int) string {
	if total == 0 {
		return ""
	}
	if visible > total {
		visible = total
	}
	start, end := state.Window(total, visible)
	if total == end-start {
		return fmt.Sprintf("%d items", total)
	}
	return fmt.Sprintf("%d-%d of %d", start+1, end, total)
}
