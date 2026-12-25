"""Expand disposable shop copies to exercise all three A08 wiring styles."""
from http.client import HTTPConnection
from pathlib import Path
from time import monotonic, sleep
import json
import os
import shutil
import socket
import sys

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "scripts"))
from platform_check import HOST, run, server


def edit(path, before, after):
    text = path.read_text()
    assert text.count(before) == 1, (path, before)
    path.write_text(text.replace(before, after))


def prepare(style, port):
    edit(Path("main.go"), ":8080", f"{HOST}:{port}")
    # Clone the matching users implementation, including its tests and registration style.
    users = Path("internal/users")
    products = Path("internal/products")
    products.mkdir()
    for file in users.glob("*.go"):
        text = file.read_text().replace("User", "Product").replace("USER", "PRODUCT")
        (products / file.name).write_text(text.replace("user", "product").replace("u1", "p1"))
    orders = Path("internal/orders")
    for file in (Path("app.module.go"), orders / "module.go"):
        edit(file, '"shop.test/store/internal/users"',
             '"shop.test/store/internal/users"\n "shop.test/store/internal/products"')
        edit(file, "users.Module", "users.Module, products.Module")
    if style == "explicit":
        for folder in (users, products, orders):
            registration = "Controllers: []any{Controller{}},"
            if folder != orders:
                registration += "Providers: []any{Service{}},"
                edit(folder / "service.go", "// @Provider\n", "")
            edit(folder / "module.go", "// @Discover\nvar Module = ginapp.Module{",
                 "var Module = ginapp.Module{\n" + registration)
    controller = orders / "controller.go"
    edit(controller, '"context"', '''"context"
    "shop.test/store/internal/products"''')
    unit = orders / "controller_test.go"
    if style == "legacy":
        edit(controller, "svc users.Lookup", "svc users.Lookup; Products products.Lookup")
        edit(controller, "s users.Lookup)", "s users.Lookup, p products.Lookup)")
        edit(controller, "svc: s", "svc: s, Products: p")
        edit(unit, "NewController(users.NewService())",
             "NewController(users.NewService(), products.NewService())")
        dep = "svc"
    else:
        dep = "Users"
        edit(controller, "type Controller struct {", "type Controller struct {\n Last products.Lookup")
        # Compare generated constructors across a one-field-only change.
        run("ginapp", "generate")
        assembly = Path(".ginapp/generated/assembly.go")
        assert "Products:" not in assembly.read_text()
        edit(controller, " Last products.Lookup", ' Products products.Lookup `inject:""`\n Last products.Lookup')
        run("ginapp", "generate")
        assert "Products:" in assembly.read_text() and "Last:" not in assembly.read_text()
    # Exercise the new field in the live binary. Keep the original direct Go unit test.
    edit(controller, '"context"', '"context"; "errors"; "github.com/1111mp/gin-app/route"')
    edit(controller, f"return c.{dep}.Get(ctx, in.ID)", f"""
    u, err := c.{dep}.Get(ctx, in.ID)
    if errors.Is(err, users.ErrNotFound) {{
        return u, &route.Error{{Status: 404, Code: "ORDER_NOT_FOUND"}}
    }}
    return u, err""")
    if style != "legacy":
        edit(controller, "return u, err", '''if c.Last != nil { panic("untagged field injected") }
    return u, err''')
    edit(controller, "return u, err", '''if err == nil {
        p, e := c.Products.Get(ctx, "p1")
        if e != nil || p.ID != "p1" { panic("product injection failed") }
    }
    return u, err''')
    edit(unit, '"context"', '"context"; "shop.test/store/internal/products"')
    if style != "legacy":
        edit(unit, "Users: &users.Service{}", "Users: &users.Service{}, Products: &products.Service{}")
    run("gofmt", "-w", "internal", "app.module.go")


def probe(port, proc, route, key, status, expected):
    deadline = monotonic() + 10
    while True:
        conn = HTTPConnection(HOST, port, timeout=3)
        try:
            conn.request("GET", f"/api/{route}/{key}")
            res = conn.getresponse()
            body = res.read()
            assert res.status == status and json.loads(body) == expected, (route, res.status, body)
            return
        except ConnectionRefusedError:
            if proc.poll() is not None or monotonic() >= deadline:
                raise
            sleep(.03)
        finally:
            conn.close()


def generated():
    return {p.name: p.read_bytes() for p in Path(".ginapp/generated").iterdir()}


def check(tmp, style):
    source = tmp / ("legacy" if style == "legacy" else "shop")
    project = tmp / "a08" / style / "shop"
    project.mkdir(parents=True)
    for name in ("main.go", "app.module.go", "go.mod", "go.sum", "ginapp.yaml"):
        shutil.copy(source / name, project)
    shutil.copytree(source / "internal", project / "internal")
    os.chdir(project)
    with socket.socket() as sock:
        sock.bind((HOST, 0))
        port = sock.getsockname()[1]
    prepare(style, port)
    run("ginapp", "test")
    snapshot = generated()
    run("ginapp", "build")
    assert generated() == snapshot
    run("ginapp", "generate")
    assert generated() == snapshot
    isolated = project.parent / "isolated"
    isolated.mkdir()
    binary = shutil.copy("bin/shop", isolated)
    os.chdir(isolated)
    with server(port, str(binary), env={"PATH": "/nonexistent", "GIN_MODE": "release"}) as (_, proc):
        for route, key in (("users", "u1"), ("products", "p1"), ("orders", "u1")):
            probe(port, proc, route, key, 200, {"id": key})
            probe(port, proc, route, "missing", 404, {"code": route[:-1].upper() + "_NOT_FOUND"})
            print(style, route, "200/404", flush=True)


if __name__ == "__main__":
    root = Path(sys.argv[1]).resolve()
    if not __debug__ or not Path.cwd().samefile(root / "shop"):
        raise RuntimeError("run from shop.sh with assertions enabled")
    for mode in ("legacy", "explicit", "discovery"):
        check(root, mode)
