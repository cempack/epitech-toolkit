package ui

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"
)

// Plain output keeps the tasks' order whatever order they finish in.
func TestPlainBoardOrder(t *testing.T) {
	var out bytes.Buffer
	b := NewPlainBoard(&out, Sections)
	t1 := b.Add("System", "slow")
	t2 := b.Add("System", "fast")
	t3 := b.Add("Editors", "nvim")
	b.Run(context.Background(), func(ctx context.Context) error {
		done := make(chan struct{})
		go func() {
			t2.Done(Line{Mark: OK, Text: "fast"})
			t3.Done(Line{Mark: Fail, Text: "nvim is missing", Fix: "sudo pacman -S neovim"})
			close(done)
		}()
		<-done
		time.Sleep(10 * time.Millisecond)
		t1.Done(Line{Mark: Warn, Text: "slow", Notes: []string{"a note"}}, Line{Mark: Note, Text: "standalone"})
		return nil
	})
	want := "\nSystem\n  ! slow\n    a note\n    standalone\n  ✓ fast\n\nEditors\n  ✗ nvim is missing\n    fix: sudo pacman -S neovim\n"
	if out.String() != want {
		t.Fatalf("got:\n%q\nwant:\n%q", out.String(), want)
	}
}

func TestPlainRows(t *testing.T) {
	var out bytes.Buffer
	b := NewPlainBoard(&out, Rows)
	t1 := b.Add("", "epiclang")
	b.Run(context.Background(), func(ctx context.Context) error {
		t1.Done(Line{Mark: Updated, Text: "1 → 2", Fix: "nothing"})
		return nil
	})
	if !strings.HasPrefix(out.String(), "[up]   epiclang: 1 → 2\n") || !strings.Contains(out.String(), "fix: nothing") {
		t.Fatalf("%q", out.String())
	}
}
