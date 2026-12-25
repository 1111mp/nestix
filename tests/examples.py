"""Exercise clean copies of the examples with the local, versioned CLI."""
from http.client import HTTPConnection
from pathlib import Path
import json
import os
import shutil
import socket
import subprocess as sp
import sys
import tempfile

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "scripts"))
from platform_check import EXE, HOST, MODULE, ROOT, check_http, create, run, server


def exercise(name, port):
    def request(method, path, want, status=200, data=None):
        conn = HTTPConnection(HOST, port, timeout=5)
        try:
            body = json.dumps(data) if data is not None else None
            headers = {"Content-Type": "application/json"} if body else {}
            conn.request(method, path, body, headers)
            response = conn.getresponse()
            raw = response.read()
            print(name, method, path, response.status, raw, flush=True)
            if response.status != status or json.loads(raw) != want:
                raise AssertionError((method, path, status, want))
        finally:
            conn.close()

    if name == "07-rest-api":
        path = "/api/tasks"
        one = {"id": 1, "title": "read"}
        updated = {"id": 1, "title": "write"}
        request("GET", path, [])
        request("POST", path, one, data={"title": "read"})
        request("GET", path, [one])
        request("GET", path + "/1", one)
        request("PUT", path + "/1", updated, data={"title": "write", "id": 99})
        request("DELETE", path + "/1", updated)
        request("GET", path + "/1", {"code": "TASK_NOT_FOUND"}, 404)
        request("POST", path, {"code": "INVALID_ARGUMENT"}, 400, {})
        request("GET", path + "/bad", {"code": "INVALID_ARGUMENT"}, 400)
        request("GET", path, [])
    elif name == "08-shop":
        for route in ["users", "orders"]:
            request("GET", f"/api/{route}/u1", {"id": "u1"})
        request("GET", "/api/users/missing", {"code": "USER_NOT_FOUND"}, 404)
    elif name == "01-hello-world":
        request("GET", "/api/hello/world", "Hello, World!")
    else:
        greeting = {"04-dependency-injection": "Welcome, ", "06-multi-module": "Hello, Dr. "}
        for who in ("Ada", "Lin"):
            request("GET", "/api/hello/" + who, greeting.get(name, "Hello, ") + who + "!")


def check_registration(cli):
    # Leave all annotations intact. Removing the explicit registration must
    # invalidate the previously generated route in this disposable copy.
    module = Path("app.module.go")
    original = module.read_text()
    entry = "Controllers: []any{Controller{}},"
    assembly = Path(".ginapp/generated/assembly.go")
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
    deps = sp.check_output(["go", "list", "-mod=readonly", "-overlay=.ginapp/generated/overlay.json",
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


def check(tmp):
    examples = sorted(p.parent for p in (ROOT / "examples").glob("*/go.mod"))
    if [p.name[:2] for p in examples] != [f"{i:02}" for i in range(1, 9)]:
        raise RuntimeError("expected examples 01 through 08")
    # Simulate entering each example in a fresh shell before installing the
    # preview CLI. The Makefile and CI otherwise force GOWORK=off.
    os.environ["GOWORK"] = "auto"
    for src in examples:
        os.chdir(src)
        framework = sp.check_output(["go", "list", "-m", "-f", "{{.Dir}}", MODULE], text=True).strip()
        if not framework or not Path(framework).samefile(ROOT):
            raise RuntimeError(f"{src.name} does not use the checked-out framework")
        run("go", "test", "-count=1", "./...")
    os.chdir(ROOT)
    cli = create(tmp)
    for src in examples:
        work = tmp / src.name
        shutil.copytree(src, work, ignore=shutil.ignore_patterns("bin", ".ginapp"))
        os.chdir(work)
        for f in ("go.sum", "ginapp.yaml"):
            if Path(f).read_bytes() != (tmp / "shop" / f).read_bytes():
                raise RuntimeError(f"{src.name}/{f} differs from the local preview")
        with socket.socket() as sock:
            sock.bind((HOST, 0))
            port = sock.getsockname()[1]
        main = Path("main.go")
        source = main.read_text()
        if source.count('":8080"') != 1:
            raise RuntimeError(f"unexpected listen address in {src}")
        main.write_text(source.replace(":8080", f"{HOST}:{port}"))
        run("go", "mod", "tidy", "-diff")
        run(cli, "test")
        if src.name == "01-hello-world":
            check_registration(cli)
        run(cli, "build")
        with server(port, cli, "dev") as (expect, _):
            ready = f"Application running at http://{HOST}:{port}"
            if ready not in expect((ready, "Compilation failed.", "Startup failed.")):
                raise RuntimeError(f"{src.name} failed to start")
            exercise(src.name, port)
        binary = work / "bin" / (src.name + EXE)
        if src.name == "01-hello-world":
            check_runtime(binary)
        os.chdir(tmp)
        with server(port, binary, env=dict(os.environ, PATH="", GOPROXY="off")):
            check_http(port, lambda p: exercise(src.name, p))
        print("PASS", src.name, flush=True)


if __name__ == "__main__":
    with tempfile.TemporaryDirectory(prefix="ginapp examples ") as root:
        try:
            check(Path(root).resolve())
        finally:
            os.chdir(ROOT)
