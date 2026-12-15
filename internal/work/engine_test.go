package work

import (
	"testing"
	"time"
)

var paris = func() *time.Location { l, _ := time.LoadLocation("Europe/Paris"); return l }()

// Monday 8 December 2026.
func at(h, m int) time.Time { return time.Date(2026, 12, 7, h, m, 0, 0, paris) }

func newEngine(t *testing.T) *Engine {
	t.Helper()
	dir := t.TempDir()
	e, err := Open(Paths{StateDir: dir, Config: dir + "/none.json"})
	if err != nil {
		t.Fatal(err)
	}
	return e
}

// Some timing scenarios exercise a custom schedule with longer focus blocks.
func newLongFocusEngine(t *testing.T) *Engine {
	t.Helper()
	e := newEngine(t)
	e.Config.Pomodoro = Pomodoro{Focus: 50, Break: 10, LongBreak: 20, LongEvery: 3, AutoResume: true}
	return e
}

func kinds(effects []Effect) []string {
	var out []string
	for _, e := range effects {
		out = append(out, e.Kind)
	}
	return out
}

func TestFocusBreakCycleCountsOnlyFocus(t *testing.T) {
	e := newLongFocusEngine(t)
	e.Start(at(14, 0), &Project{Name: "organized"}, "dual")
	if e.State.Phase.Kind != Focus || !e.State.Phase.EndsAt.Equal(at(14, 50)) {
		t.Fatalf("phase %+v", e.State.Phase)
	}
	e.Tick(at(14, 50))
	if e.State.Phase.Kind != Break || e.day(at(14, 50)).Worked != 50*60 || e.day(at(14, 50)).Pomodoros != 1 {
		t.Fatalf("after focus: %+v worked %d", e.State.Phase, e.day(at(14, 50)).Worked)
	}
	if got := kinds(e.Effects); len(got) != 2 || got[1] != "break_screen" {
		t.Fatalf("effects %v", got)
	}
	e.Effects = nil
	e.Tick(at(15, 0))
	if e.State.Phase.Kind != Focus || e.State.Phase.Number != 2 {
		t.Fatalf("after break: %+v", e.State.Phase)
	}
	e.Tick(at(15, 30))
	if w := e.day(at(15, 30)).Worked; w != 80*60 {
		t.Fatalf("worked %d", w)
	}
	if e.day(at(15, 30)).Projects["organized"] != 80*60 {
		t.Fatalf("projects %+v", e.day(at(15, 30)).Projects)
	}
}

func TestDefaultPomodoroCycle(t *testing.T) {
	e := newEngine(t)
	now := at(9, 0)
	e.Start(now, nil, "single")
	for i, minutes := range []int{5, 5, 5, 15, 5} {
		ph := e.State.Phase
		if ph.Kind != Focus || ph.Number != i+1 || !ph.EndsAt.Equal(now.Add(25*time.Minute)) {
			t.Fatalf("round %d: unexpected focus %+v", i+1, ph)
		}
		now = *ph.EndsAt
		e.Tick(now)
		want := Break
		if minutes == 15 {
			want = LongBreak
		}
		ph = e.State.Phase
		if ph.Kind != want || !ph.EndsAt.Equal(now.Add(time.Duration(minutes)*time.Minute)) {
			t.Fatalf("round %d: unexpected break %+v", i+1, ph)
		}
		now = *ph.EndsAt
		e.Tick(now)
	}
}

func TestSleepingThroughDoesNotCount(t *testing.T) {
	e := newLongFocusEngine(t)
	e.Start(at(14, 0), nil, "dual")
	// The laptop slept from 14:20 to 18:00: focus ended at 14:50, the break
	// at 15:00, nothing after that runs on its own.
	e.Tick(at(18, 0))
	if e.State.Phase.Kind != Idle {
		t.Fatalf("phase %+v", e.State.Phase)
	}
	if w := e.day(at(18, 0)).Worked; w != 50*60 {
		t.Fatalf("worked %d", w)
	}
	for _, eff := range e.Effects {
		if eff.Kind == "break_screen" {
			t.Fatal("no break screen hours late")
		}
	}
	e.Active(at(18, 1))
	if e.State.Phase.Kind != Focus || !e.State.Phase.EndsAt.Equal(at(18, 51)) {
		t.Fatalf("resumed %+v", e.State.Phase)
	}
}

