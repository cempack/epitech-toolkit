package work

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cempack/epitech-toolkit/internal/ui"
)

// B1: Records().BestStreak ignores days with no history entry (a weekday
// with no work at all), so the gap doesn't break the streak. Streak() does.
func TestB1_BestStreakIgnoresMissingDay(t *testing.T) {
	e := newEngine(t)
	e.History["2026-12-07"] = &Day{Goal: 14400, Worked: 14400} // Mon, met
	e.History["2026-12-09"] = &Day{Goal: 14400, Worked: 14400} // Wed, met; Tue has no entry
	now := time.Date(2026, 12, 9, 18, 0, 0, 0, paris)
	if got := e.Streak(now); got != 1 {
		t.Fatalf("Streak = %d, want 1", got)
	}
	if got := e.Records(now).BestStreak; got != 1 {
		t.Fatalf("Records.BestStreak = %d, want 1 (Tuesday missed)", got)
	}
}

// B2: Stop (and Pause/Skip) never check the goal, so reaching it right
// before ending the session never announces it.
func TestB2_GoalNotAnnouncedWhenSessionStopped(t *testing.T) {
	e := newEngine(t)
	e.day(at(10, 0)).Worked = 4*3600 - 60
	e.Start(at(10, 0), nil, "none")
	e.Effects = nil
	e.Stop(at(10, 2))
	found := false
	for _, ef := range e.Effects {
		if ef.Kind == "notify" && ef.Title == "Goal reached" {
			found = true
		}
	}
	if !found {
		t.Fatalf("no Goal reached announcement, effects %v", kinds(e.Effects))
	}
}

// B3: Break -> Idle (auto_resume off, or a late tick) does not advance the
// pomodoro number on resume, so the next focus repeats the number and the
// long-break cadence shifts.
func TestB3_ResumeAfterIdleBreakRepeatsNumber(t *testing.T) {
	e := newLongFocusEngine(t)
	e.Config.Pomodoro.AutoResume = false
	e.Start(at(9, 0), nil, "none")
	e.Tick(at(9, 50))
	e.Tick(at(10, 0)) // break over, nobody there -> idle
	if e.State.Phase.Kind != Idle {
		t.Fatalf("phase %s, want idle", e.State.Phase.Kind)
	}
	e.Resume(at(10, 5))
	if e.State.Phase.Number != 2 {
		t.Fatalf("focus number after resume = %d, want 2", e.State.Phase.Number)
	}
}

func TestB3b_LateTickRepeatsNumber(t *testing.T) {
	e := newLongFocusEngine(t)
	e.Start(at(9, 0), nil, "none")
	e.Tick(at(9, 50))
	e.Tick(at(10, 30)) // slept through the break
	if e.State.Phase.Kind != Idle {
		t.Fatalf("phase %s, want idle", e.State.Phase.Kind)
	}
	e.Resume(at(10, 31))
	if e.State.Phase.Number != 2 {
		t.Fatalf("focus number after resume = %d, want 2", e.State.Phase.Number)
	}
}

// B4: Skip counts a pomodoro from the time since the last resume, not the
// focus done in total, so a paused focus that was 96% done is not counted.
func TestB4_SkipAfterPauseUndercountsPomodoro(t *testing.T) {
	e := newLongFocusEngine(t)
	e.Start(at(10, 0), nil, "none")
	e.Pause(at(10, 45))
	e.Resume(at(11, 0))
	e.Skip(at(11, 3)) // 48 of 50 minutes done
	if got := e.day(at(11, 3)).Pomodoros; got != 1 {
		t.Fatalf("pomodoros = %d, want 1", got)
	}
}

// B5: Pause/IdleSince/Skip dereference EndsAt of a focus phase; a state.json
// with a focus and ends_at null (hand-edited or half-written) panics.
func TestB5_NilEndsAtInFocusPanics(t *testing.T) {
	for name, fn := range map[string]func(e *Engine){
		"pause": func(e *Engine) { e.Pause(at(10, 5)) },
		"skip":  func(e *Engine) { e.Skip(at(10, 5)) },
		"idle":  func(e *Engine) { e.IdleSince(at(10, 5), at(10, 0)) },
	} {
		t.Run(name, func(t *testing.T) {
			e := newEngine(t)
			e.State.Session = &Session{Active: true, StartedAt: at(10, 0)}
			e.State.Phase = Phase{Kind: Focus, StartedAt: at(10, 0), Number: 1}
			e.State.Today.AsOf = at(10, 0)
			defer func() {
				if r := recover(); r != nil {
					t.Fatalf("panic: %v", r)
				}
			}()
			fn(e)
		})
	}
}

// B6: a focus running across midnight; a command that saves without
// settling (layout) leaves today.as_of at 23:50, so the plugin's live formula
// counts the 10 minutes before midnight as today's work.
func TestB6_SaveAcrossMidnightCountsPreMidnightTime(t *testing.T) {
	e := newEngine(t)
	e.State.Session = &Session{Active: true, StartedAt: at(23, 0)}
	e.State.Phase = Phase{Kind: Focus, StartedAt: at(23, 20), Number: 1, Next: Break,
		EndsAt: ptr(time.Date(2026, 12, 8, 0, 40, 0, 0, paris))}
	e.State.Today = Today{Date: "2026-12-07", AsOf: at(23, 50)}
	now := time.Date(2026, 12, 8, 0, 30, 0, 0, paris)
	e.refreshSummary(now) // what Save does
	live := e.State.Today.Worked + int(now.Sub(e.State.Today.AsOf)/time.Second)
	if live != 30*60 {
		t.Fatalf("live worked on today = %ds, want 1800s (10 min belong to yesterday)", live)
	}
}

// B7: Heatmap hides today's cell before noon (the day is stamped at 12:00).
func TestB7_TodayHeatCellHiddenBeforeNoon(t *testing.T) {
	e := newEngine(t)
	now := time.Date(2026, 12, 8, 9, 0, 0, 0, paris)
	e.History["2026-12-08"] = &Day{Goal: 14400, Worked: 3600}
	var buf bytes.Buffer
	out := Heatmap(ui.NewTheme(&buf, false), e, now, 1)
	grid := strings.Split(out, "\n")[:7] // drop the legend line
	if !strings.Contains(strings.Join(grid, "\n"), "▒▒") {
		t.Fatalf("today's cell missing:\n%s", out)
	}
}

// B8: Toggle with a nil project func panics when the phase is Off (API
// misuse only: the CLI never reaches it). Latent.
func TestB8_ToggleOffNilFuncPanics(t *testing.T) {
	e := newEngine(t)
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("panic: %v", r)
		}
	}()
	e.Toggle(at(10, 0), nil, "")
}

var _ = json.Marshal
var _ = os.Stat
var _ = filepath.Join
