#!/usr/bin/env bash
# Acceptance of the LibreOffice image of the T-1 measurement (scripts/t1/Dockerfile.libreoffice), so Dependabot may move
# its base: the image builds, LibreOffice answers (`soffice --version`), converts a table and a text headless (the core of
# scripts/t1/save.py), python3-uno loads and the kernel's SMB client (mount.cifs) is there. The measurement itself
# (scripts/t1-libreoffice.sh) mounts a share and stays a thing to run by hand.
#
# Not a path-filtered workflow (a required check that never starts blocks for good): the step runs in every CI and decides
# here. With T1_IMAGE_BASE set to a git revision (a pull request: its base; a push: the commit before) nothing is built
# while scripts/t1/ and this script are unchanged against it, and the step ends green with a line that says so. Without
# it (nightly run, by hand) the image is always built, so a pin that Debian backports dropped is seen the next night.
#
#   sg docker -c scripts/check-t1-image.sh                  build and check
#   T1_IMAGE_BASE=origin/main scripts/check-t1-image.sh     only when scripts/t1/ changed against that revision
#   T1_IMAGE_CONTEXT=<dir>                                  another build context (the tests of the check corrupt a copy)
set -euo pipefail
cd "$(dirname "$0")/.."

fail() { printf '✗ %s\n' "$1" >&2; exit 1; }

context="${T1_IMAGE_CONTEXT:-scripts/t1}"
if [[ -n "${T1_IMAGE_BASE:-}" ]] && [[ -z "${T1_IMAGE_CONTEXT:-}" ]]; then
    # Exit 0: nothing differs; 1: something does; more: the revision is not there (a forced push), then the image is built.
    status=0
    git diff --quiet "$T1_IMAGE_BASE" HEAD -- scripts/t1 scripts/check-t1-image.sh || status=$?
    if [[ "$status" -eq 0 ]]; then
        printf '✓ LibreOffice image of T-1: scripts/t1 unchanged against %s, not built\n' "$T1_IMAGE_BASE"
        exit 0
    fi
fi

docker info >/dev/null 2>&1 || fail "the check of the LibreOffice image needs Docker (locally: sg docker -c scripts/check-t1-image.sh)"
image="underdoc-t1-lo-check:$$-$RANDOM"
work="$(mktemp -d)"
cleanup() {
    docker rmi -f "$image" >/dev/null 2>&1 || true
    rm -rf "$work"
}
trap cleanup EXIT

docker build --quiet -f "$context/Dockerfile.libreoffice" -t "$image" "$context" >/dev/null || fail "the LibreOffice image does not build"

printf 'a;b\n1;2\n' >"$work/in.csv"
printf 'one line of text\n' >"$work/in.txt"
# A throwaway container as this user (so the files in $work are removable), the directory of this run its only mount.
# shellcheck disable=SC2016 # expanded inside the container
docker run --rm --user "$(id -u):$(id -g)" -e HOME=/tmp --entrypoint sh -v "$work:/work" "$image" -c '
    set -e
    soffice --headless --version
    python3 -c "import uno; from com.sun.star.beans import PropertyValue"
    command -v mount.cifs
    cd /work
    soffice -env:UserInstallation=file:///tmp/lo --headless --convert-to xlsx --outdir /work in.csv
    soffice -env:UserInstallation=file:///tmp/lo --headless --convert-to docx --outdir /work in.txt
    test -s /work/in.xlsx && test -s /work/in.docx' >"$work/out.log" 2>&1 ||
    { tail -20 "$work/out.log" >&2; fail "LibreOffice in the image does not run (version, uno, mount.cifs, table to xlsx, text to docx)"; }
printf '✓ LibreOffice image of T-1: %s\n' "$(head -1 "$work/out.log")"
