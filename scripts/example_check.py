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
    if [p.name[:2] for p in examples] != [f"{i:02}" for i in range(1, 9)]:
        raise RuntimeError("expected examples 01 through 08")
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
    def request(method, path, want, status=200, data=None):
        conn = HTTPConnection(HOST, port, timeout=5)
        try:
            body = json.dumps(data) if data is not None else None
            headers = {"Content-Type": "application/json"} if body else {}
            conn.request(method, path, body, headers)
            response = conn.getresponse()
            raw = response.read()
            print(name, method, path, response.status, raw, flush=True)
            if response.status != status or json.loads(raw) != want:
                raise AssertionError((method, path, status, want))
        finally:
            conn.close()

    if name == "07-rest-api":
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
