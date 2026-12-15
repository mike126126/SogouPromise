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
s=json.load(open(sys.argv[1]));assert s['version']=='0.18.2-poc' and s['uid']==65534 and s['config']['engine']=='local' and not s.get('tasks')
assert any(t['state']=='local_done' for t in s.get('recordings',[]))
assert all(t['state'] not in ('pending_local','waiting_cloud') for t in s.get('recordings',[]))
print('PASS: previous Agent state ready')
PY
 remote "test -f $M/module.prop && test ! -e $M/disable && test ! -e /data/adb/modules_update/sogoupromise_agent_poc"
 remote "$B pair_status" >"$T/old-pair.json"
 python3 - "$T/old-pair.json" <<'PY'
import json,sys
s=json.load(open(sys.argv[1]));assert s['ok'] and s['version']=='0.18.2-poc'
assert s['pair']['state']=='bound' and s['pair']['bound']
print('PASS: existing Agent pairing state retained')
PY
 remote "test ! -e /data/local/sogoupromise-agent-v16/sync-spool-v19/ready && test ! -e $D/spool-v19-baseline.json && test ! -e $D/spool-v19-report.json"
 STAMP=$(date +%Y%m%d-%H%M%S)
 BACKUP="/data/adb/sogoupromise-agent-v183-backup-$STAMP"
 remote "umask 077; mkdir $BACKUP && cp /data/local/sogoupromise-agent-v16/state.json $BACKUP/state.json && cp /data/local/sogoupromise-agent-v16/cloud-binding.json $BACKUP/cloud-binding.json && cp $M/module.prop $BACKUP/module.prop && chmod 600 $BACKUP/cloud-binding.json"
 echo "Previous private Agent state backup: $BACKUP"
 STAGE="/data/local/tmp/sogoupromise-agent-v191-$$.zip"
 "$ADB" push "$HERE/SogouPromise-Agent-Magisk.zip" "$STAGE"
 remote "magisk --install-module $STAGE"
 remote "rm -f $STAGE"
 "$ADB" install -r "$HERE/SogouPromise-ASR-Probe.apk"
 "$ADB" shell -n dumpsys package org.sogoupromise.asrpoc | grep -F 'versionName=0.19.1-poc'
 APK="$("$ADB" shell -n pm path org.sogoupromise.asrpoc | tr -d '\r' | sed -n 's/^package://p' | head -n 1)"
 [[ "$APK" =~ ^/data/app/[a-zA-Z0-9._/+=-]+/base\.apk$ ]]
 remote "CLASSPATH=$APK app_process /system/bin org.sogoupromise.asrpoc.ScopeTool $APK $OEM"
 check_idle
 remote "rm -f $D/ready-v191.txt $D/agent-v191-handshake.json $D/agent-v191-handshake.json.bak; touch $D/spool-v19-enabled; chmod 644 $D/spool-v19-enabled"
 "$ADB" reboot
 "$ADB" wait-for-device
 BOOT=0
 for i in $(seq 1 120); do
  if [[ "$("$ADB" shell -n getprop sys.boot_completed 2>/dev/null | tr -d '\r' || true)" == 1 ]]; then BOOT=1;break;fi
  sleep 2
 done
 [[ "$BOOT" == 1 ]]
 for i in $(seq 1 60); do
  if status >"$T/new.json" 2>/dev/null && python3 -c 'import json,sys;s=json.load(open(sys.argv[1]));assert s["version"]=="0.19.1-poc" and s["uid"]==65534' "$T/new.json"; then break;fi
  sleep 2
 done
 python3 - "$T/old.json" "$T/new.json" <<'PY'
import json,sys
a,b=[json.load(open(p)) for p in sys.argv[1:]]
assert b['version']=='0.19.1-poc' and a['config']==b['config'] and a.get('recordings',[])==b.get('recordings',[])
assert a.get('tasks',[])==b.get('tasks',[])
print('AGENT_STATE_PRESERVED=1')
PY
 remote "$B pair_status" >"$T/pair.json"
 python3 - "$T/pair.json" "$T/old-pair.json" <<'PY'
