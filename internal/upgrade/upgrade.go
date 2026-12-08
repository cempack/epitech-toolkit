// Package upgrade keeps the Epitech tooling current: epiclang and Banana
// from Epitech's PPA, the Emacs and Vim configs, epitech.nvim, the VS Code
// extension, epi, this toolkit itself, and reports on what the package
// manager owns. Independent steps run at the same time; every replacement is
// written beside the old file, checked, then renamed over it.
package upgrade

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/cempack/epitech-toolkit/internal/buildinfo"
	"github.com/cempack/epitech-toolkit/internal/env"
	"github.com/cempack/epitech-toolkit/internal/netx"
	"github.com/cempack/epitech-toolkit/internal/sys"
	"github.com/cempack/epitech-toolkit/internal/ui"
)

// Options are the command line's.
type Options struct {
	Check bool // report only
	Force bool // reinstall even when up to date
	Plain bool // no live table
	Jobs  int  // steps at once
}

// Env is what every step shares during a run.
type Env struct {
	P      env.Paths
	OS     env.OS
	Check  bool
	Force  bool
	Net    *netx.Client
	Tmp    string
	Series string // Ubuntu release codename

	// epiclangMu serialises installing and checking epiclang and the
	// Banana plugin: each check runs epiclang, which loads the plugin.
	epiclangMu sync.Mutex
	// epiclangDone is closed once the epiclang step is over: Banana is
	// checked with the epiclang this run leaves, not one half installed.
	epiclangDone chan struct{}
	epiclangOnce sync.Once
	// selfDone is closed once the epitech step is over: the work step runs
	// the epitech on disk, which must be the one this run leaves.
	selfDone chan struct{}
	selfOnce sync.Once
	// neovimDone is closed once the neovim step is over: it swaps the
	// directory the nvim that the epitech.nvim step runs lives in.
	neovimDone chan struct{}
	neovimOnce sync.Once
	tmpN     int
	tmpMu    sync.Mutex
}

// TempDir is a fresh directory inside the run's temporary directory.
func (e *Env) TempDir(name string) (string, error) {
	e.tmpMu.Lock()
	e.tmpN++
	n := e.tmpN
	e.tmpMu.Unlock()
	dir := fmt.Sprintf("%s/%s-%d", e.Tmp, name, n)
	return dir, os.MkdirAll(dir, 0o755)
}

// Outcome is a step's result.
type Outcome struct {
	Mark    ui.Mark
	Text    string
	Notes   []string
	Fix     string
	Failure string // the reason in the FAILURES line
}

func ok(format string, args ...any) Outcome {
	return Outcome{Mark: ui.OK, Text: fmt.Sprintf(format, args...)}
}

func skip(format string, args ...any) Outcome {
	return Outcome{Mark: ui.Skip, Text: fmt.Sprintf(format, args...)}
}

func info(format string, args ...any) Outcome {
	return Outcome{Mark: ui.Info, Text: fmt.Sprintf(format, args...)}
}

func warn(fix string, format string, args ...any) Outcome {
	return Outcome{Mark: ui.Warn, Text: fmt.Sprintf(format, args...), Fix: fix}
}

func fail(reason, fix string, err error) Outcome {
	o := Outcome{Mark: ui.Fail, Text: reason, Failure: reason, Fix: fix}
	if err != nil {
		o.Notes = append(o.Notes, oneLine(err.Error()))
	}
	return o
}

func updated(before, after string) Outcome {
	if before == "" {
		return Outcome{Mark: ui.Updated, Text: "installed " + after}
	}
	if before == after {
		return Outcome{Mark: ui.Updated, Text: "reinstalled " + after}
	}
	return Outcome{Mark: ui.Updated, Text: before + " → " + after}
}

func available(before, after string) Outcome {
	if before == "" {
		before = "not installed"
	}
	return Outcome{Mark: ui.Available, Text: before + " → " + after + " available"}
}

func oneLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i] + " …"
	}
	if len(s) > 160 {
		s = s[:157] + "…"
	}
	return s
}

// Step is one thing the upgrader keeps current.
type Step struct {
	Name string
	// When reports whether the step applies on this machine (nil: always).
	When func(e *Env) bool
	Run  func(ctx context.Context, e *Env, t *ui.Task) Outcome
}

