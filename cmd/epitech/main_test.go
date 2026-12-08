package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The binary, built once, with every command's link beside it.
func build(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	bin := filepath.Join(dir, "epitech")
	cmd := exec.Command("go", "build", "-ldflags", "-X github.com/cempack/epitech-toolkit/internal/buildinfo.Version=0.42", "-o", bin, ".")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	for _, c := range []string{"epitech-upgrade", "epitech-doctor", "epitech-predeliver", "epitech-mem"} {
		os.Symlink("epitech", filepath.Join(dir, c))
	}
	return dir
}

func TestCommandLine(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the binary")
	}
	dir := build(t)
	home := t.TempDir()
	tests := []struct {
		name string
		args []string
		code int
		want string
	}{
		{"version", []string{"epitech", "version"}, 0, "epitech 0.42\n"},
		{"usage", []string{"epitech"}, 0, "Usage: epitech <command>"},
		{"unknown", []string{"epitech", "frobnicate"}, 2, `unknown command "frobnicate"`},
		{"help for a command", []string{"epitech", "help", "mem"}, 0, "Usage: epitech mem"},
		{"through a link", []string{"epitech-upgrade", "--help"}, 0, "Usage: epitech upgrade"},
		{"bad option", []string{"epitech-doctor", "--frob"}, 2, "--frob"},
		{"mem without a program", []string{"epitech-mem"}, 2, "Usage: epitech mem"},
		{"predeliver outside git", []string{"epitech-predeliver", "--plain", home}, 2, "is not inside a git repository"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cmd := exec.Command(filepath.Join(dir, tc.args[0]), tc.args[1:]...)
			cmd.Env = append(os.Environ(), "HOME="+home, "XDG_DATA_HOME="+filepath.Join(home, "data"), "XDG_CONFIG_HOME="+filepath.Join(home, "config"), "GIT_CEILING_DIRECTORIES="+filepath.Dir(home))
			out, _ := cmd.CombinedOutput()
			if code := cmd.ProcessState.ExitCode(); code != tc.code {
				t.Errorf("exit %d, want %d\n%s", code, tc.code, out)
			}
			if !strings.Contains(string(out), tc.want) {
				t.Errorf("no %q in:\n%s", tc.want, out)
			}
		})
	}
}
