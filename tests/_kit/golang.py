"""Go repos: tool pins and Dependabot coverage — the kit's Go variant (since 0.38.0).

This file is copied here by `repokit sync --go` — do not edit by hand. It exists only in repos
that chose the Go variant (`scripts/_go_check.sh` is there); there
`hygiene.pruefe_kit_prueffunktionen_gerufen` demands its call, in all other repos it does not.

WHY (PO 2026-10-22, "standard for plain web servers in Go"): The Go part of the gate (`scripts/_go_check.sh`)
builds its check tools from `audit/go.mod`. If a tool is missing there, it aborts; if the
Dependabot entry for this module is missing, the pin silently goes stale. Likewise a Dockerfile without a `docker` entry:
the base image would stay forever at the digest of the tag from the day it was created. Both can be read off the repo, so here.

LOCATION (kit 0.78.0): `audit/`, not `.github/audit/`. GitHub rejects Dependabot PRs of a non-Actions ecosystem whose
directory lies under `/.github/` (`create_pull_request` → 400 "invalid or unauthorized changes", open at GitHub:
dependabot-core #15237, #15721); measured 2026-11-28 with a throwaway repo: `/.github/audit` 400, `/audit` PR. Old stock
is moved by `repokit sync`; if it still lies there, that is a finding.

stdlib-only, no YAML parser: only `package-ecosystem`, `directory` and `default-days` are read.
"""
from __future__ import annotations

import json
import os
import re

from .hygiene import mit_fallzahl, zaehle_fall, zeilen_wie_grep

WERKZEUG_DIR = "audit"
WERKZEUG_MOD = f"{WERKZEUG_DIR}/go.mod"
WERKZEUG_MOD_ALT = ".github/audit/go.mod"   # bis 0.77.0
# tool -> package, as _go_check.sh builds it.
WERKZEUGE = {
    "staticcheck": "honnef.co/go/tools/cmd/staticcheck",
    "govulncheck": "golang.org/x/vuln/cmd/govulncheck",
}


def _lies(root: str, rel: str) -> str | None:
    try:
        with open(os.path.join(root, rel), encoding="utf-8") as fh:
            return fh.read()
    except OSError:
        return None


def tool_direktiven(go_mod: str) -> set[str]:
    """The packages of the `tool` directives — single line AND block (`tool ( … )`)."""
    pakete: set[str] = set()
    im_block = False
    for zeile in zeilen_wie_grep(go_mod):
        z = zeile.split("//", 1)[0].strip()
        if im_block:
            if z == ")":
                im_block = False
            elif z:
                pakete.add(z)
            continue
        if re.fullmatch(r"tool\s*\(", z):
            im_block = True
        elif m := re.fullmatch(r"tool\s+(\S+)", z):
            pakete.add(m.group(1))
    return pakete


def pruefe_go_werkzeuge(root: str) -> list[str]:
    """`audit/go.mod` pins every tool that `scripts/_go_check.sh` builds, and `go.sum` is next to it."""
    text = _lies(root, WERKZEUG_MOD)
    alt = _lies(root, WERKZEUG_MOD_ALT) is not None
    if text is None:
        if alt:
            return [f"{WERKZEUG_MOD_ALT} is at the old location — Dependabot cannot open gomod PRs there "
                    f"(dependabot-core #15237); `repokit sync` moves it to {WERKZEUG_MOD}"]
        return [f"{WERKZEUG_MOD} is missing — it pins staticcheck and govulncheck for scripts/_go_check.sh"]
    treffer = []
    if alt:
        treffer.append(f"{WERKZEUG_MOD_ALT} lies next to {WERKZEUG_MOD} — a double structure; remove the old module")
    direktiven = tool_direktiven(text)
    for name, paket in sorted(WERKZEUGE.items()):
        zaehle_fall()
        if paket not in direktiven:
            treffer.append(f"{WERKZEUG_MOD}: no tool directive for {name} ({paket}) — "
                           f"`go -C {WERKZEUG_DIR} get -tool {paket}@<version>`")
    if _lies(root, f"{WERKZEUG_DIR}/go.sum") is None:
        treffer.append(f"{WERKZEUG_DIR}/go.sum is missing — without checksums the pin is none")
    return treffer


