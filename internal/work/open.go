package work

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// TerminalClass is the work terminal's class and D-Bus name: a Ghostty
// instance of its own, so new tabs go to it and not to the user's terminals.
const TerminalClass = "org.epitech.work"

const geminiURL = "https://gemini.google.com/"

var (
	viewerClass  = regexp.MustCompile(`(?i)papers|evince|okular|zathura|atril|xreader|sioyek|mupdf`)
	browserClass = regexp.MustCompile(`(?i)^(brave-(browser|origin)(-beta|-nightly)?|chromium|google-chrome(-beta|-unstable)?|firefox|zen|librewolf|vivaldi-stable|microsoft-edge|helium)$`)
)

// Opener carries out a Plan.
type Opener struct {
	H Hypr
	// Start runs a command detached (tabs, the clipboard). Tests replace it.
	Start func(ctx context.Context, name string, args ...string) error
	Copy  func(text string) error // to the clipboard
	// Have reports whether a command is installed (nil: look in PATH).
	// Tests replace it, so they don't depend on the machine.
	Have func(bin string) bool
	// Spawn starts a program and doesn't wait (OpenPlain); Running says
	// whether one runs. Tests replace them.
	Spawn    func(argv []string) error
	Running  func(name string) bool
	StateDir string
	Project  *Project
	Prompt   string // the Gemini prompt file
	Timeout  time.Duration
	Poll     time.Duration
	// Notes for the user: what was copied, what didn't open.
	Notes []string
}

// NewOpener talks to the running Hyprland.
func NewOpener(stateDir string, p *Project, prompt string) *Opener {
	return &Opener{H: Hyprctl{}, Start: startDetached, Copy: clipboard, Spawn: spawn, Running: running,
		StateDir: stateDir, Project: p, Prompt: prompt, Timeout: 25 * time.Second, Poll: 120 * time.Millisecond}
}

// clipboard copies with what the session has: wl-copy, else xclip or xsel.
func clipboard(text string) error {
	var argv []string
	switch {
	case os.Getenv("WAYLAND_DISPLAY") != "" && inPath("wl-copy"):
		argv = []string{"wl-copy"}
	case inPath("xclip"):
		argv = []string{"xclip", "-selection", "clipboard"}
	case inPath("xsel"):
		argv = []string{"xsel", "--clipboard", "--input"}
	default:
		return errors.New("no clipboard tool (wl-copy, xclip, xsel)")
	}
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Stdin = strings.NewReader(text)
	return cmd.Run()
}

func running(name string) bool {
	return exec.Command("pgrep", "-x", name).Run() == nil
}

func (o *Opener) have(bin string) bool {
	if o.Have != nil {
		return o.Have(bin)
	}
	return inPath(bin)
}

func startDetached(ctx context.Context, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = withoutSurface(os.Environ())
	return cmd.Run()
}

// withoutSurface drops GHOSTTY_SURFACE_ID: run from inside a Ghostty,
// `ghostty +new-tab` would otherwise aim at that terminal's tab.
func withoutSurface(env []string) []string {
	out := env[:0:0]
	for _, e := range env {
		if !strings.HasPrefix(e, "GHOSTTY_SURFACE_ID=") {
			out = append(out, e)
		}
	}
	return out
}

func (o *Opener) dir() string {
	if o.Project != nil && o.Project.Path != "" {
		return o.Project.Path
	}
	home, _ := os.UserHomeDir()
	return home
}

var geminiTitle = regexp.MustCompile(`(?i)\bgemini\b|gemini\.google\.com`)

// isGemini: the web app, or Gemini open in a browser window (also while it
// is still loading and titled by its address).
func isGemini(class, title string) bool {
	return strings.Contains(class, "gemini.google.com") ||
		browserClass.MatchString(class) && geminiTitle.MatchString(title)
}

// matches says whether c is the window for app.
func (o *Opener) matches(app string, c Client) bool {
	class := c.Class
	if class == "" {
		class = c.InitialClass
	}
	switch app {
	case AppTerminal:
		return class == TerminalClass
	case AppGemini:
		return isGemini(class, c.Title)
	case AppSpotify:
		return strings.EqualFold(class, "spotify") || class == "" && c.Title == "Spotify"
	case AppBrowser:
		return browserClass.MatchString(class) && !isGemini(class, c.Title)
	case AppSubject:
		if !viewerClass.MatchString(class) || o.Project == nil || o.Project.Subject == "" {
			return false
		}
		// Viewers title the window "<PDF title> – <file name>": the full
		// file name, so organized.pdf doesn't take organized-bootstrap.pdf.
		head, file, ok := strings.Cut(c.Title, " – ")
		if !ok {
			file = c.Title
		}
		if strings.TrimSpace(file) == filepath.Base(o.Project.Subject) {
			return true
		}
		if t := pdfTitle(o.Project.Subject); t != "" && ok {
			return strings.TrimSpace(head) == t
		}
	}
	return false
}

