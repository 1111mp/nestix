"""Run only from shop.sh, in its disposable module/proxy."""
import hashlib
import os
from pathlib import Path
import re
import select
import shutil
import signal
import socket
import subprocess as sp
import sys
import time
import urllib.error
import urllib.request

tmp = Path(sys.argv[1])
version, bad = sys.argv[2:]
module = "github.com/1111mp/nestix"
broken = str(tmp / "broken/nestix")
source = Path.cwd()
if not __debug__ or not source.samefile(tmp / "shop"):
    raise RuntimeError("run with assertions enabled from shop.sh")
os.environ["GIN_MODE"] = "release"


def copy(name):
    return shutil.copytree(source, tmp / name / "shop")


def snapshot(root):
    return {p.relative_to(root): (p.stat().st_mtime_ns, hashlib.sha256(p.read_bytes()).digest())
            if p.is_file() else None for p in root.rglob("*")}


def no_children(pid):
    try:
        os.killpg(pid, 0)
    except ProcessLookupError:
        return
    os.killpg(pid, signal.SIGKILL)
    raise AssertionError(f"process group {pid} survived")


def run(root, *args, fail=False, env=None):
    with sp.Popen(args, cwd=root, env=env, start_new_session=True,
                  stdout=sp.PIPE, stderr=sp.STDOUT, text=True) as p:
        try:
            output, _ = p.communicate(timeout=60)
        except sp.TimeoutExpired:
            os.killpg(p.pid, signal.SIGKILL)
            raise
        no_children(p.pid)
        print(root.parent.name, *args, "exit", p.returncode, flush=True)
        assert p.returncode == int(fail), output
        return output


def change_runtime(root):
    run(root, "go", "mod", "edit", "-require=" + module + "@" + bad)
    run(root, "go", "mod", "download", module)


for case, action in [("CLI", "generate"), ("config", "test"), ("runtime", "build")]:
    project = copy(case)
    if case == "config":
        (project / "nestix.yaml").write_text("cliVersion: " + bad + "\n")
    if case == "runtime":
        change_runtime(project)
    before = snapshot(project)
    msg = run(project, broken if case == "CLI" else "nestix", action, fail=True)
    pin = bad if case == "config" else version
    for token in ["cliVersion=" + pin, "CLI=" + (bad if case == "CLI" else version),
                  "framework=" + module + "@" + (bad if case == "runtime" else version),
                  "go install " + module + "/cmd/nestix@" + pin, "go get " + module + "@" + pin]:
        assert token in msg, msg
    assert snapshot(project) == before
    assert run(project, broken if case == "CLI" else "nestix", "dev", fail=True) == msg
    assert snapshot(project) == before
    assert run(project, broken if case == "CLI" else "nestix", "g", "module", "products", fail=True) == msg
    assert snapshot(project) == before

# Regeneration must preserve edits, including timestamps and partial directories.
project = copy("conflicts")
(project / "main.go").write_text("// user edit\n")
(project / "internal/users/controller.go").write_text("// user edit\n")
before = snapshot(project)
assert "conflict" in run(project.parent, "nestix", "new", "shop", fail=True)
assert "conflict" in run(project, "nestix", "g", "module", "users", fail=True)
assert snapshot(project) == before
partial = project / "internal/products"
partial.mkdir()
(partial / "service.go").write_text("// user edit\n")
before = snapshot(project)
assert "conflict" in run(project, "nestix", "g", "module", "products", fail=True)
assert snapshot(project) == before

project = copy("unwired")
root = project / "app.module.go"
original = root.read_bytes()
msg = run(project, "nestix", "g", "module", "products")
assert "shop.test/store/internal/products" in msg and root.read_bytes() == original
run(project, "nestix", "test")
assert "/products" not in (project / ".nestix/generated/assembly.go").read_text()
project = copy("symlink")
outside = project.parent / "outside"
(project / "internal").rename(outside)
(project / "internal").symlink_to(outside, target_is_directory=True)
run(project, "nestix", "g", "module", "products", fail=True)
assert not (outside / "products").exists()


