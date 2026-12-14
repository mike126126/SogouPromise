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
[[ "$OEM" == com.sogou.iot.dolphin.launcher ]] || { echo "v0.12 OEM mapping is validated for E2 only"; exit 1; }
DIR="/data/user/0/$OEM/files/sogoupromise-asr-poc"
STAMP="$(date +%Y%m%d-%H%M%S)"
TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT
Q="$DIR/queue-v11"
STAGE="$DIR/queue-stage-$STAMP"
R="/data/local/tmp/sogoupromise-queue-$STAMP"
remote() { "$ADB" shell -n "su -c '$1'"; }
command -v python3 >/dev/null
remote "test -d $Q/inbox && test -d $Q/jobs && test ! -e $DIR/test-oem-state && test ! -e $DIR/test-auto-resume"
MINUTES_TEST="${1:-10}"
case "$MINUTES_TEST" in 10) SEQ=000000000005;; 30) SEQ=000000000006;; 60) SEQ=000000000007;; *) echo "Use 10, 30 or 60 minutes"; exit 1;; esac

remote "cat $Q/queue-status.json" > "$TMP/previous.json"
python3 - "$TMP/previous.json" <<'PY'
import json,sys
r=json.load(open(sys.argv[1])); assert r["status"]=="drained" and r["pending"]==0
print("PASS: previous queue drained; all prior evidence retained")
PY
remote "set -e; test ! -e $Q/inbox/$SEQ; for f in $Q/jobs/$SEQ-* $Q/duplicates/$SEQ-*; do test ! -e \"\$f\"; done"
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
test "$count" -ge 9
echo "PASS: $count ALSA capture channels closed"
DEVICE
}
echo "===== Check recording idle before upgrade ====="
check_idle
echo "===== Select real historical OEM recording ====="
remote "cat $DIR/result.json" > "$TMP/baseline.json"
python3 - "$TMP" "$ADB" "$MINUTES_TEST" <<'PY'
import json,re,struct,subprocess,sys
from pathlib import Path
p=Path(sys.argv[1]); adb=sys.argv[2]; minutes=int(sys.argv[3])
low=minutes*60
high={10:20,30:45,60:90}[minutes]*60
preferred={10:12,30:35,60:65}[minutes]*60
base=json.loads((p/'baseline.json').read_text())
assert base['status']=='all_segments_confirmed' and base['audio_ms']==252380
paths=subprocess.check_output([adb,'shell','-n',"find /storage/emulated/0/ -type f -iname '*.wav'"],text=True).splitlines()
pattern=re.compile(r'/storage/emulated/0/\d{4}\.\d{2}/\d{2}\.\d{2}/\d{8}_\d{6}_[A-Za-z0-9_-]+\.wav',re.I)
paths=sorted({x.strip() for x in paths if pattern.fullmatch(x.strip())},reverse=True)
print('OEM date-directory WAV files:',len(paths),flush=True)
def header_duration(h):
    if len(h)<12 or h[:4]!=b'RIFF' or h[8:12]!=b'WAVE':return None
    at=12; rate=None
    while at+8<=len(h):
        tag,n=struct.unpack_from('<4sI',h,at); off=at+8
        if tag==b'fmt ' and n>=16 and off+16<=len(h):
            enc,channels,hz,byte_rate,align,bits=struct.unpack_from('<HHIIHH',h,off)
            if enc not in (1,3,65534) or not byte_rate:return None
            rate=byte_rate
        if tag==b'data':return n/rate if rate else None
        at=off+n+(n&1)
    return None
def pcm_samples(path):
    size=path.stat().st_size
    with path.open('rb') as f:
        h=f.read(12)
        assert h[:4]==b'RIFF' and h[8:12]==b'WAVE'
        limit=8+struct.unpack_from('<I',h,4)[0]
        assert limit<=size
        fmt=None; data=None
        while f.tell()+8<=limit:
            tag,n=struct.unpack('<4sI',f.read(8)); off=f.tell()
            assert off+n+(n&1)<=limit
            if tag==b'fmt ':
                assert n>=16 and fmt is None
                fmt=struct.unpack('<HHIIHH',f.read(16))
            elif tag==b'data':
                assert data is None
                data=n
            f.seek(off+n+(n&1))
        assert fmt==(1,1,16000,32000,2,16) and data and data%2==0
        return data//2
candidates=[]
for name in paths:
    try:
        h=subprocess.check_output([adb,'exec-out','head','-c','65536',name],stderr=subprocess.DEVNULL,timeout=10)
        d=header_duration(h)
        if d is not None and low-1<=d<=high+1:
            candidates.append((abs(d-preferred),name,d))
    except (OSError,subprocess.SubprocessError,ValueError,struct.error):
        continue
