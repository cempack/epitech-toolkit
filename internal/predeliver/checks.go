package predeliver

import (
	"context"
	"debug/elf"
	"encoding/json"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/cempack/epitech-toolkit/internal/mem"
	"github.com/cempack/epitech-toolkit/internal/sys"
	"github.com/cempack/epitech-toolkit/internal/ui"
)

var (
	severeRe = regexp.MustCompile(`\[(Fatal|Major)\]`)
	minorRe  = regexp.MustCompile(`\[(Minor|Info)\]`)
)

func (x *p) style(ctx context.Context) []ui.Line {
	sources := splitLines(x.git(ctx, x.clone, "ls-files", "--", "*.c", "*.h").Stdout)
	check := filepath.Join(dataHome(), "nvim", "lazy", "epitech.nvim", "scripts", "check.lua")
	switch {
	case len(sources) == 0:
		return []ui.Line{line(ui.Skip, "no .c or .h file to check")}
	case !sys.Has("epiclang"):
		return []ui.Line{line(ui.Skip, "epiclang not installed")}
	}
	if _, err := os.Stat(check); err == nil && sys.Has("nvim") {
		r := sys.Run(ctx, sys.Cmd{Name: "nvim", Args: []string{"--clean", "--headless", "-l", check, "--ci", x.clone}, Timeout: 30 * time.Minute})
		all := splitLines(r.Stdout + "\n" + r.Stderr)
		summary := ""
		if out := splitLines(r.Stdout); len(out) > 0 {
			summary = strings.TrimPrefix(out[len(out)-1], "Epitech check: ")
		}
		var severe, minor []string
		provided := 0
		for _, l := range all {
			switch {
			case x.mentionsProvided(l):
				provided++ // the subject's library: its C-O1 is expected
			case severeRe.MatchString(l):
				severe = append(severe, l)
			case minorRe.MatchString(l):
				minor = append(minor, l)
			}
		}
		var tail []ui.Line
		if provided > 0 {
			tail = append(tail, note("the C-O1 on the provided library is expected: see Repository"))
		}
		switch {
		case !r.OK() && (len(severe) > 0 || provided == 0):
			return append([]ui.Line{line(ui.Fail, "Banana: %s", summary)}, notes(severe, 10)...)
		case len(minor) > 0:
			return append(append([]ui.Line{line(ui.Warn, "Banana: %s", summary)}, notes(minor, 5)...), tail...)
		case provided > 0:
			return append([]ui.Line{line(ui.OK, "Banana: nothing to report besides the provided library")}, tail...)
		}
		return []ui.Line{line(ui.OK, "Banana: nothing to report")}
	}

	// epiclang on each file, a few at a time.
	reports := make([][]string, len(sources))
	var wg sync.WaitGroup
	sem := make(chan struct{}, max(runtime.NumCPU(), 2))
	for i, f := range sources {
		wg.Go(func() {
			sem <- struct{}{}
			defer func() { <-sem }()
			r := sys.Run(ctx, sys.Cmd{Name: "epiclang", Args: []string{"-x", "c", "-fsyntax-only", "-I", "include", f}, Dir: x.clone, Timeout: 2 * time.Minute})
			var got []string
			for _, l := range splitLines(r.Stdout + "\n" + r.Stderr) {
				if strings.Contains(l, "[Banana]") {
					got = append(got, l)
				}
			}
			slices.Sort(got)
			reports[i] = slices.Compact(got)
		})
	}
	wg.Wait()
	var all, severe []string
	for _, r := range reports {
		all = append(all, r...)
	}
	for _, l := range all {
		if severeRe.MatchString(l) {
			severe = append(severe, l)
		}
	}
	switch {
	case len(all) == 0:
		return []ui.Line{line(ui.OK, "Banana: nothing to report")}
	case len(severe) > 0:
		return append([]ui.Line{line(ui.Fail, "Banana: %s, Fatal or Major among them", ui.Count(len(all), "report"))}, notes(severe, 10)...)
	}
	return append([]ui.Line{line(ui.Warn, "Banana: %s", ui.Count(len(all), "Minor or Info report"))}, notes(all, 5)...)
}

