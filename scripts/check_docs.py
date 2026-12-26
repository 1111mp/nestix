"""Check tracked Markdown as UTF-8 and verify inline local file links offline."""

from pathlib import Path
import re
import subprocess
from urllib.parse import unquote, urlsplit


def check(path):
    fence = None
    for number, line in enumerate(path.read_text(encoding="utf-8").splitlines(), 1):
        marker = re.match(r"^ {0,3}(`{3,}|~{3,})", line)
        if fence:
            if line.strip().startswith(fence) and not line.strip().strip(fence[0]):
                fence = None
            continue
        if marker:
            fence = marker[1]
            continue
        if line.startswith(("<<<<<<< ", ">>>>>>> ")):
            yield f"{path}:{number}: possible merge conflict"
        for link in re.findall(r"\]\(([^\s)]+)", re.sub(r"`[^`]*`", "", line)):
            url = urlsplit(link.strip("<>"))
            if url.scheme or url.netloc or not url.path:
                continue
            dest = unquote(url.path)
            target = Path(dest.lstrip("/")) if dest.startswith("/") else path.parent / dest
            if not target.exists():
                yield f"{path}:{number}: missing {link}"
    if fence:
        yield f"{path}: unclosed code fence"


if __name__ == "__main__":
    files = subprocess.check_output(["git", "ls-files", "-z", ":(icase)*.md"]).split(b"\0")[:-1]
    errors = [error for name in files for error in check(Path(name.decode()))]
    if errors:
        raise SystemExit("\n".join(errors))
    print(f"Checked {len(files)} Markdown files")
