// Pure logic for work mode: reading state.json and work.json, and the live
// values computed from their timestamps. Nothing here touches Qt, so it runs
// under node too (dev/model.test.js). The QML owns wording and drawing.
//
// state.json is written by `epitech work`, but it is still a file on disk:
// every value is checked and bounded here before anything draws it.

var KINDS = ["off", "focus", "break", "long_break", "paused", "idle"]
var RUNNING_KINDS = ["focus", "break", "long_break"]
var MAX_STATE_BYTES = 262144
var MAX_NAME = 120
var MAX_PATH = 4096
var MAX_DAY_SECONDS = 86400
var MAX_PHASE_SECONDS = 6 * 3600
var MAX_DOTS = 16

var DEFAULT_CONFIG = {
  goals: { sun: 0, mon: 4, tue: 4, wed: 4, thu: 4, fri: 4, sat: 0 },
  focus: 50,
  shortBreak: 10,
  longBreak: 20,
  longEvery: 3,
  idlePause: 300
}
var WEEKDAY_KEYS = ["sun", "mon", "tue", "wed", "thu", "fri", "sat"]

// ---- Text. Names come from folder names and could hold anything: control
//      characters, bidi overrides, markup. The QML draws everything as plain
//      text; this keeps the string itself sane (one line, bounded).
function cleanText(value, max) {
  if (typeof value !== "string") return ""
  var limit = max > 0 ? max : MAX_NAME
  var s = value
    .replace(/[\u0000-\u001f\u007f-\u009f]/g, " ")
    .replace(/[​-‏‪-‮⁦-⁩﻿]/g, "")
    .replace(/\s+/g, " ")
    .replace(/^\s+|\s+$/g, "")
  if (s.length > limit) s = s.slice(0, limit - 1).replace(/\s+$/, "") + "…"
  return s
}

// An absolute path we may hand to xdg-open as one argument (never a shell).
function cleanPath(value) {
  if (typeof value !== "string") return ""
  if (value.length === 0 || value.length > MAX_PATH) return ""
  if (value.charAt(0) !== "/") return ""
  if (/[\u0000-\u001f\u007f]/.test(value)) return ""
  return value
}

function basename(path) {
  var s = String(path || "").replace(/\/+$/, "")
  var i = s.lastIndexOf("/")
  return i >= 0 ? s.slice(i + 1) : s
}

function withoutExtension(name) {
  var s = String(name || "")
  var i = s.lastIndexOf(".")
  return i > 0 ? s.slice(0, i) : s
}

// ---- Numbers and times.
var RFC3339 = /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d{1,9})?(Z|[+-]\d{2}:\d{2})$/

function parseTime(value) {
  if (typeof value !== "string" || !RFC3339.test(value)) return NaN
  var ms = Date.parse(value)
  if (!isFinite(ms)) return NaN
  // 2000..2100: anything else is a corrupt file, not a session.
  if (ms < 946684800000 || ms > 4102444800000) return NaN
  return ms
}

function seconds(value, max) {
  var n = Number(value)
  if (typeof value === "boolean" || value === null || value === undefined || !isFinite(n) || n < 0) return 0
  return Math.min(Math.floor(n), max)
}

function count(value, max) {
  return seconds(value, max)
}

var DATE_KEY = /^\d{4}-\d{2}-\d{2}$/

function dateKey(date) {
  var d = date instanceof Date ? date : new Date(date)
  function pad(n) { return (n < 10 ? "0" : "") + n }
  return d.getFullYear() + "-" + pad(d.getMonth() + 1) + "-" + pad(d.getDate())
}

// Local noon of a YYYY-MM-DD key, so the weekday never slides across a
// daylight-saving midnight.
function dateFromKey(key) {
  if (!DATE_KEY.test(String(key))) return null
  var p = String(key).split("-")
  return new Date(Number(p[0]), Number(p[1]) - 1, Number(p[2]), 12)
}

// ---- state.json.
function emptyState() {
  return {
    ok: false,
    updatedAt: NaN,
    session: null,
    phase: { kind: "off", startedAt: NaN, endsAt: NaN, number: 0, next: "", remaining: 0 },
    today: { date: "", worked: 0, asOf: NaN, goal: 0, pomodoros: 0, streak: 0 },
    week: []
  }
}

