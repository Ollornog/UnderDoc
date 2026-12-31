#!/usr/bin/env python3
"""Repository hygiene from the shared kit.

The code is Go (scripts/_go_check.sh), the hygiene comes from the kit's Python base. Excluded checks carry their
reason in the call: leaving one out is allowed, hiding it is not. Runs with the system interpreter, stdlib only.
"""
import json
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tests"))
from _kit import automerge, backlog, golang, hygiene, manifest  # noqa: E402
from _kit.report import Report  # noqa: E402

r = Report("Repository hygiene")
POLICY = hygiene.lade_policy()
FILES = hygiene.getrackte_dateien(str(ROOT))
PROJECTS = ["UnderDoc", "underdoc"]


def check(label, findings):
    r.check(label, not findings, " | ".join(findings[:3]))


check(f"tests/_kit unchanged (kit {manifest.version(str(ROOT))}; otherwise: repokit sync .)", manifest.pruefe(str(ROOT)))
check("file list is complete", hygiene.pruefe_dateiliste_plausibel(FILES, root=str(ROOT)))

# ---- Version: version.go and CHANGELOG must agree
source = (ROOT / "internal/version/version.go").read_text(encoding="utf-8")
match = re.search(r'^const Version = "([^"]+)"', source, re.M)
version = match.group(1) if match else ""
r.check("version.go names a SemVer version", bool(re.fullmatch(r"\d+\.\d+\.\d+(-[0-9A-Za-z.-]+)?", version)), version)
changelog = (ROOT / "CHANGELOG.md").read_text(encoding="utf-8")
released = re.findall(r"^## \[(\d+\.\d+\.\d+[^\]]*)\]", changelog, re.M)
if released:
    r.check("version.go matches the newest CHANGELOG release", released[0] == version, f"{version} != {released[0]}")
else:
    r.check("CHANGELOG has [Unreleased] before the first release", "## [Unreleased]" in changelog)

# ---- No map of the network, no secrets, no artifacts
check("no private infrastructure", hygiene.pruefe_private_infrastruktur(str(ROOT), FILES, POLICY, PROJECTS))
check("no secrets", hygiene.pruefe_geheimnisse(str(ROOT), FILES, POLICY))
check("no build artifacts", hygiene.pruefe_artefakte(FILES, POLICY))
check("only neutral addresses", hygiene.pruefe_adressen(str(ROOT), FILES, POLICY, zusaetzliche_hosts=[
    r"keepachangelog\.com", r"semver\.org",
    r"tailwindcss\.com",  # the license comment in the compiled style pack
    r"scripts\.sil\.org",  # the license text of the font, which has to stay unchanged
    r"deb\.debian\.org",  # the Debian backports Samba comes from (deploy/samba/Dockerfile)
    r"raw\.githubusercontent\.com",  # where Renovate fetches the vendored copy of the shared preset (renovate.yml)
    # The official texts of the law the operator's page on the log links (docs/log-and-co-determination.md, T-44).
    r"www\.gesetze-im-internet\.de", r"(www\.)?ris\.bka\.gv\.at",
    r"datenschutz-hamburg\.de",  # where the German authorities' list for impact assessments is published
    r"eur-lex\.europa\.eu", r"www\.bundesarbeitsgericht\.de", r"dsb\.gv\.at",
    r"www\.datenschutz-mv\.de",  # where the module on logging of the Standard Data Protection Model is published
]))
# Reviewed by hand, not generated: a list that follows along would wave the next real customer name through.
check("no unknown bare hostnames", hygiene.pruefe_blanke_adressen(str(ROOT), FILES, POLICY, grundstock=[
    "golang.org", "honnef.co", "python.org", "devguide.python.org", "pkg.go.dev", "modernc.org",
    "vuln.go.dev",  # named in a comment of the kit's Go gate
    "gcr.io",   # the base image in the Dockerfile
    "ghcr.io",  # where .github/workflows/image.yml publishes the image
    "draw.io",      # a product name in the concept and in M-10
    # Official sites of the law named on the operator's page on the log (T-44).
    "gesetze-im-internet.de", "dsb.gv.at"]))
check("nothing is loaded from third parties", hygiene.pruefe_keine_fremdressourcen(str(ROOT), FILES, POLICY))
check("every page has a favicon", hygiene.pruefe_favicon(str(ROOT), FILES, POLICY))

# ---- Workflows
check("actions pinned by SHA", hygiene.pruefe_actions_sha_gepinnt(str(ROOT), FILES))
check("every workflow sets permissions", hygiene.pruefe_workflow_permissions(str(ROOT), FILES))
check("no self-hosted runner", hygiene.pruefe_kein_self_hosted_runner(str(ROOT), FILES))
check("every checkout sets persist-credentials: false", hygiene.pruefe_persist_credentials(str(ROOT), FILES))
check("no unconditional cancel-in-progress on main",
      hygiene.pruefe_kein_abbruch_auf_default_branch(str(ROOT), FILES, "main"))
