# Suche

<p><a href="../../docs/search.md">English</a> · <b>Deutsch</b></p>

UnderDoc sucht über einen Suchdienst (ADR-24): standardmäßig **Meilisearch**, wahlweise **OpenSearch**. Ohne einen geht
es trotzdem: Es sucht in Titeln, listet, was die gewählten Tags trägt, und sagt das. Diese Seite beschreibt, wie die
Suche findet und ordnet, wie man sie einrichtet und was gemessen wurde.

## Einrichten

Die Suche braucht die Datenbank (`UNDERDOC_DATABASE_URL`): Dort liegt die Warteschlange, die den Index füttert. Ohne
Datenbank wird der Ordner aus M-1 wie vorher im Speicher durchsucht.

| Einstellung | Bedeutung | Vorgabe |
|---|---|---|
| `UNDERDOC_SEARCH_ENGINE` | `meilisearch`, `opensearch` oder `none` | `meilisearch`, wenn eine URL gesetzt ist, sonst `none` |
| `UNDERDOC_SEARCH_URL` | Adresse des Suchdienstes, etwa `http://127.0.0.1:7700` oder `https://127.0.0.1:9200` | keine: nur Titel |
| `UNDERDOC_SEARCH_KEY_FILE` | Eine Datei mit dem API-Schlüssel von Meilisearch oder dem Passwort von OpenSearch | kein Schlüssel |
| `UNDERDOC_SEARCH_KEY` | Derselbe Schlüssel aus der Umgebung, für einen Container, der ihn aus einer `.env`-Datei bekommt; nie beides | kein Schlüssel |
| `UNDERDOC_SEARCH_USER` | Der Benutzer von OpenSearch für die Basic-Anmeldung | keiner: keine Anmeldung |
| `UNDERDOC_SEARCH_INDEX` | Womit jeder Indexname beginnt, damit sich Installationen einen Dienst teilen können: Kleinbuchstaben, Ziffern, Bindestriche | `underdoc` |

OpenSearch braucht einen Benutzer mit den Rechten, die Indizes `<prefix>-*` anzulegen, zu löschen, zu beschreiben und zu
durchsuchen; seinem TLS-Zertifikat muss das System vertrauen. OpenSearch kann die Analyse eines Index nicht an Ort und
Stelle ändern, deshalb verwirft eine neue Version des Mappings von UnderDoc den Index und füllt ihn aus der
Warteschlange neu.

Der Schlüssel von Meilisearch braucht die Rechte, Indizes und Dokumente zu verwalten, zu suchen und Aufgaben zu lesen;
der Master-Schlüssel genügt, besser ist ein Schlüssel mit nur den Aktionen `indexes.*`, `settings.*`, `documents.*`,
`search` und `tasks.get` auf den Indizes `<prefix>-*`. Der Schlüssel wird einmal beim Start aus Datei oder Umgebung
gelesen und kommt nie in ein Protokoll. Eine Datei ist der bessere Ort, wo die Installation eine geben kann: Eine
Umgebungsvariable sieht, wer den Container untersuchen darf.

UnderDoc hält einen Index je Mandant (ADR-23), `<prefix>-<tenant>`; bei einem Mandanten ist das `underdoc-main`. Jeder
Mandant hat seine eigene Warteschlange in der Datenbank, durch Row-Level-Security getrennt wie jede Tabelle, und seinen
eigenen Indexer, auch ein später angelegter (jede Minute nachgesehen). Die Seiten des Ordners gehören nur zu Main.
Niemand außer UnderDoc spricht mit dem Suchdienst: Der Browser fragt UnderDoc, und UnderDoc fragt den Dienst mit den
Lesern und Filtern der fragenden Person. Der Dienst sollte deshalb nur dort hören, wo UnderDoc ihn erreicht.

`underdoc reindex [--tenant <id>]` stellt jedes Objekt eines Mandanten erneut in die Warteschlange (Main ohne
`--tenant`), etwa nach einer Wiederherstellung des Suchdienstes. Ein neuer Index oder eine neue Version seiner
Einstellungen wird beim Start von `serve` von selbst aus der Warteschlange gefüllt.

Auch ein Index, der während des Betriebs verloren geht, wird von selbst neu gefüllt (T-23). Baut der Indexer einen
Index, gibt er ihm eine Marke: einen eigenen Datensatz, der keinen Leser nennt, sodass keine Abfrage ihn findet, und die
Datenbank hält dieselbe Marke. Alle zehn Sekunden und vor jedem Versuch, solange der Suchdienst ausfällt, liest der
Indexer die Marke zurück. Fehlt sie oder ist sie eine andere (der Dienst hat seine Daten verloren, wurde aus einem
älteren Stand wiederhergestellt, oder der Index wurde geleert oder verworfen), protokolliert der Indexer
`search index lost or reset, building it again`, richtet den Index mit seinen Einstellungen ein, stellt jeden Schlüssel
in die Warteschlange und gibt dem Index die nächste Marke. Die nächste Marke folgt aus der vorigen, sodass mehrere
Instanzen, die denselben Index verloren finden, ihm dieselbe geben. Was bei einer Wiederherstellung aus einem Stand nach
dem letzten Aufbau fehlt, wird nicht bemerkt; `underdoc reindex` füllt das.

