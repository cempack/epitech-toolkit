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

// Commands are the names the epitech binary answers to: links to it in
// ~/.local/bin, so the names the bash version had keep working.
var Commands = []string{"epitech-upgrade", "epitech-doctor", "epitech-predeliver", "epitech-mem"}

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

// LinkProblems lists the command names in bin that aren't links to epitech.
func LinkProblems(bin string) []string {
	var bad []string
	for _, name := range Commands {
		if target, err := os.Readlink(filepath.Join(bin, name)); err != nil || target != "epitech" {
			bad = append(bad, name)
		}
	}
	return bad
}

// Link makes every command name in bin a link to epitech, replacing the
// bash scripts of older installs (a running one keeps its open file).
func Link(bin string) error {
	var errs []error
	for _, name := range Commands {
		if err := fsx.SymlinkAtomic("epitech", filepath.Join(bin, name)); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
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
	target := filepath.Join(e.P.Bin, "epitech")
	if _, err := os.Stat(target); err != nil {
		return skip("not installed in ~/.local/bin (epitech install puts it there)")
	}
	var notes []string
	if bad := LinkProblems(e.P.Bin); len(bad) > 0 {
		if e.Check {
			notes = append(notes, "not linked to epitech yet: "+strings.Join(bad, ", "))
		} else if err := Link(e.P.Bin); err != nil {
			return fail("could not link the commands", "epitech install", err)
		} else {
			notes = append(notes, "linked "+strings.Join(bad, ", ")+" to epitech")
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
