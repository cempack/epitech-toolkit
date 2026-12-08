// Package mem runs a program under valgrind (or rebuilt with the
// sanitizers) and reports its memory errors, leaks and open file
// descriptors in a few lines, pointing at the line of your own code.
package mem

import (
	"bufio"
	"context"
	"debug/elf"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/cempack/epitech-toolkit/internal/sys"
	"github.com/cempack/epitech-toolkit/internal/ui"
)

// Options are the command line's.
type Options struct {
	ASan    bool
	Full    bool
	Plain   bool
	Program string
	Args    []string
}

type reporter struct {
	w     io.Writer
	th    *ui.Theme
	paths map[string]string // base name → path of the project's .c files
}

// Run runs the program and prints the report on stderr (stdout and the
// terminal stay the program's). It returns 1 when problems were found, 2
// when nothing could run, else the program's own status.
func Run(ctx context.Context, opts Options) int {
	color := !opts.Plain && ui.WantColor(os.Stderr)
	rp := &reporter{w: os.Stderr, th: ui.NewTheme(os.Stderr, color), paths: sourcePaths(".")}
	if opts.ASan {
		return runASan(ctx, opts, rp)
	}
	return runValgrind(ctx, opts, rp)
}

// sourcePaths maps the base names of the .c files under dir to their paths
// (the first one found for a name wins).
func sourcePaths(dir string) map[string]string {
	out := map[string]string{}
	filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() && d.Name() == ".git" {
			return filepath.SkipDir
		}
		if !d.IsDir() && strings.HasSuffix(path, ".c") {
			if _, ok := out[d.Name()]; !ok {
				out[d.Name()] = strings.TrimPrefix(path, "./")
			}
		}
		return nil
	})
	return out
}

func (rp *reporter) sources() map[string]bool {
	out := map[string]bool{}
	for k := range rp.paths {
		out[k] = true
	}
	return out
}

func joinOpts(ours, theirs string) string {
	if theirs = strings.Trim(theirs, ":"); theirs != "" {
		return ours + ":" + theirs
	}
	return ours
}

// sanitizerReported is true when the output holds a sanitizer report.
func sanitizerReported(log string) bool {
	return strings.Contains(log, "ERROR: AddressSanitizer") || strings.Contains(log, "ERROR: LeakSanitizer") ||
		strings.Contains(log, "runtime error:")
}

// capBuffer keeps the last 8 MB written to it.
type capBuffer struct{ b []byte }

func (c *capBuffer) Write(p []byte) (int, error) {
	c.b = append(c.b, p...)
	if over := len(c.b) - 8<<20; over > 0 {
		c.b = c.b[over:]
	}
	return len(p), nil
}

func (c *capBuffer) String() string { return string(c.b) }

// runProgram runs name with the terminal (stderr also copied to tee when
// it isn't nil) and returns its status the way a shell would, 128 + the
// signal when killed, and that signal. Ctrl+C reaches the program from the
// terminal; if it ignores it, the cancelled ctx stops it (SIGTERM, then
// SIGKILL 3 s later), so epitech mem can always be interrupted.
func runProgram(ctx context.Context, name string, args, env []string, tee io.Writer) (int, syscall.Signal, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
	cmd.WaitDelay = 3 * time.Second
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if tee != nil {
		cmd.Stderr = io.MultiWriter(os.Stderr, tee)
	}
	if env != nil {
		cmd.Env = append(os.Environ(), env...)
	}
	err := cmd.Run()
	if cmd.ProcessState == nil {
		return 127, 0, err
	}
	if ws, ok := cmd.ProcessState.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
		return 128 + int(ws.Signal()), ws.Signal(), nil
	}
	return cmd.ProcessState.ExitCode(), 0, nil
}