func (o *Opener) launchCommand(app string) (string, error) {
	have := o.have
	switch app {
	case AppTerminal:
		first, err := o.tabScript(1)
		if err != nil {
			return "", err
		}
		if !have("ghostty") {
			// Another terminal: no tabs, but one whose class finds it.
			argv, err := terminalArgv(have, Window{Class: TerminalClass, Title: o.title(), Args: []string{first}}, true)
			if err != nil {
				return "", err
			}
			return shellJoin(argv...), nil
		}
		return shellJoin("ghostty", "--class="+TerminalClass, "--gtk-single-instance=true",
			"--working-directory="+o.dir(), "--initial-command="+first), nil
	case AppGemini:
		if have("omarchy-launch-webapp") {
			return shellJoin("omarchy-launch-webapp", geminiURL), nil
		}
		return shellJoin("xdg-open", geminiURL), nil
	case AppSubject:
		return shellJoin("xdg-open", o.Project.Subject), nil
	case AppSpotify:
		if !have("spotify") {
			return "", errors.New("spotify isn't installed")
		}
		return "spotify", nil
	case AppBrowser:
		if have("omarchy-launch-browser") {
			return "omarchy-launch-browser", nil
		}
		if argv := defaultBrowser(); argv != nil {
			return shellJoin(argv...), nil
		}
		return "", errors.New("no default browser (xdg-settings get default-web-browser)")
	}
	return "", fmt.Errorf("unknown app %s", app)
}

// The terminal's tabs: nvim, epi, then the Omarchy agent when installed. Each runs
// from a script in the state folder (no quoting through three layers) and
// drops to a shell when it exits, so closing nvim doesn't close the tab.
var tabCommands = []struct{ Bin, Cmd string }{
	{"nvim", "nvim ."},
	{"epi", "epi"},
	{"omarchy-agent", "omarchy-agent --inline"},
}

func (o *Opener) tabScript(n int) (string, error) {
	t := tabCommands[n-1]
	dir := filepath.Join(o.StateDir, "tabs")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(dir, fmt.Sprintf("%d-%s.sh", n, t.Bin))
	mark := ""
	if n == 1 {
		// The first tab says which Ghostty surface it is, so the work
		// terminal can come back to it once the other tabs are open.
		mark = `[ -n "$GHOSTTY_SURFACE_ID" ] && printf '%s' "$GHOSTTY_SURFACE_ID" > ` + shellQuote(o.firstSurface()) + "\n"
	}
	body := fmt.Sprintf(`#!/bin/bash
# Written by epitech work: tab %d of the work terminal.
cd %s 2>/dev/null || cd
%sif command -v %s >/dev/null; then
  bash -ic %s
fi
exec bash -i
`, n, shellQuote(o.dir()), mark, t.Bin, shellQuote(t.Cmd))
	return path, os.WriteFile(path, []byte(body), 0o755)
}

