#!/bin/bash
# Sogou E1 Runtime 01: persistent receiver/recording guard on already paired E1.
set -euo pipefail
umask 077
ADB="$HOME/Downloads/platform-tools/adb"
SERIAL=${E1_SERIAL:-}
ROOT="$HOME/Downloads/Sogou-E1-Work"
DATA="$ROOT/FixedLAN/data"
MANAGED=/userdata/e1-managed-preview-v07/state
UI=/userdata/e1-ui-preview-v11
ENTRY=/userdata/system/SogouE1
OEM_SHA=__ORIG__
PATCHED_SHA=__PATCHED__
LAUNCH_SHA=__LAUNCH_SHA__
OLD_LAUNCH_SHA=659a1bae6793fb1686761eb7a26ace6d099c644c044421bfe806cb87db735fce
SOURCE_SHA=__ARCHIVE_SHA__
CACHE="$ROOT/FixedLAN/runtime-v11"
SERVER_PID=
TAIL_PID=
WORK=
SERVER_ACTIVE=0
die(){ printf '\nERROR: %s\nNo original recording or system-partition changes. For OEM recovery: --rollback then normal reboot.\n' "$*" >&2; exit 1; }
cleanup(){
 local code=$?
 trap - EXIT INT TERM
 if [ -n "$TAIL_PID" ];then kill -TERM "$TAIL_PID" 2>/dev/null || true;wait "$TAIL_PID" 2>/dev/null || true;fi
 if [ -n "$SERVER_PID" ];then kill -TERM "$SERVER_PID" 2>/dev/null || true;wait "$SERVER_PID" 2>/dev/null || true;fi
 if [ "$SERVER_ACTIVE" = 1 ];then
  echo "===== Verify committed live recordings after server shutdown ====="
  "$WORK/sogou-server" -live-report "$DATA" -live-sync-device "$DEVICE" | tee "$WORK/live-report.log" || echo "Verification failed; keep files and send evidence."
  echo "Server stopped; E1 queue preserves unconfirmed files. Run this script --server-only to resume."
 fi
 exit "$code"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
[ "$(uname -s)" = Darwin ] || die "Run on your Mac."
[ "$#" -le 1 ] || die "Use no option, --server-only, --status or --rollback."
MODE=${1:-}
case "$MODE" in ''|--server-only|--status|--rollback) ;; *) die "Unknown option";; esac
sha(){ shasum -a 256 "$1" | awk '{print $1}'; }
adb_safe(){ "$ADB" -s "$SERIAL" "$@" </dev/null; }
remote(){
 adb_safe shell "$1" | while IFS= read -r line || [ -n "$line" ]; do
  printf '%s\n' "${line%$'\r'}"
 done
}
rsha(){ remote "sha256sum '$1'" | awk 'NR == 1 {print $1}'; }
expect(){ local out; out=$(remote "$1") || die "ADB command failed"; [ "$out" = "$2" ] || die "$3 (got $out)"; }
private_dir(){ [ -d "$1" ] && [ ! -L "$1" ] && [ "$(stat -f%Lp "$1")" = 700 ] || die "Private directory required: $1"; }

