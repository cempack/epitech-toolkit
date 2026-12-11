// Package predeliver checks a project the way the moulinette will see it:
// a clone of what is committed is built, checked against the coding style
// and the authorized functions, and tested.
package predeliver

import (
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/cempack/epitech-toolkit/internal/env"
	"github.com/cempack/epitech-toolkit/internal/sys"
	"github.com/cempack/epitech-toolkit/internal/ui"
)

// Options are the command line's.
type Options struct {
	Dir        string
	Allowed    string // the subject's list, to remember
	SetAllowed bool
	Forget     bool
	Run        bool
	RunArgs    string
	Tests      bool
	Keep       bool
	Plain      bool
}

// p is one run's state.
type p struct {
	opts      Options
	root      string // the repository checked
	clone     string // its clone, where everything is built
	committed bool
	tracked   string // "tracked" or "about to be committed"
	allowed   string // the remembered list's file
	name      string // the Makefile's NAME
	built     bool
	provided  []string // committed libraries no Makefile builds: the subject's
}

func line(m ui.Mark, format string, args ...any) ui.Line {
	return ui.Line{Mark: m, Text: fmt.Sprintf(format, args...)}
}

func note(text string) ui.Line { return ui.Line{Mark: ui.Note, Text: text} }

func notes(lines []string, max int) []ui.Line {
	var out []ui.Line
	for i, l := range lines {
		if i == max {
			break
		}
		out = append(out, note(l))
	}
	return out
}

func (x *p) git(ctx context.Context, dir string, args ...string) sys.Result {
	// core.quotePath=false: file lists keep non-ASCII names as they are
	// ("café.c", not "caf\303\251.c", which no path matches).
	return sys.Run(ctx, sys.Cmd{Name: "git", Args: append([]string{"-C", dir, "-c", "core.quotePath=false"}, args...), Timeout: 2 * time.Minute, Env: []string{"LC_ALL=C"}})
}

func (x *p) make(ctx context.Context, args ...string) sys.Result {
	return sys.Run(ctx, sys.Cmd{Name: "make", Args: args, Dir: x.clone, Timeout: 10 * time.Minute})
}

func splitLines(s string) []string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if strings.TrimSpace(l) != "" {
			out = append(out, l)
		}
	}
	return out
}

// files lists what the moulinette gets: the tracked files, or, before the
// first commit, what `git add -A` would commit.
func (x *p) files(ctx context.Context) []string {
	args := []string{"ls-files"}
	if !x.committed {
		args = append(args, "--cached", "--others", "--exclude-standard")
	}
	return splitLines(x.git(ctx, x.root, args...).Stdout)
}

// Run checks the project and returns 0 when nothing blocks the delivery.
func Run(ctx context.Context, opts Options, out *os.File) int {
	board := ui.NewBoard(out, ui.Sections, opts.Plain)
	return RunOn(ctx, opts, board)
}

