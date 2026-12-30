import statistics
import sys
from collections import defaultdict

rows = defaultdict(list)
seen = set()
for line in open(sys.argv[1]):
    if line.startswith("round="):
        rnd, name = [x.split("=")[1] for x in line.split()]
    if line.startswith("BenchmarkHTTP/"):
        key, _, ns, _, size, _, alloc, _ = line.split()
        _, impl, case = key.split("/")
        assert name == impl and (rnd, impl, case) not in seen
        seen.add((rnd, impl, case))
        rows[impl, case].append((float(ns), int(size), int(alloc)))
assert len(rows) == 45 and all(len(v) == 12 for v in rows.values())
med = {k: list(map(statistics.median, zip(*v))) for k, v in rows.items()}


def fmt(values, baseline=(0, 0, 0)):
    return " / ".join(f"{round(x-y, 2):g}" for x, y in zip(values, baseline))


print("| ns / B / allocs | Gin | Equivalent | Generated | Δ Gin | Δ Equivalent | Δ Generated Base |")
print("|---|---|---|---|---|---|---|")
for impl, case in med:
    if impl == "Gin":
        a, b, c = [med[i, case] for i in ("Gin", "Equivalent", "Generated")]
        print("| " + " | ".join([case, fmt(a), fmt(b), fmt(c), fmt(c, a), fmt(c, b),
              fmt(c, med["Generated", "Base"])]) + " |")
