package ui

import "strings"

// Verdict is the closing line of a command: "✓ Ready to deliver" with a
// muted tail. Plain, it's the bash commands' own line.
func (t *Theme) Verdict(m Mark, head, tail string) string {
	if !t.Color {
		s := m.Glyph() + " " + head
		switch {
		case tail == "":
		case strings.HasPrefix(tail, ",") || strings.HasPrefix(tail, " "):
			s += tail
		default:
			s += " " + tail
		}
		return s
	}
	style := t.Green
	switch m {
	case Fail:
		style = t.Red
	case Warn, Available:
		style = t.Yellow
	}
	s := " " + style.Bold(true).Render(m.Glyph()+" "+head)
	switch tail = strings.TrimSpace(tail); {
	case tail == "":
	case strings.HasPrefix(tail, ","):
		s += t.Muted.Render(tail)
	default:
		s += " " + t.Muted.Render(tail)
	}
	return s
}
