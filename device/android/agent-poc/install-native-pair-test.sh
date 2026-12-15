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
s=json.load(open(sys.argv[1]));assert s['version']=='0.18-poc' and s['uid']==65534 and s['config']['engine']=='local' and not s.get('tasks')
assert any(t['state']=='local_done' for t in s.get('recordings',[]))
assert all(t['state'] not in ('pending_local','waiting_cloud') for t in s.get('recordings',[]))
print('PASS: previous Agent state ready')
PY
 remote "test -f $M/module.prop && test ! -e $M/disable && test ! -e /data/adb/modules_update/sogoupromise_agent_poc"
 remote "$B pair_status" >"$T/old-pair.json"
 python3 - "$T/old-pair.json" <<'PY'
import json,sys
s=json.load(open(sys.argv[1]));assert s['ok'] and s['version']=='0.18-poc'
assert s['pair']['state'] in ('unconfigured','unbound','bound')
print('PASS: existing Agent pairing state retained')
PY
 STAMP=$(date +%Y%m%d-%H%M%S)
 BACKUP="/data/adb/sogoupromise-agent-v18-backup-$STAMP"
 remote "umask 077; mkdir $BACKUP && cp /data/local/sogoupromise-agent-v16/state.json $BACKUP/state.json && cp /data/local/sogoupromise-agent-v16/cloud-binding.json $BACKUP/cloud-binding.json && cp $M/module.prop $BACKUP/module.prop && chmod 600 $BACKUP/cloud-binding.json"
 echo "Previous private Agent state backup: $BACKUP"
 STAGE="/data/local/tmp/sogoupromise-agent-v182-$$.zip"
 "$ADB" push "$HERE/SogouPromise-Agent-Magisk.zip" "$STAGE"
 remote "magisk --install-module $STAGE"
 remote "rm -f $STAGE"
 "$ADB" install -r "$HERE/SogouPromise-ASR-Probe.apk"
 "$ADB" shell -n dumpsys package org.sogoupromise.asrpoc | grep -F 'versionName=0.18.2-poc'
 APK="$("$ADB" shell -n pm path org.sogoupromise.asrpoc | tr -d '\r' | sed -n 's/^package://p' | head -n 1)"
 [[ "$APK" =~ ^/data/app/[a-zA-Z0-9._/+=-]+/base\.apk$ ]]
 remote "CLASSPATH=$APK app_process /system/bin org.sogoupromise.asrpoc.ScopeTool $APK $OEM"
 check_idle
 remote "rm -f $D/ready-v182.txt $D/agent-v182-handshake.json $D/agent-v182-handshake.json.bak $D/pair-v182-page.txt $D/pair-v182-qr.txt $D/pair-v182-bound.txt"
 "$ADB" reboot
 "$ADB" wait-for-device
 BOOT=0
 for i in $(seq 1 120); do
  if [[ "$("$ADB" shell -n getprop sys.boot_completed 2>/dev/null | tr -d '\r' || true)" == 1 ]]; then BOOT=1;break;fi
  sleep 2
 done
 [[ "$BOOT" == 1 ]]
 for i in $(seq 1 60); do
  if status >"$T/new.json" 2>/dev/null && python3 -c 'import json,sys;s=json.load(open(sys.argv[1]));assert s["version"]=="0.18.2-poc" and s["uid"]==65534' "$T/new.json"; then break;fi
  sleep 2
 done
 python3 - "$T/old.json" "$T/new.json" <<'PY'
import json,sys
a,b=[json.load(open(p)) for p in sys.argv[1:]]
assert b['version']=='0.18.2-poc' and a['config']==b['config'] and a.get('recordings',[])==b.get('recordings',[])
assert a.get('tasks',[])==b.get('tasks',[])
print('AGENT_STATE_PRESERVED=1')
PY
 remote "$B pair_status" >"$T/pair.json"
 python3 - "$T/pair.json" "$T/old-pair.json" <<'PY'
import json,re,sys
p=json.load(open(sys.argv[1]))
assert p['ok'] and p['version']=='0.18.2-poc' and p['uid']==65534
v=p['pair'];assert re.fullmatch('[a-f0-9]{32}',v['device_id'])
old=json.load(open(sys.argv[2]))['pair'];assert old['device_id']==v['device_id'] and old['server_origin']==v['server_origin'] and old['bound']==v['bound']
assert 'qr_png' not in v and 'device_token' not in v
print('PAIR_FOUNDATION_READY=1',{'state':v['state'],'device_id':v['device_id']})
PY
 remote "ls -ln /data/local/sogoupromise-agent-v16/cloud-binding.json"
 "$ADB" shell -n input keyevent 224
 "$ADB" shell -n am start -n "$OEM/com.sogou.iot.b1pro.launcher.Launcher"
 for i in $(seq 1 60); do
  if remote "test -s $D/ready-v182.txt && test -s $D/agent-v182-handshake.json"; then break;fi
  sleep 2
 done
 remote "cat $D/ready-v182.txt"
 remote "cat $D/agent-v182-handshake.json" >"$T/h.json"
 python3 - "$T/h.json" "$T/new.json" <<'PY'
import json,sys
h,s=[json.load(open(p)) for p in sys.argv[1:]]
assert h['protocol']=='0.18.2-poc' and h['agent_pid']==s['pid'] and h['agent_uid']==65534 and h['oem_uid']==1000
print('OEM_HANDSHAKE_PASS=1')
PY
 echo "SETUP_PASS=1 — reopen original 多端同步. Do not unbind or scan again if already bound."
 exit 0
fi
if [[ "$MODE" == page ]]; then
 remote "cat $D/ready-v182.txt"
 remote "cat $D/pair-v182-page.txt" || {
  echo "PAIR_PAGE_NOT_ATTACHED"
  remote "grep -h SogouASRProbe /data/adb/lspd/log/modules*.log | tail -n 30" || true
  exit 1
 }
 echo "PAIR_PAGE_ATTACHED=1"
 exit 0
fi
[[ "$MODE" == inspect ]]
python3 - "$ADB" "$D" "$B" <<'PY'
import json,subprocess,sys
adb,d,b=sys.argv[1:]
def remote(cmd):
 return subprocess.check_output([adb,'shell','-n',"su -c '"+cmd+"'"],text=True).strip()
def marker(name):
 try:return remote('cat '+d+'/'+name+' 2>/dev/null')
 except subprocess.CalledProcessError:return ''
p=json.loads(remote(b+' pair_status'));s=json.loads(remote(b+' status'))
v=p['pair'];assert 'qr_png' not in v and 'device_token' not in v
page=marker('pair-v182-page.txt')
print('PAIR_STATE:',{k:v.get(k) for k in ['state','bound','online','message','device_id']})
print('OEM_PAGE:',page)
print('LOCAL_TASKS:',{'engine':s['config']['engine'],'completed':sum(x['state']=='local_done' for x in s.get('recordings',[]))})
ok=bool(p['version']=='0.18.2-poc' and p['uid']==65534 and v['bound'] and page.startswith('opened native_original_8_views native_guide_buttons'))
print('NATIVE_PAIR_UI_TEST_PASS='+str(int(ok)))
print('DEVICE_MODEL_REPORTED='+str(int(v.get('online',False) and '设备型号 E2 已确认' in v.get('message',''))))
sys.exit(0 if ok else 1)
PY
