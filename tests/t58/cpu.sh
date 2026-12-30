#!/bin/bash
set -euo pipefail
export GOMAXPROCS=1 GIN_MODE=release GOGC=100 GOMEMLIMIT=off
cd "$1"
for name in fourth candidate; do
 for scenario in Simple Unread; do
  file="out/$name-$scenario"
  "./$name.legacy" -test.run='^$' -test.bench="^BenchmarkHTTPComparison$/^$scenario$/^Nestix$" -test.benchtime=4s -test.cpuprofile="$file.cpu"
  go tool pprof -top -cum -nodefraction=0 "./$name.legacy" "$file.cpu" > "$file.txt"
 done
done
