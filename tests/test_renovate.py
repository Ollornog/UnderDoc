#!/usr/bin/env python3
"""Renovate moves the Samba pin of the companion (.github/renovate.json, .github/workflows/renovate.yml).

Debian backports carry only the newest version of a package, so the pin `ARG SAMBA_VERSION` of deploy/samba/Dockerfile
breaks the build the day Debian moves on (nightly-repeat red on 2026-11-30 and 2026-12-01). Dependabot does not read
apt pins. What can break silently, without a run showing it: the pattern of the manager stops matching a pin (the line
changed, a stage got its own ARG) and Renovate reports nothing, so the pin ages again. Checked here:

  - the pattern of the manager (JS regex, translated to Python) hits EVERY `ARG SAMBA_VERSION=` of the Dockerfile and
    reads exactly its value;
  - every apt package of the Dockerfile is installed as "name=${SAMBA_VERSION}", except impacket of the test stage
    as "python3-impacket=${IMPACKET_VERSION}", which a manager of its own reads (no unwatched pin, B-10);
  - the manager looks up the package of the repository the Dockerfile installs from (backports of the right release);
  - the workflow runs daily, public repository (ubuntu-latest), the Renovate image is pinned by tag AND digest and read
    by the second manager (Renovate moves itself), the action of the app token carries the pin of the kit;
  - the shared preset of repokit-workflows is taken by `extends`, pinned by tag; its vendored copy
    (tests/renovate/kit-base-<tag>.json) is merged with the repo's values (the repo wins), and the 3 days of the preset do
    not hold the repology pins, which have no release date.

Every run proves itself: one corruption in memory each, every one must turn the check red.

    python3 tests/test_renovate.py [--without-mutation]
"""
import json
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
# Shared preset: `extends` of renovate.json names it by tag, the test reads the vendored copy of exactly that tag.
PRESET_TAG = "v1.5.1"
PRESET = f"github>Ollornog/repokit-workflows//renovate/base#{PRESET_TAG}"
FILES = {
    "config": ".github/renovate.json",
    "preset": f"tests/renovate/kit-base-{PRESET_TAG}.json",
    "workflow": ".github/workflows/renovate.yml",
    "dockerfile": "deploy/samba/Dockerfile",
    "lo": "scripts/t1/Dockerfile.libreoffice",
}


def js_regex(pattern):
    """Renovate pattern (JS, named groups `(?<x>`) as Python regex."""
    return re.compile(re.sub(r"\(\?<([A-Za-z]+)>", r"(?P<\1>", pattern))


def file_pattern(entry):
    if not (entry.startswith("/") and entry.endswith("/")):
        raise ValueError(f"managerFilePatterns entry without /…/: {entry}")
    return re.compile(entry[1:-1])


