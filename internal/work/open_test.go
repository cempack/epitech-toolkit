package work

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeHypr opens a window a few polls after each exec_cmd.
type fakeHypr struct {
	mu       sync.Mutex
	clients  []Client
	pending  []pendingWin
	calls    []string
	next     int
	classFor func(cmd string) (string, string)
}

type pendingWin struct {
	c     Client
	polls int
}

func (f *fakeHypr) Monitors() ([]Monitor, error) { return nil, nil }

func (f *fakeHypr) Clients() ([]Client, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var keep []pendingWin
	for _, p := range f.pending {
		if p.polls--; p.polls <= 0 {
			f.clients = append(f.clients, p.c)
		} else {
			keep = append(keep, p)
		}
	}
	f.pending = keep
	return append([]Client(nil), f.clients...), nil
}

func (f *fakeHypr) Dispatch(lua string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, lua)
	if strings.HasPrefix(lua, "hl.dsp.exec_cmd(") {
		class, title := f.classFor(lua)
		f.next++
		c := Client{Address: fmt.Sprintf("0xnew%d", f.next), Class: class, Title: title}
		c.Workspace.ID = 99
		f.pending = append(f.pending, pendingWin{c, 2})
	}
	return nil
}

func (f *fakeHypr) dispatched(sub string) int {
	n := 0
	for _, c := range f.calls {
		if strings.Contains(c, sub) {
			n++
		}
	}
	return n
}

func TestApplyReusesLaunchesAndPlaces(t *testing.T) {
	dir := t.TempDir()
	prompt := filepath.Join(dir, "prompt.md")
	os.WriteFile(prompt, []byte("You are DevDoc Pal"), 0o644)
	spotify := Client{Address: "0xspot", Class: "Spotify"}
	spotify.Workspace.ID = 3
	browser := Client{Address: "0xbrave", Class: "brave-browser"}
	browser.Workspace.ID = 7
	h := &fakeHypr{clients: []Client{spotify, browser}, classFor: func(cmd string) (string, string) {
		switch {
		case strings.Contains(cmd, "ghostty"):
			return TerminalClass, "nvim"
		case strings.Contains(cmd, "gemini"):
			return "chrome-gemini.google.com__-Default", "Gemini"
		case strings.Contains(cmd, "xdg-open"):
			return "org.gnome.Papers", "Some Title"
		}
		return "other", ""
	}}
	var started []string
	var copied string
	var mu sync.Mutex
	o := &Opener{H: h, StateDir: dir, Prompt: prompt, Timeout: 2 * time.Second, Poll: time.Millisecond,
		Project: &Project{Name: "organized", Path: dir, Subject: filepath.Join(dir, "organized.pdf")},
		Start: func(_ context.Context, name string, args ...string) error {
			mu.Lock()
			defer mu.Unlock()
			started = append(started, name+" "+strings.Join(args, " "))
			return nil
		},
		Copy: func(s string) error { copied = s; return nil },
		Have: func(bin string) bool { return bin == "ghostty" || bin == "spotify" },
	}
	plan := PlanLayout([]Monitor{mon("eDP-1", 0, 864, 1920, 1200, 0), mon("HDMI-A-1", 0, 0, 1920, 1080, 5)}, nil, true)
	if err := o.Apply(context.Background(), plan); err != nil {
		t.Fatal(err)
	}
	if n := h.dispatched("hl.dsp.exec_cmd("); n != 3 {
		t.Fatalf("launched %d, want terminal, gemini, subject:\n%s", n, strings.Join(h.calls, "\n"))
	}
	// Spotify sat on 3 already: no move. The browser moves to 4.
	if h.dispatched(`"address:0xspot"`) != 0 || h.dispatched(`workspace = "4", follow = false, window = "address:0xbrave"`) != 1 {
		t.Fatalf("moves:\n%s", strings.Join(h.calls, "\n"))
	}
	if h.dispatched(`hl.dsp.window.fullscreen({ mode = "fullscreen", action = "set"`) != 1 {
		t.Fatal("gemini not fullscreen")
	}
	// The terminal's workspace is brought up before Ghostty starts.
	focusAt, execAt := -1, -1
	for i, c := range h.calls {
		if c == `hl.dsp.focus({ workspace = "51" })` && focusAt < 0 {
			focusAt = i
		}
		if strings.Contains(c, "ghostty") && execAt < 0 {
			execAt = i
		}
	}
	if focusAt < 0 || focusAt > execAt {
		t.Fatalf("focus %d exec %d", focusAt, execAt)
	}
	if last := h.calls[len(h.calls)-1]; last != `hl.dsp.focus({ workspace = "51" })` {
		t.Fatalf("ends on %s", last)
	}
	if len(started) != 2 || !strings.Contains(started[0], "+new-tab --class=org.epitech.work") || !strings.HasSuffix(started[1], "3-omarchy-agent.sh") {
		t.Fatalf("tabs %v", started)
	}
	if copied != "You are DevDoc Pal" {
		t.Fatalf("copied %q", copied)
	}
	script, _ := os.ReadFile(filepath.Join(dir, "tabs", "1-nvim.sh"))
	if !strings.Contains(string(script), "bash -ic 'nvim .'") || !strings.Contains(string(script), "cd "+dir) {
		t.Fatalf("script:\n%s", script)
	}
}