func dataHome() string {
	if d := os.Getenv("XDG_DATA_HOME"); d != "" {
		return d
	}
	return filepath.Join(os.Getenv("HOME"), ".local", "share")
}

var (
	allowedSplit = regexp.MustCompile(`[,;\s]+`)
	argSuffix    = regexp.MustCompile(`\([0-9a-z]*\)$`)
	funcName     = regexp.MustCompile(`^[A-Za-z_*][A-Za-z0-9_*]*$`)
	chkRe        = regexp.MustCompile(`^__(.*)_chk$`)
	isocRe       = regexp.MustCompile(`^__isoc(99|23)_`)
	ignoredRe    = regexp.MustCompile(`^(__libc_start_main|__gmon_start__|_ITM_.*|__cxa_finalize|__cxa_atexit|__stack_chk_(fail|guard)|_Jv_RegisterClasses|__gcov_.*|__asan_.*|__ubsan_.*|__lsan_.*|__sanitizer_.*|__ctype_(b|tolower|toupper)_loc|_GLOBAL_OFFSET_TABLE_|__dso_handle|__libc_csu_.*|_init|_fini|_start|__data_start|__bss_start|_edata|_end|_IO_stdin_used|__TMC_END__|__progname.*|__errno_location|stdin|stdout|stderr|environ|optarg|optind|opterr|optopt|errno)$`)
)

// ParseAllowed turns the subject's list ("malloc, free, write(2), sf*")
// into names and patterns; what isn't a function name is returned apart.
func ParseAllowed(list string) (names, invalid []string) {
	for _, f := range allowedSplit.Split(list, -1) {
		f = argSuffix.ReplaceAllString(f, "")
		if f == "" {
			continue
		}
		if funcName.MatchString(f) {
			names = append(names, f)
		} else {
			invalid = append(invalid, f)
		}
	}
	slices.Sort(names)
	return slices.Compact(names), invalid
}

// Normalize turns a symbol the toolchain wrote into the name in your code:
// __printf_chk is printf, __isoc99_scanf is scanf, __assert_fail is assert.
func Normalize(sym string) string {
	if i := strings.IndexByte(sym, '@'); i >= 0 {
		sym = sym[:i]
	}
	sym = chkRe.ReplaceAllString(sym, "$1")
	sym = isocRe.ReplaceAllString(sym, "")
	if sym == "__assert_fail" {
		sym = "assert"
	}
	return sym
}

