#!/bin/bash
set -euo pipefail
export GOWORK=off GIN_MODE=release GOMAXPROCS=4 GOGC=100 GOMEMLIMIT=off
d=$1
mkdir "$d/candidate/network"
cp tests/t58/testdata/network/* "$d/candidate/network/"
cd "$d/candidate/network"
cp ../probe/go.{mod,sum} .
cp -R ../probe/gen .
echo 'cliVersion: v0.3.0' > nestix.yaml
overlay=$(go run ./gen)
cp .nestix/generated/assembly.go "$d/out/network.go"
go build -overlay="$overlay" -o "$d/network" .
"$d/network" | tee "$d/out/network.log"
