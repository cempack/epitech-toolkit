package upgrade

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"

	toolkit "github.com/cempack/epitech-toolkit"
	"github.com/cempack/epitech-toolkit/internal/env"
	"github.com/cempack/epitech-toolkit/internal/fsx"
	"github.com/cempack/epitech-toolkit/internal/sys"
	"github.com/cempack/epitech-toolkit/internal/ui"
)

func pacmanVersion(ctx context.Context, pkg string) string {
	if !sys.Has("pacman") {
		return ""
	}
	r := sys.Quick(ctx, 10*time.Second, "pacman", "-Q", pkg)
	if f := strings.Fields(r.Stdout); r.OK() && len(f) == 2 {
		return f[1]
	}
	return ""
}

// stepCriterion reports on Criterion, which the package manager owns.
func stepCriterion(ctx context.Context, e *Env, t *ui.Task) Outcome {
	if sys.AptInstalled(ctx, "epitech-criterion") || sys.AptInstalled(ctx, "libcriterion-dev") {
		return ok("from apt: sudo apt upgrade updates it")
	}
	full := pacmanVersion(ctx, "criterion")
	if full == "" {
		return warn(installFix(e, "criterion", "libcriterion-dev"), "not installed")
	}
	installed, _, _ := strings.Cut(full, "-")
	t.Progress("asking GitHub…")
	tag, err := e.Net.LatestTag(ctx, "Snaipe/Criterion")
	if err != nil {
		return info("installed %s (could not check the latest release)", installed)
	}
	latest := strings.TrimPrefix(tag, "v")
	if latest == installed {
		return ok("up to date · %s (pacman)", installed)
	}
	return Outcome{Mark: ui.Info, Text: "installed " + installed + ", latest " + latest, Fix: "yay -Syu"}
}

// stepTeams reports on teams-for-linux, which the package manager owns.
func stepTeams(ctx context.Context, e *Env, t *ui.Task) Outcome {
	if sys.AptInstalled(ctx, "teams-for-linux") {
		installed := sys.AptVersion(ctx, "teams-for-linux")
		tag, err := e.Net.LatestTag(ctx, "IsmaelMartinez/teams-for-linux")
		latest := strings.TrimPrefix(tag, "v")
		if err != nil || latest == installed {
			return ok("installed · %s (apt)", installed)
		}
		return Outcome{Mark: ui.Info, Text: "installed " + installed + ", latest " + latest, Fix: "re-run install.sh"}
	}
	full := pacmanVersion(ctx, "teams-for-linux-bin")
	if full == "" {
		return warn("re-run install.sh", "not installed")
	}
	if sys.Has("yay") {
		t.Progress("asking the AUR…")
		r := sys.Quick(ctx, 60*time.Second, "yay", "-Qua")
		if strings.Contains(strings.ToLower(r.Stdout), "teams-for-linux") {
			return Outcome{Mark: ui.Info, Text: "update available (" + full + ")", Fix: "yay -Syu"}
		}
	}
	return ok("up to date · %s (yay)", full)
}

// stepPackages says which packages install.sh adds now that aren't
// installed. It never uses sudo: it gives the command.
func stepPackages(ctx context.Context, e *Env, t *ui.Task) Outcome {
	if e.OS != env.Arch && e.OS != env.Ubuntu {
		return skip("not Arch or Ubuntu: install the packages yourself (see the README)")
	}
	pkgs := sys.Packages(e.OS, e.Series)
	missing, err := sys.Missing(ctx, e.OS, pkgs)
	if err != nil {
		return warn("", "could not ask the package manager: %v", err)
	}
	if len(missing) == 0 {
		return ok("all %d installed", len(pkgs))
	}
	return Outcome{Mark: ui.Warn, Text: "missing: " + strings.Join(missing, " "), Fix: sys.InstallHint(e.OS, missing...)}
}

// UnitDir is where the user's systemd units live.
func UnitDir(p env.Paths) string { return filepath.Join(p.ConfigHome, "systemd", "user") }

// stepTimer keeps the weekly timer's units as this version ships them (the
// service now puts ~/.local/bin on PATH).
func stepTimer(ctx context.Context, e *Env, t *ui.Task) Outcome {
	dir := UnitDir(e.P)
	service := filepath.Join(dir, "epitech-upgrade.service")
	timer := filepath.Join(dir, "epitech-upgrade.timer")
	if _, err := os.Stat(service); err != nil {
		return skip("weekly timer not installed (epitech install sets it up)")
	}
	type unit struct {
		path string
		want []byte
	}
	var stale []unit
	for _, u := range []unit{{service, toolkit.UpgradeService}, {timer, toolkit.UpgradeTimer}} {
		if have, err := os.ReadFile(u.path); err != nil || !bytes.Equal(have, u.want) {
			stale = append(stale, u)
		}
	}
	if len(stale) == 0 && !e.Force {
		return ok("units up to date")
	}
	if e.Check {
		return Outcome{Mark: ui.Available, Text: "unit update available"}
	}
	for _, u := range stale {
		if err := fsx.WriteAtomic(u.path, u.want, 0o644); err != nil {
			return fail("could not update the timer's units", "", err)
		}
	}
	if len(stale) == 0 {
		return ok("units up to date")
	}
	if sys.Has("systemctl") {
		if r := sys.Quick(ctx, 30*time.Second, "systemctl", "--user", "daemon-reload"); !r.OK() {
			return warn("systemctl --user daemon-reload", "units updated; systemd didn't reload them")
		}
	}
	return Outcome{Mark: ui.Updated, Text: "units updated (~/.local/bin on the timer's PATH)"}
}
