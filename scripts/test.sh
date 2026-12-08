#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
go version | grep -E '^go version go[0-9]'
export CGO_ENABLED=0 GOTOOLCHAIN=local GOSUMDB=sum.golang.org GOFLAGS=-mod=readonly
for dir in device/agent server; do
 (
  cd "$dir"
  go mod verify
  go vet ./...
  go test -count=1 ./...
 )
done
go test ./device/timehelper/main.go ./device/timehelper/main_test.go
python3 device/boot_mock_test.py
python3 -B device/installer/maintenance_test.py
python3 -B deploy/manage_test.py
bash -n scripts/build-server.sh
for script in device/installer/*.sh; do bash -n "$script"; done
for script in device/boot/*.sh; do sh -n "$script"; done