func TestIdleSubtractsTheIdleWait(t *testing.T) {
	e := newLongFocusEngine(t)
	e.Start(at(10, 0), nil, "dual")
	// Last input at 10:10, the monitor fires at 10:15.
	e.IdleSince(at(10, 15), at(10, 10))
	if e.State.Phase.Kind != Idle || e.State.Phase.Remaining != 40*60 {
		t.Fatalf("idle %+v", e.State.Phase)
	}
	e.Active(at(10, 30))
	if w := e.day(at(10, 30)).Worked; w != 10*60 {
		t.Fatalf("worked %d", w)
	}
	if !e.State.Phase.EndsAt.Equal(at(11, 10)) {
		t.Fatalf("ends %v", e.State.Phase.EndsAt)
	}
}

func TestPauseResumeAndToggle(t *testing.T) {
	e := newLongFocusEngine(t)
	e.Toggle(at(8, 0), func() *Project { return &Project{Name: "x"} }, "single")
	e.Toggle(at(8, 20), nil, "")
	if e.State.Phase.Kind != Paused || e.State.Phase.Remaining != 30*60 {
		t.Fatalf("paused %+v", e.State.Phase)
	}
	e.Tick(at(9, 0))
	e.Toggle(at(9, 0), nil, "")
	if e.State.Phase.Kind != Focus || !e.State.Phase.EndsAt.Equal(at(9, 30)) || e.State.Phase.Number != 1 {
		t.Fatalf("resumed %+v", e.State.Phase)
	}
	if w := e.day(at(9, 0)).Worked; w != 20*60 {
		t.Fatalf("worked %d", w)
	}
}

func TestMidnightSplitsTheDay(t *testing.T) {
	e := newLongFocusEngine(t)
	e.Start(time.Date(2026, 12, 7, 23, 40, 0, 0, paris), nil, "single")
	e.Tick(time.Date(2026, 12, 8, 0, 10, 0, 0, paris))
	if a, b := e.History["2026-12-07"].Worked, e.History["2026-12-08"].Worked; a != 20*60 || b != 10*60 {
		t.Fatalf("split %d %d", a, b)
	}
}

func TestGoalAnnouncedOnceAndStreak(t *testing.T) {
	e := newLongFocusEngine(t)
	for _, d := range []string{"2026-12-03", "2026-12-04"} { // Thu, Fri
		e.History[d] = &Day{Worked: 4 * 3600, Goal: 4 * 3600}
	}
	e.History["2026-12-05"] = &Day{} // Saturday, no goal
	e.Start(at(8, 0), nil, "single")
	e.day(at(8, 0)).Worked = 4*3600 - 60
	e.Tick(at(8, 30))
	n := 0
	for _, eff := range e.Effects {
		if eff.Title == "Goal reached" {
			n++
		}
	}
	e.Tick(at(8, 40))
	for _, eff := range e.Effects {
		if eff.Title == "Goal reached" {
			n--
		}
	}
	if n != 0 || e.State.GoalAnnounced != "2026-12-07" {
		t.Fatalf("announced %d %q", n, e.State.GoalAnnounced)
	}
	if s := e.Streak(at(8, 40)); s != 3 {
		t.Fatalf("streak %d", s)
	}
}

func TestSkipCountsMostlyDoneFocus(t *testing.T) {
	e := newLongFocusEngine(t)
	e.Start(at(8, 0), nil, "single")
	e.Skip(at(8, 41))
	if e.State.Phase.Kind != Break || e.day(at(8, 41)).Pomodoros != 1 {
		t.Fatalf("%+v %d", e.State.Phase, e.day(at(8, 41)).Pomodoros)
	}
	e.Skip(at(8, 43))
	e.Skip(at(8, 50))
	if e.day(at(8, 50)).Pomodoros != 1 {
		t.Fatal("a short focus isn't a pomodoro")
	}
}

func TestSaveAndReload(t *testing.T) {
	e := newEngine(t)
	e.Start(at(8, 0), &Project{Name: "p", Path: "/x"}, "dual")
	e.Tick(at(8, 25))
	if err := e.Save(at(8, 25)); err != nil {
		t.Fatal(err)
	}
	again, err := Open(e.Paths)
	if err != nil {
		t.Fatal(err)
	}
	if again.State.Today.Worked != 25*60 || len(again.State.Week) != 7 || again.State.Session.Project.Name != "p" {
		t.Fatalf("%+v", again.State)
	}
}
