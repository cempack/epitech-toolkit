import QtQuick
import qs.Commons
import qs.Commons as Commons
import qs.Ui
import "Model.js" as Model

// Work mode in the bar.
//
//   off       book glyph and today's progress, "2h41 / 4h"
//   focus     a ring filling with the pomodoro, and its countdown
//   break     a cup and the break's countdown
//   paused    pause glyph and what is left, dimmed; idle the same with Zzz
//
// Left click opens the card, right click pauses or resumes (or starts when
// off), middle click skips.
BarWidget {
  id: root
  moduleName: "epitech.work"

  readonly property var service: bar && bar.shell && bar.shell.serviceFor
    ? bar.shell.serviceFor("epitech.work") : null

  // Without the service (a preview, or a service that failed to load) the
  // widget reads the files itself and drives nothing. These two point that
  // reader at a sample: `omarchy agent look plugin … --set statePath=…`.
  property string statePath: ""
  property string configPath: ""
  property string clockOverride: ""
  // Opens the card on load, for a preview.
  property bool previewOpen: false

  readonly property var work: service ? service : (localState.item ? localState.item : null)

  Loader {
    id: localState
    active: !root.service
    sourceComponent: Component {
      WorkState {
        driver: false
        statePathOverride: root.statePath
        configPathOverride: root.configPath
        clockOverride: root.clockOverride
      }
    }
  }

  Words { id: words }

  // ---- What the bar shows.
  readonly property string kind: work ? work.kind : "off"
  readonly property bool stopped: kind === "paused" || kind === "idle"
  readonly property int secondsLeft: work ? work.remaining : -1

  readonly property string glyph: {
    if (kind === "focus") return "\u{F051F}"
    if (kind === "break") return "\u{F06CA}"
    if (kind === "long_break") return "\u{F156D}"
    if (kind === "paused") return "\u{F03E4}"
    if (kind === "idle") return "\u{F04B2}"
    if (work && work.goalReached) return "\u{F05E1}"
    if (work && work.restDay) return "\u{F0E67}"
    return "\u{F15D6}"
  }

  readonly property string label: {
    if (!work) return ""
    if (kind !== "off") return secondsLeft >= 0 ? words.clock(secondsLeft) : ""
    if (work.restDay) return work.worked > 0 ? words.duration(work.worked) : ""
    return words.t("bar.progress").arg(words.duration(work.worked)).arg(words.goal(work.goal))
  }

  // The arc fills with a focus and drains with a break.
  readonly property real markFraction: !work ? 0
    : root.kind === "break" || root.kind === "long_break" ? 1 - work.phaseProgress
    : work.phaseProgress

  // Vertical bars get the minutes alone under the mark.
  readonly property string shortLabel: kind !== "off" && secondsLeft >= 0 ? words.digits(Math.ceil(secondsLeft / 60)) : ""

  readonly property string tooltip: {
    if (!work) return words.t("title")
    var parts = []
    if (kind === "off") {
      parts.push(words.t("title"))
    } else {
      var head = words.phase(kind)
      if (kind === "focus" && work.phaseNumber > 0) head += " · " + words.t("tooltip.pomodoro").arg(words.digits(work.phaseNumber))
      parts.push(head)
      if (secondsLeft >= 0) parts.push(words.t("tooltip.left").arg(words.clock(secondsLeft)))
      if (kind === "idle") parts.push(words.t("tooltip.idle"))
      if (work.project && work.project.name) parts.push(work.project.name)
    }
    if (work.restDay) {
      parts.push(work.worked > 0 ? words.t("tooltip.restWorked").arg(words.duration(work.worked)) : words.t("tooltip.rest"))
    } else {
      var progress = words.t("tooltip.progress").arg(words.duration(work.worked)).arg(words.goal(work.goal))
      if (work.goalReached) progress += ", " + words.t("tooltip.goalReached")
      parts.push(progress)
    }
    return parts.join(" · ")
  }

  // ---- The card.
  property bool popupOpen: false
  readonly property bool opened: popupOpen
  function open() { popupOpen = true; if (work) work.touch() }
  function close() { popupOpen = false }
  function toggleCard() { if (popupOpen) close(); else open() }

  Component.onCompleted: if (previewOpen) Qt.callLater(open)
  onPreviewOpenChanged: if (previewOpen) Qt.callLater(open)

  function act(command) {
    if (!work) return
    work.run(command)
  }

  implicitWidth: button.implicitWidth
  implicitHeight: button.implicitHeight

  WidgetButton {
    id: button
    anchors.fill: parent
    bar: root.bar
    text: ""
    labelVisible: false
    hasVisualContent: true
    fixedWidth: root.vertical ? -1 : Math.ceil(content.implicitWidth + Style.spaceReal(8.5) * 2)
    fixedHeight: root.vertical ? Math.ceil(verticalContent.implicitHeight + Style.spaceReal(6) * 2) : -1
    tooltipText: root.tooltip

    onPressed: function(mouseButton) {
      if (mouseButton === Qt.RightButton) root.act(root.kind === "off" ? "start" : "toggle")
      else if (mouseButton === Qt.MiddleButton) { if (root.kind !== "off") root.act("skip") }
      else root.toggleCard()
    }

    readonly property color ink: button.foreground
    readonly property real dim: root.stopped ? 0.55 : 1

    Row {
      id: content
      visible: !root.vertical
      anchors.centerIn: parent
      spacing: Style.space(6)
      scale: button.pressScale
      opacity: button.dim
      Behavior on opacity { NumberAnimation { duration: Style.duration(160); easing.type: Easing.OutCubic } }

      BarMark {
        id: mark
        anchors.verticalCenter: parent.verticalCenter
        glyph: root.glyph
        ringed: root.kind !== "off"
        fraction: root.markFraction
        ink: button.ink
        fontFamily: button.fontFamily
      }

      Text {
        visible: text !== ""
        anchors.verticalCenter: parent.verticalCenter
        textFormat: Text.PlainText
        text: root.label
        color: button.ink
        font.family: button.fontFamily
        font.pixelSize: button.fontSize
        // Figures keep their width as the seconds turn, so the bar does not
        // shuffle every second.
        font.features: { "tnum": 1 }
        renderType: Text.NativeRendering
      }
    }

    Column {
      id: verticalContent
      visible: root.vertical
      anchors.centerIn: parent
      spacing: Style.space(2)
      scale: button.pressScale
      opacity: button.dim

      BarMark {
        anchors.horizontalCenter: parent.horizontalCenter
        glyph: root.glyph
        ringed: root.kind !== "off"
        fraction: root.markFraction
        ink: button.ink
        fontFamily: button.fontFamily
      }

      Text {
        visible: text !== ""
        anchors.horizontalCenter: parent.horizontalCenter
        textFormat: Text.PlainText
        text: root.shortLabel
        color: button.ink
        font.family: button.fontFamily
        font.pixelSize: Style.font.bodySmall
      }
    }
  }

  PopupCard {
    id: popup
    anchorItem: root
    bar: root.bar
    owner: root
    open: root.popupOpen
    contentWidth: popup.fittedContentWidth(Style.space(312))
    contentHeight: popup.fittedContentHeight(card.implicitHeight)

    WorkCard {
      id: card
      width: parent.width
      work: root.work
      words: words
      onAction: function(command) {
        if (command === "stats") {
          root.close()
          if (root.work) root.work.openStats()
        } else if (command === "subject") {
          if (root.work) root.work.openSubject()
        } else {
          root.act(command)
        }
      }
    }
  }
}
