// Package doctor checks that the Epitech setup works — a Criterion test
// compiles and runs, Banana reports, the plugin loads — and gives the
// command that fixes each problem. The checks run at the same time and are
// shown in sections, in order.
package doctor

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/cempack/epitech-toolkit/internal/buildinfo"
	"github.com/cempack/epitech-toolkit/internal/env"
	"github.com/cempack/epitech-toolkit/internal/sys"
	"github.com/cempack/epitech-toolkit/internal/ui"
	"github.com/cempack/epitech-toolkit/internal/upgrade"
)

// Options are the command line's.
type Options struct {
	Quick bool // skip compiling tests and starting Neovim
	Plain bool
}

// d is what the checks share.
type d struct {
	p        env.Paths
	os       env.OS
	quick    bool
	tmp      string
	reinst   string
	cfFix    string
	nvimFix  string
	lazyFix  string
	tmpN     int
	tmpMu    sync.Mutex
	pathOnce sync.Once
}

func (x *d) fix(arch string, ubuntu ...string) string { return sys.InstallFix(x.os, arch, ubuntu...) }

func (x *d) dir(name string) string {
	x.tmpMu.Lock()
	x.tmpN++
	n := x.tmpN
	x.tmpMu.Unlock()
	dir := filepath.Join(x.tmp, fmt.Sprintf("%s-%d", name, n))
	os.MkdirAll(dir, 0o755)
	return dir
}

func good(format string, args ...any) ui.Line {
	return ui.Line{Mark: ui.OK, Text: fmt.Sprintf(format, args...)}
}

func bad(text, fix string) ui.Line { return ui.Line{Mark: ui.Fail, Text: text, Fix: fix} }
func meh(text, fix string) ui.Line { return ui.Line{Mark: ui.Warn, Text: text, Fix: fix} }

// need: ✓ when the command is there, ✗ with the fix when it's missing.
func need(name, fix string) ui.Line {
	if sys.Has(name) {
		return good("%s", name)
	}
	return bad(name+" is missing", fix)
}

// want: like need, but missing is only a warning.
func want(name, fix string) ui.Line {
	if sys.Has(name) {
		return good("%s", name)
	}
	return meh(name+" is missing", fix)
}

type check struct {
	group string
	label string
	run   func(ctx context.Context, x *d) []ui.Line
}

func one(f func(ctx context.Context, x *d) ui.Line) func(ctx context.Context, x *d) []ui.Line {
	return func(ctx context.Context, x *d) []ui.Line { return []ui.Line{f(ctx, x)} }
}

func checks(quick bool) []check {
	cs := []check{
		{"System", "PATH", one(checkPath)},
		{"System", "distribution", one(checkOS)},
		{"Compiling and testing", "gcc", one(func(_ context.Context, x *d) ui.Line { return need("gcc", x.fix("gcc", "build-essential")) })},
		{"Compiling and testing", "clang", one(func(_ context.Context, x *d) ui.Line { return need("clang", x.fix("clang")) })},
		{"Compiling and testing", "make", one(func(_ context.Context, x *d) ui.Line { return need("make", x.fix("make", "build-essential")) })},
		{"Compiling and testing", "clang-format", one(checkClangFormat)},
		{"Compiling and testing", "valgrind", one(func(_ context.Context, x *d) ui.Line { return need("valgrind", x.fix("valgrind")) })},
		{"Compiling and testing", "gdb", one(func(_ context.Context, x *d) ui.Line { return need("gdb", x.fix("gdb")) })},
		{"Compiling and testing", "gcovr", one(func(_ context.Context, x *d) ui.Line {
			return want("gcovr", x.fix("gcovr")+" (coverage reports)")
		})},
	}
	if !quick {
		cs = append(cs,
			check{"Compiling and testing", "compiling a Criterion test", checkCriterion},
			check{"Compiling and testing", "compiling a CSFML program", checkCSFML},
		)
	}
	cs = append(cs,
		check{"Coding style", "epiclang", one(checkEpiclang)},
		check{"Coding style", "banana-check-repo", one(func(_ context.Context, x *d) ui.Line {
			return need("banana-check-repo", "epitech-upgrade --force")
		})},
		check{"Coding style", "Vim config", one(checkVimConfig)},
		check{"Editors", "emacs", one(func(_ context.Context, x *d) ui.Line { return need("emacs", x.fix("emacs")) })},
		check{"Editors", "epitech-emacs", one(func(_ context.Context, x *d) ui.Line { return need("epitech-emacs", x.reinst) })},
		check{"Editors", "vim", one(func(_ context.Context, x *d) ui.Line { return need("vim", x.fix("vim")) })},
		check{"Editors", "nvim", one(checkNvim)},
		check{"Editors", "LazyVim", one(checkLazyVim)},
		check{"Editors", "Epitech spec", one(checkSpec)},
		check{"Editors", "epitech.nvim", checkEpitechNvim},
		check{"Editors", "mbake", one(func(_ context.Context, x *d) ui.Line { return want("mbake", x.reinst+" (Makefile formatter)") })},
		check{"Editors", "VS Code", checkVSCode},
		check{"Git and GitHub", "git", one(func(_ context.Context, x *d) ui.Line { return need("git", x.fix("git")) })},
		check{"Git and GitHub", "git identity", one(checkGitIdentity)},
		check{"Git and GitHub", "SSH key", one(checkSSHKey)},
		check{"Git and GitHub", "lazygit", one(func(_ context.Context, x *d) ui.Line { return want("lazygit", x.lazyFix) })},
		check{"Git and GitHub", "gh", one(checkGH)},
		check{"Git and GitHub", "epi", one(checkEpi)},
		check{"Updates", "epitech", checkToolkit},
		check{"Updates", "weekly timer", one(checkTimer)},
		check{"Updates", "epitech-predeliver", one(func(_ context.Context, x *d) ui.Line { return need("epitech-predeliver", x.reinst) })},
		check{"Updates", "epitech-mem", one(func(_ context.Context, x *d) ui.Line { return need("epitech-mem", x.reinst) })},
	)
	return cs
}

