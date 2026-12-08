package work

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"

	"github.com/cempack/epitech-toolkit/internal/ui"
)

// The stats screen, `epitech work stats`: panels for now, today, the week,
// the last months, projects and records. Everything is drawn from the
// state brought up to the second, so the countdown runs live.

// bigDigits is a three-row font of half blocks for the countdown.
var bigDigits = map[rune][3]string{
	'0': {"█▀█", "█ █", "█▄█"},
	'1': {"▀█ ", " █ ", "▄█▄"},
	'2': {"▀▀█", "█▀▀", "█▄▄"},
	'3': {"▀▀█", " ▀█", "▄▄█"},
	'4': {"█ █", "▀▀█", "  █"},
	'5': {"█▀▀", "▀▀█", "▄▄█"},
	'6': {"█▀▀", "█▀█", "█▄█"},
	'7': {"▀▀█", "  █", "  █"},
	'8': {"█▀█", "█▀█", "█▄█"},
	'9': {"█▀█", "▀▀█", "▄▄█"},
	':': {" ", "▀", "▀"},
}

func bigClock(s string) [3]string {
	var rows [3]string
	for i, r := range s {
		g, ok := bigDigits[r]
		if !ok {
			continue
		}
		for k := range rows {
			if i > 0 {
				rows[k] += " "
			}
			rows[k] += g[k]
		}
	}
	return rows
}

// panel draws a rounded box of the given outer width with the title set
// in its top edge. Lines are padded (or cut) to fit.
func panel(t *ui.Theme, title string, lines []string, width int) []string {
	inner := width - 4
	edge := t.Faint
	head := " " + t.Bold.Render(title) + " "
	fill := max(width-3-lipgloss.Width(head), 0)
	out := []string{edge.Render("╭─") + head + edge.Render(strings.Repeat("─", fill)+"╮")}
	for _, l := range lines {
		w := lipgloss.Width(l)
		if w > inner {
			l = truncate(l, inner)
			w = lipgloss.Width(l)
		}
		out = append(out, edge.Render("│")+" "+l+strings.Repeat(" ", inner-w)+" "+edge.Render("│"))
	}
	out = append(out, edge.Render("╰"+strings.Repeat("─", width-2)+"╯"))
	return out
}

// truncate cuts plain or styled text to w cells (styles are dropped from
// cut lines; only long project names get here).
func truncate(s string, w int) string {
	plain := []rune(stripANSI(s))
	if len(plain) <= w {
		return string(plain)
	}
	return string(plain[:max(w-1, 0)]) + "…"
}

