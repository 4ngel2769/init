package ui

import (
	"strings"
	"testing"

	"init/internal/theme"
)

func TestWindowClampsToTotal(t *testing.T) {
	var l ListState
	start, end := l.Window(5, 15)
	if start != 0 || end != 5 {
		t.Fatalf("got %d..%d", start, end)
	}
	start, end = l.Window(0, 15)
	if start != 0 || end != 0 {
		t.Fatalf("empty list: got %d..%d", start, end)
	}
}

func TestScrollKeepsSelectorPadAboveBottom(t *testing.T) {
	const total, visible = 40, 15
	var l ListState
	for i := 0; i < 10; i++ {
		l.Move(1, total, visible)
	}
	if l.Cursor != 10 || l.Offset != 1 {
		t.Fatalf("after 10 moves: cursor=%d offset=%d", l.Cursor, l.Offset)
	}
	// The selector must stay ScrollPad rows above the bottom edge while the
	// list still has rows below it.
	if got := l.Cursor - l.Offset; got != visible-1-ScrollPad {
		t.Fatalf("selector row = %d, want %d", got, visible-1-ScrollPad)
	}
}

func TestScrollBottomAllowsLastRow(t *testing.T) {
	const total, visible = 40, 15
	var l ListState
	l.Jump(total-1, total, visible)
	start, end := l.Window(total, visible)
	if end != total {
		t.Fatalf("window should reach the end, got %d..%d", start, end)
	}
	if l.Cursor-l.Offset != visible-1 {
		t.Fatalf("selector should reach the last visible row, got row %d", l.Cursor-l.Offset)
	}

	// Scrolling back up starts once the selector is ScrollPad rows from the top.
	l.Move(-10, total, visible)
	if l.Cursor-l.Offset != ScrollPad {
		t.Fatalf("upward selector row = %d, want %d", l.Cursor-l.Offset, ScrollPad)
	}
}

func TestScrollClampsAtEdges(t *testing.T) {
	var l ListState
	l.Move(-5, 10, 15)
	if l.Cursor != 0 || l.Offset != 0 {
		t.Fatalf("top clamp: %+v", l)
	}
	l.Move(100, 10, 15)
	if l.Cursor != 9 || l.Offset != 0 {
		t.Fatalf("short list should not scroll: %+v", l)
	}
}

func TestRenderListKeepsStableViewport(t *testing.T) {
	p := theme.New(theme.Dark)
	items := make([]ListItem, 20)
	for i := range items {
		items[i] = ListItem{ID: string(rune('a' + i)), Name: "item"}
	}
	out := RenderList(p, ListOptions{Items: items, Visible: 15, Width: 40})
	if got := len(strings.Split(out, "\n")); got != 15 {
		t.Fatalf("got %d lines, want 15", got)
	}
}

func TestListCount(t *testing.T) {
	var l ListState
	if got := ListCount(l, 5, 15); got != "5 items" {
		t.Fatalf("short list: %q", got)
	}
	if got := ListCount(l, 40, 15); got != "1-15 of 40" {
		t.Fatalf("first page: %q", got)
	}
	l.Jump(39, 40, 15)
	if got := ListCount(l, 40, 15); got != "26-40 of 40" {
		t.Fatalf("last page: %q", got)
	}
}

func TestFadeAmount(t *testing.T) {
	// Fading only applies at the edges that actually have more content.
	if got := fadeAmount(0, 15, false, false, true); got != 0 {
		t.Fatalf("top row without items above should not fade: %v", got)
	}
	if got := fadeAmount(14, 15, false, true, true); got <= 0 {
		t.Fatalf("bottom row should fade, got %v", got)
	}
	if got := fadeAmount(14, 15, true, true, true); got != 0 {
		t.Fatalf("the selector never fades, got %v", got)
	}
	if fadeAmount(0, 15, false, true, false) <= fadeAmount(2, 15, false, true, false) {
		t.Fatal("top edge should fade more than the row nearer the middle")
	}
}

func TestSelectableHelpersSkipHeaders(t *testing.T) {
	items := []ListItem{
		{Header: true, Name: "web"},
		{ID: "a", Name: "alpha"},
		{ID: "b", Name: "beta"},
		{Header: true, Name: "dev"},
		{ID: "c", Name: "gamma"},
	}
	if got := FirstSelectable(items); got != 1 {
		t.Fatalf("first selectable = %d, want 1", got)
	}
	if got := LastSelectable(items); got != 4 {
		t.Fatalf("last selectable = %d, want 4", got)
	}
	if IsSelectable(items, 0) || IsSelectable(items, 3) {
		t.Fatal("header rows must not be selectable")
	}
}

func TestMoveSelectableSkipsHeaders(t *testing.T) {
	items := []ListItem{
		{Header: true},
		{ID: "a"},
		{ID: "b"},
		{Header: true},
		{ID: "c"},
	}
	var s ListState
	// Starting on a header steps forward to the next real row first.
	s.Cursor = 0
	MoveSelectable(&s, items, 1, len(items))
	if s.Cursor != 2 {
		t.Fatalf("from header: cursor = %d, want 2", s.Cursor)
	}
	// Moving down from 2 must jump over the header at 3.
	MoveSelectable(&s, items, 1, len(items))
	if s.Cursor != 4 {
		t.Fatalf("over header: cursor = %d, want 4", s.Cursor)
	}
	// And back up returns to 2, not the header at 3.
	MoveSelectable(&s, items, -1, len(items))
	if s.Cursor != 2 {
		t.Fatalf("back over header: cursor = %d, want 2", s.Cursor)
	}
}

