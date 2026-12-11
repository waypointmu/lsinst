#!/bin/bash
set -euo pipefail

name=${1:-lsinst-wm-ubuntu-openbox}
display=$(docker exec "$name" bash -lc "ps -eo args | sed -n 's/.*Xorg \(:[0-9]*\).*/\1/p' | head -1")
if [ -z "$display" ]; then
  echo "No X display is active yet. Connect with FreeRDP first, then run this again." >&2
  exit 1
fi
docker exec -d -u abc -e DISPLAY="$display" "$name" \
  xterm -title "LSI Demo" -geometry 100x30+40+40 \
  -e bash -lc 'cat /config/lsinst-demo/README 2>/dev/null; exec bash'
echo "Opened an xterm on $display in $name"
