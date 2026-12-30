"""Native smoke test. Run from PowerShell or a POSIX shell with Python 3.10+."""
from contextlib import contextmanager
from http.client import HTTPConnection
from pathlib import Path
from queue import Queue
from threading import Thread
from time import monotonic
import argparse
import json
import os
import platform
import re
import shutil
import signal
import socket
import subprocess as sp
import sys
import tempfile

from local_proxy import MODULE, VERSION, ROOT, snapshot

WIN = os.name == "nt"
EXE = ".exe" if WIN else ""
HOST = "127.0.0.1"


def run(*args):
    print("+", *args, flush=True)
    sp.run(args, check=True, timeout=300)


def http(port, route="users", prefix="api", value="u1"):
    conn = HTTPConnection(HOST, port, timeout=5)
    try:
        conn.request("GET", f"/{prefix}/{route}/u1")
        response = conn.getresponse()
        body = response.read()
        if response.status != 200 or body != json.dumps({"id": value}, separators=(",", ":")).encode():
            raise RuntimeError((route, response.status, body))
    finally:
        conn.close()


@contextmanager
def server(port, *args, env=None):
    # Redirected Windows stdout can default to cp1252, which cannot echo
    # the CLI's route arrow. Keep the relay and the child pipe in UTF-8.
    sys.stdout.reconfigure(encoding="utf-8")
    options = dict(creationflags=sp.CREATE_NEW_PROCESS_GROUP) if WIN else dict(start_new_session=True)
    lines = Queue()
    proc = sp.Popen(args, env=env, stdout=sp.PIPE, stderr=sp.STDOUT, text=True,
                    encoding="utf-8", errors="replace", **options)

    def read():
        try:
            for line in proc.stdout:
                print(line.rstrip(), flush=True)
                lines.put(line)
        except Exception as exc:
            lines.put(exc)
        finally:
            lines.put(None)

    def expect(token):
        end = monotonic() + 120
        while True:
            line = lines.get(timeout=max(0, end - monotonic()))
            if isinstance(line, Exception):
                raise line
            if line is None:
                raise RuntimeError(f"early exit waiting for {token}")
            if (isinstance(token, tuple) and any(t in line for t in token)) or (isinstance(token, str) and token in line):
                return line

    thread = Thread(target=read, daemon=True)
    thread.start()
    try:
        yield expect, proc
    finally:
        try:
            if WIN:
                proc.send_signal(signal.CTRL_BREAK_EVENT)
            else:
                os.killpg(proc.pid, signal.SIGINT)
            proc.wait(timeout=25)
            thread.join(timeout=5)
            if thread.is_alive():
                raise RuntimeError("child still owns output pipe")
        finally:
            if proc.poll() is None or thread.is_alive():
                if WIN:
                    sp.run(["taskkill", "/T", "/F", "/PID", str(proc.pid)], check=False)
                else:
                    os.killpg(proc.pid, signal.SIGKILL)
        if args[-1] != "." and proc.returncode:
            raise RuntimeError((args, proc.returncode))
        with socket.socket() as probe:
            if not WIN:
                probe.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
            probe.bind((HOST, port))
            probe.listen()
        print(*args, "port released", port, flush=True)


def create(tmp):
    snapshot(tmp)
    cache = Path(sp.check_output(["go", "env", "GOMODCACHE"], text=True).strip())
    proxy = sp.check_output(["go", "env", "GOPROXY"], text=True).strip()
    tools = tmp / "tools"
    os.environ.update(GOBIN=str(tools), GOMODCACHE=str(tmp / "cache"),
                      GOPROXY=",".join([(tmp / "proxy").as_uri(),
                                        (cache / "cache/download").as_uri(), proxy]),
                      GONOSUMDB=MODULE, GONOPROXY="none", GOWORK="off", GIN_MODE="release",
                      PATH=str(tools) + os.pathsep + os.environ["PATH"])
    os.chdir(tmp)
    run("go", "install", MODULE + "/cmd/nestix@" + VERSION)
    cli = str(tools / ("nestix" + EXE))
    run(cli, "new", "shop")
    os.chdir("shop")
    return cli


