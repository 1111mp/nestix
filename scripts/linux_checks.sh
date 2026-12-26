#!/usr/bin/env bash
# Run from the repository root in both PR and release checks.
set -eu
set -o pipefail
files=$(git ls-files -z -- '*.go' | xargs -0 gofmt -l --)
if [[ -n "$files" ]]; then printf '%s\n' "$files"; exit 1; fi
python3 -B tests/ci_scope.py
python3 -B tests/release_gate.py
python3 -B tests/platform_output.py
go vet -mod=readonly ./...
go test -mod=readonly -count=1 ./...
for mod in examples/*/go.mod; do
  (cd "$(dirname "$mod")" && GOWORK=auto go test -count=1 ./...)
done
