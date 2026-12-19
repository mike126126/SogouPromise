#!/usr/bin/env bash
set -Eeuo pipefail
HERE="$(cd "$(dirname "$0")" && pwd)"
ADB="${ADB:-$HOME/Downloads/platform-tools/adb}"
[ -x "$ADB" ]
SERIAL="${1:-}"
[[ "$SERIAL" =~ ^[A-Za-z0-9._:-]+$ ]] || { echo "Usage: $0 ADB_SERIAL"; exit 1; }
adb(){ "$ADB" -s "$SERIAL" "$@"; }
remote(){ adb shell -n "su -c '$1'"; }
OEM=com.sogou.iot.dolphin.launcher
D=/data/local/sogoupromise-agent-v16
M=/data/adb/modules/sogoupromise_agent_poc
B=/data/local/sogoupromise-agent-v16-bin
T=$(mktemp -d)
trap 'rm -rf "$T"' EXIT
(cd "$HERE" && shasum -a 256 -c SHA256SUMS)
grep -Fx 'Signer #1 certificate SHA-256 digest: d07c48475da476bc5b3c5b5593f8b6855ef6e29d5d393a62ff9aa8731ed091f2' "$HERE/SIGNER.txt"
[[ "$(adb shell -n getprop ro.build.version.sdk | tr -d '\r')" == 27 ]]
adb shell -n getprop ro.product.cpu.abilist | grep -F arm64-v8a
adb shell -n pm path "$OEM" | grep -q '^package:'
remote "test -f $M/module.prop && test ! -e $M/disable && test ! -e $M/remove && test ! -e /data/adb/modules_update/sogoupromise_agent_poc"
check_idle(){
 adb shell -T "su -c 'sh -s'" <<'DEVICE'
set -e
count=0
for f in /proc/asound/card*/pcm*c/sub*/status; do
 test -f "$f" || continue
 test "$(head -n 1 "$f")" = closed || exit 1
 count=$((count+1))
done
test "$count" -ge 9
DEVICE
}
check_idle
remote "$B status" >"$T/old.json"
remote "$B pair_status" >"$T/pair.json"
remote "$B sync_auto_status" >"$T/auto.json"
python3 - "$T" <<'PY'
import json,sys,pathlib
p=pathlib.Path(sys.argv[1])
s,b,a=(json.loads((p/x).read_text()) for x in ('old.json','pair.json','auto.json'))
assert s['version']=='0.19.3-poc' and s['uid']==65534
assert b['pair']['bound'] and b['pair']['state']=='bound'
assert a['sync']['phase'] in ('enabled','disabled')
print("PASS: existing E2 Agent and binding verified")
PY
adb shell -n dumpsys package org.sogoupromise.asrpoc | grep -E 'versionName=0\.19\.([3-9]|1[0-2])-poc'
OLDAPK="$(adb shell -n pm path org.sogoupromise.asrpoc | tr -d '\r' | sed -n 's/^package://p' | head -n1)"
[[ "$OLDAPK" =~ ^/data/app/[a-zA-Z0-9._/+=-]+/base\.apk$ ]]
echo "Stop recording; do not create new recordings during this upgrade."
read -r -p "Confirm installation while idle (type YES): " yes
[ "$yes" = YES ]
check_idle
STAMP=$(date +%Y%m%d-%H%M%S)
BACKUP=/data/adb/sogoupromise-migration-backup-$STAMP
remote "umask 077; mkdir $BACKUP && cp -R $M $BACKUP/module && cp $OLDAPK $BACKUP/previous-probe.apk && chmod 600 $BACKUP/previous-probe.apk"
echo "Previous module and APK backup: $BACKUP"
STAGE=/data/local/tmp/sogoupromise-migration-$$.zip
adb push "$HERE/SogouPromise-Agent-Magisk.zip" "$STAGE"
remote "magisk --install-module $STAGE"
remote "rm -f $STAGE"
adb install -r "$HERE/SogouPromise-ASR-Probe.apk"
adb shell -n dumpsys package org.sogoupromise.asrpoc | grep -F 'versionName=0.19.12-poc'
check_idle
adb reboot
adb wait-for-device
for i in $(seq 1 120); do
 [[ "$(adb shell -n getprop sys.boot_completed 2>/dev/null | tr -d '\r' || true)" == 1 ]] && break
 sleep 2
done
[[ "$(adb shell -n getprop sys.boot_completed | tr -d '\r')" == 1 ]]
for i in $(seq 1 60); do
 if remote "$B status" >"$T/new.json" 2>/dev/null; then break; fi
 sleep 2
done
remote "grep -Fx version=0.19.12-poc $M/module.prop"
remote "$B pair_status" >"$T/newpair.json"
remote "$B sync_auto_status" >"$T/newauto.json"
python3 - "$T" <<'PY'
import json,sys,pathlib
p=pathlib.Path(sys.argv[1])
old,new,b,c,a,z=(json.loads((p/x).read_text()) for x in ('old.json','new.json','pair.json','newpair.json','auto.json','newauto.json'))
assert new['version']=='0.19.3-poc' and new['uid']==65534
assert old['config']==new['config']
assert old.get('recordings',[])==new.get('recordings',[]) and old.get('tasks',[])==new.get('tasks',[])
assert b['pair']['device_id']==c['pair']['device_id'] and b['pair']['server_origin']==c['pair']['server_origin'] and c['pair']['bound']
assert a['sync']['phase']==z['sync']['phase']
print("PASS: identity, binding, ledger and automatic sync setting preserved")
PY
adb shell -n input keyevent 224
adb shell -n am start -n "$OEM/com.sogou.iot.b1pro.launcher.Launcher"
echo "Open multi-device sync settings and choose 迁移服务器; do not unbind."
