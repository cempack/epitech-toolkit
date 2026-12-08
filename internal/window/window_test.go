package window

import (
	"slices"
	"testing"
)

func TestFit(t *testing.T) {
	tests := []struct {
		cols, rows int
		s          Screen
		wc, wr     int
	}{
		{100, 30, Screen{}, 100, 30},                // no screen: as asked
		{100, 30, Screen{W: 1536, H: 864}, 100, 30}, // fits
		{100, 60, Screen{W: 1536, H: 864}, 100, 38}, // too tall: 85% of the height
		{300, 30, Screen{W: 1280, H: 800}, 135, 30}, // too wide: 90% of the width
		{10, 3, Screen{W: 1536, H: 864}, 40, 10},    // never tiny
	}
	for _, tc := range tests {
		c, r := Fit(tc.cols, tc.rows, tc.s)
		if c != tc.wc || r != tc.wr {
			t.Errorf("Fit(%d, %d, %v) = %d, %d; want %d, %d", tc.cols, tc.rows, tc.s, c, r, tc.wc, tc.wr)
		}
	}
}

// The window is sized in cells at 10.5pt, never in pixels.
func TestArgs(t *testing.T) {
	got := Args(Spec{Title: "epitech upgrade", Cols: 100, Rows: 31, Command: []string{"/bin/epitech", "upgrade"}, Hold: true})
	want := []string{"--class=fr.epitech.toolkit", "--gtk-single-instance=false", "--font-size=10.5",
		"--window-width=100", "--window-height=31", "--title=epitech upgrade", "--wait-after-command=true",
		"-e", "/bin/epitech", "upgrade"}
	if !slices.Equal(got, want) {
		t.Fatalf("got  %q\nwant %q", got, want)
	}
}