check_device(){
 [[ "$SERIAL" =~ ^[A-Za-z0-9._:-]+$ ]] || die "Set E1_SERIAL to the selected USB device serial."
 [ -x "$ADB" ] || die "ADB not found."
 "$ADB" devices -l </dev/null
 [ "$(adb_safe get-state | tr -d '\r')" = device ] || die "Connect E1 via USB."
 expect 'id -u' 0 "ADB is not root"
 expect 'uname -m' aarch64 "Unknown architecture"
 [ "$(rsha /usr/bin/SogouE1)" = "$OEM_SHA" ] || die "Unexpected OEM binary"
}
if [ "$MODE" = "--status" ] || [ "$MODE" = "--rollback" ];then
 check_device
 if [ "$MODE" = "--rollback" ];then
  expect "if [ ! -e '$ENTRY' ] && [ ! -L '$ENTRY' ]; then echo OK; elif [ -f '$ENTRY' ] && [ ! -L '$ENTRY' ] && [ \"\$(sha256sum '$ENTRY' | awk '{print \$1}')\" = '$LAUNCH_SHA' ] && [ -d '$UI' ] && [ ! -L '$UI' ]; then d=\$(mktemp -d '$UI/rollback.XXXXXX') && mv '$ENTRY' \"\$d/launcher.sh\" && sync && echo OK; else echo REFUSED; fi" OK "Unknown launcher"
  echo "PASS: next normal restart uses OEM UI. All recordings, pairing and pending queue retained."
 else
  remote "echo '===== Running UI and Agent ====='; for p in /proc/[0-9]*; do case \"\$(readlink \"\$p/exe\" 2>/dev/null)\" in '$UI/SogouE1'|'$UI/e1-agent'|/usr/bin/SogouE1) echo \"\$p: \$(readlink \"\$p/exe\")\"; grep -E 'VmRSS|Threads' \"\$p/status\";; esac; done; echo '===== Latest sync status ====='; if [ -f /run/e1-runtime-v11.log ] && [ ! -L /run/e1-runtime-v11.log ]; then tail -n 30 /run/e1-runtime-v11.log; else echo 'Runtime log absent'; fi"
 fi
 exit 0
fi
private_dir "$ROOT/FixedLAN"; private_dir "$DATA"; private_dir "$DATA/db"
for f in fixed-identity.json fixture-config.json ca.pem preview-ca.cer db/app.sqlite; do
 [ -f "$DATA/$f" ] && [ ! -L "$DATA/$f" ] || die "Existing fixed test data missing or unsafe: $f"
done
[ -d "$ROOT/Runs" ] && [ ! -L "$ROOT/Runs" ] || die "Runs directory missing."
if /usr/sbin/lsof -nP -iTCP:18443 -sTCP:LISTEN >/dev/null 2>&1; then
 die "Port 18443 is in use. Stop YOUR previous FixedLAN server with Ctrl-C, then rerun; no alternate port or process termination."
fi
CA_SHA=$(sha "$DATA/ca.pem")
CER_SHA=$(sha "$DATA/preview-ca.cer")
IDENTITY_SHA=$(sha "$DATA/fixed-identity.json")
MAC_IF=$(/usr/sbin/networksetup -listallhardwareports | awk '/Hardware Port: Wi-Fi|Hardware Port: AirPort/{found=1;next} found&&/^Device: /{print $2;exit}')
[[ "$MAC_IF" =~ ^en[0-9]+$ ]] || die "Mac Wi-Fi not detected."
MAC_IP=$(/usr/sbin/ipconfig getifaddr "$MAC_IF" || true)
private_ipv4(){
 local x y z w
 IFS=. read -r x y z w <<<"$1"
 [[ "$x" =~ ^(0|[1-9][0-9]{0,2})$ && "$y" =~ ^(0|[1-9][0-9]{0,2})$ && "$z" =~ ^(0|[1-9][0-9]{0,2})$ && "$w" =~ ^(0|[1-9][0-9]{0,2})$ ]] || return 1
 ((x<=255&&y<=255&&z<=255&&w<=255)) || return 1
 ((x==10||(x==172&&y>=16&&y<=31)||(x==192&&y==168)))
}
private_ipv4 "$MAC_IP" || die "Private Wi-Fi IPv4 required."
ORIGIN="https://$MAC_IP:18443"
[ "$(/usr/bin/plutil -extract origin raw -o - "$DATA/fixture-config.json")" = "$ORIGIN" ] || die "Fixed address changed; use the reserved Mac Wi-Fi IP. No new CA."

if [ "$MODE" = "--server-only" ];then
 private_dir "$CACHE"
 for f in build.path server.sha256 device;do [ -f "$CACHE/$f" ] && [ ! -L "$CACHE/$f" ] || die "Runtime setup missing";done
 WORK=$(cat "$CACHE/build.path")
 case "$WORK" in "$ROOT"/Runs/Sogou-E1-Runtime-01.*) ;; *) die "Invalid saved build";;esac
 [ -d "$WORK" ] && [ ! -L "$WORK" ] && [ -x "$WORK/sogou-server" ] && [ ! -L "$WORK/sogou-server" ] || die "Saved server missing"
 [ "$(sha "$WORK/sogou-server")" = "$(cat "$CACHE/server.sha256")" ] || die "Saved server hash mismatch"
 DEVICE=$(cat "$CACHE/device")
 E1_IP=$(/usr/bin/plutil -extract e1_ip raw -o - "$DATA/fixture-config.json")
 private_ipv4 "$E1_IP" && [[ "$DEVICE" =~ ^[0-9a-f]{32}$ ]] || die "Saved device/IP invalid"
