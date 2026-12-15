package work

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

// Work mode without Omarchy: the driver, the terminals, the bar status,
// the menu, the launcher entry and opening apps without Hyprland.

// noDesktop leaves nothing to call: no omarchy, no notify-send, no
// terminal, so tests never open a window or send a notification.
func noDesktop(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("PATH", t.TempDir())
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, ".local", "share"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(home, ".local", "state"))
	t.Setenv("TERMINAL", "")
	return home
}

func TestDue(t *testing.T) {
	cfg := DefaultConfig() // idle_pause 300
	focus := &State{Phase: Phase{Kind: Focus, StartedAt: at(14, 0), EndsAt: ptr(at(14, 50))}}
	brk := &State{Phase: Phase{Kind: Break, StartedAt: at(14, 50), EndsAt: ptr(at(15, 0))}}
	away := &State{Phase: Phase{Kind: Idle, StartedAt: at(14, 20)}}
	paused := &State{Phase: Phase{Kind: Paused, StartedAt: at(14, 20)}}
	off := &State{Phase: Phase{Kind: Off}}
	noPause := cfg
	noPause.IdlePause = 0
	cases := []struct {
		name      string
		st        *State
		cfg       Config
		now       time.Time
		idle      time.Duration
		known     bool
		want      string
		wantSince time.Time
	}{
		{"focus ends", focus, cfg, at(14, 50), 0, false, "tick", time.Time{}},
		{"break ends", brk, cfg, at(15, 1), 0, true, "tick", time.Time{}},
		{"focus runs", focus, cfg, at(14, 30), time.Minute, true, "", time.Time{}},
		{"away 6 min", focus, cfg, at(14, 30), 6 * time.Minute, true, "idle", at(14, 24)},
		{"away since the break: counted from the focus start", focus, cfg, at(14, 6), time.Hour, true, "idle", at(14, 0)},
		{"away since the break, focus too young", focus, cfg, at(14, 4), time.Hour, true, "", time.Time{}},
		{"idle unknown", focus, cfg, at(14, 30), time.Hour, false, "", time.Time{}},
		{"idle pause off", focus, noPause, at(14, 30), time.Hour, true, "", time.Time{}},
		{"back", away, cfg, at(14, 40), time.Second, true, "active", time.Time{}},
		{"still away", away, cfg, at(14, 40), time.Minute, true, "", time.Time{}},
		{"paused stays paused", paused, cfg, at(14, 40), 0, true, "", time.Time{}},
		{"off", off, cfg, at(14, 40), 0, true, "", time.Time{}},
	}
	for _, c := range cases {
		what, since := Due(c.st, c.cfg, c.now, c.idle, c.known)
		if what != c.want || !since.Equal(c.wantSince) {
			t.Errorf("%s: got %q %v, want %q %v", c.name, what, since, c.want, c.wantSince)
		}
	}
}

// The driver plays the phase end, then exits when the session stops; a
// second driver doesn't run beside it.
func TestDriverTicksAndExitsWithTheSession(t *testing.T) {
	noDesktop(t)
	dir := t.TempDir()
	paths := Paths{StateDir: dir, Config: filepath.Join(dir, "work.json")}
	clock := at(14, 0)
	r := &runner{paths: paths, out: io.Discard, err: io.Discard, now: func() time.Time { return clock }}
	if err := r.simple(func(e *Engine, now time.Time) { e.Start(now, &Project{Name: "organized"}, "none") }); err != nil {
		t.Fatal(err)
	}
	clock = clock.Add(time.Duration(DefaultConfig().Pomodoro.Focus+1) * time.Minute)
	done := make(chan error, 1)
	go func() { done <- r.driver() }()

	deadline := time.Now().Add(5 * time.Second)
	for {
		st, err := LoadState(paths)
		if err != nil {
			t.Fatal(err)
		}
		if st.Phase.Kind == Break {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the driver didn't tick: phase %s", st.Phase.Kind)
		}
		time.Sleep(50 * time.Millisecond)
	}
	if err := r.driver(); err != nil {
		t.Fatalf("second driver: %v", err) // returns at once: the lock is held
	}
	if err := r.simple(func(e *Engine, now time.Time) { e.Stop(now) }); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the driver outlived the session")
	}
}

func TestTerminalArgv(t *testing.T) {
	only := func(bins ...string) func(string) bool {
		return func(b string) bool {
			for _, x := range bins {
				if x == b {
					return true
				}
			}
			return false
		}
	}
	w := Window{Class: "org.epitech.workstats", Title: "Work", Cols: 104, Rows: 38, Args: []string{"/bin/epitech", "work", "stats"}}
	got, err := TerminalArgv(only("ghostty", "foot"), w)
	want := []string{"ghostty", "--class=org.epitech.workstats", "--title=Work", "--window-width=104", "--window-height=38", "-e", "/bin/epitech", "work", "stats"}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("ghostty: %q %v", got, err)
	}
	t.Setenv("TERMINAL", "/usr/bin/foot")
	w.Fullscreen = true
	got, _ = TerminalArgv(only("ghostty", "foot"), w)
	want = []string{"foot", "--app-id=org.epitech.workstats", "--title=Work", "--window-size-chars=104x38", "--fullscreen", "/bin/epitech", "work", "stats"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("$TERMINAL first: %q", got)
	}
	t.Setenv("TERMINAL", "")
	got, _ = TerminalArgv(only("gnome-terminal"), w)
	if got[0] != "gnome-terminal" || got[len(got)-4] != "--" {
		t.Errorf("gnome-terminal: %q", got)
	}
	if _, err := terminalArgv(only("gnome-terminal"), w, true); err == nil {
		t.Error("gnome-terminal takes no class: Hyprland couldn't find its window")
	}
	if _, err := TerminalArgv(only(), w); err == nil {
		t.Error("no terminal: no error")
	}
}

