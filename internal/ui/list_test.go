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
