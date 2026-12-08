// Package install is the user-space part of the installation, run by
// install.sh once sudo and the package manager have done theirs: the
// binary and its command names in ~/.local/bin, the epitech-emacs
// launcher, the weekly timer, then a full upgrade.
package install

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	toolkit "github.com/cempack/epitech-toolkit"
	"github.com/cempack/epitech-toolkit/internal/buildinfo"
	"github.com/cempack/epitech-toolkit/internal/env"
	"github.com/cempack/epitech-toolkit/internal/fsx"
	"github.com/cempack/epitech-toolkit/internal/sys"
	"github.com/cempack/epitech-toolkit/internal/ui"
	"github.com/cempack/epitech-toolkit/internal/upgrade"
	"github.com/cempack/epitech-toolkit/internal/work"
)

// Options are the command line's.
type Options struct {
	NoUpgrade bool
	Plain     bool
}

const emacsLauncher = `#!/usr/bin/env bash
# Epitech emacs launcher: start emacs with the Epitech configuration loaded.
exec emacs -L "$HOME/.emacs.d/lisp" -l site-start.d/epitech-init.el "$@"
`

// Run installs, then upgrades with --force unless told not to.
func Run(ctx context.Context, opts Options, out *os.File) int {
	p := env.Current()
	board := ui.NewBoard(out, ui.Sections, opts.Plain)
	th := board.Theme
	if board.Live {
		fmt.Fprintf(out, "\n %s\n", th.Header("install", p.Tilde(p.Bin)))
	} else {
		fmt.Fprintln(out, th.Header("install", ""))
	}
	failed := 0
	tasks := []struct {
		label string
		run   func(ctx context.Context) ui.Line
	}{
		{"epitech", func(ctx context.Context) ui.Line { return installBinary(p) }},
		{"epitech-emacs", func(ctx context.Context) ui.Line { return installLauncher(p) }},
		{"the weekly timer", func(ctx context.Context) ui.Line { return installTimer(ctx, p) }},
		{"teams-for-linux", func(ctx context.Context) ui.Line { return linkTeams(p) }},
		{"work mode", func(ctx context.Context) ui.Line { return installWork() }},
		{"old command names", func(ctx context.Context) ui.Line { return removeOldNames(p) }},
	}
	var ts []*ui.Task
	for _, t := range tasks {
		ts = append(ts, board.Add("Commands", t.label))
	}
	_ = board.Run(ctx, func(ctx context.Context) error {
		for i, t := range tasks {
			ts[i].Start("")
			l := t.run(ctx)
			if l.Mark == ui.Fail {
				failed++
			}
			ts[i].Done(l)
		}
		return nil
	})
	if failed > 0 {
		fmt.Fprintln(out)
		fmt.Fprintln(out, th.Verdict(ui.Fail, fmt.Sprintf("%d thing(s) failed", failed), "see above"))
		return 1
	}
	if opts.NoUpgrade {
		return 0
	}
	fmt.Fprintln(out)
	return upgrade.Run(ctx, upgrade.Options{Force: true, Plain: opts.Plain}, out)
}

func installBinary(p env.Paths) ui.Line {
	target := filepath.Join(p.Bin, "epitech")
	self, err := os.Executable()
	if err != nil {
		return ui.Line{Mark: ui.Fail, Text: "can't find the running binary: " + err.Error()}
	}
	selfReal, _ := filepath.EvalSymlinks(self)
	targetReal, _ := filepath.EvalSymlinks(target)
	if targetReal != "" && selfReal != targetReal {
		// Never downgrade: an older epitech elsewhere running install keeps
		// the newer one in ~/.local/bin.
		if have := upgrade.InstalledToolkit(context.Background(), target); have != "" && upgrade.CompareToolkit(have, buildinfo.Version) > 0 {
			return ui.Line{Mark: ui.OK, Text: "epitech " + have + " in " + p.Tilde(p.Bin) + " (newer than this " + buildinfo.Version + ": kept)"}
		}
	}
	if selfReal != targetReal || targetReal == "" {
		data, err := os.ReadFile(self)
		if err != nil {
			return ui.Line{Mark: ui.Fail, Text: "can't read the running binary: " + err.Error()}
		}
		if err := fsx.WriteAtomic(target, data, 0o755); err != nil {
			return ui.Line{Mark: ui.Fail, Text: "can't install " + p.Tilde(target) + ": " + err.Error()}
		}
	}
	return ui.Line{Mark: ui.OK, Text: "epitech in " + p.Tilde(p.Bin)}
}

