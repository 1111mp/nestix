"""Shared fixtures for preview and release checks."""
from http.client import HTTPConnection
from pathlib import Path
import json
import os
import shutil
import socket

from platform_check import HOST, ROOT


def example_dirs():
    examples = sorted(p.parent for p in (ROOT / "examples").glob("*/go.mod"))
    if [p.name[:2] for p in examples] != [f"{i:02}" for i in range(1, 18)]:
        raise RuntimeError("expected examples 01 through 17")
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
    else:
        greeting = {"04-dependency-injection": "Welcome, ", "06-multi-module": "Hello, Dr. "}
        for who in ("Ada", "Lin"):
            request("GET", "/api/hello/" + who, greeting.get(name, "Hello, ") + who + "!")
