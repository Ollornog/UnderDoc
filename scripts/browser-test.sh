#!/usr/bin/env bash
# The browser test (internal/browsertest, tag browser) in parts, one after the other.
#
#   scripts/browser-test.sh
#
# The package runs its tests one after the other, each with a Chrome of its own: 430 to 540 s on a quiet machine
# (2026-12-14), and on a loaded one it ran past the 10 minutes go test gives a test binary by default. A larger limit for
# the whole package would only move that edge: every new test eats into it, and a hang shows only after the limit.
# Instead the binary is built once and run in parts of at most PER_PART tests, each part with its own limit. A part of
# 40 tests takes about 150 to 170 s; the limit of 10 minutes leaves it three and a half times that for a loaded host.
# The number of parts grows with the tests, so a part does not; only tests that each get slower could reach the limit.
# One after the other, not side by side: the parts would load the host as much as the tests they are meant to calm.
# Each part runs through scripts/_with_engines.sh, which gives it a Meilisearch of its own for its search tests, started
# right before the part and removed after it (T-72); it starts in a second.
set -euo pipefail
cd "$(dirname "$0")/.."

PER_PART=40
LIMIT=10m

fail() { printf '✗ %s\n' "$1" >&2; exit 1; }

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
go test -c -tags browser -o "$work/browsertest.test" ./internal/browsertest/ || fail "the browser test does not build"

# The tests as go test would run them, in their order. Names are Go identifiers, so they go into -test.run as they are.
cd internal/browsertest
mapfile -t tests < <("$work/browsertest.test" -test.list '.*' | grep -E '^Test')
total=${#tests[@]}
((total > 0)) || fail "the browser test lists no tests"
for name in "${tests[@]}"; do
    [[ "$name" =~ ^Test[A-Za-z0-9_]*$ ]] || fail "not a plain test name: $name"
done

parts=$(((total + PER_PART - 1) / PER_PART))
size=$(((total + parts - 1) / parts))
ran=0
for ((p = 0; p < parts; p++)); do
    chunk=("${tests[@]:p*size:size}")
    ((${#chunk[@]} > 0)) || continue
    pattern="^($(IFS='|'; printf '%s' "${chunk[*]}"))\$"
    start=$SECONDS
    printf '  part %d of %d: %d tests, %s to %s\n' $((p + 1)) "$parts" "${#chunk[@]}" "${chunk[0]}" "${chunk[-1]}"
    ../../scripts/_with_engines.sh "$work/browsertest.test" -test.run "$pattern" -test.timeout "$LIMIT" || fail "browser test, part $((p + 1)) of $parts"
    printf '  part %d of %d: %d s\n' $((p + 1)) "$parts" $((SECONDS - start))
    ran=$((ran + ${#chunk[@]}))
done
# Every listed test ran in exactly one part: a part left out would pass the suite without its tests.
((ran == total)) || fail "the parts ran $ran of $total tests"
echo "  browser test: $total tests in $parts parts"
