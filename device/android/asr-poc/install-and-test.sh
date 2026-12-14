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
[[ "$OEM" == com.sogou.iot.dolphin.launcher ]] || { echo "v0.13 OEM mapping is validated for E2 only"; exit 1; }
DIR="/data/user/0/$OEM/files/sogoupromise-asr-poc"
STAMP="$(date +%Y%m%d-%H%M%S)"
TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT
Q="$DIR/queue-v11"
STAGE="$DIR/queue-stage-$STAMP"
R="/data/local/tmp/sogoupromise-queue-$STAMP"
remote() { "$ADB" shell -n "su -c '$1'"; }
command -v python3 >/dev/null

MODE="${1:-install}"
if [[ "$MODE" == inspect ]]; then
  remote "cat $Q/queue-status.json" > "$TMP/status.json"
  for SEQ in 000000000008 000000000009; do
    JOB=$(remote "for f in $Q/jobs/$SEQ-*; do if test -d \"\$f\"; then echo \"\$f\"; fi; done" | tr -d '\r')
    [[ "$JOB" =~ ^/data/user/0/com\.sogou\.iot\.dolphin\.launcher/files/sogoupromise-asr-poc/queue-v11/jobs/[0-9]{12}-[a-f0-9]{64}$ ]] || { echo "Missing or unclaimed job $SEQ"; exit 1; }
    remote "cat $JOB/progress.json" > "$TMP/$SEQ-progress.json"
    remote "cat $JOB/result.json 2>/dev/null" > "$TMP/$SEQ-result.json" || true
    remote "cat $JOB/last-power-defer.json 2>/dev/null" > "$TMP/$SEQ-defer.json" || true
  done
  "$ADB" shell -n dumpsys power > "$TMP/power.txt"
  python3 - "$TMP" <<'PY'
import json,sys
from pathlib import Path
p=Path(sys.argv[1])
q=json.loads((p/'status.json').read_text());print('QUEUE:',q)
all_done=True; off_battery=False; preempt=False; paused=False; good=True
for seq in ('000000000008','000000000009'):
    progress=json.loads((p/(seq+'-progress.json')).read_text());print(seq,'PROGRESS:',progress)
    d=p/(seq+'-defer.json')
    if d.stat().st_size:
        r=json.loads(d.read_text());print('POWER_DEFER:',r.get('status'),r.get('power_signal'),r.get('wake_lock_released'))
    f=p/(seq+'-result.json')
    if not f.stat().st_size:all_done=False;continue
    r=json.loads(f.read_text())
    print(seq,'status=',r.get('status'),'duration_ms=',r.get('audio_ms'),'confirmed_ms=',r.get('confirmed_audio_ms'),'segments=',r.get('segment_count'))
    good &= r.get('status')=='all_segments_confirmed' and r.get('audio_ms')==r.get('confirmed_audio_ms')
    pos=0
    for seg in r.get('segments',[]):
        good &= seg.get('confirmed') is True and seg.get('cleanup_ok') is True and seg.get('start_sample')==pos
        pos=seg['end_sample']
    good &= pos*1000//16000==r.get('audio_ms')
    for a in r.get('attempts',[]):
        print('ATTEMPT:',a.get('status'),'lease_acquisitions=',a.get('wake_lock_acquisitions'),'released=',a.get('wake_lock_released'),'guard=',a.get('guard_last_signal'))
        good &= a.get('wake_lock_released') is True and a.get('job_destroy_ok') is True and a.get('attempt_cleanup_ok') is True
        preempt |= a.get('status')=='recording_guard_stop'
        for s in a.get('power_samples',[]):
            print('POWER_SAMPLE:',s)
            off_battery |= s.get('plugged')==0 and s.get('interactive') is False
    for event in r.get('wait_events',[]):
        print('WAIT:',event)
        signal=event.get('signal','')
        paused |= 'pause=true' in signal or 'state=3' in signal
print('OFF_BATTERY_NONINTERACTIVE_SAMPLE=',int(off_battery),'RECORDING_PREEMPTION=',int(preempt),'PAUSE_SIGNAL=',int(paused))
held=[x.strip() for x in (p/'power.txt').read_text().splitlines() if 'SogouPromise:OfflineASR' in x and 'PARTIAL_WAKE_LOCK' in x]
print('CURRENT_ASR_WAKE_LOCKS:',held)
if all_done and good and q['status']=='drained' and q['pending']==0 and not held:
    print('POWER_QUEUE_COMPLETION_PASS=1')
else:
    print('POWER_QUEUE_COMPLETION_PASS=0 (pending or failed; inspect progress)')
if all_done and good and off_battery and preempt and paused and not held:
    print('DETACHED_PREEMPTION_EVIDENCE=1')
PY
  exit 0
fi
[[ "$MODE" == install ]] || { echo "Use install or inspect"; exit 1; }
remote "test -d $Q/inbox && test -d $Q/jobs && test -f /data/adb/modules/s1_offline_translation/disable && test ! -e $DIR/test-oem-state && test ! -e $DIR/test-auto-resume && test ! -e $DIR/cancel.request"
(cd "$HERE" && shasum -a 256 -c SHA256SUMS)
grep -Fx 'Signer #1 certificate SHA-256 digest: d07c48475da476bc5b3c5b5593f8b6855ef6e29d5d393a62ff9aa8731ed091f2' "$HERE/SIGNER.txt"
remote "cat $Q/queue-status.json" > "$TMP/previous.json"
python3 - "$TMP/previous.json" <<'PY'
import json,sys
q=json.load(open(sys.argv[1]));assert q['status']=='drained' and q['pending']==0
PY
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

