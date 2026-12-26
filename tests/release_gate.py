"""Exercise the read-only release preflight without contacting GitHub."""

from pathlib import Path
import sys
import unittest
from unittest.mock import patch

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "scripts"))
import release_check


class ReleaseGate(unittest.TestCase):
    def check(self, branch="main", dirty="", remote="a", gate="success",
              name="Nestix release required", state="active", **overrides):
        run = dict(path=".github/workflows/release-checks.yml", workflow_id=123, head_branch="main", head_sha="a",
                   event="workflow_dispatch", status="completed", conclusion="success")
        run.update(overrides)
        jobs = {"jobs": [{"name": name, "conclusion": gate}]}
        registered = dict(path=".github/workflows/release-checks.yml", id=123, state=state)
        responses = {"actions/workflows/release-checks.yml": registered,
                     "actions/runs/42": run, "actions/runs/42/jobs?filter=latest&per_page=100": jobs,
                     "git/ref/heads/main": {"object": {"sha": remote}}}
        with patch.object(release_check, "output", side_effect=[branch, dirty, "a"]), \
                patch.object(release_check, "github", side_effect=responses.__getitem__):
            release_check.verify_main(42)

    def test_verified_main(self):
        self.check()

    def test_reject(self):
        for case in (dict(branch="dev"), dict(branch=""), dict(dirty=" M go.mod"),
                     dict(head_branch="dev"), dict(head_sha="b"), dict(event="pull_request"),
                     dict(path=".github/workflows/pr-checks.yml"), dict(status="in_progress"),
                     dict(path=".github/workflows/ci.yml"), dict(workflow_id=999),
                     dict(state="disabled_manually"), dict(name="Nestix required"),
                     dict(gate="cancelled"), dict(gate="failure"),
                     dict(conclusion="failure"), dict(gate="skipped"), dict(remote="b")):
            with self.subTest(case=case), self.assertRaises(SystemExit):
                self.check(**case)


if __name__ == "__main__":
    unittest.main()
