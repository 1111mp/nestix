"""Summarize all fixed-rate measurement rounds, retaining extremes."""
from collections import defaultdict
import json
from statistics import median
import sys

groups = defaultdict(list)
for line in open(sys.argv[1]):
    row = json.loads(line)
    if row["phase"] == "measure":
        groups[row["path"], row["impl"], row["target"], row["threads"]].append(row)

print("| 路径 | 实现 | 目标 | 客户端 P | 轮数 | 最低窗口达成率 | 平均成功 QPS | 错误/请求 | 客户端峰值核数¹ | 发压滞后 P99 µs² | 发送后 P99 µs² | 各轮计划起算 P99 µs | 最慢 µs |")
print("|" + "---|" * 13)
for (path, impl, rate, threads), rows in sorted(groups.items()):
    count = sum(r["count"] for r in rows)
    errors = sum(sum(r["errors"]) for r in rows)
    assert all(r["count"] == round(r["in_window_ratio"] * r["count"]) +
               r["late_success"] + sum(r["errors"]) for r in rows)
    qps = (count - errors) * 1e6 / sum(r["duration_us"] for r in rows)
    p99 = "/".join(str(r["p99_us"]) for r in rows)
    print(f"| {path} | {impl} | {rate} | {threads} | {len(rows)} "
          f"| {min(r['in_window_ratio'] for r in rows):.4%} | {qps:.2f} | {errors}/{count} "
          f"| {max(r['client_cores'] for r in rows):.2f} "
          f"| {median(r['lag_p99_us'] for r in rows):g} "
          f"| {median(r['wire_p99_us'] for r in rows):g} "
          f"| {p99} | {max(r['max_us'] for r in rows)} |")
print("\n¹ 各轮平均 CPU 核数的最大值。² 各轮 P99 的中位数。")
