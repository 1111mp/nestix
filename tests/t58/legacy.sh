#!/bin/bash
set -euo pipefail
export GIN_MODE=release GOMAXPROCS=1 GOGC=100 GOMEMLIMIT=off
cd "$1"
mkdir -p out/legacy
for tree in original first second candidate;do
 (cd "$tree" && go test -c -o "../$tree.legacy" ./internal/adapter/gin)
 "./$tree.legacy" -test.run='^Test(Comparison|Equivalent)Responses$'
done
names=(Gin Equivalent original first second candidate)
for name in "${names[@]}";do : > "out/legacy/$name.txt";done
: > out/legacy/raw.log
for ((round=0;round<12;round++));do
 for ((i=0;i<6;i++));do
 name=${names[$(((round+i)%6))]}
 bin=$name
 impl=Nestix
 if [[ $name == Gin ]];then bin=first;impl=Gin;fi
 echo "round=$round name=$name" >> out/legacy/raw.log
 bench="^BenchmarkHTTPComparison$/./^${impl}$"
 if [[ $name == Equivalent ]];then bin=first;bench='^BenchmarkEquivalent$';fi
 "./$bin.legacy" -test.run='^$' -test.bench="$bench" -test.benchtime=200ms -test.benchmem |
 tee -a out/legacy/raw.log | sed -E 's!BenchmarkEquivalent!BenchmarkHTTPComparison!; s!/(Gin|Nestix)([[:space:]])!\2!' >> "out/legacy/$name.txt"
 done
done
cd out/legacy
benchstat Gin.txt Equivalent.txt original.txt first.txt second.txt candidate.txt > stats.txt
benchstat second.txt candidate.txt > changes.txt
