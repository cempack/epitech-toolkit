// Package ui is the look of every epitech command, shared with epi so the
// two read as one suite: ANSI colour indexes (the terminal theme decides
// what they look like), a brand pill, key hints, and a live board of tasks
// that falls back to plain, greppable lines when nobody is watching.
package ui

import (
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/term"
	"github.com/muesli/termenv"
)

// Colour carries meaning: plain text is the default, the accent marks the
// brand and focus, green, yellow and red are for status only.
var (
	cMuted   = lipgloss.Color("8")
	cAccent  = lipgloss.Color("4")
	cCyan    = lipgloss.Color("6")
	cGreen   = lipgloss.Color("2")
	cYellow  = lipgloss.Color("3")
	cRed     = lipgloss.Color("1")
	cSurface = lipgloss.Color("0")
)

// Theme is a set of styles bound to one output.
type Theme struct {
	re     *lipgloss.Renderer
	Color  bool
	Bold   lipgloss.Style
	Muted  lipgloss.Style
	Faint  lipgloss.Style
	Accent lipgloss.Style
	Cyan   lipgloss.Style
	Green  lipgloss.Style
	Yellow lipgloss.Style
	Red    lipgloss.Style
	Brand  lipgloss.Style
	Key    lipgloss.Style
}

// NewTheme builds the styles for w. Without colour, every style renders
// its text unchanged.
func NewTheme(w io.Writer, color bool) *Theme {
	re := lipgloss.NewRenderer(w)
	if !color {
		re.SetColorProfile(termenv.Ascii)
	}
	t := &Theme{re: re, Color: color}
	t.Bold = re.NewStyle().Bold(true)
	t.Muted = re.NewStyle().Foreground(cMuted)
	t.Faint = re.NewStyle().Foreground(cMuted).Faint(true)
	t.Accent = re.NewStyle().Foreground(cAccent)
	t.Cyan = re.NewStyle().Foreground(cCyan)
	t.Green = re.NewStyle().Foreground(cGreen)
	t.Yellow = re.NewStyle().Foreground(cYellow)
	t.Red = re.NewStyle().Foreground(cRed)
	t.Brand = re.NewStyle().Bold(true).Foreground(cSurface).Background(cAccent).Padding(0, 1)
	t.Key = re.NewStyle().Bold(true).Foreground(cAccent)
	return t
}

// Header is the one-line title at the top of every screen: the brand pill,
// the command, and a muted detail.
func (t *Theme) Header(cmd, detail string) string {
	if !t.Color {
		s := "epitech-" + cmd
		if detail != "" {
			s += " " + detail
		}
		return s
	}
	s := t.Brand.Render("epitech") + " " + t.Bold.Render(cmd)
	if detail != "" {
		s += "  " + t.Muted.Render(detail)
	}
	return s
}

// KeyHint renders a key and what it does.
func (t *Theme) KeyHint(key, label string) string {
	return t.Key.Render(key) + " " + t.Muted.Render(label)
}

// Rule is a thin divider.
func (t *Theme) Rule(width int) string {
	if width <= 0 {
		return ""
	}
	return t.Faint.Render(strings.Repeat("─", width))
}

// Mark is the status of a line.
type Mark int

const (
	OK        Mark = iota // works, up to date
	Updated               // changed by this run
	Available             // an update is available (--check)
	Info                  // a fact, nothing to do
	Skip                  // not applicable here
	Warn                  // worth a look
	Fail                  // broken, blocks
	Note                  // a remark with no status, indented
)

// Glyph is the mark's symbol.
func (m Mark) Glyph() string {
	switch m {
	case OK:
		return "✓"
	case Updated:
		return "↑"
	case Available:
		return "↑"
	case Info:
		return "·"
	case Skip:
		return "-"
	case Warn:
		return "!"
	case Fail:
		return "✗"
	}
	return ""
}

// Tag is the mark in the plain log of the upgrader (the bash version's
// tags, so existing greps keep working).
func (m Mark) Tag() string {
	switch m {
	case OK:
		return "[ok]"
	case Updated:
		return "[up]"
	case Available, Info:
		return "[..]"
	case Skip:
		return "[--]"
	case Warn:
		return "[!!]"
	case Fail:
		return "[FAIL]"
	}
	return "[..]"
}

// Styled is the coloured glyph.
func (t *Theme) Styled(m Mark) string {
	g := m.Glyph()
	switch m {
	case OK:
		return t.Green.Render(g)
	case Updated:
		return t.Accent.Bold(true).Render(g)
	case Available:
		return t.Yellow.Render(g)
	case Info:
		return t.Muted.Render(g)
	case Skip:
		return t.Faint.Render(g)
	case Warn:
		return t.Yellow.Render(g)
	case Fail:
		return t.Red.Render(g)
	}
	return g
}

// Duration is a compact duration: "0.4s", "12s", "1m05s".
func Duration(d time.Duration) string {
	switch {
	case d < 10*time.Second:
		return fmt.Sprintf("%.1fs", d.Seconds())
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	}
	return fmt.Sprintf("%dm%02ds", int(d.Minutes()), int(d.Seconds())%60)
}

// IsTerminal is true when f is a terminal.
func IsTerminal(f *os.File) bool {
	return term.IsTerminal(f.Fd())
}

// Width is the terminal width of f, 80 when unknown.
func Width(f *os.File) int {
	w, _, err := term.GetSize(f.Fd())
	if err != nil || w <= 0 {
		return 80
	}
	return w
}

// WantColor is true when f is a terminal and colour isn't turned off
// (NO_COLOR, TERM=dumb).
func WantColor(f *os.File) bool {
	if os.Getenv("NO_COLOR") != "" || os.Getenv("TERM") == "dumb" {
		return false
	}
	return IsTerminal(f)
}

// Count is "1 problem", "3 problems": n and the word, plural when n isn't 1.
func Count(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}
