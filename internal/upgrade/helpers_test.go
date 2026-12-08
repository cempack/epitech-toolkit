package upgrade

import (
	"strings"
	"testing"
)

func TestPatchEpiclangPy(t *testing.T) {
	src := "import os\nEPICLANG_PLUGINS_DIRS = [\n    '/usr/lib/epiclang/plugins',\n    '/usr/local/lib/epiclang/plugins',\n]\nBASE_COMMAND = 'clang-21'\n"
	got, err := PatchEpiclangPy([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), "os.path.expanduser('~/.local/lib/epiclang/plugins'),\n]") || !strings.Contains(string(got), "'/usr/lib/epiclang/plugins'") {
		t.Fatalf("not patched:\n%s", got)
	}
	again, err := PatchEpiclangPy(got)
	if err != nil || string(again) != string(got) {
		t.Fatal("patching twice changed it")
	}
	if _, err := PatchEpiclangPy([]byte("EPICLANG_PLUGINS_DIRS = ['/elsewhere']\n")); err == nil {
		t.Fatal("a changed layout must be refused")
	}
}

func TestAddLexicalCookie(t *testing.T) {
	tests := []struct{ in, want string }{
		// The header line is kept: the cookie is a new first line.
		{";;; epitech.el --- Epitech settings\n(setq x 1)\n", lexicalCookie + "\n;;; epitech.el --- Epitech settings\n(setq x 1)\n"},
		{"(require 'cc-mode)\n", lexicalCookie + "\n(require 'cc-mode)\n"},
		{";;; a.el --- x  -*- lexical-binding: t; -*-\n", ";;; a.el --- x  -*- lexical-binding: t; -*-\n"},
		{"", lexicalCookie + "\n"},
	}
	for _, tc := range tests {
		if got := string(AddLexicalCookie([]byte(tc.in))); got != tc.want {
			t.Errorf("AddLexicalCookie(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestCompareToolkit(t *testing.T) {
	tests := []struct {
		a, b string
		want int
	}{
		{"0.9", "0.10", -1},
		{"0.12", "toolkit-v0.12", 0},
		{"dev", "0.1", -1},
		{"0.3", "0.2", 1},
	}
	for _, tc := range tests {
		if got := CompareToolkit(tc.a, tc.b); got != tc.want {
			t.Errorf("CompareToolkit(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestStepPlan(t *testing.T) {
	var names []string
	for _, s := range Steps() {
		names = append(names, s.Name)
	}
	want := "epitech epiclang banana emacs config vim config neovim epitech.nvim vs code epi criterion teams packages work mode timer"
	if strings.Join(names, " ") != want {
		t.Fatalf("steps = %v", names)
	}
	// The Neovim copy is only kept current where the installer put it.
	e := &Env{}
	e.P.LegacyDir = t.TempDir()
	for _, s := range Steps() {
		if s.Name == "neovim" && s.When(e) {
			t.Fatal("neovim step without a copy in ~/.local")
		}
	}
}
