#!/usr/bin/env bash
set -euo pipefail
[ "$(id -u)" != 0 ]
ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$ROOT"
work="$(mktemp -d)"
export TRIM_APPDEST="$work/target" TRIM_PKGETC="$work/etc" TRIM_PKGVAR="$work/var"
export TRIM_DATA_ACCESSIBLE_PATHS="$work/recordings"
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
# Retained var/ and etc/ simulate the framework's keep-data behavior.
# Assert byte identity through uninstall/reinstall hooks, then actually reopen.
printf 'recording-owned-by-user' > "$TRIM_DATA_ACCESSIBLE_PATHS/keep.txt"
python3 - "$TRIM_PKGVAR/instance/app.sqlite" <<'PY'
import sqlite3,sys
with sqlite3.connect(sys.argv[1]) as db:
    db.execute("CREATE TABLE IF NOT EXISTS lifecycle_test_marker (value TEXT)")
    db.execute("INSERT INTO lifecycle_test_marker VALUES ('retained')")
PY
head -c 32 /dev/urandom > "$TRIM_PKGVAR/instance/master.key"
chmod 600 "$TRIM_PKGVAR/instance/master.key"
sha256sum "$TRIM_PKGVAR/instance/app.sqlite" "$TRIM_PKGVAR/instance/master.key" > "$work/keep.sha256"
export wizard_data_action=keep
"$cmd/uninstall_init"
"$cmd/uninstall_callback"
"$cmd/install_init"
"$cmd/install_callback"
sha256sum -c "$work/keep.sha256"
# Simulate fnOS retaining var/ while recreating etc/.
rm -- "$TRIM_PKGETC/service.port"
"$cmd/install_callback"
sha256sum -c "$work/keep.sha256"
"$cmd/main" start
"$cmd/main" status
"$cmd/main" stop
python3 - "$TRIM_PKGVAR/instance/app.sqlite" <<'PY'
import sqlite3,sys
with sqlite3.connect(sys.argv[1]) as db:
    assert db.execute("SELECT value FROM lifecycle_test_marker").fetchone() == ("retained",)
PY
export wizard_data_action=delete
"$cmd/uninstall_init"
"$cmd/uninstall_callback"
test ! -e "$TRIM_PKGVAR/instance"
test -f "$TRIM_DATA_ACCESSIBLE_PATHS/keep.txt"
echo "Native lifecycle keep/reinstall/delete simulation passed"
