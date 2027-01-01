# Export und Import

<p><a href="../../docs/export.md">English</a> · <b>Deutsch</b></p>

Seiten liegen als Blöcke in der Datenbank (ADR-19), und Markdown bleibt der Weg hinein und hinaus. `underdoc export`
schreibt jederzeit jede Sammlung als gewöhnliche Dateien (ADR-13, der Weg hinaus), und `underdoc import` liest solche
Dateien oder einen beliebigen Ordner mit Markdown-Dateien wie die Ordnerquelle in eine neue Sammlung ein.

```bash
export UNDERDOC_DATABASE_URL=postgres://underdoc_app@db/underdoc       # the two roles: docs/secrets.md
export UNDERDOC_MIGRATE_DATABASE_URL=postgres://underdoc@db/underdoc

underdoc export ./backup                               # a new or empty directory, nothing is overwritten
underdoc import --owner anna ./backup/Team "Team"      # a new collection owned by the account with the login anna
underdoc import --archived --owner anna ./old "Old"    # the same, archived (docs/rights.md#archived-spaces)
underdoc import --backup --owner anna ./backup         # the whole export back: groups, owners, private notes, files
```

Ein Import von mindestens 500 Objekten bringt nach seinem Commit die Statistik der Datenbank auf den neuen Stand
(`ANALYZE`, T-80): sonst nehmen die rekursiven Abfragen der Rechte die Pläne leerer Tabellen, bis Autovacuum
vorbeikommt. Er läuft als die Rolle der Datenbank-URL, der die Tabellen gehören; schlägt er fehl, gilt der Import
trotzdem und sagt das als Warnung, auf der Kommandozeile, bei einer Wiederherstellung und in der Antwort der
Weboberfläche gleichermaßen, ohne die Ursache. Er läuft höchstens einmal in 10 Minuten je Datenbank: Wer ein Zip mit
500 Seiten importieren darf, könnte sonst die ganze Datenbank immer wieder analysieren lassen. Ein großer Import
innerhalb dieser Zeit überlässt die Statistik dem Autovacuum, mit einer Warnung, die das sagt.

Ein Import in neue Bereiche ab 500 Objekten, von der Kommandozeile oder bei einer Wiederherstellung, bringt sie auch
**innerhalb** seiner Transaktion auf den neuen Stand, sobald seine Objekte geschrieben sind und noch einmal, während
seine Seiten entstehen (T-213). Zeilen, die noch nicht festgeschrieben sind, zählt kein Autovacuum, und nach einem
zurückgerollten Lauf wie `--dry-run` hinterlässt Autovacuum die Tabellen des Imports als leer gezählt: Die Rechte jedes
Eintrags werden dann gefunden, indem jedes Objekt gelesen wird, und der Datenbank-Schritt dauert ein Mehrfaches. Das
geschieht nur, solange der Planer weniger Objekte zählt, als der Import anlegt. Die Rolle der Anwendung darf nicht
analysieren; `import_statistics()` (Migration 180) tut es mit den Rechten des Besitzers der Tabellen, nimmt kein
Argument, analysiert die vier Tabellen, die sie nennt, und keine andere, und nur die Rolle der Anwendung darf sie
aufrufen. Ein Import an eine Stelle, wie das Zip der Weboberfläche, tut das nicht.

Die Weboberfläche bietet dieselben Dateien für eine Sammlung, einen Ordner oder eine Seite als Zip an: „Als Dateien
exportieren“ im Rechtsklickmenü einer Sammlung, eines Ordners oder einer Seite (T-222), auch für alle, die nur lesen, oder `GET /api/objects/{id}/export`. Es enthält nur, was die
betrachtende Person sieht, und höchstens 5000 Objekte.

## Ein Ordner als reines Markdown

„Als Markdown exportieren“ im selben Menü, oder `GET /api/objects/{id}/export?format=markdown` (T-102), gibt ein Zip
zum Lesen anderswo: die Ordner und Seiten unter denselben Namen wie oben, ohne die Aufzeichnungen von UnderDoc, es ist
also nicht das, was ein Import wieder in dieselben Objekte verwandelt. Es enthält, was die lesende Person in diesem
Augenblick lesen darf, und sonst nichts.

- Jede Seite ist eine Markdown-Datei: `title`, `description`, `tags` und `exported` im Kopfbereich, dann ihre Blöcke so,
  wie sie sich lesen, ohne Block- und Teilmarken. Ein Link `/o/<id>` bleibt, wie er ist.
- **Bilder** der Seiten, angehängt oder in der Ansicht Dateien (PNG, JPEG, GIF, WebP, AVIF, SVG), kommen oben in
  `_pictures/`, und die Seiten zeigen dort auf sie. Andere Anhänge bleiben Links.
- **Eingebettete Teile** werden so ausgeschrieben, wie sie sich für diese Person lesen, und benannt: eine eingebettete
  Seite, ein Block, Abschnitt oder eine Tabelle als Zitat, das sagt, woher es kommt, ein Teil mitten im Satz als sein
  Text; jede Seite endet mit der Liste. Was die Person nicht lesen darf, wird als ausgelassen genannt, ohne seinen Titel.
- **Eingefrorene Daten:** Datentabellen, Tabellen aus Tabellendateien und Netzpläne werden zum Zeitpunkt des Exports für
  diese Person berechnet, als Markdown-Tabellen geschrieben und mit dem Datum als „Frozen data“ markiert. Eine
  Datentabelle enthält höchstens 50.000 Zeilen.
- **Passwörter** gehen nie hinaus: Ein Verweis liest sich als `(password)`.
- **Grenzen:** höchstens 5000 Objekte, 200 MiB unkomprimiert und 5000 Einbettungen; darüber antwortet der Export mit
  413 und sendet nichts.

## Aufbau

```text
backup/
  .underdoc.yaml                format, and the order of the collections at the top
  .underdoc-groups.yaml         the groups, only in the export of the command line (T-75)
  .underdoc-readers.json        when each account began to read an object, only there (T-109)
  .underdoc-accounts.json       every account by login and lasting ID of the gate, only there
  .underdoc-feeds.json          the subscriptions of the module News with their entries and what was read, only there (T-120)
  Team/                         a collection
    .underdoc.yaml              id, kind, title, description, access, owner, and the order of what lies in it
    .underdoc-sources.json      where its objects came from, only where an import kept it (T-56)
    .underdoc-history.json      the versions of the blocks of its pages, only in the export of the command line (T-109)
    .underdoc-proposals.json    what agents proposed there and nobody accepted or dropped yet, only there (T-122)
    Orders/                     a list
      .underdoc.yaml
      .underdoc-list.json       its fields, rows and their history, with the hints of AI ([lists.md](lists.md)), only from the command line
    Network plan.md             a page
    Network plan/               the children of that page, beside it under the same name
      .underdoc.yaml            only the order
      Cables.md
    Archive/                    a folder
      .underdoc.yaml
  private/                      private notes, only in the export of the command line
    anna/                       one directory per login
      My notes/
        .underdoc.yaml          says private: true
```

- **Sammlungen und Ordner** sind Verzeichnisse. Ihre `.underdoc.yaml` enthält, was ein Verzeichnis nicht kann: die ID,
  die Art (`collection` oder `folder`), den genauen Titel, Beschreibung und Zugriffsstufe, wo gesetzt, und die
  Reihenfolge der Einträge, Linien und Abstände eingeschlossen, jeweils mit ihrer ID. Die Zugriffsstufe ist die Rolle
  des ganzen Mandanten darauf (ADR-29, [rights.md](rights.de.md)): `read`, `comment`, `edit` oder `manage`,
  und `none` bei einer geteilten Sammlung ganz oben, die dem Mandanten nichts gewährt; `inherit: false` markiert ein
  Verzeichnis oder eine Seite, die die Vererbung der Rollen unterbricht. `rights` listet die übrigen Einträge (T-15):
  eine Person nach Anmeldename, eine Gruppe nach Name (`subgroups: false`, wo sie nur für ihre direkten Mitglieder
  gilt), alle, wo die Einträge des Mandanten keine Voreinstellung sind, und die Verbote für Agenten, jeweils mit dem,
  was sie erlaubt und verbietet:

  ```yaml
  id: 7k2m9q4x1c
  kind: collection
  title: 'Team: operations'
  access: read
  rights:
      - person: bob
        allow: [read, comment]
        deny: [write]
      - group: Sales
        subgroups: false
        allow: [read]
      - agents: true
        deny: [write]
  order:
      - name: Network plan.md
      - line: 3h7k9m2x4c
      - name: Archive
      - space: 9x4c1m2k7q
  ```

- **Eine Seite** ist eine Markdown-Datei mit Kopfbereich: `id`, `title` und, wo gesetzt, `kind`, `description`,
  `access`, `rights`, `tags`, `width`, `contents`, `template` und `fields` ([network-plans.md](network-plans.de.md)).
  `kind` ist die Art der Seite ([page-kinds.md](page-kinds.de.md)), und eine Tafel mit Kurznotizen sagt `kind: notes`.
  Ein Import liest die Arten auf Englisch und Deutsch; eine, die er nicht kennt, ist eine Warnung, und die Seite kommt
  ohne Art herein. Ihre Blöcke folgen der Reihe nach, jeder hinter einer Marke, die seine ID bewahrt:

  ```markdown
  ---
  id: 8p3n5v2w6h
  title: Network plan
  next_block: 6
  ---

  <!-- block b1 -->
  ## Switches

  Two of them, in the tower.

  <!-- block b3 -->
  ::embed{ref="8p3n5v2w6h#b1"}
  ```

  Die Marke ist ein HTML-Kommentar in einer eigenen Zeile, sodass jeder Markdown-Betrachter und UnderDoc selbst sie
  auslassen. Ein Block wird so geschrieben, wie er ist, Direktiven wie `::embed{…}` und die Marken von Teilen
  (`<!-- part t2 -->`, [parts.md](parts.de.md)) eingeschlossen; nur Leerzeilen an seinem Anfang und Ende entfallen, da
  sie in Markdown nichts bedeuten und die Datei eine zwischen Blöcken braucht. `next_block` wird nur geschrieben, wenn
  ein Block am Ende gelöscht wurde, damit seine ID nach einem Import nicht wieder vergeben wird. Ein zentriert oder
  rechts ausgerichteter Block (ADR-16) sagt das in seiner Marke, `<!-- block b3 align=center -->`, und ein Import
  richtet ihn wieder so aus; die Ausrichtung gehört nicht zu seinem Markdown.

- **Namen** von Dateien und Verzeichnissen sind nur Etiketten; die `id` in der Datei ist die Identität. Ein Name ist der
  Titel, in dem die Zeichen, die Linux oder Windows ablehnen, durch `_` ersetzt sind, ohne führenden Punkt und ohne
  Punkt oder Leerzeichen am Ende, nie ein Gerätename von Windows wie `CON`, höchstens 80 Zeichen lang und in seinem
  Verzeichnis ohne Rücksicht auf Groß- und Kleinschreibung eindeutig: Ein zweiter „Plan“ wird zu „Plan (2)“. Eine
  Seite und das Verzeichnis ihrer Kinder teilen einen Namen.
- **Private Notizen** sieht in der Weboberfläche nur ihre Besitzerin oder ihr Besitzer (ADR-20), auch Administratoren
  nicht. Die Kommandozeile läuft auf dem Server, wo, wer sie ausführt, die Datenbank ohnehin lesen kann; ein
  vollständiger Export nimmt deshalb die privaten Notizen jedes Kontos nach `private/<login>/`, damit eine Sicherung
  ganz bleibt. Schütze dieses Verzeichnis wie die Datenbank. Das Zip der Weboberfläche enthält nur, was die
  betrachtende Person sieht, und das sind nie die privaten Notizen anderer.
