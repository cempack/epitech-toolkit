# Work mode: contract between `epitech work` (Go) and the Omarchy plugin (QML)

`epitech work` is the only writer. The plugin reads state.json (watching it), runs
`epitech work <cmd>` for every action, and draws. Times are RFC 3339 with the
local offset; durations are seconds.

## Files

`${XDG_STATE_HOME:-~/.local/state}/epitech/work/`

- `state.json`: the current state, written atomically (temp file + rename).
- `log.jsonl`: one event per line, append-only (the stats come from it).
- `history.json`: per day `{ "2026-12-08": { "worked": 9876, "goal": 14400, "pomodoros": 3, "projects": { "organized": 7200 } } }`.

`${XDG_CONFIG_HOME:-~/.config}/epitech/work.json` (all optional, defaults shown):

```json
{
  "goals": { "mon": 4, "tue": 4, "wed": 4, "thu": 4, "fri": 4, "sat": 0, "sun": 0 },
  "pomodoro": { "focus": 50, "break": 10, "long_break": 20, "long_every": 3, "auto_resume": true },
  "idle_pause": 300,
  "prompt": "~/.config/epitech/gemini-prompt.md",
  "apps": { "spotify": true, "browser": true, "gemini": true }
}
```

Hours for goals, minutes for pomodoro, seconds for idle_pause.

## state.json

```json
{
  "version": 1,
  "updated_at": "2026-12-08T16:20:00+01:00",
  "session": {
    "active": true,
    "started_at": "2026-12-08T14:00:00+01:00",
    "project": { "name": "organized", "path": "/home/elliot/Epitech/tek1/cpe110_c_programming/organized",
                 "subject": "/home/elliot/Epitech/tek1/cpe110_c_programming/subjects/organized-bootstrap.pdf",
                 "bootstrap": true },
    "layout": "dual"
  },
  "phase": {
    "kind": "focus",
    "started_at": "2026-12-08T16:00:00+01:00",
    "ends_at": "2026-12-08T16:50:00+01:00",
    "number": 3,
    "next": "break"
  },
  "today": {
    "date": "2026-12-08",
    "worked": 9876,
    "as_of": "2026-12-08T16:20:00+01:00",
    "goal": 14400,
    "pomodoros": 2,
    "streak": 5
  },
  "week": [
    { "date": "2026-12-07", "worked": 0, "goal": 0 },
    { "date": "2026-12-08", "worked": 9876, "goal": 14400 }
  ]
}
```

- `session` is null when no session runs (then `phase.kind` is `off`).
- `phase.kind`: `off` | `focus` | `break` | `long_break` | `paused` | `idle`.
  `paused` (user) and `idle` (no input for `idle_pause`) stop the clock; `ends_at` is null for them,
  and `phase.remaining` (seconds left in the interrupted focus) is set instead.
- Live worked time: `today.worked + (now - today.as_of)` while `phase.kind == "focus"`, else `today.worked`.
- Live countdown: `ends_at - now`.
- `week`: the last 7 days, oldest first, today last.

## Commands the plugin calls

| Command | When |
|---|---|
| `epitech work start` | Start (detects screens, last project, opens the layout) |
| `epitech work stop` | End the session |
| `epitech work toggle` | Pause / resume |
| `epitech work tick` | At `phase.ends_at`: moves to the next phase, notifies |
| `epitech work skip` | End the current break or focus early |
| `epitech work idle` / `epitech work active` | From an IdleMonitor (idle_pause seconds) |
| `epitech work layout` | Re-arrange the windows for the screens plugged in now |
| `epitech work stats` | The full-screen terminal dashboard (opened in a floating terminal) |

Every command exits 0 and rewrites state.json; errors go to stderr and a notification.

## Without the plugin

Off Omarchy, or with the plugin uninstalled, the commands start `epitech work
driver` with a session (one at a time: it holds `.driver` in the state folder).
It reads state.json once a second, runs `tick` at `phase.ends_at` and `idle` /
`active` from the desktop's idle time, and exits when the session ends or the
plugin is installed. The break screen is then `epitech work break` in a
full-screen terminal, which closes itself when the break ends.

## Break screen

At a focus→break transition `epitech work tick` runs
`omarchy-shell shell summon epitech.work '{"screen":"break","ends_at":"…","kind":"break"}'`.
The overlay shows the countdown and a "Skip" (→ `epitech work skip`); it closes itself at
`ends_at` or on Escape, never traps the user.