// Run runs the checks and returns 0 when everything required works.
func Run(ctx context.Context, opts Options, out *os.File) int {
	board := ui.NewBoard(out, ui.Sections, opts.Plain)
	return RunOn(ctx, opts, board)
}

// RunOn runs the checks on a board.
func RunOn(ctx context.Context, opts Options, board *ui.Board) int {
	tmp, err := os.MkdirTemp("", "epitech-doctor-")
	if err != nil {
		fmt.Fprintf(board.Out, "epitech doctor: no temporary directory: %v\n", err)
		return 2
	}
	defer os.RemoveAll(tmp)
	x := &d{p: env.Current(), os: env.DetectOS(), quick: opts.Quick, tmp: tmp}
	x.reinst = "re-run the installer (install.sh, see the README)"
	if x.os == env.Ubuntu {
		x.cfFix = "uv tool install 'clang-format>=21' (or " + x.reinst + ")"
		x.nvimFix = x.reinst + ": it installs Neovim's release in ~/.local"
		x.lazyFix = x.reinst
	} else {
		x.cfFix = "sudo pacman -S clang"
		x.nvimFix = "sudo pacman -S neovim"
		x.lazyFix = "sudo pacman -S lazygit"
	}

	th := board.Theme
	if board.Live {
		fmt.Fprintf(board.Out, "\n %s\n", th.Header("doctor", buildinfo.Version))
	} else {
		fmt.Fprintln(board.Out, "epitech-doctor")
	}
	cs := checks(opts.Quick)
	tasks := make([]*ui.Task, len(cs))
	for i, c := range cs {
		tasks[i] = board.Add(c.group, c.label)
	}
	_ = board.Run(ctx, func(ctx context.Context) error {
		g := new(errgroup.Group)
		g.SetLimit(8)
		for i, c := range cs {
			g.Go(func() error {
				tasks[i].Start("")
				tasks[i].Done(c.run(ctx, x)...)
				return nil
			})
		}
		return g.Wait()
	})
	n := ui.Tally(tasks...)
	fails, warns := n[ui.Fail], n[ui.Warn]
	stats := []ui.Stat{{N: n[ui.OK], Label: "working", Mark: ui.OK}, {N: warns, Label: "optional", Mark: ui.Warn}, {N: fails, Label: "to fix", Mark: ui.Fail}}
	if fails == 0 {
		tail := ""
		if warns > 0 {
			tail = fmt.Sprintf(" (%d optional thing(s) above)", warns)
		}
		var next []string
		if warns > 0 {
			next = []string{"the optional things above each say how to add them"}
		}
		board.Conclude(ui.OK, "Everything required works", tail, stats, next)
		return 0
	}
	tail := ""
	if warns > 0 {
		tail = fmt.Sprintf(", %d optional", warns)
	}
	board.Conclude(ui.Fail, fmt.Sprintf("%d thing(s) to fix", fails), tail, stats,
		[]string{"run the fix under each ✗ above, then epitech doctor again"})
	return 1
}

