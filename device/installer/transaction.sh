#!/bin/sh
# Host installer invokes this only on the supported E1 over explicitly selected ADB.
# No firmware partition, recording directory, OEM database, or binding is removed.
set -eu
umask 077
MODE=$1
TX=$2
BOOT=$3
OLD=$4
OEM=$5
PATCHED=$6
# Exact prior integration UI11 hash; other existing builds remain refused.
PREVIOUS_UI=b029872f3b9fcb0a4d4b80bbe00b8fe8fbc16092e0ad8c82a012f5ec11afad76
PREVIOUS_FEEDBACK_UI=17f68bcf84202340760fa7b1f0164732936270b5ba1d98f86868f384ab7dfdc1
LAUNCH=$7
SUP=$8
MANIFEST=$9
BASE=/userdata/sogoupromise-maintenance
UI=/userdata/e1-ui-preview-v11
ENTRY=/userdata/system/SogouE1
STATEBASE=/userdata/e1-managed-preview-v07
STATE=$STATEBASE/state
LOCK=/run/sogoupromise-maintenance.lock
FILES='SogouE1 CloudPanel.qml ClockSync.qml SyncGuard.qml SoundField.qml RecorderHeader.qml e1-time-helper supervise.sh e1-agent launch.sh'
die(){ echo "REFUSED: $*" >&2; exit 1; }
hex(){ [ "$1" != "" ] && [ "$1" = "$(printf '%s' "$1" | tr -cd '0-9a-f')" ] && [ "$(printf '%s' "$1" | wc -c | tr -d ' ')" = "$2" ]; }
regular(){ [ -f "$1" ] && [ ! -L "$1" ]; }
directory(){ [ -d "$1" ] && [ ! -L "$1" ]; }
absent(){ [ ! -e "$1" ] && [ ! -L "$1" ]; }
sha(){ regular "$1" || return 1; sha256sum "$1" | awk 'NR==1{print $1}'; }
hook(){ if absent "$ENTRY";then echo absent;else sha "$ENTRY";fi; }
sync_all(){ sync; }
case "$MODE" in install|upgrade|rollback|restore|uninstall) ;; *) die "bad mode";; esac
case "$TX" in "$BASE"/txn.*) id=${TX##*/txn.};; *) die "bad transaction";; esac
hex "$id" 32 || die "bad transaction ID"
for x in "$OEM" "$PATCHED" "$LAUNCH" "$SUP";do hex "$x" 64 || die "bad trusted digest";done
[ "$OLD" = absent ] || hex "$OLD" 64 || die "bad hook digest"
[ "$(id -u)" = 0 ] && [ "$(uname -m)" = aarch64 ] || die "unsupported device"
[ "$(sha /usr/bin/SogouE1)" = "$OEM" ] || die "OEM binary mismatch"
[ "$(sha /usr/bin/SogouLunch.sh)" = 2a2914cf3a8a40a729792047653504ce4ac57de6429a2d1e9e801857e7292ffe ] || die "OEM launcher mismatch"
[ "$(sha /usr/bin/SogouLunchProbe.sh)" = aea82851fa037bdd6d2ebfcbec640186920251c4983755c390caee8b34ad31bc ] || die "OEM probe mismatch"
directory /userdata && directory /userdata/system && directory "$BASE" && directory "$TX" || die "unsafe maintenance directory"
# The OEM BusyBox image has no stat applet. Kernel mountinfo identifies
# mount boundaries (including bind mounts) more precisely than st_dev.
# All three directories are below /userdata, with symlinked parents refused
# above. If no mount is at or below these paths they share its mount.
# Missing, empty, invalid or unreadable mount information must fail closed.
check_mounts(){
 [ -r /proc/self/mountinfo ] || die "mount information unavailable"
 awk '
  NF<10 || $1 !~ /^[0-9]+$/ || $2 !~ /^[0-9]+$/ || $3 !~ /^[0-9]+:[0-9]+$/ || $4 !~ /^\// || $5 !~ /^\// {bad=1}
  $5=="/" {root=1}
  $5=="/userdata/system" || $5=="/userdata/e1-ui-preview-v11" || $5=="/userdata/sogoupromise-maintenance" || index($5,"/userdata/system/")==1 || index($5,"/userdata/e1-ui-preview-v11/")==1 || index($5,"/userdata/sogoupromise-maintenance/")==1 {bad=1}
  END{if(!root || bad) exit 1}
 ' /proc/self/mountinfo || die "nested mount or invalid mount information in maintenance paths"
}
check_mounts
absent /oem/SogouLunch.sh && grep -q '^::respawn:/usr/bin/SogouLunchProbe.sh' /etc/inittab || die "unknown boot configuration"
mkdir "$LOCK" || die "another operation or stale lock; reboot normally before retry"
trap 'rmdir "$LOCK" 2>/dev/null || :' 0
trap 'exit 130' INT
trap 'exit 143' TERM HUP
[ "$(cat /proc/sys/kernel/random/boot_id)" = "$BOOT" ] || die "boot changed"
[ "$(hook)" = "$OLD" ] || die "startup entry changed"
[ "$OLD" = absent ] || [ "$OLD" = "$LAUNCH" ] || die "unknown startup entry"
absent "$TX/old-ui" && absent "$TX/old-launcher" && absent "$TX/committed" || die "transaction already used"
# Validate all fixed filenames, no manifest-controlled paths.
validate_ui(){
 d=$1
 directory "$d" || return 1
 for f in $FILES;do regular "$d/$f" && [ -x "$d/$f" ] || return 1;done
 actual=$(sha "$d/SogouE1") || return 1
 if [ "$actual" != "$PATCHED" ];then
  case "${2:-new}" in existing|rollback) [ "$actual" = "$PREVIOUS_UI" ] || [ "$actual" = "$PREVIOUS_FEEDBACK_UI" ] || return 1;; *) return 1;; esac
 fi
 [ "$(sha "$d/launch.sh")" = "$LAUNCH" ] && [ "$(sha "$d/supervise.sh")" = "$SUP" ]
}
inventory(){
 d=$1
 for f in $FILES;do h=$(sha "$d/$f") || return 1;printf '%s  %s\n' "$h" "$f";done
}
# The original live runtime can continue recording. Restore only disarms the
# next boot and never touches running executables or kills a process.
if [ "$MODE" = restore ];then
 check_mounts
 if [ "$OLD" != absent ];then mv "$ENTRY" "$TX/old-launcher";sync_all;fi
 printf '%s\n' restored > "$TX/committed";sync_all
 echo "PASS: OEM selected for next normal reboot; runtime and data retained"
 exit 0
