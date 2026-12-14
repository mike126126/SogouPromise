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
[[ "$OEM" == com.sogou.iot.dolphin.launcher ]] || { echo "v0.14 OEM mapping is validated for E2 only"; exit 1; }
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
REPORT="$Q/history-v14-report.json"
if [[ "$MODE" == install ]]; then
  (cd "$HERE" && shasum -a 256 -c SHA256SUMS)
  grep -Fx 'Signer #1 certificate SHA-256 digest: d07c48475da476bc5b3c5b5593f8b6855ef6e29d5d393a62ff9aa8731ed091f2' "$HERE/SIGNER.txt"
  remote "test -d $Q/inbox && test -d $Q/jobs && test -f /data/adb/modules/s1_offline_translation/disable && test ! -e $DIR/test-oem-state && test ! -e $DIR/cancel.request && test ! -e $Q/history-v14-request && test ! -e $REPORT && test ! -e $REPORT.bak"
  remote "cat $Q/queue-status.json" > "$TMP/previous.json"
  python3 - "$TMP/previous.json" <<'PY'
import json,sys
q=json.load(open(sys.argv[1]))
assert q['status']=='drained' and q['pending']==0
print('PASS: previous queue drained',q)
PY
  for SEQ in 000000000010 000000000011; do
    remote "set -e; test ! -e $Q/inbox/$SEQ; for f in $Q/jobs/$SEQ-* $Q/duplicates/$SEQ-*; do test ! -e \"\$f\"; done"
  done
  check_idle
echo "===== Upgrade without uninstall ====="
"$ADB" install -r "$HERE/SogouPromise-ASR-Probe.apk"
"$ADB" shell -n dumpsys package "$PKG" | grep 'versionName=0.14-poc'
APK="$("$ADB" shell -n pm path "$PKG" | tr -d '\r' | sed -n 's/^package://p' | head -n 1)"
[[ "$APK" =~ ^/data/app/[a-zA-Z0-9._/+=-]+/base\.apk$ ]]
echo "===== Enable and validate LSPosed scope ====="
"$ADB" shell -n "su -c 'CLASSPATH=$APK app_process /system/bin org.sogoupromise.asrpoc.ScopeTool $APK $OEM'"


  check_idle
  remote "set -e; umask 077; test ! -e $Q/history-v14-request; touch $Q/history-v14-request; chown 1000:1000 $Q/history-v14-request; chmod 600 $Q/history-v14-request; rm -f $DIR/ready-v14.txt"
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
  READY=0
  for i in $(seq 1 90); do
    if remote "test -s $DIR/ready-v14.txt"; then READY=1; remote "cat $DIR/ready-v14.txt"; break; fi
    sleep 2
  done
  [[ "$READY" == 1 ]]
  echo "===== Await on-device read-only catalog and conversion ====="
  for i in $(seq 1 120); do
    if remote "test -s $REPORT"; then break; fi
    sleep 2
  done
fi
if ! remote "test -s $REPORT"; then
  echo "IMPORT_PENDING: no report yet; do not reinstall or restage. Use inspect later."
  exit 0
fi
remote "cat $REPORT" > "$TMP/report.json"
python3 - "$TMP/report.json" <<'PY'
import json,sys
r=json.load(open(sys.argv[1]))
print('IMPORT_REPORT:',json.dumps(r,ensure_ascii=False))
if r.get('status')!='submitted':
    sys.exit('IMPORT_NOT_SUBMITTED: preserve evidence and inspect schema/error; do not reinstall')
assert r['database_read_only'] and r['conversion_on_device'] and r['source_unchanged']
assert len(r['records'])==2
assert len({x['session_id'] for x in r['records']})==2
assert len({x['normalized_sha256'] for x in r['records']})==2
print('DEVICE_IMPORT_PASS=1')
PY
if [[ "$MODE" == install ]]; then
  echo "===== Await two queued historical recordings ====="
  for i in $(seq 1 90); do
    if remote "test -s $Q/jobs/000000000010-*/result.json && test -s $Q/jobs/000000000011-*/result.json"; then break; fi
    remote "cat $Q/queue-status.json" || true
    sleep 10
  done
fi
echo "===== Read-only verification (no audio or transcripts copied to Mac) ====="
python3 - "$ADB" "$Q" "$TMP/report.json" <<'PY'
import json,re,subprocess,sys
adb,q,report=sys.argv[1:]
def remote(cmd):
    return subprocess.check_output([adb,'shell','-n',"su -c '"+cmd+"'"],text=True).strip()
r=json.load(open(report))
queue=json.loads(remote('cat '+q+'/queue-status.json'))
print('QUEUE:',queue)
good=True
for x in r['records']:
    seq=x['queue_sequence'];sha=x['normalized_sha256'];source=x['source_path']
    assert re.fullmatch(r'\d{12}',seq) and re.fullmatch(r'[a-f0-9]{64}',sha)
    assert re.fullmatch(r'/storage/emulated/0/\d{4}\.\d{2}/\d{2}\.\d{2}/\d{8}_\d{6}_[A-Za-z0-9_-]+\.[wW][aA][vV]',source) or re.fullmatch(r'/mnt/shell/emulated/0/\d{4}\.\d{2}/\d{2}\.\d{2}/\d{8}_\d{6}_[A-Za-z0-9_-]+\.[wW][aA][vV]',source)
    job=q+'/jobs/'+seq+'-'+sha
    src_hash=remote('sha256sum '+source).split()[0]
    assert src_hash==x['source_sha256'],'Original recording hash changed'
    try: meta=json.loads(remote('cat '+job+'/history-source.json'))
    except subprocess.CalledProcessError:
        print('NOT_CLAIMED:',seq);good=False;continue
    assert meta==x
    assert remote('sha256sum '+job+'/working.wav').split()[0]==sha
    try: result=json.loads(remote('cat '+job+'/result.json'))
    except subprocess.CalledProcessError:
        print('PENDING:',seq,remote('cat '+job+'/progress.json'));good=False;continue
    pos=0
    for seg in result.get('segments',[]):
        assert seg.get('confirmed') is True and seg.get('cleanup_ok') is True and seg['start_sample']==pos
        assert seg['end_sample']>pos
        pos=seg['end_sample']
    ok=result['status']=='all_segments_confirmed' and pos==x['normalized_samples'] and result['input_sha256']==sha
    ok &= all(a.get('wake_lock_released') is True and a.get('attempt_cleanup_ok') is True and a.get('job_destroy_ok') is True for a in result.get('attempts',[]))
    print('SESSION_RESULT:',{'session_id':x['session_id'],'status':result['status'],'samples':pos,'segments':result.get('segment_count'),'transcript_chars':len(result.get('transcript','')),'source_hash_unchanged':True,'verified':ok})
    good &= ok
if good and queue['status']=='drained' and queue['pending']==0:
    print('HISTORY_IMPORT_TEST_PASS=1')
else:
    print('HISTORY_IMPORT_TEST_PASS=0 (pending or incomplete; preserve evidence)')
PY
