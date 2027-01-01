# Der Web-Editor

<p><a href="../../docs/editor.md">English</a> · <b>Deutsch</b></p>

Seiten der Datenbank werden in einem Editor je Seite geschrieben: CodeMirror 6 mit eigener Live-Vorschau von UnderDoc
(ADR-21). Der Text bleibt Markdown. Abseits des Cursors sieht er gerendert aus; auf den Zeilen, die die Auswahl berührt,
zeigt sich das Markdown.

## Wie aus einer Seite ein Text wird

Eine Seite ist eine Liste von Blöcken (ADR-19). Der Editor fügt sie zu einem Text zusammen, jeden Block nach einer
Markierungszeile, derselben Markierung wie im Export ([export.md](export.de.md)), mit einer Leerzeile zwischen den
Blöcken:

```markdown
<!-- block b1 -->
## Switches

<!-- block b3 -->
Two of them, in the tower.
```

Der Editor blendet die Markierungen aus und zeigt an ihrer Stelle den Griff des Blocks; der Cursor betritt nie eine
Markierungszeile. Abseits des Cursors ist eine Leerzeile zwischen Absätzen, und damit zwischen Blöcken, nur so hoch wie
der Abstand nach einem Absatz beim Lesen der Seite, und die Zeilen sind so hoch wie beim Lesen, damit der Editor den
Rhythmus der Seite hält, wie Typora und Obsidian (2026-11-10: zwei Absätze standen 48 px auseinander, jetzt 34,4 px, wie
beim Lesen). Am Cursor ist die Leerzeile wieder eine ganze Zeile; Leerzeilen in Code bleiben Zeilen.
Nur Markierungen zählen, die der Editor verfolgt: die, die er beim Öffnen der Seite geschrieben hat, die, die das
Speichern geschrieben hat, und eine Markierungszeile, die als ganze Zeile getippt, eingefügt oder durch Rückgängig
zurückgeholt wird. Eine Zeile wie eine Markierung, die in einem Block steht, etwa in einem Code-Block, bleibt Text.

## Speichern

Etwa eine Sekunde nach dem Ende des Tippens, beim Verlust des Fokus und beim Verlassen (zurück zum Lesen, eine andere
Seite, der Browser-Tab verborgen) vergleicht der Editor seinen Text mit den gespeicherten Blöcken und ruft die
Block-API auf:

| Im Text | Aufruf |
|---|---|
| Der Text eines Blocks ist geändert | `PUT /api/pages/{id}/blocks/{block}`; ein benutzter Teil, dessen Text weg ist, fragt zuerst nach seinem Weg ([parts.md](parts.de.md)), und ohne einen behält der Block seinen Text |
| Absätze vor oder nach dem Text eines Blocks, durch eine Leerzeile getrennt, oder vor der ersten Markierung | `POST /api/pages/{id}/blocks` für jeden, nach dem Block davor; dann kommt seine Markierung in den Text, ohne den Cursor oder die Ansicht zu bewegen |
| Eine Markierung ist weg (Rücktaste am Anfang eines Blocks fügt ihn an den davor, oder der Text wurde ausgeschnitten) | `DELETE /api/pages/{id}/blocks/{block}`; ein anderswo benutzter Block fragt zuerst an Ort und Stelle, dann nach dem Weg jeder Verwendung ([parts.md](parts.de.md)), und kommt zurück, wenn er behalten wird |
| Die Reihenfolge hat sich geändert (ein Block am Griff gezogen, Nach oben und Nach unten im Menü des Griffs, oder Ausschneiden und Einfügen) | `POST /api/pages/{id}/blocks/{block}/move` |
| Nichts geändert | nichts: eine Seite öffnen und verlassen schreibt nichts und macht keine Version |

Ein Block behält seine ID, während sich sein Text ändert, so bleiben Einbettungen, Kommentare und Versionen bei ihm. Text,
den ein angefügter Block mitgebracht hat, bleibt in dem Block, an den er angefügt wurde. Eine kopierte Markierung macht
einen neuen Block; das Original behält seine ID.

