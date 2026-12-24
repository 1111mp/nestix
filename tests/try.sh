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
    awk '/^~~~go$/ {show=1; next} /^~~~$/ {show=0} show' "$repo/docs/getting-started.md" >app.module.go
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
# An ephemeral loopback port must stay stable across generations.
sed 's/":8080"/"127.0.0.1:0"/' main.go >"$scratch/main.go"
mv "$scratch/main.go" main.go
python3 - <<'PYTHON'
from http.client import HTTPConnection
from pathlib import Path
import signal
import subprocess

controller = Path("internal/users/controller.go")
original = controller.read_text()
with subprocess.Popen(["ginapp", "dev"], stdout=subprocess.PIPE,
                      stderr=subprocess.STDOUT, text=True) as proc:
    first_addr = None

    def timeout(*_):
        raise TimeoutError("ginapp dev did not become ready")

    signal.signal(signal.SIGALRM, timeout)
    try:
        for index, route in enumerate(("users", "members", "users")):
            signal.alarm(60)
            for line in proc.stdout:
                print(line, end="")
                if "dev: serving " in line:
                    addr = line.split("addr=")[1].strip()
                    if first_addr is None:
                        first_addr = addr
                    elif first_addr != addr:
                        raise AssertionError((first_addr, addr))
                    break
            else:
                raise RuntimeError("ginapp dev exited early")
            signal.alarm(0)
            for path in ("users", "members"):
                conn = HTTPConnection(addr, timeout=3)
                conn.request("GET", "/api/" + path + "/u1")
                response = conn.getresponse()
                body = response.read()
                conn.close()
                print(path, response.status, body)
                if response.status != (200 if path == route else 404) or (
                        path == route and body != b'{"id":"u1"}'):
                    raise AssertionError(path)
            if index == 0:
                controller.write_text(original.replace("@Controller /users", "@Controller /members"))
            elif index == 1:
                controller.write_text(original)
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
