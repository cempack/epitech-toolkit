package ui

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

// Layout is how a board shows its tasks.
type Layout int

const (
	// Rows: one row per task, a label column, a duration on the right
	// (epitech upgrade). The plain log uses the [ok]/[FAIL] tags.
	Rows Layout = iota
	// Sections: titled groups of findings (doctor, predeliver). The plain
	// log is the bash commands' own: "  ✓ text", "    fix: …".
	Sections
)

// Line is one finding or one row.
type Line struct {
	Mark  Mark
	Label string // Rows: the left column (defaults to the task's label)
	Text  string
	Notes []string // shown under the line, muted
	Fix   string   // the command that fixes it
}

type state int

const (
	pending state = iota
	running
	done
)

// Task is one unit of work on a board. Its methods are safe to call from
// any goroutine.
type Task struct {
	b        *Board
	group    string
	label    string
	state    state
	progress string
	start    time.Time
	took     time.Duration
	lines    []Line
}

// Board shows tasks as they run: a live table on a terminal, plain lines
// otherwise, always in the order the tasks were added.
type Board struct {
	Out    io.Writer
	Theme  *Theme
	Live   bool // a terminal: spinners and redraws
	Layout Layout
	// Durations shows how long each task took (Rows).
	Durations bool
	// Title is the panel title of a Rows board ("Steps" by default); a
	// Sections board titles each panel with its group.
	Title string

	mu        sync.Mutex
	outMu     sync.Mutex
	tasks     []*Task
	committed int    // tasks[:committed] are printed for good
	lastGroup string // the group of the last printed task
	labelW    int
	dirty     chan struct{}
	width     int
	start     time.Time
}

// NewBoard makes a board writing to out (live when out is a terminal and
// plain is false).
func NewBoard(out *os.File, layout Layout, plain bool) *Board {
	live := !plain && IsTerminal(out) && os.Getenv("TERM") != "dumb"
	return &Board{
		Out:    out,
		Theme:  NewTheme(out, live && WantColor(out)),
		Live:   live,
		Layout: layout,
		dirty:  make(chan struct{}, 1),
		width:  Width(out),
	}
}

// NewPlainBoard is a board for tests and pipes.
func NewPlainBoard(out io.Writer, layout Layout) *Board {
	return &Board{Out: out, Theme: NewTheme(out, false), Layout: layout, dirty: make(chan struct{}, 1), width: 80}
}

// Add registers a task, shown as pending until it starts.
func (b *Board) Add(group, label string) *Task {
	b.mu.Lock()
	defer b.mu.Unlock()
	t := &Task{b: b, group: group, label: label}
	b.tasks = append(b.tasks, t)
	if w := ansi.StringWidth(label); w > b.labelW {
		b.labelW = w
	}
	return t
}

// Start marks the task running, with what it's doing.
func (t *Task) Start(progress string) {
	t.b.mu.Lock()
	t.state = running
	t.progress = progress
	t.start = time.Now()
	t.b.mu.Unlock()
	t.b.notify()
}

// Progress updates what a running task says it's doing.
func (t *Task) Progress(format string, args ...any) {
	t.b.mu.Lock()
	t.progress = fmt.Sprintf(format, args...)
	t.b.mu.Unlock()
	t.b.notify()
}

// Done finishes the task with its lines.
func (t *Task) Done(lines ...Line) {
	t.b.mu.Lock()
	if t.state == pending {
		t.start = time.Now()
	}
	t.state = done
	t.took = time.Since(t.start)
	t.lines = lines
	t.b.mu.Unlock()
	t.b.notify()
}

// Lines are the task's result (after Done).
func (t *Task) Lines() []Line {
	t.b.mu.Lock()
	defer t.b.mu.Unlock()
	return t.lines
}

// Took is how long the task ran.
func (t *Task) Took() time.Duration {
	t.b.mu.Lock()
	defer t.b.mu.Unlock()
	return t.took
}

func (b *Board) notify() {
	if !b.Live {
		b.flushPlain()
		return
	}
	select {
	case b.dirty <- struct{}{}:
	default:
	}
}

