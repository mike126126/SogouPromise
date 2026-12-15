#!/system/bin/sh
MODDIR=${0%/*}
[ "$MODDIR" = /data/adb/modules/sogoupromise_agent_poc ] || exit 1
[ ! -e "$MODDIR/disable" ] && [ ! -e "$MODDIR/remove" ] || exit 0
(
  umask 077
  i=0
  while [ "$(getprop sys.boot_completed)" != 1 ]; do
    i=$((i+1))
    [ "$i" -lt 120 ] || exit 1
    sleep 2
  done
  [ ! -e "$MODDIR/disable" ] && [ ! -e "$MODDIR/remove" ] || exit 0
  exec nice -n 10 "$MODDIR/bin/sogoupromise-agent" supervise "$MODDIR"
) </dev/null >"$MODDIR/agent.log" 2>&1 &
exit 0
