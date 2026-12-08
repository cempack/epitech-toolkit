package upgrade

import (
	"bytes"
	"context"
	"debug/elf"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/cempack/epitech-toolkit/internal/deb"
	"github.com/cempack/epitech-toolkit/internal/fsx"
	"github.com/cempack/epitech-toolkit/internal/netx"
	"github.com/cempack/epitech-toolkit/internal/ppa"
	"github.com/cempack/epitech-toolkit/internal/sys"
	"github.com/cempack/epitech-toolkit/internal/ui"
)

func bytesReaderAt(b []byte) *bytes.Reader { return bytes.NewReader(b) }

// The plugin directory the patched epiclang.py adds to its search list.
const userPluginDir = "~/.local/lib/epiclang/plugins"

var (
	pyPluginsOld = "EPICLANG_PLUGINS_DIRS = [\n    '/usr/lib/epiclang/plugins',\n    '/usr/local/lib/epiclang/plugins',\n]"
	pyPluginsNew = "EPICLANG_PLUGINS_DIRS = [\n    '/usr/lib/epiclang/plugins',\n    '/usr/local/lib/epiclang/plugins',\n    os.path.expanduser('~/.local/lib/epiclang/plugins'),\n]"
)

// PatchEpiclangPy adds the user plugin directory to epiclang.py's list
// (system directories stay).
func PatchEpiclangPy(src []byte) ([]byte, error) {
	s := string(src)
	if strings.Contains(s, userPluginDir) {
		return src, nil
	}
	if !strings.Contains(s, pyPluginsOld) {
		return nil, errors.New("upstream epiclang.py layout changed: its plugin list isn't where it was")
	}
	return []byte(strings.Replace(s, pyPluginsOld, pyPluginsNew, 1)), nil
}

func nonEmpty(paths ...string) bool {
	for _, p := range paths {
		st, err := os.Stat(p)
		if err != nil || st.Size() == 0 {
			return false
		}
	}
	return true
}

// ppaDeb finds the newest version and, unless it's installed already,
// downloads and checks its .deb against Launchpad's hash.
type ppaPlan struct {
	version string
	stamp   string
	deb     []byte
	done    *Outcome
}

func planPPA(ctx context.Context, e *Env, t *ui.Task, pkg, stampName string, installed bool) ppaPlan {
	if sys.AptInstalled(ctx, pkg) {
		o := ok("from apt · %s · sudo apt upgrade updates it", sys.AptVersion(ctx, pkg))
		return ppaPlan{done: &o}
	}
	t.Progress("asking Launchpad…")
	bin, err := ppa.Latest(ctx, e.Net, pkg)
	if err != nil {
		o := fail("version lookup failed", "check your connection, then epitech upgrade", err)
		return ppaPlan{done: &o}
	}
	stamp := fsx.ReadStamp(e.P.StateDir, stampName)
	if bin.Version == stamp && installed && !e.Force {
		o := ok("up to date · %s", stamp)
		return ppaPlan{done: &o}
	}
	if e.Check {
		o := available(stamp, bin.Version)
		if bin.Version == stamp && !installed {
			o = Outcome{Mark: ui.Available, Text: "missing or empty: epitech upgrade reinstalls " + stamp}
		}
		return ppaPlan{done: &o}
	}
	file, err := ppa.DebFile(ctx, e.Net, bin)
	if err != nil {
		o := fail("Launchpad has no checksum for the package", "", err)
		return ppaPlan{done: &o}
	}
	t.Progress("downloading %s…", bin.Version)
	data, err := e.Net.Get(ctx, file.URL, 256<<20)
	if err != nil {
		o := fail("download failed", "", err)
		return ppaPlan{done: &o}
	}
	if file.Size > 0 && int64(len(data)) != file.Size {
		o := fail("download is incomplete: not installed", "", fmt.Errorf("%d bytes, Launchpad says %d", len(data), file.Size))
		return ppaPlan{done: &o}
	}
	if got := netx.SHA256(data); got != file.SHA256 {
		o := fail("download doesn't match Launchpad's SHA-256: not installed", "", fmt.Errorf("got %s, want %s", got, file.SHA256))
		return ppaPlan{done: &o}
	}
	return ppaPlan{version: bin.Version, stamp: stamp, deb: data}
}

// verifyEpiclang runs the installed epiclang on a small file: it must start
// and load its plugins.
func verifyEpiclang(ctx context.Context, e *Env) error {
	epiclang := filepath.Join(e.P.Bin, "epiclang")
	if _, err := os.Stat(epiclang); err != nil {
		// epiclang from apt, or none: nothing of ours to check.
		p, err := exec.LookPath("epiclang")
		if err != nil {
			return nil
		}
		epiclang = p
	}
	r := sys.Quick(ctx, 30*time.Second, epiclang, "--version")
	if !r.OK() {
		return fmt.Errorf("epiclang --version: %s", oneLine(r.Output()))
	}
	dir, err := e.TempDir("smoke")
	if err != nil {
		return err
	}
	src := filepath.Join(dir, "smoke.c")
	if err := os.WriteFile(src, []byte("int main(void)\n{\n    return 0;\n}\n"), 0o644); err != nil {
		return err
	}
	r = sys.Run(ctx, sys.Cmd{Name: epiclang, Args: []string{"-fsyntax-only", src}, Dir: dir, Timeout: 60 * time.Second})
	if strings.Contains(strings.ToLower(r.Output()), "unable to load plugin") {
		return fmt.Errorf("a plugin doesn't load: %s", oneLine(r.Output()))
	}
	if r.Err != nil {
		return r.Err
	}
	return nil
}

