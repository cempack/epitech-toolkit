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
	tmpN         int
	tmpMu        sync.Mutex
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
		{Name: "epitech.nvim", Run: stepNvim},
		{Name: "vs code", Run: stepVSCode},
		{Name: "epi", Run: stepEpi},
		{Name: "neovim", When: hasUserNeovim, Run: stepUserNeovim},
		{Name: "criterion", Run: stepCriterion},
		{Name: "teams", Run: stepTeams},
		{Name: "packages", Run: stepPackages},
		{Name: "timer", Run: stepTimer},
	}
}

// Run upgrades (or checks) everything and returns the exit status: 0 when
// nothing failed, 1 otherwise.
func Run(ctx context.Context, opts Options, out *os.File) int {
	board := ui.NewBoard(out, ui.Rows, opts.Plain)
	return RunOn(ctx, opts, board, Steps())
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

func summary(board *ui.Board, opts Options, names []string, results []Outcome, took time.Duration, cancelled bool) int {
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
			fmt.Fprintf(w, "%d update(s) available: run epitech-upgrade.\n", counts[ui.Available])
		default:
			io.WriteString(w, "All Epitech tooling up to date.\n")
		}
		return 0
	}
	var parts []string
	if n := counts[ui.Updated]; n > 0 {
		parts = append(parts, fmt.Sprintf("%d updated", n))
	}
	if n := counts[ui.Warn]; n > 0 {
		parts = append(parts, fmt.Sprintf("%d to look at", n))
	}
	parts = append(parts, ui.Duration(took))
	tail := strings.Join(parts, " · ")
	io.WriteString(w, "\n")
	switch {
	case cancelled:
		fmt.Fprintln(w, th.Verdict(ui.Warn, "Cancelled", "nothing half-installed: unfinished steps kept the old version"))
		return 130
	case len(failures) > 0:
		fmt.Fprintln(w, th.Verdict(ui.Fail, fmt.Sprintf("%d step(s) failed", len(failures)), tail))
		fmt.Fprintln(w, "   "+th.Muted.Render("each failed step kept its previous version; the reason and the fix are above"))
		fmt.Fprintln(w)
		return 1
	case opts.Check && counts[ui.Available] > 0:
		fmt.Fprintln(w, th.Verdict(ui.Available, fmt.Sprintf("%d update(s) available", counts[ui.Available]), tail))
		fmt.Fprintln(w, "   "+th.Muted.Render("install them: ")+th.Accent.Render("epitech upgrade"))
	default:
		fmt.Fprintln(w, th.Verdict(ui.OK, "All Epitech tooling up to date", tail))
	}
	fmt.Fprintln(w)
	return 0
}
