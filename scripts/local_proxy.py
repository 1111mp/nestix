"""Package the same production-only module for Unix and Windows previews."""
from pathlib import Path
import json
import shutil
import sys
import zipfile

MODULE = "github.com/1111mp/nestix"
VERSION = "v0.1.0"
ROOT = Path(__file__).resolve().parents[1]


def snapshot(tmp):
    proxy = tmp / "proxy" / MODULE / "@v"
    proxy.mkdir(parents=True)
    prefix = MODULE + "@" + VERSION
    src = tmp / "src" / prefix
    files = [ROOT / f for f in ("go.mod", "go.sum", "LICENSE")]
    for folder in (".", "appconfig", "route", "internal/declaration", "internal/runtime", "internal/adapter/gin", "internal/launch",
                   "internal/cli", "internal/watcher", "internal/compiler", "cmd/nestix"):
        files.extend(p for p in (ROOT / folder).glob("*.go") if not p.name.endswith("_test.go"))
    files.extend((ROOT / "internal/cli/templates").glob("*/*.tmpl"))
    with zipfile.ZipFile(proxy / (VERSION + ".zip"), "x", zipfile.ZIP_DEFLATED) as archive:
        for path in files:
            rel = path.relative_to(ROOT)
            dest = src / rel
            dest.parent.mkdir(parents=True, exist_ok=True)
            shutil.copyfile(path, dest)
            archive.write(dest, prefix + "/" + rel.as_posix())
    (proxy / "list").write_bytes((VERSION + "\n").encode())
    (proxy / (VERSION + ".info")).write_text(json.dumps(
        {"Version": VERSION, "Time": "2026-12-23T00:00:00Z"}))
    shutil.copyfile(src / "go.mod", proxy / (VERSION + ".mod"))


if __name__ == "__main__":
    snapshot(Path(sys.argv[1]))
