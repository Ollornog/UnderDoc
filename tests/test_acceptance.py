#!/usr/bin/env python3
"""The auto-merge of `docker` and `docker_compose` updates rests on acceptances that must stay wired, and the licence
notices of the Go modules must stay in the image.

`docker` and `docker_compose` are in auto_ecosystems of the auto-merge, so a green CI merges base images and the services
of deploy/compose.yml. That is only honest while a required check really runs them. What can decay without any run
showing it, and is checked here:

  - ci.yml runs every part of scripts/check.sh exactly once: one step in the matrix job `check`, whose list is the
    PARTS of check.sh (repeatability is shown by nightly-repeat.yml);
  - the required check `Tests and hygiene` is the job that needs every other job of ci.yml, runs always and is green only
    if each of them succeeded (its step is run here with each kind of result); no job of a check is skipped by `if:` or
    let through by `continue-on-error`;
  - the Node of ci.yml is the Node of the image build: a step reads it from the Dockerfile, ci.yml has no version of its own;
  - ci.yml has the steps `Container image` (scripts/check-image.sh) and `Services` (scripts/check-services.sh), each
    running its script, none filtered by `if:` or `paths:` (a skipped step is no check);
  - check-image.sh still holds the baseline of the base image (process 65532 only, Europe/Berlin zone data, CA bundle,
    closed without the gate) and the licence notices of the Go modules;
  - every service of deploy/compose.yml is accepted: Meilisearch, Gotenberg and Mailpit by check-services.sh (which starts
    them from the Compose file), OpenSearch by scripts/search-engines.sh, which scripts/_with_engines.sh runs for each test
    binary that needs it, wired by scripts/check.sh into go test (T-72);
  - scripts/_with_engines.sh gives every package exactly the engines its tests ask for (searchtest.EnvMeilisearch,
    searchtest.EnvOpenSearch), and the browser test runs its parts through it;
  - dependabot.yml has the `docker-compose` entry for /deploy and the `docker` entries, auto_ecosystems names both;
  - scripts/check.sh runs scripts/check-services.sh outside the CI too, so a contract error of the real gate shows
    before the push (T-55);
  - the licence notices (cmd/golicenses): the Dockerfile runs it before `go build`, check.sh runs it, the generated file
    is not committed, and check-image.sh asks the image for it.

Every run proves itself: one corruption in memory each, every one must turn the check red.

    python3 tests/test_acceptance.py [--without-mutation]
"""
import os
import re
import subprocess
import sys
import tempfile
import textwrap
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
    "with_engines": "scripts/_with_engines.sh",
    "browser": "scripts/browser-test.sh",
    "compose": "deploy/compose.yml",
    "dockerfile": "Dockerfile",
    "gitignore": ".gitignore",
    "dirty": ".ci-allow-dirty",
}


def step_body(ci, name):
    m = re.search(r"- name: %s\n((?:        .*\n|\n)+)" % re.escape(name), ci)
    return m.group(1) if m else None


ENGINE_ENV = {"meilisearch": "searchtest.EnvMeilisearch", "opensearch": "searchtest.EnvOpenSearch"}


def engines_of_tests():
    """Package directory -> the engines its tests ask searchtest for, read from the test files."""
    wanted = {}
    for test in sorted((ROOT / "internal").rglob("*_test.go")):
        text = test.read_text(encoding="utf-8")
        pkg = test.parent.relative_to(ROOT).as_posix()
        for engine, env in ENGINE_ENV.items():
            if env in text:
                wanted.setdefault(pkg, set()).add(engine)
    return wanted


def engines_of_wrapper(text):
    """Package directory -> the engines scripts/_with_engines.sh starts for it."""
    table = {}
    for pkgs, engines in re.findall(r"^    ([a-z/ |]+)\) need=\(([a-z ]+)\) ;;$", text, re.M):
        for pkg in pkgs.split("|"):
            table[pkg.strip()] = set(engines.split())
    return table


