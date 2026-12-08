package work

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
)

// A terminal window work mode opens: the stats dashboard, the break screen,
// the project's terminal. Any desktop: the first terminal installed, the
// user's own ($TERMINAL) first.
type Window struct {
	Class, Title string
	Cols, Rows   int  // the size in cells; 0: the terminal's default
	Fullscreen   bool // the break screen
	Args         []string
}

// terminals knows how each terminal takes a class, a title, a size in cells
// and full screen. Those it can't take are left out: the window still opens.
var terminals = []struct {
	Bin   string
	Class bool // takes the class Hyprland finds the window by
	Build func(w Window) []string
}{
	{"ghostty", true, func(w Window) []string {
		a := []string{"--class=" + w.Class, "--title=" + w.Title}
		if w.Cols > 0 {
			a = append(a, "--window-width="+strconv.Itoa(w.Cols), "--window-height="+strconv.Itoa(w.Rows))
		}
		if w.Fullscreen {
			a = append(a, "--fullscreen=true")
		}
		return append(append(a, "-e"), w.Args...)
	}},
	{"kitty", true, func(w Window) []string {
		a := []string{"--class", w.Class, "--title", w.Title}
		if w.Cols > 0 {
			a = append(a, "-o", "remember_window_size=no",
				"-o", "initial_window_width="+strconv.Itoa(w.Cols)+"c", "-o", "initial_window_height="+strconv.Itoa(w.Rows)+"c")
		}
		if w.Fullscreen {
			a = append(a, "--start-as=fullscreen")
		}
		return append(a, w.Args...)
	}},
	{"foot", true, func(w Window) []string {
		a := []string{"--app-id=" + w.Class, "--title=" + w.Title}
		if w.Cols > 0 {
			a = append(a, "--window-size-chars="+strconv.Itoa(w.Cols)+"x"+strconv.Itoa(w.Rows))
		}
		if w.Fullscreen {
			a = append(a, "--fullscreen")
		}
		return append(a, w.Args...)
	}},
	{"alacritty", true, func(w Window) []string {
		a := []string{"--class", w.Class, "--title", w.Title}
		if w.Cols > 0 {
			a = append(a, "-o", "window.dimensions.columns="+strconv.Itoa(w.Cols), "-o", "window.dimensions.lines="+strconv.Itoa(w.Rows))
		}
		if w.Fullscreen {
			a = append(a, "-o", `window.startup_mode="Fullscreen"`)
		}
		return append(append(a, "-e"), w.Args...)
	}},
	{"wezterm", true, func(w Window) []string {
		return append([]string{"start", "--class", w.Class, "--"}, w.Args...)
	}},
	{"konsole", false, func(w Window) []string {
		a := []string{"-p", "tabtitle=" + w.Title}
		if w.Fullscreen {
			a = append(a, "--fullscreen")
		}
		return append(append(a, "-e"), w.Args...)
	}},
	{"ptyxis", false, func(w Window) []string {
		return append([]string{"--new-window", "--"}, w.Args...)
	}},
	{"gnome-terminal", false, func(w Window) []string {
		a := []string{"--title=" + w.Title}
		if w.Cols > 0 {
			a = append(a, "--geometry="+strconv.Itoa(w.Cols)+"x"+strconv.Itoa(w.Rows))
		}
		if w.Fullscreen {
			a = append(a, "--full-screen")
		}
		return append(append(a, "--"), w.Args...)
	}},
	{"kgx", false, func(w Window) []string {
		return append([]string{"--title=" + w.Title, "--"}, w.Args...)
	}},
	{"xfce4-terminal", false, func(w Window) []string {
		a := []string{"--title=" + w.Title}
		if w.Cols > 0 {
			a = append(a, "--geometry="+strconv.Itoa(w.Cols)+"x"+strconv.Itoa(w.Rows))
		}
		if w.Fullscreen {
			a = append(a, "--fullscreen")
		}
		return append(append(a, "-x"), w.Args...)
	}},
	{"xterm", true, func(w Window) []string {
		a := []string{"-class", w.Class, "-T", w.Title}
		if w.Cols > 0 {
			a = append(a, "-geometry", strconv.Itoa(w.Cols)+"x"+strconv.Itoa(w.Rows))
		}
		if w.Fullscreen {
			a = append(a, "-fullscreen")
		}
		return append(append(a, "-e"), w.Args...)
	}},
}

// TerminalArgv is the command that opens w in the first terminal installed,
// $TERMINAL first when it's one work mode knows.
func TerminalArgv(have func(string) bool, w Window) ([]string, error) {
	return terminalArgv(have, w, false)
}

// terminalArgv: with needClass, only a terminal that takes a class.
func terminalArgv(have func(string) bool, w Window, needClass bool) ([]string, error) {
	if have == nil {
		have = inPath
	}
	if w.Title == "" {
		w.Title = "Work"
	}
	mine := filepath.Base(os.Getenv("TERMINAL"))
	order := make([]int, 0, len(terminals))
	for i, t := range terminals {
		if t.Bin == mine {
			order = append([]int{i}, order...)
		} else {
			order = append(order, i)
		}
	}
	for _, i := range order {
		if t := terminals[i]; have(t.Bin) && (t.Class || !needClass) {
			return append([]string{t.Bin}, t.Build(w)...), nil
		}
	}
	return nil, errors.New("no terminal found (ghostty, kitty, foot, alacritty, gnome-terminal, konsole, xterm…)")
}

func inPath(bin string) bool {
	_, err := exec.LookPath(bin)
	return err == nil
}

// spawn starts argv in a session of its own and doesn't wait: it outlives
// the command (or the terminal) that started it.
func spawn(argv []string) error {
	if len(argv) == 0 {
		return errors.New("nothing to run")
	}
	path, err := exec.LookPath(argv[0])
	if err != nil {
		return err
	}
	cmd := exec.Command(path, argv[1:]...)
	cmd.Env = withoutSurface(os.Environ())
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	// Reaped when it exits: the driver lives all session and opens a break
	// window each break, which would otherwise pile up as zombies.
	go cmd.Wait()
	return nil
}

// self is this epitech binary, to run from windows and the driver. After an
// upgrade replaced it, the path holds the new one (Go drops " (deleted)").
func self() string {
	if exe, err := os.Executable(); err == nil {
		return exe
	}
	return "epitech"
}

// openWindow opens a terminal window running `epitech work <args>`.
func openWindow(w Window, args ...string) error {
	w.Args = append([]string{self(), "work"}, args...)
	argv, err := TerminalArgv(nil, w)
	if err != nil {
		return err
	}
	return spawn(argv)
}
