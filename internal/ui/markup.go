package ui

import (
	"strings"
	"unicode"

	"init/internal/theme"
)

// Markup renders init's inline text language.
//
// The language exists because init writes every prompt in one place and styles
// it in another. Tokens:
//
//	{y}es {n}o            choice letters, coloured success / error
//	{c}ontinue            [c] is lime; {b}ack is light grey
//	{key:Enter}           a key hint, always square-bracketed and blurple
//	{primary:install}     bracket the first letter in the primary colour
//	{secondary:back}      bracket the first letter in the secondary colour
//	{ok:...} {err:...}    semantic inline colours
//	{warn:...} {info:...} {muted:...} {text:...} {accent:...} {bold:...}
//	{/}                   a system-grey slash
//	{yes} {no}            full choice words
//	{{ }}                 literal braces
//
// Every bracketed fragment is bold and uses the palette's brighter variant of
// its colour, per the design rules in init.md.
func Markup(p theme.Palette, s string) []Span {
	return MarkupOn(p, s, p.Text)
}

// MarkupOn is Markup with a different colour for unstyled text. Task details
// use it so a highlighted task title can carry a muted note.
func MarkupOn(p theme.Palette, s, base string) []Span {
	var out []Span
	var lit strings.Builder

	flush := func() {
		if lit.Len() > 0 {
			out = append(out, Span{Text: lit.String(), Color: base})
			lit.Reset()
		}
	}
	add := func(sps ...Span) {
		for _, sp := range sps {
			if sp.Text == "" {
				continue
			}
			out = append(out, sp)
		}
	}

	for i := 0; i < len(s); {
		c := s[i]
		if c == '{' {
			if i+1 < len(s) && s[i+1] == '{' {
				lit.WriteByte('{')
				i += 2
				continue
			}
			end := strings.IndexByte(s[i+1:], '}')
			if end < 0 {
				lit.WriteByte(c)
				i++
				continue
			}
			end += i + 1
			tok := s[i+1 : end]
			next := end + 1
			if tok == "" {
				lit.WriteString("{}")
				i = next
				continue
			}
			flush()
			switch {
			case strings.HasPrefix(tok, "key:"):
				add(bracketSpan(p, tok[4:], p.Key))
			case tok == "yes":
				add(bracketSpan(p, "y", p.Yes))
				add(Span{Text: "es", Color: p.Yes})
			case tok == "no":
				add(bracketSpan(p, "n", p.No))
				add(Span{Text: "o", Color: p.No})
			case tok == "/":
				add(Span{Text: " / ", Color: p.Border})
			case strings.HasPrefix(tok, "primary:"):
				word := tok[len("primary:"):]
				add(buttonSpans(p, word, p.Primary)...)
			case strings.HasPrefix(tok, "secondary:"):
				word := tok[len("secondary:"):]
				add(buttonSpans(p, word, p.Secondary)...)
			case strings.Contains(tok, ":"):
				name, body, _ := strings.Cut(tok, ":")
				add(Span{Text: body, Color: tokenColor(p, name)})
			case len([]rune(tok)) == 1:
				r := []rune(tok)[0]
				// Consume the rest of the word so "{y}es" colours the whole word.
				j := next
				for j < len(s) {
					rr := rune(s[j])
					if !unicode.IsLetter(rr) && !unicode.IsDigit(rr) {
						break
					}
					j++
				}
				word := string(r) + s[next:j]
				add(buttonSpans(p, word, letterColor(p, r))...)
				next = j
			default:
				lit.WriteString("{" + tok + "}")
			}
			i = next
			continue
		}
		if c == '}' && i+1 < len(s) && s[i+1] == '}' {
			lit.WriteByte('}')
			i += 2
			continue
		}
		lit.WriteByte(c)
		i++
	}
	flush()
	return out
}

// MarkupText is Markup rendered to an ANSI string.
func MarkupText(p theme.Palette, s string) string {
	return Render(Markup(p, s))
}

func bracketSpan(p theme.Palette, label, color string) Span {
	return Span{Text: "[" + label + "]", Color: p.Bright(color), Bold: true}
}

func buttonSpans(p theme.Palette, word, color string) []Span {
	if word == "" {
		return nil
	}
	runes := []rune(word)
	key := string(runes[0])
	rest := string(runes[1:])
	out := []Span{{Text: "[" + key + "]", Color: p.Bright(color), Bold: true}}
	// The rest of the word keeps the choice colour, but not the extra weight.
	out = append(out, Span{Text: rest, Color: color})
	return out
}

func letterColor(p theme.Palette, r rune) string {
	switch r {
	case 'y':
		return p.Yes
	case 'n', 'a', 'x':
		return p.No
	case 'c', 'i', 'r', 'u', 'd', 'g':
		return p.Primary
	case 'b', 's', 'q', 'e', 'o', 'p':
		return p.Secondary
	default:
		return p.Key
	}
}

func tokenColor(p theme.Palette, name string) string {
	switch name {
	case "ok", "success":
		return p.Success
	case "err", "error":
		return p.Error
	case "warn", "warning":
		return p.Warning
	case "info", "notice":
		return p.Info
	case "muted", "dim":
		return p.Muted
	case "subtle":
		return p.Subtle
	case "accent":
		return p.Selectable
	case "text", "bold":
		return p.Text
	case "key":
		return p.Key
	default:
		if theme.ValidColor(name) {
			return p.Color(name)
		}
		return p.Text
	}
}

// MarkupPlain strips the styling from a markup string.
func MarkupPlain(s string) string {
	return Plain(Markup(theme.New(theme.Dark), s))
}