def trace_application():
    # Only instrument disposable projects. The CLI never has to expose a PID.
    Path("trace_process.go").write_text("""package main
import ("os"; "strconv")
func init() {
    exe, err := os.Executable()
    if err != nil { panic(err) }
    if err := os.WriteFile(".process", []byte(strconv.Itoa(os.Getpid())+" "+exe), 0600); err != nil {
        panic(err)
    }
}
""")


def recorded_pid(output=None):
    pid, exe = Path(".process").read_text(encoding="utf-8").split(" ", 1)
    if not pid.isdecimal() or int(pid) <= 1 or (output and not output.samefile(exe)):
        raise RuntimeError((pid, exe, output))
    return pid


def application_pid(output=None):
    pid = recorded_pid(output)
    if WIN:
        run("powershell.exe", "-NoProfile", "-Command", f"Get-Process -Id {pid} -ErrorAction Stop")
    else:
        os.kill(int(pid), 0)
    return pid


def check_reaped(pid):
    if WIN:
        run("powershell.exe", "-NoProfile", "-Command",
            f"if (Get-Process -Id {pid} -ErrorAction SilentlyContinue) {{ exit 1 }}; exit 0")
    else:
        try:
            os.kill(int(pid), 0)
        except ProcessLookupError:
            return
        raise RuntimeError(f"child {pid} still alive")


def prepare_shop(cli):
    run(cli, "g", "module", "users")
    guide = (ROOT / "docs/guides/getting-started.md").read_text(encoding="utf-8")
    Path("app.module.go").write_text(guide.split("~~~go\n")[1].split("~~~")[0])
    with socket.socket() as sock:
        sock.bind((HOST, 0))
        port = sock.getsockname()[1]
    main = Path("main.go")
    original = main.read_text().replace(":8080", f"{HOST}:{port}")
    main.write_text(original)
    return port, main, original


def check_http(port, probe=http):
    from time import sleep
    end = monotonic() + 120
    while True:
        try:
            probe(port)
            if probe is http:
                print('GET /api/users/u1 -> 200 {"id":"u1"}', flush=True)
            return
        except ConnectionRefusedError:
            if monotonic() > end:
                raise
            sleep(.05)


