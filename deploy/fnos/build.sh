#!/usr/bin/env bash
set -euo pipefail
umask 022
ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$ROOT"
arch="${1:?usage: build.sh amd64|arm64 output-directory [--signed|--prepare]}"
out="$(realpath -m "${2:?output directory required}")"
mode="${3:---unsigned}"
case "$arch" in amd64) platform=x86;; arm64) platform=arm;; *) exit 2;; esac
case "$mode" in --unsigned|--signed|--prepare) ;; *) exit 2;; esac
command -v fnpack >/dev/null
mkdir -p "$out"
work="$(mktemp -d)"
trap 'rm -rf -- "$work"' EXIT
stage="$work/sogoupromise"
cp -a deploy/fnos/package "$stage"
sed -i "s/^platform=.*/platform=$platform/" "$stage/manifest"
version="$(sed -n 's/^version=//p' "$stage/manifest")"
mkdir -p "$stage/app/bin" "$stage/app/ui/images" "$stage/app/licenses"
diff -qr frontend/app server/pwa_app
(
 cd server
 export GOOS=linux GOARCH="$arch" CGO_ENABLED=0 GOTOOLCHAIN=local GOFLAGS=-mod=readonly
 go mod verify
 go build -trimpath -ldflags="-s -w -buildid=" -o "$stage/app/bin/sogoupromise" .
)
cp LICENSE "$stage/LICENSE"
cp THIRD_PARTY_NOTICES.md "$stage/app/licenses/"
python3 scripts/collect_release_licenses.py "$stage/app/licenses/third-party" --server-binary "$stage/app/bin/sogoupromise"
/usr/bin/python3 - "$stage" <<'PY'
from PIL import Image
import pathlib, sys
stage = pathlib.Path(sys.argv[1])
im = Image.open("frontend/app/icon-512.png").convert("RGBA")
for size in (64, 256):
    icon = im.resize((size,size),Image.Resampling.LANCZOS)
    icon.save(stage / ("ICON.PNG" if size==64 else "ICON_256.PNG"))
    icon.save(stage / "app/ui/images" / f"icon_{size}.png")
PY
for script in "$stage"/cmd/*; do bash -n "$script"; chmod 755 "$script"; done
for file in "$stage"/config/* "$stage"/wizard/* "$stage"/app/ui/config; do python3 -m json.tool "$file" >/dev/null; done
if [ "$mode" = --prepare ]; then
 dest="$out/$arch"
 [ ! -e "$dest" ] || { echo "Refusing to overwrite $dest" >&2; exit 1; }
 mv -- "$stage" "$dest"
 printf 'Prepared %s\n' "$dest"
 exit 0
fi
if [ "$mode" = --unsigned ]; then
 (cd "$stage" && fnpack build --nosign)
else
 (cd "$stage" && fnpack build)
fi
mapfile -t packages < <(find "$work" -maxdepth 3 -type f -name '*.fpk')
[ "${#packages[@]}" -eq 1 ] || { echo "Expected exactly one FPK" >&2; exit 1; }
dest="$out/SogouPromise-fnos-$version-$arch.fpk"
[ ! -e "$dest" ] || { echo "Refusing to overwrite $dest" >&2; exit 1; }
cp "${packages[0]}" "$dest"
tar -tzf "$dest" > "$work/entries"
grep -Eq '(^|/)manifest$' "$work/entries"
grep -Eq '(^|/)app\.tgz$' "$work/entries"
(cd "$out" && sha256sum "$(basename "$dest")" > "$(basename "$dest").sha256")
printf 'Built %s\n' "$dest"
