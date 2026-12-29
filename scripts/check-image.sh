#!/usr/bin/env bash
# Builds the image and starts it hardened on a read-only folder: it has to get healthy, serve a page and notice a change.
# This is also the acceptance test for updates of the base images.
set -euo pipefail
cd "$(dirname "$0")/.."

fail() { printf '✗ %s\n' "$1" >&2; docker logs "$name" 2>&1 | tail -20 >&2 || true; exit 1; }

image="underdoc-check:$$"
name="underdoc-check-$$"
notes="$(mktemp -d)"
trap 'docker rm -f -v "$name" "$name-default" >/dev/null 2>&1 || true; docker rmi -f "$image" >/dev/null 2>&1 || true; rm -rf "$notes"' EXIT

chmod 755 "$notes"
printf -- '---\nid: first\n---\n# First version\n' >"$notes/page.md"
chmod 644 "$notes/page.md"

# The published image is built by image.yml: it has to name the commit as this build does (T-93).
# shellcheck disable=SC2016 # the expression of the workflow, taken literally
grep -qF 'REVISION=${{ github.sha }}' .github/workflows/image.yml || fail "image.yml does not pass the revision to the build"
revision="$(git rev-parse HEAD)"
docker build --quiet --build-arg REVISION="$revision" -t "$image" . >/dev/null
# The image starts in signed mode by default, and without the gate's keys it does not start at all (T-117).
if refused="$(timeout 60 docker run --name "$name-default" --read-only --cap-drop ALL --security-opt no-new-privileges \
    -v "$notes:/data:ro" "$image" 2>&1)"; then
    fail "the image starts without the gate's keys"
fi
[[ "$refused" == *'signed mode, the default'* ]] || fail "the image without the gate's keys does not say why it stops: $refused"
# The rest sends the gate's headers itself, in header mode, which needs the proxy's address: a request to a published
# port reaches the container from the gateway of Docker's bridge.
bridge="$(docker network inspect bridge -f '{{range .IPAM.Config}}{{.Gateway}} {{end}}' | awk '{print $1}')"
[[ -n "$bridge" ]] || fail "Docker's bridge has no gateway"
docker run -d --name "$name" --read-only --cap-drop ALL --security-opt no-new-privileges \
    -e UNDERDOC_SCAN_INTERVAL=200ms -e UNDERDOC_HEALTH_ADDR=:8081 -p 127.0.0.1::8080 -p 127.0.0.1::8081 \
    -e UNDERDOC_GATE_MODE=header -e UNDERDOC_GATE_PROXIES="$bridge/32" \
    -v "$notes:/data:ro" "$image" >/dev/null

for _ in $(seq 1 60); do
    [[ "$(docker inspect -f '{{.State.Health.Status}}' "$name")" == healthy ]] && break
    sleep 0.5
done
[[ "$(docker inspect -f '{{.State.Health.Status}}' "$name")" == healthy ]] || fail "the container does not get healthy"

# The health endpoint names what runs: the commit the image was built from.
health="$(docker port "$name" 8081/tcp | head -1 | sed 's/.*://')"
healthz="$(curl -fsS "http://127.0.0.1:$health/healthz")" || fail "/healthz does not answer"
[[ "$healthz" == *"revision $revision"* ]] || fail "/healthz does not name the revision the image was built from: $healthz"