def rejected(case, path, old, new, diagnostic):
    root = copy(case)
    file = root / path
    text = file.read_text()
    assert old in text
    file.write_text(text.replace(old, new, 1))
    before = snapshot(root)
    msg = run(root, "nestix", "generate", fail=True)
    assert diagnostic in msg and re.search(r"\.go:\d+:", msg), msg
    assert "stack overflow" not in msg and snapshot(root) == before, msg
    print(case, msg.splitlines()[0], flush=True)


orders = "internal/orders/module.go"
users = "internal/users/module.go"
rejected("no-import", orders, '"shop.test/store/internal/users"\n)\n\n// @Discover\nvar Module = nestix.Module{\n'
         '\tImports: []nestix.Module{users.Module, auth.Module},', ')\n// @Discover\nvar Module = nestix.Module{Imports: []nestix.Module{auth.Module},', "missing provider")
rejected("no-export", users, "nestix.Export[Lookup]()", "", "missing provider")
# Two modules in one package require explicit registration.
rejected("indirect", orders, "// @Discover\nvar Module = nestix.Module{\n\tImports: []nestix.Module{users.Module, auth.Module}",
         "var Mid = nestix.Module{Imports: []nestix.Module{users.Module}}\n"
         "var Module = nestix.Module{Controllers: []any{Controller{}}, Imports: []nestix.Module{Mid, auth.Module}", "missing provider")
service = "internal/users/service.go"
rejected("ambiguous", service, "type Service struct{}",
         "type Service struct{}\n// @Provider\ntype Second struct{ *Service }", "ambiguous")
rejected("self", service, "type Service struct{}", 'type Service struct{ Self Lookup `inject:""` }', "dependency cycle")
rejected("cycle", "app.module.go", "users.Module, orders.Module",
         "users.Module, orders.Module, Other}}\nvar Other = nestix.Module{Imports: []nestix.Module{AppModule",
         "initialization cycle")
rejected("copy", "app.module.go", "var AppModule = nestix.Module{Imports: []nestix.Module{users.Module,",
         "var Duplicate = users.Module\nvar AppModule = nestix.Module{Imports: []nestix.Module{Duplicate,",
         "direct reference")
rejected("dynamic", "app.module.go", "users.Module,", "func() nestix.Module { return users.Module }(),",
         "direct reference")


project = copy("generate")
run(project, "git", "init", "-q")
run(project, "git", "add", ".")
run(project, "git", "-c", "user.name=Test", "-c", "user.email=test@example.invalid",
    "-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null", "commit", "-qm", "clean")
run(project, "nestix", "generate")
generated = project / ".nestix/generated"
files = {p.name: p.read_bytes() for p in generated.iterdir()}
run(project, "nestix", "generate")
assert files == {p.name: p.read_bytes() for p in generated.iterdir()}
shutil.rmtree(project / ".nestix")
run(project, "nestix", "generate")
assert "assembly.go" in files and files == {p.name: p.read_bytes() for p in generated.iterdir()}
assert not run(project, "git", "status", "--porcelain")

project = copy("test")
# With no overlay this entry test would hit the recursion guard, not net.Listen.
(project / "entry_test.go").write_text('''package main
import ("testing";"errors";"net";"github.com/1111mp/nestix")
func TestEntry(t *testing.T) {
 t.Setenv("NESTIX_HANDOFF","1")
 var op *net.OpError
 if err:=nestix.New(AppModule).Listen("invalid"); !errors.As(err,&op){t.Fatal(err)}
}
''')
output = run(project, "nestix", "test")
for package in ["shop.test/store\t", "shop.test/store/internal/users", "shop.test/store/internal/orders"]:
    assert package in output, output

