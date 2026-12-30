#!/bin/bash
set -euo pipefail
export GOMAXPROCS=1 GIN_MODE=release GOGC=100 GOMEMLIMIT=off
root=$(git rev-parse --show-toplevel)
cd "$1"
{ git -C "$root" rev-parse HEAD; go version; grep 'gin-gonic/gin ' tree/go.mod; echo "GOMAXPROCS=$GOMAXPROCS GOGC=$GOGC GOMEMLIMIT=$GOMEMLIMIT"; } > env.txt
names=(Gin Equivalent Generated)
for ((r=0;r<12;r++));do
 for ((i=0;i<3;i++));do
  n=${names[$(((i+r)%3))]}
  echo "round=$r name=$n"
  ./http.test -test.run='^$' -test.bench="^BenchmarkHTTP$/^${n}$" -test.benchtime=100ms -test.benchmem
 done
done > raw.log
python3 "$root/tests/t59/report.py" raw.log > summary.md
for case in Request Order Interceptor; do
 ./http.test -test.run='^$' -test.bench="^BenchmarkHTTP$/^Generated$/^${case}$" -test.benchtime=2s -test.cpuprofile="$case.cpu" -test.memprofile="$case.mem"
 go tool pprof -top -cum -nodecount=40 http.test "$case.cpu" > "$case.cpu.txt"
 go tool pprof -top -alloc_space -nodecount=25 http.test "$case.mem" > "$case.mem.txt"
done
