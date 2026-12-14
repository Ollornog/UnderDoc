#!/usr/bin/env bash
# Starts the search engines the tests run against (ADR-24), each in a throwaway container with a name and a port of its
# own, so that parallel runs never meet. The images are the pins of deploy/compose.yml, the one place Dependabot moves.
#
#   eval "$(scripts/search-engines.sh start)"   starts Meilisearch and OpenSearch, waits until both answer, prints the
#                                               variables to export
#   scripts/search-engines.sh start opensearch  starts only the engines named (meilisearch, opensearch)
#   scripts/search-engines.sh stop <run>        removes the containers of a run (the run is in UNDERDOC_SEARCH_RUN)
#
# scripts/check.sh does not call it directly: scripts/_with_engines.sh starts the engines each test binary needs right
# before it runs and removes them right after (T-72).
#
# Without Docker it fails and says so: a skipped search test is not a green one.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."

fail() { printf '✗ %s\n' "$1" >&2; exit 1; }

# Docker as this shell may use it: directly, or through the docker group of an older login (sg). Found out once per run
# of this script: docker info is slow on a busy host, and asked before every call it was the busiest call of all.
DOCK=""
dock() {
    if [[ -z "$DOCK" ]]; then
        if docker info >/dev/null 2>&1; then
            DOCK=direct
        elif command -v sg >/dev/null && sg docker -c 'docker info' >/dev/null 2>&1; then
            DOCK=sg
        else
            return 127
        fi
    fi
    if [[ "$DOCK" == direct ]]; then
        docker "$@"
    else
        sg docker -c "docker $(printf '%q ' "$@")"
    fi
}

# image <meilisearch|opensearch> — the pin of that service in deploy/compose.yml.
image() {
    local repo
    case "$1" in
        meilisearch) repo="getmeili/meilisearch" ;;
        opensearch) repo="opensearchproject/opensearch" ;;
        *) fail "no such engine: $1" ;;
    esac
    local pin
    pin="$(sed -n "s#^    image: \\($repo:.*\\)\$#\\1#p" deploy/compose.yml)"
    [[ -n "$pin" ]] || fail "deploy/compose.yml pins no $repo"
    printf '%s\n' "$pin"
}

# wait_for <name> <url> — until the address answers, as long as the container runs (T-72). A container that ended (it
# runs with --rm, so it is gone) fails at once, with the end of its log. The wait follows the container, not a clock: on
# a host under load (2026-12-14, load 40 to 54 on 12 cores, three OpenSearch of parallel runs at once) OpenSearch took
# longer than the two minutes this wait used to give, while it was still starting. START_LIMIT is only the emergency
# brake for a container that runs and never answers.
START_LIMIT=300
wait_for() {
    local name="$1" url="$2" deadline=$((SECONDS + START_LIMIT))
    until curl -fsS -o /dev/null "$url" 2>/dev/null; do
        if [[ "$(dock inspect -f '{{.State.Running}}' "$name" 2>/dev/null)" != true ]]; then
            printf '✗ %s has ended before it answered\n' "$name" >&2
            dock logs "$name" 2>&1 | tail -20 >&2 || true
            return 1
        fi
        if ((SECONDS > deadline)); then
            printf '✗ %s runs but has not answered within %d s\n' "$name" "$START_LIMIT" >&2
            dock logs "$name" 2>&1 | tail -20 >&2 || true
            return 1
        fi
        sleep 0.5
    done
}

port() { dock port "$1" "$2/tcp" | head -1 | sed 's/.*://'; }

