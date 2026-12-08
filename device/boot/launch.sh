#!/bin/sh
# E1_RUNTIME_V11
UI=/userdata/e1-ui-preview-v11
ENTRY=/userdata/system/SogouE1
fallback(){
 if [ -f "$ENTRY" ] && [ ! -L "$ENTRY" ] && [ "$(head -n 2 "$ENTRY" | tail -n 1)" = '# E1_RUNTIME_V11' ] && [ -d "$UI" ] && [ ! -L "$UI" ]; then
  D=$(mktemp -d "$UI/fallback.XXXXXX") && mv "$ENTRY" "$D/launcher.sh" && sync
 fi
 exec /usr/bin/SogouE1
}
[ -d "$UI" ] && [ ! -L "$UI" ] && [ -x "$UI/SogouE1" ] && [ -x "$UI/supervise.sh" ] && [ -x "$UI/e1-agent" ] || fallback
BOOT=$(cat /proc/sys/kernel/random/boot_id 2>/dev/null) || fallback
case "$BOOT" in ''|*[!0-9a-f-]*) fallback;; esac
[ "${#BOOT}" -eq 36 ] || fallback
STATE="$UI/last-boot"
[ ! -L "$STATE" ] && [ ! -d "$STATE" ] || fallback
if [ -f "$STATE" ] && [ "$(cat "$STATE")" = "$BOOT" ]; then fallback; fi
umask 077
TMP=$(mktemp "$UI/.boot.XXXXXX") || fallback
printf '%s\n' "$BOOT" > "$TMP" && mv "$TMP" "$STATE" && sync || fallback
"$UI/supervise.sh" "$$" </dev/null >/dev/null 2>&1 &
if [ -x "$UI/e1-time-helper" ]; then "$UI/e1-time-helper" "$$" </dev/null >/dev/null 2>&1 & fi
exec "$UI/SogouE1"