check("vulnerability gate present", hygiene.pruefe_audit_workflow(str(ROOT), FILES))
check("publishing depends on the tag", hygiene.pruefe_veroeffentlichen_am_tag(str(ROOT)))
check("Dependabot auto-merge follows the template", automerge.pruefe(str(ROOT)))


def search_engine_pins():
    """The search engines are pinned once, in deploy/compose.yml, by tag and digest, where Dependabot moves them in one
    pull request. The tests start them from that pin (scripts/search-engines.sh); a second copy (a Dockerfile, a service
    of ci.yml) would make every update of Dependabot red, because it moves only the files it reads."""
    found = []
    compose = (ROOT / "deploy/compose.yml").read_text(encoding="utf-8")
    for repo in ("getmeili/meilisearch", "opensearchproject/opensearch"):
        if not re.search(r"^    image: %s:\S+@sha256:[0-9a-f]{64}$" % re.escape(repo), compose, re.M):
            found.append(f"deploy/compose.yml does not pin {repo} by tag and digest")
    if (ROOT / "scripts/search").exists():
        found.append("scripts/search exists: the pins live in deploy/compose.yml only")
    workflow = (ROOT / ".github/workflows/ci.yml").read_text(encoding="utf-8")
    if re.search(r"getmeili/|opensearchproject/", workflow):
        found.append("ci.yml names a search engine image: the pins live in deploy/compose.yml only")
    engines = (ROOT / "scripts/search-engines.sh").read_text(encoding="utf-8")
    if "deploy/compose.yml" not in engines or "scripts/search/Dockerfile" in engines:
        found.append("scripts/search-engines.sh does not read the pins from deploy/compose.yml")
    return found


check("the search engines are pinned once, in deploy/compose.yml", search_engine_pins())


PIN = re.compile(r"[\w./-]+(?::[\w.-]+)?@sha256:[0-9a-f]{64}")
# A pin that no tool shall move, with its reason: (file, the start of its line).
PINS_THAT_STAY = {
    # The version the upgrade test of the search starts from: it must stay behind the pin of deploy/compose.yml.
    ("scripts/check-services.sh", "UPGRADE_FROM="),
}


def pins_nobody_moves(texts):
    """An image pinned by digest is only as good as the tool that moves it. Read by one: the Dockerfiles of a `docker`
    directory of Dependabot, the compose files of a `docker-compose` one, and what a custom manager of Renovate
    matches. A pin anywhere else ages for good."""
    dependabot = texts[".github/dependabot.yml"]
    read = {"docker": r"[^/]*dockerfile[^/]*", "docker-compose": r"(docker-)?compose[^/]*\.ya?ml"}
    patterns = []
    for ecosystem, directory in re.findall(r"^  - package-ecosystem: (\S+)\n    directory: /(\S*)$", dependabot, re.M):
        if ecosystem in read:
            prefix = re.escape(directory + "/") if directory else ""
            patterns.append(re.compile(prefix + read[ecosystem], re.I))
    managers = json.loads(texts[".github/renovate.json"]).get("customManagers", [])

    def renovate_reads(path, text, pin):
        for m in managers:
            if not any(re.search(p[1:-1], path) for p in m.get("managerFilePatterns", [])):
                continue
            for s in m.get("matchStrings", []):
                if any(pin.group(0).rsplit("@", 1)[1] in h.group(0)
                       for h in re.finditer(s.replace("(?<", "(?P<"), text)):
                    return True
        return False

    found = []
    for path, text in texts.items():
        if any(p.fullmatch(path) for p in patterns):
            continue
        for pin in PIN.finditer(text):
            line = text[text.rfind("\n", 0, pin.start()) + 1:pin.start()]
            if any(path == f and line.startswith(start) for f, start in PINS_THAT_STAY):
                continue
            if not renovate_reads(path, text, pin):
                found.append(f"{path}: {pin.group(0)[:60]}… is read by no tool")
    return found


def tracked_texts():
    texts = {}
    for path in FILES:
        try:
            texts[path] = (ROOT / path).read_text(encoding="utf-8")
        except (UnicodeDecodeError, FileNotFoundError, IsADirectoryError):
            continue
    return texts


TEXTS = tracked_texts()
check("every image digest stands where a tool moves it", pins_nobody_moves(TEXTS))
planted = "debian:trixie-slim@sha256:" + "0" * 64
check("a digest in a script or in a directory Dependabot does not read is found",
      [] if pins_nobody_moves({**TEXTS, "scripts/planted.sh": f"docker run {planted}\n"})
      and pins_nobody_moves({**TEXTS, "tools/Dockerfile": f"FROM {planted}\n"})
      else ["a planted pin stays unnoticed"])


