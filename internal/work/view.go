package work

import (
	"fmt"

	"github.com/charmbracelet/lipgloss"
	"sort"
	"strings"
	"time"

	"github.com/cempack/epitech-toolkit/internal/ui"
)

// Snapshot is the state brought up to now in memory, for display only:
// nothing is saved and no effect runs.
func Snapshot(p Paths, now time.Time) (*Engine, error) {
	e, err := Open(p)
	if err != nil {
		return nil, err
	}
	e.settle(now)
	e.refreshSummary(now)
	e.Effects = nil
	return e, nil
}

var phaseNames = map[string]string{
	Focus: "Focus", Break: "Break", LongBreak: "Long break", Paused: "Paused", Idle: "Away", Off: "Off",
}

// clock writes seconds as 34:12 or 1:04:12.
func clock(secs int) string {
	if secs < 0 {
		secs = 0
	}
	if secs >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", secs/3600, secs%3600/60, secs%60)
	}
	return fmt.Sprintf("%02d:%02d", secs/60, secs%60)
}

// bar is a progress bar of width cells: done, then the rest faint. Past the
// goal it fills in green.
func bar(t *ui.Theme, worked, goal, width int) string {
	if width < 4 {
		width = 4
	}
	if goal <= 0 {
		return t.Faint.Render(strings.Repeat("─", width))
	}
	filled := min(max(worked*width/goal, 0), width) // a clock set back makes worked negative
	style := t.Accent
	if worked >= goal {
		style = t.Green
	}
	return style.Render(strings.Repeat("━", filled)) + t.Faint.Render(strings.Repeat("─", width-filled))
}

// Status is `epitech work` with no command: the Now and Today panels of
// the dashboard and the week, about twenty rows.
func Status(t *ui.Theme, e *Engine, now time.Time, width int) string {
	if width <= 0 {
		width = DashboardCols
	}
	width = min(width, DashboardCols)
	detail := "no session"
	if s := e.State.Session; s != nil && s.Project != nil {
		detail = projectLine(s.Project)
	}
	head := t.Header("work", detail)
	date := now.Format("Mon 2 Jan · 15:04")
	gap := max(width-2-lipgloss.Width(head)-len(date), 2)
	out := []string{" " + head + strings.Repeat(" ", gap) + t.Muted.Render(date), ""}
	if width >= 92 {
		full := width - 2
		lw := (full - 1) / 2
		out = append(out, indent(side(t, "Now", nowLines(t, e, now, lw-4), "Today", todayLines(t, e, now, full-1-lw-4), lw, full-1-lw)))
	} else {
		w := max(width-2, 40)
		out = append(out, indent(strings.Join(panel(t, "Now", nowLines(t, e, now, w-4), w), "\n")),
			indent(strings.Join(panel(t, "Today", todayLines(t, e, now, w-4), w), "\n")))
	}
	out = append(out, "", WeekStrip(t, e.State.Week, now))
	if e.State.Phase.Kind == Off {
		hint := "epitech work start"
		if e.State.LastProject != nil {
			hint += t.Muted.Render("  picks up " + e.State.LastProject.Name)
		}
		out = append(out, "", "  "+t.Key.Render(hint))
	} else {
		out = append(out, "", "  "+t.KeyHint("epitech work stats", "the whole dashboard")+"   "+t.KeyHint("epitech work toggle", "pause or resume"))
	}
	return strings.Join(out, "\n") + "\n"
}

func projectLine(p *Project) string {
	s := p.Name
	if p.Subject != "" {
		s += " · " + baseName(p.Subject)
		if p.Page > 0 && p.Pages > 0 {
			s += fmt.Sprintf(" p.%d/%d", p.Page, p.Pages)
		}
	}
	return s
}

// WeekStrip draws the last seven days as columns of eighths, today last.
func WeekStrip(t *ui.Theme, week []DaySummary, now time.Time) string {
	levels := []string{" ", "▁", "▂", "▃", "▄", "▅", "▆", "▇", "█"}
	top := 1
	for _, d := range week {
		top = max(top, d.Worked, d.Goal)
	}
	var cols, labels, hours []string
	for _, d := range week {
		day, _ := time.ParseInLocation("2006-01-02", d.Date, now.Location())
		cell := levels[min(d.Worked*8/top, 8)]
		if d.Worked < 360 {
			cell = " "
		}
		if d.Worked >= 360 && cell == " " {
			cell = "▁"
		}
		style := t.Accent
		switch {
		case d.Goal > 0 && d.Worked >= d.Goal:
			style = t.Green
		case d.Goal == 0 && d.Worked == 0:
			style = t.Faint
			cell = "·"
		case d.Worked == 0:
			cell = "_"
			style = t.Faint
		}
		cols = append(cols, style.Render(cell+cell+cell+cell))
		label := fmt.Sprintf("%-4s", day.Format("Mon")[:2])
		if d.Date == dateOf(now) {
			label = t.Bold.Render(label)
		} else {
			label = t.Muted.Render(label)
		}
		labels = append(labels, label)
		h := ""
		if d.Worked >= 360 {
			h = hoursShort(d.Worked)
		}
		hours = append(hours, t.Faint.Render(fmt.Sprintf("%-4s", h)))
	}
	worked, goal := 0, 0
	for _, d := range week {
		worked += d.Worked
		goal += d.Goal
	}
	sum := FormatHours(worked)
	if goal > 0 {
		sum += t.Muted.Render(" of " + FormatHours(goal))
	}
	return "  " + t.Bold.Render("Week ") + " " + strings.Join(cols, " ") + "  " + sum + "\n" +
		"        " + strings.Join(labels, " ") + "\n" +
		"        " + strings.Join(hours, " ")
}

