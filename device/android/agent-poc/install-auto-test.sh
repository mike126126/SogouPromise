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
s=json.load(open(sys.argv[1]));assert s['version']=='0.16-poc' and s['uid']==65534 and s['config']['engine']=='local' and not s.get('tasks') and not s.get('recordings')
print('PASS: previous Agent state ready')
PY
 remote "test -f $M/module.prop && test ! -e $M/disable && test ! -e /data/adb/modules_update/sogoupromise_agent_poc && test ! -e $D/auto-v17-baseline.json && test ! -e $D/auto-v17-baseline.json.bak"
 STAMP=$(date +%Y%m%d-%H%M%S)
 BACKUP="/data/adb/sogoupromise-agent-v16-backup-$STAMP"
 remote "umask 077; mkdir $BACKUP && cp /data/local/sogoupromise-agent-v16/state.json $BACKUP/state.json && cp $M/module.prop $BACKUP/module.prop"
 echo "Previous Agent state backup: $BACKUP"
 STAGE="/data/local/tmp/sogoupromise-agent-v17-$$.zip"
 "$ADB" push "$HERE/SogouPromise-Agent-Magisk.zip" "$STAGE"
 remote "magisk --install-module $STAGE"
 remote "rm -f $STAGE"
 "$ADB" install -r "$HERE/SogouPromise-ASR-Probe.apk"
 "$ADB" shell -n dumpsys package org.sogoupromise.asrpoc | grep -F 'versionName=0.17-poc'
 APK="$("$ADB" shell -n pm path org.sogoupromise.asrpoc | tr -d '\r' | sed -n 's/^package://p' | head -n 1)"
 [[ "$APK" =~ ^/data/app/[a-zA-Z0-9._/+=-]+/base\.apk$ ]]
 remote "CLASSPATH=$APK app_process /system/bin org.sogoupromise.asrpoc.ScopeTool $APK $OEM"
 check_idle
 remote "umask 077; touch $D/auto-v17-enabled && chown 1000:1000 $D/auto-v17-enabled && chmod 600 $D/auto-v17-enabled && rm -f $D/ready-v17.txt $D/agent-v17-handshake.json $D/agent-v17-handshake.json.bak"
 "$ADB" reboot
 "$ADB" wait-for-device
 BOOT=0
 for i in $(seq 1 120); do
  if [[ "$("$ADB" shell -n getprop sys.boot_completed 2>/dev/null | tr -d '\r' || true)" == 1 ]]; then BOOT=1;break;fi
  sleep 2
 done
 [[ "$BOOT" == 1 ]]
 for i in $(seq 1 60); do
  if status >"$T/status.json" 2>/dev/null && python3 -c 'import json,sys;s=json.load(open(sys.argv[1]));assert s["version"]=="0.17-poc" and s["uid"]==65534' "$T/status.json"; then break;fi
  sleep 2
 done
 python3 -c 'import json,sys;s=json.load(open(sys.argv[1]));assert s["version"]=="0.17-poc" and s["uid"]==65534 and s["config"]["engine"]=="local" and not s.get("recordings");print("AGENT_START_PASS=1",s)' "$T/status.json"
 "$ADB" shell -n input keyevent 224
 "$ADB" shell -n am start -n "$OEM/com.sogou.iot.b1pro.launcher.Launcher"
 for i in $(seq 1 60); do
  if remote "test -s $D/auto-v17-baseline.json && test -s $D/auto-v17-report.json && test -s $D/agent-v17-handshake.json"; then break;fi
  sleep 2
 done
 remote "cat $D/auto-v17-baseline.json" >"$T/baseline.json"
 remote "cat $D/auto-v17-report.json" >"$T/report.json"
 remote "cat $D/agent-v17-handshake.json" >"$T/handshake.json"
 python3 - "$T/baseline.json" "$T/report.json" "$T/handshake.json" "$T/status.json" <<'PY'
