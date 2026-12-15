import QtQuick
import Quickshell
import Quickshell.Wayland
import Quickshell.Hyprland
import qs.Commons
import qs.Commons as Commons
import "Model.js" as Model

// The break screen, over every monitor. `epitech work tick` summons it at a
// focus→break transition:
//
//   omarchy-shell shell summon epitech.work '{"screen":"break","ends_at":"…","kind":"break"}'
//
// It never traps anyone: Escape or Hide puts it away (the break keeps running
// in the bar), Skip ends the break, and it goes by itself at ends_at, or as
// soon as state.json says the break is over.
Item {
  id: root

  // Injected by omarchy-shell.
  property var shell: null
  property var manifest: null
  property var service: null

  property bool opened: false
  property var payload: Model.parsePayload("")
  property double openedAt: 0
  property double nowMs: Date.now()
  property int ideaOffset: 0
  property string keyboardScreen: ""

  // The shell hands the service over when it loads this; one that came up
  // later is asked for, so Skip always reaches the CLI.
  readonly property var work: service ? service
    : (shell && shell.serviceFor ? shell.serviceFor("epitech.work") : null)
  readonly property bool stateIsBreak: !!work && work.onBreak
  readonly property string kind: stateIsBreak ? work.kind : payload.kind
  readonly property double endsAt: isFinite(payload.endsAt) ? payload.endsAt
    : (stateIsBreak ? work.current.phase.endsAt : NaN)
  readonly property double startedAt: stateIsBreak && isFinite(work.current.phase.startedAt) ? work.current.phase.startedAt : openedAt
  readonly property int remaining: isFinite(endsAt) ? Math.max(0, Math.ceil((endsAt - nowMs) / 1000)) : 0
  readonly property real fraction: isFinite(endsAt) && endsAt > startedAt
    ? Math.max(0, Math.min(1, (endsAt - nowMs) / (endsAt - startedAt))) : 1
  readonly property var idea: Model.suggestion(kind, String(startedAt), ideaOffset)
  // "Next focus at 16:25 · 25 min", and today against the goal.
  readonly property string nextLine: !isFinite(endsAt) ? ""
    : words.t("break.nextAt").arg(words.timeOfDay(endsAt)).arg(words.duration(Math.round((work ? work.config.focus : Model.DEFAULT_CONFIG.focus) * 60)))
  readonly property string todayLine: !work ? ""
    : work.restDay ? (work.worked > 0 ? words.t("tooltip.restWorked").arg(words.duration(work.worked)) : "")
    : words.t("tooltip.progress").arg(words.duration(work.worked)).arg(words.goal(work.goal))

  Words { id: words }

  // 0..1 for the entrance and exit, as the kit's cards do: in at 180 ms,
  // out at 120 ms.
  property real shown: opened ? 1 : 0
  Behavior on shown {
    id: showing
    NumberAnimation {
      duration: Style.duration(showing.targetValue > 0 ? 180 : 120)
      easing.type: Easing.Bezier
      easing.bezierCurve: Style.easeOut
    }
  }

  function open(payloadJson) {
    root.payload = Model.parsePayload(payloadJson || "")
    root.openedAt = Date.now()
    root.nowMs = root.openedAt
    root.ideaOffset = 0
    var focused = Hyprland.focusedMonitor
    root.keyboardScreen = focused ? String(focused.name || "") : ""
    if (root.work) root.work.overlayShown = true
    hideTimer.stop()
    root.opened = true
    root.check()
  }

  // Called by the shell on hide; leaves the summon state to the caller.
  function close() {
    root.opened = false
    if (root.work) root.work.overlayShown = false
  }

  function dismiss() {
    if (!root.opened) return
    root.close()
    hideTimer.restart()
  }

  function skip() {
    if (root.work) root.work.run("skip")
    root.dismiss()
  }

  function check() {
    if (!root.opened || root.payload.demo) return
    if (isFinite(root.endsAt) && root.nowMs >= root.endsAt) { root.dismiss(); return }
    if (!isFinite(root.endsAt)) { root.dismiss(); return }
    // Skipped, stopped, or moved on from elsewhere since this opened.
    var w = root.work
    if (w && w.hasState && !w.onBreak && (!w.active || w.current.updatedAt >= root.openedAt - 1000)) root.dismiss()
  }

  onStateIsBreakChanged: check()

  // Let the exit fade play before the shell unloads the overlay.
  Timer {
    id: hideTimer
    interval: Style.duration(120) + 20
    onTriggered: {
      if (root.opened) return
      if (root.shell && typeof root.shell.hide === "function")
        root.shell.hide((root.manifest && root.manifest.id) || "epitech.work")
    }
  }

  Timer {
    running: root.opened
    repeat: true
    interval: 1000
    triggeredOnStart: true
    onTriggered: {
      root.nowMs = Date.now()
      interval = 1000 - (root.nowMs % 1000) + 15
      root.check()
    }
  }

  // A new suggestion every ninety seconds of a long enough break.
  Timer {
    running: root.opened && !root.payload.demo
    repeat: true
    interval: 90000
    onTriggered: root.ideaOffset++
  }

  Variants {
    model: Quickshell.screens

    PanelWindow {
      id: window
      required property var modelData
      readonly property bool holdsKeyboard: root.keyboardScreen === ""
        ? modelData === Quickshell.screens[0]
        : String(modelData.name) === root.keyboardScreen

      screen: modelData
      visible: root.opened || root.shown > 0
      color: "transparent"
      anchors { top: true; left: true; right: true; bottom: true }
      exclusionMode: ExclusionMode.Ignore
      WlrLayershell.layer: WlrLayer.Overlay
      WlrLayershell.namespace: "epitech-work-break"
      WlrLayershell.keyboardFocus: root.opened && holdsKeyboard ? WlrKeyboardFocus.Exclusive : WlrKeyboardFocus.None
      // While it fades out, clicks already go to what is underneath.
      mask: Region { item: root.opened ? view : null }

      onVisibleChanged: if (visible) Qt.callLater(function() { view.forceActiveFocus() })

      BreakView {
        id: view
        anchors.fill: parent
        words: words
        kind: root.kind
        remaining: root.remaining
        fraction: root.fraction
        nextLine: root.nextLine
        todayLine: root.todayLine
        idea: root.idea
        primary: window.holdsKeyboard
        shown: root.shown
        focus: true

        LayoutMirroring.enabled: Commons.I18n.rightToLeft
        LayoutMirroring.childrenInherit: true

        Keys.onEscapePressed: root.dismiss()
        onSkipRequested: root.skip()
        onHideRequested: root.dismiss()
        onAnotherRequested: root.ideaOffset++

        // Swallow clicks on the scrim so they don't reach the windows below;
        // the buttons sit above this.
        MouseArea {
          anchors.fill: parent
          z: -1
          acceptedButtons: Qt.AllButtons
        }
      }
    }
  }
}