func installLauncher(p env.Paths) ui.Line {
	path := filepath.Join(p.Bin, "epitech-emacs")
	if err := fsx.WriteAtomic(path, []byte(emacsLauncher), 0o755); err != nil {
		return ui.Line{Mark: ui.Fail, Text: "can't write epitech-emacs: " + err.Error()}
	}
	return ui.Line{Mark: ui.OK, Text: "epitech-emacs launcher installed"}
}

func installTimer(ctx context.Context, p env.Paths) ui.Line {
	dir := upgrade.UnitDir(p)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return ui.Line{Mark: ui.Fail, Text: "can't create " + p.Tilde(dir) + ": " + err.Error()}
	}
	for name, data := range map[string][]byte{"epitech-upgrade.service": toolkit.UpgradeService, "epitech-upgrade.timer": toolkit.UpgradeTimer} {
		if err := fsx.WriteAtomic(filepath.Join(dir, name), data, 0o644); err != nil {
			return ui.Line{Mark: ui.Fail, Text: "can't write " + name + ": " + err.Error()}
		}
	}
	if !sys.Has("systemctl") {
		return ui.Line{Mark: ui.Warn, Text: "no systemctl: run epitech upgrade yourself now and then"}
	}
	if os.Getenv("XDG_RUNTIME_DIR") == "" {
		os.Setenv("XDG_RUNTIME_DIR", fmt.Sprintf("/run/user/%d", os.Getuid()))
	}
	r1 := sys.Quick(ctx, 30*time.Second, "systemctl", "--user", "daemon-reload")
	r2 := sys.Quick(ctx, 30*time.Second, "systemctl", "--user", "enable", "--now", "epitech-upgrade.timer")
	if !r1.OK() || !r2.OK() {
		return ui.Line{Mark: ui.Warn, Text: "could not enable the weekly timer: run epitech upgrade yourself now and then",
			Fix: "systemctl --user enable --now epitech-upgrade.timer"}
	}
	return ui.Line{Mark: ui.OK, Text: "weekly timer enabled (systemctl --user list-timers)"}
}

func linkTeams(p env.Paths) ui.Line {
	const teams = "/opt/teams-for-linux/teams-for-linux"
	if _, err := os.Stat(teams); err != nil {
		return ui.Line{Mark: ui.Skip, Text: "/opt/teams-for-linux not found: Teams not linked"}
	}
	if err := fsx.SymlinkAtomic(teams, filepath.Join(p.Bin, "teams-for-linux")); err != nil {
		return ui.Line{Mark: ui.Warn, Text: "could not link teams-for-linux: " + err.Error()}
	}
	return ui.Line{Mark: ui.OK, Text: "teams-for-linux linked on PATH"}
}

// installWork sets work mode up for this desktop: Omarchy's bar widget and
// menu entries there, a launcher entry anywhere else.
func installWork() ui.Line {
	done, err := work.Setup(work.Assets.Plugin, work.Assets.MenuBlock, work.Assets.Prompt)
	if err != nil {
		return ui.Line{Mark: ui.Fail, Text: "work mode: " + err.Error(), Fix: "epitech work install"}
	}
	if len(done) == 0 {
		return ui.Line{Mark: ui.OK, Text: "work mode up to date"}
	}
	return ui.Line{Mark: ui.Updated, Text: "work mode installed: epitech work start", Notes: done}
}

// removeOldNames deletes the epitech-upgrade, -doctor, -predeliver and -mem
// commands of older installs. It runs after the timer task, which points the
// timer at `epitech upgrade`, so epitech-upgrade can go too.
func removeOldNames(p env.Paths) ui.Line {
	removed, err := upgrade.RemoveOldCommands(p.Bin, upgrade.UnitDir(p))
	if err != nil {
		return ui.Line{Mark: ui.Warn, Text: "could not remove the old command names: " + err.Error()}
	}
	if len(removed) == 0 {
		return ui.Line{Mark: ui.OK, Text: "none left"}
	}
	return ui.Line{Mark: ui.Updated, Text: "removed " + strings.Join(removed, ", ") + ": it's epitech <command> now"}
}
