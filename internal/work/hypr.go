package work

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Monitor is a screen as Hyprland reports it, plus its Omarchy workspace
// block: Omarchy gives each monitor ten workspaces, block*10+1..block*10+10.
type Monitor struct {
	Name        string  `json:"name"`
	Description string  `json:"description"`
	Width       int     `json:"width"`
	Height      int     `json:"height"`
	X           int     `json:"x"`
	Y           int     `json:"y"`
	Scale       float64 `json:"scale"`
	Transform   int     `json:"transform"`
	Focused     bool    `json:"focused"`
	Active      struct {
		ID int `json:"id"`
	} `json:"activeWorkspace"`
	Block int `json:"-"`
}

// Logical is the size in layout coordinates (X and Y are in those):
// divided by the scale, swapped when the screen is rotated a quarter turn.
func (m Monitor) Logical() (w, h int) {
	w, h = m.Width, m.Height
	if m.Scale > 0 {
		w, h = int(float64(w)/m.Scale+0.5), int(float64(h)/m.Scale+0.5)
	}
	if m.Transform%2 == 1 {
		w, h = h, w
	}
	return w, h
}

// Internal reports a laptop panel.
func (m Monitor) Internal() bool {
	for _, p := range []string{"eDP", "LVDS", "DSI"} {
		if strings.HasPrefix(m.Name, p) {
			return true
		}
	}
	return false
}

// Workspace is the n-th workspace (1..10) of the monitor's block.
func (m Monitor) Workspace(n int) int { return m.Block*10 + n }

// Client is a window.
type Client struct {
	Address      string `json:"address"`
	Class        string `json:"class"`
	Title        string `json:"title"`
	InitialClass string `json:"initialClass"`
	PID          int    `json:"pid"`
	Fullscreen   int    `json:"fullscreen"`
	Floating     bool   `json:"floating"`
	Workspace    struct {
		ID   int    `json:"id"`
		Name string `json:"name"`
	} `json:"workspace"`
}

// Hypr is what work mode needs from the compositor, so tests can fake it.
type Hypr interface {
	Monitors() ([]Monitor, error)
	Clients() ([]Client, error)
	Dispatch(lua string) error
}

// Hyprctl talks to Hyprland through hyprctl. Since 0.55 dispatch takes Lua
// (hl.dsp.*), the form Omarchy's own scripts use.
type Hyprctl struct{}

func (Hyprctl) json(what string, v any) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "hyprctl", what, "-j").Output()
	if err != nil {
		return fmt.Errorf("hyprctl %s: %w", what, err)
	}
	return json.Unmarshal(out, v)
}

func (h Hyprctl) Monitors() ([]Monitor, error) {
	var ms []Monitor
	if err := h.json("monitors", &ms); err != nil {
		return nil, err
	}
	assignBlocks(ms, readBlocks())
	return ms, nil
}

func (h Hyprctl) Clients() ([]Client, error) {
	var cs []Client
	return cs, h.json("clients", &cs)
}

func (Hyprctl) Dispatch(lua string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "hyprctl", "dispatch", lua).CombinedOutput()
	text := strings.TrimSpace(string(out))
	if err != nil || (text != "ok" && text != "") {
		return fmt.Errorf("hyprctl dispatch %s: %s", lua, text)
	}
	return nil
}

// blockEntry is a line of Omarchy's ~/.local/state/omarchy/monitors/workspaces:
// "<block>\t<connector, when plugged>\t<identity>".
type blockEntry struct {
	Block     int
	Connector string
	Identity  string
}

func readBlocks() []blockEntry {
	state := os.Getenv("XDG_STATE_HOME")
	if state == "" {
		home, _ := os.UserHomeDir()
		state = filepath.Join(home, ".local", "state")
	}
	f, err := os.Open(filepath.Join(state, "omarchy", "monitors", "workspaces"))
	if err != nil {
		return nil
	}
	defer f.Close()
	var out []blockEntry
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		parts := strings.SplitN(sc.Text(), "\t", 3)
		if len(parts) < 3 {
			continue
		}
		b, err := strconv.Atoi(parts[0])
		if err != nil {
			continue
		}
		out = append(out, blockEntry{Block: b, Connector: parts[1], Identity: parts[2]})
	}
	return out
}

// assignBlocks finds each monitor's block: by connector, then by identity
// (Omarchy's identity is the description), then from the workspace it
// shows, then the first block nobody has.
func assignBlocks(ms []Monitor, entries []blockEntry) {
	taken := map[int]bool{}
	found := make([]bool, len(ms))
	for i := range ms {
		for _, e := range entries {
			if e.Connector != "" && e.Connector == ms[i].Name {
				ms[i].Block, found[i] = e.Block, true
				break
			}
		}
	}
	for i := range ms {
		if found[i] {
			taken[ms[i].Block] = true
			continue
		}
		for _, e := range entries {
			if e.Identity == ms[i].Description && !taken[e.Block] {
				ms[i].Block, found[i] = e.Block, true
				taken[e.Block] = true
				break
			}
		}
	}
	for i := range ms {
		if found[i] {
			continue
		}
		if id := ms[i].Active.ID; id > 0 && !taken[(id-1)/10] {
			ms[i].Block = (id - 1) / 10
		} else {
			for b := 0; ; b++ {
				if !taken[b] {
					ms[i].Block = b
					break
				}
			}
		}
		taken[ms[i].Block] = true
	}
}

// luaString quotes s for a Lua dispatch.
func luaString(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	// Byte by byte: a file name needn't be valid UTF-8, and Lua strings
	// are bytes.
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '"' || c == '\\':
			b.WriteByte('\\')
			b.WriteByte(c)
		case c == '\n':
			b.WriteString(`\n`)
		case c < 0x20 || c == 0x7f:
			fmt.Fprintf(&b, `\%03d`, c)
		default:
			b.WriteByte(c)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// shellQuote quotes one word for sh.
func shellQuote(s string) string {
	if s != "" && strings.IndexFunc(s, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("-_./=:@%+,", r))
	}) < 0 {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func shellJoin(words ...string) string {
	q := make([]string, len(words))
	for i, w := range words {
		q[i] = shellQuote(w)
	}
	return strings.Join(q, " ")
}
