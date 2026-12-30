"""Run local fixed-rate or wrk smoke tests. Requires ps, macOS or Linux."""
import argparse
import json
import os
from pathlib import Path
import subprocess
import threading
import urllib.request

root = Path(__file__).resolve().parent
parser = argparse.ArgumentParser()
parser.add_argument("out", type=Path)
parser.add_argument("--seconds", type=int, default=4)
parser.add_argument("--warm", type=int, default=2)
parser.add_argument("--rounds", type=int, default=1)
parser.add_argument("--threads", type=int, nargs="+", default=[4, 5])
parser.add_argument("--connections", type=int, default=100)
parser.add_argument("--rate", type=int, help="fixed QPS, --threads sets client GOMAXPROCS")
parser.add_argument("--path", choices=["/", "/users/42", "/echo"])
args = parser.parse_args()
if min(args.seconds, args.warm, args.rounds, args.connections, *args.threads) < 1 or any(
        args.connections % n for n in args.threads if args.rate is None) or (
        args.rate is not None and args.rate < 1):
    parser.error("positive settings and equal connections per thread required")
env = dict(os.environ, GIN_MODE="release", GOMAXPROCS="4", GOGC="100", GOMEMLIMIT="off")
out = args.out.resolve()
body = b'{"message":"Hello world!"}'
loads = [("/", b'"Hello world!"'), ("/users/42", b'"42"'), ("/echo", body)]
opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))


def sample(server, label):
    print(label, file=server.stdin, flush=True)
    data = json.loads(server.stdout.readline())
    data["rss_kib"] = int(subprocess.check_output(["ps", "-o", "rss=", "-p", str(server.pid)]))
    return data


def probe(server, url, path, threads, duration, log):
    script = out / ("post.lua" if path == "/echo" else "get.lua")
    command = ["wrk", "-t" + str(threads), "-c" + str(args.connections),
               "-d" + str(duration) + "s", "--latency", "-s", str(script), url]
    client_env = None
    if args.rate:
        client_env = dict(env, GOMAXPROCS=str(threads))
        command = [str(out / "fixed"), "-rate", str(args.rate), "-workers",
                   str(args.connections), "-seconds", str(duration), url]
    print(command, file=log, flush=True)
    samples = [sample(server, "start")]
    stop = threading.Event()

    def collect():
        while not stop.wait(1):
            samples.append(sample(server, "tick"))

    sampler = threading.Thread(target=collect)
    sampler.start()
    try:
        with subprocess.Popen(command, env=client_env, stdout=subprocess.PIPE, text=True, stderr=log) as client:
            raw = client.stdout.read()
            _, status, usage = os.wait4(client.pid, 0)
            client.returncode = os.waitstatus_to_exitcode(status)
            print(raw, file=log, flush=True)
            if client.returncode:
                raise RuntimeError(command)
    finally:
        stop.set()
        sampler.join()
    samples.append(sample(server, "end"))
    a, b = samples[0], samples[-1]
    elapsed = (b["time_ns"] - a["time_ns"]) / 1e9
    if args.rate:
        result = json.loads(raw)
        count, us, errors = result["count"], result["duration_us"], result["errors"]
        if count != args.rate * duration:
            raise RuntimeError("incomplete schedule")
    else:
        line = next(s for s in raw.splitlines() if s.startswith("RESULT "))
        count, us, p50, p95, p99, *errors = map(int, line.split()[1:])
        result = dict(count=count, duration_us=us, qps=(count-errors[3])*1e6/us,
                      p50_us=p50, p95_us=p95, p99_us=p99, errors=errors)
    if not count or len(samples) < duration:
        raise RuntimeError("missing traffic or samples")
    return dict(**result,
                error_events_per_request=sum(errors)/count,
                client_cores=(usage.ru_utime + usage.ru_stime)*1e6/us,
                server_cores=(b["cpu_ns"]-a["cpu_ns"])/1e9/elapsed,
                alloc_mib_s=(b["total_alloc"]-a["total_alloc"])/2**20/elapsed,
                gc=b["gc"]-a["gc"], pause_ms=(b["pause_ns"]-a["pause_ns"])/1e6,
                samples=samples)


def run(impl, path, expected, threads, rnd, log, records):
    with subprocess.Popen([out / "server", impl], env=env, text=True,
                          stdin=subprocess.PIPE, stdout=subprocess.PIPE) as server:
        try:
            url = server.stdout.readline().strip() + path
            req = urllib.request.Request(url, body if path == "/echo" else None,
                                         {"Content-Type": "application/json"})
            with opener.open(req, timeout=5) as resp:
                if (resp.status != 200 or resp.read() != expected or
                        resp.headers["Content-Type"] != "application/json; charset=utf-8"):
                    raise RuntimeError(url)
            for phase, duration in [("warm", args.warm), ("measure", args.seconds)]:
                meta = dict(impl=impl, path=path, threads=threads, connections=args.connections,
                            round=rnd, phase=phase)
                print(meta, file=log)
                data = probe(server, url, path, threads, duration, log)
                print(json.dumps(dict(meta, **data)), file=records, flush=True)
                if sum(data["errors"]):
                    raise RuntimeError(data["errors"])
        finally:
            server.stdin.close()
    if server.returncode:
        raise RuntimeError(impl)


if not args.rate:
    stats = (root / "stats.lua").read_text()
    (out / "get.lua").write_text(stats)
    (out / "post.lua").write_text((root.parent / "t58/testdata/network/echo.lua").read_text() + "\n" + stats)
prefix = "fixed" if args.rate else "wrk"
records_name = "fixed.jsonl" if args.rate else "samples.jsonl"
with (out / (prefix + ".log")).open("x") as log, (out / records_name).open("x") as records:
    for rnd in range(args.rounds):
        for path, expected in loads:
            if args.path and path != args.path:
                continue
            settings = list(enumerate(args.threads))
            if args.rate and rnd % 2:
                settings.reverse()
            for i, threads in settings:
                names = ["Gin", "Nestix"]
                if (rnd + i) % 2:
                    names.reverse()
                for impl in names:
                    run(impl, path, expected, threads, rnd, log, records)
