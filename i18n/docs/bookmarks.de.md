# Lesezeichen

<p><a href="../../docs/bookmarks.md">English</a> · <b>Deutsch</b></p>

Das Modul **Lesezeichen** (`bookmarks`, standardmäßig aus, [ADR-38](../../backlog/ADR-38-one-small-interface-for-modules.md))
ergänzt die Dokumente um die Objektart **Lesezeichen** (M-25, T-118, T-119). Ein Lesezeichen ist ein Objekt im Baum wie
eine Seite: Es hat Titel, Tags und Ort, wird geteilt, verschoben, dupliziert (mit seiner Adresse, B-49) und gelöscht wie jedes Objekt und liegt in einer
Sammlung, einem Ordner oder den privaten Notizen einer Person. Darin steckt nichts. Zum Lesezeichen machen es seine
Adresse und eine Beschreibung.

- **Von der verlinkten Seite wird nichts geladen**: keine Vorschau, kein Symbol, kein Titel. UnderDoc behält, was die
  Person getippt hat oder was die Datei des Browsers sagte, sonst nichts.
- **Eine Adresse ist ein einfacher Weblink**: `http` oder `https`, ohne Benutzername oder Passwort, höchstens 4096
  Zeichen. Eine Adresse mit `javascript:`, `data:`, `file:` oder `place:` wird abgelehnt, von der API und von der Tabelle
  selbst. Die Beschreibung hat höchstens 4000 Zeichen.
- **Ausgeschaltet** sind die Lesezeichen aus dem Baum, der Suche und ihren Türen verschwunden (404), und nichts davon wird
  angefasst; wieder eingeschaltet sind sie da, wie sie waren.

## Im Arbeitsbereich

**Neu** an einer Sammlung oder einem Ordner legt ein Lesezeichen an (Gruppe Module). Es öffnet sich in einem Tab: seine
Adresse als Link, der die Seite in einem neuen Tab öffnet, ohne ihr zu sagen, woher der Klick kam
(`rel="noopener noreferrer"`, kein Referrer), seine Beschreibung als Text und ein Formular, um beides zu ändern. Das
Zahnrad einer Sammlung, eines Ordners oder einer Seite exportiert die Lesezeichen darunter, importiert darunter eine
Datei eines Browsers und öffnet dann den Ordner, den der Import angelegt hat
(`internal/web/modassets/bookmarks/script.js`).

## Die API

Ein Lesezeichen wird wie jedes Objekt eines Moduls angelegt, `POST /api/objects` mit
`{"kind":"bookmark","title":…,"parent":…}`, und bekommt danach seine Adresse. Titel und Tags ändern sich wie bei jedem
Objekt.

| Tür | Was |
| --- | --- |
| `GET /api/bookmarks/{id}` | das Lesezeichen: Titel, Adresse, Beschreibung, Tags, wann der Browser es angelegt hat |
| `PUT /api/bookmarks/{id}` | `{"url":…,"note":…}`: Adresse und Beschreibung, für wen es ändern darf |
| `POST /api/objects/{id}/import-bookmarks` | eine Datei eines Browsers als Formular (`file`, `title`), siehe unten |
| `GET /api/objects/{id}/bookmarks` | die Lesezeichen unter einem Objekt als Datei, die Browser importieren |

## Import und Export

Jeder Browser exportiert seine Lesezeichen als eine HTML-Datei im Netscape-Format. **Importieren** (Neu an einer
Sammlung, einem Ordner oder einer Seite) legt unter diesem Ort einen Ordner an, mit den Ordnern und Lesezeichen der
Datei, in ihrer Reihenfolge, mit ihren Tags und dem Datum, an dem sie entstanden sind.

- Er wird abgelehnt wie jeder Import an einen Ort (`MayImportInto`, wie bei einem Zip mit Markdown,
  [docs/export.md](export.de.md)): Nur wer dort anlegen darf, importiert, nie ein Agent oder ein App-Passwort, nie
  ein Besucher eines Freigabelinks; der Ordner erbt die Rechte seines Orts, und nichts in der Datei vergibt ein Recht.
- Ein Link, den die Person schon als Lesezeichen liest oder der früher in der Datei vorkam, wird ausgelassen und als
  bekannt gezählt; zwei Adressen sind derselbe Link, wenn sie sich nur im Fragment oder im Schrägstrich am Ende
  unterscheiden.
- Ein Link, der kein einfacher Weblink ist (`javascript:`, `place:`, `data:`, einer mit Passwort), wird ausgelassen und
  genannt.
- Ein Ordner ohne Titel heißt „Untitled folder“, ein Lesezeichen ohne Titel bekommt seine Adresse; Steuerzeichen werden
  entfernt, und ein Tag, das hier keines ist, wird ausgelassen, das Lesezeichen und seine anderen Tags nicht.
- **Grenzen** stoppen eine feindliche Datei, bevor etwas entsteht: 20 MiB, 5000 Einträge, Ordner 16 tief, Titel mit 200
  und Beschreibungen mit 4000 Zeichen, 32 Tags mit 64 Zeichen.

**Export** schreibt die Lesezeichen unter einem Objekt, die die Person liest, als solche Datei, die Ordner als Ordner;
Seiten und alles andere, was kein Lesezeichen ist, bleiben weg, ein Ordner nur dort, wo er ein Lesezeichen enthält. Die
Datei wird zum Speichern gesendet, nie als Seite von UnderDoc gezeigt (`Content-Security-Policy: sandbox`). Exportiert
und wieder in einen leeren Ort importiert ist es dieselbe Datei.

## Sicherung

Die eigene Sicherung von UnderDoc (`underdoc export`, [docs/export.md](export.de.md#aufbau)) trägt jedes
Lesezeichen als Objekt seiner Sammlung, mit Art, Titel, Beschreibung und Tags, und daneben in
`.underdoc-bookmarks.json` seine Adresse, Beschreibung und sein Datum, in Sammlungen wie in privaten Notizen. Eine
Wiederherstellung gibt jedem seine Adresse zurück, auch wo das Objekt eine neue ID bekommt; eine, die kein einfacher
Weblink ist, kommt ohne Adresse an und wird genannt. Das Zip des Webs trägt die Objekte ohne ihre Adressen; um
Lesezeichen in einen Browser zu bringen, nutze den Export oben.