func stripANSI(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == 0x1b {
			for i < len(s) && !(s[i] >= 'A' && s[i] <= 'Z' || s[i] >= 'a' && s[i] <= 'z') {
				i++
			}
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// side puts two panels next to each other, padding the shorter body so
// both boxes end on the same row.
func side(t *ui.Theme, lt string, l []string, rt string, r []string, lw, rw int) string {
	for len(l) < len(r) {
		l = append(l, "")
	}
	for len(r) < len(l) {
		r = append(r, "")
	}
	return lipgloss.JoinHorizontal(lipgloss.Top,
		strings.Join(panel(t, lt, l, lw), "\n"), " ", strings.Join(panel(t, rt, r, rw), "\n"))
}

// centre pads each line so the block sits in the middle of w cells.
func centre(lines []string, w int) []string {
	widest := 0
	for _, l := range lines {
		widest = max(widest, lipgloss.Width(l))
	}
	pad := strings.Repeat(" ", max((w-widest)/2, 0))
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = pad + l
	}
	return out
}

func nowLines(t *ui.Theme, e *Engine, now time.Time, w int) []string {
	lines := nowBody(t, e, now, w)
	if len(lines) < 2 {
		return lines
	}
	// The big clock and its label in the middle; the bar keeps the width.
	head := centre(lines[:len(lines)-2], w)
	return append(head, lines[len(lines)-2:]...)
}

func nowBody(t *ui.Theme, e *Engine, now time.Time, w int) []string {
	st := e.State
	ph := st.Phase
	switch ph.Kind {
	case Focus, Break, LongBreak:
		left := 0
		if ph.EndsAt != nil {
			left = max(int(ph.EndsAt.Sub(now)/time.Second), 0)
		}
		style := t.Accent
		label := fmt.Sprintf("FOCUS %d", ph.Number)
		if ph.Kind != Focus {
			style = t.Green
			label = strings.ToUpper(phaseNames[ph.Kind])
		}
		digits := bigClock(clock(left))
		lines := []string{style.Render("● ") + t.Bold.Render(label), ""}
		for _, d := range digits {
			lines = append(lines, " "+style.Render(d))
		}
		lines = append(lines, "")
		total := 1
		if ph.EndsAt != nil {
			total = max(int(ph.EndsAt.Sub(ph.StartedAt)/time.Second)+ph.Done, 1)
		}
		gone := total - left
		lines = append(lines, bar(t, gone, total, w-12)+t.Muted.Render(" "+endsLabel(ph)))
		switch {
		case ph.Kind == Focus && ph.Next == LongBreak:
			lines = append(lines, t.Muted.Render("a long break comes next"))
		case ph.Kind == Focus:
			lines = append(lines, t.Muted.Render("a break comes next"))
		default:
			lines = append(lines, t.Muted.Render("stand up, drink some water"))
		}
		return lines
	case Paused, Idle:
		word := "PAUSED"
		why := "space to resume"
		if ph.Kind == Idle {
			word, why = "AWAY", "resumes when you're back"
		}
		lines := []string{t.Yellow.Render("◌ ") + t.Bold.Render(word), ""}
		for _, d := range bigClock(clock(ph.Remaining)) {
			lines = append(lines, " "+t.Faint.Render(d))
		}
		return append(lines, "", t.Muted.Render("of focus left · "+why))
	}
	lines := []string{t.Muted.Render("○ ") + t.Bold.Render("NOT WORKING"), ""}
	for _, d := range bigClock("00:00") {
		lines = append(lines, " "+t.Faint.Render(d))
	}
	hint := "space to start"
	if st.LastProject != nil {
		hint += ", picks up " + st.LastProject.Name
	}
	return append(lines, "", t.Muted.Render(hint))
}

func endsLabel(ph Phase) string {
	if ph.EndsAt == nil {
		return ""
	}
	return "until " + ph.EndsAt.Format("15:04")
}

func todayLines(t *ui.Theme, e *Engine, now time.Time, w int) []string {
	today := e.State.Today
	goal := today.Goal
	if goal == 0 {
		lines := []string{t.Bold.Render(FormatHours(today.Worked)) + t.Muted.Render("  rest day, no goal"), ""}
		lines = append(lines, bar(t, 0, 0, w-4), "")
		if today.Pomodoros > 0 {
			lines = append(lines, dots(t, today.Pomodoros, today.Pomodoros)+t.Muted.Render("  "+plural(today.Pomodoros, "pomodoro")))
		}
		return append(lines, t.Muted.Render("a weekend session is a bonus"))
	}
	pct := min(today.Worked*100/goal, 999)
	head := t.Bold.Render(FormatHours(today.Worked)) + t.Muted.Render(" / "+FormatHours(goal))
	pctText := fmt.Sprintf("%d%%", pct)
	pad := max(w-4-lipgloss.Width(head)-len(pctText), 1)
	pctStyle := t.Accent
	if today.Worked >= goal {
		pctStyle = t.Green
	}
	lines := []string{head + strings.Repeat(" ", pad) + pctStyle.Render(pctText), bar(t, today.Worked, goal, w-4), ""}
	focusLen := e.Config.Pomodoro.Focus * 60
	target := int(math.Ceil(float64(goal) / float64(max(focusLen, 60))))
	lines = append(lines, dots(t, today.Pomodoros, target)+t.Muted.Render(fmt.Sprintf("  %d of %d pomodoros", today.Pomodoros, target)))
	if today.Worked >= goal {
		lines = append(lines, t.Green.Render("goal reached")+t.Muted.Render(", anything more is a bonus"))
	} else {
		left := goal - today.Worked
		line := FormatHours(left) + " to go"
		if e.State.Phase.Kind != Off {
			line += " · done around " + e.finishAt(now, left).Format("15:04")
		}
		lines = append(lines, t.Muted.Render(line))
	}
	if today.Streak > 0 {
		lines = append(lines, t.Yellow.Render("▲ ")+t.Bold.Render(fmt.Sprintf("%d-day streak", today.Streak)))
	}
	if spans := e.FocusSpans(now); len(spans) > 0 || e.State.Phase.Kind != Off {
		lines = append(lines, "")
		lines = append(lines, Timeline(t, spans, now, w-4)...)
	}
	return lines
}

// finishAt estimates when `left` more seconds of focus are done, counting
// the breaks between pomodoros.
func (e *Engine) finishAt(now time.Time, left int) time.Time {
	p := e.Config.Pomodoro
	focus := p.Focus * 60
	at := now
	ph := e.State.Phase
	number := ph.Number
	// Whether a break comes before the next focus: not in a break already,
	// nor with no session (it starts with a focus).
	breakFirst := false
	switch ph.Kind {
	case Focus:
		inThis := int(ph.EndsAt.Sub(now) / time.Second)
		if left <= inThis {
			return now.Add(time.Duration(left) * time.Second)
		}
		left -= inThis
		at = *ph.EndsAt
		breakFirst = true
	case Break, LongBreak:
		at = *ph.EndsAt
		number++
	case Paused, Idle:
		if left <= ph.Remaining {
			return now.Add(time.Duration(left) * time.Second)
		}
		left -= ph.Remaining
		at = now.Add(time.Duration(ph.Remaining) * time.Second)
		breakFirst = true
	}
	for left > 0 {
		if breakFirst {
			brk := p.Break
			if p.LongEvery > 0 && number%p.LongEvery == 0 {
				brk = p.LongBreak
			}
			at = at.Add(time.Duration(brk) * time.Minute)
			number++
		}
		breakFirst = true
		chunk := min(left, focus)
		at = at.Add(time.Duration(chunk) * time.Second)
		left -= chunk
	}
	return at
}

func dots(t *ui.Theme, done, target int) string {
	var b strings.Builder
	for i := 0; i < max(done, target); i++ {
		if i > 0 {
			b.WriteByte(' ')
		}
		switch {
		case i < done && i >= target:
			b.WriteString(t.Green.Render("●"))
		case i < done:
			b.WriteString(t.Accent.Render("●"))
		default:
			b.WriteString(t.Faint.Render("○"))
		}
	}
	return b.String()
}

// weekChart is the last seven days as bars six rows high, the goal a
// dotted line through them.
func weekChart(t *ui.Theme, week []DaySummary, now time.Time) []string {
	const rows = 6
	eighths := []string{" ", "▁", "▂", "▃", "▄", "▅", "▆", "▇", "█"}
	top := 1
	goal := 0
	for _, d := range week {
		top = max(top, d.Worked, d.Goal)
		goal = max(goal, d.Goal)
	}
	goalRow := -1
	if goal > 0 {
		goalRow = rows - 1 - min(goal*rows/top, rows-1)
		if goal*rows/top == rows {
			goalRow = 0
		}
	}
	var lines []string
	for r := 0; r < rows; r++ {
		fromBottom := rows - 1 - r
		axis := "    "
		if r == goalRow {
			axis = t.Faint.Render(fmt.Sprintf("%3s ", hoursShort(goal)))
			if len(hoursShort(goal)) > 3 {
				axis = t.Faint.Render(hoursShort(goal)[:2] + "  ")
			}
		}
		var cells []string
		for _, d := range week {
			level := d.Worked * rows * 8 / top
			n := min(max(level-fromBottom*8, 0), 8)
			cell := strings.Repeat(eighths[n], 4)
			style := t.Accent
			if d.Goal > 0 && d.Worked >= d.Goal {
				style = t.Green
			}
			switch {
			case n == 0 && r == goalRow:
				cells = append(cells, t.Faint.Render("┄┄┄┄"))
			case n == 0:
				cells = append(cells, "    ")
			default:
				cells = append(cells, style.Render(cell))
			}
		}
		lines = append(lines, axis+strings.Join(cells, " "))
	}
	var labels, hours []string
	for _, d := range week {
		day, _ := time.ParseInLocation("2006-01-02", d.Date, now.Location())
		l := fmt.Sprintf(" %-3s", day.Format("Mon")[:2])
		if d.Date == dateOf(now) {
			labels = append(labels, t.Bold.Render(l))
		} else {
			labels = append(labels, t.Muted.Render(l))
		}
		h := ""
		if d.Worked >= 360 {
			h = hoursShort(d.Worked)
		}
		hours = append(hours, t.Faint.Render(fmt.Sprintf("%-4s", h)))
	}
	lines = append(lines, "    "+strings.Join(labels, " "), "    "+strings.Join(hours, " "))
	worked, total := 0, 0
	for _, d := range week {
		worked += d.Worked
		total += d.Goal
	}
	sum := t.Bold.Render(FormatHours(worked))
	if total > 0 {
		sum += t.Muted.Render(" of " + FormatHours(total))
	}
	return append(lines, "", "    "+sum)
}

// hoursShort is 4h, 3h20, 45m: four cells at most.
func hoursShort(secs int) string {
	h, m := secs/3600, secs%3600/60
	switch {
	case h == 0:
		return fmt.Sprintf("%dm", m)
	case m == 0 || h >= 10:
		return fmt.Sprintf("%dh", h)
	default:
		return fmt.Sprintf("%dh%02d", h, m)
	}
}

func projectLines(t *ui.Theme, e *Engine, now time.Time, span, w int) []string {
	rg := ranges[span%len(ranges)]
	from := time.Date(1970, 1, 1, 0, 0, 0, 0, now.Location())
	if rg.Days > 0 {
		from = now.AddDate(0, 0, -(rg.Days - 1))
	}
	totals := ProjectTotals(e, from, now)
	if len(totals) == 0 {
		return []string{t.Faint.Render("nothing yet")}
	}
	nameW := 6
	for i, p := range totals {
		if i < 5 {
			nameW = max(nameW, min(len([]rune(p.Name)), 18))
		}
	}
	barW := max(w-4-nameW-8, 4)
	top := max(totals[0].Secs, 1)
	var lines []string
	for i, p := range totals {
		if i == 5 {
			lines = append(lines, t.Faint.Render(fmt.Sprintf("+ %d more", len(totals)-5)))
			break
		}
		name := p.Name
		if len([]rune(name)) > nameW {
			name = string([]rune(name)[:nameW-1]) + "…"
		}
		n := max(p.Secs*barW/top, 1)
		lines = append(lines, fmt.Sprintf("%-*s ", nameW, name)+t.Accent.Render(strings.Repeat("■", n))+" "+t.Muted.Render(FormatHours(p.Secs)))
	}
	return lines
}

func recordLines(t *ui.Theme, e *Engine, now time.Time) []string {
	r := e.Records(now)
	stat := func(value, label string) string {
		return t.Bold.Render(fmt.Sprintf("%-8s", value)) + " " + t.Muted.Render(label)
	}
	lines := []string{
		stat(FormatHours(r.Total), "worked in all"),
		stat(fmt.Sprint(r.Pomodoros), "pomodoros"),
		stat(plural(r.BestStreak, "day"), "best streak"),
	}
	if r.GoalDaysOf > 0 {
		lines = append(lines,
			stat(fmt.Sprintf("%d/%d", r.GoalDays, r.GoalDaysOf), "goal days, last 30"),
			stat(FormatHours(r.Average), "a goal day, on average"))
	}
	return lines
}

// Dashboard draws the stats screen for a terminal width cells wide.
func Dashboard(t *ui.Theme, e *Engine, now time.Time, width, span int) string {
	if width <= 0 {
		width = 100
	}
	detail := "no session"
	if s := e.State.Session; s != nil && s.Project != nil {
		detail = projectLine(s.Project)
	}
	date := now.Format("Mon 2 Jan · 15:04")
	head := t.Header("work", detail)
	gap := max(width-2-lipgloss.Width(head)-len(date), 2)
	out := []string{" " + head + strings.Repeat(" ", gap) + t.Muted.Render(date), ""}

	rg := ranges[span%len(ranges)]
	if width >= 92 {
		full := min(width-2, 120)
		lw := (full - 1) / 2
		rw := full - 1 - lw
		weeks := HeatmapWeeks(e, now, min((rw-8)/2, 26))
		out = append(out,
			indent(side(t, "Now", nowLines(t, e, now, lw-4), "Today", todayLines(t, e, now, rw-4), lw, rw)),
			indent(side(t, "This week", weekChart(t, e.State.Week, now), fmt.Sprintf("Last %d weeks", weeks), strings.Split(Heatmap(t, e, now, weeks), "\n"), lw, rw)),
			indent(side(t, "Projects · "+rg.Name, projectLines(t, e, now, span, lw), "Records", recordLines(t, e, now), lw, rw)))
	} else {
		w := max(width-2, 40)
		weeks := HeatmapWeeks(e, now, min((w-12)/2, 16))
		for _, p := range []struct {
			title string
			lines []string
		}{
			{"Now", nowLines(t, e, now, w-4)},
			{"Today", todayLines(t, e, now, w-4)},
			{"This week", weekChart(t, e.State.Week, now)},
			{fmt.Sprintf("Last %d weeks", weeks), strings.Split(Heatmap(t, e, now, weeks), "\n")},
			{"Projects · " + rg.Name, projectLines(t, e, now, span, w)},
			{"Records", recordLines(t, e, now)},
		} {
			out = append(out, indent(strings.Join(panel(t, p.title, p.lines, w), "\n")))
		}
	}
	return strings.Join(out, "\n")
}

func indent(s string) string {
	return " " + strings.ReplaceAll(s, "\n", "\n ")
}
