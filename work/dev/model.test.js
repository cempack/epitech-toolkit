// node dev/model.test.js — checks the plugin's pure logic against the samples.
"use strict"
process.env.TZ = process.env.TZ || "Europe/Paris"
const assert = require("assert")
const fs = require("fs")
const path = require("path")
const M = require("../epitech.work/Model.js")

const samples = path.join(__dirname, "samples")
const load = name => M.parseState(fs.readFileSync(path.join(samples, name + ".json"), "utf8"))
const NOW = Date.parse("2026-12-08T16:20:00+01:00")
const config = M.parseConfig("")
let failures = 0
function test(name, fn) {
  try { fn(); console.log("ok   " + name) } catch (e) { failures++; console.log("FAIL " + name + "\n     " + e.message) }
}

test("off: progress without a session", () => {
  const s = load("off")
  assert.strictEqual(s.phase.kind, "off")
  assert.strictEqual(s.session, null)
  const d = M.today(s, config, NOW)
  assert.strictEqual(d.worked, 9660)
  assert.strictEqual(d.goal, 14400)
  assert.strictEqual(M.remaining(s, NOW), -1)
})

test("focus: live worked time and countdown", () => {
  const s = load("focus")
  assert.strictEqual(M.remaining(s, NOW), 30 * 60)
  assert.strictEqual(M.today(s, config, NOW + 60000).worked, 9876 + 60)
  assert.ok(Math.abs(M.progress(s, config, NOW) - 0.4) < 1e-9)
  assert.strictEqual(M.clockText(M.remaining(s, NOW)), "30:00")
  assert.strictEqual(M.tickDue(s, NOW), false)
  assert.strictEqual(M.tickDue(s, Date.parse("2026-12-08T16:50:00+01:00")), true)
})

test("break: worked time does not grow", () => {
  const s = load("break")
  assert.strictEqual(M.today(s, config, NOW + 60000).worked, 9876)
  assert.strictEqual(M.remaining(s, NOW), 300)
})

test("paused and idle count the interrupted focus", () => {
  assert.strictEqual(M.remaining(load("paused"), NOW), 1930)
  assert.strictEqual(M.remaining(load("idle"), NOW), 1450)
  assert.strictEqual(M.today(load("idle"), config, NOW + 600000).worked, 9876)
})

test("rest day has no goal", () => {
  const d = M.today(load("rest_day"), config, NOW)
  assert.strictEqual(d.goal, 0)
})

test("a state from yesterday starts today at zero", () => {
  const d = M.today(load("stale"), config, NOW)
  assert.strictEqual(d.stale, true)
  assert.strictEqual(d.worked, 0)
  assert.strictEqual(d.goal, 4 * 3600) // a Tuesday
})

test("broken JSON reads as off", () => {
  const s = load("broken")
  assert.strictEqual(s.ok, false)
  assert.strictEqual(s.phase.kind, "off")
})

test("markup-shaped names stay one plain line", () => {
  const s = load("markup")
  const name = s.session.project.name
  assert.ok(!/[\u0000-\u001f‮]/.test(name), "control and bidi characters removed")
  assert.ok(name.indexOf("<img") === 0, "markup kept as literal text, drawn as PlainText")
  assert.strictEqual(M.cleanText("a\nb\tc"), "a b c")
  assert.strictEqual(M.cleanText({ toString() { return "<b>" } }), "")
  assert.strictEqual(M.cleanText("x".repeat(500)).length, 120)
})

test("paths must be absolute and single-line", () => {
  assert.strictEqual(M.cleanPath("relative/a.pdf"), "")
  assert.strictEqual(M.cleanPath("-oProxyCommand=x"), "")
  assert.strictEqual(M.cleanPath("/a/b\n.pdf"), "")
  assert.strictEqual(M.cleanPath("/a/b.pdf"), "/a/b.pdf")
})

test("bounded numbers and kinds", () => {
  const s = M.parseState(JSON.stringify({
    session: { active: true, project: { name: 42 } },
    phase: { kind: "party", remaining: -5 },
    today: { date: "2026-12-08", worked: 1e12, goal: "x", pomodoros: true, streak: -1 },
    week: new Array(40).fill({ date: "2026-12-01", worked: 1, goal: 1 })
  }))
  assert.strictEqual(s.phase.kind, "off")
  assert.strictEqual(s.today.worked, 86400)
  assert.strictEqual(s.today.goal, 0)
  assert.strictEqual(s.today.pomodoros, 0)
  assert.strictEqual(s.week.length, 7)
  assert.strictEqual(s.session.project.name, "")
})

