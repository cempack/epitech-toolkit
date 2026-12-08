import QtQuick
import QtQuick.Shapes

// A progress ring: a faint full track and an arc from twelve o'clock,
// clockwise, for `fraction` of the way round. Mirrors for right-to-left.
Item {
  id: root

  property real fraction: 0
  property color color: "white"
  property color trackColor: "transparent"
  property real lineWidth: 2

  readonly property real radius: Math.max(0, (Math.min(width, height) - lineWidth) / 2)
  readonly property real sweep: 360 * Math.max(0, Math.min(1, fraction)) * (LayoutMirroring.enabled ? -1 : 1)

  Shape {
    anchors.fill: parent
    preferredRendererType: Shape.CurveRenderer

    ShapePath {
      strokeColor: root.trackColor
      strokeWidth: root.lineWidth
      fillColor: "transparent"
      PathAngleArc {
        centerX: root.width / 2
        centerY: root.height / 2
        radiusX: root.radius
        radiusY: root.radius
        startAngle: 0
        sweepAngle: 360
      }
    }

    ShapePath {
      strokeColor: root.fraction > 0 ? root.color : "transparent"
      strokeWidth: root.lineWidth
      fillColor: "transparent"
      capStyle: root.fraction >= 1 ? ShapePath.FlatCap : ShapePath.RoundCap
      PathAngleArc {
        centerX: root.width / 2
        centerY: root.height / 2
        radiusX: root.radius
        radiusY: root.radius
        startAngle: -90
        sweepAngle: root.sweep
      }
    }
  }
}
