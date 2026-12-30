#!/bin/bash
set -euo pipefail
export GOWORK=off GIN_MODE=release
root=$(git rev-parse --show-toplevel)
out=${1:?absolute output directory}
[[ "$out" = /* ]]
mkdir -p "$out"
mkdir "$out/network"
cp "$root/tests/t58/testdata/network/handlers.go" "$root/tests/t60/testdata/main.go" "$out/tree/go.mod" "$out/tree/go.sum" "$out/network/"
cp -R "$root/tests/t58/testdata/probe/gen" "$out/network/"
cd "$out/network"
go mod edit -module=github.com/1111mp/nestix/bench -require=github.com/1111mp/nestix@v0.0.0 -replace=github.com/1111mp/nestix="$out/tree"
echo 'cliVersion: v0.3.0' > nestix.yaml
overlay=$(go run ./gen)
cp .nestix/generated/assembly.go "$out/network.go"
go build -overlay="$overlay" -o "$out/server" .
go vet -overlay="$overlay" .
