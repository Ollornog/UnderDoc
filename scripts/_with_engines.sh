#!/usr/bin/env bash
# Runs one test binary with the search engines it needs (ADR-24), started right before it and removed right after (T-72).
#
#   GOFLAGS=-exec=$PWD/scripts/_with_engines.sh go test ./...    scripts/check.sh: go test runs every test binary through it
#   scripts/_with_engines.sh <test binary> [args]                 scripts/browser-test.sh: one part of the browser test
#
# go test runs a test binary in the directory of its package, so the directory says which engines it needs. A package
# without engines runs as it is. Each package that needs engines gets its own, nobody else's: internal/web and
# internal/search/opensearch used to share one OpenSearch, started before gofmt, vet, staticcheck, govulncheck and the
# race build. It rested there for minutes, the host swapped 200 to 500 MB of it out, and under heavy load a test met the
# 30 s timeout of the production client (2026-12-14). Started right before its tests, an engine is warm when asked.
#
# An engine named in the environment (UNDERDOC_TEST_MEILISEARCH_URL, UNDERDOC_TEST_OPENSEARCH_URL) is used as it is and
# not started. Without Docker the start fails and so does the package: a skipped search test is not a green one.
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
(($# > 0)) || { printf '✗ usage: %s <test binary> [args]\n' "$0" >&2; exit 2; }

# The engines each package needs: the packages whose tests call searchtest.URL. tests/test_acceptance.py holds this list
# against the tests.
pkg="${PWD#"$root"/}"
case "$pkg" in
    internal/search/meili | internal/browsertest) need=(meilisearch) ;;
    internal/search/opensearch) need=(opensearch) ;;
    internal/web) need=(meilisearch opensearch) ;;
    *) exec "$@" ;;
esac

start=()
for engine in "${need[@]}"; do
    case "$engine" in
        meilisearch) [[ -n "${UNDERDOC_TEST_MEILISEARCH_URL:-}" ]] || start+=("$engine") ;;
        opensearch) [[ -n "${UNDERDOC_TEST_OPENSEARCH_URL:-}" ]] || start+=("$engine") ;;
    esac
done
((${#start[@]} > 0)) || exec "$@"

engines="$("$root/scripts/search-engines.sh" start "${start[@]}")" ||
    { printf '✗ %s: the search engines do not start (%s)\n' "$pkg" "${start[*]}" >&2; exit 1; }
eval "$engines"
child=""
# cleanup and forward run from traps only, which shellcheck does not follow.
# shellcheck disable=SC2329
cleanup() {
    [[ -z "$child" ]] || kill -KILL "$child" 2>/dev/null || :
    "$root/scripts/search-engines.sh" stop "$UNDERDOC_SEARCH_RUN"
}
trap cleanup EXIT
# go test sends SIGQUIT to a test binary that outlives its limit, so that it prints its goroutines: pass it on, then end
# with the binary. A binary started in the background ignores SIGINT (bash without job control), so an interrupt goes on
# as SIGTERM.
# shellcheck disable=SC2329
forward() {
    kill -s "$1" "$child" 2>/dev/null || :
    local rc=0
    wait "$child" || rc=$?
    child=""
    exit "$rc"
}
trap 'forward TERM' INT TERM
trap 'forward QUIT' QUIT
printf '%s: %s started for this package (%s)\n' "$pkg" "${start[*]}" "$UNDERDOC_SEARCH_RUN" >&2
"$@" &
child=$!
rc=0
wait "$child" || rc=$?
child=""
exit "$rc"
