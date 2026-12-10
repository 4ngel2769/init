package ui

import (
	"testing"

	"init/internal/theme"
)

func TestMarkupPlainText(t *testing.T) {
	cases := map[string]string{
		"{y}es":             "[y]es",
		"{n}o":              "[n]o",
		"{key:Enter}":       "[Enter]",
		"{primary:install}": "[i]nstall",
		"{secondary:back}":  "[b]ack",
		"{ok:done}":         "done",
		"{muted:note}":      "note",
	}
	for in, want := range cases {
		if got := MarkupPlain(in); got != want {
			t.Fatalf("%q: got %q, want %q", in, got, want)
		}
	}
	// Unknown tokens survive untouched instead of disappearing.
	if got := MarkupPlain("a {nope} b"); got != "a {nope} b" {
		t.Fatalf("unknown token: %q", got)
	}
	// Doubled braces are the escape for a literal brace.
	if got := MarkupPlain("{{x}}"); got != "{x}" {
		t.Fatalf("escaped braces: %q", got)
	}
}

func TestMarkupBracketsAreBoldAndBrighter(t *testing.T) {
	p := theme.New(theme.Dark)
	spans := Markup(p, "{key:Enter} and {ok:done}")
	if len(spans) < 2 {
		t.Fatalf("unexpected spans: %+v", spans)
	}
	key := spans[0]
	if key.Text != "[Enter]" {
		t.Fatalf("key text: %q", key.Text)
	}
	if !key.Bold || key.Color != p.Bright(p.Key) {
		t.Fatalf("key span style: %+v, want bold %s", key, p.Bright(p.Key))
	}
	ok := spans[len(spans)-1]
	if ok.Text != "done" || ok.Color != p.Success {
		t.Fatalf("ok span: %+v", ok)
	}
}

func TestRenderChoiceEngagedHighlight(t *testing.T) {
	p := theme.New(theme.Dark)
	quiet := Strip(RenderChoice(p, 0, false))
	if quiet != "[y]es / [n]o" {
		t.Fatalf("quiet choice: %q", quiet)
	}
	// Engagement does not change the text, only the painting.
	if got := Strip(RenderChoice(p, 1, true)); got != "[y]es / [n]o" {
		t.Fatalf("active choice text: %q", got)
	}
}

func TestSpinnerWraps(t *testing.T) {
	if Spinner(0) != Spinner(len(SpinnerFrames)) {
		t.Fatal("spinner should wrap")
	}
	if Spinner(-1) != Spinner(len(SpinnerFrames)-1) {
		t.Fatal("negative frames should wrap backwards")
	}
}

func TestProgressBarBounds(t *testing.T) {
	p := theme.New(theme.Dark)
	if got := Strip(ProgressBar(p, 20, -1)); got != "["+repeat("░", 18)+"]" {
		t.Fatalf("empty bar: %q", got)
	}
	if got := Strip(ProgressBar(p, 20, 2)); got != "["+repeat("█", 18)+"]" {
		t.Fatalf("full bar: %q", got)
	}
}

func repeat(s string, n int) string {
	out := ""
	for i := 0; i < n; i++ {
		out += s
	}
	return out
}
