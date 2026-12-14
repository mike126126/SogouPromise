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
[[ "$OEM" == com.sogou.iot.dolphin.launcher ]] || { echo "v0.10 OEM mapping is validated for E2 only"; exit 1; }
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
"$ADB" shell dumpsys package "$PKG" | grep 'versionName=0.10-poc'
APK="$("$ADB" shell pm path "$PKG" | tr -d '\r' | sed -n 's/^package://p' | head -n 1)"
[[ "$APK" =~ ^/data/app/[a-zA-Z0-9._/+=-]+/base\.apk$ ]]
echo "===== Enable and validate LSPosed scope ====="
"$ADB" shell "su -c 'CLASSPATH=$APK app_process /system/bin org.sogoupromise.asrpoc.ScopeTool $APK $OEM'"
echo "===== Prepare a fresh copy of the same benchmark ====="
check_idle
"$ADB" shell am force-stop "$OEM"
"$ADB" shell "su -c 'set -e
test ! -e $DIR/request.wav
test -f $DIR/result.json
mv $DIR/result.json $DIR/result-v08-$STAMP.json
for name in checkpoint.json checkpoint.json.bak progress.json progress.json.bak result.json.bak; do
  if test -e $DIR/\$name; then mv $DIR/\$name $DIR/\$name-$STAMP; fi
done
mv $DIR/working.wav $DIR/request.wav
rm -f $DIR/test-oem-state $DIR/ready-v10.txt
touch $DIR/test-auto-resume
chown 1000:1000 $DIR/test-auto-resume
chmod 600 $DIR/test-auto-resume
'"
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
  if "$ADB" shell "su -c 'test -s $DIR/ready-v10.txt'"; then READY=1; break; fi
  sleep 2
done
[[ "$READY" == 1 ]]
"$ADB" shell "su -c 'cat $DIR/ready-v10.txt'"
read_progress() {
  "$ADB" shell "su -c 'cat $DIR/progress.json 2>/dev/null'" 2>/dev/null || true
}
echo "===== 等待首段完成 ====="
FIRST=0
for i in $(seq 1 120); do
  if "$ADB" shell "su -c 'test -s $DIR/result.json'"; then break; fi
  PROGRESS=$(read_progress)
  if echo "$PROGRESS" | grep -Eq '"confirmed_audio_ms":[[:space:]]*[1-9][0-9]+'; then FIRST=1; break; fi
  sleep 1
done
PAUSE_PASS=0
if [[ "$FIRST" == 1 ]]; then
  echo "$PROGRESS"
  echo "请立即开始一条测试录音！"
  WAITING=0
  for i in $(seq 1 90); do
    if "$ADB" shell "su -c 'test -s $DIR/result.json'"; then break; fi
    PROGRESS=$(read_progress)
    if echo "$PROGRESS" | grep -q '"waiting_for_idle"'; then WAITING=1; break; fi
    sleep 1
  done
  if [[ "$WAITING" == 1 ]]; then
    echo "$PROGRESS"
    echo "请暂停录音，不要保存，暂停后按回车。"
    read -r ANSWER
    echo "===== 暂停期间连续观察16秒 ====="
    PAUSE_PASS=1
    PAUSE_SEEN=0
    for i in $(seq 1 8); do
      sleep 2
      PROGRESS=$(read_progress)
      echo "$PROGRESS"
      if ! echo "$PROGRESS" | grep -q '"waiting_for_idle"'; then PAUSE_PASS=0; fi
      if echo "$PROGRESS" | grep -q 'oem current=3 status=3 pause=true session=true'; then PAUSE_SEEN=1; fi
      if "$ADB" shell "su -c 'test -s $DIR/result.json'"; then PAUSE_PASS=0; fi
    done
    [[ "$PAUSE_SEEN" == 1 ]] || PAUSE_PASS=0
    echo "PAUSE_WAIT_PASS=$PAUSE_PASS"
    echo "请继续录音，继续后按回车。"
    read -r ANSWER
    sleep 3
    echo "===== 继续录音状态 ====="
    read_progress
    echo "请停止并保存录音，保存后按回车。"
    read -r ANSWER
  else
    echo "未观察到抢占等待状态，若正在录音请结束保存。"
    read -r ANSWER
  fi
else
  echo "未观察到首段检查点；检查最终报告。"
fi
echo "===== Await final job report ====="
DONE=0
for i in $(seq 1 420); do
  if "$ADB" shell "su -c 'test -s $DIR/result.json'"; then DONE=1; break; fi
  sleep 2
done
[[ "$DONE" == 1 ]]
"$ADB" shell "su -c 'cat $DIR/result.json'"
"$ADB" shell "su -c 'rm -f $DIR/test-auto-resume'"
echo "===== PSS after 15s ====="
sleep 15
"$ADB" shell dumpsys meminfo "$OEM" | head -n 40 || true
echo "===== Probe logs ====="
"$ADB" shell "su -c 'grep SogouASRProbe /data/adb/lspd/log/modules_*.log | tail -n 45'"
echo "PAUSE_WAIT_PASS=$PAUSE_PASS (also inspect final report and replay recording)"
