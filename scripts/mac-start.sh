#!/bin/bash
# koligilo on the Mac (TASK-15): one process -- server for readers + panel.
#   bash ~/build/koligilo/start.sh
# Data from the former `koligilo serve --data ~/build/koligilo/dane` keeps being used
# (same format), so paired readers sync unchanged.
set -e
B=~/build/koligilo
CFG="$HOME/Library/Application Support/koligilo/config.json"
pkill -f "$B/koligilo" 2>/dev/null || true
sleep 0.5
# The old script wrote the local server (http://IP:7210) into config.json as an
# "external" one. That server is now built in -- we switch to computer mode.
# A configuration pointing to a real own server (e.g. https://...) is left alone.
if [ -f "$CFG" ] && grep -Eq '"server": *"http://[^"/]*:7210"' "$CFG"; then
  (umask 077; echo '{"mode":"local","chosen":true,"server":"","admin_token":""}' > "$CFG")
fi
nohup $B/koligilo --data $B/dane > $B/koligilo.log 2>&1 &
for _ in $(seq 60); do curl -sf -H 'X-Koligilo: 1' http://127.0.0.1:47471/api/local/config && break; sleep 0.5; done
echo
