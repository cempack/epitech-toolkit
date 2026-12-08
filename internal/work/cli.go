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
	"strings"
	"syscall"
	"time"
)

const Usage = `epitech work: study sessions with a pomodoro and your screens laid out

  epitech work                 where you are: phase, today, the week
  epitech work start [project] start (or switch project) and lay out the windows
  epitech work stop            end the session
  epitech work toggle          start · pause · resume · end a break early
  epitech work skip            end this focus or break now
  epitech work layout [-n]     lay the windows out again for the screens plugged in now (-n: just show the plan)
  epitech work stats           the dashboard: days, weeks, projects
  epitech work tick            play what came due (the bar does this on its own)
  epitech work idle | active   no input for a while / input again (from the bar)

  start options: --no-layout (just the timer) · --subject <main|bootstrap|…>
  config: ~/.config/epitech/work.json (goals per weekday, pomodoro lengths, apps)
`

// Main runs `epitech work …` and returns the exit status.
func Main(args []string, stdout, stderr io.Writer) int {
	cmd := "status"
	if len(args) > 0 {
		cmd, args = args[0], args[1:]
	}
	r := &runner{paths: DefaultPaths(), out: stdout, err: stderr, now: time.Now}
	var err error
	switch cmd {
	case "status", "st":
		err = r.status(args)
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
			fmt.Fprintln(stdout, "Work mode removed from Omarchy (your history and settings stay).")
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
	return 0
}

// Assets are the files `epitech work install` puts into Omarchy; the
// toolkit binary embeds them and sets this at startup.
var Assets struct {
	Plugin    fs.FS
	MenuBlock string
	Prompt    string
}

func (r *runner) install() error {
	if !OnOmarchy() {
		return errors.New("work mode needs Omarchy (omarchy.org): it drives its bar, menu and launchers")
	}
	if Assets.Plugin == nil {
		return errors.New("this build of epitech has no work mode files")
	}
	done, err := Install(Assets.Plugin, Assets.MenuBlock, Assets.Prompt)
	if err == nil {
		// A state file from the start, for the plugin to watch.
		err = r.simple(func(e *Engine, now time.Time) {})
	}
	for _, d := range done {
		fmt.Fprintln(r.out, "  "+d)
	}
	if err == nil && len(done) == 0 {
		fmt.Fprintln(r.out, "  work mode is up to date")
	}
	return err
}

type runner struct {
	paths    Paths
	out, err io.Writer
	now      func() time.Time
}

// locked runs fn with the state locked: the bar, a keybinding and a
// terminal may all run a command at once, and each reads, changes and
// writes the state.
func (r *runner) locked(fn func(e *Engine, now time.Time) error) error {
	if err := os.MkdirAll(r.paths.StateDir, 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(r.paths.lockFile(), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	defer syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	e, err := Open(r.paths)
	if err != nil {
		return err
	}
	now := r.now()
	if err := fn(e, now); err != nil {
		return err
	}
	if err := e.Save(now); err != nil {
		return err
	}
	// The plugin watches state.json, but only once it exists, and it
	// rechecks after its own commands only: tell it about this write.
	refreshPlugin()
	runEffects(e.Effects)
	return nil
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
	if !*noLayout && os.Getenv("HYPRLAND_INSTANCE_SIGNATURE") != "" {
		if ms, err := hypr.Monitors(); err == nil {
			plan = PlanLayout(ms, cfg.Apps, project != nil && project.Subject != "")
		}
	}
	layout := plan.Layout
	if layout == "" {
		layout = "none"
	}
	if err := r.locked(func(e *Engine, now time.Time) error {
		e.Start(now, project, layout)
		return nil
	}); err != nil {
		return err
	}
	r.report(project, layout)
	if listErr != nil && !errors.Is(listErr, ErrOldEpi) {
		fmt.Fprintln(r.err, "epitech work:", listErr)
	}
	if plan.Layout == "" {
		return nil
	}
	o := NewOpener(r.paths.StateDir, project, cfg.PromptPath())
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
func runEffects(effects []Effect) {
	for _, eff := range effects {
		switch eff.Kind {
		case "notify":
			notify(eff.Title, eff.Body)
		case "break_screen":
			payload, _ := json.Marshal(map[string]string{"screen": "break", "kind": eff.BreakKind, "ends_at": eff.EndsAt.Format(time.RFC3339)})
			quiet("omarchy-shell", "shell", "summon", "epitech.work", string(payload))
		case "close_break_screen":
			quiet("omarchy-shell", "shell", "hide", "epitech.work")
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
