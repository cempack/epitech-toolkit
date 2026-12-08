// Package work is work mode: study sessions with a pomodoro, time tracking
// against a daily goal, and the window layout that opens the project's tools
// on every screen. This package owns the state (state.json, history.json,
// log.jsonl); the Omarchy plugin only reads state.json and runs commands.
package work

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// Phase kinds.
const (
	Off       = "off"
	Focus     = "focus"
	Break     = "break"
	LongBreak = "long_break"
	Paused    = "paused"
	Idle      = "idle"
)

// Project is what a session works on.
type Project struct {
	Name      string `json:"name"`
	Path      string `json:"path"`
	Subject   string `json:"subject,omitempty"`
	Bootstrap bool   `json:"bootstrap"`
	// Where the subject was left, from the viewer (1-based), and its length.
	Page  int `json:"page,omitempty"`
	Pages int `json:"pages,omitempty"`
}

// Session is a running work session.
type Session struct {
	Active    bool      `json:"active"`
	StartedAt time.Time `json:"started_at"`
	Project   *Project  `json:"project"`
	Layout    string    `json:"layout"`
}

// Phase is where the pomodoro is.
type Phase struct {
	Kind      string     `json:"kind"`
	StartedAt time.Time  `json:"started_at"`
	EndsAt    *time.Time `json:"ends_at"`
	Number    int        `json:"number"`
	Next      string     `json:"next,omitempty"`
	// Seconds left in the focus a pause or idle interrupted.
	Remaining int `json:"remaining,omitempty"`
	// Seconds of this focus done before started_at (before a pause), so
	// skipping judges the whole pomodoro.
	Done int `json:"done,omitempty"`
}

// Today is the day's running total. Live worked time is Worked plus the time
// since AsOf while the phase is Focus.
type Today struct {
	Date      string    `json:"date"`
	Worked    int       `json:"worked"`
	AsOf      time.Time `json:"as_of"`
	Goal      int       `json:"goal"`
	Pomodoros int       `json:"pomodoros"`
	Streak    int       `json:"streak"`
}

// DaySummary is one day of the week strip.
type DaySummary struct {
	Date   string `json:"date"`
	Worked int    `json:"worked"`
	Goal   int    `json:"goal"`
}

// State is state.json.
type State struct {
	Version   int          `json:"version"`
	UpdatedAt time.Time    `json:"updated_at"`
	Session   *Session     `json:"session"`
	Phase     Phase        `json:"phase"`
	Today     Today        `json:"today"`
	Week      []DaySummary `json:"week"`
	// The project of the last session, to pick up from; LastAt is when it ended.
	LastProject *Project  `json:"last_project,omitempty"`
	LastAt      time.Time `json:"last_at,omitempty"`
	// Not for the plugin: whether today's goal was already announced.
	GoalAnnounced string `json:"goal_announced,omitempty"`
}

// Paths are the files work mode keeps.
type Paths struct {
	StateDir string
	Config   string
}

// DefaultPaths follows XDG; EPITECH_WORK_STATE_DIR and EPITECH_WORK_CONFIG
// override them (tests, the plugin's previews).
func DefaultPaths() Paths {
	home, _ := os.UserHomeDir()
	state := os.Getenv("XDG_STATE_HOME")
	if state == "" {
		state = filepath.Join(home, ".local", "state")
	}
	config := os.Getenv("XDG_CONFIG_HOME")
	if config == "" {
		config = filepath.Join(home, ".config")
	}
	p := Paths{StateDir: filepath.Join(state, "epitech", "work"), Config: filepath.Join(config, "epitech", "work.json")}
	if dir := os.Getenv("EPITECH_WORK_STATE_DIR"); dir != "" {
		p.StateDir = dir
	}
	if file := os.Getenv("EPITECH_WORK_CONFIG"); file != "" {
		p.Config = file
	}
	return p
}

func (p Paths) stateFile() string   { return filepath.Join(p.StateDir, "state.json") }
func (p Paths) historyFile() string { return filepath.Join(p.StateDir, "history.json") }
func (p Paths) logFile() string     { return filepath.Join(p.StateDir, "log.jsonl") }
func (p Paths) lockFile() string    { return filepath.Join(p.StateDir, ".lock") }

// LoadState reads state.json; a missing file is a fresh, stopped state.
func LoadState(p Paths) (*State, error) {
	data, err := os.ReadFile(p.stateFile())
	if errors.Is(err, fs.ErrNotExist) {
		return &State{Version: 1, Phase: Phase{Kind: Off}}, nil
	}
	if err != nil {
		return nil, err
	}
	var s State
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, fmt.Errorf("%s is damaged: %w", p.stateFile(), err)
	}
	if s.Phase.Kind == "" {
		s.Phase.Kind = Off
	}
	return &s, nil
}

// writeJSON replaces a file atomically, so a reader never sees half of it.
func writeJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	_, werr := tmp.Write(append(data, '\n'))
	cerr := tmp.Close()
	if werr != nil || cerr != nil {
		os.Remove(tmp.Name())
		return errors.Join(werr, cerr)
	}
	return os.Rename(tmp.Name(), path)
}
