package work

import (
	"bufio"
	"context"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// An IdleSource says how long since the last key or pointer move. Without
// Omarchy's bar (which has its own), the driver asks one to stop the clock
// while nobody's there. ok is false when it can't tell (anymore).
type IdleSource interface {
	IdleFor() (d time.Duration, ok bool)
	Close()
}

// NewIdleSource picks what this desktop offers, nil when nothing does:
//
//   - GNOME: Mutter's IdleMonitor, over D-Bus;
//   - other Wayland desktops (Hyprland, Sway, KDE, niri…): swayidle, which
//     speaks their ext-idle-notify protocol;
//   - KDE without swayidle: org.freedesktop.ScreenSaver;
//   - X11: xprintidle.
func NewIdleSource(ctx context.Context) IdleSource {
	desktop := strings.ToUpper(os.Getenv("XDG_CURRENT_DESKTOP"))
	wayland := os.Getenv("WAYLAND_DISPLAY") != ""
	if strings.Contains(desktop, "GNOME") && inPath("gdbus") {
		if s := (&polled{probe: mutterIdle}); s.ok() {
			return s
		}
	}
	if wayland && inPath("swayidle") {
		if s := startSwayidle(ctx); s != nil {
			return s
		}
	}
	if strings.Contains(desktop, "KDE") && inPath("gdbus") {
		if s := (&polled{probe: screensaverIdle}); s.ok() {
			return s
		}
	}
	if os.Getenv("DISPLAY") != "" && !wayland && inPath("xprintidle") {
		if s := (&polled{probe: xprintidle}); s.ok() {
			return s
		}
	}
	return nil
}

// polled asks a command each time, at most every 2 s.
type polled struct {
	probe func() (time.Duration, error)
	mu    sync.Mutex
	at    time.Time
	last  time.Duration
	err   error
}

func (p *polled) ok() bool { _, ok := p.IdleFor(); return ok }

func (p *polled) IdleFor() (time.Duration, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if now := time.Now(); now.Sub(p.at) >= 2*time.Second {
		p.last, p.err = p.probe()
		p.at = now
		return p.last, p.err == nil
	}
	return p.last + time.Since(p.at), p.err == nil
}

func (p *polled) Close() {}

var firstNumber = regexp.MustCompile(`\d+`)

// millis runs a command printing milliseconds (gdbus prints "(uint64 1234,)").
func millis(name string, args ...string) (time.Duration, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, name, args...).Output()
	if err != nil {
		return 0, err
	}
	n, err := strconv.ParseInt(firstNumber.FindString(string(out)), 10, 64)
	if err != nil {
		return 0, err
	}
	return time.Duration(n) * time.Millisecond, nil
}

func mutterIdle() (time.Duration, error) {
	return millis("gdbus", "call", "--session", "--dest", "org.gnome.Mutter.IdleMonitor",
		"--object-path", "/org/gnome/Mutter/IdleMonitor/Core", "--method", "org.gnome.Mutter.IdleMonitor.GetIdletime")
}

// KDE's GetSessionIdleTime answers in milliseconds. KDE exports it at
// /ScreenSaver (and newer Plasma also at the spec's path).
func screensaverIdle() (time.Duration, error) {
	var err error
	for _, path := range []string{"/ScreenSaver", "/org/freedesktop/ScreenSaver"} {
		var d time.Duration
		if d, err = millis("gdbus", "call", "--session", "--dest", "org.freedesktop.ScreenSaver",
			"--object-path", path, "--method", "org.freedesktop.ScreenSaver.GetSessionIdleTime"); err == nil {
			return d, nil
		}
	}
	return 0, err
}

func xprintidle() (time.Duration, error) { return millis("xprintidle") }

// swayidle tells, on its output, when 10 s pass without input ("q") and
// when input comes back ("a"): the idle time is known to within 10 s,
// enough for an idle_pause of minutes, and nothing runs while you type.
type swayidle struct {
	mu     sync.Mutex
	quiet  time.Time // since when no input; zero while active
	alive  bool
	cancel context.CancelFunc
}

const swayQuiet = 10 * time.Second

func startSwayidle(parent context.Context) *swayidle {
	ctx, cancel := context.WithCancel(parent)
	cmd := exec.CommandContext(ctx, "swayidle", "-w",
		"timeout", strconv.Itoa(int(swayQuiet/time.Second)), "echo q", "resume", "echo a")
	out, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		return nil
	}
	if err := cmd.Start(); err != nil {
		cancel()
		return nil
	}
	s := &swayidle{alive: true, cancel: cancel}
	go func() {
		sc := bufio.NewScanner(out)
		for sc.Scan() {
			s.mu.Lock()
			switch strings.TrimSpace(sc.Text()) {
			case "q":
				s.quiet = time.Now().Add(-swayQuiet)
			case "a":
				s.quiet = time.Time{}
			}
			s.mu.Unlock()
		}
		cmd.Wait()
		s.mu.Lock()
		s.alive = false
		s.mu.Unlock()
	}()
	// A compositor without the protocol makes it exit at once.
	time.Sleep(300 * time.Millisecond)
	s.mu.Lock()
	alive := s.alive
	s.mu.Unlock()
	if !alive {
		cancel()
		return nil
	}
	return s
}

func (s *swayidle) IdleFor() (time.Duration, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.quiet.IsZero() {
		return 0, s.alive
	}
	return time.Since(s.quiet), s.alive
}

func (s *swayidle) Close() { s.cancel() }