def check_cli_output(cli, tmp):
    """Run against the installed snapshot, before any build in the new project."""
    env = dict(os.environ, TERM="xterm-256color", NO_COLOR="")
    ansi = re.compile(rb"\x1b\[[0-9;]*m")

    def capture(*args, tty=None, code=0, **settings):
        # Only one stream goes to a terminal. The other must stay plain.
        streams = dict(stdout=sp.PIPE, stderr=sp.PIPE)
        if tty and not WIN:
            master, slave = os.openpty()
            streams[tty] = slave
        try:
            p = sp.run([cli, *args], env={**env, **settings}, timeout=120, **streams)
            out = [p.stdout, p.stderr]
            if tty and not WIN:
                import select
                data = bytearray()
                while select.select([master], [], [], 0)[0]:
                    data.extend(os.read(master, 4096))
                out[tty == "stderr"] = bytes(data).replace(b"\r\n", b"\n")
        finally:
            if tty and not WIN:
                os.close(slave)
                os.close(master)
        for stream, data in zip(streams, out):
            if stream != tty or WIN or settings:
                assert b"\x1b" not in data, (args, data)
        assert p.returncode == code, (args, out)
        return out

    def styled(args, stream, token, code=0):
        pair = capture(*args, tty=stream, code=code)
        if not WIN:
            assert token in pair[stream == "stderr"], (args, pair)
        return [ansi.sub(b"", data) for data in pair]

    for cmd in ("", "help", "new", "g", "g module", "generate", "dev", "test", "build"):
        args = [*cmd.split(), "--help"]
        plain = capture(*args)
        assert b"Usage:" in plain[0] and not plain[1]
        example = {"": "g module users", "help": "help g module", "new": "new nestix-app",
                   "g": "g module users", "g module": "g module users"}.get(cmd, cmd)
        assert f"Examples:\n  nestix {example}\n".encode() in plain[0]
        if not cmd:
            assert b"Quick Start:\n  nestix new nestix-app\n  cd nestix-app\n  nestix dev\n" in plain[0]
        assert styled(args, "stdout", b"\x1b[1mUsage:") == plain
    for settings in (dict(NO_COLOR="1"), dict(TERM="dumb")):
        assert capture("--help", tty="stdout", **settings) == capture("--help")
        assert capture("new", "../bad", tty="stderr", code=1, **settings) == capture("new", "../bad", code=1)
    assert capture("--version", tty="stdout") == capture("--version")
    assert capture("new", "../bad", tty="stdout", code=1) == capture("new", "../bad", code=1)

    os.chdir(tmp)
    try:
        project = Path("nestix-app")
        result = styled(["new", str(project)], "stdout", b"\x1b[32mCreated")
        assert result[0].startswith(b"Resolving dependencies (go mod tidy)...\nCreated nestix-app\n")
        assert b"Next steps:\n  cd nestix-app\n  nestix dev\n" in result[0]
        assert b"404" in result[0] and b"nestix g module users" in result[0]
        for name, suggestion in (("../bad", "nestix-app"), ("nestix-app", "nestix-app-2")):
            out, err = capture("new", name, code=1)
            assert not out and f"Try: nestix new {suggestion}\n".encode() in err
        os.chdir(project)
        assert Path("go.mod").read_text().splitlines()[0] == "module nestix-app"
        main = Path("main.go")
        assert main.read_text().startswith("package main")
        assert not Path("bin").exists() and not Path(".nestix").exists()
        with socket.socket() as sock:
            sock.bind((HOST, 0))
            port = sock.getsockname()[1]
        main.write_text(main.read_text().replace(":8080", f"{HOST}:{port}"))
        with server(port, cli, "dev") as (expect, _):
            expect("[Modules] AppModule")
            expect("0 routes · Create your first module: nestix g module users")
            assert "1 module · 0 routes" in expect(f"[Ready] http://{HOST}:{port}")
            conn = HTTPConnection(HOST, port, timeout=5)
            try:
                conn.request("GET", "/")
                assert conn.getresponse().status == 404  # Empty application.
            finally:
                conn.close()
            expect("[HTTP] GET <unmatched> 404 ")
        args = ["g", "module", "my-api"]
        assert styled(args, "stderr", b"\x1b[31mnestix:", 1) == capture(*args, code=1)
        assert b"Try: nestix g module users\n" in capture(*args, code=1)[1]
        guide = styled(["g", "module", "users"], "stdout", b"\x1b[32mCreated")[0]
        assert b'app.module.go' in guide and b'import "nestix-app/internal/users"' in guide
        assert b"Add users.Module to AppModule.Imports" in guide
        out, err = capture("g", "module", "users", code=1)
        assert not out and b"Try: nestix g module users2\n" in err
        for command, stream in (("generate", "stdout"), ("test", "stderr"), ("build", "stderr")):
            pair = styled([command], stream, b"\x1b[32mSuccess:")
            assert pair[stream == "stderr"] == f"Success: nestix {command}\n".encode()
        assert Path("bin", "nestix-app" + EXE).is_file()

        # A single command emits success and a source warning on different streams.
        module = Path("app.module.go")
        module.write_text(module.read_text().replace("nestix.Module{}", "nestix.Module{Providers: []any{Lost{}}}"))
        Path("lost.go").write_text("""package main
import "context"
// @Controller /lost
type Lost struct{}
// @GET /route
func (*Lost) Get(context.Context, struct{}) (string,error) { return "",nil }
""")
        plain = capture("generate")
        assert re.search(rb"app\.module\.go:\d+:\d+: warning: Lost", plain[1]), plain
        assert styled(["generate"], "stdout", b"\x1b[32mSuccess:") == plain
        assert styled(["generate"], "stderr", b"\x1b[33mwarning:") == plain

        # Import hints follow go.mod even if the directory still has its original name.
        run("go", "mod", "edit", "-module=example.com/team/shop")
        guide, _ = capture("g", "module", "orders")
        assert b'import "example.com/team/shop/internal/orders"' in guide
        assert b"Add orders.Module to AppModule.Imports" in guide
    finally:
        os.chdir(tmp / "shop")
    print("Hyphenated project, direct dev, help and CLI stream checks passed", flush=True)