func runValgrind(ctx context.Context, opts Options, rp *reporter) int {
	if !sys.Has("valgrind") {
		fmt.Fprintln(rp.w, "valgrind is not installed.")
		return 2
	}
	program := opts.Program
	// `epitech mem my_ls` means ./my_ls, not a my_ls (or valgrind) on PATH.
	if !strings.Contains(program, "/") {
		if st, err := os.Stat(program); err == nil && !st.IsDir() {
			program = "./" + program
		}
	}
	logf, err := os.CreateTemp("", "epitech-mem-*.log")
	if err != nil {
		fmt.Fprintf(rp.w, "epitech mem: no temporary file: %v\n", err)
		return 2
	}
	logPath := logf.Name()
	logf.Close()
	defer removeLog(logPath)
	args := append([]string{"--leak-check=full", "--show-leak-kinds=all", "--track-origins=yes", "--track-fds=yes",
		"--log-file=" + logPath, program}, opts.Args...)
	status, sig, _ := runProgram(ctx, "valgrind", args, nil, nil)
	data, _ := os.ReadFile(logPath)
	log := string(data)
	if opts.Full {
		for _, line := range strings.Split(log, "\n") {
			fmt.Fprintln(rp.w, vgPrefix.ReplaceAllString(line, ""))
		}
	}
	rep := ParseValgrind(log, rp.sources(), logPath)
	if !rep.Ran {
		fmt.Fprintf(rp.w, "\n%s %s", rp.th.Red.Render("✗"), rp.th.Red.Render("valgrind could not run "+program))
		if !strings.Contains(program, "/") {
			fmt.Fprint(rp.w, " "+rp.th.Faint.Render("(no ./"+program+" here: build it first, or give its path)"))
		}
		fmt.Fprintln(rp.w)
		return 2
	}
	return rp.print(program, opts.Args, status, sig, rep, "(--full for valgrind's whole report)")
}

// sanitized is true when the binary was built with AddressSanitizer.
func sanitized(path string) bool {
	f, err := elf.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	for _, get := range []func() ([]elf.Symbol, error){f.DynamicSymbols, f.Symbols} {
		syms, _ := get()
		for _, s := range syms {
			if strings.HasPrefix(s.Name, "__asan_init") {
				return true
			}
		}
	}
	return false
}

// -fsanitize-recover with halt_on_error=0: the program goes on after the
// first error, so the errors after it and the leaks at exit get reported.
const sanFlags = "-g3 -fsanitize=address,undefined -fsanitize-recover=address -fno-omit-frame-pointer"

func runASan(ctx context.Context, opts Options, rp *reporter) int {
	th := rp.th
	if _, err := os.Stat("Makefile"); err != nil {
		fmt.Fprintln(rp.w, "epitech mem --asan rebuilds the project: run it next to the Makefile.")
		return 2
	}
	// A bare name is ./name, even when the build is what makes it appear.
	program := opts.Program
	if !strings.Contains(program, "/") {
		program = "./" + program
	}
	cleanup := func() {
		sys.Run(context.Background(), sys.Cmd{Name: "make", Args: []string{"fclean"}, Timeout: 2 * time.Minute})
	}
	fmt.Fprintln(rp.w, th.Faint.Render("▶ make re with "+sanFlags))
	build := sys.Run(ctx, sys.Cmd{Name: "make", Args: []string{"re", "CC=cc " + sanFlags}, Timeout: 10 * time.Minute})
	if !build.OK() {
		lines := strings.Split(strings.TrimSpace(build.Stdout+"\n"+build.Stderr), "\n")
		if len(lines) > 5 {
			lines = lines[len(lines)-5:]
		}
		for _, l := range lines {
			fmt.Fprintln(rp.w, l)
		}
		fmt.Fprintln(rp.w, th.Red.Render("✗ the sanitized build failed: the Makefile must compile and link with $(CC)"))
		cleanup()
		return 2
	}
	if _, err := os.Stat(program); err != nil {
		fmt.Fprintln(rp.w, th.Red.Render("✗ make re didn't produce "+program)+" "+th.Faint.Render("(is it the Makefile's NAME?)"))
		cleanup()
		return 2
	}
	if !sanitized(program) {
		fmt.Fprintln(rp.w, th.Red.Render("✗ "+program+" was built without the sanitizers: its Makefile calls the compiler by name instead of $(CC), so make re CC=… changes nothing"))
		cleanup()
		return 2
	}
	// The reports go to the terminal as the program runs, and are kept to
	// be read: the sanitizers' log_path is unreliable when ASan and UBSan
	// share a process.
	env := []string{
		"ASAN_OPTIONS=" + joinOpts("detect_leaks=1:print_summary=1:halt_on_error=0", os.Getenv("ASAN_OPTIONS")),
		"UBSAN_OPTIONS=" + joinOpts("print_stacktrace=1", os.Getenv("UBSAN_OPTIONS")),
	}
	var captured capBuffer
	status, sig, _ := runProgram(ctx, program, opts.Args, env, &captured)
	log := captured.String()
	rp.paths = sourcePaths(".")
	cleanup()
	fmt.Fprintln(rp.w, th.Faint.Render("▶ sanitized build removed (make fclean): run make for a normal build"))
	rep := ParseSanitizer(log, rp.sources())
	rep.Ran = true
	code := rp.print(program, opts.Args, status, sig, rep, "(the sanitizers' whole report is above)")
	if code != 1 && sanitizerReported(log) && len(rep.Records) == 0 {
		// A report this parser doesn't know: it's on the terminal above.
		return 1
	}
	return code
}

