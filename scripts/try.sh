#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
export GOWORK=off
# Refuse existing paths (including symlinks) before writing anything.
tmp=$(python3 - "${TRY_DIR:-$HOME/nestix-try}" <<'PY'
from pathlib import Path
import sys

dest = Path(sys.argv[1])
root = dest.parent.resolve(strict=True) / dest.name
if not dest.is_absolute() or Path.cwd() in root.parents or any(c in str(root) for c in ":\n\r"):
    sys.exit("Choose an absolute TRY_DIR outside the repository without colons or line breaks.")
try:
    root.mkdir(mode=0o700)
except FileExistsError:
    sys.exit(f"{root} already exists. Nothing changed. To start fresh, choose another TRY_DIR.")
print(root)
PY
)
printf 'Creating local preview in %s\n' "$tmp"
. ./scripts/local-proxy.sh
# Prefer cached downloads, then use the user's configured third-party proxy.
cache=$(go env GOMODCACHE)
proxy_urls=$(python3 - "$tmp/proxy" "$cache/cache/download" <<'PY'
from pathlib import Path
import sys
print(",".join(Path(p).as_uri() for p in sys.argv[1:]))
PY
)
export GOPROXY="$proxy_urls,$(go env GOPROXY)"
export GOMODCACHE="$tmp/modcache" GONOSUMDB="$module" GONOPROXY=none
GOBIN="$tmp/tools" go install "$module/cmd/nestix@$version"
cd "$tmp"
"$tmp/tools/nestix" new shop
# Use the already populated cache in subsequent shells, without changing go env.
cat >activate <<'ACTIVATE'
# Source this from the shop directory in a dedicated shell.
export GOWORK=off
export GOMODCACHE="$(cd .. && pwd -P)/modcache"
export PATH="$(cd .. && pwd -P)/tools:$PATH"
ACTIVATE
python3 - <<'PY'
from pathlib import Path
from shlex import quote
print(f"""
cd {quote(str(Path.cwd() / 'shop'))}
. ../activate
nestix g module users
# Import shop/internal/users and add users.Module to AppModule.Imports
# in app.module.go (see docs/guides/getting-started.md), then run:
nestix dev
# In a second terminal: curl -i http://localhost:8080/api/users/u1
# After Ctrl+C:
nestix test
nestix build
""")
PY
