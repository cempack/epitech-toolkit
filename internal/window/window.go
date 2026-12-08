// Package window opens a command in a window of its own: a Ghostty
// terminal, floating and centred on Hyprland, sized in cells to fit what
// the command draws. Any window the toolkit opens goes through here (an
// upgrade from a menu or a notification, later work mode).
package window

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"time"
)

// Class is the window class of every toolkit window: Hyprland's rule
// floats and centres it.
const Class = "fr.epitech.toolkit"

// FontSize is the terminal font size of toolkit windows, in points.
const FontSize = "10.5"

// A cell of Ghostty's default font at 10.5pt, in logical pixels: what
// the screen-size clamp divides by. Approximate on purpose: the window is
// sized in cells, these only keep it on the screen.
const (
	cellW = 8.5
	cellH = 19.0
)

// Spec is a window to open.
type Spec struct {
	Title   string
	Cols    int // what the command draws, measured by the caller
	Rows    int
	Command []string
	// Hold keeps the window open when the command ends, until a key.
	Hold bool
}

// Screen is the focused monitor's size in logical pixels.
type Screen struct{ W, H int }

// FocusedScreen asks Hyprland for the focused monitor; ok is false outside
// Hyprland.
func FocusedScreen(ctx context.Context) (Screen, bool) {
	if os.Getenv("HYPRLAND_INSTANCE_SIGNATURE") == "" {
		return Screen{}, false
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "hyprctl", "monitors", "-j").Output()
	if err != nil {
		return Screen{}, false
	}
	var ms []struct {
		Width, Height, Transform int
		Scale                    float64
		Focused                  bool
	}
	if json.Unmarshal(out, &ms) != nil {
		return Screen{}, false
	}
	for _, m := range ms {
		if !m.Focused {
			continue
		}
		w, h := float64(m.Width), float64(m.Height)
		if m.Scale > 0 {
			w, h = w/m.Scale, h/m.Scale
		}
		if m.Transform%2 == 1 {
			w, h = h, w
		}
		return Screen{W: int(w), H: int(h)}, true
	}
	return Screen{}, false
}

// Fit clamps a size in cells to 90% of the screen's width and 85% of its
// height (no clamp without a screen), and never below 40x10.
func Fit(cols, rows int, s Screen) (int, int) {
	if s.W > 0 && s.H > 0 {
		cols = min(cols, int(float64(s.W)*0.9/cellW))
		rows = min(rows, int(float64(s.H)*0.85/cellH))
	}
	return max(cols, 40), max(rows, 10)
}

// Args is Ghostty's command line for a spec already fitted to the screen.
func Args(s Spec) []string {
	args := []string{
		"--class=" + Class,
		"--gtk-single-instance=false",
		"--font-size=" + FontSize,
		fmt.Sprintf("--window-width=%d", s.Cols),
		fmt.Sprintf("--window-height=%d", s.Rows),
	}
	if s.Title != "" {
		args = append(args, "--title="+s.Title)
	}
	if s.Hold {
		args = append(args, "--wait-after-command=true")
	}
	return append(append(args, "-e"), s.Command...)
}

// floatRule makes Hyprland (0.55 and later: Lua rules) float and centre
// toolkit windows, without a size: the window's own, in cells, stays.
// Re-running it replaces the rule instead of adding another.
const floatRule = `if epitech_toolkit_rule then epitech_toolkit_rule:set_enabled(false) end; ` +
	`epitech_toolkit_rule = hl.window_rule({ match = { class = "^(fr\\.epitech\\.toolkit)$" }, float = true, center = true })`

// Open starts the window and returns once Ghostty is running; it doesn't
// wait for the command.
func Open(ctx context.Context, s Spec) error {
	ghostty, err := exec.LookPath("ghostty")
	if err != nil {
		return errors.New("ghostty isn't installed: run the command in a terminal instead")
	}
	screen, onHyprland := FocusedScreen(ctx)
	s.Cols, s.Rows = Fit(s.Cols, s.Rows, screen)
	if onHyprland {
		rctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		// On an older Hyprland the rule fails: the window opens tiled,
		// at its size all the same.
		_ = exec.CommandContext(rctx, "hyprctl", "eval", floatRule).Run()
		cancel()
	}
	cmd := exec.Command(ghostty, Args(s)...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("could not start ghostty: %w", err)
	}
	return cmd.Process.Release()
}
