#!/usr/bin/env bash
# LibreOffice as the oracle of gridport, in a container (Dockerfile here). Not part of the CI (LibreOffice is large);
# run by hand when LibreOffice moves or the writer changes:
#
#   tools/libreoffice/run.sh fixtures   make testdata/libreoffice anew: the workbook LibreOffice saves as .xlsx, .ods and
#                                       .csv, and what it displays in each cell, in English and German
#   tools/libreoffice/run.sh accept     write testdata/libreoffice/written anew (go test -update) and have LibreOffice
#                                       open each written file and record what it shows (accept_test.go)
#
# It needs Docker and Go; the container has no network.
set -euo pipefail
cd "$(dirname "$0")/../.."

fail() { printf '✗ %s\n' "$1" >&2; exit 1; }
mode="${1:-}"
[ "$mode" = fixtures ] || [ "$mode" = accept ] || fail "usage: tools/libreoffice/run.sh fixtures|accept"
docker info >/dev/null 2>&1 || fail "this needs Docker"

image="gridport-libreoffice:$$-$RANDOM"
out="$(mktemp -d)"
chmod 777 "$out"
cleanup() {
    docker rmi -f "$image" >/dev/null 2>&1 || true
    rm -rf "$out"
}
trap cleanup EXIT

docker build --quiet -t "$image" tools/libreoffice >/dev/null || fail "the LibreOffice image does not build"
run() {
    docker run --rm --network none -u "$(id -u):$(id -g)" -e HOME=/tmp -e "LC_ALL=$1" \
        -v "$PWD/tools/libreoffice:/work:ro" -v "$out:/out" "$image" "${@:2}"
}
version() { docker run --rm --entrypoint soffice "$image" --version 2>/dev/null | head -1; }

if [ "$mode" = fixtures ]; then
    run en_US.UTF-8 make /out
    run en_US.UTF-8 show /out en
    run de_DE.UTF-8 show /out de
    dest=testdata/libreoffice
    cp "$out"/budget.xlsx "$out"/budget.ods "$out"/budget.csv "$out"/display-en.json "$out"/display-de.json "$dest/"
    version >"$dest/VERSION"
    printf '✓ fixtures in %s\n' "$dest"
    exit 0
fi

dest=testdata/libreoffice/written
go test -count=1 -run '^TestWrittenFilesAcceptedByLibreOffice$' . -update >/dev/null || fail "go test -update failed"
cp "$dest"/written-en.ods "$dest"/written-de.ods "$dest"/written.xlsx "$out/"
run en_US.UTF-8 accept /out en
run de_DE.UTF-8 accept /out de
cp "$out"/display-en.json "$out"/display-de.json "$dest/"
version >"$dest/VERSION"
if go test -count=1 -run '^TestWrittenFilesAcceptedByLibreOffice$' .; then
    printf '✓ LibreOffice accepts the written files (%s)\n' "$dest"
else
    fail "LibreOffice shows the written files otherwise than gridport (above)"
fi