def opensearch_ignores_the_disk():
    """The OpenSearch of the tests switches its disk watermarks off: above 90 % of the host's disk it refuses to create
    an index, so a test would turn red because the machine is full. The deployment template keeps the protection."""
    setting = "cluster.routing.allocation.disk.threshold_enabled"
    found = []
    script = (ROOT / "scripts/search-engines.sh").read_text(encoding="utf-8")
    if f"-e {setting}=false" not in script:
        found.append(f"scripts/search-engines.sh does not start OpenSearch with {setting}=false")
    if setting in (ROOT / "deploy/compose.yml").read_text(encoding="utf-8"):
        found.append(f"deploy/compose.yml touches {setting}: production keeps the disk watermarks")
    return found


check("the OpenSearch of the tests does not depend on the host's disk", opensearch_ignores_the_disk())


def containers_take_their_volumes():
    """A container removed with `docker rm` leaves its anonymous volumes behind (the images of Meilisearch, OpenSearch
    and Samba declare some), one set per test run, until the disk is full. Every removal in scripts/ takes them along."""
    found = []
    removal = re.compile(r"\b(?:docker|dock) rm\b(?!i)((?:\s+-[\w-]+)*)")
    for path in sorted((ROOT / "scripts").glob("*.sh")):
        for number, line in enumerate(path.read_text(encoding="utf-8").splitlines(), 1):
            for m in removal.finditer(line):
                flags = m.group(1).split()
                if not any(f == "--volumes" or (not f.startswith("--") and "v" in f) for f in flags):
                    found.append(f"{path.relative_to(ROOT)}:{number} removes a container without its volumes (-v)")
    return found


check("test containers are removed with their volumes", containers_take_their_volumes())

# ---- Files
check("scripts are executable", hygiene.pruefe_ausfuehrbar(str(ROOT), [
    "scripts/check.sh", "scripts/_go_check.sh", "scripts/_residue_check.sh", "scripts/build-js.sh", "tests/test_repo.py"]))
check("required files present", hygiene.pruefe_pflichtdateien(str(ROOT), [
    "LICENSE", "README.md", "i18n/README.de.md", "CHANGELOG.md", "SECURITY.md", "i18n/SECURITY.de.md",
    "CODE_OF_CONDUCT.md", "i18n/CODE_OF_CONDUCT.de.md", "CONTRIBUTING.md", "i18n/CONTRIBUTING.de.md",
    "docs/concept.md", ".gitignore", ".github/dependabot.yml", "audit/go.mod",
    ".github/workflows/ci.yml", ".github/workflows/audit.yml", ".github/workflows/release.yml",
    "go.mod", "internal/version/version.go", "scripts/check.sh", "scripts/_residue_check.sh",
    "scripts/_backlog.py", "tests/_kit/hygiene.py", "tests/_kit/backlog.py", "backlog/README-KONVENTION.md"]))
check("CHANGELOG follows Keep a Changelog", hygiene.pruefe_changelog_kategorien(str(ROOT), POLICY))
check("translations keep the shape of the original", hygiene.pruefe_uebersetzungs_struktur(str(ROOT), [
    ("README.md", "i18n/README.de.md"), ("SECURITY.md", "i18n/SECURITY.de.md"),
    ("CONTRIBUTING.md", "i18n/CONTRIBUTING.de.md"), ("docs/mcp.md", "i18n/docs/mcp.de.md"),
    ("docs/page-kinds.md", "i18n/docs/page-kinds.de.md"),
    ("docs/concept.md", "i18n/docs/concept.de.md"),
    ("docs/connectors.md", "i18n/docs/connectors.de.md"),
    ("docs/bookmarks.md", "i18n/docs/bookmarks.de.md"),
    ("docs/news.md", "i18n/docs/news.de.md"),
    ("docs/tenants.md", "i18n/docs/tenants.de.md"),
    ("docs/sign-in.md", "i18n/docs/sign-in.de.md"),
    ("docs/systemd.md", "i18n/docs/systemd.de.md"),
    *((f"docs/{name}.md", f"i18n/docs/{name}.de.md") for name in (
        "data-pages", "editor", "export", "files", "modules", "parts", "rights", "search", "secrets", "services",
        "tables", "time-tracking"))]))

# Every page of docs/ has a German one, and each side links the other (T-193).
docs = sorted(p.stem for p in (ROOT / "docs").glob("*.md"))
r.check("every page of docs/ is found", len(docs) > 20, f"only {len(docs)}")
r.check("every page of docs/ has its German page", not [d for d in docs if not (ROOT / f"i18n/docs/{d}.de.md").is_file()],
        ", ".join(d for d in docs if not (ROOT / f"i18n/docs/{d}.de.md").is_file()))
