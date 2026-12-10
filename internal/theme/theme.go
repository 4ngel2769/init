// Package theme holds init's color system.
//
// Every color in the interface comes from this palette. The raw hex values are
// the ones defined in init.md; light terminals get contrast-adjusted variants
// because several of the dark palette's neutrals would disappear on white.
package theme

import (
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
)

// Mode is the terminal background the interface is being drawn for.
type Mode int

const (
	Dark Mode = iota
	Light
)

func (m Mode) String() string {
	if m == Light {
		return "light"
	}
	return "dark"
}

// Raw hex values from init.md. These are never mutated.
var raw = map[string]string{
	"blurple":      "#5151ff",
	"purple":       "#af51ff",
	"pink":         "#ff51f1",
	"peach":        "#ff5193",
	"orange":       "#ff6e51",
	"red":          "#fc5e54",
	"yellow":       "#ffe251",
	"lime":         "#76ef61",
	"lightblue":    "#54d6fc",
	"light-blue":   "#54d6fc",
	"light blue":   "#54d6fc",
	"blue":         "#237bff",
	"warning":      "#fc5e54",
	"error":        "#fc5e54",
	"success":      "#97ff51",
	"info":         "#68e8aa",
	"notice":       "#68e8aa",
	"darker-grey":  "#12151b",
	"dark-grey":    "#20252e",
	"grey":         "#3c414c",
	"light-grey":   "#667083",
	"lighter-grey": "#828894",
	"system-grey":  "#a6aeb8",
	"black":        "#0c0e12",
	"white":        "#e0deda",
	"text":         "#e0deda",
}

// ColorNames exposes the palette names accepted in catalog files.
func ColorNames() []string {
	out := make([]string, 0, len(raw))
	for k := range raw {
		out = append(out, k)
	}
	return out
}

// ValidColor reports whether name is a known palette name or a #rrggbb value.
func ValidColor(name string) bool {
	if _, ok := raw[name]; ok {
		return true
	}
	_, _, _, ok := parseHex(name)
	return ok
}

// Palette is a resolved, mode-aware color set.
type Palette struct {
	Mode Mode

	Bg      string // canvas; used for fading
	Text    string // primary text
	Muted   string // secondary text
	Subtle  string // tertiary text / disabled
	Border  string // frames, separators, system glyphs
	Surface string // focused button background

	Key        string
	Selectable string
	Selected   string
	Yes        string
	No         string
	Primary    string
	Secondary  string
	Success    string
	Error      string
	Warning    string
	Info       string

	accents map[string]string
}

// New resolves the palette for a mode.
func New(mode Mode) Palette {
	p := Palette{
		Mode:    mode,
		Bg:      raw["black"],
		Text:    raw["white"],
		Muted:   raw["light-grey"],
		Subtle:  raw["grey"],
		Border:  raw["system-grey"],
		Surface: raw["dark-grey"],

		Key:        raw["blurple"],
		Selectable: raw["lightblue"],
		Selected:   raw["blue"],
		Yes:        raw["success"],
		No:         raw["error"],
		Primary:    raw["lime"],
		Secondary:  raw["light-grey"],
		Success:    raw["success"],
		Error:      raw["error"],
		Warning:    raw["warning"],
		Info:       raw["info"],
		accents:    make(map[string]string, len(raw)),
	}
	for k, v := range raw {
		p.accents[k] = v
	}

	if mode == Light {
		p.Bg = "#f7f7f5"
		p.Text = "#1b1f27"
		p.Muted = "#565d69"
		p.Subtle = "#8b929d"
		p.Border = "#6b7380"
		p.Surface = "#e2e5e9"
		p.Key = "#3f3fd8"
		p.Selectable = "#0b7d9c"
		p.Selected = "#1459c9"
		p.Yes = "#2f7d16"
		p.No = "#c2362b"
		p.Primary = "#3d7f1f"
		p.Secondary = "#5c636e"
		p.Success = "#2f7d16"
		p.Error = "#c2362b"
		p.Warning = "#b3402f"
		p.Info = "#237a55"
		for k, v := range p.accents {
			p.accents[k] = contrastForLight(v)
		}
		p.accents["blurple"] = p.Key
		p.accents["lightblue"] = p.Selectable
		p.accents["light-blue"] = p.Selectable
		p.accents["blue"] = p.Selected
		p.accents["lime"] = p.Primary
		p.accents["success"] = p.Success
		p.accents["error"] = p.Error
		p.accents["warning"] = p.Warning
		p.accents["info"] = p.Info
		p.accents["notice"] = p.Info
		p.accents["white"] = p.Text
		p.accents["text"] = p.Text
		p.accents["black"] = p.Bg
	}
	return p
}

