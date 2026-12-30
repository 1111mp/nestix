#!/bin/bash
set -euo pipefail
export GOMAXPROCS=1 GIN_MODE=release GOGC=100 GOMEMLIMIT=off
cd "$1"
mkdir -p out
names=(Gin Equivalent dev candidate)
for name in "${names[@]}";do : > "out/$name.txt";done
: > out/raw.log
for ((round=0;round<12;round++)); do
 for ((i=0;i<4;i++));do
 name=${names[$(((round+i)%4))]}
 bin=dev; impl=Generated
 case "$name" in Gin|Equivalent) impl=$name;; candidate) bin=candidate;; esac
 echo "round=$round name=$name" >> out/raw.log
 "./$bin.test" -test.run='^$' -test.bench="^BenchmarkHTTP$/^${impl}$/^(Unread|Header|Twice|MultiUnread|MultiHeader|MultiTwice|Read)$" -test.benchtime=100ms -test.benchmem |
 tee -a out/raw.log | sed "s|HTTP/$impl/|HTTP/|" >> "out/$name.txt"
 done
done
cd out
benchstat Gin.txt Equivalent.txt dev.txt candidate.txt > stats.txt
benchstat dev.txt candidate.txt > changes.txt
cat changes.txt
