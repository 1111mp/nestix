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


def verify(name, expected, data, event="pull_request", base="dev", layout=None):
    Path(".git/event.json").write_text(json.dumps(data))
    result = subprocess.run(
        ["python3", "-B", SCRIPT],
        env=dict(os.environ, GITHUB_EVENT_NAME=event, GITHUB_BASE_REF=base, GITHUB_EVENT_PATH=".git/event.json"),
        capture_output=True, text=True, check=True,
    )
    scope, flag = result.stdout.splitlines()
    if layout is not None and flag != "layout=" + str(layout).lower():
        raise AssertionError((name, flag))
    if scope != "scope=" + expected:
        raise AssertionError((name, result.stdout, result.stderr))
    print("PASS", name, expected)


def run():
    git("init", "-q")
    root = commit("README.md")
    code = commit("app.go")
    docs = commit("docs/guide.MD", "space and\nnewline.md")
    mixed = commit("app_test.go", "CHANGELOG.md")
    workflow = commit(".github/workflows/pr-checks.yml")
    Path("app.go").rename("app.md")
    rename = commit()
    def pr(base, head, action="opened"):
        return dict(action=action, pull_request=dict(head=dict(sha=head), base=dict(sha=base)))

    verify("Markdown", "docs", pr(code, docs))
    verify("ready", "docs", pr(code, docs, "ready_for_review"))
    verify("code", "code", pr(root, code), layout=False)
    verify("mixed", "code", pr(docs, mixed))
    verify("workflow", "code", pr(mixed, workflow), layout=True)
    verify("rename code to Markdown", "code", pr(workflow, rename))
    verify("unknown commit", "code", pr("a" * 40, docs), layout=True)
    verify("empty", "code", pr(docs, docs))
    verify("missing fields", "code", {})
    verify("docs follow-up on code PR", "code", dict(pr(root, docs, "synchronize"),
                                                      before=code, after=docs))
    verify("release docs PR", "full", pr(code, docs), base="main")
    verify("manual", "full", {}, event="workflow_dispatch", base="")
    git("checkout", "-q", "--detach", code)
    advanced = commit("unrelated.go")
    verify("base advanced", "docs", pr(advanced, docs, "reopened"))


if __name__ == "__main__":
    original = Path.cwd()
    with tempfile.TemporaryDirectory() as directory:
        try:
            os.chdir(directory)
            run()
        finally:
            os.chdir(original)
