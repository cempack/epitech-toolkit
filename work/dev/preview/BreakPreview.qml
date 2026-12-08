import QtQuick
import Quickshell
import qs.Commons
import qs.Commons as Commons
import "../../epitech.work"
import "../../epitech.work/Model.js" as Model

// One screen of the break overlay over the current wallpaper.
Item {
  id: root
  property string statePath: ""
  property string clockOverride: ""
  property string configPath: ""
  property int ideaOffset: 0
  property bool primary: true

  width: 1536
  height: 960

  WorkState {
    id: work
    statePathOverride: root.statePath
    configPathOverride: root.configPath
    clockOverride: root.clockOverride
  }
  Words { id: words }

  readonly property var phase: work.current.phase
  readonly property real fraction: isFinite(phase.endsAt) && phase.endsAt > phase.startedAt
    ? Math.max(0, Math.min(1, (phase.endsAt - work.clockMs) / (phase.endsAt - phase.startedAt))) : 1

  Image {
    anchors.fill: parent
    source: "file://" + Quickshell.env("HOME") + "/.local/state/omarchy/current/background"
    fillMode: Image.PreserveAspectCrop
    asynchronous: false
  }

  BreakView {
    anchors.fill: parent
    words: words
    kind: work.onBreak ? work.kind : "break"
    remaining: Math.max(0, work.remaining)
    fraction: root.fraction
    nextLine: words.t("break.nextAt").arg(words.timeOfDay(phase.endsAt)).arg(words.duration(Math.round(work.config.focus * 60)))
    todayLine: work.restDay ? "" : words.t("tooltip.progress").arg(words.duration(work.worked)).arg(words.goal(work.goal))
    idea: Model.suggestion(work.kind, String(phase.startedAt), root.ideaOffset)
    primary: root.primary
    shown: 1
  }
}