import json,re,sys
p=json.load(open(sys.argv[1]))
assert p['ok'] and p['version']=='0.19.1-poc' and p['uid']==65534
v=p['pair'];assert re.fullmatch('[a-f0-9]{32}',v['device_id'])
old=json.load(open(sys.argv[2]))['pair'];assert old['device_id']==v['device_id'] and old['server_origin']==v['server_origin'] and old['bound']==v['bound']
assert 'qr_png' not in v and 'device_token' not in v
print('PAIR_FOUNDATION_READY=1',{'state':v['state'],'device_id':v['device_id']})
PY
 remote "ls -ln /data/local/sogoupromise-agent-v16/cloud-binding.json"
 "$ADB" shell -n input keyevent 224
 "$ADB" shell -n am start -n "$OEM/com.sogou.iot.b1pro.launcher.Launcher"
 for i in $(seq 1 60); do
  if remote "test -s $D/ready-v191.txt && test -s $D/agent-v191-handshake.json"; then break;fi
  sleep 2
 done
 remote "cat $D/ready-v191.txt"
 remote "cat $D/agent-v191-handshake.json" >"$T/h.json"
 python3 - "$T/h.json" "$T/new.json" <<'PY'
import json,sys
h,s=[json.load(open(p)) for p in sys.argv[1:]]
assert h['protocol']=='0.19.1-poc' and h['agent_pid']==s['pid'] and h['agent_uid']==65534 and h['oem_uid']==1000
print('OEM_HANDSHAKE_PASS=1')
PY
 for i in $(seq 1 90); do
  if remote "test -s $D/spool-v19-baseline.json"; then break;fi
  sleep 2
 done
 remote "cat $D/spool-v19-baseline.json" >"$T/base.json"
 python3 -c 'import json,sys;b=json.load(open(sys.argv[1]));assert b["schema"]==1 and isinstance(b["ids"],list);print("SPOOL_BASELINE_READY=1",len(b["ids"]))' "$T/base.json"
 echo "SETUP_PASS=1 — record and save ONE new Chinese recording, 15-30 seconds; no manual ASR and no server upload."
 exit 0
fi
[[ "$MODE" == inspect ]]
python3 - "$ADB" "$D" "$Q" "$B" <<'PY'
import json,re,subprocess,sys
adb,d,q,b=sys.argv[1:]
def remote(cmd):
 return subprocess.check_output([adb,'shell','-n',"su -c '"+cmd+"'"],text=True).strip()
def read(path):return json.loads(remote('cat '+path))
root='/data/local/sogoupromise-agent-v16/sync-spool-v19/ready'
s=json.loads(remote(b+' status'));p=json.loads(remote(b+' pair_status'))['pair']
base=read(d+'/spool-v19-baseline.json');r=read(d+'/spool-v19-report.json');m=read(root+'/manifest.json');o=m['offer']
assert s['version']=='0.19.1-poc' and s['uid']==65534 and p['bound'] and p['device_id']==m['device_id']
assert o['id'] not in base['ids'] and o['id']==r['session_id'] and o['engine']=='local'
assert m['record_id']==r['record_id'] and r['status']=='staged' and r['network_upload'] is False
assert any(x['id']==o['id'] and x['fingerprint']==o['fingerprint'] and x['state']=='local_done' for x in s['recordings'])
for file,key,size in [('audio.wav','sha256','size'),('transcript.txt','text_sha256','text_size')]:
 path=root+'/'+file
 assert remote('sha256sum '+path).split()[0]==o[key]
 parts=remote('ls -ln '+path).split()
 assert parts[0]=='-rw-------' and parts[2:4]==['65534','65534'] and int(parts[4])==o[size]
assert o['sha256']==r['source_sha256'] and o['text_sha256']==r['text_sha256']
found=False
for name in remote('ls -1 '+q+'/jobs').splitlines():
 if not re.fullmatch(r'\d{12}-[a-f0-9]{64}',name):continue
 try:src=read(q+'/jobs/'+name+'/history-source.json')
 except subprocess.CalledProcessError:continue
 if str(src['session_id'])==o['id'] and src['source_sha256']==o['sha256']:
  result=read(q+'/jobs/'+name+'/result.json')
  import hashlib
  assert result['status']=='all_segments_confirmed' and hashlib.sha256(result['transcript'].encode('utf-8')).hexdigest()==o['text_sha256']
  path=src['source_path']
  assert re.fullmatch(r'/storage/emulated/0/\d{4}\.\d{2}/\d{2}\.\d{2}/\d{8}_\d{6}_[A-Za-z0-9_-]+\.[wW][aA][vV]',path)
  assert remote('sha256sum '+path).split()[0]==o['sha256']
  found=True;break
assert found
print('SPOOL_RECORD:',{'session_id':o['id'],'size':o['size'],'text_bytes':o['text_size'],'engine':o['engine'],'verified':True,'network_upload':False})
print('PRIVATE_SPOOL_TEST_PASS=1')
PY