function parseState(text) {
  var out = emptyState()
  if (typeof text !== "string" || text.length === 0 || text.length > MAX_STATE_BYTES) return out
  var raw
  try { raw = JSON.parse(text) } catch (e) { return out }
  if (!raw || typeof raw !== "object" || Array.isArray(raw)) return out
  out.ok = true
  out.updatedAt = parseTime(raw.updated_at)

  var s = raw.session
  if (s && typeof s === "object" && !Array.isArray(s) && s.active !== false) {
    var p = s.project && typeof s.project === "object" ? s.project : {}
    var subject = cleanPath(p.subject)
    out.session = {
      startedAt: parseTime(s.started_at),
      layout: cleanText(s.layout, 24),
      project: {
        name: cleanText(p.name, MAX_NAME),
        path: cleanPath(p.path),
        subject: subject,
        subjectName: cleanText(withoutExtension(basename(subject)), MAX_NAME),
        bootstrap: p.bootstrap === true
      }
    }
  }

  var ph = raw.phase && typeof raw.phase === "object" ? raw.phase : {}
  var kind = KINDS.indexOf(ph.kind) >= 0 ? ph.kind : "off"
  if (!out.session) kind = "off"
  out.phase = {
    kind: kind,
    startedAt: parseTime(ph.started_at),
    endsAt: parseTime(ph.ends_at),
    number: count(ph.number, 999),
    next: KINDS.indexOf(ph.next) >= 0 ? ph.next : "",
    remaining: seconds(ph.remaining, MAX_PHASE_SECONDS)
  }
  // A running phase needs a sane end; without one it can't count down.
  if (RUNNING_KINDS.indexOf(kind) >= 0) {
    var e = out.phase.endsAt, b = out.phase.startedAt
    if (!isFinite(e) || (isFinite(b) && (e < b || e - b > MAX_PHASE_SECONDS * 1000))) out.phase.endsAt = NaN
  } else {
    out.phase.endsAt = NaN
  }

  var t = raw.today && typeof raw.today === "object" ? raw.today : {}
  out.today = {
    date: DATE_KEY.test(String(t.date)) ? String(t.date) : "",
    worked: seconds(t.worked, MAX_DAY_SECONDS),
    asOf: parseTime(t.as_of),
    goal: seconds(t.goal, MAX_DAY_SECONDS),
    pomodoros: count(t.pomodoros, 99),
    streak: count(t.streak, 9999)
  }

  var w = Array.isArray(raw.week) ? raw.week.slice(-7) : []
  for (var i = 0; i < w.length; i++) {
    var d = w[i]
    if (!d || typeof d !== "object" || !DATE_KEY.test(String(d.date))) continue
    out.week.push({ date: String(d.date), worked: seconds(d.worked, MAX_DAY_SECONDS), goal: seconds(d.goal, MAX_DAY_SECONDS) })
  }
  return out
}

// ---- work.json (all optional; same defaults as the CLI).
function parseConfig(text) {
  var c = {
    goals: {},
    focus: DEFAULT_CONFIG.focus,
    shortBreak: DEFAULT_CONFIG.shortBreak,
    longBreak: DEFAULT_CONFIG.longBreak,
    longEvery: DEFAULT_CONFIG.longEvery,
    idlePause: DEFAULT_CONFIG.idlePause
  }
  for (var k in DEFAULT_CONFIG.goals) c.goals[k] = DEFAULT_CONFIG.goals[k]
  var raw = null
  if (typeof text === "string" && text.length > 0 && text.length < 65536) {
    try { raw = JSON.parse(text) } catch (e) { raw = null }
  }
  if (!raw || typeof raw !== "object") return c
  if (raw.goals && typeof raw.goals === "object") {
    for (var g in c.goals) {
      var h = Number(raw.goals[g])
      if (raw.goals[g] !== undefined && raw.goals[g] !== null && isFinite(h) && h >= 0 && h <= 24) c.goals[g] = h
    }
  }
  var pm = raw.pomodoro && typeof raw.pomodoro === "object" ? raw.pomodoro : {}
  function minutes(v, fallback, max) {
    var n = Number(v)
    return v !== undefined && v !== null && isFinite(n) && n >= 1 && n <= max ? n : fallback
  }
  c.focus = minutes(pm.focus, c.focus, 240)
  c.shortBreak = minutes(pm["break"], c.shortBreak, 120)
  c.longBreak = minutes(pm.long_break, c.longBreak, 240)
  c.longEvery = Math.floor(minutes(pm.long_every, c.longEvery, 12))
  var idle = Number(raw.idle_pause)
  if (raw.idle_pause !== undefined && raw.idle_pause !== null && isFinite(idle) && idle >= 0 && idle <= 86400) c.idlePause = Math.floor(idle)
  return c
}

function goalForDate(config, date) {
  var key = WEEKDAY_KEYS[(date instanceof Date ? date : new Date(date)).getDay()]
  return Math.round((config && config.goals ? Number(config.goals[key]) || 0 : 0) * 3600)
}

