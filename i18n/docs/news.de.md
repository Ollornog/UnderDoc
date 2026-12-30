# News

<p><a href="../../docs/news.md">English</a> · <b>Deutsch</b></p>

Das Modul **News** (`news`, standardmäßig aus) ergänzt die Ansicht **News**: Feeds (RSS 2, RSS 1 und Atom), die jede
Person für sich abonniert (M-26, T-120, T-121,
[ADR-40](../../backlog/ADR-40-the-server-fetches-feeds-through-an-allowlist-of-its-own.md)).

- **Ein Abonnement gehört der Person.** Niemand sonst sieht es, seine Einträge oder was gelesen wurde, auch kein
  Administrator; ein Agent der Person liest sie, abonniert aber nichts, denn ein Abonnement lässt den Server nach draußen
  greifen.
- **Der Server holt nach Zeitplan**, nie wegen einer Anfrage: alle 30 Minuten, einmal für alle, die dieselbe Adresse
  abonniert haben, vier Feeds gleichzeitig und je Host einen nach dem anderen, jeweils höchstens 2 MiB. Ein Feed, der
  scheitert, wartet eine Stunde, verdoppelt bis zu einem Tag, und behält seine letzten Einträge. `ETag` und
  `Last-Modified` werden gesendet, `Retry-After` wird eingehalten.
- **Nur aus der Liste der Feed-Ziele** (`UNDERDOC_FEED_TARGETS`, [connectors.de.md](connectors.de.md#feeds-haben-eine-eigene-liste)):
  Eine Adresse, die die Liste nicht erlaubt, wird beim Abonnieren abgelehnt, und die Verbindung prüft jede Adresse, zu
  der ein Name auflöst, und jede Umleitung erneut. Ohne die Liste holt der Server nichts, und niemand abonniert.
- **Einträge sind Text.** Ein Titel, ein Link (ein einfacher Weblink, sonst keiner), eine Zusammenfassung als reiner Text
  und ein Datum; kein HTML, kein Bild, nichts wird von der Seite des Feeds geladen. Die neuesten 500 eines Feeds bleiben.
- **Das Protokoll** nennt, was der Server geholt hat, nur als Host und Anzahl, in einer eigenen Klasse, `feeds`, die
  jeder Mandant 30 bis 3650 Tage behält, standardmäßig ein Jahr, wie das Audit (ADR-40, Migration 115,
  [rights.md](../../docs/rights.md#the-log)).

## Im Arbeitsbereich

Der Eintrag News in nav1 zählt die ungelesenen Einträge aller Feeds. Sein nav2 führt die Feeds auf, jeden mit seiner Zahl
ungelesener Einträge, und „Feed abonnieren“, das ein Formular öffnet; eine abgelehnte Adresse sagt, warum. nav3 führt die
Einträge eines Feeds auf, die ungelesenen markiert, mit „Alle als gelesen markieren“ und „Abbestellen“ (zweimal
geklickt). Ein Eintrag öffnet sich in einem Tab als Text, mit Datum, Zusammenfassung und einem Link, der seine Seite in
einem neuen Tab öffnet; geöffnet zählt er als gelesen, und „Als ungelesen markieren“ nimmt das zurück
(`internal/web/modassets/news/script.js`). Die Adresse eines Eintrags (`/o/news:<feed>/<entry>`, als ein Segment
prozentkodiert) öffnet ihn nach einem Neuladen wieder, ebenso ein Tab davon in der Fensteraufteilung.

## Die API

| Tür | Was |
| --- | --- |
| `GET /api/feeds` | die Abonnements der Person, jedes mit Titel, Seite, letztem Abruf, Problem und Zahl ungelesener Einträge |
| `POST /api/feeds` | `{"url":…,"title":…}`: abonnieren; 400 bei einer Adresse, die kein Feed oder nicht erlaubt ist, 409 ab 200 |
| `DELETE /api/feeds/{feed}` | ein Abonnement beenden |
| `GET /api/feeds/{feed}/entries` | seine Einträge, die neuesten zuerst (`limit`, höchstens 500) |
| `POST /api/feeds/{feed}/read` | `{"entries":[…],"all":false,"read":true}`: Einträge als gelesen oder ungelesen markieren |

## Sicherung

Die eigene Sicherung von UnderDoc trägt jedes Abonnement mit seinen Einträgen und dem Gelesenen, nach dem Login seiner
Person (`.underdoc-feeds.json`, [docs/export.md](../../docs/export.md#layout)); das Zip des Webs trägt keines.
