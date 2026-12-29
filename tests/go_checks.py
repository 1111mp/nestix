"""Check the matrix partition against the actual compiler test inventory."""
from pathlib import Path
import re
import subprocess as sp
import sys
import tempfile
import unittest
from unittest.mock import patch

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "scripts"))
import go_checks as ci


def selected(name, flags):
    opts = dict(zip(flags[::2], flags[1::2]))
    return re.search(opts.get("-run", "."), name) and not re.search(opts.get("-skip", "^$"), name)


class GoChecks(unittest.TestCase):
    def test_partition(self):
        names = sp.check_output(["go", "test", "-list", ".", ci.COMPILER], text=True).splitlines()
        names = [n for n in names if n.startswith(("Test", "Example", "Fuzz"))]
        self.assertIn("TestLayoutDIDiagnostics", names)
        for name in names + ["TestNew", "TestLayoutNew", "FuzzNew", "ExampleNew", "TestGuardTestLayout"]:
            groups = [key for key, flags in ci.GROUPS.items() if selected(name, flags)]
            self.assertEqual(len(groups), 1, (name, groups))
            self.assertEqual(groups[0].startswith("layout"), "TestLayout" in name)

    def test_packages_and_race(self):
        packages = "github.com/1111mp/nestix/internal/compiler\nnew/package\n"
        with patch.object(sp, "check_output", return_value=packages), patch.object(ci, "run") as run:
            for group in ["packages", *ci.GROUPS]:
                ci.check(group, race=True)
                args = run.call_args.args
                self.assertIn("-count=1", args)
                self.assertIn("-race", args)
                self.assertIn("-timeout=20m", args)
                self.assertEqual(args[-1], "new/package" if group == "packages" else ci.COMPILER)
                self.assertNotIn("github.com/1111mp/nestix/internal/compiler", args)

    def test_changed_dependency_breaks_warm_build(self):
        # Reuse GOCACHE across runs. Both the newly added package and a later
        # regression in its dependency must reach the package shard.
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / "go.mod").write_text("module github.com/1111mp/nestix\ngo 1.26\n")
            compiler = root / "internal/compiler"
            compiler.mkdir(parents=True)
            dep = compiler / "dep.go"
            dep.write_text("package compiler\nconst Value = 1\n")
            (root / "new_test.go").write_text("""package nestix
import (
    "testing"
    "github.com/1111mp/nestix/internal/compiler"
)
func TestAdded(t *testing.T) {
    if compiler.Value != 1 { t.Error("changed dependency") }
}
""")
            cmd = [sys.executable, "-B", ci.__file__, "packages"]
            sp.run(cmd, cwd=root, check=True, capture_output=True)
            dep.write_text("package compiler\nconst Value = 2\n")
            failed = sp.run(cmd, cwd=root, capture_output=True, text=True)
            self.assertNotEqual(failed.returncode, 0)
            self.assertIn("changed dependency", failed.stdout)


if __name__ == "__main__":
    unittest.main()
