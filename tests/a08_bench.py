"""Compare two committed shops on the same machine. Run with python3 -B tests/a08_bench.py."""
from contextlib import ExitStack
from http.client import HTTPConnection
from pathlib import Path
from statistics import median
from time import monotonic_ns
import os
import platform
import socket
import subprocess as sp
import sys
import tempfile

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "scripts"))
from platform_check import HOST, MODULE, ROOT, VERSION, server, run


def prepare(tmp, ref):
    commit = sp.check_output(["git", "rev-parse", "--verify", ref + "^{commit}"],
                             cwd=ROOT, text=True).strip()
    print(ref, commit, flush=True)
    tmp.mkdir()
    archive = tmp / "source.tar"
    sp.run(["git", "archive", "-o", archive, commit], cwd=ROOT, check=True)
    run("tar", "-xf", archive, "-C", tmp)
    run(sys.executable, "-B", tmp / "scripts/local_proxy.py", tmp)
    cache = Path(sp.check_output(["go", "env", "GOMODCACHE"], text=True).strip())
    env = dict(os.environ, GOWORK="off", GIN_MODE="release", GOBIN=str(tmp / "tools"),
               GOMODCACHE=str(tmp / "modules"), GONOSUMDB=MODULE, GONOPROXY="none",
               GOPROXY=(tmp / "proxy").as_uri() + "," + (cache / "cache/download").as_uri())
    shop = tmp / "examples/08-shop"
    if not shop.is_dir():  # The pinned pre-A08 baseline predates the migration.
        shop = tmp / "tests" / "shop"
    sp.run(["go", "install", MODULE + "/cmd/nestix@" + VERSION], cwd=tmp, env=env, check=True)
    with socket.socket() as sock:
        sock.bind((HOST, 0))
        port = sock.getsockname()[1]
    main = shop / "main.go"
    main.write_text(main.read_text().replace(":8080", f"{HOST}:{port}"))
    return shop, port, env


def verify(port, route, value):
    conn = HTTPConnection(HOST, port, timeout=5)
    try:
        conn.request("GET", f"/api/{route}/u1")
        response = conn.getresponse()
        body = response.read()
        if response.status != 200 or body != ('{"id":"%s"}' % value).encode():
            raise RuntimeError((route, response.status, body))
    finally:
        conn.close()


def start(stack, shop, port, env):
    os.chdir(shop)
    expect, _ = stack.enter_context(server(port, str(shop.parents[1] / "tools/nestix"), "dev", env=env))
    expect(("dev: serving ", "Application running at ", "[Ready] "))
    verify(port, "users", "u1")
    controller = shop / "internal/users/controller.go"
    source = controller.read_text()
    route = "users"

    def measure(i):
        nonlocal route
        value = f"result{i}"
        updated = source.replace("return u, err", f'u.ID = "{value}"; return u, err')
        times = []
        for path in (route, f"users{i}"):
            begin = monotonic_ns()
            controller.write_text(updated.replace("@Controller /users", "@Controller /" + path))
            expect(("dev: serving ", "Application running at ", "[Ready] "))
            verify(port, path, value)
            times.append((monotonic_ns() - begin) / 1e6)
            route = path
        return times
    return measure


def benchmark(tmp):
    print(platform.platform(), platform.machine())
    run("go", "version")
    projects = [prepare(tmp / name, ref) for name, ref in (("base", "68e9200"), ("current", "HEAD"))]
    with ExitStack() as stack:
        stack.callback(os.chdir, Path.cwd())
        runners = [start(stack, *p) for p in projects]
        samples = [[], []]
        for i in range(6):  # round zero warms both watchers and the Go build cache
            for j, measure in enumerate(runners):
                pair = measure(i)
                print(f"round {i} {projects[j][0].parents[1].name} body/route ms {pair}", flush=True)
                if i:
                    samples[j].append(pair)
    failed = False
    for k, label in enumerate(("body", "route")):
        base, current = [median(pair[k] for pair in group) for group in samples]
        print(f"{label} median ms {base:.3f} -> {current:.3f} ({current/base-1:+.2%})")
        failed |= current >= 2000
    if failed:
        raise SystemExit("current median exceeds reload budget")


if __name__ == "__main__":
    with tempfile.TemporaryDirectory(prefix="nestix-a08-") as tmp:
        benchmark(Path(tmp).resolve())
