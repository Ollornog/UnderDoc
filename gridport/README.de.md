# gridport

[English](README.md)

gridport liest Tabellendokumente als Tabellen, in Go, mit nichts als der Standardbibliothek: SpreadsheetML (`.xlsx`,
`.xlsm`), OpenDocument (`.ods`) sowie CSV und TSV. Es ist für Server geschrieben, die hochgeladene Dateien lesen, darum
gilt jede Datei als Angriff: Der Leser hält an Grenzen für Größe, Anzahl und Zeit an und sagt, warum, statt den
Speicher zu erschöpfen.

- **Nur lesen, wie gespeichert.** Zellen tragen die Werte, die ihr Programm gespeichert hat; keine Formel wird
  berechnet (eine ohne Ergebnis gespeicherte Formel ist eine Zelle der Art `Uncomputed`). OpenDocument hält neben jedem
  Wert den angezeigten Text, und gridport behält ihn.
- **Zahlenformate werden dargestellt.** Die Formatcodes von SpreadsheetML (ECMA-376, Teil 1, 18.8.30 und 18.8.31)
  erscheinen in einer Sprache (`English`, `German` oder `LangOf` eines `Accept-Language`-Kopfs), geprüft gegen die
  Anzeige von LibreOffice (`testdata/libreoffice`).
- **Ausgeblendetes bleibt ausgeblendet.** Ausgeblendete Blätter behalten ihren Namen, nie ihre Zellen; ausgeblendete
  Zeilen und Spalten werden aufgeführt und fehlen in jedem Raster und jeder CSV. Ausblenden ist kein Schutz: Wer die
  Datei hat, kann sie lesen.
- **Makros werden nie geöffnet**, und eine Datei, die einen XML-Dokumenttyp erklärt, wird abgelehnt.
- **Ein Raster zum Zeigen und eine CSV zum Weitergeben.** `Workbook.Grid` legt ein Rechteck aus, wie es erscheint
  (sichtbare Zeilen und Spalten, verbundene Zellen überspannend, Seiten von Zeilen); `WriteCSV` schreibt ein Rechteck
  als CSV, jedes Feld in Anführungszeichen und jeder Text entschärft, den ein Tabellenprogramm als Formel läse
  (`Defuse`).

