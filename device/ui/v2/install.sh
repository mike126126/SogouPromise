#!/usr/bin/env bash
# Single-step E1 UI v2 (iPod nano 6-style 2x2 paged menu) installer.
# Pulls the user's own OEM /usr/bin/SogouE1 over ADB, verifies its exact SHA256,
# builds the patched binary and UI v2 components in a private temp directory,
# backs up existing files on-device, and atomically updates /userdata/e1-ui-preview-v11.
# Never modifies /usr/bin/SogouE1, recordings, binding state, upload queue, or e1-agent.
set -euo pipefail
umask 077

die() { printf '停止：%s\n' "$*" >&2; exit 1; }
HERE=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
SUM="$HERE/SHA256SUMS"
BUILDER="$HERE/device/ui/v2/build_candidate.py"
OEM_SHA="d21daad748015a655560fa13779e8d70442ba80c0b5b37f8c0d6b824ce332800"
UI="/userdata/e1-ui-preview-v11"
COMPONENTS=(Desktop.qml PagedMenu.qml MenuGlyph.qml RecordingWave.qml RecorderHome.qml NativeRoutes.js V2Host.qml V2Power.qml)

[ "$#" = 0 ] || die '无需参数；多设备时请设置 E1_SERIAL'
[ -f "$SUM" ] && [ -f "$BUILDER" ] || die '请先完整解压 GitHub Actions 构建包'

command -v python3 >/dev/null 2>&1 || die '找不到 python3'
ADB=${ADB:-"$HOME/Downloads/platform-tools/adb"}
[ -x "$ADB" ] || ADB=$(command -v adb || true)
[ -n "$ADB" ] && [ -x "$ADB" ] || die '找不到 ADB'

sha() {
    if command -v shasum >/dev/null 2>&1; then
        shasum -a 256 "$1" | awk '{print $1}'
    else
        sha256sum "$1" | awk '{print $1}'
    fi
}

echo '1/5 校验安装包完整性…'
if command -v shasum >/dev/null 2>&1; then
    (cd "$HERE" && shasum -a 256 -c SHA256SUMS >/dev/null) || die '安装包 SHA256 校验失败'
else
    (cd "$HERE" && sha256sum -c SHA256SUMS >/dev/null) || die '安装包 SHA256 校验失败'
fi

SERIAL=${E1_SERIAL:-}
if [ -z "$SERIAL" ]; then
    SERIAL=$("$ADB" devices | tr -d '\r' | awk '$2=="device"{print $1}')
fi
[[ "$SERIAL" =~ ^[A-Za-z0-9._:-]+$ ]] || die '请只连接一台 E1，或设置 E1_SERIAL'

adb_safe() { "$ADB" -s "$SERIAL" "$@" </dev/null; }
remote() { adb_safe shell "$1" | tr -d '\r'; }
rsha() { remote "sha256sum '$1'" | awk 'NR==1{print $1}'; }

[ "$(adb_safe get-state | tr -d '\r')" = device ] || die 'ADB 设备未连接'
[ "$(remote 'id -u')" = 0 ] && [ "$(remote 'uname -m')" = aarch64 ] || die '不是已支持的 E1 ARM64 root 环境'
[ "$(remote "if [ -d '$UI' ] && [ ! -L '$UI' ] && [ -f /usr/bin/SogouE1 ] && [ ! -L /usr/bin/SogouE1 ]; then echo OK; fi")" = OK ] || die '未检测到已安装的 UI 运行环境或原厂 SogouE1'

boot=$(remote 'cat /proc/sys/kernel/random/boot_id')
[[ "$boot" =~ ^[0-9a-f-]{36}$ ]] || die '无法读取启动 ID'

port=$(adb_safe forward tcp:0 tcp:18862 | tr -d '\r')
[[ "$port" =~ ^[0-9]+$ ]] || die '无法连接录音状态接口'
WORK=$(mktemp -d "${TMPDIR:-/tmp}/e1-ui2-build.XXXXXX")
cleanup() {
    adb_safe forward --remove "tcp:$port" >/dev/null 2>&1 || true
    rm -rf "$WORK"
}
trap cleanup EXIT

check_idle() {
    local status
    status=$(curl --noproxy '*' --fail --silent --show-error --max-time 5 -H 'Host: 127.0.0.1:18862' "http://127.0.0.1:$port/control/sync/status") || die '无法获取录音状态；请回到录音笔主界面并等待'
    printf '%s' "$status" | grep -Eq '"recorder"[[:space:]]*:[[:space:]]*"idle"' || die '录音笔正在录音、暂停、保存或状态未知；请结束录音并等待空闲'
}

