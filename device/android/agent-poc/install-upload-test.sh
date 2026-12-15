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
MODE="$1"
if [[ "$MODE" == install ]]; then
 (cd "$HERE" && shasum -a 256 -c SHA256SUMS)
 grep -Fx 'Signer #1 certificate SHA-256 digest: d07c48475da476bc5b3c5b5593f8b6855ef6e29d5d393a62ff9aa8731ed091f2' "$HERE/SIGNER.txt"
 check_idle
 status >"$T/old.json"
 python3 - "$T/old.json" <<'PY'
import json,sys
s=json.load(open(sys.argv[1]));assert s['version']=='0.19.1-poc' and s['uid']==65534 and s['config']['engine']=='local' and not s.get('tasks')
assert any(t['state']=='local_done' for t in s.get('recordings',[]))
assert all(t['state'] not in ('pending_local','waiting_cloud') for t in s.get('recordings',[]))
print('PASS: previous Agent state ready')
PY
 remote "test -f $M/module.prop && test ! -e $M/disable && test ! -e /data/adb/modules_update/sogoupromise_agent_poc"
 remote "$B pair_status" >"$T/old-pair.json"
 python3 - "$T/old-pair.json" <<'PY'
import json,sys
s=json.load(open(sys.argv[1]));assert s['ok'] and s['version']=='0.19.1-poc'
assert s['pair']['state']=='bound' and s['pair']['bound']
print('PASS: existing Agent pairing state retained')
PY
 remote "test -s /data/local/sogoupromise-agent-v16/sync-spool-v19/ready/manifest.json && test -s $D/spool-v19-report.json && test ! -e /data/local/sogoupromise-agent-v16/sync-v192.json && test ! -e $D/sync-v192-enabled"
 STAMP=$(date +%Y%m%d-%H%M%S)
 BACKUP="/data/adb/sogoupromise-agent-v191-backup-$STAMP"
 remote "umask 077; mkdir $BACKUP && cp /data/local/sogoupromise-agent-v16/state.json $BACKUP/state.json && cp /data/local/sogoupromise-agent-v16/cloud-binding.json $BACKUP/cloud-binding.json && cp $M/module.prop $BACKUP/module.prop && chmod 600 $BACKUP/cloud-binding.json"
 echo "Previous private Agent state backup: $BACKUP"
 STAGE="/data/local/tmp/sogoupromise-agent-v192-$$.zip"
 "$ADB" push "$HERE/SogouPromise-Agent-Magisk.zip" "$STAGE"
 remote "magisk --install-module $STAGE"
 remote "rm -f $STAGE"
 "$ADB" install -r "$HERE/SogouPromise-ASR-Probe.apk"
 "$ADB" shell -n dumpsys package org.sogoupromise.asrpoc | grep -F 'versionName=0.19.2-poc'
 APK="$("$ADB" shell -n pm path org.sogoupromise.asrpoc | tr -d '\r' | sed -n 's/^package://p' | head -n 1)"
 [[ "$APK" =~ ^/data/app/[a-zA-Z0-9._/+=-]+/base\.apk$ ]]
 remote "CLASSPATH=$APK app_process /system/bin org.sogoupromise.asrpoc.ScopeTool $APK $OEM"
 check_idle
 remote "rm -f $D/ready-v192.txt $D/agent-v192-handshake.json $D/agent-v192-handshake.json.bak"
 "$ADB" reboot
 "$ADB" wait-for-device
 BOOT=0
 for i in $(seq 1 120); do
  if [[ "$("$ADB" shell -n getprop sys.boot_completed 2>/dev/null | tr -d '\r' || true)" == 1 ]]; then BOOT=1;break;fi
  sleep 2
 done
 [[ "$BOOT" == 1 ]]
 for i in $(seq 1 60); do
  if status >"$T/new.json" 2>/dev/null && python3 -c 'import json,sys;s=json.load(open(sys.argv[1]));assert s["version"]=="0.19.2-poc" and s["uid"]==65534' "$T/new.json"; then break;fi
  sleep 2
 done
 python3 - "$T/old.json" "$T/new.json" <<'PY'
import json,sys
a,b=[json.load(open(p)) for p in sys.argv[1:]]
assert b['version']=='0.19.2-poc' and a['config']==b['config'] and a.get('recordings',[])==b.get('recordings',[])
assert a.get('tasks',[])==b.get('tasks',[])
print('AGENT_STATE_PRESERVED=1')
PY
 remote "$B pair_status" >"$T/pair.json"
 python3 - "$T/pair.json" "$T/old-pair.json" <<'PY'
