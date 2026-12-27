"""Run against a disposable, newly installed shop from shop.sh."""
from http.client import HTTPConnection
from pathlib import Path
import os
import shutil
import signal
import socket
import subprocess as sp
import sys

tmp = Path(sys.argv[1]).resolve()
if not __debug__ or not Path.cwd().samefile(tmp / "shop"):
    raise RuntimeError("run from shop.sh with assertions enabled")
os.chdir(shutil.copytree(tmp / "shop", tmp / "logging"))
with socket.socket() as sock:
    sock.bind(("127.0.0.1", 0))
    port = sock.getsockname()[1]
main = Path("main.go")
main.write_text(main.read_text().replace(":8080", f"127.0.0.1:{port}").replace(
    "func main() {", '''import "github.com/gin-gonic/gin"
func main() {
    println("[GIN-debug] application output")
    println("gin-mode", gin.Mode(), gin.IsDebugging())'''))
sp.run(["go", "mod", "tidy"], check=True, timeout=60)
controller = Path("internal/users/controller.go")
controller.write_text(controller.read_text().replace("u, err := c.Service", '''
    if in.ID == "private-error" { panic("private-panic") }
    u, err := c.Service'''))
env = dict(os.environ, NO_COLOR="1")
env.pop("GIN_MODE", None)


def request(path, code):
    conn = HTTPConnection("127.0.0.1", port, timeout=5)
    try:
        conn.request("GET", path + "?key=private-query", "private-body",
                     {"Authorization": "private-header"})
        response = conn.getresponse()
        response.read()
        assert response.status == code, response.status
    finally:
        conn.close()


def timeout(*_):
    raise TimeoutError("application log timeout")


signal.signal(signal.SIGALRM, timeout)
for mode in ("default", "debug", "release", "test", "standalone"):
    cmd = ["nestix", "dev"]
    if mode == "standalone":
        sp.run(["nestix", "build"], check=True, timeout=60)
        binary, = Path("bin").iterdir()
        cmd = [binary]
    with sp.Popen(cmd, stdout=sp.PIPE, stderr=sp.STDOUT, text=True,
                  env=env if mode in ("default", "standalone") else dict(env, GIN_MODE=mode)) as proc:
        lines = []

        def expect(token):
            for line in proc.stdout:
                print(line, end="", flush=True)
                lines.append(line)
                if token in line:
                    return
            raise RuntimeError(token)

        signal.alarm(90)
        try:
            if mode == "standalone":
                # Gin prints registrations before listening. Retry only refused connections.
                sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "scripts"))
                from platform_check import check_http
                check_http(port)
            else:
                expect("[Ready]")
                for path, template, code in [
                    ("/api/users/u1", "/api/users/:id", 200),
                    ("/api/users/private-id", "/api/users/:id", 404),
                    ("/private-path", "<unmatched>", 404),
                    ("/api/users/private-error", "/api/users/:id", 500),
                ]:
                    request(path, code)
                    expect(f"[HTTP] GET {template} {code} ")
                if mode == "default":
                    request("/api/users/private-id/", 301)
                    expect("[HTTP] GET <unmatched> 301 ")
                    # Ordinary hot reload must preserve debug semantics and privacy.
                    controller.write_text(controller.read_text() + "\n// reload\n")
                    expect("[Ready] Restarted")
                    request("/api/users/private-id/", 301)
                    expect("[HTTP] GET <unmatched> 301 ")
                    # A failed route must not replace the last successful inventory.
                    source = controller.read_text()
                    controller.write_text(source + """
// @GET /:id
func (c *Controller) Duplicate(ctx context.Context, in getInput) (User, error) {
    return c.Get(ctx, in)
}
""")
                    expect("conflicts with")
                    expect("Previous application is still running.")
                    controller.write_text(source)
                    expect("[Ready] Recovered")
                    assert sum("[Ready]" in line for line in lines) == 3
                    assert sum("[Routes]" in line for line in lines) == 6
                    # Removing both imports clears the complete route list.
                    module = Path("app.module.go")
                    before = module.read_text()
                    module.write_text('package main\nimport "github.com/1111mp/nestix"\nvar AppModule = nestix.Module{}\n')
                    expect("[Routes] 0 routes · Create your first module: nestix g module users")
                    expect("1 module · 0 routes")
                    module.write_text(before)
                    for name in ("AppModule", "users.Module", "auth.Module", "orders.Module"):
                        expect("[Modules] " + name + "\n")
                    expect("4 modules · 6 routes")
        finally:
            signal.alarm(0)
            proc.send_signal(signal.SIGINT)
            proc.wait(timeout=25)
            lines.extend(proc.stdout)
        text = "".join(lines)
        assert proc.returncode == 0 and "\x1b" not in text and "private-" not in text, text
        assert "[GIN-debug] application output\n" in text
        actual = mode if mode in ("release", "test") else "debug"
        marker = f"gin-mode {actual} {str(actual == 'debug').lower()}"
        assert text.count(marker) == text.count("[GIN-debug] application output"), text
        native = mode in ("debug", "standalone")
        assert ('Running in "debug" mode' in text) == native, text
        assert ("internal/adapter/gin.register" in text) == native, text
        assert text.count("[HTTP]") == {"default": 6, "standalone": 0}.get(mode, 4), text
        if mode == "standalone":
            assert "[Ready]" not in text
        print(mode, "access and application logs passed", flush=True)