func checkPath(_ context.Context, x *d) ui.Line {
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if dir == x.p.Bin {
			return good("~/.local/bin is on PATH")
		}
	}
	return bad("~/.local/bin is not on PATH: epiclang and the epitech-* commands won't be found",
		`add 'export PATH="$HOME/.local/bin:$PATH"' to your shell's rc file`)
}

func checkOS(_ context.Context, x *d) ui.Line {
	switch x.os {
	case env.Arch:
		return good("Arch-based system (%s)", env.PrettyName())
	case env.Ubuntu:
		return good("Ubuntu-based system (%s)", env.PrettyName())
	}
	return meh("neither Arch nor Ubuntu: the installer's package step won't run here", "")
}

var versionRe = regexp.MustCompile(`version ([0-9]+)`)

func checkClangFormat(ctx context.Context, x *d) ui.Line {
	if !sys.Has("clang-format") {
		return bad("clang-format is missing", x.cfFix)
	}
	r := sys.Quick(ctx, 10*time.Second, "clang-format", "--version")
	m := versionRe.FindStringSubmatch(r.Stdout)
	n := 0
	if m != nil {
		n, _ = strconv.Atoi(m[1])
	}
	if n >= 21 {
		return good("clang-format %d", n)
	}
	return bad(fmt.Sprintf("clang-format %d is too old: the Epitech style needs 21 or newer", n), x.cfFix)
}

var buildErrRe = regexp.MustCompile(`error|undefined|cannot find`)

// buildAndRun compiles src with flags and runs it: ✓, or ✗ with what the
// compiler or the program said; the package to install is only suggested
// when a header or the library itself is missing.
func buildAndRun(ctx context.Context, x *d, pkg, name, src, label string, flags ...string) []ui.Line {
	dir := x.dir(name)
	c := filepath.Join(dir, name+".c")
	bin := filepath.Join(dir, name)
	os.WriteFile(c, []byte(src), 0o644)
	r := sys.Run(ctx, sys.Cmd{Name: "cc", Args: append([]string{"-o", bin, c}, flags...), Timeout: 2 * time.Minute})
	if !r.OK() {
		out := r.Output()
		if r.Err != nil {
			out = r.Err.Error()
		}
		l := bad(label+": it doesn't build", "")
		if strings.Contains(out, "No such file or directory") || strings.Contains(out, "cannot find -l") || strings.Contains(out, "headers are missing") || r.Err != nil {
			l.Fix = pkg
		}
		n := 0
		for _, line := range strings.Split(out, "\n") {
			if buildErrRe.MatchString(line) && n < 4 {
				l.Notes = append(l.Notes, line)
				n++
			}
		}
		return []ui.Line{l}
	}
	run := sys.Run(ctx, sys.Cmd{Name: bin, Dir: dir, Timeout: time.Minute})
	if !run.OK() {
		l := bad(fmt.Sprintf("%s: it builds but exits with status %d", label, run.Code), "")
		for i, line := range strings.Split(run.Output(), "\n") {
			if i < 4 && line != "" {
				l.Notes = append(l.Notes, line)
			}
		}
		return []ui.Line{l}
	}
	return []ui.Line{good("%s: compiles and runs", label)}
}

const criterionTest = `#include <criterion/criterion.h>

Test(doctor, works)
{
    cr_assert_eq(1, 1);
}
`

func checkCriterion(ctx context.Context, x *d) []ui.Line {
	if !sys.Has("cc") {
		return []ui.Line{bad("Criterion (a test): no cc to build it", x.fix("gcc", "build-essential"))}
	}
	return buildAndRun(ctx, x, x.fix("criterion", "epitech-criterion"), "test", criterionTest, "Criterion (a test)", "-lcriterion")
}

const csfmlTest = `#if __has_include(<CSFML/System.h>)
    #include <CSFML/System.h>
#elif __has_include(<SFML/System.h>)
    #include <SFML/System.h>
#else
    #error "CSFML headers are missing (neither CSFML/System.h nor SFML/System.h)"
#endif

int main(void)
{
    sfClock *clock = sfClock_create();

    sfClock_destroy(clock);
    return 0;
}
`

