#!/usr/bin/env bash
set -euo pipefail
[ "$(id -u)" != 0 ]
ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$ROOT"
work="$(mktemp -d)"
export TRIM_APPDEST="$work/target" TRIM_PKGETC="$work/etc" TRIM_PKGVAR="$work/var"
export TRIM_DATA_ACCESSIBLE_PATHS="$work/recordings"
export wizard_setup_code=0123456789abcdef0123456789abcdef
export wizard_port="$(python3 -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1",0)); print(s.getsockname()[1])')"
cmd="$ROOT/deploy/fnos/package/cmd"
trap '"$cmd/main" stop || true; rm -rf -- "$work"' EXIT
mkdir -p "$TRIM_APPDEST/bin" "$TRIM_PKGETC" "$TRIM_PKGVAR" "$TRIM_DATA_ACCESSIBLE_PATHS"
(cd server && CGO_ENABLED=0 GOTOOLCHAIN=local GOFLAGS=-mod=readonly go build -o "$TRIM_APPDEST/bin/sogoupromise" .)
"$cmd/install_init"
"$cmd/install_callback"
"$cmd/main" start
"$cmd/main" status
"$cmd/main" start
curl --noproxy '*' -fsS "http://127.0.0.1:$wizard_port/healthz"
test -s "$TRIM_PKGVAR/instance/app.sqlite"
"$cmd/config_callback"
"$cmd/main" status
"$cmd/upgrade_init"
if "$cmd/main" status; then echo "still running after upgrade_init"; exit 1; else [ "$?" -eq 3 ]; fi
"$cmd/upgrade_callback"
"$cmd/main" start
"$cmd/main" status
"$cmd/main" stop
test -s "$TRIM_PKGVAR/instance/app.sqlite"
"$cmd/uninstall_callback"
test -s "$TRIM_PKGVAR/instance/app.sqlite"
test -d "$TRIM_DATA_ACCESSIBLE_PATHS"
echo "Native lifecycle simulation passed"
