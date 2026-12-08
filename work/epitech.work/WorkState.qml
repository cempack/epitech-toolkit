import QtQuick
import Quickshell
import Quickshell.Wayland
import qs.Commons
import "Model.js" as Model

// Work mode as the plugin sees it: state.json and work.json read and watched,
// live values computed from their timestamps, and `epitech work <cmd>` run
// for every action. The plugin never writes state.json; the CLI is its only
// writer.
//
// One copy drives (`driver: true`, the service): it alone runs `tick` when a
// phase ends and `idle`/`active` from the idle monitors, so two bars on two
// monitors never fire the same command twice. A passive copy (the bar widget
// with no service, as in `omarchy agent look plugin`) only reads and draws.
Item {
  id: root

  property bool driver: false

  // ---- Paths. EPITECH_WORK_STATE / EPITECH_WORK_CONFIG point the plugin at
  //      another file for testing; the defaults follow the XDG variables as
  //      the CLI does.
  readonly property string homeDir: Quickshell.env("HOME") || ""
  readonly property string stateHome: Quickshell.env("XDG_STATE_HOME") || (homeDir + "/.local/state")
  readonly property string configHome: Quickshell.env("XDG_CONFIG_HOME") || (homeDir + "/.config")
  property string statePathOverride: ""
  property string configPathOverride: ""
  readonly property string statePath: statePathOverride || Quickshell.env("EPITECH_WORK_STATE") || (stateHome + "/epitech/work/state.json")
  readonly property string configPath: configPathOverride || Quickshell.env("EPITECH_WORK_CONFIG") || (configHome + "/epitech/work.json")

  // A fixed "now" (RFC 3339) for previews, so a sample state renders the same
  // every time. Empty in real use.
  property string clockOverride: ""
  readonly property double overrideMs: Model.parseTime(clockOverride)

  // Set while something on screen shows a running clock beyond the bar
  // (the break overlay), so the second timer keeps going for it.
  property bool overlayShown: false

  WatchedFile { id: stateFile; path: root.statePath }
  WatchedFile { id: configFile; path: root.configPath }

  readonly property var current: Model.parseState(stateFile.text)
  readonly property var config: Model.parseConfig(configFile.text)
  readonly property bool hasState: current.ok

  property double nowMs: Date.now()
  readonly property double clockMs: isFinite(overrideMs) ? overrideMs : nowMs

  readonly property string kind: current.phase.kind
  readonly property bool active: kind !== "off"
  readonly property bool running: Model.isRunning(kind)
  readonly property bool stopped: kind === "paused" || kind === "idle"
  readonly property bool onBreak: kind === "break" || kind === "long_break"
  readonly property var session: current.session
  readonly property var project: session ? session.project : null
  readonly property int phaseNumber: current.phase.number
  readonly property string nextKind: current.phase.next

  readonly property var day: Model.today(current, config, clockMs)
  readonly property int worked: day.worked
  readonly property int goal: day.goal
  readonly property bool restDay: goal <= 0
  readonly property bool goalReached: goal > 0 && worked >= goal
  readonly property real dayFraction: goal > 0 ? Math.min(1, worked / goal) : 0
  readonly property int streak: day.streak
  readonly property int remaining: Model.remaining(current, clockMs)
  readonly property real phaseProgress: Model.progress(current, config, clockMs)
  readonly property int phaseLength: Model.phaseLength(current, config)
  readonly property var dots: Model.pomodoroDots(current, config, day)
  readonly property var week: Model.weekBars(current, day, clockMs)

  // The second timer runs only while a clock is counting somewhere.
  readonly property bool needsClock: !isFinite(overrideMs) && (running || overlayShown)

  // The last action the user asked for, until state.json answers (or a few
  // seconds pass), so buttons don't take a second press meanwhile.
  property string pending: ""

  signal stateRead()

  onCurrentChanged: {
    root.nowMs = Date.now()
    root.pending = ""
    root.armPhaseEnd()
    root.stateRead()
  }
  onDriverChanged: armPhaseEnd()

  function touch() {
    root.nowMs = Date.now()
  }

  function reread() {
    stateFile.reread()
    configFile.reread()
    root.nowMs = Date.now()
  }

  // ---- Commands. Arguments go to the process as they are, never through a
  //      shell's parsing; the small sh wrapper only checks the CLI exists and
  //      says so in a notification when it does not.
  readonly property var commands: ["start", "stop", "toggle", "tick", "skip", "idle", "active", "layout"]
  // The CLI, found on PATH; EPITECH_WORK_CLI names another one for testing.
  readonly property string cli: Quickshell.env("EPITECH_WORK_CLI") || "epitech"
  property string missingTitle: "Work mode"
  property string missingBody: "The epitech command is not installed."

  function run(command) {
    if (root.commands.indexOf(command) < 0) return
    if (command !== "tick" && command !== "idle" && command !== "active") {
      root.pending = command
      pendingTimer.restart()
    }
    Quickshell.execDetached(["sh", "-c",
      "if command -v \"$4\" >/dev/null 2>&1; then exec \"$4\" work \"$1\"; fi; " +
      "exec omarchy-notification-send \"$2\" \"$3\"",
      "epitech-work", command, root.missingTitle, root.missingBody, root.cli])
    // A state file that didn't exist yet has no watcher to tell us when the
    // CLI creates it: look again shortly.
    if (!root.hasState) missingRetry.restart()
  }

  // Every terminal work mode opens is a floating, centred Ghostty zoomed in a
  // little (font size 10.5; Elliot's terminals use 9), sized in cells to what
  // it shows, with no pixel size rule: Ghostty sizes the window from the grid.
  // `epitech work stats` is a full-screen dashboard drawn for 104×38.
  function terminalCommand(columns, rows, args) {
    var cli = /^[A-Za-z0-9_\/.+-]+$/.test(root.cli) ? root.cli : "epitech"
    var shellCommand = "ghostty --class=org.epitech.workstats --title=Work --font-size=10.5"
      + " --window-width=" + columns + " --window-height=" + rows + " -e " + cli + " " + args
    return "hl.dsp.exec_cmd(" + JSON.stringify(shellCommand) + ", { float = true, center = true })"
  }

  function openStats() {
    Quickshell.execDetached(["sh", "-c",
      "command -v \"$4\" >/dev/null 2>&1 || exec omarchy-notification-send \"$2\" \"$3\"; " +
      "exec hyprctl dispatch \"$1\" >/dev/null",
      "epitech-work", root.terminalCommand(104, 38, "work stats"), root.missingTitle, root.missingBody, root.cli])
  }

  function openSubject() {
    var path = root.project ? root.project.subject : ""
    if (!path) return
    Quickshell.execDetached(["xdg-open", path])
  }

  Timer {
    id: pendingTimer
    interval: 4000
    onTriggered: root.pending = ""
  }

  Timer {
    id: missingRetry
    interval: 600
    property int tries: 0
    onTriggered: {
      stateFile.reread()
      if (!root.hasState && ++tries < 5) restart()
      else tries = 0
    }
  }

  // ---- One tick at phase.ends_at. The second timer checks too, since a
  //      Timer counts monotonic time and a suspend can carry the machine past
  //      the end; the same end is ticked at most once every 30 s.
  property string lastTickKey: ""
  property double lastTickAt: 0
  property int tickTries: 0

  function armPhaseEnd() {
    phaseEnd.stop()
    if (!root.driver || !root.running) return
    var end = root.current.phase.endsAt
    if (!isFinite(end)) return
    var ms = end - Date.now()
    if (ms <= 0) {
      root.maybeTick()
      return
    }
    phaseEnd.interval = Math.min(ms + 250, 2147483000)
    phaseEnd.start()
  }

  function maybeTick() {
    if (!root.driver) return
    var now = Date.now()
    if (!Model.tickDue(root.current, now)) return
    var key = String(root.current.phase.endsAt)
    // A tick that keeps failing (the CLI broken or gone) is tried three
    // times for the same end, not every 30 s for the rest of the session.
    if (root.lastTickKey !== key) root.tickTries = 0
    else if (root.tickTries >= 3) return
    if (root.lastTickKey === key && now - root.lastTickAt < 30000) {
      if (!phaseEnd.running) {
        phaseEnd.interval = 30000 - (now - root.lastTickAt) + 50
        phaseEnd.start()
      }
      return
    }
    root.lastTickKey = key
    root.lastTickAt = now
    root.tickTries++
    root.run("tick")
  }

  Timer {
    id: phaseEnd
    repeat: false
    onTriggered: root.maybeTick()
  }

  Timer {
    id: secondTimer
    running: root.needsClock
    repeat: true
    interval: 1000
    triggeredOnStart: true
    onTriggered: {
      root.nowMs = Date.now()
      // Land just after each wall-clock second so the digits turn together.
      interval = 1000 - (root.nowMs % 1000) + 15
      if (root.driver && root.running && root.nowMs >= root.current.phase.endsAt) root.maybeTick()
    }
  }

  // ---- Away from the keyboard. Only while a focus runs: no input for
  //      idle_pause seconds stops the clock (`idle`); the first input after
  //      that starts it again (`active`). Inhibitors (a video playing)
  //      count as presence, as for the screensaver.
  IdleMonitor {
    id: awayMonitor
    enabled: root.driver && root.kind === "focus" && root.config.idlePause > 0
    timeout: Math.max(1, root.config.idlePause)
    respectInhibitors: true
    onIsIdleChanged: if (isIdle && root.kind === "focus") root.run("idle")
  }

  // While idle, a one-second monitor: it goes idle almost at once and comes
  // back on the first key or pointer move, which is the moment to resume.
  IdleMonitor {
    id: backMonitor
    enabled: root.driver && root.kind === "idle"
    timeout: 1
    respectInhibitors: false
    onIsIdleChanged: if (!isIdle && root.kind === "idle") root.run("active")
  }
}
