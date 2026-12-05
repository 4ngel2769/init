package theme

import "testing"

func TestBlendEndpointsAndMidpoint(t *testing.T) {
	if got := Blend("#000000", "#ffffff", 0); got != "#000000" {
		t.Fatalf("t=0: got %s", got)
	}
	if got := Blend("#000000", "#ffffff", 1); got != "#ffffff" {
		t.Fatalf("t=1: got %s", got)
	}
	if got := Blend("#000000", "#ffffff", 0.5); got != "#808080" {
		t.Fatalf("midpoint: got %s", got)
	}
	// Unknown colors are returned unchanged rather than silently turning black.
	if got := Blend("not-a-color", "#ffffff", 0.5); got != "not-a-color" {
		t.Fatalf("invalid input: got %s", got)
	}
}

func TestLuminanceAndContrast(t *testing.T) {
	if Luminance("#000000") != 0 {
		t.Fatal("black should have zero luminance")
	}
	if got := Luminance("#ffffff"); got < 0.999 || got > 1 {
		t.Fatalf("white should have full luminance, got %v", got)
	}
	if got := ContrastText("#ffffff"); got != "#0c0e12" {
		t.Fatalf("light background should get dark text, got %s", got)
	}
	if got := ContrastText("#0c0e12"); got != "#e0deda" {
		t.Fatalf("dark background should get light text, got %s", got)
	}
}

func TestBrightMovesAwayFromBackground(t *testing.T) {
	dark, light := New(Dark), New(Light)
	if Luminance(dark.Bright(dark.Primary)) <= Luminance(dark.Primary) {
		t.Fatal("dark mode bold variant should be brighter")
	}
	if Luminance(light.Bright(light.Primary)) >= Luminance(light.Primary) {
		t.Fatal("light mode bold variant should be darker")
	}
}

func TestColorAliasesAndHex(t *testing.T) {
	p := New(Dark)
	want := "#54d6fc"
	for _, name := range []string{"lightblue", "light-blue", "light blue", "light_blue"} {
		if got := p.Color(name); got != want {
			t.Fatalf("%q: got %s, want %s", name, got, want)
		}
	}
	if got := p.Color("#123456"); got != "#123456" {
		t.Fatalf("hex passthrough: got %s", got)
	}
	if got := p.Color("not-a-color"); got != p.Text {
		t.Fatalf("unknown name should fall back to text, got %s", got)
	}
	if !ValidColor("lime") || !ValidColor("#abcdef") || ValidColor("nope") {
		t.Fatal("ValidColor disagrees with the palette")
	}
}

func TestLightPaletteKeepsContrast(t *testing.T) {
	p := New(Light)
	for _, name := range []string{"lime", "yellow", "lightblue", "white"} {
		if Luminance(p.Color(name)) > 0.42 {
			t.Fatalf("%s is too bright for a light terminal: %s", name, p.Color(name))
		}
	}
}
