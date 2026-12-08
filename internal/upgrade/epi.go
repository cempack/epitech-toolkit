package upgrade

import (
	"context"
	"debug/elf"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/cempack/epitech-toolkit/internal/env"
	"github.com/cempack/epitech-toolkit/internal/fsx"
	"github.com/cempack/epitech-toolkit/internal/netx"
	"github.com/cempack/epitech-toolkit/internal/sys"
	"github.com/cempack/epitech-toolkit/internal/ui"
)

const epiRepo = "cempack/epi"

// EpiVersion is the installed epi's version ("1.2.0"), or "".
func EpiVersion(ctx context.Context, bin string) string {
	if _, err := os.Stat(bin); err != nil {
		return ""
	}
	r := sys.Quick(ctx, 10*time.Second, bin, "version")
	if !r.OK() {
		return ""
	}
	return strings.TrimPrefix(sys.FirstLine(r.Stdout), "epi ")
}

const epiHook = `command -v epi >/dev/null && eval "$(command epi shell)"`

// EpiShellHook adds the line that lets plain `epi` move the shell into a
// project to .bashrc and .zshrc, once; returns the files it changed.
func EpiShellHook(home string) []string {
	zdot := os.Getenv("ZDOTDIR")
	if zdot == "" {
		zdot = home
	}
	var changed []string
	for _, rc := range []string{filepath.Join(home, ".bashrc"), filepath.Join(zdot, ".zshrc")} {
		b, err := os.ReadFile(rc)
		if err != nil || strings.Contains(string(b), "epi shell") {
			continue
		}
		f, err := os.OpenFile(rc, os.O_WRONLY|os.O_APPEND, 0o644)
		if err != nil {
			continue
		}
		_, err = fmt.Fprintf(f, "\n# epi (epitech-toolkit): plain `epi` goes into the project you pick.\n%s\n", epiHook)
		f.Close()
		if err == nil {
			changed = append(changed, filepath.Base(rc))
		}
	}
	return changed
}

// looksSemver: "1.3.0", with an optional pre-release or build suffix.
func looksSemver(v string) bool { _, ok := semverParts(v); return ok }

// newerSemver reports whether a is a higher X.Y.Z than b.
func newerSemver(a, b string) bool {
	pa, ok1 := semverParts(a)
	pb, ok2 := semverParts(b)
	if !ok1 || !ok2 {
		return false
	}
	for i := range pa {
		if pa[i] != pb[i] {
			return pa[i] > pb[i]
		}
	}
	return false
}

func semverParts(v string) ([3]int, bool) {
	var out [3]int
	v = strings.TrimPrefix(v, "v")
	if i := strings.IndexAny(v, "-+"); i >= 0 {
		v = v[:i]
	}
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return out, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			return out, false
		}
		out[i] = n
	}
	return out, true
}

func stepEpi(ctx context.Context, e *Env, t *ui.Task) Outcome {
	arch := env.GoArch()
	if arch == "" {
		return skip("epi has no build for this machine")
	}
	asset := "epi-linux-" + arch
	bin := filepath.Join(e.P.Bin, "epi")
	installed := EpiVersion(ctx, bin)
	t.Progress("asking GitHub…")
	tag, err := e.Net.LatestTag(ctx, epiRepo)
	if err != nil {
		return fail("could not find the latest epi release", "check your connection, then epitech upgrade", err)
	}
	version := strings.TrimPrefix(tag, "v")
	if installed == version && !e.Force {
		return ok("up to date · %s", version)
	}
	// A build of your own (a newer version, or "dev") stays, as for epitech.
	if installed != "" && !e.Force && (newerSemver(installed, version) || !looksSemver(installed)) {
		return ok("kept your build · %s (latest release %s; --force replaces it)", installed, version)
	}
	if e.Check {
		return available(installed, version)
	}
	t.Progress("downloading %s…", version)
	sums, err := e.Net.Get(ctx, netx.AssetURL(epiRepo, tag, "SHA256SUMS"), 1<<20)
	if err != nil {
		return fail("could not download epi's SHA256SUMS", "", err)
	}
	want := netx.ParseSHA256SUMS(string(sums), asset)
	if want == "" {
		return fail("epi's release has no checksum for "+asset, "", nil)
	}
	data, err := e.Net.Get(ctx, netx.AssetURL(epiRepo, tag, asset), 128<<20)
	if err != nil {
		return fail("could not download epi", "", err)
	}
	if got := netx.SHA256(data); got != want {
		return fail("epi download doesn't match the release checksum: not installed", "", fmt.Errorf("got %s, want %s", got, want))
	}
	if err := checkELF(data, elf.ET_EXEC, elf.ET_DYN); err != nil {
		return fail("the downloaded epi isn't a program for this machine: not installed", "", err)
	}
	tmp, err := fsx.WriteTemp(bin, data, 0o755)
	if err != nil {
		return fail("could not write epi", "", err)
	}
	if r := sys.Quick(ctx, 10*time.Second, tmp, "version"); !r.OK() {
		os.Remove(tmp)
		return fail("the downloaded epi doesn't run: not installed", "", errors.New(r.Output()))
	}
	if err := os.Rename(tmp, bin); err != nil {
		os.Remove(tmp)
		return fail("could not install epi", "", err)
	}
	o := updated(installed, version)
	if installed == "" {
		for _, rc := range EpiShellHook(e.P.Home) {
			o.Notes = append(o.Notes, "epi hooked into "+rc+" (open a new terminal)")
		}
	}
	return o
}
