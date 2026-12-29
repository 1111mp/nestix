"""Shared fixtures for preview and release checks."""
from http.client import HTTPConnection
from pathlib import Path
import json
import os
import shutil
import socket

from platform_check import HOST, ROOT


GREETINGS = {
    "02-controller": "Hello, ",
    "03-provider": "Hello, ",
    "04-dependency-injection": "Welcome, ",
    "05-module": "Hello, ",
    "06-multi-module": "Hello, Dr. ",
    "15-provider-errors": "Hello, ",
    "17-dynamic-modules": "Hello, ",
}


def example_dirs():
    root = ROOT / "examples"
    examples = sorted(p.parent for p in root.glob("*/go.mod"))
    expected = set(GREETINGS) | {
        "01-hello-world", "07-rest-api", "08-shop", "09-middleware",
        "10-guards", "11-binding", "12-interceptors", "13-errors",
        "14-app-config", "16-request-lifecycle", "18-filters",
        "19-execution-context", "20-metadata", "21-decorators", "22-pipes", "23-http-response", "24-injection-scopes",
    }
    actual = {p.name for p in examples}
    if actual != expected:
        raise RuntimeError(f"missing examples: {sorted(expected - actual)}, "
                           f"unregistered examples: {sorted(actual - expected)}")
    return examples


def prepare_example(tmp, src):
    work = tmp / src.name
    shutil.copytree(src, work, ignore=shutil.ignore_patterns("bin", ".nestix"))
    os.chdir(work)
    with socket.socket() as sock:
        sock.bind((HOST, 0))
        port = sock.getsockname()[1]
    main = Path("main.go")
    source = main.read_text()
    if source.count('":8080"') != 1:
        raise RuntimeError(f"unexpected listen address in {src}")
    main.write_text(source.replace(":8080", f"{HOST}:{port}"))
    return work, port


def exercise(name, port):
    def request(method, path, want, status=200, data=None, extra=None):
        conn = HTTPConnection(HOST, port, timeout=5)
        try:
            body = json.dumps(data) if data is not None else None
            headers = {"Content-Type": "application/json"} if body else {}
            conn.request(method, path, body, headers | (extra or {}))
            response = conn.getresponse()
            raw = response.read()
            if name == "23-http-response" and response.getheader("X-Result") != "created":
                raise AssertionError("missing creation header")
            if name == "09-middleware" and response.getheader("X-Example") != "hello":
                raise AssertionError("missing middleware header")
            print(name, method, path, response.status, raw, flush=True)
            if response.status != status or json.loads(raw) != want:
                raise AssertionError((method, path, status, want))
        finally:
            conn.close()

    hello = "/api/hello/Ada"
    if name == "14-app-config":
        for group in ("users", "orders"):
            request("GET", f"/api/{group}/Ada", f"Hello, Ada! ({group})")
    elif name == "09-middleware":
        request("GET", hello, {"code": "PREVIEW_ONLY"}, 403)
        request("GET", hello, "Hello, Ada!", extra={"X-Preview": "yes"})
    elif name in ("10-guards", "16-request-lifecycle"):
        token = {"Authorization": "Bearer demo"}
        request("GET", hello, {"code": "UNAUTHORIZED"}, 401)
        if name == "16-request-lifecycle":
            request("GET", "/api/hello/A", {"code": "INVALID_ARGUMENT"}, 400, extra=token)
        request("GET", hello, "Hello, Ada!", extra=token)
    elif name == "11-binding":
        request("POST", "/api/hello/preview", {"code": "INVALID_ARGUMENT"}, 400, {"name": "A"})
        request("POST", "/api/hello/preview", "Hello, Ada!", data={"name": "Ada"})
    elif name == "12-interceptors":
        request("GET", hello, {"data": "Hello, Ada!"})
    elif name == "13-errors":
        request("GET", "/api/hello/unknown", {"code": "GUEST_NOT_FOUND"}, 404)
        request("GET", hello, "Hello, Ada!")
    elif name == "07-rest-api":
        path = "/api/tasks"
        one = {"id": 1, "title": "read"}
        updated = {"id": 1, "title": "write"}
        request("GET", path, [])
        request("POST", path, one, data={"title": "read"})
        request("GET", path, [one])
        request("GET", path + "/1", one)
        request("PUT", path + "/1?dryRun=true&Title=x&id=99", updated, data={"title": "write"})
        request("PUT", path + "/1?dryRun=bad", {"code": "INVALID_ARGUMENT"}, 400, {"title": "write"})
        request("GET", path + "/1", one)
        request("PUT", path + "/1?dryRun=false", updated, data={"title": "write", "id": 99})
        request("DELETE", path + "/1", updated)
        request("GET", path + "/1", {"code": "TASK_NOT_FOUND"}, 404)
        request("POST", path, {"code": "INVALID_ARGUMENT"}, 400, {})
        request("GET", path + "/bad", {"code": "INVALID_ARGUMENT"}, 400)
        request("GET", path, [])
    elif name == "08-shop":
        for route in ["users", "orders"]:
            request("GET", f"/api/{route}/u1", {"id": "u1"})
        request("GET", "/api/users/missing", {"code": "USER_NOT_FOUND"}, 404)
    elif name == "01-hello-world":
        request("GET", "/api/hello/world", "Hello, World!")
    elif name == "18-filters":
        request("GET", "/orders/ok", "ok")
        request("GET", "/orders/duplicate", {"code": "DUPLICATE"}, 409)
        request("GET", "/orders/locked", {"code": "ORDER_LOCKED"}, 409)
        request("GET", "/orders/other", {"code": "CONFLICT"}, 409)
        request("GET", "/orders/unknown", {"code": "INTERNAL"}, 500)
        request("GET", "/orders/panic", {"code": "REQUEST_FAILED"}, 500)
        request("GET", "/orders/ok", "ok")
    elif name == "19-execution-context":
        request("GET", "/demo/check", 'abc', extra={"X-Trace":"abc"})
    elif name == "20-metadata":
        request("GET", "/demo/check", 'owner')
    elif name == "21-decorators":
        request("GET", "/demo/check", True)
    elif name == "22-pipes":
        request("POST", "/demo/check", 'Ada', data={"name":" Ada "})
        request("POST", "/demo/check", {"code": "INVALID_ARGUMENT"}, 400, {"name": "  "})
    elif name == "23-http-response":
        request("POST", "/demo/check", 'created', 201, {})
    elif name == "24-injection-scopes":
        request("GET", "/demo/check", 'A', extra={"X-ID":"A"})
        request("GET", "/demo/check", "B", extra={"X-ID": "B"})
    elif name in GREETINGS:
        for who in ("Ada", "Lin"):
            request("GET", "/api/hello/" + who, GREETINGS[name] + who + "!")
    else:
        raise RuntimeError(f"missing HTTP assertions for {name}")
