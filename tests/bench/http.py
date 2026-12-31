"""Run generated HTTP contracts and optional Go benchmarks in a temporary module.

python3 -B tests/bench/http.py -bench=BenchmarkHTTP -benchmem -benchtime=100ms
"""
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile

HERE = Path(__file__).resolve().parent
sys.dont_write_bytecode = True
sys.path.insert(0, str(HERE.parents[1] / "scripts"))
import local_proxy


def run(tmp):
    local_proxy.snapshot(tmp)
    module = local_proxy.MODULE
    tree = tmp / "src" / (module + "@" + local_proxy.VERSION)
    support = HERE / "_support"
    # Expose internals only in the temporary copy of Nestix.
    shutil.copy(support / "bridge.go", tree)
    shutil.copy(support / "hooks.go", tree / "internal/adapter/gin")
    env = dict(os.environ, GOWORK="off", GIN_MODE="release")
    for suite in ("binding", "pipeline"):
        print(suite, flush=True)
        app = tmp / suite
        app.mkdir()
        for name in ("main.go", "http_test.go"):
            shutil.copy(HERE / ("_" + suite) / name, app)
        for name in ("go.mod", "go.sum"):
            shutil.copy(tree / name, app)
        (app / "gen").mkdir()
        shutil.copy(support / "generate.go", app / "gen")
        (app / "nestix.yaml").write_text(f"cliVersion: {local_proxy.VERSION}\n")
        subprocess.run(["go", "mod", "edit", "-module=" + module + "/bench",
                        "-require=" + module + "@v0.0.0", "-replace=" + module + "=" + str(tree)],
                       cwd=app, env=env, check=True)
        overlay = subprocess.check_output(["go", "run", "./gen"], cwd=app, env=env, text=True).strip()
        subprocess.run(["go", "test", "-count=1", "-overlay=" + overlay, *sys.argv[1:], "."],
                       cwd=app, env=env, check=True)


if __name__ == "__main__":
    with tempfile.TemporaryDirectory(prefix="nestix-http-") as directory:
        run(Path(directory).resolve())