// commitLocked renders what can be printed for good and marks it printed:
// on a terminal, the groups whose tasks are all done, each as a panel;
// otherwise each finished task with nothing pending before it.
func (b *Board) commitLocked() string {
	if b.Live {
		return b.commitPanelsLocked()
	}
	return b.commitLinesLocked()
}

func (b *Board) commitLinesLocked() string {
	var sb strings.Builder
	for b.committed < len(b.tasks) && b.tasks[b.committed].state == done {
		t := b.tasks[b.committed]
		if b.Layout == Sections && t.group != "" && t.group != b.lastGroup {
			sb.WriteString(b.groupHeader(t.group))
		}
		b.lastGroup = t.group
		sb.WriteString(b.renderDone(t))
		b.committed++
	}
	return sb.String()
}

func (b *Board) flushPlain() {
	// One flush at a time: what is committed is written in that order.
	b.outMu.Lock()
	defer b.outMu.Unlock()
	b.mu.Lock()
	out := b.commitLocked()
	b.mu.Unlock()
	if out != "" {
		io.WriteString(b.Out, out)
	}
}

func (b *Board) groupHeader(title string) string {
	return "\n" + title + "\n"
}

// renderDone is a finished task's lines, each ending with a newline.
func (b *Board) renderDone(t *Task) string {
	var sb strings.Builder
	for i, l := range t.lines {
		label := l.Label
		if label == "" {
			label = t.label
		}
		dur := ""
		if b.Durations && i == 0 {
			dur = Duration(t.took)
		}
		switch {
		case b.Layout == Rows:
			fmt.Fprintf(&sb, "%-6s %s: %s", l.Mark.Tag(), label, l.Text)
			if dur != "" {
				fmt.Fprintf(&sb, " (%s)", dur)
			}
			sb.WriteString("\n")
			for _, n := range l.Notes {
				fmt.Fprintf(&sb, "       %s\n", n)
			}
			if l.Fix != "" {
				fmt.Fprintf(&sb, "       fix: %s\n", l.Fix)
			}
		case l.Mark == Note:
			fmt.Fprintf(&sb, "    %s\n", l.Text)
		default:
			fmt.Fprintf(&sb, "  %s %s\n", l.Mark.Glyph(), l.Text)
			for _, n := range l.Notes {
				fmt.Fprintf(&sb, "    %s\n", n)
			}
			if l.Fix != "" {
				fmt.Fprintf(&sb, "    fix: %s\n", l.Fix)
			}
		}
	}
	return sb.String()
}

func padRight(s string, w int) string {
	if n := ansi.StringWidth(s); n < w {
		return s + strings.Repeat(" ", w-n)
	}
	return s
}

// Run shows the board while work runs, and returns work's error. On a
// terminal, ctrl+c cancels work's context.
func (b *Board) Run(ctx context.Context, work func(ctx context.Context) error) error {
	b.start = time.Now()
	if !b.Live {
		err := work(ctx)
		b.flushPlain()
		return err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	m := &model{b: b, cancel: cancel, spin: spinner.New(spinner.WithSpinner(spinner.MiniDot), spinner.WithStyle(b.Theme.Accent))}
	opts := []tea.ProgramOption{tea.WithOutput(b.Out), tea.WithoutSignalHandler(), tea.WithContext(context.WithoutCancel(ctx))}
	if !IsTerminal(os.Stdin) {
		opts = append(opts, tea.WithInput(nil))
	}
	p := tea.NewProgram(m, opts...)
	var werr error
	finished := make(chan struct{})
	go func() {
		werr = work(ctx)
		close(finished)
		p.Send(finishedMsg{})
	}()
	stop := make(chan struct{})
	go func() {
		for {
			select {
			case <-b.dirty:
				p.Send(dirtyMsg{})
			case <-stop:
				return
			}
		}
	}()
	_, perr := p.Run()
	// The program leaves its last (empty) frame as a space on the cursor's
	// line: clear it.
	io.WriteString(b.Out, "\r\x1b[K")
	close(stop)
	<-finished
	// Anything the program had no time to print.
	b.mu.Lock()
	rest := b.commitLocked()
	b.mu.Unlock()
	if rest != "" {
		io.WriteString(b.Out, rest)
	}
	if werr != nil {
		return werr
	}
	return perr
}

// Elapsed is how long the board has been running.
func (b *Board) Elapsed() time.Duration { return time.Since(b.start) }

type dirtyMsg struct{}
type finishedMsg struct{}

type model struct {
	b          *Board
	cancel     context.CancelFunc
	spin       spinner.Model
	cancelling bool
	quitting   bool
}

func (m *model) Init() tea.Cmd { return m.spin.Tick }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		if msg.String() == "ctrl+c" {
			m.cancelling = true
			m.cancel()
		}
		return m, nil
	case tea.WindowSizeMsg:
		m.b.mu.Lock()
		m.b.width = msg.Width
		m.b.mu.Unlock()
		return m, nil
	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spin, cmd = m.spin.Update(msg)
		return m, cmd
	case dirtyMsg:
		return m, m.commit()
	case finishedMsg:
		m.quitting = true
		return m, tea.Sequence(m.commit(), tea.Quit)
	}
	return m, nil
}