- **Besitz und Gruppen** (T-75) gehen nur in den Export der Kommandozeile, der alles sichert: Jede Sammlung sagt
  `owner: <login>`, und ein Ordner oder eine Seite, deren Besitzer nicht der des Behälters ist, sagt das ebenfalls. Die
  Datei `.underdoc-groups.yaml` oben enthält jede lokale Gruppe mit Beschreibung, den Gruppen, in denen sie liegt, ihren
  Admins und Mitgliedern nach Anmeldename und dem Zeitpunkt ihrer Archivierung, und jede aus der Anmeldung übernommene
  Gruppe, die in einer lokalen liegt, nur mit diesen Gruppen (`synced: true`; wer darin ist, sagt die Anmeldung). Ein
  Eintrag von `rights` für eine solche Gruppe sagt `synced: true`, damit er nie auf einer lokalen Gruppe gleichen
  Namens landet. Das Zip der Weboberfläche nennt weder Besitzer noch Gruppe.

  ```yaml
  format: 1
  groups:
      - name: All
        description: Everyone of the team
      - name: Ops
        parents: [All, Sales]
        admins: [carl]
        members: [bob]
      - name: Old
        members: [bob]
        archived: "2026-12-01T09:30:00Z"
      - name: Sales
        synced: true
        parents: [All]
  ```

- **Die Geschichte** (T-109) geht nur in den Export der Kommandozeile, und immer zusammen damit, wann jedes Konto zu
  lesen begann: `.underdoc-history.json` in jeder Sammlung enthält jede Version der Blöcke ihrer Seiten nach der ID der
  Seite, die älteste zuerst (Text, oder `null`, wo der Block herausgenommen wurde, das Konto nach Anmeldename, die
  Autorin oder der Autor, wo sie von woanders kam, die Zeit, woher eine Kopie kam), `.underdoc-readers.json` oben die
  Horizonte der Konten (T-67: Anmeldename, Objekt, `since`, `null` für die ganze Geschichte). Eine Wiederherstellung
  nimmt beides oder lehnt die Sicherung ab, sodass niemand danach mehr von der Geschichte sieht als davor. Eine Version,
  die ein Agent geschrieben hat, trägt `"agent": true` und bleibt nach der Wiederherstellung markiert (ADR-33, Migration
  077): Wer eine Version schreibt, darf sie markieren, nie entmarkieren, ein Agent schreibt also weiterhin nichts
  Unmarkiertes. Eine Änderung eines Agenten, die noch niemand geprüft hat (T-20), reist als `"open"` auf der Version
  mit, die ihr Kopf ist: `base` ist die Stelle der Version davor in der Liste der Seite (`null`, wo der Agent den Block
  angelegt hat), die Blöcke um einen gelöschten, wann, die Marke des engeren Lesens (T-38) und, bei einer Kopie, für
  wen der Agent gearbeitet hat, nach Anmeldename (T-110). Die Wiederherstellung gibt Basis und Kopf die Nummern, die die
  Versionen hier bekommen, sodass die Prüfung denselben Text davor und jetzt zeigt und das Zurücknehmen den Text der
  Person bringt (T-122); für wen ein Agent gearbeitet hat, dessen Konto nicht hier ist, wird als importiert genannt.
  Ein Kopf, dessen Text nicht zurückkommen kann, oder eine Basis, die keine ältere Version desselben Blocks ist, behält
  den Hinweis am neuesten Text des Blocks gegenüber dem Text davor, und die Wiederherstellung nennt ihn: Ein Hinweis
  geht nie verloren. Das Zip der Weboberfläche trägt keines von beidem.
- **Die Abonnements des Moduls News** (T-120, ADR-40) gehen nur in den Export der Kommandozeile:
  `.underdoc-feeds.json` oben enthält für jedes den Anmeldenamen der Person, die Adresse, den Titel, den sie vergeben
  hat, was der Feed über sich selbst sagte, und seine Einträge als Text, jeweils mit dem Vermerk, ob diese Person ihn
  gelesen hat. Eine Wiederherstellung gibt jedes Abonnement dem Konto mit seinem Anmeldenamen (gefunden wie alle
  Personen, siehe unten) mit seinen Einträgen und dem Gelesenen und holt es sofort neu; das einer Person, die nicht
  gefunden wird, bleibt draußen und wird mit seiner Adresse ohne Abfrageteil genannt, und eine Adresse oder ein Link,
  der kein gewöhnlicher `http`- oder `https`-Link ist, kommt nicht herein.
