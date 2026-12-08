package work

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/cempack/epitech-toolkit/internal/ui"
)

const Usage = `epitech work: study sessions with a pomodoro and your screens laid out

  epitech work                 where you are: phase, today, the week
  epitech work start [project] start (or switch project) and lay out the windows
  epitech work stop            end the session
  epitech work toggle          start · pause · resume · end a break early
  epitech work skip            end this focus or break now
  epitech work layout [-n]     Hyprland: lay the windows out again for the screens plugged in now (-n: just show the plan)
  epitech work stats [--window] the dashboard: days, weeks, projects (--window: in a new terminal)
  epitech work menu            these commands in a picker (fuzzel, wofi, rofi…): bind it to a key
  epitech work install         Omarchy: the bar widget and menu · elsewhere: a launcher entry
  epitech work uninstall       remove them (your history and settings stay)
  epitech work break           the break screen (the driver opens it full screen at each break)

  start options: --no-layout (just the timer) · --subject <main|bootstrap|…>
  status options: --json (state.json) · --waybar (Waybar's JSON) · --line (one line: tmux, polybar)
                  --follow with --waybar or --line: keep printing
  config: ~/.config/epitech/work.json (goals per weekday, pomodoro lengths, apps)

  Omarchy's bar plays each phase's end, the break screen and the idle pause.
  Anywhere else epitech work starts a small driver with the session that
  does: a full-screen terminal at each break, the clock stopped while you're
  away (GNOME, KDE, swayidle, xprintidle). The bar calls tick, idle and active.
`

// Main runs `epitech work …` and returns the exit status.
func Main(args []string, stdout, stderr io.Writer) int {
	cmd := "status"
	if len(args) > 0 {
		cmd, args = args[0], args[1:]
	}
	// --help anywhere shows the help and does nothing: "stop --help" used to
	// end the session.
	for _, a := range args {
		if a == "-h" || a == "--help" || a == "-help" {
			fmt.Fprint(stdout, Usage)
			return 0
		}
	}
	if takesNoArgs[cmd] && len(args) > 0 {
		fmt.Fprintf(stderr, "epitech work %s: unexpected %q\n\n%s", cmd, args[0], Usage)
		return 2
	}
	r := &runner{paths: DefaultPaths(), out: stdout, err: stderr, now: time.Now,
		drive: os.Getenv("EPITECH_WORK_NO_DRIVER") == ""}
	var err error
	switch cmd {
	case "status", "st":
		err = r.status(args)
	case "menu":
		err = r.menu()
	case "driver":
		err = r.driver()
	case "break":
		err = r.breakScreen()
	case "start":
		err = r.start(args)
	case "stop":
		err = r.simple(func(e *Engine, now time.Time) { e.Stop(now) })
	case "toggle":
		err = r.toggle()
	case "pause":
		err = r.simple(func(e *Engine, now time.Time) { e.Pause(now) })
	case "resume":
		err = r.simple(func(e *Engine, now time.Time) { e.Resume(now) })
	case "skip":
		err = r.simple(func(e *Engine, now time.Time) { e.Skip(now) })
	case "tick":
		err = r.simple(func(e *Engine, now time.Time) { e.Tick(now) })
	case "idle":
		err = r.idle(args)
	case "active":
		err = r.simple(func(e *Engine, now time.Time) { e.Active(now) })
	case "layout":
		err = r.layout(args)
	case "stats":
		err = r.stats(args)
	case "install":
		err = r.install()
	case "uninstall":
		err = Uninstall()
		if err == nil {
			fmt.Fprintln(stdout, "Work mode removed (your history and settings stay).")
			// A session running under the plugin needs the driver now.
			if st, err := LoadState(r.paths); err == nil {
				r.ensureDriver(st)
			}
		}
	case "help", "-h", "--help":
		fmt.Fprint(stdout, Usage)
	default:
		fmt.Fprintf(stderr, "epitech work: unknown command %q\n\n%s", cmd, Usage)
		return 2
	}
	if err != nil {
		fmt.Fprintln(stderr, "epitech work:", err)
		notify("Work mode", err.Error())
		return 1
	}
	// Run from a key or a launcher, with no bar to show it: say where it's at.
	if f, ok := stdout.(*os.File); ok && f == os.Stdout && !ui.IsTerminal(f) && saysWhere[cmd] && !PluginDrives() {
		if e, err := Snapshot(r.paths, r.now()); err == nil {
			notify("Work mode", Where(e, r.now()))
		}
	}
	return 0
}