port="$(docker port "$name" 8080/tcp | head -1 | sed 's/.*://')"
base="http://127.0.0.1:$port"
url="$base/o/first"
# Without the headers of the sign-in gate nothing answers (M-28), with them the workspace and its data show.
code="$(curl -s -o /dev/null -w '%{http_code}' "$url")"
[ "$code" = 401 ] || fail "without the gate the page answered $code, not 401"
gate=(-H 'Remote-User: image-check' -H 'Remote-Id: 1' -H 'Remote-Kind: user')
# The answers go into variables first: with pipefail, grep -q could end curl early and fail the pipe at random.
page="$(curl -fsS "${gate[@]}" "$url")" || fail "the workspace does not answer"
[[ "$page" == *'<div id="root"'* ]] || fail "the workspace does not show"
head="$(curl -fsSI "${gate[@]}" "$url")" || fail "the workspace does not answer"
grep -qi '^content-security-policy:' <<<"$head" || fail "the page has no CSP"
doc="$(curl -fsS "${gate[@]}" "$base/api/doc/first")" || fail "the page does not answer"
[[ "$doc" == *'First version'* ]] || fail "the page does not show"
# The editor is built inside the image from its lockfile (ADR-21): its bundle and its licences are there.
editor="$(curl -fsS "${gate[@]}" "$base/assets/app/editor/editor.js")" || fail "the editor bundle is not in the image"
[[ "$editor" == *'UnderDocEditor'* ]] || fail "the editor bundle in the image is not the editor"
curl -fsS -o /dev/null "${gate[@]}" "$base/assets/app/editor/LICENSES.txt" || fail "the licences of the editor are not in the image"
# The PDF preview, too (ADR-28): its viewer, pdf.js and their licences.
viewer="$(curl -fsS "${gate[@]}" "$base/assets/app/pdfjs/viewer.mjs")" || fail "the PDF preview is not in the image"
[[ "$viewer" == *'pdf.min.mjs'* ]] || fail "the PDF preview in the image is not the viewer"
curl -fsS -o /dev/null "${gate[@]}" "$base/assets/app/pdfjs/pdf.worker.min.mjs" || fail "the worker of pdf.js is not in the image"
curl -fsS -o /dev/null "${gate[@]}" "$base/assets/app/pdfjs/LICENSES.txt" || fail "the licences of pdf.js are not in the image"
# The text of images in the browser (ADR-24): the reader, Tesseract.js with its core, the language data and the licences.
ocr="$(curl -fsS "${gate[@]}" "$base/assets/app/tesseract/ocr.mjs")" || fail "the reader of images is not in the image"
[[ "$ocr" == *'tesseract.esm.min.js'* ]] || fail "the reader of images in the image is not the reader"
for f in worker.min.js tesseract-core-simd-lstm.js tesseract-core-simd-lstm.wasm lang/deu.traineddata.gz lang/eng.traineddata.gz LICENSES.txt; do
    curl -fsS -o /dev/null "${gate[@]}" "$base/assets/app/tesseract/$f" || fail "tesseract/$f is not in the image"
done

# The diagrams (T-3): the frame Mermaid draws in, with its own policy, its bundle and the licences.
frame="$(curl -fsS "${gate[@]}" "$base/assets/app/mermaid/frame.html")" || fail "the frame of the diagrams does not answer"
[[ "$frame" == *'frame.js'* ]] || fail "the frame of the diagrams does not load its script"
headers="$(curl -fsS -o /dev/null -D - "${gate[@]}" "$base/assets/app/mermaid/frame.html")" || fail "the frame of the diagrams does not answer"
[[ "${headers,,}" == *'content-security-policy:'*'sandbox allow-scripts'* ]] || fail "the frame of the diagrams is not sandboxed"
for f in frame.js LICENSES.txt; do
    curl -fsS -o /dev/null "${gate[@]}" "$base/assets/app/mermaid/$f" || fail "mermaid/$f is not in the image"
done

# The licences of the Go modules the binary links (cmd/golicenses runs in the Dockerfile): every module go.mod requires
# directly, EightPerDay among them, has its notice in the served file.
golic="$(curl -fsS "${gate[@]}" "$base/assets/app/go/LICENSES.txt")" || fail "the licences of the Go modules are not in the image"
direct="$(awk '/^require \(/{r=1;next} /^\)/{r=0} r && !/\/\/ indirect/ {print $1}' go.mod)"
[[ -n "$direct" ]] || fail "go.mod names no direct module (the check reads it wrongly)"
while read -r m; do
    [[ "$golic" == *"$m v"* ]] || fail "the licence notice of the Go module $m is not in the image"
done <<<"$direct"

# Baseline of the base image (acceptance of its updates by Dependabot): the container is read out from outside, it has
# no shell. The program loads Europe/Berlin from the system (internal/db: time.LoadLocation, no time/tzdata embedded)
# and runs as 65532 only.
uids="$(docker top "$name" -eo pid,uid | tail -n +2 | awk '{print $2}' | tr -d ' ' | sort -u | tr '\n' ' ')"
[[ "$uids" == '65532 ' ]] || fail "the process does not run as 65532 only (uids: ${uids:-none})"
zone="$(docker cp "$name":/usr/share/zoneinfo/Europe/Berlin - 2>/dev/null | head -c 600 | tr -d '\0')" || true
[[ "$zone" == *TZif* ]] || fail "the base image has no time zone data for Europe/Berlin (LoadLocation would fail)"
roots="$(docker cp "$name":/etc/ssl/certs/ca-certificates.crt - 2>/dev/null | head -c 20000 | tr -d '\0')" || true
[[ "$roots" == *'BEGIN CERTIFICATE'* ]] || fail "the base image has no CA certificates"

printf -- '---\nid: first\n---\n# Second, longer version\n' >"$notes/page.md"
for _ in $(seq 1 40); do
    if doc="$(curl -fsS "${gate[@]}" "$base/api/doc/first")" && [[ "$doc" == *'Second, longer version'* ]]; then
        echo "✓ image: healthy, read-only, closed without the gate, serves the workspace and pages and notices changes, process 65532, Berlin zone data, CA bundle, licences of the Go modules, names its revision in /healthz"
        exit 0
    fi
    sleep 0.25
done
fail "the change on disk does not show"