Stand: Version 0, im Repository von [UnderDoc](https://github.com/Ollornog/UnderDoc), das es nutzt; noch nicht als
eigenes Modul veröffentlicht. Es schreibt auch neue `.xlsx`- und `.ods`-Dateien (unten).

## Nutzung

Das Beispiel und die API-Übersicht stehen in der [englischen Fassung](README.md#use); Bezeichner und Code sind
dieselben.

Die JSON-Form eines `Workbook` gehört zur API: Ein Programm darf das Gelesene aufheben und wieder laden, ohne die Datei
erneut zu lesen. Ihre Feldnamen bleiben innerhalb einer Hauptversion gleich.

## Grenzen

Eine Arbeitsmappe hat höchstens 256 Blätter, eine Million Zellen mit Inhalt, eine Million gemeinsame Texte, 100.000
verbundene Bereiche, je 10.000 Namen und Tabellen, 65.536 Stile und 1.000 eigene Formate, 100 MiB Text in ihren Zellen
(ein Text zählt so oft, wie er steht; ein gemeinsamer Text in einer Million Zellen zählt eine Million Mal) und doppelt
so viele ausgeblendete Zeilen und Spalten wie Excel Zeilen hat. Ein Paket hat höchstens 2.000 Teile, keiner entpackt mehr
als 200-mal größer als gepackt, alle zusammen höchstens 100 MiB; sein Verzeichnis wird gezählt, bevor Gos Zip-Leser es
liest (`ZipParts`). Eine Zelle hält höchstens 32.767 Zeichen, ein Formatcode 255. Eine Seite eines Rasters hält
höchstens 256 Spalten und 8 MiB Text; eine CSV deckt höchstens eine Million Zellen ab. Das Lesen endet mit seinem
Kontext; geben Sie ihm eine Frist. Eine Panik des Lesers wird zu `ErrUnreadable`.

Die Tests halten jede Grenze gegen eine Datei, die sie brechen soll: Zip-Bomben, zu viele Teile, ein Verzeichnis, das
über seine Anzahl lügt, Entitäten, ein gemeinsamer Text in jeder Zelle, ein Format aus 255 `@`, ein Verbund so groß wie
das Blatt, eine einzelne Zelle in `XFD1048576`, jede Zeile ausgeblendet, eine Spalte 500-mal ausgeblendet
(`defence_test.go`, `attack_test.go`, `leftovers_test.go`, `zip_test.go`).

## Testdateien

`testdata/libreoffice` hält eine von LibreOffice erzeugte Arbeitsmappe (Zahlenformate, Daten, Formeln mit Ergebnis, ein
Fehler, verbundene Zellen, eine ausgeblendete Zeile, Spalte und ein ausgeblendetes Blatt, Namen und ein Datenbankbereich)
als `.xlsx`, `.ods` und `.csv` sowie die Anzeige von LibreOffice je Zelle, englisch und deutsch.
`tools/libreoffice/run.sh fixtures` erzeugt sie mit `tools/libreoffice/make.py` in einem Container mit LibreOffice und
`python3-uno` (`tools/libreoffice/Dockerfile`); `VERSION` nennt die LibreOffice-Version.

`testdata/libreoffice/written` hält die Dateien, die gridport aus den sichtbaren Zellen der Testdatei und aus rund fünfzig
Zahlenformaten schreibt (`accept_test.go`), als `.xlsx` und als `.ods` englisch und deutsch, und was LibreOffice zeigt,
wenn es sie öffnet: den Text jeder Zelle, ob sie einen Wert oder einen Text hält, und den Wert.
`tools/libreoffice/run.sh accept` schreibt die Dateien neu und lässt LibreOffice sie öffnen; nötig, wenn sich das
Schreiben ändert, denn `TestWrittenFilesAcceptedByLibreOffice` schlägt fehl, sobald gridport andere Dateien schreibt als
die abgenommenen. Der Test führt auf, wo LibreOffice eine Zelle anders zeigt als gridport und warum (`knownDifference`):
ein Ziffernleerzeichen für `?`, die Seriennummern vor dem 1. März 1900, abgeschnittene statt gerundete Sekunden, ein
halber Nenner zur geraden Zahl gerundet und die deutschen Formen von LibreOffice für `/` in Daten, `AM/PM` und `%`;
gridport hält sich dort an Excel.

## Schreiben

gridport schreibt neue Dateien mit Werten, für Daten, die ein Programm verlassen; bestehende Dateien bearbeiten ist
kein Ziel.

- `WriteXLSX` schreibt die sichtbaren Blätter als SpreadsheetML: Texte als Inline-Texte, Zahlen mit ihrem Zahlenformat,
  Wahrheitswerte; ein Fehler oder ein von OpenDocument angezeigter Text als Text, eine Formel ohne Ergebnis als nichts.
  Blattnamen werden so angepasst, wie Excel sie nimmt (31 Zeichen, keines von `[]:*?/\`, jeder einmal).
- `WriteODS` schreibt sie als OpenDocument: Texte mit ihren Leerzeichen, Tabulatoren und Zeilen, Wahrheitswerte und
  Zahlen als Zahlen mit dem Zahlenstil ihres Formats in der angegebenen Sprache (ODF 1.3, 16.29: Zahlen, Prozente,
  wissenschaftliche Zahlen, Brüche, Daten und Zeiten, die Abschnitte eines Formats so verbunden, wie LibreOffice sie
  verbindet), daneben der Text, den sie zeigen. Was OpenDocument nicht so halten kann, wie gridport es zeigt, wird als
  der Text geschrieben, den es zeigt: ein Format mit Bedingung (`[<100]`), `?` zwischen den Ziffern, Zeichen zwischen
  ihnen (`000-000`), `General` zwischen Zeichen, ein Bruch ohne ganzen Teil, `mmmmm`, `a/p`, `AM/PM` mit
  Sekundenbruchteil in einer anderen Sprache als Englisch und ein Datum vor dem 1. März 1900, das das System von 1900
  mit seinem 29. Februar zählt.
- Ein Text wird immer als Text geschrieben: Ein Text, der mit `=` beginnt, wird in XLSX und ODS nie zur Formel. Nur CSV
  braucht `Defuse`, das `WriteCSV` anwendet.
- `Workbook.Extract` nimmt die sichtbaren Zellen eines Rechtecks als neue Arbeitsmappe, wie `WriteCSV` sie schreibt
  (ausgeblendete Zeilen und Spalten fehlen, der Rest rückt ab A1 zusammen, ohne Verbünde, Namen und Tabellen);
  `FromRows` macht eine Arbeitsmappe aus Textzeilen, ein Text, der eine schlichte Zahl ist, wird zur Zahl. Beide halten
  die Grenzen des Lesens ein.

Die Tests lesen die geschriebenen Dateien zurück; jede Zelle der LibreOffice-Testdatei erscheint so, wie LibreOffice sie
zeigte (`write_test.go`), und LibreOffice öffnet sie als Zahlen mit ihren Werten und zeigt sie wie gridport (Testdateien,
oben).

## Umzug in ein eigenes Repository

gridport ist so gebaut, dass der Umzug ein reines Verschieben ist: Der Modulpfad ist schon
`github.com/Ollornog/gridport`, es importiert nur die Standardbibliothek (`TestOnlyTheStandardLibrary`), und UnderDoc
importiert es unter diesem Pfad, mit `replace github.com/Ollornog/gridport => ./gridport` in seiner `go.mod`. Ob und
wann es umzieht, entscheidet der Maintainer. Die Schritte:

1. Repository `Ollornog/gridport` (MIT) anlegen, mit den üblichen Dateien der öffentlichen Repositories des
   Maintainers (CI auf `ubuntu-latest` mit `go vet`, staticcheck, govulncheck und `go test -race`, Dependabot für
   GitHub Actions und Go, `SECURITY.md`, Branch-Schutz).
2. Historie mitnehmen: In UnderDoc `git subtree split --prefix=gridport -b gridport-split`, diesen Zweig als `main`
   ins neue Repository pushen. (Die Historie vor dem Herauslösen liegt unter `internal/sheet` von UnderDoc; nur mit
   `git filter-repo` mitnehmen, wenn sie gewünscht ist.)
3. Dort die erste Version taggen (`v0.1.0`).
4. In UnderDoc: `gridport/` entfernen, die `replace`-Zeile, `COPY gridport` im `Dockerfile` und die `!gridport`-Zeilen
   der `.dockerignore`, den Dependabot-Eintrag für `/gridport`, `scripts/check-gridport.sh` und seinen Schritt in
   `scripts/check.sh`; dann
   `go get github.com/Ollornog/gridport@v0.1.0` und `go mod tidy`. Kein Import ändert sich. `cmd/golicenses` führt
   gridport dann mit seiner Version auf wie jedes andere Modul.
5. LibreOffice zieht mit: `tools/libreoffice/run.sh` baut sein eigenes Abbild (`tools/libreoffice/Dockerfile`, die
   Basis für den `docker`-Eintrag von Dependabot); UnderDoc behält nur das Abbild seiner T-1-Messung.

## Lizenz

MIT, siehe [LICENSE](LICENSE). gridport nutzt nur die Go-Standardbibliothek (BSD-3-Clause, die Lizenz von Go selbst),
die jedes Go-Programm mitbringt; es fügt keinen fremden Code und keinen Hinweis außer dem eigenen hinzu.
