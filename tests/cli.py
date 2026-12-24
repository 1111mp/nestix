"""Run only from shop.sh, in its disposable module/proxy."""
import hashlib
import os
from pathlib import Path
import shutil
import signal
import socket
import subprocess as sp
import sys
import time
import urllib.request

tmp = Path(sys.argv[1])
version, bad = sys.argv[2:]
module = "github.com/1111mp/gin-app"
broken = str(tmp / "broken/ginapp")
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
        (project / "ginapp.yaml").write_text("cliVersion: " + bad + "\n")
    if case == "runtime":
        change_runtime(project)
    before = snapshot(project)
    msg = run(project, broken if case == "CLI" else "ginapp", action, fail=True)
    pin = bad if case == "config" else version
    for token in ["cliVersion=" + pin, "CLI=" + (bad if case == "CLI" else version),
                  "framework=" + module + "@" + (bad if case == "runtime" else version),
                  "go install " + module + "/cmd/ginapp@" + pin, "go get " + module + "@" + pin]:
        assert token in msg, msg
    assert snapshot(project) == before

project = copy("generate")
run(project, "ginapp", "generate")
assert (project / ".ginapp/generated/assembly.go").is_file()

project = copy("test")
# With no overlay this entry test would hit the recursion guard, not net.Listen.
(project / "entry_test.go").write_text('''package main
import ("testing";"errors";"net";"github.com/1111mp/gin-app")
func TestEntry(t *testing.T) {
 t.Setenv("GINAPP_HANDOFF","1")
 var op *net.OpError
 if err:=ginapp.New(AppModule).Listen("invalid"); !errors.As(err,&op){t.Fatal(err)}
}
''')
output = run(project, "ginapp", "test")
for package in ["shop.test/store\t", "shop.test/store/internal/users", "shop.test/store/internal/orders"]:
    assert package in output, output

# Instrument only the temporary consumer, including its private resource.
def instrument(root):
    main = root / "main.go"
    text = main.read_text().replace('"log"', '"log";"os";"fmt"')
    text = text.replace("func main() {", '''
func mark(s string) { fmt.Println("TRACE", os.Getpid(), s) }
func init() { mark("init") }
func main() { mark("main")
 if path := os.Getenv("SHOP_PID"); path != "" {
  if err := os.WriteFile(path, []byte(fmt.Sprint(os.Getpid())),0600); err != nil { panic(err) }
 }''').replace('":8080"', 'os.Getenv("SHOP_ADDR")')
    main.write_text(text.rstrip()[:-1] + 'mark("stop")\n}\n')
    svc = root / "internal/users/service.go"
    svc.write_text(svc.read_text().replace('"errors"', '"errors";"fmt";"os"')
                   .replace('return &service', 'fmt.Println("TRACE",os.Getpid(),"start");return &service'))


def listener():
    s = socket.socket()
    s.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
    s.bind(("127.0.0.1", 0))
    s.listen()
    return s


def serve(root, args, compat, group=False):
    with listener() as sock:
        addr = "127.0.0.1:%d" % sock.getsockname()[1]
    env = dict(os.environ) if compat else {"PATH": "/nonexistent", "GIN_MODE": "release"}
    env["SHOP_ADDR"] = addr
    if compat:
        env["SHOP_PID"] = str(tmp / "server.pid")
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
            pid = int((tmp / "server.pid").read_text()) if compat else proc.pid
            assert os.getpgid(pid) == proc.pid
            os.kill(-proc.pid if group else pid, signal.SIGINT)
            output, _ = proc.communicate(timeout=10)
            print("SIGINT", "group" if group else "app", proc.returncode, flush=True)
            # Go 1.27 may report interruption of the outer command even when
            # the application itself drained and returned normally.
            assert proc.returncode == 0 or (group and proc.returncode == 1), output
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
assert "TRACE" not in run(project, "ginapp", "build")
isolated = tmp / "isolated"
isolated.mkdir()
shutil.copy2(project / "bin/shop", isolated)
serve(isolated, ["./shop"], False)

change_runtime(project)
(project / "ginapp.yaml").write_text("cliVersion: " + bad + "\n")
before = snapshot(project)
for action in ["test", "build"]:
    msg = run(project, broken, action, fail=True)
    assert "undefined: ginapp.BadAssembly" in msg, msg
    assert snapshot(project) == before

project = copy("compat")
instrument(project)
serve(project, ["go", "run", "."], True)
serve(project, ["go", "run", "."], True, group=True)
with listener() as sock:
    env = dict(os.environ, SHOP_ADDR="127.0.0.1:%d" % sock.getsockname()[1])
    msg = run(project, "go", "run", ".", fail=True, env=env)
    assert "address already in use" in msg and msg.count(" main\n") == 2, msg

without = os.pathsep.join(d for d in os.get_exec_path() if not (Path(d) / "ginapp").exists())
msg = run(project, shutil.which("go"), "run", ".", fail=True, env=dict(os.environ, PATH=without))
assert "go install " + module + "/cmd/ginapp@" + version in msg and msg.count(" main\n") == 1, msg
# Simulate a defective CLI that executes another unassembled launcher.
stub = tmp / "stub/ginapp"
stub.parent.mkdir()
stub.write_text("#!/bin/sh\nexec go run .\n")
stub.chmod(0o755)
msg = run(project, "go", "run", ".", fail=True, env=dict(os.environ, PATH=str(stub.parent)+":"+without))
assert "refusing to restart" in msg and msg.count(" main\n") == 2, msg
