"""Only a proven Markdown-only PR into dev may skip Go checks."""

import json
import os
import re
import subprocess
import sys


def classify(pr):
    base, head = pr["base"]["sha"], pr["head"]["sha"]
    if not all(re.fullmatch("[0-9a-f]{40}", sha) and int(sha, 16) for sha in (base, head)):
        return "code", True
    # A synchronize event replaces the previous run. Check the entire PR every time.
    bases = subprocess.check_output(["git", "merge-base", "--all", base, head]).splitlines()
    if len(bases) != 1:
        return "code", True
    paths = subprocess.check_output(
        ["git", "diff", "--name-only", "--no-renames", "-z", bases[0].decode(), head, "--"]
    ).split(b"\0")
    docs = len(paths) > 1 and paths[-1] == b"" and all(
        path.lower().endswith(b".md") and not path.startswith(b".github/workflows/")
        for path in paths[:-1]
    )

    layout = any(path.startswith((b"internal/compiler/", b"internal/cli/", b"scripts/",
                                  b".github/workflows/pr-checks.yml")) for path in paths[:-1])
    return ("docs", False) if docs else ("code", layout or len(paths) <= 1)


if __name__ == "__main__":
    scope, layout = "full", True
    if os.environ["GITHUB_EVENT_NAME"] == "pull_request" and os.environ["GITHUB_BASE_REF"] == "dev":
        scope = "code"
        try:
            with open(os.environ["GITHUB_EVENT_PATH"]) as stream:
                scope, layout = classify(json.load(stream)["pull_request"])
        except (OSError, ValueError, KeyError, TypeError, subprocess.CalledProcessError) as exc:
            print(f"Cannot classify PR, running Go checks: {exc}", file=sys.stderr)
    print("scope=" + scope)
    print("layout=" + str(layout).lower())
