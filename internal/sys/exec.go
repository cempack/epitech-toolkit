// Package sys runs commands and knows the system packages the installer
// adds, per distribution.
package sys

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

// Result is what a command did.
type Result struct {
	Stdout string
	Stderr string
	Code   int // -1 when it didn't start or was killed
	Err    error
}

// Output is stdout and stderr together, trimmed.
func (r Result) Output() string {
	return strings.TrimSpace(strings.TrimSpace(r.Stdout) + "\n" + strings.TrimSpace(r.Stderr))
}

// OK is true when the command ran and exited 0.
func (r Result) OK() bool { return r.Err == nil && r.Code == 0 }

// Cmd describes a command to run.
type Cmd struct {
	Name    string
	Args    []string
	Dir     string
	Env     []string // added to the environment
	Timeout time.Duration
	Stdin   string
}

// Run runs a command with no terminal: stdin is empty, output is captured.
func Run(ctx context.Context, c Cmd) Result {
	if c.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, c.Timeout)
		defer cancel()
	}
	cmd := exec.CommandContext(ctx, c.Name, c.Args...)
	cmd.Dir = c.Dir
	if len(c.Env) > 0 {
		cmd.Env = append(os.Environ(), c.Env...)
	}
	cmd.Stdin = strings.NewReader(c.Stdin)
	var out, errb bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errb
	cmd.WaitDelay = 2 * time.Second
	err := cmd.Run()
	res := Result{Stdout: out.String(), Stderr: errb.String(), Code: 0}
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) && ee.Exited() {
			res.Code = ee.ExitCode()
		} else {
			res.Code = -1
			res.Err = err
			if ctx.Err() == context.DeadlineExceeded {
				res.Err = fmt.Errorf("%s timed out after %s", c.Name, c.Timeout)
			}
		}
	}
	return res
}

// Quick runs name with args, with a timeout, and returns the result.
func Quick(ctx context.Context, timeout time.Duration, name string, args ...string) Result {
	return Run(ctx, Cmd{Name: name, Args: args, Timeout: timeout})
}

// Has is true when a command is on PATH.
func Has(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}

// FirstLine is the first non-empty line of s.
func FirstLine(s string) string {
	for _, line := range strings.Split(s, "\n") {
		if t := strings.TrimSpace(line); t != "" {
			return t
		}
	}
	return ""
}