// ExternalFunctions are the functions a binary or a library calls from
// outside, under the names your code uses.
func ExternalFunctions(ctx context.Context, target string) []string {
	var raw []string
	if strings.HasSuffix(target, ".a") {
		defined := map[string]bool{}
		for _, l := range splitLines(sys.Quick(ctx, time.Minute, "nm", target).Stdout) {
			if f := strings.Fields(l); len(f) == 3 && strings.ContainsAny(f[1], "TDBRWV") {
				defined[f[2]] = true
			}
		}
		for _, l := range splitLines(sys.Quick(ctx, time.Minute, "nm", "-u", target).Stdout) {
			if f := strings.Fields(l); len(f) == 2 && f[0] == "U" && !defined[f[1]] {
				raw = append(raw, f[1])
			}
		}
	} else if f, err := elf.Open(target); err == nil {
		// Only functions: variables such as stderr or environ live in the
		// binary itself and aren't on an authorized-functions list.
		syms, _ := f.DynamicSymbols()
		for _, s := range syms {
			if s.Section == elf.SHN_UNDEF && elf.ST_TYPE(s.Info) == elf.STT_FUNC {
				raw = append(raw, s.Name)
			}
		}
		f.Close()
	} else {
		for _, l := range splitLines(sys.Quick(ctx, time.Minute, "nm", "-u", target).Stdout) {
			if f := strings.Fields(l); len(f) > 0 {
				raw = append(raw, f[len(f)-1])
			}
		}
	}
	var out []string
	for _, s := range raw {
		n := Normalize(s)
		if n != "" && !ignoredRe.MatchString(n) {
			out = append(out, n)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// objectUsers are the sources (.c, from their .o) under dir that call sym.
func objectUsers(dir, sym string) []string {
	var users []string
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() && d.Name() == ".git" {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(p, ".o") {
			return nil
		}
		f, err := elf.Open(p)
		if err != nil {
			return nil
		}
		defer f.Close()
		syms, _ := f.Symbols()
		for _, s := range syms {
			if s.Section != elf.SHN_UNDEF {
				continue
			}
			n := Normalize(s.Name)
			if n == "__errno_location" {
				n = "errno"
			}
			if n == sym {
				rel, _ := filepath.Rel(dir, p)
				users = append(users, strings.TrimSuffix(rel, ".o")+".c")
				break
			}
		}
		return nil
	})
	slices.Sort(users)
	return users
}

func readAllowed(file string) []string {
	b, err := os.ReadFile(file)
	if err != nil {
		return nil
	}
	return splitLines(string(b))
}

func matches(name string, patterns []string) bool {
	for _, p := range patterns {
		if ok, _ := path.Match(p, name); ok {
			return true
		}
	}
	return false
}

// SubjectRules is what `epi allowed --json` reads in the project's subject.
type SubjectRules struct {
	Project   string   `json:"project"`
	Subject   string   `json:"subject"`
	Allowed   []string `json:"allowed"`
	Forbidden []string `json:"forbidden"`
	Libraries []string `json:"libraries"` // allowed whole: "math"
	Note      string   `json:"note"`
}

// subjectRules asks epi for the rules in the subject it filed for this
// project; nil and the reason when there are none to use.
func (x *p) subjectRules(ctx context.Context) (*SubjectRules, string) {
	if !sys.Has("epi") {
		return nil, "epi isn't installed, so the subject couldn't be read"
	}
	r := sys.Run(ctx, sys.Cmd{Name: "epi", Args: []string{"allowed", "--json", x.root}, Timeout: time.Minute})
	var rules SubjectRules
	if err := json.Unmarshal([]byte(r.Stdout), &rules); err != nil {
		msg := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(ansiRe.ReplaceAllString(sys.FirstLine(r.Stderr), "")), "✗"))
		switch {
		case strings.Contains(msg, `"--json"`):
			return nil, "epi is too old to read the subject: epitech upgrade"
		case msg == "":
			return nil, "epi couldn't read the subject"
		}
		return nil, "epi couldn't read the subject: " + msg
	}
	if len(rules.Allowed) == 0 && len(rules.Forbidden) == 0 {
		return nil, "no authorized functions found in " + filepath.Base(rules.Subject)
	}
	return &rules, ""
}

// SubjectDiffers says how a saved list differs from the subject's rules,
// "" when they agree.
func SubjectDiffers(saved []string, rules *SubjectRules) string {
	if len(rules.Allowed) == 0 {
		return "it allows all the libC minus " + strings.Join(rules.Forbidden, " ")
	}
	subject, _ := ParseAllowed(strings.Join(rules.Allowed, " "))
	mine, _ := ParseAllowed(strings.Join(saved, " "))
	var parts []string
	if missing := without(subject, mine); len(missing) > 0 {
		parts = append(parts, "it also allows "+strings.Join(missing, " "))
	}
	if extra := without(mine, subject); len(extra) > 0 {
		parts = append(parts, "yours adds "+strings.Join(extra, " "))
	}
	for _, lib := range rules.Libraries {
		parts = append(parts, "it allows all of the "+lib+" library")
	}
	return strings.Join(parts, "; ")
}

// without is a's names that aren't in b.
func without(a, b []string) []string {
	var out []string
	for _, n := range a {
		if !slices.Contains(b, n) {
			out = append(out, n)
		}
	}
	return out
}