# Trace startup via a root provider without changing the discovered modules.
def instrument(root):
    main = root / "main.go"
    text = main.read_text().replace('"log"', '"log";"os";"fmt"')
    text = text.replace("func main() {", '''
func mark(s string) { fmt.Println("TRACE", os.Getpid(), s) }
func init() { mark("init") }
func main() { mark("main")
 if path := os.Getenv("SHOP_PID"); path != "" {
  if fmt.Sprint(os.Args[1:]) != os.Getenv("SHOP_ARGS") { panic("application arguments changed") }
  if err := os.WriteFile(path, []byte(fmt.Sprint(os.Getpid())),0600); err != nil { panic(err) }
 }''').replace('":8080"', 'os.Getenv("SHOP_ADDR")')
    main.write_text(text.rstrip()[:-1] + 'mark("stop")\n}\n')
    entry = root / "app.module.go"
    entry.write_text(entry.read_text().replace("nestix.Module{Imports:",
        "nestix.Module{Providers: []any{start}, Imports:") + """
type trace struct{}
func start(users.Lookup) *trace { mark("start"); return &trace{} }
""")


def listener():
    s = socket.socket()
    s.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
    s.bind(("127.0.0.1", 0))
    s.listen()
    return s


def serve(root, args, compat, group=False, diamond=False):
    with listener() as sock:
        addr = "127.0.0.1:%d" % sock.getsockname()[1]
    env = dict(os.environ) if compat else {"PATH": "/nonexistent", "GIN_MODE": "release"}
    env["SHOP_ADDR"] = addr
    if compat:
        env["SHOP_PID"] = str(tmp / "server.pid")
        env["SHOP_ARGS"] = "[" + " ".join(args[3:]) + "]"
    with sp.Popen(args, cwd=root, env=env, start_new_session=True, text=True,
                  stdout=sp.PIPE, stderr=sp.STDOUT) as proc:
        try:
            deadline = time.monotonic() + 60
            client = urllib.request.build_opener(urllib.request.ProxyHandler({}))
            while True:
                try:
                    with client.open("http://" + addr + "/api/users/u1", timeout=2) as response:
                        assert response.status == 200 and response.read() == b'{"id":"u1"}'
                    break
                except OSError:
                    if proc.poll() is not None:
                        raise AssertionError(proc.stdout.read())
                    if time.monotonic() >= deadline:
                        raise
                    time.sleep(.05)
            with client.open("http://" + addr + "/api/orders/u1", timeout=2) as response:
                assert response.status == 200 and response.read() == b'{"id":"u1"}'
            try:
                client.open("http://" + addr + "/api/users/missing", timeout=2)
            except urllib.error.HTTPError as exc:
                assert exc.code == 404 and exc.read() == b'{"code":"USER_NOT_FOUND"}'
            else:
                raise AssertionError("missing user returned success")
            pid = int((tmp / "server.pid").read_text()) if compat else proc.pid
            assert os.getpgid(pid) == proc.pid
            os.kill(-proc.pid if group else pid, signal.SIGINT)
            output, _ = proc.communicate(timeout=10)
            print("SIGINT", "group" if group else "app", proc.returncode, flush=True)
            # Go 1.27 may report interruption of the outer command even when
            # the application itself drained and returned normally.
            assert proc.returncode == 0 or (group and proc.returncode == 1), output
            if diamond:
                for side in ("left", "right"):
                    assert output.count("constructed " + side + "\n") == 1, output
                    output = output.replace("constructed " + side + "\n", "")
            assert all(line.startswith("TRACE ") for line in output.splitlines()), output
        finally:
            if proc.poll() is None:
                os.killpg(proc.pid, signal.SIGKILL)
                proc.wait()
            no_children(proc.pid)
        traces = [line.split() for line in output.splitlines() if line.startswith("TRACE ")]
        print(args, "HTTP 200", traces, "exit", proc.returncode, flush=True)
        assert [row[2] for row in traces] == ["init", "main"] * (2 if compat else 1) + ["start", "stop"]
        assert {row[1] for row in traces} == {str(pid)}
        with socket.socket() as check:
            check.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
            check.bind(("127.0.0.1", int(addr.split(":")[1])))


project = copy("build")
instrument(project)
assert "TRACE" not in run(project, "nestix", "build")
isolated = tmp / "isolated"
isolated.mkdir()
shutil.copy2(project / "bin/shop", isolated)
serve(isolated, ["./shop"], False)

change_runtime(project)
(project / "nestix.yaml").write_text("cliVersion: " + bad + "\n")
before = snapshot(project)
for action in ["test", "build"]:
    msg = run(project, broken, action, fail=True)
    assert "undefined: nestix.BadAssembly" in msg, msg
    assert snapshot(project) == before