- Was im Papierkorb liegt, wird nicht exportiert. Das Zip der Weboberfläche ist der aktuelle Stand, ohne Versionen.
- **Objekte von Modulen** ([modules.md](modules.de.md#objekte-von-modulen-in-exporten), ADR-38) gehen mit Art, Titel,
  Beschreibung, Schlagwörtern und Rechten in die Sicherung, auch während ihr Modul aus ist; `underdoc import` bringt
  sie zurück, wo das Programm die Art kennt, und hält mit Namen und Art des Objekts an, wo es sie nicht kennt. Das Zip
  der Weboberfläche lässt sie aus und nennt sie in `.left-out.txt`; der Export in ein Wiki nennt sie in seinen
  Warnungen.
- **Passwörter im Text gehen nie hinaus** ([secrets.md](secrets.de.md), ADR-7): Eine Seite behält ihre Verweise
  `::secret{id="…"}`, und kein Wert wird geschrieben. Importiert zeigt ein Verweis „hier nicht verfügbar“, da ein
  Geheimnis zu seiner Seite in der Datenbank gehört, in der es angelegt wurde.

## Import

- Das Verzeichnis wird zu einer neuen Sammlung ganz oben, mit dem auf der Kommandozeile angegebenen Titel, im Besitz
  des mit `--owner` angegebenen Kontos (es muss sich einmal angemeldet haben). Seine `.underdoc.yaml`, falls vorhanden,
  gibt Beschreibung, Zugriffsstufe, Reihenfolge und, wo sie es sagt, die Privatheit: Importierte private Notizen bleiben
  für ihre neue Besitzerin oder ihren neuen Besitzer privat.
- **Rechte** (T-15): Jeder Eintrag von `rights` kommt auf das Objekt, an dem er steht, seine Person nach Anmeldename und
  seine Gruppe nach Name gefunden (die lokale Gruppe, sonst eine aus der Anmeldung übernommene; keine wird angelegt).
  Ein Eintrag, dessen Inhaber nicht hier ist, ein Erlaubnis-Eintrag für Agenten, eine Aktion, die es nicht gibt, oder
  ein Eintrag auf etwas Privatem bleibt draußen, und der Befehl nennt jeden (`rights: …`): Hier hat ihn niemand, also
  bekommt niemand mehr, als der Export sagt. Die Dateien von `underdoc export` tragen dieselben `rights` je Ordner und
  Datei in `files.yaml`.
- **Das Archiv** (T-34): Ein archivierter Raum wird mit `archived: true` in seiner `.underdoc.yaml` exportiert und beim
  Import wieder archiviert ([rights.md](rights.de.md#archivierte-räume)); `underdoc import --archived`
  archiviert den neuen Raum, gleichgültig, was das Verzeichnis sagt. Nur die Spitze eines Imports wird archiviert, nie
  ein Ordner darunter.
- **Geprüfte Orte** (T-35, T-122): Eine geprüfte Sammlung oder ein geprüfter Ordner wird mit `reviewed: true` in seiner
  `.underdoc.yaml` exportiert, vom Zip der Weboberfläche wie von der Kommandozeile, und ein Teilbaum, der in einem
  geprüften Ort liegt, hat es an seiner Spitze, sodass der Ort dort, wo er hereinkommt, geprüft bleibt. Ein Import
  schaltet es zuletzt ein, wenn alles drin ist, sodass nichts, was er schreibt, als Vorschlag wartet; kein Agent
  importiert. Die Vorschläge der Agenten gehen nur in den Export der Kommandozeile (`.underdoc-proposals.json`, neben
  der Geschichte): jeder mit der Stelle der Version, auf der er gemacht wurde, die die Wiederherstellung in die Version
  verwandelt, die es dort ist, sodass ein Vorschlag genau dort veraltet ist, wo er es war, und seine Annahme seinen Text
  schreibt; einer, dessen Version nicht in der Geschichte ist, kommt veraltet zurück und wird genannt, seine Annahme
  also abgelehnt. Links darin und die Stelle einer Verschiebung folgen den neuen IDs. Jeder andere Export nennt die
  Vorschläge, die er auslässt, nur denen, die sie sehen dürfen, und der Export eines Wikis nennt einen geprüften Ort,
  den ein Wiki nicht fassen kann. Die Zugriffsstufe `members` (die Voreinstellung Members) wird wie die anderen gelesen.
- Verzeichnisse werden Ordner, oder Sammlungen, wenn ihre `.underdoc.yaml` das sagt. Ein Verzeichnis neben einer Seite
  gleichen Namens, ohne eigene Art, enthält die Kinder dieser Seite. Einträge, die mit einem Punkt beginnen,
  symbolische Links und alles, was keine gewöhnliche Datei ist, bleiben draußen. Dateien, die kein Markdown sind, werden
  in den Warnungen genannt und vorerst ausgelassen: Dateien, die Dateien sind, kommen mit dem Inhaltsspeicher.
- **IDs:** Ein Objekt behält seine ID, wo sie die Form von ADR-18 hat und in der Datenbank noch nichts sie trägt, den
  Papierkorb eingeschlossen; sonst bekommt es eine neue, und der Import nennt jede. Nichts Vorhandenes wird je geändert.
  Ein Export, in eine leere Datenbank importiert, kommt also mit jeder ID zurück, und in dieselbe Datenbank noch einmal
  importiert wird er eine Kopie. IDs der Ordnerquelle wie `network-plan` haben diese Form nicht und bekommen neue.
- **Links folgen den Seiten** (2026-11-09): Ein relativer Link auf eine Markdown-Datei des Baums und ein Link
  `[[Seite]]` nach ID, Pfad, Dateiname oder Titel werden zu einem Link `/o/<id>` auf die Seite, die daraus wurde, mit
  ihrem Anker; Links `/o/<id>` und Einbettungen von Objekten des Baums, die eine neue ID bekamen, folgen ihr ebenfalls,
  auch das eingefügte `:embed` eines Teils. Ein Link, der nichts findet, und alles in eingezäuntem Code bleiben wie
  geschrieben, und die Liste der Probleme nennt sie. **Anker von Überschriften** (T-57): Ein Link auf eine Überschrift
  über den Anker, den GitHub ihr gibt (`plan.md#switches--cables`, auch `[[plan#switches--cables]]` und `(#last-words)`
  innerhalb der Seite), bekommt den Anker dieser Überschrift in UnderDoc (`#h-switches-cables`), gezählt, wie GitHub
  Überschriften gleichen Textes zählt (`-1`, `-2`), die als Titel ausgelassene Überschrift der Ebene 1 mitgezählt; ein
  Anker von UnderDoc bleibt, und einer, der keine Überschrift nennt, bleibt wie geschrieben. Ein Link auf jenen Titel,
  der in UnderDoc keine Überschrift ist, verlinkt die Seite ohne Anker, und einer innerhalb der Seite bleibt wie
  geschrieben (T-22a). Eine Seite aus dem eigenen Export von UnderDoc behält ihre Links innerhalb der Seite, wie sie
  sind.
- **Blöcke:** Die Marken geben die Blöcke und ihre IDs. Eine ID bleibt, wo sie gültig und auf derselben Seite noch nicht
  benutzt ist; jeder andere Block bekommt die nächste Nummer nach der höchsten, und der nächste Block der Seite danach
  kommt noch später, nie vor `next_block`. Eine Marke innerhalb von eingezäuntem Code ist Text. Eine Seite ohne Marken
  wird vor jeder Überschrift der Ebenen 1 bis 3 außerhalb von eingezäuntem Code geteilt, und eine erste Überschrift der
  Ebene 1, die nur den Titel wiederholt, entfällt, da die Seite ihren Titel zeigt. Ein Block mit mehr als 100000 Zeichen
  wird geschnitten, wo möglich an Leerzeilen.
- Der Titel einer Seite ist ihr `title`, sonst ihre erste Überschrift der Ebene 1, sonst ihr Dateiname. Schlagwörter
  kommen aus `tags` im Kopfbereich oder in der `.underdoc.yaml`, als Liste oder als Zeile mit Kommas, und werden so
  behalten, wie die Datenbank sie hält; Schlagwörter, die sie nicht halten kann, werden in den Warnungen genannt und
  ausgelassen. Der Export schreibt sie ebenso (2026-11-09).
- Der ganze Import ist eine Transaktion: Er kommt ganz herein oder gar nicht. Der Import einer Sammlung gibt alles dem
  Konto von `--owner`, gleichgültig, welche Besitzer die Dateien nennen.

## Ein Zip mit Markdown-Ordnern

„Markdown oder HTML importieren …“ im Menü einer Sammlung, eines Ordners oder einer Seite, oder auf der
Kommandozeile, legt an dieser Stelle einen neuen Ordner mit Seiten an (T-111), für Dokumentation, die von außen kommt.
Er liest das Zip, wie der obige Import ein Verzeichnis liest, Links zwischen den Seiten eingeschlossen.

```
underdoc import [--tenant <id>] --into <object> [--plain] --owner <login> <zip> [<title>]
POST /api/objects/{id}/import-zip      form fields file (the zip), title, plain
```

- **Wer:** eine Person, die an der Stelle anlegen darf; ein Agent importiert nichts. Auf der Kommandozeile muss das
  Konto von `--owner` dort anlegen dürfen, und ihm gehört, was hereinkommt.
- **Der Ordner:** Ein Zip, dessen Seiten alle in einem Ordner liegen, ist dieser Ordner und nimmt seinen Namen; sonst
  kommt der Titel aus dem Formular oder aus dem Namen der Datei. So kommt das Zip
  [eines Markdown-Exports](#ein-ordner-als-reines-markdown) zurück, wie es war, mit den Bildern neben seinem Ordner.
  Sammlungen im Zip werden Ordner.
- **Rechte:** Alles erbt die Rechte der Stelle. Nichts aus dem Zip zählt: Rechte, `access`, Privatheit, Besitzer, IDs,
  Prüfungen und Aufzeichnungen einer Quelle bleiben draußen. Ein Link über eine ID, die das Zip mitbringt, folgt der
  Seite zu ihrer neuen ID.
- **Bilder:** Ein Bild, das eine Seite über eine relative Adresse innerhalb des Zips zeigt (PNG, JPEG, GIF, WebP, AVIF
  oder SVG, nach seinem Inhalt), wird ein Anhang dieser Seite. Sie zählen wie jeder Upload auf die Kontingente. Eine
  Instanz ohne das Modul Dateien nimmt kein Zip mit Bildern. Andere Dateien werden in der Antwort genannt und
  ausgelassen. Ein Bild darf direkt, über einen Verweis (`![a][1]`, die Definition irgendwo auf der Seite) oder per HTML
  (`<img>`) genannt sein; die letzten beiden kommen als direkte Bilder herein, weil jeder Block für sich gezeichnet wird
  und rohes HTML nicht angezeigt wird. Ein `<img>` in einem längeren HTML-Block bleibt unsichtbar, wie dieser Block.
- **Text:** Ein als Text getipptes Passwort hält den Import an, wie im Editor; die Dateien werden genannt, nie die
  Werte, und die Person kann sagen, dass keiner davon ein Passwort ist (`plain`). Auch ein Text, den eine Schreibregel
  blockiert, hält ihn an. Dann wird nichts importiert.
- **Grenzen:** der Upload höchstens 100 MiB; entpackt höchstens 200 MiB, 5000 Einträge und 16 Ordner tief. Ein Name,
  der aus seinem Ordner herausführt, ein symbolischer Link, ein Name doppelt oder eine Größe, die das Zip nicht
  wahrheitsgemäß angibt, lehnt das ganze Zip ab.

### HTML-Seiten

Ein Zip darf neben oder statt Markdown-Dateien HTML-Dateien (`.html`, `.htm`) enthalten: Jede wird eine Seite (T-208).
Eine HTML-Datei allein, im selben Dialog, wird eine Seite unter der Stelle:

```
POST /api/objects/{id}/import-html     form fields file (the HTML file, at most 8 MiB), title, plain
```

- **Was bleibt:** Überschriften, Absätze, Zeilenumbrüche, fetter, kursiver, durchgestrichener und Code-Text, Listen
  (verschachtelt und ab ihrem Start nummeriert), Tabellen (die erste Zeile ist der Kopf, auf eine Zelle über mehrere
  Spalten folgen leere), Zitate, vorformatierter Code, Trennlinien, Links und Bilder. Die Seite wird vor jeder
  Überschrift der Ebene 1 bis 3 in Blöcke geteilt, wie eine Markdown-Datei ohne Marker. Ihr Titel ist der `<title>`,
  sonst ihre erste Überschrift der Ebene 1, sonst der Name der Datei. Die Kodierung wird gefunden, wie ein Browser sie
  findet (Byte-Order-Mark, `<meta charset>`), sonst UTF-8.
- **Was geht:** jedes Attribut außer der Adresse eines Links oder Bilds und dem Text eines Bilds (also kein `style`,
  kein `onclick` oder `onerror`), und samt Inhalt: `script`, `style`, `template`, `noscript`, Frames, `object`,
  `embed`, `svg`, `math`, `canvas`, Audio und Video, Formularfelder und der Kopf. Jedes andere Element gibt seinen Text.
- **Adressen:** Ein Link bleibt nur zu `http`, `https`, `mailto`, `tel`, einer relativen Adresse oder einer
  Überschrift; jede andere (`javascript:`, `vbscript:`, `data:`, `file:` …, auch mit Tabs, Entitäten oder in
  Großbuchstaben geschrieben) lässt nur ihren Text. Ein relativer Link zu einer anderen Seite des Zips führt zu ihr. Ein
  Bild des Zips über eine relative Adresse wird ein Anhang, wie bei Markdown. **Nichts wird von anderswo geladen:** Ein
  Bild einer anderen Website wird ein Link dorthin, ein Bild in der Datei selbst (`data:`) und eines jeder anderen Art
  geben nur ihren Text. Eine HTML-Datei allein bringt keine Bilder mit, daher geben auch ihre relativen Bilder nur ihren
  Text. Die Antwort nennt, was ausgelassen wurde.
- **Text bleibt Text:** Was die Datei als Text zeigt, kommt maskiert herein, wird also kein Markdown, kein Tag, kein
  Link zu einer Seite, keine Einbettung, kein Passwort und kein Blockmarker. Eine Zeile vorformatierten Codes, die eine
  andere Seite einbetten würde, bekommt einen unsichtbaren Wortverbinder. Ein als Text getipptes Passwort hält den
  Import an wie bei Markdown (`plain`).
- Der Import eines Verzeichnisses (`underdoc import` eines Ordners) liest wie bisher nur Markdown.

## Eine ganze Sicherung

`underdoc import --backup --owner <login> <dir>` bringt zurück, was `underdoc export <dir>` geschrieben hat (T-75), in
dieser Reihenfolge:

1. Die Gruppen aus `.underdoc-groups.yaml`, jede Sammlung in der Reihenfolge der obersten `.underdoc.yaml`, die privaten
   Notizen unter `private/<login>/` und die Abonnements aus `.underdoc-feeds.json`, alles in einer Transaktion. Jede
   Sammlung und jedes Objekt gehört dem Besitzer, den es nennt.
2. Die Dateien unter `files/` ([files.md](files.de.md#sicherung)), mit `UNDERDOC_STORE_DIR`. Eine Sicherung mit
   `files/` wird abgelehnt, bevor sich etwas ändert, wenn es keinen Speicher gibt. Eine Seite, die in Schritt 1 eine
   neue ID bekam, wie bei einer Wiederherstellung neben dem Bestand, bekommt ihre Anhänge dort, und die Adressen ihrer
   Bilder nennen sie (T-177).

- **Personen** werden einmal gefunden, auf dieselbe Weise für Besitzer, Gruppen, private Notizen, Versionen und
  Horizonte: über die dauerhafte ID des Gates, die `.underdoc-accounts.json` nennt (ADR-35), und nur, wo dieses Konto
  hier denselben Anmeldenamen hat; sonst, bei einem lokalen Konto, über einen Anmeldenamen, den hier genau ein Konto
  hat. Ihre Konten müssen vorher da sein, wie bei jedem Import (einmal angemeldet oder mit `underdoc account add`
  angelegt). Ein Anmeldename, der hier zwei Konten nennt (Konten des Gates dürfen sich einen teilen) oder zwei in der
  Sicherung, nennt keines, und eine ID, deren Konto hier einen anderen Anmeldenamen hat, gibt ihm nichts; der Befehl
  nennt jede. Was zu einem nicht gefundenen Konto gehört, gehört dem Konto von `--owner`, der genau ein Konto nennen
  muss; die privaten Notizen eines solchen Kontos bleiben draußen und werden genannt, nie einem anderen gegeben. Ein
  Admin oder Mitglied einer Gruppe, das nicht gefunden wird, bleibt draußen und wird genannt.
- **Gruppen** kommen zurück, wie sie waren: eine Gruppe in jede Gruppe, in der sie lag, ihre Admins nur als Admins (ein
  Admin ist kein Mitglied, wenn die Datei es nicht sagt, Review M9), ihr Archiv zu seinem Zeitpunkt. Eine archivierte
  Gruppe wird am Ende archiviert, nach den Einträgen der Rechte, sodass ihre Verbote weiter gelten und keiner ihrer
  Einträge verloren geht. Eine lokale Gruppe gleichen Namens, die schon hier ist, bleibt, wie sie ist, und der Befehl
  nennt sie. Eine Gruppe kommt nur in eine Gruppe, die die Wiederherstellung selbst angelegt hat: nie in eine, die schon
  hier war, auch wenn die Sicherung sie ebenfalls nennt, weil ihre Mitglieder läsen, was diese Gruppe liest; der Befehl
  nennt sie, und ein Administrator setzt sie dorthin. Eine Gruppe der Anmeldung wird nie angelegt: Sie kommt in die
  Gruppen, die die Wiederherstellung angelegt hat, wo die Anmeldung sie schon gebracht hat, und der Befehl nennt sie, wo
  nicht.
- Ein Verzeichnis oben, das die Reihenfolge der `.underdoc.yaml` nicht nennt, ist keine Sammlung der Sicherung: Es
  bleibt draußen und wird genannt.
- Private Notizen, die ein Konto bei seiner ersten Anmeldung bekam, bleiben, wie sie sind; die der Sicherung kommen
  daneben, und der Befehl nennt das.
- **Die Geschichte** kommt mit den Seiten zurück: jede Version unter dem Konto, das sie geschrieben hat, wo es hier ist
  (sonst unter dem Besitzer der Seite, mit dem Anmeldenamen der schreibenden Person als Autor angezeigt, damit ihr Text
  weiterhin nicht der des Besitzers ist), zu ihrer Zeit, mit den Links darin, die den Objekten mit neuer ID folgen, und
  ohne eigene Version der Wiederherstellung, wo die Geschichte mit dem heutigen Text endet. Wer wann ein Objekt zu lesen
  begann, kommt für die gefundenen Konten zurück (T-67); jedes andere Konto hier liest die wiederhergestellten Objekte
  ab der Wiederherstellung, sodass niemand mehr von der Geschichte liest als vorher.
- Alles andere ist wie beim Import einer Sammlung: IDs bleiben, wo sie frei sind, Einträge, deren Inhaber nicht hier
  ist, bleiben draußen und werden genannt (`rights: …`).
- Der Export warnt bei einem Block, der nicht genau zurückkäme, zum Beispiel einem, der eine Zeile wie eine Marke oder
  einen Codezaun enthält, den er nie schließt.

## Tabellen hinein und hinaus, eine Seite als PDF

Datenaustausch, je eine Tabelle oder Seite (ADR-37, T-14). Ein Export trägt nur Werte: keine Person, Gruppe, Rolle oder
kein Recht, keinen Kommentar, kein ausgeblendetes Blatt, keine ausgeblendete Zeile oder Spalte, keine Formel; er
enthält, was die lesende Person lesen darf, erzeugt vom selben Code, der die Tabelle zeigt.

Im Arbeitsbereich:

- **Unter jeder Tabelle einer Seite** stehen ihre Downloads: **CSV**, **XLSX** und **ODS**. Eine Tabelle eines
  eingebetteten Teils oder Blocks gehört zu einer anderen Seite und hat hier keine; automatische Tabellen (Felder,
  Netzpläne) haben ebenfalls keine.
- **Unter einer eingebetteten Tabelle einer Tabellendatei** (`::embed{ref="<file>#x3"}`, [tables.md](tables.de.md))
  stehen dieselben Downloads: die Tabelle, wie sie in der aktuellen Version der Datei steht, alle ihre sichtbaren Zeilen
  (nicht nur die Zeilen, die die Seite zeigt), für alle, die die Datei lesen; ein Download wird als Öffnen der Datei
  protokolliert. Eine Tabelle, die sich nicht mehr zeigt, hat keine.
- **Eine Tabellendatei** in ihrer Tabellenansicht lädt den markierten Bereich oder das Blatt als **CSV**, **XLSX** oder
  **ODS** herunter.
- **Tabelle importieren…** im Menü einer Sammlung, eines Ordners oder einer Seite (Rechtsklick) fragt nach einer Datei
  und einem Titel und legt darunter die neue Seite an. Zellen, die wie Passwörter aussehen, werden nach Blatt, Zeile und
  Spalte genannt, nie nach Wert, nach der Regel, die der Editor für eine Tabelle hat (T-84): eine Zelle unter einem Kopf
  wie Password, eine Zelle nach einer Zelle wie Password oder `label: value` innerhalb einer Zelle; die erste Zeile
  enthält die Köpfe und zählt nur in einer Tabelle mit zwei Spalten, deren erster Kopf ein Passwort nennt
  (`Password | hunter2`), als Werte, und führt dann auch ihre Spalte an. Der Dialog fragt wie der Editor: **Als
  Passwort behalten** macht jeden Wert zu einem Passwort der neuen Seite, **Es ist kein Passwort** nimmt sie als Text.
  Vor der Antwort wird nichts importiert.
- **Kopieren nach …** im Menü einer Seite, eines Ordners oder einer Sammlung (Rechtsklick, auf dem Handy langes Drücken) kopiert
  sie mit allem darunter an einen anderen Ort, wie ein Ziehen mit gehaltenem Strg (T-214). Eine Suche über die Orte
  öffnet sich, jeder mit seinem Pfad: jede Sammlung, jeder Ordner und jede Seite, die du ändern darfst, nie der Eintrag
  selbst oder etwas darunter; eine Sammlung, die in etwas liegt, kann auch an die oberste Ebene des Arbeitsbereichs, wo
  du dort eine anlegen darfst. Die Kopie landet am Ende des neuen Orts und trägt „(copy)“. Kopiert wird nur, was du
  lesen darfst; auch ein Eintrag, den du nur liest, lässt sich kopieren.
- **Als PDF speichern** im Menü einer Seite, nur wo das Office-Modul druckt; ohne es fehlt der Eintrag, und der Browser
  druckt.
- **Mit seinen Seiten als PDF speichern** im Menü einer Sammlung oder eines Ordners, ebenfalls nur mit dem Office-Modul
  (T-209): ein PDF davon und von allem darunter in der Reihenfolge des Baums, jede Seite auf einem eigenen Blatt, wie
  ihr eigenes PDF sie zeigt. Es enthält nur, was die speichernde Person lesen darf; eine Seite, die sie nicht lesen
  darf, fehlt und wird nicht genannt. Linien, Abstände und Objekte von Modulen bleiben draußen; über 16 MiB HTML ist
  die Antwort 413, dann einen Ordner darunter speichern.

| Aufruf | Was er tut |
|---|---|
| `GET /api/pages/{id}/blocks/{block}/table?format=&n=` | eine Tabelle eines Blocks als `csv` (Vorgabe), `xlsx` oder `ods`: eine Datentabelle ([data-pages.md](data-pages.de.md)) mit den Zeilen, die die lesende Person lesen darf, höchstens 50.000; oder die `n`-te Markdown-Tabelle des Blocks (ab 0), ihre Zellen als Text |
| `GET /api/files/{id}/sheets/export?sheet=&range=&format=` | ein Bereich eines Blatts einer Tabellendatei ([tables.md](tables.de.md)), nur die sichtbaren Zellen, Zahlenformate in XLSX erhalten |
| `GET /api/files/{id}/tables/{table}/export?format=` | eine Tabelle einer Tabellendatei nach ihrer ID (`x3`, [tables.md](tables.de.md)), wo sie in der aktuellen Version steht; 409 mit der Begründung, wenn sie sich nicht mehr zeigt |
| `GET /api/pages/{id}/pdf` | die Seite als PDF, wie ihre lesende Person sie sieht, erzeugt vom Office-Modul (Chromium von Gotenberg); 404 ohne das Modul, dann druckt der Browser |
| `GET /api/objects/{id}/pdf` | eine Sammlung, ein Ordner oder eine Seite mit allem darunter als ein PDF in der Reihenfolge des Baums, wie die lesende Person es sieht (T-209); 404 ohne das Modul, 413, wenn es zu groß ist |
| `POST /api/objects/{id}/import-table` | eine CSV-, TSV-, XLSX-, XLSM- oder ODS-Datei (Formularfeld `file`, höchstens 20 MiB; `title`, `keep`, `plain`) wird eine neue Seite unter der Sammlung, dem Ordner oder der Seite |

- **Ein Passwort** einer Seite (ADR-7) geht nie hinaus: Eine Zelle, die eines enthält, wird als `(password)`
  geschrieben, und das PDF zeigt dasselbe Kennzeichen wie die Seite, nie den Wert. Ein eingebetteter Teil erscheint als
  der Text, den seine lesende Person davon lesen darf, oder mit den Worten, die sagen, warum nicht.
- **CSV** wird entschärft wie jedes CSV von UnderDoc ([tables.md](tables.de.md#csv-ohne-formeln)). XLSX und ODS
  schreiben jeden Text als Text, sodass ein Text, der mit `=` beginnt, dort nie eine Formel ist. ODS schreibt eine Zahl
  mit dem Zahlenstil ihres Formats (T-82), sie bleibt also in LibreOffice eine Zahl; ein Format, das OpenDocument nicht
  so halten kann, wie UnderDoc es zeigt (eine Bedingung, `?` oder Literale zwischen den Ziffern, ein Datum vor dem
  1. März 1900), wird als der Text geschrieben, den es zeigt
  ([gridport, Writing](https://github.com/Ollornog/gridport#writing)).
- **Das PDF** ist ein HTML-Dokument aus den gezeichneten Blöcken, das nichts außerhalb seiner selbst nennt: Skripte,
  Frames, Stile, Links zu Stylesheets und Bilder werden entfernt (ein Bild erscheint als sein Alternativtext), und eine
  Content Security Policy verbietet, irgendetwas zu laden. Gotenberg läuft ohne JavaScript, und Chromium darf nur lokale
  Dateien lesen (`deploy/compose.yml`); wer einen eigenen Gotenberg betreibt, behält diese Schalter. Im Browser
  gezeichnete Diagramme erscheinen darin nicht.
- **Eingefrorene Daten** (T-210): Was die Seite beim Drucken für ihre lesende Person berechnet, eine Datentabelle, ein
  eingebetteter Block oder ein eingebetteter Wert, wird ins PDF eingefroren. Jeder Block, der so etwas enthält, beginnt
  mit „Eingefrorene Daten, Stand TAG: …“ und nennt es, und das Ende des PDF listet alles mit dem Tag (UTC) auf, wie es
  der Markdown-Export tut. Was die Person nicht lesen darf, erscheint wie auf der Seite als nicht auffindbar und wird
  nicht als eingefroren genannt.
- **Der Import** braucht das Recht, an der Stelle anzulegen, das er vor der Datei liest. Jedes sichtbare Blatt wird eine
  Überschrift (bei mehr als einem Blatt) und eine Markdown-Tabelle, die erste Zeile der Kopf, die Zellen, wie sie sich
  in der Sprache der lesenden Person zeigen, jedes Markdown-Zeichen maskiert, sodass nichts aus der Datei zum Link, zur
  Einbettung, zum Passwortverweis oder zu HTML wird. Die Seite erbt die Rechte ihrer Stelle; nichts aus der Datei setzt
  ein Recht. Ein Blatt, dessen Tabelle nicht in einen Block passt (100.000 Zeichen), wird abgelehnt: Behalte die Datei
  und zeige sie als Datentabelle. Eine Zelle, die wie ein als Text getipptes Passwort aussieht (T-49), für sich oder
  unter ihrem Kopf als `head: value`, hält den Import mit Blatt, Zeile und Spalte an (422, nie der Wert), bis das
  Formular `keep=1` oder `plain=1` sagt. `keep=1` macht jeden solchen Wert in derselben Transaktion wie die Seite zu
  einem Passwort der neuen Seite (ADR-7), sodass keine Version ihres Textes ihn je enthält; der Rest der Zelle bleibt
  Text, und ohne den geheimen Schlüssel der Instanz antwortet er mit 503 und importiert nichts. `plain=1` nimmt die
  Werte als Text. Der Import nimmt nur eine Datei aus der Anfrage, nie eine aus dem Speicher: Eine Seite könnte von mehr
  Menschen gelesen werden als die Datei.

## Ein Git-Markdown-Wiki

Ein Team, das sein Wiki als Markdown-Dateien in Git führt, zieht um und wieder aus, ohne etwas zu verlieren (T-28). Ein
solches Wiki hat ein Repository je Raum, Seiten mit flachem Kopfbereich, einen Titel als erste Überschrift, Links
zwischen Dateien und Links über Räume hinweg mit dem Namen des Raums davor (`team:Wiki/x.md`, `abt:<code>:Wiki/x.md`).

```bash
underdoc import --wiki --owner anna ./wiki                        # the spaces underdoc-wiki.yaml names
underdoc import --wiki --ref team --owner anna ./team "Team"      # one repository as one space
underdoc import --wiki --dry-run --owner anna ./wiki              # what the import would do, nothing changes
underdoc import --wiki --compare ./wiki                           # what this instance holds of it, against the wiki
underdoc export --wiki ./out                                      # every space that came from a wiki, as it was
underdoc export --wiki --history --as anna ./out                  # with the versions as Git commits, as anna may read
```

- **Einmal je Datenbank** (T-189): Ein Import legt nur neue Räume an, ein zweiter Lauf würde also jeden Raum doppelt
  anlegen. Ein Raum des Wikis, dessen `ref` hier schon ein Raum hat, der aus einem Wiki kam und nicht im Papierkorb
  liegt, hält den Import und seinen Probelauf an, bevor sich etwas ändert, mit den Räumen, die er gefunden hat. Ein
  Umzug wird auf einer frischen Datenbank geprobt: importieren, dann
  [vergleichen](#einen-import-mit-seiner-quelle-vergleichen). Ein Repository ohne `--ref` hat keinen Namen, unter dem es
  zu finden wäre.
- **Mit Zeiten:** Import und Probelauf enden mit der Zeit, die sie insgesamt und je Schritt brauchten (Wiki lesen,
  Inhaltsspeicher, Datenbank), damit sich ein Umzug danach planen lässt.

- **Ein Probelauf** (`--dry-run`, T-22a) führt den ganzen Import mit jeder Prüfung in einer Transaktion aus und nimmt
  sie zurück: Er nennt die Räume, die er anlegen würde, die Links und Einbettungen, die brechen würden (eine Seite, eine
  Datei des Speichers, ein Teil oder eine Überschrift, die nicht da ist, ein `id:`, das mehrere Seiten verwenden), die
  Einträge der Rechte und Gruppen, die er auslassen würde, die übrigen Warnungen, und zählt Objekte, Räume, Gruppen,
  Dateien und gesperrte Konten. Nichts ändert sich: Weder Raum noch Gruppe noch Sperre bleibt, und keine Datei geht in
  den Inhaltsspeicher, den er nicht braucht. Was den Import scheitern ließe (ein Besitzer, der nicht hier ist, ein
  Kontingent), lässt den Probelauf mit derselben Begründung scheitern. Der Import selbst ändert nie, was da ist, mehr
  als das tut er also nicht.
- **Die Git-Geschichte** (T-109) jedes Repositorys kommt als Versionen seiner Seiten mit, gelesen aus seinem `.git`
  (ein eigenes Verzeichnis, nie ein Link, nichts darüber), ohne installiertes git. Der Import läuft die Commits von
  `HEAD` entlang der ersten Eltern ab: Jeder Stand einer Seite in einem Commit wird gelesen, wie die Seite heute gelesen
  wird, und in Blöcke geteilt, und seine Blöcke werden Stand für Stand den heutigen Blöcken zugeordnet, nach der längsten
  gemeinsamen Teilfolge über ihren Text, ihre Überschrift und eine Bearbeitung, die mindestens die Hälfte eines Textes
  behielt; die heutigen Blöcke behalten ihre IDs, ein Block der Vergangenheit, der heute nicht mehr da ist, bekommt eine
  Nummer nach der höchsten. Eine Seite folgt ihren Umbenennungen, wie git sie erkennt (eine Datei gelöscht und eine
  hinzugefügt im selben Commit, die mindestens die Hälfte ihres Textes behalten), und einer Verschiebung aus
  `.umzuege`, wo git keine sah; eine gelöschte Seite neben einer hinzugefügten ohne Bezug ist keine Umbenennung, die
  neue bringt nichts von ihr. **Eine Verschiebung überschreitet nie eine Grenze der Regeln für Pfade** (`paths:` in
  [den Rechten](#rechte-eines-wikis), `only` allen voran): Eine Seite, die unter einer anderen Regel herkam oder von
  unter einer Regel nach keiner, bringt ihre Geschichte erst ab diesem Umzug mit, und die Warnungen nennen den Commit
  und den alten Pfad. Ihre älteren Versionen würden ihrer heutigen Leserschaft zeigen, was die Regel an ihrem früheren
  Ort ihr vorenthielt. Eine Verschiebung innerhalb derselben Regel behält die ganze Geschichte. Eine gelöschte Seite
  bringt nichts. Höchstens die neuesten 2000 Stände einer Seite kommen mit, `--versions <n>` eine andere Zahl und
  `--versions 0` alle (T-189); die Warnungen nennen, wie viele ältere ausgelassen wurden, und wo einem Commit sein
  Elternteil fehlt (ein flacher Klon), dass die Geschichte dort endet. Was sich aus einem Repository nicht lesen lässt,
  hält den Import nie an: Ein Stand, dessen Inhalt fehlt (ein Teilklon), wird ausgelassen, ein kaputter Kopf oder Commit
  beendet die Geschichte dort, und ein Block, dessen alter Text kein Text in UTF-8 ist, bringt seine Geschichte nur bis
  zu diesem Stand mit, jeweils benannt. Ein Repository ohne `.git` hat keine Geschichte.
- **Wer geschrieben hat, bekommt kein Recht:** Jede Version gehört, wer importiert (`--owner`), mit dem Namen ihrer
  Autorin oder ihres Autors in Git daneben oder dem Namen, den die Zuordnung `authors` ihrer Mailadresse gibt
  ([unten](#rechte-eines-wikis)), angezeigt als „Name (imported)“, eine Zeile, höchstens 200 Zeichen, nie die
  Mailadresse. Nichts aus der Geschichte macht hier jemanden zu einer lesenden, schreibenden oder verfassenden Person,
  auch kein Konto gleichen Namens; ein Agent, der eine solche Seite liest, erfährt, dass der Text von anderen ist. Eine
  Version trägt die Zeit ihres Commits, nie später als der Import, sodass ein in die Zukunft datierter Commit für später
  hinzukommende Leser nicht sichtbar bleibt. Wer den Raum nach den Rechten des Wikis beim Import liest, liest seine
  ganze Geschichte; wer später lesen darf, liest sie von da an, wie der Mandant es festlegt (T-67). Die Texte der
  Versionen werden behalten, wie das Wiki sie schrieb, Links auf Dateien des Wikis eingeschlossen; nur im heutigen Text
  werden die Links in Links auf Objekte verwandelt. Der Probelauf zählt auch die Versionen. `export --wiki` schreibt den
  aktuellen Stand; die Geschichte geht mit `--history` hinaus (unten).
- **Die Geschichte auf dem Weg hinaus** (T-123): `underdoc export --wiki --history --as <login> ./out` schreibt den
  aktuellen Stand und daneben ein `.git` im Repository jedes Raums, dessen Commits die Versionen der Seiten sind, sodass
  ein Import des Exports dieselben Versionen mit ihren Autoren und Zeiten bringt. Es ist ein Export für eine Person, mit
  `--as` benannt:
  - Nur was diese Person lesen darf, geht hinaus; wie viele Objekte zurückbleiben, wird gesagt. Eine Seite hat nur dort
    eine Geschichte, wo die Person sie ändern darf, und nur ab dem Zeitpunkt, seit dem sie sie liest (T-40, T-67), wie
    in UnderDoc selbst. Frühere Versionen von Dateien und Web-Werkzeugen gehen nach derselben Regel.
  - Was der Import von einem Raum neben seinem Inhalt behalten hat (Dateien, die keine Seiten sind, der Kopfbereich, wie
    er kam, die Aufzeichnungen zu Dateien und Werkzeugen, frühere Namen), geht nur dort hinaus, wo die Person den Raum
    verwaltet und nichts davon ausgelassen ist; sonst gehen seine Seiten als solche hinaus, die UnderDoc selbst erzeugt
    hat. Die Datei der Rechte braucht das für jeden Raum und außerdem einen Administrator des Mandanten.
  - **Keine Mailadresse geht hinaus.** Ein Commit nennt seine Autorin oder seinen Autor und die Adresse
    `history@underdoc.invalid`; die Zuordnung `authors` bleibt zurück, und ein Name oder Anmeldename, der sich wie eine
    Adresse liest, verliert sie.
  - Ein Commit ist eine Autorschaft in einer Sekunde: Mehrere Änderungen desselben Blocks darin erscheinen als die
    letzte. Eine alte Version, die wie ein als Text getipptes Passwort aussieht, bleibt draußen. Git kann nicht sagen,
    dass ein Agent eine Version geschrieben hat: Nach einem Import sind diese nicht als die eines Agenten markiert. Die
    Warnungen zählen beides.
  - Der letzte Commit enthält die Dateien, wie sie hinausgehen, wo sie von der letzten Version abweichen.
  - Ein Import teilt eine Seite wie das Wiki an ihren Überschriften: Ein hier hinzugefügter Block ohne eigene
    Überschrift kommt als Teil des Blocks darüber zurück. Die Position eines Blocks wird nicht gespeichert, in einem
    früheren Stand steht ein seither herausgenommener Block also am Ende seiner Seite, mit derselben Wirkung, wo er keine
    Überschrift hat.

- **Mehrere Räume** kommen aus einem Verzeichnis mit `underdoc-wiki.yaml`, das der Export ebenso schreibt, jeder Raum in
  `spaces/<dir>/repo/` (ein Auschecken seines Repositorys mit seinem `.git`, [unten](#ein-git-markdown-wiki)) neben
  seinem Dateispeicher in `spaces/<dir>/store/` ([unten](#der-dateispeicher-eines-wikis)):

  ```yaml
  format: 1
  spaces:
      - dir: firma
        ref: firma
        title: Company
        description: One sentence.
        tab: ""
        created: "2025-01-01"
      - dir: abt-XY
        ref: abt:XY
        title: 'Department: XY'
        archived: "2026-10-01"
      - dir: ich-AB
        ref: ich:AB
        title: Notes of AB
        private: true
  ```

  `ref` ist der Name, unter dem die anderen Räume ihn verlinken, `title` und `description` die des Raums, `archived` der
  Tag, an dem er ins Archiv ging ([rights.md](rights.de.md#archivierte-räume)), `private` ein Raum nur seiner
  Besitzerin oder seines Besitzers. `tab` und `created` werden behalten und zurückgeschrieben; UnderDoc zeigt beide noch
  nicht. Ein Repository ohne diese Datei ist ein Raum, mit Titel, `--ref` und `--archived` von der Kommandozeile. Alle
  Räume kommen in einer Transaktion, sodass Links zwischen ihnen ihre Seiten finden. `refs` nennt die Schlüssel des
  Frontmatters, die andere Seiten nennen ([unten](#referenzfelder)).
- **Nichts ist weiter lesbar als vorher:** Ohne Rechte sind die neuen Räume nur für ihren Besitzer sichtbar. Die
  Kommandozeile hat keine Sitzung, und die Datenbank lehnt einen Import in der Anfrage eines Agenten ab.
- **Ordner und Seiten:** Verzeichnisse werden Ordner, `.md`-Dateien Seiten; ein Verzeichnis und eine Datei gleichen
  Namens stehen nebeneinander. Ein Link auf einen Ordner meint seine `übersicht.md`. Das Verzeichnis `.git` bleibt
  draußen; jede andere Datei des Repositorys (`.umzuege`, `.gitignore`, `.github/…`) wird behalten, wie sie ist, und
  zurückgeschrieben, je bis 4 MiB und 11 MiB je Raum.
- **Was eine Seite behält:** ihren Kopfbereich genau wie geschrieben, mit Werten, die zeilenweise gelesen werden, wie das
  Wiki sie liest (`daten_spalten: "fixed", name` ist dort ein Wert, wenn auch kein YAML): jede Zeile beschnitten, ein
  Schlüssel aus ASCII-Buchstaben, Ziffern, `_` und `-`, der mit einem Buchstaben oder `_` beginnt, sein Doppelpunkt mit
  oder ohne Leerzeichen, der Wert an beiden Enden beschnitten; in doppelten Anführungszeichen steht nur `\"` für ein
  Anführungszeichen und jeder andere Rückwärtsstrich bleibt, in einfachen stehen zwei für eines; ein doppelter Schlüssel
  gibt seinen letzten Wert; auch `geprüft` zählt als Schlüssel; eine Zeile, die nichts davon ist, ist kein Wert und
  bleibt (T-189). Was der Export in Anführungszeichen setzt, schreibt er so, dass dieses Lesen es zurückgibt. Dann die
  Überschrift, die ihren Titel gibt, die Zeile `Tags: #a #b`, die ihre Schlagwörter gibt, wo UnderDoc sie behalten kann,
  wie sie sind, die Leerzeilen zwischen den Blöcken, Zeilenenden (CRLF, wo alle es waren), ein Byte Order Mark und
  Latin-1, wo die Datei nicht UTF-8 war. `type` und `art` geben die Art (`pagekind.FromTeamWiki`,
  [page-kinds.md](page-kinds.de.md)), `description` die Beschreibung, `geprüft: <code> <date>` markiert jeden Block als
  geprüft. `id` bleibt im Kopfbereich, wie es war. `kategorie`, `von`, `plus` (Namen durch Kommas getrennt), `status`,
  `owner`, `fortschritt`, `naechster-schritt`, `netzplan`, `netzplan_soll`, `lists` und `lists_sort` werden die Felder
  der Seite ([network-plans.md](network-plans.de.md#ein-teamwiki)); eine `übersicht.md` und eine `start.md` ganz oben
  oder in `Wiki/` ohne eigene Art werden Übersichten.
- **Tabellen** (`daten`, `daten2` bis `daten9` mit `_titel`, `_filter` und `_spalten`, `daten_zusammen` mit
  `daten_zusammen_titel`) werden Datenblöcke am Ende der Seite ([data-pages.md](data-pages.de.md)), einer je Tabelle oder
  einer für die verbundenen Tabellen, jeder Wert wie geschrieben; ein `datei:` vor dem Namen entfällt. Eine Datei des
  Speichers des Raums wird nach ihrer ID genannt (`underdoc:<id>`), sonst bleibt sie `file:<name>`, was als nicht
  gefunden erscheint. Der Kopfbereich behält seine Zeilen, und der Export schreibt diese Blöcke nie in den Text:
  Unverändert geht der Kopfbereich zurück, wie er kam; geändert oder gelöscht werden seine Schlüssel für Tabellen neu
  aus den Blöcken geschrieben, jeder Wert wie er ist, eine Datei nach ihrem Namen. Ein in UnderDoc angelegter Datenblock
  und einer, der jetzt enthält, was der Kopfbereich nicht fassen kann (etwa `key` eines fremden Systems, T-31), bleibt
  ein Block im Text.
- **Abschnitte, die das Wiki berechnet** (eine Überschrift der Ebene 2, die auf ` (automatisch)` endet, bis zur nächsten
  Überschrift der Ebene 1 oder 2), werden beim Import ausgelassen, in den Warnungen genannt und nie geschrieben.
- **Links und Einbettungen:** Ein relativer Link auf eine Seite, ein Link auf einen Ordner, ein Link mit dem Namen eines
  Raums davor und ein Link `[[…]]` werden Links auf die Objekte; den Verschiebungen in `.umzuege` wird gefolgt,
  höchstens zehn Schritte. `::embed{ref="<id>"}` und `:embed{ref="<id>#t2"}` über das `id:` einer Seite werden
  Einbettungen des Objekts und seines Teils (`#b3.t2`); `id:` und `ref` werden nach NFKC gelesen, sodass eine ID in
  Vollbreite mit den gewöhnlichen Buchstaben gefunden wird, und ein `id:`, das Lateinisch mit Kyrillisch oder Griechisch
  mischt, nennt keine Seite und wird genannt. Ein Link, der nichts findet, Links auf Dateien (`datei:…`) und alles in
  eingezäuntem Code bleiben wie geschrieben; die Warnungen nennen, was nichts findet. Ein Anker einer Überschrift nach
  GitHubs Slug, auf eine andere Seite oder innerhalb der Seite, wird wie beim Import oben der Anker der Überschrift in
  UnderDoc, die Überschrift, die den Titel gab, mitgezählt; ein Link auf den Titel verlinkt die Seite; einer, der keine
  Überschrift nennt, bleibt wie geschrieben und wird genannt. Der Export schreibt jeden solchen Link so zurück, wie das
  Wiki ihn schrieb; wo die Seite oder ihr Ziel verschoben wurde, und bei einem in UnderDoc angelegten Link, geht ein
  Anker einer Überschrift als GitHubs Slug dieser Überschrift hinaus.
- **Der Export** schreibt jeden Link, den der Import gemacht hat, wie er geschrieben war, solange Seite und Ziel dort
  liegen, woher sie kamen; eine verschobene Seite oder ein verschobenes Ziel und ein in UnderDoc angelegter Link
  bekommen einen relativen Pfad oder den Namen des Raums davor. Eine verschobene Seite bekommt eine Zeile `alt<TAB>neu`
  in `.umzuege`. Neues bekommt einen Namen in Kleinbuchstaben mit Bindestrichen; Ordner und Seiten behalten den Namen,
  mit dem sie kamen. Ein geänderter Titel, eine geänderte Beschreibung, Art oder Schlagwörter ändern nur ihre Zeile.
  Eine Seite mit Kindern bekommt für sie ein Verzeichnis ihres Namens.
- **Der Import prüft sich selbst:** Er schreibt jede Seite zurück, wie der Export es täte, und nennt jede, die nicht
  Byte für Byte zurückkäme. Gemischte Zeilenenden werden ebenfalls genannt; sie kommen als LF zurück.
- Woher eine Seite kam, wird in der Tabelle `import_sources` bei ihrem Objekt behalten. Der Export im eigenen Format von
  UnderDoc trägt es (T-56): Jede Sammlung bekommt eine Datei `.underdoc-sources.json` mit der Aufzeichnung jedes Objekts
  darin nach seiner ID, `.underdoc-files.yaml` hat `source:` je Datei und `space:` je Wurzel, sodass ein Wiki, das durch
  Sicherung und Wiederherstellung ging (die Sammlungen in der Reihenfolge der obersten `.underdoc.yaml`, jede für ihren
  Besitzer, dann die Dateien), Byte für Byte wieder herauskommt. Das Zip der Weboberfläche enthält diese Aufzeichnungen
  nie: Sie nennen die Personen eines Wikis und behalten seine Dateien.
- Der Export schreibt die Rechte zurück nach `underdoc-rights.yaml` ([unten](#die-rechte-auf-dem-weg-hinaus)).

### Referenzfelder

Ein Wiki, das auf der Seite eines Vorgangs dessen Kunden über den Schlüssel der Kundenseite nennt und auf jeder
Kundenseite die Vorgänge listet, die ihn nennen, kommt mit diesem Schlüssel als Referenzfeld der Vorgänge herein (T-195,
ADR-48, [data-pages.de.md](data-pages.de.md#referenzfelder)). Welcher Schlüssel es ist, wo die genannten Seiten liegen
und welche Seiten zählen, gehört dem Wiki, also sagt es das Manifest:

```yaml
refs:
    - key: client                 # der Schlüssel des Frontmatters
      field: customer             # das Referenzfeld, das daraus wird
      folder: Wiki/clients        # seine Werte nennen Seiten unter diesem Ordner
      prefix: region              # ein Wert a/b nennt auch die Seite von a, als dieses Feld
      pages:                      # die Seiten, die zählen (eines dieser Muster); ohne alle
        - Wiki/cases/*/*.md
        - Wiki/cases/*/*/übersicht.md
      list: Wiki/cases/übersicht.md   # diese Seite bekommt die Tabelle aller
```

- **Ein Wert** ist der Pfad einer Seite unter `folder`, ohne `.md`: `client: alpha-pool` nennt
  `Wiki/clients/alpha-pool.md` oder die Übersicht von `Wiki/clients/alpha-pool/`. Anführungszeichen und Schrägstriche an
  den Enden, der Ordner vorne (ganz oder mit seinem letzten Namen), `.md` und `/übersicht` am Ende werden gelesen, wie das
  Wiki sie liest. Mehrere stehen durch Kommas getrennt, in eckigen Klammern oder nicht. Das Frontmatter wird wie immer
  Zeile für Zeile gelesen, ein Doppelpunkt in einer Beschreibung braucht also keine Anführungszeichen.
- **Ein Wert, der keine Seite findet,** behält allein seinen Namen, und die Warnungen nennen ihn; die Prüfung `REF`
  nennt ihn später auf der Seite. Eine Seite, die sich selbst nennt, nennt nichts.
- **Eine Referenz per ID auf eine Seite außerhalb des Imports** (die Wiederherstellung eines Raums neben anderen) bleibt
  nur so, wie der Browser eine setzt: eine Seite außerhalb des Papierkorbs, die die Besitzerin der importierten Seite
  liest, in jedem Raum. Sonst fällt die ID weg und der Name bleibt, und die Warnungen sagen es mit denselben Worten, ob
  die Seite nicht da ist, nicht zu lesen, im Papierkorb oder keine Seite; ein Import verrät so nichts über eine Seite,
  die ihre Besitzerin nicht lesen darf (B-43).
- **`prefix`:** `client: north/alpha-pool` nennt `north/alpha-pool` als Kunden und, wo `Wiki/clients/north` eine Seite
  hat, diese Seite als Region. Ein Ordner darüber ohne Seite nennt nichts und ist keine Warnung.
- **`pages`:** ein Muster nach dem Pfad im Raum (`*` endet an einem Schrägstrich). Ein großer Vorgang in einem eigenen
  Ordner zählt über seine Übersicht; die Seiten darunter behalten ihren Schlüssel nur im Frontmatter und nennen nichts.
- **`list`:** Diese Seite bekommt am Ende eine Datentabelle aller Seiten mit dem Feld, das Letzte im Baum zuerst
  (`source: pages`, `filter: customer`, `sort: -place`). Keine Seite wird dafür angelegt.
- **Abschnitte, die das Wiki berechnet,** auf den Kundenseiten werden weggelassen wie jeder solche Abschnitt; der
  Abschnitt von UnderDoc tritt an ihre Stelle. Ein von Hand geschriebener Abschnitt bleibt.
- **Der Export** schreibt das Frontmatter zurück, wie es kam, das Manifest mit seinen `refs`, und lässt die Tabelle von
  `list` weg, solange sie ist, wie der Import sie anlegte; eine, die jemand geändert hat, bleibt im Text. Eine in UnderDoc
  geänderte Referenz ändert den Schlüssel im Frontmatter noch nicht.

### Personen und ihre Vorgänge

Ein Wiki, das auf jeder Personenseite die Vorgänge zeigt, die das Kürzel der Person nennen oder die Seite verlinken,
kommt mit markierten Personenseiten herein, sodass UnderDoc sie ebenso listet, bei jedem Anzeigen berechnet (T-200,
[data-pages.de.md](data-pages.de.md#die-vorgänge-einer-person)). Das Manifest sagt, wo sie liegen:

```yaml
participants:
    - folder: Wiki/team/people        # die Personenseiten liegen direkt darin; seine Übersicht ist keine
      code: ^[A-Z][A-Z0-9]{1,11}$     # das Kürzel, der Dateiname in Großbuchstaben, muss hierauf passen
      cases: Wiki/cases               # der Ordner der Vorgänge, im selben Raum
      depth: 2                        # Wiki/cases/<jahr>/<vorgang>.md und ein großer Vorgang <jahr>/<vorgang>/übersicht.md
```

- **Eine Personenseite** ist eine Seite direkt in `folder`, nicht seine Übersicht. Ihr Kürzel ist ihr Dateiname ohne
  `.md` in Großbuchstaben (`abcd.md` ist ABCD); eines, das nicht auf `code` passt, nennen die Warnungen, und die Seite
  listet nichts.
- **Die Vorgänge** sind die Seiten `depth` Ebenen unter `cases` und ein Ordner dort über seine Übersicht: dieselben
  Seiten wie `Wiki/cases/*/*.md` und `Wiki/cases/*/*/übersicht.md`, nie die Seiten unter einem großen Vorgang. Nur der
  Raum der Personenseite zählt.
- **Nennt:** das Kürzel als eigenes Wort im Vorgang, Großschreibung wie geschrieben, in Text, Titel, Beschreibung und
  Feldern. Was das Wiki in Schlüsseln des Frontmatters hielt, die UnderDoc in keinem Feld führt, wird nicht durchsucht;
  das Frontmatter, wie es kam, bleibt nur für den Export.
- **Der Abschnitt, den das Wiki berechnete** (`## Vorgänge mit Beteiligung (automatisch)` und ähnliche), wird wie jeder
  solche Abschnitt weggelassen; der Abschnitt von UnderDoc tritt an seine Stelle. Der Export schreibt das Manifest mit
  seinen `participants` und die Personenseiten zurück, wie sie kamen.

### Der Dateispeicher eines Wikis

`spaces/<dir>/store/` enthält die Dateien eines Raums, wie das Wiki sie führt: `meta.json`, die Ordner `dateien`,
`rohdaten`, `skripte` und `tmp`, frühere Versionen in `.archiv/<folder>/<YYYYMMDD-hhmmss>[a-z]-<name>`, jede mit einer
Begleitdatei `<same name>.json`, und die Web-Werkzeuge in `tools/`. Er braucht den Inhaltsspeicher
(`UNDERDOC_STORE_DIR`, [files.md](files.de.md)): Jeder Inhalt geht zuerst dorthin, gegen seinen Hash geprüft, dann
kommt alles in der einen Transaktion des Imports.

- Der Speicher wird eine Sammlung der Ansicht Dateien, als die Dateien seines Raums verknüpft, gelesen und geändert, von
  wem der Raum es gibt; eine Regel auf `ablage/<folder>/<name>` gilt für diese Datei. Jeder Ordner ist ein Ordner, jede
  Datei eine Datei.
- **Frühere Versionen:** Eine archivierte Version einer vorhandenen Datei wird eine frühere Version davon, die älteste
  zuerst, mit Autor und Zeit aus ihrer Begleitdatei; eine ohne Begleitdatei behält die Zeit ihres Namens, stammt von der
  importierenden Person und wird genannt. Das Archiv selbst ist in UnderDoc kein Ordner.
- **Gelöschte Dateien** (B-23): Das Wiki bewahrt eine gelöschte Datei in `.archiv`. Archivierte Versionen, deren Datei
  nicht da ist, kommen als eine Datei an ihrer Stelle herein, mit allen als Versionen und Beschreibung, Schlagwörtern,
  Notizen und Zusammenfassung ihrer letzten Begleitdatei (B-26), im Papierkorb des Speichers: Niemand sieht sie als
  Datei, und der Besitzer des Raums findet sie in seinem Papierkorb, als von ihm gelöscht, und holt sie in ihren Ordner
  zurück (wer importiert, besitzt sie wie jede Datei des Imports und findet sie ebenfalls, wo er den Raum liest). Ihre
  Zeit im Papierkorb läuft ab dem Import, sodass sie nicht schon in der ersten Nacht wegen ihres alten Datums
  endgültig gelöscht wird. Der Export des Servers schreibt sie nach `.archiv` zurück, wie sie kam; ein Export für eine
  Person (`--as`) trägt keinen Papierkorb. Keine Sicherung trägt den Papierkorb, nach Sicherung und Wiederherstellung
  ist sie also weg, wie alles andere im Papierkorb.
- **Abgeleiteter Text** in `.text/` wird hier neu erzeugt und ausgelassen; der Vergleich lässt nach derselben Regel
  dasselbe aus (B-22).
- **meta.json** gibt jeder Datei Beschreibung und Schlagwörter sowie Notizen und Zusammenfassung, mit dem Hash, für den
  die Zusammenfassung geschrieben wurde, und dem Vermerk, dass eine KI sie schrieb (T-59,
  [files.md](files.de.md#notizen-und-eine-zusammenfassung)): in UnderDoc gezeigt und geändert und so in `meta.json`
  zurückgeschrieben, wie sie dort sind. Autor, Ablauftag und die Felder, die das Wiki ableitet, bleiben in der
  Aufzeichnung der Datei. Notizen und Zusammenfassungen durchlaufen die Regel des Editors für ein als Text getipptes
  Passwort ([secrets.md](secrets.de.md)); ein Treffer wird genannt, das Feld bleibt nur in der Aufzeichnung,
  wird nie gezeigt und geht zurück, wie es kam. Eine Datei, die die Liste nicht nennt, ein Eintrag ohne Datei und eine
  archivierte Version ohne Begleitdatei werden genannt und behalten, wie sie sind.
- **Links:** `[text](datei:<name>#page=3)` wird ein Link auf die Datei an ihrer Seite, `![alt](datei:<name>)` zeigt
  ihren Inhalt; der Export schreibt sie zurück, wie sie waren.
- **Der Export** schreibt jede Datei an ihren Platz, frühere Versionen in `.archiv` unter den Namen, mit denen sie kamen,
  und ihre Begleitdateien, wie sie kamen, und `meta.json`, wie es kam, wo sich nichts, was es sagt, geändert hat. Sonst
  schreibt er `meta.json` neu, wie das Wiki es tut: Gos `encoding/json` mit den Feldern in der Reihenfolge des Wikis, um
  ein Leerzeichen eingerückt, ohne Zeilenende am Schluss, sortiert nach den Bytes von `<folder>/<name>`; eine in
  UnderDoc neue Version geht nach `.archiv` unter der Zeit ihrer Entstehung, mit einer ebenso geschriebenen, kompakten
  Begleitdatei.
- **Web-Werkzeuge** (T-60, [web-tools.md](web-tools.de.md#aus-einem-teamwiki)): Jedes Werkzeug in `tools/<name>/` wird
  ein Web-Werkzeug der Sammlung seines Raums, Titel und Beschreibung aus `tools/.meta/<name>.json`, jede frühere Version
  aus `tools/.archiv/<name>/<YYYYMMDD-hhmmss>/` zu jener Zeit, die älteste zuerst; alle bleiben erhalten, die Grenze von
  fünf gilt für Uploads. Der Export schreibt sie dorthin zurück, woher sie kamen, die Aufzeichnungen, wie sie kamen, wo
  sich nichts, was sie sagen, geändert hat. Ein Werkzeug, das kein Web-Werkzeug sein kann (keine `index.html`, ein Name
  oder Pfad, den UnderDoc nicht nimmt, zu groß), kommt als Dateien des Speichers an seinen Pfaden herein und wird
  genannt.

### Rechte eines Wikis

Die Repositorys enthalten keine Rechte, sie kommen deshalb in `underdoc-rights.yaml` neben dem Manifest, beim Import
gelesen und vom Export geschrieben. Jeder Raum kommt mit dem herein, was diese Datei ihm gibt, und nichts weiter.

```yaml
format: 1
people:
    AB: {id: "1001", name: A B, invited: "2026-11-02 CD"}
    CD: {id: "1002", locked: true}
groups:
    - {id: sales, name: Sales, parent: all, leaders: [AB], members: [CD]}
    - {id: all, name: All}
    - {id: old, name: Old, archived: "2026-01-01"}
spaces:
    firma:                                  # the ref of the space
        owner: AB
        moderators: [CD]
        write: [EF]
        read: [GH]
        groups: [{group: sales, role: manage, subteams: true}]   # manage, write or read
        everyone: read                      # read or write
        paths:
            - {path: Wiki/personal, only: [AB, CD]}
            - {path: Wiki/feedback, write: ["*"]}
            - {path: Wiki/plan.md, readonly: [EF]}
authors:                                    # the authors of the Git history, by mail address
    a.b@example.org: AB
```

- **Personen** werden mit ihrem Kürzel genannt und allein über `id`, die dauerhafte ID des Gates (Remote-Id),
  gebunden; ein Name steht nie für eine. Ihre Konten werden vorher angelegt, mit
  `underdoc account add <id> <login> <name>` (T-33), oder vom Import selbst, wo die Person einen `login` hat (T-189):
  `EF: {id: "1003", login: ef, name: E F}` legt das Konto in derselben Transaktion an, an die `id` gebunden, wie
  `account add` es bindet, und der Probelauf nennt die Konten, die er anlegen würde. Anmeldename und Name gelten bis zur ersten Anmeldung, die das Konto behält und
  Anmeldename und Name des Gates bringt. Ein Anmeldename, den hier schon ein anderes Konto hat, hält den Import an. Wer
  importiert (`--owner`), darf auf einer frischen Datenbank eine dieser Personen sein (B-21): Der Import legt das Konto
  an, und die Räume gehören ihm. Die Bindung gilt nur für dasselbe Gate: Ein anderes Gate braucht eine Liste, die die
  IDs abbildet, eine Entscheidung für den Umzug selbst. Ein Kürzel ohne Konto und ohne Anmeldename bekommt nichts und
  wird genannt. `locked` sperrt das Konto. `admin` macht niemanden zum Administrator: Der Import nennt die Zeile
  `underdoc admin grant <id>`, die eine Person ausführt, da ein Administrator an jeder Regel vorbeikommt. `invited` wird
  nur gelesen.
- **Autoren** (T-109) ordnen die Mailadresse einer Autorin oder eines Autors in Git, in beliebiger Schreibung, dem
  Kürzel einer Person zu, sodass die Versionen der Geschichte den Namen zeigen, den die Person hat: `name` in people,
  sonst der Anmeldename des Kontos, das ihre `id` bindet. Eine Mail, die zwei Kürzeln oder einem Kürzel, das people nicht
  kennt, zugeordnet ist, nennt niemanden und wird genannt. Die Zuordnung benennt nur: Die Versionen bleiben die der
  importierenden Person, als importiert angezeigt, da jeder jede Mailadresse in einen Commit schreiben kann; sie gibt
  kein Recht, und einem Agenten wird weiterhin gesagt, dass der Text von anderen ist. Der Export schreibt sie unter den
  Kürzeln zurück, die er vergibt, für die Personen, die die Datei nennt.
- **Rollen:** `owner` besitzt den Raum (wo er kein Konto hat oder der Raum keinen nennt, gehört er der importierenden
  Person, und die Warnungen sagen das); `moderators` und Gruppen mit `manage` bekommen die Voreinstellung Members,
  `write` Edit, `read` Read, `everyone` den ganzen Mandanten mit Read oder Edit ([rights.md](rights.de.md)).
  Eine Gruppe gilt nur mit `subteams: true` für die Gruppen darin. Wer in mehreren Listen steht, hat die stärkste, wie
  UnderDoc das Erlaubte vereinigt.
- **Gruppen** werden lokale Gruppen mit ihren Leitern als Admins und Mitglieder; `parent` setzt eine in eine andere,
  `archived` archiviert sie, und eine archivierte Gruppe kommt in nichts hinein. Eine lokale Gruppe gleichen Namens
  bleibt, wie sie ist. `parent` setzt eine Gruppe nur in eine, die derselbe Import angelegt hat: in eine lokale Gruppe,
  die schon hier ist, keine (ihre Mitglieder läsen, was diese Gruppe liest), und der Import nennt sie für einen
  Administrator.
- **Eine Regel auf einem Pfad** (ein Ordner oder eine Seite relativ zum Repository) gilt für ihn und alles darunter; die
  längste Regel gilt allein. UnderDoc unterbricht dort die Vererbung und schreibt die Rechte vollständig, aus den Rollen
  des Raums berechnet, nie aus einer Regel weiter außen. In einer Regel kommt `only` zuerst: Nur diese Personen sehen
  ihn, jede mit der Rolle, die der Raum ihr gibt (direkt, über eine Gruppe oder als alle), niemand ohne; dann nimmt
  `readonly` denen, die es nennt, Anlegen, Schreiben und Löschen; dann hebt `write` die Genannten von Read auf Edit und
  gibt nie Zugang. `"*"` meint in jeder Liste alle dort, und `readonly` schlägt `write`.
- **Ein privater Raum** (`private: true`) gehört dem Besitzer, den die Datei nennt, ohne weitere Rechte; ohne Besitzer
  bleibt er draußen, da er sonst jemandes Notizen der importierenden Person zeigen würde. **Ein archivierter Raum**
  behält nur seinen Besitzer: Im Wiki sieht ihn niemand. Rechte beider werden als ausgelassen genannt.

#### Die Rechte auf dem Weg hinaus

`underdoc export --wiki` schreibt `underdoc-rights.yaml` neu, im selben Format 1, sodass ein Import des Exports dieselben
Rechte hat: jede Aktion jedes Kontos auf jedem Ordner, jeder Seite und Datei, die Gruppen mit ihren Plätzen, Admins,
Mitgliedern und dem Tag ihrer Archivierung, die gesperrten Konten und die Besitzer der Räume
(`internal/transfer/wiki_rights_out.go`, der Test `TestWikiRightsRoundTrip`).

- **Personen** behalten das Kürzel, das das Wiki ihnen gab, über ihre dauerhafte ID gefunden; ein Konto, das aus keinem
  Wiki kam, bekommt eines aus seinem Anmeldenamen in Großbuchstaben. Ein Konto ohne dauerhafte ID wird genannt: Ein
  Import bindet niemanden daran. Die Datei nennt jede Person, die die Rechte nennen, und für die Verwaltung des
  Mandanten auch jede Person, die das Wiki hatte, und jedes gesperrte Konto. `admin` ist gesetzt, wo das Konto hier
  Administrator ist.
- **Gruppen**: jede lokale Gruppe, die die exportierende Person verwaltet, mit der ID, die das Wiki ihr gab (sonst ihrem
  Namen in Kleinbuchstaben mit Bindestrichen), ihrem ersten Elternteil (weitere werden genannt), ihren Admins, die darin
  sind, als `leaders` und den anderen als `members`, und `archived` als Tag in Berlin. Der Import behält auch diesen Tag.
  Ein Admin, der nicht in der Gruppe ist, wird genannt und ausgelassen: Ein Leiter kommt als Admin und Mitglied herein
  und läse, was die Gruppe liest (Review durch den Team-Server, M9).
- **Ein Raum** gibt seinen Besitzer, seine Personen und Gruppen mit der stärksten Voreinstellung, deren Aktionen sie
  haben (Members `moderators`, Edit `write`, Read `read`), und `everyone` aus der Rolle des Mandanten. **Eine Regel auf
  einem Pfad** wird für jeden Ordner, jede Seite oder Datei (`ablage/<folder>/<name>`) geschrieben, deren Rechte von
  dem abweichen, was sie dort erben würde; der Export probiert `only`, `readonly`, `write` und `"*"` und liest jede
  Regel mit dem Leser des Imports zurück, sodass die Regel, die er schreibt, genau das gibt, was das Objekt hat.
- **Was die Form nicht sagen kann**, geht enger hinaus, nie weiter, und wird in den Warnungen genannt: ein Verbot je
  Aktion, eine Rolle, die keine Voreinstellung des Wikis ist (Comment, Manage), eine Person mit Zugang auf einem Pfad,
  die keine Rolle auf dem Raum hat, eine aus der Anmeldung übernommene Gruppe, Verbote für Agenten, Freigabelinks, ein
  Ordner oder eine Seite mit eigenem Besitzer, eine Gruppe in mehreren Gruppen. Ein Verbot einer Gruppe oder des
  Mandanten nimmt seine Aktionen aus jeder Gewährung dieses Objekts, da es für jeden gelten kann. Ein privater Raum geht
  nur mit seinem Besitzer hinaus, ein archivierter ebenso.
- **Nur was man verwaltet:** Die Kommandozeile läuft als wer den Server betreibt, der alles verwaltet. Die Datenbank gibt
  einer Person in einer Anfrage nur die Räume, die sie voll verwaltet und deren Gruppen sie administriert (einem
  Administrator jeden geteilten), und lehnt einen Agenten, einen Schlüssel und ein App-Passwort ab (`db.RightsOut`):
  Eine Regel oder eine Gruppe auszulassen, würde den Raum auf dem Rückweg weiter öffnen. Wer in einer Gruppe ist, geht
  nur dort hinaus, wo die exportierende Person sie verwaltet.
- Ein Wiki aus einem Raum hat kein Manifest, also auch keine Datei der Rechte: Rechte über seinen Besitzer hinaus werden
  als ausgelassen genannt. Ein Wiki, das ohne Rechte kam, bekommt keine Datei, solange über den Besitzer hinaus nichts
  gewährt wurde und ein Konto jeden Raum besitzt.

### Einen Import mit seiner Quelle vergleichen

`underdoc import --wiki --compare <dir>` (T-190) sagt, ob diese Instanz das Wiki in `<dir>` so hat, wie es kam. Er
braucht keinen Besitzer und ändert nichts. Ein Wiki aus einem Repository wird wie bei seinem Import benannt, mit Titel
und `--ref`.

- **Wie:** Er schreibt die Räume eines Wikis mit `export --wiki` in ein eigenes Verzeichnis unterhalb des Verzeichnisses
  für temporäre Dateien (`TMPDIR`), mit den Dateien der Speicher aus dem Inhaltsspeicher, und legt das neben `<dir>`; die
  Verzeichnisse `.git` gehören zu keiner Seite. Jede Seite wird mit dem verglichen, was der Import von ihr behält, ohne
  ihre automatischen Abschnitte; jede andere Datei eines Repositorys und eines Speichers, jede frühere Version in
  `.archiv`, jede Datei eines Web-Werkzeugs und jede `meta.json` Byte für Byte über ihren SHA-256. Was der Import eines
  Speichers absichtlich auslässt (`.text/`), ist kein Unterschied (B-22).
- **Die Räume** beider Manifeste nach ihrem Verzeichnis: einer, der hier fehlt, einer, der nur hier ist, und ein `ref`,
  Titel, eine Beschreibung, ein Tag der Archivierung oder ein Privat-Vermerk, die abweichen.
- **Die Rechte** Person für Person: die ID und die Sperre jeder Person aus beiden Dateien, der Besitzer jedes Raums, und
  was jede Person an jeder Stelle tun darf (der Raum, jeder Ordner und jede Seite seines Repositorys, jede Datei seines
  Speichers), aus jeder Datei vom Leser des Imports berechnet (`only`, `readonly`, `write`, Gruppen mit ihren
  Unterteams, `everyone`). Ein privater oder archivierter Raum gehört auf beiden Seiten seinem Besitzer allein. Ein
  Unterschied einer Person in einem Raum wird einmal genannt, mit den ersten Stellen, für die er gilt.
- **Was der Export nennt**, zählt als Unterschied: Es ist, was die Datei nicht so tragen kann, wie die Instanz es hat,
  etwa ein Recht auf einem archivierten Raum über seinen Besitzer hinaus oder ein Verbot.
- **Die Antwort:** die Dateien jeder Art je Raum, wie viele Personen an wie vielen Stellen verglichen wurden, jeder
  Unterschied nach seinem Pfad (`missing here`, `only here`, `differs` mit beiden Hashes, nie der Inhalt) und die Zeit
  insgesamt und je Schritt. Jeder Unterschied lässt ihn scheitern (Exit 1), sodass eine Probe daran anhält.
- **Eine Probe des Umzugs:** das Wiki einfrieren, eine frische Datenbank nehmen, importieren, vergleichen und die Zeiten
  notieren.
- `underdoc-addresses.yaml` geht allein in die Datenbank (unten) und wird nicht verglichen.

### Alte Adressen eines Wikis

Ein Wiki, das einzieht, behält seine alten Adressen (T-192): `underdoc-addresses.yaml` neben dem Manifest nennt jeden
Pfad, den die Räume hatten, den Raum mit seinem `ref` und die Seite oder den Ordner, zu dem er dort führt, den Raum
selbst ohne `page`, eine Datei oder einen Ordner seines Speichers mit seinem Pfad im Speicher (`file`, `.` für die
Dateien des Raums) und, für einen Pfad, der für jede Person einen anderen Ort meint (ihren eigenen privaten Raum), das
Kürzel der Person, für die er gilt:

```yaml
format: 1
addresses:
    - {path: /old/company/Wiki/start.md, space: company, page: Wiki/start.md}
    - {path: /old/company/, space: company}
    - {path: /old/files/company/plan.pdf, space: company, file: dateien/plan.pdf}
    - {path: /old/mine/Wiki/notes.md, space: "me:AB", page: Wiki/notes.md, only: AB}
```

- **Der Import** löst jede in das Objekt auf, das er anlegt, in seiner eigenen Transaktion, sodass der Probelauf sie auch
  prüft: Ein Pfad wird dekodiert behalten, wie eine Anfrage ihn nennt (`%20` und ein Leerzeichen sind dasselbe); eine
  durch `.umzuege` verschobene Seite wird dort gefunden, wohin sie zog; einer, der weder Raum noch Seite, Ordner, Datei
  oder Konto findet, wird genannt und ausgelassen, ebenso ein zweiter für denselben Pfad und dieselbe Person. Ein Anker
  (`#…`) erreicht den Server nie, die Datei nennt also keinen: Eine alte Adresse führt zur Seite.
- **Eine Anfrage** nach einem Pfad, den keine Route beantwortet, schlägt ihn nach: 301 nach `/o/<id>`, vom Browser nie
  behalten (`no-store`), wo die lesende Person das Objekt lesen darf; eine Adresse für eine Person allein führt nur sie.
  Alles andere, eine Adresse, die niemand kennt, eine, deren Objekt die Person nicht lesen darf, und eine im Papierkorb,
  bekommt dieselbe Seite „nicht gefunden“, mit demselben Status, denselben Kopfzeilen und Worten, sodass eine alte
  Adresse niemandem verrät, was er nicht sehen darf.
- **Routen gehen vor:** Ein alter Pfad, den eine Route von UnderDoc beantwortet, darunter `/mcp`, `/api/…`, `/files/…`
  oder `/tools/<id>/<version>/…`, führt zu dieser Route, nie zu einem alten Ort.