def dependabot_eintraege(text: str) -> list[dict[str, str]]:
    """Per `- package-ecosystem:` block: ecosystem, directory, default-days (text, as written)."""
    eintraege: list[dict[str, str]] = []
    aktuell: dict[str, str] | None = None
    for zeile in zeilen_wie_grep(text):
        z = zeile.split("#", 1)[0].rstrip()
        if m := re.match(r"\s*-\s*package-ecosystem:\s*[\"']?([\w-]+)", z):
            aktuell = {"oeko": m.group(1)}
            eintraege.append(aktuell)
        elif aktuell is not None and (m := re.match(r"\s+directory:\s*[\"']?([^\"'\s]+)", z)):
            aktuell["verzeichnis"] = m.group(1).rstrip("/") or "/"
        elif aktuell is not None and (m := re.match(r"\s+default-days:\s*(\d+)", z)):
            aktuell["tage"] = m.group(1)
    return eintraege


def pruefe_dependabot_go(root: str, dateien: list[str]) -> list[str]:
    """Every go.mod and every Dockerfile is covered by Dependabot, with a cooldown.

    - one entry `gomod` per directory with `go.mod` (also `audit`),
    - no entry `gomod` under `/.github/` (Dependabot cannot open PRs there, dependabot-core #15237),
    - one entry `docker` per directory with a `Dockerfile`,
    - each of these entries with `cooldown: default-days` (PO 2026-09-28: three days).
    """
    text = _lies(root, ".github/dependabot.yml")
    if text is None:
        return [".github/dependabot.yml is missing"]
    eintraege = dependabot_eintraege(text)
    treffer = []
    soll: list[tuple[str, str, str]] = []
    for rel in sorted(dateien):
        name = os.path.basename(rel)
        verz = "/" + os.path.dirname(rel) if os.path.dirname(rel) else "/"
        if name == "go.mod" and "/testdata/" not in "/" + rel:
            soll.append(("gomod", verz, rel))
        elif name == "Dockerfile":
            soll.append(("docker", verz, rel))
    for e in eintraege:
        zaehle_fall()
        v = e.get("verzeichnis", "")
        if e["oeko"] == "gomod" and (v == "/.github" or v.startswith("/.github/")):
            treffer.append(f".github/dependabot.yml: entry `gomod` for directory {v} — GitHub rejects Dependabot PRs "
                           "under /.github/ (create_pull_request 400, dependabot-core #15237); move the module to "
                           f"/{WERKZEUG_DIR} (`repokit sync`)")
    for oeko, verz, rel in soll:
        zaehle_fall()
        passend = [e for e in eintraege if e["oeko"] == oeko and e.get("verzeichnis") == verz]
        if not passend:
            treffer.append(f"{rel}: no Dependabot entry `{oeko}` for directory {verz}")
        elif not all(e.get("tage") for e in passend):
            treffer.append(f"{rel}: Dependabot entry `{oeko}` {verz} without cooldown default-days")
    return treffer + pruefe_go_toolchain_renovate(root, dateien)


# --- The Go toolchain moves by itself (todo @1bba2c, S16)
#
# WHY: Dependabot never raises the `toolchain` line of go.mod (dependabot-core #13520). Go point releases are security
# releases: GO-2026-7052 left govulncheck red for two days until UnderDoc #255 raised go1.27.5 by hand. Renovate reads
# the line (manager gomod, depType toolchain, datasource golang-version with release dates). The group go-toolchain moves
# it together with the golang build image of the Dockerfiles in ONE pull request; Dependabot leaves the golang image
# alone, else two PRs would move half each. The acceptance is the repo's required workflows (setup-go reads the
# toolchain line since v6, the image check builds the Dockerfile); Renovate merges once every check is green, the
# workflow_run trigger of renovate.yml names every required workflow so the last one to finish starts the merge.
# No waiting period (`minimumReleaseAge: 0 days`, PO 2026-12-13): a Go point release is a security fix, and the three
# days of the cooldown rule kept govulncheck red; the required checks still accept the new toolchain.
# Template: kit/vorlagen/renovate.json and renovate.yml (`repokit sync` writes them only if missing).
RENOVATE_JSON = ".github/renovate.json"
RENOVATE_YML = ".github/workflows/renovate.yml"
_GRUPPE = {"groupName": "go-toolchain", "groupSlug": "go-toolchain", "minimumReleaseAge": "0 days",
           "schedule": ["at any time"], "automerge": True, "automergeType": "pr", "platformAutomerge": False}
