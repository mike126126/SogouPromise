#!/usr/bin/env bash
set -Eeuo pipefail
trap 'echo "FAIL: line $LINENO exit=$?" >&2' ERR
HERE="$(cd "$(dirname "$0")" && pwd)"
ADB="${ADB:-$HOME/Downloads/platform-tools/adb}"
PKG=org.sogoupromise.asrpoc
OEM=com.sogou.iot.dolphin.launcher
if [[ ! -x "$ADB" ]]; then echo "ADB not found"; exit 1; fi
"$ADB" get-state
if ! "$ADB" shell -n pm path "$OEM" | grep -q '^package:'; then OEM=com.sogou.iot.b1pro.launcher; fi
"$ADB" shell -n pm path "$OEM" | grep -q '^package:'
[[ "$OEM" == com.sogou.iot.dolphin.launcher ]] || { echo "v0.11 OEM mapping is validated for E2 only"; exit 1; }
DIR="/data/user/0/$OEM/files/sogoupromise-asr-poc"
STAMP="$(date +%Y%m%d-%H%M%S)"
TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT
Q="$DIR/queue-v11"
STAGE="$DIR/queue-stage-$STAMP"
R="/data/local/tmp/sogoupromise-queue-$STAMP"
remote() { "$ADB" shell -n "su -c '$1'"; }
command -v python3 >/dev/null
remote "test ! -e $Q && test ! -e $DIR/test-oem-state && test ! -e $DIR/test-auto-resume"
echo "===== Verify APK and fixed signer ====="
(cd "$HERE" && shasum -a 256 -c SHA256SUMS)
grep -Fx 'Signer #1 certificate SHA-256 digest: d07c48475da476bc5b3c5b5593f8b6855ef6e29d5d393a62ff9aa8731ed091f2' "$HERE/SIGNER.txt"
echo "===== Check current test files ====="
"$ADB" shell -n "su -c 'test -f $DIR/working.wav && test -f $DIR/result.json && test ! -e $DIR/request.wav && test ! -e $DIR/cancel.request && test -f /data/adb/modules/s1_offline_translation/disable'"
check_idle() {
  "$ADB" shell -T "su -c 'sh -s'" <<'DEVICE'
set -e
count=0
for f in /proc/asound/card*/pcm*c/sub*/status; do
  test -f "$f" || continue
  state=$(head -n 1 "$f")
  if [ "$state" != closed ]; then
    echo "FAIL: capture not closed: $f $state" >&2
    exit 1
  fi
  count=$((count+1))
done
test "$count" -gt 0
echo "PASS: $count ALSA capture channels closed"
DEVICE
}
echo "===== Check recording idle before upgrade ====="
check_idle
echo "===== Upgrade without uninstall ====="
"$ADB" install -r "$HERE/SogouPromise-ASR-Probe.apk"
"$ADB" shell -n dumpsys package "$PKG" | grep 'versionName=0.11-poc'
APK="$("$ADB" shell -n pm path "$PKG" | tr -d '\r' | sed -n 's/^package://p' | head -n 1)"
[[ "$APK" =~ ^/data/app/[a-zA-Z0-9._/+=-]+/base\.apk$ ]]
echo "===== Enable and validate LSPosed scope ====="
"$ADB" shell -n "su -c 'CLASSPATH=$APK app_process /system/bin org.sogoupromise.asrpoc.ScopeTool $APK $OEM'"
echo "===== Prepare two distinct speech clips, one invalid WAV and one duplicate ====="
remote "cat $DIR/working.wav" > "$TMP/source.wav"
remote "cat $DIR/result.json" > "$TMP/baseline.json"
python3 - "$TMP" <<'PY'
import json, sys, struct, wave, hashlib
from pathlib import Path
p=Path(sys.argv[1])
r=json.loads((p/'baseline.json').read_text())
assert r['status']=='all_segments_confirmed' and r['audio_ms']==252380
raw=(p/'source.wav').read_bytes()
assert hashlib.sha256(raw).hexdigest()==r['input_sha256']
assert raw[:4]==b'RIFF' and raw[8:12]==b'WAVE'
at=12; data=None; fmt=None
while at+8<=len(raw):
    tag,n=struct.unpack_from('<4sI',raw,at)
    off=at+8
    assert off+n<=len(raw)
    if tag==b'fmt ': fmt=struct.unpack_from('<HHIIHH',raw,off)
    if tag==b'data': data=raw[off:off+n]
    at=off+n+(n&1)
assert fmt==(1,1,16000,32000,2,16) and len(data)==252380*32
for name,start,length in [('a',0,65),('b',90,15)]:
    with wave.open(str(p/(name+'.wav')),'wb') as w:
        w.setparams((1,2,16000,0,'NONE','not compressed'))
        w.writeframes(data[start*32000:(start+length)*32000])
(p/'bad.wav').write_bytes(b'not-a-wave')
print('PASS: source fingerprint, 65s + 15s speech fixtures')
PY
check_idle
"$ADB" shell -n "umask 077; mkdir $R && test -w $R"
echo "PASS: shell-owned writable upload directory"
for name in a b bad; do
  "$ADB" push "$TMP/$name.wav" "$R/$name.wav"