// Steps are the upgrade's steps, in the order they're shown.
func Steps() []Step {
	return []Step{
		{Name: "epitech", Run: stepSelf},
		{Name: "epiclang", Run: stepEpiclang},
		{Name: "banana", Run: stepBanana},
		{Name: "emacs config", Run: stepEmacs},
		{Name: "vim config", Run: stepVim},
		// Before epitech.nvim, which waits for it: with one job at a time,
		// a step must never wait for one further down.
		{Name: "neovim", When: hasUserNeovim, Run: stepUserNeovim},
		{Name: "epitech.nvim", Run: stepNvim},
		{Name: "vs code", Run: stepVSCode},
		{Name: "epi", Run: stepEpi},
		{Name: "criterion", Run: stepCriterion},
		{Name: "teams", Run: stepTeams},
		{Name: "packages", Run: stepPackages},
		{Name: "work mode", When: workInstalled, Run: stepWork},
		{Name: "timer", Run: stepTimer},
	}
}

// Run upgrades (or checks) everything and returns the exit status: 0 when
// nothing failed, 1 otherwise.
func Run(ctx context.Context, opts Options, out *os.File) int {
	board := ui.NewBoard(out, ui.Rows, opts.Plain)
	code := RunOn(ctx, opts, board, Steps())
	// The weekly timer has no terminal to show a failure on: a desktop
	// notification says so, and its button opens the upgrade in a window.
	if code == 1 && os.Getenv("INVOCATION_ID") != "" && !opts.Check {
		notifyFailure(ctx)
	}
	return code
}

// notifyFailure runs notify-send in a transient unit of its own: it waits
// for the click, and the timer's unit ends without killing it.
func notifyFailure(ctx context.Context) {
	if !sys.Has("notify-send") || !sys.Has("systemd-run") {
		return
	}
	self, err := os.Executable()
	if err != nil {
		return
	}
	script := `a=$(notify-send --app-name=epitech --urgency=normal --wait --action=open=Open ` +
		`"Epitech upgrade" "A step failed and kept its previous version.") && [ "$a" = open ] && exec "$0" upgrade --window`
	sys.Quick(ctx, 10*time.Second, "systemd-run", "--user", "--collect", "--quiet", "/bin/sh", "-c", script, self)
}

// RunOn runs steps on a board (tests use a plain one).
func RunOn(ctx context.Context, opts Options, board *ui.Board, steps []Step) int {
	p := env.Current()
	env.EnsureLocalBinOnPath(p)
	tmp, err := os.MkdirTemp("", "epitech-upgrade-")
	if err != nil {
		fmt.Fprintf(board.Out, "epitech upgrade: no temporary directory: %v\n", err)
		return 1
	}
	defer os.RemoveAll(tmp)
	e := &Env{P: p, OS: env.DetectOS(), Check: opts.Check, Force: opts.Force, Net: netx.New(), Tmp: tmp, Series: env.UbuntuSeries()}

	th := board.Theme
	for _, s := range steps {
		if s.Name == "epiclang" {
			e.epiclangDone = make(chan struct{})
		}
		if s.Name == "epitech" {
			e.selfDone = make(chan struct{})
		}
	}
	mode := "upgrade"
	detail := buildinfo.Version
	if buildinfo.Version != "dev" {
		detail = "v" + detail
	}
	switch {
	case opts.Check:
		detail += " · check only"
	case opts.Force:
		detail += " · reinstalling everything"
	}
	if board.Live {
		fmt.Fprintf(board.Out, "\n %s\n\n", th.Header(mode, detail))
	} else {
		fmt.Fprintf(board.Out, "%s (%s)\n", th.Header(mode, ""), detail)
	}

	type job struct {
		step Step
		task *ui.Task
	}
	var jobs []job
	for _, s := range steps {
		if s.When != nil && !s.When(e) {
			continue
		}
		if s.Name == "neovim" {
			e.neovimDone = make(chan struct{})
		}
		jobs = append(jobs, job{s, board.Add("", s.Name)})
	}
	board.Durations = true
	results := make([]Outcome, len(jobs))
	limit := opts.Jobs
	if limit <= 0 {
		limit = 8
	}
	start := time.Now()
	_ = board.Run(ctx, func(ctx context.Context) error {
		g := new(errgroup.Group)
		g.SetLimit(limit)
		for i, j := range jobs {
			g.Go(func() error {
				if ctx.Err() != nil {
					results[i] = skip("cancelled")
					j.task.Done(ui.Line{Mark: ui.Skip, Text: "cancelled"})
					return nil
				}
				j.task.Start("checking…")
				o := safeRun(ctx, e, j.step, j.task)
				if ctx.Err() != nil && o.Mark == ui.Fail {
					o = Outcome{Mark: ui.Skip, Text: "cancelled"}
				}
				results[i] = o
				j.task.Done(ui.Line{Mark: o.Mark, Text: o.Text, Notes: o.Notes, Fix: o.Fix})
				return nil
			})
		}
		return g.Wait()
	})
	return summary(board, opts, jobsNames(jobs, func(j job) string { return j.step.Name }), results, time.Since(start), ctx.Err() != nil)
}

