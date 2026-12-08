import QtQuick
import qs.Commons
import qs.Commons as Commons
import qs.Ui
import "Model.js" as Model

// What a break looks like on one screen: a calm scrim, a ring that empties
// as the break runs and breathes slowly while it does, the countdown in it,
// one thing to do away from the desk, and the ways out.
Item {
  id: root

  property var words: null
  property string kind: "break"
  property int remaining: 0
  property real fraction: 1
  property string nextLine: ""
  property string todayLine: ""
  property var idea: ({ key: "stand", icon: "" })
  // The screen that holds the keyboard shows the Escape hint.
  property bool primary: true
  // 0..1, driven by the overlay for its entrance and exit.
  property real shown: 1

  signal skipRequested()
  signal hideRequested()
  signal anotherRequested()

  readonly property color ink: Commons.Color.foreground
  readonly property color accent: Commons.Color.accent
  readonly property color quiet: Util.alpha(ink, 0.62)
  readonly property real unit: Math.min(width, height)
  readonly property real ringSize: Math.round(Math.max(Style.space(200), Math.min(unit * 0.44, Style.space(380))))

  Rectangle {
    anchors.fill: parent
    color: Util.alpha(Commons.Color.background, 0.9)
    opacity: root.shown
  }

  Column {
    id: stack
    anchors.centerIn: parent
    width: Math.min(parent.width - Style.space(48), Style.space(560))
    spacing: Style.space(28)
    opacity: root.shown
    scale: 0.97 + 0.03 * root.shown

    PlainText {
      anchors.horizontalCenter: parent.horizontalCenter
      text: root.words ? root.words.phase(root.kind) : ""
      color: root.quiet
      font.pixelSize: Style.font.subtitle
      font.bold: true
      font.capitalization: Font.AllUppercase
      font.letterSpacing: Style.spaceReal(3)
    }

    Item {
      id: ringHolder
      anchors.horizontalCenter: parent.horizontalCenter
      width: root.ringSize
      height: root.ringSize

      // Breathing: a soft disc that swells for four seconds and settles for
      // six, with the words to match. The ring around it drains with the
      // break and holds still.
      Item {
        id: breather
        anchors.fill: parent
        property real breath: 0
        property bool inhaling: true
        readonly property bool moving: root.visible && root.shown > 0 && !Style.reduceMotion

        SequentialAnimation on breath {
          running: breather.moving
          loops: Animation.Infinite
          ScriptAction { script: breather.inhaling = true }
          NumberAnimation { from: 0; to: 1; duration: 4000; easing.type: Easing.InOutSine }
          ScriptAction { script: breather.inhaling = false }
          NumberAnimation { from: 1; to: 0; duration: 6000; easing.type: Easing.InOutSine }
        }

        Rectangle {
          anchors.centerIn: parent
          width: Math.round(parent.width * (0.62 + 0.22 * breather.breath))
          height: width
          radius: width / 2
          color: Util.alpha(root.ink, 0.03 + 0.035 * breather.breath)
        }

        Rectangle {
          anchors.centerIn: parent
          width: Math.round(parent.width * (0.62 + 0.22 * breather.breath))
          height: width
          radius: width / 2
          color: "transparent"
          border.width: 1
          border.color: Util.alpha(root.ink, 0.08 + 0.08 * breather.breath)
        }

        Ring {
          anchors.fill: parent
          lineWidth: Math.max(3, Style.spaceReal(4))
          fraction: root.fraction
          color: root.accent
          trackColor: Util.alpha(root.ink, 0.1)
        }
      }

      Column {
        anchors.centerIn: parent
        spacing: Style.space(4)

        PlainText {
          anchors.horizontalCenter: parent.horizontalCenter
          text: root.words ? root.words.clock(root.remaining) : ""
          color: root.ink
          font.pixelSize: Math.round(root.ringSize * 0.21)
          font.features: { "tnum": 1 }
        }

        // "breathe in" / "breathe out", each fading in on its turn.
        Item {
          anchors.horizontalCenter: parent.horizontalCenter
          visible: breather.moving
          width: Math.max(inCue.implicitWidth, outCue.implicitWidth)
          height: inCue.implicitHeight

          PlainText {
            id: inCue
            anchors.centerIn: parent
            text: root.words ? root.words.t("break.breatheIn") : ""
            color: root.quiet
            font.pixelSize: Style.font.subtitle
            font.letterSpacing: Style.spaceReal(1.5)
            opacity: breather.inhaling ? 1 : 0
            Behavior on opacity { NumberAnimation { duration: Style.duration(250); easing.type: Easing.OutCubic } }
          }

          PlainText {
            id: outCue
            anchors.centerIn: parent
            text: root.words ? root.words.t("break.breatheOut") : ""
            color: root.quiet
            font.pixelSize: Style.font.subtitle
            font.letterSpacing: Style.spaceReal(1.5)
            opacity: breather.inhaling ? 0 : 1
            Behavior on opacity { NumberAnimation { duration: Style.duration(250); easing.type: Easing.OutCubic } }
          }
        }
      }
    }

    PlainText {
      anchors.horizontalCenter: parent.horizontalCenter
      visible: text !== ""
      width: Math.min(implicitWidth, parent.width)
      horizontalAlignment: Text.AlignHCenter
      text: root.nextLine
      color: root.quiet
      font.pixelSize: Style.font.body
      topPadding: -Style.space(10)
    }

    // One thing to do with the break. A new one fades over the old.
    Item {
      id: ideaBlock
      anchors.horizontalCenter: parent.horizontalCenter
      width: parent.width
      height: ideaColumn.implicitHeight

      property var shownIdea: root.idea
      Connections {
        target: root
        function onIdeaChanged() {
          if (ideaBlock.shownIdea && root.idea && ideaBlock.shownIdea.key === root.idea.key) return
          swap.restart()
        }
      }
      SequentialAnimation {
        id: swap
        NumberAnimation { target: ideaColumn; property: "opacity"; to: 0; duration: Style.duration(120); easing.type: Easing.OutCubic }
        ScriptAction { script: ideaBlock.shownIdea = root.idea }
        NumberAnimation { target: ideaColumn; property: "opacity"; to: 1; duration: Style.duration(180); easing.type: Easing.OutCubic }
      }

      Column {
        id: ideaColumn
        width: parent.width
        spacing: Style.space(8)

        PlainText {
          anchors.horizontalCenter: parent.horizontalCenter
          text: ideaBlock.shownIdea && ideaBlock.shownIdea.icon ? ideaBlock.shownIdea.icon : ""
          color: root.accent
          font.pixelSize: Math.round(Style.font.display * 1.35)
        }

        PlainText {
          width: parent.width
          horizontalAlignment: Text.AlignHCenter
          wrapMode: Text.WordWrap
          maximumLineCount: 2
          text: root.words ? root.words.t("tip." + ideaBlock.shownIdea.key + ".title") : ""
          color: root.ink
          font.pixelSize: Style.font.heading + Style.space(4)
          font.bold: true
        }

        PlainText {
          width: parent.width
          horizontalAlignment: Text.AlignHCenter
          wrapMode: Text.WordWrap
          maximumLineCount: 3
          text: root.words ? root.words.t("tip." + ideaBlock.shownIdea.key + ".body") : ""
          color: root.quiet
          font.pixelSize: Style.font.subtitle
        }

        PlainText {
          anchors.horizontalCenter: parent.horizontalCenter
          topPadding: Style.space(2)
          text: root.words ? root.words.t("break.another") : ""
          color: anotherMouse.containsMouse ? root.ink : Util.alpha(root.ink, 0.42)
          font.pixelSize: Style.font.caption
          font.underline: anotherMouse.containsMouse

          MouseArea {
            id: anotherMouse
            anchors.fill: parent
            anchors.margins: -Style.space(4)
            hoverEnabled: true
            cursorShape: Qt.PointingHandCursor
            onClicked: root.anotherRequested()
          }
        }
      }
    }

    Column {
      anchors.horizontalCenter: parent.horizontalCenter
      spacing: Style.space(12)

      Row {
        anchors.horizontalCenter: parent.horizontalCenter
        spacing: Style.space(10)

        Button {
          text: root.words ? root.words.t("break.skip") : ""
          iconText: "\u{F04AD}"
          foreground: root.ink
          bordered: true
          horizontalPadding: Style.space(16)
          verticalPadding: Style.space(8)
          onClicked: root.skipRequested()
        }

        Button {
          text: root.words ? root.words.t("break.hide") : ""
          iconText: "\u{F0209}"
          foreground: root.ink
          horizontalPadding: Style.space(16)
          verticalPadding: Style.space(8)
          onClicked: root.hideRequested()
        }
      }

      PlainText {
        anchors.horizontalCenter: parent.horizontalCenter
        visible: root.todayLine !== ""
        text: root.todayLine
        color: root.quiet
        font.pixelSize: Style.font.bodySmall
      }

      PlainText {
        anchors.horizontalCenter: parent.horizontalCenter
        visible: root.primary
        text: root.words ? root.words.t("break.hint") : ""
        color: Util.alpha(root.ink, 0.42)
        font.pixelSize: Style.font.caption
      }
    }
  }
}
