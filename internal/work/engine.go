package work

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"sort"
	"time"
)

// Day is one day in history.json.
type Day struct {
	Worked    int            `json:"worked"`
	Goal      int            `json:"goal"`
	Pomodoros int            `json:"pomodoros"`
	Projects  map[string]int `json:"projects,omitempty"`
}

// Effect is something a command asks the caller to do after saving:
// notify, show the break screen, open the layout.
type Effect struct {
	Kind  string // "notify", "break_screen", "close_break_screen"
	Title string
	Body  string
	// For break_screen.
	BreakKind string
	EndsAt    time.Time
}

// Event is one line of log.jsonl.
type Event struct {
	At      time.Time `json:"at"`
	Type    string    `json:"type"`
	Project string    `json:"project,omitempty"`
	Phase   string    `json:"phase,omitempty"`
	Seconds int       `json:"seconds,omitempty"`
}

// Engine applies commands to the state. It does no I/O beyond its files:
// notifications, the break screen and windows are Effects for the caller.
type Engine struct {
	Paths   Paths
	Config  Config
	State   *State
	History map[string]*Day
	Effects []Effect
	events  []Event
}

// Grace is how late a tick may come and still move on as if on time. Later
// than that the computer was asleep or off: the time away isn't counted and
// focus doesn't restart on its own.
const Grace = 3 * time.Minute

// Open loads the state, history and config.
func Open(p Paths) (*Engine, error) {
	cfg, err := LoadConfig(p)
	if err != nil {
		return nil, err
	}
	st, err := LoadState(p)
	if err != nil {
		return nil, err
	}
	h := map[string]*Day{}
	data, err := os.ReadFile(p.historyFile())
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	if len(data) > 0 {
		if err := json.Unmarshal(data, &h); err != nil {
			return nil, fmt.Errorf("%s is damaged: %w", p.historyFile(), err)
		}
	}
	for k, d := range h {
		if d == nil {
			delete(h, k)
		}
	}
	return &Engine{Paths: p, Config: cfg, State: st, History: h}, nil
}