// denylist checks a subject that allows the whole libC minus some
// functions (my_sudo): only those may not be called.
func (x *p) denylist(ctx context.Context, used, banned []string, policy, source string) []ui.Line {
	var bad []string
	for _, sym := range used {
		if matches(sym, banned) {
			bad = append(bad, sym)
		}
	}
	list := strings.Join(banned, " ")
	if len(bad) == 0 {
		return []ui.Line{line(ui.OK, "no forbidden function (%s)", list), note(strings.TrimSpace(policy + " From " + source))}
	}
	out := []ui.Line{line(ui.Fail, "forbidden functions: %s", strings.Join(bad, " ")), note("forbidden list: " + list),
		note(`from ` + source + `; if that's wrong: epitech predeliver --allowed "…"`)}
	for _, sym := range bad {
		users := strings.Join(objectUsers(x.clone, sym), " ")
		if users == "" {
			users = "in a library you link"
		}
		out = append(out, note(sym+": "+users))
	}
	return out
}

var lddRe = regexp.MustCompile(`=>\s*(\S+)`)

// LibrarySymbols are the functions a library the binary links exports:
// "math" is the libm ldd shows for it. None when it isn't linked.
func LibrarySymbols(ctx context.Context, bin, lib string) []string {
	name := "lib" + lib + ".so"
	if lib == "math" {
		name = "libm.so"
	}
	var file string
	for _, l := range splitLines(sys.Quick(ctx, time.Minute, "ldd", bin).Stdout) {
		if m := lddRe.FindStringSubmatch(l); m != nil && strings.HasPrefix(filepath.Base(m[1]), name) {
			file = m[1]
			break
		}
	}
	if file == "" {
		return nil
	}
	var out []string
	for _, l := range splitLines(sys.Quick(ctx, time.Minute, "nm", "-D", "--defined-only", file).Stdout) {
		if f := strings.Fields(l); len(f) == 3 && strings.ContainsAny(f[1], "TtWiV") {
			out = append(out, Normalize(f[2]))
		}
	}
	return out
}

func (x *p) functions(ctx context.Context) []ui.Line {
	var out []ui.Line
	if x.opts.Forget {
		os.Remove(x.allowed)
		out = append(out, note("forgot the remembered list"))
	}
	if x.opts.Allowed != "" {
		names, invalid := ParseAllowed(x.opts.Allowed)
		os.MkdirAll(filepath.Dir(x.allowed), 0o755)
		content := ""
		if len(names) > 0 {
			content = strings.Join(names, "\n") + "\n"
		}
		os.WriteFile(x.allowed, []byte(content), 0o644)
		if len(invalid) > 0 {
			out = append(out, line(ui.Warn, "not function names, left out: %s", strings.Join(invalid, " ")))
		}
		out = append(out, note("remembered for this project (--forget-allowed to drop it)"))
	}
	if !x.built || x.name == "" {
		return append(out, line(ui.Skip, "nothing built to inspect"))
	}
	x.make(ctx)
	bin := filepath.Join(x.clone, x.name)
	used := ExternalFunctions(ctx, bin)
	var allowed []string
	extra := map[string]bool{} // whole libraries' functions (libm)
	source, extraNote := "", ""
	if _, err := os.Stat(x.allowed); err == nil {
		allowed = readAllowed(x.allowed)
		// The saved list wins, but a subject that says otherwise is shown.
		if rules, _ := x.subjectRules(ctx); rules != nil {
			if d := SubjectDiffers(allowed, rules); d != "" {
				out = append(out, line(ui.Warn, "your saved list isn't the subject's: %s", d),
					note(filepath.Base(rules.Subject)+" read by epi; to use it instead: epitech predeliver --forget-allowed"))
			}
		}
	} else {
		rules, why := x.subjectRules(ctx)
		if rules == nil {
			list := strings.Join(used, " ")
			if list == "" {
				list = "nothing"
			}
			return append(out,
				line(ui.Warn, "no list of authorized functions for this project; it calls: %s", list),
				note(why),
				note(`set it once from the subject: epitech predeliver --allowed "malloc, free, write"`))
		}
		source = filepath.Base(rules.Subject) + ", read by epi"
		if len(rules.Allowed) == 0 {
			return append(out, x.denylist(ctx, used, rules.Forbidden, rules.Note, source)...)
		}
		allowed = rules.Allowed
		for _, lib := range rules.Libraries {
			syms := LibrarySymbols(ctx, bin, lib)
			for _, s := range syms {
				extra[s] = true
			}
			extraNote += " + all of the " + lib + " library"
		}
	}
	var forbidden, generated []string
	for _, sym := range used {
		if matches(sym, allowed) || extra[sym] {
			continue
		}
		// The compiler writes some calls itself: printf("text\n") becomes
		// puts, printf("%c", c) putchar, fprintf with a plain string fputs
		// or fwrite, and `char buf[64] = {0}` or a struct copy memset or
		// memcpy.
		switch sym {
		case "puts", "putchar":
			if matches("printf", allowed) {
				generated = append(generated, sym+" (from printf)")
				continue
			}
		case "fputs", "fputc", "fwrite":
			if matches("fprintf", allowed) {
				generated = append(generated, sym+" (from fprintf)")
				continue
			}
		case "memset", "memcpy", "memmove":
			out = append(out, line(ui.Warn, "%s isn't authorized, but the compiler emits it for array initializers and struct copies: check you don't call it", sym))
			continue
		}
		forbidden = append(forbidden, sym)
	}
	if len(generated) > 0 {
		out = append(out, note("compiler substitutions accepted: "+strings.Join(generated, " ")))
	}
	list := strings.Join(allowed, " ") + extraNote
	if len(forbidden) == 0 {
		out = append(out, line(ui.OK, "only authorized functions (%s)", list))
		if source != "" {
			out = append(out, note("from "+source))
		}
		return out
	}
	out = append(out, line(ui.Fail, "unauthorized functions: %s", strings.Join(forbidden, " ")), note("authorized list: "+list))
	if source != "" {
		out = append(out, note(`from `+source+`; if that's wrong: epitech predeliver --allowed "…"`))
	}
	for _, sym := range forbidden {
		users := strings.Join(objectUsers(x.clone, sym), " ")
		if users == "" {
			users = "in a library you link"
		}
		hint := ""
		switch sym {
		case "puts", "putchar":
			hint = " (a printf of a plain string or one character compiles to " + sym + ")"
		case "fputs", "fputc", "fwrite":
			hint = " (an fprintf of a plain string compiles to " + sym + ")"
		}
		out = append(out, note(sym+": "+users+hint))
	}
	return out
}

