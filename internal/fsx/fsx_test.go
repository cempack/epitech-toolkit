package fsx

import (
	"os"
	"path/filepath"
	"testing"
)

func read(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		return "<missing>"
	}
	return string(b)
}

func TestSwapCommitRollback(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "epiclang")
	b := filepath.Join(dir, "plugin.so")
	os.WriteFile(a, []byte("old a"), 0o755)
	var sw Swap
	if err := sw.AddFile(a, []byte("new a"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := sw.AddFile(b, []byte("new b"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Staged files never match the glob epiclang loads plugins with.
	if m, _ := filepath.Glob(filepath.Join(dir, "*.so")); len(m) != 0 {
		t.Fatalf("staged file looks like a plugin: %v", m)
	}
	if err := sw.Commit(); err != nil {
		t.Fatal(err)
	}
	if read(t, a) != "new a" || read(t, b) != "new b" {
		t.Fatal("not committed")
	}
	if err := sw.Rollback(); err != nil {
		t.Fatal(err)
	}
	if read(t, a) != "old a" || read(t, b) != "<missing>" {
		t.Fatalf("rollback: a=%q b=%q", read(t, a), read(t, b))
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Fatalf("leftovers: %v", entries)
	}
}

func TestSwapDirectory(t *testing.T) {
	dir := t.TempDir()
	dst := filepath.Join(dir, "nvim")
	os.MkdirAll(filepath.Join(dst, "bin"), 0o755)
	os.WriteFile(filepath.Join(dst, "bin", "nvim"), []byte("old"), 0o755)
	staged := TempPath(dst, "new")
	os.MkdirAll(filepath.Join(staged, "bin"), 0o755)
	os.WriteFile(filepath.Join(staged, "bin", "nvim"), []byte("new"), 0o755)
	var sw Swap
	sw.AddStaged(staged, dst)
	if err := sw.Commit(); err != nil {
		t.Fatal(err)
	}
	if read(t, filepath.Join(dst, "bin", "nvim")) != "new" {
		t.Fatal("not swapped")
	}
	sw.Finish()
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Fatalf("leftovers: %v", entries)
	}
}

func TestRotateBackup(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "epiclang")
	backups := filepath.Join(dir, "backups")
	for _, v := range []string{"v1", "v2", "v3", "v4"} {
		os.WriteFile(src, []byte(v), 0o755)
		if err := RotateBackup(backups, "epiclang-bin", src); err != nil {
			t.Fatal(err)
		}
	}
	for i, want := range map[string]string{"1": "v4", "2": "v3", "3": "v2"} {
		if got := read(t, filepath.Join(backups, "epiclang-bin."+i)); got != want {
			t.Errorf("backup .%s = %q, want %q", i, got, want)
		}
	}
	if _, err := os.Stat(filepath.Join(backups, "epiclang-bin.4")); err == nil {
		t.Error("more than three backups")
	}
}

func TestSymlinkAtomicReplacesAScript(t *testing.T) {
	dir := t.TempDir()
	dst := filepath.Join(dir, "epitech-upgrade")
	os.WriteFile(dst, []byte("#!/bin/bash\n"), 0o755)
	if err := SymlinkAtomic("epitech", dst); err != nil {
		t.Fatal(err)
	}
	if l, _ := os.Readlink(dst); l != "epitech" {
		t.Fatalf("link = %q", l)
	}
}
