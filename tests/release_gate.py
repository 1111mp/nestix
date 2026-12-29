"""Offline checks for tag releases and pinned recovery and the notes passed to GitHub."""
import os
from pathlib import Path
import re
import subprocess
import sys
import tempfile
import unittest
from unittest.mock import patch

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT / "scripts"))
import release_check as gate

LOG = """# Nestix

## v1.2.30

Other version

## v1.2.3

### 修复
- Keep `$HOME` and **Markdown**.

## v1.2.2

Older version
"""
NOTES = "### 修复\n- Keep `$HOME` and **Markdown**."


class ReleaseGate(unittest.TestCase):
    def test_exact_sections(self):
        for version, notes in [("v1.2.30", "Other version"), ("v1.2.3", NOTES),
                               ("v1.2.2", "Older version")]:
            self.assertEqual(gate.release_notes(version, LOG), notes)

    def test_invalid_tag(self):
        for tag in ("v1.2", "1.2.3", "v01.2.3", "v1.2.3-rc1", "v1x2x3", "v1.2.3+build"):
            with self.subTest(tag=tag), self.assertRaises(SystemExit):
                gate.release_notes(tag, f"## {tag}\nbody")

    def test_invalid_section(self):
        for body in ("", "## v1.2.30\nother", "## v1.2.3 extra\nother",
                     LOG + "\n## v1.2.3\nagain", "## v1.2.3\n \t\n## v1.2.2\nother"):
            with self.subTest(body=body), self.assertRaises(SystemExit):
                gate.release_notes("v1.2.3", body)

    def test_history(self):
        log = (ROOT / "Changelog.md").read_text(encoding="utf-8")
        self.assertIn("Nestix 首个框架版本", gate.release_notes("v0.1.0", log))
        self.assertIn("Full Changelog", gate.release_notes("v0.1.1", log))

    def test_tag_and_main(self):
        with tempfile.TemporaryDirectory() as tmp, patch.object(gate, "ROOT", Path(tmp)), \
                patch.dict(os.environ, RUNNER_TEMP=tmp, GITHUB_SHA="abc", GITHUB_REF_NAME="v1.2.3"):
            (Path(tmp) / "Changelog.md").write_text(LOG, encoding="utf-8")
            notes = Path(tmp) / "notes.md"
            for i in range(3):
                refs = ["abc"] * 3
                refs[i] = "different"
                with patch.object(gate, "output", side_effect=refs), self.assertRaises(SystemExit):
                    gate.verify_tag()
                self.assertFalse(notes.exists())
            with patch.object(gate, "output", return_value="abc") as output:
                gate.verify_tag()
                for ref in ("heads/main", "tags/v1.2.3"):
                    output.assert_any_call("gh", "api", "repos/1111mp/nestix/commits/refs/" + ref,
                                           "--jq", ".sha")
            self.assertEqual(notes.read_text(encoding="utf-8"), NOTES + "\n")