func TestJumpSelectableRejectsHeaders(t *testing.T) {
	items := []ListItem{
		{Header: true},
		{ID: "a"},
		{ID: "b"},
	}
	var s ListState
	JumpSelectable(&s, items, 0, len(items))
	if s.Cursor != 0 {
		t.Fatalf("header jump changed cursor to %d", s.Cursor)
	}
	JumpSelectable(&s, items, 2, len(items))
	if s.Cursor != 2 {
		t.Fatalf("valid jump: cursor = %d, want 2", s.Cursor)
	}
}

func TestSelectableCountIgnoresHeaders(t *testing.T) {
	items := []ListItem{
		{Header: true},
		{ID: "a"},
		{ID: "b"},
		{Header: true},
		{ID: "c"},
	}
	if got := SelectableCount(ListState{}, items, len(items)); got != "3 items" {
		t.Fatalf("count = %q, want %q", got, "3 items")
	}
}

func TestRenderListDrawsGroupHeaders(t *testing.T) {
	p := theme.New(theme.Dark)
	items := []ListItem{
		{Header: true, Name: "Browsers & web"},
		{ID: "a", Name: "alpha"},
	}
	out := Strip(RenderList(p, ListOptions{Items: items, Visible: 2, Width: 40}))
	if !strings.Contains(out, "Browsers & web") {
		t.Fatalf("header missing from output: %q", out)
	}
	if !strings.Contains(out, "alpha") {
		t.Fatalf("item missing from output: %q", out)
	}
}

func TestNameColumnPadsShortNames(t *testing.T) {
	spans := nameSpans("git", "#ffffff", "#000000", AppNameWidth, 0)
	if got := Width(Render(spans)); got != AppNameWidth {
		t.Fatalf("padded name width = %d, want %d", got, AppNameWidth)
	}
	if got := Plain(spans); got != "git         " {
		t.Fatalf("padded name = %q", got)
	}
}

func TestNameColumnScrollsLongNames(t *testing.T) {
	const name = "thunderbird-browser"
	first := Plain(nameSpans(name, "#ffffff", "#000000", AppNameWidth, 0))
	later := Plain(nameSpans(name, "#ffffff", "#000000", AppNameWidth, 8))
	if got := Width(first); got != AppNameWidth {
		t.Fatalf("scrolled name width = %d, want %d", got, AppNameWidth)
	}
	if first == later {
		t.Fatalf("long name should scroll between frames: %q", first)
	}
}

func TestRenderListAlignsNameColumn(t *testing.T) {
	p := theme.New(theme.Dark)
	items := []ListItem{
		{ID: "a", Name: "git", Desc: "version control"},
		{ID: "b", Name: "thunderbird", Desc: "mail"},
	}
	out := Strip(RenderList(p, ListOptions{
		Items: items, Visible: 2, Width: 60, NameWidth: AppNameWidth,
	}))
	lines := strings.Split(out, "\n")
	first := strings.Index(lines[0], " - ")
	second := strings.Index(lines[1], " - ")
	if first < 0 || second < 0 {
		t.Fatalf("missing description dash: %q / %q", lines[0], lines[1])
	}
	if first != second {
		t.Fatalf("dashes not aligned: %d vs %d", first, second)
	}
}

func TestSelectedRowSpansFullWidth(t *testing.T) {
	p := theme.New(theme.Dark)
	items := []ListItem{{ID: "a", Name: "git", Desc: "vcs"}}
	focused := RenderList(p, ListOptions{
		Items: items, Visible: 1, Width: 40, NameWidth: AppNameWidth,
		State: ListState{Cursor: 0},
	})
	if got := Width(strings.Split(focused, "\n")[0]); got != 40 {
		t.Fatalf("selected row width = %d, want full width 40", got)
	}
	plain := RenderList(p, ListOptions{
		Items: items, Visible: 1, Width: 40, NameWidth: AppNameWidth,
		State: ListState{Cursor: -1},
	})
	if got := Width(strings.Split(plain, "\n")[0]); got >= 40 {
		t.Fatalf("unselected row should not be padded to the full width, got %d", got)
	}
}

func TestPickerBracketsConfigurable(t *testing.T) {
	p := theme.New(theme.Dark)
	with := Strip(RenderPicker(p, PickerOptions{
		Items:     []string{"server", "desktop"},
		Cursor:    1,
		Open:      "[",
		Close:     "]",
		Separator: " / ",
		Width:     60,
	}))
	if with != "[ server / desktop ]" {
		t.Fatalf("bracketed picker: %q", with)
	}
	without := Strip(RenderPicker(p, PickerOptions{
		Items:     []string{"server", "desktop"},
		Separator: " | ",
		Width:     60,
	}))
	if without != "server | desktop" {
		t.Fatalf("bare picker: %q", without)
	}
}
