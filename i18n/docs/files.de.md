# Dateien

<p><a href="../../docs/files.md">English</a> · <b>Deutsch</b></p>

Dateien, die Dateien sind, bleiben Dateien (ADR-13, ADR-19, ADR-28). Die Ansicht **Dateien** zeigt sie neben den
Dokumenten, mit Versionen, Papierkorb, Kontingenten und fortsetzbarem Hochladen. Samba zeigt sie als Netzlaufwerke
([samba.md](samba.de.md), ADR-30); WebDAV kommt später (M-7).

## Einrichten

Dateien brauchen die Datenbank und ein Verzeichnis für den Inhaltsspeicher:

```bash
export UNDERDOC_DATABASE_URL=postgres://underdoc_app@db/underdoc       # the two roles: docs/secrets.md
export UNDERDOC_MIGRATE_DATABASE_URL=postgres://underdoc@db/underdoc
export UNDERDOC_STORE_DIR=/var/lib/underdoc/store
```

| Einstellung | Bedeutung | Vorgabe |
|---|---|---|
| `UNDERDOC_STORE_DIR` | Verzeichnis des Inhaltsspeichers. Ohne es gibt es keine Dateien | keine |
| `UNDERDOC_FILES_MAX_SIZE` | Größte Größe einer Datei | `2G` |
| `UNDERDOC_FILES_QUOTA` | Kontingent des ganzen Mandanten: alle Dateien, Versionen und Anhänge | `0`, keines |
| `UNDERDOC_FILES_USER_QUOTA` | Kontingent eines Benutzerordners ohne eigenes | `10G` |
| `UNDERDOC_FILES_COLLECTION_QUOTA` | Kontingent einer Sammlung ohne eigenes | `0`, keines |
| `UNDERDOC_FILES_KEEP_ALL_DAYS` | So viele Tage wird jede Version behalten | `30` |
| `UNDERDOC_FILES_KEEP_DAILY_DAYS` | Danach die letzte Version jedes Tages bis zu diesem Alter | `90` |
| `UNDERDOC_FILES_KEEP_WEEKLY_DAYS` | Danach die letzte Version jeder Woche bis zu diesem Alter; `0` behält sie für immer | `0` |

Größen nehmen `K`, `M`, `G` und `T` als Potenzen von 1024. Die aktuelle Version einer Datei wird immer behalten, wie alt
sie auch ist. Tage zählen in UTC.

## Der Inhaltsspeicher

Jede Version einer Datei und jeder Anhang einer Seite ist ein Blob, benannt nach dem SHA-256 seines Inhalts, gleicher
Inhalt liegt also nur einmal. Jeder Mandant hat ein eigenes Verzeichnis (ADR-23):

```text
<store>/<tenant>/blobs/ab/cd/<sha256>   read only once written
<store>/<tenant>/uploads/<id>           uploads in progress
<store>/<tenant>/derived/<sha256>…      previews and other things made from a blob
```

Die Tabellen der Dateien tragen ihren Mandanten und sind wie alle anderen durch Sicherheit auf Zeilenebene getrennt
(ADR-23, [tenants.md](tenants.de.md)); die Pflege läuft je Mandant. Kein Name, den ein Benutzer vergibt, wird je zu einem
Pfad im Speicher. Die Datenbank weiß, welcher Blob wozu gehört: das Dateiobjekt mit seiner ID (ADR-18), Ort, Eigentümer,
Schlagwörtern, Kommentaren und Versionen. Einmal in der Stunde beendet UnderDoc Uploads, die einen Tag lang nichts
bekommen haben, dünnt die Versionen aus und nimmt Blobs, auf die nichts mehr verweist, aus dem Speicher; einmal am Tag
entfernt es außerdem Blobs, die älter als ein Tag sind und die die Datenbank nicht kennt, etwa einen, dessen Hochladen im
letzten Schritt scheiterte.

## Wurzeln

Dateien hat drei Arten von Wurzeln, alle Sammlungen in einem eigenen Bereich (ADR-28, Nachtrag vom 2026-11-17):