check_idle
remote "ls -1 $Q/jobs $Q/duplicates" > "$TMP/existing-jobs.txt"
for SEQ in 000000000008 000000000009; do
  remote "set -e; test ! -e $Q/inbox/$SEQ; for f in $Q/jobs/$SEQ-* $Q/duplicates/$SEQ-*; do test ! -e \"\$f\"; done"
  mkdir "$TMP/$SEQ"
  remote "cat $DIR/result.json" > "$TMP/$SEQ/baseline.json"
  if [[ "$SEQ" == 000000000008 ]]; then MINUTES_TEST=5; else MINUTES_TEST=2; fi
python3 - "$TMP/$SEQ" "$ADB" "$MINUTES_TEST" <<'PY'
import hashlib,json,re,struct,subprocess,sys
from pathlib import Path
p=Path(sys.argv[1]); adb=sys.argv[2]; minutes=int(sys.argv[3])
low={5:300,2:15}[minutes]
high={5:600,2:1200}[minutes]
preferred={5:420,2:180}[minutes]
existing=set(re.findall(r"(?m)^\d{12}-([a-f0-9]{64})\s*$",(p.parent/"existing-jobs.txt").read_text()))
excluded_source=None
if minutes==2:
    first=json.loads((p.parent/"000000000008"/"selection.json").read_text())
    excluded_source=first["source"]
    existing.add(first["sha256"])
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
    if name==excluded_source:continue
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
        digest=hashlib.sha256()
        with out.open('rb') as f:
            for block in iter(lambda:f.read(1024*1024),b''):digest.update(block)
        sha=digest.hexdigest()
        if sha in existing:
            print('Skipping previously queued or first-job audio:',name,flush=True)
            continue
        (p/'selection.json').write_text(json.dumps({'source':name,'samples':samples,'audio_ms':samples*1000//16000,'sha256':sha}))
        print('PASS: real recording, seconds=',samples/16000,'samples=',samples,flush=True)
        break
    except (OSError,subprocess.SubprocessError,ValueError,AssertionError,struct.error) as e:
        print('Candidate rejected:',e,flush=True)
else:
    sys.exit('FAIL: no matching real OEM WAV; no synthetic fallback or device changes')
PY

  HASH=$(shasum -a 256 "$TMP/$SEQ/long.wav" | awk '{print $1}')
  remote "set -e; for f in $Q/jobs/*-$HASH $Q/duplicates/*-$HASH; do test ! -e \"\$f\"; done"
done
[[ "$(shasum -a 256 "$TMP/000000000008/long.wav" | awk '{print $1}')" != "$(shasum -a 256 "$TMP/000000000009/long.wav" | awk '{print $1}')" ]]
check_idle
echo "===== Upgrade without uninstall ====="
"$ADB" install -r "$HERE/SogouPromise-ASR-Probe.apk"
"$ADB" shell -n dumpsys package "$PKG" | grep 'versionName=0.13-poc'
APK="$("$ADB" shell -n pm path "$PKG" | tr -d '\r' | sed -n 's/^package://p' | head -n 1)"
[[ "$APK" =~ ^/data/app/[a-zA-Z0-9._/+=-]+/base\.apk$ ]]
echo "===== Enable and validate LSPosed scope ====="
"$ADB" shell -n "su -c 'CLASSPATH=$APK app_process /system/bin org.sogoupromise.asrpoc.ScopeTool $APK $OEM'"

"$ADB" shell -n "umask 077; mkdir $R && test -w $R"
for SEQ in 000000000008 000000000009; do
  "$ADB" push "$TMP/$SEQ/long.wav" "$R/$SEQ.wav"
done
check_idle
"$ADB" shell -n am force-stop "$OEM"
remote "set -e; mkdir $STAGE; for n in 000000000008 000000000009; do mkdir $STAGE/\$n; cp $R/\$n.wav $STAGE/\$n/working.wav; chown -R 1000:1000 $STAGE/\$n; chmod 700 $STAGE/\$n; chmod 600 $STAGE/\$n/working.wav; done; for n in 000000000008 000000000009; do test ! -e $Q/inbox/\$n; mv $STAGE/\$n $Q/inbox/\$n; done; rmdir $STAGE; rm -f $R/000000000008.wav $R/000000000009.wav; rmdir $R; rm -f $DIR/ready-v13.txt"
"$ADB" reboot
"$ADB" wait-for-device
BOOT=0
for i in $(seq 1 120); do
  if [[ "$("$ADB" shell -n getprop sys.boot_completed 2>/dev/null | tr -d '\r' || true)" == 1 ]]; then BOOT=1; break; fi
  sleep 2
done
[[ "$BOOT" == 1 ]]
"$ADB" shell -n input keyevent 224
"$ADB" shell -n am start -n "$OEM/com.sogou.iot.b1pro.launcher.Launcher"
for i in $(seq 1 90); do
  if remote "test -s $DIR/ready-v13.txt"; then
    remote "cat $DIR/ready-v13.txt"
    remote "cat $Q/queue-status.json"
    echo "SETUP_PASS=1 — unplug USB now; let the device screen turn off naturally."
    echo "During first job: record, pause for 15 seconds, resume, save. Then leave idle."
    echo "Reconnect after jobs finish; run this script with inspect."
    exit 0
  fi
  sleep 2
done
exit 1
