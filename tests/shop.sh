#!/bin/sh
# Verify the standalone consumer against a private, disposable module proxy.
set -eu
cd "$(dirname "$0")/.."
export GOWORK=off
tmp=$(mktemp -d "${TMPDIR:-/tmp}/nestix-shop.XXXXXXXX")
trap 'chmod -R u+w "$tmp"; rm -rf "$tmp"' EXIT
. ./scripts/local-proxy.sh
# A second installed version also serves as a broken-template fault injection.
bad=v0.1.0-bad
broken="$tmp/src/$module@$bad"
cp -R "$src" "$broken"
sed 's/nestix.InstallV1(/nestix.BadAssembly(/' "$src/internal/compiler/generate.go" >"$broken/internal/compiler/generate.go"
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
GOBIN="$tmp/tools" go install "$module/cmd/nestix@$version"
GOBIN="$tmp/broken" go install "$module/cmd/nestix@$bad"
export PATH="$tmp/tools:$PATH"
mkdir "$tmp/empty"
cd "$tmp/empty"
nestix new shop
mv shop "$tmp/shop"
cd "$tmp/shop"
test "$(go list -mod=readonly -m)" = shop
test "$(cat nestix.yaml)" = "cliVersion: $version"
cp app.module.go "$tmp/root.before"
nestix g module users
cmp app.module.go "$tmp/root.before"
grep -Fx '// @Discover' internal/users/module.go
grep -Fx '// @Provider' internal/users/service.go
grep -F 'inject:""' internal/users/controller.go
if grep -E 'New(Service|Controller)|Providers:|Controllers:' internal/users/*.go; then exit 1; fi
test ! -e .nestix
test ! -e bin
go test -count=1 ./...
go build ./...
# Exercise the guide verbatim with the default module path in a separate copy.
mkdir "$tmp/guide"
cp -R "$tmp/shop" "$tmp/guide/shop"
(
    cd "$tmp/guide/shop"
    awk '/^~~~go$/ {show=1; next} /^~~~$/ {show=0} show' "$repo/docs/guides/getting-started.md" >app.module.go
    gofmt -w app.module.go
    nestix test
    assembly=.nestix/generated/assembly.go
    grep -F '"/users/:id"' "$assembly"
    cp "$assembly" "$tmp/discovered"
    # A Go import alone does not make this module reachable in the app graph.
    mkdir internal/users/child
    cat >internal/users/child/module.go <<'GO'
package child
import "github.com/1111mp/nestix"
// @Discover
var Module = nestix.Module{}
// @Provider
type invalid struct{}
GO
    echo 'package users; import _ "shop/internal/users/child"' >internal/users/helper.go
    printf 'package users\n// @Provider\ntype invalid struct{}\n' >internal/users/skip_test.go
    printf '//go:build ignore\n\npackage users\n// @Provider\ntype invalid struct{}\n' >internal/users/skip.go
    nestix generate
    cmp "$assembly" "$tmp/discovered"
    cat >internal/users/extra.go <<'GO'
package users
import "context"
// @Provider
type Extra struct{}
// @Controller /more
type More struct { Extra *Extra `inject:""` }
// @GET /all
func (*More) List(context.Context, struct{}) (string,error) { return "",nil }
GO
    nestix generate
    grep -F '"/more/all"' "$assembly"
    grep -F '.Extra{' "$assembly"
    cp "$assembly" "$tmp/with-extra"
    nestix generate
    cmp "$assembly" "$tmp/with-extra"
    rm internal/users/extra.go
    nestix generate
    cmp "$assembly" "$tmp/discovered"
    echo 'Discovery scope, stable assembly and removal passed.'
)
# Give the application its own import path and explicitly wire in both modules.
go mod edit -module=shop.test/store
cp "$repo/examples/08-shop/app.module.go" .
cp -R "$repo/examples/08-shop/internal/orders" internal/
cmp main.go "$repo/examples/08-shop/main.go"
cmp .gitignore "$repo/examples/08-shop/.gitignore"
# The checked-in users module should match a freshly scaffolded module.
diff -ru "$repo/examples/08-shop/internal/users" internal/users
grep -Fx '// @Discover' internal/orders/module.go
grep -F 'users.Lookup `inject:""`' internal/orders/controller.go
if grep -E 'New(Service|Controller)|Providers:|Controllers:' internal/orders/*.go; then exit 1; fi
test "$(go list -mod=readonly -m)" = shop.test/store
go mod edit -json >"$tmp/module.json"
if grep -q '"Replace": \[' "$tmp/module.json"; then
    echo "shop must not use replace" >&2
    exit 1
fi
grep -v "^$module " go.sum > "$tmp/dependencies.sum"
if [ "${1:-}" != --refresh ]; then
    cmp go.mod "$repo/examples/08-shop/go.mod"
    cmp "$tmp/dependencies.sum" "$repo/examples/08-shop/go.sum"
    cmp nestix.yaml "$repo/examples/08-shop/nestix.yaml"
fi
test ! -e .nestix
test ! -e bin
go test -trimpath -mod=readonly -count=1 ./...
go build -trimpath -mod=readonly ./...
python3 -B "$repo/tests/dev_logs.py" "$tmp"
python3 -B "$repo/tests/source_warnings.py" "$tmp"
python3 -B "$repo/tests/dev_reuse.py" "$tmp"
python3 -B "$repo/tests/dev_diff.py" "$tmp"
python3 "$repo/tests/cli.py" "$tmp" "$version" "$bad"
# Exercise the unmodified discovery graph and its real CLI output.
nestix test
nestix build
NESTIX_TEST_SHOP="$PWD" "$tmp/compiler.test" -test.run '^TestStandaloneShop$' -test.v

# TestGeneratedShop instruments the private constructor and removes an explicit
# controller registration. Keep those checks on the pre-A08 source only.
mkdir "$tmp/legacy"
cp go.mod go.sum nestix.yaml main.go app.module.go "$tmp/legacy/"
cp -R "$repo/tests/testdata/legacy/internal" "$tmp/legacy/"
cp -R "$tmp/legacy" "$tmp/auto"
python3 -B "$repo/tests/a08.py" "$tmp"
(cd "$tmp/auto" && python3 -B "$repo/tests/auto.py" "$tmp")
(cd "$tmp/legacy" && nestix test && nestix build)
NESTIX_TEST_SHOP="$tmp/legacy" "$tmp/compiler.test" -test.run '^Test(Standalone|Generated)Shop$' -test.v
go list -overlay=.nestix/generated/overlay.json -mod=readonly -deps . >"$tmp/deps"
grep -Fx "$module" "$tmp/deps"
if grep -E "^$module/(cmd|internal/(cli|compiler|watcher))(/|$)|^github.com/spf13/(cobra|pflag)$|^github.com/inconshreveable/mousetrap$|^github.com/fsnotify/fsnotify$|^golang.org/x/tools/" "$tmp/deps"; then
    echo "shop depends on tooling" >&2
    exit 1
fi
if [ "${1:-}" = --refresh ]; then
    cp go.mod nestix.yaml "$repo/examples/08-shop/"
    for example in "$repo"/examples/[0-9][0-9]-*; do
        cp "$tmp/dependencies.sum" "$example/go.sum"
    done
fi