// Save writes history, then state (the plugin watches state.json, so it
// changes last), and appends the events.
func (e *Engine) Save(now time.Time) error {
	e.refreshSummary(now)
	e.State.Version = 1
	e.State.UpdatedAt = now
	if err := writeJSON(e.Paths.historyFile(), e.History); err != nil {
		return err
	}
	if err := writeJSON(e.Paths.stateFile(), e.State); err != nil {
		return err
	}
	if len(e.events) == 0 {
		return nil
	}
	f, err := os.OpenFile(e.Paths.logFile(), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	w := bufio.NewWriter(f)
	enc := json.NewEncoder(w)
	for _, ev := range e.events {
		if err := enc.Encode(ev); err != nil {
			return err
		}
	}
	e.events = nil
	return w.Flush()
}

func dateOf(t time.Time) string { return t.Format("2006-01-02") }

func (e *Engine) day(t time.Time) *Day {
	key := dateOf(t)
	d := e.History[key]
	if d == nil {
		d = &Day{Goal: e.Config.GoalFor(t)}
		e.History[key] = d
	}
	return d
}

func (e *Engine) log(at time.Time, typ string) {
	ev := Event{At: at, Type: typ, Phase: e.State.Phase.Kind}
	if e.State.Session != nil && e.State.Session.Project != nil {
		ev.Project = e.State.Session.Project.Name
	}
	e.events = append(e.events, ev)
}

func (e *Engine) project() string {
	if e.State.Session != nil && e.State.Session.Project != nil {
		return e.State.Session.Project.Name
	}
	return ""
}

// accrue counts focus time from..to, split at local midnights.
func (e *Engine) accrue(from, to time.Time) {
	for from.Before(to) {
		y, m, d := from.Date()
		midnight := time.Date(y, m, d+1, 0, 0, 0, 0, from.Location())
		end := to
		if midnight.Before(end) {
			end = midnight
		}
		secs := int(end.Sub(from).Round(time.Second) / time.Second)
		day := e.day(from)
		day.Worked += secs
		if name := e.project(); name != "" && secs > 0 {
			if day.Projects == nil {
				day.Projects = map[string]int{}
			}
			day.Projects[name] += secs
		}
		from = end
	}
}

func (e *Engine) minutes(n int) time.Duration { return time.Duration(n) * time.Minute }

func ptr(t time.Time) *time.Time { return &t }

// startFocus begins a focus. Paused and Idle already hold the number of
// the focus they stand for; anything else starts the next one.
func (e *Engine) startFocus(at time.Time, length time.Duration, done int) {
	n := e.State.Phase.Number
	if e.State.Phase.Kind != Paused && e.State.Phase.Kind != Idle {
		n++
	}
	e.State.Phase = Phase{Kind: Focus, StartedAt: at, EndsAt: ptr(at.Add(length)), Number: n, Next: e.nextBreak(n), Done: done}
	e.State.Today.AsOf = at
}

func (e *Engine) nextBreak(number int) string {
	if e.Config.Pomodoro.LongEvery > 0 && number%e.Config.Pomodoro.LongEvery == 0 {
		return LongBreak
	}
	return Break
}

func (e *Engine) startBreak(at time.Time, kind string) {
	length := e.minutes(e.Config.Pomodoro.Break)
	if kind == LongBreak {
		length = e.minutes(e.Config.Pomodoro.LongBreak)
	}
	e.State.Phase = Phase{Kind: kind, StartedAt: at, EndsAt: ptr(at.Add(length)), Number: e.State.Phase.Number, Next: Focus}
}

// settle brings the state up to `now`: counts focus time and plays the
// phase changes that came due, in order. live says whether the effects
// (notifications, break screen) still make sense, i.e. a phase ended less
// than Grace ago.
func (e *Engine) settle(now time.Time) {
	e.repair()
	e.settlePhases(now)
	if e.State.Session != nil {
		e.checkGoal(now)
	}
}

// repair fixes a timed phase with no end (a hand-edited or damaged
// state.json) so nothing dereferences it.
func (e *Engine) repair() {
	ph := &e.State.Phase
	switch ph.Kind {
	case Focus:
		if ph.EndsAt == nil {
			*ph = Phase{Kind: Paused, StartedAt: ph.StartedAt, Number: max(ph.Number, 1), Remaining: e.Config.Pomodoro.Focus * 60}
		}
	case Break, LongBreak:
		if ph.EndsAt == nil {
			*ph = Phase{Kind: Idle, StartedAt: ph.StartedAt, Number: ph.Number + 1, Remaining: e.Config.Pomodoro.Focus * 60}
		}
	}
	if ph.Kind != Off && e.State.Session == nil {
		*ph = Phase{Kind: Off}
	}
}

func (e *Engine) settlePhases(now time.Time) {
	for i := 0; i < 1000; i++ {
		ph := &e.State.Phase
		switch ph.Kind {
		case Focus:
			end := now
			if ph.EndsAt != nil && ph.EndsAt.Before(now) {
				end = *ph.EndsAt
			}
			if e.State.Today.AsOf.Before(end) {
				e.accrue(e.State.Today.AsOf, end)
				e.State.Today.AsOf = end
			}
			if ph.EndsAt == nil || now.Before(*ph.EndsAt) {
				return
			}
			done := *ph.EndsAt
			e.day(done).Pomodoros++
			e.log(done, "focus_done")
			kind := ph.Next
			if kind == "" {
				kind = Break
			}
			e.startBreak(done, kind)
			e.log(done, "break")
			if now.Sub(done) < Grace {
				mins := e.Config.Pomodoro.Break
				if kind == LongBreak {
					mins = e.Config.Pomodoro.LongBreak
				}
				e.Effects = append(e.Effects,
					Effect{Kind: "notify", Title: "Break", Body: fmt.Sprintf("%d minutes. Stand up, drink some water.", mins)},
					Effect{Kind: "break_screen", BreakKind: kind, EndsAt: *e.State.Phase.EndsAt})
			}
		case Break, LongBreak:
			if ph.EndsAt == nil || now.Before(*ph.EndsAt) {
				return
			}
			done := *ph.EndsAt
			late := now.Sub(done) >= Grace
			if e.Config.Pomodoro.AutoResume && !late {
				e.startFocus(done, e.minutes(e.Config.Pomodoro.Focus), 0)
				e.log(done, "focus")
				e.Effects = append(e.Effects, Effect{Kind: "close_break_screen"},
					Effect{Kind: "notify", Title: "Back to work", Body: "Focus until " + e.State.Phase.EndsAt.Format("15:04") + "."})
			} else {
				// Nobody's there to start: wait, with a whole focus ahead.
				e.State.Phase = Phase{Kind: Idle, StartedAt: done, Number: ph.Number + 1,
					Remaining: e.Config.Pomodoro.Focus * 60}
				e.log(done, "idle")
				if !late {
					e.Effects = append(e.Effects, Effect{Kind: "close_break_screen"},
						Effect{Kind: "notify", Title: "Break's over", Body: "Resume when you're back."})
				}
			}
		default:
			return
		}
	}
}

func (e *Engine) checkGoal(now time.Time) {
	day := e.day(now)
	if day.Goal > 0 && day.Worked >= day.Goal && e.State.GoalAnnounced != dateOf(now) {
		e.State.GoalAnnounced = dateOf(now)
		e.Effects = append(e.Effects, Effect{Kind: "notify", Title: "Goal reached",
			Body: fmt.Sprintf("%s today. Anything more is a bonus.", FormatHours(day.Worked))})
	}
}

// Tick plays what came due; the plugin runs it at phase.ends_at.
func (e *Engine) Tick(now time.Time) { e.settle(now) }

// Start begins a session (or switches project in a running one).
func (e *Engine) Start(now time.Time, p *Project, layout string) {
	e.settle(now)
	if e.State.Session != nil && e.State.Session.Active {
		e.State.Session.Project = p
		e.State.Session.Layout = layout
		e.log(now, "switch")
		if e.State.Phase.Kind == Paused || e.State.Phase.Kind == Idle {
			e.Resume(now)
		}
		return
	}
	e.State.Session = &Session{Active: true, StartedAt: now, Project: p, Layout: layout}
	e.State.Phase = Phase{Kind: Off}
	e.startFocus(now, e.minutes(e.Config.Pomodoro.Focus), 0)
	e.log(now, "start")
}

// Stop ends the session.
func (e *Engine) Stop(now time.Time) {
	e.settle(now)
	if e.State.Session == nil {
		return
	}
	e.log(now, "stop")
	e.State.LastProject = e.State.Session.Project
	e.State.LastAt = now
	e.State.Session = nil
	e.State.Phase = Phase{Kind: Off}
	e.Effects = append(e.Effects, Effect{Kind: "close_break_screen"})
	day := e.day(now)
	e.Effects = append(e.Effects, Effect{Kind: "notify", Title: "Session over",
		Body: fmt.Sprintf("%s today, %d pomodoros.", FormatHours(day.Worked), day.Pomodoros)})
}

// Pause stops the clock, keeping what's left of the focus.
func (e *Engine) Pause(now time.Time) {
	e.settle(now)
	if e.State.Phase.Kind != Focus {
		return
	}
	ph := e.State.Phase
	left := int(ph.EndsAt.Sub(now) / time.Second)
	e.State.Phase = Phase{Kind: Paused, StartedAt: now, Number: ph.Number, Remaining: max(left, 1),
		Done: ph.Done + int(now.Sub(ph.StartedAt)/time.Second)}
	e.log(now, "pause")
}

// Resume continues a paused or idle focus.
func (e *Engine) Resume(now time.Time) {
	e.settle(now)
	if e.State.Phase.Kind != Paused && e.State.Phase.Kind != Idle {
		return
	}
	left := time.Duration(e.State.Phase.Remaining) * time.Second
	if left <= 0 {
		left = e.minutes(e.Config.Pomodoro.Focus)
	}
	e.startFocus(now, left, e.State.Phase.Done)
	e.log(now, "resume")
}

// Toggle: start when stopped, pause in focus, resume when paused, end a
// break early.
func (e *Engine) Toggle(now time.Time, p func() *Project, layout string) {
	e.settle(now)
	switch e.State.Phase.Kind {
	case Off:
		var project *Project
		if p != nil {
			project = p()
		}
		e.Start(now, project, layout)
	case Focus:
		e.Pause(now)
	case Paused, Idle:
		e.Resume(now)
	case Break, LongBreak:
		e.Skip(now)
	}
}

// Skip ends the current focus or break now. A focus ended early counts as a
// pomodoro only when most of it was done.
func (e *Engine) Skip(now time.Time) {
	e.settle(now)
	ph := e.State.Phase
	switch ph.Kind {
	case Focus:
		done := time.Duration(ph.Done)*time.Second + now.Sub(ph.StartedAt)
		whole := time.Duration(ph.Done)*time.Second + ph.EndsAt.Sub(ph.StartedAt)
		if done >= whole*4/5 {
			e.day(now).Pomodoros++
		}
		e.log(now, "skip_focus")
		e.startBreak(now, ph.Next)
		e.Effects = append(e.Effects, Effect{Kind: "break_screen", BreakKind: e.State.Phase.Kind, EndsAt: *e.State.Phase.EndsAt})
	case Break, LongBreak:
		e.log(now, "skip_break")
		e.startFocus(now, e.minutes(e.Config.Pomodoro.Focus), 0)
		e.Effects = append(e.Effects, Effect{Kind: "close_break_screen"})
	}
}

// IdleSince: no input since `since` (the plugin's idle monitor fires
// idle_pause seconds after the last input). Focus time stops counting there.
func (e *Engine) IdleSince(now, since time.Time) {
	if since.After(now) {
		since = now
	}
	if e.State.Phase.Kind != Focus {
		e.settle(now)
		return
	}
	if since.Before(e.State.Today.AsOf) {
		since = e.State.Today.AsOf
	}
	e.settle(since)
	if e.State.Phase.Kind != Focus {
		e.settle(now)
		return
	}
	ph := e.State.Phase
	left := int(ph.EndsAt.Sub(since) / time.Second)
	e.State.Phase = Phase{Kind: Idle, StartedAt: since, Number: ph.Number, Remaining: max(left, 1),
		Done: ph.Done + int(since.Sub(ph.StartedAt)/time.Second)}
	e.log(since, "idle")
}

// Active: input again after IdleSince. Resumes the interrupted focus.
func (e *Engine) Active(now time.Time) {
	e.settle(now)
	if e.State.Phase.Kind == Idle {
		e.Resume(now)
	}
}

// refreshSummary fills Today and Week from history for the plugin.
func (e *Engine) refreshSummary(now time.Time) {
	// Settled first: a command that changed nothing else (layout) must not
	// leave yesterday's as_of under today's date.
	e.settle(now)
	day := e.day(now)
	day.Goal = e.Config.GoalFor(now)
	t := &e.State.Today
	if t.Date != dateOf(now) {
		t.Date = dateOf(now)
	}
	if e.State.Phase.Kind != Focus || t.AsOf.IsZero() {
		t.AsOf = now
	}
	t.Worked = day.Worked
	t.Goal = day.Goal
	t.Pomodoros = day.Pomodoros
	t.Streak = e.Streak(now)
	e.State.Week = e.Week(now)
}

// Week is the last 7 days, oldest first.
func (e *Engine) Week(now time.Time) []DaySummary {
	out := make([]DaySummary, 0, 7)
	for i := 6; i >= 0; i-- {
		t := now.AddDate(0, 0, -i)
		d := e.History[dateOf(t)]
		s := DaySummary{Date: dateOf(t), Goal: e.Config.GoalFor(t)}
		if d != nil {
			s.Worked = d.Worked
			if i > 0 {
				s.Goal = d.Goal
			}
		}
		out = append(out, s)
	}
	return out
}

// Streak counts the days in a row the goal was met, going back from today
// (today counts once met, and doesn't break the streak before). Days with
// no goal neither break nor extend it.
func (e *Engine) Streak(now time.Time) int {
	streak := 0
	oldest := now
	for key := range e.History {
		if t, err := time.ParseInLocation("2006-01-02", key, now.Location()); err == nil && t.Before(oldest) {
			oldest = t
		}
	}
	for t := now; !t.Before(oldest.AddDate(0, 0, -1)); t = t.AddDate(0, 0, -1) {
		d := e.History[dateOf(t)]
		goal := e.Config.GoalFor(t)
		worked := 0
		if d != nil {
			goal, worked = d.Goal, d.Worked
		}
		if goal == 0 {
			continue
		}
		if worked >= goal {
			streak++
		} else if dateOf(t) != dateOf(now) {
			break
		}
	}
	return streak
}

// FormatHours writes 9876 seconds as 2h44.
func FormatHours(secs int) string {
	h, m := secs/3600, secs%3600/60
	if h == 0 {
		return fmt.Sprintf("%dmin", m)
	}
	return fmt.Sprintf("%dh%02d", h, m)
}

// Days returns the history's dates, sorted.
func (e *Engine) Days() []string {
	keys := make([]string, 0, len(e.History))
	for k := range e.History {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
