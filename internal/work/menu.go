package work

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/cempack/epitech-toolkit/internal/ui"
)

// `epitech work menu`: the Omarchy menu's work entries anywhere, in the
// dmenu-style picker installed (bind it to a key), or as a numbered list in
// a terminal.

var pickers = [][]string{
	{"walker", "--dmenu"},
	{"fuzzel", "--dmenu", "--prompt=Work: "},
	{"wofi", "--dmenu", "--prompt=Work"},
	{"rofi", "-dmenu", "-i", "-p", "Work"},
	{"tofi", "--prompt-text=Work: "},
	{"bemenu", "-p", "Work"},
	{"dmenu", "-i", "-p", "Work"},
}

// Picker is the dmenu-style command found, nil when there's none.
func Picker(have func(string) bool) []string {
	if have == nil {
		have = inPath
	}
	if os.Getenv("WAYLAND_DISPLAY") == "" && os.Getenv("DISPLAY") == "" {
		return nil
	}
	for _, p := range pickers {
		if have(p[0]) {
			return p
		}
	}
	return nil
}

// pick shows the choices and returns the one taken, "" if none.
func (r *runner) pick(choices []string) (string, error) {
	if p := Picker(nil); p != nil {
		cmd := exec.Command(p[0], p[1:]...)
		cmd.Stdin = strings.NewReader(strings.Join(choices, "\n") + "\n")
		out, err := cmd.Output()
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return "", nil // dismissed
		}
		return strings.TrimSpace(string(out)), err
	}
	if !ui.IsTerminal(os.Stdin) {
		return "", errors.New("no picker found: install fuzzel, wofi, rofi, bemenu or dmenu, or run it in a terminal")
	}
	for i, c := range choices {
		fmt.Fprintf(r.out, "  %d  %s\n", i+1, c)
	}
	fmt.Fprint(r.out, "\n  number (enter to cancel): ")
	line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	n, err := strconv.Atoi(strings.TrimSpace(line))
	if err != nil || n < 1 || n > len(choices) {
		return "", nil
	}
	return choices[n-1], nil
}

const (
	menuStart   = "Start"
	menuOn      = "Start on…"
	menuSwitch  = "Switch project…"
	menuPause   = "Pause"
	menuResume  = "Resume"
	menuBack    = "Back to work"
	menuSkip    = "Skip"
	menuStop    = "Stop"
	menuArrange = "Arrange windows"
	menuStats   = "Stats"
)

// MenuChoices are the entries that apply in this phase, as in the Omarchy
// menu.
func MenuChoices(kind string, hyprland bool) []string {
	var c []string
	switch kind {
	case Off:
		c = append(c, menuStart, menuOn)
	case Focus:
		c = append(c, menuPause, menuSkip)
	case Paused, Idle:
		c = append(c, menuResume)
	case Break, LongBreak:
		c = append(c, menuBack)
	}
	if kind != Off {
		c = append(c, menuSwitch)
		if hyprland {
			c = append(c, menuArrange)
		}
		c = append(c, menuStop)
	}
	return append(c, menuStats)
}

func (r *runner) menu() error {
	st, err := LoadState(r.paths)
	if err != nil {
		return err
	}
	choice, err := r.pick(MenuChoices(st.Phase.Kind, hyprlandLua()))
	if err != nil || choice == "" {
		return err
	}
	switch choice {
	case menuStart:
		return r.start(nil)
	case menuOn, menuSwitch:
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		list, err := ListProjects(ctx)
		if err != nil {
			return err
		}
		names := make([]string, 0, len(list))
		for _, p := range list {
			names = append(names, p.Name)
		}
		name, err := r.pick(names)
		if err != nil || name == "" {
			return err
		}
		return r.start([]string{name})
	case menuPause, menuResume, menuBack:
		return r.toggle()
	case menuSkip:
		return r.simple(func(e *Engine, now time.Time) { e.Skip(now) })
	case menuStop:
		return r.simple(func(e *Engine, now time.Time) { e.Stop(now) })
	case menuArrange:
		return r.layout(nil)
	case menuStats:
		return openStats()
	}
	return nil
}

// openStats opens the dashboard in a window sized for it.
func openStats() error {
	return openWindow(Window{Class: "org.epitech.workstats", Title: "Work", Cols: DashboardCols, Rows: 38}, "stats")
}
