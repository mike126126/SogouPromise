#!/bin/bash
# Sogou E1 Runtime ClockFix: update only the already installed private UI v11
# Agent and its panel. Preserve all original recordings, pairing, live queue,
# firmware, launcher, Mac server, cert and port.
set -euo pipefail
umask 077
ADB="$HOME/Downloads/platform-tools/adb"
SERIAL=${E1_SERIAL:-}
ROOT="$HOME/Downloads/Sogou-E1-Work"
UI=/userdata/e1-ui-preview-v11
ENTRY=/userdata/system/SogouE1
CACHE="$ROOT/FixedLAN/runtime-v11"
OEM_SHA=__OEM_SHA__
UI_SHA=__UI_SHA__
LAUNCH_SHA=__LAUNCH_SHA__
SUP_SHA=__SUP_SHA__
OLD_PANEL_SHA=__OLD_PANEL_SHA__
NEW_PANEL_SHA=__NEW_PANEL_SHA__
SOURCE_SHA=__SOURCE_SHA__
die(){ printf '\nERROR: %s\nKeep the original server terminal open. No changes to original recording files, binding or system partitions.\n' "$*" >&2; exit 1; }
sha(){ shasum -a 256 "$1" | awk '{print $1}'; }
adb_safe(){ "$ADB" -s "$SERIAL" "$@" </dev/null; }
remote(){ adb_safe shell "$1" | tr -d '\r'; }
rsha(){ remote "sha256sum '$1'" | awk 'NR==1{print $1}'; }
expect(){ local result; result=$(remote "$1") || die "ADB read or update failed"; [ "$result" = "$2" ] || die "$3 (got $result)"; }
[ "$(uname -s)" = Darwin ] || die "Run on the Mac."
[ "$#" = 0 ] || die "No arguments required."
[[ "$SERIAL" =~ ^[A-Za-z0-9._:-]+$ ]] || die "Set E1_SERIAL to the selected USB device serial."
[ -x "$ADB" ] || die "ADB not found."
"$ADB" devices -l </dev/null
[ "$(adb_safe get-state | tr -d '\r')" = device ] || die "Connect E1 via USB."
expect 'id -u' 0 "ADB is not root"
expect 'uname -m' aarch64 "Unexpected architecture"
expect "if [ -d '$UI' ] && [ ! -L '$UI' ] && [ -f '$ENTRY' ] && [ ! -L '$ENTRY' ];then echo OK;else echo REFUSED;fi" OK "Runtime UI or boot launcher missing"
for f in SogouE1 e1-agent CloudPanel.qml supervise.sh; do
 expect "if [ -f '$UI/$f' ] && [ ! -L '$UI/$f' ];then echo OK;else echo REFUSED;fi" OK "Unsafe installed runtime file"
done
[ "$(rsha /usr/bin/SogouE1)" = "$OEM_SHA" ] || die "OEM firmware mismatch"
[ "$(rsha "$UI/SogouE1")" = "$UI_SHA" ] || die "UI binary mismatch"
[ "$(rsha "$ENTRY")" = "$LAUNCH_SHA" ] || die "Unknown startup launcher"
[ "$(rsha "$UI/supervise.sh")" = "$SUP_SHA" ] || die "Unknown supervisor"
[ -f "$CACHE/build.path" ] && [ ! -L "$CACHE/build.path" ] || die "Previous Mac runtime build missing"
OLD_BUILD=$(cat "$CACHE/build.path")
case "$OLD_BUILD" in "$ROOT"/Runs/Sogou-E1-Runtime-01.*) ;; *) die "Unexpected cached build location";; esac
[ -d "$OLD_BUILD" ] && [ ! -L "$OLD_BUILD" ] && [ -f "$OLD_BUILD/e1-agent" ] && [ ! -L "$OLD_BUILD/e1-agent" ] || die "Original Mac agent build missing"
OLD_AGENT_SHA=$(sha "$OLD_BUILD/e1-agent")
BOOT=$(remote 'cat /proc/sys/kernel/random/boot_id')
[[ "$BOOT" =~ ^[0-9a-f-]{36}$ ]] || die "Boot ID unavailable"
echo "===== Verified existing Runtime 01 installation ====="
GO_BIN=$(command -v go || true)
[ -n "$GO_BIN" ] && "$GO_BIN" version | grep -Eq '^go version go[0-9]' || die "Real Go compiler required"
[ -d "$ROOT/Runs" ] && [ ! -L "$ROOT/Runs" ] || die "Runs directory missing"
WORK=$(mktemp -d "$ROOT/Runs/Sogou-E1-Runtime-ClockFix.XXXXXX")
/usr/bin/base64 -D >"$WORK/source.tar.gz" <<'__SOURCE__'
__ARCHIVE__
__SOURCE__
[ "$(sha "$WORK/source.tar.gz")" = "$SOURCE_SHA" ] || die "Source archive digest mismatch"
tar -xzf "$WORK/source.tar.gz" -C "$WORK"
[ "$(sha "$WORK/CloudPanel.qml")" = "$NEW_PANEL_SHA" ] || die "Panel digest mismatch"
echo "===== Actual Go tests (including clock rollback regression) ====="
(cd "$WORK/agent" && env GOTOOLCHAIN=local GOSUMDB=sum.golang.org CGO_ENABLED=0 "$GO_BIN" mod tidy)
(cd "$WORK/agent" && env GOTOOLCHAIN=local CGO_ENABLED=0 "$GO_BIN" mod verify)
(cd "$WORK/agent" && env GOTOOLCHAIN=local CGO_ENABLED=0 "$GO_BIN" test -v -count=1 ./...)
echo "===== Build E1 ARM64 Agent only; server remains running ====="
(cd "$WORK/agent" && env GOTOOLCHAIN=local CGO_ENABLED=0 GOOS=linux GOARCH=arm64 "$GO_BIN" build -trimpath -ldflags="-s -w -buildid=" -o "$WORK/e1-agent" .)
file "$WORK/e1-agent" | grep -E 'ELF 64-bit.*(ARM aarch64|ARM64)' || die "Unexpected agent architecture"
NEW_AGENT_SHA=$(sha "$WORK/e1-agent")
[ "$(remote 'cat /proc/sys/kernel/random/boot_id')" = "$BOOT" ] || die "Device rebooted during build"
CUR_AGENT=$(rsha "$UI/e1-agent");CUR_PANEL=$(rsha "$UI/CloudPanel.qml")
case "$CUR_AGENT" in "$OLD_AGENT_SHA"|"$NEW_AGENT_SHA") ;; *) die "Installed agent differs from both verified builds";; esac
case "$CUR_PANEL" in "$OLD_PANEL_SHA"|"$NEW_PANEL_SHA") ;; *) die "Installed panel differs from both verified versions";; esac
if [ "$CUR_AGENT" = "$NEW_AGENT_SHA" ] && [ "$CUR_PANEL" = "$NEW_PANEL_SHA" ];then
 echo "READY: ClockFix already installed. If not yet restarted, unplug USB and restart E1 normally."
 exit 0
