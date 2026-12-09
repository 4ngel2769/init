package ui

import (
	"fmt"
	"strconv"
	"strings"

	"init/internal/theme"

	"github.com/charmbracelet/x/ansi"
	"github.com/lrstanley/bubblezone"
)

const (
	// MaxVisible is the hard ceiling from the design brief.
	MaxVisible = 15
	// FadeRows is how many rows at each edge fade when the list continues.
	FadeRows = 3
	// ScrollPad keeps the selector this far from the scrolling edge.
	ScrollPad = 5
	// AppNameWidth is the fixed app-name column used by the software lists so
	// every description dash lines up.
	AppNameWidth = 12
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

// ListItem is one row. A Header row is a non-selectable group title; the
// cursor skips it during navigation.
type ListItem struct {
	ID          string
	Name        string
	Meta        string // e.g. github.com/user/repo, drawn in brackets
	Desc        string
	Suffix      string // muted note, e.g. "unavailable"
	NameColor   string
	Header      bool
	HeaderColor string
	Disabled    bool
}

// ListOptions configures a rendered list.
type ListOptions struct {
	Prefix    string // zone id prefix, must be unique per screen
	Items     []ListItem
	State     ListState
	Selected  map[string]bool // nil for single-choice lists
	Visible   int
	Width     int
	NameWidth int // fixed app-name column; 0 leaves names untouched
	Frame     int // animation clock for scrolling names
	Fade      bool
	Focused   bool
	Single    bool
	ShowMeta  bool
	Zones     bool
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

		if item.Header {
			lines = append(lines, renderHeader(p, item, o.Width))
			continue
		}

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
		if selected {
			nameColor, descColor = p.Selected, p.Selected
		}
		if item.Disabled {
			nameColor, descColor = p.Subtle, p.Subtle
		}
		if cursor {
			nameColor, descColor = p.Bg, p.Bg
		}
		spans = append(spans, nameSpans(item.Name, nameColor, p.Bg, o.NameWidth, o.Frame)...)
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

		var line string
		if cursor {
			// Invert the row: the highlight colour becomes the background and
			// the canvas becomes the text, so the selection is unmistakable.
			for i := range spans {
				spans[i].Color = p.Bg
				spans[i].Background = p.Selectable
				spans[i].Bold = false
			}
			line = Render(spans)
			if w := Width(line); w < o.Width {
				line += Render([]Span{{
					Text:       strings.Repeat(" ", o.Width-w),
					Color:      p.Bg,
					Background: p.Selectable,
				}})
			} else if w > o.Width {
				line = ansi.Truncate(line, o.Width, "")
			}
		} else {
			if o.Fade {
				t := fadeAmount(row, o.Visible, false, moreAbove, moreBelow)
				if t > 0 {
					spans = Fade(spans, p.Bg, t)
				}
			}
			line = Truncate(Render(spans), o.Width)
		}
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

// nameSpans draws an app name in a fixed-width column. Names that fit are
// padded with spaces; longer names scroll horizontally inside the column, and
// the left and right edges fade toward the canvas so the cut reads as motion
// rather than a hard truncation.
func nameSpans(name, color, bg string, width, frame int) []Span {
	if width <= 0 {
		return []Span{{Text: name, Color: color}}
	}
	if n := Width(name); n <= width {
		return []Span{{Text: name + strings.Repeat(" ", width-n), Color: color}}
	}
	const gap = 3
	runes := []rune(name)
	cycle := make([]rune, 0, len(runes)+gap)
	cycle = append(cycle, runes...)
	cycle = append(cycle, []rune(strings.Repeat(" ", gap))...)
	if len(cycle) == 0 {
		return []Span{{Text: strings.Repeat(" ", width), Color: color}}
	}
	offset := (frame / 2) % len(cycle)
	fade := []float64{0.68, 0.42, 0.18}
	out := make([]Span, 0, width)
	for i := 0; i < width; i++ {
		ch := cycle[(offset+i)%len(cycle)]
		c := color
		if i < len(fade) {
			c = theme.Blend(color, bg, fade[i])
		}
		if d := width - 1 - i; d >= 0 && d < len(fade) {
			c = theme.Blend(color, bg, fade[d])
		}
		out = append(out, Span{Text: string(ch), Color: c})
	}
	return out
}

// renderHeader draws a category title with a quiet rule filling the row.
func renderHeader(p theme.Palette, item ListItem, width int) string {
	color := item.HeaderColor
	if color == "" {
		color = p.Muted
	}
	label := p.Style(color).Bold(true).Render(item.Name)
	if width <= 0 {
		return label
	}
	gap := width - Width(label) - 2
	if gap > 0 {
		label = " " + label + " " + p.Style(p.Subtle).Render(strings.Repeat("─", gap))
	} else {
		label = " " + label
	}
	return Truncate(label, width)
}

// IsSelectable reports whether row i can take the cursor. Group headers and
// out-of-range indexes cannot.
func IsSelectable(items []ListItem, i int) bool {
	return i >= 0 && i < len(items) && !items[i].Header
}

// NextSelectable walks from index in direction delta (1 or -1) and returns the
// first non-header row, or -1 when none remains.
func NextSelectable(items []ListItem, from, delta int) int {
	if delta == 0 {
		delta = 1
	}
	for i := from; i >= 0 && i < len(items); i += delta {
		if !items[i].Header {
			return i
		}
	}
	return -1
}

// FirstSelectable returns the first non-header row, or -1.
func FirstSelectable(items []ListItem) int {
	return NextSelectable(items, 0, 1)
}

// LastSelectable returns the last non-header row, or -1.
func LastSelectable(items []ListItem) int {
	return NextSelectable(items, len(items)-1, -1)
}

// MoveSelectable moves the cursor by delta selectable rows, skipping group
// headers. It is the header-aware counterpart to ListState.Move.
func MoveSelectable(state *ListState, items []ListItem, delta, visible int) {
	total := len(items)
	if total == 0 {
		state.Cursor, state.Offset = 0, 0
		return
	}
	cursor := state.Cursor
	if !IsSelectable(items, cursor) {
		cursor = NextSelectable(items, cursor, 1)
		if cursor < 0 {
			cursor = LastSelectable(items)
		}
	}
	if cursor < 0 {
		return
	}
	step := 1
	if delta < 0 {
		step = -1
		delta = -delta
	}
	for n := 0; n < delta; n++ {
		next := NextSelectable(items, cursor+step, step)
		if next < 0 {
			break
		}
		cursor = next
	}
	state.Cursor = cursor
	state.Clamp(total, visible)
}

// JumpSelectable moves the cursor to an absolute row when that row is
// selectable.
func JumpSelectable(state *ListState, items []ListItem, index, visible int) {
	if !IsSelectable(items, index) {
		return
	}
	state.Cursor = index
	state.Clamp(len(items), visible)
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

// SelectableCount is ListCount for grouped lists: headers do not count as
// items and the shown range refers to selectable rows only.
func SelectableCount(state ListState, items []ListItem, visible int) string {
	total := 0
	for _, it := range items {
		if !it.Header {
			total++
		}
	}
	if total == 0 {
		return ""
	}
	if visible > len(items) {
		visible = len(items)
	}
	start, end := state.Window(len(items), visible)
	first, last := -1, -1
	for i := start; i < end; i++ {
		if items[i].Header {
			continue
		}
		if first < 0 {
			first = i
		}
		last = i
	}
	if first < 0 {
		return fmt.Sprintf("%d items", total)
	}
	firstN := selectableOrdinal(items, first)
	lastN := selectableOrdinal(items, last)
	if firstN == 1 && lastN == total {
		return fmt.Sprintf("%d items", total)
	}
	return fmt.Sprintf("%d-%d of %d", firstN, lastN, total)
}

func selectableOrdinal(items []ListItem, index int) int {
	n := 0
	for i := 0; i <= index && i < len(items); i++ {
		if !items[i].Header {
			n++
		}
	}
	return n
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