Der Suchdienst gehört nicht zur Gesundheit von UnderDoc (`/healthz`): Ist er ausgefallen, fällt die Suche auf Titel
zurück, die Ergebnisseite sagt das, und die Warteschlange behält jede Änderung, bis der Dienst wieder antwortet.

Die Titelsuche beachtet die Filter der Ergebnisseite: Typ, Sammlung, Autor, Zeit der letzten Änderung (auf die Sekunde)
und Tags, bevor sie auf ihre Grenze kürzt, ebenso das Archiv und ausgeschaltete Module (T-167). Die Seiten des Ordners
sind Seiten in einem eigenen Baum und haben keinen Autor.

## Was gefunden wird

Alles, was eine lesende Person lesen darf, und nichts anderes:

- **Seiten, Ordner und Sammlungen** der Datenbank, die Karten der Schnellnotizen (nur von ihrer Eigentümerin) und die
  Seiten des Ordners (M-1). Tabellen in einer Seite werden über ihre Zellen gefunden.
- **Dateien** der Ansicht Dateien (M-2, ADR-28) über ihren Namen und den Text ihrer aktuellen Version und die **Anhänge
  einer Seite**, etwa ein eingefügter Scan, über ihren Text: Ein Treffer darauf öffnet ihre Seite an dem Block, der sie
  zeigt. Von den Texten, die eine Datei hat ([docs/files.md](files.de.md#text-für-die-suche)), kommt der, den
  ihr Inhalt gibt (Server, dann Browser), vor dem in Pixeln Erkannten (ein Modell, dann OCR auf dem Server); jeder
  Datensatz sagt, woher sein Text kam (`origin`, Typ `file`). Dateien folgen der Regel der Dokumente: Wer eine Rolle auf
  der Datei hat, liest sie (ADR-29, [docs/rights.md](rights.de.md)), und den Ordner einer Person liest nur sie.
  Die Ordner und Wurzeln der Ansicht Dateien sind Orte, keine Inhalte, und werden selbst nicht gefunden.
- **Notizen und Zusammenfassungen von Dateien** (T-87, [docs/files.md](files.de.md#notizen-und-eine-zusammenfassung)): nach dem
  Text der Datei, jede unter eigener Überschrift, *Zusammenfassung* und *Notizen*, die ein Treffer nennt; wer die Datei
  liest, findet sie, und ein Treffer öffnet die Datei, deren Fenster sie zeigt. Ein Feld, das im Datensatz eines Imports
  bleibt (es sah wie ein Passwort aus), wird nie indiziert. Jede Änderung stellt die Datei in die Warteschlange
  (Migration 075).
- **Tabellendateien** (`.xlsx`, `.xlsm`, `.ods`, `.csv`, ADR-31, [tables.de.md](tables.de.md#suche)) werden statt über den
  Text, den der Server liest, über die Zellen ihrer sichtbaren Blätter gefunden: ein Datensatz für jeden Lauf von Zeilen
  eines Blatts, mit dem Blatt überschrieben, und ein Treffer öffnet die Tabellenansicht bei `<sheet>!<range>`. Verborgene
  Blätter, Zeilen und Spalten werden nicht gefunden.
- **Zeilen von Listen** (T-206, [lists.de.md](lists.de.md)): Die Liste wird neben ihrem Titel über die aktuellen Werte
  ihrer Zeilen gefunden: Texte, Zahlen, Daten, Auswahlwerte und die Namen von Personen (keine Kontrollkästchen und
  Bewertungen, auch keine Feldnamen). Ein Treffer öffnet die Liste; eine Adresse für eine einzelne Zeile gibt es nicht.
  Eine gelöschte Zeile oder ein gelöschtes Feld, auch im Papierkorb der Liste, wird nicht gefunden, und der Verlauf der
  Zeilen wird nicht indiziert. Es gelten die Rechte der Liste. Eine Liste gibt dem Index höchstens 1 MiB an Werten, die
  ersten Zeilen zuerst. Eine Änderung an einer Zeile baut die Datensätze der ganzen Liste neu; ein neuer Name eines
  Kontos tut das für die Listen, die es nennen (Migration 175). Ohne Suchdienst wird nur der Titel gefunden.
- Eine neue Version, ein später gelesener Text und ein hinzugefügter oder entfernter Anhang stellen Datei oder Seite von
  selbst in die Warteschlange (Trigger der Datenbank, Migration 020), auf welchem Weg der Text auch kam.
- Spätere Quellen melden sich nur beim Indexer an (`search.Source`): Tabellen (M-6) und zwischengespeicherte
  Ansichten von Quellen (M-4). Eine Quelle, deren Datensätze mehr finden als vorher, erhöht ihre Version (`Version()`),
  und der Index jedes Mandanten wird einmal neu gefüllt, wie bei neuen Einstellungen der Engine.
- **Passwörter nie**: Die Direktiven aus ADR-7 (`::secret{…}`) und ihre IDs werden herausgeschnitten, bevor etwas
  indiziert wird.

**Rechte** sind ein Filter im Index und danach eine Prüfung: Jeder Datensatz behält seine Eigentümerin, die ihn immer
findet, und die Stufen der Einträge ab „lesen“, jede mit den dort erlaubten und verweigerten Token (`all`,
`account:<id>`, `group:<id>`, `direct:<id>`, Felder `readers`, `l0a` … `l5d`, ADR-36) und ob kein Agent ihn finden darf
(`no_agents`). Jede Abfrage trägt die Token der fragenden Person, ihrer Gruppen in jeder Tiefe und der Gruppen, in denen
sie direkt ist, und ob sie ein Agent ist; die erste Stufe, die eines ihrer Token nennt, entscheidet, Verbot vor
Erlaubnis ([docs/rights.md](rights.de.md#eine-prüfung)). Eine Änderung von Einträgen stellt das Objekt und alles
darunter in die Warteschlange, und jeder Treffer wird vor dem Anzeigen noch einmal in der Datenbank geprüft. Die Zählungen
neben den Treffern (Typ, Sammlung, Autor, Tags) werden aus den geprüften Treffern gemacht, nicht von der Engine
genommen: Die Token einer lesenden Person lassen die von Gruppen weg, deren Erlaubnis für sie nicht gilt (archivierte
Gruppen; bei einem Dienstkonto jeder und die Rollen der Schranke), sodass ihre Verbote im Index nicht gelten können und
seine Zählungen verraten könnten, was sie nicht finden darf (B-4). Eine Abfrage ohne Leser wird abgelehnt. Der Mandant ist
durch seinen eigenen Index getrennt.

**Abschnitte:** Eine Seite wird in Abschnitten indiziert, einer je Überschrift und was darauf bis zur nächsten
Überschrift folgt (ADR-22). Ein Treffer nennt seinen Abschnitt: Er öffnet bei diesem Block oder dieser Überschrift, mit
markierten Wörtern. Jede Seite erscheint einmal in den Ergebnissen, mit ihrem besten Abschnitt. Sehr lange Abschnitte
werden geteilt, damit jedes Wort findbar bleibt.

## Wie sie ordnet

1. **Fehlercodes zuerst, genau wie geschrieben.** `E-1042`, `0x80070005`, `ORA-00942`, `HTTP 503`, `KB5034441`,
   `SQLSTATE 40P01`, `Event ID 4625`, `CVE-2024-3094`, `E_ACCESSDENIED`, `max_connections`, `Druckerfehler 79`: alles mit
   einer Ziffer, ein Bezeichner mit Unterstrich oder ein Wort wie HTTP, Port, Fehler oder ein Wort in Großbuchstaben vor
   einer Zahl. Codes stehen in eigenen Feldern in kanonischer Form (klein, ohne Trennzeichen) mit ihren Teilen
   (`ORA-00942` gibt auch `00942` und `942`, `0x80070005` gibt `80070005`, `KB5034441` gibt `5034441`). Eine Abfrage mit
   Code sucht ihn dort in dieser Reihenfolge: in einem Titel (ein mit dem Code beginnender zuerst), in einer Überschrift,
   als Ganzes irgendwo, dann über einen Teil. **Ein Code wird nie als Text gesucht**, er passt also nie über einen
   Tippfehler: `0x80070015` findet `0x80070005` nicht, und ein Code, der nirgends steht, findet nichts.
2. **Dann der Volltext** der Wörter der Abfrage: Titel vor Überschriften vor Tags vor Text, exakte Wörter vor Wörtern mit
   Tippfehler, nah beieinander vor weit auseinander, und neuer nur bei Gleichstand.
3. **Deutsch** (Meilisearch; OpenSearch siehe unten): Zusammensetzungen werden getrennt (`Warteschlange` findet
   `Druckerwarteschlange`, `zahlung` findet `Kartenzahlung`), das letzte Wort einer Abfrage ist auch ein Präfix (`Etikett`
   findet `Etiketten`), und Tippfehler werden in Wörtern ab fünf Buchstaben (einer) und ab neun (zwei) verziehen, nie in
   Zahlen. Häufige Wörter wie `der`, `nicht` oder `wie` werden in einer Abfrage ignoriert.

Die Strategie **exakte Wörter** auf der Ergebnisseite findet die Wörter nur wie geschrieben und in ihrer Reihenfolge,
ohne Tippfehler. **Ähnliche Bedeutung** kommt mit KI (M-13) als Hybridsuche desselben Dienstes; bis dahin ist es der
Volltext.

## Im Arbeitsbereich

- **Strg+K** (Cmd+K) öffnet die Schnellsuche überall außer im Editor, wo Strg+K einen Link macht. Sie zeigt Seiten und
  Ordner sofort nach Titel und beim Tippen die Volltexttreffer, je mit Ort, Abschnitt und Ausschnitt mit markierten
  Treffern. Die Pfeile wählen, Enter öffnet, Escape schließt; der letzte Eintrag öffnet alle Ergebnisse.
- **/** setzt den Cursor in das Suchfeld oben; Tippen dort zeigt die Ergebnisseite mit ihren Filtern wie in Confluence:
  Typ, Sammlung, Autor, Zeit der letzten Änderung und Tags, die alle vorhanden sein müssen. Enter öffnet den ersten
  Treffer.
- Ein Treffer öffnet seine Seite beim Abschnitt, dorthin gescrollt, mit markierten Wörtern.
- **Das Archiv** (T-34, [docs/rights.md](rights.de.md#archivierte-räume)): Datensätze archivierter Bereiche werden
  durch einen Filter auf ihre Sammlung ganz oben weggelassen (`collection NOT IN …` in Meilisearch, `must_not` in
  OpenSearch, ebenso in der Titelsuche, die ihn vor ihrer Grenze anwendet, wie den Filter eines ausgeschalteten Moduls),
  die Zählungen neben den Treffern lassen sie also auch weg. Der Filter *Auch im Archiv* (`archive=1`) nimmt sie dazu; eine
  auf einen archivierten Bereich begrenzte Suche findet ihn ebenfalls. Nichts wird neu indiziert, wenn ein Bereich
  archiviert oder wiederhergestellt wird.
- **Die Zählungen neben den Treffern** kommen aus dem Index, zählen also über die angezeigten Treffer hinaus (B-5). Nur
  für eine Person, deren Token im Index herausfallen, ein Dienstkonto (jeder und die Rollen der Schranke) oder jemand in
  einer archivierten Gruppe, kommen sie aus den noch einmal in der Datenbank geprüften Treffern, weil der Index zählen
  könnte, was sie nicht finden darf (B-4). Diese Prüfung ist eine Abfrage für alle Treffer.

## Gespeicherte Suchen

Mit dem Modul **Gespeicherte Suchen** (`saved-searches`, standardmäßig aus, [modules.md](modules.de.md)) ist eine
Suche ein Dokument der Art *Gespeicherte Suche*
([ADR-16](../../backlog/ADR-16-how-the-workspace-works.md), [ADR-50](../../backlog/ADR-50-the-query-of-a-saved-search.md),
T-207):

- **Suche speichern** neben Filter auf der Ergebnisseite behält, was dort gefragt ist, die Wörter, die Strategie und
  jeden Filter, unter einem Namen in einer Sammlung, in der man anlegen darf. Neu in einer Sammlung legt eine leere an.
- Sie liegt im Baum wie jedes Dokument: Sie öffnet aus nav3, *Umbenennen* in ihr schreibt ihren Namen im Baum, und sie
  wird verschoben, geteilt, dupliziert (mit ihrer Anfrage) und gelöscht (in den Papierkorb) wie jedes Objekt; ihre Rechte sind die ihres Orts. Wer eine nur für sich will, legt sie in eine
  Sammlung, die nur er liest.
- **Behalten wird nur die Anfrage, nie ein Treffer.** Geöffnet zeigt sie, wonach sie sucht, und läuft neu, mit den
  Rechten dessen, der sie öffnet: Zwei Personen sehen zwei Treffermengen, und eine Seite, die jemand nicht mehr lesen
  darf, fällt sofort heraus. *In der Suche ändern* holt ihre Anfrage zurück auf die Ergebnisseite, egal was dort vorher
  gefragt war, und *In „…“ speichern* speichert, was dann gefragt ist.
- Die API: `POST /api/saved-searches` (`{"parent","title","query"}`), `GET` und `PUT /api/saved-searches/{id}` (die
  Anfrage) und `GET /api/saved-searches/{id}/hits` (die Antwort von `/api/search` für die Person, die fragt). Die Anfrage
  ist `{"q","strategy","type","collection","author","from","to","tags","check","archive"}`; `strategy` ist `exact`,
  `full` oder `meaning`, Daten sind `JJJJ-MM-TT`, `collection` und `author` sind IDs. Ein Agent liest und ändert sie wie
  jedes Objekt, so wie der Modus ihres Orts es erlaubt (T-187).
- Das eigene Backup von UnderDoc trägt die Anfragen in `.underdoc-saved-searches.json` an der Wurzel jeder Sammlung,
  die Person eines Filters nach Login; eine Wiederherstellung legt jede auf ihr Objekt und prüft sie wie jede Anfrage
  ([export.md](export.de.md)).

## Lernen aus der Nutzung

Das Modul **Suche lernt** (`search-learning`, [modules.de.md](modules.de.md), T-25) lässt die Suche von selbst besser
werden. Es ist **standardmäßig aus**: Suchprotokolle sind personenbezogene Daten, und wo Menschen arbeiten, braucht das
Protokollieren dessen, was sie suchen, zuerst das Wort des Betriebsrats oder eine Information. Wer die Instanz betreibt,
erlaubt es mit `UNDERDOC_MODULES`, der Administrator eines Mandanten schaltet es ein, und jede Person kann es für sich
ausblenden, was auch ihre eigenen Suchen draußen hält.

Was es lernt:

- **Synonyme aus Umformulierungen.** Jemand sucht „Kasse“, öffnet nichts und sucht binnen drei Minuten „Kassa“ und
  öffnet einen Treffer: Das Paar ist ein vorgeschlagenes Synonym. Haben drei verschiedene Personen dasselbe getan, sucht
  „Kasse“ auch „Kassa“, sofort und mit dem Hinweis „gelernt, nicht geprüft“. Es gilt auch für ein Wort einer längeren
  Abfrage („Kasse öffnen“ sucht auch „Kassa öffnen“); höchstens zwei Synonyme je Suche, ihre Treffer nach den eigenen der
  Abfrage. Weitertippen („Druck“, „Drucker“) oder ein Wort hinzufügen ist keine Umformulierung. Die Strategie exakte
  Wörter nutzt keine.
- **Zusammen gesucht.** Abfragen, die eine Person innerhalb von zehn Minuten machte, sind verwandt, sobald drei Personen
  dasselbe taten; die Ergebnisseite bietet sie als „Andere suchten auch“ an.
- **Suchen ohne Treffer** bilden eine Liste für die Administratoren: fehlende Dokumentation oder ein fehlendes Synonym.
- **Codes bleiben exakt** (ADR-24): Eine Abfrage mit Code wird nie ein Synonym, bekommt eins oder ist verwandt.

Die Rechte stehen an erster Stelle, sodass nichts Gelerntes ein Orakel ist:

- Ein Synonym wird mit den Lesern und Filtern der suchenden Person gesucht, und seine Treffer werden wie jeder Treffer
  noch einmal in der Datenbank geprüft. Die Antwort nennt ein Synonym (`also` von `/api/search`) nur, wenn einer seiner
  Treffer gezeigt wird.
- Eine verwandte Suche wird nur angeboten (`/api/search/related`), wenn das Suchen danach etwas findet, das die Person
  lesen darf.
- Gelernt wird nur, was mehrere Personen taten, und nichts, was weniger als drei gesehen haben, wird irgendjemandem
  gezeigt, auch Administratoren nicht.

Datenschutz:

- Der Browser meldet eine Suche, sobald sie zwei Sekunden stand, und dass ein Treffer davon geöffnet wurde; **nie welcher
  Treffer** (`POST /api/search/seen`). Aus Agenten und Dienstkonten wird nie gelernt.
- Eine Suche wird ohne Namen aufbewahrt, unter einem gesalzenen Hash des Kontos, dessen Schlüssel dem Mandanten gehört,
  **15 Minuten** lang; dann wird sie gelöscht. Der Schlüssel lebt 90 Tage; mit ihm gehen jeder Hash und alles Gesehene,
  nicht Gelernte. Ist etwas gelernt, werden die Hashes derer, die es taten, sofort gelöscht: Das Gelernte enthält keine
  Person.
- Das Löschen des Abgelaufenen läuft alle fünf Minuten, ob das Modul an ist oder nicht.
- Alles bleibt im Mandanten (Row-Level-Security wie jede Tabelle eines Mandanten).

Administratoren prüfen es unter **Profil › Module › Switch modules › What search learned** (`/admin/search`): ein Synonym
bestätigen oder verwerfen (ein verworfenes wird nicht wieder gelernt), einen Eintrag löschen (er kann erneut gelernt
werden) oder alles samt allen aufbewahrten Suchen vergessen. Die Seite zeigt, was wie oft gelernt wurde, nie von wem.

Noch nicht: Vorschläge eines KI-Modells für Suchen ohne Treffer (M-13).

## Suchbegriffe einer Seite

Eine Seite kann weitere **Schreibweisen und Abkürzungen** nennen, unter denen sie gefunden werden soll (T-63), sodass die
Suche sie findet, bevor etwas gelernt ist: Eine Seite „Point of sale“ wird auch unter „POS“ gefunden. Ein Agent, der eine
Seite schreibt, nennt sie mit `set_front_matter` (`search_terms`, [mcp.de.md](mcp.de.md)); wer die Seite ändern darf, sieht,
ändert und entfernt sie in den Einstellungen der Seite, durch Kommas getrennt. Höchstens 20 Begriffe zu höchstens 80
Zeichen.

- Sie gehören zur Seite wie ihre anderen Felder: Sie stehen in der Sicherung und im Markdown-Export, und wer die Seite
  liest, liest sie. Ein Begriff wird nur von denen gefunden, die die Seite lesen dürfen.
- Ein Suchdienst ordnet sie unter dem Titel und über den Überschriften ein und liest Fehlercodes darin als ganze Codes.
  Ohne Suchdienst trifft auch die Titelsuche sie.
- An einem [geprüften Ort](page-kinds.de.md) kann ein Agent sie auf einer Seite für Menschen nicht setzen: Sie würden die
  Suche erreichen, bevor ein Mensch sie gesehen hat. Ein Mensch setzt sie dort oder nimmt sie als Teil eines Vorschlags
  aller Felder an.

## Tests

Die Suche wird gegen echte Engines in Wegwerf-Containern getestet, gestartet von `scripts/search-engines.sh` mit eigenen
Namen und Ports, damit sich parallele Läufe nie treffen. Sie starten direkt vor den Tests, die sie brauchen:
`scripts/check.sh` führt `go test` mit `GOFLAGS=-exec=…/scripts/_with_engines.sh` aus, das die Engines startet, die ein
Testprogramm aus dem Verzeichnis seines Pakets braucht, und sie danach entfernt, und `scripts/browser-test.sh` lässt jeden
Teil ebenso laufen. So hat jedes Paket eigene Engines (`internal/web` teilt sich keine OpenSearch mehr mit
`internal/search/opensearch`), und keine ruht durch vet, staticcheck und den Race-Build: Eine ruhende OpenSearch wurde
von einem beschäftigten Host ausgelagert und antwortete einem Test erst nach den 30 s des Clients (T-72). Das Skript
wartet auf eine Engine so lange, wie ihr Container läuft (höchstens 300 s), nicht zwei Minuten nach der Uhr: Neben den
Race-Tests auf einem beschäftigten Host zu starten dauert länger. Ohne Docker scheitern die Pakete: Ein übersprungener
Suchtest ist kein grüner. Schon laufende Engines lassen sich mit `UNDERDOC_TEST_MEILISEARCH_URL` und
`UNDERDOC_TEST_OPENSEARCH_URL` nennen; um ein Paket von Hand laufen zu lassen, gib `go test` dasselbe `-exec` oder führe
zuerst `eval "$(scripts/search-engines.sh start)"` aus. `tests/test_acceptance.py` hält die Engines jedes Pakets gegen
das, was seine Tests verlangen. Die Abbilder sind einmal, mit Tag und Digest, in `deploy/compose.yml` festgehalten, das
das Skript liest und wo Dependabot sie in einem Pull Request bewegt. Die CI startet keine eigenen `services:` (eine
zweite Kopie würde jedes Update rot färben, weil Dependabot nur die Dateien bewegt, die er liest); `tests/test_repo.py`
hält das fest. `scripts/check-services.sh` belegt dann, dass das neue Meilisearch eine Datenbank der Version davor
übernimmt ([services.de.md](services.de.md#meilisearch-aktualisieren)).

Die OpenSearch der Tests läuft mit `cluster.routing.allocation.disk.threshold_enabled=false`: Ihre Platten-Schwellen
schauen auf die Platte des Hosts, und über der oberen Schwelle (90 %) verweigert OpenSearch das Anlegen eines Index, ein
Test würde also rot, weil die Maschine voll ist. `deploy/compose.yml` behält die Schwellen: In Produktion schützen sie die
Daten.

Jede Engine besteht dieselben Funktionstests (`internal/search/searchtest`): Leser, Verbot nach Stufen, Mandanten,
Ersetzen und Entfernen, Filter, ein Treffer je Seite, Codes exakt und nie über einen Tippfehler, Tippfehler in Wörtern,
Titel vor Überschrift vor Text, Markierungen, exakte Wörter.

### Der deutsche Korpus

`internal/search/searchtest/corpus` enthält 201 deutsche Seiten eines erfundenen Handelsunternehmens: einen
Fehlerkatalog mit 64 Codes in vielen Formaten, 40 Runbooks, 37 Kapitel eines Handbuchs, 30 Protokolle und 30 Seiten
IT-Dokumentation, mit 187 Fragen (179, bis T-24 acht der Art `typo-short` ergänzte) und der Seite, bei manchen dem
Abschnitt, die zuerst kommen soll. Die Fragen der Arten `code`, `code-variant` (der Code anders geschrieben oder ein Teil
davon) und `code-absent` (ein Code, der nirgends steht) sind eine **harte Schranke**: Jede muss der erste Treffer sein oder
gar nichts finden. Für die anderen Arten hält eine Untergrenze unter dem gemessenen Wert die Rangfolge davon ab,
unbemerkt schlechter zu werden.

`UNDERDOC_SEARCH_REPORT=<file>` hängt die Tabellen eines Laufs an eine Datei an.

#### Meilisearch v1.56.2 (2026-11-17)

| meilisearch | questions | hit@1 | hit@5 | MRR | section |
|---|---|---|---|---|---|
| code | 65 | 100 % | 100 % | 1.000 | – |
| code-variant | 32 | 100 % | 100 % | 1.000 | – |
| code-absent | 7 | 100 % | 100 % | 1.000 | – |
| title | 18 | 100 % | 100 % | 1.000 | – |
| heading | 15 | 100 % | 100 % | 1.000 | 15/15 |
| wordform | 10 | 70 % | 100 % | 0.808 | – |
| compound | 10 | 100 % | 100 % | 1.000 | 1/1 |
| typo | 10 | 70 % | 90 % | 0.775 | – |
| phrase | 12 | 50 % | 75 % | 0.611 | – |
| all | 179 | 93 % | 98 % | 0.951 | 16/16 |

*section* zählt die Fragen mit Überschrift, deren Treffer bei dieser Überschrift öffnete.

#### OpenSearch 3.10.0 (2026-11-23)

| opensearch | questions | hit@1 | hit@5 | MRR | section |
|---|---|---|---|---|---|
| code | 65 | 100 % | 100 % | 1.000 | – |
| code-variant | 32 | 100 % | 100 % | 1.000 | – |
| code-absent | 7 | 100 % | 100 % | 1.000 | – |
| title | 18 | 100 % | 100 % | 1.000 | – |
| heading | 15 | 93 % | 100 % | 0.967 | 15/15 |
| wordform | 10 | 100 % | 100 % | 1.000 | – |
| compound | 10 | 80 % | 90 % | 0.867 | 1/1 |
| typo | 10 | 90 % | 100 % | 0.950 | – |
| phrase | 12 | 50 % | 83 % | 0.663 | – |
| all | 179 | 94 % | 98 % | 0.964 | 16/16 |

OpenSearch analysiert deutschen Text mit einem leichten Stemmer (`light_german`), der deutschen Normalisierung und
denselben Stoppwörtern. Titel, Überschrift und Text haben ein zweites Feld aus Wortteilen (n-Gramme von vier und fünf
Buchstaben) für Zusammensetzungen. Es sucht jedes Wort wie geschrieben, einige Wörter, Wörter mit einem oder zwei
Tippfehlern (`AUTO:4,9` seit T-24, wie Meilisearch) auf einem dritten Feld der Wörter ohne Stemming, das letzte Wort als
Präfix und die Wortteile, gewichtet Titel 8, Überschrift 4, Tags 3, Text 1. Varianten, MRR über alle 179 Fragen:

| Variante | wordform | compound | typo | phrase | all |
|---|---|---|---|---|---|
| keine Wortteile | 0.900 | 0.863 | 0.900 | 0.663 | 0.956 |
| Wortteile 4–5, 80 % davon müssen passen | 1.000 | 0.864 | 0.950 | 0.694 | 0.966 |
| Wortteile 4–5, 60 %, Tippfehler auf den Stämmen | 1.000 | 0.864 | 0.950 | 0.747 | 0.970 |
| **dasselbe, Tippfehler auf den Wörtern ohne Stemming (gewählt)** | 1.000 | 0.867 | 0.950 | 0.663 | **0.964** |
| dasselbe, Tippfehler auf beiden | 1.000 | 0.864 | 0.950 | 0.622 | 0.961 |
| Wortteile 4–5, 80 %, Gewicht 1 | 1.000 | 0.870 | 0.950 | 0.694 | 0.961 |
| Wortteile 3–5, 80 % | 1.000 | 0.864 | 0.933 | 0.652 | 0.963 |

Tippfehler auf den Stämmen schnitt im Korpus am besten ab, verpasste aber einen Tippfehler in einem kurzen Wort: Der
Stemmer kürzt `Wagen` zu einem dafür zu kurzen Stamm, sodass `Wafen` nichts fand (heute ein Test der gemeinsamen Suite).
Die gewählte Variante gibt dafür 0.006 MRR auf, alles in den Fragen aus vielen Wörtern.

#### Tippfehler ab vier Buchstaben (T-24, 2026-11-23)

Bis T-24 ließ ein Wort erst ab fünf Buchstaben einen Tippfehler zu. Ein Teamwiki auf Meilisearch erlaubt einen ab vier,
weil kurze Wörter wie `Kasa` für `Kassa` sonst nichts fanden. Der Korpus bekam acht Fragen der Art `typo-short`, ein Wort
aus vier Buchstaben mit einem Tippfehler neben einem wie geschriebenen (`Kase bedienen`, `Mial Signatur`, `Wlna
Konzept`, `Bodn wechseln`, `Wage Wert`, …). MRR mit beiden Einstellungen gemessen:

| | typo-short | typo | phrase | all (187) | Codes |
|---|---|---|---|---|---|
| Meilisearch, ab fünf Buchstaben | 0.000 (fand nichts) | 0.775 | 0.611 | 0.910 | 100 % zuerst |
| **Meilisearch, ab vier Buchstaben (gewählt)** | **1.000** | 0.775 | 0.593 | **0.952** | 100 % zuerst |
| OpenSearch, `AUTO:5,9` | 0.823 | 0.950 | 0.663 | 0.958 | 100 % zuerst |
| **OpenSearch, `AUTO:4,9` (gewählt)** | **1.000** | 0.950 | 0.663 | **0.966** | 100 % zuerst |

Rauschen: Die ersten Treffer kurzer Wörter wie geschrieben bleiben gleich (`Kasse`, `Waage`, `Lager`, `Mail`, `Bon`,
`Plan`, `Ware`), weil exakte Wörter vor Tippfehlern stehen. Darunter passen mehr Datensätze: `Ware` 21 → 47, `Plan`
6 → 32, `Wage` 1 → 25 (Meilisearch, höchstens 50 gezählt). Zwei Fragen in Worten rückten ein oder zwei Plätze nach unten
(`Outlook verbindet nicht`, `Passwort vergessen`), was die Art phrase 0.018 kostet. Codes bleiben exakt: Sie werden über
ihre eigenen Felder gesucht, nie mit Tippfehler, und jede harte Schranke hielt. Vier Buchstaben bleiben, für beide
Engines; die Untergrenze `typo-short` 0.95 in den Tests hält das fest.

Nicht gemessen: `hyphenation_decompounder` und `hunspell` brauchen eine deutsche Trenngrammatik oder ein Wörterbuch im
Cluster, das das Abbild nicht mitbringt.

#### Die zwei im Vergleich

| | Meilisearch v1.56.2 | OpenSearch 3.10.0 |
|---|---|---|
| Codes (104 Fragen, harte Schranke) | 100 % zuerst | 100 % zuerst |
| MRR über alle 179 Fragen | 0.951 | 0.964 |
| Wortformen (`Wareneingänge buchen`) | 0.808 | 1.000 |
| Zusammensetzungen (`Warteschlange`) | 1.000 | 0.867 |
| Tippfehler | 0.775 | 0.950 |
| Fragen in Worten | 0.611 | 0.663 |
| Speicher in den Tests | etwa 100 MB | 512 MB Heap, eine JVM |
| Lizenz | MIT | Apache-2.0 |

Beide sind für Deutsch gut genug: Jeder Code kommt zuerst, und neun von zehn Fragen finden ihre Seite zuerst. OpenSearch
ist besser bei Wortformen, Tippfehlern und Fragen aus vielen Wörtern, weil es Deutsch stemmt; Meilisearch ist besser bei
Zusammensetzungen, weil es sie trennt, und braucht einen Bruchteil des Speichers und keine Abstimmung. Meilisearch bleibt
die Vorgabe (ADR-24); wer schon OpenSearch betreibt oder dessen Nutzer in Sätzen fragen, wählt OpenSearch.

Wie die Einstellungen gewählt wurden, MRR über alle 179 Fragen (Codes waren in jeder Variante 100 %, sie hängen nicht von
diesen Einstellungen ab):

| Variante | wordform | compound | typo | phrase | all |
|---|---|---|---|---|---|
| ohne Locale | 0.833 | 0.729 | 0.436 | 0.444 | 0.890 |
| deutsche Locale (Zusammensetzungen getrennt) | 0.764 | 1.000 | 0.675 | 0.458 | 0.932 |
| deutsch, Titel und Überschrift auch ungetrennt | 0.775 | 1.000 | 0.775 | 0.458 | 0.939 |
| deutsch, Stoppwörter | 0.798 | 1.000 | 0.675 | 0.611 | 0.944 |
| **deutsch, Titel und Überschrift ungetrennt, Stoppwörter (gewählt)** | 0.808 | 1.000 | 0.775 | 0.611 | **0.951** |
| dasselbe, Matching-Strategie `frequency` | 0.950 | – | 0.550 | 0.590 | 0.945 |
| dasselbe, Genauigkeit vor Attribut | 0.808 | – | 0.686 | 0.611 | 0.939 |

Die deutsche Locale trennt Zusammensetzungen, aber auch Wörter wie `Inventur`, die dann nicht mehr zu `Inventor` mit
einem Tippfehler passen. Titel und Überschrift stehen ein zweites Mal ungetrennt im Index, was die Tippfehler dort
zurückbringt, wo sie am meisten zählen. Schwach bleiben Fragen aus vielen Wörtern, die wenige mit der Seite teilen
(`Kunde will Geld zurück` für *Retouren annehmen*): Für sie ist die semantische Suche aus M-13 gedacht.
