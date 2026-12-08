#!/usr/bin/env bash
# Upgrade only the known, installed UI11 + ClockFix Agent. No firmware/UI
# replacement, queue migration/reset, recording alteration, or forced reboot.
set -euo pipefail
umask 077
die(){ printf '停止：%s\n' "$*" >&2; exit 1; }
HERE=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
BIN="$HERE/SogouPromise-e1-agent-linux-arm64"
SUM="$HERE/SHA256SUMS"
ADB=${ADB:-"$HOME/Downloads/platform-tools/adb"}
[ -x "$ADB" ] || ADB=$(command -v adb || true)
[ -n "$ADB" ] && [ -x "$ADB" ] || die '找不到 ADB'
[ "$#" = 0 ] || die '无需参数；多设备时请设置 E1_SERIAL'
sha(){ if command -v shasum >/dev/null 2>&1; then shasum -a 256 "$1" | awk '{print $1}'; else sha256sum "$1" | awk '{print $1}'; fi; }
[ -f "$BIN" ] && [ -f "$SUM" ] || die '请先完整解压同一 GitHub 构建包'
expected=$(awk '$2=="SogouPromise-e1-agent-linux-arm64"{print $1}' "$SUM")
[[ "$expected" =~ ^[0-9a-f]{64}$ ]] && [ "$(sha "$BIN")" = "$expected" ] || die 'Agent SHA256 校验失败'
SERIAL=${E1_SERIAL:-}
if [ -z "$SERIAL" ]; then
 SERIAL=$("$ADB" devices | tr -d '\r' | awk '$2=="device"{print $1}')
fi
[[ "$SERIAL" =~ ^[A-Za-z0-9._:-]+$ ]] || die '请只连接一台 E1，或设置 E1_SERIAL'
adb_safe(){ "$ADB" -s "$SERIAL" "$@" </dev/null; }
remote(){ adb_safe shell "$1" | tr -d '\r'; }
rsha(){ remote "sha256sum '$1'" | awk 'NR==1{print $1}'; }
UI=/userdata/e1-ui-preview-v11
TARGET="$UI/e1-agent"
STATE=/userdata/e1-managed-preview-v07/state
[ "$(adb_safe get-state | tr -d '\r')" = device ] || die 'ADB 设备未连接'
[ "$(remote 'id -u')" = 0 ] && [ "$(remote 'uname -m')" = aarch64 ] || die '不是已支持的 E1 ARM64 root 环境'
[ "$(remote "if [ -d '$UI' ] && [ ! -L '$UI' ] && [ -d '$STATE' ] && [ ! -L '$STATE' ] && [ -f '$STATE/managed.json' ] && [ -f '$UI/SogouE1' ] && [ ! -L '$UI/SogouE1' ] && [ -f '$UI/supervise.sh' ] && [ ! -L '$UI/supervise.sh' ] && [ -x '$TARGET' ] && [ ! -L '$TARGET' ];then echo OK;fi")" = OK ] || die '未检测到已安装的 UI11 运行环境'
old_version=$(remote "'$TARGET' -version")
old_hash=$(rsha "$TARGET")
[[ "$old_hash" =~ ^[0-9a-f]{64}$ ]] || die '无法校验旧 Agent'
if [ "$old_hash" = "$expected" ];then echo 'Agent 已是此构建；如尚未重启，请正常重启录音笔。'; exit 0;fi
case "$old_version" in 0.10.1-runtime-clockfix|0.11.0-dev-library-observer|0.11.0-public-https|0.12.0-feedback-storage) ;; *) die "未知 Agent 版本：$old_version";; esac
boot=$(remote 'cat /proc/sys/kernel/random/boot_id')
[[ "$boot" =~ ^[0-9a-f-]{36}$ ]] || die '无法读取启动 ID'
# Use an ephemeral local ADB forward and the existing read-only recorder guard.
port=$(adb_safe forward tcp:0 tcp:18862 | tr -d '\r')
[[ "$port" =~ ^[0-9]+$ ]] || die '无法连接录音状态接口'
trap 'adb_safe forward --remove "tcp:$port" >/dev/null 2>&1 || true' EXIT
check_idle(){
 local status
 status=$(curl --noproxy '*' --fail --silent --show-error --max-time 5 -H 'Host: 127.0.0.1:18862' "http://127.0.0.1:$port/control/sync/status") || die '无法获取录音状态；请回到录音笔主界面并等待'
 printf '%s' "$status" | grep -Eq '"recorder"[[:space:]]*:[[:space:]]*"idle"' || die '录音笔正在录音、暂停、保存或状态未知；请结束录音并等待空闲'
}
check_idle
[ "$(remote "if [ \"\$(df -k /userdata | awk 'END{print \$4}')\" -ge 32768 ];then echo OK;fi")" = OK ] || die 'userdata 可用空间不足 32 MiB'
stage=$(remote "umask 077;mktemp -d '$UI/agent-stage.XXXXXX'")
[[ "$stage" =~ ^/userdata/e1-ui-preview-v11/agent-stage\.[A-Za-z0-9]+$ ]] || die '暂存路径异常'
adb_safe push "$BIN" "$stage/e1-agent"
[ "$(rsha "$stage/e1-agent")" = "$expected" ] || die '传输 SHA256 校验失败'
[ "$(remote "chmod 700 '$stage/e1-agent' && '$stage/e1-agent' -version")" = '0.12.0-feedback-storage' ] || die '新 Agent 无法运行或版本不符'
check_idle
backup=$(remote "umask 077;mktemp -d '$UI/agent-backup.XXXXXX'")
[[ "$backup" =~ ^/userdata/e1-ui-preview-v11/agent-backup\.[A-Za-z0-9]+$ ]] || die '备份路径异常'
result=$(remote "set -e
[ \"\$(cat /proc/sys/kernel/random/boot_id)\" = '$boot' ]
[ -f '$TARGET' ] && [ ! -L '$TARGET' ]
[ \"\$(sha256sum '$TARGET' | awk '{print \$1}')\" = '$old_hash' ]
[ -f '$stage/e1-agent' ] && [ ! -L '$stage/e1-agent' ]
[ \"\$(sha256sum '$stage/e1-agent' | awk '{print \$1}')\" = '$expected' ]
cp -p '$TARGET' '$backup/e1-agent'
[ \"\$(sha256sum '$backup/e1-agent' | awk '{print \$1}')\" = '$old_hash' ]
sync
mv '$stage/e1-agent' '$TARGET'
sync
echo OK")
[ "$result" = OK ] && [ "$(rsha "$TARGET")" = "$expected" ] || die "更新校验异常，旧 Agent 备份保留在 $backup"
printf '已安全更新 Agent：%s → 0.12.0-feedback-storage\n' "$old_version"
printf '旧 Agent 保留于 %s/e1-agent（SHA256 %s）\n' "$backup" "$old_hash"
printf '未修改 UI、原厂系统、录音、绑定或队列。请拔掉 USB，在空闲状态正常重启录音笔。\n'
