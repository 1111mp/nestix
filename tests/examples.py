"""Exercise clean copies of the examples with the local, versioned CLI."""
from concurrent.futures import ThreadPoolExecutor
import json
from http.client import HTTPConnection
from pathlib import Path
import os
import subprocess as sp
import sys
import tempfile

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "scripts"))
from example_check import example_dirs, exercise, prepare_example
from platform_check import EXE, HOST, MODULE, ROOT, check_http, create, run, server


def check_registration(cli):
    # Leave all annotations intact. Removing the explicit registration must
    # invalidate the previously generated route in this disposable copy.
    module = Path("app.module.go")
    original = module.read_text()
    entry = "Controllers: []any{Controller{}},"
    assembly = Path(".nestix/generated/assembly.go")
    if original.count(entry) != 1 or '"/hello/world"' not in assembly.read_text():
        raise RuntimeError("expected an explicitly registered Hello World route")
    module.write_text(original.replace(entry, ""))
    run(cli, "generate")
    generated = assembly.read_text()
    if "Controller" in generated or "/hello/world" in generated:
        raise RuntimeError("unregistered controller was discovered")
    module.write_text(original)
    print("PASS removal of explicit registration", flush=True)


def check_runtime(binary):
    deps = sp.check_output(["go", "list", "-mod=readonly", "-overlay=.nestix/generated/overlay.json",
                            "-deps", "."], text=True).splitlines()
    info = sp.check_output(["go", "version", "-m", binary], text=True)
    modules = [line.split()[1] for line in info.splitlines() if line.startswith("\tdep\t")]
    if MODULE not in modules or MODULE not in deps:
        raise RuntimeError("missing runtime metadata")
    tools = (MODULE + "/cmd", MODULE + "/internal/cli", MODULE + "/internal/compiler",
             MODULE + "/internal/watcher", "github.com/spf13", "github.com/fsnotify",
             "github.com/fatih/color", "github.com/inconshreveable/mousetrap", "golang.org/x/tools")
    for path in deps + modules:
        if any(path == tool or path.startswith(tool + "/") for tool in tools):
            raise RuntimeError(f"tooling leaked into Hello World: {path}")
    print("Hello World bytes", binary.stat().st_size, "modules", modules, flush=True)


def check_middleware(cli, port):
    # Exercise the registration fixture in the disposable 02 copy only.
    snippet = (ROOT / "tests/testdata/middleware.go.txt").read_text()
    main = Path("main.go")
    before = main.read_text()
    source = before.replace('"log"', '"log"\n    "github.com/gin-gonic/gin"')
    main.write_text(source.replace("if err := app.Listen", snippet + "if err := app.Listen"))
    config = Path("nestix.yaml")
    original = config.read_text()
    for layout in ("single", "modular"):
        config.write_text(original + f"\ngenerate:\n  layout: {layout}\n")
        with server(port, cli, "dev") as (expect, _):
            ready = f"[Ready] http://{HOST}:{port}"
            if ready not in expect((ready, "Compilation failed.", "Startup failed.")):
                raise RuntimeError(f"middleware startup failed: {layout}")
            for name, status, body in (("Ada", 200, b'"Hello, Ada!"'),
                                       ("blocked", 403, b'{"code":"BLOCKED"}'),
                                       ("other/path", 404, b"404 page not found")):
                conn = HTTPConnection(HOST, port, timeout=5)
                try:
                    conn.request("GET", "/api/hello/" + name)
                    reply = conn.getresponse()
                    actual = reply.status, reply.read(), reply.getheader("X-Example")
                    if actual != (status, body, "hello"):
                        raise AssertionError((layout, name, actual))
                finally:
                    conn.close()
        print("PASS middleware", layout, flush=True)

    main.write_text(before)
    check_interceptors(cli, port, config, original)


