#!/bin/sh
# Build target binaries only. Native runtime checks live in platform_check.py.
set -eu
cd "$(dirname "$0")/.."
export GOWORK=off
tmp=$(mktemp -d "${TMPDIR:-/tmp}/nestix-cross.XXXXXXXX")
trap 'chmod -R u+w "$tmp"; rm -rf "$tmp"' EXIT
. ./scripts/local-proxy.sh
cache=$(go env GOMODCACHE)
urls=$(python3 - "$tmp/proxy" "$cache/cache/download" <<'PYTHON'
from pathlib import Path
import sys
print(",".join(Path(p).as_uri() for p in sys.argv[1:]))
PYTHON
)
export GOPROXY="$urls,$(go env GOPROXY)"
export GOMODCACHE="$tmp/modcache" GONOSUMDB="$module" GONOPROXY=none
GOBIN="$tmp/tools" go install "$module/cmd/nestix@$version"
mkdir "$tmp/shop"
cp -R examples/08-shop/*.go examples/08-shop/go.mod examples/08-shop/go.sum examples/08-shop/nestix.yaml examples/08-shop/internal "$tmp/shop/"
(cd "$tmp/shop" && go mod download "$module" && "$tmp/tools/nestix" generate)
for target in darwin/amd64 linux/arm64 linux/amd64 windows/amd64; do
    export GOOS="${target%/*}" GOARCH="${target#*/}" CGO_ENABLED=0
    out="$tmp/$target"
    mkdir -p "$out"
    echo "Building $target"
    go build -mod=readonly -o "$out/" ./...
    test -s "$out/nestix$(go env GOEXE)"
    go build -o "$out/" scripts/testdata/go.go
    go test -mod=readonly -c -o "$out/" ./internal/cli ./internal/runtime ./internal/watcher
    (cd "$tmp/shop" && go build -mod=readonly -overlay=.nestix/generated/overlay.json -o "$out/" .)
    file "$out"/*
done
