"""Go-Repos: Werkzeug-Pins und Dependabot-Abdeckung — die Go-Variante des Kits (seit 0.38.0).

Diese Datei wird von `repokit sync --go` hierher kopiert — nicht von Hand ändern. Sie liegt nur in Repos,
die die Go-Variante gewählt haben (`scripts/_go_check.sh` ist da); dort fordert
`hygiene.pruefe_kit_prueffunktionen_gerufen` ihren Aufruf, in allen anderen Repos nicht.

WARUM (PO 2026-10-22, „Standard für schlichte Webserver in Go“): Der Go-Teil des Tors (`scripts/_go_check.sh`)
baut seine Prüfwerkzeuge aus `audit/go.mod`. Fehlt dort ein Werkzeug, bricht er ab; fehlt der
Dependabot-Eintrag für dieses Modul, veraltet der Pin still. Ebenso ein Dockerfile ohne `docker`-Eintrag:
das Basis-Abbild bliebe auf ewig beim Digest vom Tag des Anlegens. Beides ist im Repo ablesbar, also hier.

ORT (Kit 0.78.0): `audit/`, nicht `.github/audit/`. GitHub weist Dependabot-PRs eines Nicht-Actions-Ökosystems ab, dessen
Verzeichnis unter `/.github/` liegt (`create_pull_request` → 400 „invalid or unauthorized changes“, offen bei GitHub:
dependabot-core #15237, #15721); gemessen 2026-11-28 mit einem Wegwerf-Repo: `/.github/audit` 400, `/audit` PR. Altbestand
verlegt `repokit sync`; liegt er noch dort, ist das ein Befund.

stdlib-only, kein YAML-Parser: gelesen werden nur `package-ecosystem`, `directory` und `default-days`.
"""
from __future__ import annotations

import os
import re

from .hygiene import mit_fallzahl, zaehle_fall, zeilen_wie_grep

WERKZEUG_DIR = "audit"
WERKZEUG_MOD = f"{WERKZEUG_DIR}/go.mod"
WERKZEUG_MOD_ALT = ".github/audit/go.mod"   # bis 0.77.0
# Werkzeug -> Paket, wie _go_check.sh es baut.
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
    """Die Pakete der `tool`-Direktiven — Einzelzeile UND Block (`tool ( … )`)."""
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
    """`audit/go.mod` pinnt jedes Werkzeug, das `scripts/_go_check.sh` baut, und `go.sum` liegt daneben."""
    text = _lies(root, WERKZEUG_MOD)
    alt = _lies(root, WERKZEUG_MOD_ALT) is not None
    if text is None:
        if alt:
            return [f"{WERKZEUG_MOD_ALT} liegt am alten Ort — Dependabot kann dort keine gomod-PRs öffnen "
                    f"(dependabot-core #15237); `repokit sync` verlegt es nach {WERKZEUG_MOD}"]
        return [f"{WERKZEUG_MOD} fehlt — es pinnt staticcheck und govulncheck für scripts/_go_check.sh"]
    treffer = []
    if alt:
        treffer.append(f"{WERKZEUG_MOD_ALT} liegt neben {WERKZEUG_MOD} — eine Doppelstruktur; das alte Modul entfernen")
    direktiven = tool_direktiven(text)
    for name, paket in sorted(WERKZEUGE.items()):
        zaehle_fall()
        if paket not in direktiven:
            treffer.append(f"{WERKZEUG_MOD}: keine tool-Direktive für {name} ({paket}) — "
                           f"`go -C {WERKZEUG_DIR} get -tool {paket}@<version>`")
    if _lies(root, f"{WERKZEUG_DIR}/go.sum") is None:
        treffer.append(f"{WERKZEUG_DIR}/go.sum fehlt — ohne Prüfsummen ist der Pin keiner")
    return treffer


def dependabot_eintraege(text: str) -> list[dict[str, str]]:
    """Je `- package-ecosystem:`-Block: Ökosystem, Verzeichnis, default-days (Text, wie geschrieben)."""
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
    """Jedes go.mod und jedes Dockerfile ist von Dependabot abgedeckt, mit Wartezeit.

    - je Verzeichnis mit `go.mod` (auch `audit`) ein Eintrag `gomod`,
    - kein Eintrag `gomod` unter `/.github/` (Dependabot kann dort keine PRs öffnen, dependabot-core #15237),
    - je Verzeichnis mit `Dockerfile` ein Eintrag `docker`,
    - jeder dieser Einträge mit `cooldown: default-days` (PO 2026-09-28: drei Tage).
    """
    text = _lies(root, ".github/dependabot.yml")
    if text is None:
        return [".github/dependabot.yml fehlt"]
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
            treffer.append(f".github/dependabot.yml: Eintrag `gomod` für directory {v} — GitHub weist Dependabot-PRs "
                           "unter /.github/ ab (create_pull_request 400, dependabot-core #15237); das Modul nach "
                           f"/{WERKZEUG_DIR} verlegen (`repokit sync`)")
    for oeko, verz, rel in soll:
        zaehle_fall()
        passend = [e for e in eintraege if e["oeko"] == oeko and e.get("verzeichnis") == verz]
        if not passend:
            treffer.append(f"{rel}: kein Dependabot-Eintrag `{oeko}` für directory {verz}")
        elif not all(e.get("tage") for e in passend):
            treffer.append(f"{rel}: Dependabot-Eintrag `{oeko}` {verz} ohne cooldown default-days")
    return treffer


def pruefe_go_check_verdrahtet(root: str) -> list[str]:
    """`scripts/check.sh` ruft den Go-Teil des Tors — eine gelieferte Prüfung, die niemand ruft, ist keine."""
    zaehle_fall()
    text = _lies(root, "scripts/check.sh")
    if text is None:
        return ["scripts/check.sh fehlt"]
    aufrufe = [z for z in zeilen_wie_grep(text)
               if "scripts/_go_check.sh" in z and not z.lstrip().startswith("#")]
    if not aufrufe:
        return ["scripts/check.sh ruft scripts/_go_check.sh nicht auf"]
    return []


pruefe_go_werkzeuge = mit_fallzahl("golang.pruefe_go_werkzeuge", pruefe_go_werkzeuge)
pruefe_dependabot_go = mit_fallzahl("golang.pruefe_dependabot_go", pruefe_dependabot_go)
pruefe_go_check_verdrahtet = mit_fallzahl("golang.pruefe_go_check_verdrahtet", pruefe_go_check_verdrahtet)