test("a running phase without a sane end does not count", () => {
  const s = M.parseState(JSON.stringify({
    session: { active: true }, phase: { kind: "focus", started_at: "2026-12-08T16:00:00+01:00", ends_at: "2026-12-09T16:00:00+01:00" }
  }))
  assert.ok(isNaN(s.phase.endsAt))
  assert.strictEqual(M.remaining(s, NOW), -1)
  assert.strictEqual(M.tickDue(s, NOW), false)
})

test("pomodoro dots group by long_every", () => {
  const s = load("focus")
  const dots = M.pomodoroDots(s, config, M.today(s, config, NOW))
  assert.deepStrictEqual(dots.map(d => d.status), ["done", "done", "current", ...Array(7).fill("todo")])
  assert.deepStrictEqual(dots.flatMap((d, i) => d.groupEnd ? [i + 1] : []), [4, 8])
})

test("week: seven bars ending today, live value for today", () => {
  const s = load("focus")
  const bars = M.weekBars(s, M.today(s, config, NOW), NOW)
  assert.strictEqual(bars.length, 7)
  assert.strictEqual(bars[6].date, "2026-12-08")
  assert.strictEqual(bars[6].isToday, true)
  assert.strictEqual(bars[0].date, "2026-12-02")
  assert.ok(bars.every(b => b.fraction >= 0 && b.fraction <= 1))
})

test("config: defaults, bounds, weekday goals", () => {
  assert.deepStrictEqual([config.focus, config.shortBreak, config.longBreak, config.longEvery], [25, 5, 15, 4])
  const c = M.parseConfig(JSON.stringify({ goals: { sun: 2, sat: 99 }, pomodoro: { focus: 50, long_every: 3 }, idle_pause: 120 }))
  assert.strictEqual(c.goals.sun, 2)
  assert.strictEqual(c.goals.sat, 0)
  assert.strictEqual(c.focus, 50)
  assert.strictEqual(c.longEvery, 3)
  assert.strictEqual(c.idlePause, 120)
  assert.strictEqual(M.parseConfig("{nope").idlePause, 300)
  assert.strictEqual(M.goalForDate(c, new Date(2026, 11, 6, 12)), 7200) // Sunday
})

test("suggestions stay put for one break and vary between breaks", () => {
  const a = M.suggestion("break", "1765206900000", 0)
  assert.deepStrictEqual(M.suggestion("break", "1765206900000", 0), a)
  const seen = new Set()
  for (let i = 0; i < 40; i++) seen.add(M.suggestion("break", String(1765206900000 + i * 3600000), 0).key)
  assert.ok(seen.size >= 4)
  assert.ok(M.LONG_SUGGESTIONS.some(x => x.key === M.suggestion("long_break", "x", 0).key))
})

test("overlay payload", () => {
  const p = M.parsePayload('{"screen":"break","ends_at":"2026-12-08T16:25:00+01:00","kind":"long_break"}')
  assert.strictEqual(p.kind, "long_break")
  assert.strictEqual(p.endsAt, Date.parse("2026-12-08T16:25:00+01:00"))
  assert.ok(isNaN(M.parsePayload("garbage").endsAt))
})

test("every suggestion has its strings in en and fr", () => {
  for (const lang of ["en", "fr"]) {
    const cat = JSON.parse(fs.readFileSync(path.join(__dirname, "../epitech.work/i18n", lang + ".json"), "utf8"))
    for (const s of M.SHORT_SUGGESTIONS.concat(M.LONG_SUGGESTIONS)) {
      assert.ok(cat["tip." + s.key + ".title"], lang + " tip." + s.key + ".title")
      assert.ok(cat["tip." + s.key + ".body"], lang + " tip." + s.key + ".body")
    }
    for (const k of M.KINDS) assert.ok(cat["phase." + k], lang + " phase." + k)
  }
})

if (failures) { console.log(failures + " failing"); process.exit(1) }
console.log("all passed")
