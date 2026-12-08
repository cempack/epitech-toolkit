import QtQuick
import qs.Commons
import qs.Commons as Commons
import qs.Ui
import "Model.js" as Model

// The card under the bar widget: today against the goal, the phase and its
// countdown, the day's pomodoros, the project, the week, and the controls.
Column {
  id: root

  property var work: null
  property var words: null
  signal action(string command)

  readonly property color ink: Commons.Color.popups.text
  readonly property color accent: Commons.Color.accent
  readonly property color quiet: Util.alpha(ink, 0.6)
  readonly property color faint: Util.alpha(ink, 0.14)
  readonly property string family: Style.font.family

  readonly property string kind: work ? work.kind : "off"
  readonly property bool active: kind !== "off"
  readonly property bool running: work ? work.running : false
  readonly property bool stopped: kind === "paused" || kind === "idle"
  readonly property bool onBreak: kind === "break" || kind === "long_break"
  readonly property int secondsLeft: work ? work.remaining : -1
  readonly property var project: work && work.project && work.project.name ? work.project : null
  readonly property bool busy: work ? work.pending !== "" : false

  spacing: Style.space(14)

  // ---- Today and the phase.
  Item {
    width: parent.width
    height: Math.max(dayRing.height, phaseColumn.implicitHeight)

    Item {
      id: dayRing
      width: Style.space(84)
      height: width
      anchors.left: parent.left
      anchors.verticalCenter: parent.verticalCenter

      Ring {
        anchors.fill: parent
        lineWidth: Style.spaceReal(5)
        fraction: root.work ? root.work.dayFraction : 0
        color: root.accent
        trackColor: root.faint
        Behavior on fraction { NumberAnimation { duration: Style.duration(260); easing.type: Easing.Bezier; easing.bezierCurve: Style.easeOut } }
      }

      Column {
        anchors.centerIn: parent
        spacing: Style.space(1)

        // A rest day with nothing done shows a sprout where the time would be.
        PlainText {
          anchors.horizontalCenter: parent.horizontalCenter
          visible: root.work ? (root.work.restDay && root.work.worked <= 0) : false
          text: "\u{F0E67}"
          color: root.quiet
          font.pixelSize: Style.font.heading
        }

        PlainText {
          anchors.horizontalCenter: parent.horizontalCenter
          visible: root.work ? (!root.work.restDay || root.work.worked > 0) : false
          text: root.work && root.words ? root.words.duration(root.work.worked) : ""
          color: root.ink
          font.pixelSize: Style.font.heading
          font.bold: true
          font.features: { "tnum": 1 }
        }

        PlainText {
          anchors.horizontalCenter: parent.horizontalCenter
          width: Math.min(implicitWidth, dayRing.width - Style.space(18))
          horizontalAlignment: Text.AlignHCenter
          text: !root.work || !root.words ? ""
            : root.work.restDay ? root.words.t("card.rest")
            : root.work.goalReached ? "\u{F012C} " + root.words.goal(root.work.goal)
            : root.words.t("card.of").arg(root.words.goal(root.work.goal))
          color: root.work && root.work.goalReached ? root.accent : root.quiet
          font.pixelSize: Style.font.caption
        }
      }
    }

    Column {
      id: phaseColumn
      anchors.left: dayRing.right
      anchors.leftMargin: Style.space(16)
      anchors.right: parent.right
      anchors.verticalCenter: parent.verticalCenter
      spacing: Style.space(3)

      PanelSectionHeader {
        width: parent.width
        elide: Text.ElideRight
        foreground: root.ink
        fontFamily: root.family
        text: !root.words ? "" : root.kind === "focus" && root.work.phaseNumber > 0
          ? root.words.phase("focus") + " · " + root.words.t("card.pomodoro").arg(root.words.digits(root.work.phaseNumber))
          : root.kind === "off" ? root.words.t("title")
          : root.words.phase(root.kind)
      }

      PlainText {
        width: parent.width
        text: !root.words ? ""
          : root.secondsLeft >= 0 ? root.words.clock(root.secondsLeft)
          : root.words.phase("off")
        color: root.stopped ? root.quiet : root.ink
        font.pixelSize: root.secondsLeft >= 0 ? Style.font.displayLarge : Style.font.title
        font.bold: root.secondsLeft < 0
        font.features: { "tnum": 1 }
      }

      // How far into the phase: a rail under the countdown.
      Rectangle {
        visible: root.active
        width: parent.width
        height: Style.space(3)
        radius: height / 2
        color: root.faint

        Rectangle {
          width: Math.round(parent.width * (root.work ? root.work.phaseProgress : 0))
          height: parent.height
          radius: parent.radius
          color: root.onBreak ? Util.alpha(root.ink, 0.55) : root.ink
          opacity: root.stopped ? 0.5 : 1
        }
      }

      PlainText {
        width: parent.width
        wrapMode: Text.WordWrap
        maximumLineCount: 3
        topPadding: Style.space(2)
        text: {
          if (!root.work || !root.words) return ""
          var w = root.work, ws = root.words
          var end = w.current.phase.endsAt
          // No end time (a focus without ends_at): say nothing rather than "Break at ".
          var at = ws.timeOfDay(end)
          if (root.kind === "focus") return at ? ws.t(w.nextKind === "long_break" ? "card.longBreakAt" : "card.breakAt").arg(at) : ""
          if (root.onBreak) return at ? ws.t("card.backAt").arg(at) : ""
          if (root.kind === "paused") return ws.t("card.pausedHint")
          if (root.kind === "idle") return ws.t("card.idleHint")
          return ws.t("card.offHint")
        }
        visible: text !== ""
        color: root.quiet
        font.pixelSize: Style.font.bodySmall
      }
    }
  }

  // ---- The day's pomodoros, in groups that each end with a long break.
  Item {
    width: parent.width
    height: Math.max(dotRow.height, pomodoroCount.implicitHeight)
    visible: root.work ? root.work.dots.length > 0 || root.work.day.pomodoros > 0 : false

    Row {
      id: dotRow
      anchors.left: parent.left
      anchors.verticalCenter: parent.verticalCenter
      spacing: Style.space(5)

      Repeater {
        model: root.work ? root.work.dots.length : 0

        Item {
          id: dot
          required property int index
          readonly property var info: root.work && index < root.work.dots.length ? root.work.dots[index] : ({ status: "todo", groupEnd: false })
          width: Style.space(10) + (info.groupEnd ? Style.space(6) : 0)
          height: Style.space(10)

          Rectangle {
            width: Style.space(10)
            height: width
            radius: width / 2
            color: dot.info.status === "done" ? root.ink : "transparent"
            border.width: dot.info.status === "todo" ? Math.max(1, Style.spaceReal(1.25)) : 0
            border.color: Util.alpha(root.ink, 0.3)
          }

          Ring {
            visible: dot.info.status === "current"
            width: Style.space(10)
            height: width
            lineWidth: Math.max(1.5, Style.spaceReal(2))
            fraction: root.kind === "focus" || root.stopped ? (root.work ? root.work.phaseProgress : 0) : 0
            color: root.accent
            trackColor: Util.alpha(root.ink, 0.3)
          }
        }
      }
    }

    PlainText {
      id: pomodoroCount
      anchors.right: parent.right
      anchors.verticalCenter: parent.verticalCenter
      anchors.left: dotRow.right
      anchors.leftMargin: Style.space(10)
      horizontalAlignment: Text.AlignRight
      // With no room beside a long row of dots, the count alone.
      readonly property string full: !root.work || !root.words ? ""
        : root.work.day.pomodoros > 0 || root.work.dots.length === 0 ? root.words.tn("card.pomodoros", root.work.day.pomodoros)
        : root.words.tn("card.planned", root.work.dots.length)
      readonly property bool fits: fullMetrics.advanceWidth <= width + 0.5
      text: fits ? full : (root.work && root.words ? root.words.digits(root.work.day.pomodoros) + "/" + root.words.digits(root.work.dots.length) : "")
      TextMetrics { id: fullMetrics; font: pomodoroCount.font; text: pomodoroCount.full }
      color: root.quiet
      font.pixelSize: Style.font.caption
    }
  }

  // ---- The project.
  Column {
    width: parent.width
    spacing: Style.space(8)
    visible: root.project !== null

    PanelSeparator { foreground: root.ink }

    Column {
      width: parent.width
      spacing: Style.space(3)

      PlainText {
        width: parent.width
        text: root.project ? root.project.name : ""
        color: root.ink
        font.pixelSize: Style.font.subtitle
        font.bold: true
      }

      Row {
        id: subjectLine
        width: parent.width
        spacing: Style.space(8)
        visible: root.project ? (root.project.subjectName !== "" || root.project.bootstrap) : false
        readonly property real nameRoom: width - subjectGlyph.implicitWidth - Style.space(5)
          - (bootstrapChip.visible ? bootstrapChip.width + spacing : 0)

        // The subject, opened in the PDF viewer on click.
        Item {
          id: subjectLink
          visible: root.project ? root.project.subjectName !== "" : false
          width: subjectGlyph.implicitWidth + Style.space(5) + subjectName.width
          height: Math.max(subjectGlyph.implicitHeight, subjectName.implicitHeight)

          PlainText {
            id: subjectGlyph
            anchors.left: parent.left
            anchors.verticalCenter: parent.verticalCenter
            text: "\u{F09EE}"
            color: subjectMouse.containsMouse ? root.ink : root.quiet
            font.pixelSize: Style.font.bodySmall
          }

          PlainText {
            id: subjectName
            anchors.left: subjectGlyph.right
            anchors.leftMargin: Style.space(5)
            anchors.verticalCenter: parent.verticalCenter
            width: Math.max(0, Math.min(implicitWidth, subjectLine.nameRoom))
            text: root.project ? root.project.subjectName : ""
            color: subjectMouse.containsMouse ? root.ink : root.quiet
            font.pixelSize: Style.font.bodySmall
            font.underline: subjectMouse.containsMouse
          }

          MouseArea {
            id: subjectMouse
            anchors.fill: parent
            hoverEnabled: true
            cursorShape: Qt.PointingHandCursor
            onClicked: root.action("subject")
          }

          PanelToolTip {
            visible: subjectMouse.containsMouse
            text: root.words ? root.words.t("card.openSubject") : ""
          }
        }

        Rectangle {
          id: bootstrapChip
          visible: root.project ? root.project.bootstrap : false
          anchors.verticalCenter: parent.verticalCenter
          width: chipText.implicitWidth + Style.space(10)
          height: chipText.implicitHeight + Style.space(2)
          radius: Math.min(height / 2, Style.cornerRadius + 2)
          color: "transparent"
          border.width: 1
          border.color: Util.alpha(root.ink, 0.3)

          PlainText {
            id: chipText
            anchors.centerIn: parent
            text: root.words ? root.words.t("card.bootstrap") : ""
            color: root.quiet
            font.pixelSize: Style.font.caption
          }
        }
      }
    }
  }

  // ---- The week, oldest on the left, today in the accent.
  Column {
    width: parent.width
    spacing: Style.space(8)

    PanelSeparator { foreground: root.ink }

    Item {
      width: parent.width
      height: weekHeader.implicitHeight

      PanelSectionHeader {
        id: weekHeader
        anchors.left: parent.left
        foreground: root.ink
        fontFamily: root.family
        text: root.words ? root.words.t("card.week") : ""
      }

      PlainText {
        anchors.right: parent.right
        anchors.baseline: weekHeader.baseline
        visible: root.work ? root.work.streak > 0 : false
        text: root.work && root.words ? root.words.tn("card.streak", root.work.streak) : ""
        color: root.quiet
        font.pixelSize: Style.font.caption
      }
    }

    Row {
      id: weekRow
      width: parent.width
      readonly property int columns: 7
      readonly property real gap: Style.space(8)
      readonly property real barWidth: (width - gap * (columns - 1)) / columns
      readonly property real barHeight: Style.space(36)
      spacing: gap

      Repeater {
        model: 7

        Column {
          id: dayColumn
          required property int index
          readonly property var bar: root.work && root.work.week.length === 7 ? root.work.week[index] : null
          width: weekRow.barWidth
          spacing: Style.space(4)

          Item {
            id: barSlot
            width: parent.width
            height: weekRow.barHeight
            readonly property real barWidth: Math.max(Style.space(6), Math.round(width * 0.46))
            readonly property real r: Math.min(Style.space(3), barWidth / 2)

            Rectangle {
              anchors.horizontalCenter: parent.horizontalCenter
              anchors.bottom: parent.bottom
              width: barSlot.barWidth
              height: parent.height
              radius: barSlot.r
              color: Util.alpha(root.ink, 0.06)
            }

            Rectangle {
              anchors.horizontalCenter: parent.horizontalCenter
              anchors.bottom: parent.bottom
              width: barSlot.barWidth
              height: dayColumn.bar && dayColumn.bar.worked > 0 ? Math.max(Style.space(3), Math.round(parent.height * Math.min(1, dayColumn.bar.fraction))) : 0
              radius: barSlot.r
              color: dayColumn.bar && dayColumn.bar.isToday ? root.accent
                : Util.alpha(root.ink, dayColumn.bar && dayColumn.bar.met ? 0.62 : 0.3)
            }

            // The day's goal: a short rule across the bar.
            Rectangle {
              visible: dayColumn.bar ? dayColumn.bar.goal > 0 : false
              anchors.horizontalCenter: parent.horizontalCenter
              width: barSlot.barWidth + Style.space(6)
              height: Math.max(1, Math.round(Style.spaceReal(1)))
              y: Math.round((parent.height - height) * (1 - Math.min(1, dayColumn.bar ? dayColumn.bar.goalFraction : 0)))
              color: Util.alpha(root.ink, 0.5)
            }
          }

          PlainText {
            anchors.horizontalCenter: parent.horizontalCenter
            text: dayColumn.bar && root.words ? root.words.weekday(dayColumn.bar.weekday) : ""
            color: dayColumn.bar && dayColumn.bar.isToday ? root.ink : root.quiet
            font.pixelSize: Style.font.caption
            font.bold: dayColumn.bar ? dayColumn.bar.isToday : false
          }
        }
      }
    }
  }

  // ---- Controls.
  Column {
    width: parent.width
    spacing: Style.space(6)

    PanelSeparator { foreground: root.ink }

    Item { width: 1; height: Style.space(2) }

    ActionRow {
      width: parent.width
      enabledAll: !root.busy
      actions: {
        if (!root.words) return []
        var ws = root.words
        if (!root.active) return [
          { command: "start", icon: "\u{F040A}", label: ws.t("action.start"), primary: true },
          { command: "stats", icon: "\u{F0128}", label: ws.t("action.stats") }
        ]
        var row = []
        if (root.kind === "focus") row.push({ command: "toggle", icon: "\u{F03E4}", label: ws.t("action.pause"), primary: true })
        if (root.stopped) row.push({ command: "toggle", icon: "\u{F040A}", label: ws.t("action.resume"), primary: true })
        row.push({ command: "skip", icon: "\u{F04AD}", label: root.onBreak ? ws.t("action.skipBreak") : ws.t("action.skip"), primary: root.onBreak })
        row.push({ command: "stop", icon: "\u{F04DB}", label: ws.t("action.stop") })
        return row
      }
      onTriggered: function(command) { root.action(command) }
    }

    ActionRow {
      width: parent.width
      visible: root.active
      enabledAll: !root.busy
      actions: !root.words ? [] : [
        { command: "layout", icon: "\u{F0570}", label: root.words.t("action.layout") },
        { command: "stats", icon: "\u{F0128}", label: root.words.t("action.stats") }
      ]
      onTriggered: function(command) { root.action(command) }
    }
  }
}