func (m *model) commit() tea.Cmd {
	m.b.mu.Lock()
	out := m.b.commitLocked()
	m.b.mu.Unlock()
	if out == "" {
		return nil
	}
	return tea.Println(strings.TrimSuffix(out, "\n"))
}

func (m *model) View() string {
	if m.quitting {
		return ""
	}
	b := m.b
	b.mu.Lock()
	defer b.mu.Unlock()
	th := b.Theme
	width := PanelWidth(b.width)
	var sb strings.Builder
	for _, g := range b.groupsLocked(b.committed) {
		sb.WriteString(b.panelLocked(g, m.spin.View(), width) + "\n")
	}
	finished := 0
	for _, t := range b.tasks {
		if t.state == done {
			finished++
		}
	}
	total := len(b.tasks)
	count := th.Bold.Render(fmt.Sprintf("%d", finished)) + th.Muted.Render(fmt.Sprintf("/%d", total))
	el := th.Muted.Render(Duration(time.Since(b.start)))
	hint := th.KeyHint("ctrl+c", "cancel")
	if m.cancelling {
		hint = th.Yellow.Render("cancelling…") + " " + th.Muted.Render("the running steps stop cleanly")
	}
	tail := "  " + count + "  " + el + "   " + hint
	barW := max(width-ansi.StringWidth(tail)-1, 10)
	sb.WriteString(" " + th.Bar(finished, total, barW) + tail + "\n")
	return sb.String()
}

// A group is a run of tasks with the same group name (a Rows board is one
// group).
type group struct {
	title string
	tasks []*Task
}

func (b *Board) groupsLocked(from int) []group {
	var gs []group
	for _, t := range b.tasks[from:] {
		name := t.group
		if b.Layout == Rows {
			name = b.Title
			if name == "" {
				name = "Steps"
			}
		}
		if len(gs) == 0 || gs[len(gs)-1].title != name {
			gs = append(gs, group{title: name})
		}
		gs[len(gs)-1].tasks = append(gs[len(gs)-1].tasks, t)
	}
	return gs
}

func (b *Board) commitPanelsLocked() string {
	var sb strings.Builder
	width := PanelWidth(b.width)
	for _, g := range b.groupsLocked(b.committed) {
		for _, t := range g.tasks {
			if t.state != done {
				return sb.String()
			}
		}
		sb.WriteString(b.panelLocked(g, "", width) + "\n")
		b.committed += len(g.tasks)
	}
	return sb.String()
}

