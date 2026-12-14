#!/usr/bin/env python3
"""The auto-merge of `docker` and `docker_compose` updates rests on acceptances that must stay wired, and the licence
notices of the Go modules must stay in the image.

`docker` and `docker_compose` are in auto_ecosystems of the auto-merge, so a green CI merges base images and the services
of deploy/compose.yml. That is only honest while a required check really runs them. What can decay without any run
showing it, and is checked here:

  - ci.yml has the steps `Container image` (scripts/check-image.sh) and `Services` (scripts/check-services.sh), each
    running its script, none filtered by `if:` or `paths:` (a skipped step is no check);
  - check-image.sh still holds the baseline of the base image (process 65532 only, Europe/Berlin zone data, CA bundle,
    closed without the gate) and the licence notices of the Go modules;
  - every service of deploy/compose.yml is accepted: Meilisearch, Gotenberg and Mailpit by check-services.sh (which starts
    them from the Compose file), OpenSearch by scripts/search-engines.sh, which scripts/check.sh runs;
  - dependabot.yml has the `docker-compose` entry for /deploy and the `docker` entries, auto_ecosystems names both;
  - scripts/check.sh runs scripts/check-services.sh outside the CI too, so a contract error of the real gate shows
    before the push (T-55);
  - the licence notices (cmd/golicenses): the Dockerfile runs it before `go build`, check.sh runs it, the generated file
    is not committed, and check-image.sh asks the image for it.

Every run proves itself: one corruption in memory each, every one must turn the check red.

    python3 tests/test_acceptance.py [--without-mutation]
"""
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
FILES = {
    "ci": ".github/workflows/ci.yml",
    "merge": ".github/workflows/dependabot-auto-merge.yml",
    "dependabot": ".github/dependabot.yml",
    "image": "scripts/check-image.sh",
    "services": "scripts/check-services.sh",
    "engines": "scripts/search-engines.sh",
    "check": "scripts/check.sh",
    "compose": "deploy/compose.yml",
    "dockerfile": "Dockerfile",
    "gitignore": ".gitignore",
    "dirty": ".ci-allow-dirty",
}


def step_body(ci, name):
    m = re.search(r"- name: %s\n((?:        .*\n|\n)+)" % re.escape(name), ci)
    return m.group(1) if m else None


def findings(t):
    found = []
    for name, script in (("Container image", "scripts/check-image.sh"), ("Services", "scripts/check-services.sh")):
        body = step_body(t["ci"], name)
        if body is None:
            found.append(f"ci.yml has no step `{name}`")
        else:
            if f"run: {script}" not in body:
                found.append(f"the step `{name}` does not run {script}")
            if re.search(r"^\s+if:", body, re.M):
                found.append(f"the step `{name}` is skipped by `if:`: a skipped step is no check")
    if re.search(r"^\s+paths:", t["ci"], re.M):
        found.append("ci.yml filters by `paths:`: a required check that never starts blocks for good")
    for token, why in (
        ("65532", "the process runs as 65532 only"),
        ("/usr/share/zoneinfo/Europe/Berlin", "the Europe/Berlin zone data are in the image"),
        ("/etc/ssl/certs/ca-certificates.crt", "the CA bundle is in the image"),
        ("= 401", "the workspace is closed without the gate"),
        ("assets/app/go/LICENSES.txt", "the licence notices of the Go modules are in the image"),
        ("go.mod", "every direct Go module of go.mod has its notice"),
    ):
        if token not in t["image"]:
            found.append(f"scripts/check-image.sh no longer checks that {why}")
    for eco in ("docker", "docker_compose"):
        if not re.search(r'auto_ecosystems: "[^"]*\b%s\b[^"]*"' % eco, t["merge"]):
            found.append(f"`{eco}` is not in auto_ecosystems of dependabot-auto-merge.yml")
    if not re.search(r"package-ecosystem: docker-compose\n\s+directory: /deploy\n", t["dependabot"]):
        found.append("dependabot.yml has no docker-compose entry for /deploy")
    if not re.search(r"package-ecosystem: docker\n\s+directory: /\n", t["dependabot"]):
        found.append("dependabot.yml has no docker entry for /")
    services = re.findall(r"^  ([a-z-]+):\n(?:    .*\n)*?    image: \S+", t["compose"], re.M)
    if len(services) < 4:
        found.append(f"deploy/compose.yml names {len(services)} services with an image, expected at least 4 (the check reads it wrongly)")
    for name in services:
        if name == "opensearch":
            if name not in t["engines"].lower() or "scripts/search-engines.sh start" not in t["check"]:
                found.append("OpenSearch of deploy/compose.yml is not started by search-engines.sh from check.sh")
        elif not re.search(r"\b%s\b" % re.escape(name), t["services"]):
            found.append(f"scripts/check-services.sh does not run the service `{name}` of deploy/compose.yml: its updates would merge unchecked")
    if not re.search(r"RUN go run \./cmd/golicenses\n(?:.*\n)*?RUN .*go build", t["dockerfile"]):
        found.append("the Dockerfile does not run cmd/golicenses before `go build`: the binary would ship without notices")
    if not re.search(r"^\s+scripts/check-services\.sh \|\| fail", t["check"], re.M):
        found.append("scripts/check.sh does not run scripts/check-services.sh: a contract error of the gate shows only in the CI (T-55)")
    if "go run ./cmd/golicenses" not in t["check"]:
        found.append("scripts/check.sh does not run cmd/golicenses")
    if "/internal/web/assets/app/go/" not in t["gitignore"]:
        found.append(".gitignore does not list the generated internal/web/assets/app/go/")
    if "internal/web/assets/app/go/" not in t["dirty"]:
        found.append(".ci-allow-dirty does not allow internal/web/assets/app/go/: the residue check would turn the CI red")
    return found


