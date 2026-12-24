#!/bin/sh
# Full framework regression, including the standalone shop module.
set -eu
cd "$(dirname "$0")/.."
export GOWORK=off
go version
go test -mod=readonly -count=1 ./...
go build -mod=readonly ./...
./tests/shop.sh
sh ./tests/try.sh
