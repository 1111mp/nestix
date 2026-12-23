#!/bin/sh
# Run from any directory. Keep the legacy entry away from local .env and services.
set -eu
cd "$(dirname "$0")/.."
export GOWORK=off
tmp=$(mktemp -d "${TMPDIR:-/tmp}/ginapp-t01.XXXXXXXX")
trap 'rm -rf "$tmp"' EXIT
go version
go test -mod=readonly -count=1 . ./route ./tests/architecture ./config/... ./internal/... ./pkg/...
go build -mod=readonly -o "$tmp/app" ./cmd/app
(
    cd "$tmp"
    rc=0
    env -i ./app >startup.log 2>&1 || rc=$?
    if [ "$rc" -ne 1 ] || ! grep -q 'Config error: .*APP_NAME' startup.log; then
        cat startup.log >&2
        exit 1
    fi
    echo "cmd/app: expected missing APP_NAME (exit 1)"
)

./tests/shop.sh

# The prototype is a separate Go module.
(
    cd prototype/a02
    go run -mod=readonly ./cmd/ginapp generate routes --check
    go build -mod=readonly ./cmd/...
    go test -mod=readonly -count=1 ./...
)
