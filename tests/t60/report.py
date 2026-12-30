import json
import sys

print("| 实现 | 路径 | 轮 | 线程 | QPS | P50/95/99 µs | 错误事件 | 客户端/服务端核 | GC 次数/暂停 ms | 分配 MiB/s | 存活堆/堆/RSS 峰值 MiB |")
print("|---|---|---|---|---|---|---|---|---|---|---|")
for line in open(sys.argv[1]):
    r = json.loads(line)
    if r["phase"] != "measure":
        continue
    live, heap, rss = [max(s[k] for s in r["samples"])/unit for k, unit in
                       [("live", 2**20), ("heap", 2**20), ("rss_kib", 1024)]]
    print(f"| {r['impl']} | {r['path']} | {r['round']+1} | {r['threads']} | {r['qps']:.0f} "
          f"| {r['p50_us']}/{r['p95_us']}/{r['p99_us']} | {sum(r['errors'])} "
          f"| {r['client_cores']:.2f}/{r['server_cores']:.2f} | {r['gc']}/{r['pause_ms']:.1f} "
          f"| {r['alloc_mib_s']:.1f} | {live:.1f}/{heap:.1f}/{rss:.1f} |")