unlinked = [d for d in docs if (ROOT / f"i18n/docs/{d}.de.md").is_file() and (
    f"../i18n/docs/{d}.de.md" not in (ROOT / f"docs/{d}.md").read_text(encoding="utf-8")
    or f"../../docs/{d}.md" not in (ROOT / f"i18n/docs/{d}.de.md").read_text(encoding="utf-8"))]
r.check("each page of docs/ and its German page link each other", not unlinked, ", ".join(unlinked))
r.check("no German page without its original", not [p.name for p in (ROOT / "i18n/docs").glob("*.de.md") if p.name[:-6] not in docs])

# GitHub's community detector compares the file with the template and tolerates no foreign content.
coc = (ROOT / "CODE_OF_CONDUCT.md").read_text(encoding="utf-8")
r.check("CODE_OF_CONDUCT.md stays pure", coc.startswith("# Contributor Covenant Code of Conduct")
        and not any(x in coc for x in ("<img", "<p align", "Deutsch", "+++")))
r.check("CODE_OF_CONDUCT.md names the contact", "mail@ollornog.de" in coc)

# ---- No compiled programs. A `go build ./cmd/<name>` without -o in the root of a working tree writes the binary there,
# and `git add -A` takes it along; a binary carries the paths of the machine that built it (2026-11-24: underdoc-samba
# went in with #204). The kit's artifact check goes by names and endings and its infrastructure check skips binary files,
# so neither saw it.
BINARY_MAGIC = (b"\x7fELF", b"\xfe\xed\xfa\xce", b"\xfe\xed\xfa\xcf", b"\xce\xfa\xed\xfe", b"\xcf\xfa\xed\xfe",
                b"\xca\xfe\xba\xbe", b"MZ")


def compiled_programs():
    found = []
    for rel in FILES:
        path = ROOT / rel
        if not path.is_file() or path.is_symlink():
            continue
        with path.open("rb") as f:
            head = f.read(4)
        if head.startswith(BINARY_MAGIC):
            found.append(rel)
    return found


def programs_ignored():
    ignored = set((ROOT / ".gitignore").read_text(encoding="utf-8").split())
    return [f"/{d.name} is not in .gitignore" for d in sorted((ROOT / "cmd").iterdir())
            if d.is_dir() and f"/{d.name}" not in ignored]


check("no compiled program is tracked (ELF, Mach-O, PE)", compiled_programs())
check("the binary of every cmd/* program is ignored in the root", programs_ignored())

# ---- Go variant of the kit
check("check tools pinned in audit/go.mod", golang.pruefe_go_werkzeuge(str(ROOT)))
check("Dependabot covers every go.mod and Dockerfile", golang.pruefe_dependabot_go(str(ROOT), FILES))
check("check.sh calls the Go part of the gate", golang.pruefe_go_check_verdrahtet(str(ROOT)))

# ---- Text, backlog, runners, policy
check("texts: links, anchors, front matter", hygiene.pruefe_texte(str(ROOT), FILES))
check("text fast path wired into check.sh", hygiene.pruefe_nur_text(str(ROOT)))
check("backlog is structurally sound", backlog.alle_pruefungen(str(ROOT)))
r.check("backlog has entries", bool(backlog.lade(str(ROOT))))
check("every test file is called by a runner", hygiene.pruefe_testdateien_gerufen(str(ROOT)))
check("parallel workers come from CI_KERNE", hygiene.pruefe_parallel_worker(str(ROOT), FILES))
check("citation patterns hit no code", hygiene.pruefe_belegstellen_eng(str(ROOT), FILES, []))
check("every kit check is in exactly one list", hygiene.pruefe_tabelle_vollstaendig())
check("every policy key is read", hygiene.pruefe_policy_schluessel_gelesen(POLICY))

check("every kit check is called or excluded with a reason", hygiene.pruefe_kit_prueffunktionen_gerufen(str(ROOT), ausgenommen={
    "pruefe_run_all_sammelt_automatisch": "no run_all.py: the tests are Go, hygiene is this one script",
    "pruefe_python_matrix": "Go repository, no Python matrix",
    "pruefe_python_matrix_regel": "Go repository, no Python matrix",
    "pruefe_requires_python": "no pyproject.toml",
    "pruefe_extras_imports": "no pyproject.toml, no extras",
    "pruefe_versionsgleichstand": "the version is in internal/version/version.go and is checked above",
}))
check("every kit check saw something", hygiene.pruefe_etwas_gesehen())

sys.exit(r.done())
