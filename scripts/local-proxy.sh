# Sourced from the repository root with a fresh absolute $tmp directory.
# Keep the production snapshot identical for make try and make shop.
module=github.com/1111mp/gin-app
version=v0.0.0-t07
proxy="$tmp/proxy/$module/@v"
src="$tmp/src/$module@$version"
mkdir -p "$proxy" "$src"
cp go.mod go.sum LICENSE "$src/"
# Include production files only, never secrets or fixtures.
for dir in . route internal/runtime internal/adapter/gin internal/launch internal/cli internal/watcher internal/compiler cmd/ginapp; do
    mkdir -p "$src/$dir"
    for file in "$dir"/*.go; do
        case "$file" in *_test.go) continue;; esac
        cp "$file" "$src/$dir/"
    done
done
cp -R internal/cli/templates "$src/internal/cli/"
printf '%s\n' "$version" >"$proxy/list"
printf '{"Version":"%s","Time":"2026-12-23T00:00:00Z"}\n' "$version" >"$proxy/$version.info"
cp go.mod "$proxy/$version.mod"
(cd "$tmp/src" && zip -q -r -D "$proxy/$version.zip" "$module@$version")
