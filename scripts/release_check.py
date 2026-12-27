"""Rehearse installation or verify a tagged Nestix release."""
import argparse
from difflib import unified_diff
from pathlib import Path
from zipfile import ZipFile
import json
import os
import re
import shutil
import subprocess as sp
import tempfile

from example_check import example_dirs, exercise, prepare_example
from local_proxy import VERSION
from platform_check import EXE, MODULE, ROOT, check_http, prepare_shop, run, server


def output(*args):
    return sp.check_output(args, text=True, timeout=60).strip()


REPO = "1111mp/nestix"


def release_notes(version, changelog):
    number = r"(?:0|[1-9][0-9]*)"
    if not re.fullmatch(rf"v{number}\.{number}\.{number}", version):
        raise SystemExit("Expected a stable vX.Y.Z tag")
    sections = re.split(r"(?m)^##[ \t]+(.*)$", changelog)
    matches = [body.strip() for title, body in zip(sections[1::2], sections[2::2])
               if title.strip() == version]
    if len(matches) != 1 or not matches[0]:
        raise SystemExit(f"Expected one nonempty ## {version} section in Changelog.md")
    return matches[0]


def verify_tag():
    version = os.environ["GITHUB_REF_NAME"]
    notes = release_notes(version, (ROOT / "Changelog.md").read_text(encoding="utf-8"))
    rev = os.environ["GITHUB_SHA"]
    if output("git", "rev-parse", "HEAD") != rev:
        raise SystemExit("Checkout differs from the tag push")
    for ref in ("heads/main", "tags/" + version):
        if output("gh", "api", f"repos/{REPO}/commits/refs/{ref}", "--jq", ".sha") != rev:
            raise SystemExit(f"{ref} no longer points to {rev}")
    (Path(os.environ["RUNNER_TEMP"]) / "notes.md").write_text(notes + "\n", encoding="utf-8")


def package(tmp, version):
    rev = output("git", "rev-parse", "HEAD")
    timestamp = output("git", "show", "-s", "--format=%cI", rev)
    print("Packaging commit:", rev, version, flush=True)
    proxy = tmp / "proxy" / MODULE / "@v"
    proxy.mkdir(parents=True)
    archive = proxy / (version + ".zip")
    run("go", "run", "-mod=readonly", "./scripts/testdata/release", MODULE, version, rev, archive)
    with ZipFile(archive) as z:
        (proxy / (version + ".mod")).write_bytes(z.read(f"{MODULE}@{version}/go.mod"))
    (proxy / (version + ".info")).write_text(json.dumps({"Version": version, "Time": timestamp}))
    (proxy / "list").write_bytes((version + "\n").encode())
    return archive


def public_install(tmp, version):
    # Preview pins use a fixed example version. Go zip hashes include the actual version.
    os.environ.update(GOWORK="off", GOFLAGS="", GOENV="off", GOPRIVATE="", GONOPROXY="none",
                      GONOSUMDB="none", GOSUMDB="sum.golang.org", GOPROXY="https://proxy.golang.org")
    package(tmp, version)
    target = MODULE + "@" + version

    def download(cache, **settings):
        env = dict(os.environ, GOMODCACHE=str(tmp / cache), **settings)
        return json.loads(sp.check_output(["go", "mod", "download", "-json", target],
                                          cwd=tmp, env=env, text=True, timeout=180))

    candidate = download("candidate", GOPROXY=(tmp / "proxy").as_uri(), GONOSUMDB=MODULE)
    tools = tmp / "bin"
    os.environ.update(GOBIN=str(tools), GOMODCACHE=str(tmp / "public"))
    public = download("public")
    for key in ("Version", "Sum", "GoModSum"):
        if not candidate[key] or public[key] != candidate[key]:
            raise SystemExit("Public module mismatch: " + key)
    print("Verified", version, public["Sum"], public["GoModSum"], flush=True)
    sp.run(["go", "install", MODULE + "/cmd/nestix@" + version], cwd=tmp, check=True, timeout=600)
    cli = tools / ("nestix" + EXE)
    metadata = output("go", "version", "-m", cli)
    if (output(cli, "--version") != "nestix version " + version
            or ["mod", MODULE, version, public["Sum"]] not in [line.split() for line in metadata.splitlines()]):
        raise SystemExit("Public CLI metadata mismatch")