// ---- Live values.
function isRunning(kind) {
  return RUNNING_KINDS.indexOf(kind) >= 0
}

// Today as of `nowMs`. A state written yesterday (the shell slept over
// midnight, or nothing has run yet today) says nothing about today: it starts
// at zero against today's goal from work.json.
function today(state, config, nowMs) {
  var key = dateKey(new Date(nowMs))
  var t = state.today
  if (t.date !== key) {
    return { date: key, worked: 0, goal: goalForDate(config, new Date(nowMs)), pomodoros: 0, streak: t.streak, stale: true }
  }
  var worked = t.worked
  if (state.phase.kind === "focus" && isFinite(t.asOf) && nowMs > t.asOf)
    worked += Math.floor((nowMs - t.asOf) / 1000)
  return { date: key, worked: Math.min(worked, MAX_DAY_SECONDS), goal: t.goal, pomodoros: t.pomodoros, streak: t.streak, stale: false }
}

// Seconds left in the current phase, or in the interrupted focus while
// paused or idle. -1 when there is nothing to count.
function remaining(state, nowMs) {
  var ph = state.phase
  if (isRunning(ph.kind)) {
    if (!isFinite(ph.endsAt)) return -1
    return Math.max(0, Math.ceil((ph.endsAt - nowMs) / 1000))
  }
  if (ph.kind === "paused" || ph.kind === "idle") return ph.remaining
  return -1
}

// Length of the current phase in seconds: from its own timestamps when it
// runs, from work.json when it is a stopped focus.
//
// A focus is measured against work.json's focus length: a paused and resumed
// pomodoro gets new timestamps, and its ring must carry on, not start over.
function phaseLength(state, config) {
  var ph = state.phase
  var focusSeconds = Math.round(config.focus * 60)
  if (ph.kind === "focus") {
    var left = isFinite(ph.endsAt) && isFinite(ph.startedAt) ? Math.round((ph.endsAt - ph.startedAt) / 1000) : 0
    return Math.max(focusSeconds, left)
  }
  if (isRunning(ph.kind) && isFinite(ph.endsAt) && isFinite(ph.startedAt) && ph.endsAt > ph.startedAt)
    return Math.round((ph.endsAt - ph.startedAt) / 1000)
  if (ph.kind === "break") return Math.round(config.shortBreak * 60)
  if (ph.kind === "long_break") return Math.round(config.longBreak * 60)
  return Math.max(ph.remaining, Math.round(config.focus * 60))
}

// How much of the phase is behind, 0..1.
function progress(state, config, nowMs) {
  var left = remaining(state, nowMs)
  if (left < 0) return 0
  var total = phaseLength(state, config)
  if (total <= 0) return 0
  return Math.max(0, Math.min(1, 1 - left / total))
}

// The phase ended and the CLI has not moved on yet.
function tickDue(state, nowMs) {
  return isRunning(state.phase.kind) && isFinite(state.phase.endsAt) && nowMs >= state.phase.endsAt
}

// Split seconds for display: {h, m, s} and the clock string ("32:10",
// "1:02:05"). The QML localizes the digits.
function clockText(totalSeconds) {
  var t = Math.max(0, Math.floor(totalSeconds))
  var h = Math.floor(t / 3600)
  var m = Math.floor((t % 3600) / 60)
  var s = t % 60
  function pad(n) { return (n < 10 ? "0" : "") + n }
  return h > 0 ? h + ":" + pad(m) + ":" + pad(s) : pad(m) + ":" + pad(s)
}

// Worked time as hours and minutes, floored, for "2h41" style labels.
function hoursMinutes(totalSeconds) {
  var t = Math.max(0, Math.floor(totalSeconds))
  return { h: Math.floor(t / 3600), m: Math.floor((t % 3600) / 60) }
}

// ---- Pomodoro dots for the day: done, the one under way, and what is left
//      to reach the goal. Grouped by long_every, since a long break closes
//      each group.
function pomodoroDots(state, config, day) {
  var focusSeconds = Math.max(60, config.focus * 60)
  var planned = day.goal > 0 ? Math.ceil(day.goal / focusSeconds) : 0
  var done = Math.min(day.pomodoros, MAX_DOTS)
  var kind = state.phase.kind
  var current = (kind === "focus" || kind === "paused" || kind === "idle") ? 1 : 0
  var total = Math.min(MAX_DOTS, Math.max(planned, done + current))
  var every = Math.max(1, config.longEvery)
  var dots = []
  for (var i = 0; i < total; i++) {
    var status = i < done ? "done" : (i === done && current ? "current" : "todo")
    dots.push({ status: status, groupEnd: (i + 1) % every === 0 && i + 1 < total })
  }
  return dots
}

