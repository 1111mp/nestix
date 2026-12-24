# Sourced from the repository root with a fresh absolute $tmp directory.
# Keep the production snapshot identical for make try and make shop.
module=github.com/1111mp/gin-app
version=v0.0.0-t07
proxy="$tmp/proxy/$module/@v"
src="$tmp/src/$module@$version"
python3 scripts/local_proxy.py "$tmp"
