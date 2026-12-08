// Command epitech is the Epitech toolkit in one binary: epitech upgrade,
// doctor, predeliver, mem, work and install. Called as epitech-upgrade (an
// older install's link or weekly timer, until the upgrade removes them), it
// runs that command.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/cempack/epitech-toolkit/internal/buildinfo"
	"github.com/cempack/epitech-toolkit/internal/cli"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := run(ctx, os.Args)
	stop()
	os.Exit(code)
}

func run(ctx context.Context, argv []string) int {
	name := filepath.Base(argv[0])
	args := argv[1:]
	if sub, ok := strings.CutPrefix(name, "epitech-"); ok {
		if c := cli.Find(sub); c != nil {
			return c.Run(ctx, c.Name, args)
		}
	}
	if len(args) == 0 {
		cli.Usage(os.Stdout)
		return 0
	}
	switch args[0] {
	case "-h", "--help", "help":
		if len(args) > 1 {
			if c := cli.Find(args[1]); c != nil {
				return c.Run(ctx, c.Name, []string{"--help"})
			}
			fmt.Fprintf(os.Stderr, "epitech: unknown command %q\n\n", args[1])
			cli.Usage(os.Stderr)
			return 2
		}
		cli.Usage(os.Stdout)
		return 0
	case "version", "--version", "-v":
		fmt.Println("epitech " + buildinfo.Version)
		return 0
	}
	c := cli.Find(args[0])
	if c == nil {
		fmt.Fprintf(os.Stderr, "epitech: unknown command %q\n\n", args[0])
		cli.Usage(os.Stderr)
		return 2
	}
	return c.Run(ctx, c.Name, args[1:])
}