import json,sys
b,r,h,s=[json.load(open(p)) for p in sys.argv[1:]]
assert b['schema']==1 and r['observer_attached'] is True and h['protocol']=='0.17-poc' and h['agent_pid']==s['pid'] and h['oem_uid']==1000
print('BASELINE_READY=1',{'existing_sessions':len(b['ids']),'observer_attached':r['observer_attached'],'oem_pid':h['oem_pid']})
PY
 echo "Record a NEW Chinese test recording (15-30 seconds), save, do not tap any transcription button. Then run inspect."
 exit 0
fi
[[ "$MODE" == inspect ]]
python3 - "$ADB" "$D" "$Q" "$B" <<'PY'
import hashlib,json,re,subprocess,sys,time
adb,d,q,b=sys.argv[1:]
def remote(cmd):
 return subprocess.check_output([adb,'shell','-n',"su -c '"+cmd+"'"],text=True).strip()
def read(path):
 try:return json.loads(remote('cat '+path+' 2>/dev/null'))
 except (subprocess.CalledProcessError,json.JSONDecodeError):return None
base=read(d+'/auto-v17-baseline.json')
assert base and base['schema']==1
old=set(base['ids'])
for _ in range(30):
 s=json.loads(remote(b+' status'))
 tasks=[x for x in s.get('recordings',[]) if x['id'] not in old]
 if any(x['state']=='local_done' for x in tasks):break
 time.sleep(5)
report=read(d+'/auto-v17-report.json');queue=read(q+'/queue-status.json')
print('AUTO_REPORT:',report)
print('AGENT_TASKS:',tasks)
print('QUEUE:',queue)
try: click=remote('cat '+d+'/ready-v151-click.txt 2>/dev/null')
except subprocess.CalledProcessError: click=''
clicked=re.search(r'session_id=(\d+)',click)
good=0
for t in tasks:
 if t['state']!='local_done' or t['engine']!='local':continue
 if clicked and clicked.group(1)==t['id']:
  print('Manual click on this ID; not counted as automatic');continue
 for name in remote('ls -1 '+q+'/jobs').splitlines():
  if not re.fullmatch(r'\d{12}-[a-f0-9]{64}',name):continue
  job=q+'/jobs/'+name
  m=read(job+'/history-source.json')
  if not m or str(m.get('session_id'))!=t['id']:continue
  r=read(job+'/result.json')
  if not r:continue
  source=m['source_path']
  assert re.fullmatch(r'/(?:storage/emulated/0|mnt/shell/emulated/0|mnt/runtime/(?:default|read|write)/emulated/0|data/media/0)/\d{4}\.\d{2}/\d{2}\.\d{2}/\d{8}_\d{6}_[A-Za-z0-9_-]+\.[wW][aA][vV]',source)
  fp=hashlib.sha256(('\n'.join(map(str,[m['session_id'],source,m['source_size'],m['source_mtime_ms']]))).encode()).hexdigest()
  pos=0;ok=fp==t['fingerprint']
  for seg in r.get('segments',[]):
   ok &= seg.get('confirmed') is True and seg.get('cleanup_ok') is True and seg.get('start_sample')==pos and seg['end_sample']>pos
   pos=seg['end_sample']
  ok &= r['status']=='all_segments_confirmed' and r['input_sha256']==m['normalized_sha256'] and pos==m['normalized_samples']
  ok &= remote('sha256sum '+source).split()[0]==m['source_sha256']
  ok &= bool(r.get('attempts')) and all(a.get('wake_lock_released') is True and a.get('attempt_cleanup_ok') is True and a.get('job_destroy_ok') is True for a in r.get('attempts',[]))
  print('AUTO_JOB:',{'session_id':t['id'],'sequence':name[:12],'segments':r.get('segment_count'),'transcript_chars':len(r.get('transcript','')),'verified':ok})
  good+=int(ok)
ok=bool(good and report and report['observer_attached'] and report['save_transitions']>=1 and queue and queue['status']=='drained' and queue['pending']==0)
print('AUTO_RECORDING_TEST_PASS='+str(int(ok)))
sys.exit(0 if ok else 1)
PY
