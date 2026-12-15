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
MODE="${1:-inspect}"
if [[ "$MODE" == install ]]; then
 (cd "$HERE" && shasum -a 256 -c SHA256SUMS)
 grep -Fx 'Signer #1 certificate SHA-256 digest: d07c48475da476bc5b3c5b5593f8b6855ef6e29d5d393a62ff9aa8731ed091f2' "$HERE/SIGNER.txt"
 check_idle
 status >"$T/old.json"
 python3 - "$T/old.json" <<'PY'
import json,sys
s=json.load(open(sys.argv[1]));assert s['version']=='0.19.2-poc' and s['uid']==65534 and s['config']['engine']=='local' and not s.get('tasks')
assert any(t['state']=='local_done' for t in s.get('recordings',[]))
assert all(t['state'] not in ('pending_local','waiting_cloud') for t in s.get('recordings',[]))
print('PASS: previous Agent state ready')
PY
 remote "test -f $M/module.prop && test ! -e $M/disable && test ! -e /data/adb/modules_update/sogoupromise_agent_poc"
 remote "$B pair_status" >"$T/old-pair.json"
 python3 - "$T/old-pair.json" <<'PY'
import json,sys
s=json.load(open(sys.argv[1]));assert s['ok'] and s['version']=='0.19.2-poc'
assert s['pair']['state']=='bound' and s['pair']['bound']
print('PASS: existing Agent pairing state retained')
PY
 remote "test -s /data/local/sogoupromise-agent-v16/sync-spool-v19/ready/manifest.json && test -s /data/local/sogoupromise-agent-v16/sync-v192.json && test ! -e /data/local/sogoupromise-agent-v16/sync-auto-v193.json && test ! -e $D/sync-v193-baseline.json"
 remote "$B sync_status" >"$T/old-sync.json"
 python3 -c 'import json,sys;s=json.load(open(sys.argv[1]));assert s["ok"] and s["sync"]["phase"]=="done" and len(s["sync"]["receipt"])==64;print("PASS: previous verified receipt retained")' "$T/old-sync.json"
 STAMP=$(date +%Y%m%d-%H%M%S)
 BACKUP="/data/adb/sogoupromise-agent-v192-backup-$STAMP"
 remote "umask 077; mkdir $BACKUP && cp /data/local/sogoupromise-agent-v16/state.json $BACKUP/state.json && cp /data/local/sogoupromise-agent-v16/cloud-binding.json $BACKUP/cloud-binding.json && cp /data/local/sogoupromise-agent-v16/sync-v192.json $BACKUP/sync-v192.json && cp $M/module.prop $BACKUP/module.prop && cp -R $M $BACKUP/module && chmod 600 $BACKUP/cloud-binding.json"
 OLDAPK="$("$ADB" shell -n pm path org.sogoupromise.asrpoc | tr -d '\r' | sed -n 's/^package://p' | head -n 1)"
 [[ "$OLDAPK" =~ ^/data/app/[a-zA-Z0-9._/+=-]+/base\.apk$ ]]
 remote "cp $OLDAPK $BACKUP/previous-probe.apk && chmod 600 $BACKUP/previous-probe.apk"
 echo "Previous private Agent state and binaries backup: $BACKUP"
 STAGE="/data/local/tmp/sogoupromise-agent-v193-$$.zip"
 "$ADB" push "$HERE/SogouPromise-Agent-Magisk.zip" "$STAGE"
 remote "magisk --install-module $STAGE"
 remote "rm -f $STAGE"
 "$ADB" install -r "$HERE/SogouPromise-ASR-Probe.apk"
 "$ADB" shell -n dumpsys package org.sogoupromise.asrpoc | grep -F 'versionName=0.19.3-poc'
 APK="$("$ADB" shell -n pm path org.sogoupromise.asrpoc | tr -d '\r' | sed -n 's/^package://p' | head -n 1)"
 [[ "$APK" =~ ^/data/app/[a-zA-Z0-9._/+=-]+/base\.apk$ ]]
 remote "CLASSPATH=$APK app_process /system/bin org.sogoupromise.asrpoc.ScopeTool $APK $OEM"
 check_idle
 remote "rm -f $D/ready-v193.txt $D/agent-v193-handshake.json $D/agent-v193-handshake.json.bak"
 "$ADB" reboot
 "$ADB" wait-for-device
 BOOT=0
 for i in $(seq 1 120); do
  if [[ "$("$ADB" shell -n getprop sys.boot_completed 2>/dev/null | tr -d '\r' || true)" == 1 ]]; then BOOT=1;break;fi
  sleep 2
 done
 [[ "$BOOT" == 1 ]]
 for i in $(seq 1 60); do
  if status >"$T/new.json" 2>/dev/null && python3 -c 'import json,sys;s=json.load(open(sys.argv[1]));assert s["version"]=="0.19.3-poc" and s["uid"]==65534' "$T/new.json"; then break;fi
  sleep 2
 done
 python3 - "$T/old.json" "$T/new.json" <<'PY'
import json,sys
a,b=[json.load(open(p)) for p in sys.argv[1:]]
assert b['version']=='0.19.3-poc' and a['config']==b['config'] and a.get('recordings',[])==b.get('recordings',[])
assert a.get('tasks',[])==b.get('tasks',[])
print('AGENT_STATE_PRESERVED=1')
PY
 remote "$B pair_status" >"$T/pair.json"
 python3 - "$T/pair.json" "$T/old-pair.json" <<'PY'
