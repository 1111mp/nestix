"""Run from repository root with the v0.3.0 tag available."""
import os
from pathlib import Path
import subprocess as sp
import sys
import tempfile
from urllib.request import Request, urlopen

root = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(root / "scripts"))
import local_proxy
from example_check import prepare_example
from platform_check import server

module = local_proxy.MODULE
with tempfile.TemporaryDirectory() as directory:
    tmp = Path(directory).resolve()
    old = tmp / "old"
    old.mkdir()
    archive = sp.check_output(["git", "archive", "v0.3.0"], cwd=root)
    sp.run(["tar", "-xf", "-"], input=archive, cwd=old, check=True)
    cache = Path(sp.check_output(["go", "env", "GOMODCACHE"], text=True).strip())
    proxy = sp.check_output(["go", "env", "GOPROXY"], text=True).strip()
    work, port = prepare_example(tmp, old / "examples/23-http-response")
    main = work / "main.go"
    main.write_text(main.read_text().replace("// @HttpCode 201\n", "").replace(
        "// @Controller /demo\ntype Controller struct{}", 'type Counter struct{ N int }\n// @Controller /demo\ntype Controller struct{ C *Counter `inject:""` }'
    ).replace("func (*Controller)", "func (c *Controller)").replace(
        'return "created", nil', 'c.C.N++; return string(rune(48+c.C.N)), nil'
    ).replace("Controllers:", "Providers: []any{Counter{}}, Controllers:"))
    original = main.read_bytes()
    os.environ.update(GOWORK="off", GOMODCACHE=str(tmp / "cache"), GONOSUMDB=module,
                      GONOPROXY="none", GOBIN=str(tmp / "bin"))
    for src, version in [(old, "v0.3.0"), (root, "v0.3.1-dev")]:
        local_proxy.ROOT, local_proxy.VERSION = src, version
        local_proxy.snapshot(tmp / version)
        os.environ["GOPROXY"] = ",".join([(tmp / version / "proxy").as_uri(),
                                         (cache / "cache/download").as_uri(), proxy])
        def go(*args):
            sp.run(["go", *args], check=True)
        go("install", module + "/cmd/nestix@" + version)
        go("mod", "edit", "-require=" + module + "@" + version)
        go("mod", "download", module)
        Path("nestix.yaml").write_text("cliVersion: " + version + "\n")
        with server(port, tmp / "bin/nestix", "dev") as (expect, proc):
            assert "[Ready]" in expect(("[Ready]", "[Error]"))
            for count in (1, 2):
                req = Request(f"http://127.0.0.1:{port}/demo/check", data=b"{}", headers={"Content-Type": "application/json"})
                with urlopen(req, timeout=5) as response:
                    assert response.status == 200 and response.read().strip() == f'"{count}"'.encode()
        assert main.read_bytes() == original
        print(version, "PASS")
    os.chdir(root)