import json,re,sys
p=json.load(open(sys.argv[1]))
assert p['ok'] and p['version']=='0.19.2-poc' and p['uid']==65534
v=p['pair'];assert re.fullmatch('[a-f0-9]{32}',v['device_id'])
old=json.load(open(sys.argv[2]))['pair'];assert old['device_id']==v['device_id'] and old['server_origin']==v['server_origin'] and old['bound']==v['bound']
assert 'qr_png' not in v and 'device_token' not in v
print('PAIR_FOUNDATION_READY=1',{'state':v['state'],'device_id':v['device_id']})
PY
 remote "ls -ln /data/local/sogoupromise-agent-v16/cloud-binding.json"
 "$ADB" shell -n input keyevent 224
 "$ADB" shell -n am start -n "$OEM/com.sogou.iot.b1pro.launcher.Launcher"
 for i in $(seq 1 60); do
  if remote "test -s $D/ready-v192.txt && test -s $D/agent-v192-handshake.json"; then break;fi
  sleep 2
 done
 remote "cat $D/ready-v192.txt"
 remote "cat $D/agent-v192-handshake.json" >"$T/h.json"
 python3 - "$T/h.json" "$T/new.json" <<'PY'
import json,sys
h,s=[json.load(open(p)) for p in sys.argv[1:]]
assert h['protocol']=='0.19.2-poc' and h['agent_pid']==s['pid'] and h['agent_uid']==65534 and h['oem_uid']==1000
print('OEM_HANDSHAKE_PASS=1')
PY
 remote "$B sync_status" >"$T/sync.json"
 python3 -c 'import json,sys;s=json.load(open(sys.argv[1]));assert s["sync"]["phase"]=="not_armed";print("UPLOAD_DISABLED=1")' "$T/sync.json"
 echo "SETUP_PASS=1 — original staged recording preserved; upgrade compatible server before upload."
 exit 0
fi
if [[ "$MODE" == upload ]]; then
 check_idle
 remote "$B status" >"$T/current.json"
 python3 -c 'import json,sys;s=json.load(open(sys.argv[1]));assert s["version"]=="0.19.2-poc" and s["uid"]==65534' "$T/current.json"
 remote "cat /data/local/sogoupromise-agent-v16/sync-spool-v19/ready/manifest.json" >"$T/manifest.json"
 remote "cat $D/spool-v19-report.json" >"$T/spool.json"
 RECORD=$(python3 - "$T/manifest.json" "$T/spool.json" <<'PY'
import json,re,sys
m,r=[json.load(open(x)) for x in sys.argv[1:]]
assert m['schema']==1 and m['offer']['engine']=='local' and r['status']=='staged'
assert m['record_id']==r['record_id'] and re.fullmatch('[a-f0-9]{64}',m['record_id'])
assert m['offer']['id']==r['session_id'] and m['offer']['sha256']==r['source_sha256']
print(m['record_id'])
PY
 )
 remote "$B sync_arm $RECORD"
 remote "touch $D/sync-v192-enabled; chmod 644 $D/sync-v192-enabled"
 "$ADB" shell -n input keyevent 224
 "$ADB" shell -n am start -n "$OEM/com.sogou.iot.b1pro.launcher.Launcher"
 echo "AUTHORIZED_ONE_RECORD=1 — return to recorder home once if already visible. No new recording required."
fi
[[ "$MODE" == inspect || "$MODE" == upload ]]
python3 - "$ADB" "$B" "$MODE" <<'PY'
import json,subprocess,sys,time
adb,b,mode=sys.argv[1:]
def remote(cmd):
 return subprocess.check_output([adb,'shell','-n',"su -c '"+cmd+"'"],text=True).strip()
def read():
 s=json.loads(remote(b+' sync_status'));assert s['ok'] and s['version']=='0.19.2-poc'
 return s['sync']
end=time.monotonic()+(180 if mode=='upload' else 30)
while True:
 p=read()
 if p['phase']=='done' or time.monotonic()>=end or p.get('attempts',0)>=12 or p['phase']=='not_armed':break
 time.sleep(3)
print('SYNC_STATE:',{k:p.get(k) for k in ('record_id','phase','attempts','error')})
if p['phase']=='done':
 assert len(p['receipt'])==64
 print('CLOUD_AUDIO_AND_LOCAL_TRANSCRIPT_RECEIPT_PASS=1')
else:
 print('CLOUD_UPLOAD_PENDING=1 — preserve test data; inspect again after returning to recorder home.')
 sys.exit(1)
PY