check_idle
[ "$(remote "if [ \"\$(df -k /userdata | awk 'END{print \$4}')\" -ge 32768 ]; then echo OK; fi")" = OK ] || die 'userdata 可用空间不足 32 MiB'

echo '2/5 读取并校验本机原厂 SogouE1…'
adb_safe pull /usr/bin/SogouE1 "$WORK/SogouE1.original" >/dev/null
[ "$(sha "$WORK/SogouE1.original")" = "$OEM_SHA" ] || die '原厂 SogouE1 SHA256 与当前支持版本不符，已中止'

echo '3/5 在临时目录构建 UI v2（2×2 分页菜单）…'
python3 -B "$BUILDER" --oem "$WORK/SogouE1.original" --output-dir "$WORK/candidate" >/dev/null

echo '4/5 暂存并校验设备端新文件…'
stage=$(remote "umask 077; mktemp -d '$UI/ui2-stage.XXXXXX'")
[[ "$stage" =~ ^/userdata/e1-ui-preview-v11/ui2-stage\.[A-Za-z0-9]+$ ]] || die '暂存路径异常'

for f in SogouE1 "${COMPONENTS[@]}"; do
    local_file="$WORK/candidate/$f"
    [ -f "$local_file" ] || die "缺少构建产物：$f"
    expected=$(sha "$local_file")
    adb_safe push "$local_file" "$stage/$f" >/dev/null
    [ "$(rsha "$stage/$f")" = "$expected" ] || die "传输 SHA256 校验失败：$f"
done

check_idle

echo '5/5 备份旧文件并原子切换…'
backup=$(remote "umask 077; mktemp -d '$UI/ui2-backup.XXXXXX'")
[[ "$backup" =~ ^/userdata/e1-ui-preview-v11/ui2-backup\.[A-Za-z0-9]+$ ]] || die '备份路径异常'

# Keep exact list of files to install in sync with COMPONENTS + SogouE1
result=$(remote "set -e
[ \"\$(cat /proc/sys/kernel/random/boot_id)\" = '$boot' ]
for f in SogouE1 Desktop.qml PagedMenu.qml MenuGlyph.qml RecordingWave.qml RecorderHome.qml NativeRoutes.js V2Host.qml V2Power.qml; do
    [ -f '$stage'/\"\$f\" ] && [ ! -L '$stage'/\"\$f\" ]
done
for f in SogouE1 Desktop.qml Honeycomb.qml QuickControls.qml PagedMenu.qml MenuGlyph.qml RecordingWave.qml RecorderHome.qml NativeRoutes.js V2Host.qml V2Power.qml; do
    if [ -f '$UI'/\"\$f\" ] && [ ! -L '$UI'/\"\$f\" ]; then
        cp -p '$UI'/\"\$f\" '$backup'/\"\$f\"
    fi
done
chmod 755 '$stage/SogouE1'
for f in Desktop.qml PagedMenu.qml MenuGlyph.qml RecordingWave.qml RecorderHome.qml NativeRoutes.js V2Host.qml V2Power.qml; do
    chmod 644 '$stage'/\"\$f\"
done
sync
for f in SogouE1 Desktop.qml PagedMenu.qml MenuGlyph.qml RecordingWave.qml RecorderHome.qml NativeRoutes.js V2Host.qml V2Power.qml; do
    mv -f '$stage'/\"\$f\" '$UI'/\"\$f\"
done
if [ -f '$UI/PagedMenu.qml' ] && [ -f '$UI/Honeycomb.qml' ]; then
    rm -f '$UI/Honeycomb.qml'
fi
if [ -f '$UI/QuickControls.qml' ]; then
    rm -f '$UI/QuickControls.qml'
fi
rmdir '$stage' 2>/dev/null || true
sync
echo OK")
[ "$result" = OK ] || die "切换失败，旧文件备份保留在 $backup"

for f in SogouE1 "${COMPONENTS[@]}"; do
    expected=$(sha "$WORK/candidate/$f")
    [ "$(rsha "$UI/$f")" = "$expected" ] || die "最终校验失败：$f，旧文件备份保留在 $backup"
done

printf '已完成 E1 UI v2（iPod nano 6 风格 2×2 分页菜单）更新！\n'
printf '旧文件已备份至：%s\n' "$backup"
printf '未修改原厂系统、录音文件、绑定状态、上传队列或 e1-agent。\n'
printf '请拔掉 USB 数据线，在空闲状态正常重启录音笔以生效。\n'