var (
	ansiRe      = regexp.MustCompile(`\x1b\[[0-9;]*m`)
	testsRunRe  = regexp.MustCompile(`(?m)^tests_run[ \t]*:`)
	failLinesRe = regexp.MustCompile(`\[FAIL\]|Assertion|CRASH`)
	coverageRe  = regexp.MustCompile(`^(lines|branches):`)
)

// Synthesis is Criterion's last "Synthesis: …" summary in the output.
func Synthesis(output string) string {
	s := ""
	for _, l := range strings.Split(ansiRe.ReplaceAllString(output, ""), "\n") {
		if i := strings.Index(l, "Synthesis: "); i >= 0 {
			s = strings.TrimSpace(l[i+len("Synthesis: "):])
		} else if strings.Contains(l, "Synthesis") {
			s = strings.TrimSpace(l)
		}
	}
	return s
}

func (x *p) tests(ctx context.Context) []ui.Line {
	if !x.opts.Tests {
		return []ui.Line{line(ui.Skip, "skipped (--no-tests)")}
	}
	mk, _ := os.ReadFile(filepath.Join(x.clone, "Makefile"))
	if !testsRunRe.Match(mk) {
		return []ui.Line{line(ui.Warn, "no tests_run rule: the moulinette runs 'make tests_run' when the subject asks for unit tests")}
	}
	x.make(ctx, "fclean")
	// What the moulinette runs: make tests_run, never ./unit_tests on its
	// own (the two can disagree).
	r := x.make(ctx, "tests_run")
	output := r.Stdout + "\n" + r.Stderr
	syn := Synthesis(output)
	var l ui.Line
	switch {
	case r.OK() && strings.Contains(syn, "Tested: 0 "):
		l = line(ui.Warn, "no test ran (%s): does TEST_SRC list your tests/ files?", syn)
	case r.OK():
		l = line(ui.OK, "tests pass")
		if syn != "" {
			l.Text += ": " + syn
		}
	default:
		l = line(ui.Fail, "tests fail")
		if syn != "" {
			l.Text += ": " + syn
		}
		for _, fl := range splitLines(ansiRe.ReplaceAllString(output, "")) {
			if failLinesRe.MatchString(fl) && len(l.Notes) < 8 {
				l.Notes = append(l.Notes, fl)
			}
		}
		if r.Err != nil {
			l.Notes = append(l.Notes, r.Err.Error())
		}
	}
	if sys.Has("gcovr") && hasFile(x.clone, func(p string) bool { return strings.HasSuffix(p, ".gcda") }) {
		cov := x.coverage(ctx, nil)
		// gcovr reads the data with GCC's gcov, which fails on clang's (CC
		// = epiclang): then llvm-cov reads it.
		if len(cov) == 0 && sys.Has("llvm-cov") {
			cov = x.coverage(ctx, []string{"--gcov-executable", "llvm-cov gcov"})
		}
		for _, c := range cov {
			l.Notes = append(l.Notes, "coverage "+c)
		}
	}
	return []ui.Line{l}
}

