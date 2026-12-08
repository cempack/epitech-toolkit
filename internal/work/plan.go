package work

import "sort"

// Apps work mode arranges.
const (
	AppTerminal = "terminal"
	AppGemini   = "gemini"
	AppSubject  = "subject"
	AppSpotify  = "spotify"
	AppBrowser  = "browser"
)

// Placement puts an app on a workspace.
type Placement struct {
	App        string `json:"app"`
	Monitor    string `json:"monitor"`
	Workspace  int    `json:"workspace"`
	Fullscreen bool   `json:"fullscreen,omitempty"`
}

// Plan is the layout for the screens plugged in.
type Plan struct {
	// single, dual or triple.
	Layout string      `json:"layout"`
	Places []Placement `json:"places"`
	// Workspaces to bring up, in order; the last one gets the focus.
	Show []int `json:"show"`
}

// The layouts:
//
// single (one screen): 1 terminal · 2 subject · 3 Gemini · 4 browser · 5 Spotify.
// Everything one Super+number away, the terminal in front.
//
// dual (laptop + a screen above): the big screen is the terminal (nvim,
// epi, the agent). The laptop is the companion: 1 Gemini full screen with
// the prompt on the clipboard · 2 subject · 3 Spotify · 4 browser.
//
// triple (laptop + two screens): the screen above the laptop is the
// terminal; the other is the reference wall, subject and Gemini side by
// side so neither is a switch away; the laptop keeps 1 Spotify · 2 browser.
func PlanLayout(ms []Monitor, apps map[string]bool, hasSubject bool) Plan {
	on := func(app string) bool {
		key := app
		if app == AppSubject {
			if !hasSubject {
				return false
			}
			key = "pdf" // the config's name for it
		}
		v, ok := apps[key]
		return !ok || v
	}
	var p Plan
	add := func(app string, m Monitor, n int, full bool) {
		if app == AppTerminal || on(app) {
			p.Places = append(p.Places, Placement{App: app, Monitor: m.Name, Workspace: m.Workspace(n), Fullscreen: full})
		}
	}
	main, side, companion := roles(ms)
	switch {
	case main == nil:
		return p
	case companion == nil:
		p.Layout = "single"
		add(AppTerminal, *main, 1, false)
		add(AppSubject, *main, 2, false)
		add(AppGemini, *main, 3, false)
		add(AppBrowser, *main, 4, false)
		add(AppSpotify, *main, 5, false)
		p.Show = []int{main.Workspace(1)}
	case side == nil:
		p.Layout = "dual"
		add(AppTerminal, *main, 1, false)
		add(AppGemini, *companion, 1, true)
		add(AppSubject, *companion, 2, false)
		add(AppSpotify, *companion, 3, false)
		add(AppBrowser, *companion, 4, false)
		first := companion.Workspace(1)
		if !on(AppGemini) {
			first = companion.Workspace(2)
		}
		p.Show = []int{first, main.Workspace(1)}
	default:
		p.Layout = "triple"
		add(AppTerminal, *main, 1, false)
		add(AppSubject, *side, 1, false)
		add(AppGemini, *side, 1, false)
		add(AppSpotify, *companion, 1, false)
		add(AppBrowser, *companion, 2, false)
		p.Show = []int{side.Workspace(1), companion.Workspace(1), main.Workspace(1)}
	}
	return p
}

// roles picks the terminal's screen (main), the reference wall (side, with
// three screens) and the companion. The laptop is the companion when there
// is a screen besides it; the main screen is the external sitting most
// directly above the laptop, else the biggest.
func roles(all []Monitor) (main, side, companion *Monitor) {
	if len(all) == 0 {
		return nil, nil, nil
	}
	ms := append([]Monitor(nil), all...)
	sort.SliceStable(ms, func(i, j int) bool { return ms[i].X < ms[j].X || ms[i].X == ms[j].X && ms[i].Y < ms[j].Y })
	var laptop *Monitor
	var ext []Monitor
	for i := range ms {
		if ms[i].Internal() && laptop == nil {
			laptop = &ms[i]
		} else {
			ext = append(ext, ms[i])
		}
	}
	if len(ext) == 0 {
		return laptop, nil, nil
	}
	area := func(m Monitor) int { w, h := m.Logical(); return w * h }
	if laptop == nil {
		// Clamshell: the biggest screen leads, the next is the companion.
		sort.SliceStable(ext, func(i, j int) bool { return area(ext[i]) > area(ext[j]) })
		if len(ext) == 1 {
			return &ext[0], nil, nil
		}
		if len(ext) == 2 {
			return &ext[0], nil, &ext[1]
		}
		return &ext[0], &ext[1], &ext[2]
	}
	lw, _ := laptop.Logical()
	overlap := func(m Monitor) int {
		w, _ := m.Logical()
		lo, hi := max(m.X, laptop.X), min(m.X+w, laptop.X+lw)
		return max(hi-lo, 0)
	}
	sort.SliceStable(ext, func(i, j int) bool {
		if a, b := overlap(ext[i]), overlap(ext[j]); a != b {
			return a > b
		}
		return area(ext[i]) > area(ext[j])
	})
	if len(ext) == 1 {
		return &ext[0], nil, laptop
	}
	return &ext[0], &ext[1], laptop
}