// Color resolves a catalog color name. Unknown names fall back to primary text.
func (p Palette) Color(name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	if c, ok := p.accents[name]; ok {
		return c
	}
	// Accept the spec's spacing and hyphen variants: "light blue", "light-blue",
	// "lightblue" and "light_blue" all mean the same colour.
	compact := strings.NewReplacer(" ", "", "-", "", "_", "").Replace(name)
	if c, ok := p.accents[compact]; ok {
		return c
	}
	if _, _, _, ok := parseHex(name); ok {
		if p.Mode == Light {
			return contrastForLight(name)
		}
		return name
	}
	return p.Text
}

// Bright returns the bold variant of a color: a little brighter on dark
// terminals, a little darker on light ones so bold text keeps its contrast.
func (p Palette) Bright(hex string) string {
	if p.Mode == Light {
		return Blend(hex, "#000000", 0.25)
	}
	return Blend(hex, "#ffffff", 0.28)
}

// Dim blends a color toward the canvas. t=0 leaves the color alone, t=1 makes
// it disappear into the background.
func (p Palette) Dim(hex string, t float64) string {
	return Blend(hex, p.Bg, t)
}

// Style is a convenience for a plain foreground color.
func (p Palette) Style(hex string) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(hex))
}

// Bold style with the mode-aware brighter variant.
func (p Palette) BoldStyle(hex string) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(p.Bright(hex))).Bold(true)
}

// ContrastText picks black or white for text drawn on top of bg.
func ContrastText(bg string) string {
	r, g, b, ok := parseHex(bg)
	if !ok {
		return raw["white"]
	}
	lum := (0.2126*float64(r) + 0.7152*float64(g) + 0.0722*float64(b)) / 255
	if lum > 0.55 {
		return "#0c0e12"
	}
	return "#e0deda"
}

// Blend linearly interpolates two hex colors. t<=0 returns a, t>=1 returns b.
func Blend(a, b string, t float64) string {
	ar, ag, ab, ok := parseHex(a)
	if !ok {
		return a
	}
	br, bg, bb, ok := parseHex(b)
	if !ok {
		return a
	}
	if t <= 0 {
		return hexOf(ar, ag, ab)
	}
	if t >= 1 {
		return hexOf(br, bg, bb)
	}
	return hexOf(
		int(math.Round(float64(ar)+(float64(br-ar)*t))),
		int(math.Round(float64(ag)+(float64(bg-ag)*t))),
		int(math.Round(float64(ab)+(float64(bb-ab)*t))),
	)
}

// Luminance is the relative luminance (0..1) of a hex color.
func Luminance(c string) float64 {
	r, g, b, ok := parseHex(c)
	if !ok {
		return 0
	}
	return (0.2126*float64(r) + 0.7152*float64(g) + 0.0722*float64(b)) / 255
}

func contrastForLight(c string) string {
	// Keep dark colors as-is; pull bright ones down until they read on white.
	if Luminance(c) <= 0.42 {
		return c
	}
	step := 0.0
	for step < 0.7 && Luminance(Blend(c, "#000000", step)) > 0.42 {
		step += 0.05
	}
	return Blend(c, "#000000", step)
}

func parseHex(s string) (int, int, int, bool) {
	if len(s) != 7 || s[0] != '#' {
		return 0, 0, 0, false
	}
	v, err := strconv.ParseUint(s[1:], 16, 32)
	if err != nil {
		return 0, 0, 0, false
	}
	return int(v>>16) & 0xff, int(v>>8) & 0xff, int(v) & 0xff, true
}

func hexOf(r, g, b int) string {
	r, g, b = clamp(r), clamp(g), clamp(b)
	return fmt.Sprintf("#%02x%02x%02x", r, g, b)
}

func clamp(v int) int {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return v
}

// DisableColor forces plain text output (NO_COLOR / dumb terminals).
func DisableColor() {
	lipgloss.SetColorProfile(termenv.Ascii)
}

// DetectMode inspects the environment for a hint about the terminal background.
// COLORFGBG is set by several terminals (xterm, urxvt, konsole and others), with
// the background as the last field. Defaults to dark.
func DetectMode() Mode {
	fgbg := strings.TrimSpace(os.Getenv("COLORFGBG"))
	if fgbg != "" {
		parts := strings.Split(fgbg, ";")
		last := strings.TrimSpace(parts[len(parts)-1])
		if n, err := strconv.Atoi(last); err == nil {
			if n >= 7 && n <= 15 && n != 8 {
				return Light
			}
			if n == 8 {
				return Dark
			}
		}
	}
	if strings.Contains(strings.ToLower(os.Getenv("TERM")), "light") {
		return Light
	}
	return Dark
}
