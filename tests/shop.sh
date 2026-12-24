#!/bin/sh
# Verify the standalone consumer against a private, disposable module proxy.
set -eu
cd "$(dirname "$0")/.."
export GOWORK=off
tmp=$(mktemp -d "${TMPDIR:-/tmp}/ginapp-shop.XXXXXXXX")
trap 'chmod -R u+w "$tmp"; rm -rf "$tmp"' EXIT
module=github.com/1111mp/gin-app
version=v0.0.0-t07
proxy="$tmp/proxy/$module/@v"
src="$tmp/src/$module@$version"
mkdir -p "$proxy" "$src"
cp go.mod go.sum LICENSE "$src/"
# Include production files only, never secrets or fixtures.
for dir in . route internal/runtime internal/adapter/gin internal/launch internal/cli internal/watcher internal/compiler cmd/ginapp; do
    mkdir -p "$src/$dir"
    for file in "$dir"/*.go; do
        case "$file" in *_test.go) continue;; esac
        cp "$file" "$src/$dir/"
    done
done
cp -R internal/cli/templates "$src/internal/cli/"
printf '%s\n' "$version" >"$proxy/list"
printf '{"Version":"%s","Time":"2026-12-23T00:00:00Z"}\n' "$version" >"$proxy/$version.info"
cp go.mod "$proxy/$version.mod"
(cd "$tmp/src" && zip -q -r -D "$proxy/$version.zip" "$module@$version")
# A second installed version also serves as a broken-template fault injection.
bad=v0.0.0-t07-bad
broken="$tmp/src/$module@$bad"
cp -R "$src" "$broken"
sed 's/ginapp.InstallV1(/ginapp.BadAssembly(/' "$src/internal/compiler/generate.go" >"$broken/internal/compiler/generate.go"
printf '%s\n' "$bad" >>"$proxy/list"
printf '{"Version":"%s","Time":"2026-12-24T00:00:00Z"}\n' "$bad" >"$proxy/$bad.info"
cp go.mod "$proxy/$bad.mod"
(cd "$tmp/src" && zip -q -r -D "$proxy/$bad.zip" "$module@$bad")

# Reuse third-party downloads without publishing or caching a fake release.
# Build the analyzer on the tooling side, before switching to the consumer cache.
go test -mod=readonly -c -o "$tmp/compiler.test" ./internal/compiler
export GOPROXY="file://$tmp/proxy,file://$(go env GOMODCACHE)/cache/download"
export GOMODCACHE="$tmp/modcache" GONOSUMDB="$module" GONOPROXY=none
repo=$PWD
GOBIN="$tmp/tools" go install "$module/cmd/ginapp@$version"
GOBIN="$tmp/broken" go install "$module/cmd/ginapp@$bad"
export PATH="$tmp/tools:$PATH"
mkdir "$tmp/empty"
cd "$tmp/empty"
ginapp new shop
mv shop "$tmp/shop"
cd "$tmp/shop"
test "$(go list -mod=readonly -m)" = shop
test "$(cat ginapp.yaml)" = "cliVersion: $version"
cp app.module.go "$tmp/root.before"
ginapp g module users
cmp app.module.go "$tmp/root.before"
test ! -e .ginapp
test ! -e bin
go test -count=1 ./...
go build ./...
# Exercise the guide verbatim with the default module path in a separate copy.
mkdir "$tmp/guide"
cp -R "$tmp/shop" "$tmp/guide/shop"
(
    cd "$tmp/guide/shop"
    awk '/^~~~go$/ {show=1; next} /^~~~$/ {show=0} show' "$repo/docs/getting-started.md" >app.module.go
    gofmt -w app.module.go
    ginapp test
    grep -F '"/users/:id"' .ginapp/generated/assembly.go
)
# Give the application its own import path and explicitly wire in both modules.
go mod edit -module=shop.test/store
cp "$repo/tests/shop/app.module.go" .
cp -R "$repo/tests/shop/internal/orders" internal/
cmp main.go "$repo/tests/shop/main.go"
cmp .gitignore "$repo/tests/shop/.gitignore"
diff -ru "$repo/tests/shop/internal/users" internal/users
test "$(go list -mod=readonly -m)" = shop.test/store
go mod edit -json >"$tmp/module.json"
if grep -q '"Replace": \[' "$tmp/module.json"; then
    echo "shop must not use replace" >&2
    exit 1
fi
if [ "${1:-}" != --refresh ]; then
    cmp go.mod "$repo/tests/shop/go.mod"
    cmp go.sum "$repo/tests/shop/go.sum"
    cmp ginapp.yaml "$repo/tests/shop/ginapp.yaml"
fi
test ! -e .ginapp
test ! -e bin
go test -trimpath -mod=readonly -count=1 ./...
go build -trimpath -mod=readonly ./...
python3 "$repo/tests/cli.py" "$tmp" "$version" "$bad"
GINAPP_TEST_SHOP="$PWD" "$tmp/compiler.test" -test.run '^Test(Standalone|Generated)Shop$' -test.v
go list -overlay=.ginapp/generated/overlay.json -mod=readonly -deps . >"$tmp/deps"
grep -Fx "$module" "$tmp/deps"
if grep -E "^$module/(cmd|internal/(cli|compiler|watcher))(/|$)|^github.com/spf13/(cobra|pflag)$|^github.com/inconshreveable/mousetrap$|^github.com/fsnotify/fsnotify$|^golang.org/x/tools/" "$tmp/deps"; then
    echo "shop depends on tooling" >&2
    exit 1
fi
if [ "${1:-}" = --refresh ]; then
    cp go.mod go.sum ginapp.yaml "$repo/tests/shop/"
fi