func TestApplyTwiceLaunchesNothing(t *testing.T) {
	dir := t.TempDir()
	mk := func(addr, class, title string, ws int) Client {
		c := Client{Address: addr, Class: class, Title: title}
		c.Workspace.ID = ws
		return c
	}
	h := &fakeHypr{clients: []Client{
		mk("0x1", TerminalClass, "nvim", 51), mk("0x2", "chrome-gemini.google.com__-Default", "Gemini", 1),
		mk("0x3", "org.gnome.Papers", "organized-bootstrap.pdf", 2), mk("0x4", "spotify", "Spotify", 3),
		mk("0x5", "brave-browser", "Intra", 4),
	}, classFor: func(string) (string, string) { return "x", "" }}
	h.clients[1].Fullscreen = 2
	o := &Opener{H: h, StateDir: dir, Timeout: time.Second, Poll: time.Millisecond,
		Project: &Project{Path: dir, Subject: "/s/organized-bootstrap.pdf"},
		Start:   func(context.Context, string, ...string) error { t.Fatal("no tabs"); return nil }}
	plan := PlanLayout([]Monitor{mon("eDP-1", 0, 864, 1920, 1200, 0), mon("HDMI-A-1", 0, 0, 1920, 1080, 5)}, nil, true)
	if err := o.Apply(context.Background(), plan); err != nil {
		t.Fatal(err)
	}
	for _, c := range h.calls {
		if !strings.HasPrefix(c, "hl.dsp.focus(") {
			t.Fatalf("unexpected %s", c)
		}
	}
}

func TestApplyReportsWhatNeverOpened(t *testing.T) {
	h := &fakeHypr{classFor: func(string) (string, string) { return "unrelated", "" }}
	o := &Opener{H: h, StateDir: t.TempDir(), Timeout: 30 * time.Millisecond, Poll: time.Millisecond,
		Start: func(context.Context, string, ...string) error { return nil }}
	plan := Plan{Places: []Placement{{App: AppGemini, Workspace: 3}}}
	o.Apply(context.Background(), plan)
	if len(o.Notes) != 1 || !strings.Contains(o.Notes[0], "gemini didn't open") {
		t.Fatalf("notes %v", o.Notes)
	}
}

