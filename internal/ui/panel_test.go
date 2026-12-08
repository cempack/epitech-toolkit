package ui

import (
	"bytes"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// Every line of a panel is exactly as wide as the panel, long lines
// included (they wrap), and the title sits in the top border.
func TestPanelWidth(t *testing.T) {
	th := NewTheme(&bytes.Buffer{}, false)
	long := "  ✗ frees memory that is not allocated (freed twice?)  (0 bytes inside a block of size 16 free'd)"
	for _, width := range []int{40, 60, 96} {
		out := th.Panel("Memory errors", "3", []string{"✓ short", long, ""}, width)
		lines := strings.Split(out, "\n")
		if !strings.HasPrefix(lines[0], "╭─ Memory errors ─") || !strings.HasSuffix(lines[0], "─ 3 ─╮") {
			t.Errorf("top border: %q", lines[0])
		}
		for _, l := range lines {
			if w := ansi.StringWidth(l); w != width {
				t.Errorf("width %d: line %q is %d wide", width, l, w)
			}
		}
		if !strings.Contains(out, "free'd)") {
			t.Errorf("width %d: the long line was cut:\n%s", width, out)
		}
	}
}

func TestSummary(t *testing.T) {
	th := NewTheme(&bytes.Buffer{}, false)
	out := th.Summary(Fail, "1 problem(s) to fix before delivering",
		[]Stat{{N: 1, Label: "problems", One: "problem", Mark: Fail}, {N: 2, Label: "warnings", Mark: Warn}},
		[]string{"git push"}, "1.2s", 60)
	for _, want := range []string{"╭─ Summary ─", "─ 1.2s ─╮", "✗ 1 problem(s) to fix", "1 problem  ·  2 warnings", "next  git push"} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in:\n%s", want, out)
		}
	}
}

func TestBar(t *testing.T) {
	th := NewTheme(&bytes.Buffer{}, false)
	if got := th.Bar(1, 4, 8); got != "━━──────" {
		t.Errorf("%q", got)
	}
	if got := th.Bar(0, 4, 4); got != "────" {
		t.Errorf("%q", got)
	}
}
