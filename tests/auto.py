"""Exercise explicit order types alongside the legacy hand-written users module."""
from pathlib import Path
import os
import socket
import sys

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "scripts"))
from platform_check import HOST, http, run, server, trace_application, application_pid, check_reaped

if not __debug__ or not Path.cwd().samefile(Path(sys.argv[1]) / "auto"):
    raise RuntimeError("run from shop.sh with assertions enabled")

# The users module still constructs a private service by hand.
orders = Path("internal/orders")
module = orders / "module.go"
registration = "Controllers: []any{NewController}"
assert registration in module.read_text() and "@Discover" not in module.read_text()
module.write_text(module.read_text().replace(registration,
    "Providers: []any{Service{}}, Controllers: []any{Controller{}}"))
controller = orders / "controller.go"
valid = '''package orders

import (
    "context"
    "shop.test/store/internal/users"
)

type Service struct {
    Users users.Lookup `inject:""`
    Again users.Lookup `inject:""`
    Last users.Lookup
    count int
}

// @Controller /orders
type Controller struct {
    Service *Service `inject:""`
    Same *Service `inject:""`
}

type getInput struct{ ID string `uri:"id"` }

// @GET /:id
func (c *Controller) Get(ctx context.Context, in getInput) (users.User, error) {
    s := c.Service
    if s != c.Same || s.Users != s.Again || s.Last != nil || s.count != 0 {
        panic("identity or zero-value violation")
    }
    return s.Users.Get(ctx, in.ID)
}
'''
controller.write_text(valid)
unit = orders / "controller_test.go"
setup = "c := NewController(users.NewService())"
assert setup in unit.read_text()
unit.write_text(unit.read_text().replace(setup, """
    u := users.NewService()
    s := &Service{Users: u, Again: u}
    c := &Controller{Service: s, Same: s}"""))
main = Path("main.go")
with socket.socket() as sock:
    sock.bind((HOST, 0))
    port = sock.getsockname()[1]
main.write_text(main.read_text().replace(":8080", f"{HOST}:{port}"))
os.environ["GIN_MODE"] = "release"
run("ginapp", "test")
assembly = Path(".ginapp/generated/assembly.go")
snapshot = assembly.read_bytes()
run("ginapp", "build")
assert assembly.read_bytes() == snapshot
trace_application()
for flags in ([], ["--watch=poll"]):
    with server(port, "ginapp", "dev", *flags) as (expect, proc):
        expect("Application running at")
        pid = application_pid()
        http(port, "orders")
        controller.write_text(valid.replace("count int", 'count int; Missing string `inject:""`'))
        line = expect("missing provider")
        assert "Service.Missing" in line and "controller.go:" in line, line
        expect("Previous application is still running.")
        assert application_pid() == pid
        assert assembly.read_bytes() == snapshot
        http(port, "orders")
        controller.write_text(valid)
        expect("Application recovered at")
        check_reaped(pid)
        pid = application_pid()
        http(port, "orders")
        assert assembly.read_bytes() == snapshot
        print("auto HTTP 200, shared instances, zero values, failed reload retained PID and assembly, recovered", flush=True)
    check_reaped(pid)
