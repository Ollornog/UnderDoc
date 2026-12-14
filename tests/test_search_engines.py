#!/usr/bin/env python3
"""scripts/search-engines.sh waits for an engine as long as its container runs, and says when it cannot clean up (T-72).

The tests start the engines right before the packages that need them, in the busiest part of the suite. On a host under
load OpenSearch took longer than the two minutes the start used to give, while it was still starting (2026-12-14). So the
wait follows the container, not a clock:

  - an engine that answers after 150 s while its container runs is ready (no clock of two minutes);
  - a container that ends before it answered fails at once, with the end of its log;
  - a container that runs and never answers fails after the brake of 300 s, not never;
  - a Docker that cannot list the containers of a run says so and fails: it left them running before, quietly.

The script is sourced with Docker, curl and sleep replaced; sleep moves the shell's clock (SECONDS), so 300 s take no
time. Every run proves itself: one corruption of the script each, every one must turn a case red.

    python3 tests/test_search_engines.py [--without-mutation]
"""
import subprocess
import sys
import tempfile
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
SCRIPT = ROOT / "scripts/search-engines.sh"

# answer_at: second from which the address answers; end_at: second from which the container no longer runs.
HARNESS = r"""
source "$1"
set +e
answer_at=$2 end_at=$3
curl() { ((SECONDS >= answer_at)); }
sleep() { SECONDS=$((SECONDS + 1)); ((SECONDS < 2000)) || { echo "no end of the wait" >&2; exit 9; }; }
dock() {
    case "$1" in
        inspect) if ((SECONDS < end_at)); then echo true; else echo "Error: No such object" >&2; return 1; fi ;;
        logs) echo "the end of the log" ;;
        *) return 127 ;;
    esac
}
SECONDS=0
if [[ "$4" == stop ]]; then
    stop ud-search-1-2
else
    wait_for ud-search-1-2-opensearch http://127.0.0.1:1/
fi
echo "rc=$? at=$SECONDS"
"""

FOREVER = 100000
CASES = [
    # name, answer_at, end_at, mode, expected rc, seconds from, seconds to, text in stderr
    ("answers at once", 0, FOREVER, "wait", 0, 0, 1, ""),
    ("answers after 150 s while it runs", 150, FOREVER, "wait", 0, 150, 152, ""),
    ("the container ends before it answers", FOREVER, 10, "wait", 1, 10, 12, "has ended before it answered"),
    ("the end of the log of an ended container", FOREVER, 10, "wait", 1, 10, 12, "the end of the log"),
    ("runs and never answers: the brake", FOREVER, FOREVER, "wait", 1, 300, 302, "has not answered within 300 s"),
    ("Docker cannot list the containers", 0, FOREVER, "stop", 1, 0, 1, "are not listed"),
]


def run(script_text):
    """Runs every case against a script text; returns the names of the cases that went wrong, with why."""
    wrong = []
    with tempfile.TemporaryDirectory() as tmp:
        # The script changes to the directory above its own; a copy needs the same place to find deploy/compose.yml.
        scripts = Path(tmp) / "scripts"
        scripts.mkdir()
        copy = scripts / "search-engines.sh"
        copy.write_text(script_text, encoding="utf-8")
        for name, answer_at, end_at, mode, rc, low, high, text in CASES:
            out = subprocess.run(["bash", "-c", HARNESS, "harness", str(copy), str(answer_at), str(end_at), mode],
                                 capture_output=True, text=True, timeout=60)
            last = out.stdout.strip().splitlines()[-1] if out.stdout.strip() else ""
            fields = dict(f.split("=", 1) for f in last.split() if "=" in f)
            try:
                got_rc, at = int(fields["rc"]), int(fields["at"])
            except (KeyError, ValueError):
                wrong.append(f"{name}: no result (exit {out.returncode}): {out.stderr.strip()[-300:]}")
                continue
            if got_rc != rc:
                wrong.append(f"{name}: exit {got_rc}, expected {rc}")
            if not low <= at <= high:
                wrong.append(f"{name}: ended at {at} s, expected {low} to {high} s")
            if text and text not in out.stderr:
                wrong.append(f"{name}: stderr lacks {text!r}: {out.stderr.strip()[-300:]}")
    return wrong


def mutations(text):
    def with_(old, new):
        assert old in text, f"mutation anchor missing: {old!r}"
        return text.replace(old, new, 1)

    yield "a clock of two minutes again", with_("START_LIMIT=300", "START_LIMIT=120")
    yield "the state of the container ignored", with_("2>/dev/null)\" != true ]]", "2>/dev/null)\" == never ]]")
    yield "no brake", with_("if ((SECONDS > deadline)); then", "if false; then")
    yield "no log of an ended container", with_(
        "printf '✗ %s has ended before it answered\\n' \"$name\" >&2\n            dock logs \"$name\" 2>&1 | tail -20 >&2 || true",
        "printf '✗ %s has ended before it answered\\n' \"$name\" >&2")
    yield "quiet when Docker cannot list", with_(
        'ids="$(dock ps -aq --filter "label=underdoc-search-test=$run")" ||',
        'ids="$(dock ps -aq --filter "label=underdoc-search-test=$run")" || return 0 ||')


def main():
    text = SCRIPT.read_text(encoding="utf-8")
    base = run(text)
    for line in base:
        print(f"  FAIL  {line}")
    if base:
        return 1
    print(f"  ok    {len(CASES)} cases of the wait for an engine and of its cleanup")
    if "--without-mutation" in sys.argv:
        return 0
    bad = 0
    for label, changed in mutations(text):
        if run(changed):
            print(f"  ok    mutation red: {label}")
        else:
            bad += 1
            print(f"  FAIL  mutation stays green: {label}")
    return 1 if bad else 0


if __name__ == "__main__":
    sys.exit(main())
