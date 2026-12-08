package upgrade

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	toolkit "github.com/cempack/epitech-toolkit"
	"github.com/cempack/epitech-toolkit/internal/fsx"
	"github.com/cempack/epitech-toolkit/internal/netx"
	"github.com/cempack/epitech-toolkit/internal/sys"
	"github.com/cempack/epitech-toolkit/internal/ui"
)

// SpecMarker is the first line of the LazyVim spec this project manages: a
// spec without it is the user's and is never touched.
const SpecMarker = "-- Managed by epitech-dump-arch"

// IsLazyVimConfig is true for a LazyVim config (the starter's layout).
func IsLazyVimConfig(dir string) bool {
	if _, err := os.Stat(filepath.Join(dir, "init.lua")); err != nil {
		return false
	}
	b, err := os.ReadFile(filepath.Join(dir, "lua", "config", "lazy.lua"))
	return err == nil && bytes.Contains(b, []byte("LazyVim/LazyVim"))
}

// IsManagedSpec is true when the file is the spec this project installed.
func IsManagedSpec(path string) bool {
	b, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(line, SpecMarker) {
			return true
		}
	}
	return false
}

var clangFormatRe = regexp.MustCompile(`version (\d+)`)

// ClangFormatMajor is clang-format's major version, 0 when it's missing.
func ClangFormatMajor(ctx context.Context) int {
	if !sys.Has("clang-format") {
		return 0
	}
	r := sys.Quick(ctx, 10*time.Second, "clang-format", "--version")
	m := clangFormatRe.FindStringSubmatch(r.Stdout)
	if m == nil {
		return 0
	}
	n, _ := strconv.Atoi(m[1])
	return n
}

// ClangFormatFix is how to get clang-format 21 here.
func ClangFormatFix(e *Env) string {
	if e.OS == "ubuntu" {
		return "uv tool install 'clang-format>=21'"
	}
	return "sudo pacman -S clang"
}

func gitOut(ctx context.Context, dir string, args ...string) string {
	r := sys.Run(ctx, sys.Cmd{Name: "git", Args: append([]string{"-C", dir}, args...), Timeout: 10 * time.Second})
	if !r.OK() {
		return ""
	}
	return strings.TrimSpace(r.Stdout)
}

// stepNvim keeps the managed LazyVim spec current and updates epitech.nvim
// through lazy.nvim when its repository moved: other plugins are never
// touched.
func stepNvim(ctx context.Context, e *Env, t *ui.Task) Outcome {
	config := filepath.Join(e.P.ConfigHome, "nvim")
	spec := filepath.Join(config, "lua", "plugins", "epitech-dump-arch.lua")
	plugin := filepath.Join(e.P.DataHome, "nvim", "lazy", "epitech.nvim")
	if !IsLazyVimConfig(config) || !IsManagedSpec(spec) {
		return skip("managed integration not installed; Neovim left unchanged")
	}
	if !sys.Has("nvim") {
		return fail("nvim isn't on PATH", "re-run the installer (install.sh)", nil)
	}
	if n := ClangFormatMajor(ctx); n < 21 {
		what := "clang-format is missing"
		if n > 0 {
			what = "clang-format " + strconv.Itoa(n) + " is too old"
		}
		return fail(what+": the Epitech formatter needs 21 or newer", ClangFormatFix(e), nil)
	}
	current, _ := os.ReadFile(spec)
	specChanged := !bytes.Equal(current, toolkit.LazyVimSpec)

	var notes []string
	local, remote := "", ""
	if _, err := os.Stat(filepath.Join(plugin, ".git")); err == nil {
		local = gitOut(ctx, plugin, "rev-parse", "HEAD")
		url := netx.HTTPSRemote(gitOut(ctx, plugin, "remote", "get-url", "origin"))
		if url == "" {
			url = netx.GitURL("cempack/epitech.nvim")
		}
		t.Progress("asking GitHub…")
		h, err := e.Net.RemoteHead(ctx, url)
		if err != nil {
			return fail("could not reach the epitech.nvim repository", "check your connection, then epitech upgrade", err)
		}
		remote = h
	}

	if e.Check {
		var parts []string
		if specChanged {
			parts = append(parts, "LazyVim spec update")
		}
		if local == "" {
			return Outcome{Mark: ui.Info, Text: "not installed yet: lazy.nvim installs it when nvim starts", Notes: parts}
		}
		if local != remote {
			parts = append(parts, netx.Short(local)+" → "+netx.Short(remote))
		}
		if len(parts) == 0 {
			if !sys.Has("mbake") {
				notes = append(notes, "the Makefile formatter mbake isn't installed: epitech upgrade adds it")
			}
			return withNotes(ok("up to date · %s", netx.Short(local)), notes)
		}
		return withNotes(Outcome{Mark: ui.Available, Text: strings.Join(parts, ", ") + " available"}, notes)
	}

	if !sys.Has("mbake") {
		t.Progress("installing the Makefile formatter…")
		if !sys.Has("uv") {
			return fail("uv is needed to install the Makefile formatter mbake", "pipx install uv", nil)
		}
		r := sys.Run(ctx, sys.Cmd{Name: "uv", Args: []string{"tool", "install", "mbake==1.4.6"}, Timeout: 5 * time.Minute})
		if !r.OK() || !sys.Has("mbake") {
			return fail("could not install the Makefile formatter mbake", "uv tool install 'mbake==1.4.6'", errors.New(r.Output()))
		}
		notes = append(notes, "Makefile formatter mbake installed")
	}
	if specChanged || e.Force {
		if err := fsx.WriteAtomic(spec, toolkit.LazyVimSpec, 0o644); err != nil {
			return fail("could not update the managed LazyVim spec", "", err)
		}
		notes = append(notes, "managed LazyVim spec updated")
	}
	if local != "" && local == remote && !specChanged && !e.Force {
		return withNotes(ok("up to date · %s", netx.Short(local)), notes)
	}
	t.Progress("updating through lazy.nvim…")
	if e.neovimDone != nil {
		t.Progress("waiting for Neovim…")
		select {
		case <-e.neovimDone:
		case <-ctx.Done():
			return fail("cancelled", "", ctx.Err())
		}
	}
	r := sys.Run(ctx, sys.Cmd{Name: "nvim", Args: []string{"--headless", "+Lazy! update epitech.nvim", "+qa"}, Timeout: 5 * time.Minute})
	if !r.OK() {
		return withNotes(fail("could not update epitech.nvim through lazy.nvim", "open nvim and run :Lazy update epitech.nvim", errors.New(r.Output())), notes)
	}
	after := gitOut(ctx, plugin, "rev-parse", "HEAD")
	if after == "" {
		return withNotes(info("lazy.nvim installs it when nvim starts"), notes)
	}
	if after == local {
		return withNotes(ok("up to date · %s", netx.Short(after)), notes)
	}
	return withNotes(updated(netx.Short(local), netx.Short(after)), notes)
}