var takesNoArgs = map[string]bool{"stop": true, "toggle": true, "pause": true, "resume": true, "skip": true,
	"tick": true, "active": true, "menu": true, "driver": true, "break": true, "install": true, "uninstall": true}

// The commands that change the phase, after which a notification says where
// things are when nothing else shows it.
var saysWhere = map[string]bool{"start": true, "toggle": true, "pause": true, "resume": true, "skip": true}

// Where is the phase in a sentence: "Focus until 16:50 · organized".
func Where(e *Engine, now time.Time) string {
	ph := e.State.Phase
	s := phaseNames[ph.Kind]
	switch ph.Kind {
	case Focus, Break, LongBreak:
		if ph.EndsAt != nil {
			s += " until " + ph.EndsAt.Format("15:04")
		}
	case Paused, Idle:
		s += ", " + clock(ph.Remaining) + " of focus left"
	case Off:
		s = "No session"
	}
	if se := e.State.Session; se != nil && se.Project != nil {
		s += " · " + se.Project.Name
	}
	return s
}

// Assets are the files `epitech work install` puts in place: the plugin and
// menu block on Omarchy, the Gemini prompt everywhere. The toolkit binary
// embeds them and sets this at startup.
var Assets struct {
	Plugin    fs.FS
	MenuBlock string
	Prompt    string
}

func (r *runner) install() error {
	if Assets.Plugin == nil {
		return errors.New("this build of epitech has no work mode files")
	}
	done, err := Setup(Assets.Plugin, Assets.MenuBlock, Assets.Prompt)
	if err == nil && OnOmarchy() {
		// A state file from the start, for the plugin to watch.
		err = r.simple(func(e *Engine, now time.Time) {})
	}
	for _, d := range done {
		fmt.Fprintln(r.out, "  "+d)
	}
	if err == nil && len(done) == 0 {
		fmt.Fprintln(r.out, "  work mode is up to date")
	}
	if err == nil && len(done) > 0 && !OnOmarchy() {
		fmt.Fprint(r.out, `
  Start in a project with epitech work start, or from "Work mode" in your
  launcher. Bind epitech work menu (or toggle) to a key in your desktop's
  shortcuts. In a bar: epitech work status --waybar for Waybar's custom
  module (return-type json, interval 1), --line for tmux or polybar.
`)
	}
	return err
}

type runner struct {
	paths    Paths
	out, err io.Writer
	now      func() time.Time
	drive    bool // start the driver for a session (not in tests)
}

// locked runs fn with the state locked: the bar, a keybinding and a
// terminal may all run a command at once, and each reads, changes and
// writes the state.
func (r *runner) locked(fn func(e *Engine, now time.Time) error) error {
	e, err := r.change(fn)
	if err != nil {
		return err
	}
	// Outside the lock: a notification or the shell's summon can take
	// seconds, and the driver or the break screen may be waiting for it.
	r.ensureDriver(e.State)
	runEffects(e.Effects, e.Config)
	return nil
}

