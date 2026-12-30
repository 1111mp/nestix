"""Summarize the three measured wrk rounds, excluding all warmups."""
import re
import statistics
import sys
from pathlib import Path

log = Path(sys.argv[1]).read_text()
blocks = log.split("round=")[1:]
if len(blocks) != 36 or "Socket errors" in log or "Non-2xx" in log:
    sys.exit("incomplete run or wrk errors: inspect network.log")
samples = {}
for block in blocks:
    header, output = block.split("\n", 1)
    match = re.fullmatch(r"([123]) path=(\S+) name=(Gin|Nestix) duration=([38])s", header)
    if not match:
        sys.exit(f"unexpected header: {header}")
    number, path, name, duration = match.groups()
    key = (path, name, number, duration)
    if key in samples:
        sys.exit(f"duplicate: {key}")
    samples[key] = float(re.search(r"Requests/sec:\s+([0-9.]+)", output)[1])
for path in ("/", "/users/42", "/echo"):
    rates = []
    for name in ("Gin", "Nestix"):
        values = [samples[path, name, i, "8"] for i in "123"]
        rates.append(statistics.median(values))
        print(path, name, values, "median", rates[-1])
    print(path, f"Nestix/Gin {rates[1] / rates[0]:.2%}")
