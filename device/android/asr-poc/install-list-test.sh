#!/usr/bin/env bash
set -Eeuo pipefail
trap 'echo "FAIL: line $LINENO exit=$?" >&2' ERR
HERE="$(cd "$(dirname "$0")" && pwd)"
ADB="$HOME/Downloads/platform-tools/adb"
OEM=com.sogou.iot.dolphin.launcher
D="/data/user/0/$OEM/files/sogoupromise-asr-poc"
Q="$D/queue-v11"
B="/data/local/sogoupromise-agent-v16-bin"
T=$(mktemp -d)
trap 'rm -rf "$T"' EXIT
remote(){ "$ADB" shell -n "su -c '$1'"; }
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
"$ADB" shell -n pm path "$OEM" | grep -q '^package:'
remote "test -f /data/adb/modules/s1_offline_translation/disable"
MODE="$1"
if [[ "$MODE" == install ]]; then
 (cd "$HERE" && shasum -a 256 -c SHA256SUMS)
 grep -Fx 'Signer #1 certificate SHA-256 digest: d07c48475da476bc5b3c5b5593f8b6855ef6e29d5d393a62ff9aa8731ed091f2' "$HERE/SIGNER.txt"
 check_idle
 remote "$B status" >"$T/agent.json"
 python3 -c 'import json,sys;a=json.load(open(sys.argv[1]));assert a["version"]=="0.17-poc" and a["uid"]==65534;assert any(r["state"]=="local_done" for r in a.get("recordings",[]));print("PASS: existing v0.17 Agent and completed recording preserved")' "$T/agent.json"
 "$ADB" install -r "$HERE/SogouPromise-ASR-Probe.apk"
 "$ADB" shell -n dumpsys package org.sogoupromise.asrpoc | grep -F 'versionName=0.17.2-poc'
 APK="$("$ADB" shell -n pm path org.sogoupromise.asrpoc | tr -d '\r' | sed -n 's/^package://p' | head -n 1)"
 [[ "$APK" =~ ^/data/app/[a-zA-Z0-9._/+=-]+/base\.apk$ ]]
 remote "CLASSPATH=$APK app_process /system/bin org.sogoupromise.asrpoc.ScopeTool $APK $OEM"
 check_idle
 remote "rm -f $D/ready-v172.txt $D/list-v172-preview.log"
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
 for i in $(seq 1 90); do
  if remote "test -s $D/ready-v172.txt" && remote "$B status" >"$T/new-agent.json" 2>/dev/null; then break;fi
  sleep 2
 done
 remote "cat $D/ready-v172.txt"
 python3 - "$T/agent.json" "$T/new-agent.json" <<'PY'
import json,sys
a,b=[json.load(open(p)) for p in sys.argv[1:]]
assert b['version']=='0.17-poc' and a['config']==b['config']
done={x['id']:x for x in a.get('recordings',[]) if x['state']=='local_done'}
assert all(any(y==x for y in b.get('recordings',[])) for x in done.values())
print('AGENT_DATA_PRESERVED=1')
PY
 echo "SETUP_PASS=1 — open the original recording list, including the previously auto-transcribed recording."
 exit 0
fi
[[ "$MODE" == inspect ]]
python3 - "$ADB" "$D" "$Q" "$B" <<'PY'
import json,re,subprocess,sys
adb,d,q,b=sys.argv[1:]
def remote(cmd):
 return subprocess.check_output([adb,'shell','-n',"su -c '"+cmd+"'"],text=True).strip()
def read(path):
 try:return json.loads(remote('cat '+path+' 2>/dev/null'))
 except (subprocess.CalledProcessError,json.JSONDecodeError):return None
state=json.loads(remote(b+' status'))
queue=read(q+'/queue-status.json')
print('AGENT:',state)
print('QUEUE:',queue)
ready=remote('cat '+d+'/ready-v172.txt')
pid=re.fullmatch(r'v0\.17\.2 pid=(\d+)',ready).group(1)
try:lines=remote('cat '+d+'/list-v172-preview.log 2>/dev/null').splitlines()
except subprocess.CalledProcessError:lines=[]
import hashlib
marked={}
for line in lines:
 m=re.fullmatch(r'(\d+) 7f0a026f (\d+) ([0-9a-f]{64})',line)
 if m and m.group(2)==pid:marked[m.group(1)]=m.group(3)
done={x['id'] for x in state.get('recordings',[]) if x['state']=='local_done' and x['engine']=='local'}
good=set()
for name in remote('ls -1 '+q+'/jobs').splitlines():
 if not re.fullmatch(r'\d{12}-[0-9a-f]{64}',name):continue
 job=q+'/jobs/'+name
 m=read(job+'/history-source.json')
 if not m or str(m.get('session_id')) not in marked:continue
 sid=str(m['session_id'])
 r=read(job+'/result.json')
 if not r or r.get('status')!='all_segments_confirmed' or r.get('input_sha256')!=m.get('normalized_sha256'):continue
 # Match Java's ASCII \s plus ideographic space, and truncate by code point.
 flat=re.sub(r'[ \t\n\x0b\f\r\u3000]+',' ',r.get('transcript','')).strip(''.join(chr(i) for i in range(33)))
 if not flat:flat='（未识别到文字）'
 if len(flat)>240:flat=flat[:240]+'…'
 if hashlib.sha256(flat.encode('utf-8')).hexdigest()==marked[sid]:good.add(sid)
print('PREVIEW_ROW_IDS:',sorted(marked))
print('VERIFIED_TRANSCRIPT_PREVIEW_IDS:',sorted(good))
print('VERIFIED_AGENT_COMPLETED_PREVIEWS:',sorted(good&done))
ok=bool(good&done)
print('NATIVE_LIST_PREVIEW_TEST_PASS='+str(int(ok)))
sys.exit(0 if ok else 1)
PY
