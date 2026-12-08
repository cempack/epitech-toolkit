package upgrade

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/cempack/epitech-toolkit/internal/fsx"
	"github.com/cempack/epitech-toolkit/internal/netx"
	"github.com/cempack/epitech-toolkit/internal/sys"
	"github.com/cempack/epitech-toolkit/internal/ui"
)

const lexicalCookie = ";; -*- lexical-binding: t; -*-"

// AddLexicalCookie puts the lexical-binding cookie on the first line of an
// Emacs Lisp file that lacks it: as a new first line, so the line that was
// there (code, or the ";;; file.el --- …" header) is kept.
func AddLexicalCookie(src []byte) []byte {
	first, _, _ := bytes.Cut(src, []byte("\n"))
	if bytes.Contains(first, []byte("lexical-binding")) {
		return src
	}
	return append([]byte(lexicalCookie+"\n"), src...)
}

// cookieTree adds the cookie to every .el in dir and its subdirectories
// (one level, as the bash upgrader did).
func cookieTree(dir string) error {
	var paths []string
	for _, pat := range []string{"*.el", "*/*.el"} {
		m, _ := filepath.Glob(filepath.Join(dir, pat))
		paths = append(paths, m...)
	}
	for _, p := range paths {
		st, err := os.Stat(p)
		if err != nil || !st.Mode().IsRegular() {
			continue
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if nb := AddLexicalCookie(b); len(nb) != len(b) {
			if err := os.WriteFile(p, nb, st.Mode().Perm()); err != nil {
				return err
			}
		}
	}
	return nil
}

type gitPlan struct {
	head, stamp string
	dir         string // the clone
	done        *Outcome
}

// planGit asks the repository for its HEAD and clones it only when it
// differs from what's installed.
func planGit(ctx context.Context, e *Env, t *ui.Task, repo, stampName string, installed bool) gitPlan {
	t.Progress("asking GitHub…")
	url := netx.GitURL(repo)
	head, err := e.Net.RemoteHead(ctx, url)
	if err != nil {
		o := fail("could not reach "+repo, "check your connection, then epitech upgrade", err)
		return gitPlan{done: &o}
	}
	stamp := fsx.ReadStamp(e.P.StateDir, stampName)
	if head == stamp && installed && !e.Force {
		o := ok("up to date · %s", netx.Short(head))
		return gitPlan{done: &o}
	}
	if e.Check {
		o := available(netx.Short(stamp), netx.Short(head))
		return gitPlan{done: &o}
	}
	t.Progress("downloading %s…", netx.Short(head))
	dir, err := e.TempDir(filepath.Base(repo))
	if err != nil {
		o := fail("no temporary directory", "", err)
		return gitPlan{done: &o}
	}
	dir = filepath.Join(dir, "repo")
	got, err := netx.Clone(ctx, url, dir)
	if err != nil {
		o := fail("download failed", "", err)
		return gitPlan{done: &o}
	}
	return gitPlan{head: got, stamp: stamp, dir: dir}
}

// appendOnce appends block to the file unless it already contains marker,
// and returns how to undo it.
func appendOnce(path, marker, block string) (undo func(), err error) {
	old, rerr := os.ReadFile(path)
	if rerr == nil && bytes.Contains(old, []byte(marker)) {
		return func() {}, nil
	}
	if rerr != nil && !errors.Is(rerr, fs.ErrNotExist) {
		// Unreadable: no way to undo an append, so none is made.
		return func() {}, rerr
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o644)
	if err != nil {
		return func() {}, err
	}
	_, err = f.WriteString(block)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return func() {
		if rerr != nil {
			os.Remove(path)
		} else {
			os.WriteFile(path, old, 0o644)
		}
	}, err
}

const emacsBlock = `;;
;; Epitech configuration
;;
(add-to-list 'load-path "~/.emacs.d/lisp")
(load "site-start.d/epitech-init.el")
`

func stepEmacs(ctx context.Context, e *Env, t *ui.Task) Outcome {
	if !sys.Has("emacs") {
		return fail("emacs isn't installed", installFix(e, "emacs"), nil)
	}
	lisp := filepath.Join(e.P.Home, ".emacs.d", "lisp")
	dirs := [][2]string{
		{"src/epitech", filepath.Join(lisp, "epitech")},
		{"src/site-start.d", filepath.Join(lisp, "site-start.d")},
	}
	_, statErr := os.Stat(filepath.Join(lisp, "site-start.d", "epitech-init.el"))
	plan := planGit(ctx, e, t, "Epitech/epitech-emacs", "epitech-emacs", statErr == nil)
	if plan.done != nil {
		return *plan.done
	}
	t.Progress("installing %s…", netx.Short(plan.head))
	var sw fsx.Swap
	for _, d := range dirs {
		src := filepath.Join(plan.dir, d[0])
		if _, err := os.Stat(src); err != nil {
			sw.Discard()
			return fail("the repository has no "+d[0], "", err)
		}
		staged := fsx.TempPath(d[1], "new")
		if _, err := os.Stat(d[1]); err == nil {
			if err := fsx.CopyTree(d[1], staged); err != nil {
				os.RemoveAll(staged)
				sw.Discard()
				return fail("could not stage the config", "", err)
			}
		}
		err := fsx.CopyTree(src, staged)
		if err == nil {
			err = cookieTree(staged)
		}
		if err != nil {
			os.RemoveAll(staged)
			sw.Discard()
			return fail("could not stage the config", "", err)
		}
		sw.AddStaged(staged, d[1])
	}
	fsx.RotateBackup(e.P.BackupDir, "emacs-epitech", dirs[0][1])
	fsx.RotateBackup(e.P.BackupDir, "emacs-site-start", dirs[1][1])
	if err := sw.Commit(); err != nil {
		return fail("could not install the config", "", err)
	}
	undo, err := appendOnce(filepath.Join(e.P.Home, ".emacs"), "site-start.d/epitech-init.el", emacsBlock)
	if err != nil {
		undo()
		sw.Rollback()
		return fail("could not update ~/.emacs", "", err)
	}
	r := sys.Run(ctx, sys.Cmd{Name: "emacs", Args: []string{"--batch", "--eval", `(message "INIT-OK")`}, Timeout: 60 * time.Second})
	if !r.OK() || strings.Contains(r.Output(), "lexical-binding") {
		undo()
		sw.Rollback()
		return fail("emacs doesn't start cleanly with the new config: kept the previous one", "", errors.New(r.Output()))
	}
	sw.Finish()
	fsx.WriteStamp(e.P.StateDir, "epitech-emacs", plan.head)
	return updated(netx.Short(plan.stamp), netx.Short(plan.head))
}

func stepVim(ctx context.Context, e *Env, t *ui.Task) Outcome {
	if !sys.Has("vim") {
		return fail("vim isn't installed", installFix(e, "vim"), nil)
	}
	dst := filepath.Join(e.P.Home, ".vim", "epitech.vim")
	plan := planGit(ctx, e, t, "Epitech/vim-epitech", "vim-epitech", nonEmpty(dst))
	if plan.done != nil {
		return *plan.done
	}
	data, err := os.ReadFile(filepath.Join(plan.dir, "epitech.vim"))
	if err != nil {
		return fail("the repository has no epitech.vim", "", err)
	}
	fsx.RotateBackup(e.P.BackupDir, "vim-epitech-vim", dst)
	var sw fsx.Swap
	if err := sw.AddFile(dst, data, 0o644); err != nil {
		return fail("could not write epitech.vim", "", err)
	}
	if err := sw.Commit(); err != nil {
		return fail("could not install epitech.vim", "", err)
	}
	home := e.P.Home
	block := "\"\"\n\"\" Epitech configuration\n\"\"\n\nif filereadable(glob(\"" + home + "/.vim/epitech.vim\"))\n\tsource " + home +
		"/.vim/epitech.vim\nelse\n\techoerr \"Cant find epitech.vim configuration file\"\nendif\n"
	undo, err := appendOnce(filepath.Join(home, ".vimrc"), "epitech.vim", block)
	if err != nil {
		undo()
		sw.Rollback()
		return fail("could not update ~/.vimrc", "", err)
	}
	if r := sys.Run(ctx, sys.Cmd{Name: "vim", Args: []string{"-es", "-c", "quit"}, Timeout: 15 * time.Second}); r.Err != nil || r.Code != 0 {
		undo()
		sw.Rollback()
		return fail("vim doesn't start with the new config: kept the previous one", "", errors.New(r.Output()))
	}
	sw.Finish()
	fsx.WriteStamp(e.P.StateDir, "vim-epitech", plan.head)
	return updated(netx.Short(plan.stamp), netx.Short(plan.head))
}

func installFix(e *Env, arch string, ubuntu ...string) string {
	return sys.InstallFix(e.OS, arch, ubuntu...)
}