func TestBarStatus(t *testing.T) {
	e := newLongFocusEngine(t)
	if line := BarLine(e, at(14, 0)); line != "" {
		t.Errorf("off: %q", line)
	}
	e.Start(at(14, 0), &Project{Name: "organized"}, "none")
	e.refreshSummary(at(14, 20))
	item := BarStatus(e, at(14, 20))
	if item.Text != barIcons[Focus]+" 30:00" || item.Class != "focus" || item.Alt != "focus" {
		t.Errorf("focus: %+v", item)
	}
	if !strings.Contains(item.Tooltip, "Focus 1 · organized") || !strings.Contains(item.Tooltip, "until 14:50") {
		t.Errorf("tooltip: %q", item.Tooltip)
	}
	if line := BarLine(e, at(14, 20)); !strings.HasPrefix(line, "Focus 30:00 · ") {
		t.Errorf("line: %q", line)
	}
	e.Tick(at(14, 50))
	e.refreshSummary(at(14, 52))
	if item := BarStatus(e, at(14, 52)); item.Class != "break" || item.Percentage <= 0 {
		t.Errorf("break: %+v", item)
	}
	var back BarItem
	if err := json.Unmarshal([]byte(barOutput(e, at(14, 52), true)), &back); err != nil || back.Text == "" {
		t.Errorf("waybar json: %v %+v", err, back)
	}
}

func TestMenuChoices(t *testing.T) {
	if got := MenuChoices(Off, false); !reflect.DeepEqual(got, []string{menuStart, menuOn, menuStats}) {
		t.Errorf("off: %q", got)
	}
	if got := MenuChoices(Focus, true); !reflect.DeepEqual(got, []string{menuPause, menuSkip, menuSwitch, menuArrange, menuStop, menuStats}) {
		t.Errorf("focus: %q", got)
	}
	if got := MenuChoices(Idle, false); got[0] != menuResume {
		t.Errorf("idle: %q", got)
	}
	if got := MenuChoices(LongBreak, false); got[0] != menuBack {
		t.Errorf("break: %q", got)
	}
}

func TestSetupWithoutOmarchy(t *testing.T) {
	noDesktop(t)
	plugin := fstest.MapFS{"manifest.json": {Data: []byte("{}")}}
	done, err := Setup(plugin, "", "the prompt\n")
	if err != nil || len(done) != 2 {
		t.Fatalf("setup: %q %v", done, err)
	}
	if _, err := os.Stat(PluginDir()); err == nil {
		t.Error("the Omarchy plugin was installed without Omarchy")
	}
	entry := mustRead(t, DesktopFile())
	for _, want := range []string{"Name=Work mode", " work stats --window\n", "Actions=toggle;skip;stop;", " work toggle\n"} {
		if !strings.Contains(entry, want) {
			t.Errorf("launcher entry lacks %q:\n%s", want, entry)
		}
	}
	if !Installed() {
		t.Error("Installed() false after Setup")
	}
	if done, err := Setup(plugin, "", "the prompt\n"); err != nil || len(done) != 0 {
		t.Errorf("second setup changed %q %v", done, err)
	}
	if err := Uninstall(); err != nil {
		t.Fatal(err)
	}
	if Installed() {
		t.Error("still installed after Uninstall")
	}
}

func TestDesktopEntryQuotesThePath(t *testing.T) {
	if got := desktopEntry("/home/a b/epitech"); !strings.Contains(got, `Exec="/home/a b/epitech" work stats --window`) {
		t.Errorf("%s", got)
	}
}

func TestOpenPlain(t *testing.T) {
	noDesktop(t)
	var ran [][]string
	o := &Opener{StateDir: t.TempDir(),
		Project: &Project{Name: "organized", Path: "/p/organized", Subject: "/p/subjects/organized.pdf"},
		Have:    func(b string) bool { return b == "kitty" || b == "spotify" },
		Spawn:   func(argv []string) error { ran = append(ran, argv); return nil },
		Running: func(string) bool { return false },
		Copy:    func(string) error { return nil }}
	o.OpenPlain(map[string]bool{"gemini": true}, true, false)
	var got []string
	for _, argv := range ran {
		got = append(got, argv[0]+" "+argv[len(argv)-1])
	}
	want := []string{"kitty " + filepath.Join(o.StateDir, "tabs", "1-nvim.sh"), "xdg-open /p/subjects/organized.pdf", "xdg-open " + geminiURL, "spotify spotify"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("opened %q, want %q", got, want)
	}
	ran = nil
	o.OpenPlain(map[string]bool{"pdf": false}, false, true)
	if len(ran) != 0 {
		t.Errorf("a switch from the project's terminal with the subject off opened %q", ran)
	}
}

func TestVersionAtLeast(t *testing.T) {
	for v, want := range map[string]bool{"0.57.2": true, "0.55.0": true, "0.54.3": false, "1.0": true, "0.41.2-b": false, "x": false} {
		if versionAtLeast(v, 0, 55) != want {
			t.Errorf("%s: want %v", v, want)
		}
	}
}

// During a break the finish time counts the rest of that break, not one
// more: 14:55 in the 14:50 break, 3h10 left, 50/10 with a long 20 every 3rd.
func TestFinishAtDuringABreak(t *testing.T) {
	e := newLongFocusEngine(t)
	e.Start(at(14, 0), nil, "none")
	e.Tick(at(14, 50))
	if got := e.finishAt(at(14, 55), 190*60); !got.Equal(at(18, 50)) {
		t.Errorf("finish at %s, want 18:50", got.Format("15:04"))
	}
}
