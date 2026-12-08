import QtQuick
import qs.Commons
import qs.Commons as Commons

// Every string the plugin draws goes through here: plain text always, so a
// project named like markup stays a name.
Text {
  textFormat: Text.PlainText
  color: Commons.Color.popups.text
  font.family: Style.font.family
  font.pixelSize: Style.font.body
  elide: Text.ElideRight
}
