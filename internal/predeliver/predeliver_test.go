package predeliver

import (
	"slices"
	"testing"
)

func TestSubjectDiffers(t *testing.T) {
	organized := &SubjectRules{Allowed: []string{"open", "read", "write", "close", "malloc", "free"}}
	tests := []struct {
		saved []string
		rules *SubjectRules
		want  string
	}{
		{[]string{"close", "free", "malloc", "open", "read", "write"}, organized, ""},
		{[]string{"malloc", "free", "write(2)", "printf"}, organized, "it also allows close open read; yours adds printf"},
		{[]string{"malloc"}, &SubjectRules{Forbidden: []string{"system", "*fork*"}}, "it allows all the libC minus system *fork*"},
		{[]string{"malloc", "sf*"}, &SubjectRules{Allowed: []string{"malloc", "sf*"}, Libraries: []string{"math"}}, "it allows all of the math library"},
	}
	for _, tc := range tests {
		if got := SubjectDiffers(tc.saved, tc.rules); got != tc.want {
			t.Errorf("SubjectDiffers(%v) = %q, want %q", tc.saved, got, tc.want)
		}
	}
}

func TestParseAllowed(t *testing.T) {
	tests := []struct {
		in           string
		names, wrong []string
	}{
		{"malloc, free, write(2), sf*", []string{"free", "malloc", "sf*", "write"}, nil},
		{"malloc free write", []string{"free", "malloc", "write"}, nil},
		{"open;read;close;opendir(3)", []string{"close", "open", "opendir", "read"}, nil},
		{"…", nil, []string{"…"}},
		{"malloc, malloc, free", []string{"free", "malloc"}, nil},
		{"", nil, nil},
	}
	for _, tc := range tests {
		names, wrong := ParseAllowed(tc.in)
		if !slices.Equal(names, tc.names) || !slices.Equal(wrong, tc.wrong) {
			t.Errorf("ParseAllowed(%q) = %v, %v; want %v, %v", tc.in, names, wrong, tc.names, tc.wrong)
		}
	}
}

func TestNormalize(t *testing.T) {
	tests := map[string]string{
		"printf@GLIBC_2.2.5": "printf",
		"__printf_chk":       "printf",
		"__isoc99_scanf":     "scanf",
		"__isoc23_strtol":    "strtol",
		"__assert_fail":      "assert",
		"write":              "write",
	}
	for in, want := range tests {
		if got := Normalize(in); got != want {
			t.Errorf("Normalize(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestMakefileName(t *testing.T) {
	tests := map[string]string{
		"NAME = my_ls\n":                  "my_ls",
		"NAME\t:=\tlibmy.a # the lib\n":   "libmy.a",
		"  NAME=demo\n":                   "demo",
		"NAME = $(BIN_DIR)/demo\n":        "",
		"SRC = a.c\n":                     "",
		"CFLAGS = -W\nNAME = a\nNAME = b": "a",
	}
	for in, want := range tests {
		if got := MakefileName(in); got != want {
			t.Errorf("MakefileName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSynthesis(t *testing.T) {
	out := "[----] tests/test.c:10: Assertion Failed\n\x1b[0;1m[====] Synthesis: Tested: 3 | Passing: 2 | Failing: 1 | Crashing: 0\x1b[0m\n"
	if got := Synthesis(out); got != "Tested: 3 | Passing: 2 | Failing: 1 | Crashing: 0" {
		t.Fatalf("%q", got)
	}
	if got := Synthesis("no criterion here"); got != "" {
		t.Fatalf("%q", got)
	}
}

func TestProvidedLibs(t *testing.T) {
	files := []string{
		"Makefile", "lib/my/Makefile", "lib/my/libmy.a", // built by its folder's Makefile
		"libshell/libshell.a", "libshell/shell.h", // organized: given by the subject
		"libbuilt.a",         // root Makefile's folder
		"out/libnamed.a",     // a rule's target in the root Makefile
		"vendor/libcsfml.so", // given
		"src/main.o",         // not a library
	}
	makefiles := map[string]string{
		"Makefile":        "NAME = organized\nCC := epiclang\nout/libnamed.a: $(OBJ)\n\tar rc $@ $^\n$(NAME): $(OBJ)\n",
		"lib/my/Makefile": "NAME = libmy.a\n",
	}
	got := ProvidedLibs(files, makefiles)
	want := []string{"libshell/libshell.a", "vendor/libcsfml.so"}
	if !slices.Equal(got, want) {
		t.Fatalf("ProvidedLibs = %v, want %v", got, want)
	}
	// A root Makefile whose NAME is the library builds it wherever it sits.
	if got := ProvidedLibs([]string{"build/libx.a"}, map[string]string{"Makefile": "NAME = build/libx.a\n"}); len(got) != 0 {
		t.Fatalf("NAME = build/libx.a: %v should be built", got)
	}

	x := &p{provided: want}
	if !x.mentionsProvided("./libshell/libshell.a: [Banana] [Major] unwanted file (C-O1)") ||
		!x.mentionsProvided("libshell/libshell.a:1:1: [Major] compiled or temporary file in the repository (C-O1)") {
		t.Fatal("reports on libshell/libshell.a should be recognized")
	}
	if x.mentionsProvided("./mylibshell/libshell.a: [Banana] [Major] unwanted file (C-O1)") ||
		x.mentionsProvided("./src/main.o: [Banana] [Major] unwanted file (C-O1)") {
		t.Fatal("reports on other files should be kept")
	}
}

func TestJunk(t *testing.T) {
	junk := []string{"src/main.o", "libmy.a", "a.out", "unit_tests", "vgcore.1234", "#main.c#", "main.c~", ".vscode/settings.json", "src/.DS_Store", "x.gcda"}
	clean := []string{"src/main.c", "include/my.h", "Makefile", "tests/test_unit_tests.c", "docs/a.outline"}
	for _, f := range junk {
		if !junkRe.MatchString(f) {
			t.Errorf("%s should be junk", f)
		}
	}
	for _, f := range clean {
		if junkRe.MatchString(f) {
			t.Errorf("%s shouldn't be junk", f)
		}
	}
}