# The rules of the template, without `description`. Order matters: the first switches gomod and dockerfile off, the
# two after it switch the group on (a later rule wins in Renovate).
GO_TOOLCHAIN_REGELN = [
    {"matchManagers": ["gomod", "dockerfile"], "enabled": False},
    {"matchManagers": ["gomod"], "matchDepTypes": ["toolchain"], "enabled": True, **_GRUPPE},
    {"matchManagers": ["dockerfile"], "matchDepNames": ["golang"], "enabled": True, **_GRUPPE},
]
GOLANG_FROM = re.compile(r"^\s*FROM\s+(?:--\S+\s+)*(?:docker\.io/(?:library/)?)?golang:", re.I | re.M)


ALTE_WARTEZEIT = "3 days"   # the value of kit 0.98.0 (cooldown rule); repos copied it with the template


def _ohne_beschreibung(regel: object) -> object:
    """The rule without `description`; the old waiting period of the go-toolchain group counts as the new one.

    Transition (after 0.98.0, @29ac71): repos that took the template with 0.98.0 carry `minimumReleaseAge: 3 days` and
    `renovate.json` belongs to the repo (`repokit sync` never rewrites it, the wache may not push it). Demanding
    `0 days` at once would turn every sync PR of those repos red while the repo edit waits for the new kit. So both
    values pass for now; any other value is a finding. A later kit release drops the old one (ALTE_WARTEZEIT).
    """
    if not isinstance(regel, dict):
        return regel
    aus = {k: v for k, v in regel.items() if k != "description"}
    if aus.get("groupName") == "go-toolchain" and aus.get("minimumReleaseAge") == ALTE_WARTEZEIT:
        aus["minimumReleaseAge"] = _GRUPPE["minimumReleaseAge"]
    return aus


