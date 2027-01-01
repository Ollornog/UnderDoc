# Module

<p><a href="../../docs/modules.md">English</a> · <b>Deutsch</b></p>

Jedes Modul von UnderDoc lässt sich ein- und ausschalten ([ADR-25](../../backlog/ADR-25-modules-and-profiles.md)). Heute
sind es zehn: **Dokumente** (Sammlungen, Ordner und Seiten mit Kommentaren, Einbettungen, Tags, Anhängen, dem
Papierkorb und der Ordnerquelle), **Dateien** (die Ansicht Dateien aus [docs/files.md](files.de.md): ihre
Wurzeln, Dateien mit Versionen, Uploads), **Zeiterfassung** (EightPerDay unter `/time/`,
[time-tracking.de.md](time-tracking.de.md)), **Quellen** (fremde Systeme, die über Konnektoren durchsucht und gelesen
werden, [connectors.de.md](connectors.de.md)), **Listen** (eigene Tabellen mit typisierten Feldern,
[lists.de.md](lists.de.md)), **Suche lernt** (`search-learning`, Synonyme und verwandte Suchen, aus der Nutzung gelernt,
[docs/search.md](search.de.md#lernen-aus-der-nutzung)), **Lesezeichen** (die Art Lesezeichen, mit Import und Export
für Browser, [bookmarks.de.md](bookmarks.de.md)), **News** (Feeds, die jede Person abonniert,
[news.de.md](news.de.md)), **KI** (`ai`, Antworten mit ihren Quellen von einem Modell, das die Administratoren
einrichten, [ai.de.md](ai.de.md)) und **Gespeicherte Suchen** (`saved-searches`, die Art gespeicherte Suche, eine
Anfrage, die mit den Rechten dessen neu läuft, der sie öffnet, [search.de.md](search.de.md#gespeicherte-suchen)). Alle außer den ersten beiden sind standardmäßig aus. Die Module der späteren
Meilensteine kommen dazu; ein neues eingebautes Modul ist standardmäßig aus, und ein Administrator schaltet es ein.

## Wer was schaltet

| Wer | Wo | Was |
|---|---|---|
| Wer die Instanz betreibt | `UNDERDOC_MODULES` | Welche Module überhaupt erlaubt sind und welche standardmäßig an sind. |
| Der Hoster | Hoster-Verwaltung, je Mandant | Welche davon ein Mandant nutzen darf (Vorgabe: alle). |
| Der Administrator eines Mandanten | Profil › Module › Switch modules (`/admin/modules`) | Welche davon für den Mandanten an sind. |
| Jede Person | Profil › Module › Hide modules for me (`/account/modules`) | Welche der eingeschalteten sie nicht sehen will. |

`UNDERDOC_MODULES` nennt Module durch Kommas getrennt, jedes erlaubt und standardmäßig an, oder mit `:off` erlaubt,
aber standardmäßig aus; ein nicht genanntes Modul ist nicht erlaubt. Leer erlaubt jedes Modul mit seiner eigenen
Vorgabe. Ein unbekannter Name stoppt den Start.

```bash
UNDERDOC_MODULES=documents          # Documents on; Files not allowed
UNDERDOC_MODULES=documents,files:off # both allowed, Files off until a tenant switches it on
UNDERDOC_MODULES=documents,files,time:off # all three allowed, Time tracking off until a tenant switches it on
```

## Was „aus“ bedeutet

- **Nichts wird gelöscht.** Wieder eingeschaltet, hat ein Modul alles wie vorher.
- **Keine Route:** Jede Adresse des Moduls antwortet mit 404, wie eine, die es nie gab, auch in der API.
- **Kein Eintrag:** Der Arbeitsbereich zeigt nichts davon (`/api/state` listet ohne Dokumente keine Sammlungen).
- **Kein Job:** Seine Hintergrundarbeit läuft für diesen Mandanten nicht (Dokumente: Der Papierkorb leert sich nicht
  selbst; Dateien: keine Versionen werden ausgedünnt, keine Blobs eingesammelt, keine Uploads verfallen).
- **Ausgeblendet ist nicht aus:** Was eine Person ausblendet, verschwindet nur aus ihrem Arbeitsbereich; Adressen und
  Einbettungen davon antworten weiter, und die anderen sehen es.
- **Kein Treffer:** Die Suche von Menschen und Agenten lässt weg, was zu einem Modul gehört, das aus oder für den
  Suchenden ausgeblendet ist: bei Dateien die Dateien der Ansicht Dateien, bei Dokumenten Sammlungen, Ordner, Seiten
  und ihre Anhänge. Ohne Dokumente hat der Arbeitsbereich gar keine Suche, also bleibt nur das Ausblenden.
- **Ausgeblendetes Suchen-Lernen** hält die Suchen dessen, der es ausgeblendet hat, aus dem Gelernten heraus und bietet
  ihm nichts davon an. Das Löschen des Aufbewahrten nach Ablauf läuft auch, während es aus ist: Nichts Persönliches
  überlebt seine Zeit.

`/api/state` listet jedes Modul mit `allowed`, `on` und `hidden`.

- **Von der Instanz nicht erlaubt:** Keiner seiner Handler und keine seiner Dateien wird registriert (ADR-38). Seine
  Pfade antworten unter jeder Methode (GET, POST, PUT, PATCH, DELETE) mit 404, unter `/api/` als JSON, genau wie solange
  es für den Mandanten aus ist, sodass keine 405 verrät, dass es dort einen Pfad gibt.
- **Die Objekte eines ausgeschalteten Moduls** behalten ihren Platz, ihre Rechte und ihre Historie. Sie fehlen in jeder
  Liste, `/api/doc/<id>`, `/o/<id>` und jede Route des Kerns darauf antworten mit 404, und die Suche lässt sie weg.
  Ausgeblendet fehlen sie nur in den Listen der Person.

## Ein neues Modul

Ein Modul steckt sich über eine kleine Schnittstelle ein ([ADR-38](../../backlog/ADR-38-one-small-interface-for-modules.md)),
ohne `objects_kind_check`, `web.go`, `app.html` oder `demo.js` zu ändern:

1. Ein `module.Module` (Paket `internal/module`) mit ID, Name, Beschreibung und Vorgabe und dem, was es in die Hülle
   bringt: seine `Kinds` von Objekten (jedes ein Blatt, nichts liegt darin), seine `Views` in Nav1, seine `Groups` in der
   Ansicht [Ressourcen](#gruppen-in-den-ressourcen) und seine `Facts`, die Abschnitte in der Schublade des Zahnrads.
2. Ein `web.Plugin` mit diesem Modul, seinen `Routes(r web.Router, h web.Host)` und seinen `Assets` mit einem
   `script.js`. Die Hülle schützt jede Route mit dem Modul; `web.Host` gibt die Person der Anfrage und die Objekte nur so
   weit, wie die Rechteprüfung diese Person sie sehen und ändern lässt (`Object`, `Children`, `Objects`, `May`,
   `Create`), nie die Datenbank.
3. Eine Zeile in `cmd/underdoc/plugins.go`. Die Datenbank lernt seine Arten beim Start, bevor irgendetwas schreibt.
4. Sein Skript meldet sich beim Register des Browsers an, siehe [Das Skript eines Moduls](#das-skript-eines-moduls).
5. Ein eingebautes Modul (Dokumente, Dateien, Zeiterfassung, Quellen, Suche lernt und die kommenden) liegt im Paket
   `web` oder in einem eigenen Paket mit eigenen Dateien und Tabellen und kommt mit einem Eintrag in `module.All` (ID,
   Name, Beschreibung, Vorgabe und die `Kinds`, `Views`, `Groups` und `Facts`, die die Hülle zeichnen soll). Seine Routen kommen
   in einer Zeile von `web.go`, `h.<its>Routes(routes(module.<ID>))`: `routes` schützt jede mit dem Modul, und wo die
   Instanz es nicht erlaubt, antworten seine Pfade unter jeder Methode mit 404. Sein Skript liegt in
   `internal/web/modassets/<id>/script.js`, ohne Zeile in `app.html`; seine Jobs fragen
   `web.ModuleOn(database, policy, id)` je Mandant. Ein `web.Plugin` braucht es nicht.
6. Teste es mit dem Modul an und aus: Routen, Einträge, Skript, Objekte, Jobs und dass nichts verloren geht.

## Das Skript eines Moduls

Das Skript eines Plugins (seine `Assets`) und eines eingebauten Moduls (`internal/web/modassets/<id>/`) werden auf
dieselbe Weise ausgeliefert: unter `/assets/m/<id>/` nur an Angemeldete, deren Mandant das Modul an hat, sonst 404, und
in der Seite des Arbeitsbereichs nur genannt, solange das Modul an und für die Person nicht ausgeblendet ist, nach dem
Register (`internal/web/assets/app/modules.js`) und vor der Hülle. Ein Ordner in `modassets`, der keine Modul-ID ist,
stoppt den Start. Das Skript erreicht die Hülle nur über das Register:

```js
UDModules.register({
  id: 'cards',
  sections: (view, H) => [{id: 'all', name: 'All cards', icon: 'list'}],     // nav2 of its view
  list: (view, sec, H) => cards.map(node => ({node})),                       // nav3: nodes, or {act, arg, name, icon}
  resources: (group, H) => cards.map(node => ({node})),                      // the entries of its group in Resources
  body: (d, H) => '<p>' + d.n + '</p>',                                      // the window of one of its objects (d.n is escaped)
  mounted: (el, d, H) => {},                                                 // after every draw, per window body
  badge: (view, H) => 0,                                                     // the count at its view in nav1
  facts: (d, H) => '',                                                       // its sections in the gear
  actions: {name: (arg, H) => {}},                                           // data-act="modact" data-id="cards" data-name="name"
  resolve: (sid, H) => null,                                                 // an ID of its own, after a reload
});
```

- Ansichten und Objektarten kommen aus `/api/state`, nie aus dem Skript: Ein Skript ohne sein Modul zeichnet nichts.
  Ein Skript darf Arten für das mitbringen, was kein Objekt ist (`kinds: [{id, name, icon}]`, etwa ein Eintrag eines
  Feeds): Sie werden über `body` gezeichnet, wenn sie über `H.addNode` und `H.open` geöffnet werden, nie von `/api/doc`
  geholt, und „Neu“ bietet sie nicht an.
- `mounted(el, d, H)` läuft nach jedem Zeichnen des Arbeitsbereichs für jeden Fensterrumpf eines Objekts seiner Arten:
  `el` ist dieser Rumpf (frisch gezeichnet, deshalb hängen Listener jedes Mal neu), `d` das Objekt.
- `body` und `mounted` bekommen nach `H` ein weiteres Argument, die Ansicht (`body(d, H, view)`,
  `mounted(el, d, H, view)`): ein Schlüssel des Tabs, in dem das Objekt gezeichnet wird, gleich über jedes Zeichnen, ein
  anderer für einen Tab, der in eine neue Spalte geteilt ist. Ein Modul, das einen Zustand je Ansicht hält (das Raster
  einer Liste behält Reihenfolge und Filter, T-142), schlüsselt ihn nach der Ansicht, sodass ein Objekt, das in zwei
  Fenstern offen ist, zwei Zustände behält.
- `badge(view, H)` gibt eine ganze Zahl zurück, die am Eintrag der Ansicht in Nav1 steht, 0 für keine. Es läuft bei
  jedem Zeichnen, antwortet also aus dem Speicher und holt nie etwas.
- `resolve(sid, H)` antwortet für eine eigene ID des Moduls, die die Adresse nach einem Neuladen trägt: ein Versprechen
  auf `{node, view, sec}` (der Knoten für `addNode` und wo er liegt) oder null. Der Server muss den Arbeitsbereich auch
  unter dieser Adresse ausliefern; heute tut er das nur für die Schlüssel von News (`news:…`).
- `H` enthält die Helfer: `esc`, `icon`, `render()`, `open(id)` (ein Schlüssel des Arbeitsbereichs oder die ID eines
  Objekts; eines, das noch nicht geladen ist, öffnet über seine Adresse), `addNode(node)` (ein Knoten aus `/api/state`
  oder ein eigener des Moduls mit einer ID wie `news:<feed>/<entry>`, der in einem Tab mit seinem Rumpf öffnet und nie
  von `/api/doc` geholt wird) und `api(url, opt)` (fetch mit den Headern der Seite). Jeder Text vom Server geht durch
  `H.esc`.
- Ein Teil des Kerns, der über das Register zeichnet, etwa der Posteingang, registriert sich mit `core: true` und bringt
  seine Ansichten selbst mit (`views: [{id, name, icon}]`); sein Skript steht in der Seite wie die anderen Skripte des
  Kerns.

## Gruppen in den Ressourcen

Die Ansicht Ressourcen hält, was keinen Platz in einem Ordner hat (M-14). Ein Modul fügt ihr Gruppen hinzu, indem es sie
in `Groups` nennt (ID, Name, Symbol); die ID ist in der Instanz einmalig und ist keine von `values`, `snippets`, `dbs` und
`ext`, die dem Kern gehören. Sein Skript beantwortet `resources(group, H)` mit den Einträgen einer Gruppe, in derselben
Form wie `list`: Objekte als Knoten von `/api/state` oder Aktionen. Der Haken läuft bei jedem Zeichnen der Ressourcen,
antwortet also aus dem Speicher: Er fragt einmal seine eigene Route und ruft `H.render()`, wenn die Antwort da ist.

- **Rechte:** Die Route hinter den Einträgen liest über `web.Host` (`Objects`, `Node`), sodass ein Objekt, das die Person
  nicht lesen darf, kein Eintrag ist.
- **Leer oder aus:** Eine Gruppe ohne Eintrag erscheint nicht. Ist das Modul aus oder für die Person ausgeblendet, sind
  weder Gruppe noch Skript da, und seine Route antwortet mit 404, solange es aus ist.
- **Werte und Snippets** sind die zwei Gruppen des Kerns. Sie gehören zu Dokumente und öffnen sich als Tabellen mit dem,
  was jeder Wert oder jedes Snippet sagt und wo er verwendet wird, was mehr ist als eine Liste von Einträgen, deshalb nutzen
  sie den Haken nicht.

## Objekte von Modulen in Exporten

- **Die Sicherung der Instanz** (`underdoc export`, `underdoc import`) trägt sie mit Art, Titel, Beschreibung, Tags und
  Rechten, an oder aus. Der Import bringt sie zurück, wo das Programm die Art kennt, und bricht mit Name und Art des
  Objekts ab, wo es das nicht tut, ohne etwas einzuspielen.
- **Das Zip der Weboberfläche** lässt sie weg und nennt sie in `.left-out.txt`, die der Import übergeht.
- **Der Export in ein Wiki** lässt sie weg und nennt sie in seinen Warnungen.