// RunOn runs the checks on a board.
func RunOn(ctx context.Context, opts Options, board *ui.Board) int {
	w := board.Out
	th := board.Theme
	if !sys.Has("git") {
		fmt.Fprintln(w, "git is not installed: deliveries are git repositories.")
		return 2
	}
	r := sys.Run(ctx, sys.Cmd{Name: "git", Args: []string{"-C", opts.Dir, "rev-parse", "--show-toplevel"}, Timeout: 30 * time.Second})
	if !r.OK() {
		fmt.Fprintf(w, "%s is not inside a git repository: deliveries are git repositories.\n", opts.Dir)
		return 2
	}
	x := &p{opts: opts, root: strings.TrimSpace(r.Stdout)}
	paths := env.Current()
	allowedDir := filepath.Join(paths.DataHome, "epitech-dump-arch", "allowed")
	x.allowed = filepath.Join(allowedDir, strings.ReplaceAll(x.root, "/", "%"))
	x.committed = x.git(ctx, x.root, "rev-parse", "--verify", "-q", "HEAD").OK()
	x.tracked = "tracked"
	if !x.committed {
		x.tracked = "about to be committed"
	}

	if board.Live {
		fmt.Fprintf(w, "\n %s\n", th.Header("predeliver", paths.Tilde(x.root)))
	} else {
		fmt.Fprintf(w, "epitech predeliver %s\n", x.root)
	}

	tmp, err := os.MkdirTemp("", "epitech-predeliver-")
	if err != nil {
		fmt.Fprintf(w, "no temporary directory: %v\n", err)
		return 1
	}
	if !opts.Keep {
		defer os.RemoveAll(tmp)
	}
	x.clone = filepath.Join(tmp, "project")

	buildTitle := "Build (fresh clone of HEAD)"
	if !x.committed {
		buildTitle = "Build (what git add -A would commit)"
	}
	tRepo := board.Add("Repository", "cloning what's committed…")
	tBuild := board.Add(buildTitle, "building on the clone…")
	tStyle := board.Add("Coding style", "running Banana…")
	tFuncs := board.Add("Authorized functions", "reading the binary's symbols…")
	tTests := board.Add("Unit tests", "running make tests_run…")
	var tMem *ui.Task
	if opts.Run {
		tMem = board.Add("Memory (valgrind ./"+x.nameForTitle()+strings.TrimRight(" "+opts.RunArgs, " ")+")", "running under valgrind…")
	}

	cloneErr := ""
	_ = board.Run(ctx, func(ctx context.Context) error {
		tRepo.Start("")
		if err := x.makeClone(ctx); err != nil {
			cloneErr = err.Error()
			tRepo.Done(line(ui.Fail, "could not clone the repository: %s", err))
			for _, t := range []*ui.Task{tBuild, tStyle, tFuncs, tTests, tMem} {
				if t != nil {
					t.Done()
				}
			}
			return nil
		}
		tRepo.Done(x.repository(ctx)...)

		// The build and the style check both read the clone, and only the
		// build writes to it: they run side by side.
		styleDone := make(chan []ui.Line, 1)
		tStyle.Start("")
		go func() { styleDone <- x.style(ctx) }()
		tBuild.Start("")
		tBuild.Done(x.build(ctx, tBuild)...)
		tStyle.Done(<-styleDone...)

		tFuncs.Start("")
		tFuncs.Done(x.functions(ctx)...)
		tTests.Start("")
		tTests.Done(x.tests(ctx)...)
		if tMem != nil {
			tMem.Start("")
			tMem.Done(x.memory(ctx)...)
		}
		return nil
	})
	if cloneErr != "" {
		return 1
	}

	errors, warnings := 0, 0
	for _, t := range []*ui.Task{tRepo, tBuild, tStyle, tFuncs, tTests, tMem} {
		if t == nil {
			continue
		}
		for _, l := range t.Lines() {
			switch l.Mark {
			case ui.Fail:
				errors++
			case ui.Warn:
				warnings++
			}
		}
	}
	n := ui.Tally(tRepo, tBuild, tStyle, tFuncs, tTests, tMem)
	stats := []ui.Stat{{N: n[ui.OK], Label: "passed", Mark: ui.OK}, {N: warnings, Label: "warnings", One: "warning", Mark: ui.Warn}, {N: errors, Label: "problems", One: "problem", Mark: ui.Fail}}
	var next []string
	if !board.Live {
		fmt.Fprintln(w)
		if opts.Keep {
			fmt.Fprintf(w, "    clone kept in %s\n", x.clone)
		}
	} else if opts.Keep {
		next = append(next, "clone kept in "+x.clone)
	}
	conclude := func(m ui.Mark, head, tail string) {
		if board.Live {
			board.Conclude(m, head, tail, stats, next)
			return
		}
		fmt.Fprintln(w, th.Verdict(m, head, tail))
	}
	if ctx.Err() != nil {
		conclude(ui.Warn, "Cancelled", "")
		return 130
	}
	if errors == 0 {
		tail := ""
		if warnings > 0 {
			tail = " (" + ui.Count(warnings, "warning") + " worth a look)"
		}
		if board.Live && x.committed {
			next = append(next, "git push")
		}
		conclude(ui.OK, "Ready to deliver", tail)
		return 0
	}
	tail := ""
	if warnings > 0 {
		tail = ", " + ui.Count(warnings, "warning")
	}
	conclude(ui.Fail, ui.Count(errors, "problem")+" to fix before delivering", tail)
	return 1
}

// nameForTitle reads NAME from the repository's Makefile before the clone,
// for the memory section's title.
func (x *p) nameForTitle() string {
	b, err := os.ReadFile(filepath.Join(x.root, "Makefile"))
	if err != nil {
		return ""
	}
	return MakefileName(string(b))
}

var nameRe = regexp.MustCompile(`(?m)^[ \t]*NAME[ \t]*:?=[ \t]*([^\s#]*)`)

// MakefileName is the value of NAME in a Makefile, "" when it's computed.
func MakefileName(makefile string) string {
	m := nameRe.FindStringSubmatch(makefile)
	if m == nil || strings.Contains(m[1], "$(") {
		return ""
	}
	return m[1]
}