def findings(texts):
    found = []
    try:
        config = json.loads(texts["config"])
    except ValueError as exc:
        return [f"renovate.json is not JSON: {exc}"]
    if config.get("extends") != [PRESET]:
        found.append(f"extends is {config.get('extends')}, expected exactly [{PRESET!r}] (the shared preset, by tag)")
    try:
        preset = json.loads(texts["preset"])
    except ValueError as exc:
        return found + [f"the vendored preset is not JSON: {exc}"]
    effective = {**{k: v for k, v in preset.items() if k != "description"}, **config}
    for key, value in (("automerge", True), ("automergeType", "pr"), ("platformAutomerge", False), ("prHourlyLimit", 0)):
        if effective.get(key) != value:
            found.append(f"effective {key} is {effective.get(key)!r}, expected {value!r}")
    if effective.get("minimumReleaseAge"):
        if not any("repology" in r.get("matchDatasources", [])
                   and r.get("minimumReleaseAgeBehaviour") == "timestamp-optional"
                   for r in config.get("packageRules", [])):
            found.append("no rule lets repology pins through without a release date: the preset's minimumReleaseAge "
                         "holds them for good")
    if config.get("enabledManagers") != ["gomod", "dockerfile", "custom.regex"]:
        found.append(f"enabledManagers is {config.get('enabledManagers')}, only gomod, dockerfile (Go toolchain group, kit rules) "
                     "and custom.regex may run (the rest is Dependabot)")
    managers = config.get("customManagers", [])

    def manager_for(path):
        return [m for m in managers if any(file_pattern(p).search(path) for p in m.get("managerFilePatterns", []))]

    # ---- the Samba pin
    dockerfile = texts["dockerfile"]
    pins = re.findall(r"^ARG SAMBA_VERSION=(\S+)$", dockerfile, re.M)
    if len(pins) < 1:
        found.append("deploy/samba/Dockerfile has no ARG SAMBA_VERSION")
    if len(set(pins)) > 1:
        found.append(f"the stages pin different Samba versions: {sorted(set(pins))}")
    def reading(path, arg):
        return [m for m in manager_for(path) if any(arg in s for s in m.get("matchStrings", []))]

    samba = reading(FILES["dockerfile"], "SAMBA_VERSION")
    if len(samba) != 1:
        found.append(f"{len(samba)} managers read the Samba pin of deploy/samba/Dockerfile (need exactly one)")
    else:
        m = samba[0]
        hits = [h.group("currentValue") for s in m.get("matchStrings", []) for h in js_regex(s).finditer(dockerfile)]
        if hits != pins:
            found.append(f"the manager reads {hits}, the Dockerfile pins {pins}")
        if m.get("datasourceTemplate") != "repology" or m.get("versioningTemplate") != "deb":
            found.append("the Samba manager must use datasource repology and versioning deb (datasource deb reads only "
                         "Packages.gz, backports has only Packages.xz)")
        release = re.search(r"debian trixie-backports main", dockerfile)
        if not release or m.get("depNameTemplate") != "debian_13_backports/samba":
            found.append(f"depName {m.get('depNameTemplate')} does not match the trixie-backports source of the Dockerfile")
    # ---- the impacket pin of the test stage (B-10), from trixie itself
    impacket_pins = re.findall(r"^ARG IMPACKET_VERSION=(\S+)$", dockerfile, re.M)
    impacket = reading(FILES["dockerfile"], "IMPACKET_VERSION")
    if len(impacket_pins) != 1 or len(impacket) != 1:
        found.append(f"impacket: {len(impacket_pins)} ARG IMPACKET_VERSION, {len(impacket)} managers (need one each)")
    else:
        m = impacket[0]
        hits = [h.group("currentValue") for s in m.get("matchStrings", []) for h in js_regex(s).finditer(dockerfile)]
        if hits != impacket_pins:
            found.append(f"the impacket manager reads {hits}, the Dockerfile pins {impacket_pins}")
        if m.get("datasourceTemplate") != "repology" or m.get("versioningTemplate") != "deb" or m.get("depNameTemplate") != "debian_13/python3-impacket":
            found.append("the impacket manager must read debian_13/python3-impacket by repology, versioning deb")
    installs = 0
    for block in re.findall(r"apt-get install(.*?)&&", dockerfile, re.S):
        for token in block.replace("\\\n", " ").split():
            if token.startswith("-") or token == "trixie-backports":
                continue
            installs += 1
            if token == '"python3-impacket=${IMPACKET_VERSION}"':
                continue
            if not (token.startswith('"') and token.endswith('=${SAMBA_VERSION}"')):
                found.append(f"apt package {token} is not pinned as \"name=${{SAMBA_VERSION}}\": nothing watches it")
    if not installs:
        found.append("no apt package installed in the Dockerfile")

    # ---- the LibreOffice pin of the T-1 image (same backports problem)
    lo = texts["lo"]
    lo_pins = re.findall(r"^ARG LO_VERSION=(\S+)$", lo, re.M)
    if len(lo_pins) != 1:
        found.append(f"{FILES['lo']} needs exactly one ARG LO_VERSION, has {len(lo_pins)}")
    lo_managers = manager_for(FILES["lo"])
    if len(lo_managers) != 1:
        found.append(f"{len(lo_managers)} managers read {FILES['lo']} (need exactly one)")
    else:
        m = lo_managers[0]
        hits = [h.group("currentValue") for s in m.get("matchStrings", []) for h in js_regex(s).finditer(lo)]
        if hits != lo_pins:
            found.append(f"the LibreOffice manager reads {hits}, the Dockerfile pins {lo_pins}")
        if m.get("datasourceTemplate") != "repology" or m.get("versioningTemplate") != "deb":
            found.append("the LibreOffice manager must use datasource repology and versioning deb")
        if not re.search(r"debian trixie-backports main", lo) or m.get("depNameTemplate") != "debian_13_backports/libreoffice":
            found.append(f"depName {m.get('depNameTemplate')} does not match the trixie-backports source of {FILES['lo']}")
    for token in re.findall(r'"((?:libreoffice|python3-uno)[^"]*)"', lo):
        if not token.endswith("=${LO_VERSION}"):
            found.append(f"LibreOffice package {token} is not pinned as name=${{LO_VERSION}}: nothing watches it")
    if not re.search(r'"libreoffice-writer-nogui=\$\{LO_VERSION\}"', lo):
        found.append("the T-1 image does not install libreoffice-writer-nogui=${LO_VERSION}")

    # ---- the workflow
    workflow = texts["workflow"]
    if not re.search(r'^\s+- cron: "\d+ \d+ \* \* \*"\s*$', workflow, re.M):
        found.append("renovate.yml does not run daily (cron with * * * in the day fields)")
    if "runs-on: ubuntu-latest" not in workflow or "self-hosted" in re.sub(r"#.*", "", workflow):
        found.append("renovate.yml must run on ubuntu-latest (public repository)")
    image = re.search(r"RENOVATE_IMAGE: (ghcr\.io/renovatebot/renovate):([^@\s]+)@(sha256:[0-9a-f]{64})", workflow)
    if not image:
        found.append("RENOVATE_IMAGE is not pinned by tag and digest")
    else:
        own = manager_for(FILES["workflow"])
        if len(own) != 1 or not any(js_regex(s).search(workflow) for s in own[0].get("matchStrings", [])):
            found.append("no manager reads RENOVATE_IMAGE: Renovate would not move itself")
    # Since kit 0.96.0 the repo owns this pin (no kit mirror any more); Dependabot raises it, so it must be a SHA pin
    # with its version comment.
    if not re.search(r"actions/create-github-app-token@[0-9a-f]{40}  # v\d+\.\d+\.\d+", workflow):
        found.append("create-github-app-token is not pinned by commit SHA with its version comment")
    for needed in ("permission-issues: write", "permission-checks: read", "permission-statuses: read"):
        if needed not in workflow:
            found.append(f"the app token lacks `{needed}` (Renovate reads issues; without checks it cannot see the CI)")
    return found