def check_layout(cli, port):
    config = Path("nestix.yaml")
    pin = config.read_text().rstrip()
    out = Path(".nestix/generated")
    spec = out / "overlay.json"

    def select(layout):
        config.write_text(f"{pin}\ngenerate:\n  layout: {layout}\n")

    def verify(layout):
        files = json.loads(spec.read_text())["Replace"]
        if layout == "single":
            assert files == {"zz_nestix_generated.go": ".nestix/generated/assembly.go"}
            assert not list(out.glob("node-*.go"))
        else:
            assert len(files) == 2 and not (out / "assembly.go").exists()
            assert set(map(Path, files.values())) == set(out.glob("node-*.go"))
        http(port)

    select("modular")
    run(cli, "generate")
    run(cli, "test")
    run(cli, "build")
    with server(port, "go", "run", "."):
        check_http(port)
    with server(port, cli, "dev") as (expect, _):
        expect("[Ready]")
        verify("modular")
        baseline = spec.read_bytes()
        select("unknown")
        expect("generate.layout")
        expect("Watching for file changes.")
        assert baseline == spec.read_bytes()
        verify("modular")
        for layout in ("single", "modular"):
            select(layout)
            expect("[Ready]")
            verify(layout)
    config.write_text(pin + "\n")
    run(cli, "generate")


def check(tmp, skip_debug, cycles=0, layout_only=False):
    cli = create(tmp)
    if not layout_only:
        check_cli_output(cli, tmp)
    port, main, original = prepare_shop(cli)
    check_layout(cli, port)
    if layout_only:
        return
    controller = Path("internal/users/controller.go")
    src = controller.read_text()
    shim = tmp / "trace" / ("go" + EXE)
    shim.parent.mkdir()
    run("go", "build", "-o", str(shim), str(ROOT / "scripts/testdata/go.go"))
    trace_application()
    for mode in ("fsnotify", "poll"):
        check_dev(cli, port, main, original, controller, src, shim, mode, cycles)
        main.write_text(original)
        controller.write_text(src)
    Path("trace_process.go").unlink()
    run(cli, "test")
    run(cli, "build")
    # Exercise both the deployed binary and the CLI handoff.
    for args in ((str(Path("bin", "shop" + EXE).resolve()),), ("go", "run", ".")):
        with server(port, *args):
            check_http(port)
    if skip_debug:
        print("Delve skipped by request")
        return
    debug = str(tmp / ("debug" + EXE))
    # TestGet invokes the real handler without a second HTTP client under Delve.
    run("go", "test", "-c", "-gcflags=all=-N -l", "-o", debug, "./internal/users")
    commands = tmp / "break.txt"
    commands.write_text("break shop/internal/users.(*Controller).Get\ncontinue\nexit\n")
    result = sp.run(["dlv", "exec", debug, "--allow-non-terminal-interactive", "--init=" + str(commands)],
                    input="", text=True, stdout=sp.PIPE, stderr=sp.STDOUT, timeout=45)
    print(result.stdout)
    if result.returncode or not re.search(r"> .*Controller.*\.Get.*controller.go:", result.stdout):
        raise RuntimeError("controller breakpoint missed")


