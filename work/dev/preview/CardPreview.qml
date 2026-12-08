import QtQuick
import qs.Commons
import qs.Commons as Commons
import qs.Ui
import "../../epitech.work"

// The card as PopupCard draws it, without a bar to hang from.
Item {
  id: root
  property string statePath: ""
  property string clockOverride: ""
  property string configPath: ""

  readonly property int pad: Style.spacing.popupPadding
  readonly property var spec: Border.localOrSurfaceSpec("popups", "border", Commons.Color.popups.border, Commons.Color.popups.border, Math.max(1, Style.space(2)))
  width: Style.space(312)
  height: card.implicitHeight + pad * 2 + Border.top(spec) + Border.bottom(spec)

  WorkState {
    id: work
    statePathOverride: root.statePath
    configPathOverride: root.configPath
    clockOverride: root.clockOverride
  }
  Words { id: words }

  BorderSurface {
    id: surface
    anchors.fill: parent
    color: Commons.Color.popups.background
    borderSpec: root.spec
    padding: root.pad
    radius: Style.cornerRadius

    Item {
      anchors.fill: parent
      anchors.topMargin: surface.contentTopInset
      anchors.rightMargin: surface.contentRightInset
      anchors.bottomMargin: surface.contentBottomInset
      anchors.leftMargin: surface.contentLeftInset
      LayoutMirroring.enabled: Commons.I18n.rightToLeft
      LayoutMirroring.childrenInherit: true

      WorkCard {
        id: card
        width: parent.width
        work: work
        words: words
      }
    }
  }
}
