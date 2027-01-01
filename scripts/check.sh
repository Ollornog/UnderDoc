#!/usr/bin/env bash
# The gate before every push and merge: repository hygiene, the JavaScript part (the web editor built from its lockfile
# and compared with the bundle, its tests), then the Go part (gofmt, tidy, vet, staticcheck, govulncheck, tests with the
# race detector), the browser test and the services with a real gate (scripts/check-services.sh, needs Docker).
#
#   scripts/check.sh                 everything
#   scripts/check.sh --fast          without govulncheck and the race detector (short loop while building)
#   scripts/check.sh --part <name>   one part of PARTS, as the CI runs them side by side (ci.yml)
#
# Repeatable: no state stays behind.
set -euo pipefail
cd "$(dirname "$0")/.."

step() { printf '\n\033[1m▸ %s\033[0m\n' "$1"; }
fail() { printf '\n\033[31m✗ %s\033[0m\n' "$1" >&2; exit 1; }

# The parts, in the order a run without --part takes them. ci.yml has one job per part (tests/test_acceptance.py holds
# the two lists together): a new part needs both.
PARTS="hygiene go browser"

FAST=0
PART=all
while (($# > 0)); do
    case "$1" in
        --fast) FAST=1 ;;
        --part)
            [[ " $PARTS " == *" ${2:-} "* && -n "${2:-}" ]] || fail "--part needs one of: $PARTS"
            PART="$2"
            shift
            ;;
        *) fail "unknown argument: $1 (scripts/check.sh [--fast] [--part ${PARTS// /|}])" ;;
    esac
    shift
done
# --fast has no browser test: asked for alone, it would be green without a check.
[[ $FAST -eq 0 || "$PART" != browser ]] || fail "--part browser does not go with --fast"
want() { [[ "$PART" == all || "$PART" == "$1" ]]; }

PY="$(command -v python3 || true)"
[[ -n "$PY" ]] || fail "python3 is missing (needed for the hygiene base)"
export PYTHONDONTWRITEBYTECODE=1

# Text fast path (kit): a text-only change runs just the hygiene including the text checks. In the CI that is the part
# hygiene; the other parts say so and end green (no `if:` on their jobs: a skipped job would pass as a green check).
if grund="$(scripts/_nur_text.sh)"; then
    step "$grund"
    want hygiene || { echo "  part $PART: nothing to do, the text checks run in the part hygiene"; exit 0; }
    "$PY" tests/test_repo.py || fail "repository hygiene"
    exit 0
fi
step "$grund"

# The search tests run against real engines in throwaway containers (ADR-24). They start right before the tests that
# need them, not here: go test runs every test binary through scripts/_with_engines.sh, which starts the engines of its
# package and removes them after it (T-72). Started here, they rested through vet, staticcheck, govulncheck and the race
# build, and the host swapped them out. Without Docker the packages fail: a skipped search test is not a green one.
# Engines already running can be named instead (scripts/search-engines.sh); the space-separated GOFLAGS cannot carry a
# path with a blank.
GO_TEST_EXEC="-exec=$PWD/scripts/_with_engines.sh"

# The browser test and the tests of the office module, Mailpit and the gate (scripts/check-services.sh) sit behind tags, so
# they also have to pass vet and staticcheck explicitly.
export GO_PRUEF_TAGS="browser office mailpit gate"
# Packages whose tests need the search engines (Meilisearch, OpenSearch via internal/search/searchtest). The pre-push hook of
# the sprint lane (kit >= 0.98.0) does not run go test through scripts/_with_engines.sh, so it only compiles these tests there
# and says they were not run; the full suite (closing PR, main) still runs them against real engines. PostgreSQL is not
# listed: internal/db/pgtest starts its own server.
export GO_PRUEF_OHNE_TEST="internal/search/meili internal/search/opensearch internal/web"

part_hygiene() {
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

    step "The search engines start as long as their container runs, and are removed (tests/test_search_engines.py, with mutations)"
    "$PY" tests/test_search_engines.py || fail "search engines (scripts/search-engines.sh)"

    step "LibreOffice image of T-1 has an acceptance (tests/test_t1_image.py, with mutations)"
    "$PY" tests/test_t1_image.py || fail "LibreOffice image (T-1)"

    step "docker and docker_compose are accepted, Go licences wired (tests/test_acceptance.py, with mutations)"
    "$PY" tests/test_acceptance.py || fail "acceptances"

    if command -v shellcheck >/dev/null; then
        step "shellcheck"
        shellcheck scripts/*.sh || fail "shellcheck"
    fi

    # The services next to UnderDoc (docs/services.md): the Compose file is valid, with every profile.
    step "deploy/compose.yml, deploy/samba/compose.yml, deploy/gate/compose.yml"
    MEILI_MASTER_KEY=check docker compose -f deploy/compose.yml --profile opensearch --profile office config -q ||
        fail "deploy/compose.yml (docker compose config)"
    docker compose -f deploy/samba/compose.yml config -q || fail "deploy/samba/compose.yml (docker compose config)"
    TS_AUTH_HOST=auth.example.com TS_APP_HOST=wiki.example.com UNDERDOC_DB_PASSWORD=check \
        UNDERDOC_GATE_CADDY_IP=192.0.2.200 UNDERDOC_EDGE_CADDY_IP=198.51.100.200 \
        docker compose --env-file /dev/null -f deploy/gate/compose.yml config -q || fail "deploy/gate/compose.yml (docker compose config)"
}

# What the Go code is built from besides its own sources, needed by every part that compiles it: the binary embeds the
# bundles and the licence notices, and the browser test runs the bundles.
BUILT=0
generated() {
    ((BUILT == 0)) || return 0
    BUILT=1
    step "JavaScript: the bundles come from the lockfiles"
    scripts/build-js.sh || fail "JavaScript"

    step "Go licences: a notice for every module the binary links (cmd/golicenses)"
    go run ./cmd/golicenses || fail "Go licences (a module without a licence file?)"

    [[ "$PWD" != *[[:space:]]* ]] || fail "the repository path contains a blank: GOFLAGS cannot name scripts/_with_engines.sh"
}

part_go() {
    generated
    if [[ $FAST -eq 1 ]]; then
        GOFLAGS="${GOFLAGS:+$GOFLAGS }$GO_TEST_EXEC" scripts/_go_check.sh --fast
    else
        GOFLAGS="${GOFLAGS:+$GOFLAGS }$GO_TEST_EXEC" scripts/_go_check.sh
    fi
}

part_browser() {
    [[ $FAST -eq 0 ]] || return 0
    generated
    # In parts with a limit each (scripts/browser-test.sh): the whole package came close to the 10 minutes of go test.
    step "Browser test (scripts/browser-test.sh, in parts)"
    scripts/browser-test.sh || fail "browser test"
}

# Not `want x && part_x`: that would switch errexit off inside the function.
for name in $PARTS; do
    if want "$name"; then
        "part_$name"
    fi
done

# The services of deploy/compose.yml and a real gate (TinySesam) against the clients of UnderDoc, as the CI runs them
# (T-55): a contract error of the gate's client showed only in the CI before (B-8). The CI runs the same script as the
# step Services of ci.yml, so it runs here outside GitHub Actions only, and without --part.
if [[ "$PART" == all && $FAST -eq 0 && -z "${GITHUB_ACTIONS:-}" ]]; then
    step "Services and a real gate (scripts/check-services.sh, as the CI)"
    scripts/check-services.sh || fail "services (scripts/check-services.sh)"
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
