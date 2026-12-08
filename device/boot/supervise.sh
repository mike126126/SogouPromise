#!/bin/sh
# Limited manager supervisor: only runs for its exact patched UI process.
UI=/userdata/e1-ui-preview-v11/SogouE1
AGENT=/userdata/e1-ui-preview-v11/e1-agent
STATE=/userdata/e1-managed-preview-v07/state
PARENT=$1
case "$PARENT" in ''|*[!0-9]*) exit 1;; esac
alive(){ [ "$(readlink "/proc/$PARENT/exe" 2>/dev/null)" = "$UI" ]; }
# Wait for wrapper to exec patched UI; never follow OEM or unrelated PIDs.
n=0
while ! alive; do
 [ -d "/proc/$PARENT" ] && [ "$n" -lt 10 ] || exit 0
 n=$((n+1)); sleep 1
done
child=
stop(){
 if [ -n "$child" ] && [ "$(readlink "/proc/$child/exe" 2>/dev/null)" = "$AGENT" ]; then kill -TERM "$child" 2>/dev/null || true; fi
}
trap 'stop; exit 0' TERM INT HUP
attempt=0
while alive && [ "$attempt" -lt 4 ]; do
 attempt=$((attempt+1))
 # Persistent sync; recorder and file guards fail closed.
 TMPDIR=/run GOMAXPROCS=1 GOMEMLIMIT=48MiB nice -n 10 "$AGENT" -managed-preview "$STATE" -managed-sync </dev/null >>/run/e1-runtime-v11.log 2>&1 &
 child=$!
 tick=0
 while kill -0 "$child" 2>/dev/null; do
  if ! alive; then stop; wait "$child" 2>/dev/null || true; exit 0; fi
  # A healthy process for 60 seconds replenishes the retry budget.
  sleep 2; tick=$((tick+1)); if [ "$tick" -ge 30 ]; then attempt=0; fi
  if [ "$(wc -c </run/e1-runtime-v11.log)" -gt 524288 ]; then : >/run/e1-runtime-v11.log; fi
 done
 wait "$child" 2>/dev/null || true; child=
 sleep 3
done