// panelLocked draws a group: its finished tasks' lines, a spinner on the
// running ones, the pending ones muted.
func (b *Board) panelLocked(g group, spin string, width int) string {
	th := b.Theme
	inner := Inner(width)
	var lines []string
	right := ""
	finished := 0
	var longest time.Duration
	for _, t := range g.tasks {
		switch t.state {
		case done:
			finished++
			longest = max(longest, t.took)
			lines = append(lines, b.liveLines(t, inner)...)
		case running:
			label := t.label
			if b.Layout == Rows {
				label = padRight(th.Bold.Render(t.label), b.labelW)
			}
			row := spin + " " + label
			if t.progress != "" {
				row += "  " + th.Muted.Render(t.progress)
			}
			if el := time.Since(t.start); el > 2*time.Second {
				row = alignRight(row, th.Faint.Render(Duration(el)), inner)
			}
			lines = append(lines, row)
		default:
			label := t.label
			if b.Layout == Rows {
				label = padRight(t.label, b.labelW)
			}
			lines = append(lines, th.Faint.Render("· "+label))
		}
	}
	switch {
	case finished < len(g.tasks) && len(g.tasks) > 1:
		right = fmt.Sprintf("%d/%d", finished, len(g.tasks))
	case finished == len(g.tasks) && b.Durations && b.Layout == Rows:
		right = Duration(time.Since(b.start))
	case finished == len(g.tasks) && b.Durations:
		right = Duration(longest)
	}
	return th.Panel(g.title, right, lines, width)
}

// liveLines are a finished task's lines inside a panel inner columns wide.
func (b *Board) liveLines(t *Task, inner int) []string {
	th := b.Theme
	var out []string
	for i, l := range t.lines {
		label := l.Label
		if label == "" {
			label = t.label
		}
		if b.Layout == Rows {
			text := l.Text
			if l.Mark == OK || l.Mark == Skip || l.Mark == Info {
				text = th.Muted.Render(text)
			}
			pad := strings.Repeat(" ", b.labelW+4)
			first := th.Styled(l.Mark) + " " + padRight(th.Bold.Render(label), b.labelW) + "  "
			dur := ""
			if b.Durations && i == 0 {
				dur = th.Faint.Render(Duration(t.took))
			}
			rows := Wrap(first, pad, text, inner-ansi.StringWidth(dur)-2)
			if dur != "" {
				rows[0] = alignRight(rows[0], dur, inner)
			}
			out = append(out, rows...)
			for _, n := range l.Notes {
				out = append(out, Wrap(pad, pad, th.Muted.Render(n), inner)...)
			}
			if l.Fix != "" {
				out = append(out, Wrap(pad+th.Faint.Render("fix ")+" ", pad+"     ", th.Accent.Render(l.Fix), inner)...)
			}
			continue
		}
		if l.Mark == Note {
			out = append(out, Wrap("  ", "  ", th.Muted.Render(l.Text), inner)...)
			continue
		}
		out = append(out, Wrap(th.Styled(l.Mark)+" ", "  ", l.Text, inner)...)
		for _, n := range l.Notes {
			out = append(out, Wrap("  ", "    ", th.Muted.Render(n), inner)...)
		}
		if l.Fix != "" {
			out = append(out, Wrap("  "+th.Faint.Render("fix")+" ", "      ", th.Accent.Render(l.Fix), inner)...)
		}
	}
	return out
}

func alignRight(left, right string, width int) string {
	gap := width - ansi.StringWidth(left) - ansi.StringWidth(right)
	if gap < 2 {
		return left
	}
	return left + strings.Repeat(" ", gap) + right
}

// Conclude prints the command's last word: on a terminal a summary card,
// otherwise the verdict line ("✓ head" and plainTail).
func (b *Board) Conclude(m Mark, head, plainTail string, stats []Stat, next []string) {
	if !b.Live {
		fmt.Fprintln(b.Out)
		fmt.Fprintln(b.Out, b.Theme.Verdict(m, head, plainTail))
		return
	}
	took := ""
	if !b.start.IsZero() {
		took = Duration(time.Since(b.start))
	}
	fmt.Fprintln(b.Out)
	fmt.Fprintln(b.Out, b.Theme.Summary(m, head, stats, next, took, PanelWidth(b.width)))
	fmt.Fprintln(b.Out)
}

// Tally counts the marks of finished tasks' lines.
func Tally(tasks ...*Task) map[Mark]int {
	n := map[Mark]int{}
	for _, t := range tasks {
		if t == nil {
			continue
		}
		for _, l := range t.Lines() {
			n[l.Mark]++
		}
	}
	return n
}