else
 check_device
 expect "if [ -d '$MANAGED' ] && [ ! -L '$MANAGED' ] && [ -f '$MANAGED/managed.json' ] && [ ! -L '$MANAGED/managed.json' ] && [ -f '$MANAGED/ca.pem' ] && [ ! -L '$MANAGED/ca.pem' ]; then echo OK; else echo REFUSED; fi" OK "Existing managed binding required"
 [ "$(rsha "$MANAGED/ca.pem")" = "$CA_SHA" ] || die "E1 CA mismatch"
BOOT=$(remote 'cat /proc/sys/kernel/random/boot_id')
[[ "$BOOT" =~ ^[0-9a-f-]{36}$ ]] || die "Unknown boot ID"
ROUTE=$(remote "ip route get '$MAC_IP'" 2>&1 || true)
WLAN=$(printf '%s\n' "$ROUTE" | awk '{for(i=1;i<NF;i++)if($i=="dev"){print $(i+1);exit}}')
E1_IP=$(printf '%s\n' "$ROUTE" | awk '{for(i=1;i<NF;i++)if($i=="src"){print $(i+1);exit}}')
[[ "$WLAN" =~ ^[a-zA-Z0-9_.-]+$ ]] && private_ipv4 "$E1_IP" && [ "$MAC_IP" != "$E1_IP" ] || die "E1 Wi-Fi route unavailable."
expect "if [ -d '/sys/class/net/$WLAN/wireless' ] || [ -e '/sys/class/net/$WLAN/phy80211' ] || awk -F: -v dev='$WLAN' '{gsub(/[[:space:]]/,"",\$1);if(\$1==dev)found=1} END{exit !found}' /proc/net/wireless 2>/dev/null; then echo YES; else case '$WLAN' in wlan[0-9]*|mlan[0-9]*) echo YES;; *) echo NO;; esac; fi" YES "Audio transport requires actual Wi-Fi"
printf 'Fixed URL: %s; E1 Wi-Fi: %s (%s)\n' "$ORIGIN" "$WLAN" "$E1_IP"
printf 'PASS: existing CA retained (%s); no new phone setup.\n' "$CER_SHA"

 [ "$(rsha /usr/bin/SogouLunch.sh)" = "2a2914cf3a8a40a729792047653504ce4ac57de6429a2d1e9e801857e7292ffe" ] || die "Unexpected OEM launcher."
 [ "$(rsha /usr/bin/SogouLunchProbe.sh)" = "aea82851fa037bdd6d2ebfcbec640186920251c4983755c390caee8b34ad31bc" ] || die "Unexpected OEM probe."
 expect 'if [ -d /userdata/system ] && [ ! -L /userdata/system ] && [ ! -e /oem/SogouLunch.sh ] && [ ! -L /oem/SogouLunch.sh ] && grep -q "^::respawn:/usr/bin/SogouLunchProbe.sh" /etc/inittab;then echo OK;else echo REFUSED;fi' OK "Unknown boot configuration"
 OLD=$(remote "if [ ! -e '$ENTRY' ] && [ ! -L '$ENTRY' ];then echo absent;elif [ -f '$ENTRY' ] && [ ! -L '$ENTRY' ];then sha256sum '$ENTRY'|awk '{print \$1}';else echo refused;fi")
 case "$OLD" in absent|"$OLD_LAUNCH_SHA"|"$LAUNCH_SHA") ;; *) die "Unknown startup override, not replacing";;esac
 # Do not compete with older isolated test agents or start a parallel manager.
 expect 'for p in /proc/[0-9]*; do case "$(readlink "$p/exe" 2>/dev/null)" in /userdata/e1-sync-preview-v09.*/e1-agent|/userdata/e1-real-preview-v08.*/e1-agent) echo ACTIVE;exit 0;;esac;done;echo OK' OK "A previous isolated test is still running"
 GO_BIN=$(command -v go || true)
 [ -n "$GO_BIN" ] && "$GO_BIN" version | grep -Eq '^go version go[0-9]' || die "Go compiler required"
 WORK=$(mktemp -d "$ROOT/Runs/Sogou-E1-Runtime-01.XXXXXX")
 echo "Working directory: $WORK"
 /usr/bin/base64 -D > "$WORK/source.tar.gz" <<'__SOURCE__'