func (x *p) makeClone(ctx context.Context) error {
	if x.committed {
		r := sys.Run(ctx, sys.Cmd{Name: "git", Args: []string{"clone", "-q", x.root, x.clone}, Timeout: 5 * time.Minute})
		if !r.OK() {
			return fmt.Errorf("%s", sys.FirstLine(r.Stderr))
		}
		return nil
	}
	if err := os.MkdirAll(x.clone, 0o755); err != nil {
		return err
	}
	for _, f := range x.files(ctx) {
		src := filepath.Join(x.root, f)
		st, err := os.Lstat(src)
		if err != nil || st.IsDir() {
			continue
		}
		dst := filepath.Join(x.clone, f)
		os.MkdirAll(filepath.Dir(dst), 0o755)
		if st.Mode()&os.ModeSymlink != 0 {
			if l, err := os.Readlink(src); err == nil {
				os.Symlink(l, dst)
			}
			continue
		}
		b, err := os.ReadFile(src)
		if err != nil {
			continue
		}
		os.WriteFile(dst, b, st.Mode().Perm())
	}
	// A repository again, for the checks that list files with git.
	x.git(ctx, x.clone, "init", "-q")
	x.git(ctx, x.clone, "add", "-A")
	return nil
}

var junkRe = regexp.MustCompile(`(\.(o|a|so|gcda|gcno|gcov|swp|orig)$|~$|(^|/)#[^/]*#$|(^|/)vgcore\.[0-9]+$|(^|/)a\.out$|(^|/)unit_tests$|(^|/)\.(vscode|idea)/|(^|/)\.DS_Store$)`)

var (
	libRe    = regexp.MustCompile(`\.(a|so)$`)
	targetRe = regexp.MustCompile(`(?m)^([^\s:#=]+)[ \t]*::?([^=]|$)`)
)

// ProvidedLibs are the committed libraries (.a, .so) that no Makefile
// builds: a subject that hands you one (organized's libshell.a) asks you to
// push it, so it isn't a build product. A library is built by the
// repository when a Makefile sits in its folder (lib/my/Makefile makes
// lib/my/libmy.a) or names it as its NAME or as a rule's target.
// makefiles maps each tracked Makefile's path to its text.
func ProvidedLibs(files []string, makefiles map[string]string) []string {
	var out []string
	for _, f := range files {
		if libRe.MatchString(f) && !builtByRepo(f, makefiles) {
			out = append(out, f)
		}
	}
	return out
}

func builtByRepo(lib string, makefiles map[string]string) bool {
	dir, base := path.Dir(lib), path.Base(lib)
	for mk, text := range makefiles {
		if path.Dir(mk) == dir || path.Base(MakefileName(text)) == base {
			return true
		}
		for _, m := range targetRe.FindAllStringSubmatch(text, -1) {
			if path.Base(m[1]) == base {
				return true
			}
		}
	}
	return false
}

func isMakefile(f string) bool {
	switch path.Base(f) {
	case "Makefile", "makefile", "GNUmakefile":
		return true
	}
	return false
}

// mentionsProvided is true when a report line is about a provided library
// ("./libshell/libshell.a: [Banana] [Major] unwanted file (C-O1)").
func (x *p) mentionsProvided(l string) bool {
	for _, lib := range x.provided {
		i := strings.Index(l, lib)
		if i >= 0 && (i == 0 || strings.ContainsRune(" \t/", rune(l[i-1]))) {
			return true
		}
	}
	return false
}

