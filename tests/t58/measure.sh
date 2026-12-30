#!/bin/bash
set -euo pipefail
export GOMAXPROCS=1 GIN_MODE=release GOGC=100 GOMEMLIMIT=off
cd "$1"
mkdir -p out
names=(Gin Equivalent original first second candidate)
for name in "${names[@]}";do : > "out/$name.txt";done
: > out/raw.log
select_impl(){
 bin=$1
 impl=Generated
 case "$1" in Gin|Equivalent) bin=first;impl=$1;; esac
}
for ((round=0;round<12;round++));do
 for ((i=0;i<6;i++));do
 name=${names[$(((round+i)%6))]}
 select_impl "$name"
 echo "round=$round name=$name" >> out/raw.log
 "./$bin.test" -test.run='^$' -test.bench="^BenchmarkHTTP$/^${impl}$" -test.benchtime=100ms -test.benchmem |
 tee -a out/raw.log | sed "s|HTTP/$impl/|HTTP/|" >> "out/$name.txt"
 done
done
cd out
benchstat Gin.txt Equivalent.txt original.txt first.txt second.txt candidate.txt > stats.txt
benchstat second.txt candidate.txt > changes.txt
benchstat Equivalent.txt candidate.txt > gap.txt
