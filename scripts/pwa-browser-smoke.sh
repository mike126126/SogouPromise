#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
chrome=$(command -v google-chrome || command -v chromium || command -v chromium-browser)
test -n "$chrome"
tmp=$(mktemp -d /tmp/sogou-c6-test-XXXXXXXX)
pid=
webpid=
proxypid=
cleanup(){
    local status=$?
    if [[ -n "$proxypid" ]]; then kill "$proxypid" 2>/dev/null || :; wait "$proxypid" 2>/dev/null || :; fi
    if [[ -n "$webpid" ]]; then kill "$webpid" 2>/dev/null || :; wait "$webpid" 2>/dev/null || :; fi
    if [[ -n "$pid" ]]; then kill "$pid" 2>/dev/null || :; wait "$pid" 2>/dev/null || :; fi
    # Chromium subprocesses may still release files immediately after browser exit.
    for attempt in 1 2 3 4 5; do
        if rm -rf -- "$tmp"; then return "$status"; fi
        sleep 0.2
    done
    echo "Failed to clean private browser test directory: $tmp" >&2
    return 1
}
trap cleanup EXIT
mkdir -m700 "$tmp/data"
(cd server && CGO_ENABLED=0 go build -o "$tmp/server" .)
printf '%s\n' 'BrowserTest123!' | "$tmp/server" --init-admin admin --data-dir "$tmp/data"
python3 scripts/pwa-browser-fixture.py "$tmp/data"
openssl req -x509 -newkey rsa:2048 -nodes -days 1 -subj /CN=127.0.0.1 -keyout "$tmp/key.pem" -out "$tmp/cert.pem" >/dev/null 2>&1
port=$(python3 -c 'import socket;s=socket.socket();s.bind(("127.0.0.1",0));print(s.getsockname()[1]);s.close()')
origin="https://127.0.0.1:$port"
"$tmp/server" --serve --data-dir "$tmp/data" --origin "$origin" --listen "127.0.0.1:$port" --tls-cert "$tmp/cert.pem" --tls-key "$tmp/key.pem" >"$tmp/server.log" 2>&1 &
pid=$!
for i in $(seq 1 50);do if curl --silent --fail --insecure "$origin/healthz" >/dev/null;then break;fi;sleep .2;done
curl --silent --fail --insecure "$origin/healthz" >/dev/null
# Second, genuinely fresh instance behind a local HTTPS proxy for the
# install/skip/inline-settings workflow. No real provider credentials or traffic.
freeport(){ python3 -c 'import socket;s=socket.socket();s.bind(("127.0.0.1",0));print(s.getsockname()[1]);s.close()'; }
webport=$(freeport)
"$tmp/server" --web-install --data-dir "$tmp/web-data" --listen "127.0.0.1:$webport" >"$tmp/web.log" 2>&1 &
webpid=$!
for i in $(seq 1 50);do
    if curl --silent --fail -H "Host: record.example.com" -H "X-Scheme: https" "http://127.0.0.1:$webport/v1/setup/status" >/dev/null;then break;fi
    sleep .2
done
proxyport=$(freeport)
weborigin="https://127.0.0.1:$proxyport"
python3 scripts/pwa-web-proxy-fixture.py "$webport" "$proxyport" "$tmp/cert.pem" "$tmp/key.pem" >"$tmp/proxy.log" 2>&1 &
proxypid=$!
for i in $(seq 1 50);do if curl --silent --fail --insecure "$weborigin/v1/setup/status" >/dev/null;then break;fi;sleep .2;done
curl --silent --fail --insecure "$weborigin/v1/setup/status" >/dev/null
node scripts/pwa-browser-smoke.mjs "$origin" "$tmp" "$chrome" "$weborigin"