func stepEpiclang(ctx context.Context, e *Env, t *ui.Task) Outcome {
	defer e.epiclangOnce.Do(func() {
		if e.epiclangDone != nil {
			close(e.epiclangDone)
		}
	})
	bin := filepath.Join(e.P.Bin, "epiclang")
	py := filepath.Join(e.P.Bin, "epiclang.py")
	plan := planPPA(ctx, e, t, "epiclang", "epiclang", nonEmpty(bin, py))
	if plan.done != nil {
		return *plan.done
	}
	files, err := deb.Extract(plan.deb, "usr/bin/epiclang", "usr/bin/epiclang.py")
	if err != nil {
		return fail("could not read the package", "", err)
	}
	patched, err := PatchEpiclangPy(files["usr/bin/epiclang.py"].Data)
	if err != nil {
		return fail("could not patch epiclang.py", "", err)
	}
	t.Progress("installing %s…", plan.version)
	e.epiclangMu.Lock()
	defer e.epiclangMu.Unlock()
	fsx.RotateBackup(e.P.BackupDir, "epiclang-bin", bin)
	fsx.RotateBackup(e.P.BackupDir, "epiclang-py", py)
	var sw fsx.Swap
	if err := sw.AddFile(bin, files["usr/bin/epiclang"].Data, 0o755); err != nil {
		return fail("could not write the new epiclang", "", err)
	}
	if err := sw.AddFile(py, patched, 0o755); err != nil {
		sw.Discard()
		return fail("could not write the new epiclang", "", err)
	}
	if err := sw.Commit(); err != nil {
		return fail("could not install epiclang", "", err)
	}
	if err := verifyEpiclang(ctx, e); err != nil {
		sw.Rollback()
		return fail("the new epiclang doesn't work: kept the previous one", "epitech doctor", err)
	}
	sw.Finish()
	if err := fsx.WriteStamp(e.P.StateDir, "epiclang", plan.version); err != nil {
		return fail("could not record the version", "", err)
	}
	return updated(plan.stamp, plan.version)
}

func stepBanana(ctx context.Context, e *Env, t *ui.Task) Outcome {
	repo := filepath.Join(e.P.Bin, "banana-check-repo")
	so := filepath.Join(e.P.Prefix, "lib", "epiclang", "plugins", "epitech-plugin-banana.so")
	plan := planPPA(ctx, e, t, "banana-coding-style-checker", "banana", nonEmpty(repo, so))
	if plan.done != nil {
		return *plan.done
	}
	names, err := deb.Names(plan.deb)
	if err != nil {
		return fail("could not read the package", "", err)
	}
	soName := ""
	for _, n := range names {
		if strings.HasPrefix(n, "usr/lib/epiclang-plugin-banana.so") {
			soName = n
		}
	}
	if soName == "" {
		return fail("the package has no Banana plugin", "", fmt.Errorf("files: %s", strings.Join(names, ", ")))
	}
	files, err := deb.Extract(plan.deb, "usr/bin/banana-check-repo", soName)
	if err != nil {
		return fail("could not read the package", "", err)
	}
	if err := checkELF(files[soName].Data, elf.ET_DYN); err != nil {
		return fail("the Banana plugin can't load on this machine", "", err)
	}
	if e.epiclangDone != nil {
		t.Progress("waiting for epiclang…")
		select {
		case <-e.epiclangDone:
		case <-ctx.Done():
			return fail("cancelled", "", ctx.Err())
		}
	}
	t.Progress("installing %s…", plan.version)
	e.epiclangMu.Lock()
	defer e.epiclangMu.Unlock()
	fsx.RotateBackup(e.P.BackupDir, "banana-check-repo", repo)
	fsx.RotateBackup(e.P.BackupDir, "banana-so", so)
	var sw fsx.Swap
	if err := sw.AddFile(repo, files["usr/bin/banana-check-repo"].Data, 0o755); err != nil {
		return fail("could not write banana-check-repo", "", err)
	}
	if err := sw.AddFile(so, files[soName].Data, 0o644); err != nil {
		sw.Discard()
		return fail("could not write the Banana plugin", "", err)
	}
	if err := sw.Commit(); err != nil {
		return fail("could not install Banana", "", err)
	}
	if r := sys.Quick(ctx, 30*time.Second, repo, "--help"); !r.OK() {
		sw.Rollback()
		return fail("the new banana-check-repo doesn't run: kept the previous one", "", errors.New(r.Output()))
	}
	if err := verifyEpiclang(ctx, e); err != nil {
		sw.Rollback()
		return fail("epiclang can't load the new plugin: kept the previous one", "epitech doctor", err)
	}
	sw.Finish()
	if err := fsx.WriteStamp(e.P.StateDir, "banana", plan.version); err != nil {
		return fail("could not record the version", "", err)
	}
	return updated(plan.stamp, plan.version)
}
