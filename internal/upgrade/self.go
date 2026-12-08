package upgrade

import (
	"context"
	"debug/elf"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/cempack/epitech-toolkit/internal/buildinfo"
	"github.com/cempack/epitech-toolkit/internal/env"
	"github.com/cempack/epitech-toolkit/internal/fsx"
	"github.com/cempack/epitech-toolkit/internal/netx"
	"github.com/cempack/epitech-toolkit/internal/sys"
	"github.com/cempack/epitech-toolkit/internal/ui"
)

// OldNames are the commands older installs put in ~/.local/bin: the bash
// scripts, then links to epitech. Everything is `epitech <command>` now; the
// binary still answers to these names while an old link or timer runs it.
var OldNames = []string{"epitech-upgrade", "epitech-doctor", "epitech-predeliver", "epitech-mem"}

// CompareToolkit orders toolkit versions ("0.42"); "dev" and anything
// unparsable sort first.
func CompareToolkit(a, b string) int {
	na, nb := toolkitN(a), toolkitN(b)
	switch {
	case na < nb:
		return -1
	case na > nb:
		return 1
	}
	return 0
}

func toolkitN(v string) int {
	v = strings.TrimPrefix(strings.TrimPrefix(v, buildinfo.ReleaseTagPrefix), "v")
	parts := strings.Split(v, ".")
	n := 0
	for _, p := range parts {
		x, err := strconv.Atoi(p)
		if err != nil {
			return -1
		}
		n = n*100000 + x
	}
	return n
}

// InstalledToolkit is the version of the epitech binary at path, "" when
// it doesn't answer.
func InstalledToolkit(ctx context.Context, path string) string { return installedToolkit(ctx, path) }

// installedToolkit is the version of the epitech binary at path.
func installedToolkit(ctx context.Context, path string) string {
	if self, err := os.Executable(); err == nil {
		if a, err := filepath.EvalSymlinks(self); err == nil {
			if b, err := filepath.EvalSymlinks(path); err == nil && a == b {
				return buildinfo.Version
			}
		}
	}
	r := sys.Quick(ctx, 10*time.Second, path, "version")
	if !r.OK() {
		return ""
	}
	return strings.TrimPrefix(strings.TrimSpace(r.Stdout), "epitech ")
}

