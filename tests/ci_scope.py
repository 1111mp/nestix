"""Run with python3 -B tests/ci_scope.py. Exercise the workflow against real Git diffs."""

import json
import os
from pathlib import Path
import subprocess
import tempfile


SCRIPT = Path(__file__).resolve().parents[1] / "scripts" / "ci_scope.py"


def git(*args):
    return subprocess.check_output(["git", *args], text=True).strip()


def commit(*names):
    for name in names:
        path = Path(name)
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text("example\n")
    git("add", "-A")
    git("-c", "user.name=Test", "-c", "user.email=test@example.org", "-c", "commit.gpgsign=false",
        "commit", "-qm", "test")
    return git("rev-parse", "HEAD")


def verify(name, expected, data, event="push", ref="refs/heads/dev"):
    Path(".git/event.json").write_text(json.dumps(data))
    result = subprocess.run(
        ["python3", "-B", SCRIPT],
        env=dict(os.environ, GITHUB_EVENT_NAME=event, GITHUB_REF=ref, GITHUB_EVENT_PATH=".git/event.json"),
        capture_output=True, text=True, check=True,
    )
    if result.stdout.strip() != "scope=" + expected:
        raise AssertionError((name, result.stdout, result.stderr))
    print("PASS", name, expected)


def run():
    git("init", "-q")
    root = commit("README.md")
    code = commit("app.go")
    docs = commit("docs/guide.MD", "space and\nnewline.md")
    mixed = commit("app_test.go", "CHANGELOG.md")
    workflow = commit(".github/workflows/ci.yml")
    Path("app.go").rename("app.md")
    rename = commit()
    update = dict(before=code, after=docs)
    verify("Markdown", "docs", update)
    verify("code", "full", dict(before=root, after=code))
    verify("mixed", "full", dict(before=docs, after=mixed))
    verify("multiple commits", "full", dict(before=root, after=docs))
    verify("workflow", "full", dict(before=mixed, after=workflow))
    verify("rename code to Markdown", "full", dict(before=workflow, after=rename))
    verify("tag", "full", update, ref="refs/tags/v1")
    verify("manual", "full", update, event="workflow_dispatch")
    verify("new branch", "full", dict(before="0" * 40, after=docs))
    verify("unknown commit", "full", dict(before="a" * 40, after=docs))
    verify("empty", "full", dict(before=docs, after=docs))
    verify("missing fields", "full", {})
    verify("rewritten history", "full", dict(before=docs, after=code))
    pr = dict(head=dict(sha=docs), base=dict(sha=root))
    verify("mixed PR", "full", dict(action="opened", pull_request=pr), "pull_request")
    verify("PR docs follow-up", "docs", dict(action="synchronize", pull_request=pr, **update), "pull_request")
    pr["base"]["sha"] = code
    verify("docs PR", "docs", dict(action="reopened", pull_request=pr), "pull_request")
    pr["head"]["sha"] = mixed
    verify("PR code update", "full", dict(action="synchronize", pull_request=pr,
                                         before=docs, after=mixed), "pull_request")


if __name__ == "__main__":
    original = Path.cwd()
    with tempfile.TemporaryDirectory() as directory:
        try:
            os.chdir(directory)
            run()
        finally:
            os.chdir(original)