func checkCSFML(ctx context.Context, x *d) []ui.Line {
	// CSFML 3 (Ubuntu 26.04, Arch) has its headers in CSFML/, CSFML 2
	// (Ubuntu 24.04) in SFML/: the test takes whichever is there.
	label := "CSFML"
	for _, dir := range []string{"/usr/include", "/usr/local/include"} {
		if _, err := os.Stat(filepath.Join(dir, "CSFML", "System.h")); err == nil {
			label = "CSFML 3"
			break
		}
		if _, err := os.Stat(filepath.Join(dir, "SFML", "System.h")); err == nil {
			label = "CSFML 2"
			break
		}
	}
	if !sys.Has("cc") {
		return []ui.Line{bad(label+" (a program using sfClock): no cc to build it", x.fix("gcc", "build-essential"))}
	}
	return buildAndRun(ctx, x, x.fix("csfml", "libcsfml-dev"), "csfml", csfmlTest, label+" (a program using sfClock)", "-lcsfml-system")
}

func checkEpiclang(ctx context.Context, x *d) ui.Line {
	if !sys.Has("epiclang") {
		return bad("epiclang is missing", "epitech-upgrade --force")
	}
	dir := x.dir("style")
	src := filepath.Join(dir, "style.c")
	os.WriteFile(src, []byte("int main()\n{\n    return 0;\n}\n"), 0o644)
	r := sys.Run(ctx, sys.Cmd{Name: "epiclang", Args: []string{"-x", "c", "-fsyntax-only", src}, Dir: dir, Timeout: time.Minute})
	if strings.Contains(r.Stdout+r.Stderr, "[Banana]") {
		return good("epiclang reports Banana's checks")
	}
	l := bad("epiclang runs but Banana reports nothing on a file that breaks the style", "epitech-upgrade --force")
	if out := sys.FirstLine(r.Stderr); out != "" {
		l.Notes = []string{out}
	}
	return l
}

func checkVimConfig(_ context.Context, x *d) ui.Line {
	if _, err := os.Stat(filepath.Join(x.p.Home, ".vim", "epitech.vim")); err == nil {
		return good("Epitech Vim config (~/.vim/epitech.vim, also used by the Neovim formatter)")
	}
	return bad("~/.vim/epitech.vim is missing: Neovim's formatter needs it", "epitech-upgrade --force")
}

func checkNvim(ctx context.Context, x *d) ui.Line {
	if !sys.Has("nvim") {
		return bad("nvim is missing", x.nvimFix)
	}
	if !upgrade.NeovimOK(ctx, "nvim") {
		return bad("Neovim is older than 0.11.2, which LazyVim needs", x.nvimFix)
	}
	return good("nvim %s", upgrade.NeovimVersion(ctx, "nvim"))
}

func checkLazyVim(_ context.Context, x *d) ui.Line {
	if _, err := os.Stat(filepath.Join(x.p.ConfigHome, "nvim", "lua", "config", "lazy.lua")); err == nil {
		return good("LazyVim configuration")
	}
	return meh("no LazyVim configuration in "+filepath.Join(x.p.ConfigHome, "nvim"), x.reinst+" (an existing non-LazyVim config is left alone)")
}

func checkSpec(_ context.Context, x *d) ui.Line {
	if _, err := os.Stat(filepath.Join(x.p.ConfigHome, "nvim", "lua", "plugins", "epitech-dump-arch.lua")); err == nil {
		return good("Epitech plugin spec for LazyVim")
	}
	return meh("the Epitech plugin spec isn't installed", x.reinst)
}

func checkEpitechNvim(ctx context.Context, x *d) []ui.Line {
	if _, err := os.Stat(filepath.Join(x.p.DataHome, "nvim", "lazy", "epitech.nvim")); err != nil {
		return []ui.Line{meh("epitech.nvim isn't installed yet", "start nvim once: lazy.nvim installs it")}
	}
	lines := []ui.Line{good("epitech.nvim installed by lazy.nvim")}
	if !x.quick && sys.Has("nvim") {
		r := sys.Run(ctx, sys.Cmd{Name: "nvim", Args: []string{"--headless", "+lua local ok = pcall(require, 'epitech'); if not ok then vim.cmd('cquit 1') end", "+qa"}, Timeout: time.Minute})
		if r.OK() {
			lines = append(lines, good("epitech.nvim loads in your Neovim"))
		} else {
			lines = append(lines, bad("epitech.nvim doesn't load in your Neovim", "open nvim and run :Lazy sync, then :checkhealth"))
		}
	}
	return lines
}