import json,re,sys
p=json.load(open(sys.argv[1]))
assert p['ok'] and p['version']=='0.19.3-poc' and p['uid']==65534
v=p['pair'];assert re.fullmatch('[a-f0-9]{32}',v['device_id'])
old=json.load(open(sys.argv[2]))['pair'];assert old['device_id']==v['device_id'] and old['server_origin']==v['server_origin'] and old['bound']==v['bound']
assert 'qr_png' not in v and 'device_token' not in v
print('PAIR_FOUNDATION_READY=1',{'state':v['state'],'device_id':v['device_id']})
PY
 remote "ls -ln /data/local/sogoupromise-agent-v16/cloud-binding.json"
 "$ADB" shell -n input keyevent 224
 "$ADB" shell -n am start -n "$OEM/com.sogou.iot.b1pro.launcher.Launcher"
 for i in $(seq 1 60); do
  if remote "test -s $D/ready-v193.txt && test -s $D/agent-v193-handshake.json"; then break;fi
  sleep 2
 done
 remote "cat $D/ready-v193.txt"
 remote "cat $D/agent-v193-handshake.json" >"$T/h.json"
 python3 - "$T/h.json" "$T/new.json" <<'PY'
import json,sys
h,s=[json.load(open(p)) for p in sys.argv[1:]]
assert h['protocol']=='0.19.3-poc' and h['agent_pid']==s['pid'] and h['agent_uid']==65534 and h['oem_uid']==1000
print('OEM_HANDSHAKE_PASS=1')
PY
 remote "$B sync_status" >"$T/sync.json"
 python3 - "$T/old-sync.json" "$T/sync.json" <<'PY'
import json,sys
a,b=[json.load(open(p))["sync"] for p in sys.argv[1:]]
assert a==b and b["phase"]=="done"
print("PREVIOUS_RECEIPT_PRESERVED=1")
PY
 remote "$B sync_auto_status" >"$T/auto.json"
 python3 -c 'import json,sys;s=json.load(open(sys.argv[1]));assert s["version"]=="0.19.3-poc" and s["sync"]["phase"]=="disabled";print("AUTO_UPLOAD_DISABLED=1")' "$T/auto.json"
 echo "SETUP_PASS=1 — upgrade only; no automatic cloud authorization. Run enable while idle."
 exit 0
fi
if [[ "$MODE" == enable ]]; then
 check_idle
 status >"$T/current.json"
 python3 -c 'import json,sys;s=json.load(open(sys.argv[1]));assert s["version"]=="0.19.3-poc" and s["uid"]==65534 and s["config"]["engine"]=="local"' "$T/current.json"
 remote "$B pair_status" >"$T/pair.json"
 python3 -c 'import json,sys;s=json.load(open(sys.argv[1]));assert s["ok"] and s["pair"]["bound"] and s["pair"]["state"]=="bound"' "$T/pair.json"
 # The first enable snapshots existing catalog IDs in the OEM process. Do
 # not record until the baseline is confirmed. Existing files never upload.
 remote "touch $D/sync-v193-prepare; chmod 644 $D/sync-v193-prepare"
 "$ADB" shell -n input keyevent 224
 "$ADB" shell -n am start -n "$OEM/com.sogou.iot.b1pro.launcher.Launcher"
 echo "Preparing fresh baseline; keep recorder idle and return to recorder home once if already visible."
 BASELINE=0
 for i in $(seq 1 60); do
  if remote "test -s $D/sync-v193-baseline.json"; then BASELINE=1;break;fi
  sleep 2
 done
 [[ "$BASELINE" == 1 ]]
 remote "cat $D/sync-v193-baseline.json" >"$T/baseline.json"
 python3 -c 'import json,sys;b=json.load(open(sys.argv[1]));assert b["schema"]==1 and isinstance(b["ids"],list) and all(isinstance(x,str) for x in b["ids"]);print("BASELINE_READY=1 excluded_records=",len(b["ids"]))' "$T/baseline.json"
 check_idle
 remote "$B sync_auto_enable" >"$T/auto.json"
 python3 -c 'import json,sys;s=json.load(open(sys.argv[1]));assert s["sync"]["phase"]=="enabled";print("AUTO_SYNC_ENABLED=1")' "$T/auto.json"
 "$ADB" shell -n am start -n "$OEM/com.sogou.iot.b1pro.launcher.Launcher"
 echo "New recordings only; record short Chinese shorthand sessions for the first test."
 exit 0
fi
if [[ "$MODE" == disable ]]; then
 remote "$B sync_auto_disable"
 echo "Automatic sync disabled; original recordings, private queue and verified receipts retained."
 exit 0
fi
[[ "$MODE" == inspect ]]
remote "$B sync_auto_status"
python3 - "$ADB" "$B" <<'PY'
import json,re,subprocess,sys
adb,b=sys.argv[1:]
def remote(cmd):
 return subprocess.check_output([adb,'shell','-n',"su -c '"+cmd+"'"],text=True).strip()
paths=remote('ls -1 /data/local/sogoupromise-agent-v16/sync-spool-v193')
for line in paths.splitlines():
 if not re.fullmatch(r'ready-[a-f0-9]{64}',line):continue
 record=line[6:]
 p=json.loads(remote(b+' sync_auto_record '+record))['sync']
 print('RECORD:',{k:p.get(k) for k in ('record_id','phase','attempts','next_attempt','error','receipt')})
PY
