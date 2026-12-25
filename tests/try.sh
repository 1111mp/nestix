#!/bin/sh
# Verify an unpublished installation after the creating shell has exited.
set -eu
cd "$(dirname "$0")/.."
repo=$PWD
scratch=$(mktemp -d "${TMPDIR:-/tmp}/ginapp-try.XXXXXXXX")
trap 'chmod -R u+w "$scratch"; rm -rf "$scratch"' EXIT
export TRY_DIR="$scratch/local preview"
make try TRY_DIR="$TRY_DIR"
(
    cd "$TRY_DIR/shop"
    . ../activate
    test "$(command -v ginapp)" = "$(cd .. && pwd -P)/tools/ginapp"
    test "$(go env GOWORK)" = off
    test "$(go list -m -f '{{if .Replace}}replace{{end}}' github.com/1111mp/gin-app)" = ""
    cp app.module.go "$scratch/before"
    ginapp g module users
    cmp app.module.go "$scratch/before"
    awk '/^~~~go$/ {show=1; next} /^~~~$/ {show=0} show' "$repo/docs/guides/getting-started.md" >app.module.go
    gofmt -w app.module.go
    cp app.module.go "$scratch/edited"
)
if make try TRY_DIR="$TRY_DIR" >"$scratch/repeat.log" 2>&1; then
    echo 'overwrote existing preview' >&2
    exit 1
fi
grep -F 'already exists. Nothing changed.' "$scratch/repeat.log"
cd "$TRY_DIR/shop"
cmp app.module.go "$scratch/edited"
. ../activate
# Each new process binds its own ephemeral port. Probe the reported address.
sed 's/":8080"/"127.0.0.1:0"/' main.go >"$scratch/main.go"
mv "$scratch/main.go" main.go
python3 - "$repo/docs/guides/getting-started.md" <<'PYTHON'
from http.client import HTTPConnection
from pathlib import Path
import signal
import subprocess
import sys

guide = Path(sys.argv[1]).read_text(encoding="utf-8")
# Exercise the complete self.go snippet exactly as published.
example, = (block.split("\n```", 1)[0] for block in guide.split("```go\n")[1:]
            if block.startswith("package users\n"))

controller = Path("internal/users/controller.go")
original = controller.read_text()
with subprocess.Popen(["ginapp", "dev"], stdout=subprocess.PIPE,
                      stderr=subprocess.STDOUT, text=True) as proc:

    def timeout(*_):
        raise TimeoutError("ginapp dev did not become ready")

    signal.signal(signal.SIGALRM, timeout)
    try:
        cases = (("users", "/u1"), ("members", "/u1"), ("users", "/u1"), ("users", "/self"))
        for index, (route, suffix) in enumerate(cases):
            signal.alarm(60)
            for line in proc.stdout:
                print(line, end="")
                if "Application running at " in line:
                    addr = line.split("http://")[1].strip()
                    host, port = addr.rsplit(":", 1)
                    if host != "127.0.0.1" or not 0 < int(port) <= 65535:
                        raise AssertionError(addr)
                    break
            else:
                raise RuntimeError("ginapp dev exited early")
            signal.alarm(0)
            for path in ("users", "members"):
                conn = HTTPConnection(addr, timeout=3)
                conn.request("GET", "/api/" + path + suffix)
                response = conn.getresponse()
                body = response.read()
                conn.close()
                print(path + suffix, response.status, body)
                if response.status != (200 if path == route else 404) or (
                        path == route and body != b'{"id":"u1"}'):
                    raise AssertionError(path)
            if index == 0:
                controller.write_text(original.replace("@Controller /users", "@Controller /members"))
            elif index == 1:
                controller.write_text(original)
            elif index == 2:
                Path("internal/users/self.go").write_text(example)
    finally:
        signal.alarm(0)
        proc.send_signal(signal.SIGINT)
        proc.wait(timeout=25)
    if proc.returncode:
        raise RuntimeError(proc.returncode)
PYTHON
ginapp test
ginapp build
test -x bin/shop
