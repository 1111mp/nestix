"""T53. Run standalone or inside tests/shop.sh on POSIX with Python 3.10+."""
from http.client import HTTPConnection
from pathlib import Path
import os
import shutil
import socket
import subprocess as sp
import sys
import tempfile

from dev_trace import trace_go

TESTS = Path(__file__).resolve().parent
sys.path.insert(0, str(TESTS.parent / "scripts"))
from platform_check import HOST, create, server


def port():
    with socket.socket() as sock:
        sock.bind((HOST, 0))
        return sock.getsockname()[1]


def artifacts(layout):
    root = Path(".nestix/generated")
    files = {p.name: p.read_bytes() for p in root.iterdir() if p.is_file()}
    assert "overlay.json" in files
    assert ("assembly.go" in files) == (layout == "single")
    assert any(name.startswith("node-") for name in files) == (layout == "modular")
    return files


def probe(addr, role, key, scoped, prefix, extra):
    def get(path, who=role):
        conn = HTTPConnection(HOST, addr, timeout=5)
        try:
            conn.request("GET", "/orders/" + path, headers={"X-Role": who})
            res = conn.getresponse()
            return res.status, res.getheader("Content-Type"), res.read()
        finally:
            conn.close()

    other = "staff" if role == "admin" else "admin"
    query = f"lookup?{key}=a"
    responses = [get(query, other), get("lookup?" + ("id" if key != "id" else "uid") + "=a"),
                 get(query), get(query), get("extra")]
    assert [r[0] for r in responses] == [403, 400, 200, 200, 200 if extra else 404], responses
    assert [r[2] for r in responses[2:4]] == [
        f'"{prefix}-a-{i}"'.encode() for i in (1, 1 if scoped else 2)], responses
    return responses


def outcome(expect, initial):
    expect("Compiling · watch" if initial else "File changed. Recompiling...")
    diagnostics = []
    while True:
        line = expect("")
        if "[Ready]" in line:
            return True, "".join(diagnostics)
        if "Compilation failed." in line:
            return False, "".join(diagnostics)
        if "Application startup failed." in line:
            raise RuntimeError(line)
        if ": warning: " in line or not line.lstrip().startswith("["):
            diagnostics.append(line)


def exercise(tmp, layout):
    live = tmp / ("diff-" + layout)
    shutil.copytree(TESTS / "testdata/diff", live)
    for file in ("go.mod", "go.sum", "nestix.yaml"):
        shutil.copyfile(tmp / "shop" / file, live / file)
    os.chdir(live)
    with Path("nestix.yaml").open("a") as f:
        f.write(f"\ngenerate:\n  layout: {layout}\n")

    trace, env = trace_go(tmp / ("trace-" + layout))
    trace.write_text("")
    addr = port()
    env["DIFF_ADDR"] = f"{HOST}:{addr}"
    role, key, scoped, prefix, extra = "staff", "id", False, "user", True
    previous = None
    with server(addr, "nestix", "dev", env=env) as (expect, _):
        def check(name, *, reuse=False, error="", warning=""):
            nonlocal previous
            ok, diagnostics = outcome(expect, previous is None)
            commands = trace.read_text().splitlines()
            trace.write_text("")
            print("CHECK", layout, name, commands, repr(diagnostics), flush=True)
            assert ok == (not error) and (error or warning) in diagnostics, diagnostics
            if not error and not warning:
                assert not diagnostics, diagnostics
            if ok:
                assert ("load" not in commands) == reuse and commands.count("build") == 1, commands
            current = artifacts(layout)
            args = role, key, scoped, prefix, extra
            observed = probe(addr, *args)
            # A new project directory and supervisor per revision. Never overwrite
            # the live overlay or carry a prior snapshot into the reference build.
            with tempfile.TemporaryDirectory(dir=tmp) as root:
                clean = Path(root) / "shop"
                shutil.copytree(live, clean, ignore=shutil.ignore_patterns(".nestix"))
                os.chdir(clean)
                try:
                    if error:
                        expect("Previous application is still running.")
                        result = sp.run(["nestix", "generate"], text=True, capture_output=True, timeout=90)
                        assert result.returncode and not Path(".nestix/generated/overlay.json").exists()
                        reference = result.stderr.removeprefix("nestix: ")
                        assert (current, observed) == previous
                    else:
                        fresh = port()
                        settings = dict(os.environ, DIFF_ADDR=f"{HOST}:{fresh}", GOFLAGS="",
                                        GIN_MODE="release", NO_COLOR="1")
                        with server(fresh, "nestix", "dev", env=settings) as (ready, _):
                            success, reference = outcome(ready, True)
                            assert success, reference
                            assert artifacts(layout) == current, name
                            assert probe(fresh, *args) == observed, name
                        previous = current, observed
                    assert diagnostics.replace(str(live), "<root>") == reference.replace(str(clean), "<root>"), reference
                finally:
                    os.chdir(live)
            print("MATCH", layout, name, flush=True)

        def edit(path, old, new):
            src = path.read_text()
            assert src.count(old) == 1, old
            path.write_text(src.replace(old, new))

        orders = Path("orders/module.go")
        users = Path("users/module.go")
        dto = Path("users/input.go")
        check("baseline")
        role = "admin"
        edit(orders, "@Roles staff", "@Roles admin")
        check("roles", reuse=True)
        key = "uid"
        edit(dto, 'query:"id"', 'query:"uid"')
        check("imported DTO", reuse=True)
        prefix = "member"
        edit(users, "user-%s", "member-%s")
        check("business body", reuse=True)
        scoped = True
        edit(users, "Service{}", "nestix.RequestScoped(Service{})")
        check("request scope", reuse=True)
        edit(users, "nestix.Export[Lookup]()", "")
        check("hidden export", error="missing provider")
        edit(users, "[]any{}", "[]any{nestix.Export[Lookup]()}")
        check("export restored")
        edit(orders, "@Roles admin", "@Roles admin,,staff")
        check("invalid roles", error="expects comma-separated")
        edit(orders, "@Roles admin,,staff", "@Roles admin")
        check("roles restored")
        edit(orders, "type Controller struct {", 'type Controller struct {\n Extra int `injcet:""`')
        check("field-method collision", error="field and method with the same name Extra")
        edit(orders, " Extra int", " Spare users.Lookup")
        check("warning", warning="injcet")
        edit(orders, ' Spare users.Lookup `injcet:""`\n', "")
        check("warning cleared")
        renamed = Path("orders/extra.go").rename("orders/renamed.go")
        check("rename")
        renamed.unlink()
        extra = False
        check("delete")
        role = "staff"
        edit(orders, "@Roles admin", "@Roles staff")
        check("post-delete roles", reuse=True)


def run(tmp):
    for layout in ("single", "modular"):
        exercise(tmp, layout)


if __name__ == "__main__":
    if not __debug__:
        raise RuntimeError("assertions required")
    if len(sys.argv) == 2:
        run(Path(sys.argv[1]).resolve())
    else:
        cwd = Path.cwd()
        with tempfile.TemporaryDirectory() as directory:
            try:
                tmp = Path(directory).resolve()
                create(tmp)
                sp.run(["go", "mod", "edit", "-module=shop.test/store"], check=True)
                run(tmp)
            finally:
                os.chdir(cwd)
