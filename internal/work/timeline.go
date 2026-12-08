package work

import (
	"bufio"
	"encoding/json"
	"os"
	"strings"
	"time"

	"github.com/cempack/epitech-toolkit/internal/ui"
)

// Span is a stretch of focus.
type Span struct{ From, To time.Time }

// FocusSpans rebuilds the day's focus from log.jsonl: a focus opens at
// start, focus and resume, and closes at pause, idle, focus_done,
// skip_focus and stop. One still open runs to now.
func (e *Engine) FocusSpans(now time.Time) []Span {
	f, err := os.Open(e.Paths.logFile())
	if err != nil {
		return nil
	}
	defer f.Close()
	day := dateOf(now)
	var spans []Span
	var open *time.Time
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var ev Event
		if json.Unmarshal(sc.Bytes(), &ev) != nil {
			continue
		}
		at := ev.At.In(now.Location())
		if dateOf(at) != day {
			if open != nil && dateOf(at) > day {
				break
			}
			if dateOf(at) < day {
				// A focus open over midnight starts today at 00:00.
				switch ev.Type {
				case "start", "focus", "resume", "switch":
					if ev.Type != "switch" {
						t := truncDay(now)
						open = &t
					}
				default:
					open = nil
				}
			}
			continue
		}
		switch ev.Type {
		case "start", "focus", "resume":
			if open == nil {
				t := at
				open = &t
			}
		case "pause", "idle", "focus_done", "skip_focus", "stop":
			if open != nil {
				spans = append(spans, Span{*open, at})
				open = nil
			}
		}
	}
	if open != nil && e.State.Phase.Kind == Focus {
		spans = append(spans, Span{*open, now})
	}
	return spans
}

// Timeline draws the day's focus on a strip of width cells, from the hour
// of the first focus (or 9:00) to the hour after now, with hour ticks under
// it.
func Timeline(t *ui.Theme, spans []Span, now time.Time, width int) []string {
	startHour := 9
	if len(spans) > 0 && spans[0].From.Hour() < startHour {
		startHour = spans[0].From.Hour()
	}
	endHour := max(now.Hour()+2, startHour+4)
	if endHour > 24 {
		endHour = 24
	}
	// Wall-clock hours, so a DST day's axis still reads 9, 10, 11…
	at := func(h int) time.Time {
		return time.Date(now.Year(), now.Month(), now.Day(), h, 0, 0, 0, now.Location())
	}
	start := at(startHour)
	total := at(endHour).Sub(start)
	cells := max(width, 8)
	slot := total / time.Duration(cells)
	var strip strings.Builder
	for i := 0; i < cells; i++ {
		a := start.Add(time.Duration(i) * slot)
		b := a.Add(slot)
		var covered time.Duration
		for _, s := range spans {
			lo, hi := maxTime(a, s.From), minTime(b, s.To)
			if hi.After(lo) {
				covered += hi.Sub(lo)
			}
		}
		switch {
		case !a.Before(now):
			strip.WriteString(t.Faint.Render(" "))
		case covered >= slot*2/3:
			strip.WriteString(t.Accent.Render("█"))
		case covered > 0:
			strip.WriteString(t.Accent.Render("▌"))
		case !b.Before(now):
			strip.WriteString(t.Yellow.Render("│"))
		default:
			strip.WriteString(t.Faint.Render("·"))
		}
	}
	// Hour labels where they fit, every 1, 2 or 3 hours.
	step := 1
	for (endHour-startHour)/step*3 > cells {
		step++
	}
	ticks := []rune(strings.Repeat(" ", cells+2))
	for h := startHour; h < endHour; h += step {
		pos := int(at(h).Sub(start) / slot)
		label := []rune(twoDigits(h))
		if pos+len(label) <= len(ticks) {
			copy(ticks[pos:], label)
		}
	}
	return []string{strip.String(), t.Faint.Render(strings.TrimRight(string(ticks), " "))}
}

func twoDigits(h int) string {
	if h < 10 {
		return "0" + string(rune('0'+h))
	}
	return string(rune('0'+h/10)) + string(rune('0'+h%10))
}

func maxTime(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}
