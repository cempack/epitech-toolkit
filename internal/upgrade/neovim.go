package upgrade

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/cempack/epitech-toolkit/internal/env"
	"github.com/cempack/epitech-toolkit/internal/fsx"
	"github.com/cempack/epitech-toolkit/internal/netx"
	"github.com/cempack/epitech-toolkit/internal/sys"
	"github.com/cempack/epitech-toolkit/internal/ui"
)

const neovimRepo = "neovim/neovim"

// UserNeovimDir is where the installer puts Neovim's release when the
// system's is too old (Ubuntu 24.04).
func UserNeovimDir(p env.Paths) string { return filepath.Join(p.LegacyDir, "nvim") }

func hasUserNeovim(e *Env) bool {
	_, err := os.Stat(filepath.Join(UserNeovimDir(e.P), "bin", "nvim"))
	return err == nil
}

// NeovimVersion is "v0.11.4" from `nvim --version`, or "".
func NeovimVersion(ctx context.Context, nvim string) string {
	r := sys.Quick(ctx, 20*time.Second, nvim, "--version")
	return strings.TrimPrefix(sys.FirstLine(r.Stdout), "NVIM ")
}

// NeovimOK is true when nvim runs and is 0.11.2 or newer (LazyVim's floor).
func NeovimOK(ctx context.Context, nvim string) bool {
	return sys.Run(ctx, sys.Cmd{Name: nvim, Args: []string{"--clean", "--headless", "-u", "NONE",
		"+lua if vim.fn.has('nvim-0.11.2') == 0 then vim.cmd('cquit 1') end", "+qa"}, Timeout: 30 * time.Second}).OK()
}

// extractTarGz unpacks a .tar.gz into dir, refusing paths that leave it.
func extractTarGz(data []byte, dir string) error {
	gz, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		name := filepath.Clean(h.Name)
		if name == "." {
			continue
		}
		if filepath.IsAbs(name) || name == ".." || strings.HasPrefix(name, "../") {
			return fmt.Errorf("unsafe path in the archive: %s", h.Name)
		}
		target := filepath.Join(dir, name)
		switch h.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			f, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, os.FileMode(h.Mode).Perm()|0o600)
			if err != nil {
				return err
			}
			_, err = io.Copy(f, io.LimitReader(tr, 1<<30))
			if cerr := f.Close(); err == nil {
				err = cerr
			}
			if err != nil {
				return err
			}
		case tar.TypeSymlink:
			if filepath.IsAbs(h.Linkname) {
				return fmt.Errorf("absolute symlink in the archive: %s", h.Name)
			}
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			if err := os.Symlink(h.Linkname, target); err != nil {
				return err
			}
		}
	}
}

// stepUserNeovim updates the Neovim the installer put in ~/.local. A
// system Neovim is never touched.
func stepUserNeovim(ctx context.Context, e *Env, t *ui.Task) Outcome {
	defer e.neovimOnce.Do(func() {
		if e.neovimDone != nil {
			close(e.neovimDone)
		}
	})
	dir := UserNeovimDir(e.P)
	installed := NeovimVersion(ctx, filepath.Join(dir, "bin", "nvim"))
	t.Progress("asking GitHub…")
	tag, err := e.Net.LatestTag(ctx, neovimRepo)
	if err != nil {
		return warn("", "could not check Neovim's latest release (installed %s)", installed)
	}
	if installed == tag && !e.Force {
		return ok("up to date · %s", tag)
	}
	if e.Check {
		return available(installed, tag)
	}
	asset := "nvim-linux-" + env.ReleaseArch() + ".tar.gz"
	t.Progress("downloading %s…", tag)
	data, err := e.Net.Get(ctx, netx.AssetURL(neovimRepo, tag, asset), 256<<20)
	if err != nil {
		return fail("could not download Neovim", "", err)
	}
	var notes []string
	if digests, err := e.Net.AssetDigests(ctx, neovimRepo, tag); err == nil && digests[asset] != "" {
		if got := netx.SHA256(data); got != digests[asset] {
			return fail("Neovim's download doesn't match the release's SHA-256: not installed", "", fmt.Errorf("got %s, want %s", got, digests[asset]))
		}
	} else {
		notes = append(notes, "GitHub showed no checksum: checked that the new Neovim runs instead")
	}
	staging := fsx.TempPath(dir, "new")
	if err := extractTarGz(data, staging); err != nil {
		os.RemoveAll(staging)
		return fail("could not unpack Neovim", "", err)
	}
	root := filepath.Join(staging, "nvim-linux-"+env.ReleaseArch())
	if !NeovimOK(ctx, filepath.Join(root, "bin", "nvim")) {
		os.RemoveAll(staging)
		return fail("the downloaded Neovim doesn't run: kept "+installed, "", nil)
	}
	// The release's top directory becomes the install: move it up a level.
	fresh := fsx.TempPath(dir, "ready")
	if err := os.Rename(root, fresh); err != nil {
		os.RemoveAll(staging)
		return fail("could not stage Neovim", "", err)
	}
	os.RemoveAll(staging)
	var sw fsx.Swap
	sw.AddStaged(fresh, dir)
	if err := sw.Commit(); err != nil {
		return fail("could not install Neovim", "", err)
	}
	if !NeovimOK(ctx, filepath.Join(dir, "bin", "nvim")) {
		sw.Rollback()
		return fail("the new Neovim doesn't run in place: kept "+installed, "", errors.New("nvim check failed"))
	}
	sw.Finish()
	if err := fsx.SymlinkAtomic(filepath.Join(dir, "bin", "nvim"), filepath.Join(e.P.Bin, "nvim")); err != nil {
		notes = append(notes, "could not link ~/.local/bin/nvim: "+err.Error())
	}
	return withNotes(updated(installed, tag), notes)
}
