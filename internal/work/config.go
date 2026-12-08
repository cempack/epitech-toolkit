package work

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Config is ~/.config/epitech/work.json. Every field is optional.
type Config struct {
	// Hours per weekday, keyed mon…sun.
	Goals    map[string]float64 `json:"goals"`
	Pomodoro Pomodoro           `json:"pomodoro"`
	// Seconds without input before focus stops counting.
	IdlePause int `json:"idle_pause"`
	// The prompt copied to the clipboard when Gemini opens.
	Prompt string          `json:"prompt"`
	Apps   map[string]bool `json:"apps"`
	// Without Omarchy's bar: a full-screen terminal at each break.
	BreakScreen bool `json:"break_screen"`
}

// Pomodoro lengths in minutes.
type Pomodoro struct {
	Focus      int  `json:"focus"`
	Break      int  `json:"break"`
	LongBreak  int  `json:"long_break"`
	LongEvery  int  `json:"long_every"`
	AutoResume bool `json:"auto_resume"`
}

var weekdays = []string{"sun", "mon", "tue", "wed", "thu", "fri", "sat"}

// DefaultConfig: four hours on weekdays, weekends off; 50-minute focus with
// 10-minute breaks and a 20-minute one every third, which suits long
// stretches of C better than the classic 25/5.
func DefaultConfig() Config {
	return Config{
		Goals:     map[string]float64{"mon": 4, "tue": 4, "wed": 4, "thu": 4, "fri": 4, "sat": 0, "sun": 0},
		Pomodoro:  Pomodoro{Focus: 50, Break: 10, LongBreak: 20, LongEvery: 3, AutoResume: true},
		IdlePause: 300, BreakScreen: true,
		Prompt: "~/.config/epitech/gemini-prompt.md",
		Apps:   map[string]bool{"gemini": true, "pdf": true, "spotify": true, "browser": true},
	}
}

// LoadConfig merges the file over the defaults; a missing file is the
// defaults, a broken one an error naming it.
func LoadConfig(p Paths) (Config, error) {
	cfg := DefaultConfig()
	data, err := os.ReadFile(p.Config)
	if errors.Is(err, fs.ErrNotExist) {
		return cfg, nil
	}
	if err != nil {
		return cfg, err
	}
	var file struct {
		Goals       map[string]float64 `json:"goals"`
		Pomodoro    *json.RawMessage   `json:"pomodoro"`
		IdlePause   *int               `json:"idle_pause"`
		Prompt      *string            `json:"prompt"`
		Apps        map[string]bool    `json:"apps"`
		BreakScreen *bool              `json:"break_screen"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		return cfg, fmt.Errorf("%s: %w", p.Config, err)
	}
	for day, hours := range file.Goals {
		day = strings.ToLower(day)
		if len(day) > 3 {
			day = day[:3]
		}
		if _, ok := cfg.Goals[day]; ok && hours >= 0 && hours <= 24 {
			cfg.Goals[day] = hours
		}
	}
	if file.Pomodoro != nil {
		pom := cfg.Pomodoro
		if err := json.Unmarshal(*file.Pomodoro, &pom); err != nil {
			return cfg, fmt.Errorf("%s: pomodoro: %w", p.Config, err)
		}
		cfg.Pomodoro = sanePomodoro(pom, cfg.Pomodoro)
	}
	// 0 turns the idle pause off; under 30 s it would stop the clock while
	// you read.
	if file.IdlePause != nil && (*file.IdlePause == 0 || *file.IdlePause >= 30) {
		cfg.IdlePause = *file.IdlePause
	}
	if file.BreakScreen != nil {
		cfg.BreakScreen = *file.BreakScreen
	}
	if file.Prompt != nil {
		cfg.Prompt = *file.Prompt
	}
	for app, on := range file.Apps {
		cfg.Apps[app] = on
	}
	return cfg, nil
}

func sanePomodoro(p, def Pomodoro) Pomodoro {
	clamp := func(v, lo, hi, fallback int) int {
		if v < lo || v > hi {
			return fallback
		}
		return v
	}
	p.Focus = clamp(p.Focus, 5, 180, def.Focus)
	p.Break = clamp(p.Break, 1, 60, def.Break)
	p.LongBreak = clamp(p.LongBreak, 1, 90, def.LongBreak)
	p.LongEvery = clamp(p.LongEvery, 1, 12, def.LongEvery)
	return p
}

// GoalFor is the day's goal in seconds.
func (c Config) GoalFor(day time.Time) int {
	return int(c.Goals[weekdays[day.Weekday()]] * 3600)
}

// PromptPath expands ~.
func (c Config) PromptPath() string {
	if strings.HasPrefix(c.Prompt, "~/") {
		home, _ := os.UserHomeDir()
		return filepath.Join(home, c.Prompt[2:])
	}
	return c.Prompt
}
