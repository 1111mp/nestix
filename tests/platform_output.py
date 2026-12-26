"""Exercise the native smoke test's output relay with a Windows CI code page."""
from contextlib import ExitStack
from io import BytesIO, TextIOWrapper
from pathlib import Path
import sys
import unittest
from unittest.mock import patch

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "scripts"))
import platform_check


class PlatformOutput(unittest.TestCase):
    def setUp(self):
        self.output = BytesIO()
        stdout = TextIOWrapper(self.output, encoding="cp1252", errors="strict")
        self.addCleanup(stdout.close)
        stack = ExitStack()
        self.addCleanup(stack.close)
        stack.enter_context(patch.object(sys, "stdout", stdout))
        stack.enter_context(patch.object(platform_check.os, "killpg", create=True))
        self.proc = stack.enter_context(patch.object(platform_check.sp, "Popen")).return_value
        self.proc.returncode = 0

    def test_route_before_ready(self):
        route = "[Routes] GET /users/:id → users.Controller.Get"
        ready = "[Ready] http://127.0.0.1:8080 · 1 route"
        self.proc.stdout = [route + "\n", ready + "\n"]
        with platform_check.server(0, "nestix", "dev") as (expect, _):
            self.assertEqual(expect("[Ready]").rstrip(), ready)
        self.assertEqual(self.output.getvalue().decode("utf-8").splitlines()[:2], [route, ready])

    def test_reader_error_reaches_caller(self):
        def broken_pipe():
            yield "[Dev] Compiling\n"
            raise OSError("reader failed")

        self.proc.stdout = broken_pipe()
        with platform_check.server(0, "nestix", "dev") as (expect, _):
            with self.assertRaisesRegex(OSError, "reader failed"):
                expect("[Ready]")


if __name__ == "__main__":
    unittest.main()