func safeRun(ctx context.Context, e *Env, s Step, t *ui.Task) (o Outcome) {
	defer func() {
		if r := recover(); r != nil {
			o = fail("internal error", "report it: https://github.com/"+buildinfo.Repo+"/issues", fmt.Errorf("%v", r))
		}
	}()
	return s.Run(ctx, e, t)
}

func jobsNames[T any](jobs []T, name func(T) string) []string {
	out := make([]string, len(jobs))
	for i, j := range jobs {
		out[i] = name(j)
	}
	return out
}

func summary(board *ui.Board, opts Options, names []string, results []Outcome, elapsed time.Duration, cancelled bool) int {
	th := board.Theme
	var failures []string
	counts := map[ui.Mark]int{}
	for i, r := range results {
		counts[r.Mark]++
		if r.Mark == ui.Fail {
			failures = append(failures, names[i]+" ("+r.Failure+")")
		}
	}
	w := board.Out
	if !board.Live {
		io.WriteString(w, "\n")
		switch {
		case cancelled:
			io.WriteString(w, "Cancelled.\n")
			return 130
		case len(failures) > 0:
			fmt.Fprintf(w, "FAILURES: %s\n", strings.Join(failures, ", "))
			return 1
		case opts.Check && counts[ui.Available] > 0:
			fmt.Fprintf(w, "%s available: run epitech upgrade.\n", ui.Count(counts[ui.Available], "update"))
		default:
			io.WriteString(w, "All Epitech tooling up to date.\n")
		}
		return 0
	}
	width := ui.PanelWidth(ui.Width(os.Stdout))
	if f, ok := w.(*os.File); ok {
		width = ui.PanelWidth(ui.Width(f))
	}
	ok := counts[ui.OK] + counts[ui.Skip] + counts[ui.Info]
	stats := []ui.Stat{{N: ok, Label: "up to date", Mark: ui.OK}, {N: counts[ui.Updated], Label: "updated", Mark: ui.Updated}}
	if opts.Check {
		stats = append(stats, ui.Stat{N: counts[ui.Available], Label: "available", Mark: ui.Available})
	}
	stats = append(stats, ui.Stat{N: counts[ui.Warn], Label: "to look at", Mark: ui.Warn}, ui.Stat{N: len(failures), Label: "failed", Mark: ui.Fail})
	took := ui.Duration(elapsed)
	code := 0
	var card string
	switch {
	case cancelled:
		card = th.Summary(ui.Warn, "Cancelled: nothing is half-installed", stats,
			[]string{"epitech upgrade"}, took, width)
		code = 130
	case len(failures) > 0:
		card = th.Summary(ui.Fail, ui.Count(len(failures), "step")+" failed, each kept its previous version", stats,
			[]string{"the reason and the fix are in its row above", "epitech doctor"}, took, width)
		code = 1
	case opts.Check && counts[ui.Available] > 0:
		card = th.Summary(ui.Available, ui.Count(counts[ui.Available], "update")+" available", stats,
			[]string{"epitech upgrade"}, took, width)
	case counts[ui.Updated] > 0:
		card = th.Summary(ui.OK, "Epitech tooling updated", stats, nil, took, width)
	default:
		card = th.Summary(ui.OK, "All Epitech tooling up to date", stats, nil, took, width)
	}
	fmt.Fprintln(w)
	fmt.Fprintln(w, card)
	fmt.Fprintln(w)
	return code
}

// ScreenSize is the size in cells of what an upgrade draws on a terminal:
// the header, the steps' panel, the summary card, with room for a few
// notes and fixes.
func ScreenSize() (cols, rows int) {
	return ui.PanelWidth(1000) + 4, 2 + len(Steps()) + 2 + 1 + 9 + 6
}