def check_dev(cli, port, main, original, controller, src, shim, mode, cycles):
    trace = shim.parent / (mode + ".jsonl")
    loads = shim.parent / (mode + ".loads")
    env = dict(os.environ, GOFLAGS="", LOAD_TRACE=str(loads), REAL_GO=shutil.which("go"), BUILD_TRACE=str(trace),
               PATH=str(shim.parent) + os.pathsep + os.environ["PATH"])
    flags = ["--watch=poll"] if mode == "poll" else []
    builds = 0
    pid = None

    def built(*, retry=False):
        nonlocal builds
        calls = trace.read_text(encoding="utf-8").splitlines()[builds:]
        # A rejected incremental validation gets one full analysis and
        # rebuild with a fresh staging overlay for the same candidate.
        count = 2 if retry else 1
        if len(calls) != count:
            raise RuntimeError(f"{mode}: expected {count} builds after {builds}, got {calls}")
        outputs, overlays = set(), set()
        for line in calls:
            cmd = json.loads(line)
            if cmd[-1] != "." or "-o" not in cmd:
                raise RuntimeError(cmd)
            outputs.add(Path(cmd[cmd.index("-o") + 1]))
            overlays.update(arg for arg in cmd if arg.startswith("-overlay="))
            builds += 1
            print(f"{mode} build #{builds}: {cmd}", flush=True)
        if len(outputs) != 1 or len(overlays) != count:
            raise RuntimeError(calls)
        return outputs.pop()

    def serving(recovered=False):
        nonlocal pid
        line = expect("[Ready]")
        state = "Recovered " if recovered else ("Restarted " if pid else "")
        if not re.fullmatch(r"\[\d{2}:\d{2}:\d{2}\] " + re.escape(
                f"[Ready] {state}http://{HOST}:{port} · ") +
                r"(?:\d+ modules? · \d+ routes? · )?[\d.]+(?:ms|s|m[\d.]+s)", line.rstrip()):
            raise RuntimeError(line)
        output = built()
        if pid:
            check_reaped(pid)
        pid = application_pid(output)
        return output

    def failure(diagnostic, previous=None, stage="Compilation"):
        line = expect(diagnostic)
        if "exit status" in line:
            raise RuntimeError(line)
        if diagnostic == "missing function body" and not re.search(r"main\.go:\d+:\d+:", line):
            raise RuntimeError(f"missing compiler location: {line}")
        expect(stage + " failed.")
        state = expect(("still running.", "not listening."))
        if previous:
            if "Previous application is still running." not in state or application_pid(previous) != pid:
                raise RuntimeError(state)
        else:
            with socket.socket() as probe:
                if "Application is not listening." not in state or probe.connect_ex((HOST, port)) == 0:
                    raise RuntimeError(state)
        expect("Watching for file changes.")

    broken = original + "\nfunc missingBody()\n"
    start = monotonic()
    with server(port, cli, "dev", "--ready-timeout=5s", *flags, env=env) as (expect, supervisor):
        expect(f"[Dev] Compiling · watch {mode}")
        live = serving()
        dev_dir = live.parent
        http(port)
        expect("[HTTP] GET /api/users/:id 200 ")
        print(f"dev first HTTP {(monotonic()-start):.3f}s", flush=True)
        if WIN:
            run("powershell.exe", "-NoProfile", "-Command",
                f"Get-Process -Id {pid},{supervisor.pid} | Select-Object Id,WorkingSet64,CPU")
        else:
            run("ps", "-o", "pid,rss,%cpu,comm", "-p", pid + "," + str(supervisor.pid))
        # A failed worker must preserve both the last assembly and live PID.
        assembly = Path(".nestix/generated/assembly.go")
        valid = assembly.read_bytes()
        config = Path("nestix.yaml")
        pin = config.read_bytes()
        config.write_text("cliVersion: v0.0.0-incompatible\n")
        failure("version mismatch:", live)
        http(port)
        if assembly.read_bytes() != valid:
            raise RuntimeError("version mismatch replaced assembly")
        config.write_bytes(pin)
        live = serving(recovered=True)
        http(port)
        # The declaration passes type analysis but the Go compiler requires a body.
        main.write_text(broken)
        failure("missing function body", live)
        built(retry=True)
        http(port)
        if assembly.read_bytes() != valid:
            raise RuntimeError("failed build replaced assembly")
        main.write_text(original)
        serving(recovered=True)
        http(port)
        for route in ("members", "users", "clients"):
            start = monotonic()
            controller.write_text(src.replace("@Controller /users", "@Controller /" + route))
            serving()
            http(port, route)
            print(f"dev reload HTTP {(monotonic()-start):.3f}s", flush=True)

        # Atomic editor saves in the same directory. Observe package loads
        # independently of the live PID and the HTTP response.
        def save(source):
            loads.unlink(missing_ok=True)
            temp = controller.with_suffix(".tmp")
            temp.write_text(source)
            temp.replace(controller)

        baseline = controller.read_text()
        for cycle in range(1, cycles + 1):
            if not loads.exists():
                raise RuntimeError("missing package load trace from startup or recovery")
            route = f"users{cycle}"
            changed = (src.replace("@Controller /users", "@Controller /" + route)
                       .replace('uri:"id"', 'uri:"id" json:"id"')
                       .replace("Service *Service", "Lookup *Service").replace("c.Service", "c.Lookup"))
            save(changed)
            live = serving()
            http(port, route)
            if loads.exists():
                raise RuntimeError("route/DTO/injection edit fell back to full analysis")
            value = f"edit{cycle}"
            edited = changed.replace("return u, err", 'return User{ID: "' + value + '" + u.ID}, err')
            save(edited)
            live = serving()
            http(port, route, value=value + "u1")
            if loads.exists():
                raise RuntimeError("method edit fell back to full analysis")
            valid = assembly.read_bytes()
            save(edited + "\nvar _ MissingType\n")
            failure("undefined: MissingType", live)
            http(port, route, value=value + "u1")
            if assembly.read_bytes() != valid:
                raise RuntimeError("invalid edit replaced assembly")
            save(baseline)
            live = serving(recovered=True)
            http(port, "clients")
            if not loads.exists():
                raise RuntimeError("recovery reused an invalid snapshot")
            print(f"{mode} cycle {cycle} recovered, supervisor {supervisor.pid}, child {pid}", flush=True)

        def reject(source, diagnostic):
            nonlocal pid
            main.write_text(source)
            failure(diagnostic, stage="Application startup")
            if pid:
                check_reaped(pid)
                pid = None
            built()

        with socket.socket() as occupied:
            occupied.bind((HOST, 0))
            occupied.listen()
            conflict = f"{HOST}:{occupied.getsockname()[1]}"
            Path(".process").unlink()
            reject(original.replace(f"{HOST}:{port}", conflict), "listen tcp " + conflict)
            # init ran even though Listen failed. Check the rejected child too.
            check_reaped(recorded_pid())
            with socket.create_connection(occupied.getsockname(), timeout=5) as client:
                occupied.settimeout(5)
                conn, peer = occupied.accept()
                with conn:
                    if peer != client.getsockname():
                        raise RuntimeError("occupied listener changed")
        main.write_text(original)
        serving(recovered=True)
        http(port, "clients")
        print(f"{mode}: bind conflict {conflict} recovered", flush=True)
        reject(original.replace("func main() {", 'func main() { panic("startup fault")'), "before listening")
        reject(original.replace('"log"', '"log"; "time"').replace(
            "func main() {", "func main() { time.Sleep(time.Minute)"), "timed out")
        start = monotonic()
        main.write_text(original.replace('"/api"', '"/repaired"'))
        serving(recovered=True)
        http(port, "clients", "repaired")
        print(f"dev recovery HTTP {(monotonic()-start):.3f}s", flush=True)
    check_reaped(pid)
    if dev_dir.exists() or list(Path(".nestix").glob("stage-*")):
        raise RuntimeError("dev left temporary files")

    # Exercise a failed first build separately to preserve startup timing.
    pid = None
    controller.write_text(src)
    main.write_text(broken)
    with server(port, cli, "dev", "--ready-timeout=5s", *flags, env=env) as (expect, _):
        expect(f"[Dev] Compiling · watch {mode}")
        failure("missing function body")
        dev_dir = built().parent
        main.write_text(original)
        serving(recovered=True)
        http(port)
        # An exited child must not count as a fallback on the next failure.
        if WIN:
            run("taskkill", "/F", "/PID", pid)
        else:
            os.kill(int(pid), signal.SIGKILL)
        expect("Application exited:")
        check_reaped(pid)
        pid = None
        main.write_text(broken)
        failure("missing function body")
        built(retry=True)
        main.write_text(original)
        serving(recovered=True)
        http(port)
        # Start an edit, then replace it repeatedly while compilation is active.
        # The canceled worker may or may not reach go build.
        save(src.replace("@Controller /users", "@Controller /draft"))
        expect("File changed. Recompiling...")
        for n in range(12):
            save(src.replace("@Controller /users", f"@Controller /save{n}"))
        line = expect(("Discarding result.", "[Ready]", "failed."))
        if "Discarding result." not in line:
            raise RuntimeError(f"stale revision published or failed: {line}")
        line = expect(("[Ready]", "failed."))
        if "[Ready] Restarted " not in line:
            raise RuntimeError(line)
        check_reaped(pid)
        calls = trace.read_text(encoding="utf-8").splitlines()
        if len(calls) <= builds:
            raise RuntimeError("missing final build")
        builds = len(calls)
        final = json.loads(calls[-1])
        pid = application_pid(Path(final[final.index("-o") + 1]))
        http(port, "save11")
        print(f"{mode}: final save11 served after discarding draft", flush=True)
    check_reaped(pid)
    if dev_dir.exists() or list(Path(".nestix").glob("stage-*")):
        raise RuntimeError("dev left temporary files")
    print(f"{mode}: {builds} builds, child {pid} reaped, temporary files removed", flush=True)