Vor dem Schreiben liest der Editor die Seite erneut. Hat jemand sie inzwischen geändert, wird nichts überschrieben: die
Seite wird mit einem Hinweis neu geladen, der anbietet, das seit dem letzten Speichern Geschriebene zu kopieren (M-10
bringt das gemeinsame Bearbeiten).

## Schreiben

- Getipptes Markdown wandelt sich beim Tippen: Überschriften, Hervorhebung, Code, Listen, Aufgaben (`[ ] ` wird
  `- [ ] `), Zitate, Links, Trennlinien, Tabellen. `[[links]]` und Direktiven wie `::embed{…}` bleiben wie geschrieben;
  eine Einbettung abseits des Cursors erscheint als Kasten, der nennt, was sie einbettet, mit einem Link.
- Die Leiste ist eine Zeile des Fensters, solange dessen Seite geschrieben wird, zwischen dem Fensterkopf (Lesen oder
  Bearbeiten, Pfad, Titel) und der Seite, über die volle Breite und außerhalb dessen, was scrollt, damit sie stehen bleibt
  (2026-11-10): Umwandeln in (Text, Überschriften, Listen, Aufgabe, Zitat, Code) für die Zeilen der Auswahl, sowie fett,
  kursiv, durchgestrichen, Code und Link für die Auswahl, und ob die Seite gespeichert ist. Strg+B, Strg+I und Strg+K tun
  dasselbe. Bei markiertem Text außerdem Kopieren, Einbetten und Als Wert benennen ([parts.md](parts.de.md)). Ihre
  Schaltflächen behalten Auswahl und Fokus im Editor. Jede Schaltfläche schreibt reines Markdown, der Hin- und Rückweg
  bleibt also ganz.
- **Ein anderswo benutzter Block** (in andere Seiten eingebettet, ADR-22) zeigt seine Grenze, solange der Cursor in ihm
  steht: eine helle Umrandung um seine Zeilen und am Ende der ersten Zeile „An N Stellen benutzt“, mit den Stellen im
  Titel. So weiß, wer dort schreibt, dass sich auch andere Seiten ändern. Abseits des Blocks, oder in einem nirgends
  benutzten Block, zeigt sich nichts.
- **Tabellenwerkzeuge** (`web/editor/src/tables.js`): steht der Cursor in einer Tabelle, zeigt die Leiste Zeile darüber,
  Zeile darunter, Spalte links, Spalte rechts, Zeile löschen, Spalte löschen und die Ausrichtung der Spalte (links,
  zentriert, rechts, in der Zeile aus Strichen geschrieben). Jedes schreibt die ganze Tabelle neu als reines Markdown,
  `| a | b |` mit einer Zeile je Reihe, und der Cursor geht in die Zelle, die das Werkzeug nennt; eine Tabelle, die kein
  Werkzeug berührt hat, bleibt wie getippt. Die Kopfzeile und die letzte Spalte bleiben: eine Tabelle braucht sie, und der
  Arbeitsbereich sagt das. Die Werkzeuge sind eine Gruppe der Leiste, die auf einem schmalen Bildschirm umbricht statt aus
  dem Blick zu scrollen, und auf einem Touchscreen setzt ein Finger auf der gezeichneten Tabelle den Cursor in die
  berührte Zelle.
- `/` am Anfang einer leeren Zeile öffnet die Arten; Tippen filtert sie, Pfeiltasten wählen, Enter nimmt eine, Escape
  schließt.
- **Passwörter** (ADR-7, [secrets.md](secrets.de.md)): „Passwort“ im Schrägstrich-Menü oder das Schloss in der Leiste am
  Cursor fragt den Wert in einem Dialog mit verbergendem Feld ab, bewahrt ihn versiegelt auf dem Server auf und schreibt
  nur `::secret{id="…"}`. Abseits des Cursors erscheint der Verweis als Maske mit Aufdecken, Kopieren und Ändern; am
  Cursor ist er Text. Ein aufgedeckter Wert wird nach einer halben Minute wieder verdeckt. Ein Wert, der nach einer
  Beschriftung wie „Password:“ als Text getippt wurde, wird vor dem Speichern der Seite erfragt und kann an Ort und Stelle
  zum Passwort werden ([secrets.md](secrets.de.md), `src/plain.js`).
