package work

import (
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/cempack/epitech-toolkit/internal/ui"
)

// The break screen without Omarchy's bar: `epitech work break`, which the
// driver opens full screen in a terminal when a break starts. A big
// countdown and what comes next; it closes itself when the break ends or is
// skipped, and never holds you: q closes it, s ends the break.

func (p Paths) breakLock() string { return filepath.Join(p.StateDir, ".break") }

type breakModel struct {
	paths         Paths
	now           func() time.Time
	theme         *ui.Theme
	width, height int
}

func (m breakModel) Init() tea.Cmd { return everySecond() }

func (m breakModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "q", "esc", "ctrl+c", "enter":
			return m, tea.Quit
		case "s", "n":
			Main([]string{"skip"}, io.Discard, io.Discard)
			return m, tea.Quit
		}
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tick:
		if !onBreak(m.paths, m.now()) {
			return m, tea.Quit
		}
		return m, everySecond()
	}
	return m, nil
}

func onBreak(p Paths, now time.Time) bool {
	e, err := Snapshot(p, now)
	if err != nil {
		return false
	}
	k := e.State.Phase.Kind
	return k == Break || k == LongBreak
}

func (m breakModel) View() string {
	now := m.now()
	e, err := Snapshot(m.paths, now)
	if err != nil {
		return "\n  " + err.Error() + "\n"
	}
	view := BreakView(m.theme, e, now)
	if m.width > 0 && m.height > 0 {
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, view)
	}
	return view
}

// BreakView is the break screen's content, centred on its own lines.
func BreakView(t *ui.Theme, e *Engine, now time.Time) string {
	ph := e.State.Phase
	title, tip := "Break", "Stand up, drink some water."
	if ph.Kind == LongBreak {
		title, tip = "Long break", "Get away from the screen for a while."
	}
	left := 0
	if ph.EndsAt != nil {
		left = int(ph.EndsAt.Sub(now).Round(time.Second) / time.Second)
	}
	digits := bigClock(clock(left))
	lines := []string{t.Muted.Render(strings.ToUpper(title)), ""}
	for _, row := range digits {
		lines = append(lines, t.Bold.Render(row))
	}
	lines = append(lines, "", tip)
	if ph.EndsAt != nil {
		next := "Focus " + strconv.Itoa(ph.Number+1)
		if s := e.State.Session; s != nil && s.Project != nil {
			next += " on " + s.Project.Name
		}
		lines = append(lines, t.Muted.Render(next+" at "+ph.EndsAt.Format("15:04")))
	}
	day := e.State.Today
	if day.Goal > 0 {
		lines = append(lines, "", bar(t, day.Worked, day.Goal, 30), t.Muted.Render(FormatHours(day.Worked)+" of "+FormatHours(day.Goal)+" today"))
	}
	lines = append(lines, "", t.KeyHint("s", "back to work")+"   "+t.KeyHint("q", "close"))
	return lipgloss.JoinVertical(lipgloss.Center, lines...)
}

func (r *runner) breakScreen() error {
	lock := tryLock(r.paths.breakLock())
	if lock == nil {
		return nil // one is up
	}
	defer lock.Close()
	if !onBreak(r.paths, r.now()) {
		return nil
	}
	m := breakModel{paths: r.paths, now: r.now, theme: ui.NewTheme(os.Stdout, ui.WantColor(os.Stdout))}
	_, err := tea.NewProgram(m, tea.WithAltScreen()).Run()
	return err
}
