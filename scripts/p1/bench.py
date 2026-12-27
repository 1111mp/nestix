"""Disposable P1 lab. Run from the checkout with python3 -B scripts/p1/bench.py."""
import http.client
import json
import os
from pathlib import Path
import secrets
import shutil
import signal
import socket
import subprocess as sp
import sys
import tempfile
import time
from threading import Timer

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE.parent))
from local_proxy import MODULE, VERSION, snapshot

LAYOUTS = {"single": ".nestix/generated/overlay.json", "split": ".nestix/p1.json"}


def run(root, *args, **env):
    return sp.run(args, cwd=root, env={**os.environ, **env}, check=True,
                  stdout=sp.PIPE, text=True).stdout.strip()


def setup(tmp):
    snapshot(tmp)
    cache = Path(run(tmp, "go", "env", "GOMODCACHE")) / "cache/download"
    os.environ.update(NESTIX_P1_LAB=str(tmp), GOWORK="off", GOFLAGS="", GOMODCACHE=str(tmp / "modcache"),
                      GOPROXY=",".join([(tmp / "proxy").as_uri(), cache.as_uri(),
                                       run(tmp, "go", "env", "GOPROXY")]),
                      GONOSUMDB=MODULE, GONOPROXY="none")
    src = tmp / "src" / (MODULE + "@" + VERSION)
    main = src / "cmd/nestix/main.go"
    # Local go build lacks a released version. Pin both CLIs to the snapshot.
    main.write_text(main.read_text().replace("info, ok :=", "_, ok :=")
                    .replace("info.Main.Version", json.dumps(VERSION)))
    run(src, "go", "build", "-o", tmp / "single", "./cmd/nestix")
    compiler = src / "internal/compiler"
    gen = compiler / "generate.go"
    code = gen.read_text()
    code = (code[:code.index("func (g *Graph) renderDev")] +
            code[code.index("// Generate validates"):code.index("func publish(")])
    for name in ("bytes", "go/format", "go/types", "os/exec"):
        code = code.replace('"' + name + '"', "")
    gen.write_text(code)
    reuse = compiler / "reuse.go"
    reuse.write_text(reuse.read_text().split("func cachedAssembly(")[0])
    (compiler / "split.go").write_text((HERE / "split.go").read_text().split("\n", 1)[1])
    run(src, "go", "build", "-o", tmp / "split", "./cmd/nestix")


