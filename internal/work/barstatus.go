package work

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// Work mode in a bar other than Omarchy's: `epitech work status --waybar`
// prints Waybar's custom-module JSON, `--line` one plain line (tmux,
// polybar, i3blocks), and --follow keeps printing, a line whenever it
// changes, for bars that read a running command.

// BarItem is Waybar's return-type json.
type BarItem struct {
	Text       string `json:"text"`
	Alt        string `json:"alt"`
	Tooltip    string `json:"tooltip"`
	Class      string `json:"class"`
	Percentage int    `json:"percentage"`
}

var barIcons = map[string]string{
	Off: "\U000F10D6", Focus: "\U000F051F", Break: "\U000F0176", LongBreak: "\U000F0176",
	Paused: "\U000F03E4", Idle: "\U000F04B2",
}

// BarStatus is the phase and its clock: the countdown, or what's left of
// the focus while paused or away.
func BarStatus(e *Engine, now time.Time) BarItem {
	ph := e.State.Phase
	day := e.State.Today
	item := BarItem{Alt: ph.Kind, Class: strings.ReplaceAll(ph.Kind, "_", "-"), Text: barIcons[ph.Kind]}
	if day.Goal > 0 {
		item.Percentage = min(100, day.Worked*100/day.Goal)
	}
	var clockText string
	switch ph.Kind {
	case Focus, Break, LongBreak:
		if ph.EndsAt != nil {
			clockText = clock(int(ph.EndsAt.Sub(now).Round(time.Second) / time.Second))
		}
	case Paused, Idle:
		clockText = clock(ph.Remaining)
	}
	if clockText != "" {
		item.Text += " " + clockText
	}
	var tip []string
	if ph.Kind == Off {
		tip = append(tip, "Work mode: no session")
	} else {
		head := phaseNames[ph.Kind]
		if ph.Kind == Focus || ph.Kind == Paused || ph.Kind == Idle {
			head += fmt.Sprintf(" %d", max(ph.Number, 1))
		}
		if s := e.State.Session; s != nil && s.Project != nil {
			head += " · " + s.Project.Name
		}
		tip = append(tip, head)
		if ph.EndsAt != nil {
			tip = append(tip, "until "+ph.EndsAt.Format("15:04"))
		}
	}
	today := "Today " + FormatHours(day.Worked)
	if day.Goal > 0 {
		today += " of " + FormatHours(day.Goal)
	}
	tip = append(tip, today)
	item.Tooltip = strings.Join(tip, "\n")
	return item
}

// BarLine is BarStatus as plain words: "Focus 32:10 · 2h10/4h", empty when
// no session runs.
func BarLine(e *Engine, now time.Time) string {
	ph := e.State.Phase
	if ph.Kind == Off {
		return ""
	}
	item := BarStatus(e, now)
	line := phaseNames[ph.Kind]
	if _, clockText, ok := strings.Cut(item.Text, " "); ok {
		line += " " + clockText
	}
	day := e.State.Today
	line += " · " + FormatHours(day.Worked)
	if day.Goal > 0 {
		line += "/" + FormatHours(day.Goal)
	}
	return line
}

func barOutput(e *Engine, now time.Time, waybar bool) string {
	if !waybar {
		return BarLine(e, now)
	}
	data, _ := json.Marshal(BarStatus(e, now))
	return string(data)
}