func (x *p) coverage(ctx context.Context, extra []string) []string {
	args := append([]string{"-r", ".", "--exclude", "tests/", "-s"}, extra...)
	r := sys.Run(ctx, sys.Cmd{Name: "gcovr", Args: args, Dir: x.clone, Timeout: 5 * time.Minute})
	var out []string
	for _, l := range splitLines(r.Stdout) {
		if coverageRe.MatchString(l) {
			out = append(out, l)
		}
	}
	return out
}

var errorSummary = regexp.MustCompile(`ERROR SUMMARY: (\d+)`)

func (x *p) memory(ctx context.Context) []ui.Line {
	switch {
	case x.name == "":
		return []ui.Line{line(ui.Skip, "no binary to run")}
	case !sys.Has("valgrind"):
		return []ui.Line{line(ui.Skip, "valgrind not installed")}
	}
	x.make(ctx)
	log := filepath.Join(filepath.Dir(x.clone), "valgrind.log")
	args := append([]string{"--leak-check=full", "--show-leak-kinds=definite,indirect", "--errors-for-leak-kinds=definite,indirect",
		"--track-origins=yes", "--log-file=" + log, "./" + x.name}, strings.Fields(x.opts.RunArgs)...)
	os.Remove(log) // an old log's summary mustn't stand in for this run's
	run := sys.Run(ctx, sys.Cmd{Name: "valgrind", Args: args, Dir: x.clone, Timeout: 10 * time.Minute})
	data, _ := os.ReadFile(log)
	errors := ""
	for _, m := range errorSummary.FindAllStringSubmatch(string(data), -1) {
		errors = m[1]
	}
	if errors == "" { // killed (timeout) or valgrind didn't start: no verdict
		why := "valgrind gave no summary"
		if run.Err != nil {
			why += ": " + run.Err.Error()
		}
		return []ui.Line{line(ui.Fail, "%s (did the program hang or wait for input?)", why)}
	}
	if errors == "0" {
		return []ui.Line{line(ui.OK, "no memory errors or leaks")}
	}
	sources := map[string]bool{}
	filepath.WalkDir(x.clone, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(p, ".c") {
			sources[d.Name()] = true
		}
		return nil
	})
	rep := mem.ParseValgrind(string(data), sources, log)
	n, _ := strconv.Atoi(errors)
	l := line(ui.Fail, "%s", ui.Count(n, "memory error"))
	for _, r := range rep.Shown() {
		if len(l.Notes) == 6 {
			break
		}
		if !r.Serious {
			continue
		}
		n := r.Title
		if r.Where != "" {
			n += " at " + r.Where
		} else if r.Origin != "" {
			n += ", " + r.Label + " " + r.Origin
		}
		l.Notes = append(l.Notes, n)
	}
	cmd := strings.TrimSpace("./" + x.name + " " + x.opts.RunArgs)
	l.Notes = append(l.Notes, "details: epitech mem "+cmd)
	return []ui.Line{l}
}