// HeatmapWeeks is how many weeks Heatmap draws: no more than asked, nor
// (past eight) more than the history covers.
func HeatmapWeeks(e *Engine, now time.Time, weeks int) int {
	days := e.Days()
	if len(days) == 0 {
		return min(weeks, 8)
	}
	first, err := time.ParseInLocation("2006-01-02", days[0], now.Location())
	if err != nil {
		return weeks
	}
	span := int(truncDay(now).Sub(truncDay(first)).Hours()/24)/7 + 1
	return min(weeks, max(span, 8))
}

// Heatmap is the last `weeks` weeks, Monday on top, one cell a day, shaded
// by how much of the goal was done.
func Heatmap(t *ui.Theme, e *Engine, now time.Time, weeks int) string {
	// Start on the Monday `weeks-1` weeks back.
	offset := (int(now.Weekday()) + 6) % 7
	start := time.Date(now.Year(), now.Month(), now.Day()-offset-7*(weeks-1), 12, 0, 0, 0, now.Location())
	first := now
	if days := e.Days(); len(days) > 0 {
		if d, err := time.ParseInLocation("2006-01-02", days[0], now.Location()); err == nil {
			first = d
		}
	}
	// No weeks before the history starts (keep at least eight).
	if span := int(truncDay(now).Sub(truncDay(first)).Hours()/24)/7 + 1; span < weeks {
		weeks = max(span, 8)
		start = time.Date(now.Year(), now.Month(), now.Day()-offset-7*(weeks-1), 12, 0, 0, 0, now.Location())
	}
	rows := make([][]string, 7)
	for w := 0; w < weeks; w++ {
		for d := 0; d < 7; d++ {
			day := start.AddDate(0, 0, w*7+d)
			cell := "  "
			if !truncDay(day).After(now) && !day.Before(truncDay(first)) {
				h := e.History[dateOf(day)]
				goal := e.Config.GoalFor(day)
				worked := 0
				if h != nil {
					worked, goal = h.Worked, h.Goal
				}
				cell = heatCell(t, worked, goal)
			}
			rows[d] = append(rows[d], cell)
		}
	}
	var b strings.Builder
	// Month names over the week they start in.
	months := []rune(strings.Repeat(" ", weeks*2+2))
	last, free := -1, 0
	for w := 0; w < weeks; w++ {
		monday := start.AddDate(0, 0, w*7)
		if m := int(monday.Month()); m != last {
			name := []rune(monday.Format("Jan"))
			if w*2 >= free && w*2+len(name) <= len(months) {
				copy(months[w*2:], name)
				free = w*2 + len(name) + 1
			}
			last = m
		}
	}
	b.WriteString("     " + t.Muted.Render(strings.TrimRight(string(months), " ")) + "\n")
	names := []string{"Mo", "", "We", "", "Fr", "", "Su"}
	for d := 0; d < 7; d++ {
		b.WriteString("  " + t.Muted.Render(fmt.Sprintf("%-2s", names[d])) + " " + strings.Join(rows[d], "") + "\n")
	}
	b.WriteString("     " + t.Faint.Render("less ") + heatCell(t, 0, 1) + heatCell(t, 1, 4) + heatCell(t, 2, 4) +
		heatCell(t, 3, 4) + heatCell(t, 4, 4) + t.Faint.Render(" goal"))
	return b.String()
}

func heatCell(t *ui.Theme, worked, goal int) string {
	switch {
	case goal == 0 && worked == 0:
		return t.Faint.Render("· ")
	case worked == 0:
		return t.Faint.Render("░░")
	case goal == 0 || worked >= goal:
		return t.Green.Render("██")
	case worked*2 >= goal:
		return t.Accent.Render("▓▓")
	default:
		return t.Accent.Render("▒▒")
	}
}

// ProjectTotals sums worked time per project over the days from..to.
func ProjectTotals(e *Engine, from, to time.Time) []struct {
	Name string
	Secs int
} {
	sums := map[string]int{}
	for key, d := range e.History {
		day, err := time.ParseInLocation("2006-01-02", key, from.Location())
		if err != nil || day.Before(truncDay(from)) || day.After(to) {
			continue
		}
		for name, s := range d.Projects {
			sums[name] += s
		}
	}
	out := make([]struct {
		Name string
		Secs int
	}, 0, len(sums))
	for n, s := range sums {
		out = append(out, struct {
			Name string
			Secs int
		}{n, s})
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Secs > out[j].Secs || out[i].Secs == out[j].Secs && out[i].Name < out[j].Name
	})
	return out
}

func truncDay(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}
