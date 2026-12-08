package work

import (
	"reflect"
	"testing"
)

func mon(name string, x, y, w, h, block int) Monitor {
	return Monitor{Name: name, X: x, Y: y, Width: w, Height: h, Block: block}
}

var all = map[string]bool{}

func places(p Plan) map[string]int {
	out := map[string]int{}
	for _, pl := range p.Places {
		out[pl.App] = pl.Workspace
	}
	return out
}

func TestSingleScreen(t *testing.T) {
	p := PlanLayout([]Monitor{mon("eDP-1", 0, 0, 1920, 1200, 0)}, all, true)
	want := map[string]int{AppTerminal: 1, AppSubject: 2, AppGemini: 3, AppBrowser: 4, AppSpotify: 5}
	if p.Layout != "single" || !reflect.DeepEqual(places(p), want) || !reflect.DeepEqual(p.Show, []int{1}) {
		t.Fatalf("%+v", p)
	}
}

// Elliot's desk: the BenQ (block 5) above the laptop (block 0).
func TestDualLaptopBelowScreen(t *testing.T) {
	ms := []Monitor{mon("eDP-1", 0, 864, 1920, 1200, 0), mon("HDMI-A-1", 0, 0, 1920, 1080, 5)}
	p := PlanLayout(ms, all, true)
	want := map[string]int{AppTerminal: 51, AppGemini: 1, AppSubject: 2, AppSpotify: 3, AppBrowser: 4}
	if p.Layout != "dual" || !reflect.DeepEqual(places(p), want) || !reflect.DeepEqual(p.Show, []int{1, 51}) {
		t.Fatalf("%+v", p)
	}
	for _, pl := range p.Places {
		if pl.Fullscreen != (pl.App == AppGemini) {
			t.Fatalf("fullscreen %+v", pl)
		}
	}
}

func TestDualWithoutGeminiShowsSubject(t *testing.T) {
	ms := []Monitor{mon("eDP-1", 0, 864, 1920, 1200, 0), mon("HDMI-A-1", 0, 0, 1920, 1080, 5)}
	p := PlanLayout(ms, map[string]bool{"gemini": false}, true)
	if _, ok := places(p)[AppGemini]; ok || !reflect.DeepEqual(p.Show, []int{2, 51}) {
		t.Fatalf("%+v", p)
	}
}

func TestNoSubjectNoPDF(t *testing.T) {
	p := PlanLayout([]Monitor{mon("eDP-1", 0, 0, 1920, 1200, 0)}, all, false)
	if _, ok := places(p)[AppSubject]; ok {
		t.Fatalf("%+v", p)
	}
}

func TestTripleMainIsAboveTheLaptop(t *testing.T) {
	ms := []Monitor{
		mon("eDP-1", 1920, 1080, 1920, 1200, 0),
		mon("DP-1", 0, 0, 1920, 1080, 1),
		mon("DP-2", 1920, 0, 2560, 1440, 2), // right above, and bigger
	}
	p := PlanLayout(ms, all, true)
	want := map[string]int{AppTerminal: 21, AppSubject: 11, AppGemini: 11, AppSpotify: 1, AppBrowser: 2}
	if p.Layout != "triple" || !reflect.DeepEqual(places(p), want) || !reflect.DeepEqual(p.Show, []int{11, 1, 21}) {
		t.Fatalf("%+v", p)
	}
}

func TestClamshellUsesTheBiggestScreen(t *testing.T) {
	ms := []Monitor{mon("DP-1", 0, 0, 1920, 1080, 1), mon("DP-2", 1920, 0, 2560, 1440, 2)}
	p := PlanLayout(ms, all, true)
	if p.Layout != "dual" || places(p)[AppTerminal] != 21 || places(p)[AppGemini] != 11 {
		t.Fatalf("%+v", p)
	}
}

func TestAssignBlocks(t *testing.T) {
	ms := []Monitor{
		{Name: "eDP-1", Description: "panel"},
		{Name: "HDMI-A-1", Description: "BenQ B"},
		{Name: "DP-3", Description: "Samsung"},
		{Name: "DP-4", Description: "unknown"},
	}
	ms[3].Active.ID = 72
	assignBlocks(ms, []blockEntry{
		{0, "eDP-1", "panel"}, {2, "", "Samsung"}, {3, "", "BenQ A"}, {5, "HDMI-A-1", "BenQ B"},
	})
	got := []int{ms[0].Block, ms[1].Block, ms[2].Block, ms[3].Block}
	if !reflect.DeepEqual(got, []int{0, 5, 2, 7}) {
		t.Fatalf("blocks %v", got)
	}
}

func TestQuoting(t *testing.T) {
	if got := luaString("a \"b\"\\\n\x01é"); got != `"a \"b\"\\\n\001é"` {
		t.Fatalf("lua %s", got)
	}
	if got := shellJoin("xdg-open", "/home/x/it's mine.pdf", "-a"); got != `xdg-open '/home/x/it'\''s mine.pdf' -a` {
		t.Fatalf("sh %s", got)
	}
}

func TestRolesUseLogicalSizes(t *testing.T) {
	ms := []Monitor{
		mon("eDP-1", 0, 1080, 1920, 1200, 0),
		mon("DP-1", 0, 0, 1920, 1080, 1),
		{Name: "DP-2", X: -1920, Y: 0, Width: 3840, Height: 2160, Scale: 2, Block: 2},
	}
	if p := PlanLayout(ms, nil, true); places(p)[AppTerminal] != 11 {
		t.Fatalf("terminal on %d, want DP-1 (11)", places(p)[AppTerminal])
	}
	rot := Monitor{Width: 1920, Height: 1080, Scale: 1, Transform: 1}
	if w, h := rot.Logical(); w != 1080 || h != 1920 {
		t.Fatalf("rotated %dx%d", w, h)
	}
}

func TestLuaStringKeepsBytes(t *testing.T) {
	if got := luaString("caf\xe9.pdf"); got != "\"caf\xe9.pdf\"" {
		t.Fatalf("%q", got)
	}
}
