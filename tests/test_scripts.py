#!/usr/bin/env python3
"""Shell scripts: no `… | grep -q` under pipefail (scripts/*.sh).

grep -q ends at the first hit; the command before it is then still writing, gets SIGPIPE, and the pipeline reports 141
although the line is there. Under `set -o pipefail` that is a coin toss: `cmd | grep -q x || fail` goes red on a log that
holds x (Samba step of the CI, 2026-12-02: `joined=before` was in the log of a healthy companion, main red), and
`if cmd | grep -q secret; then fail` goes quiet on a log that holds the secret. Read first, search after (scripts/check-samba.sh:
has, or `out="$(cmd)"; grep -q x <<<"$out"`).

Checked here: no script that sets pipefail has a pipeline that ends in grep with -q/--quiet/--silent. Every run proves
itself: one corruption in memory each, every one must turn the check red.

    python3 tests/test_scripts.py [--without-mutation]
"""
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
QUIET_GREP = re.compile(r"\|\s*(?:sudo\s+)?(?:grep|egrep|fgrep|ugrep|rg)\b(?=[^|;&)]*?(?:\s-[A-Za-z]*q|\s--quiet|\s--silent))")


def findings(texts):
    found = []
    for path, text in sorted(texts.items()):
        if not re.search(r"^\s*set\s+.*pipefail", text, re.M):
            continue
        for number, line in enumerate(text.splitlines(), 1):
            if not line.lstrip().startswith("#") and QUIET_GREP.search(line):
                found.append(f"{path}:{number}: `| grep -q` under pipefail (SIGPIPE makes the pipeline fail with a hit): {line.strip()}")
    return found


def load():
    return {str(p.relative_to(ROOT)): p.read_text(encoding="utf-8") for p in sorted((ROOT / "scripts").glob("*.sh"))}


def mutations(texts):
    """One corruption each, which must be found."""
    base = "set -euo pipefail\n"
    yield "docker logs piped into grep -q", {"x.sh": base + 'docker logs c 2>&1 | grep -q "joined=before" || exit 1\n'}
    yield "grep -qF behind ps", {"x.sh": base + "if ps -eo args | grep -qF -- \"$pw\"; then exit 1; fi\n"}
    yield "grep -Eq", {"x.sh": base + "cmd | grep -Eq x\n"}
    yield "grep --quiet", {"x.sh": base + "cmd | grep --quiet x\n"}
    yield "grep -q behind a long pipe", {"x.sh": base + "a | b | grep -E -q x\n"}
    # the fixed form and look-alikes stay green
    clean = {"y.sh": base + 'out="$(cmd)"\ngrep -q x <<<"$out"\ncmd | grep -c x\n# cmd | grep -q x\ncmd | grep x >/dev/null\n'}
    yield "(clean)", clean


def main():
    texts = load()
    if not texts:
        print("no scripts found", file=sys.stderr)
        return 1
    found = findings(texts)
    for f in found:
        print(f"  FAIL  {f}")
    if not found:
        print(f"  ok    no `| grep -q` under pipefail in {len(texts)} scripts")
    bad = len(found)
    if "--without-mutation" not in sys.argv:
        for name, mutated in mutations(texts):
            red = bool(findings(mutated))
            expect_red = name != "(clean)"
            ok = red == expect_red
            print(f"  {'ok  ' if ok else 'FAIL'}  mutation {'red' if expect_red else 'stays green'}: {name}")
            bad += 0 if ok else 1
    return 1 if bad else 0


if __name__ == "__main__":
    sys.exit(main())
