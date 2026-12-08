import QtQuick
import qs.Commons

// The widget's mark. Off: a plain glyph. In a session: a thin arc around a
// small glyph, filling as the focus runs, draining as a break runs, held
// still (and dimmed by the widget) while paused or away.
Item {
  id: root

  property string glyph: ""
  property bool ringed: false
  property real fraction: 0
  property color ink: "white"
  property string fontFamily: Style.font.family
  property real glyphSize: Style.bar.iconFont

  implicitWidth: ringed ? Math.round(Style.bar.iconSize * 1.6) : Style.bar.iconSize + Style.space(2)
  implicitHeight: implicitWidth

  Ring {
    visible: root.ringed
    anchors.fill: parent
    lineWidth: Math.max(1.25, Style.spaceReal(1.5))
    fraction: root.fraction
    color: root.ink
    trackColor: Util.alpha(root.ink, 0.22)
  }

  Text {
    textFormat: Text.PlainText
    anchors.centerIn: parent
    text: root.glyph
    color: root.ink
    font.family: root.fontFamily
    font.pixelSize: root.ringed ? Math.round(root.glyphSize * 0.72) : root.glyphSize
  }
}