if __name__ == "__main__":
    print(platform.platform(), platform.machine())
    run("go", "version")
    parser = argparse.ArgumentParser()
    parser.add_argument("--create", type=Path, help="keep an initial shop in a new external directory")
    parser.add_argument("--skip-debug", action="store_true", help="omit Delve in restricted containers")
    parser.add_argument("--layout-only", action="store_true")
    parser.add_argument("--cycles", type=int, default=0, help="atomic edit/error/recovery cycles per watcher")
    args = parser.parse_args()
    if args.cycles < 0:
        parser.error("--cycles must be non-negative")
    if args.create:
        dest = args.create.resolve()
        if not args.create.is_absolute() or ROOT in dest.parents or args.create.is_symlink():
            parser.error("use a new absolute directory outside the repository")
        dest.mkdir(mode=0o700)
        create(dest)
        print("Created", dest / "shop")
        raise SystemExit(0)
    if WIN:
        import ctypes
        kernel = ctypes.windll.kernel32
        if not kernel.GetConsoleCP() and not kernel.AllocConsole():
            raise ctypes.WinError()
    cwd = Path.cwd()
    with tempfile.TemporaryDirectory(prefix="nestix platform ") as root:
        try:
            check(Path(root).resolve(), args.skip_debug, args.cycles, args.layout_only)
        finally:
            os.chdir(cwd)
