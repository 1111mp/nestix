#!/bin/bash
# Hold the route table fixed, changing only NewLocal's lifetime.
set -euo pipefail
export GOWORK=off GIN_MODE=release GOGC=100 GOMEMLIMIT=off
cd "$1"
out=$PWD
mkdir plain
cp -R tree/probe/gen tree/probe/*.go tree/probe/go.* tree/probe/nestix.yaml plain/
cd plain
go mod edit -replace=github.com/1111mp/nestix=../tree
sed 's/nestix.RequestScoped(NewLocal)/NewLocal/' main.go > tmp
mv tmp main.go
overlay=$(go run ./gen)
cp .nestix/generated/assembly.go "$out/plain.go"
if grep -q 'Request: true' "$out/plain.go"; then exit 1; fi
go test -overlay="$overlay" -c -o "$out/plain.test" .
cd ..
export GOMAXPROCS=1
bins=(plain http)
for ((r=0;r<12;r++));do
 for ((i=0;i<2;i++));do
  name=${bins[$(((i+r)%2))]}
  echo "round=$r name=$name"
  "./$name.test" -test.run='^$' -test.bench='^BenchmarkHTTP$/^Generated$/^Base$' -test.benchtime=150ms -test.benchmem
 done
done > scope.log
python3 - <<'PY'
import statistics
rows = {"plain": [], "http": []}
for line in open("scope.log"):
    if line.startswith("round="):
        name = line.strip().split("=")[-1]
    if line.startswith("BenchmarkHTTP"):
        rows[name].append(list(map(float, line.split()[2::2])))
for name, values in rows.items():
    assert len(values) == 12
    print(name, list(map(statistics.median, zip(*values))))
PY