fi
# No in-place overwrite of a running patched UI or agent. The OEM process
# must be running and all previous agents/helpers must be gone.
oem_running=0
for p in /proc/[0-9]*;do
 exe=$(readlink "$p/exe" 2>/dev/null || :)
 case "$exe" in
 /usr/bin/SogouE1) oem_running=1;;
 /userdata/*/SogouE1|/userdata/*/e1-agent|/userdata/*/e1-time-helper|/userdata/*/SogouE1\ \(deleted\)|/userdata/*/e1-agent\ \(deleted\)|/userdata/*/e1-time-helper\ \(deleted\)) die "patched runtime still running; restore and reboot normally";;
 esac
done
[ "$oem_running" = 1 ] || die "OEM UI not running"
had_ui=0
if ! absent "$UI";then
 validate_ui "$UI" existing || die "unknown or incomplete installed runtime; preserve it"
 had_ui=1
fi
case "$MODE" in install) [ "$had_ui" = 0 ] && [ "$OLD" = absent ] || die "existing runtime; use upgrade";;
 upgrade|uninstall) [ "$had_ui" = 1 ] || die "installed runtime missing";;
 rollback) :;;
esac
if [ "$MODE" != uninstall ];then
 hex "$MANIFEST" 64 || die "bad stage manifest digest"
 validate_ui "$TX/new-ui" "$MODE" || die "staged runtime invalid"
 [ "$(sha "$TX/new.sha256")" = "$MANIFEST" ] || die "stage manifest changed"
 inventory "$TX/new-ui" > "$TX/actual.sha256"
 cmp -s "$TX/new.sha256" "$TX/actual.sha256" || die "stage file integrity failed"
 [ -x "$TX/new-ui/e1-agent" ] && "$TX/new-ui/e1-agent" -version >/dev/null || die "ARM64 agent cannot execute"
 # Fresh state is initialized only by the agent. Existing binding and queue
 # are never replaced. No CA, token or private key is copied to the host.
 if absent "$STATEBASE";then mkdir -m 700 "$STATEBASE";fi
 directory "$STATEBASE" || die "unsafe state parent"
 if absent "$STATE";then
  mkdir -m 700 "$STATE"
  TMPDIR=/run "$TX/new-ui/e1-agent" -managed-init "$STATE" >/dev/null || die "state initialization failed"
 else
  directory "$STATE" || die "unsafe state directory"
  TMPDIR=/run "$TX/new-ui/e1-agent" -managed-status "$STATE" >/dev/null || die "existing state unreadable; never reinitialize"
 fi