__ARCHIVE__
__SOURCE__
 [ "$(sha "$WORK/source.tar.gz")" = "$SOURCE_SHA" ] || die "Source integrity failed"
 tar -xzf "$WORK/source.tar.gz" -C "$WORK"
echo "===== Real Go unit tests and compilation: before device writes ====="
for mod in agent server; do
 (cd "$WORK/$mod" && env GOTOOLCHAIN=local GOSUMDB=sum.golang.org CGO_ENABLED=0 "$GO_BIN" mod tidy)
 (cd "$WORK/$mod" && env GOTOOLCHAIN=local GOSUMDB=sum.golang.org CGO_ENABLED=0 "$GO_BIN" mod verify)
 (cd "$WORK/$mod" && env GOTOOLCHAIN=local GOSUMDB=sum.golang.org CGO_ENABLED=0 "$GO_BIN" test -v -count=1 ./...)
done
(cd "$WORK/server" && env GOTOOLCHAIN=local CGO_ENABLED=0 "$GO_BIN" build -trimpath -o "$WORK/sogou-server" .)
(cd "$WORK/agent" && env GOTOOLCHAIN=local CGO_ENABLED=0 GOOS=linux GOARCH=arm64 "$GO_BIN" build -trimpath -ldflags="-s -w -buildid=" -o "$WORK/e1-agent" .)
(cd "$WORK/timehelper" && env GO111MODULE=off CGO_ENABLED=0 "$GO_BIN" test -v -count=1)
(cd "$WORK/timehelper" && env GO111MODULE=off CGO_ENABLED=0 GOOS=linux GOARCH=arm64 "$GO_BIN" build -trimpath -ldflags="-s -w -buildid=" -o "$WORK/ui/e1-time-helper" .)
file "$WORK/e1-agent" "$WORK/ui/e1-time-helper" | tee "$WORK/elf-info.txt"
grep -E 'e1-agent:.*ELF 64-bit.*(ARM aarch64|ARM64)' "$WORK/elf-info.txt" >/dev/null || die "Unexpected Agent architecture."
grep -E 'e1-time-helper:.*ELF 64-bit.*(ARM aarch64|ARM64)' "$WORK/elf-info.txt" >/dev/null || die "Unexpected clock helper architecture."
echo "===== Rebuild UI from your own exact OEM executable ====="
adb_safe pull /usr/bin/SogouE1 "$WORK/SogouE1.original"
[ "$(sha "$WORK/SogouE1.original")" = "$OEM_SHA" ] || die "Unexpected OEM copy."
cp "$WORK/SogouE1.original" "$WORK/ui/SogouE1"
while IFS=$'\t' read -r ofs size hash name; do
 [[ "$ofs" =~ ^[0-9]+$ && "$size" =~ ^[0-9]+$ && "$hash" =~ ^[0-9a-f]{64}$ && "$name" =~ ^patch[0-9]+\.bin$ ]] || die "Invalid UI patch metadata."
 [ "$(wc -c < "$WORK/patches/$name" | tr -d ' ')" = "$size" ] && [ "$(sha "$WORK/patches/$name")" = "$hash" ] || die "Invalid UI patch."
 dd if="$WORK/patches/$name" of="$WORK/ui/SogouE1" bs=1 seek="$ofs" conv=notrunc 2>/dev/null