def mutations(t):
    def with_(key, old, new):
        assert old in t[key], f"mutation anchor missing in {key}: {old!r}"
        return {**t, key: t[key].replace(old, new, 1)}

    yield "Container image step gone", with_("ci", "- name: Container image", "- name: Something else")
    yield "Container image step runs another script", with_("ci", "run: scripts/check-image.sh", "run: scripts/check-samba.sh")
    yield "Services step skipped", with_("ci", "- name: Services\n", "- name: Services\n        if: false\n")
    yield "Services step runs another script", with_("ci", "run: scripts/check-services.sh", "run: scripts/check-samba.sh")
    yield "ci.yml filtered by paths", with_("ci", "  pull_request:\n", "  pull_request:\n    paths: [Dockerfile]\n")
    yield "image check without uid check", {**t, "image": t["image"].replace("65532", "0")}
    yield "image check without zone data", with_("image", "/usr/share/zoneinfo/Europe/Berlin", "/etc/hostname")
    yield "image check without CA bundle", with_("image", "/etc/ssl/certs/ca-certificates.crt", "/etc/hostname")
    yield "image check without the closed gate", with_("image", "= 401", "= 200")
    yield "image check without Go licences", with_("image", "assets/app/go/LICENSES.txt", "assets/app/editor/LICENSES.txt")
    yield "docker not in auto_ecosystems", {**t, "merge": re.sub(r'(auto_ecosystems: "[^"]*)\bdocker\b ?', r"\1", t["merge"])}
    yield "docker_compose not in auto_ecosystems", with_("merge", " docker_compose", "")
    yield "docker-compose entry gone", with_("dependabot", "package-ecosystem: docker-compose", "package-ecosystem: pip")
    yield "services check ignores Mailpit", {**t, "services": re.sub(r"(?i)mailpit", "mail", t["services"])}
    yield "services check ignores Gotenberg", {**t, "services": re.sub(r"(?i)gotenberg", "convert", t["services"])}
    yield "OpenSearch no longer started", with_("check", "scripts/search-engines.sh start", "true")
    yield "Dockerfile builds before the licences", {**t, "dockerfile": t["dockerfile"].replace("RUN go run ./cmd/golicenses\n", "", 1)}
    yield "check.sh does not run the services", with_("check", "scripts/check-services.sh || fail", "true || fail")
    yield "check.sh skips the licences", with_("check", "go run ./cmd/golicenses", "true")
    yield "residue check not told about the licences", with_("dirty", "internal/web/assets/app/go/", "internal/web/assets/app/gone/")
    yield "licence file committed", with_("gitignore", "/internal/web/assets/app/go/", "")


def main():
    texts = {k: (ROOT / v).read_text(encoding="utf-8") for k, v in FILES.items()}
    base = findings(texts)
    for line in base:
        print(f"  FAIL  {line}")
    if base:
        return 1
    print("  ok    the acceptances of docker, docker_compose and the Go licences are wired")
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
