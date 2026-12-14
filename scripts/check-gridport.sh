#!/usr/bin/env bash
# The Go part of the gate for gridport (gridport/, T-13), a module of its own: `go vet ./...` and the other steps of
# scripts/_go_check.sh stop at its go.mod, so it gets them here: go mod tidy, go vet, staticcheck, govulncheck and its
# tests with the race detector. gofmt already covers it (gofmt -l . in scripts/_go_check.sh). The tools are the ones
# audit/go.mod pins.
#
#   scripts/check-gridport.sh            everything
#   scripts/check-gridport.sh --fast     without govulncheck and the race detector
#
# Once gridport has a repository of its own (gridport/README.md), this script goes, with the step in scripts/check.sh.
set -euo pipefail
cd "$(dirname "$0")/.."

FAST=0
[[ "${1:-}" == "--fast" ]] && FAST=1

step() { printf '\n\033[1m▸ %s\033[0m\n' "$1"; }
fail() { printf '\n\033[31m✗ %s\033[0m\n' "$1" >&2; exit 1; }

[[ -f gridport/go.mod ]] || fail "gridport/go.mod is missing"
tools="$(mktemp -d)"
trap 'rm -rf "$tools"' EXIT

step "gridport: go mod tidy"
go -C gridport mod tidy -diff || fail "gridport/go.mod not tidy (go -C gridport mod tidy)"

step "gridport: go vet"
go -C gridport vet ./... || fail "gridport: go vet"

step "gridport: staticcheck (pinned in audit/go.mod)"
go -C audit build -o "$tools/staticcheck" honnef.co/go/tools/cmd/staticcheck || fail "staticcheck build"
(cd gridport && "$tools/staticcheck" ./...) || fail "gridport: staticcheck"

if [[ $FAST -eq 0 ]]; then
    step "gridport: govulncheck (pinned in audit/go.mod)"
    go -C audit build -o "$tools/govulncheck" golang.org/x/vuln/cmd/govulncheck || fail "govulncheck build"
    (cd gridport && "$tools/govulncheck" ./...) || fail "gridport: govulncheck"
    step "gridport: go test with the race detector"
    go -C gridport test -count=1 -race ./... || fail "gridport: go test -race"
else
    step "gridport: go test (short, --fast)"
    go -C gridport test -count=1 -short ./... || fail "gridport: go test -short"
fi
