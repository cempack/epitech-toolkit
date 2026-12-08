// Package cli is the list of epitech's commands and their command lines.
// A new command is one more entry in Commands.
package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/cempack/epitech-toolkit/internal/buildinfo"
	"github.com/cempack/epitech-toolkit/internal/doctor"
	"github.com/cempack/epitech-toolkit/internal/install"
	"github.com/cempack/epitech-toolkit/internal/mem"
	"github.com/cempack/epitech-toolkit/internal/predeliver"
	"github.com/cempack/epitech-toolkit/internal/upgrade"
	"github.com/cempack/epitech-toolkit/internal/window"
	"github.com/cempack/epitech-toolkit/internal/work"
)

// Command is one subcommand.
type Command struct {
	Name    string
	Summary string
	Help    string
	// Run gets the name it was called by ("upgrade") and its arguments.
	Run func(ctx context.Context, name string, args []string) int
}

// Commands are epitech's subcommands, in the order help lists them.
var Commands []*Command

func init() {
	Commands = []*Command{
		{Name: "predeliver", Summary: "check a project the way the moulinette will", Help: predeliverHelp, Run: runPredeliver},
		{Name: "mem", Summary: "memory errors, leaks and open files, in plain words", Help: memHelp, Run: runMem},
		{Name: "doctor", Summary: "check that the setup works, and how to fix what doesn't", Help: doctorHelp, Run: runDoctor},
		{Name: "upgrade", Summary: "update the Epitech tooling (a weekly timer runs it)", Help: upgradeHelp, Run: runUpgrade},
		{Name: "work", Summary: "study sessions: a pomodoro in the bar, your screens laid out (Omarchy)", Help: work.Usage, Run: runWork},
		{Name: "install", Summary: "set up the commands, the timer and the rest (install.sh runs it)", Help: installHelp, Run: runInstall},
	}
}

// Find is the command with that name, or nil.
func Find(name string) *Command {
	for _, c := range Commands {
		if c.Name == name {
			return c
		}
	}
	return nil
}

// Usage prints the list of commands.
func Usage(w io.Writer) {
	fmt.Fprintf(w, "epitech %s — the Epitech toolkit (github.com/%s)\n\n", buildinfo.Version, buildinfo.Repo)
	fmt.Fprintln(w, "Usage: epitech <command> [options]")
	fmt.Fprintln(w)
	for _, c := range Commands {
		fmt.Fprintf(w, "  %-11s %s\n", c.Name, c.Summary)
	}
	fmt.Fprintf(w, "  %-11s %s\n", "version", "print the version")
	fmt.Fprintf(w, "  %-11s %s\n", "help", "this list, or a command's help: epitech help mem")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Each command also answers to its own name: epitech-predeliver, epitech-mem,")
	fmt.Fprintln(w, "epitech-doctor and epitech-upgrade are links to epitech.")
}

func help(name, text string) {
	fmt.Print(strings.ReplaceAll(text, "NAME", name))
}

func unknown(name, opt, text string) int {
	fmt.Fprintf(os.Stderr, "unknown option: %s\n", opt)
	fmt.Fprint(os.Stderr, strings.ReplaceAll(text, "NAME", name))
	return 2
}

const upgradeHelp = `epitech upgrade — keep the Epitech tooling in sync with the school's dump.

Usage: epitech upgrade [--check] [--force] [--plain] [--window]   (or epitech-upgrade)
  --check   report what would change, change nothing
  --force   reinstall everything even if up to date
  --plain   plain log lines, no live table (the default when not a terminal)
  --window  run in a window of its own (Ghostty, floating), for menus
            and notifications

Managed here, under ~/.local (no sudo):
  epiclang, Banana   the .debs of Epitech's PPA, checked against Launchpad's hashes
  emacs, vim config  Epitech/epitech-emacs and Epitech/vim-epitech, at HEAD
  epitech.nvim       updated through lazy.nvim (other plugins never), with
                     the managed LazyVim spec
  VS Code extension  epitech.vsix, in each of code, codium, code-oss
  epi                cempack/epi's latest release, checked against SHA256SUMS
  epitech            this toolkit, from its latest release (SHA256SUMS)
  Neovim             the copy the installer put in ~/.local (Ubuntu 24.04)
On Ubuntu, apt owns epiclang and Banana when the PPA installed them.
Checked only (the package manager's): Criterion, Teams, the packages
install.sh adds.

Independent steps run at the same time. Every replacement is written beside
the old file, checked, then renamed over it: a failure keeps the old version.
`

