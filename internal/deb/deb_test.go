package deb_test

import (
	"bytes"
	"testing"

	. "github.com/cempack/epitech-toolkit/internal/deb"
	"github.com/cempack/epitech-toolkit/internal/deb/debtest"
)

func TestExtract(t *testing.T) {
	files := map[string]string{
		"usr/bin/epiclang":    "#!/bin/sh\necho epiclang\n",
		"usr/bin/epiclang.py": "print('hi')\n",
	}
	for _, ext := range []string{".zst", ".xz", ".gz", ""} {
		t.Run("data.tar"+ext, func(t *testing.T) {
			deb := debtest.Build(t, ext, files)
			got, err := Extract(deb, "usr/bin/epiclang", "./usr/bin/epiclang.py")
			if err != nil {
				t.Fatal(err)
			}
			for name, want := range files {
				if string(got[name].Data) != want {
					t.Errorf("%s = %q, want %q", name, got[name].Data, want)
				}
			}
			names, err := Names(deb)
			if err != nil || len(names) != 2 {
				t.Errorf("Names = %v, %v", names, err)
			}
		})
	}
}

func TestExtractErrors(t *testing.T) {
	deb := debtest.Build(t, ".zst", map[string]string{"usr/bin/epiclang": "x"})
	tests := []struct {
		name string
		data []byte
		want []string
	}{
		{"not a deb", []byte("<html>rate limited</html>"), []string{"usr/bin/epiclang"}},
		{"empty", nil, []string{"usr/bin/epiclang"}},
		{"truncated", deb[:len(deb)-20], []string{"usr/bin/epiclang"}},
		{"missing file", deb, []string{"usr/bin/epiclang", "usr/bin/epiclang.py"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := Extract(tc.data, tc.want...); err == nil {
				t.Fatal("no error")
			}
		})
	}
}

func TestUnsupportedCompression(t *testing.T) {
	deb := debtest.Build(t, ".zst", map[string]string{"a": "b"})
	deb = bytes.Replace(deb, []byte("data.tar.zst"), []byte("data.tar.lz4"), 1)
	if _, err := Extract(deb, "a"); err == nil {
		t.Fatal("no error for data.tar.lz4")
	}
}
