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
field(){ python3 -c 'import json,sys;print(json.load(sys.stdin)[sys.argv[1]])' "$1"; }
await_status(){
 for i in $(seq 1 60); do
  if status >"$T/status.json" 2>/dev/null && python3 -c 'import json,sys;x=json.load(open(sys.argv[1]));assert x["ok"] and x["uid"]==65534 and x["version"]=="0.16-poc"' "$T/status.json"; then
   cat "$T/status.json";return 0
  fi
  sleep 2
 done
 remote "cat $M/agent.log" || true
 echo "Agent startup not confirmed";return 1
}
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
 remote "cat $Q/queue-status.json" > "$T/queue.json"
 python3 -c 'import json,sys;q=json.load(open(sys.argv[1]));assert q["status"]=="drained" and q["pending"]==0;print("PASS: ASR queue drained")' "$T/queue.json"
}
handshake(){
 for i in $(seq 1 30); do
  if remote "cat $D/agent-v16-handshake.json" >"$T/handshake.json" 2>/dev/null && python3 - "$T/handshake.json" "$1" <<'PY'
import json,sys
x=json.load(open(sys.argv[1]))
assert x["status"]=="ok" and x["agent_uid"]==65534 and x["oem_uid"]==1000 and x["agent_pid"]==int(sys.argv[2])
print("OEM_HANDSHAKE:",x)
PY
  then return 0;fi
  sleep 2
 done
 echo "OEM handshake not confirmed";return 1
}
[[ -x "$ADB" ]]
"$ADB" get-state
[[ "$("$ADB" shell -n getprop ro.build.version.sdk | tr -d '\r')" == 27 ]]
"$ADB" shell -n getprop ro.product.cpu.abilist | grep -F arm64-v8a
"$ADB" shell -n pm path "$OEM" | grep -q '^package:'
remote "test -f /data/adb/modules/s1_offline_translation/disable"
MODE="$1"
if [[ "$MODE" == inspect ]]; then
 await_status
 remote "cat $M/agent.log"
 remote "cat $D/agent-v16-handshake.json" || true
 exit 0
fi
[[ "$MODE" == install ]]
(cd "$HERE" && shasum -a 256 -c SHA256SUMS)
grep -Fx 'Signer #1 certificate SHA-256 digest: d07c48475da476bc5b3c5b5593f8b6855ef6e29d5d393a62ff9aa8731ed091f2' "$HERE/SIGNER.txt"
check_idle
remote "test ! -e $M && test ! -e /data/adb/modules_update/sogoupromise_agent_poc && test ! -e $B && test ! -e /data/local/sogoupromise-agent-v16"
remote "id; magisk -v; ls -ld /data/local"
STAGE="/data/local/tmp/sogoupromise-agent-v16-$$.zip"
"$ADB" push "$HERE/SogouPromise-Agent-Magisk.zip" "$STAGE"
remote "magisk --install-module $STAGE"
remote "rm -f $STAGE"
"$ADB" install -r "$HERE/SogouPromise-ASR-Probe.apk"
"$ADB" shell -n dumpsys package org.sogoupromise.asrpoc | grep -F 'versionName=0.16-poc'
APK="$("$ADB" shell -n pm path org.sogoupromise.asrpoc | tr -d '\r' | sed -n 's/^package://p' | head -n 1)"
[[ "$APK" =~ ^/data/app/[a-zA-Z0-9._/+=-]+/base\.apk$ ]]
remote "CLASSPATH=$APK app_process /system/bin org.sogoupromise.asrpoc.ScopeTool $APK $OEM"
check_idle
remote "rm -f $D/ready-v16.txt $D/agent-v16-handshake.json $D/agent-v16-handshake.json.bak"
"$ADB" reboot
"$ADB" wait-for-device
BOOT=0
for i in $(seq 1 120); do
 if [[ "$("$ADB" shell -n getprop sys.boot_completed 2>/dev/null | tr -d '\r' || true)" == 1 ]]; then BOOT=1;break;fi
 sleep 2
