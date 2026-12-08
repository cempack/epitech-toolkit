#!/bin/bash
# Render the card or one screen of the break overlay for a sample state, the
# way `omarchy agent look plugin` renders the bar widget (which can't show
# popups or overlays).
#
#   dev/preview.sh card  <sample> [--lang fr] [--now RFC3339] [--set prop=value]... [--out file.png]
#   dev/preview.sh break <sample> [--lang fr] [--now RFC3339] [--set prop=value]... [--out file.png]
#   dev/preview.sh bar   <sample> [--now RFC3339] [--out file.png]   (wraps omarchy agent look plugin)
#
# The samples are written around 2026-12-08T16:20:00+01:00, the default --now.
# --lang renders in another Omarchy language without changing the user's.
set -uo pipefail

here=$(cd "$(dirname "$0")" && pwd)
plugin=$(cd "$here/../epitech.work" && pwd)
what=${1:-}; sample=${2:-}
[[ $what =~ ^(card|break|bar)$ && -n $sample ]] || { sed -n '2,12p' "$0"; exit 2; }
shift 2
now="2026-12-08T16:20:00+01:00"
lang=""
out=""
sets="{}"
while (( $# )); do
  case $1 in
    --now) now=$2; shift 2 ;;
    --lang) lang=$2; shift 2 ;;
    --out) out=$2; shift 2 ;;
    --set) sets=$(jq -c --arg k "${2%%=*}" --arg v "${2#*=}" '. + {($k): ($v | try fromjson catch $v)}' <<<"$sets"); shift 2 ;;
    *) echo "unknown option $1" >&2; exit 2 ;;
  esac
done
state="$here/samples/$sample.json"
[[ -f $state ]] || { echo "no sample $sample" >&2; exit 1; }
[[ -n $out ]] || out="${TMPDIR:-/tmp}/epitech-work-$what-$sample${lang:+-$lang}.png"

if [[ $what == bar ]]; then
  exec omarchy agent look plugin "$plugin" --set "statePath=$state" --set "clockOverride=$now" --out "$out"
fi

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
mkdir -p "$work/config"
for item in "$OMARCHY_PATH"/shell/*; do
  [[ $(basename "$item") == "shell.qml" ]] || ln -s "$item" "$work/config/$(basename "$item")"
done

# Another language: a config home that is the user's, but for the language file.
xdg_config="${XDG_CONFIG_HOME:-$HOME/.config}"
if [[ -n $lang ]]; then
  mkdir -p "$work/xdg/omarchy"
  for item in "$xdg_config"/*; do [[ $(basename "$item") == omarchy ]] || ln -s "$item" "$work/xdg/$(basename "$item")"; done
  for item in "$xdg_config"/omarchy/*; do [[ $(basename "$item") == language ]] || ln -s "$item" "$work/xdg/omarchy/$(basename "$item")"; done
  echo "$lang" >"$work/xdg/omarchy/language"
  xdg_config="$work/xdg"
fi

if [[ $what == card ]]; then source_file="$here/preview/CardPreview.qml"; else source_file="$here/preview/BreakPreview.qml"; fi
props=$(jq -c --arg s "$state" --arg n "$now" '. + {statePath: $s, clockOverride: $n}' <<<"$sets")

cat >"$work/config/shell.qml" <<QML
import QtQuick
import Quickshell
import qs.Commons

ShellRoot {
  id: root
  property var view
  property int step: 0

  FloatingWindow {
    implicitWidth: 1600
    implicitHeight: 1000
    color: "transparent"
    Item { id: host; width: 1600; height: 1000 }
  }

  Timer {
    interval: 600
    repeat: true
    running: true
    onTriggered: {
      if (root.step === 0) {
        var component = Qt.createComponent("file://$source_file")
        if (component.status !== Component.Ready) {
          console.log("PREVIEW_ERROR " + component.errorString())
          Qt.quit()
          return
        }
        root.view = component.createObject(host, $props)
        if (!root.view) { console.log("PREVIEW_ERROR " + component.errorString()); Qt.quit(); return }
      } else if (root.step === 2) {
        var scale = "$what" === "card" ? 2 : 1
        root.view.grabToImage(function(result) {
          result.saveToFile("$work/shot.png")
          console.log("PREVIEW_SAVED " + Math.round(root.view.width) + "x" + Math.round(root.view.height))
          Qt.quit()
        }, Qt.size(root.view.width * scale, root.view.height * scale))
      }
      root.step++
    }
  }
}
QML

XDG_CONFIG_HOME="$xdg_config" QT_QPA_PLATFORM=offscreen QT_QPA_PLATFORMTHEME= QT_STYLE_OVERRIDE= \
  timeout 25 quickshell -p "$work/config" --no-color >"$work/log" 2>&1 </dev/null
problems=$(grep -E "WARN|ERROR|PREVIEW_ERROR" "$work/log" | grep -v "PREVIEW_SAVED" | sed -E 's/^ *(WARN|ERROR|DEBUG)[^:]*: //' | sort -u | head -30)
if [[ ! -s $work/shot.png ]]; then
  echo "nothing rendered" >&2
  [[ -n $problems ]] && echo "$problems" >&2
  tail -20 "$work/log" >&2
  exit 1
fi
cp "$work/shot.png" "$out"
echo "screenshot: $out"
[[ -n $problems ]] && { echo "problems:"; echo "$problems"; }
exit 0
