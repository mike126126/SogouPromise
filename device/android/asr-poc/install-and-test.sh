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
[[ "$OEM" == com.sogou.iot.dolphin.launcher ]] || { echo "v0.15.1 OEM mapping is validated for E2 only"; exit 1; }
DIR="/data/user/0/$OEM/files/sogoupromise-asr-poc"
STAMP="$(date +%Y%m%d-%H%M%S)"
TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT
Q="$DIR/queue-v11"
STAGE="$DIR/queue-stage-$STAMP"
R="/data/local/tmp/sogoupromise-queue-$STAMP"
remote() { "$ADB" shell -n "su -c '$1'"; }
command -v python3 >/dev/null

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


MODE="${1:-install}"
[[ "$MODE" == install || "$MODE" == inspect ]] || { echo "Use install or inspect"; exit 1; }
if [[ "$MODE" == install ]]; then
  (cd "$HERE" && shasum -a 256 -c SHA256SUMS)
  grep -Fx 'Signer #1 certificate SHA-256 digest: d07c48475da476bc5b3c5b5593f8b6855ef6e29d5d393a62ff9aa8731ed091f2' "$HERE/SIGNER.txt"
  remote "test -d $Q/inbox && test -d $Q/jobs && test -f /data/adb/modules/s1_offline_translation/disable && test -f $Q/history-v14-report.json && test ! -e $DIR/test-oem-state && test ! -e $DIR/cancel.request"
  remote "cat $Q/queue-status.json" > "$TMP/previous.json"
  python3 - "$TMP/previous.json" <<'PY'
import json,sys
q=json.load(open(sys.argv[1]))
assert q['status']=='drained' and q['pending']==0
print('PASS: previous queue drained',q)
PY
  check_idle
echo "===== Upgrade without uninstall ====="
"$ADB" install -r "$HERE/SogouPromise-ASR-Probe.apk"
"$ADB" shell -n dumpsys package "$PKG" | grep -F 'versionName=0.15.1-poc'
APK="$("$ADB" shell -n pm path "$PKG" | tr -d '\r' | sed -n 's/^package://p' | head -n 1)"
[[ "$APK" =~ ^/data/app/[a-zA-Z0-9._/+=-]+/base\.apk$ ]]
echo "===== Enable and validate LSPosed scope ====="
"$ADB" shell -n "su -c 'CLASSPATH=$APK app_process /system/bin org.sogoupromise.asrpoc.ScopeTool $APK $OEM'"



  check_idle
  remote "rm -f $DIR/ready-v151.txt $DIR/ready-v151-ui.txt $DIR/ready-v151-click.txt $DIR/ready-v151-transcript.txt"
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
    if remote "test -s $DIR/ready-v151.txt"; then
      remote "cat $DIR/ready-v151.txt"
      echo "SETUP_PASS=1 — open an original recording detail, then tap the original 立即转写 button."
      exit 0
    fi
    sleep 2
  done
  exit 1
fi
echo "===== Native detail button and transcript inspection ====="
remote "cat $DIR/ready-v151.txt"
remote "cat $DIR/ready-v151-ui.txt" || echo "NATIVE_DETAIL_NOT_OBSERVED"
remote "cat $DIR/ready-v151-click.txt" || echo "ORIGINAL_BUTTON_NOT_TAPPED"
remote "cat $DIR/ready-v151-transcript.txt" || echo "TRANSCRIPT_REGION_NOT_OBSERVED"
python3 - "$ADB" "$Q" "$DIR" <<'PY'
import json,re,subprocess,sys
adb,q,d=sys.argv[1:]
def remote(cmd):
    return subprocess.check_output([adb,'shell','-n',"su -c '"+cmd+"'"],text=True).strip()
def read(path):
    try:return json.loads(remote('cat '+path+' 2>/dev/null'))
    except (subprocess.CalledProcessError,json.JSONDecodeError):return None
def marker(path):
    try:
        m=re.fullmatch(r'session_id=(\d+) pid=(\d+)',remote('cat '+path+' 2>/dev/null'))
        return m.group(1) if m else None
    except subprocess.CalledProcessError:return None
ui=marker(d+'/ready-v151-ui.txt');clicked=marker(d+'/ready-v151-click.txt');shown=marker(d+'/ready-v151-transcript.txt')
queue=read(q+'/queue-status.json');print('QUEUE:',queue)
last=read(q+'/history-v15-last-submit.json');print('LAST_SUBMIT:',last)
print('DETAIL_SESSION_ID:',ui,'CLICK_SESSION_ID:',clicked,'DISPLAY_SESSION_ID:',shown)
good=False
if clicked:
    for name in remote('ls -1 '+q+'/jobs').splitlines():
        if not re.fullmatch(r'\d{12}-[a-f0-9]{64}',name):continue
        job=q+'/jobs/'+name
        meta=read(job+'/history-source.json')
        if not meta or str(meta.get('session_id'))!=clicked:continue
        r=read(job+'/result.json')
        if not r:
            print('PENDING:',name,read(job+'/progress.json'));continue
        source=meta['source_path']
        # Never interpolate an unvalidated source into a device shell.
        assert re.fullmatch(r'/(?:storage/emulated/0|mnt/shell/emulated/0|mnt/runtime/(?:default|read|write)/emulated/0|data/media/0)/\d{4}\.\d{2}/\d{2}\.\d{2}/\d{8}_\d{6}_[A-Za-z0-9_-]+\.[wW][aA][vV]',source)
        pos=0;ok=True
        for seg in r.get('segments',[]):
            ok &= seg.get('confirmed') is True and seg.get('cleanup_ok') is True and seg.get('start_sample')==pos and seg['end_sample']>pos
            pos=seg['end_sample']
        ok &= r['status']=='all_segments_confirmed' and r['input_sha256']==meta['normalized_sha256'] and pos==meta['normalized_samples']
        ok &= remote('sha256sum '+source).split()[0]==meta['source_sha256']
        ok &= bool(r.get('attempts')) and all(a.get('wake_lock_released') is True and a.get('attempt_cleanup_ok') is True and a.get('job_destroy_ok') is True for a in r.get('attempts',[]))
        print('NATIVE_DETAIL_JOB:',{'session_id':clicked,'sequence':name[:12],'status':r['status'],'segments':r.get('segment_count'),'transcript_chars':len(r.get('transcript','')),'verified':ok})
        good |= ok
print('NATIVE_DETAIL_TEST_PASS='+str(int(bool(ui and clicked and shown==clicked and good and queue and queue.get('status')=='drained' and queue.get('pending')==0))))
PY