# Duplicate imports and a diamond through two packages of the same name.
project = copy("diamond")
instrument(project)
for side in ("left", "right"):
    directory = project / "internal" / side
    directory.mkdir()
    (directory / "module.go").write_text("""package same
import (
 "fmt"
 "github.com/1111mp/nestix"
 "shop.test/store/internal/users"
)
type service struct{}
func New(users.Lookup) *service { fmt.Println("constructed %s"); return &service{} }
var Module = nestix.Module{Imports: []nestix.Module{users.Module}, Providers: []any{New}}
""" % side)
entry = project / "app.module.go"
entry.write_text(entry.read_text().replace("import (", """import (
 left "shop.test/store/internal/left"
 right "shop.test/store/internal/right"
""").replace("orders.Module", "orders.Module, users.Module, left.Module, right.Module, left.Module"))
run(project, "nestix", "build")
serve(project, ["./bin/shop"], False, diamond=True)

project = copy("compat")
instrument(project)
serve(project, ["go", "run", "."], True)
serve(project, ["go", "run", ".", "--help", "--watch=app", "--", "arg"], True, group=True)
with listener() as sock:
    env = dict(os.environ, SHOP_ADDR="127.0.0.1:%d" % sock.getsockname()[1])
    msg = run(project, "go", "run", ".", fail=True, env=env)
    assert "address already in use" in msg and msg.count(" main\n") == 2, msg

without = os.pathsep.join(d for d in os.get_exec_path() if not (Path(d) / "nestix").exists())
msg = run(project, shutil.which("go"), "run", ".", fail=True, env=dict(os.environ, PATH=without))
assert "go install " + module + "/cmd/nestix@" + version in msg and msg.count(" main\n") == 1, msg
# Simulate a defective CLI that executes another unassembled launcher.
stub = tmp / "stub/nestix"
stub.parent.mkdir()
stub.write_text("#!/bin/sh\nexec go run .\n")
stub.chmod(0o755)
msg = run(project, "go", "run", ".", fail=True, env=dict(os.environ, PATH=str(stub.parent)+":"+without))
assert "refusing to restart" in msg and msg.count(" main\n") == 2, msg


def cancel_generation():
    # Block the worker's version lookup. Signal only the supervisor so a
    # process-group interrupt cannot mask a leaked generator or Go command.
    root = copy("cancel-generation")
    tools = root.parent / "tools"
    tools.mkdir()
    stub = tools / "go"
    stub.write_text("""#!/bin/sh
if [ -n "$NESTIX_DEV_GENERATOR" ]; then
    echo "$PPID $$" > "$TRACE_PIPE"
    exec sleep 60
fi
exec "$REAL_GO" "$@"
""")
    stub.chmod(0o755)
    # Synchronize directly with the nested process, independent of CLI buffering.
    pipe = tools / "trace"
    os.mkfifo(pipe)
    env = dict(os.environ, PATH=str(tools) + os.pathsep + os.environ["PATH"],
               REAL_GO=shutil.which("go"), TMPDIR=str(root.parent), TRACE_PIPE=str(pipe))
    with os.fdopen(os.open(pipe, os.O_RDWR), "rb", buffering=0) as trace, sp.Popen(
            ["nestix", "dev"], cwd=root, env=env, start_new_session=True) as proc:
        try:
            while select.select([trace], [], [], 15)[0]:
                line = trace.readline()
                assert line, "dev exited before generation"
                if re.fullmatch(rb"\d+ \d+\n", line):
                    worker, child = map(int, line.split())
                    assert worker != proc.pid and os.getpgid(child) == proc.pid
                    break
            else:
                raise AssertionError("generator did not start")
            proc.send_signal(signal.SIGINT)
            assert proc.wait(timeout=10) == 0
            assert not (root / ".nestix").exists()
            assert not list(root.parent.glob("nestix-dev-*"))
        finally:
            no_children(proc.pid)
    print("cancelled generator and nested command", worker, child, flush=True)


cancel_generation()