// change reads, changes and writes the state under the lock.
func (r *runner) change(fn func(e *Engine, now time.Time) error) (*Engine, error) {
	if err := os.MkdirAll(r.paths.StateDir, 0o755); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(r.paths.lockFile(), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		return nil, err
	}
	defer syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	e, err := Open(r.paths)
	if err != nil {
		return nil, err
	}
	now := r.now()
	if err := fn(e, now); err != nil {
		return nil, err
	}
	if err := e.Save(now); err != nil {
		return nil, err
	}
	// The plugin watches state.json, but only once it exists, and it
	// rechecks after its own commands only: tell it about this write.
	refreshPlugin()
	return e, nil
}

func (r *runner) simple(fn func(e *Engine, now time.Time)) error {
	return r.locked(func(e *Engine, now time.Time) error { fn(e, now); return nil })
}

func (r *runner) toggle() error {
	var startNow bool
	err := r.locked(func(e *Engine, now time.Time) error {
		e.settle(now)
		if e.State.Phase.Kind == Off {
			startNow = true
			return nil
		}
		e.Toggle(now, nil, "")
		return nil
	})
	if err != nil || !startNow {
		return err
	}
	return r.start(nil)
}

func (r *runner) idle(args []string) error {
	fs := flag.NewFlagSet("idle", flag.ContinueOnError)
	fs.SetOutput(r.err)
	since := fs.Int("since", -1, "seconds since the last input (default: idle_pause)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	return r.locked(func(e *Engine, now time.Time) error {
		ago := *since
		if ago < 0 {
			ago = e.Config.IdlePause
		}
		e.IdleSince(now, now.Add(-time.Duration(ago)*time.Second))
		return nil
	})
}

func (r *runner) start(args []string) error {
	fs := flag.NewFlagSet("start", flag.ContinueOnError)
	fs.SetOutput(r.err)
	noLayout := fs.Bool("no-layout", false, "only start the timer")
	kind := fs.String("subject", "", "which subject to open: main, bootstrap, kickoff…")
	if err := fs.Parse(reorder(args, map[string]bool{"--subject": true, "-subject": true})); err != nil {
		return err
	}
	query := strings.Join(fs.Args(), " ")

	// Read what's needed outside the lock: epi scans the whole folder.
	ctx := context.Background()
	list, listErr := ListProjects(ctx)
	st, err := LoadState(r.paths)
	if err != nil {
		return err
	}
	cfg, err := LoadConfig(r.paths)
	if err != nil {
		return err
	}
	last := st.LastProject
	if st.Session != nil && st.Session.Project != nil {
		last = st.Session.Project
	}
	if query != "" && listErr != nil {
		return listErr
	}
	cwd, _ := os.Getwd()
	picked, err := PickProject(list, query, cwd, last, st.LastAt)
	if err != nil {
		return err
	}
	var project *Project
	if picked != nil {
		subject := SubjectFor(picked, last)
		if *kind != "" {
			subject = ""
			for _, s := range picked.Subjects {
				if s.Kind == *kind || *kind == "main" && s.Kind == "" {
					subject = s.Path
				}
			}
			if subject == "" {
				return fmt.Errorf("%s has no %s subject", picked.Name, *kind)
			}
		}
		project = picked.ToProject(subject)
		project.Page, project.Pages = SubjectPages(subject)
	}

	var plan Plan
	var hypr Hypr = Hyprctl{}
	if !*noLayout && hyprlandLua() {
		if ms, err := hypr.Monitors(); err == nil {
			plan = PlanLayout(ms, cfg.Apps, project != nil && project.Subject != "")
		}
	}
	layout := plan.Layout
	if layout == "" {
		layout = "none"
	}
	// Whether a session already ran, decided under the lock: two starts at
	// once (a key and the dashboard) must not both open every window.
	switching := false
	if err := r.locked(func(e *Engine, now time.Time) error {
		switching = e.State.Session != nil && e.State.Session.Active
		e.Start(now, project, layout)
		return nil
	}); err != nil {
		return err
	}
	r.report(project, layout)
	if listErr != nil && !errors.Is(listErr, ErrOldEpi) {
		fmt.Fprintln(r.err, "epitech work:", listErr)
	}
	if *noLayout {
		return nil
	}
	o := NewOpener(r.paths.StateDir, project, cfg.PromptPath())
	if plan.Layout == "" {
		// No Hyprland to arrange windows: open them, the terminal unless
		// this runs in one in the project already.
		inProject := project != nil && within(cwd, project.Path)
		o.OpenPlain(cfg.Apps, !(ui.IsTerminal(os.Stdin) && (inProject || project == nil)), switching)
		if len(o.Notes) > 0 {
			notify("Work mode", strings.Join(o.Notes, "\n"))
		}
		return nil
	}
	err = o.Apply(ctx, plan)
	if len(o.Notes) > 0 {
		notify("Work mode", strings.Join(o.Notes, "\n"))
	}
	return err
}