class Workflows(unittest.TestCase):
    workflows = ROOT / ".github/workflows"
    release = (workflows / "release.yml").read_text()
    jobs = dict(re.findall(r"^  (\w+):\n((?:    .*\n|\n)+)", release.split("jobs:\n")[1], re.M))

    def test_events(self):
        self.assertEqual(sorted(p.name for p in self.workflows.glob("*.y*ml")),
                         ["pr-checks.yml", "release.yml"])
        pr = (self.workflows / "pr-checks.yml").read_text()
        self.assertIn("on:\n  pull_request:\n    branches: [dev]", pr)
        self.assertNotIn("  push:", pr)
        self.assertIn("name: Nestix required", pr)
        self.assertIn("  push:\n    tags: ['v[0-9]+.[0-9]+.[0-9]+']", self.release)
        self.assertIn("github.event.created && !github.event.deleted", self.jobs["source"])
        self.assertIn("  workflow_dispatch:\n  push:", self.release)
        self.assertIn("github.event_name == 'workflow_dispatch' && github.ref == 'refs/heads/dev'",
                      self.jobs["source"])
        self.assertIn("&& '6f09f6d10556e155f5e6a946bdbe2b6d9a6aa1d0' || github.sha", self.release)
        self.assertIn("&& 'v0.3.0' || github.ref_name", self.release)
        for job, steps in self.jobs.items():
            self.assertIn("ref: ${{ env.RELEASE_SHA }}", steps, job)
        for job in ("source", "public", "publish"):
            self.assertIn('GITHUB_SHA="$RELEASE_SHA" GITHUB_REF_NAME="$RELEASE_TAG"', self.jobs[job])

    def test_regression(self):
        regression = self.jobs["regression"]
        self.assertIn("runs-on: ubuntu-latest", regression)
        suites = re.search(r"suite: \[([^]]+)\]", regression)[1]
        self.assertCountEqual(suites.replace(",", " ").split(), [
            "packages", "layouts", "nonlayout", "race-packages", "race-layout-di",
            "race-layout", "race-analysis", "race-other", "shop", "examples", "rehearsal", "cross"])
        for cmd in ("go mod tidy -diff", "go build -mod=readonly ./...", "./tests/shop.sh",
                    "sh tests/try.sh", "make examples", "git status --porcelain -- examples",
                    "scripts/cross_check.sh", "go_checks.py\" --race"):
            self.assertIn(cmd, regression)
        commands = subprocess.check_output(["make", "-n", "check"], cwd=ROOT, text=True)
        race = next(line.split() for line in commands.splitlines() if "-race" in line.split())
        self.assertIn("./...", race)
        self.assertIn("-count=1", race)
        self.assertIn("-timeout=20m", race)

    def test_cold_rehearsal(self):
        steps = self.jobs["regression"]
        self.assertIn("scripts/linux_checks.sh", steps.split("sparse-checkout: |")[1])
        self.assertIn("'.ci-tools/scripts'", steps)
        dispatch = steps[steps.index('case "$SUITE"'):].split("esac")[0] + "esac"
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp).resolve()
            (root / "scripts").mkdir()
            # Run the real dispatcher from outside the candidate. Only the Go
            # downloads and the candidate's final check are stand-ins.
            go = root / "go"
            go.write_text("""#!/bin/bash
set -eu
test "$GOWORK" = off
test "$GOMODCACHE" != "$PWD/warm"
case "$*" in
  "mod download") test -z "$(ls -A "$GOMODCACHE")"; touch "$GOMODCACHE/download" ;;
  "mod tidy -diff") test -f "$GOMODCACHE/download"; exit "${TIDY_STATUS:-0}" ;;
  *) exit 99 ;;
esac
""")
            go.chmod(0o755)
            (root / "scripts/release_check.py").write_text(
                "import os, pathlib\npathlib.Path('ran').write_text(os.environ['GOMODCACHE'])\n"
                "raise SystemExit(int(os.environ['CHECK_STATUS']))\n")
            env = dict(os.environ, TOOLS=str(ROOT / "scripts"), SUITE="rehearsal",
                       PATH=str(root) + os.pathsep + os.environ["PATH"],
                       RELEASE_SHA="", GOMODCACHE=str(root / "warm"))
            ran = root / "ran"
            for tidy, check in ((42, 0), (0, 17), (0, 0)):
                result = subprocess.run(["bash", "-eo", "pipefail", "-c", dispatch], cwd=root,
                                        env=dict(env, TIDY_STATUS=str(tidy), CHECK_STATUS=str(check)))
                self.assertEqual(result.returncode, tidy or check)
                self.assertEqual(ran.exists(), tidy == 0)
                if ran.exists():
                    self.assertFalse(Path(ran.read_text()).exists())
                    ran.unlink()

    def test_publish_dependencies(self):
        self.assertIn("--verify-tag", self.jobs["source"])
        for job in ("docs", "regression", "native"):
            self.assertIn("needs: source", self.jobs[job])
        self.assertCountEqual(re.findall(r"target: ([\w/]+)", self.jobs["native"]),
                              ["linux/amd64", "linux/arm64", "darwin/arm64",
                               "darwin/amd64", "windows/amd64"])
        self.assertIn("needs: [docs, regression, native]", self.jobs["public"])
        self.assertIn("--public", self.jobs["public"])
        self.assertIn("needs: public", self.jobs["publish"])
        self.assertIn("--verify-tag", self.jobs["publish"])
        self.assertNotIn("always()", self.release)
        self.assertNotIn("continue-on-error", self.release)
        self.assertEqual(self.release.count("contents: write"), 1)
        self.assertIn("contents: write", self.jobs["publish"])

    def test_publish_uses_notes_once(self):
        script = self.jobs["publish"].split("run: |\n")[1]
        with tempfile.TemporaryDirectory() as tmp:
            notes = Path(tmp) / "notes.md"
            notes.write_text(NOTES, encoding="utf-8")
            env = dict(os.environ, RELEASE_TAG="v1.2.3", RUNNER_TEMP=tmp)
            stub = """
gh() {
  case "$2" in
    view) if [[ "$STATE" == missing ]]; then return 1; fi; echo false ;;
    create) printf '%s\\n' "$@" > "$RUNNER_TEMP/args" ;;
    *) exit 1 ;;
  esac
}
"""
            args = Path(tmp) / "args"
            for state in ("published", "missing"):
                # 'false' is the jq result for an existing stable release.
                subprocess.run(["bash", "-eo", "pipefail", "-c", stub + script],
                               env=dict(env, STATE=state), check=True)
                if state == "published":
                    self.assertFalse(args.exists())
                else:
                    self.assertEqual(args.read_text().splitlines(), [
                        "release", "create", "v1.2.3", "--verify-tag", "--title", "Nestix v1.2.3",
                        "--notes-file", str(notes)])


if __name__ == "__main__":
    unittest.main()