// ---- The week as seven bars, oldest first, today last. Missing days are
//      filled in so the row never shifts; today's bar is the live value.
function weekBars(state, day, nowMs) {
  var byDate = {}
  for (var i = 0; i < state.week.length; i++) byDate[state.week[i].date] = state.week[i]
  var end = dateFromKey(day.date) || new Date(nowMs)
  var bars = []
  var scale = 0
  for (var k = 6; k >= 0; k--) {
    var d = new Date(end.getFullYear(), end.getMonth(), end.getDate() - k, 12)
    var key = dateKey(d)
    var entry = byDate[key] || { worked: 0, goal: 0 }
    var isToday = k === 0
    var worked = isToday ? day.worked : entry.worked
    var goal = isToday ? day.goal : entry.goal
    scale = Math.max(scale, worked, goal)
    bars.push({ date: key, weekday: d.getDay(), worked: worked, goal: goal, isToday: isToday, met: goal > 0 && worked >= goal })
  }
  scale = Math.max(scale, 3600)
  for (var j = 0; j < bars.length; j++) {
    bars[j].fraction = bars[j].worked / scale
    bars[j].goalFraction = bars[j].goal / scale
  }
  return bars
}

// ---- Break suggestions. The key picks the wording in the i18n catalog;
//      the phase start picks which one, so it stays put for one break and
//      changes from one break to the next.
var SHORT_SUGGESTIONS = [
  { key: "stand", icon: "\u{F04CD}" },
  { key: "water", icon: "\u{F01AB}" },
  { key: "far", icon: "\u{F06D0}" },
  { key: "wrists", icon: "\u{F182D}" },
  { key: "shoulders", icon: "\u{F064C}" },
  { key: "breathe", icon: "\u{F117B}" },
  { key: "eyes", icon: "\u{F0209}" },
  { key: "window", icon: "\u{F11DC}" }
]
var LONG_SUGGESTIONS = [
  { key: "walk", icon: "\u{F0583}" },
  { key: "snack", icon: "\u{F0C84}" },
  { key: "outside", icon: "\u{F0E69}" },
  { key: "water", icon: "\u{F01AB}" },
  { key: "stretch", icon: "\u{F117C}" },
  { key: "tidy", icon: "\u{F1239}" }
]

function suggestionIndex(seed, length) {
  var s = String(seed || "")
  var h = 2166136261
  for (var i = 0; i < s.length; i++) {
    h ^= s.charCodeAt(i)
    h = Math.imul(h, 16777619) >>> 0
  }
  // Final mix, so seeds that differ in one digit land far apart.
  h ^= h >>> 16
  h = Math.imul(h, 0x45d9f3b) >>> 0
  h ^= h >>> 16
  return length > 0 ? (h >>> 0) % length : 0
}

function suggestion(kind, seed, offset) {
  var list = kind === "long_break" ? LONG_SUGGESTIONS : SHORT_SUGGESTIONS
  var i = (suggestionIndex(seed, list.length) + (offset || 0)) % list.length
  return list[i]
}

// ---- Break overlay payload: {"screen":"break","ends_at":"…","kind":"break"}.
function parsePayload(text) {
  var out = { screen: "break", kind: "break", endsAt: NaN, demo: false }
  if (typeof text !== "string" || text.length === 0 || text.length > 4096) return out
  var raw
  try { raw = JSON.parse(text) } catch (e) { return out }
  if (!raw || typeof raw !== "object") return out
  if (raw.kind === "long_break") out.kind = "long_break"
  out.endsAt = parseTime(raw.ends_at)
  out.demo = raw.demo === true
  return out
}

if (typeof module !== "undefined") {
  module.exports = {
    KINDS: KINDS,
    cleanText: cleanText,
    cleanPath: cleanPath,
    parseTime: parseTime,
    parseState: parseState,
    parseConfig: parseConfig,
    goalForDate: goalForDate,
    isRunning: isRunning,
    today: today,
    remaining: remaining,
    phaseLength: phaseLength,
    progress: progress,
    tickDue: tickDue,
    clockText: clockText,
    hoursMinutes: hoursMinutes,
    pomodoroDots: pomodoroDots,
    weekBars: weekBars,
    suggestion: suggestion,
    parsePayload: parsePayload,
    dateKey: dateKey,
    SHORT_SUGGESTIONS: SHORT_SUGGESTIONS,
    LONG_SUGGESTIONS: LONG_SUGGESTIONS
  }
}
