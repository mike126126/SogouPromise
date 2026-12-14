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
"$ADB" shell dumpsys package "$PKG" | grep 'versionName=0.8-poc'
APK="$("$ADB" shell pm path "$PKG" | tr -d '\r' | sed -n 's/^package://p' | head -n 1)"
[[ "$APK" =~ ^/data/app/[a-zA-Z0-9._/+=-]+/base\.apk$ ]]
echo "===== Enable and validate LSPosed scope ====="
"$ADB" shell "su -c 'CLASSPATH=$APK app_process /system/bin org.sogoupromise.asrpoc.ScopeTool $APK $OEM'"
echo "===== Prepare same audio ====="
check_idle
"$ADB" shell am force-stop "$OEM"
"$ADB" shell "su -c 'set -e
test ! -e $DIR/request.wav
mv $DIR/result.json $DIR/result-v07-$STAMP.json
mv $DIR/working.wav $DIR/request.wav
for name in checkpoint.json checkpoint.json.bak progress.json progress.json.bak result.json.bak; do
  if test -e $DIR/\$name; then mv $DIR/\$name $DIR/\$name-$STAMP; fi
done
touch $DIR/test-auto-resume
chown 1000:1000 $DIR/test-auto-resume
chmod 600 $DIR/test-auto-resume
rm -f $DIR/ready-v08.txt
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
  if "$ADB" shell "su -c 'test -s $DIR/ready-v08.txt'"; then READY=1; break; fi
  sleep 2
done
[[ "$READY" == 1 ]]
"$ADB" shell "su -c 'cat $DIR/ready-v08.txt'"
echo "===== 等待首段完整提交 ====="
FIRST=0
for i in $(seq 1 120); do
  if "$ADB" shell "su -c 'test -s $DIR/result.json'"; then break; fi
  PROGRESS=$("$ADB" shell "su -c 'cat $DIR/progress.json 2>/dev/null'" 2>/dev/null || true)
  if echo "$PROGRESS" | grep -Eq '"confirmed_audio_ms":[[:space:]]*[1-9][0-9]+'; then FIRST=1; break; fi
  sleep 1
done
if [[ "$FIRST" == 1 ]]; then
  echo "$PROGRESS"
  echo "====================================================="
  echo "请立即按录音键，开始一条无关紧要的测试录音。不要暂停。"
  echo "====================================================="
  WAITING=0
  for i in $(seq 1 90); do
    if "$ADB" shell "su -c 'test -s $DIR/result.json'"; then break; fi
    PROGRESS=$("$ADB" shell "su -c 'cat $DIR/progress.json 2>/dev/null'" 2>/dev/null || true)
    if echo "$PROGRESS" | grep -q '"waiting_for_idle"'; then WAITING=1; break; fi
    sleep 1
  done
  if [[ "$WAITING" == 1 ]]; then
    echo "$PROGRESS"
    echo "===== 已暂停历史转写，请继续说话10秒 ====="
    sleep 10
    echo "====================================================="
    echo "请停止并保存新录音（不要只按暂停），程序将自动续转。"
    echo "====================================================="
  else
    echo "未观察到等待状态；本轮不判定抢占续转成功。"
    echo "如果已开始新录音，请停止并保存。"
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
"$ADB" shell "su -c 'grep SogouASRProbe /data/adb/lspd/log/modules_*.log | tail -n 40'"
