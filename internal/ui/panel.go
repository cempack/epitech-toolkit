package ui

import (
	"strconv"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/charmbracelet/x/ansi"
)

// The screens are built from rounded panels: a title set in the top
// border, an optional note at its right end, muted lines around content
// that keeps the terminal's own colours.
//
//	╭─ Coding style ───────────────── 0.4s ─╮
//	│ ✓ Banana: nothing to report           │
//	╰───────────────────────────────────────╯

// PanelWidth is the outer width panels use on a terminal w columns wide:
// all of it on a small one, at most 96 columns on a large one.
func PanelWidth(w int) int {
	switch {
	case w <= 0:
		return 80
	case w > 98:
		return 96
	}
	return max(w-2, 30)
}

// Inner is the width of a panel's content for an outer width.
func Inner(width int) int { return width - 4 }

// Panel draws lines (already styled, each at most Inner(width) wide; longer
// ones are cut) in a rounded box.
func (t *Theme) Panel(title, right string, lines []string, width int) string {
	inner := Inner(width)
	border := t.Faint
	var sb strings.Builder
	sb.WriteString(t.topBorder(title, right, width) + "\n")
	for _, l := range lines {
		for _, part := range fit(l, inner) {
			sb.WriteString(border.Render("│") + " " + padRight(part, inner) + " " + border.Render("│") + "\n")
		}
	}
	sb.WriteString(border.Render("╰" + strings.Repeat("─", width-2) + "╯"))
	return sb.String()
}

// fit wraps a line too long for width, its continuation lines indented
// two columns past the line's own indent.
func fit(l string, width int) []string {
	if ansi.StringWidth(l) <= width {
		return []string{l}
	}
	plain := ansi.Strip(l)
	indent := len(plain) - len(strings.TrimLeft(plain, " "))
	if indent+12 > width {
		return []string{ansi.Truncate(l, width, "…")}
	}
	parts := strings.Split(ansi.Wrap(l, width, " /,"), "\n")
	cont := strings.Repeat(" ", indent+2)
	out := []string{parts[0]}
	for _, p := range parts[1:] {
		p = cont + strings.TrimLeft(p, " ")
		if ansi.StringWidth(p) > width {
			out = append(out, fit(p, width)...)
			continue
		}
		out = append(out, p)
	}
	return out
}

func (t *Theme) topBorder(title, right string, width int) string {
	border := t.Faint
	left := "╭─"
	used := 2 + 1 // "╭─" and "╮"
	head := ""
	if title != "" {
		head = " " + t.Bold.Render(title) + " "
		used += ansi.StringWidth(head)
	}
	tail := ""
	if right != "" {
		tail = " " + t.Muted.Render(right) + " "
		used += ansi.StringWidth(tail) + 1 // and the "─" after it
	}
	fill := max(width-used, 1)
	s := border.Render(left) + head + border.Render(strings.Repeat("─", fill))
	if tail != "" {
		s += tail + border.Render("─")
	}
	return s + border.Render("╮")
}

// Wrap breaks text to fit width columns: the first line starts with first,
// the next ones with rest (an indent of the same width, usually).
func Wrap(first, rest, text string, width int) []string {
	avail := width - ansi.StringWidth(first)
	if avail < 10 {
		return []string{first + text}
	}
	wrapped := strings.Split(ansi.Wrap(text, avail, " /,"), "\n")
	out := make([]string, 0, len(wrapped))
	for i, l := range wrapped {
		if i == 0 {
			out = append(out, first+l)
		} else {
			out = append(out, rest+strings.TrimLeft(l, " "))
		}
	}
	return out
}

// Bar is a progress bar width columns wide: done out of total, the filled
// part in the accent colour.
func (t *Theme) Bar(done, total, width int) string {
	if total <= 0 || width <= 0 {
		return ""
	}
	filled := width * done / total
	if done > 0 && filled == 0 {
		filled = 1
	}
	return t.Accent.Render(strings.Repeat("━", filled)) + t.Faint.Render(strings.Repeat("─", width-filled))
}

// Stat is one figure of a summary card: "3 updated".
type Stat struct {
	N     int
	Label string
	One   string // the label for 1, when it differs ("problem")
	Mark  Mark   // the colour of a non-zero figure
}

// Summary is the card that ends a command: the verdict, its figures, and
// what to do next.
//
//	╭─ Summary ──────────────────────────── 1.0s ─╮
//	│                                             │
//	│  ✓ All Epitech tooling up to date           │
//	│    12 up to date · 1 updated · 0 failed     │
//	│                                             │
//	│    next  epitech upgrade                    │
//	│                                             │
//	╰─────────────────────────────────────────────╯
func (t *Theme) Summary(m Mark, head string, stats []Stat, next []string, took string, width int) string {
	inner := Inner(width)
	style := t.MarkStyle(m)
	if m == Updated {
		style = t.Green
	}
	lines := []string{""}
	lines = append(lines, Wrap(" "+style.Bold(true).Render(m.Glyph())+" ", "   ", style.Bold(true).Render(head), inner)...)
	var parts []string
	for _, s := range stats {
		n := t.Muted.Render(strconv.Itoa(s.N))
		if s.N > 0 {
			n = t.MarkStyle(s.Mark).Bold(true).Render(strconv.Itoa(s.N))
		}
		label := s.Label
		if s.N == 1 && s.One != "" {
			label = s.One
		}
		parts = append(parts, n+" "+t.Muted.Render(label))
	}
	if len(parts) > 0 {
		lines = append(lines, "   "+strings.Join(parts, t.Faint.Render("  ·  ")))
	}
	if len(next) > 0 {
		lines = append(lines, "")
		for i, n := range next {
			label := "     "
			if i == 0 {
				label = t.Faint.Render("next ")
			}
			lines = append(lines, Wrap("   "+label+" ", "         ", t.Accent.Render(n), inner)...)
		}
	}
	lines = append(lines, "")
	return t.Panel("Summary", took, lines, width)
}

// MarkStyle is the colour of a mark.
func (t *Theme) MarkStyle(m Mark) lipgloss.Style {
	switch m {
	case OK:
		return t.Green
	case Updated:
		return t.Accent
	case Available, Warn:
		return t.Yellow
	case Fail:
		return t.Red
	}
	return t.Bold
}
