#!/bin/bash
set -euo pipefail
export GOMAXPROCS=1 GIN_MODE=release GOGC=100 GOMEMLIMIT=off
cd "$1"
for scenario in Read DTO Request Header Query Path;do
 for name in Gin Equivalent first candidate;do
 bin=$name
 impl=Generated
 case "$name" in Gin|Equivalent) bin=first;impl=$name;; esac
 "./$bin.test" -test.run='^$' -test.bench="^BenchmarkHTTP$/^${impl}$/^${scenario}$" -test.benchtime=20000x -test.memprofilerate=32 -test.memprofile="out/$scenario-$name.mem"
 done
 for pair in Gin-first Equivalent-first first-candidate Gin-candidate Equivalent-candidate;do
 for metric in alloc_space alloc_objects;do
 go tool pprof -top "-$metric" -base "out/$scenario-${pair%-*}.mem" "out/$scenario-${pair#*-}.mem" > "out/$scenario-$pair-$metric.txt"
 done
 done
done