def pruefe_go_toolchain_renovate(root: str, dateien: list[str]) -> list[str]:
    """A Go repo whose go.mod pins a `toolchain` (or whose Dockerfile builds on golang) has Renovate move both.

    - `.github/renovate.json` holds the rules GO_TOOLCHAIN_REGELN in this order, `enabledManagers` (if set) names
      gomod and dockerfile;
    - every Dependabot `docker` entry for a directory whose Dockerfile builds FROM golang ignores `golang`;
    - `.github/workflows/renovate.yml` starts on workflow_run of every required workflow, runs where the auto-merge
      runs (public: ubuntu-latest, private: self-hosted), and lets Renovate read 10 Docker Hub pages (release dates);
    - a required workflow sets Go up from go.mod (`go-version-file: go.mod`): that build is the acceptance.
    """
    from . import automerge   # noqa: PLC0415 — sibling kit module, in every repo
    toolchain = [rel for rel in dateien if os.path.basename(rel) == "go.mod" and "/testdata/" not in "/" + rel
                 and re.search(r"^toolchain\s+go\S+", _lies(root, rel) or "", re.M)]
    golang_dockerfiles = [rel for rel in dateien if os.path.basename(rel) == "Dockerfile"
                          and GOLANG_FROM.search(_lies(root, rel) or "")]
    if not toolchain and not golang_dockerfiles:
        return []
    zaehle_fall()
    treffer: list[str] = []
    anlass = ", ".join(toolchain + golang_dockerfiles)
    text = _lies(root, RENOVATE_JSON)
    if text is None:
        treffer.append(f"{RENOVATE_JSON} is missing — Dependabot never raises the Go toolchain ({anlass}); "
                       "`repokit sync` writes the template")
    else:
        try:
            konfig = json.loads(text)
        except ValueError as e:
            konfig = None
            treffer.append(f"{RENOVATE_JSON} is no valid JSON ({e})")
        if isinstance(konfig, dict):
            regeln = [_ohne_beschreibung(r) for r in konfig.get("packageRules") or []]
            stellen = []
            for soll in GO_TOOLCHAIN_REGELN:
                zaehle_fall()
                stellen.append(regeln.index(soll) if soll in regeln else -1)
            if -1 in stellen:
                treffer.append(f"{RENOVATE_JSON}: packageRules lack the go-toolchain rules of the kit template "
                               f"(rule {stellen.index(-1) + 1} of {len(GO_TOOLCHAIN_REGELN)}, kit/vorlagen/renovate.json)")
            elif stellen != sorted(stellen):
                treffer.append(f"{RENOVATE_JSON}: the go-toolchain rules stand out of order — the rule that switches "
                               "gomod and dockerfile off must come first, else it switches the group off")
            an = konfig.get("enabledManagers")
            if an is not None:
                fehlt = [m for m in ("gomod", "dockerfile") if m not in an]
                if fehlt:
                    treffer.append(f"{RENOVATE_JSON}: enabledManagers lacks {', '.join(fehlt)} — the go-toolchain "
                                   "group would find nothing")
    dby = _lies(root, ".github/dependabot.yml") or ""
    for rel in golang_dockerfiles:
        zaehle_fall()
        verz = "/" + os.path.dirname(rel) if os.path.dirname(rel) else "/"
        bloecke = [b for _, b in automerge._dependabot_actions_bloecke(dby, ("docker",))
                   if verz in [d.rstrip("/") or "/" for d in automerge._dependabot_verzeichnisse(b)]]
        if bloecke and not all(any(re.match(r"^\s*-?\s*dependency-name:\s*[\"']?golang[\"']?\s*(#.*)?$", z) for z in b)
                               for b in bloecke):
            treffer.append(f"{rel}: the Dependabot entry `docker` {verz} does not ignore `golang` — Renovate moves the "
                           "golang image with the toolchain (group go-toolchain); Dependabot would move it alone")
    wf = _lies(root, RENOVATE_YML)
    if wf is None:
        treffer.append(f"{RENOVATE_YML} is missing — nothing runs Renovate (`repokit sync` writes the template)")
        return treffer
    wfs = automerge._workflows(root)
    am = _lies(root, automerge.WORKFLOW) or ""
    pflicht = ((automerge._wert(automerge.je_repo_block(am) or "", "required_workflows") or "").split())
    namen = [automerge._name(wfs[p]) for p in pflicht if p in wfs]
    lauf = " ".join(automerge.ausloeser(wf).get("workflow_run", []))
    for n in namen:
        zaehle_fall()
        if n and not re.search(r"[\[,\s]\s*[\"']?" + re.escape(n) + r"[\"']?\s*[,\]]", lauf):
            treffer.append(f"{RENOVATE_YML}: workflow_run does not name the required workflow {n!r} — the merge "
                           "would wait for the next daily run when it finishes last")
    soll_runner = automerge.runner({k: v for k, v in wfs.items() if k != "renovate.yml"})
    if not re.search(r"^\s*runs-on:\s*" + re.escape(soll_runner) + r"\s*(#.*)?$", wf, re.M):
        treffer.append(f"{RENOVATE_YML}: runs-on should be {soll_runner} (like the auto-merge)")
    # Set, not mentioned: `-e RENOVATE_DOCKER_MAX_PAGES=10` of the docker call or an env entry — a comment counts not.
    if not re.search(r"^\s*(?:-e\s+RENOVATE_DOCKER_MAX_PAGES=10\b|RENOVATE_DOCKER_MAX_PAGES:\s*[\"']?10[\"']?\s*(#.*)?$)",
                     wf, re.M):
        treffer.append(f"{RENOVATE_YML}: without RENOVATE_DOCKER_MAX_PAGES=10 Docker Hub gives the golang image no "
                       "release date, and minimumReleaseAge holds the group forever")
    if not any(re.search(r"go-version-file:\s*[\"']?go\.mod", wfs.get(p, "")) for p in pflicht):
        treffer.append("no required workflow sets Go up from go.mod (`go-version-file: go.mod`) — nothing would build "
                       "and test with the new toolchain")
    return treffer


def pruefe_go_check_verdrahtet(root: str) -> list[str]:
    """`scripts/check.sh` calls the Go part of the gate — a delivered check that nobody calls is none."""
    zaehle_fall()
    text = _lies(root, "scripts/check.sh")
    if text is None:
        return ["scripts/check.sh is missing"]
    aufrufe = [z for z in zeilen_wie_grep(text)
               if "scripts/_go_check.sh" in z and not z.lstrip().startswith("#")]
    if not aufrufe:
        return ["scripts/check.sh does not call scripts/_go_check.sh"]
    return []


pruefe_go_werkzeuge = mit_fallzahl("golang.pruefe_go_werkzeuge", pruefe_go_werkzeuge)
pruefe_dependabot_go = mit_fallzahl("golang.pruefe_dependabot_go", pruefe_dependabot_go)
pruefe_go_check_verdrahtet = mit_fallzahl("golang.pruefe_go_check_verdrahtet", pruefe_go_check_verdrahtet)