start() {
    local want=("$@") e
    ((${#want[@]} > 0)) || want=(meilisearch opensearch)
    for e in "${want[@]}"; do
        [[ "$e" == meilisearch || "$e" == opensearch ]] || fail "no such engine: $e"
    done
    dock info >/dev/null 2>&1 || fail "the search tests need Docker for Meilisearch and OpenSearch: start Docker, or set UNDERDOC_TEST_MEILISEARCH_URL and UNDERDOC_TEST_OPENSEARCH_URL to running engines"
    local run="ud-search-$$-$RANDOM"
    local meili="$run-meilisearch" opensearch="$run-opensearch" meili_url="" opensearch_url=""
    if wants meilisearch "${want[@]}"; then
        dock run -d --rm --name "$meili" --label underdoc-search-test="$run" -p 127.0.0.1::7700 \
            -e MEILI_NO_ANALYTICS=true -e MEILI_ENV=development "$(image meilisearch)" >/dev/null ||
            { stop "$run"; fail "Meilisearch does not start"; }
        meili_url="http://127.0.0.1:$(port "$meili" 7700)"
    fi
    # OpenSearch without its security plugin: it listens on loopback only, for the tests. Half a gigabyte of heap is
    # plenty for the corpus. The disk watermarks are off: they look at the disk of the host, and above 90 % OpenSearch
    # refuses to create an index, so a test would depend on how full the machine is. deploy/compose.yml keeps them.
    if wants opensearch "${want[@]}"; then
        dock run -d --rm --name "$opensearch" --label underdoc-search-test="$run" -p 127.0.0.1::9200 \
            -e discovery.type=single-node -e DISABLE_SECURITY_PLUGIN=true -e DISABLE_INSTALL_DEMO_CONFIG=true \
            -e cluster.routing.allocation.disk.threshold_enabled=false \
            -e OPENSEARCH_JAVA_OPTS="-Xms512m -Xmx512m" "$(image opensearch)" >/dev/null ||
            { stop "$run"; fail "OpenSearch does not start"; }
        opensearch_url="http://127.0.0.1:$(port "$opensearch" 9200)"
    fi
    if [[ -n "$meili_url" ]]; then
        wait_for "$meili" "$meili_url/health" || { stop "$run"; fail "Meilisearch does not answer"; }
    fi
    if [[ -n "$opensearch_url" ]]; then
        wait_for "$opensearch" "$opensearch_url/_cluster/health?wait_for_status=yellow&timeout=1s" || { stop "$run"; fail "OpenSearch does not answer"; }
    fi
    printf 'export UNDERDOC_SEARCH_RUN=%q\n' "$run"
    [[ -z "$meili_url" ]] || printf 'export UNDERDOC_TEST_MEILISEARCH_URL=%q\n' "$meili_url"
    [[ -z "$opensearch_url" ]] || printf 'export UNDERDOC_TEST_OPENSEARCH_URL=%q\n' "$opensearch_url"
}

# wants <engine> <wanted…> — whether the engine is among the wanted ones.
wants() {
    local e="$1"
    shift
    local w
    for w in "$@"; do [[ "$w" == "$e" ]] && return 0; done
    return 1
}

stop() {
    local run="$1"
    [[ "$run" =~ ^ud-search-[0-9]+-[0-9]+$ ]] || fail "not a run of this script: $run"
    local ids
    # A Docker that does not answer here leaves the containers running: say so, never quietly.
    ids="$(dock ps -aq --filter "label=underdoc-search-test=$run")" ||
        { printf '✗ the containers of %s are not listed; remove those with the label underdoc-search-test=%s\n' "$run" "$run" >&2; return 1; }
    [[ -z "$ids" ]] && return 0
    # One id per line; word splitting is wanted here.
    # shellcheck disable=SC2086
    dock rm -f -v $ids >/dev/null ||
        { printf '✗ the containers of %s are not removed: %s\n' "$run" "$(printf '%s ' $ids)" >&2; return 1; }
}

# Sourced (tests/test_search_engines.py), it only defines its functions.
[[ "${BASH_SOURCE[0]}" == "$0" ]] || return 0
case "${1:-}" in
    start) shift; start "$@" ;;
    stop) [[ $# -eq 2 ]] || fail "usage: $0 stop <run>"; stop "$2" ;;
    *) fail "usage: $0 start [meilisearch] [opensearch] | stop <run>" ;;
esac