def check_examples(tmp, cli, info):
    if tmp.is_relative_to(ROOT) or output("go", "env", "GOWORK") != "off":
        raise RuntimeError("independent examples require GOWORK=off outside the repository")
    for src in example_dirs():
        work, port = prepare_example(tmp, src)
        print("Checking", src.name, "GOWORK=off", flush=True)
        mod = json.loads(output("go", "mod", "edit", "-json"))
        pins = [r["Version"] for r in mod["Require"] if r["Path"] == MODULE]
        pin = Path("nestix.yaml")
        if mod.get("Replace") or pins != [VERSION] or pin.read_text().strip() != "cliVersion: " + VERSION:
            raise RuntimeError(f"{src.name}: expected release pins without replace")
        run("go", "mod", "tidy")
        run("go", "mod", "tidy", "-diff")
        run("go", "mod", "verify")
        selected = json.loads(output("go", "list", "-mod=readonly", "-m", "-json", MODULE))
        if selected.get("Replace") or selected["Version"] != VERSION or selected["Sum"] != info["Sum"]:
            raise RuntimeError(f"{src.name}: unexpected framework selection")
        print("Verified without replace", selected["Path"], selected["Version"], selected["Sum"], flush=True)
        for name in ("go.mod", "nestix.yaml", "go.sum"):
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
    archive = package(tmp, VERSION)
    downloads = Path(output("go", "env", "GOMODCACHE")) / "cache/download"
    tools = tmp / "tools"
    cache = tmp / "cache"
    os.environ.update(GOBIN=str(tools), GOMODCACHE=str(cache), GONOSUMDB=MODULE,
                      GONOPROXY="none", GOPROXY=(tmp / "proxy").as_uri() + "," + downloads.as_uri(),
                      GIN_MODE="release", PATH=str(tools) + os.pathsep + os.environ["PATH"])
    work = tmp / "empty"
    work.mkdir()
    os.chdir(work)
    run("go", "install", MODULE + "/cmd/nestix@" + VERSION)
    cli = tools / ("nestix" + EXE)
    if (cache / "cache/download" / archive.relative_to(tmp / "proxy")).read_bytes() != archive.read_bytes():
        raise RuntimeError("installed archive differs from candidate")
    info = json.loads(output("go", "mod", "download", "-json", MODULE + "@" + VERSION))
    print("Candidate", info["Version"], info["Sum"], info["GoModSum"], flush=True)
    metadata = output("go", "version", "-m", cli)
    if ["mod", MODULE, VERSION, info["Sum"]] not in [line.split() for line in metadata.splitlines()]:
        raise RuntimeError("installed CLI build metadata differs from candidate")
    version = output(cli, "--version")
    print(version, flush=True)
    if version != "nestix version " + VERSION:
        raise RuntimeError(version)
    run(cli, "new", "shop")
    os.chdir("shop")
    pin = Path("nestix.yaml")
    selected = output("go", "list", "-mod=readonly", "-m", MODULE)
    print(pin.read_text().strip(), selected, flush=True)
    if pin.read_text().strip() != "cliVersion: " + VERSION or selected != MODULE + " " + VERSION:
        raise RuntimeError("unexpected pin or replacement")
    run("go", "mod", "verify")
    original = pin.read_bytes()
    pin.write_text("cliVersion: v0.1.1\n")
    result = sp.run([cli, "build"], text=True, capture_output=True, timeout=60)
    print(result.stderr, flush=True)
    expected = f"version mismatch: nestix.yaml cliVersion=v0.1.1, CLI={VERSION}, framework={MODULE}@{VERSION}"
    if (result.returncode != 1 or expected not in result.stderr
            or any(Path(p).exists() for p in (".nestix", "bin"))):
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
    parser = argparse.ArgumentParser(description=__doc__)
    mode = parser.add_mutually_exclusive_group()
    mode.add_argument("--verify-tag", action="store_true", help="check the release tag event")
    mode.add_argument("--public", action="store_true", help="verify public installation against HEAD")
    args = parser.parse_args()
    os.chdir(ROOT)
    if args.verify_tag:
        verify_tag()
    elif args.public:
        with tempfile.TemporaryDirectory(prefix="nestix-public-") as root:
            public_install(Path(root).resolve(), os.environ["GITHUB_REF_NAME"])
    else:
        os.environ.update(GOWORK="off", GOFLAGS="")
        run("go", "version")
        with tempfile.TemporaryDirectory(prefix="nestix release ") as root:
            try:
                check(Path(root).resolve())
            finally:
                os.chdir(ROOT)
        print("PASS local rehearsal", VERSION)
