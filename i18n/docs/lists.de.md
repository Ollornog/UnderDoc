# Listen

<p><a href="../../docs/lists.md">English</a> · <b>Deutsch</b></p>

Eine **Liste** ist eine Tabelle der Dokumente mit typisierten Feldern und Zeilen
([ADR-27](../../backlog/ADR-27-database-tables.md)): ein Objekt wie eine Seite, in einer Sammlung oder einem Ordner. Sie
hat ihren Ort, Rechte, Papierkorb und wird über ihren Titel und den Text ihrer Zeilen gefunden
([search.md](search.de.md#was-gefunden-wird)). Listen sind das Modul `lists` ([modules.md](modules.de.md)), das
**standardmäßig aus** ist: Ein Administrator schaltet es ein.

## Im Arbeitsbereich

**Neu** in einer Sammlung oder einem Ordner bietet eine Liste an; sie öffnet sich als Raster in ihrem Fenster (T-108). Das
Raster zeigt zuerst 500 Zeilen und auf Wunsch mehr.

- **Feld hinzufügen** mit Name und Typ; bei einem Auswahlfeld die Auswahlen, durch Kommas getrennt.
- **Zeile hinzufügen** und **Bearbeiten** öffnen die Zeile in einem Formular. Geschrieben wird nur, was geändert wurde; hat
  inzwischen jemand anderes die Zeile geändert, sagt das Formular es und nichts wird geschrieben.
- **Löschen** fragt an Ort und Stelle nach; die Zeile kommt in den [Papierkorb der Liste](#der-papierkorb-einer-liste).
- Ein Klick auf den Kopf einer Spalte sortiert danach, ein zweiter dreht die Ordnung um, ein dritter bringt die Ordnung der
  Liste zurück.
- Die Eingaben unter den Köpfen filtern die Zeilen, bestätigt mit Enter oder beim Verlassen.
- **Rename** im Kopf einer Spalte gibt dem Feld einen neuen Namen und einem Auswahlfeld seine Auswahlen (T-140); sein Typ
  bleibt. **←** und **→** verschieben es, und **Delete** fragt erst an Ort und Stelle nach; das Feld kommt mit seinen
  Werten in den Papierkorb der Liste.
- **Trash (n)** zeigt, was gelöscht wurde, von wem und wann, jeweils mit **Restore**; **Empty the trash** fragt an Ort und
  Stelle nach und steht für wen bereit, der die Liste löschen darf.
- Eine Liste, die in zwei Fenstern offen ist, behält in jedem ihre eigene Ordnung und ihre eigenen Filter (T-142); eine
  Änderung in einem zeigt sich in beiden.

Wer die Liste nur lesen darf, sortiert und filtert sie und bekommt keinen Weg, sie zu ändern, auch nicht ihre Felder.

Die Oberfläche selbst ist bisher englisch.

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

Jede Fassung einer Zeile bleibt erhalten. Eine gelöschte Zeile und ein gelöschtes Feld warten im
[Papierkorb der Liste](#der-papierkorb-einer-liste); endgültiges Löschen der Liste nimmt alles mit.

## Der Papierkorb einer Liste

Wer eine Zeile oder ein Feld löscht, legt es in den Papierkorb der Liste (T-184). Was dort liegt, zeigt sich nirgends
sonst: nicht in den Zeilen, ihrem Verlauf oder ihren Hinweisen, nicht in einer Kopie, einem Export oder einer Sicherung.

- **Restore** bringt eine Zeile mit jeder Fassung und ihrem Hinweis auf KI zurück, ein Feld mit seinen Werten in jeder
  Zeile und jeder Fassung, auch in denen, die inzwischen entstanden, und mit seinem Hinweis. Ein Feld, dessen Namen
  inzwischen ein anderes trägt, kommt zurück, sobald eines davon umbenannt ist.
- **Die Frist.** Nach 30 Tagen ist es endgültig weg; wer die Instanz betreibt, stellt das mit `UNDERDOC_LIST_TRASH_DAYS`
  ein. Der Papierkorb einer Liste in einem archivierten Bereich wartet, die Archivzeit zählt nicht; ebenso der einer
  Liste, die selbst im Papierkorb liegt.
- **Empty the trash** nimmt alles darin, was die Person sieht, bis zu dem Zeitpunkt, an dem sie es sah, endgültig weg.
- **Wer.** Wer die Liste ändern darf, sieht den Papierkorb, löscht und stellt wieder her; das Leeren braucht zusätzlich
  das Recht **delete** und den Browser. Ein Agent löscht auch, mit einem eigenen Hinweis (siehe
  [Änderungen durch Agenten](#änderungen-durch-agenten)), sieht den Papierkorb aber nicht, stellt nichts wieder her und
  leert ihn nicht. Wo [nur Agenten schreiben](rights.de.md#wer-hier-schreibt), sieht eine Person den Papierkorb
  und prüft und nimmt zurück, was ein Agent gelöscht hat; was eine Person dort gelöscht hat, bleibt, und löschen kann
  dort nur ein Agent. Wer eine Zeile oder ein Feld zurücknimmt, das ein Agent angelegt hat, legt es ebenfalls in den
  Papierkorb, als hätte er es gelöscht, mit seinem Hinweis; Wiederherstellen bringt es zurück, wie es war (T-185). Wer die Liste erst liest, seit etwas gelöscht wurde,
  sieht es nicht und stellt es nicht wieder her (T-67).

## Rechte

Es gelten die Rechte der Liste ([rights.md](rights.de.md)): Wer sie liest, liest Felder, Zeilen und den Verlauf
der Zeilen (ab dem Zeitpunkt, seit dem er liest, wenn der Verlauf nicht mitgegeben wurde), wer schreiben darf, ändert
Felder und Zeilen. **Agenten fügen Felder und Zeilen mit dem Hinweis auf KI hinzu und ändern sie**
([unten](#änderungen-durch-agenten)), löschen aber keine; Anlegen, Umbenennen oder Löschen einer Liste folgt den Regeln
jedes Objekts. Ein Link teilt eine Liste nur zum Kommentieren oder Bearbeiten, mit Konto; ein Besucher ohne Konto sieht
keine Zeilen.

Zeilen und Verlauf zählen zum Speicher des Mandanten, auch die im Papierkorb, bis sie endgültig weg sind. Über der Grenze
kommt keine Zeile hinzu und keine wird geändert; Löschen geht, und das Leeren des Papierkorbs gibt frei, was er hielt.

**Bekannte Grenze der Suche:** Eine Liste gibt dem Index höchstens 1 MiB an Werten, die ersten Zeilen zuerst. Was die
Zeilen danach enthalten, wird nicht gefunden, und nichts weist darauf hin.

## Änderungen durch Agenten

Ein Agent (OAuth, ein Schlüssel, ein App-Passwort) fügt Zeilen und Felder hinzu und ändert sie, wo seine Person schreiben
darf und der Bereich Agenten zulässt (T-129, [ADR-33](../../backlog/ADR-33-ai-documentation-and-human-documentation.md)),
so wie er Blöcke einer Seite schreibt: über die API oder, solange das Modul an ist, über die MCP-Werkzeuge `read_list`
und `change_list` (T-153, [mcp.md](mcp.de.md#werkzeuge)); Felder verschiebt er auch, und Zeilen und Felder legt er in
den Papierkorb der Liste (T-185).

- **Der Hinweis.** Jede Zeile und jedes Feld, das ein Agent hinzufügte oder änderte, zeigt im Raster in Worten *Added by
  AI, not checked* oder *Changed by AI, not checked*, für wen der Agent arbeitete und wann; eine geänderte Zeile nennt,
  was sie vorher enthielt, ein umbenanntes Feld seinen Namen davor. Die Leiste des Rasters zählt die Zeilen mit Hinweis.
  Jede Fassung einer Zeile weiß, ob ein Agent sie schrieb (`agent` im Verlauf, aus der Anmeldung der Anfrage, Migration
  117).
- **Checked und Take back.** Wer die Liste ändern darf, markiert eine Änderung im Browser als *Checked* (der Hinweis geht,
  die Werte bleiben) oder nimmt sie zurück: Eine Zeile bekommt die Werte davor als neue Fassung der Person, eine vom
  Agenten hinzugefügte Zeile geht, ein Feld bekommt Name und Auswahlen zurück, und ein vom Agenten hinzugefügtes Feld
  geht, solange keine Zeile einen Wert darin hat (sonst löscht die Person es selbst). Beides nennt die gesehene Änderung
  (`{"version": n}`); eine neuere wird abgelehnt (409). Werte älter als der Horizont der Person (T-67) werden weder
  gezeigt noch zurückgebracht. Eine eigene Änderung der Person an einer Zeile oder einem Feld beendet den Hinweis; eine,
  die nichts ändert, lässt ihn.
- **Löschen und Verschieben.** Ein Agent verschiebt ein Feld und legt eine Zeile oder ein Feld in den Papierkorb der
  Liste (T-185). Eine Reihenfolge trägt keinen Hinweis, sie ändert weder Namen noch Werte. Eine Löschung zeigt im
  Papierkorb *Von KI gelöscht, nicht geprüft*, die Leiste des Rasters zählt sie, und der Suchfilter *KI-Änderungen zu
  prüfen* nennt die Liste; **Geprüft** lässt sie ohne Hinweis im Papierkorb, **Zurücknehmen** stellt sie wieder her. Ob
  ein Agent gelöscht hat, kommt aus der Anmeldung der Anfrage (`deleted_agent`, Migration 149). Beides ist Schreiben der
  Liste: ein Verbot von **write** für die Gruppe Agenten auf der Liste oder einem Ort darüber, ein Ort nur für Menschen
  und ein geprüfter Ort halten einen Agenten davon ab. Ein Agent stellt nichts wieder her und leert den Papierkorb nicht.
- **Geprüfte Orte.** An einem [geprüften Ort](page-kinds.de.md#geprüfte-ordner) ändert ein Agent keine Liste, und eine
  Liste mit Feldern oder Zeilen, die er dorthin kopiert, wird beim Speichern der Kopie abgelehnt.
- **Kopien.** Kopieren ist kein Prüfen: Die Kopie einer Liste behält die Hinweise, jede Zeile und jedes Feld neu in der
  Kopie; eine Kopie durch einen Agenten markiert jede Zeile und jedes Feld (T-128).
- **Zu prüfen.** Eine Liste mit Hinweis findet der Filter *AI changes to check* der Suche (T-152), für alle, die sie
  lesen, solange das Modul an ist. Der [Eingang](page-kinds.de.md#die-inbox) führt sie einmal, für alle, die sie ändern
  dürfen (T-169).

## Die API

Eine Liste entsteht wie jedes Objekt eines Moduls und wird wie jedes Objekt umbenannt, verschoben, kopiert und gelöscht.
Eine Kopie bekommt die Felder und die Zeilen im jetzigen Stand, ohne Verlauf.

| Anfrage | Was sie tut |
|---|---|
| `POST /api/objects` `{"kind":"list","title":"Orders","parent":"<id>"}` | legt eine Liste an |
| `GET /api/lists/{id}?offset=0&limit=500` | Titel, Felder, eine Seite Zeilen, Gesamtzahl, `canWrite`, `canCheck`, `marked` und der Hinweis auf KI als `ai` an Zeilen und Feldern |
| `…&sort=<field>&desc=1&filter=<field>:<value>` | die Zeilen nach einem Feld sortiert und gefiltert, `filter` je Filter einmal |
| `POST /api/lists/{id}/fields` `{"name":"Item","type":"text","choices":[]}` | fügt ein Feld hinzu |
| `PATCH /api/lists/{id}/fields/{field}` `{"name":"Article"}` | ändert Name oder Auswahlen |
| `DELETE /api/lists/{id}/fields/{field}` | legt ein Feld in den Papierkorb der Liste |
| `POST /api/lists/{id}/fields/{field}/move` `{"after":"<field>"}` | stellt ein Feld hinter ein anderes, mit `""` an den Anfang; nicht durch einen Agenten |
| `POST /api/lists/{id}/rows` `{"values":{"<field>":"Cable"}}` | fügt eine Zeile hinzu |
| `PATCH /api/lists/{id}/rows/{row}` `{"version":1,"values":{"<field>":null}}` | ändert die genannten Werte; `null` nimmt einen heraus |
| `DELETE /api/lists/{id}/rows/{row}` | legt eine Zeile in den Papierkorb der Liste |
| `GET /api/lists/{id}/trash?offset=0` | der Papierkorb: eine Seite Zeilen, `rowCount`, die Felder, `days`, `canEmpty` und `now` |
| `POST /api/lists/{id}/trash/rows/{row}/restore`, `…/trash/fields/{field}/restore` | holt eine Zeile oder ein Feld zurück |
| `POST /api/lists/{id}/trash/rows/{row}/check`, `…/trash/fields/{field}/check` | markiert eine Löschung durch einen Agenten als geprüft; sie bleibt im Papierkorb (T-185) |
| `POST /api/lists/{id}/trash/empty` `{"before":"<now>"}` | nimmt endgültig, was beim Lesen im Papierkorb lag |
| `GET /api/lists/{id}/rows/{row}/history` | die Fassungen einer Zeile, neueste zuerst, jede mit `agent` |
| `POST /api/lists/{id}/rows/{row}/check` `{"version":3}` | markiert die Änderung der Agenten an einer Zeile als geprüft |
| `POST /api/lists/{id}/rows/{row}/takeback` `{"version":3}` | nimmt sie zurück |
| `POST /api/lists/{id}/fields/{field}/check`, `…/takeback` `{"version":1}` | dasselbe für ein Feld |

Ein Filter auf einen Text behält die Zeilen, die ihn enthalten, ohne auf Groß- und Kleinschreibung zu achten; auf eine
Mehrfachauswahl die, die ihn einschließen; auf jedes andere Feld die mit genau diesem Wert. Ein nie angehaktes Kästchen gilt als nicht angehakt. Zeilen ohne Wert stehen in
beiden Richtungen am Ende.

Die Änderung einer Zeile nennt die Fassung, gegen die sie gemacht wurde; wurde die Zeile inzwischen geändert, ist die
Antwort 409 und nichts wird geschrieben.

## Export und Sicherung

Der Papierkorb einer Liste steht in keinem Export und keiner Sicherung, wie der Papierkorb der Objekte. Im Export der Kommandozeile ist eine Liste ein Verzeichnis mit `.underdoc.yaml` und `.underdoc-list.json`
([export.md](export.de.md)): ihre Felder, ihre Zeilen mit Verlauf, Personen mit ihrem Login. Die Sicherung trägt
auch, welche Fassung einer Zeile ein Agent schrieb (`"agent": true`), und die offenen Änderungen der Agenten (T-151):
`open` an einer Zeile mit `base` (die Fassung davor, `null`, wo ein Agent die Zeile anlegte), `head`, `for` als Login,
`at` und `wider`, und `open_fields` für die Felder mit `made`, `name` und `choices` von davor. Eine Wiederherstellung
behält sie, so dass eine Person sie weiter prüft oder zurücknimmt; fehlt die Fassung davor in der Sicherung, bleibt der
Hinweis an der Zeile im jetzigen Stand, und die Wiederherstellung nennt das. Eine Wiederherstellung bringt alles zurück; ein einfaches `underdoc import` bringt die Zeilen im jetzigen Stand, wie bei
Seiten. Jeder Wert wird wie in der API geprüft; eine Person ohne Konto dort wird weggelassen und genannt. Das Zip aus dem
Web lässt Listen weg, wie jedes Objekt eines Moduls, und nennt sie in `.left-out.txt`.