done
[[ "$BOOT" == 1 ]]
echo "===== System startup ====="
await_status
PID1=$(field pid <"$T/status.json")
[[ "$PID1" =~ ^[0-9]+$ ]]
remote "cat /proc/$PID1/status" >"$T/proc"
python3 - "$T/proc" <<'PY'
import sys
rows={x.split(':',1)[0]:x.split(':',1)[1].strip() for x in open(sys.argv[1]) if ':' in x}
assert rows['Uid'].split()==['65534']*4 and rows['Gid'].split()==['65534']*4 and int(rows['CapEff'],16)==0
print('PASS: non-root worker and no effective capabilities')
print({k:rows.get(k) for k in ['Pid','PPid','Uid','Gid','VmRSS','Threads','CapEff']})
PY
"$ADB" shell -n input keyevent 224
"$ADB" shell -n am start -n "$OEM/com.sogou.iot.b1pro.launcher.Launcher"
handshake "$PID1"
echo "===== Unauthorized shell access ====="
if "$ADB" shell -n "$B status" >"$T/unauthorized" 2>&1; then
 echo "FAIL: shell peer accepted";exit 1
fi
echo "PASS: ordinary ADB shell cannot query the socket"
echo "===== Durable synthetic configuration and task ====="
REV=$(python3 -c 'import json,sys;print(json.load(sys.stdin)["config"]["revision"])' <"$T/status.json")
remote "$B test_enqueue v16-recovery-test"
remote "$B test_enqueue v16-recovery-test"
remote "$B test_config cloud $REV"
remote "$B status" >"$T/before.json"
python3 - "$T/before.json" <<'PY'
import json,sys
x=json.load(open(sys.argv[1]));assert x['config']['engine']=='cloud' and [t['id'] for t in x['tasks']]==['v16-recovery-test']
PY
check_idle
echo "===== Terminate only the new Go worker ====="
[[ "$(remote "readlink /proc/$PID1/exe" | tr -d '\r')" == "$B" ]]
[[ "$(status | field pid)" == "$PID1" ]]
remote "kill -KILL $PID1"
PID2=
for i in $(seq 1 30); do
 if status >"$T/after.json" 2>/dev/null; then
   P=$(field pid <"$T/after.json")
   if [[ "$P" =~ ^[0-9]+$ && "$P" != "$PID1" ]]; then PID2="$P";break;fi
 fi
 sleep 2
done
[[ -n "$PID2" ]]
python3 - "$T/before.json" "$T/after.json" <<'PY'
import json,sys
a,b=[json.load(open(p)) for p in sys.argv[1:]]
assert a['pid']!=b['pid'] and b['uid']==65534 and a['config']==b['config'] and a['tasks']==b['tasks']
print('AGENT_RECOVERY_PASS=1',a['pid'],'->',b['pid'])
PY
echo "===== Restore test defaults ====="
REV=$(python3 -c 'import json,sys;print(json.load(sys.stdin)["config"]["revision"])' <"$T/after.json")
remote "$B test_config local $REV"
remote "$B test_remove v16-recovery-test"
check_idle
echo "===== OEM lifecycle independence (idle device only) ====="
remote "rm -f $D/agent-v16-handshake.json $D/agent-v16-handshake.json.bak"
"$ADB" shell -n am force-stop "$OEM"
sleep 3
[[ "$(status | field pid)" == "$PID2" ]]
"$ADB" shell -n am start -n "$OEM/com.sogou.iot.b1pro.launcher.Launcher"
handshake "$PID2"
echo "OEM_LIFECYCLE_PASS=1"
echo "===== Idle resource sample (10 seconds) ====="
remote "cat /proc/$PID2/status; cat /proc/$PID2/stat" >"$T/idle-a"
sleep 10
remote "cat /proc/$PID2/status; cat /proc/$PID2/stat" >"$T/idle-b"
python3 - "$T/idle-a" "$T/idle-b" <<'PY'
import sys
def read(p):
 lines=open(p).read().splitlines()
 stat=lines[-1].rsplit(')',1)[1].split()
 status={l.split(':',1)[0]:l.split(':',1)[1].strip() for l in lines[:-1] if ':' in l}
 return int(stat[11])+int(stat[12]),status
a,sa=read(sys.argv[1]);b,sb=read(sys.argv[2])
print('IDLE_CPU_TICK_DELTA:',b-a,'WORKER_RSS:',sb.get('VmRSS'),'THREADS:',sb.get('Threads'))
PY
status
echo "AGENT_FOUNDATION_TEST_PASS=1"
