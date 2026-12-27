"""Exercise clean copies of the examples with the local, versioned CLI."""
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
    # Exercise the optional guide in the disposable 02 copy only.
    snippet = Path("README.md").read_text(encoding="utf-8").split("~~~go\n")[1].split("~~~")[0]
    main = Path("main.go")
    source = main.read_text().replace('"log"', '"log"\n    "github.com/gin-gonic/gin"')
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


def check(tmp):
    examples = example_dirs()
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
        work, port = prepare_example(tmp, src)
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
        print("PASS", src.name, flush=True)


if __name__ == "__main__":
    with tempfile.TemporaryDirectory(prefix="nestix examples ") as root:
        try:
            check(Path(root).resolve())
        finally:
            os.chdir(ROOT)
