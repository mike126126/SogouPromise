#!/usr/bin/env bash
# Build a native Linux deployment binary from this trusted checkout.
set -euo pipefail
umask 077
if [[ $# != 1 ]];then echo "Usage: scripts/build-server.sh /absolute/path/to/sogoupromise" >&2;exit 2;fi
if [[ "$(id -u)" = 0 ]];then echo "Build as a normal user, not root." >&2;exit 2;fi
if [[ "$(uname -s)" != Linux ]];then echo "Build on Linux (amd64/arm64)." >&2;exit 2;fi
case "$(uname -m)" in x86_64|aarch64) ;; *) echo "Unsupported architecture" >&2;exit 2;;esac
DEST=$1
[[ "$DEST" = /* && ! -e "$DEST" && ! -L "$DEST" && -d "$(dirname "$DEST")" ]] || { echo "Use a new absolute output path." >&2;exit 2; }
cd "$(dirname "$0")/.."
diff -qr frontend/app server/pwa_app
cd server
unset GOOS GOARCH GOARM GOAMD64 GOARM64
export CGO_ENABLED=0 GOTOOLCHAIN=local GOSUMDB=sum.golang.org GOFLAGS=-mod=readonly
go mod verify
go vet ./...
go test -count=1 ./...
TEMP=$(mktemp -d "$(dirname "$DEST")/.sogoupromise-build.XXXXXX")
trap 'rm -f "$TEMP/sogoupromise"; rmdir "$TEMP"' EXIT
go build -trimpath -ldflags="-s -w -buildid=" -o "$TEMP/sogoupromise" .
"$TEMP/sogoupromise" --version
"$TEMP/sogoupromise" --schema-version
# Hard-link atomically into an absent destination; no overwrite.
ln "$TEMP/sogoupromise" "$DEST"
sha256sum "$DEST"
