package ui

import (
	"strings"

	"init/internal/theme"
)

// BorderStyle names a box frame family.
type BorderStyle string

const (
	BorderRounded BorderStyle = "rounded"
	BorderSquare  BorderStyle = "square"
	BorderHeavy   BorderStyle = "heavy"
	BorderDouble  BorderStyle = "double"
	BorderASCII   BorderStyle = "ascii"
	BorderNone    BorderStyle = "none"
)

// ValidBorder reports whether name is a supported frame family.
func ValidBorder(name string) bool {
	switch BorderStyle(name) {
	case BorderRounded, BorderSquare, BorderHeavy, BorderDouble, BorderASCII, BorderNone:
		return true
	}
	return false
}

type borderSet struct {
	topLeft, topRight, bottomLeft, bottomRight rune
	horizontal, vertical                       rune
}

func borderFor(style BorderStyle) borderSet {
	switch style {
	case BorderSquare:
		return borderSet{'┌', '┐', '└', '┘', '─', '│'}
	case BorderHeavy:
		return borderSet{'┏', '┓', '┗', '┛', '━', '┃'}
	case BorderDouble:
		return borderSet{'╔', '╗', '╚', '╝', '═', '║'}
	case BorderASCII:
		return borderSet{'+', '+', '+', '+', '-', '|'}
	case BorderNone:
		return borderSet{}
	default:
		return borderSet{'╭', '╮', '╰', '╯', '─', '│'}
	}
}

// Box frames content. width is the outer width in cells. The title sits in the
// top border, which keeps the frame quiet instead of adding a header row.
func Box(p theme.Palette, width int, title, content string, style BorderStyle) string {
	if style == BorderNone {
		return content
	}
	if width < 8 {
		width = 8
	}
	b := borderFor(style)
	border := p.Style(p.Border)
	inner := width - 4

	lines := strings.Split(content, "\n")
	out := make([]string, 0, len(lines)+2)

	titleW := Width(title)
	h := b.horizontal
	if title == "" {
		out = append(out, border.Render(string(b.topLeft)+strings.Repeat(string(h), width-2)+string(b.topRight)))
	} else {
		fill := width - titleW - 5
		if fill < 0 {
			title = Truncate(title, width-6)
			titleW = Width(title)
			fill = max(0, width-titleW-5)
		}
		out = append(out, border.Render(string(b.topLeft)+string(h))+" "+
			p.Style(p.Muted).Render(title)+" "+
			border.Render(strings.Repeat(string(h), fill)+string(b.topRight)))
	}

	side := border.Render(string(b.vertical))
	for _, line := range lines {
		line = Truncate(line, inner)
		out = append(out, side+" "+Pad(line, inner)+" "+side)
	}

	out = append(out, border.Render(string(b.bottomLeft)+strings.Repeat(string(h), width-2)+string(b.bottomRight)))
	return strings.Join(out, "\n")
}

// Divider draws a horizontal rule inside a box, width cells wide.
func Divider(p theme.Palette, width int) string {
	if width < 1 {
		return ""
	}
	return p.Style(p.Border).Render(strings.Repeat("─", width))
}

// Rule is a full-width divider with a small label, e.g. "─ packages ─────".
func Rule(p theme.Palette, width int, label string) string {
	if width <= 0 {
		return ""
	}
	if label == "" {
		return Divider(p, width)
	}
	label = " " + label + " "
	lw := Width(label)
	if lw >= width {
		return Truncate(label, width)
	}
	left := 2
	right := width - lw - left
	return p.Style(p.Border).Render(strings.Repeat("─", left)) +
		p.Style(p.Muted).Render(label) +
		p.Style(p.Border).Render(strings.Repeat("─", max(0, right)))
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