done < "$WORK/patches/patches.tsv"
[ "$(sha "$WORK/ui/SogouE1")" = "$PATCHED_SHA" ] || die "Patched UI mismatch."
[ "$(sha "$WORK/boot/launch.sh")" = "$LAUNCH_SHA" ] || die "Boot launcher mismatch."
sh -n "$WORK/boot/launch.sh" && sh -n "$WORK/ui/supervise.sh" || die "Startup shell syntax."

 [ "$(remote 'cat /proc/sys/kernel/random/boot_id')" = "$BOOT" ] || die "Device rebooted externally"
 expect "if [ \"\$(df -k /userdata | awk 'END{print \$4}')\" -ge 65536 ];then echo OK;else echo REFUSED;fi" OK "Insufficient userdata free space"
 cp "$WORK/e1-agent" "$WORK/ui/e1-agent"
 cp "$WORK/boot/launch.sh" "$WORK/ui/launch.sh"
 # Preserve old version and stage only under a new dedicated userdata directory.
 files=(SogouE1 CloudPanel.qml ClockSync.qml SyncGuard.qml SoundField.qml RecorderHeader.qml e1-time-helper supervise.sh e1-agent launch.sh)
 EXIST=$(remote "if [ ! -e '$UI' ] && [ ! -L '$UI' ];then echo NEW;elif [ -d '$UI' ] && [ ! -L '$UI' ];then echo EXIST;else echo REFUSED;fi")
 case "$EXIST" in
 NEW)
  STAGE=$(remote "umask 077;mktemp -d '$UI.stage.XXXXXX'")
  [[ "$STAGE" =~ ^/userdata/e1-ui-preview-v11\.stage\.[A-Za-z0-9]+$ ]] || die "Unexpected stage"
  for f in "${files[@]}";do
   adb_safe push "$WORK/ui/$f" "$STAGE/$f"
   [ "$(rsha "$STAGE/$f")" = "$(sha "$WORK/ui/$f")" ] || die "Transferred $f hash mismatch"
   expect "if [ -f '$STAGE/$f' ] && [ ! -L '$STAGE/$f' ] && chmod 700 '$STAGE/$f';then echo OK;else echo REFUSED;fi" OK "Stage $f"
  done
  expect "if [ ! -e '$UI' ] && [ ! -L '$UI' ] && mv '$STAGE' '$UI' && sync;then echo OK;else echo REFUSED;fi" OK "Install directory"
 ;;
 EXIST)
  for f in "${files[@]}";do
   expect "if [ -f '$UI/$f' ] && [ ! -L '$UI/$f' ] && [ -x '$UI/$f' ];then echo OK;else echo REFUSED;fi" OK "Existing runtime file"
   [ "$(rsha "$UI/$f")" = "$(sha "$WORK/ui/$f")" ] || die "Existing runtime differs, not overwritten: $f"
  done
 ;;
 *) die "Unsafe runtime directory";;
 esac
 # Redacted identity only; no token copied to Mac.
 remote "TMPDIR=/run '$UI/e1-agent' -managed-status '$MANAGED'" > "$WORK/binding-status.json"
 DEVICE=$(/usr/bin/plutil -extract device_id raw -o - "$WORK/binding-status.json")
 [[ "$DEVICE" =~ ^[0-9a-f]{32}$ ]] || die "Invalid device ID"
 [ "$(/usr/bin/plutil -extract server_origin raw -o - "$WORK/binding-status.json")" = "$ORIGIN" ] || die "Device configured for a different server"
 [ "$(/usr/bin/plutil -extract bound raw -o - "$WORK/binding-status.json")" = true ] || die "Existing binding missing"
 [ "$(/usr/bin/plutil -extract pending raw -o - "$WORK/binding-status.json")" = false ] || die "Binding still pending"
fi
echo "===== Fixed HTTPS live server ====="
LOG="$WORK/live-server.log"
"$WORK/sogou-server" -fixed-preview-server "$DATA" -mac-ip "$MAC_IP" -e1-ip "$E1_IP" -live-sync-device "$DEVICE" > "$LOG" 2>&1 &
SERVER_PID=$!
for i in $(seq 1 30);do
 kill -0 "$SERVER_PID" 2>/dev/null || { cat "$LOG";die "Runtime server refused startup"; }
 grep -q '^FIXED_SERVER_READY; identity=reused;' "$LOG" && break
 sleep 1