def terminal_output():
    root = copy("terminal")
    main = root / "main.go"
    original = main.read_text().replace(":8080", "127.0.0.1:0")
    tools = root.parent / "tools"
    tools.mkdir()
    stub = tools / "go"
    # A child may emit ANSI or warning-like text of its own. Preserve both streams.
    stub.write_text(r"""#!/bin/sh
if [ "$1" = build ] && [ -f .silent-failure ]; then exit 37; fi
if [ "$1" = test ]; then
    printf '\033[35mchild\033[0m\n'
    printf 'child: warning: keep unchanged\n' >&2
    exit 0
fi
exec "$REAL_GO" "$@"
""")
    stub.chmod(0o755)
    env = dict(os.environ, NO_COLOR="1", REAL_GO=shutil.which("go"),
               PATH=str(tools) + os.pathsep + os.environ["PATH"])
    child = sp.run(["nestix", "test"], cwd=root, env=env, capture_output=True, check=True, timeout=60)
    assert child.stdout == b"\x1b[35mchild\x1b[0m\n", child
    assert child.stderr == b"child: warning: keep unchanged\nSuccess: nestix test\n", child
    for disabled in (False, True):
        main.write_text(original + "\nfunc missingBody()\n")
        env = dict(os.environ, TERM="xterm-256color", REAL_GO=shutil.which("go"),
                   PATH=str(tools) + os.pathsep + os.environ["PATH"])
        env.pop("NO_COLOR", None)
        if disabled:
            env["NO_COLOR"] = "1"
        master, slave = os.openpty()
        with os.fdopen(master, "rb", buffering=0) as reader, os.fdopen(slave, "wb") as tty, sp.Popen(
                ["nestix", "dev"], cwd=root, env=env, start_new_session=True,
                stdout=sp.DEVNULL, stderr=tty) as proc:
            data = bytearray()

            def expect(token):
                while token not in re.sub(rb"\x1b\[[0-9;]*m", b"", data):
                    assert select.select([reader], [], [], 40)[0], data
                    data.extend(reader.read(4096))

            try:
                expect(b"Watching for file changes.")
                main.write_text(original)
                expect("4 modules · 6 routes".encode())
                plain = re.sub(rb"\x1b\[[0-9;]*m", b"", data)
                url = re.search(rb"\[Ready\] Recovered (http://127\.0\.0\.1:\d+)", plain)[1].decode()
                client = urllib.request.build_opener(urllib.request.ProxyHandler({}))
                with client.open(url + "/api/users/u1", timeout=3) as response:
                    assert response.status == 200
                expect(b"[HTTP] GET /api/users/:id 200 ")
                if not disabled:
                    assert b"\x1b[32m200\x1b[0m" in data, data
                assert re.search(rb"\./main.go:\d+:\d+: missing function body\r?\n", data), data
                assert b"exit status" not in data
                if disabled:
                    assert b"\x1b" not in data, data
                    (root / ".silent-failure").touch()
                    main.write_text(original + "\n// retry\n")
                    expect(b"Previous application is still running.")
                    assert data.count(b"exit status") == 1 and b"exit status 37" in data, data
                else:
                    for code in (90, 36, 31, 33, 32, 35, 34):
                        assert f"\x1b[{code}m".encode() in data, data
            finally:
                proc.send_signal(signal.SIGINT)
                assert proc.wait(timeout=20) == 0
                no_children(proc.pid)
    print("PTY colors, NO_COLOR, raw Go diagnostics and recovery passed", flush=True)


terminal_output()