// reorder moves flags in front of the words, so `start organized
// --no-layout` works like `start --no-layout organized`.
func reorder(args []string, takesValue map[string]bool) []string {
	var flags, words []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			words = append(words, args[i+1:]...)
			break
		}
		if strings.HasPrefix(a, "-") {
			flags = append(flags, a)
			if takesValue[a] && i+1 < len(args) {
				flags = append(flags, args[i+1])
				i++
			}
			continue
		}
		words = append(words, a)
	}
	return append(flags, words...)
}

func (r *runner) report(p *Project, layout string) {
	if p == nil {
		fmt.Fprintln(r.out, "Focus started (no Epitech project found).")
		return
	}
	line := "Focus on " + p.Name
	if p.Subject != "" {
		line += ", " + baseName(p.Subject)
		if p.Page > 0 {
			line += fmt.Sprintf(" from page %d", p.Page)
		}
	}
	if layout != "none" {
		line += " · " + layout + " layout"
	}
	fmt.Fprintln(r.out, line+".")
}

func (r *runner) layout(args []string) error {
	dry := len(args) > 0 && (args[0] == "--dry-run" || args[0] == "-n")
	if len(args) > 1 || len(args) == 1 && !dry {
		return fmt.Errorf("layout: unexpected %q (only -n)", args[len(args)-1])
	}
	st, err := LoadState(r.paths)
	if err != nil {
		return err
	}
	cfg, err := LoadConfig(r.paths)
	if err != nil {
		return err
	}
	if os.Getenv("HYPRLAND_INSTANCE_SIGNATURE") == "" {
		return errors.New("layout needs Hyprland")
	}
	var project *Project
	if st.Session != nil {
		project = st.Session.Project
	} else {
		project = st.LastProject
	}
	ms, err := Hyprctl{}.Monitors()
	if err != nil {
		return err
	}
	plan := PlanLayout(ms, cfg.Apps, project != nil && project.Subject != "")
	if dry {
		for _, m := range ms {
			fmt.Fprintf(r.out, "%-10s %4dx%-4d at %d,%d  workspaces %d-%d\n", m.Name, m.Width, m.Height, m.X, m.Y, m.Workspace(1), m.Workspace(10))
		}
		fmt.Fprintf(r.out, "\n%s layout:\n", plan.Layout)
		clients, _ := Hyprctl{}.Clients()
		o := NewOpener(r.paths.StateDir, project, cfg.PromptPath())
		claimed := map[string]Client{}
		for _, pl := range plan.Places {
			where := "launch"
			if c, ok := o.find(pl.App, clients, claimed); ok {
				claimed[pl.App] = c
				where = fmt.Sprintf("reuse %s %q (now on %d)", c.Class, c.Title, c.Workspace.ID)
			}
			full := ""
			if pl.Fullscreen {
				full = " fullscreen"
			}
			fmt.Fprintf(r.out, "  %-8s → %s workspace %d%s · %s\n", pl.App, pl.Monitor, pl.Workspace, full, where)
		}
		return nil
	}
	if st.Session != nil {
		if err := r.locked(func(e *Engine, now time.Time) error {
			if e.State.Session != nil {
				e.State.Session.Layout = plan.Layout
			}
			return nil
		}); err != nil {
			return err
		}
	}
	o := NewOpener(r.paths.StateDir, project, cfg.PromptPath())
	err = o.Apply(context.Background(), plan)
	if len(o.Notes) > 0 {
		notify("Work mode", strings.Join(o.Notes, "\n"))
	}
	fmt.Fprintf(r.out, "%s layout on %d screen(s).\n", plan.Layout, len(ms))
	return err
}

