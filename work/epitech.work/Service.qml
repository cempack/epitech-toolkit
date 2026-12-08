import QtQuick
import qs.Commons
import qs.Commons as Commons
import "Model.js" as Model

// The one copy of work mode that drives: it ticks phases at their end and
// reports idle/active, for every bar and the break overlay to read.
//
//   omarchy-shell epitech.work refresh    read state.json again now
//   omarchy-shell epitech.work status     one line, for scripts
//   omarchy-shell epitech.work start|stop|toggle|skip|layout|stats
WorkState {
  id: root
  driver: true

  // Injected by omarchy-shell.
  property var shell: null
  property var manifest: null

  Commons.Translations { id: strings; directory: Qt.resolvedUrl("i18n") }

  missingTitle: strings.t("notify.title")
  missingBody: strings.t("notify.missing")

  function statusLine() {
    var t = Model.clockText(Math.max(0, root.remaining))
    var hm = Model.hoursMinutes(root.worked)
    return root.kind + (root.remaining >= 0 ? " " + t : "") + " worked=" + hm.h + "h" + (hm.m < 10 ? "0" : "") + hm.m
      + " goal=" + Math.round(root.goal / 60) + "m"
  }

  ShellIpc {
    target: "epitech.work"

    function refresh(): void { root.reread() }
    function status(): string { return root.statusLine() }
    function start(): void { root.run("start") }
    function stop(): void { root.run("stop") }
    function toggle(): void { root.run("toggle") }
    function skip(): void { root.run("skip") }
    function layout(): void { root.run("layout") }
    function stats(): void { root.openStats() }
  }
}