- Die Adresse eines Blocks oder einer Seite allein in eine leere Zeile eingefügt, bettet ihn ein (ADR-18).
- Ein von einer Seite von UnderDoc kopierter Text merkt sich beim Einfügen, woher er kam, in der Version des Blocks, in
  dem er landet ([parts.md](parts.de.md#woher-eine-kopie-kam), T-41); die Kopie bleibt eine Kopie.
- Ein eingefügtes oder abgelegtes Bild wird als Anhang der Seite hochgeladen und steht als `![name](address)` in einer
  eigenen Zeile, wo es gelandet ist ([files.md](files.de.md#anhänge-von-seiten)).
- Der Griff eines Blocks: Adresse kopieren, Nach oben, Nach unten, Löschen, Kommentieren, die Ausrichtung des Blocks
  (links, zentriert, rechts; ADR-16) und wo der Block benutzt wird. Die Ausrichtung gehört zum Block, nicht zu seinem
  Markdown, über `PUT /api/pages/{id}/blocks/{block}/align`; sie macht keine Version, und der Editor zeigt sie an den
  Zeilen des Blocks. Sein Menü ist so kompakt wie die Rechtsklick-Menüs und sieht wie sie aus; nahe dem unteren
  Fensterrand öffnet es sich über dem Griff. Gezogen verschiebt der Griff den Block (unten).
- Ein einzelner Zeilenumbruch ist ein Zeilenumbruch, wie in Obsidian oder Notion: zwei Zeilen eines Zitats, eines
  Absatzes oder eines Listenpunkts lesen sich als zwei Zeilen, im Editor wie beim Lesen der Seite (unten).

## Vorlagen

Eine neue Seite kann mit einer Vorlage beginnen (M-8), nach Confluence und Docmost: Neu an einer Sammlung listet sie
direkt nach Seite, und Neu in der oberen Leiste, bei gewählter Sammlung, unter „Aus einer Vorlage“; dort benennt der ins
Feld getippte Titel die Seite, sonst die Vorlage. Jede Vorlage zeigt unter ihrem Namen, wofür sie ist, in Neu an einer
Sammlung als zweite Zeile ihres Eintrags und in Neu in der oberen Leiste als Karte (C22s `.tplcards`). Die Seite beginnt
mit den Blöcken der Vorlage, ab b1 nummeriert, jeder mit einer Version von der Person, die die Seite angelegt hat, und
öffnet sich im Editor.

- **Von UnderDoc:** Besprechungsnotizen, Anleitung, Runbook, Entscheidung und Regeln für Agenten
  (`internal/db/templates.go`). Name und Blöcke stehen in der Sprache dessen, der die Seite anlegt (die Wahl des Kontos,
  sonst die des Browsers): Englisch oder Deutsch (`internal/web/i18n_templates.go`). `GET /api/templates` nennt und
  listet sie auf Englisch.
- **Eigene:** jede Seite der Datenbank wird über ihr Zahnrad als Vorlage angeboten (Vorlage: aus, angeboten), von wer sie
  ändern darf; sie bleibt, wo sie geschrieben wurde, und wer sie sieht, kann mit ihr beginnen, eine private Seite bietet
  sich also nur ihrem Eigentümer an. Eine daraus gemachte Seite ist eine eigene Seite, keine Vorlage, und behält keine
  Verbindung zu ihr.
- API: `GET /api/templates`, `PUT /api/objects/{id}/template {"template": true}`, `POST /api/pages {"template": id}`. Der
  Export schreibt `template: true` in den Kopfbereich, und ein Import liest es wieder.

## Schnellnotizen

Schnellnotizen sind ein eigener Dokumenttyp (ADR-16, M-8): eine Tafel kleiner Karten, die neueste zuerst, mit einem Feld
oben zum Hinzufügen. Jedes Konto hat seine Tafel in seinen privaten Notizen, angelegt, wenn die erste Notiz entsteht; jede
Karte ist ein Block der Tafel (Art `notes`), sie behält also ID, Versionen und Kommentare, und die Tafel zu bearbeiten
schreibt ihre Karten als Seite.

- **Neu** landet in den Schnellnotizen oder in einer gewählten Sammlung, und die letzte Wahl bleibt beim Konto. Bei
  Schnellnotizen legt Tippen und Enter eine Karte auf die Tafel, ohne zuerst einen Ort zu wählen
  (`POST /api/notes {"md": …}`); bei einer Sammlung entsteht dort eine Seite.
- Das Feld oben auf der Tafel fügt die nächste Karte hinzu (`POST /api/pages/{board}/blocks`).
- Der Export schreibt die Tafel als Seitendatei mit `kind: notes` im Kopfbereich, und ein Import macht sie wieder zur
  Tafel.

## Zeilenumbrüche

In CommonMark ist ein einzelner Zeilenumbruch in einem Absatz ein weicher Umbruch und erscheint als Leerzeichen, zwei
Zitatzeilen `> a` und `> b` laufen also zusammen. In Blöcken der Datenbank ist er ein Zeilenumbruch: der Server rendert
sie mit harten Umbrüchen (`Library.RenderMarkdown`, `markdown.Page.BreakLines`). Das Markdown selbst ändert sich nicht, der
Hin- und Rückweg bleibt also gleich, und der Export schreibt es, wie es ist. Seiten der Ordnerquelle behalten das
gewöhnliche Markdown, da ihre Dateien von Hand umbrochen sind. Code behält seine Zeilen; Code in der Zeile zeigt einen
Zeilenumbruch wie bisher als Leerzeichen.

## Einen Block durch Ziehen verschieben

Wer die Seite ändern darf, zieht einen Block an seinem Griff, beim Lesen und im Editor
(`internal/web/assets/app/blockdrag.js`, 2026-11-10). Den Griff drücken und bewegen hebt den Block an: er wird
ausgeblendet, und eine Lücke mit dem Block darin (C22s `.dropgap`) öffnet sich, wo er landen würde, immer zwischen
Blöcken, nie in einem. Loslassen verschiebt ihn; Escape bricht ab. Ein Klick ohne Bewegen öffnet weiterhin das Menü des
Griffs, und Nach oben und Nach unten in diesem Menü bleiben der Weg mit der Tastatur. Es sind Zeigerereignisse, ein Finger
zieht den Griff also wie eine Maus (der Griff nimmt die Berührung an, statt dass die Seite scrollt, und ist auf
Touchscreens schwach sichtbar). Die Griffe von jemandem, der nur lesen oder kommentieren darf, lassen sich nicht ziehen.

Echte Seiten haben lange Blöcke: ein ganzer Abschnitt einer importierten Datei ist einer. Deshalb zeigt die Lücke nur die
ersten Zeilen des gehaltenen Blocks, und die Plätze drumherum bleiben erreichbar; nahe dem oberen oder unteren Seitenrand
gehalten, scrollt die Seite von selbst, und der Block kommt an Plätze außer Sicht. Sie scrollt nach der gehaltenen Zeit,
nicht nach den gezeichneten Bildern, ein beschäftigter Browser kommt also in derselben Zeit ebenso weit. Die Plätze werden
beim Scrollen der Seite neu vermessen, als wäre der gehaltene Block nicht da. Der Druck auf den Griff gehört dem Modul: er
startet keine Textauswahl und kein Ziehen des Browsers. Vorher (2026-11-10) startete der Browser bei über dem Griff
markiertem Text sein eigenes Ziehen der Auswahl und brach den Zeiger ab, und ein langer Block ließ sich nicht an Blöcken
außer Sicht vorbei nach unten verschieben.

- **Lesen:** das Loslassen ruft `POST /api/pages/{id}/blocks/{block}/move {after}` auf; die Ansicht zeigt die neue
  Reihenfolge sofort und geht mit einem Hinweis zurück, wenn der Server ablehnt.
- **Bearbeiten:** der Editor blendet die Zeilen des Blocks aus und zeichnet die Lücke als eigenes Widget; das Loslassen
  verschiebt den Text des Blocks mitsamt seiner Markierung im Text, und das Speichern verschiebt ihn auf dem Server.
  Dieselbe ID, derselbe Text, keine neue Version; der Cursor bleibt, wo er in seinem Block war, und die Ansicht springt
  nicht.

C22s Modul zum Ziehen der Listen (`app-workspace-drag.js`) passt nicht auf Blöcke: es überlässt die Berührung dem langen
Druck, und es bewegt Elemente der Liste selbst, während der Editor seine eigenen Zeilen zeichnet, die Lücke dort muss also
vom Editor sein.

## Die CSP bleibt streng

CodeMirror schreibt seine Grundstile mit style-mod, das sie in einem Dokument in ein `<style>`-Element legt. Die CSP von
UnderDoc blockiert das (`style-src 'self'`, kein Inline-Stil, keine Nonce). Das Bundle gibt style-mod einen Ersatz für das
Dokument, der die übernommenen Stylesheets des Dokuments hat, aber kein `<head>`, so benutzt style-mod ein konstruiertes
Stylesheet wie in einem Shadow Root, und die CSP erlaubt das (`web/editor/src/style-mod-adopted.js`). Der Editor steht in
der Seite selbst, die Stile des Arbeitsbereichs (C22) erreichen also Leiste, Griffe und Schrägstrich-Menü. Bilder, die
nicht von UnderDoc selbst sind, erscheinen als ihr Alt-Text, nie als Anfrage anderswohin.

## Aus C22 gebaut

Der Editor und seine Teile sind Bausteine von C22, ihr Aussehen das Layout-Paket `underdoc` (T-12 Schritt 3, 2026-11-22);
das eigene Stylesheet des Editors (`web/editor/src/editor.css`) hat kein Aussehen: nur was die eigenen Teile von
CodeMirror brauchen, um in `.editor` zu sitzen (Schrift und Zeilenabstand der Seite, Platz unter der letzten Zeile, Cursor
und Auswahl in C22s Tokens, der Rahmen seines Tooltips entfernt), jede Regel mit ihrem Grund. Eine Überschrift in
`.editor` hat den Platz wie in `.typeset` von C22 (1,8 `--flow` darüber statt der Leerzeile, eine halbe Leerzeile
darunter), so springt die Seite zwischen Lesen und Schreiben nicht; eine gezeichnete Tabelle steht in dem Kasten und
Rahmen wie beim Lesen (`.table-container[data-md=table]`).

| Teil | C22 |
|---|---|
| Die Seite im Editor | `.editor` auf der Wurzel von CodeMirror |
| Die Leiste | `.workspace-main > .editor-bar`: ein `select`, Gruppen `div[role=group]`, der Status als `small` |
| Ein Block beim Lesen | `article.typeset > div[data-block]`, sein Griff `.dropdown-menu.editor-handle` (Menü vom Skript geöffnet gezeichnet); im Editor hält die Markierungszeile `.cm-ud-marker[data-block]` den Griff, `data-active` am Block mit dem Cursor |
| Das Schrägstrich-Menü | `.command` mit `[role=menuitem]`, der gewählte `data-selected`, ein späterer `aria-disabled` |
| Eine Frage an Ort und Stelle | `article.item[data-variant=muted][data-size=sm]`, die Antworten als Schaltflächen in seinem `aside` |
| Ein anderswo benutzter Block | seine Zeilen `[data-used]`, „An N Stellen benutzt“ als `small` |
| Ein Teil | `[data-part][data-framed]`, sein Name in `data-part` (beim Lesen Kästen, die `parts.js` setzt) |
| Ein Wert, der wie ein Passwort aussieht | `underline decoration-wavy decoration-destructive` |
| Die Live-Vorschau | `data-md` an Zeilen (`h1`…`h6`, `quote`, `codeblock` mit `data-md-edge="first\|last"`, `table-source`, `blank`; eine Zeile, die zweierlei ist, trägt beide Wörter, `"quote h2"`), an Marken (`strong`, `em`, `del`, `code`, `link`, `wiki`, `url`, `done`, `info`, `directive`, `mark` für ein sichtbar belassenes Markdown-Zeichen) und an Widgets (`bullet`, `task`, `image`, `image-alt`, `rule`, `table`, eine in Markdown ausgerichtete Spalte `th`/`td[align]`); die Überschriftengrößen sind `--editor-h1`…`-h4` des Pakets, die Größen der Seite beim Lesen |
| Eine Einbettung | im Editor `a.badge[data-variant=secondary]`; beim Lesen `figure.editor-embed`, `data-state="missing"` mit dem Grund, oder wer sie entfernt hat, mit Wiederherstellen und Hier eine Kopie behalten |
| Kommentarblasen | `.comment-anchor > [data-comment]`, die Zahl `data-count` |
| Schnellnotizen | `.input` oben, ein Raster aus `article.card[data-size=sm][data-block]`, der Griff am Ende |
| Was geschieht, wo etwas Benutztes geht | eine `.card` über dem Arbeitsbereich mit einem Abschnitt je Ding |
| Die Quellansicht | `pre.code-block[data-line-numbers]` |

Was dem Editor zuerst in C22 fehlte (der Abstand zwischen den Elementen eines Blocks mit mehreren und einer Einbettung,
eine Aufgabe einer Liste, der Griff des Blocks mit dem Cursor, ein Rahmen um die Zeilen eines anderswo benutzten Blocks,
die Lücke eines gezogenen Blocks, die Rahmen eines Teils über mehrere Zeilen, ein Griff, der einen Finger annimmt, Griffe
und Blasen auf Touchscreens), hat C22 seit `ec39f36`; UnderDoc hält dafür kein eigenes Aussehen.

### Der Arbeitsbereich drumherum

Auch die Menüs, Schubladen, Bereiche und anderen Ansichten des Arbeitsbereichs sind Bausteine von C22 (T-12 Schritt 4,
2026-11-22), nach den Rezepten von C22s `workspace-views.html` und `workspace-more.html`. Jedes Menü und Popup hängt im
`.workspace`, so gibt ihm das Paket die Größe des Entwurfs; das Skript zeichnet Offenes geöffnet. `c22.js` wird für die
Bausteine außerhalb des Arbeitsbereichs geladen, die es brauchen (die Schritte eines Dialogs); `data-behaviour="app"` am
`.workspace` hält es aus dem Arbeitsbereich heraus, den UnderDoc selbst bedient (Griffe, Listen, Klicks, Menüs).

| Teil | C22 |
|---|---|
| Ein Rechtsklick, das Menü eines Tabs, Hier zuvor geöffnet, Alle Tabs, Fenster und Tabs | `.context-menu > [data-cm-panel]` fest am Zeiger oder seiner Schaltfläche (`data-style`), eine Überschrift `[role=heading]`, Einträge `[role=menuitem]`, Löschen `data-variant="destructive"` |
| Mehr in den Werkzeugen eines Fensters | `.dropdown-menu` mit seinem `[data-popover]` |
| Neu in nav2 und in einer Sammlung | `.command` fest unter seinem Kopf (`data-menu="new"`), Gruppen mit Überschriften, eine Vorlage `div > span + small` |
| In Seite verschieben, im Menü am Griff eines Blocks | `.command` (`data-menu="move"`) anstelle des Menüs im `[data-popover]` des Griffs: ein Zurück-Knopf und das Suchfeld im `header`, jede Seite `div > span + small` mit ihrem Ort |
| Eine erfundene Sammlung (`/dev/ui`) | `data-demo` an ihrem `.workspace-item` (nav2) und `section` (nav3), `.badge[data-variant="outline"]` „Demo“ neben dem Namen |
| Neu in der oberen Zeile | `.popover` der Schaltfläche Neu (`data-menu="quick"`): wohin es geht als `.button-group`, ein `.input`, Vorlagen und Typen als `a.item` im Raster |
| Die Schnellsuche (Strg+K) | `.command` (`.udpal`), Treffer als Einträge mit Ort und Ausschnitt |
| Eine kurze Meldung | `.toaster > .toast` |
| Das Zahnrad, die Kommentare, der Assistent | `.workspace-main > aside[data-drawer]`: Einstellungen als `.button-group`, Fakten als `dl` (Einbettungen in `dl[data-kinds]`, die Art als `dt`), Kommentare als `ol.timeline` (eine Antwort verschachtelt, ein erledigter Verlauf `data-state="done"`), `[role=log]` des Assistenten aus `.bubble`s, Felder in einer `.input-group` |
| Profil, Einstellungen, Verwaltung, eine Quelle, der Tab Rechte | eine `.card` in nav3 mit `h3`, Zeilen aus Name und Bedienelement, `.item`-Listen, kleine umrandete Schaltflächen |
| Mail und Neuigkeiten | `a.item` mit Absender und `time` über dem Betreff, `data-state="unread"`, der offene `aria-current`; die `dl` der Nachricht zuerst im Artikel |
| Aufgaben | `label.item` mit Kontrollkästchen, erledigt ist angehakt (C22 streicht es durch), das Fälligkeitsdatum ein `time`; in nav3 `data-size="xs"` |
| Der Monat, eine Tafel, eine gespeicherte Suche | `table.month-sheet`, `.board` aus `.card`-Spalten, `.filter-bar` mit Treffern als `.item`s, jedes direkt in der `section` des Fensters |
| Inhalt ohne Blöcke | `.alert` für einen Hinweis, `.table-container > table.table`, `code` für einen Wert, `a.item` für Darunterliegendes, `.empty[data-dropzone]`, `figure.card` für eine Vorschau |

Was diesem Schritt zuerst in C22 fehlte (die Größe der Menüeinträge in einem Kontextmenü, das Symbol im Kopf einer
Schublade, der aktuelle Treffer der Suche als `mark[aria-current]`, das Element offener Kommentare als
`.comment-anchor[data-comment-focus]`, die Schublade unter dem Fensterkopf, Module als Schalter), hat C22 seit `bad252a`;
UnderDoc hält dafür keine Brücke.

### Dialoge und Seiten außerhalb des Arbeitsbereichs

Auch die Dialoge und die Seiten ohne Arbeitsbereich sind Bausteine von C22 (T-12 Schritt 5, 2026-11-22), nach C22s
`rights.html`, `steps-dialog.html`, `admin-panel.html` und `public-page.html`. Die Wurzelklasse des alten
App-Arbeitsbereichs von C22 ist weg (Schritt 6): UnderDoc gibt keine seiner Klassen aus.

| Teil | C22 |
|---|---|
| Der Rechtedialog | `dialog.dialog`: Eigentümer und Vererbung als `.item`s mit ihrer Aktion, die Rollen hier als `.table` mit einem Rollen-`select` und einer Geister-Schaltfläche mit Kreuz zum Zurücknehmen, jeder Name mit dem Symbol seiner Art (Globus, Personen, Person), eine Rolle von oben als `.badge-split` (Herkunft, Rolle), Freigabelinks als `.table` |
| Eine neue Sammlung | `form[data-steps]` mit `ol.steps`: der Name, dann Teilen mit; Enter im Namen legt sie sofort an, nur für die anlegende Person |
| Die Passwörter einer Seite | `dialog.dialog` mit einem `.item` je Passwort, Versionen und Leser darunter |
| Das Protokoll im Tab Rechte | `ol.timeline[data-size=sm]`: was als Abzeichen (ein falsches Passwort destructive), wer und wann |
| Protokoll aufbewahren | `.input-group` mit der Einheit hinter dem Feld |
| Die Tabellenansicht einer Tabellenkalkulation | `.tabs` für die Blätter, das Blatt `table.table[data-variant=grid][data-sticky=sheet][role=grid]` in einem `.table-container`, Zahlen `data-type="number"`, ein Bereich `aria-selected` an seinen Zellen und an den Buchstaben und Zahlen seiner Spalten und Zeilen, die Zelle, an der er begann, `data-active`, die von einem Treffer der Suche genannte Zeile `aria-current` an ihrer Nummer; Namen und Tabellen als `.item`s |
| Die Seite hinter einem Freigabelink | eine Spalte `main.grid`, der Kopf, `.alert`s, die eingefrorene Seite in `.typeset`, Dateien in einer `.table-container > table.table[data-wrap]` |

Die Wahl, mit wem geteilt wird, ist C22s gruppierte `.combobox` (alle, Gruppen, Personen, jedes mit dem Symbol seiner
Art; Tippen filtert über die Gruppen hinweg). Ihr Verhalten ist das von Basecoat: der Arbeitsbereich lädt nur Basecoats
Kern und seine Combobox (`basecoat.min.js`, `basecoat-combobox.min.js`, vor `c22.js`), so übernimmt dessen Beobachter
`.combobox` und lässt die Menüs, Popovers und Kontextmenüs, die der Arbeitsbereich selbst zeichnet, der App; ein Test
belegt beides. Die Schritte einer neuen Sammlung scrollen nicht im Dialog, so kann sich die Liste über den Rand des
Dialogs öffnen: C22 kann die Liste einer Combobox noch nicht außerhalb eines scrollenden Abschnitts platzieren.

## Bauen

Der Editor wird aus `web/editor` mit esbuild nach `internal/web/assets/app/editor/` gebaut: `editor.js`, `editor.css` und
`LICENSES.txt`, die Lizenztexte jedes gebündelten Pakets (alle MIT). Die gebauten Dateien sind nicht im Repository: baue
sie vor `go build`, das sie einbettet, mit `scripts/build-js.sh` (Node und npm nötig).

```bash
cd web/editor
npm ci --ignore-scripts
npm test             # the plan of saving, without a browser
npm run build        # into internal/web/assets/app/editor/
```

Die Versionen sind genau, stabil und waren bei der Wahl mindestens zwei Wochen alt
(`npm install --save-exact --before=<date>`). Die Bundles sind nicht im Repository: `scripts/build-js.sh` (in
`scripts/check.sh` und der CI) installiert aus der Lockdatei in einer vorübergehenden Kopie, führt die Tests aus und baut
in die Assets, die die Binärdatei einbettet, und das Dockerfile tut dasselbe in einer eigenen Stufe. Eine Änderung der
Lockdatei, etwa von Dependabot, wird also gebaut und getestet, wie sie ist, und mergt von selbst, wenn die Checks grün
sind. Nach dem Holen einer geänderten Lockdatei führe `scripts/build-js.sh` einmal vor `go build` aus. Der Editor-Versuch
von M-8 (`web/editor-trial`, `/dev/editor-trial`) ging, als M-8 schloss (ADR-21); er lebt in der Historie des
Repositories weiter, zuletzt im Commit `d9b5bdb`.

**Laden:** der Arbeitsbereich lädt den Editor nicht mit jeder Seite. Er kommt, wenn er gebraucht wird: auf dem Weg ins
Bearbeiten, wenn der Zeiger die Schaltfläche Lesen/Bearbeiten erreicht, oder in einem ruhigen Moment, wenn Bearbeiten
wahrscheinlich ist (die Einstellung öffnet Seiten zum Bearbeiten, oder eine Seite, die man ändern darf, ist offen). Seine
URL trägt die Version der Ausgabe, und der Server lässt den Browser solche Dateien ein Jahr behalten, er wird also einmal
je Ausgabe geholt.
