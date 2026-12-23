#!/bin/sh
# Run from any directory. Keep the legacy entry away from local .env and services.
set -eu
cd "$(dirname "$0")/.."
export GOWORK=off
tmp=$(mktemp -d "${TMPDIR:-/tmp}/ginapp-t01.XXXXXXXX")
trap 'rm -rf "$tmp"' EXIT
go version
go test -mod=readonly -count=1 ./tests/architecture ./config/... ./internal/... ./pkg/...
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

# Exercise a standalone checkout without inheriting the repository or generated files.
mkdir "$tmp/shop"
cp -R tests/shop/. "$tmp/shop/"
(
    cd "$tmp/shop"
    rm -rf .ginapp bin
    test "$(go list -mod=readonly -m)" = shop.test/store
    go mod edit -json >"$tmp/module.json"
    if grep -q '"Replace": \[' "$tmp/module.json"; then
        echo "shop must not use replace" >&2
        exit 1
    fi
    go test -mod=readonly -count=1 ./...
    go build -mod=readonly ./...
)

# The prototype is a separate Go module.
(
    cd prototype/a02
    go run -mod=readonly ./cmd/ginapp generate routes --check
    go build -mod=readonly ./cmd/...
    go test -mod=readonly -count=1 ./...
)
