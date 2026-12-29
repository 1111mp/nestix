"""Partition Go tests without enumerating test names or depending on cached results."""
import argparse
import subprocess as sp
from time import monotonic

COMPILER = "./internal/compiler"
# Go -skip and -run match the same top-level names. Keep the complement
# unfiltered so new tests, examples and fuzz seeds are included by default.
LAYOUT = "TestLayout"
DI = "TestLayoutDI"
SLOW = "^Test(SelectiveLoad|External|Diamond|Dynamic|Filter|Guard|Config|Interceptor)"
GROUPS = {
    "layout-di": ["-run", DI],
    "layout": ["-run", LAYOUT, "-skip", DI],
    "analysis": ["-run", SLOW, "-skip", LAYOUT],
    "other": ["-skip", LAYOUT + "|" + SLOW],
}


def run(*args):
    start = monotonic()
    print("+", *args, flush=True)
    sp.run(args, check=True)
    print(f"{monotonic() - start:.1f}s", flush=True)


def check(group, race=False):
    flags = ["go", "test", "-mod=readonly", "-count=1", "-timeout=20m"]
    if race:
        flags.append("-race")
    if group == "packages":
        packages = sp.check_output(["go", "list", "-mod=readonly", "./..."], text=True).splitlines()
        packages.remove("github.com/1111mp/nestix/internal/compiler")
        if not packages:
            raise RuntimeError("empty package list")
        run(*flags, *packages)
    elif group == "nonlayout":
        run(*flags, "-skip", LAYOUT, COMPILER)
    elif group == "layouts":
        run(*flags, "-run", LAYOUT, COMPILER)
    else:
        run(*flags, *GROUPS[group], COMPILER)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("group", choices=[*GROUPS, "packages", "nonlayout", "layouts"])
    parser.add_argument("--race", action="store_true")
    args = parser.parse_args()
    check(args.group, args.race)
