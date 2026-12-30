#!/bin/bash
set -euo pipefail
export GOWORK=off GIN_MODE=release
root=$(git rev-parse --show-toplevel)
out=${1:?absolute output directory}
[[ "$out" = /* ]]
mkdir -p "$out"
mkdir "$out/tree"
git archive HEAD | tar -x -C "$out/tree"
cd "$out/tree"
cp "$root/tests/t58/testdata/bridge.go" .
cp "$root/tests/t58/testdata/hooks.go" internal/adapter/gin/
cat >> internal/adapter/gin/hooks.go <<'GO'
var BenchmarkBind = bindJSON
var BenchmarkValidate = validateInput
var BenchmarkWrite = writeSuccess
GO
mkdir probe
cp -R "$root/tests/t58/testdata/probe/gen" probe/
cp "$root/tests/t59/testdata/"*.go go.mod go.sum probe/
cd probe
go mod edit -module=github.com/1111mp/nestix/bench -require=github.com/1111mp/nestix@v0.0.0 -replace=github.com/1111mp/nestix=..
echo 'cliVersion: v0.3.0' > nestix.yaml
overlay=$(go run ./gen)
cp .nestix/generated/assembly.go "$out/assembly.go"
go test -overlay="$overlay" -c -o "$out/http.test" .
"$out/http.test" -test.v
go test -race -overlay="$overlay" -v .
go vet -overlay="$overlay" .