func TestMatchers(t *testing.T) {
	o := &Opener{Project: &Project{Subject: "/s/organized.pdf"}}
	cases := []struct {
		app, class, title string
		want              bool
	}{
		{AppSubject, "org.gnome.Papers", "Bootstrap – organized-bootstrap.pdf", false},
		{AppSubject, "org.gnome.Papers", "Organized – organized.pdf", true},
		{AppGemini, "brave-gemini.google.com__-Default", "Gemini", true},
		{AppGemini, "google-chrome", "DevDoc Pal Setup - Google Gemini - Google Chrome", true},
		{AppBrowser, "google-chrome", "DevDoc Pal Setup - Google Gemini - Google Chrome", false},
		{AppBrowser, "brave-origin", "OVHcloud - Brave Origin", true},
		{AppBrowser, "brave-muse.ai__-Default", "Hoot", false},
		{AppSpotify, "spotify", "Spotify Premium", true},
		{AppTerminal, "com.mitchellh.ghostty", "nvim", false},
	}
	for _, c := range cases {
		if got := o.matches(c.app, Client{Class: c.class, Title: c.title}); got != c.want {
			t.Errorf("%s %s %q: %v", c.app, c.class, c.title, got)
		}
	}
}

func TestSubjectAndGeminiMatchExactly(t *testing.T) {
	o := &Opener{Project: &Project{Subject: "/p/a.pdf"}}
	if o.matches(AppSubject, Client{Class: "org.gnome.Papers", Title: "Results – data.pdf"}) {
		t.Error("data.pdf taken for a.pdf")
	}
	if !o.matches(AppSubject, Client{Class: "org.gnome.Papers", Title: "a.pdf"}) {
		t.Error("bare file name title")
	}
	loading := Client{Class: "brave-origin", Title: "gemini.google.com"}
	if !o.matches(AppGemini, loading) || o.matches(AppBrowser, loading) {
		t.Error("loading Gemini window")
	}
}

func TestApplyHonoursTimeoutWhenTabsHang(t *testing.T) {
	h := &fakeHypr{classFor: func(string) (string, string) { return TerminalClass, "" }}
	o := &Opener{H: h, StateDir: t.TempDir(), Timeout: 200 * time.Millisecond, Poll: time.Millisecond,
		Start: func(ctx context.Context, _ string, _ ...string) error { <-ctx.Done(); return ctx.Err() }}
	done := make(chan struct{})
	go func() {
		o.Apply(context.Background(), Plan{Places: []Placement{{App: AppTerminal, Workspace: 1}}})
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Apply hung")
	}
}

func TestApplyTilesFloatingWindows(t *testing.T) {
	papers := Client{Address: "0xp", Class: "org.gnome.Papers", Title: "x – s.pdf", Floating: true}
	papers.Workspace.ID = 2
	h := &fakeHypr{clients: []Client{papers}, classFor: func(string) (string, string) { return "x", "" }}
	o := &Opener{H: h, StateDir: t.TempDir(), Timeout: time.Second, Poll: time.Millisecond, Project: &Project{Subject: "/a/s.pdf"}}
	o.Apply(context.Background(), Plan{Places: []Placement{{App: AppSubject, Workspace: 2}}})
	if h.dispatched(`hl.dsp.window.float({ action = "off", window = "address:0xp" })`) != 1 {
		t.Fatalf("not tiled:\n%s", strings.Join(h.calls, "\n"))
	}
}

// After the tabs open, nvim's tab (the first) is brought back to the front
// by its Ghostty surface id, which its script saved.
func TestFocusFirstTab(t *testing.T) {
	dir := t.TempDir()
	var started []string
	o := &Opener{StateDir: dir, Timeout: time.Second, Poll: time.Millisecond,
		Start: func(_ context.Context, name string, args ...string) error {
			started = append(started, name+" "+strings.Join(args, " "))
			return nil
		}}
	os.MkdirAll(filepath.Join(dir, "tabs"), 0o755)
	os.WriteFile(o.firstSurface(), []byte("93824992"), 0o644)
	o.focusFirstTab(context.Background())
	want := "gdbus call --session --dest org.epitech.work --object-path /org/epitech/work --method org.gtk.Actions.Activate present-surface [<uint64 93824992>] {}"
	if len(started) != 2 || started[0] != want || started[1] != want {
		t.Fatalf("started %q", started)
	}
	started = nil
	os.WriteFile(o.firstSurface(), []byte("1; rm -rf ~"), 0o644)
	o.focusFirstTab(context.Background())
	if len(started) != 0 {
		t.Fatalf("a bad id was used: %q", started)
	}
}
