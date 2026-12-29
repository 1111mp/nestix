import os
import shutil

GO_STUB = """#!/bin/sh
case "$1" in
    list) case " $* " in *" -m "*) ;; *) echo load >>"$TRACE" ;; esac ;;
    build) echo build >>"$TRACE" ;;
esac
exec "$REAL_GO" "$@"
"""


def trace_go(tools):
    # Observe actual Go commands without adding a public debug mode.
    tools.mkdir()
    stub = tools / "go"
    stub.write_text(GO_STUB)
    stub.chmod(0o755)
    trace = tools / "trace"
    env = dict(os.environ, TRACE=str(trace), REAL_GO=shutil.which("go"), GOFLAGS="",
               PATH=str(tools) + os.pathsep + os.environ["PATH"], GIN_MODE="release", NO_COLOR="1")
    return trace, env
