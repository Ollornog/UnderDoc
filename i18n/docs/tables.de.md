# Tabellendateien als Tabellen

<p><a href="../../docs/tables.md">English</a> · <b>Deutsch</b></p>

Eine Tabellendatei in der Ansicht Dateien wird von UnderDoc selbst gelesen und als Tabellen gezeigt (ADR-31): ihre
sichtbaren Blätter, die Namen und Excel-Tabellen darauf und jeder Bereich, in der Sprache der lesenden Person. Nichts
wird berechnet und nichts geschrieben: Es erscheint, was Excel oder LibreOffice gespeichert haben. Diese Seite sagt, was
gelesen wird, wie es erscheint und welche Grenzen eine Datei davon abhalten, dem Server zu schaden.

Der Leser ist eine eigene Go-Bibliothek, [gridport](https://github.com/Ollornog/gridport) (T-13, T-103): ein öffentliches
Repository und Modul für sich, mit nichts als der Standardbibliothek, das `go.mod` in einer festgehaltenen Version
verlangt, die Dependabot anhebt. Lesen, das Modell einer Arbeitsmappe, Zahlenformate, das Raster, CSV und Schreiben sind
die von gridport, mit seinen Tests; der Zwischenspeicher des Gelesenen, das HTML eines Rasters, die Anker eines Bereichs
und der Text für die Suche bleiben in UnderDoc (`internal/sheet`).

## Was gelesen wird

| Typ | Gelesen | Hinweise |
|---|---|---|
| `.xlsx`, `.xlsm` | ja | SpreadsheetML; die Makros eines `.xlsm` werden nie geöffnet, Verknüpfungen zu anderen Arbeitsmappen nie verfolgt |
| `.ods` | ja | OpenDocument; jede Zelle zeigt den Text, den ihr Programm angezeigt hat, also die Sprache dessen, der gespeichert hat |
| `.csv`, `.tsv` | ja | ein Blatt mit dem Namen der Datei; UTF-8 mit oder ohne Byte-Order-Mark, sonst Windows-1252; das Trennzeichen (Komma, Semikolon, Tab) aus der ersten Zeile; jede Zelle ist Text |
| `.xls`, `.xlsb` | nein | die PDF-Vorschau des Office-Moduls, wenn es eines gibt |

Der Typ kommt vom Inhalt, wie bei jeder Datei ([docs/files.md](files.de.md)): Ein Zip namens `.xlsx`, das keine
Arbeitsmappe enthält, antwortet, warum es nicht gelesen werden kann.

## Wie es erscheint

- **Werte:** das mit jeder Formel gespeicherte Ergebnis. Eine Formel ohne gespeichertes Ergebnis erscheint leer, mit dem
  Hinweis, dass sie nie berechnet wurde; Fehler wie `#DIV/0!` erscheinen, wie sie sind.
- **Zahlenformate** (SpreadsheetML) rendert UnderDoc aus dem Formatcode jeder Zelle, mit den Trennzeichen und den Namen
  der Monate und Tage in der Sprache der lesenden Person: Deutsch, wenn die erste Sprache des Browsers Deutsch ist
  (`Accept-Language: de…`), sonst Englisch. `1234.5` mit `#,##0.00 [$€-407]` zeigt `1.234,50 €` oder `1,234.50 €`; das
  eingebaute kurze Datum zeigt `15.03.2023` oder `3/15/2023`. Prozent, wissenschaftlich, Brüche, Tausender und
  Skalierung (`#,##0,"K"`), Abschnitte mit Bedingungen, Textabschnitte, verstrichene Zeit (`[h]:mm`) und beide
  Datumssysteme (1900 mit seinem Schalttag 1900, 1904) sind abgedeckt. Farben werden weggelassen; eine negative Zahl,
  deren Format sie nur rot zeigen würde, behält ihr Minus. Wahrheitswerte erscheinen als `TRUE`/`FALSE` oder
  `WAHR`/`FALSCH`.
- **Verbundene Zellen** erstrecken sich über ihre Zeilen und Spalten; eine Verbindung über den Rand eines Bereichs wird
  dort abgeschnitten. Der Text einer Verbindung, deren erste Zelle verborgen ist, erscheint in ihrer ersten sichtbaren
  Zelle, wie Excel eine teils verborgene verbundene Zelle zeigt, und Suche und CSV finden ihn auch dort (B-2).
- **Verborgen bleibt verborgen:** Verborgene und sehr verborgene Blätter (in OpenDocument durch einen automatischen Stil
  in `content.xml` oder einen allgemeinen Stil in `styles.xml`) werden nicht gelistet und ihre Zellen nie gelesen;
  verborgene Zeilen (auch gefilterte) und Spalten fehlen in jedem Raster und CSV. Das ist kein Schutz der Daten: Wer die
  Datei liest, darf sie herunterladen.
- **Standardmäßig verborgene Zeilen:** Ein Blatt aus SpreadsheetML darf jede Zeile standardmäßig verbergen
  (`<sheetFormatPr zeroHeight="1"/>`, ECMA-376 Teil 1, 18.3.1.81) und nur die nicht verborgenen ausschreiben; dann ist
  jede nicht ausgeschriebene Zeile verborgen und eine ausgeschriebene nur, wenn sie es sagt (`hidden="1"`). Eine Zeile
  ohne Höhe (`customHeight="1" ht="0"`) ist ebenfalls verborgen. Gebaut nach dem Standard und mit einer Datei für den
  Test; wie Excel selbst ein solches Blatt schreibt, wird geprüft, wenn Excel über Samba speichert (T-1).
- Schriften, Füllungen, Rahmen, Breiten, Diagramme, Bilder, Kommentare und bedingte Formate werden nicht übernommen.

Die Zahlenformate werden in gridport an LibreOffice gemessen
([Fixtures](https://github.com/Ollornog/gridport#fixtures)): eine von LibreOffice erzeugte Arbeitsmappe (Formate, Daten,
Formeln, ein Fehler, Verbindungen, verborgene Zeile, Spalte und Blatt, Namen, ein Datenbankbereich) und was LibreOffice
in jeder Zelle anzeigt, sowie die von gridport geschriebenen `.xlsx` und `.ods`, von LibreOffice geöffnet (T-83). Die
Tests von UnderDoc lesen diese Arbeitsmappe aus `internal/sheet/testdata/budget.xlsx`, einer Kopie der von gridport.

## Im Arbeitsbereich

Eine Tabellendatei öffnet in ihrem Fenster als Tabellen (`assets/app/sheets.js`); mit dem Office-Modul bleibt ihre
PDF-Vorschau einen Klick darunter.

- Die sichtbaren Blätter sind Tabs über der Tabelle (`.tabs` von C22); das Blatt ist das Raster von C22, dessen Kopf mit
  Spaltenbuchstaben und Spalte mit Zeilennummern beim Scrollen stehen bleiben; Zahlen stehen am Ende ihrer Zellen;
  Zeilen kommen in Seiten zu 500 (**Vorige Zeilen**, **Nächste Zeilen**).
- Ein Bereich wird durch Ziehen über die Zellen markiert, durch Klick und Shift+Klick oder mit den Pfeilen und Shift,
  sobald die Tabelle den Fokus hat; die Buchstaben und Nummern der markierten Spalten und Zeilen zeigen es auch, und die
  Anfangszelle ist umrahmt. **Einbetten** gibt dem markierten Bereich, oder dem Blatt ohne Markierung, seine ID und legt
  seine Zeile `::embed{ref=…}` in die Zwischenablage (die Zeile steht auch unter der Tabelle); **Erste Zeile ist der
  Kopf** gehört dazu. **CSV**, **XLSX** und **ODS** herunterladen lädt den markierten Bereich oder das Blatt (XLSX und ODS
  mit den Zahlenformaten der Zellen, [docs/export.md](export.de.md#tabellen-hinein-und-hinaus-eine-seite-als-pdf)).
- **Namen und Tabellen** listet die definierten Namen und Excel-Tabellen der sichtbaren Blätter, jede mit **Einbetten**;
  ein Name für eine Zelle ist ein Wert, der auch mit einem Doppelpunkt in einen Satz geht (`:embed{ref=…}`).
- **Verwendet in Seiten** listet die Tabellen der Datei mit ID: was aus jeder in der aktuellen Version wurde (erscheint
  wie gewählt, an die neue Stelle gefolgt, erste Zeile geändert, nicht mehr zu finden, in Worten, nie nur als Farbe) und
  an wie vielen Stellen sie benutzt wird, und für einen Bereich mit geänderter erster Zeile **So behalten, wie er jetzt
  ist** (für alle, die die Datei bearbeiten dürfen). Das Faktenfeld nennt die Seiten.
- Ein Treffer der Suche in einer Tabellendatei öffnet die Datei beim Blatt und den Zeilen des Treffers
  (`/o/<file>#<sheet>!<range>`).
- Jeder Text aus der Datei geht als Text in die Seite (`textContent`), nie als HTML.

## API

| Aufruf | Was er antwortet |
|---|---|
| `GET /api/files/{id}` | `sheets`: die Adresse darunter, bei einem Typ, der gelesen wird |
| `GET /api/files/{id}/sheets` | die sichtbaren Blätter mit ihrem benutzten Bereich, die definierten Namen darauf (`value` bei einem Namen für eine Zelle) und die Excel-Tabellen der aktuellen Version |
| `GET /api/files/{id}/sheets/grid?sheet=&range=&from=` | ein Bereich eines sichtbaren Blatts (ohne `range` sein benutzter Bereich), wie er erscheint: die sichtbaren Spalten und bis zu 500 sichtbare Zeilen ab Zeile `from` (ab 0 gezählt) oder die Seite, die Zeile `at` enthält, jede Zelle mit Text, Art und Ausdehnung; `more` zählt die Zeilen danach |
| `GET /api/files/{id}/sheets/csv?sheet=&range=` | derselbe Bereich als CSV zum Herunterladen (unten) |

`GET /api/files/{id}/sheets/export?sheet=&range=&format=xlsx` (oder `ods`, `csv`) lädt denselben Bereich als
Arbeitsmappe seiner sichtbaren Zellen, Werte und Zahlenformate herunter (ADR-37,
[docs/export.md](export.de.md#tabellen-hinein-und-hinaus-eine-seite-als-pdf)).
`GET /api/files/{id}/tables/{table}/export?format=` macht dasselbe für eine Tabelle nach ihrer ID, dort, wo sie jetzt
steht; der Arbeitsbereich bietet es unter einer eingebetteten Tabelle an (T-90).

Jeder antwortet nur denen, die die Datei lesen dürfen (ADR-29), sonst 404 wie bei jeder Datei. Eine Datei, die nicht
gelesen werden kann, antwortet 422 mit dem Grund in einem Satz, nie mit einem Serverfehler. Das Öffnen der Blätter einer
Datei wird als Öffnen protokolliert.

## CSV ohne Formeln

Ein CSV einer Tabelle stellt vor jeden Text, der mit `=`, `+`, `-`, `@`, einem Tab oder einem Wagenrücklauf beginnt,
oder mit deren breiten Formen `＝`, `＋`, `－`, `＠`, auch nach Leerraum (` =1+1`), ein Apostroph, außer es ist eine
einfache Zahl wie `-89.90`: Kein Tabellenprogramm liest ihn als Formel, und kein DDE-Befehl läuft daraus. LibreOffice
liest die breiten Formen und ein Leerzeichen vor `=` ohnehin als Text; ob Excel das tut, wurde nicht geprüft, deshalb
werden beide entschärft (B-2). Zahlen werden als die einfachen Zahlen geschrieben, die sie sind, Wahrheitswerte als
`TRUE`/`FALSE`. Jedes Feld steht in Anführungszeichen: Deutsches Excel und LibreOffice trennen ein CSV am Semikolon, und
ein Text wie `x;=1+1`, ungeschützt geschrieben, würde danach ein Feld und eine Formel beginnen.

## Grenzen

Tabellendateien kommen von jedem, der hochladen oder über Samba speichern darf, deshalb wird jede wie ein Angriff
gelesen (ADR-31):

| Grenze | Wert |
|---|---|
| Teile des Zips | 2000, im Verzeichnis gezählt, bevor Gos Leser es in den Speicher liest |
| ein Teil entpackt | 100 MiB und höchstens das 200-Fache seiner gepackten Größe, vor dem Entpacken geprüft |
| alle gelesenen Teile, entpackt | 100 MiB |
| Blätter | 256 |
| Zellen mit Inhalt in einer Arbeitsmappe | 1 000 000 (eine wiederholte Zeile oder Spalte von OpenDocument zählt wie das, was sie wiederholt) |
| Zeilen, Spalten | 1 048 576, 16 384 |
| gemeinsame Zeichenfolgen | 1 000 000 |
| Text einer Zelle | 32 767 Zeichen, auch wie ein Format ihn zeigt (`@@@` zeigt einen Text dreimal) |
| Text der Zellen einer Arbeitsmappe | 100 MiB, ein Text so oft gezählt, wie er steht: eine gemeinsame Zeichenfolge oder eine wiederholte Zelle von wenigen Bytes darf ausgeschrieben nicht zu Gigabytes werden |
| behaltene verborgene Zeilen und Spalten | 2 097 152 in einer Arbeitsmappe; die hinter der letzten Zeile und Spalte mit Inhalt werden nicht behalten, weil LibreOffice die Zeilen unter dem Inhalt bis ans Blattende als verborgen schreibt |
| ein Formatcode | 255 Zeichen |
| verbundene Bereiche | 100 000 |
| Zeit, eine Arbeitsmappe zu lesen | 30 Sekunden; höchstens zwei gleichzeitig |
| Spalten einer Seite eines Rasters | 256 (der Rest als `moreCols` gezählt), damit eine weit entfernte Zelle nicht jede Ansicht so breit wie Excel macht |
| Text einer Seite eines Rasters | 8 MiB; die Zeilen darüber werden als `more` gezählt, und die nächste Seite beginnt nach den Zeilen, die die Seite hält |
| Text einer Zelle im Anker eines Bereichs | 256 Zeichen |
| als CSV ausgeschriebene Zellen eines Bereichs | 1 000 000, leere Zellen mitgezählt; ein größerer Bereich wird mit einem Satz abgelehnt |

- Eine Dokumenttyp-Deklaration in einem XML-Teil wird abgelehnt, und Gos Dekoder löst außer den fünf von XML keine
  Entität auf, sodass keine externe Entität geholt wird und keine Entität wächst.
- Eine kaputte oder eine über einer Grenze liegende Datei gibt ihren Grund; der Grund wird neben dem Blob behalten
  (`<sha>-sheet-3.err`), sie wird also nicht erneut gelesen. Auch das Gelesene wird neben dem Blob behalten
  (`<sha>-sheet-3.json.gz`, für Text `-csv-` oder `-tsv-` vor `sheet`, abgeleitet, ADR-28) und die letzten acht
  Arbeitsmappen im Speicher, höchstens etwa 256 MiB davon: Der Zwischenspeicher schätzt, was jede braucht, und wirft die
  älteste darüber hinaus, die neueste bleibt immer (B-2). Eine neue Version ist ein neuer Blob und wird neu gelesen. Zwei
  Dateien mit denselben Bytes teilen das Gelesene, aber das eine Blatt eines CSV heißt nach der Datei, für die es
  gelesen wird, nie nach der anderen.
- Eine Seite eines Rasters kostet, was die Seite kostet, egal was das Blatt enthält: Verbundene Bereiche werden an den
  Rändern der Seite abgeschnitten (eine weiterlaufende Verbindung erscheint auf der nächsten Seite als eigene leere
  Zelle), Verbindungen über Zellen, die eine andere schon abdeckt, wie sie kein Programm schreibt, werden weggelassen,
  und eine Zelle wird einmal nachgeschlagen. Auch das Ausschreiben eines Bereichs als CSV, die Suche nach der ersten
  Zeile eines Bereichs und der Aufbau des Suchtexts gehen die Zellen nur einmal durch.
- Eine Panik des Lesers wird zu einem solchen Grund.
- Jeder Text einer Datei wird in HTML escaped und im Browser als Text gesetzt.

## Suche

Die Zellen der sichtbaren Blätter der aktuellen Version gehen als Datensätze der Datei an den Suchdienst (ADR-24,
Meilisearch oder OpenSearch), mit den Lesern der Datei (ADR-29): je ein Datensatz für einen Lauf von Zeilen eines Blatts,
bis 1500 Wörter, eine Zeile je Zeile, die Zellen englisch. Ein Datensatz ist mit seinem Blatt überschrieben, sein Anker
ist `<sheet>!<range>`, etwa `Budget!A1:H12`, sodass ein Treffer das Blatt nennt und die Tabellenansicht bei seinen Zeilen
öffnet, mit markierten Wörtern.

- Verborgene Blätter, Zeilen und Spalten geben der Suche nichts.
- Die Adressen der Zellen stehen nicht im Text: Ein Code wie `E1042` fände sonst die Zelle E1042 jedes langen Blatts
  (ADR-24 sucht Codes exakt). Ein Treffer nennt den Bereich seiner Zeilen, nicht die einzelne Zelle.
- Höchstens 1 MiB Text einer Arbeitsmappe wird gegeben, wie bei jeder Datei.
- Eine Tabellendatei, die nicht als Tabellen lesbar ist, wird über den Text gefunden, den der Server liest, wie andere
  Dateien.
- Die Quelle der Suche hat ihre Version erhöht (5), sodass jeder Index einmal neu gefüllt wird; sie erhöhte sie wieder
  (8), als verbundene Bereiche und standardmäßig verborgene Zeilen neu gelesen wurden (B-2).

## Tabellen in Seiten

Ein Blatt, ein Bereich, ein definierter Name oder eine Excel-Tabelle einer Tabellendatei lässt sich in eine Seite
einbetten (M-3, ADR-31). Sie bekommt beim Wählen eine ID, die in ihrer Datei gilt, `x1`, `x2`, …, und wird als
`<file>#x3` angesprochen, etwa `/o/7k2m9q4x1c#x3`. Die Datei selbst wird dafür nie geändert: UnderDoc behält, worauf die
ID zeigt (`file_tables`, Migration 029).

| Art | Gewählt über | Durch eine neue Version verfolgt über |
|---|---|---|
| `sheet` | seinen Namen | seinen Namen; ein in Excel umbenanntes Blatt über seine Nummer (`sheetId`), wenn beide Versionen mit Excel gespeichert wurden |
| `range` | Blatt und Adresse, etwa `A1:D20` | Blatt und Adresse, gegen die erste Zeile (den Anker) geprüft; ist die Zeile gewandert, folgt der Bereich ihr |
| `name` | einen definierten Namen auf einem sichtbaren Blatt | seinen Namen (Excel und LibreOffice verschieben Namen selbst) |
| `table` | eine Excel-Tabelle oder einen Datenbankbereich von OpenDocument | ihren Namen; sie wächst mit ihren Zeilen |

```markdown
::embed{ref="7k2m9q4x1c#x3"}
VAT is :embed{ref="7k2m9q4x1c#x4"} this year.
```

- Eine Zeile `::embed{ref="<file>#x3"}` zeigt die Tabelle als Block mit Link zurück zur Datei: höchstens 200 Zeilen,
  dann ein Link zum Rest. Eine Excel-Tabelle zeigt ihre Kopfzeile als Kopf; ein Blatt, Bereich oder Name, wenn er mit
  `head` gewählt wurde.
- `:embed{ref="<file>#x4"}` in einem Absatz zeigt eine Tabelle aus einer Zelle als Wert; alles Größere sagt das an Ort
  und Stelle.
- Eine Einbettung zeigt die aktuelle Version der Datei, für jede betrachtende Person in ihrer Sprache gerendert. Hat die
  Datei eine neue Version (Speichern über Samba, Upload, Wiederherstellen, Import), wird jede Tabelle beim ersten
  Anzeigen neu gesucht:
  - **gefolgt:** Zeilen über einem Bereich eingefügt, Name oder Tabelle verschoben, Blatt in Excel umbenannt: Sie
    erscheint, mit „Gefolgt von Data!A1:B2 in Version 2“ darüber;
  - **geändert:** Die erste Zeile eines Bereichs hält andere Werte und ist nirgends sonst oder mehrfach zu finden: Sie
    erscheint mit dem Hinweis, dass ihre erste Zeile sich geändert hat, und steht in den Problemen, bis jemand, der die
    Datei bearbeiten darf, sie so behält (`POST /api/files/{id}/tables/{x}/keep`) oder die Seite neu wählt;
  - **verloren:** Blatt, Name oder Tabelle sind weg oder ihr Blatt ist jetzt verborgen: An ihrer Stelle steht „Tabelle
    Costs ist nicht mehr in data.xlsx (Version 4 vom 20.11.2026)“, nie eine leere Lücke und nie der Inhalt einer älteren
    Version. Ein in LibreOffice umbenanntes Blatt ist verloren, weil LibreOffice Blätter nach ihrem Platz nummeriert.
- Eine nicht lesbare Datei zeigt ihren Grund in jeder Einbettung.

**Rechte** (ADR-29): Eine Tabelle gehört ihrer Datei. Wer die Datei liest, liest, listet und wählt ihre Tabellen; Wählen
ändert nichts an der Datei. Da jede lesende Person wählt, behält eine Datei höchstens 10 000 Tabellen mit ID (eine
erneut gewählte behält ihre), und der Anker eines Bereichs höchstens 256 Texte zu 256 Zeichen. Wer die Seite sieht, aber
die Datei nicht lesen darf, sieht „Not to be found: <file>#x3“, ohne Zelle und ohne den Namen der Datei, des Blatts oder
der Tabelle. **Lese-Links:** Eine für einen Link eingefrorene Seite zeigt eine eingebettete Tabelle nur, wenn ihre Datei
für den Link freigegeben wurde (die Datei steht unter dem, was freizugeben ist), so wie sie beim Einfrieren war; beim
Öffnen des Links zeigt eine Tabelle, deren Datei die ersteller Person nicht mehr liest, „Not shared“, wie Anhänge einer
eingefrorenen Seite.

**Wo benutzt:** Die Datei listet die Seiten, die ihre Tabellen einbetten (`usedIn` von `GET /api/files/{id}`), jede
Tabelle, an wie vielen Stellen sie benutzt wird, und die Fakten einer Seite nennen die eingebetteten Tabellen (Art
`table`). Die Problemliste nennt jede eingebettete Tabelle, die nicht erscheint, und jeden Bereich mit geänderter erster
Zeile.

| Aufruf | Was er tut |
|---|---|
| `POST /api/files/{id}/tables {"kind", "sheet", "range", "name", "head"}` | gibt einer Tabelle ihre ID, gegen die aktuelle Version geprüft; dieselbe Tabelle erneut bekommt dieselbe ID (201 neu, 200 bekannt). Antwortet `id`, `ref`, `url`, `embed` (die Zeile zum Einfügen), `label`, `range`, `head`, `state` |
| `GET /api/files/{id}/tables` | die Tabellen der Datei mit ID, jede wie in der aktuellen Version gefunden: `state` ok, moved, changed oder lost, `moved`, `problem`, `uses` |
| `POST /api/files/{id}/tables/{x}/keep` | ein Bereich mit geänderter erster Zeile behält seinen Platz, mit seiner ersten Zeile, wie sie jetzt ist; für alle, die die Datei bearbeiten dürfen |

**Export:** Der Markdown-Export schreibt die Direktive, wie sie steht; der Export der Dateien behält die Tabellen jeder
Datei mit ihren IDs in `.underdoc-files.yaml` (`tables:`), und ein Import gibt sie zurück, beim ersten Anzeigen neu
gesucht.
