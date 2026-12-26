"""Only skip regression when Git proves this update is Markdown-only."""

import json
import os
import re
import subprocess
import sys


def docs_only(event, ref, data):
    if event == "push" and ref.startswith("refs/heads/"):
        base, head = data["before"], data["after"]
    elif event == "pull_request":
        pr = data["pull_request"]
        head = pr["head"]["sha"]
        # A docs follow-up on a code PR must leave its previous regression running.
        if data["action"] == "synchronize":
            base = data["before"]
            if head != data["after"]:
                return False
        elif data["action"] in ("opened", "reopened"):
            base = pr["base"]["sha"]
        else:
            return False
    else:
        return False

    if not all(re.fullmatch("[0-9a-f]{40}", sha) and int(sha, 16) for sha in (base, head)):
        return False
    if event == "pull_request" and data["action"] != "synchronize":
        base = subprocess.check_output(["git", "merge-base", base, head]).decode().strip()
    else:
        subprocess.run(["git", "merge-base", "--is-ancestor", base, head], check=True)

    # Keep both sides of renames and handle arbitrary filenames without line splitting.
    paths = subprocess.check_output(
        ["git", "diff", "--name-only", "--no-renames", "-z", base, head, "--"]
    ).split(b"\0")
    return len(paths) > 1 and paths[-1] == b"" and all(
        path.lower().endswith(b".md") and not path.startswith(b".github/workflows/")
        for path in paths[:-1]
    )


if __name__ == "__main__":
    try:
        with open(os.environ["GITHUB_EVENT_PATH"]) as stream:
            docs = docs_only(os.environ["GITHUB_EVENT_NAME"], os.environ["GITHUB_REF"], json.load(stream))
    except (OSError, ValueError, KeyError, TypeError, subprocess.CalledProcessError) as exc:
        print(f"Cannot classify update, running full regression: {exc}", file=sys.stderr)
        docs = False
    print("scope=docs" if docs else "scope=full")
