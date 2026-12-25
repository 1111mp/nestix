"""Rehearse a pinned go install from committed sources, without tagging or pushing."""
from difflib import unified_diff
from pathlib import Path
from zipfile import ZipFile
import json
import os
import shutil
import subprocess as sp
import tempfile

from example_check import example_dirs, exercise, prepare_example
from local_proxy import VERSION as PREVIEW
from platform_check import EXE, MODULE, ROOT, check_http, prepare_shop, run, server

VERSION = "v0.1.0"


def output(*args):
    return sp.check_output(args, text=True, timeout=60).strip()


def package(tmp):
    rev = output("git", "rev-parse", "HEAD")
    timestamp = output("git", "show", "-s", "--format=%cI", rev)
    print("Local rehearsal only:", rev, VERSION, flush=True)
    proxy = tmp / "proxy" / MODULE / "@v"
    proxy.mkdir(parents=True)
    archive = proxy / (VERSION + ".zip")
    run("go", "run", "-mod=readonly", "./scripts/testdata/release", MODULE, VERSION, rev, archive)
    with ZipFile(archive) as z:
        (proxy / (VERSION + ".mod")).write_bytes(z.read(f"{MODULE}@{VERSION}/go.mod"))
    (proxy / (VERSION + ".info")).write_text(json.dumps({"Version": VERSION, "Time": timestamp}))
    (proxy / "list").write_bytes((VERSION + "\n").encode())
    return archive


def check_examples(tmp, cli, info):
    if tmp.is_relative_to(ROOT) or output("go", "env", "GOWORK") != "off":
        raise RuntimeError("independent examples require GOWORK=off outside the repository")
    for src in example_dirs():
        work, port = prepare_example(tmp, src)
        print("Checking", src.name, "GOWORK=off", flush=True)
        mod = json.loads(output("go", "mod", "edit", "-json"))
        pins = [r["Version"] for r in mod["Require"] if r["Path"] == MODULE]
        pin = Path("ginapp.yaml")
        if mod.get("Replace") or pins != [PREVIEW] or pin.read_text().strip() != "cliVersion: " + PREVIEW:
            raise RuntimeError(f"{src.name}: expected preview pins without replace")
        run("go", "mod", "edit", f"-require={MODULE}@{VERSION}")
        pin.write_text(f"cliVersion: {VERSION}\n")
        run("go", "mod", "tidy")
        run("go", "mod", "tidy", "-diff")
        run("go", "mod", "verify")
        selected = json.loads(output("go", "list", "-mod=readonly", "-m", "-json", MODULE))
        if selected.get("Replace") or selected["Version"] != VERSION or selected["Sum"] != info["Sum"]:
            raise RuntimeError(f"{src.name}: unexpected framework selection")
        print("Verified without replace", selected["Path"], selected["Version"], selected["Sum"], flush=True)
        for name in ("go.mod", "ginapp.yaml", "go.sum"):
            before = (src / name).read_text().splitlines()
            after = Path(name).read_text().splitlines()
            path = f"{src.name}/{name}"
            for line in unified_diff(before, after, "a/" + path, "b/" + path, n=0, lineterm=""):
                print(line, flush=True)
        run("go", "test", "-mod=readonly", "-count=1", "./...")
        run(cli, "test")
        run(cli, "build")
        binary = work / "bin" / (src.name + EXE)
        if ["dep", MODULE, VERSION, info["Sum"]] not in [
                line.split() for line in output("go", "version", "-m", binary).splitlines()]:
            raise RuntimeError(f"{src.name}: binary does not contain the candidate")
        os.chdir(tmp)
        with server(port, binary, env=dict(os.environ, PATH="", GOPROXY="off")):
            check_http(port, lambda p: exercise(src.name, p))
        print("PASS independent", src.name, VERSION, flush=True)


def check(tmp):
    archive = package(tmp)
    downloads = Path(output("go", "env", "GOMODCACHE")) / "cache/download"
    tools = tmp / "tools"
    cache = tmp / "cache"
    os.environ.update(GOBIN=str(tools), GOMODCACHE=str(cache), GONOSUMDB=MODULE,
                      GONOPROXY="none", GOPROXY=(tmp / "proxy").as_uri() + "," + downloads.as_uri(),
                      GIN_MODE="release", PATH=str(tools) + os.pathsep + os.environ["PATH"])
    work = tmp / "empty"
    work.mkdir()
    os.chdir(work)
    run("go", "install", MODULE + "/cmd/ginapp@" + VERSION)
    cli = tools / ("ginapp" + EXE)
    if (cache / "cache/download" / archive.relative_to(tmp / "proxy")).read_bytes() != archive.read_bytes():
        raise RuntimeError("installed archive differs from candidate")
    info = json.loads(output("go", "mod", "download", "-json", MODULE + "@" + VERSION))
    print("Candidate", info["Version"], info["Sum"], info["GoModSum"], flush=True)
    metadata = output("go", "version", "-m", cli)
    if ["mod", MODULE, VERSION, info["Sum"]] not in [line.split() for line in metadata.splitlines()]:
        raise RuntimeError("installed CLI build metadata differs from candidate")
    version = output(cli, "--version")
    print(version, flush=True)
    if version != "ginapp version " + VERSION:
        raise RuntimeError(version)
    run(cli, "new", "shop")
    os.chdir("shop")
    pin = Path("ginapp.yaml")
    selected = output("go", "list", "-mod=readonly", "-m", MODULE)
    print(pin.read_text().strip(), selected, flush=True)
    if pin.read_text().strip() != "cliVersion: " + VERSION or selected != MODULE + " " + VERSION:
        raise RuntimeError("unexpected pin or replacement")
    run("go", "mod", "verify")
    original = pin.read_bytes()
    pin.write_text("cliVersion: v0.1.1\n")
    result = sp.run([cli, "build"], text=True, capture_output=True, timeout=60)
    print(result.stderr, flush=True)
    expected = f"version mismatch: ginapp.yaml cliVersion=v0.1.1, CLI={VERSION}, framework={MODULE}@{VERSION}"
    if (result.returncode != 1 or expected not in result.stderr
            or any(Path(p).exists() for p in (".ginapp", "bin"))):
        raise RuntimeError("expected version rejection before generation")
    pin.write_bytes(original)
    port, _, _ = prepare_shop(cli)
    run(cli, "test")
    run(cli, "build")
    deploy = tmp / "deploy"
    deploy.mkdir()
    binary = shutil.copy2(Path("bin", "shop" + EXE), deploy)
    os.chdir(deploy)
    with server(port, binary, env=dict(os.environ, PATH="", GOPROXY="off")):
        check_http(port)
    check_examples(tmp, cli, info)


if __name__ == "__main__":
    os.chdir(ROOT)
    os.environ.update(GOWORK="off", GOFLAGS="")
    run("go", "version")
    with tempfile.TemporaryDirectory(prefix="ginapp release ") as root:
        try:
            check(Path(root).resolve())
        finally:
            os.chdir(ROOT)
    print("PASS local rehearsal", VERSION)