- **Der Ordner des Mandanten** („Firma“): angelegt, wenn ein Administrator Dateien zum ersten Mal öffnet, und ihm gehörig.
  Der ganze Mandant liest ihn; die als seine Schreiber benannte Gruppe bearbeitet ihn, anfangs die Gruppe der
  Administratoren (`UNDERDOC_ADMIN_GROUP`).
- **Meine Dateien:** ein Ordner je Konto, privat.
- **Sammlungen:** von jedem angelegt und allein seine, bis er sie im Schritt „Teilen mit“ oder in ihren Rechten teilt
  (ADR-29, 2026-11-19; vorher bearbeitete der ganze Mandant eine neue).

Rollen für Personen, Gruppen und den Mandanten gelten hier wie bei den Dokumenten, an jeder Wurzel, jedem Ordner und jeder
Datei ([rights.md](rights.de.md), ADR-29); die Schreiber des Ordners des Mandanten sind dort eine Gruppe mit der
Rolle Bearbeiten. Der Ordner des Mandanten und die Benutzerordner werden nie gelöscht oder verschoben. Dateien und Ordner
bleiben in der Ansicht Dateien, Seiten bei den Dokumenten: ein Verschieben oder Kopieren zwischen beiden wird abgelehnt.
Eine Datei oder ein Ordner, in eine andere Wurzel verschoben, muss mit jeder Version darunter, den Papierkorb
eingeschlossen, in das Kontingent dieser Wurzel passen, wie ein Hochladen dorthin; sonst wird das Verschieben abgelehnt
(`409`, T-172). Innerhalb einer Wurzel wird immer verschoben.

## Ein Ordner im Fenster

Ein Klick auf den Namen eines Ordners in der Liste oder auf den Pfad darüber öffnet den Ordner im Fenster als Tabelle:
Name, Größe, wann und von wem zuletzt geändert, und Schlagwörter, darüber der Pfad in der Ansicht Dateien (T-221). Der
Pfeil eines Ordners bewegt nur die Liste. Die Namen der Tabelle öffnen sich mit Klick oder Eingabetaste. Ein schmaler
Bildschirm lässt „Von“ und die Schlagwörter weg.

## Hochladen

Ein Upload kommt in Stücken von bis zu 8 MiB und kann nach einer Unterbrechung fortgesetzt werden:

```text
POST   /api/uploads               {"parent": "<folder>", "name": "plan.pdf", "size": 1234567}   → {"id", "received", "chunk"}
PATCH  /api/uploads/<id>          header Upload-Offset: <received>, body: the next chunk          → {"received"}
GET    /api/uploads/<id>          how much has come, to resume                                    → {"received", "size"}
POST   /api/uploads/<id>/finish   the file, or its new version                                    → {"id", "version", "type"}
DELETE /api/uploads/<id>          cancel
```

Statt `parent` lädt `file` eine neue Version einer Datei hoch und `page` einen Anhang einer Seite. Eine neue Version
braucht kein `name`: Die Datei behält ihren (B-59). Ein mit `file` geschickter Name benennt sie nicht um; er hilft nur,
die Art zu erkennen, wo der Inhalt es nicht kann (eine Datei mit reinem Text, eine Office-Datei). Ein Stück an einem
anderen Versatz als dem Angekommenen wird mit `409` und dem Versatz zum Weitermachen abgelehnt. Die Größe wird zu Beginn
genannt: sie wird dann gegen die größte Größe und die Kontingente geprüft und zählt gegen sie, bis der Upload endet, so
kommen viele gleichzeitige Uploads nicht an einem Kontingent vorbei. Der Arbeitsbereich behält die ID jedes Uploads im
Browser, dieselbe Datei erneut zu wählen setzt ihn also fort.

