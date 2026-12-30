#!/bin/bash
set -euo pipefail
export GOMAXPROCS=1 GIN_MODE=release GOGC=100 GOMEMLIMIT=off
cd "$1"
compare(){
 for pair in second-candidate first-candidate original-candidate Gin-candidate Equivalent-candidate;do
 for metric in alloc_space alloc_objects;do
 go tool pprof -top -nodefraction=0 "-$metric" -base "$1/$2-${pair%-*}.mem" "$1/$2-${pair#*-}.mem" > "$1/$2-$pair-$metric.txt"
 done
 done
}
for scenario in Simple Unread Read DTO Request Header Query Path;do
 for name in Gin Equivalent original first second candidate;do
 bin=$name
 impl=Generated
 case "$name" in Gin|Equivalent) bin=first;impl=$name;; esac
 "./$bin.test" -test.run='^$' -test.bench="^BenchmarkHTTP$/^${impl}$/^${scenario}$" -test.benchtime=20000x -test.memprofilerate=32 -test.memprofile="out/$scenario-$name.mem"
 done
 compare out "$scenario"
done

# Match the historical budget workload too, using legacy.sh's binaries.
for scenario in Simple Unread Read;do
 for name in Gin Equivalent original first second candidate;do
 bin=$name
 impl=Nestix
 if [[ $name == Gin ]];then bin=first;impl=Gin;fi
 bench="^BenchmarkHTTPComparison$/^${scenario}$/^${impl}$"
 if [[ $name == Equivalent ]];then bin=first;bench="^BenchmarkEquivalent$/^${scenario}$";fi
 "./$bin.legacy" -test.run='^$' -test.bench="$bench" -test.benchtime=20000x -test.memprofilerate=32 -test.memprofile="out/legacy/$scenario-$name.mem"
 done
 compare out/legacy "$scenario"
done
