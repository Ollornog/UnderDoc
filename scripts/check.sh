#!/usr/bin/env bash
# The gate before every push and merge: repository hygiene, the JavaScript part (the web editor built from its lockfile
# and compared with the bundle, its tests), then the Go part (gofmt, tidy, vet, staticcheck, govulncheck, tests with the
# race detector), the browser test and the services with a real gate (scripts/check-services.sh, needs Docker).
#
#   scripts/check.sh            everything
#   scripts/check.sh --fast     without govulncheck and the race detector (short loop while building)
#
# Repeatable: no state stays behind.
set -euo pipefail
cd "$(dirname "$0")/.."

FAST=0
[[ "${1:-}" == "--fast" ]] && FAST=1

step() { printf '\n\033[1m▸ %s\033[0m\n' "$1"; }
fail() { printf '\n\033[31m✗ %s\033[0m\n' "$1" >&2; exit 1; }

PY="$(command -v python3 || true)"
[[ -n "$PY" ]] || fail "python3 is missing (needed for the hygiene base)"
export PYTHONDONTWRITEBYTECODE=1

# Text fast path (kit): a text-only change runs just the hygiene including the text checks.
if grund="$(scripts/_nur_text.sh)"; then
    step "$grund"
    "$PY" tests/test_repo.py || fail "repository hygiene"
    exit 0
fi
step "$grund"

# Unused dependencies (kit 0.73.0, PO 2026-11-27): the app carries only what it uses. Allow list with reasons:
# .github/abhaengigkeiten.json. Fetches pinned tools (deptry, cargo-machete), so it runs here, not in the hook.
step "Unused dependencies (kit, scripts/_abhaengigkeiten.py)"
"$PY" scripts/_abhaengigkeiten.py || fail "unused dependencies (scripts/_abhaengigkeiten.py)"

step "Repository hygiene (kit)"
"$PY" tests/test_repo.py || fail "repository hygiene"

step "Renovate moves the Samba pin (tests/test_renovate.py, with mutations)"
"$PY" tests/test_renovate.py || fail "Renovate configuration"

step "Shell scripts: no grep -q behind a pipe under pipefail (tests/test_scripts.py, with mutations)"
"$PY" tests/test_scripts.py || fail "shell scripts"

step "LibreOffice image of T-1 has an acceptance (tests/test_t1_image.py, with mutations)"
"$PY" tests/test_t1_image.py || fail "LibreOffice image (T-1)"

step "docker and docker_compose are accepted, Go licences wired (tests/test_acceptance.py, with mutations)"
"$PY" tests/test_acceptance.py || fail "acceptances"

if command -v shellcheck >/dev/null; then
    step "shellcheck"
    shellcheck scripts/*.sh || fail "shellcheck"
fi

# Before the Go part: the binary embeds the bundles, and the browser test runs them.
step "JavaScript: the bundles come from the lockfiles"
scripts/build-js.sh || fail "JavaScript"

step "Go licences: a notice for every module the binary links (cmd/golicenses)"
go run ./cmd/golicenses || fail "Go licences (a module without a licence file?)"

# The search tests run against real engines in throwaway containers (ADR-24). Without Docker this fails: a skipped
# search test is not a green one. Engines already running can be named instead (scripts/search-engines.sh).
if [[ -z "${UNDERDOC_TEST_MEILISEARCH_URL:-}" || -z "${UNDERDOC_TEST_OPENSEARCH_URL:-}" ]]; then
    step "Search engines in containers"
    engines="$(scripts/search-engines.sh start)" || fail "search engines (they need Docker, see scripts/search-engines.sh)"
    eval "$engines"
    trap 'scripts/search-engines.sh stop "$UNDERDOC_SEARCH_RUN"' EXIT
    echo "  Meilisearch at $UNDERDOC_TEST_MEILISEARCH_URL, OpenSearch at $UNDERDOC_TEST_OPENSEARCH_URL"
fi

# The services next to UnderDoc (docs/services.md): the Compose file is valid, with every profile.
step "deploy/compose.yml, deploy/samba/compose.yml"
MEILI_MASTER_KEY=check docker compose -f deploy/compose.yml --profile opensearch --profile office config -q ||
    fail "deploy/compose.yml (docker compose config)"
docker compose -f deploy/samba/compose.yml config -q || fail "deploy/samba/compose.yml (docker compose config)"

# The browser test and the tests of the office module and Mailpit (scripts/check-services.sh) sit behind tags, so they also have to
# pass vet and staticcheck explicitly.
export GO_PRUEF_TAGS="browser office mailpit"
# Packages whose tests need the search engines (Meilisearch, OpenSearch via internal/search/searchtest). The pre-push hook of
# the sprint lane (kit >= 0.98.0) runs before this script has started any engine, so it only compiles these tests there
# and says they were not run; the full suite (closing PR, main) still runs them against real engines. PostgreSQL is not
# listed: internal/db/pgtest starts its own server.
export GO_PRUEF_OHNE_TEST="internal/search/meili internal/search/opensearch internal/web"
if [[ $FAST -eq 1 ]]; then
    scripts/_go_check.sh --fast
else
    scripts/_go_check.sh
    # In parts with a limit each (scripts/browser-test.sh): the whole package came close to the 10 minutes of go test.
    step "Browser test (scripts/browser-test.sh, in parts)"
    scripts/browser-test.sh || fail "browser test"
    # The services of deploy/compose.yml and a real gate (TinySesam) against the clients of UnderDoc, as the CI runs them
    # (T-55): a contract error of the gate's client showed only in the CI before (B-8). The CI runs the same script as
    # its own step Services (ci.yml), so it runs here outside the CI only.
    if [[ -n "${GITHUB_ACTIONS:-}" ]]; then
        step "Services: the step Services of ci.yml runs scripts/check-services.sh"
    else
        step "Services and a real gate (scripts/check-services.sh, as the CI)"
        scripts/check-services.sh || fail "services (scripts/check-services.sh)"
    fi
fi

step "Residue check"
rc=0
scripts/_residue_check.sh check || rc=$?
case "$rc" in
    0) : ;;
    2) printf '\033[33m! residue undecidable (working tree was already modified)\033[0m\n' ;;
    *) fail "residue check" ;;
esac

printf '\n\033[32m✓ all green\033[0m\n'