done
echo "===== Stage private queue without modifying prior benchmark ====="
remote "set -e
test ! -e $Q
mkdir -p $STAGE/inbox
for n in 000000000001 000000000002 000000000003 000000000004; do mkdir $STAGE/inbox/\$n; done
cp $R/a.wav $STAGE/inbox/000000000001/working.wav
cp $R/bad.wav $STAGE/inbox/000000000002/working.wav
cp $R/a.wav $STAGE/inbox/000000000003/working.wav
cp $R/b.wav $STAGE/inbox/000000000004/working.wav
chown -R 1000:1000 $STAGE
chmod 700 $STAGE $STAGE/inbox $STAGE/inbox/*
chmod 600 $STAGE/inbox/*/working.wav
mv $STAGE $Q
rm -rf $R
rm -f $DIR/ready-v11.txt
"
echo "===== Reboot to activate fixed-signer upgrade ====="
check_idle
"$ADB" reboot
"$ADB" wait-for-device
BOOT=0
for i in $(seq 1 120); do
  if [[ "$("$ADB" shell -n getprop sys.boot_completed 2>/dev/null | tr -d '\r' || true)" == 1 ]]; then BOOT=1; break; fi
  sleep 2
done
[[ "$BOOT" == 1 ]]
launch() {
  "$ADB" shell -n input keyevent 224
  "$ADB" shell -n am start -n "$OEM/com.sogou.iot.b1pro.launcher.Launcher"
}
launch
READY=0
for i in $(seq 1 60); do
  if remote "test -s $DIR/ready-v11.txt"; then READY=1; break; fi
  sleep 2
done
[[ "$READY" == 1 ]]
remote "cat $DIR/ready-v11.txt"
A="000000000001-$(shasum -a 256 "$TMP/a.wav" | awk '{print $1}')"
BAD="000000000002-$(shasum -a 256 "$TMP/bad.wav" | awk '{print $1}')"
B="000000000004-$(shasum -a 256 "$TMP/b.wav" | awk '{print $1}')"
echo "===== Wait for first job checkpoint ====="
FIRST=0
for i in $(seq 1 120); do
  remote "cat $Q/jobs/$A/progress.json 2>/dev/null" > "$TMP/progress.json" || true
  if python3 - "$TMP/progress.json" <<'PY'
import sys,json
try:
    r=json.load(open(sys.argv[1]))
    sys.exit(0 if r['status']=='running' and 0<r['confirmed_audio_ms']<65000 else 1)
except Exception: sys.exit(1)
PY
  then FIRST=1; break; fi
  sleep 1
done
[[ "$FIRST" == 1 ]]
PID1=$("$ADB" shell -n pidof "$OEM" | tr -d '\r')
echo "===== Simulate controlled process exit at checkpoint ====="
check_idle
"$ADB" shell -n am force-stop "$OEM"
sleep 1
[[ -z "$("$ADB" shell -n pidof "$OEM" 2>/dev/null || true)" ]]
remote "set -e
test ! -e $Q/jobs/$A/result.json
if test -f $Q/jobs/$A/checkpoint.json.bak; then cat $Q/jobs/$A/checkpoint.json.bak; else cat $Q/jobs/$A/checkpoint.json; fi" > "$TMP/checkpoint.json"
python3 - "$TMP/checkpoint.json" <<'PY'
import sys,json
c=json.load(open(sys.argv[1]))
assert 0<c['next_sample']<c['samples']
print('PASS: saved checkpoint ms',c['next_sample']*1000//16000)
PY
launch
echo "===== Wait for queue to drain ====="
DONE=0
for i in $(seq 1 300); do
  remote "cat $Q/queue-status.json 2>/dev/null" > "$TMP/status.json" || true
  cat "$TMP/status.json"
  if grep -q '"drained"' "$TMP/status.json"; then DONE=1; break; fi
  if grep -Eq '"(unsafe_engine|deferred)"' "$TMP/status.json"; then echo "FAIL: queue blocked"; exit 1; fi
  sleep 2
done
[[ "$DONE" == 1 ]]
PID2=$("$ADB" shell -n pidof "$OEM" | tr -d '\r')
[[ -n "$PID1" && -n "$PID2" && "$PID1" != "$PID2" ]]
for pair in "a:$A" "bad:$BAD" "b:$B"; do
  remote "cat $Q/jobs/${pair#*:}/result.json" > "$TMP/${pair%%:*}.json"
done
python3 - "$TMP" <<'PY'
import json,sys,hashlib
from pathlib import Path
p=Path(sys.argv[1])
def load(n): return json.loads((p/n).read_text())
q=load('status.json'); c=load('checkpoint.json')
assert q['status']=='drained' and q['completed']==2 and q['failed']==1 and q['duplicates']==1 and q['pending']==0
for name,ms in [('a',65000),('b',15000)]:
    r=load(name+'.json')
    assert r['status']=='all_segments_confirmed' and r['audio_ms']==r['confirmed_audio_ms']==ms
    assert r['input_sha256']==hashlib.sha256((p/(name+'.wav')).read_bytes()).hexdigest()
    assert r['last_attempt']['job_destroy_ok'] and r['last_attempt']['attempt_cleanup_ok']
    pos=0
    for s in r['segments']:
        assert s['confirmed'] and s['cleanup_ok'] and s['start_sample']==pos and s['end_sample']>pos
        pos=s['end_sample']
    assert pos==ms*16
    if name=='a':
        assert r['segments'][:len(c['segments'])]==c['segments']
        assert r['recovered_from_ms']==c['next_sample']*1000//16000
    print(name, 'PASS', ms, 'ms', 'recovered_from_ms',r['recovered_from_ms'],'segments',len(r['segments']))
bad=load('bad.json')
assert bad['status']=='error' and 'error' in bad
print('Invalid WAV isolated:',bad['error'])
print('QUEUE_TEST_PASS=1')
PY
echo "===== PSS after 60 seconds ====="
sleep 60
"$ADB" shell -n dumpsys meminfo "$OEM" | head -n 40 || true
echo "===== Queue log ====="
remote "grep SogouASRProbe /data/adb/lspd/log/modules_*.log | tail -n 50"
echo "===== Finished; original benchmark and queue evidence retained ====="