fi
expect "if [ \"\$(df -k /userdata | awk 'END{print \$4}')\" -ge 32768 ];then echo OK;else echo REFUSED;fi" OK "Insufficient userdata free space"
STAGE=$(remote "umask 077;mktemp -d '$UI/clockfix-stage.XXXXXX'")
[[ "$STAGE" =~ ^/userdata/e1-ui-preview-v11/clockfix-stage\.[A-Za-z0-9]+$ ]] || die "Stage path refused"
for f in e1-agent CloudPanel.qml;do
 adb_safe push "$WORK/$f" "$STAGE/$f"
 [ "$(rsha "$STAGE/$f")" = "$(sha "$WORK/$f")" ] || die "Transfer digest mismatch: $f"
done
expect "chmod 700 '$STAGE/e1-agent' '$STAGE/CloudPanel.qml' && '$STAGE/e1-agent' -version" "0.10.1-runtime-clockfix" "Staged Agent could not run"
# Keep prior executable and QML in an independent private directory; no queue
# reset, no server shutdown and no live process kill. Refresh on next power-on.
BACKUP=$(remote "umask 077;mktemp -d '$UI/clockfix-backup.XXXXXX'")
[[ "$BACKUP" =~ ^/userdata/e1-ui-preview-v11/clockfix-backup\.[A-Za-z0-9]+$ ]] || die "Backup path refused"
expect "set -e
[ \"\$(cat /proc/sys/kernel/random/boot_id)\" = '$BOOT' ]
[ \"\$(sha256sum '$ENTRY' | awk '{print \$1}')\" = '$LAUNCH_SHA' ]
for f in e1-agent CloudPanel.qml; do [ -f '$UI/'\"\$f\" ] && [ ! -L '$UI/'\"\$f\" ] && [ -f '$STAGE/'\"\$f\" ] && [ ! -L '$STAGE/'\"\$f\" ];done
[ \"\$(sha256sum '$UI/e1-agent' | awk '{print \$1}')\" = '$CUR_AGENT' ]
[ \"\$(sha256sum '$UI/CloudPanel.qml' | awk '{print \$1}')\" = '$CUR_PANEL' ]
cp -p '$UI/e1-agent' '$BACKUP/e1-agent'
cp -p '$UI/CloudPanel.qml' '$BACKUP/CloudPanel.qml'
[ \"\$(sha256sum '$BACKUP/e1-agent' | awk '{print \$1}')\" = '$CUR_AGENT' ]
[ \"\$(sha256sum '$BACKUP/CloudPanel.qml' | awk '{print \$1}')\" = '$CUR_PANEL' ]
sync
mv '$STAGE/CloudPanel.qml' '$UI/CloudPanel.qml'
if ! mv '$STAGE/e1-agent' '$UI/e1-agent';then
 cp -p '$BACKUP/CloudPanel.qml' '$STAGE/CloudPanel.qml' && mv '$STAGE/CloudPanel.qml' '$UI/CloudPanel.qml'
 sync;exit 1
fi
sync
echo OK" OK "Atomic file update failed; original backup retained"
[ "$(rsha "$UI/e1-agent")" = "$NEW_AGENT_SHA" ] || die "Installed Agent verification failed"
[ "$(rsha "$UI/CloudPanel.qml")" = "$NEW_PANEL_SHA" ] || die "Installed panel verification failed"
echo "PASS: Agent and sync panel updated, original runtime backup retained."
echo "READY: unplug USB and restart E1 normally. Keep existing Mac HTTPS terminal running."
echo "Do not record again or enable history: existing post-baseline rows should resume automatically."
echo "Evidence: $WORK"