def node_of_ci(ci, dockerfile):
    """What the step `Node version of the image build` writes to GITHUB_OUTPUT for this Dockerfile, run as the CI runs it."""
    body = step_body(ci, "Node version of the image build")
    m = re.search(r"run: \|\n((?:          .*\n)+)", body or "")
    if not m:
        return None
    with tempfile.TemporaryDirectory() as work:
        Path(work, "Dockerfile").write_text(dockerfile, encoding="utf-8")
        out = Path(work, "out")
        out.write_text("", encoding="utf-8")
        run = subprocess.run(["bash", "-eo", "pipefail", "-c", textwrap.dedent(m.group(1))], cwd=work,
                             env={**os.environ, "GITHUB_OUTPUT": str(out)}, capture_output=True)
        return out.read_text(encoding="utf-8").strip() if run.returncode == 0 else None


def jobs_of(ci):
    """Job id -> its lines, as written under `jobs:`."""
    block = ci.split("\njobs:\n", 1)[-1]
    return dict(re.findall(r"^  ([A-Za-z0-9_-]+):\n((?:(?:    .*)?\n)+)", block, re.M))


def gate_passes(body, results):
    """Whether the step of the required check is green for these job results, run as the CI runs it."""
    m = re.search(r"run: \|\n((?:          .*\n)+)", body)
    run = subprocess.run(["bash", "-eo", "pipefail", "-c", textwrap.dedent(m.group(1)) if m else "exit 2"],
                         env={**os.environ, "RESULTS": results}, capture_output=True)
    return run.returncode == 0


def gate_findings(ci):
    """The split into jobs must not lose the one required check."""
    found = []
    jobs = jobs_of(ci)
    named = [job for job, body in jobs.items() if re.search(r"^    name: Tests and hygiene$", body, re.M)]
    if len(named) != 1:
        return [f"ci.yml has {len(named)} jobs named `Tests and hygiene`, expected one: the required check"]
    body = jobs[named[0]]
    others = sorted(set(jobs) - {named[0]})
    needs = re.search(r"^    needs: \[([^\]]*)\]$", body, re.M)
    if not needs or sorted(n.strip() for n in needs.group(1).split(",")) != others:
        found.append(f"`Tests and hygiene` does not need every other job of ci.yml ({', '.join(others)})")
    if re.findall(r"^\s+(?:- )?if:.*$", body, re.M) != ["    if: always()"]:
        found.append("`Tests and hygiene` does not run always: skipped after a red job, it would count as green")
    if "RESULTS: ${{ join(needs.*.result, ' ') }}" not in body:
        found.append("`Tests and hygiene` does not read the results of the jobs it needs")
    elif not gate_passes(body, "success success"):
        found.append("`Tests and hygiene` is red although every job succeeded")
    else:
        for results in ("success failure", "failure success", "success skipped", "cancelled success", ""):
            if gate_passes(body, results):
                found.append(f"`Tests and hygiene` is green for the results {results!r}")
    for job in others:
        if re.search(r"^    if:", jobs[job], re.M):
            found.append(f"the job `{job}` is skipped by `if:`")
    if re.search(r"^\s+(?:- )?continue-on-error:", ci, re.M):
        found.append("ci.yml has `continue-on-error`: a red check would pass")
    return found