fi
if [ "$had_ui" = 1 ];then inventory "$UI" > "$TX/old.sha256";fi
free=$(df -k /userdata | awk 'END{print $4}')
case "$free" in ''|*[!0-9]*) die "disk space unavailable";; esac
[ "$free" -ge 65536 ] || die "userdata reserve exhausted"
sync_all
# Commit order: disarm first, move old directory, move complete new directory,
# and arm the verified launcher last. A power loss before the last rename
# boots OEM; normal failures restore the previous directory and hook.
moving=0
committed=0
recover(){
 rc=$?
 trap - 0 INT TERM HUP
 if [ "$committed" = 0 ] && [ "$moving" = 1 ];then
  # The hook rename may have completed immediately before a signal. If
  # the new directory and exact hook are published, do not undo underneath it.
  if [ "$MODE" != uninstall ] && absent "$TX/new-ui" && [ "$(hook || :)" = "$LAUNCH" ];then
   sync_all || :;rmdir "$LOCK" 2>/dev/null || :;exit "$rc"
  fi
  # Only operate on this transaction's known paths; never remove a tree.
  if [ "$MODE" != uninstall ] && absent "$TX/new-ui" && directory "$UI" && absent "$TX/failed-ui";then
   mv "$UI" "$TX/failed-ui" || :
  fi
  if directory "$TX/old-ui" && absent "$UI";then mv "$TX/old-ui" "$UI" || :;fi
  if regular "$TX/old-launcher" && absent "$ENTRY" && validate_ui "$UI" existing;then
   mv "$TX/old-launcher" "$ENTRY" || :
  fi
  sync_all || :
  echo "RECOVERY: previous runtime or OEM retained; inspect transaction $TX" >&2
 fi
 rmdir "$LOCK" 2>/dev/null || :
 exit "$rc"
}
trap recover 0
[ "$(cat /proc/sys/kernel/random/boot_id)" = "$BOOT" ] && [ "$(hook)" = "$OLD" ] || die "device changed before commit"
check_mounts
moving=1
if [ "$OLD" != absent ];then mv "$ENTRY" "$TX/old-launcher";sync_all;fi
if [ "$had_ui" = 1 ];then mv "$UI" "$TX/old-ui";sync_all;fi
if [ "$MODE" != uninstall ];then
 mv "$TX/new-ui" "$UI"
 sync_all
 validate_ui "$UI" "$MODE" || die "published runtime invalid"
 inventory "$UI" > "$TX/published.sha256"
 cmp -s "$TX/new.sha256" "$TX/published.sha256" || die "published files changed"
 cp "$UI/launch.sh" "$TX/arm-launcher"
 chmod 700 "$TX/arm-launcher"
 [ "$(sha "$TX/arm-launcher")" = "$LAUNCH" ] && absent "$ENTRY" || die "launcher changed"
 sync_all
 mv "$TX/arm-launcher" "$ENTRY"
 # Atomic rename is the commit point. Never roll back the directory underneath
 # a newly armed hook, even if later evidence writing or ADB transport fails.
 committed=1
 sync_all
 [ "$(hook)" = "$LAUNCH" ] || die "launcher verification failed"
else
 committed=1
 sync_all
fi
printf '%s\n' "$MODE" > "$TX/committed";sync_all
echo "PASS: $MODE; reboot normally; previous runtime and data retained"