def fixture(tmp, n, port):
    root = tmp / str(n)
    root.mkdir()
    (root / "go.mod").write_text(f"module shop.test/store\ngo 1.26.4\nrequire {MODULE} {VERSION}\n")
    (root / "nestix.yaml").write_text(f"cliVersion: {VERSION}\n")
    imports, modules = "", ""
    for i in range(n // 50):
        name = f"m{i}"
        imports += f'"shop.test/store/{name}"\n'
        modules += name + ".Module,"
        pkg = root / name
        pkg.mkdir()
        code = f'''package {name}
import ("{MODULE}";"context")
var Module=nestix.Module{{Controllers:[]any{{Controller{{}}}}}}
// @Controller /{name}
type Controller struct{{}}
type Input struct{{}}
'''
        for j in range(50):
            code += f'// @GET /r{j}\nfunc(c *Controller) Get{j}(context.Context,Input)(string,error){{return "ok",nil}}\n'
        (pkg / "mod.go").write_text(code)
    (root / "main.go").write_text(f'''package main
import ("{MODULE}"
{imports})
type privateService struct{{}}
func NewPrivate()*privateService{{return &privateService{{}}}}
var AppModule=nestix.Module{{Providers:[]any{{NewPrivate}},Imports:[]nestix.Module{{{modules}}}}}
func main(){{
 app:=nestix.New(AppModule)
 if err:=app.Listen("127.0.0.1:{port}");err!=nil{{panic(err)}}
}}
''')
    run(root, "go", "mod", "tidy")
    return root


def dev(root, layout, port, count=3):
    tmp = root.parent
    stamp = tmp / "duration"
    env = dict(os.environ, P1_GO=run(root, "go", "env", "GOROOT") + "/bin/go",
               P1_TIME=str(stamp), PATH=str(tmp) + os.pathsep + os.environ["PATH"])
    path = root / "m0/mod.go"
    original = path.read_text()
    endpoint, value = "r0", "ok"
    proc = sp.Popen([tmp / layout, "dev"], cwd=root, env=env, stdout=sp.PIPE,
                    stderr=sp.STDOUT, text=True)

    def ready():
        # A broken watcher must not block a local experiment indefinitely.
        timeout = Timer(90, proc.kill)
        timeout.start()
        try:
            wait_ready()
        finally:
            timeout.cancel()

    def wait_ready():
        for line in proc.stdout:
            if "[Ready]" in line:
                break
            if "failed." in line or "error:" in line:
                raise RuntimeError(line)
        else:
            raise RuntimeError("dev exited")
        conn = http.client.HTTPConnection("127.0.0.1", port, timeout=5)
        conn.request("GET", "/m0/" + endpoint)
        res = conn.getresponse()
        body = res.read()
        conn.close()
        if res.status != 200 or value.encode() not in body:
            raise RuntimeError((res.status, body))

    try:
        ready()
        for _ in range(count):
            for edit in ("body", "route"):
                token = secrets.token_hex(6)
                if edit == "body":
                    value = token
                else:
                    endpoint = token
                code = original.replace('"ok"', f'"{value}"', 1).replace("/r0\n", f"/{endpoint}\n", 1)
                stamp.unlink()
                start = time.monotonic()
                path.write_text(code)
                ready()
                total = round((time.monotonic() - start) * 1000)
                print(root.name, layout, edit, int(stamp.read_text()), total, flush=True)
    finally:
        proc.send_signal(signal.SIGINT)
        proc.wait(timeout=30)
        path.write_text(original)


def hot(tmp):
    run(tmp, "go", "build", "-o", tmp / "go", HERE / "timer.go")
    ports = {}
    for i, n in enumerate((100, 500, 1000, 5000)):
        with socket.socket() as s:
            s.bind(("127.0.0.1", 0))
            port = s.getsockname()[1]
        ports[n] = port
        root = fixture(tmp, n, port)
        for layout in list(LAYOUTS)[::(-1 if i % 2 else 1)]:
            dev(root, layout, port)
    # Repeat the borderline size in reverse order.
    root = tmp / "1000"
    for layout in ("split", "single"):
        dev(root, layout, ports[1000], 4)


def cold(tmp):
    for i, n in enumerate((100, 500, 1000, 5000)):
        root = tmp / str(n)
        for layout in list(LAYOUTS)[::(-1 if i % 2 else 1)]:
            run(root, tmp / layout, "generate")
            overlay = "-overlay=" + LAYOUTS[layout]
            with tempfile.TemporaryDirectory(dir=tmp) as cache:
                start = time.monotonic()
                run(root, "go", "build", "-trimpath", "-mod=readonly", overlay,
                    "-o", tmp / "app", ".", GOCACHE=cache)
                print(n, layout, "cold", round((time.monotonic() - start) * 1000), flush=True)


def check(tmp):
    root = tmp / "shop"
    shutil.copytree(HERE.parents[1] / "examples/08-shop", root,
                    ignore=shutil.ignore_patterns(".nestix", "go.sum"))
    run(root, "go", "mod", "tidy")
    with socket.socket() as s:
        s.bind(("127.0.0.1", 0))
        port = s.getsockname()[1]
    main = root / "main.go"
    main.write_text(main.read_text().replace(":8080", f"127.0.0.1:{port}"))
    proc = sp.Popen([tmp / "split", "dev"], cwd=root, stdout=sp.PIPE,
                    stderr=sp.STDOUT, text=True)
    timeout = Timer(90, proc.kill)
    timeout.start()
    try:
        for line in proc.stdout:
            if "[Ready]" in line:
                break
            if "failed." in line:
                raise RuntimeError(line)
        else:
            raise RuntimeError("shop exited")
        for path in ("users", "orders"):
            conn = http.client.HTTPConnection("127.0.0.1", port, timeout=5)
            conn.request("GET", f"/api/{path}/u1")
            res = conn.getresponse()
            assert res.status == 200 and b'"u1"' in res.read()
            conn.close()
    finally:
        timeout.cancel()
        proc.send_signal(signal.SIGINT)
        proc.wait(timeout=30)
    spec = root / LAYOUTS["split"]

    def files():
        return {k: (root / v).read_bytes() for k, v in
                json.loads(spec.read_text())["Replace"].items()}

    before = files()
    assert len(before) == 3
    app = root / "app.module.go"
    original = app.read_text()
    app.write_text(original.replace("Imports:", "Providers: []any{A,B},Imports:") + """
type first struct{}
type second struct{}
func A(*second)*first{return nil}
func B(*first)*second{return nil}
""")
    for layout in LAYOUTS:
        result = sp.run([tmp / layout, "generate"], cwd=root, capture_output=True)
        assert result.returncode and b"dependency cycle" in result.stderr, result
    app.write_text(original)
    # A source-level import cycle must also fail before publication.
    cycle = root / "internal/users/cycle.go"
    cycle.write_text('package users\nimport _ "shop.test/store/internal/orders"\n')
    for layout in LAYOUTS:
        result = sp.run([tmp / layout, "generate"], cwd=root, capture_output=True)
        assert result.returncode and b"cycle" in result.stderr, result
    cycle.unlink()
    # Force a failure after staging, during validation, via the linker.
    result = sp.run([tmp / "split", "generate"], cwd=root, capture_output=True,
                    env=dict(os.environ, GOFLAGS="-ldflags=-p1-invalid"))
    assert result.returncode and b"p1-invalid" in result.stderr, result
    assert files() == before and len(list(spec.parent.glob("p1-stage-*"))) == 1
    run(root, "go", "build", "-overlay=" + str(spec), "-o", tmp / "shop-bin", ".")
    # Only one generated leaf should change for an orders annotation edit.
    controller = root / "internal/orders/controller.go"
    controller.write_text(controller.read_text().replace("/orders", "/changed"))
    run(root, tmp / "split", "generate")
    # The validation build uses -trimpath. Use a distinct warm cache key
    # (without -trimpath) to see which packages Go recompiles after the edit.
    trace = sp.run(["go", "build", "-v", "-overlay=" + str(spec), "-o", tmp / "shop-bin", "."],
                   cwd=root, text=True, capture_output=True, check=True)
    rebuilt = [line for line in trace.stderr.splitlines() if line.startswith("shop.test/store/.nestix/")]
    assert len(rebuilt) == 1, trace.stderr
    changed = files()
    assert [k for k, v in changed.items() if before[k] != v] == [
        rebuilt[0].removeprefix("shop.test/store/") + "/assembly.go"]
    app.write_text(original.replace('"shop.test/store/internal/orders"', '')
                   .replace("users.Module, orders.Module", "users.Module"))
    run(root, tmp / "split", "generate")
    reduced = files()
    assert len(reduced) == 2 and len(list(spec.parent.glob("p1-stage-*"))) == 1
    assert sum(before.get(k) == v for k, v in reduced.items()) == 1
    users = root / "internal/users/module.go"
    users.write_text(users.read_text().replace("var Module =", "var Renamed ="))
    app.write_text(app.read_text().replace("users.Module", "users.Renamed"))
    run(root, tmp / "split", "generate")
    assert set(files()) & set(reduced) == {"zz_nestix_generated.go"}
    assert len(list(spec.parent.glob("p1-stage-*"))) == 1
    print("shop, cycle, rollback, removal, rename OK", flush=True)


def platforms(tmp):
    for n in (100, 500, 1000, 5000):
        root = tmp / str(n)
        for layout, path in LAYOUTS.items():
            # Keep only the selected layout in each disposable workspace.
            shutil.rmtree(root / ".nestix")
            run(root, tmp / layout, "generate")
            if n == 5000:
                run(root, "go", "build", "-trimpath", "-mod=readonly", "-overlay=" + path,
                    "-o", tmp / f"{layout}.exe", ".", GOOS="windows", GOARCH="amd64",
                    CGO_ENABLED="0")
                print(n, layout, "windows/amd64 OK", flush=True)
            if shutil.which("gopls"):
                # Editors normally see only the workspace, without the CLI overlay.
                stats = json.loads(run(root, "gopls", "stats", "-anon"))
                diagnostics = run(root, "gopls", "check", "-severity=error", "main.go", "m0/mod.go")
                assert not diagnostics, diagnostics
                print(n, layout, "gopls", json.dumps(stats), flush=True)


if __name__ == "__main__":
    if not __debug__:
        sys.exit("Run with assertions enabled")
    with tempfile.TemporaryDirectory(ignore_cleanup_errors=True) as directory:
        tmp = Path(directory).resolve()
        try:
            setup(tmp)
            hot(tmp)
            cold(tmp)
            check(tmp)
            platforms(tmp)
        finally:
            # Only the disposable module cache, whose contents Go marks read-only.
            if (tmp / "modcache").is_dir():
                run(tmp, "go", "clean", "-modcache", GOMODCACHE=str(tmp / "modcache"))
