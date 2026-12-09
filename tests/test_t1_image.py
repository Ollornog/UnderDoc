#!/usr/bin/env python3
"""The LibreOffice image of the T-1 measurement has an acceptance, so Dependabot may move its base.

scripts/t1/Dockerfile.libreoffice is run by hand, but Dependabot watches it (docker, /scripts/t1) and `docker` is in
auto_ecosystems of the auto-merge, so a green CI merges its updates. That is only honest while a required check builds the
image and runs LibreOffice in it. Not a path-filtered workflow (a required check that never starts blocks for good):
a step of the one job `Tests and hygiene` that decides itself (scripts/check-t1-image.sh, T1_IMAGE_BASE). What can decay
without a run showing it, and is checked here:

  - the Dependabot entry for /scripts/t1 exists (else the pin ages unseen);
  - ci.yml has the step, calls the script, hands over the base (a pull request: its base branch, a push: the commit
    before) and does not filter by path or `if:` (a skipped step is not a check);
  - the script exists, is executable, builds from the Dockerfile and runs soffice, python3-uno and mount.cifs in it;
  - `docker` is in auto_ecosystems of the auto-merge workflow.

Every run proves itself: one corruption in memory each, every one must turn the check red.

    python3 tests/test_t1_image.py [--without-mutation]
"""
import os
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
FILES = {
    "dependabot": ".github/dependabot.yml",
    "ci": ".github/workflows/ci.yml",
    "script": "scripts/check-t1-image.sh",
    "merge": ".github/workflows/dependabot-auto-merge.yml",
}


def findings(texts, executable=True):
    found = []
    if not re.search(r"package-ecosystem: docker\s+directory: /scripts/t1\n", texts["dependabot"]):
        found.append("dependabot.yml has no docker entry for /scripts/t1: the LibreOffice pin would age unseen")
    step = re.search(r"- name: LibreOffice image \(T-1\)\n((?:        .*\n|\n)+)", texts["ci"])
    if not step:
        found.append("ci.yml has no step `LibreOffice image (T-1)`")
    else:
        body = step.group(1)
        if "run: scripts/check-t1-image.sh" not in body:
            found.append("the step does not run scripts/check-t1-image.sh")
        if not re.search(r"T1_IMAGE_BASE: .*pull_request.*github\.base_ref.*push.*github\.event\.before", body):
            found.append("the step does not hand T1_IMAGE_BASE over (pull request: base branch, push: commit before)")
        if re.search(r"^\s+if:", body, re.M) or re.search(r"^\s+paths:", texts["ci"], re.M):
            found.append("the step or ci.yml filters by `if:`/`paths:`: a skipped step is no check")
    script = texts["script"]
    if not executable:
        found.append("scripts/check-t1-image.sh is not executable")
    for needed, why in (
        (r"docker build .*Dockerfile\.libreoffice", "builds the image of the Dockerfile"),
        (r"soffice --headless --version", "asks LibreOffice for its version"),
        (r"import uno", "loads python3-uno"),
        (r"command -v mount\.cifs", "looks for the SMB client"),
        (r"--convert-to xlsx", "converts a table"),
        (r"--convert-to docx", "converts a text"),
    ):
        if not re.search(needed, script):
            found.append(f"scripts/check-t1-image.sh no longer {why}")
    if not re.search(r'auto_ecosystems: "[^"]*\bdocker\b[^"]*"', texts["merge"]):
        found.append("`docker` is not in auto_ecosystems of dependabot-auto-merge.yml")
    return found


def mutations(texts):
    """(label, changed texts): each must make findings() report something."""
    def with_(key, old, new):
        assert old in texts[key], f"mutation anchor missing in {key}: {old!r}"
        return {**texts, key: texts[key].replace(old, new, 1)}

    yield "Dependabot entry gone", with_("dependabot", "directory: /scripts/t1\n", "directory: /scripts/t2\n")
    yield "step gone from ci.yml", with_("ci", "- name: LibreOffice image (T-1)", "- name: Something else")
    yield "step runs another script", with_("ci", "run: scripts/check-t1-image.sh", "run: scripts/check-image.sh")
    yield "step gets no base", with_("ci", "T1_IMAGE_BASE:", "T1_BASE:")
    yield "step skipped by a condition", with_("ci", "- name: LibreOffice image (T-1)\n", "- name: LibreOffice image (T-1)\n        if: false\n")
    yield "ci.yml filtered by paths", with_("ci", "  pull_request:\n", "  pull_request:\n    paths: [scripts/t1/**]\n")
    yield "script does not run LibreOffice", with_("script", "soffice --headless --version", "true")
    yield "script does not load uno", with_("script", "import uno", "import os")
    yield "script does not convert a text", with_("script", "--convert-to docx", "--convert-to txt")
    yield "docker not in auto_ecosystems", {**texts, "merge": re.sub(r'(auto_ecosystems: "[^"]*)\bdocker\b', r"\1", texts["merge"])}


def main():
    texts = {k: (ROOT / v).read_text(encoding="utf-8") for k, v in FILES.items()}
    base = findings(texts, os.access(ROOT / FILES["script"], os.X_OK))
    for line in base:
        print(f"  FAIL  {line}")
    if base:
        return 1
    print("  ok    the LibreOffice image of T-1 has its entry, its step and its acceptance")
    if "--without-mutation" in sys.argv:
        return 0
    bad = 0
    for label, changed in mutations(texts):
        if findings(changed):
            print(f"  ok    mutation red: {label}")
        else:
            bad += 1
            print(f"  FAIL  mutation stays green: {label}")
    if not findings(texts, executable=False):
        bad += 1
        print("  FAIL  mutation stays green: script not executable")
    else:
        print("  ok    mutation red: script not executable")
    return 1 if bad else 0


if __name__ == "__main__":
    sys.exit(main())
