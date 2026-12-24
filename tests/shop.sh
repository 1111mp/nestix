#!/bin/sh
# Verify the standalone consumer against a private, disposable module proxy.
set -eu
cd "$(dirname "$0")/.."
export GOWORK=off
tmp=$(mktemp -d "${TMPDIR:-/tmp}/ginapp-shop.XXXXXXXX")
trap 'chmod -R u+w "$tmp"; rm -rf "$tmp"' EXIT
module=github.com/1111mp/gin-app
version=v0.0.0-t06
proxy="$tmp/proxy/$module/@v"
src="$tmp/src/$module@$version"
mkdir -p "$proxy" "$src" "$tmp/shop"
cp go.mod go.sum LICENSE "$src/"
# Include production files only, never the old application, secrets or fixtures.
for dir in . route internal/runtime internal/adapter/gin internal/launch internal/cli internal/watcher internal/compiler cmd/ginapp; do
    mkdir -p "$src/$dir"
    for file in "$dir"/*.go; do
        case "$file" in *_test.go) continue;; esac
        cp "$file" "$src/$dir/"
    done
done
printf '%s\n' "$version" >"$proxy/list"
printf '{"Version":"%s","Time":"2026-12-23T00:00:00Z"}\n' "$version" >"$proxy/$version.info"
cp go.mod "$proxy/$version.mod"
(cd "$tmp/src" && zip -q -r -D "$proxy/$version.zip" "$module@$version")
# A second installed version also serves as a broken-template fault injection.
bad=v0.0.0-t06-bad
broken="$tmp/src/$module@$bad"
cp -R "$src" "$broken"
sed 's/ginapp.InstallV1(/ginapp.BadAssembly(/' "$src/internal/compiler/generate.go" >"$broken/internal/compiler/generate.go"
printf '%s\n' "$bad" >>"$proxy/list"
printf '{"Version":"%s","Time":"2026-12-24T00:00:00Z"}\n' "$bad" >"$proxy/$bad.info"
cp go.mod "$proxy/$bad.mod"
(cd "$tmp/src" && zip -q -r -D "$proxy/$bad.zip" "$module@$bad")
cp -R tests/shop/. "$tmp/shop/"
# Reuse third-party downloads without publishing or caching a fake release.
# Build the analyzer on the tooling side, before switching to the consumer cache.
go test -mod=readonly -c -o "$tmp/compiler.test" ./internal/compiler
export GOPROXY="file://$tmp/proxy,file://$(go env GOMODCACHE)/cache/download"
export GOMODCACHE="$tmp/modcache" GONOSUMDB="$module" GONOPROXY=none
repo=$PWD
GOBIN="$tmp/tools" go install "$module/cmd/ginapp@$version"
GOBIN="$tmp/broken" go install "$module/cmd/ginapp@$bad"
export PATH="$tmp/tools:$PATH"
cd "$tmp/shop"
rm -rf .ginapp bin
test "$(go list -mod=readonly -m)" = shop.test/store
go mod edit -json >"$tmp/module.json"
if grep -q '"Replace": \[' "$tmp/module.json"; then
    echo "shop must not use replace" >&2
    exit 1
fi
if [ "${1:-}" = --refresh ]; then
    # Explicit opt-in when the framework source snapshot changes.
    grep -v "^$module " go.sum >"$tmp/sums" || test ! -s "$tmp/sums"
    mv "$tmp/sums" go.sum
    go mod edit -require="$module@$version"
    go mod tidy
fi
go test -trimpath -mod=readonly -count=1 ./...
go build -trimpath -mod=readonly ./...
python3 "$repo/tests/cli.py" "$tmp" "$version" "$bad"
GINAPP_TEST_SHOP="$PWD" "$tmp/compiler.test" -test.run '^Test(Standalone|Generated)Shop$' -test.v
go list -overlay=.ginapp/generated/overlay.json -mod=readonly -deps . >"$tmp/deps"
grep -Fx "$module" "$tmp/deps"
if grep -E "^$module/(cmd|internal/(cli|compiler|watcher))(/|$)|^github.com/fsnotify/fsnotify$|^golang.org/x/tools/" "$tmp/deps"; then
    echo "shop depends on tooling" >&2
    exit 1
fi
if [ "${1:-}" = --refresh ]; then
    cp go.mod go.sum "$repo/tests/shop/"
fi