// runEffects shows what the engine asked for. They are best effort: a
// missing notifier or shell never fails the command.
// runEffects shows what the engine asked for: notifications, and the break
// screen, the plugin's overlay or else a full-screen terminal (which closes
// itself when the break ends).
func runEffects(effects []Effect, cfg Config) {
	plugin := len(effects) > 0 && PluginDrives()
	for _, eff := range effects {
		switch eff.Kind {
		case "notify":
			notify(eff.Title, eff.Body)
		case "break_screen":
			if plugin {
				payload, _ := json.Marshal(map[string]string{"screen": "break", "kind": eff.BreakKind, "ends_at": eff.EndsAt.Format(time.RFC3339)})
				quiet("omarchy-shell", "shell", "summon", "epitech.work", string(payload))
			} else if cfg.BreakScreen {
				openWindow(Window{Class: "org.epitech.workbreak", Title: "Break", Fullscreen: true}, "break")
			}
		case "close_break_screen":
			if plugin {
				quiet("omarchy-shell", "shell", "hide", "epitech.work")
			}
		}
	}
}

func notify(title, body string) {
	if _, err := exec.LookPath("omarchy-notification-send"); err == nil {
		quiet("omarchy-notification-send", "--app-name", "Work mode", "-g", "󰔟", title, body)
		return
	}
	quiet("notify-send", "-a", "Work mode", title, body)
}

func quiet(name string, args ...string) {
	if _, err := exec.LookPath(name); err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = exec.CommandContext(ctx, name, args...).Run()
}

func baseName(p string) string {
	if i := strings.LastIndexByte(p, '/'); i >= 0 {
		return p[i+1:]
	}
	return p
}

// refreshPlugin tells the bar plugin to reread state.json. The state is
// already written, so nothing waits for it: the shell's IPC takes ~40 ms,
// which every command (and the bar's own ticks) used to wait out.
func refreshPlugin() {
	if _, err := os.Stat(PluginDir()); err != nil {
		return
	}
	path, err := exec.LookPath("omarchy-shell")
	if err != nil {
		return
	}
	cmd := exec.Command(path, "epitech.work", "refresh")
	if cmd.Start() == nil {
		cmd.Process.Release()
	}
}

// within says whether dir is root or inside it.
func within(dir, root string) bool {
	rel, err := filepath.Rel(root, dir)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, "../")
}

// hyprlandLua: a Hyprland that takes Lua dispatches (0.55 on), which the
// layouts use. An older one gets the windows opened, not arranged.
func hyprlandLua() bool {
	if os.Getenv("HYPRLAND_INSTANCE_SIGNATURE") == "" {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "hyprctl", "version", "-j").Output()
	if err != nil {
		return false
	}
	var v struct{ Version, Tag string }
	if json.Unmarshal(out, &v) != nil {
		return false
	}
	return versionAtLeast(strings.TrimPrefix(cmpOr(v.Version, v.Tag), "v"), 0, 55)
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func versionAtLeast(v string, major, minor int) bool {
	parts := strings.SplitN(v, ".", 3)
	if len(parts) < 2 {
		return false
	}
	ma, err1 := strconv.Atoi(parts[0])
	mi, err2 := strconv.Atoi(strings.TrimLeftFunc(parts[1], func(r rune) bool { return r < '0' || r > '9' }))
	if err1 != nil || err2 != nil {
		return false
	}
	return ma > major || ma == major && mi >= minor
}