def mutations(texts):
    """(label, changed texts): each must make findings() report something."""
    def with_(key, old, new, count=1):
        assert old in texts[key], f"mutation anchor missing in {key}: {old!r}"
        return {**texts, key: texts[key].replace(old, new, count)}

    config = texts["config"]
    yield "preset not included", with_("config", PRESET, "github>Ollornog/repokit-workflows//renovate/none")
    yield "preset of another tag", with_("config", f"base#{PRESET_TAG}", "base#v1.0.0")
    yield "repology pins held by the preset's waiting time", with_("config", '"repology"\n      ],\n      "minimumReleaseAgeBehaviour"', '"nothing"\n      ],\n      "minimumReleaseAgeBehaviour"')
    yield "the preset without automerge", with_("preset", '"automerge": true', '"automerge": false')
    yield "the preset is not JSON", {**texts, "preset": texts["preset"] + ","}
    yield "pattern no longer matches the ARG line", with_("config", r"\\nARG SAMBA_VERSION=", r"\\nARG SAMBA_VER=")
    yield "pattern stops matching a trailing stage", with_("config", r'(?<currentValue>\\S+)\\n"', r'(?<currentValue>\\S+)\\n\\n"')
    yield "a stage pins its own version", with_("dockerfile", "ARG SAMBA_VERSION=", "ARG SAMBA_VERSION=2:0.0.0\nARG SAMBA_VERSION=", 2)
    yield "an apt package with a fixed version", with_("dockerfile", '"winbind=${SAMBA_VERSION}"', '"winbind=2:4.24.8+dfsg-1~bpo13+1"')
    yield "a Samba package without a version", with_("dockerfile", '"smbclient=${SAMBA_VERSION}"', "smbclient")
    yield "datasource deb instead of repology", with_("config", '"repology"', '"deb"')
    yield "impacket without its pin", with_("dockerfile", '"python3-impacket=${IMPACKET_VERSION}"', "python3-impacket")
    yield "impacket with a fixed version", with_("dockerfile", '"python3-impacket=${IMPACKET_VERSION}"', '"python3-impacket=0.12.0-3"')
    yield "impacket pattern no longer matches", with_("config", r"\\nARG IMPACKET_VERSION=", r"\\nARG IMPACKET_VER=")
    yield "impacket from the wrong release", with_("config", "debian_13/python3-impacket", "debian_12/python3-impacket")
    yield "wrong release in the depName", with_("config", "debian_13_backports/samba", "debian_12_backports/samba", -1)
    yield "Renovate runs for more than the regex manager", with_("config", '"custom.regex"\n  ]', '"custom.regex", "npm"\n  ]')
    yield "LibreOffice pattern no longer matches the ARG line", with_("config", r"\\nARG LO_VERSION=", r"\\nARG LO_VER=")
    yield "LibreOffice manager reads the wrong file", with_("config", r"Dockerfile\\.libreoffice", r"Dockerfile\\.office")
    yield "LibreOffice datasource deb instead of repology", with_("config", '"debian_13_backports/libreoffice",\n      "datasourceTemplate": "repology"', '"debian_13_backports/libreoffice",\n      "datasourceTemplate": "deb"')
    yield "wrong release for LibreOffice", with_("config", "debian_13_backports/libreoffice", "debian_12_backports/libreoffice")
    yield "a LibreOffice package with a fixed version", with_("lo", '"python3-uno=${LO_VERSION}"', '"python3-uno=4:25.2.3-2"')
    yield "no daily cron", with_("workflow", '"17 3 * * *"', '"17 3 * * 1"')
    yield "self-hosted runner", with_("workflow", "runs-on: ubuntu-latest", "runs-on: self-hosted")
    yield "image without digest", with_("workflow", re.search(r"@sha256:[0-9a-f]{64}", texts["workflow"]).group(0), "")
    yield "image pattern of the manager broken", with_("config", "RENOVATE_IMAGE: ", "RENOVATE_ABBILD: ")
    yield "app token action pinned by tag", with_("workflow", re.search(r"create-github-app-token@[0-9a-f]{40}", texts["workflow"]).group(0), "create-github-app-token@v3")
    yield "token without checks", with_("workflow", "permission-checks: read", "permission-contents: read")
    yield "config is not JSON", {**texts, "config": config + ","}


def main():
    texts = {k: (ROOT / v).read_text(encoding="utf-8") for k, v in FILES.items()}
    base = findings(texts)
    for line in base:
        print(f"  FAIL  {line}")
    if base:
        return 1
    print("  ok    the manager reads every Samba pin; workflow daily, image pinned, token pin = kit")
    if "--without-mutation" in sys.argv:
        return 0
    bad = 0
    for label, changed in mutations(texts):
        if findings(changed):
            print(f"  ok    mutation red: {label}")
        else:
            bad += 1
            print(f"  FAIL  mutation stays green: {label}")
    return 1 if bad else 0


if __name__ == "__main__":
    sys.exit(main())
