# Datenseiten und automatische Abschnitte

<p><a href="../../docs/data-pages.md">English</a> · <b>Deutsch</b></p>

Eine Seite kann die Zeilen von CSV-Dateien und anderen Tabellendateien der Dateien als Tabelle zeigen, und jede Seite
zeigt, was auf sie verlinkt und wo sie benutzt wird (T-30, ADR-27). Beides wird beim Anzeigen berechnet, für die Person,
die liest, und nie in ihrem Text gespeichert oder exportiert: Was eine lesende Person nicht lesen darf, steht in keinem
von beiden.

## Eine Datentabelle

Eine Datentabelle ist ein eigener Block, ein eingezäunter Codeblock der Sprache `data`. Jede Zeile ist ein Schlüssel mit
Wert, Wort für Wort behalten, sodass Import und Export zurückgeben, was sie gelesen haben (T-28):

````markdown
```data
source: underdoc:7k2m9q4x1c
title: Routers
filter: Typ=Router | Standort Name="Haus | C" & Typ!=Switch
columns: Name, Standort Name
```
````

| Schlüssel | Enthält |
|---|---|
| `source` | die Datei mit ihrer Adresse (`underdoc:<id>`, auch `<id>` oder `/o/<id>`); `file:<name>` ist eine Datei, die ein Import noch nicht gefunden hat; ein Bereich, ein Ordner, eine Seite oder `pages` für ihre Seiten ([unten](#seiten-als-quelle)) |
| `title` | die Überschrift der Tabelle |
| `filter` | welche Zeilen erscheinen, in einer Zeile (unten); ohne ihn alle |
| `columns` | die Spalten, durch Kommas getrennt, in ihrer Reihenfolge; ohne ihn alle Spalten der Datei |
| `sort` | die Reihenfolge der Zeilen, die durchkommen, vor der Begrenzung: Spalten durch Kommas, die erste entscheidet zuerst; `Spalte` aufsteigend, `-Spalte` absteigend, `Spalte=Wert` diese Zeilen zuerst; Zahlen als Zahlen, sonst Text ohne Groß-/Kleinschreibung, leere Zellen zuletzt (T-196); ohne ihn in der Reihenfolge der Datei |
| `key` | die Spalte, deren Zellen die Schlüssel der Datensätze eines fremden Systems sind, die eine Spalte `<system>:<field>` liest; ohne ihn die erste Spalte |
| `sources` | statt `source`: mehrere Dateien zu einer Tabelle verbunden (unten) |

Andere Schlüssel bleiben, wie sie sind, und werden zurückgeschrieben, sodass eine spätere Version oder ein Importer
eigene ergänzen kann.

**Die Datei:** eine CSV- oder TSV-Datei (UTF-8 mit oder ohne Byte-Order-Mark, sonst Windows-1252; das Trennzeichen,
Komma, Semikolon oder Tab, aus der ersten Zeile) oder eine Arbeitsmappe (`.xlsx`, `.xlsm`, `.ods`): ihr erstes
sichtbares Blatt, die erste Zeile als Kopf ([tables.de.md](tables.de.md)). Spaltennamen werden verglichen wie in einem
Teamwiki (T-189): klein geschrieben und nur nach ihren Buchstaben a bis z und Ziffern, sodass `Raum-Nr.` auch `raum nr`
findet; ein Name ohne eines davon wird klein geschrieben so verglichen, wie er ist.

**Der Filter** ist eine Zeile:

| Bedingung | Gilt, wenn die Zelle |
|---|---|
| `Spalte=Wert` | der Wert ist |
| `Spalte!=Wert` | nicht der Wert ist |
| `Spalte~Wert` | den Wert enthält |
| `!Spalte` | leer ist |
| `Spalte` | nicht leer ist |

`|` ist oder, `&` ist und, und `&` bindet stärker: `A=1 | B=2 & C` ist `A=1`, oder `B=2` und `C` nicht leer. Groß- und
Kleinschreibung und die Leerzeichen um eine Zelle zählen nicht. Ein Wert mit `|`, `&`, `=` oder `~` steht in doppelten
Anführungszeichen, `""` ist darin ein Anführungszeichen.

**Spalten** sind Namen von Spalten der Datei, ein fester Text in doppelten Anführungszeichen (`"Office"`, in jeder Zeile
derselbe) oder ein Feld eines fremden Systems als `<system>:<field>`: das Feld des Datensatzes, dessen Schlüssel in der
Spalte `key` der Zeile steht, für die lesende Person der Seite aus der Quelle dieses Namens gelesen
([connectors.de.md](connectors.de.md), T-31). Eine Person sieht nur Werte von Datensätzen, für die das fremde System sie
nennt; eine Quelle, die sie nicht nutzen darf, und eine, die es nicht gibt, lassen die Spalte mit demselben Satz leer;
eine, die nicht rechtzeitig antwortet, sagt das. Nur die angezeigten Zeilen werden abgefragt, einmal je Spalte. Ist das
Modul Quellen aus, bleibt die Spalte leer und die Tabelle sagt, dass das System nicht angebunden ist. Ein Filter nimmt
nur die Spalten der Datei, eine solche Spalte kann er also nicht nennen; die Tabelle sagt, dass die Datei keine Spalte
dieses Namens hat.

**Verbundene Dateien:** `columns` nennt die Spalten der Tabelle, und jeder Eintrag von `sources` nennt seine Datei, seinen
Filter und seine Spalten in derselben Reihenfolge, sodass Dateien mit verschiedenen Namen für dasselbe eine Tabelle
ergeben:

````markdown
```data
title: All devices
columns: Device, Address, Place
sources:
  - source: underdoc:7k2m9q4x1c
    filter: Status!=retired
    columns: Hostname, IP, "Office"
  - source: underdoc:2b8n5r6w3d
    columns: name, ip, "Store"
```
````

Höchstens 9 Dateien verbinden sich zu einer Tabelle. Jeder Eintrag ordnet seine eigenen Zeilen mit seinem eigenen
`sort`.

**Was erscheint:** die Überschrift, die Tabelle (höchstens 1000 Zeilen in einer Seite, wie ein Teamwiki sie zeigt,
höchstens 20 über MCP), wie viele Zeilen insgesamt durchkommen, und ein Wort zu dem, was fehlt: eine Spalte, die die
Datei nicht hat, eine Spalte eines fremden Systems, eine Quelle, die die Person nicht lesen darf. Eine Datei, die die
Person nicht lesen darf, zeigt **keine Zeile und dieselben Worte wie eine Datei, die es nicht gibt**, sodass eine
Tabelle nie verrät, ob eine Datei existiert. Die Zeilen erscheinen als Text, nie als HTML.

**Ein Export von außen** ersetzt die Datei an Ort und Stelle: Ein Dienstkonto (ADR-35), dem nur diese Datei erlaubt ist,
lädt eine neue Version davon hoch (`POST /api/uploads` mit `"file": "<id>"`). Die alte Version bleibt unter den
Versionen der Datei, und jede Datentabelle, die die Datei nennt, zeigt die neuen Zeilen. Nur auf die Datei berechtigt,
liest das Konto keine Seite und legt keine andere Datei an.

## Seiten als Quelle

Eine Datentabelle, deren Quelle ein Bereich, ein Ordner oder eine Seite per Adresse ist, listet die Seiten darunter, bis
20 Ebenen tief; `source: pages` listet die Seiten aller Bereiche, die die Person liest, die archivierten ausgelassen
(T-196, ADR-47). Jede Seite ist eine Zeile, ihre Felder sind die Spalten
([network-plans.de.md](network-plans.de.md)):

| Spalte | Enthält |
|---|---|
| `title` | den Titel, ein Link zur Seite (über MCP ihre Adresse dahinter) |
| `owner`, `progress`, `next_step`, `status`, `category`, `by` | die Felder der Seite |
| `plus`, `plus_names` | wie viele die Seite unterstützen und wer |
| `description`, `kind` | die Beschreibung und die Art der Seite |
| `folder`, `space` | den Titel des Ordners oder der Seite, in der sie liegt, und ihres Bereichs, wo die Person sie liest |
| `changed` | den Tag der letzten Änderung (UTC) |
| `place` | wo sie im Baum steht, als Text, der wie der Baum sortiert: zum Sortieren (`sort: -place`, das Letzte zuerst), nicht zum Zeigen |
| *ein Referenzfeld*, etwa `customer` | die Seiten, die die Seite über dieses Feld nennt ([unten](#referenzfelder)), durch Kommas getrennt: der Titel jeder, die die Person liest, sonst der Name, den die Seite schrieb |

Ohne `columns` zeigt die Tabelle alle. Ein Referenzfeld, das noch keine Seite hat, die die Person liest, ist eine leere
Spalte, kein Hinweis. Filter, Reihenfolge und Spalten sind die jeder Datentabelle; ein Leerzeichen, `_`
oder `-` im Namen zählt nicht, `next step` ist also `next_step`. Wer was tut, über alle Bereiche, ohne das Erledigte:

````markdown
```data
source: pages
title: Who does what
columns: title, owner, progress, next_step
filter: owner & status!=done
sort: owner, title
```
````

`status!=done` lässt auch Seiten ohne Status durch; `status & status!=done` lässt sie weg.

**Rechte:** Die Datenbank entscheidet über jede Seite für die lesende Person, vor der Begrenzung und vor jeder Zählung,
mit den Rechten jedes anderen Weges (ein Agent, wo Agenten nicht lesen dürfen oder dessen Person ihn nichts lesen
lässt, bekommt nichts; ein anderer Mandant nie). Eine Seite, die die Person nicht lesen darf, steht in keiner Zeile und
keiner Zählung, auch nicht in einem Ordner, den sie liest, und der Titel eines Ordners, den sie nicht lesen darf, bleibt
leer. Ein Ort, den sie nicht lesen darf, gibt dieselben Worte wie einer, den es nicht gibt. Eine Seite über ihren Link
(Freigabe) zeigt keine Liste von Seiten, nur einen Satz: Der Link würde sonst jedem, der ihn hat, die Seiten der
ersteller Person zeigen.

**Grenzen und Kosten:** Eine Abfrage sieht die ersten 2.000 Seiten nach Titel an, die die Person liest; mehr wird gesagt,
und ein Ordner als Quelle grenzt ein. Die Tabelle wird bei jedem Anzeigen berechnet, nichts wird aufbewahrt (ADR-47).
Die Seiten, die ein Agent gelistet bekommt, zählen für seinen nächsten Schreibvorgang als gelesen (T-38).

**Über MCP** nimmt das Werkzeug `query_pages` `source`, `filter`, `columns`, `sort` und `offset` und antwortet mit
denselben Zeilen, je 20 mit der Gesamtzahl, für die Person, für die der Agent handelt ([mcp.de.md](mcp.de.md)).

## Referenzfelder

Eine Seite nennt andere Seiten über ein eigenes Feld (T-195, ADR-48): ein Vorgang seinen Kunden und seine Region etwa.
Welche Felder es gibt, bestimmt nicht UnderDoc; ein Feld ist ein kurzer Name aus Kleinbuchstaben, Ziffern und `_`, der
keine der Spalten oben ist (`customer`, `region`, `site`). Die Felder einer Seite halten sie als `refs`, jeder mit
seinem `key`, der genannten Seite über ihre ID (`to`) und dem Namen, wie die Seite ihn schrieb (`name`), der allein
bleibt, wo keine Seite gefunden wurde. Sie werden mit den anderen Feldern gesetzt (`PUT /api/pages/<id>/fields`, MCP
`set_front_matter`); eine nicht genannte Liste behält die gespeicherte, eine leere entfernt sie. Wer sie setzt, nennt
neu nur Seiten, die er lesen darf; was die Seite vorher nannte, bleibt, wer auch ein anderes Feld ändert. Kein Name wird
aus einem Titel genommen.

- **Auf der genannten Seite:** ein Abschnitt *Seiten, die diese als customer nennen* je Feld listet die Seiten, die sie
  nennen, das Letzte im Baum zuerst (ein Wiki hält seine Vorgänge in Ordnern nach Jahr und Dateien nach Nummer, also das
  Neueste zuerst; eine Änderung einer Seite ordnet nicht um), jede mit Status und Beschreibung, höchstens 200 je Feld.
  Nur Seiten, die die Person lesen darf, entschieden vor der Begrenzung, also wird keine gezählt, die sie nicht lesen
  darf.
- **Alle:** eine Datentabelle der Seiten mit dem Feld als Filter, etwa die Liste aller Vorgänge:

  ````markdown
  ```data
  source: pages
  filter: customer
  columns: title, customer, status, description
  sort: -place
  ```
  ````

- **Die Prüfung:** Der Code `REF` nennt auf der Seite und in der Liste der Probleme eine Referenz, die gar keine Seite
  findet: einen Namen allein oder eine Seite, die es nicht mehr gibt, auch nicht im Papierkorb. Eine, die eine Seite
  nennt, die die Person nicht lesen darf, ist kein Befund, also verrät die Prüfung nichts über diese Seite
  ([page-kinds.de.md](page-kinds.de.md#die-prüfung-beim-schreiben)).
- **Der Import** eines Teamwikis liest sie aus dem Frontmatter, wie sein Manifest es sagt ([export.de.md](export.de.md#referenzfelder)).
  Eine Referenz per ID auf eine Seite außerhalb des Imports bleibt nur so, wie der Browser eine setzt: eine Seite, die
  die Besitzerin der importierten Seite liest, in jedem Bereich; sonst bleibt nur ihr Name, mit einer Warnung (B-43).

### Die Vorgänge einer Person

Die Seite einer Person listet die Vorgänge, an denen die Person beteiligt ist (T-200, ADR-48): die Vorgänge, die das
Kürzel der Person nennen oder die Seite verlinken. Ihr Feld `participants` sagt wie: `code`, das Kürzel (Buchstaben und
Ziffern jeder Schrift, ohne Leerzeichen, höchstens 40); `cases`, der Ordner der Vorgänge als `underdoc:<id>`, im selben
Bereich wie die Seite und lesbar für den Schreibenden; und `depth`, wie viele Ebenen unter diesem Ordner ein Vorgang
liegt (2 für Vorgänge in Ordnern nach Jahr). Es wird gesetzt wie die anderen Felder (`PUT /api/pages/<id>/fields`, MCP
`set_front_matter`) und bleibt wie `refs`, wenn es nicht genannt wird; ein leeres `{}` entfernt es. Ein Import behält es
nur ebenso: ein Ordner des Imports selbst oder einer, der da ist, den die Besitzerin der Seite liest, in ihrem Bereich
(Review von T-200).

- **Was ein Vorgang ist:** eine Seite in dieser Tiefe. Ein großer Vorgang ist ein Ordner in dieser Tiefe: Er zählt über
  seine erste Seite, seine Übersicht, nicht über die Seiten danach oder unter einer Seite. Eine Seite eine Ebene zu hoch
  oder zu tief ist kein Vorgang.
- **Nennt das Kürzel:** das Kürzel, wie es geschrieben ist, Groß- und Kleinschreibung wie sie sind, ohne Buchstaben oder
  Ziffer irgendeiner Schrift direkt davor oder danach, irgendwo in Titel, Beschreibung, Feldern oder Text des Vorgangs,
  Codeblöcke, Linktexte und Adressen eingeschlossen. `(ABCD)`, `ABCD_` und `ABCD-x` nennen ABCD; `XABCD`, `ABCD2` und
  `ÄABCD` nicht.
- **Verlinkt die Seite:** jeder Link des Vorgangs auf die Seite der Person, wie *Verweise hierher* sie zählt.
- **Der Abschnitt** *Vorgänge mit Beteiligung* sagt unter seiner Überschrift, welches Kürzel er sucht, und listet jeden
  Vorgang einmal, das Letzte im Baum zuerst, mit Status und Beschreibung, höchstens 200, für die lesende Person vor der
  Grenze entschieden: Kein Vorgang, den sie nicht lesen darf, steht in einer Zeile oder einer Zählung. Er wird bei jedem
  Anzeigen berechnet, also zählt ein nach einem Import geschriebener Vorgang wie einer, der mitkam. Ohne Vorgang gibt es
  keinen Abschnitt.
- **Der Import** eines Teamwikis markiert die Personenseiten, wie sein Manifest es sagt ([export.de.md](export.de.md#personen-und-ihre-vorgänge)).

## Automatische Abschnitte

Unter ihrem Text zeigt eine Seite Abschnitte, die der Server für die lesende Person berechnet, jeder mit *(automatisch)*
benannt und weggelassen, wenn er leer ist:

| Abschnitt | Listet |
|---|---|
| Netzplan | auf einer Seite, deren Felder die Dateien eines Netzplans nennen: Tabellen und ein Diagramm, das Soll gegen den Ist-Plan ([network-plans.de.md](network-plans.de.md)) |
| Datensätze, die hierher verlinken | Seiten der Art record, die auf diese Seite verlinken: die Fälle eines Kunden oder einer Person |
| Seiten, die diese als *Feld* nennen | die Seiten, deren Referenzfeld diese Seite nennt, das Letzte im Baum zuerst ([oben](#referenzfelder)) |
| Vorgänge mit Beteiligung | auf der Seite einer Person: die Vorgänge, die ihr Kürzel nennen oder sie verlinken, das Letzte im Baum zuerst ([oben](#die-vorgänge-einer-person)) |
| Verweise hierher | die anderen Seiten, die auf diese Seite verlinken |
| Eingebettet in | die Seiten, die diese Seite oder einen Teil davon einbetten |
| Eingebettete Inhalte | was diese Seite einbettet |
| Weitere Seiten in diesem Ordner | auf einer Seite der Art overview: die Seiten daneben, die sie weder verlinkt noch einbettet |
| Seiten je Tag | auf einer Seite der Art overview: die Seiten mit Tags unter ihrem Ordner, nach Tag |
| *der Name eines Ordners* | auf einer Seite der Art overview oder register, deren Feld `lists` sie einschaltet: je Ordner darunter eine Tabelle seiner Seiten mit category, by, plus und status, die Ideen und Projekte eines Teamwikis ([network-plans.de.md](network-plans.de.md)) |

Ein Link ist `/o/<id>` oder `underdoc:<id>` im Text eines Blocks, nach einer Klammer, einer spitzen Klammer, einem
Leerzeichen oder am Zeilenanfang, auch mit Schema und Host vor `/o/` (`page_links`, Migration 049). Ein Trigger der
Datenbank hält sie bei jedem Schreibweg eines Blocks aktuell, und die Migration hat die der vorhandenen Blöcke
gefunden. Eine Seite, die auf sich selbst verlinkt, wird nicht gelistet.

Über MCP zählt `read` die Datentabellen und die automatischen Abschnitte einer Seite in einer Zeile; mit
`automatic: true` hängt es sie an, innerhalb der Umrandung, weil sie enthalten, was Menschen geschrieben haben, je
höchstens 20 Zeilen oder Einträge ([mcp.de.md](mcp.de.md)). So gelesene Zeilen einer Datentabelle zählen für den nächsten
Schreibvorgang als gelesen (T-38).

Ein Import verwirft die automatischen Abschnitte, die ein Wiki in seine Seiten geschrieben hat, und ein Export schreibt
sie nie (T-28).

## Den Weg finden (T-29)

Der Arbeitsbereich ist die Grundlage: der Baum aus Sammlungen, Ordnern und Seiten in der zweiten und dritten Spalte und
das Dokument in seinem Fenster. Drumherum:

- **Der Pfad** über dem Titel verlinkt jeden Ort über einer Seite, ab ihrer Sammlung; ein Klick öffnet ihn.
- **Ein Ordner oder eine Sammlung zeigt oben ihren Überblick**: die Seite der Art `overview` darin, nur lesbar, mit ihrer
  Beschreibung und einem Link zum Öffnen, darunter, was darin liegt. Ohne sie steht dort, dass eine Seite der Art
  overview hier erschiene (die Prüfung eines Ordners mit zwei Seiten und keiner warnt, `OVERVIEW`,
  [page-kinds.de.md](page-kinds.de.md)).
- **Die Beschreibung** einer Seite steht unter ihrem Titel als Zusammenfassung; Frontmatter und IDs bleiben aus der Seite
  draußen (die Quelltextansicht zeigt die Datei, wie sie ist).
- **Das Inhaltsverzeichnis** neben einer Seite (*Inhalt: Seite* in ihren Einstellungen) rückt Unterabschnitte ein und
  markiert den Abschnitt, in dem die Person ist: den letzten, dessen Überschrift eine Linie etwas unter dem oberen
  Fensterrand passiert hat, wie das Inhaltsverzeichnis von C22; das Abschnittsmenü markiert ihn auch.
- **Verwendet in:** Eine Seite listet in ihren automatischen Abschnitten, wo sie eingebettet ist und wer auf sie
  verlinkt; eine Datei listet unter ihren Versionen die Seiten, die ihre Tabellen einbetten, auf sie verlinken oder sie
  als Datentabelle lesen, unter denen, die die Person liest.
