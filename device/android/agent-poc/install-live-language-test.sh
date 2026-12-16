#!/usr/bin/env bash
set -Eeuo pipefail
trap 'echo "FAIL: line $LINENO exit=$?" >&2' ERR
HERE="$(cd "$(dirname "$0")" && pwd)"
ADB="$HOME/Downloads/platform-tools/adb"
OEM=com.sogou.iot.dolphin.launcher
D="/data/user/0/$OEM/files/sogoupromise-asr-poc"
Q="$D/queue-v11"
M="/data/adb/modules/sogoupromise_agent_poc"
B="/data/local/sogoupromise-agent-v16-bin"
T=$(mktemp -d)
trap 'rm -rf "$T"' EXIT
remote(){ "$ADB" shell -n "su -c '$1'"; }
status(){ remote "$B status"; }
check_idle(){
 "$ADB" shell -T "su -c 'sh -s'" <<'DEVICE'
set -e
count=0
for f in /proc/asound/card*/pcm*c/sub*/status; do
 test -f "$f" || continue
 test "$(head -n 1 "$f")" = closed || { echo "Capture busy: $f"; exit 1; }
 count=$((count+1))
done
test "$count" -ge 9
echo "PASS: $count capture channels closed"
DEVICE
 remote "cat $Q/queue-status.json" >"$T/queue.json"
 python3 -c 'import json,sys;q=json.load(open(sys.argv[1]));assert q["status"]=="drained" and q["pending"]==0;print("PASS: ASR queue drained")' "$T/queue.json"
}
[[ -x "$ADB" ]]
"$ADB" get-state
[[ "$("$ADB" shell -n getprop ro.build.version.sdk | tr -d '\r')" == 27 ]]
"$ADB" shell -n getprop ro.product.cpu.abilist | grep -F arm64-v8a
"$ADB" shell -n pm path "$OEM" | grep -q '^package:'
remote "test -f /data/adb/modules/s1_offline_translation/disable"
MODE="${1:-install}"
model_inventory(){
 "$ADB" shell -T "su -c 'sh -s'" <<'DEVICE'
echo '===== E2 local Butterfly model inventory (paths only) ====='
for root in /vendor/etc/sogou/model /sdcard/sogou/model; do
 for f in "$root"/*/model/butterfly/*.awb; do
  if test -f "$f"; then printf '%s\n' "$f"; fi
 done
done
DEVICE
}
if [[ "$MODE" == inspect ]]; then
 model_inventory
 "$ADB" logcat -d -s SogouLiveASR:I '*:S' | grep -E 'LIVE_(HOOKS_INSTALLED|LANGUAGE_CHANGED|LANGUAGE_OBSERVE_ERROR|STATUS_HINT_ACTIVE|SESSION_READY|ENGINE_STARTED|CAPTION_DISPLAYED|ENGINE_RELEASED|SESSION_END|DEFERRED)|SESSION_(TYPE_UNSUPPORTED|READ_ERROR)|OEM_CAPTION_PRESENT' || true
 remote "$B sync_auto_status"
 exit 0
fi
[[ "$MODE" == install ]]
(cd "$HERE" && shasum -a 256 -c SHA256SUMS)
grep -Fx 'Signer #1 certificate SHA-256 digest: d07c48475da476bc5b3c5b5593f8b6855ef6e29d5d393a62ff9aa8731ed091f2' "$HERE/SIGNER.txt"
check_idle
status >"$T/old.json"
remote "$B pair_status" >"$T/old-pair.json"
remote "$B sync_auto_status" >"$T/old-auto.json"
python3 - "$T/old.json" "$T/old-pair.json" "$T/old-auto.json" <<'PY'
import json,sys
s,p,a=[json.load(open(x)) for x in sys.argv[1:]]
assert s['version']=='0.19.3-poc' and s['uid']==65534 and s['config']['engine']=='local'
assert all(t['state'] not in ('pending_local','waiting_cloud') for t in s.get('recordings',[]))
assert p['pair']['state']=='bound' and p['pair']['bound'] and a['sync']['phase']=='enabled'
print('PASS: existing Agent and automatic cloud sync ready')
PY
"$ADB" shell -n dumpsys package org.sogoupromise.asrpoc | grep -F 'versionName=0.19.6-poc'
OLDAPK="$("$ADB" shell -n pm path org.sogoupromise.asrpoc | tr -d '\r' | sed -n 's/^package://p' | head -n 1)"
[[ "$OLDAPK" =~ ^/data/app/[a-zA-Z0-9._/+=-]+/base\.apk$ ]]
STAMP=$(date +%Y%m%d-%H%M%S)
BACKUP="/data/adb/sogoupromise-live-language-v196-backup-$STAMP"
remote "umask 077; mkdir $BACKUP && cp $OLDAPK $BACKUP/previous-probe.apk && chmod 600 $BACKUP/previous-probe.apk"
echo "Previous APK backup: $BACKUP"
# Only update the already signed APK. No Magisk module, Agent state, binding,
# queue or OEM recording is written. Keep the existing LSPosed scope.
check_idle
"$ADB" install -r "$HERE/SogouPromise-ASR-Probe.apk"
"$ADB" shell -n dumpsys package org.sogoupromise.asrpoc | grep -F 'versionName=0.19.7-poc'
remote "rm -f $D/ready-v197.txt $D/agent-v193-handshake.json $D/agent-v193-handshake.json.bak"
"$ADB" reboot
"$ADB" wait-for-device
BOOT=0
for i in $(seq 1 120); do
 if [[ "$("$ADB" shell -n getprop sys.boot_completed 2>/dev/null | tr -d '\r' || true)" == 1 ]]; then BOOT=1;break;fi
 sleep 2
done
[[ "$BOOT" == 1 ]]
"$ADB" shell -n input keyevent 224
"$ADB" shell -n am start -n "$OEM/com.sogou.iot.b1pro.launcher.Launcher"
for i in $(seq 1 60); do
 if remote "test -s $D/ready-v197.txt && test -s $D/agent-v193-handshake.json"; then break;fi
 sleep 2
done
remote "cat $D/ready-v197.txt"
remote "cat $D/agent-v193-handshake.json" >"$T/h.json"
status >"$T/new.json"
remote "$B pair_status" >"$T/new-pair.json"
remote "$B sync_auto_status" >"$T/new-auto.json"
python3 - "$T/old.json" "$T/new.json" "$T/old-pair.json" "$T/new-pair.json" "$T/new-auto.json" "$T/h.json" <<'PY'
import json,sys
a,b,p,q,s,h=[json.load(open(x)) for x in sys.argv[1:]]
assert b['version']=='0.19.3-poc' and b['uid']==65534 and a['config']==b['config']
assert a.get('recordings',[])==b.get('recordings',[]) and a.get('tasks',[])==b.get('tasks',[])
assert p['pair']['device_id']==q['pair']['device_id'] and p['pair']['server_origin']==q['pair']['server_origin'] and q['pair']['bound']
assert s['sync']['phase']=='enabled' and h['protocol']=='0.19.3-poc' and h['agent_pid']==b['pid']
print('AGENT_STATE_PRESERVED=1')
print('AUTO_SYNC_PRESERVED=1')
print('OEM_HANDSHAKE_PASS=1')
PY
"$ADB" logcat -d -s SogouLiveASR:I '*:S' | grep 'LIVE_HOOKS_INSTALLED=1'
model_inventory
echo "SETUP_PASS=1 — APK only; test Mandarin -> Cantonese -> Mandarin without stopping recording."
