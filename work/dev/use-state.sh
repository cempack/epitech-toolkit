#!/bin/bash
# Put a sample state.json where the plugin will read it, without touching the
# real one.
#
#   dev/use-state.sh <sample> [--live] [--dir DIR]
#
# Copies samples/<sample>.json to DIR/epitech/work/state.json, DIR being a
# temporary XDG_STATE_HOME (default: ${TMPDIR:-/tmp}/epitech-work-dev).
# The samples are written around 2026-12-08T16:20:00+01:00; --live shifts
# every timestamp (and the dates) so that moment becomes now, so a countdown
# runs live. Prints the state.json path and the env line to use it:
#
#   EPITECH_WORK_STATE=…/state.json   (the plugin reads this variable)
#   XDG_STATE_HOME=…                  (what the CLI would read)
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
sample=${1:-}
[[ -n $sample ]] || { echo "usage: $0 <sample> [--live] [--dir DIR]"; ls "$here/samples" | sed 's/\.json$//' | sed 's/^/  /'; exit 2; }
shift
live=false
dir="${TMPDIR:-/tmp}/epitech-work-dev"
while (( $# )); do
  case $1 in
    --live) live=true; shift ;;
    --dir) dir=${2:?--dir needs a directory}; shift 2 ;;
    *) echo "unknown option $1" >&2; exit 2 ;;
  esac
done
src="$here/samples/$sample.json"
[[ -f $src ]] || { echo "no sample $sample" >&2; exit 1; }

target="$dir/epitech/work/state.json"
mkdir -p "$(dirname "$target")"
tmp=$(mktemp "$(dirname "$target")/.state.XXXXXX")
if [[ $live == true ]]; then
  python3 - "$src" >"$tmp" <<'PY'
import json, re, sys
from datetime import datetime, timedelta, date
anchor = datetime.fromisoformat("2026-12-08T16:20:00+01:00")
now = datetime.now().astimezone().replace(microsecond=0)
delta = now - anchor
days = (now.date() - anchor.date()).days
ts = re.compile(r"^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}([+-]\d{2}:\d{2}|Z)$")
ds = re.compile(r"^\d{4}-\d{2}-\d{2}$")
def walk(v):
    if isinstance(v, dict): return {k: walk(x) for k, x in v.items()}
    if isinstance(v, list): return [walk(x) for x in v]
    if isinstance(v, str) and ts.match(v):
        return (datetime.fromisoformat(v.replace("Z", "+00:00")) + delta).astimezone().isoformat(timespec="seconds")
    if isinstance(v, str) and ds.match(v):
        return (date.fromisoformat(v) + timedelta(days=days)).isoformat()
    return v
try:
    data = json.load(open(sys.argv[1]))
    json.dump(walk(data), sys.stdout, indent=2, ensure_ascii=False)
except json.JSONDecodeError:
    sys.stdout.write(open(sys.argv[1]).read())
PY
else
  cat "$src" >"$tmp"
fi
# Atomic, as the CLI writes it.
mv -f "$tmp" "$target"
echo "$target"
echo "EPITECH_WORK_STATE=$target XDG_STATE_HOME=$dir"
