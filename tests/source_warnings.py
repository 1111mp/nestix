"""Run in the disposable shop prepared by tests/shop.sh."""
from pathlib import Path
import os
import re
import shutil
import socket
import sys

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "scripts"))
from platform_check import HOST, http, server

tmp = Path(sys.argv[1]).resolve()
if not __debug__ or not Path.cwd().samefile(tmp / "shop"):
    raise RuntimeError("run from shop.sh with assertions enabled")
os.chdir(shutil.copytree(tmp / "shop", tmp / "warnings"))
with socket.socket() as sock:
    sock.bind((HOST, 0))
    port = sock.getsockname()[1]
main = Path("main.go")
main.write_text(main.read_text().replace(":8080", f"{HOST}:{port}"))
module = Path("app.module.go")
module.write_text(module.read_text().replace("Imports:", "Providers: []any{Lost{}, Service{}}, Controllers: []any{Check{}}, Imports:"))
Path("warnings.go").write_text('''package main
import "context"
// @Controller /lost
type Lost struct{}
// @GET /route
func (*Lost) Get(context.Context, struct{}) (string,error) { return "",nil }
type Service struct{}
// @Controller /check
type Check struct {
    Dep *Service `injcet:""`
}
type Input struct {
    ID string `uri:"other" binding:"requried"`
}
// @GET /:id
func (*Check) Get(context.Context, Input) (string,error) { return "",nil }
''')
with server(port, "ginapp", "dev") as (expect, _):
    warnings = []
    while True:
        line = expect(("warning:", "Compilation successful.", "Compilation failed.", "Application running"))
        if "warning:" not in line:
            assert "Compilation successful." in line, line
            break
        warnings.append(line)
    assert len(warnings) == 4, warnings
    for pattern in (r'app\.module\.go:\d+:\d+: warning: Lost in Providers.*move .* to Controllers',
                    r'warnings\.go:10:\d+: warning: .*injcet.*inject',
                    r'warnings\.go:13:\d+: warning: .*requried.*required',
                    r'warnings\.go:13:\d+: warning: .*other.*align uri.*:id'):
        assert any(re.search(pattern, w) for w in warnings), warnings
    expect(f"Application running at http://{HOST}:{port}")
    http(port)
    print("GET /api/users/u1 200 after four source warnings", flush=True)