// print writes the report and returns the exit status.
func (rp *reporter) print(program string, args []string, status int, sig syscall.Signal, rep Report, hint string) int {
	th := rp.th
	w := rp.w
	cmdline := strings.TrimSpace(program + " " + strings.Join(args, " "))
	exit := fmt.Sprintf("(exit %d)", status)
	if sig != 0 { // an exit(200) is an exit, not a signal
		exit = fmt.Sprintf("(killed by signal %d, %s)", int(sig), sig)
	}
	if th.Color {
		fmt.Fprintf(w, "\n %s %s\n", th.Header("mem", cmdline), th.Faint.Render(exit))
	} else {
		fmt.Fprintf(w, "\nepitech mem %s %s\n", cmdline, exit)
	}
	titles := map[Section]string{Crash: "CRASH", Error: "MEMORY ERRORS", Leak: "LEAKS", OpenFD: "FILES LEFT OPEN"}
	shown := rep.Shown()
	for _, sec := range []Section{Crash, Error, Leak, OpenFD} {
		var recs []Record
		for _, r := range shown {
			if r.Section == sec {
				recs = append(recs, r)
			}
		}
		if len(recs) == 0 {
			continue
		}
		var buf strings.Builder
		if th.Color {
			// On a terminal each section is a panel: write it aside first.
			rp.w = &buf
		} else {
			fmt.Fprintf(w, "\n %s\n", th.Bold.Render(titles[sec]))
		}
		for _, r := range recs {
			mark := th.Red.Render("✗")
			if !r.Serious {
				mark = th.Yellow.Render("!")
			}
			fmt.Fprintf(rp.w, "  %s %s", mark, r.Title)
			if r.Note != "" {
				fmt.Fprintf(rp.w, "  %s", th.Faint.Render("("+r.Note+")"))
			}
			fmt.Fprintln(rp.w)
			if sec == Leak || sec == OpenFD {
				rp.location(r.Label, r.Origin)
			} else {
				rp.location("at", r.Where)
				label := r.Label
				if label == "" {
					label = "see"
				}
				rp.location(label, r.Origin)
			}
		}
		if th.Color {
			rp.w = w
			title := strings.ToUpper(titles[sec][:1]) + strings.ToLower(titles[sec][1:])
			var lines []string
			for _, l := range strings.Split(strings.TrimRight(buf.String(), "\n"), "\n") {
				lines = append(lines, strings.TrimPrefix(l, " "))
			}
			fmt.Fprintln(w)
			fmt.Fprintln(w, th.Panel(title, fmt.Sprintf("%d", len(recs)), lines, rp.width()))
		}
	}
	problems, warnings := rep.Counts()
	if th.Color {
		return rp.card(cmdline, rep, problems, warnings, status, hint)
	}
	fmt.Fprintf(w, "\n %s\n", th.Bold.Render("SUMMARY"))
	if rep.Heap != "" {
		fmt.Fprintf(w, "  heap: %s\n", rep.Heap)
	}
	if rep.Reachable != "" && !strings.HasPrefix(rep.Reachable, "0 bytes") {
		fmt.Fprintln(w, "  "+th.Faint.Render("still reachable at exit: "+rep.Reachable+" (not freed, but still pointed to)"))
	}
	switch {
	case problems == 0 && warnings == 0:
		fmt.Fprintln(w, "  "+th.Green.Render("✓ no memory errors, no leaks"))
		return status
	case problems == 0:
		fmt.Fprintln(w, "  "+th.Yellow.Render("! no memory errors or definite leaks, "+ui.Count(warnings, "thing")+" to look at above"))
		return status
	}
	tail := ""
	if warnings > 0 {
		tail = fmt.Sprintf(", %d to look at", warnings)
	}
	fmt.Fprintf(w, "  %s %s\n", th.Red.Render("✗ "+ui.Count(problems, "problem")+tail), th.Faint.Render(hint))
	return 1
}

