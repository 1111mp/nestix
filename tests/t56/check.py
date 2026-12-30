"""Run from the checkout with Python 3.10+, CGO and a C compiler."""
from concurrent.futures import ThreadPoolExecutor
from contextlib import closing
from http.client import HTTPConnection
from pathlib import Path
from threading import Barrier
import json
import os
import secrets
import shutil
import socket
import sqlite3
import sys
import tempfile

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE.parents[1] / "scripts"))
from platform_check import EXE, HOST, MODULE, VERSION, check_http, create, run, server


def build(tmp):
    os.chdir(HERE)
    run("go", "test", "-race", "-count=1", "./...")
    cli = create(tmp)
    project = shutil.copytree(HERE, tmp / "t56", ignore=shutil.ignore_patterns("bin", ".nestix", ".env"))
    os.chdir(project)
    run("go", "mod", "edit", "-dropreplace=" + MODULE, "-require=" + MODULE + "@" + VERSION)
    run("go", "mod", "tidy")
    Path("nestix.yaml").write_text(f"cliVersion: {VERSION}\ngenerate:\n  layout: modular\n")
    # Only the entry package compiled with the generated assembly can use TestHandler.
    shutil.copyfile("testdata/override_test.go", "override_test.go")
    run(cli, "test")
    run(cli, "build")
    return str(Path("bin", "t56" + EXE).resolve())


def request(port, token, order=None):
    headers = {"Authorization": "Bearer " + token, "Content-Type": "application/json"}
    with closing(HTTPConnection(HOST, port, timeout=20)) as conn:
        if order is None:
            conn.request("GET", "/users/me", headers=headers)
        else:
            # The client must never be able to nominate the owner.
            data = json.dumps({"id": order, "sku": "book", "owner": "bob"})
            conn.request("POST", "/orders/place", data, headers)
        res = conn.getresponse()
        return res.status, json.loads(res.read())


def exercise(tmp, binary):
    buyer, reader = secrets.token_hex(16), secrets.token_hex(16)
    path = tmp / "orders.db"
    with socket.socket() as sock:
        sock.bind((HOST, 0))
        port = sock.getsockname()[1]
    env = dict(os.environ, ORDERS_DB=path.as_uri() + "?mode=rw&_busy_timeout=10000",
               ORDERS_BUYER=buyer, ORDERS_READER=reader, ORDERS_PORT=str(port))
    with closing(sqlite3.connect(path, isolation_level=None)) as db:
        db.executescript("""
            CREATE TABLE products(sku TEXT PRIMARY KEY, stock INTEGER NOT NULL CHECK(stock>=0));
            INSERT INTO products VALUES('book',1);
            CREATE TABLE orders(id TEXT PRIMARY KEY, sku TEXT NOT NULL, owner TEXT NOT NULL);
            CREATE TRIGGER private_error AFTER INSERT ON orders WHEN NEW.id='fault'
            BEGIN SELECT RAISE(ABORT, 'SELECT private FROM orders password=fixture'); END;
        """)

        def state(stock, *ids):
            assert db.execute("SELECT sku,stock FROM products").fetchall() == [("book", stock)]
            rows = db.execute("SELECT id,sku,owner FROM orders ORDER BY id").fetchall()
            assert rows == [(i, "book", "alice") for i in sorted(ids)], rows

        def receipt(i):
            return 200, {"id": i, "sku": "book", "owner": "alice"}

        forbidden = 403, {"code": "FORBIDDEN"}
        conflict = 409, {"code": "OUT_OF_STOCK"}
        with server(port, binary, env=env):
            check_http(port, lambda p: request(p, buyer))
            assert request(port, "invalid", "unknown") == (401, {"code": "UNAUTHORIZED"})
            assert request(port, reader, "denied") == forbidden
            state(1)
            assert request(port, buyer, "fault") == (500, {"code": "ORDER_FAILED"})
            state(1)
            assert request(port, buyer, "first") == receipt("first")
            state(0, "first")
            assert request(port, buyer, "rollback") == conflict
            state(0, "first")
            db.execute("UPDATE products SET stock=1 WHERE sku='book'")
            barrier = Barrier(32, timeout=15)

            def submit(n):
                token = reader if n % 2 else buyer
                identity = {"account": "bob", "role": "reader"} if n % 2 else {
                    "account": "alice", "role": "buyer"}
                assert request(port, token) == (200, identity)
                barrier.wait()
                key = f"parallel-{n}"
                result = request(port, token, key)
                if n % 2:
                    assert result == forbidden, result
                elif result == receipt(key):
                    return key
                else:
                    assert result == conflict, result

            with ThreadPoolExecutor(max_workers=32) as pool:
                winners = list(filter(None, pool.map(submit, range(32))))
            assert len(winners) == 1, winners
            state(0, "first", winners[0])
            print("32 parallel orders: 1 accepted, 15 conflicts, 16 forbidden; stock=0, winner:", winners[0])


if __name__ == "__main__":
    if not __debug__:
        raise RuntimeError("enable Python assertions")
    cwd = Path.cwd()
    with tempfile.TemporaryDirectory(prefix="nestix-t56-") as root:
        try:
            tmp = Path(root).resolve()
            binary = build(tmp)
            for i in range(3):
                database_dir = tmp / f"round-{i}"
                database_dir.mkdir()
                exercise(database_dir, binary)
        finally:
            os.chdir(cwd)
