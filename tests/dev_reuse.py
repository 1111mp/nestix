"""Differential dev checks in tests/shop.sh's disposable module."""
from http.client import HTTPConnection
from pathlib import Path
import os
import shutil
import socket
import subprocess as sp
import sys

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "scripts"))
from platform_check import HOST, server

tmp = Path(sys.argv[1]).resolve()
if not __debug__ or not Path.cwd().samefile(tmp / "shop"):
    raise RuntimeError("run from shop.sh with assertions enabled")

# Observe actual Go commands without adding a public debug mode.
tools = tmp / "reuse-tools"
tools.mkdir()
stub = tools / "go"
stub.write_text("""#!/bin/sh
case "$1" in
    list) case " $* " in *" -m "*) ;; *) echo load >>"$TRACE" ;; esac ;;
    build) echo build >>"$TRACE" ;;
esac
exec "$REAL_GO" "$@"
""")
stub.chmod(0o755)
trace = tools / "trace"
env = dict(os.environ, TRACE=str(trace), REAL_GO=shutil.which("go"), GOFLAGS="",
           PATH=str(tools) + os.pathsep + os.environ["PATH"], GIN_MODE="release", NO_COLOR="1")
svc = Path("internal/users/service.go")
ctl = Path("internal/users/controller.go")
gen = Path(".ginapp/generated")


def artifacts():
    return [(gen / name).read_bytes() for name in ("assembly.go", "overlay.json")]


def request(port, value):
    conn = HTTPConnection(HOST, port, timeout=5)
    try:
        conn.request("GET", "/api/users/u1")
        res = conn.getresponse()
        body = res.read()
        assert res.status == 200 and body == ('{"id":"' + value + '"}').encode(), body
        print("HTTP", res.status, body, flush=True)
    finally:
        conn.close()


def exercise(mode, flags):
    os.chdir(shutil.copytree(tmp / "shop", tmp / ("reuse-" + mode)))
    with socket.socket() as sock:
        sock.bind((HOST, 0))
        port = sock.getsockname()[1]
    main = Path("main.go")
    main.write_text(main.read_text().replace('"log"', '"log"; "os"').replace(
        '":8080"', 'os.Getenv("REUSE_ADDR")'))
    local_env = dict(env, REUSE_ADDR=f"{HOST}:{port}")
    service, controller = svc.read_text(), ctl.read_text()
    trace.write_text("")
    with server(port, "ginapp", "dev", *flags, env=local_env) as (expect, _):
        def check(value, reuse=False, error="", warning=0):
            warnings = []
            while True:
                line = expect(("warning:", "Compilation successful.", "Compilation failed.",
                               "undefined: missing", "dynamic module modification"))
                if "warning:" in line:
                    warnings.append(line.strip())
                else:
                    break
            if error:
                assert error in line, line
                expect("Previous application is still running.")
            else:
                assert "Compilation successful." in line, line
                expect(("Application running at", "Application recovered at"))
            commands = trace.read_text().splitlines()
            trace.write_text("")
            assert ("load" not in commands) == reuse, commands
            if not error:
                assert commands.count("build") == 1, commands
            request(port, value)
            before = artifacts()
            full = sp.run(["ginapp", "generate"], text=True, capture_output=True, timeout=90)
            assert bool(full.returncode) == bool(error), full.stderr
            if error:
                assert full.stderr.strip().removeprefix("ginapp: ") == line.strip(), full.stderr
            else:
                assert len(warnings) == warning and full.stderr.splitlines() == warnings, full.stderr
            assert artifacts() == before
            if reuse:
                # Independent supervisor with no snapshot, same sources, fresh port.
                with socket.socket() as probe:
                    probe.bind((HOST, 0))
                    other = probe.getsockname()[1]
                fresh = dict(os.environ, REUSE_ADDR=f"{HOST}:{other}", GIN_MODE="release", GOFLAGS="")
                with server(other, "ginapp", "dev", env=fresh) as (ready, _):
                    ready("Application running at")
                    request(other, value)
                assert artifacts() == before
            print("MATCH", mode, commands, error or warnings or "clean", flush=True)

        check("u1")
        orders = Path("internal/orders/controller.go")
        original = orders.read_text()
        for kind, source in [
            ("route", original.replace("/orders", "/purchases")),
            ("dto", original.replace('uri:"id"', 'uri:"id" json:"id"')),
            ("inject", original.replace("Users users.Lookup", "Lookup users.Lookup").replace("c.Users", "c.Lookup")),
            ("restore", original),
        ]:
            print("EDIT", mode, kind, flush=True)
            orders.write_text(source)
            check("u1", reuse=True)
        changed = service.replace("ID: id", 'ID: "one"')
        svc.write_text(service.replace("ID: id", 'ID: "intermediate"'))
        svc.write_text(changed)
        check("one", reuse=True)
        ctl.write_text(controller.replace("return u, err", 'return User{ID: u.ID + "!"}, err'))
        check("one!", reuse=True)
        svc.write_text(changed.replace('"one"', "missing"))
        check("one!", error="undefined: missing")
        svc.write_text(changed.replace('"one"', '"fixed"'))
        check("fixed!")
        svc.write_text(changed.replace("return User{ID:", "Module.Imports = nil; return User{ID:"))
        check("fixed!", error="dynamic module modification")
        svc.write_text(changed)
        check("one!")
        (gen / "assembly.go").unlink()
        svc.write_text(service)
        check("u1!")
        hints = Path("internal/users/hints.go")
        hints_src = """package users
import (
    "context"
    "github.com/1111mp/gin-app"
    "github.com/go-playground/validator/v10"
)
func (*Service) Configure() {
    const prefix = "/:tenant"
    ginapp.New(Module).SetGlobalPrefix(prefix)
    validator.New().RegisterAlias("requried", "required")
}
type probe struct { Tenant string `uri:"tenant" binding:"requried"` }
// @GET /probe
func (*Controller) Probe(context.Context, probe) (string,error) { return "",nil }
"""
        hints.write_text(hints_src)
        check("u1!")
        hints.write_text(hints_src.replace("/:tenant", "/other").replace('Alias("requried"', 'Alias("different"'))
        check("u1!", warning=2)
        hints.unlink()
        check("u1!")
        # Move a warning by inserting a line in a method above its declaration.
        noisy = controller.replace(
            "type Controller struct {", 'type Controller struct {\n Extra *Service `injcet:""`')
        noisy = 'func (c *Controller) Ping() string { return "ok" }\n\n// @Controller'.join(
            noisy.split("// @Controller"))
        ctl.write_text(noisy)
        check("u1", warning=1)
        ctl.write_text(noisy.replace('return "ok"', '\nreturn "ok"'))
        check("u1", warning=1)


exercise("fsnotify", [])
exercise("poll", ["--watch=poll"])