func runUpgrade(ctx context.Context, name string, args []string) int {
	var opts upgrade.Options
	inWindow := false
	for _, a := range args {
		switch a {
		case "--window":
			inWindow = true
		case "--check":
			opts.Check = true
		case "--force":
			opts.Force = true
		case "--plain":
			opts.Plain = true
		case "-h", "--help":
			help(name, upgradeHelp)
			return 0
		default:
			return unknown(name, a, upgradeHelp)
		}
	}
	if inWindow {
		cols, rows := upgrade.ScreenSize()
		return openWindow(ctx, "epitech upgrade", "upgrade", args, cols, rows)
	}
	return upgrade.Run(ctx, opts, os.Stdout)
}

// openWindow runs this command again, without --window, in a window of
// its own sized to the screen it draws.
func openWindow(ctx context.Context, title, sub string, args []string, cols, rows int) int {
	self, err := os.Executable()
	if err != nil {
		fmt.Fprintln(os.Stderr, "epitech: can't find this binary:", err)
		return 2
	}
	command := []string{self, sub}
	for _, a := range args {
		if a != "--window" && a != "--plain" {
			command = append(command, a)
		}
	}
	spec := window.Spec{Title: title, Cols: cols, Rows: rows, Command: command, Hold: true}
	if err := window.Open(ctx, spec); err != nil {
		fmt.Fprintln(os.Stderr, "epitech:", err)
		return 1
	}
	return 0
}

const doctorHelp = `epitech doctor — check that the Epitech setup works, and say how to fix
what doesn't.

Usage: epitech doctor [--quick] [--plain] [--window]   (or epitech-doctor)
  --quick   skip the slower checks (compiling Criterion and CSFML tests,
            starting Neovim)
  --plain   plain lines, no live display
  --window  run in a window of its own (Ghostty, floating)

Exit status: 0 when everything required works, 1 otherwise.
`

func runDoctor(ctx context.Context, name string, args []string) int {
	var opts doctor.Options
	inWindow := false
	for _, a := range args {
		switch a {
		case "--window":
			inWindow = true
		case "--quick":
			opts.Quick = true
		case "--plain":
			opts.Plain = true
		case "-h", "--help":
			help(name, doctorHelp)
			return 0
		default:
			return unknown(name, a, doctorHelp)
		}
	}
	if inWindow {
		cols, rows := doctor.ScreenSize(opts.Quick)
		return openWindow(ctx, "epitech doctor", "doctor", args, cols, rows)
	}
	return doctor.Run(ctx, opts, os.Stdout)
}

const predeliverHelp = `epitech predeliver — check a project the way the moulinette will see it.

It works on what is committed: the repository is cloned to a temporary
directory, built and tested there, so a file you forgot to add shows up.

Usage: epitech predeliver [options] [project directory]   (or epitech-predeliver)
  --allowed LIST   the subject's authorized functions ("malloc, free,
                   write(2), sf*"); remembered for this project
  --forget-allowed forget the remembered list
  --run "ARGS"     also run the program with ARGS under valgrind
  --no-tests       skip the unit tests
  --keep           keep the temporary clone and print where it is
  --plain          plain lines, no live display
  -h, --help       show this help

Exit status: 0 when nothing blocks the delivery, 1 otherwise.
`