def check_interceptors(cli, port, config, original):
    main = Path("main.go")
    source = main.read_text()
    snippet = (ROOT / "tests/testdata/interceptor.go.txt").read_text()
    main.write_text(source.replace('"log"', '"log"\n "context"\n "github.com/1111mp/nestix/route"')
                    .replace("if err := app.Listen", snippet + "if err := app.Listen"))
    config.write_text(original)
    ready = f"[Ready] http://{HOST}:{port}"

    def request(name, mode, status, body, payload=None):
        conn = HTTPConnection(HOST, port, timeout=5)
        try:
            conn.request("GET" if payload is None else "POST", "/api/hello/" + name,
                         payload, {"Mode": mode, "Content-Type": "application/json"})
            reply = conn.getresponse()
            actual = reply.status, reply.read()
            if actual != (status, body):
                raise AssertionError((mode, actual))
        finally:
            conn.close()

    with server(port, cli, "dev") as (expect, _):
        if ready not in expect((ready, "Compilation failed.", "Startup failed.")):
            raise RuntimeError("interceptor example startup failed")
        request("Ada", "", 200, b'{"data":"Hello, Ada!"}')

    main.write_text(source.replace("if err := app.Listen", "configure(app)\n if err := app.Listen"))
    Path("controller.go").write_bytes((ROOT / "tests/testdata/lifecycle.go").read_bytes())
    module = Path("app.module.go")
    module.write_text(module.read_text().replace("Controllers:",
        "Providers: []any{nestix.GlobalGuard(First), nestix.GlobalGuard(Second)}, Controllers:"))
    guards = "first second guard legacy controllerGuard methodGuard"
    short = guards + " outer inner /inner /outer"
    full = guards + " outer inner read invoke /inner /outer"
    invalid = guards + " outer inner read inner:INVALID_ARGUMENT /inner outer:INVALID_ARGUMENT /outer"
    conflict = guards + " outer inner read invoke inner:CONFLICT /inner outer:CONFLICT /outer"
    for layout in ("single", "modular"):
        config.write_text(original + f"\ngenerate:\n  layout: {layout}\n")
        with server(port, cli, "dev") as (expect, _):
            if ready not in expect((ready, "Compilation failed.", "Startup failed.")):
                raise RuntimeError(f"lifecycle startup failed: {layout}")
            for mode, name, status, body, events in [
                ("deny", "bad", 403, b'{"code":"DENIED"}', "first"),
                ("invalid", "bad", 400, b'{"code":"INVALID_ARGUMENT"}', invalid),
                ("required", "0", 400, b'{"code":"INVALID_ARGUMENT"}', invalid),
                ("malformed", "7", 400, b'{"code":"INVALID_ARGUMENT"}', invalid),
                ("convert", "bad", 422, b'{"code":"BAD_INPUT"}', invalid),
                ("convert", "0", 422, b'{"code":"BAD_INPUT"}', invalid),
                ("normal", "7", 200, b'[7]', full),
                ("short", "bad", 200, b'["cached"]', short),
                ("error", "9", 409, b'{"code":"CONFLICT"}', conflict),
                ("cancel", "10", 200, b'[10]', full),
                ("panic", "11", 500, b'{"code":"INTERNAL"}', full),
            ]:
                request(name, mode, status, body, b"{" if mode == "malformed" else b"{}")
                trace = expect("TRACE [")
                if f"TRACE [mw route {events} /route /mw]" not in trace:
                    raise AssertionError((layout, mode, trace))
        print("PASS interceptor lifecycle", layout, flush=True)


def check_guards(cli, port):
    config = Path("nestix.yaml")
    original = config.read_text()
    def call(method, path, status, headers=None, data=None):
        conn = HTTPConnection(HOST, port, timeout=5)
        try:
            conn.request(method, "/api/" + path, data, headers or {})
            res = conn.getresponse()
            body = json.loads(res.read())
            if res.status != status:
                raise AssertionError((path, status, res.status))
            if status in (401, 403):
                assert body == {"code": "UNAUTHORIZED" if status == 401 else "FORBIDDEN"}
            return body
        finally:
            conn.close()

    def login(user, password="demo-only", status=200):
        return call("POST", "sessions/login", status, {"Content-Type": "application/json"},
                    json.dumps({"user": user, "password": password}))

    for layout in ("single", "modular"):
        config.write_text(original + f"\ngenerate:\n  layout: {layout}\n")
        with server(port, cli, "dev", env=dict(os.environ, SHOP_DEMO_PASSWORD="demo-only")) as (expect, _):
            ready = f"[Ready] http://{HOST}:{port}"
            if ready not in expect((ready, "Compilation failed.", "Startup failed.")):
                raise RuntimeError(f"guard startup failed: {layout}")
            login("alice", "wrong", 401)
            old = login("alice")
            alice, reader = login("alice"), login("reader")
            cookie = {"Cookie": "session=" + alice["session"]}
            bearer = {"Authorization": "Bearer demo-bob"}
            both = cookie | bearer
            def check(case):
                path, headers, status, user = case
                body = call("GET", "orders/" + path, status, headers)
                if status == 200 and body != {"user": user}:
                    raise AssertionError((path, user, body))
            cases = [
                ("private", {}, 401, None), ("open", {}, 401, None),
                ("private", cookie, 200, "alice"), ("open", bearer, 200, "bob"),
                ("private", bearer, 401, None), ("open", cookie, 401, None),
                ("private", bearer | {"Cookie": "session=alice"}, 401, None),
                ("private", {"Cookie": "session=" + old["session"]}, 401, None),
                ("open", cookie | {"Authorization": "Bearer invalid"}, 401, None),
                ("private", both, 200, "alice"), ("open", both, 200, "bob"),
                ("open", cookie | {"Authorization": "Bearer demo-guest"}, 403, None),
                ("private", bearer | {"Cookie": "session=" + reader["session"]}, 200, "reader"),
            ]
            with ThreadPoolExecutor(max_workers=8) as pool:
                list(pool.map(check, cases * 8))
            for headers, status in [
                (bearer, 401), (both, 403), (both | {"X-CSRF-Token": reader["csrf"]}, 403),
                ({"Cookie": "session=" + reader["session"], "X-CSRF-Token": reader["csrf"]}, 403),
                (both | {"X-CSRF-Token": alice["csrf"]}, 200),
            ]:
                body = call("DELETE", "orders/1", status, headers)
                if status == 200:
                    assert body == {"user": "alice", "deleted": "1"}
        # In this disposable copy move Cookie + Tenant to the controller.
        # Bearer on Open must now be additional, never an override.
        source = Path("internal/orders/secure.go")
        before = source.read_text()
        common = "// @UseGuards CookieSessionGuard, TenantGuard"
        source.write_text(before.replace(common + ", AdminGuard", "// @UseGuards AdminGuard")
                          .replace(common + "\n", "")
                          .replace("// @Controller /orders", "// @Controller /orders\n" + common))
        with server(port, cli, "dev", env=dict(os.environ, SHOP_DEMO_PASSWORD="demo-only")) as (expect, _):
            if ready not in expect((ready, "Compilation failed.", "Startup failed.")):
                raise RuntimeError(f"controller guard startup failed: {layout}")
            alice = login("alice")
            cookie = {"Cookie": "session=" + alice["session"]}
            check(("private", {}, 401, None))
            check(("private", cookie, 200, "alice"))
            check(("open", bearer, 401, None))
            check(("open", cookie, 401, None))
            check(("open", cookie | bearer, 200, "bob"))
            call("DELETE", "orders/1", 401)
            call("DELETE", "orders/1", 403, cookie)
            call("DELETE", "orders/1", 200, cookie | {"X-CSRF-Token": alice["csrf"]})
        source.write_text(before)
        print("PASS concurrent guards and CSRF", layout, flush=True)


