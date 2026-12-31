# Dienste neben UnderDoc

<p><a href="../../docs/services.md">English</a> · <b>Deutsch</b></p>

UnderDoc ist ein Programm mit PostgreSQL. Ein paar Dinge kann es mit einem Dienst daneben besser, jeder davon optional:
[`deploy/compose.yml`](../../deploy/compose.yml) startet sie mit Docker Compose, per Tag und Digest festgehalten.
UnderDoc selbst und PostgreSQL stehen nicht in dieser Datei: Sie laufen so, wie eine Installation sie betreibt (siehe
README), oder mit der eigenen Schranke von UnderDoc aus [`deploy/gate/compose.yml`](../../deploy/gate/compose.yml)
([sign-in.de.md](sign-in.de.md)). Ein Host ohne Container betreibt sie alle als Dienste ([systemd.de.md](systemd.de.md)).

| Dienst | Wofür | Profil | Port (nur Loopback) | Einstellungen in UnderDoc |
|---|---|---|---|---|
| Meilisearch | Die Suche (ADR-24, [docs/search.md](../../docs/search.md)), die Standard-Engine | immer | 7700 | `UNDERDOC_SEARCH_URL=http://127.0.0.1:7700`, der Schlüssel in der Datei aus `UNDERDOC_SEARCH_KEY_FILE` oder in `UNDERDOC_SEARCH_KEY` |
| Mailpit | Fängt in Entwicklung und Tests jede Mail ab (M-7, M-22); es stellt nichts zu | immer | 1025 (SMTP), 8025 (Web) | noch keine: UnderDoc verschickt bisher keine Mail (bis M-22 steht `scripts/check-services.sh` dafür ein) |
| OpenSearch | Die Suche, als Wahl aus ADR-24 | `opensearch` | 9200 | `UNDERDOC_SEARCH_ENGINE=opensearch`, `UNDERDOC_SEARCH_URL=http://127.0.0.1:9200` |
| Gotenberg | Vorschauen von Office-Dateien ([docs/files.md](../../docs/files.md)) | `office` | 3000 | `UNDERDOC_OFFICE_URL=http://127.0.0.1:3000` |

```bash
cd deploy
printf 'MEILI_MASTER_KEY=%s\n' "$(openssl rand -hex 24)" > .env && chmod 600 .env
docker compose up -d                                  # Meilisearch and Mailpit
docker compose --profile opensearch --profile office up -d   # and the optional ones
```

UnderDoc liest den Schlüssel von Meilisearch aus einer Datei, die nur UnderDoc lesen kann (Modus 0400), genannt in
`UNDERDOC_SEARCH_KEY_FILE`, oder, wo es in einem Container läuft, der seine Einstellungen aus einer `.env`-Datei
bekommt, aus `UNDERDOC_SEARCH_KEY` (ein Nur-Lese-Container kann kein Compose-Secret aus der Umgebung annehmen). Ein
neuer Index wird von selbst gefüllt, wenn `serve` startet, und ein Index, den der Suchdienst verloren hat, während
UnderDoc läuft, binnen Sekunden ([docs/search.md](../../docs/search.md)); `underdoc reindex` füllt ihn von Hand neu.

**Regeln, die die Datei einhält:**

- Jeder Port hört nur auf Loopback. Niemand außer UnderDoc spricht mit diesen Diensten; der Browser fragt UnderDoc.
- Geheimnisse kommen aus `.env` neben der Datei, nie aus der Datei selbst. Compose verweigert den Start von
  Meilisearch ohne `MEILI_MASTER_KEY`.
- OpenSearch läuft ohne sein Sicherheits-Plugin, wie in den Tests: kein Benutzer, kein TLS, nur auf Loopback und im
  Netz dieser Dienste erreichbar. Für alles über einen Test hinaus schalte das Plugin mit einem Zertifikat ein, dem das
  System vertraut, und einem Benutzer mit den Rechten auf die Indizes `<prefix>-*` ([docs/search.md](../../docs/search.md))
  und setze `UNDERDOC_SEARCH_USER`.
- Das Netz hat einen festen Namen, `underdoc-services`. UnderDoc in einem Container eines anderen Compose-Projekts
  tritt ihm bei (`networks: {underdoc-services: {external: true}}`) und erreicht die Dienste unter ihren Namen, etwa
  `http://meilisearch:7700`; `127.0.0.1` in einem Container ist der Container selbst.