func checkVSCode(ctx context.Context, x *d) []ui.Line {
	var lines []ui.Line
	for _, cli := range upgrade.VSCodeCLIs {
		if !sys.Has(cli) {
			continue
		}
		if v := upgrade.VSCodeInstalled(ctx, cli); v != "" {
			lines = append(lines, good("Epitech extension installed in %s (%s)", cli, v))
		} else {
			lines = append(lines, meh(cli+" has no Epitech extension", "epitech-upgrade --force"))
		}
	}
	return lines
}

func gitConfig(ctx context.Context, key string) string {
	return strings.TrimSpace(sys.Quick(ctx, 5*time.Second, "git", "config", "--global", key).Stdout)
}

func checkGitIdentity(ctx context.Context, x *d) ui.Line {
	if !sys.Has("git") {
		return bad("git has no name or email: git is missing", x.fix("git"))
	}
	name, email := gitConfig(ctx, "user.name"), gitConfig(ctx, "user.email")
	if name != "" && email != "" {
		return good("git identity: %s <%s>", name, email)
	}
	return bad("git has no name or email: commits will be refused or anonymous",
		`git config --global user.name "First Last" && git config --global user.email first.last@epitech.eu`)
}

func checkSSHKey(_ context.Context, x *d) ui.Line {
	keys, _ := filepath.Glob(filepath.Join(x.p.Home, ".ssh", "id_*.pub"))
	if len(keys) > 0 {
		return good("SSH key (%s)", x.p.Tilde(keys[0]))
	}
	return meh("no SSH key: you'll need one to push to your Epitech repositories",
		"ssh-keygen -t ed25519, then add ~/.ssh/id_ed25519.pub to GitHub and the intranet")
}

func checkGH(ctx context.Context, x *d) ui.Line {
	if !sys.Has("gh") {
		return meh("gh is missing", x.fix("github-cli", "gh"))
	}
	if sys.Quick(ctx, 20*time.Second, "gh", "auth", "status").OK() {
		return good("gh, logged in")
	}
	return meh("gh isn't logged in", "gh auth login")
}

func checkEpi(ctx context.Context, x *d) ui.Line {
	path, err := exec.LookPath("epi")
	if err != nil {
		return meh("epi is missing (clones your projects and files their subjects)", "epitech-upgrade --force")
	}
	return good("epi %s", upgrade.EpiVersion(ctx, path))
}

func checkToolkit(ctx context.Context, x *d) []ui.Line {
	var lines []ui.Line
	if _, err := os.Stat(filepath.Join(x.p.Bin, "epitech")); err == nil {
		l := good("epitech %s", buildinfo.Version)
		if bad := upgrade.LinkProblems(x.p.Bin); len(bad) > 0 {
			l = meh("not linked to epitech: "+strings.Join(bad, ", "), "epitech install --no-upgrade")
		}
		lines = append(lines, l)
	}
	lines = append(lines, need("epitech-upgrade", x.reinst))
	return lines
}

func checkTimer(ctx context.Context, x *d) ui.Line {
	if !sys.Has("systemctl") || !sys.Quick(ctx, 10*time.Second, "systemctl", "--user", "is-enabled", "epitech-upgrade.timer").OK() {
		return meh("the weekly update timer isn't enabled", "systemctl --user enable --now epitech-upgrade.timer")
	}
	r := sys.Quick(ctx, 10*time.Second, "systemctl", "--user", "list-timers", "epitech-upgrade.timer", "--no-legend")
	if f := strings.Fields(r.Stdout); len(f) >= 3 {
		return good("weekly update timer enabled (next: %s %s %s)", f[0], f[1], f[2])
	}
	return good("weekly update timer enabled")
}

// ScreenSize is the size in cells of what doctor draws on a terminal: the
// header, one panel per section, the summary card.
func ScreenSize(quick bool) (cols, rows int) {
	rows = 2 + 1 + 9 + 2
	last := ""
	for _, c := range checks(quick) {
		if c.group != last {
			rows += 2
			last = c.group
		}
		rows++
	}
	return ui.PanelWidth(1000) + 4, rows
}
