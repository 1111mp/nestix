#!/usr/bin/env bash
# Always run from the candidate checkout. During recovery only the orchestration
# comes from dev. All tests, including workflow assertions, belong to the tag.
set -euo pipefail
export GOWORK=off
tools=$(dirname "$0")
case "${1:-all}" in
  rehearsal)
    # The candidate's file-only proxy must also serve dependencies of dependency
    # tests. A warm setup-go cache can hide missing downloads after sharding.
    if [[ -n ${RELEASE_SHA:-} ]]; then
      test "$(git rev-parse HEAD)" = "$RELEASE_SHA"
    fi
    cache=$(mktemp -d)
    trap 'chmod -R u+w "$cache"; rm -rf "$cache"' EXIT
    export GOMODCACHE="$cache"
    go mod download
    go mod tidy -diff
    python3 -B scripts/release_check.py
    exit 0 ;;
  layouts|nonlayout) exec python3 -B "$tools/go_checks.py" "$1" ;;
  all|packages) ;;
  *) exit 2 ;;
esac
files=$(git ls-files -z -- '*.go' | xargs -0 gofmt -l --)
if [[ -n "$files" ]]; then printf '%s\n' "$files"; exit 1; fi
python3 -B tests/ci_scope.py
python3 -B tests/release_gate.py
python3 -B tests/platform_output.py
if [[ -f tests/go_checks.py ]]; then python3 -B tests/go_checks.py; fi
go vet -mod=readonly ./...
if [[ ${1:-all} == all ]]; then
  go test -mod=readonly -count=1 ./...
else
  python3 -B "$tools/go_checks.py" packages
fi
# Release runs the same workspace tests in make examples.
if [[ ${GITHUB_EVENT_NAME:-} == pull_request || ${1:-all} == all ]]; then
  python3 -B tests/examples.py --workspace-only
fi
