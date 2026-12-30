#!/bin/bash
set -euo pipefail
root=$(git rev-parse --show-toplevel)
d=$root/tests/t58/testdata
out=$1
shift
if (( $# == 0 )); then
 set -- original:e71a14b first:2b47465 fourth:93fccea candidate:HEAD
fi
for pair in "$@"; do
 name=${pair%:*}
 rev=${pair#*:}
 tree=$out/$name
 mkdir -p "$tree/probe"
 git -C "$root" archive "$rev" | tar -x -C "$tree"
 cp "$d/bridge.go" "$tree/"
 cp "$root/internal/adapter/gin/comparison_test.go" "$d/equivalent_test.go" "$tree/internal/adapter/gin/"
 cp "$d/hooks.go" "$tree/internal/adapter/gin/"
 cp -R "$d/probe/" "$tree/probe/"
 cd "$tree/probe"
 cp ../go.mod ../go.sum .
 go mod edit -module=github.com/1111mp/nestix/bench -require=github.com/1111mp/nestix@v0.0.0 -replace=github.com/1111mp/nestix=..
 echo 'cliVersion: v0.3.0' > nestix.yaml
 overlay=$(go run ./gen)
 cp .nestix/generated/assembly.go "$out/$name.go"
 go test -overlay="$overlay" -c -o "$out/$name.test" .
 GIN_MODE=release "$out/$name.test" -test.v
done