// OldCommands lists the old command names in bin that are this toolkit's:
// links to epitech, or the bash scripts (their second line is "# <name> — ").
// A file of the same name that is someone else's is left alone.
func OldCommands(bin string) []string {
	var found []string
	for _, name := range OldNames {
		path := filepath.Join(bin, name)
		if target, err := os.Readlink(path); err == nil {
			if target == "epitech" || target == filepath.Join(bin, "epitech") {
				found = append(found, name)
			}
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		if lines := strings.SplitN(string(data), "\n", 3); len(lines) > 1 && strings.HasPrefix(lines[1], "# "+name+" — ") {
			found = append(found, name)
		}
	}
	return found
}

// timerRunsOldName: the weekly timer's service still starts epitech-upgrade.
func timerRunsOldName(unitDir string) bool {
	data, err := os.ReadFile(filepath.Join(unitDir, "epitech-upgrade.service"))
	return err == nil && strings.Contains(string(data), "/epitech-upgrade\n")
}

// RemoveOldCommands deletes the old command names from bin and returns the
// ones removed. epitech-upgrade stays while the timer's service still runs
// it: the timer step rewrites the service, and the next run removes it.
func RemoveOldCommands(bin, unitDir string) ([]string, error) {
	var removed []string
	var errs []error
	for _, name := range OldCommands(bin) {
		if name == "epitech-upgrade" && timerRunsOldName(unitDir) {
			continue
		}
		if err := os.Remove(filepath.Join(bin, name)); err != nil {
			errs = append(errs, err)
			continue
		}
		removed = append(removed, name)
	}
	return removed, errors.Join(errs...)
}

func elfMachine() elf.Machine {
	if env.GoArch() == "arm64" {
		return elf.EM_AARCH64
	}
	return elf.EM_X86_64
}

// checkELF makes sure data is an ELF file of one of the given types, for
// this machine.
func checkELF(data []byte, types ...elf.Type) error {
	f, err := elf.NewFile(bytesReaderAt(data))
	if err != nil {
		return fmt.Errorf("not an ELF file: %w", err)
	}
	defer f.Close()
	if !slices.Contains(types, f.Type) {
		return fmt.Errorf("ELF type %s, expected %v", f.Type, types)
	}
	if f.Machine != elfMachine() {
		return fmt.Errorf("built for %s, this machine is %s", f.Machine, elfMachine())
	}
	return nil
}

// stepSelf updates the epitech binary from this repository's latest release.
func stepSelf(ctx context.Context, e *Env, t *ui.Task) Outcome {
	defer e.selfOnce.Do(func() {
		if e.selfDone != nil {
			close(e.selfDone)
		}
	})
	target := filepath.Join(e.P.Bin, "epitech")
	if _, err := os.Stat(target); err != nil {
		return skip("not installed in ~/.local/bin (epitech install puts it there)")
	}
	var notes []string
	if old := OldCommands(e.P.Bin); len(old) > 0 {
		if e.Check {
			notes = append(notes, "old names to remove: "+strings.Join(old, ", ")+" (epitech <command> replaces them)")
		} else if removed, err := RemoveOldCommands(e.P.Bin, UnitDir(e.P)); err != nil {
			notes = append(notes, "could not remove the old names: "+err.Error())
		} else if len(removed) > 0 {
			notes = append(notes, "removed "+strings.Join(removed, ", ")+": it's epitech <command> now")
		}
	}
	installed := installedToolkit(ctx, target)
	t.Progress("looking for a new release…")
	tag, err := e.Net.LatestTag(ctx, buildinfo.Repo)
	if err != nil {
		return withNotes(fail("could not find the latest release", "check your connection, then epitech upgrade", err), notes)
	}
	if !strings.HasPrefix(tag, buildinfo.ReleaseTagPrefix) {
		return withNotes(warn("", "the latest release (%s) isn't a toolkit build: kept %s", tag, installed), notes)
	}
	latest := strings.TrimPrefix(tag, buildinfo.ReleaseTagPrefix)
	if installed == "dev" {
		return withNotes(skip("development build: not replaced (latest release %s)", latest), notes)
	}
	cmp := CompareToolkit(installed, latest)
	if cmp > 0 || (cmp == 0 && !e.Force) {
		return withNotes(ok("up to date · %s", installed), notes)
	}
	if e.Check {
		return withNotes(available(installed, latest), notes)
	}
	asset := "epitech-linux-" + env.GoArch()
	if env.GoArch() == "" {
		return withNotes(skip("no build for this machine"), notes)
	}
	t.Progress("downloading %s…", latest)
	sums, err := e.Net.Get(ctx, netx.AssetURL(buildinfo.Repo, tag, "SHA256SUMS"), 1<<20)
	if err != nil {
		return withNotes(fail("could not download SHA256SUMS", "", err), notes)
	}
	want := netx.ParseSHA256SUMS(string(sums), asset)
	if want == "" {
		return withNotes(fail("the release has no checksum for "+asset, "", nil), notes)
	}
	data, err := e.Net.Get(ctx, netx.AssetURL(buildinfo.Repo, tag, asset), 128<<20)
	if err != nil {
		return withNotes(fail("download failed", "", err), notes)
	}
	if got := netx.SHA256(data); got != want {
		return withNotes(fail("download doesn't match SHA256SUMS: not installed", "", fmt.Errorf("got %s, want %s", got, want)), notes)
	}
	if err := checkELF(data, elf.ET_EXEC, elf.ET_DYN); err != nil {
		return withNotes(fail("downloaded binary is unusable: not installed", "", err), notes)
	}
	tmp, err := fsx.WriteTemp(target, data, 0o755)
	if err != nil {
		return withNotes(fail("could not write the new binary", "", err), notes)
	}
	r := sys.Quick(ctx, 10*time.Second, tmp, "version")
	if !r.OK() || !strings.Contains(r.Stdout, latest) {
		os.Remove(tmp)
		return withNotes(fail("the new binary doesn't run: not installed", "", errors.New(r.Output())), notes)
	}
	if err := os.Rename(tmp, target); err != nil {
		os.Remove(tmp)
		return withNotes(fail("could not install the new binary", "", err), notes)
	}
	o := updated(installed, latest)
	o.Notes = append(notes, "the new version runs from the next command")
	return o
}

func withNotes(o Outcome, notes []string) Outcome {
	o.Notes = append(notes, o.Notes...)
	return o
}
