"""Run one example in a temporary copy using the checked-out framework."""
from pathlib import Path
import os
import shutil
import subprocess
import sys
import tempfile

root = Path(__file__).resolve().parents[1]
choices = {p.parent.name: p.parent for p in (root / "examples").glob("*/go.mod")}
if len(sys.argv) != 2 or sys.argv[1] not in choices:
    sys.exit("Usage: python3 examples/run.py 09-middleware")
src = choices[sys.argv[1]]
try:
    with tempfile.TemporaryDirectory(prefix="nestix-demo-") as tmp:
        preview = Path(tmp).resolve() / "preview"
        print("准备本地 CLI 和示例副本…", flush=True)
        install = subprocess.run(["sh", "scripts/try.sh"], cwd=root,
                                 env=dict(os.environ, TRY_DIR=str(preview)),
                                 stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
        if install.returncode:
            sys.exit(install.stdout.decode(errors="replace"))
        work = preview / src.name
        shutil.copytree(src, work, ignore=shutil.ignore_patterns("bin", ".nestix"))
        shutil.copyfile(preview / "shop/go.sum", work / "go.sum")
        print(f"临时副本 {work}（退出后删除）", flush=True)
        sys.exit(subprocess.call([preview / "tools/nestix", "dev"], cwd=work,
                                 env=dict(os.environ, GOWORK="off", GOMODCACHE=str(preview / "modcache"))))
except KeyboardInterrupt:
    sys.exit(0)