def dev(mode):
    root = copy(mode)
    instrument(root)
    assert not (root / ".nestix").exists()
    orders = root / "internal/orders"
    controller = orders / "controller.go"
    moved = controller.read_text().replace("/orders", "/sales")
    main = root / "main.go"
    original = main.read_text()
    args = ["nestix", "dev", "--ready-timeout=2s"] + (["--watch=poll"] if mode == "poll" else [])
    logfile = tmp / (mode + ".log")
    with listener() as sock:
        addr = "127.0.0.1:%d" % sock.getsockname()[1]
    client = urllib.request.build_opener(urllib.request.ProxyHandler({}))

    def http(path, status=200, body=b'{"id":"u1"}'):
        try:
            with client.open("http://" + addr + "/api/" + path + "/u1", timeout=2) as r:
                assert r.status == status and r.read() == body
        except urllib.error.HTTPError as exc:
            assert exc.code == status, exc
        print(mode, path, status, flush=True)

    tools = root.parent / "tools"
    tools.mkdir()
    builds = tools / "builds"
    stub = tools / "go"
    stub.write_text("""#!/bin/sh
set -eu
if [ "$1" = build ]; then
    echo "$@" >> "$BUILDS"
    case "$NESTIX_DEV_OUTPUT" in
        */v15)
            "$REAL_GO" "$@"
            # Remove only the staged source after linking, before publication.
            for arg do
                case "$arg" in
                    -overlay=.nestix/stage-*/overlay.json)
                        overlay=${arg#-overlay=}
                        rm "${overlay%/*}/assembly.go" ;;
                esac
            done
            exit 0 ;;
        */v18)
            exec sleep 60 ;;
    esac
fi
exec "$REAL_GO" "$@"
""")
    stub.chmod(0o755)
    env = dict(os.environ, SHOP_ADDR=addr, TMPDIR=str(root.parent),
               PATH=str(tools) + os.pathsep + os.environ["PATH"],
               REAL_GO=shutil.which("go"), BUILDS=str(builds))
    with logfile.open("w") as log, sp.Popen(args, cwd=root, env=env, start_new_session=True,
                                           stdout=log, stderr=sp.STDOUT) as proc:
        offset = 0

        def until(token):
            nonlocal offset
            deadline = time.monotonic() + 60
            while time.monotonic() < deadline:
                data = logfile.read_text()[offset:]
                if token in data:
                    offset += len(data)
                    print(mode, data.strip().splitlines()[-1], flush=True)
                    return data
                if proc.poll() is not None:
                    break
                time.sleep(.05)
            raise AssertionError(token)

        pids = []

        def serving(n, body=b'{"id":"u1"}'):
            state = "Recovered " if n in (4, 6, 8, 13, 16) else ("" if n == 1 else "Restarted ")
            data = until(f"[Ready] {state}http://{addr}")
            assert ("[Modules]" in data) == (n == 1), data
            assert ("[Routes]" in data) == (n in (1, 2, 9, 14, 16)), data
            if n == 1:
                assert re.findall(r"\[Modules\] (.+)", data) == [
                    "AppModule", "users.Module", "auth.Module", "orders.Module"], data
                assert "[Routes] GET /api/users/:id → users.Controller.Get" in data, data
                assert "4 modules · 6 routes" in data, data
            pid = int(re.search(r"TRACE (\d+) main", data)[1])
            assert os.getpgid(pid) == proc.pid
            pids.append(pid)
            http("users", body=body)

        def failed(n, diagnostic):
            data = until("Watching for file changes.")
            assert "[Ready]" not in data and "Compilation failed." in data and "Previous application is still running." in data
            assert "exit status" not in data and os.getpgid(pids[-1]) == proc.pid
            assert diagnostic in data, data
            http("sales")
            assert snapshot(root / ".nestix/generated") == valid

        try:
            serving(1)
            assert f"[Dev] Compiling · watch {mode}" in logfile.read_text()
            http("orders")
            controller.write_text(moved)
            serving(2)
            http("orders", 404)
            http("sales")
            valid = snapshot(root / ".nestix/generated")
            controller.write_text(moved + "\nfunc (\n")
            failed(2, "controller.go:")
            controller.write_text(moved)
            serving(4)
            controller.write_text(moved.replace("@GET", "@POTS"))
            failed(4, "@POTS")
            controller.write_text(moved)
            serving(6)
            # Go type checking accepts the declaration. Linking must fail.
            (root / "broken.s").write_text("// empty\n")
            (root / "broken.go").write_text("package main\nfunc missing()\nfunc init(){missing()}\n")
            failed(6, "main.missing")
            (root / "broken.go").unlink()
            (root / "broken.s").unlink()
            serving(8)
            # Removing just the discovered controller must remove its routes.
            controller.unlink()
            serving(9)
            http("sales", 404)

            def rejected_start(n, text, diagnostic):
                main.write_text(text)
                data = until("Watching for file changes.")
                assert "[Ready]" not in data and "Application startup failed." in data and diagnostic in data, data
                assert "Application is not listening." in data and "still running" not in data
                with socket.socket() as probe:
                    assert probe.connect_ex(("127.0.0.1", int(addr.split(":")[1]))) != 0
                failed_pid = int(re.search(r"TRACE (\d+) main", data)[1])
                try:
                    os.kill(failed_pid, 0)
                except ProcessLookupError:
                    pass
                else:
                    raise AssertionError("failed child survived")

            with listener() as busy:
                port = busy.getsockname()[1]
                rejected_start(10, original.replace('os.Getenv("SHOP_ADDR")', f'"127.0.0.1:{port}"'),
                               "address already in use")
            rejected_start(11, original.replace("app := ", 'log.Fatal("injected failure"); app := '),
                           "injected failure")
            stalled = original.replace('"log"', '"log";"time"').replace(
                "app := ", "time.Sleep(time.Minute); app := ")
            rejected_start(12, stalled, "listener startup timed out after 2s")
            main.write_text(original)
            serving(13)
            http("sales", 404)
            users = root / "internal/users/controller.go"
            source_text = users.read_text()
            extra = source_text + """
// @GET /extra/:id
func (c *Controller) Extra(ctx context.Context, in getInput) (User, error) {
    return c.Get(ctx, in)
}
"""
            users.write_text(extra)
            serving(14)
            http("users/extra")
            valid = snapshot(root / ".nestix/generated")
            users.write_text(extra.replace("/extra/", "/other/"))
            data = until("Previous application is still running.")
            assert os.getpgid(pids[-1]) == proc.pid
            assert "assembly.go" in data and "rename" in data, data
            assert snapshot(root / ".nestix/generated") == valid
            assert not list(root.parent.glob("nestix-dev-*/v15"))
            http("users/extra")
            users.write_text(source_text)
            serving(16)
            http("users/extra", 404)
            valid = snapshot(root / ".nestix/generated")
            users.write_text(source_text.replace("return u, err", 'u.ID = "edited"; return u, err'))
            serving(17, b'{"id":"edited"}')
            time.sleep(1.4)
            assert snapshot(root / ".nestix/generated") == valid
            users.write_text(source_text)
            # Interrupt the supervisor while the validation build owns its stage.
            deadline = time.monotonic() + 15
            while "/v18 ." not in builds.read_text():
                assert time.monotonic() < deadline
                time.sleep(.05)
            proc.send_signal(signal.SIGINT)
            assert proc.wait(timeout=20) == 0
            data = logfile.read_text()
            assert data.count("[Dev] File changed. Recompiling...") == 17 and "falling back" not in data
            assert not re.search(r"pid=|dev: v\d+|\x1b|generate: exit status", data)
            assert not list(root.parent.glob("nestix-dev-*"))
            assert not list((root / ".nestix").glob("stage-*"))
            calls = builds.read_text().splitlines()
            print(mode, "go calls", calls, flush=True)
            assert [int(re.search(r"/v(\d+) \.$", line)[1]) for line in calls] == [
                1, 2, 4, *range(6, 19)]
            assert all(line.startswith("build -trimpath -mod=readonly -overlay=.nestix/stage-")
                       for line in calls)
            for pid in pids:
                assert re.findall(rf"TRACE {pid} (\w+)", data) == ["init", "main", "start", "stop"]
            for prev, nxt in zip(pids, pids[1:]):
                assert data.index(f"TRACE {prev} stop") < data.index(f"TRACE {nxt} init")
            assert data.count(" main\n") == len(pids) + 3
            print(mode, "lifecycle 1/1/1/1 per successful PID", pids, flush=True)
        except Exception:
            print(logfile.read_text(), flush=True)
            raise
        finally:
            if proc.poll() is None:
                os.killpg(proc.pid, signal.SIGKILL)
                proc.wait()
            no_children(proc.pid)
    with socket.socket() as check:
        check.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
        check.bind(("127.0.0.1", int(addr.split(":")[1])))


for mode in ("fsnotify", "poll"):
    dev(mode)
