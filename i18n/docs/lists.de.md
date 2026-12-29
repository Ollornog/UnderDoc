# Listen

<p><a href="../../docs/lists.md">English</a> · <b>Deutsch</b></p>

Eine **Liste** ist eine Tabelle der Dokumente mit typisierten Feldern und Zeilen
([ADR-27](../../backlog/ADR-27-database-tables.md)): ein Objekt wie eine Seite, in einer Sammlung oder einem Ordner. Sie
hat ihren Ort, Rechte, Papierkorb und wird über ihren Titel gefunden. Listen sind das Modul `lists`
([modules.md](../../docs/modules.md)), das **standardmäßig aus** ist: Im Arbeitsbereich gibt es noch keine Ansicht einer
Liste, nur das Modell und die API (T-107).

## Felder und Werte

| Typ | Ein Wert in der API |
|---|---|
| `text` | eine Zeichenkette bis 10.000 Zeichen |
| `number` | eine Zahl |
| `date` | `"2027-01-15"` |
| `checkbox` | `true` oder `false` |
| `rating` | eine ganze Zahl von 0 bis 10 |
| `select` | eine der Auswahlen des Felds |
| `multiselect` | eine Liste von Auswahlen, jede einmal |
| `person` | die ID eines Kontos des Mandanten |

Eine Liste hat bis zu 100 Felder und 200.000 Zeilen, ein Auswahlfeld bis zu 200 Auswahlen. Der Typ eines Felds bleibt;
Name und Auswahlen lassen sich ändern. Eine weggenommene Auswahl bleibt in den Zeilen, die sie haben, bis sie geändert
werden.

Jede Fassung einer Zeile bleibt erhalten. Wer eine Zeile löscht, löscht ihren Verlauf; wer ein Feld löscht, nimmt seine
Werte aus jeder Zeile und jeder Fassung; endgültiges Löschen der Liste nimmt alles mit.

## Rechte

Es gelten die Rechte der Liste ([rights.md](../../docs/rights.md)): Wer sie liest, liest Felder, Zeilen und den Verlauf
der Zeilen (ab dem Zeitpunkt, seit dem er liest, wenn der Verlauf nicht mitgegeben wurde), wer schreiben darf, ändert
Felder und Zeilen. **Agenten lesen Listen und ändern kein Feld und keine Zeile**, weil es für eine solche Änderung noch
kein Zeichen zum Prüfen gibt; Anlegen, Umbenennen oder Löschen einer Liste folgt den Regeln jedes Objekts. Ein Link teilt eine Liste nur zum Kommentieren oder Bearbeiten, mit Konto; ein Besucher ohne Konto sieht
keine Zeilen.

Zeilen und Verlauf zählen zum Speicher des Mandanten. Über der Grenze kommt keine Zeile hinzu und keine wird geändert;
Löschen geht.

## Die API

Eine Liste entsteht wie jedes Objekt eines Moduls und wird wie jedes Objekt umbenannt, verschoben, kopiert und gelöscht.
Eine Kopie bekommt die Felder und die Zeilen im jetzigen Stand, ohne Verlauf.

| Anfrage | Was sie tut |
|---|---|
| `POST /api/objects` `{"kind":"list","title":"Orders","parent":"<id>"}` | legt eine Liste an |
| `GET /api/lists/{id}?offset=0&limit=500` | Titel, Felder, eine Seite Zeilen, Gesamtzahl und `canWrite` |
| `…&sort=<field>&desc=1&filter=<field>:<value>` | die Zeilen nach einem Feld sortiert und gefiltert, `filter` je Filter einmal |
| `POST /api/lists/{id}/fields` `{"name":"Item","type":"text","choices":[]}` | fügt ein Feld hinzu |
| `PATCH /api/lists/{id}/fields/{field}` `{"name":"Article"}` | ändert Name oder Auswahlen |
| `DELETE /api/lists/{id}/fields/{field}` | löscht ein Feld |
| `POST /api/lists/{id}/rows` `{"values":{"<field>":"Cable"}}` | fügt eine Zeile hinzu |
| `PATCH /api/lists/{id}/rows/{row}` `{"version":1,"values":{"<field>":null}}` | ändert die genannten Werte; `null` nimmt einen heraus |
| `DELETE /api/lists/{id}/rows/{row}` | löscht eine Zeile |
| `GET /api/lists/{id}/rows/{row}/history` | die Fassungen einer Zeile, neueste zuerst |

Ein Filter auf einen Text behält die Zeilen, die ihn enthalten, ohne auf Groß- und Kleinschreibung zu achten; auf eine
Mehrfachauswahl die, die ihn einschließen; auf jedes andere Feld die mit genau diesem Wert. Zeilen ohne Wert stehen in
beiden Richtungen am Ende.

Die Änderung einer Zeile nennt die Fassung, gegen die sie gemacht wurde; wurde die Zeile inzwischen geändert, ist die
Antwort 409 und nichts wird geschrieben.

## Export und Sicherung

Im Export der Kommandozeile ist eine Liste ein Verzeichnis mit `.underdoc.yaml` und `.underdoc-list.json`
([export.md](../../docs/export.md)): ihre Felder, ihre Zeilen mit Verlauf, Personen mit ihrem Login. Eine
Wiederherstellung bringt alles zurück; ein einfaches `underdoc import` bringt die Zeilen im jetzigen Stand, wie bei
Seiten. Jeder Wert wird wie in der API geprüft; eine Person ohne Konto dort wird weggelassen und genannt. Das Zip aus dem
Web lässt Listen weg, wie jedes Objekt eines Moduls, und nennt sie in `.left-out.txt`.
