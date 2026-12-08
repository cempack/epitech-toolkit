import QtQuick
import qs.Commons
import qs.Commons as Commons
import qs.Ui

// A row of equal buttons from a list of {command, icon, label, primary}.
// The primary one carries the selected fill so the likely next press reads
// first.
Row {
  id: root

  property var actions: []
  property bool enabledAll: true
  signal triggered(string command)

  spacing: Style.space(6)

  Repeater {
    model: root.actions.length

    Button {
      id: actionButton
      required property int index
      readonly property var info: index < root.actions.length ? root.actions[index] : ({})
      width: Math.floor((root.width - root.spacing * (root.actions.length - 1)) / Math.max(1, root.actions.length))
      text: info.label || ""
      iconText: info.icon || ""
      foreground: Commons.Color.popups.text
      fontSize: Style.font.bodySmall
      iconSize: Style.font.body
      horizontalPadding: Style.space(8)
      bordered: true
      active: info.primary === true
      enabled: root.enabledAll
      opacity: enabled ? 1 : 0.5
      onClicked: root.triggered(info.command)
    }
  }
}
