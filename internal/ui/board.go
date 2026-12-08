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

// commitLocked renders the tasks that are done and have nothing pending
// before them, and marks them printed.
func (b *Board) commitLocked() string {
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
	if b.Live {
		return "\n " + b.Theme.Bold.Render(title) + "\n"
	}
	return "\n" + title + "\n"
}

// renderDone is a finished task's lines, each ending with a newline.
func (b *Board) renderDone(t *Task) string {
	var sb strings.Builder
	th := b.Theme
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
		case b.Layout == Rows && !b.Live:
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
		case b.Layout == Rows:
			text := l.Text
			if l.Mark == OK || l.Mark == Skip || l.Mark == Info {
				text = th.Muted.Render(text)
			}
			row := " " + th.Styled(l.Mark) + " " + padRight(th.Bold.Render(label), b.labelW) + "  " + text
			if dur != "" {
				row = b.alignRight(row, th.Faint.Render(dur))
			}
			sb.WriteString(row + "\n")
			for _, n := range l.Notes {
				sb.WriteString("   " + strings.Repeat(" ", b.labelW) + "  " + th.Muted.Render(n) + "\n")
			}
			if l.Fix != "" {
				sb.WriteString("   " + strings.Repeat(" ", b.labelW) + "  " + th.Faint.Render("fix ") + th.Accent.Render(l.Fix) + "\n")
			}
		case l.Mark == Note && !b.Live:
			fmt.Fprintf(&sb, "    %s\n", l.Text)
		case l.Mark == Note:
			sb.WriteString("     " + th.Muted.Render(l.Text) + "\n")
		case !b.Live:
			fmt.Fprintf(&sb, "  %s %s\n", l.Mark.Glyph(), l.Text)
			for _, n := range l.Notes {
				fmt.Fprintf(&sb, "    %s\n", n)
			}
			if l.Fix != "" {
				fmt.Fprintf(&sb, "    fix: %s\n", l.Fix)
			}
		default:
			sb.WriteString("   " + th.Styled(l.Mark) + " " + l.Text + "\n")
			for _, n := range l.Notes {
				sb.WriteString("     " + th.Muted.Render(n) + "\n")
			}
			if l.Fix != "" {
				sb.WriteString("     " + th.Faint.Render("fix ") + th.Accent.Render(l.Fix) + "\n")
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

func (b *Board) alignRight(left, right string) string {
	w := min(b.width, 100)
	gap := w - ansi.StringWidth(left) - ansi.StringWidth(right) - 1
	if gap < 2 {
		gap = 2
	}
	return left + strings.Repeat(" ", gap) + right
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
	var sb strings.Builder
	last := b.lastGroup
	for _, t := range b.tasks[b.committed:] {
		if b.Layout == Sections && t.group != "" && t.group != last {
			sb.WriteString(b.groupHeader(t.group))
			last = t.group
		}
		switch t.state {
		case done:
			sb.WriteString(b.renderDone(t))
		case running:
			label := t.label
			text := ""
			if b.Layout == Rows {
				label = padRight(th.Bold.Render(t.label), b.labelW)
				text = "  " + th.Muted.Render(t.progress)
			} else if t.progress != "" {
				text = " " + th.Muted.Render(t.progress)
			}
			indent := " "
			if b.Layout == Sections {
				indent = "   "
			}
			row := indent + m.spin.View() + " " + label + text
			if el := time.Since(t.start); el > 2*time.Second {
				row = b.alignRight(row, th.Faint.Render(Duration(el)))
			}
			sb.WriteString(row + "\n")
		default:
			indent := " "
			if b.Layout == Sections {
				indent = "   "
			}
			label := t.label
			if b.Layout == Rows {
				label = padRight(t.label, b.labelW)
			}
			sb.WriteString(indent + th.Faint.Render("· "+label) + "\n")
		}
	}
	sb.WriteString("\n ")
	if m.cancelling {
		sb.WriteString(th.Yellow.Render("cancelling…") + " " + th.Muted.Render("letting the running steps stop cleanly"))
	} else {
		sb.WriteString(th.KeyHint("ctrl+c", "cancel") + th.Faint.Render("  ·  ") + th.Muted.Render(Duration(time.Since(b.start))))
	}
	sb.WriteString("\n")
	return sb.String()
}