def check(tmp, workspace_only=False):
    examples = example_dirs()
    # Simulate entering each example in a fresh shell before installing the
    # preview CLI. The Makefile and CI otherwise force GOWORK=off.
    os.environ["GOWORK"] = "auto"
    for src in examples:
        os.chdir(src)
        framework = sp.check_output(["go", "list", "-m", "-f", "{{.Dir}}", MODULE], text=True).strip()
        if not framework or not Path(framework).samefile(ROOT):
            raise RuntimeError(f"{src.name} does not use the checked-out framework")
    # Resolve the workspace once for all packages, retaining per-module checks above.
    os.chdir(ROOT / "examples")
    run("go", "test", "-count=1", *("./" + src.name + "/..." for src in examples))
    os.chdir(ROOT)
    if workspace_only:
        return
    cli = create(tmp)
    for src in examples:
        work, port = prepare_example(tmp, src)
        if src.name == "10-guards":
            # Exercise implicit construction even while older examples register explicitly.
            module = Path("app.module.go")
            module.write_text("".join(line for line in module.read_text().splitlines(True)
                                      if "Providers:" not in line or "TokenGuard{}" not in line))
        # Only the isolated copy may use the local source archive's checksum.
        run("go", "mod", "tidy")
        for f in ("go.sum", "nestix.yaml"):
            if Path(f).read_bytes() != (tmp / "shop" / f).read_bytes():
                raise RuntimeError(f"{src.name}/{f} differs from the local preview")
        run("go", "mod", "tidy", "-diff")
        with server(port, cli, "dev") as (expect, _):
            ready = f"[Ready] http://{HOST}:{port}"
            if ready not in expect((ready, "Compilation failed.", "Startup failed.")):
                raise RuntimeError(f"{src.name} failed to start")
            exercise(src.name, port)
        run(cli, "test")
        if src.name == "01-hello-world":
            check_registration(cli)
        run(cli, "build")
        binary = work / "bin" / (src.name + EXE)
        if src.name == "01-hello-world":
            check_runtime(binary)
        os.chdir(tmp)
        with server(port, binary, env=dict(os.environ, PATH="", GOPROXY="off")):
            check_http(port, lambda p: exercise(src.name, p))
        if src.name == "02-controller":
            os.chdir(work)
            check_middleware(cli, port)
            os.chdir(tmp)
        if src.name == "08-shop":
            os.chdir(work)
            check_guards(cli, port)
            os.chdir(tmp)
        print("PASS", src.name, flush=True)


if __name__ == "__main__":
    with tempfile.TemporaryDirectory(prefix="nestix examples ") as root:
        try:
            if sys.argv[1:] not in ([], ["--workspace-only"]):
                raise SystemExit("usage: examples.py [--workspace-only]")
            check(Path(root).resolve(), bool(sys.argv[1:]))
        finally:
            os.chdir(ROOT)
