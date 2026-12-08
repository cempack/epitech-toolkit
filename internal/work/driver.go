package work

import (
	"context"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// Something has to play each phase's end on time, stop the clock when
// nobody's there and put the break screen up. On Omarchy the bar plugin
// does. Anywhere else (or without the plugin) it's the driver: a small
// `epitech work driver` process that the commands start with a session and
// that exits when the session ends.

// PluginDrives: Omarchy's bar runs work mode, so no driver is needed.
func PluginDrives() bool {
	if !OnOmarchy() {
		return false
	}
	_, err := os.Stat(PluginDir())
	return err == nil
}

func (p Paths) driverLock() string { return filepath.Join(p.StateDir, ".driver") }

// tryLock takes the driver's lock without waiting; nil when it's held.
func tryLock(path string) *os.File {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil
	}
	if syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil {
		f.Close()
		return nil
	}
	return f
}

// ensureDriver starts the driver for a running session if the plugin
// doesn't drive and no driver runs yet.
func (r *runner) ensureDriver(st *State) {
	if !r.drive || st.Session == nil || !st.Session.Active || PluginDrives() {
		return
	}
	f := tryLock(r.paths.driverLock())
	if f == nil {
		return // one runs
	}
	f.Close()
	if err := spawn([]string{self(), "work", "driver"}); err != nil {
		notify("Work mode", "the timer couldn't start: "+err.Error())
	}
}

// Due is what the driver does now: "tick" (a phase ended), "idle" (no
// input for idle_pause during a focus, away since `since`), "active"
// (input again while away) or "".
func Due(st *State, cfg Config, now time.Time, idleFor time.Duration, idleKnown bool) (what string, since time.Time) {
	ph := st.Phase
	switch ph.Kind {
	case Focus, Break, LongBreak:
		if ph.EndsAt != nil && !now.Before(*ph.EndsAt) {
			return "tick", time.Time{}
		}
	}
	if !idleKnown {
		return "", time.Time{}
	}
	switch ph.Kind {
	case Focus:
		if cfg.IdlePause <= 0 {
			break
		}
		// Away from before this focus began counts from its start: the
		// break you didn't come back from isn't focus lost.
		since = now.Add(-idleFor)
		if since.Before(ph.StartedAt) {
			since = ph.StartedAt
		}
		if now.Sub(since) >= time.Duration(cfg.IdlePause)*time.Second {
			return "idle", since
		}
	case Idle:
		if idleFor < 5*time.Second {
			return "active", time.Time{}
		}
	}
	return "", time.Time{}
}

func wantsIdle(st *State, cfg Config) bool {
	return st.Phase.Kind == Focus && cfg.IdlePause > 0 || st.Phase.Kind == Idle
}

// driver runs until the session ends (or the plugin takes over), looking
// once a second: reading state.json is all it costs.
func (r *runner) driver() error {
	lock := tryLock(r.paths.driverLock())
	if lock == nil {
		return nil
	}
	defer lock.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var idle IdleSource
	var lookedAt time.Time // when a source was last looked for
	defer func() {
		if idle != nil {
			idle.Close()
		}
	}()
	for {
		st, err := LoadState(r.paths)
		if err != nil {
			return err
		}
		if st.Session == nil || !st.Session.Active || PluginDrives() {
			return nil
		}
		cfg, err := LoadConfig(r.paths)
		if err != nil {
			cfg = DefaultConfig()
		}
		var idleFor time.Duration
		known := false
		if wantsIdle(st, cfg) {
			// None found, or the one found failed: look again each minute
			// (a gdbus call can time out once; swayidle can be restarted).
			if idle == nil && time.Since(lookedAt) >= time.Minute {
				idle, lookedAt = NewIdleSource(ctx), time.Now()
			}
			if idle != nil {
				if idleFor, known = idle.IdleFor(); !known {
					idle.Close()
					idle = nil
				}
			}
		}
		now := r.now()
		switch what, since := Due(st, cfg, now, idleFor, known); what {
		case "tick":
			err = r.simple(func(e *Engine, now time.Time) { e.Tick(now) })
		case "idle":
			err = r.simple(func(e *Engine, now time.Time) { e.IdleSince(now, since) })
		case "active":
			err = r.simple(func(e *Engine, now time.Time) { e.Active(now) })
		}
		if err != nil {
			return err
		}
		time.Sleep(time.Second)
	}
}