print('Matching header candidates:',len(candidates),flush=True)
for _,name,d in sorted(candidates):
    src=p/'source.wav'; out=p/'long.wav'
    for f in (src,out):
        if f.exists():f.unlink()
    try:
        print('Selected candidate:',name,'header_seconds=',round(d,3),flush=True)
        subprocess.run([adb,'pull',name,str(src)],check=True)
        subprocess.run(['/usr/bin/afconvert','-f','WAVE','-d','LEI16@16000','-c','1',str(src),str(out)],check=True)
        samples=pcm_samples(out)
        if not low*16000<=samples<=high*16000:raise ValueError('Converted duration outside target range')
        (p/'selection.json').write_text(json.dumps({'source':name,'samples':samples,'audio_ms':samples*1000//16000}))
        print('PASS: real recording, seconds=',samples/16000,'samples=',samples,flush=True)
        break
    except (OSError,subprocess.SubprocessError,ValueError,AssertionError,struct.error) as e:
        print('Candidate rejected:',e,flush=True)
else:
    sys.exit('FAIL: no matching real OEM WAV; no synthetic fallback or device changes')
PY
TARGET_SAMPLES=$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["samples"])' "$TMP/selection.json")
TARGET_MS=$((TARGET_SAMPLES/16))
CUT_MS=$((TARGET_MS/2))
echo "PASS: actual duration $TARGET_MS ms, $TARGET_SAMPLES samples"
HASH=$(shasum -a 256 "$TMP/long.wav" | awk '{print $1}')
remote "set -e; for f in $Q/jobs/*-$HASH $Q/duplicates/*-$HASH; do test ! -e \"\$f\"; done"
echo "===== Upgrade without uninstall ====="
"$ADB" install -r "$HERE/SogouPromise-ASR-Probe.apk"
"$ADB" shell -n dumpsys package "$PKG" | grep 'versionName=0.12-poc'
APK="$("$ADB" shell -n pm path "$PKG" | tr -d '\r' | sed -n 's/^package://p' | head -n 1)"
[[ "$APK" =~ ^/data/app/[a-zA-Z0-9._/+=-]+/base\.apk$ ]]
echo "===== Enable and validate LSPosed scope ====="
"$ADB" shell -n "su -c 'CLASSPATH=$APK app_process /system/bin org.sogoupromise.asrpoc.ScopeTool $APK $OEM'"
JOB="$Q/jobs/$SEQ-$HASH"
echo "===== Upload as shell user (private staging) ====="
"$ADB" shell -n "umask 077; mkdir $R && test -w $R"
"$ADB" push "$TMP/long.wav" "$R/long.wav"
echo "===== Stage new job without altering previous jobs ====="
check_idle
"$ADB" shell -n am force-stop "$OEM"
remote "set -e
test ! -e $Q/inbox/$SEQ
test ! -e $JOB
mkdir $STAGE
cp $R/long.wav $STAGE/working.wav
chown -R 1000:1000 $STAGE
chmod 700 $STAGE
chmod 600 $STAGE/working.wav
mv $STAGE $Q/inbox/$SEQ
rm -f $R/long.wav
rmdir $R
rm -f $DIR/ready-v12.txt"
echo "===== Reboot to activate v0.12 ====="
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
  if remote "test -s $DIR/ready-v12.txt"; then READY=1; break; fi
  sleep 2
done
[[ "$READY" == 1 ]]
remote "cat $DIR/ready-v12.txt"
echo "===== Await halfway checkpoint ====="
read_progress() {
  remote "cat $JOB/progress.json 2>/dev/null" > "$TMP/progress.json" || true
  python3 - "$TMP/progress.json" <<'PY'
import sys,json
try:
    r=json.load(open(sys.argv[1]))
    print(r['confirmed_audio_ms'] if r['status']=='running' else 0)
except Exception: print(0)
PY
}
LIMIT=$((TARGET_MS/1000*3/10+30))
FIRST=0
for i in $(seq 1 "$LIMIT"); do
  if remote "test -s $JOB/result.json"; then echo "FAIL: unexpected terminal result"; exit 1; fi
  MS=$(read_progress)
  echo "confirmed_ms=$MS / $TARGET_MS"
  "$ADB" shell -n dumpsys meminfo "$OEM" | grep -E 'TOTAL:|^ *Native Heap ' || true
  if [[ "$MS" -ge "$CUT_MS" && "$MS" -lt "$TARGET_MS" ]]; then FIRST=1; break; fi
  sleep 10
done
[[ "$FIRST" == 1 ]]
PID1=$("$ADB" shell -n pidof "$OEM" | tr -d '\r')
echo "===== Controlled process exit beyond halfway ====="
check_idle
"$ADB" shell -n am force-stop "$OEM"
sleep 1
[[ -z "$("$ADB" shell -n pidof "$OEM" 2>/dev/null || true)" ]]
remote "set -e
test ! -e $JOB/result.json
if test -f $JOB/checkpoint.json.bak; then cat $JOB/checkpoint.json.bak; else cat $JOB/checkpoint.json; fi" > "$TMP/checkpoint.json"
COUNT=$(python3 - "$TMP/checkpoint.json" "$HASH" "$CUT_MS" "$TARGET_SAMPLES" <<'PY'
import sys,json
c=json.load(open(sys.argv[1]))
assert c['schema']==2 and c['sha256']==sys.argv[2]
assert int(sys.argv[3])*16<=c['next_sample']<int(sys.argv[4])
assert c['samples']==int(sys.argv[4]) and c['segment_count']>0
print(c['segment_count'])
PY
)
echo "PASS: schema-2 checkpoint with $COUNT committed segments"
mkdir "$TMP/prefix"
for i in $(seq 0 $((COUNT-1))); do
  N=$(printf '%06d.json' "$i")
  remote "set -e; if test -f $JOB/confirmed-segments-v2/$N.bak; then cat $JOB/confirmed-segments-v2/$N.bak; else cat $JOB/confirmed-segments-v2/$N; fi" > "$TMP/prefix/$N"
done
launch
echo "===== Resume remaining long audio ====="
DONE=0
for i in $(seq 1 "$LIMIT"); do
  remote "cat $Q/queue-status.json" > "$TMP/status.json"
  if grep -Eq '"(unsafe_engine|deferred)"' "$TMP/status.json"; then cat "$TMP/status.json"; exit 1; fi
  if remote "test -s $JOB/result.json" && grep -q '"drained"' "$TMP/status.json"; then DONE=1; break; fi
  MS=$(read_progress)
  echo "confirmed_ms=$MS / $TARGET_MS"
  "$ADB" shell -n dumpsys meminfo "$OEM" | grep -E 'TOTAL:|^ *Native Heap ' || true
  sleep 10
done
[[ "$DONE" == 1 ]]
PID2=$("$ADB" shell -n pidof "$OEM" | tr -d '\r')
[[ -n "$PID1" && -n "$PID2" && "$PID1" != "$PID2" ]]
remote "cat $JOB/result.json" > "$TMP/final.json"
remote "cat $JOB/checkpoint.json" > "$TMP/final-checkpoint.json"
remote "cat $DIR/result.json" > "$TMP/baseline-after.json"
python3 - "$TMP" "$TARGET_MS" "$HASH" "$TARGET_SAMPLES" <<'PY'
import json,sys
from pathlib import Path
p=Path(sys.argv[1]); ms=int(sys.argv[2]); h=sys.argv[3]; samples=int(sys.argv[4])
def load(n):return json.loads((p/n).read_text())
base=load('previous.json'); q=load('status.json'); c=load('checkpoint.json'); r=load('final.json'); f=load('final-checkpoint.json')
assert (p/'baseline.json').read_bytes()==(p/'baseline-after.json').read_bytes()
assert q['status']=='drained' and q['pending']==0 and q['completed']==base['completed']+1
assert q['failed']==base['failed'] and q['duplicates']==base['duplicates']
assert r['status']=='all_segments_confirmed' and r['audio_ms']==r['confirmed_audio_ms']==ms
assert r['input_sha256']==h==c['sha256']==f['sha256']
assert r['recovered_from_ms']==c['next_sample']*1000//16000
assert r['last_attempt']['attempt_start_ms']==r['recovered_from_ms']
assert r['last_attempt']['job_destroy_ok'] and r['last_attempt']['attempt_cleanup_ok']
prefix=[json.loads(x.read_text()) for x in sorted((p/'prefix').glob('*.json'))]
assert len(prefix)==c['segment_count'] and r['segments'][:len(prefix)]==prefix
pos=0
for s in r['segments']:
    assert s['confirmed'] and s['cleanup_ok'] and s['start_sample']==pos and s['end_sample']>pos
    pos=s['end_sample']
assert pos==samples==f['next_sample'] and f['schema']==2 and f['segment_count']==len(r['segments'])
a=r['last_attempt']
print('duration_ms=',ms,'recovered_from_ms=',r['recovered_from_ms'],'segments=',len(r['segments']))
print('checkpoint_schema=',f['schema'],'manifest_bytes=',(p/'final-checkpoint.json').stat().st_size)
print('last_attempt_ms=',a['total_ms'],'rss_peak_kib=',a.get('rss_sampled_peak_kib'))
print('native_before_destroy=',a.get('memory_before_job_destroy'),'native_after_destroy=',a.get('memory_after_job_destroy'))
print('PASS: committed prefix unchanged, no gaps or overlaps, prior benchmark intact')
print('LONG_AUDIO_TEST_PASS=1')
PY
echo "===== PSS after 60 seconds ====="
sleep 60
"$ADB" shell -n dumpsys meminfo "$OEM" | head -n 40 || true
echo "===== Queue log ====="
remote "grep SogouASRProbe /data/adb/lspd/log/modules_*.log | tail -n 30"
echo "===== Finished; source and evidence retained ====="