done
grep -q '^FIXED_SERVER_READY; identity=reused;' "$LOG" || { cat "$LOG";die "HTTPS readiness timeout"; }
[ "$(sha "$DATA/ca.pem")" = "$CA_SHA" ] && [ "$(sha "$DATA/preview-ca.cer")" = "$CER_SHA" ] && [ "$(sha "$DATA/fixed-identity.json")" = "$IDENTITY_SHA" ] || die "Fixed TLS identity changed"
/usr/bin/curl --noproxy '*' --silent --show-error --fail --connect-timeout 5 --max-time 10 --cacert "$DATA/ca.pem" "$ORIGIN/" -o /dev/null || die "Trusted HTTPS readiness failed"
SERVER_ACTIVE=1
if [ "$MODE" != "--server-only" ];then
 # Only now, after tests/build/identity/server readiness, arm the known OEM userdata hook.
 [ "$(remote 'cat /proc/sys/kernel/random/boot_id')" = "$BOOT" ] || die "Device rebooted before arm"
 expect "if [ ! -e '$ENTRY' ] && [ ! -L '$ENTRY' ];then echo absent;elif [ -f '$ENTRY' ] && [ ! -L '$ENTRY' ];then sha256sum '$ENTRY'|awk '{print \$1}';else echo refused;fi" "$OLD" "Startup override changed during preparation"
 # Save verified build pointer; never copy tokens, CA keys or audio into this cache.
 if [ ! -e "$CACHE" ];then mkdir -m 700 "$CACHE";fi
 private_dir "$CACHE"
 for f in build.path server.sha256 device;do [ ! -L "$CACHE/$f" ] || die "Unsafe cache";done
 printf '%s\n' "$WORK" > "$CACHE/.build.$$";mv "$CACHE/.build.$$" "$CACHE/build.path"
 sha "$WORK/sogou-server" > "$CACHE/.hash.$$";mv "$CACHE/.hash.$$" "$CACHE/server.sha256"
 printf '%s\n' "$DEVICE" > "$CACHE/.device.$$";mv "$CACHE/.device.$$" "$CACHE/device"
 if [ "$OLD" != "$LAUNCH_SHA" ];then
  TMP=$(remote "umask 077;mktemp '$UI/.launcher.XXXXXX'")
  [[ "$TMP" =~ ^/userdata/e1-ui-preview-v11/\.launcher\.[A-Za-z0-9]+$ ]] || die "Unexpected launcher stage"
  adb_safe push "$WORK/boot/launch.sh" "$TMP"
  [ "$(rsha "$TMP")" = "$LAUNCH_SHA" ] || die "Launcher hash mismatch"
  expect "set -e; if [ '$OLD' = absent ];then [ ! -e '$ENTRY' ] && [ ! -L '$ENTRY' ];else [ -f '$ENTRY' ] && [ ! -L '$ENTRY' ] && [ \"\$(sha256sum '$ENTRY'|awk '{print \$1}')\" = '$OLD_LAUNCH_SHA' ]; d=\$(mktemp -d '$UI/previous.XXXXXX');cp '$ENTRY' \"\$d/launcher.sh\";fi;chmod 700 '$TMP';mv '$TMP' '$ENTRY';sync;echo OK" OK "Arm only exact known OEM override"
 fi
 [ "$(rsha "$ENTRY")" = "$LAUNCH_SHA" ] || die "Boot launcher verification failed"
 printf '\nREADY: Runtime installed. Keep this Mac terminal open.\n'
 printf '1. Restart E1 normally once; unplug USB; open Sync Status. Wait for backend ready and idle.\n2. Record, pause 10 seconds, continue, stop and save. Check MP3 receipt then WAV.\n3. Turn Wi-Fi off, record a second short sample, restart E1 normally, then reconnect Wi-Fi. Check both files resume. Optional: record a voice memo.\n4. Original local playback must work. Ctrl-C stops only Mac server and prints verified totals.\nDo NOT choose historical sync in this validation.\n'
else
 printf '\nREADY: Same fixed server restarted; no USB or phone changes. E1 will resume automatically.\n'
fi
echo "Evidence: $WORK"
echo "Fixed URL: $ORIGIN (existing CA and account)"
tail -n +1 -f "$LOG" &
TAIL_PID=$!
wait "$SERVER_PID"
