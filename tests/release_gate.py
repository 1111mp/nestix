"""Exercise release gates offline, including a real push to a temporary bare repo."""
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest
from unittest.mock import patch

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "scripts"))
import release_check as gate

TITLE = "chore(release): v0.1.1 (#12)"


class ReleaseGate(unittest.TestCase):
    def check(self, branch="main", dirty="", remote="a", dev="a", gate_result="success",
              name="Nestix release required", state="active", title=TITLE, dev_event="push",
              rollup=None, main_app=15368, job_sha="a", **overrides):
        path = ".github/workflows/release-checks.yml"
        run = dict(path=path, workflow_id=123, head_branch="main", head_sha="a",
                   head_repository={"full_name": gate.REPO}, event="workflow_dispatch",
                   status="completed", conclusion="success")
        job = dict(id=11, name=name, conclusion=gate_result, head_sha=job_sha)
        main = dict(id=12, name="Nestix main recheck", conclusion="success", head_sha="a")
        if rollup is None:
            rollup = [dict(databaseId=11, name="Nestix release required", conclusion="SUCCESS",
                           checkSuite={"app": {"databaseId": 15368}})]
        responses = {"actions/workflows/release-checks.yml": dict(path=path, id=123, state=state),
                     "actions/runs/41": dict(run, head_branch="dev", event=dev_event), "actions/runs/42": dict(run, **overrides),
                     "actions/runs/41/jobs?filter=latest&per_page=100": {"jobs": [job]},
                     "actions/runs/42/jobs?filter=latest&per_page=100": {"jobs": [main]},
                     "check-runs/12": dict(main, app={"id": main_app}),
                     "git/ref/heads/main": {"object": {"sha": remote}},
                     "git/ref/heads/dev": {"object": {"sha": dev}}}
        with patch.object(gate, "rollup_checks", return_value=rollup), \
                patch.object(gate, "output", side_effect=[branch, dirty, "a", title]), \
                patch.object(gate, "github", side_effect=responses.__getitem__), patch.object(gate, "run") as push:
            gate.release(41, 42)
            push.assert_not_called()

    def test_verified_main(self):
        self.check()
        self.check(title="chore(release): v1.10.0")

    def test_reject(self):
        for case in (dict(branch="dev"), dict(branch=""), dict(dirty=" M go.mod"),
                     dict(head_branch="dev"), dict(head_sha="b"), dict(event="pull_request"),
                     dict(path=".github/workflows/pr-checks.yml"), dict(status="in_progress"),
                     dict(head_repository={"full_name": "fork/nestix"}), dict(workflow_id=999),
                     dict(state="disabled_manually"), dict(name="Nestix required"),
                     dict(gate_result="cancelled"), dict(gate_result="failure"), dict(gate_result="skipped"),
                     dict(conclusion="failure"), dict(event="push"), dict(dev_event="workflow_dispatch"),
                     dict(dev_event="pull_request"), dict(main_app=123), dict(job_sha="b"), dict(rollup=[]),
                     dict(remote="b"), dict(dev="b"), dict(title="feat: v1.0.0"),
                     dict(title="chore(release): v01.1.1"), dict(title=TITLE + " extra")):
            with self.subTest(case=case), self.assertRaises(SystemExit):
                self.check(**case)

    def test_wrong_rollup(self):
        check = dict(databaseId=11, name="Nestix release required", conclusion="SUCCESS",
                     checkSuite={"app": {"databaseId": 15368}})
        for change in (dict(databaseId=999), dict(name="Not a release"), dict(conclusion="SKIPPED"),
                       dict(checkSuite={"app": {"databaseId": 123}})):
            with self.subTest(change=change), self.assertRaises(SystemExit):
                self.check(rollup=[dict(check, **change)])

    def test_event(self):
        env = dict(GITHUB_REF="refs/heads/dev", GITHUB_EVENT_NAME="push",
                   GITHUB_REPOSITORY=gate.REPO, GITHUB_SHA="a")
        with patch.object(gate, "output", return_value="a"), patch.object(gate, "check_source") as check:
            for branch, event in (("dev", "push"), ("main", "workflow_dispatch")):
                with patch.dict(os.environ, dict(env, GITHUB_REF="refs/heads/" + branch, GITHUB_EVENT_NAME=event)):
                    gate.check_event()
                    check.assert_called_with(branch, "a", False)
            for case in (dict(GITHUB_REF="refs/tags/dev"), dict(GITHUB_REF="refs/heads/feat"),
                         dict(GITHUB_REPOSITORY="fork/nestix"), dict(GITHUB_SHA="b"), dict(GITHUB_REF="dev"),
                         dict(GITHUB_REF="refs/heads/main"), dict(GITHUB_EVENT_NAME="workflow_dispatch"),
                         dict(GITHUB_EVENT_NAME="pull_request")):
                with self.subTest(case=case), patch.dict(os.environ, dict(env, **case)), self.assertRaises(SystemExit):
                    gate.check_event()

    def test_workflow(self):
        workflow = (gate.ROOT / ".github/workflows/release-checks.yml").read_text()
        self.assertIn("  push:\n    branches: [dev]\n  workflow_dispatch:", workflow)
        self.assertIn("gate: ${{ steps.source.outputs.gate }}", workflow)
        self.assertIn("name: ${{ needs.source.outputs.gate || 'Not a release' }}", workflow)
        self.assertNotIn("name: Nestix release required", workflow)
        for job in ("docs", "linux", "regression", "native"):
            self.assertIn(f"  {job}:\n    needs: source\n    if: needs.source.outputs.gate != ''", workflow)
        self.assertIn("if: always() && needs.source.outputs.gate != ''", workflow)

    def test_classify(self):
        with tempfile.TemporaryDirectory() as tmp:
            target = Path(tmp) / "output"
            env = dict(GITHUB_REF="refs/heads/dev", GITHUB_EVENT_NAME="push", GITHUB_OUTPUT=str(target),
                       GITHUB_REPOSITORY=gate.REPO, GITHUB_SHA="a")
            for title in ("fix: ordinary", TITLE + " extra", "chore(release): v01.1.1", TITLE,
                          "chore(release): v0.1.1"):
                with self.subTest(title=title), patch.dict(os.environ, env), \
                        patch.object(gate, "output", side_effect=["a", title]), \
                        patch.object(gate, "remote_head", return_value="a") as remote:
                    gate.check_event(True)
                    if title in (TITLE, "chore(release): v0.1.1"):
                        self.assertEqual(target.read_text(), "gate=Nestix release required\n")
                    else:
                        remote.assert_not_called()
                        self.assertEqual(target.read_text(), "gate=\n")
                    target.unlink()
            env.update(GITHUB_REF="refs/heads/main", GITHUB_EVENT_NAME="workflow_dispatch")
            with patch.dict(os.environ, env), patch.object(gate, "output", side_effect=["a", TITLE]), \
                    patch.object(gate, "remote_head", return_value="a"):
                gate.check_event(True)
                self.assertEqual(target.read_text(), "gate=Nestix main recheck\n")

    def test_no_push(self):
        for status in ("behind", "diverged", "identical"):
            with patch.object(gate, "output", side_effect=["dev", "", "a", TITLE]), \
                    patch.object(gate, "verify_run"), patch.object(gate, "remote_head", return_value="b"), \
                    patch.object(gate, "github", return_value={"status": status}), patch.object(gate, "run") as push:
                with self.assertRaises(SystemExit):
                    gate.release(41)
                push.assert_not_called()

    def test_promote(self):
        with tempfile.TemporaryDirectory() as tmp:
            remote = str(Path(tmp) / "origin.git")
            work = Path(tmp) / "work"
            subprocess.run(["git", "init", "-q", "--bare", "-b", "main", remote], check=True)
            subprocess.run(["git", "init", "-q", "-b", "dev", work], check=True)
            previous = Path.cwd()
            os.chdir(work)
            try:
                self.promote(remote)
            finally:
                os.chdir(previous)

    def promote(self, remote):
        def git(*args):
            return gate.output("git", *args)

        def head(branch):
            return git("--git-dir", remote, "rev-parse", branch)

        git("config", "user.name", "Test")
        git("config", "user.email", "test@example.org")
        git("config", "commit.gpgsign", "false")
        git("commit", "--allow-empty", "-m", "base")
        git("push", "-q", remote, "HEAD:main")
        base = head("main")
        git("commit", "--allow-empty", "-m", TITLE)
        rev = git("rev-parse", "HEAD")
        def push(*args):
            subprocess.run(args, check=True, capture_output=True, timeout=30, env=dict(os.environ, LC_ALL="C"))

        with patch.object(gate, "run", side_effect=push), patch.object(gate, "REMOTE", remote), patch.object(gate, "verify_run") as verify, \
                patch.object(gate, "github", return_value={"status": "ahead"}) as compare, \
                patch.object(gate, "remote_head", side_effect=head):
            git("push", "-q", remote, "HEAD~1:refs/heads/dev")
            with self.assertRaises(SystemExit):
                gate.release(41)
            self.assertEqual(head("main"), base)
            git("push", "-q", remote, "HEAD:dev")
            with patch.object(gate, "run"):  # Simulate a push that did not update main.
                with self.assertRaises(SystemExit):
                    gate.release(41)
            gate.release(41)
            verify.assert_called_with("dev", rev, 41)
            compare.assert_called_with(f"compare/{base}...{rev}")
            self.assertEqual(head("main"), rev)
            git("checkout", "-q", "-b", "other", base)
            git("commit", "--allow-empty", "-m", "concurrent change")
            git("checkout", "-q", "dev")
            # Concurrent divergent update after preflight: plain Git must still reject the push.
            git("--git-dir", remote, "update-ref", "refs/heads/main", base)
            git("push", "-q", remote, "other:main")
            with self.assertRaises(subprocess.CalledProcessError) as error:
                gate.release(41)
            self.assertIn(b"non-fast-forward", error.exception.stderr)
            self.assertEqual(head("main"), git("rev-parse", "other"))


if __name__ == "__main__":
    unittest.main()