func (rp *reporter) width() int { return ui.PanelWidth(ui.Width(os.Stderr)) }

// card ends a terminal report: the heap figures in a panel, then the
// summary card. It returns the exit status.
func (rp *reporter) card(cmdline string, rep Report, problems, warnings, status int, hint string) int {
	th, w := rp.th, rp.w
	var heap []string
	if rep.Heap != "" {
		heap = append(heap, th.Muted.Render("heap")+"  "+rep.Heap)
	}
	if rep.Reachable != "" && !strings.HasPrefix(rep.Reachable, "0 bytes") {
		heap = append(heap, ui.Wrap(th.Muted.Render("still reachable")+"  ", "                 ",
			rep.Reachable+th.Faint.Render(" (not freed, but still pointed to)"), ui.Inner(rp.width()))...)
	}
	if len(heap) > 0 {
		fmt.Fprintln(w)
		fmt.Fprintln(w, th.Panel("Heap", "", heap, rp.width()))
	}
	stats := []ui.Stat{{N: problems, Label: "problems", One: "problem", Mark: ui.Fail}, {N: warnings, Label: "to look at", Mark: ui.Warn}}
	var card string
	code := status
	switch {
	case problems == 0 && warnings == 0:
		card = th.Summary(ui.OK, "No memory errors, no leaks", stats, nil, "", rp.width())
	case problems == 0:
		card = th.Summary(ui.Warn, "No memory errors or definite leaks", stats,
			[]string{"the things to look at are above"}, "", rp.width())
	default:
		next := []string{strings.Trim(hint, "()")}
		if strings.Contains(hint, "--full") {
			next = []string{"epitech mem --full " + cmdline}
		}
		card = th.Summary(ui.Fail, ui.Count(problems, "problem")+" in "+cmdline, stats, next, "", rp.width())
		code = 1
	}
	fmt.Fprintln(w)
	fmt.Fprintln(w, card)
	fmt.Fprintln(w)
	return code
}

// location prints "label file.c:12 in name" and the line of code there.
// For a local variable, valgrind only knows the function (its line is the
// function's opening brace), so the function is named instead.
func (rp *reporter) location(label, where string) {
	if where == "" {
		return
	}
	th := rp.th
	at, fn, _ := strings.Cut(where, " in ")
	if label == "a local variable of" {
		fmt.Fprintf(rp.w, "      %s %s %s\n", th.Faint.Render("the value is a local variable of"), th.Cyan.Render(fn), th.Faint.Render("("+at+"), never set"))
		return
	}
	fmt.Fprintf(rp.w, "      %s %s\n", th.Faint.Render(label), th.Cyan.Render(where))
	rp.sourceLine(at)
}

func (rp *reporter) sourceLine(at string) {
	file, lineStr, ok := strings.Cut(at, ":")
	if !ok {
		return
	}
	path := rp.paths[file]
	if path == "" {
		return
	}
	var n int
	if _, err := fmt.Sscanf(lineStr, "%d", &n); err != nil || n <= 0 {
		return
	}
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for i := 1; sc.Scan(); i++ {
		if i == n {
			text := strings.TrimLeft(sc.Text(), " \t")
			if text == "" {
				return
			}
			if r := []rune(text); len(r) > 70 {
				text = string(r[:70])
			}
			fmt.Fprintf(rp.w, "        %s %s\n", rp.th.Faint.Render(fmt.Sprintf("%5d │", n)), text)
			return
		}
	}
}

// removeLog deletes valgrind's log and the core dump it writes beside it
// (<log>.core.<pid>) when the program crashes: the crash is in the report.
func removeLog(logPath string) {
	os.Remove(logPath)
	cores, _ := filepath.Glob(logPath + ".core.*")
	for _, core := range cores {
		os.Remove(core)
	}
}