// Apply arranges the windows: reuses those already open, launches the rest
// all at once, waits for them together, then moves each where it belongs.
func (o *Opener) Apply(ctx context.Context, plan Plan) error {
	before, err := o.H.Clients()
	if err != nil {
		return err
	}
	known := map[string]bool{}
	for _, c := range before {
		known[c.Address] = true
	}
	found := map[string]Client{}
	var missing []Placement
	for _, pl := range plan.Places {
		if c, ok := o.find(pl.App, before, found); ok {
			found[pl.App] = c
		} else {
			missing = append(missing, pl)
		}
	}

	var errs []error
	launchedTerminal := false
	for _, pl := range missing {
		cmd, err := o.launchCommand(pl.App)
		if err != nil {
			o.Notes = append(o.Notes, fmt.Sprintf("%s: %v", pl.App, err))
			continue
		}
		rules := fmt.Sprintf(`{ workspace = "%d silent" }`, pl.Workspace)
		if pl.App == AppTerminal {
			// Ghostty starts a tab's program only once the tab is drawn,
			// and a window nobody sees isn't drawn: bring its workspace
			// up first so the tabs added next start at once.
			if err := o.H.Dispatch(fmt.Sprintf(`hl.dsp.focus({ workspace = "%d" })`, pl.Workspace)); err != nil {
				errs = append(errs, err)
			}
			rules = fmt.Sprintf(`{ workspace = "%d" }`, pl.Workspace)
			launchedTerminal = o.have("ghostty") // the other tabs: Ghostty only
			os.Remove(o.firstSurface())          // the new first tab writes its own
		}
		if err := o.H.Dispatch(fmt.Sprintf("hl.dsp.exec_cmd(%s, %s)", luaString(cmd), rules)); err != nil {
			errs = append(errs, err)
		}
	}

	var tabs sync.WaitGroup
	var tabErr error
	if launchedTerminal {
		tabs.Add(1)
		go func() {
			defer tabs.Done()
			if tabErr = o.addTabs(ctx); tabErr == nil {
				o.focusFirstTab(ctx)
			}
		}()
	}

	if len(missing) > 0 {
		o.await(ctx, missing, known, found)
	}
	for _, pl := range missing {
		if _, ok := found[pl.App]; !ok {
			o.Notes = append(o.Notes, pl.App+" didn't open in time")
		}
	}

	for _, pl := range plan.Places {
		c, ok := found[pl.App]
		if !ok {
			continue
		}
		addr := luaString("address:" + c.Address)
		if c.Workspace.ID != pl.Workspace {
			if err := o.H.Dispatch(fmt.Sprintf(`hl.dsp.window.move({ workspace = "%d", follow = false, window = %s })`, pl.Workspace, addr)); err != nil {
				errs = append(errs, err)
			}
		}
		// Arranged windows tile: Omarchy floats some (Papers) by default,
		// and the subject must sit beside Gemini, not over it.
		if c.Floating {
			if err := o.H.Dispatch(fmt.Sprintf(`hl.dsp.window.float({ action = "off", window = %s })`, addr)); err != nil {
				errs = append(errs, err)
			}
		}
		if pl.Fullscreen && c.Fullscreen == 0 {
			if err := o.H.Dispatch(fmt.Sprintf(`hl.dsp.window.fullscreen({ mode = "fullscreen", action = "set", window = %s })`, addr)); err != nil {
				errs = append(errs, err)
			}
		}
	}
	tabs.Wait()
	if tabErr != nil {
		o.Notes = append(o.Notes, "terminal tabs: "+tabErr.Error())
	}

	if _, ok := found[AppGemini]; ok {
		o.copyPrompt()
	}
	for _, ws := range plan.Show {
		if err := o.H.Dispatch(fmt.Sprintf(`hl.dsp.focus({ workspace = "%d" })`, ws)); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// find picks an open window for app that no other app claimed.
func (o *Opener) find(app string, clients []Client, claimed map[string]Client) (Client, bool) {
	used := map[string]bool{}
	for _, c := range claimed {
		used[c.Address] = true
	}
	// Windows in sight first; a minimized one (special:minimized) only
	// when there's no other.
	for _, hidden := range []bool{false, true} {
		for _, c := range clients {
			if strings.HasPrefix(c.Workspace.Name, "special:") == hidden && !used[c.Address] && o.matches(app, c) {
				return c, true
			}
		}
	}
	return Client{}, false
}

// await polls the windows until every launched app has one, or time's up.
// A launched app takes the first new window that matches it; the subject
// also takes any new viewer window, since a viewer may title it after the
// PDF's own title.
func (o *Opener) await(ctx context.Context, missing []Placement, known map[string]bool, found map[string]Client) {
	ctx, cancel := context.WithTimeout(ctx, o.Timeout)
	defer cancel()
	tick := time.NewTicker(o.Poll)
	defer tick.Stop()
	for {
		clients, err := o.H.Clients()
		if err == nil {
			var fresh []Client
			for _, c := range clients {
				if !known[c.Address] {
					fresh = append(fresh, c)
				}
			}
			waiting := 0
			for _, pl := range missing {
				if _, ok := found[pl.App]; ok {
					continue
				}
				if c, ok := o.find(pl.App, fresh, found); ok {
					found[pl.App] = c
					continue
				}
				if pl.App == AppSubject {
					if c, ok := o.findViewer(fresh, found); ok {
						found[pl.App] = c
						continue
					}
				}
				waiting++
			}
			if waiting == 0 {
				return
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func (o *Opener) findViewer(clients []Client, claimed map[string]Client) (Client, bool) {
	used := map[string]bool{}
	for _, c := range claimed {
		used[c.Address] = true
	}
	for _, c := range clients {
		if !used[c.Address] && viewerClass.MatchString(c.Class) {
			return c, true
		}
	}
	return Client{}, false
}

// firstSurface is where the first tab writes its Ghostty surface id.
func (o *Opener) firstSurface() string { return filepath.Join(o.StateDir, "tabs", "first.surface") }

// focusFirstTab brings nvim's tab back to the front: each new tab takes the
// focus, so the last one (the agent) would be showing. Ghostty has no
// "go to tab" over D-Bus, but present-surface shows a given surface.
func (o *Opener) focusFirstTab(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, o.Timeout)
	defer cancel()
	for {
		data, err := os.ReadFile(o.firstSurface())
		if id := strings.TrimSpace(string(data)); err == nil && id != "" {
			if _, err := strconv.ParseUint(id, 10, 64); err != nil {
				return
			}
			present := func() {
				o.Start(ctx, "gdbus", "call", "--session", "--dest", TerminalClass,
					"--object-path", "/"+strings.ReplaceAll(TerminalClass, ".", "/"),
					"--method", "org.gtk.Actions.Activate", "present-surface", "[<uint64 "+id+">]", "{}")
			}
			present()
			// Once more, in case Ghostty was still switching to the last tab.
			select {
			case <-ctx.Done():
			case <-time.After(400 * time.Millisecond):
				present()
			}
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(o.Poll):
		}
	}
}

// addTabs opens tabs 2 and 3 once the new Ghostty answers on D-Bus.
func (o *Opener) addTabs(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, o.Timeout)
	defer cancel()
	for n := 2; n <= len(tabCommands); n++ {
		script, err := o.tabScript(n)
		if err != nil {
			return err
		}
		for {
			err = o.Start(ctx, "ghostty", "+new-tab", "--class="+TerminalClass, "--working-directory="+o.dir(), "-e", script)
			if err == nil {
				break
			}
			select {
			case <-ctx.Done():
				return fmt.Errorf("Ghostty never answered: %w", err)
			case <-time.After(o.Poll):
			}
		}
	}
	return nil
}

func (o *Opener) copyPrompt() {
	data, err := os.ReadFile(o.Prompt)
	if err != nil || strings.TrimSpace(string(data)) == "" || o.Copy == nil {
		return
	}
	if err := o.Copy(string(data)); err == nil {
		o.Notes = append(o.Notes, "Gemini prompt copied: paste it as your first message")
	}
}

func (o *Opener) title() string {
	if o.Project != nil && o.Project.Name != "" {
		return o.Project.Name
	}
	return "Work"
}

// defaultBrowser launches the desktop's default browser, nil if unknown.
func defaultBrowser() []string {
	out, err := exec.Command("xdg-settings", "get", "default-web-browser").Output()
	id := strings.TrimSpace(string(out))
	if err != nil || !strings.HasSuffix(id, ".desktop") {
		return nil
	}
	if inPath("gtk-launch") {
		return []string{"gtk-launch", id}
	}
	dirs := []string{os.Getenv("XDG_DATA_HOME")}
	if dirs[0] == "" {
		home, _ := os.UserHomeDir()
		dirs[0] = filepath.Join(home, ".local", "share")
	}
	dirs = append(dirs, filepath.SplitList(cmpOr(os.Getenv("XDG_DATA_DIRS"), "/usr/local/share:/usr/share"))...)
	for _, d := range dirs {
		if f := filepath.Join(d, "applications", id); inPath("gio") && fileExists(f) {
			return []string{"gio", "launch", f}
		}
	}
	return nil
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// OpenPlain opens the project's tools where nothing can arrange them (no
// Hyprland): a terminal in the project (when terminal), the subject, and on
// a new session Gemini with the prompt on the clipboard and Spotify. Your
// desktop places them. A project switch opens only the new terminal and
// subject.
func (o *Opener) OpenPlain(apps map[string]bool, terminal, switching bool) {
	on := func(key string) bool { v, ok := apps[key]; return !ok || v }
	run := func(what string, argv []string, err error) {
		if err == nil {
			err = o.Spawn(argv)
		}
		if err != nil {
			o.Notes = append(o.Notes, what+": "+err.Error())
		}
	}
	if terminal {
		script, err := o.tabScript(1)
		var argv []string
		if err == nil {
			argv, err = terminalArgv(o.have, Window{Class: TerminalClass, Title: o.title(), Args: []string{script}}, false)
		}
		run("terminal", argv, err)
	}
	if o.Project != nil && o.Project.Subject != "" && on("pdf") {
		run("subject", []string{"xdg-open", o.Project.Subject}, nil)
	}
	if switching {
		return
	}
	if on(AppGemini) {
		run("gemini", []string{"xdg-open", geminiURL}, nil)
		o.copyPrompt()
	}
	if on(AppSpotify) && o.have("spotify") && !o.Running("spotify") {
		run("spotify", []string{"spotify"}, nil)
	}
}
