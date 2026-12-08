package mem

import (
	"os"
	"path/filepath"
	"testing"
)

func fixture(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestParseValgrind(t *testing.T) {
	tests := []struct {
		file     string
		sources  []string
		want     []Record
		problems int
		warnings int
		heap     string
	}{
		{
			file:    "valgrind-leak.log",
			sources: []string{"leak.c"},
			want: []Record{
				{Section: Leak, Serious: true, Title: "5 bytes in 1 block definitely lost", Label: "allocated at", Origin: "leak.c:6 in main"},
			},
			problems: 1,
			heap:     "2 allocs, 1 frees, 13 bytes allocated",
		},
		{
			file:    "valgrind-crash.log",
			sources: []string{"crash.c"},
			want: []Record{
				{Section: Error, Serious: true, Title: "reads 4 bytes outside valid memory", Where: "crash.c:5 in get_first", Note: "address 0x0: a NULL pointer"},
				{Section: Crash, Serious: true, Title: "segmentation fault (SIGSEGV)", Where: "crash.c:5 in get_first", Note: "address 0x0: a NULL pointer"},
			},
			// The invalid read is the crash: shown (and counted) once.
			problems: 1,
		},
		{
			file:    "valgrind-fd.log",
			sources: []string{"fd.c"},
			want: []Record{
				{Section: OpenFD, Title: "file descriptor 3 (fd.c) never closed", Label: "opened at", Origin: "fd.c:7 in main"},
				{Section: Leak, Serious: true, Title: "16 bytes in 1 block definitely lost", Label: "allocated at", Origin: "fd.c:6 in main"},
			},
			problems: 1,
			warnings: 1,
		},
		{
			file:    "valgrind-uninit.log",
			sources: []string{"uninit.c"},
			want: []Record{
				{Section: Error, Serious: true, Title: "a condition reads an uninitialised value", Where: "uninit.c:9 in main", Label: "a local variable of", Origin: "uninit.c:4 in main"},
				{Section: Error, Serious: true, Title: "writes 4 bytes outside valid memory", Where: "uninit.c:11 in main", Note: "0 bytes after a block of size 16 alloc'd", Label: "block allocated at", Origin: "uninit.c:6 in main"},
				{Section: Error, Serious: true, Title: "frees memory that is not allocated (freed twice?)", Where: "uninit.c:13 in main", Note: "0 bytes inside a block of size 16 free'd", Label: "first freed at", Origin: "uninit.c:12 in main"},
				{Section: Leak, Serious: true, Title: "8 bytes in 1 block definitely lost", Label: "allocated at", Origin: "uninit.c:14 in main"},
			},
			problems: 4,
		},
	}
	for _, tc := range tests {
		t.Run(tc.file, func(t *testing.T) {
			src := map[string]bool{}
			for _, s := range tc.sources {
				src[s] = true
			}
			rep := ParseValgrind(fixture(t, tc.file), src, "")
			if !rep.Ran {
				t.Fatal("ERROR SUMMARY not seen")
			}
			var got []Record
			for _, r := range rep.Records {
				got = append(got, r)
			}
			if len(got) != len(tc.want) {
				t.Fatalf("got %d records, want %d:\n%+v", len(got), len(tc.want), got)
			}
			for i := range got {
				if got[i] != tc.want[i] {
					t.Errorf("record %d:\n got %+v\nwant %+v", i, got[i], tc.want[i])
				}
			}
			p, w := rep.Counts()
			if p != tc.problems || w != tc.warnings {
				t.Errorf("counts = %d problems, %d warnings; want %d, %d", p, w, tc.problems, tc.warnings)
			}
			if tc.heap != "" && rep.Heap != tc.heap {
				t.Errorf("heap = %q, want %q", rep.Heap, tc.heap)
			}
		})
	}
}

// A "possibly lost" leak and an open descriptor are warnings: the verdict
// can't say "no leaks" while listing them.
func TestPossiblyLostIsAWarning(t *testing.T) {
	log := `==1== Memcheck, a memory error detector
==1==
==1== 32 bytes in 1 blocks are possibly lost in loss record 1 of 1
==1==    at 0x48808A8: malloc (vg_replace_malloc.c:446)
==1==    by 0x400115A: main (list.c:6)
==1==
==1== Open file descriptor 3: /tmp/data
==1==    at 0x49A1F5E: open (open64.c:41)
==1==    by 0x4001163: main (list.c:9)
==1==
==1== ERROR SUMMARY: 0 errors from 0 contexts (suppressed: 0 from 0)
`
	rep := ParseValgrind(log, map[string]bool{"list.c": true}, "")
	p, w := rep.Counts()
	if p != 0 || w != 2 {
		t.Fatalf("counts = %d problems, %d warnings; want 0, 2: %+v", p, w, rep.Records)
	}
}

func TestOpenFDsTheProgramDidntOpen(t *testing.T) {
	log := `==1== Open file descriptor 1: /dev/pts/1
==1==    <inherited from parent>
==1==
==1== Open file descriptor 4: /tmp/epitech-mem.log
==1==    <inherited from parent>
==1==
==1== Open file descriptor 5: /tmp/x
==1==    <inherited from parent>
==1==
==1== ERROR SUMMARY: 0 errors from 0 contexts (suppressed: 0 from 0)
`
	rep := ParseValgrind(log, nil, "/tmp/epitech-mem.log")
	if len(rep.Records) != 0 {
		t.Fatalf("records = %+v, want none", rep.Records)
	}
}

func TestParseSanitizer(t *testing.T) {
	src := map[string]bool{"main.c": true}
	tests := []struct {
		file string
		want []Record
	}{
		{"asan-overflow.txt", []Record{
			{Section: Error, Serious: true, Title: "undefined behaviour: index 4 out of bounds for type 'char [4]'", Where: "main.c:18 in main"},
			{Section: Error, Serious: true, Title: "undefined behaviour: store to address 0x7b4d4e1f0024 with insufficient space for an object of type 'char'", Where: "main.c:18 in main"},
			{Section: Error, Serious: true, Title: "writes 1 byte outside valid memory: stack-buffer-overflow", Where: "main.c:18 in main", Note: "is located in stack of thread T0 at offset 36 in frame"},
		}},
		{"lsan-leak.txt", []Record{
			{Section: Leak, Serious: true, Title: "5 bytes in 1 block definitely lost", Label: "allocated at", Origin: "main.c:11 in main"},
		}},
		{"ubsan.txt", []Record{
			{Section: Error, Serious: true, Title: "undefined behaviour: signed integer overflow: 2147483647 + 2 cannot be represented in type 'int'", Where: "main.c:15"},
		}},
	}
	for _, tc := range tests {
		t.Run(tc.file, func(t *testing.T) {
			rep := ParseSanitizer(fixture(t, tc.file), src)
			if len(rep.Records) != len(tc.want) {
				t.Fatalf("got %d records, want %d:\n%+v", len(rep.Records), len(tc.want), rep.Records)
			}
			for i, r := range rep.Records {
				w := tc.want[i]
				// Addresses change from run to run: titles are compared on
				// their start.
				if r.Section != w.Section || r.Title[:min(40, len(r.Title))] != w.Title[:min(40, len(w.Title))] || r.Where != w.Where || r.Origin != w.Origin {
					t.Errorf("record %d:\n got %+v\nwant %+v", i, r, w)
				}
			}
		})
	}
}
