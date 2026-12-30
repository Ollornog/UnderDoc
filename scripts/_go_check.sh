#!/usr/bin/env bash
# The Go part of the gate — from the shared kit (repokit), do not edit by hand.
#
#   scripts/_go_check.sh            gofmt, go mod tidy, go vet, staticcheck, govulncheck, go test -race
#   scripts/_go_check.sh --fast     without govulncheck (network) and without the race detector; no substitute for the gate
#
# Umgebung:
#   GO_PRUEF_TAGS   additional build tags, one separate vet/staticcheck pass per tag (e.g. "embedsite browser"),
#                   so code behind a tag does not go unchecked
#   GO_PRUEF_TIMEOUT  limit of `go test` per package (Go duration, default 30m; Go's own default is 10m)
#   CI_KERNE        packages in parallel (default 2) — the runner's core count, not GOMAXPROCS
#
# Tools: `audit/go.mod` pins staticcheck and govulncheck (a separate module, so their dependencies
# do not end up in the program's module graph; Dependabot bumps it, ecosystem gomod, directory /audit —
# not under /.github: GitHub rejects Dependabot PRs there, dependabot-core #15237).
# If EXACTLY this version is already on the PATH (ci-go), it is used, otherwise it is built from the tools module.
# If neither exists, the suite is red — no skipping.
set -euo pipefail
cd "$(dirname "$0")/.."

FAST=0
[[ "${1:-}" == "--fast" ]] && FAST=1

step() { printf '\n\033[1m▸ %s\033[0m\n' "$1"; }
fail() { printf '\n\033[31m✗ %s\033[0m\n' "$1" >&2; exit 1; }

command -v go >/dev/null || fail "Go sources present, but no Go toolchain on the PATH"
[[ -f go.mod ]] || fail "no go.mod in the root"
WERKZEUG_DIR="audit"
WERKZEUG_MOD="$WERKZEUG_DIR/go.mod"
if [[ ! -f "$WERKZEUG_MOD" && -f .github/audit/go.mod ]]; then
    fail ".github/audit/go.mod is at the old location — repokit sync moves it to $WERKZEUG_MOD (Kit 0.78.0, dependabot-core #15237)"
fi
[[ -f "$WERKZEUG_MOD" ]] || fail "$WERKZEUG_MOD is missing — it pins staticcheck and govulncheck (see the repokit README, Go)"

KERNE="${CI_KERNE:-2}"
[[ "$KERNE" =~ ^[1-9][0-9]*$ ]] || fail "CI_KERNE=$KERNE — expected an integer ≥ 1"
read -r -a TAGS <<<"${GO_PRUEF_TAGS:-}"
# `go test` stops a package after 10 minutes by default; the same limit as the pre-push hook (kit 0.102.0).
GO_TIMEOUT="${GO_PRUEF_TIMEOUT:-30m}"
[[ "$GO_TIMEOUT" =~ ^([0-9]+(\.[0-9]+)?(ns|us|ms|s|m|h))+$ || "$GO_TIMEOUT" == 0 ]] || fail "GO_PRUEF_TIMEOUT=$GO_TIMEOUT — expected a Go duration (e.g. 30m)"

WZ="$(mktemp -d)"
trap 'rm -rf "$WZ"' EXIT

# werkzeug <name> <module> <package> — prints the path of a binary in exactly the pinned version.
werkzeug() {
    local name="$1" modul="$2" paket="$3" soll ist bin
    soll="$(go -C "$WERKZEUG_DIR" list -m -f '{{.Version}}' "$modul")" || fail "$modul not in $WERKZEUG_MOD"
    if bin="$(command -v "$name")"; then
        ist="$(go version -m "$bin" 2>/dev/null | awk -v m="$modul" '$1=="mod" && $2==m {print $3}')"
        if [[ "$ist" == "$soll" ]]; then
            printf '%s' "$bin"
            return
        fi
    fi
    go -C "$WERKZEUG_DIR" build -o "$WZ/$name" "$paket" || fail "$name $soll build"
    printf '%s' "$WZ/$name"
}

step "gofmt — formatting"
UNFORMATIERT="$(gofmt -l . 2>&1 || true)"
[[ -z "$UNFORMATIERT" ]] || fail "not gofmt-compliant:"$'\n'"$UNFORMATIERT"
echo "  all files formatted"

step "go mod tidy — go.mod/go.sum are consistent (program and tools)"
go mod tidy -diff || fail "go.mod/go.sum not tidy (go mod tidy)"
go -C "$WERKZEUG_DIR" mod tidy -diff || fail "$WERKZEUG_MOD not tidy (go -C $WERKZEUG_DIR mod tidy)"
echo "  tidy"

step "go vet"
go vet -p "$KERNE" ./... || fail "go vet"
for t in "${TAGS[@]}"; do go vet -p "$KERNE" -tags "$t" ./... || fail "go vet -tags $t"; done

STATICCHECK="$(werkzeug staticcheck honnef.co/go/tools honnef.co/go/tools/cmd/staticcheck)"
step "staticcheck ($("$STATICCHECK" -version | head -1))"
"$STATICCHECK" ./... || fail "staticcheck"
for t in "${TAGS[@]}"; do "$STATICCHECK" -tags "$t" ./... || fail "staticcheck -tags $t"; done

if [[ $FAST -eq 0 ]]; then
    # Checks modules AND the standard library of the running Go version; red only for reachable code. Needs network
    # (vuln.go.dev). Without network that is an error, not a skip.
    GOVULNCHECK="$(werkzeug govulncheck golang.org/x/vuln golang.org/x/vuln/cmd/govulncheck)"
    step "govulncheck ($("$GOVULNCHECK" -version 2>/dev/null | grep -m1 -i 'scanner' || echo pinned))"
    n="$(go list ./... | wc -l)"
    [[ "$n" -gt 0 ]] || fail "no packages — govulncheck checked nothing"
    "$GOVULNCHECK" ./... || fail "govulncheck"
    for t in "${TAGS[@]}"; do "$GOVULNCHECK" -tags "$t" ./... || fail "govulncheck -tags $t"; done
fi

# -count=1: no test cache, otherwise the second run checks nothing.
if [[ $FAST -eq 1 ]]; then
    step "go test (short, --fast)"
    go test -p "$KERNE" -count=1 -timeout "$GO_TIMEOUT" -short ./... || fail "go test -short"
    printf '\n\033[33m! --fast: govulncheck and race detector skipped. Before pushing, run without --fast.\033[0m\n'
else
    step "go test — with race detector"
    go test -p "$KERNE" -count=1 -timeout "$GO_TIMEOUT" -race ./... || fail "go test -race"
fi
