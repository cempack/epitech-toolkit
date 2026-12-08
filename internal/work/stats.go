package work

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/cempack/epitech-toolkit/internal/ui"
)

func (r *runner) status(args []string) error {
	var asJSON, waybar, line, follow bool
	for _, a := range args {
		switch a {
		case "--json", "-j":
			asJSON = true
		case "--waybar":
			waybar = true
		case "--line":
			line = true
		case "--follow", "-f":
			follow = true
		default:
			return fmt.Errorf("status: unknown option %s", a)
		}
	}
	// A session whose driver is gone (the plugin removed mid-session, a
	// crash) gets one back: a bar polls this every second.
	if st, err := LoadState(r.paths); err == nil {
		r.ensureDriver(st)
	}
	if waybar || line {
		return r.barStatus(waybar, follow)
	}
	if follow {
		return errors.New("status: --follow goes with --waybar or --line")
	}
	now := r.now()
	e, err := Snapshot(r.paths, now)
	if err != nil {
		return err
	}
	if asJSON {
		enc := json.NewEncoder(r.out)
		enc.SetIndent("", "  ")
		return enc.Encode(e.State)
	}
	t := ui.NewTheme(r.out, ui.WantColor(os.Stdout))
	fmt.Fprint(r.out, Status(t, e, now, termWidth()))
	return nil
}

// Records are the numbers of the whole history.
type Records struct {
	Total, Pomodoros, BestStreak, GoalDays, GoalDaysOf int
	Average                                            int // per day with a goal, last 30 days
}

func (e *Engine) Records(now time.Time) Records {
	var r Records
	for _, d := range e.History {
		r.Total += d.Worked
		r.Pomodoros += d.Pomodoros
	}
	// Walk every calendar day, as Streak does: a goal day with no entry
	// at all is a missed day too.
	if days := e.Days(); len(days) > 0 {
		first, err := time.ParseInLocation("2006-01-02", days[0], now.Location())
		if err == nil {
			run := 0
			for t := first; !truncDay(t).After(now); t = t.AddDate(0, 0, 1) {
				goal, worked := e.Config.GoalFor(t), 0
				if d := e.History[dateOf(t)]; d != nil {
					goal, worked = d.Goal, d.Worked
				}
				switch {
				case goal == 0:
				case worked >= goal:
					run++
					r.BestStreak = max(r.BestStreak, run)
				case dateOf(t) != dateOf(now):
					run = 0
				}
			}
		}
	}
	sum, days := 0, 0
	for i := 0; i < 30; i++ {
		t := now.AddDate(0, 0, -i)
		d := e.History[dateOf(t)]
		goal := e.Config.GoalFor(t)
		worked := 0
		if d != nil {
			goal, worked = d.Goal, d.Worked
		}
		// Today isn't missed yet: it counts once its goal is met.
		if goal == 0 || i == 0 && worked < goal {
			continue
		}
		days++
		sum += worked
		if worked >= goal {
			r.GoalDays++
		}
	}
	r.GoalDaysOf = days
	if days > 0 {
		r.Average = sum / days
	}
	return r
}

// DashboardCols and DashboardRows are the size the stats screen is drawn
// for; the plugin opens its terminal at exactly this many cells.
const (
	DashboardCols = 104
	DashboardRows = 38
)

var ranges = []struct {
	Name string
	Days int
}{{"this week", 7}, {"30 days", 30}, {"all time", 0}}

type statsModel struct {
	paths  Paths
	now    func() time.Time
	theme  *ui.Theme
	width  int
	height int
	span   int // index in ranges
	err    error
}

// second redraws now; tick is the once-a-second redraw.
type second time.Time
type tick time.Time

func everySecond() tea.Cmd {
	return tea.Tick(time.Second, func(t time.Time) tea.Msg { return tick(t) })
}

// command runs an `epitech work` command from the dashboard; the next
// redraw shows its result.
func command(name string) tea.Cmd {
	return func() tea.Msg {
		Main([]string{name}, io.Discard, io.Discard)
		return second(time.Now())
	}
}

func (m statsModel) Init() tea.Cmd { return everySecond() }

func (m statsModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "q", "esc", "ctrl+c":
			return m, tea.Quit
		case " ":
			return m, command("toggle")
		case "n":
			return m, command("skip")
		case "tab", "p", "right", "l":
			m.span = (m.span + 1) % len(ranges)
		case "shift+tab", "left", "h":
			m.span = (m.span + len(ranges) - 1) % len(ranges)
		}
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case second:
		return m, nil
	case tick:
		return m, everySecond()
	}
	return m, nil
}

func (m statsModel) View() string {
	now := m.now()
	e, err := Snapshot(m.paths, now)
	if err != nil {
		return "\n  " + err.Error() + "\n"
	}
	t := m.theme
	keys := []string{}
	switch e.State.Phase.Kind {
	case Off:
		keys = append(keys, t.KeyHint("space", "start"))
	case Focus:
		keys = append(keys, t.KeyHint("space", "pause"), t.KeyHint("n", "skip to the break"))
	case Paused, Idle:
		keys = append(keys, t.KeyHint("space", "resume"))
	case Break, LongBreak:
		keys = append(keys, t.KeyHint("space", "back to work"))
	}
	keys = append(keys, t.KeyHint("tab", "projects: "+ranges[(m.span+1)%len(ranges)].Name), t.KeyHint("q", "close"))
	view := Dashboard(t, e, now, min(m.width, DashboardCols), m.span) + "\n\n  " + strings.Join(keys, "   ")
	if m.width > 0 && m.height > 0 {
		// Centred in the window, so a short day leaves no hole at the bottom.
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, view)
	}
	return "\n" + view + "\n"
}

func (r *runner) stats(args []string) error {
	if len(args) > 0 && args[0] == "--window" {
		return openStats()
	}
	now := r.now()
	width := termWidth()
	if !ui.IsTerminal(os.Stdout) || (len(args) > 0 && args[0] == "--plain") {
		e, err := Snapshot(r.paths, now)
		if err != nil {
			return err
		}
		t := ui.NewTheme(r.out, ui.WantColor(os.Stdout))
		fmt.Fprintln(r.out, Dashboard(t, e, now, width, 0))
		return nil
	}
	m := statsModel{paths: r.paths, now: r.now, theme: ui.NewTheme(os.Stdout, ui.WantColor(os.Stdout)), width: ui.Width(os.Stdout)}
	_, err := tea.NewProgram(m, tea.WithAltScreen()).Run()
	return err
}

// termWidth is the terminal's width, or $COLUMNS when output is piped.
func termWidth() int {
	if !ui.IsTerminal(os.Stdout) {
		if c, err := strconv.Atoi(os.Getenv("COLUMNS")); err == nil && c > 0 {
			return c
		}
	}
	return ui.Width(os.Stdout)
}

// barStatus prints the bar's view once, or with follow every second it
// changes, until the bar stops reading.
func (r *runner) barStatus(waybar, follow bool) error {
	last := "\x00"
	for {
		now := r.now()
		e, err := Snapshot(r.paths, now)
		if err != nil && !follow {
			return err
		}
		if err != nil { // mid-write, or gone a moment: the next second
			time.Sleep(time.Second)
			continue
		}
		out := barOutput(e, now, waybar)
		if out != last {
			if _, err := fmt.Fprintln(r.out, out); err != nil {
				return nil
			}
			last = out
		}
		if !follow {
			return nil
		}
		time.Sleep(time.Second)
	}
}
