#!/usr/bin/env bash
set -euo pipefail
HERE="$(cd "$(dirname "$0")" && pwd)"
ADB="${ADB:-$HOME/Downloads/platform-tools/adb}"
PKG=org.sogoupromise.asrpoc
OEM=com.sogou.iot.dolphin.launcher
if [[ ! -x "$ADB" ]]; then echo "ADB not found"; exit 1; fi
"$ADB" get-state
if ! "$ADB" shell pm path "$OEM" | grep -q '^package:'; then OEM=com.sogou.iot.b1pro.launcher; fi
"$ADB" shell pm path "$OEM" | grep -q '^package:'
DIR="/data/user/0/$OEM/files/sogoupromise-asr-poc"
STAMP="$(date +%Y%m%d-%H%M%S)"
echo "===== Verify APK and fixed signer ====="
(cd "$HERE" && shasum -a 256 -c SHA256SUMS)
grep -Fx 'Signer #1 certificate SHA-256 digest: d07c48475da476bc5b3c5b5593f8b6855ef6e29d5d393a62ff9aa8731ed091f2' "$HERE/SIGNER.txt"
echo "===== Check current test files ====="
"$ADB" shell "su -c 'test -f $DIR/working.wav && test -f $DIR/result.json && test ! -e $DIR/request.wav && test ! -e $DIR/cancel.request && test -f /data/adb/modules/s1_offline_translation/disable'"
check_idle() {
  "$ADB" shell "su -c 'sh -s'" <<'DEVICE'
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
"$ADB" shell dumpsys package "$PKG" | grep 'versionName=0.9-poc'
APK="$("$ADB" shell pm path "$PKG" | tr -d '\r' | sed -n 's/^package://p' | head -n 1)"
[[ "$APK" =~ ^/data/app/[a-zA-Z0-9._/+=-]+/base\.apk$ ]]
echo "===== Enable and validate LSPosed scope ====="
"$ADB" shell "su -c 'CLASSPATH=$APK app_process /system/bin org.sogoupromise.asrpoc.ScopeTool $APK $OEM'"
echo "===== Prepare OEM state diagnostic (preserve existing ASR files) ====="
check_idle
"$ADB" shell am force-stop "$OEM"
"$ADB" shell "su -c 'set -e
test ! -e $DIR/request.wav
test -f $DIR/result.json
if test -f $DIR/oem-state.jsonl; then mv $DIR/oem-state.jsonl $DIR/oem-state-$STAMP.jsonl; fi
rm -f $DIR/test-auto-resume $DIR/ready-v09.txt
touch $DIR/test-oem-state
chown 1000:1000 $DIR/test-oem-state
chmod 600 $DIR/test-oem-state
'"
cleanup_state() { "$ADB" shell "su -c 'rm -f $DIR/test-oem-state'" >/dev/null 2>&1 || true; }
trap cleanup_state EXIT
echo "===== Reboot ====="
check_idle
"$ADB" reboot
"$ADB" wait-for-device
BOOT=0
for i in $(seq 1 120); do
  if [[ "$("$ADB" shell getprop sys.boot_completed 2>/dev/null | tr -d '\r')" == 1 ]]; then BOOT=1; break; fi
  sleep 2
done
[[ "$BOOT" == 1 ]]
"$ADB" shell input keyevent 224
"$ADB" shell am start -n "$OEM/com.sogou.iot.b1pro.launcher.Launcher"
echo "===== Verify hook (unlock only if a secure lock is present) ====="
READY=0
for i in $(seq 1 60); do
  if "$ADB" shell "su -c 'test -s $DIR/ready-v09.txt'"; then READY=1; break; fi
  sleep 2
done
[[ "$READY" == 1 ]]
"$ADB" shell "su -c 'cat $DIR/ready-v09.txt'"
echo "===== Wait for OEM state sampler ====="
SAMPLE=0
for i in $(seq 1 30); do
  if "$ADB" shell "su -c 'test -s $DIR/oem-state.jsonl'"; then SAMPLE=1; break; fi
  sleep 1
done
[[ "$SAMPLE" == 1 ]]
sample() {
  echo "===== $1 ====="
  sleep 3
  "$ADB" shell "su -c 'tail -n 4 $DIR/oem-state.jsonl'"
}
sample IDLE
echo "请开始测试录音，确认开始后按回车。"
read -r ANSWER
sample RECORDING
echo "请暂停录音，不要保存，暂停后按回车。"
read -r ANSWER
sample PAUSED
sleep 9
sample PAUSED_AFTER_12_SECONDS
echo "请继续录音，继续后按回车。"
read -r ANSWER
sample RESUMED
echo "请停止并保存录音，保存后按回车。"
read -r ANSWER
sample SAVED
sleep 6
sample SAVED_AFTER_6_SECONDS
"$ADB" shell "su -c 'rm -f $DIR/test-oem-state'"
echo "===== Complete diagnostic timeline ====="
"$ADB" shell "su -c 'cat $DIR/oem-state.jsonl'"
echo "===== Finished (no ASR task was submitted) ====="