Eine Datei, die unter dem Namen einer Datei im selben Ordner hochgeladen wird, ohne Rücksicht auf Groß- und
Kleinschreibung, wird zur neuen Version dieser Datei. Eine ältere Version kommt als neue Version zurück, so geht nichts
verloren. Die Versionen sind für wer die Datei bearbeiten darf; wer sie nur liest, bekommt die aktuelle
([rights.md](rights.de.md)), und jede lesende Person sieht die Versionen ab dem Moment, in dem sie die Datei zu
lesen begann, der Eigentümer und die Verwaltenden alle (der Horizont je Konto, T-67,
[rights.md](rights.de.md#bekannte-grenzen)). Eine Version, die ein Agent mit dem Inhalt einer von ihm gelesenen Datei
dorthin hochlädt, wo mehr sie lesen dürfen, ist markiert, bis eine Person, die die Datei bearbeiten darf, sie prüft
(`POST /api/files/<id>/versions/<n>/check`); ein so markierter Anhang zeigt es in den Anhängen seiner Seite (`wider`), bis
eine Person, die die Seite bearbeiten darf, ihn prüft (`POST /api/pages/<id>/attachments/<attachment>/check`). Ein Upload
über einen Link nur zum Hochladen wird nie zu einer Version: er nimmt einen Namen, den beim Anlegen nichts im Ordner hat,
der Ordner ist dabei gesperrt.

### Aus einem Skript

Ein Skript meldet sich am Gate mit einem API-Schlüssel an und braucht keinen `Origin`-Header: Eine Anfrage, die mit einem
Schlüssel angemeldet ist, ohne Herkunft und ohne Cookie, passiert die Prüfung, die fremde Seiten draußen hält
([sign-in.md](sign-in.de.md#ein-programm-ändert-ohne-herkunft)). Den Schlüssel in eine Datei legen, die nur du lesen
kannst, damit er nicht in der Prozessliste steht. Hier enthält `key.header` die eine Zeile `Authorization: Bearer <key>`,
und `plan.pdf` hat höchstens 8 MiB:

```bash
base=https://wiki.example.org
curl -sS -H @key.header "$base/api/uploads" \
  -d "{\"parent\": \"<folder>\", \"name\": \"plan.pdf\", \"size\": $(stat -c %s plan.pdf)}"   # → {"id": "<id>", …}
curl -sS -H @key.header -X PATCH "$base/api/uploads/<id>" -H 'Upload-Offset: 0' --data-binary @plan.pdf
curl -sS -H @key.header -X POST "$base/api/uploads/<id>/finish"
```

Eine größere Datei geht mit einem `PATCH` je Stück, `Upload-Offset` ist das bisher Angekommene. Ein Schlüssel schreibt als
Agent ([rights.md](rights.de.md#die-gruppe-agents)), an einem geprüften Ort wartet die Datei also als Vorschlag (`202`).

## Was eine Datei ist und wie sie ausgeliefert wird

Die Art kommt aus dem Inhalt, nie aus dem, was der Browser sagt: ein PNG namens `report.pdf` ist ein PNG. Der Name
unterscheidet nur, was der Inhalt nicht kann, etwa die Arten der Office-Dateien, die alle Zip-Archive sind, oder Markdown
von reinem Text. Rasterbilder, reiner Text, Ton und Video werden im Browser gezeigt; alles andere wird heruntergeladen,
allem voran HTML, SVG und XML, die Skripte tragen können. Alles, was aus dem Speicher ausgeliefert wird, hat eine
Richtlinie, unter der nichts läuft (`sandbox`), und seine Art wird nie erraten. Inhalt wird nur über eine Datei oder einen
Anhang ausgeliefert, den die betrachtende Person sehen darf.

## Vorschauen

- **Bilder** (PNG, JPEG, GIF, WebP, BMP): ein kleines Bild wird auf dem Server allein mit Go erzeugt, beim ersten
  Anfordern (`/api/files/<id>/thumb?size=256` oder `1024`), und neben dem Blob aufbewahrt. Ein Bild nennt seine Größe im
  Kopf; eines mit mehr als 50 Millionen Pixeln, etwa eine Dekompressionsbombe, bekommt keine Vorschau und wird nie
  dekodiert. Höchstens zwei Vorschauen entstehen gleichzeitig.
- **PDF** erscheint im Fenster über pdf.js, gebaut aus seiner Lockdatei in `web/pdfjs` und von UnderDoc selbst mit
  Schriften, Zeichentabellen und Dekodern ausgeliefert. Gezeichnet werden nur die Seiten, die ersten 30; keine Ebene für
  Links oder Formulare, keine Skripte des PDF und kein `eval`.
- **Office-Dateien** (Word, Excel, PowerPoint, OpenDocument) erscheinen genauso, sobald ein Office-Modul sie in PDF
  wandelt. LibreOffice ist weit größer als UnderDoc, deshalb steckt es nicht im Abbild: ein Gotenberg-Dienst (MIT) neben
  UnderDoc übernimmt das (`UNDERDOC_OFFICE_URL`, zum Beispiel `http://127.0.0.1:3000`), und das PDF wird neben dem Blob
  aufbewahrt. Ohne das Modul werden Office-Dateien heruntergeladen.

| Einstellung | Bedeutung | Vorgabe |
|---|---|---|
| `UNDERDOC_OFFICE_URL` | Das Office-Modul für Vorschauen, ein Gotenberg-Dienst | keine: keine Office-Vorschauen |

- **Tabellendateien** (`.xlsx`, `.xlsm`, `.ods`, `.csv`) liest UnderDoc selbst als Tabellen, ohne das Office-Modul:
  [tables.md](tables.de.md).

## Text für die Suche

Der Text von Dateien erreicht die Suche auf drei Wegen (ADR-24), jeder in Ebenen eingeschaltet: der Hoster erlaubt ihn
(`UNDERDOC_TEXT_WAYS`), der Mandant lässt ihn an oder schaltet ihn ab, und jeder Benutzer tut dasselbe für seine eigenen
Uploads (`GET`/`PUT /api/files/text-settings`; den Teil des Mandanten nur Administratoren). Jeder Text wird mit seiner
Herkunft aufbewahrt.

- **Browser:** nach einem Upload liest der Browser der hochladenden Person den Text eines PDF mit pdf.js und den Text eines
  Bildes (PNG, JPEG, WebP, BMP) mit Tesseract.js in Deutsch und Englisch und sendet ihn (`PUT /api/files/<id>/text`).
  Tesseract.js, sein Kern (WebAssembly mit SIMD, nur die LSTM-Engine) und die Sprachdaten `deu` und `eng` (tessdata_best,
  int) werden aus der Lockdatei in `web/tesseract` gebaut und von UnderDoc selbst ausgeliefert, etwa 7 MB, nur geladen,
  wenn ein Bild hochgeladen wird; Tesseract.js würde sie von sich aus von einem CDN holen, der Leser nennt stattdessen
  jeden Pfad. Sein Worker ist das eine Skript, dessen Richtlinie WebAssembly erlaubt (`'wasm-unsafe-eval'`); die Seiten
  behalten ihre. Ein Browser ohne WebAssembly-SIMD überlässt den Text dem Server. Gescannte PDF werden nicht im Browser
  gelesen.
- **Server:** eine Warteschlange liest den Text von PDF, Word, Excel, PowerPoint, OpenDocument und Textdateien in Go, ein
  Auftrag nach dem anderen, je höchstens zwei Minuten und `UNDERDOC_TEXT_MAX_SIZE`, drei Versuche. Eine Office-Datei wird
  Teil für Teil gegen ihre gepackte Größe geprüft, bevor etwas entpackt wird, so wird eine Zip-Bombe abgelehnt. Bilder und
  gescannte PDF mit gesetztem `UNDERDOC_TESSERACT` gehen an das Programm tesseract (deu+eng), das das Abbild von UnderDoc
  nicht mitbringt.
- **KI:** ein Modell für die Texterkennung schwieriger Scans kommt mit M-13; die Schnittstelle ist da. Ein gescanntes PDF
  geht an es, wenn die hochladende Person diesen Weg eingeschaltet hat, und die gelesenen Seiten zählen gegen ein
  Kontingent je Benutzer und je Mandant und Monat.

**Wessen Text es ist.** Was der Server liest (Server, OCR, KI), stammt aus den Bytes und der Art, als die er sie gelesen
hat, und wird nach beidem aufbewahrt (`file_texts`, Migration 138): gleicher Inhalt einer Art wird einmal gelesen, auf
jedem Weg einmal, auch von OCR und einem Modell, wo sie nichts fanden, und gilt für jede Datei, deren Version diese Bytes
als diese Art hat, und jeden Anhang dieser Art mit ihnen; dieselben Bytes, als andere Art angehängt, übernehmen nichts
davon. Die Art richtet sich nach dem Namen, wo die Bytes nichts sagen (ein ZIP ist je nach Endung ein DOCX oder ein ODT),
deshalb wurden bis Migration 138 dieselben Bytes unter anderem Namen neu als diese Art gelesen und ersetzten den Text jeder
Datei mit ihnen: ein ZIP, das zugleich DOCX und ODT ist, zeigte Word einen Text und dem Server einen anderen, und wer eine
Datei an einem geprüften Ort nur las, setzte über eine Kopie, was deren Suche, MCP und die KI lesen (Prüfrunde 10, N13);
ein Bild ging bei jedem Upload durch die OCR eines Modells. Die Migration gibt einem Text, dessen Bytes nur als eine Art
gehalten werden, diese Art und liest die anderen neu, einmal je Art. Was ein Browser sendet, ist die Aussage einer Person,
von jemandem angenommen, der die Datei ändern darf (`PUT /api/files/<id>/text`), und wird allein für diese Datei und die
Bytes ihrer Version behalten (`file_browser_texts`, Migration 134): er erscheint wieder, wenn eine Version mit diesen Bytes
zurückgeholt wird, eine Kopie der Datei nimmt ihn mit, und er geht mit der Datei oder mit ihrer letzten Version mit diesen
Bytes. Bis dahin wurde er nach den Bytes aufbewahrt, wer also eine Datei nur las, oder ein Agent, der von einem geprüften
Ort ferngehalten war, lud dieselben Bytes dorthin, wo er schreiben darf, und setzte über seine Kopie den Text der anderen
Datei, in ihren Texten, der Suche und dem, was die KI liest (Prüfrunde 8, M14). Ein Anhang hat nur die Texte des Servers.
Einem Agenten an einem geprüften Ort wird der Text verweigert, wie ein Umbenennen: der Text ist kein Vorschlag, der Browser
einer Person liest ihn neu. Die Migration behält einen Browser-Text, wo genau eine Datei seine Bytes hält und ihr Verfasser
diese Version hochgeladen hat, und verwirft den Rest; die Texte des Servers bleiben. Exporte und Sicherungen tragen wie
bisher keine Texte beider Arten.

| Einstellung | Bedeutung | Vorgabe |
|---|---|---|
| `UNDERDOC_TEXT_WAYS` | Die Wege, die der Hoster erlaubt: `browser`, `server`, `ai` oder `none` | `browser,server` |
| `UNDERDOC_TEXT_MAX_SIZE` | Größte Datei, die der Server liest | `100M` |
| `UNDERDOC_TESSERACT` | Das Programm tesseract für die OCR auf dem Server | keines |
| `UNDERDOC_AI_OCR_PAGES_USER`, `UNDERDOC_AI_OCR_PAGES_TENANT` | Seiten, die ein Modell je Monat lesen darf, `0` für unbegrenzt | `0` |

## Anhänge von Seiten

In den Editor einer Seite eingefügte oder abgelegte Bilder werden als Anhänge der Seite hochgeladen und stehen in einer
eigenen Zeile, `![name](/api/pages/<page>/attachments/<id>)`. Sie gehören zur Seite wie ihre Blöcke und liegen nur im
Speicher. Die Fakten der Seite listen sie. Eine Kopie der Seite hat Kopien davon. „In die Dateien verschieben“
(`POST /api/pages/<page>/attachments/<id>/move` mit `{"parent": "<folder>"}`) macht aus einem eine Datei in einem Ordner,
und jeder Block der Seite zeigt fortan die Datei, als neue Version des Blocks. Der Arbeitsbereich verschiebt ihn in die mit
dem Raum der Seite verknüpften Dateien, sonst in den eigenen Ordner der Person. Verschieben ist keine Prüfung: die
Markierung eines Agenten-Uploads (T-40) geht mit auf die Version, die er wird (T-127).

## Notizen und eine Zusammenfassung

Eine Datei hat freie Notizen und eine Zusammenfassung ihres Inhalts (T-59), im Fenster unter den Aktionen gezeigt. Wer die
Datei liest, liest sie; wer sie bearbeiten darf, ändert sie: im Browser („Notizen bearbeiten“), mit
`PUT /api/files/<id>/notes` (`{"notes": "…", "summary": "…"}`, ein ausgelassenes Feld bleibt) und über MCP (`file_notes`,
`set_file_notes`). `GET /api/files/<id>/notes` liefert sie.

- **Die Version einer Zusammenfassung.** Eine Zusammenfassung gilt für die Version der Datei, die beim Schreiben aktuell
  war. Hat die Datei eine neuere Version, zeigt sie **Zu einer älteren Version**, bis jemand sie neu schreibt. Unverändert
  gesendet, behält sie ihre Version.
- **Von KI geschrieben.** Eine von einem Agenten (Schlüssel, OAuth, MCP) geschriebene Zusammenfassung trägt die Marke **Von
  KI geschrieben**, gleich was die Anfrage sagt; eine von einer Person im Browser geänderte verliert sie. Nur die Notizen zu
  ändern lässt beide Marken.
- **Nach dem Lesen von etwas, das weniger lesen dürfen** (T-88, [mcp.md](mcp.de.md#wer-liest-was-ein-agent-schreibt)). Ein Feld, das ein Agent über MCP
  geschrieben hat, nachdem er etwas las, das weniger Menschen lesen dürfen als die Datei, trägt diese Marke, je Feld eine.
  Sie bleibt durch spätere Änderungen von Agenten; eine Person, die das Feld ändert, beendet sie, und **Geprüft** (im
  Browser, für wer die Datei bearbeiten darf: `POST /api/files/<id>/notes/check` mit dem `state`, mit dem die Notizen
  geliefert wurden) nimmt beide ab. Ein inzwischen geänderter Stand wird mit 409 abgelehnt, so prüft niemand, was er nicht
  gesehen hat. Kopien behalten die Marken. Migration 073.
- **Von der Suche gefunden** (T-87, [search.md](search.de.md#was-gefunden-wird)), unter den Überschriften *Zusammenfassung* und *Notizen*.
- **Keine Passwörter.** Jede Änderung unterliegt der Regel für als Text getippte Passwörter (ADR-7,
  [secrets.md](secrets.de.md), auch im Browser, da diese Felder keinen Editor haben, der fragt): ein neuer Wert, der
  wie eines aussieht, wird mit 422 abgelehnt, mit Feld und Zeile benannt, nie mit dem Wert. Ein Agent nennt Werte, die keine
  sind, in `plain`, wie bei einer Seite; eine Person im Browser antwortet „Es ist kein Passwort, wie getippt speichern“
  (`plain_confirmed`, für Agenten abgelehnt). Ein Wert, der schon da war, wird nicht erneut erfragt.
- **Aus einem Teamwiki.** Der Import eines Teamwikis übernimmt sie aus der Liste seines Speichers (`notizen`,
  `zusammenfassung`, `zus_ki`, `zus_fuer`, [export.md](export.de.md#der-dateispeicher-eines-wikis)). Ein Feld, das wie
  ein Passwort aussieht, bleibt allein im Datensatz des Speichers: nie gezeigt, vom Export so zurückgeschrieben, wie es kam,
  und ersetzt, sobald jemand das Feld neu schreibt. Der Export schreibt in UnderDoc Geändertes zurück in `meta.json`.
- **Kopien.** Eine Kopie einer Datei, allein oder in einem kopierten Ordner, hat ihre Notizen und Zusammenfassung: die
  KI-Marke bleibt, eine Zusammenfassung einer älteren Version bleibt alt, und die Kopie ist die Änderung dessen, der kopiert
  hat. Ein im Datensatz eines Imports gehaltenes Feld wird nicht kopiert, da die Kopie keinen Datensatz hat.
- **Sicherung.** Sie reisen in `.underdoc-files.yaml` mit (`notes:` je Datei). Jedes hat höchstens 50.000 Zeichen.
  Migration 064.

## Schlagwörter

Eine Datei trägt Schlagwörter wie eine Seite: 1 bis 40 Buchstaben, Ziffern, `-`, `_` oder `.`, höchstens 50, in
Kleinschreibung aufbewahrt (T-101). Wer die Datei bearbeiten darf, setzt sie: im Fenster (eines tippen, dann Enter; das ×
nimmt es ab), mit `PUT /api/files/<id>/tags` (`{"tags": ["offer", "2027"]}`, die ganze Liste) und über MCP mit
`set_front_matter` an der Adresse der Datei, das von einer Datei nur Schlagwörter annimmt; `list_files` nennt sie. Die
Suche findet eine Datei an ihren Schlagwörtern wie eine Seite, auch ohne Suchdienst, und nur für wer sie lesen darf.
Kopien und die Sicherung behalten sie.

## Räume und ihre Dateien

Eine Sammlung der Dokumente kann eine Wurzel der Dateien als „Dateien dieses Raums“ benennen: `PUT /api/spaces/<id>/files`
mit `{"root": "<root>"}`, durch den Eigentümer der Sammlung. Wer beides sieht, sieht die Verknüpfung.

## Sicherung

Eine Sicherung nimmt die Datenbank und den Inhaltsspeicher zusammen. `underdoc export <dir>` schreibt bei gesetztem
`UNDERDOC_STORE_DIR` die Dateien unter `files/` neben die Dokumente:

```text
backup/
  files/
    .underdoc-files.yaml        roots, IDs, owners, every version with its hash, the attachments of pages,
                                the tables of spreadsheets with their IDs, the space whose files a root is,
                                a break of the inheritance, where an object came from (import_sources),
                                the notes and summaries of files, the marks of agents' writes on notes,
                                summaries, versions and attachments (T-88, T-40, T-122), the reviewed folders
                                (T-35), the web tools of the documents with
                                the ID of their collection or folder and every version they keep (T-60)
    Company/Contracts/plan.pdf  each file in its current version, under its folders
    .blobs/<sha256>             older versions, attachments and the files of web tools, each once
```

`underdoc import --backup` bringt den ganzen Export zurück, die Dateien zuletzt
([export.md](export.de.md#eine-ganze-sicherung)); für sich allein bringt
`underdoc import [--tenant <id>] --files --owner <login> <dir>/files` sie zurück: zuerst wird jede Kopie jedes Inhalts
gegen ihren Hash geprüft, dann kommt alles in einer Transaktion. IDs werden behalten, wo sie frei sind. Eigentümer und
Verfasser werden an ihrem Anmeldenamen gefunden, sonst gilt der angegebene Eigentümer; ein Benutzerordner kommt als Ordner
dieses Benutzers zurück, wenn er sich schon einmal angemeldet hat und noch keinen hat, sonst als Sammlung. Importiere die
Dokumente zuerst, damit Anhänge ihre Seiten und eine Wurzel den Raum finden, dessen Dateien sie ist (`space:`, T-56); eine
Wurzel, deren Raum nicht hier ist oder schon Dateien hat, wird genannt und bleibt unverknüpft. Eine Sammlung, die dem
Mandanten nichts gewährt, wird mit `access: none` geschrieben und kommt so zurück (B-11); eine Wurzel ohne Stufe, aus einem
Export vor ADR-29, bedeutet Bearbeiten wie damals. Die Web-Werkzeuge kommen nach den Dateien zurück, jedes in die Sammlung
oder den Ordner seiner ID mit all seinen Versionen; eines, dessen Ort nicht hier ist oder das schon ein Werkzeug dieses
Namens hat, wird genannt und ausgelassen (T-60, [web-tools.md](web-tools.de.md)).