func runPredeliver(ctx context.Context, name string, args []string) int {
	opts := predeliver.Options{Dir: ".", Tests: true}
	for i := 0; i < len(args); i++ {
		a := args[i]
		next := func() string {
			if i+1 < len(args) {
				i++
				return args[i]
			}
			return ""
		}
		switch {
		case a == "--allowed":
			opts.Allowed = next()
			opts.SetAllowed = true
		case strings.HasPrefix(a, "--allowed="):
			opts.Allowed = strings.TrimPrefix(a, "--allowed=")
			opts.SetAllowed = true
		case a == "--forget-allowed":
			opts.Forget = true
		case a == "--run":
			opts.Run = true
			opts.RunArgs = next()
		case strings.HasPrefix(a, "--run="):
			opts.Run = true
			opts.RunArgs = strings.TrimPrefix(a, "--run=")
		case a == "--no-tests":
			opts.Tests = false
		case a == "--keep":
			opts.Keep = true
		case a == "--plain":
			opts.Plain = true
		case a == "-h" || a == "--help":
			help(name, predeliverHelp)
			return 0
		case strings.HasPrefix(a, "-"):
			return unknown(name, a, predeliverHelp)
		default:
			opts.Dir = a
		}
	}
	return predeliver.Run(ctx, opts, os.Stdout)
}

const memHelp = `epitech mem — run a program and report its memory errors, leaks and open
file descriptors in a few lines, pointing at your own code.

Usage: epitech mem [--asan] [--full] [--plain] [--] PROGRAM [ARGS...]   (or epitech-mem)
  (default)  run under valgrind: invalid reads and writes, uninitialised
             values, bad frees, leaks, file descriptors left open
  --asan     rebuild with AddressSanitizer and UndefinedBehaviorSanitizer
             (make re CC="cc -fsanitize=…", your Makefile is not changed),
             run, then make fclean so no sanitized object is reused;
             faster than valgrind and catches stack and global overflows
  --full     print the whole valgrind or sanitizer report too
  --plain    no colours

A bare name is ./name (epitech mem my_ls runs ./my_ls).
The program keeps its terminal: interactive programs (a shell) work.
Exit status: 1 when memory problems were found, else the program's own.
`

func runMem(ctx context.Context, name string, args []string) int {
	var opts mem.Options
	i := 0
parse:
	for ; i < len(args); i++ {
		switch a := args[i]; {
		case a == "--asan":
			opts.ASan = true
		case a == "--full":
			opts.Full = true
		case a == "--plain":
			opts.Plain = true
		case a == "-h" || a == "--help":
			help(name, memHelp)
			return 0
		case a == "--":
			i++
			break parse
		case strings.HasPrefix(a, "-"):
			return unknown(name, a, memHelp)
		default:
			break parse
		}
	}
	if i >= len(args) {
		fmt.Fprint(os.Stderr, strings.ReplaceAll(memHelp, "NAME", name))
		return 2
	}
	opts.Program = args[i]
	opts.Args = args[i+1:]
	return mem.Run(ctx, opts)
}

const installHelp = `epitech install — set up the toolkit for this user (install.sh runs it
once the system packages are in).

Usage: epitech install [--no-upgrade] [--plain]
  --no-upgrade  only the links, launcher and timer: don't run the upgrade
  --plain       plain log lines

It puts epitech in ~/.local/bin with its command names (epitech-upgrade,
epitech-doctor, epitech-predeliver, epitech-mem) linked to it, writes the
epitech-emacs launcher, installs and enables the weekly timer, then runs
epitech upgrade --force. Re-running it is safe. It never uses sudo.
`

func runInstall(ctx context.Context, name string, args []string) int {
	var opts install.Options
	for _, a := range args {
		switch a {
		case "--no-upgrade":
			opts.NoUpgrade = true
		case "--plain":
			opts.Plain = true
		case "-h", "--help":
			help(name, installHelp)
			return 0
		default:
			return unknown(name, a, installHelp)
		}
	}
	return install.Run(ctx, opts, os.Stdout)
}

func runWork(ctx context.Context, name string, args []string) int {
	return work.Main(args, os.Stdout, os.Stderr)
}