- Die Suchmaschinen sind nur hier festgehalten: Die Tests starten genau diese Abbilder (`scripts/search-engines.sh`),
  und Dependabot bewegt sie in einem Pull Request. `scripts/check-services.sh` (in der CI und in `scripts/check.sh`)
  startet die Dienste aus dieser Datei: Meilisearch muss eine Datenbank der Version davor übernehmen, Gotenberg muss aus
  einer Tabellendatei ein PDF machen, Mailpit muss eine per SMTP geschickte Mail mit Betreff, Empfänger und Text aus
  seiner API herausgeben (`internal/mailpit`, Tag `mailpit`). Ein grüner Check nimmt damit ein Update jedes der drei
  ab, und Dependabots Updates dieser Datei mergen von selbst. UnderDoc verschickt noch keine Mail; sobald M-22 das tut,
  wird dieser Test der Test des echten Versands.

## Speicher von OpenSearch

`deploy/compose.yml` gibt OpenSearch ein halbes Gigabyte Heap und sperrt seinen Speicher nicht (T-74, 2026-12-14).
Früher stand dort `ulimits: memlock: -1`, was das Sperren nur erlaubt: OpenSearch sperrt seinen Speicher nur mit
`bootstrap.memory_lock=true`, die Zeile sperrte also nichts und sah aus, als täte sie es. Sie ist weg, aus diesen
Gründen:

- **Wenig Speicher ist der Fall, für den diese Datei da ist.** Gesperrt hielt der Prozess etwa 4 GB an Mappings
  gesperrt (`VmLck` des Java-Prozesses im Container, gemessen am 2026-12-14), und kein Teil davon kann nachgeben, wenn
  PostgreSQL, UnderDoc oder das Office-Modul Speicher brauchen; der Kernel nimmt ihn denen weg oder beendet eines davon.
- **Es war nicht schneller.** Auf einem Host unter Last und Speicherdruck brauchten die Suite-Tests von OpenSearch
  ungesperrt 4,6 bis 25,5 s (Median 7,8 s), mit 200 bis 500 MB ausgelagert nach einigen Minuten Ruhe, und gesperrt
  10,7 bis 34,9 s (Median 17,5 s): Der Druck wanderte auf alles andere auf dem Host.
- **Der übliche Rat gilt für einen eigenen Host.** OpenSearch rät zum Sperren oder zum Abschalten des Swap auf
  Maschinen, auf denen nur OpenSearch läuft. Auf einem solchen Host füge beide Zeilen zum Dienst hinzu und gib dem
  Container den Speicher:

  ```yaml
      environment:
        bootstrap.memory_lock: "true"
      ulimits:
        memlock: {soft: -1, hard: -1}
  ```

  `GET /_nodes?filter_path=**.mlockall` antwortet dann `true`. Ohne das ulimit protokolliert OpenSearch, dass es nicht
  sperren konnte, und läuft ungesperrt weiter.

Meilisearch hält seinen Index in speicherabgebildeten Dateien, die der Kernel selbst ein- und auslagert; so eine
Einstellung hat es nicht.

## Meilisearch aktualisieren

Eine Meilisearch-Datenbank gehört zu der Version, die sie geschrieben hat: Ein neueres Abbild verweigert den Start
darauf („Your database version … is incompatible“), und die Suche fällt auf Titel zurück. Die Datei setzt
`MEILI_UPGRADE_DB: "true"`, sodass ein neues Abbild die Datenbank beim Start an Ort und Stelle aktualisiert
(`--upgrade-db` seit v1.51, Seite „Updating“ der Meilisearch-Dokumentation). Auf einer schon aktuellen oder neuen
Datenbank tut es nichts, deshalb bleibt es eingeschaltet. Datenbanken vor v1.12 lassen sich so nicht aktualisieren.

Das Upgrade ist **nicht atomar**: Scheitert es auf halbem Weg, kann die Datenbank kaputt sein. Mach vorher einen
Schnappschuss:

```bash
cd deploy
docker compose stop meilisearch
docker run --rm -v underdoc-services_meilisearch:/meili_data:ro -v "$PWD":/backup debian:trixie-slim \
    tar -C /meili_data -czf /backup/meilisearch-before-update.tar.gz .
docker compose pull meilisearch && docker compose up -d --wait meilisearch
```

Wird die neue Version nicht gesund, stoppe sie, spiele das Archiv in das Volume zurück und gehe auf das vorige Abbild.
Der Index enthält nichts, was nicht in UnderDoc steht: Ein leeres Volume geht auch. UnderDoc merkt binnen Sekunden,
dass der Index fehlt, und füllt ihn neu, ohne Neustart (`underdoc reindex` macht dasselbe von Hand).