def findings(t):
    found = gate_findings(t["ci"])
    pinned = re.findall(r"^FROM .* node:(\d+\.\d+\.\d+)-", t["dockerfile"], re.M)
    if len(pinned) != 1:
        found.append(f"the Dockerfile names {len(pinned)} Node versions, expected exactly one")
    elif node_of_ci(t["ci"], t["dockerfile"]) != f"version={pinned[0]}":
        found.append("ci.yml does not read the Node version of the Dockerfile")
    if not re.search(r"^\s+node-version: \$\{\{ steps\.node\.outputs\.version \}\}$", t["ci"], re.M):
        found.append("setup-node of ci.yml does not take the Node version of the image build: a pin of its own ages")
    for name, script in (("Container image", "scripts/check-image.sh"), ("Services", "scripts/check-services.sh")):
        body = step_body(t["ci"], name)
        if body is None:
            found.append(f"ci.yml has no step `{name}`")
        else:
            if f"run: {script}" not in body:
                found.append(f"the step `{name}` does not run {script}")
            if re.search(r"^\s+if:", body, re.M):
                found.append(f"the step `{name}` is skipped by `if:`: a skipped step is no check")
    parts = re.search(r'^PARTS="([a-z ]+)"$', t["check"], re.M)
    parts = parts.group(1).split() if parts else []
    check_job = jobs_of(t["ci"]).get("check", "")
    # Nothing else in the matrix: an `exclude:` below the list would drop a part.
    matrix = re.search(r"^      matrix:\n        part: \[([^\]]*)\]\n(?!        )", check_job, re.M)
    matrix = [p.strip() for p in matrix.group(1).split(",")] if matrix else []
    if len(parts) < 3 or matrix != parts:
        found.append(f"the matrix of the job `check` is {matrix}, the PARTS of scripts/check.sh are {parts}: a part left "
                     "out is not checked")
    for part in parts:
        if not re.search(r"^part_%s\(\) \{$" % part, t["check"], re.M):
            found.append(f"scripts/check.sh has no function part_{part}")
    calls = re.findall(r"^\s+(?:- )?run: .*scripts/check\.sh.*$", t["ci"], re.M)
    step = step_body(t["ci"], "check.sh") or ""
    if [c.strip() for c in calls] != ['run: scripts/check.sh --part "$PART"'] or "PART: ${{ matrix.part }}" not in step:
        found.append("ci.yml does not run scripts/check.sh once, with the part of the matrix: repeatability is "
                     "nightly-repeat's, a second run here doubles the time of the CI")
    if re.search(r"^\s+if:", step, re.M):
        found.append("the step `check.sh` is skipped by `if:`: a skipped step is no check")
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
            if name not in t["engines"].lower() or '/scripts/search-engines.sh" start' not in t["with_engines"]:
                found.append("OpenSearch of deploy/compose.yml is not started by search-engines.sh from _with_engines.sh")
        elif not re.search(r"\b%s\b" % re.escape(name), t["services"]):
            found.append(f"scripts/check-services.sh does not run the service `{name}` of deploy/compose.yml: its updates would merge unchecked")
    # The engines start right before the tests that need them (T-72): go test runs every test binary through the wrapper,
    # in both modes of check.sh, and the wrapper starts what the tests of each package ask for, no less.
    if 'GO_TEST_EXEC="-exec=$PWD/scripts/_with_engines.sh"' not in t["check"]:
        found.append("scripts/check.sh does not name scripts/_with_engines.sh as the -exec of go test")
    calls = re.findall(r'^\s+GOFLAGS="\$\{GOFLAGS:\+\$GOFLAGS \}\$GO_TEST_EXEC" scripts/_go_check\.sh', t["check"], re.M)
    if len(re.findall(r"scripts/_go_check\.sh", t["check"])) != len(calls) or len(calls) != 2:
        found.append("scripts/check.sh runs scripts/_go_check.sh without the engines of scripts/_with_engines.sh")
    if not re.search(r'^\s+\S*scripts/_with_engines\.sh "\$work/browsertest\.test"', t["browser"], re.M):
        found.append("scripts/browser-test.sh does not run its parts through scripts/_with_engines.sh")
    table, tests = engines_of_wrapper(t["with_engines"]), t["tests_engines"]
    if len(tests) < 4 or len(table) < 4:
        found.append(f"{len(tests)} packages ask for search engines, the wrapper names {len(table)}: expected at least 4 "
                     "(the check reads them wrongly)")
    for pkg in sorted(set(table) | set(tests)):
        if table.get(pkg, set()) != tests.get(pkg, set()):
            found.append(f"scripts/_with_engines.sh starts {sorted(table.get(pkg, set()))} for {pkg}, its tests ask for "
                         f"{sorted(tests.get(pkg, set()))}")
    # OpenSearch locks its memory only with bootstrap.memory_lock; the ulimit alone looks like a lock and is none (T-74).
    opensearch = re.search(r"^  opensearch:\n((?:    .*\n|\n)+)", t["compose"], re.M)
    if opensearch and ("memlock" in opensearch.group(1)) != ("bootstrap.memory_lock" in opensearch.group(1)):
        found.append("OpenSearch in deploy/compose.yml has a memlock ulimit without bootstrap.memory_lock, or the other way "
                     "round: one without the other locks nothing (docs/services.md#memory-of-opensearch)")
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
    yield "ci.yml with a Node pin of its own", with_("ci", "node-version: ${{ steps.node.outputs.version }}", "node-version: 26.12.1")
    yield "ci.yml reads another Node", with_("ci", "s/^FROM .* node:", "s/^FROM .* nodejs:")
    call = 'run: scripts/check.sh --part "$PART"\n'
    yield "check.sh twice in ci.yml", with_("ci", call, call + "      - name: again\n        run: scripts/check.sh\n")
    yield "check.sh gone from ci.yml", with_("ci", call, "run: true\n")
    yield "check.sh without the part of the matrix", with_("ci", "PART: ${{ matrix.part }}", "PART: hygiene")
    yield "check.sh skipped", with_("ci", "- name: check.sh\n", "- name: check.sh\n        if: false\n")
    yield "a part missing in the matrix", with_("ci", "part: [hygiene, go, browser]", "part: [hygiene, go]")
    yield "a part excluded from the matrix", with_("ci", "part: [hygiene, go, browser]\n", "part: [hygiene, go, browser]\n        exclude: [{part: go}]\n")
    yield "a part of check.sh without a job", with_("check", 'PARTS="hygiene go browser"', 'PARTS="hygiene go browser other"')
    yield "a part without its function", with_("check", "part_browser() {", "part_chrome() {")
    yield "a job missing from the required check", with_("ci", "needs: [check, images]", "needs: [check]")
    yield "the required check only after green jobs", with_("ci", "    if: always()\n", "")
    yield "the required check renamed", with_("ci", "name: Tests and hygiene\n", "name: All green\n")
    yield "the required check lets a red job pass", with_("ci", "|| exit 1; done", "|| true; done")
    yield "the required check accepts skipped", with_("ci", 'test "$result" = success ||', 'test "$result" = success || test "$result" = skipped ||')
    yield "the required check green without results", with_("ci", '          test -n "$RESULTS"\n', "")
    yield "the required check reads no results", with_("ci", "join(needs.*.result, ' ')", "'success'")
    yield "a job skipped", with_("ci", "    name: Images and services\n", "    name: Images and services\n    if: false\n")
    yield "a red step let through", with_("ci", "- name: Samba\n", "- name: Samba\n        continue-on-error: true\n")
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
    yield "OpenSearch no longer started", with_("with_engines", '/scripts/search-engines.sh" start', '/scripts/search-engines.sh" stop')
    yield "go test without the wrapper", with_("check", '-exec=$PWD/scripts/_with_engines.sh"', '"')
    yield "the fast mode without engines", with_("check", 'GOFLAGS="${GOFLAGS:+$GOFLAGS }$GO_TEST_EXEC" scripts/_go_check.sh --fast', "scripts/_go_check.sh --fast")
    yield "the browser test without engines", with_("browser", '../../scripts/_with_engines.sh "$work', '"$work')
    yield "internal/web shares no OpenSearch of its own", with_("with_engines", "internal/web) need=(meilisearch opensearch)", "internal/web) need=(meilisearch)")
    yield "a package with engines left out", with_("with_engines", "internal/search/meili | internal/browsertest)", "internal/browsertest)")
    yield "the wrapper table unreadable", with_("with_engines", ") need=(", ") needs=(")
    yield "a package given an engine it does not ask for", with_("with_engines", "internal/search/opensearch) need=(opensearch)", "internal/search/opensearch) need=(meilisearch opensearch)")
    yield "OpenSearch with a memlock ulimit that locks nothing", with_(
        "compose", "      nofile: {soft: 65536, hard: 65536}\n", "      memlock: {soft: -1, hard: -1}\n      nofile: {soft: 65536, hard: 65536}\n")
    yield "Dockerfile builds before the licences", {**t, "dockerfile": t["dockerfile"].replace("RUN go run ./cmd/golicenses\n", "", 1)}
    yield "check.sh does not run the services", with_("check", "scripts/check-services.sh || fail", "true || fail")
    yield "check.sh skips the licences", with_("check", "go run ./cmd/golicenses", "true")
    yield "residue check not told about the licences", with_("dirty", "internal/web/assets/app/go/", "internal/web/assets/app/gone/")
    yield "licence file committed", with_("gitignore", "/internal/web/assets/app/go/", "")


def main():
    texts = {k: (ROOT / v).read_text(encoding="utf-8") for k, v in FILES.items()}
    texts["tests_engines"] = engines_of_tests()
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