func isELFExecutable(path string) bool {
	st, err := os.Stat(path)
	if err != nil || !st.Mode().IsRegular() || st.Mode().Perm()&0o111 == 0 {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	var magic [4]byte
	n, _ := f.Read(magic[:])
	return n == 4 && string(magic[:]) == "\x7fELF"
}

func (x *p) repository(ctx context.Context) []ui.Line {
	var out []ui.Line
	if !x.committed {
		out = append(out, line(ui.Fail, "nothing is committed yet: the moulinette would get an empty repository"),
			note(`git add -A && git commit -m "…"; below, what that would commit is checked`))
	} else {
		branch := strings.TrimSpace(x.git(ctx, x.root, "branch", "--show-current").Stdout)
		shown := branch
		if shown == "" {
			shown = "(detached HEAD)"
		}
		last := strings.TrimSpace(x.git(ctx, x.root, "log", "-1", "--format=%h %s").Stdout)
		out = append(out, line(ui.OK, "branch %s, last commit %s", shown, last))

		changes := splitLines(x.git(ctx, x.root, "status", "--porcelain", "--untracked-files=no").Stdout)
		if len(changes) > 0 {
			out = append(out, line(ui.Warn, "%d tracked file(s) changed but not committed: the moulinette won't see them", len(changes)))
			out = append(out, notes(changes, 5)...)
		} else {
			out = append(out, line(ui.OK, "no uncommitted changes"))
		}

		untracked := splitLines(x.git(ctx, x.root, "ls-files", "--others", "--exclude-standard", "--", "*.c", "*.h", "Makefile", "*/Makefile").Stdout)
		if len(untracked) > 0 {
			out = append(out, line(ui.Fail, "source files never added to git (the build will miss them):"))
			out = append(out, notes(untracked, 10)...)
		} else {
			out = append(out, line(ui.OK, "every .c, .h and Makefile is tracked"))
		}

		if up := x.git(ctx, x.root, "rev-parse", "--abbrev-ref", "@{upstream}"); up.OK() {
			upstream := strings.TrimSpace(up.Stdout)
			ahead := strings.TrimSpace(x.git(ctx, x.root, "rev-list", "--count", "@{upstream}..HEAD").Stdout)
			if ahead != "0" && ahead != "" {
				out = append(out, line(ui.Fail, "%s commit(s) not pushed to %s", ahead, upstream))
			} else {
				out = append(out, line(ui.OK, "everything is pushed to %s", upstream))
			}
		} else {
			if branch == "" {
				out = append(out, line(ui.Warn, "no branch (detached HEAD): 'git switch -c <name>', then 'git push -u origin <name>'"))
			} else {
				out = append(out, line(ui.Warn, "no upstream branch: push with 'git push -u origin %s'", branch))
			}
		}
	}

	// C-O1: files a delivery must not contain.
	files := x.files(ctx)
	makefiles := map[string]string{}
	for _, f := range files {
		if isMakefile(f) {
			if b, err := os.ReadFile(filepath.Join(x.clone, f)); err == nil {
				makefiles[f] = string(b)
			}
		}
	}
	x.provided = ProvidedLibs(files, makefiles)
	var junk []string
	for _, f := range files {
		if slices.Contains(x.provided, f) {
			continue
		}
		if junkRe.MatchString(f) || isELFExecutable(filepath.Join(x.root, f)) {
			junk = append(junk, f)
		}
	}
	slices.Sort(junk)
	junk = slices.Compact(junk)
	if len(junk) > 0 {
		out = append(out, line(ui.Fail, "build products or temporary files %s (C-O1):", x.tracked))
		out = append(out, notes(junk, 10)...)
		if x.committed {
			out = append(out, note("untrack them: git rm --cached <file>, then add their pattern to .gitignore"))
		} else {
			out = append(out, note("add their pattern to .gitignore before committing"))
		}
	} else {
		out = append(out, line(ui.OK, "no build products or temporary files %s", x.tracked))
	}
	if len(x.provided) > 0 {
		out = append(out, line(ui.OK, "provided librar%s %s, built by no Makefile: kept", plural(len(x.provided), "y", "ies"), x.tracked))
		out = append(out, notes(x.provided, 5)...)
		out = append(out, note("a subject that gives you a library asks you to push it: Banana's C-O1 on it is expected"))
	}

	var big []string
	for _, f := range files {
		if st, err := os.Stat(filepath.Join(x.root, f)); err == nil && st.Mode().IsRegular() && st.Size() > 1<<20 {
			big = append(big, fmt.Sprintf("%s (%d MB)", f, st.Size()>>20))
		}
	}
	if len(big) > 0 {
		out = append(out, line(ui.Warn, "large files %s:", x.tracked))
		out = append(out, notes(big, 5)...)
	}

	// banana-check-repo looks at the files on disk: run it on what's
	// delivered, not on the build products lying around in your tree.
	if sys.Has("banana-check-repo") {
		r := sys.Run(ctx, sys.Cmd{Name: "banana-check-repo", Dir: x.clone, Timeout: 5 * time.Minute})
		var rest []string
		skipped, reports := 0, 0
		for _, l := range splitLines(r.Stdout + "\n" + r.Stderr) {
			switch {
			case x.mentionsProvided(l):
				skipped++
			case strings.Contains(l, "[Banana]"):
				reports++
				rest = append(rest, l)
			default:
				rest = append(rest, l)
			}
		}
		switch {
		case r.OK():
			out = append(out, line(ui.OK, "banana-check-repo found nothing"))
		case skipped > 0 && reports == 0:
			out = append(out, line(ui.OK, "banana-check-repo found nothing besides the provided librar%s", plural(len(x.provided), "y", "ies")))
		default:
			out = append(out, line(ui.Fail, "banana-check-repo:"))
			out = append(out, notes(rest, 10)...)
		}
	} else {
		out = append(out, line(ui.Skip, "banana-check-repo not installed"))
	}
	return out
}

var (
	relinkRe  = regexp.MustCompile(`(^|\s)(cc|gcc|clang|epiclang|ar)\s`)
	buildErrs = regexp.MustCompile(`error|Error|No rule`)
)

func stamp(path string) string {
	st, err := os.Stat(path)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%d.%d", st.ModTime().UnixNano(), st.Size())
}

func (x *p) build(ctx context.Context, t *ui.Task) []ui.Line {
	var out []ui.Line
	mk, err := os.ReadFile(filepath.Join(x.clone, "Makefile"))
	if err != nil {
		return []ui.Line{line(ui.Fail, "no Makefile at the root of the repository")}
	}
	x.name = MakefileName(string(mk))
	for _, rule := range []string{"all", "clean", "fclean", "re"} {
		if !x.make(ctx, "-n", rule).OK() {
			out = append(out, line(ui.Fail, "rule '%s' is missing or broken", rule))
		}
	}
	t.Progress("make…")
	r := x.make(ctx)
	if !r.OK() {
		out = append(out, line(ui.Fail, "make fails on a fresh clone (a file missing from git?):"))
		var errs []string
		for _, l := range splitLines(r.Stdout + "\n" + r.Stderr) {
			if buildErrs.MatchString(l) {
				errs = append(errs, l)
			}
		}
		return append(out, notes(errs, 8)...)
	}
	x.built = true
	out = append(out, line(ui.OK, "make succeeds"))
	var warns []string
	for _, l := range splitLines(r.Stdout + "\n" + r.Stderr) {
		if strings.Contains(l, "warning:") && !strings.Contains(l, "[Banana]") {
			warns = append(warns, l)
		}
	}
	if len(warns) > 0 {
		out = append(out, line(ui.Warn, "%d compiler warning(s):", len(warns)))
		out = append(out, notes(warns, 5)...)
	}

	if x.name == "" {
		return append(out, line(ui.Warn, "no NAME = … in the Makefile: can't check the binary"))
	}
	bin := filepath.Join(x.clone, x.name)
	if _, err := os.Stat(bin); err != nil {
		return append(out, line(ui.Fail, "make didn't produce %s", x.name))
	}
	out = append(out, line(ui.OK, "%s is built", x.name))
	t.Progress("make again, to catch a relink…")
	before := stamp(bin)
	again := x.make(ctx)
	switch {
	case !again.OK():
		out = append(out, line(ui.Fail, "a second 'make' fails: %s", lastLine(again.Output())))
	case stamp(bin) != before:
		out = append(out, line(ui.Fail, "a second 'make' rebuilds %s (relink): only rebuild when a source changes", x.name))
	case relinkRe.MatchString(again.Stdout):
		out = append(out, line(ui.Fail, "a second 'make' runs the compiler again (relink)"))
	default:
		out = append(out, line(ui.OK, "no relink on a second 'make'"))
	}
	t.Progress("make clean, fclean, re…")
	x.make(ctx, "clean")
	if hasFile(x.clone, func(p string) bool { return strings.HasSuffix(p, ".o") }) {
		out = append(out, line(ui.Warn, "'make clean' leaves .o files behind"))
	}
	x.make(ctx, "fclean")
	if _, err := os.Stat(bin); err == nil {
		out = append(out, line(ui.Fail, "'make fclean' doesn't remove %s", x.name))
	} else {
		out = append(out, line(ui.OK, "clean and fclean remove what they should"))
	}
	if x.make(ctx, "re").OK() {
		if _, err := os.Stat(bin); err == nil {
			return append(out, line(ui.OK, "make re rebuilds %s", x.name))
		}
	}
	return append(out, line(ui.Fail, "'make re' doesn't rebuild %s", x.name))
}

// hasFile is true when a file under dir (outside .git) matches.
func hasFile(dir string, match func(string) bool) bool {
	found := false
	filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if found {
			return filepath.SkipAll
		}
		if err != nil { // an unreadable folder: skip it, look at the rest
			if d != nil && d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() && d.Name() == ".git" {
			return filepath.SkipDir
		}
		if !d.IsDir() && match(path) {
			found = true
		}
		return nil
	})
	return found
}

// plural picks the ending for n things: plural(1, "y", "ies").
func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// lastLine is the last non-empty line of s.
func lastLine(s string) string {
	l := splitLines(s)
	if len(l) == 0 {
		return "no output"
	}
	return strings.TrimSpace(l[len(l)-1])
}
