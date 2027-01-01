# Teile, Abschnitte und Einbetten

<p><a href="../../docs/parts.md">English</a> · <b>Deutsch</b></p>

Eine Seite ist eine Liste von Blöcken (ADR-19), und alles daraus lässt sich über seine Adresse anderswo einbetten
(ADR-18). ADR-22 ergänzt, was sich unterhalb einer Seite wiederverwenden lässt und wie es weiterlebt. Drei Einheiten
lassen sich wiederverwenden:

| Einheit | Adresse | Was sie ist |
|---|---|---|
| ein Block | `<page>#b3` | ein Absatz, eine Tabelle, eine Liste oder ein Codeblock |
| ein Abschnitt | `<page>#b3.section` | der Block `b3`, der mit einer Überschrift beginnt, und die Blöcke danach bis zum nächsten, der mit einer Überschrift gleicher oder höherer Ebene beginnt; er wächst mit dem Original |
| ein Teil | `<page>#b3.t2` | ein paar Wörter in einem Absatz, einer Überschrift, einem Listenpunkt oder einer Tabellenzelle von `b3` |

Jeder Teil hat genau ein Zuhause, seinen Block und damit seine Seite: Eigentum und Rechte sind die der Seite, wer ihn
geschrieben hat, ergibt sich aus den Versionen des Blocks. Niemand tippt IDs: Text markieren gibt dem Teil seine ID
(unten).

## Ein Teil im Markdown

Ein Teil bleibt, wo er ist. Zwei Punktmarker im Markdown seines Blocks geben ihm eine ID, die im Block gilt:

```markdown
Error 42: <!-- part t1 -->the disk is full<!-- /part t1 -->. Free some space.
VAT is <!-- part t3 name="vat" -->19 %<!-- /part t3 -->.
```

- Die Marker sind HTML-Kommentare, jeder Markdown-Betrachter lässt sie also weg, und der Export behält sie, wie sie sind
  ([docs/export.md](export.de.md)): Ein Import gibt jedem Teil seine ID zurück.
- Ein Teil mit `name` ist ein **Wert** aus M-3: dieselben Marker, Grenzen und Wahlmöglichkeiten, mit einem Namen, um ihn
  zu finden.
- Ein öffnender Marker bildet mit dem ersten schließenden Marker derselben ID danach **im selben Absatz** (oder in
  derselben Überschrift, demselben Listenpunkt, derselben Tabellenzelle) ein Paar. Ein Marker ohne Partner, ein zweiter
  öffnender Marker einer vergebenen ID und ein Marker in Code sind kein Teil. Ein Absatz, der mit einem Marker beginnt,
  bleibt ein Absatz, und eine Überschrift behält ihren Anker.
- Teile dürfen sich überschneiden oder verschachteln. Ein Teil endet, wenn sein Text weg ist. Seine ID wird nicht wieder
  vergeben, solange noch etwas ihn einbettet.

## Durch Formatierung schneiden

Ein Teil darf in fettem, kursivem oder durchgestrichenem Text oder im Text eines Links beginnen oder enden. Eingebettet
oder kopiert, wird er aus dem geparsten Absatz (goldmark) ausgeschnitten, und Formatierung, die an seinen Rändern offen
ist, wird geschlossen und wieder geöffnet:

```markdown
**very <!-- part t2 -->important to all** customers<!-- /part t2 -->      →   **important to all** customers
see [the <!-- part t1 -->manual](/o/7k2m9q4x1c) now<!-- /part t1 -->     →   [manual](/o/7k2m9q4x1c) now
```

Die Seite zeigt den Teil genau so, wie er in seinem Absatz zu lesen ist: Das HTML des Absatzes wird zwischen den zwei
Markern geschnitten, und die an den Rändern offenen Inline-Elemente werden geschlossen und geöffnet
(`markdown.CutPart`). Das Markdown eines Teils für sich, für eine Kopie, wird ebenso geschrieben und gegen dieses HTML
geprüft; wo sich die Formatierung so nicht schreiben lässt (zwei Läufe desselben Trennzeichens, die am Rand
verschmelzen würden, etwa `*!*0*0*`), kommt er als reiner Text. Eine Zeile des Teils, die auf einer eigenen Zeile als
Überschrift, Liste oder Zitat gelesen würde, wird maskiert. Ein Tabellentest mit vielen Fällen und ein Fuzz-Test
(`internal/markdown/parts_test.go`) halten das fest.

## Markieren

Das Markieren eines Stücks eines Blocks (`markdown.MarkPart`) zieht die Ränder nach außen an die Ränder **atomarer
Elemente**, die ein Teil nie durchschneidet: Inline-Code, ein Bild, ein Autolink, ein Wiki-Link, rohes HTML, eine
Inline-Einbettung und die Adresse eines Links (`[text](address)`: Der Text darf geschnitten werden, die Adresse nicht).
Ein Teil verlässt seinen Absatz nie: Eine Auswahl über zwei Absätze, Listenpunkte oder Tabellenzellen wird abgelehnt;
für mehr bette den Block oder seinen Abschnitt ein. Die Marker kommen dorthin, wo der Absatz genau wie vorher zu lesen
ist, innerhalb oder außerhalb eines Laufs von `**`, `_`, `~~` oder `[` am Rand, je nachdem, was das erhält.

| Aufruf | Was er tut |
|---|---|
| `POST /api/pages/{id}/blocks/{block}/parts {"start", "end", "name"}` | markiert das Stück als Teil (mit Namen: ein Wert) und behält die Änderung als Version; antwortet mit dem neuen Markdown, dem Teil, seiner Adresse `ref`, seiner `url` und der Stelle, an der sein Text jetzt liegt (`start`, `end`). Nur wer die Seite ändern darf. |
| `POST /api/pages/{id}/blocks/{block}/excerpt {"start", "end"}` | das Markdown des Stücks als **Kopie**: reiner Text mit geschlossener Formatierung, ohne Marker, und die Adresse, von der es kam (`from`). Wer die Seite sieht. |
| `GET /api/objects/{id}/uses?ref=b3.t2` | wo eine Adresse benutzt wird, Stelle für Stelle: Seite, Titel, Block und ob die betrachtende Person diese Seite ändern darf; wie viele weitere Stellen sie nicht sehen darf. Bei einem Block zählen auch die Verwendungen seiner Teile und seines Abschnitts. |

Offsets sind UTF-16-Codeeinheiten des Markdown des Blocks, wie der Browser zählt.

## Einbetten

- Eine Zeile `::embed{ref="<page>#b3"}`, `…#b3.section` oder `…#b3.t2` für sich bettet einen Block, Abschnitt oder Teil
  als Kasten mit Link zurück ein. Ein Teil erscheint dort als Absatz.
- In einem Absatz bettet `:embed{ref="<page>#b3.t2"}` einen Teil in den Textfluss ein, wie ein Wert aus M-3 erscheint.
  Er liest sich wie der Text drumherum; woher er kommt, zeigt sich beim Überfahren. In Code bleibt es Text.
- Eine Einbettung wird für jede betrachtende Person jedes Mal gerendert: live, nie weiter, als sie sehen darf (Konzept:
  Einbetten umgeht nichts). Was nicht gezeigt werden kann, sagt das an Ort und Stelle: nicht zu finden, ein Block oder
  Teil nicht mehr da, ein Block, der keinen Abschnitt eröffnet, eine Schleife, tiefer als fünf verschachtelt.
- Jede Einbettung steht in `refs` mit ihrem Ziel (`b3`, `b3.t2`, `b3.section`), sodass jeder Block zeigt, wo er, seine
  Teile und sein Abschnitt benutzt werden (`parts`, `sectionUsedIn` eines Blocks in `/api/doc`), und die Problemliste
  jede Einbettung nennt, die nicht auflösbar ist.
- Die Marker eines Teils erscheinen im HTML seiner eigenen Seite als leere `<span data-part-open="t2">` und
  `<span data-part-close="t2">`, sodass die Seite die Grenze eines Teils zeigen kann; sie wandern nie in eine
  Einbettung.

## Wenn etwas Benutztes geht

Einen Block löschen, den etwas einbettet, den Text eines benutzten Teils löschen (der Teil endet, wenn sein Text weg ist)
oder eine Seite löschen, von der etwas anderswo eingebettet ist, fragt immer zuerst nach. Der Arbeitsbereich fragt vor
dem Speichern (`POST /api/pages/{id}/blocks/{block}/lost {"md": …}` oder `{"delete": true}` sagt, ohne etwas zu ändern,
was wegfiele und wo es benutzt wird), und der Server lehnt eine solche Änderung ohne Weg mit 409 und derselben Liste ab.
Ein Dialog nennt jedes Ding mit jeder Verwendungsstelle und bietet drei Wege, ohne Vorauswahl und ohne Löschen, bevor
jedes Ding seinen Weg hat; bei mehreren nimmt „Dasselbe für alle“ die erste Wahl; „Behalten“ gibt auf, und der Block
oder sein Text kommt zurück:

| Weg | Was geschieht |
|---|---|
| **Überall löschen** | Es geht (`removed`), und jede Einbettung zeigt an ihrer Stelle „Removed by … on … from …“, nie eine stille Lücke. **Wiederherstellen** am Platzhalter (für die, die dessen Seite ändern dürfen) bringt es zurück, Blöcke mit ihren IDs an ihren Platz, ein Teil als Absatz am Ende seines Blocks, und jede Verwendung zeigt es wieder. Eine Seite im Papierkorb zeigt denselben Platzhalter, bis sie wiederhergestellt wird. |
| **Eine Kopie in jeder Verwendung** | Jede Einbettung in einer Seite, die die betrachtende Person ändern darf, wird an Ort und Stelle zu reinem Text, ohne Marker; die Version dieses Blocks sagt `copy of <address>`, und eine Kopie, die ein Agent schreibt, trägt den Hinweis einer Änderung durch einen Agenten (T-128); wer auch immer kopiert, ein offener Hinweis des Kopierten wandert mit (T-150). Jede andere Seite behält einen Platzhalter, ihre Eigentümerin bekommt eine Meldung, und **Hier eine Kopie behalten** darauf schreibt die Kopie dort hin. |
| **Neuer Master** | Die betrachtende Person wählt eine Verwendung in einer Seite, die sie ändern darf. Der Inhalt zieht dorthin an die Stelle seiner Einbettung (ein Teil mit neuer Teil-ID in diesem Block, ein Block oder Abschnitt als Blöcke dieser Seite; der Rest eines Abschnitts verlässt die alte Seite mit), jede andere Referenz in `refs` wird in derselben Transaktion auf die neue Adresse umgeschrieben, und die alte Adresse antwortet mit einer Weiterleitung (`redirects`, `GET /api/redirect?ref=`), auch für später mit ihr geschriebene Einbettungen. Die Eigentümerin jener Seite bekommt eine Meldung. Durch einen Agenten tragen die Blöcke, in denen es landet, den Hinweis auf Agentenänderungen, und ein offener Hinweis des Bewegten wandert mit, wer immer es bewegt (T-149, [mcp.de.md](mcp.de.md)). |

Ein Block, der geht, nimmt seine Teile und seinen Abschnitt mit, ein Weg für alle. Eine ganze Seite hat keinen Platz in
einer anderen, ihre eigenen Einbettungen bekommen also „überall“ oder Kopien. Wer die Quelle nicht sehen darf, dem sagt
die Seite nichts über sie.

Eine Kopie oder ein neuer Master eines Agenten, die in Dokumentation an einem geprüften Ort schreiben würden, werden
abgelehnt, auch wo dort nur eine Adresse umgeschrieben würde, ebenso das Verschieben eines dort eingebetteten Blocks:
Nichts ändert sich, und die Antwort sagt, einen Menschen zu bitten oder überall zu löschen. Ein Vorschlag kann dafür nicht stehen, weil das Original schon weg wäre, während
die andere Seite wartet.

**Die Eigentümerin einer einbettenden Seite erfährt es** (T-223) in ihrem [Posteingang](page-kinds.de.md), nie von dem,
was sie selbst getan hat; was ein Agent für sie tat, ist nicht ihr eigenes Tun und wird ihr gemeldet, wie bei Antworten
und Erwähnungen:

- **Überall löschen**, eines Blocks, eines Teils oder einer ganzen Seite, eines Ordners oder einer Sammlung (auch aus
  einem Programm oder der Netzfreigabe, wo kein Weg gewählt wird): eine Meldung der Art `removed` an jede Eigentümerin
  einer Seite, die das Gehende einbettet. Seiten, die mitgehen, zählen nicht.
- **Ein Verschieben** (auf eine andere Seite oder zu einem neuen Master) schreibt die Verweise auch in Seiten um, die die
  verschiebende Person nicht ändern darf: Deren Eigentümerinnen bekommen eine Meldung der Art `moved`.

Die Meldung nennt, was gelöscht wurde (beim Verschieben, wo es jetzt liegt), so wie eine Einbettung es zeigt,
„Errors · #b2“, und wer es war, nur dort, wo die Eigentümerin es in diesem Moment lesen durfte: Beim Verschieben zählt
die Seite, die es verlässt, nicht die, auf der es landet. Für die Meldung der Art `copy`, wo keine Kopie
geschrieben werden konnte, gilt dieselbe Regel. Der Titel wird beim
Anzeigen nachgeschlagen: Darf sie die Seite nicht mehr lesen oder ist diese endgültig weg, steht nur die Adresse da. Sonst sagt sie nicht mehr, als dass etwas Eingebettetes gelöscht oder
verschoben wurde. Je Art steht je Eigentümerin und Seite höchstens eine ungelesene Meldung; Weiteres zählt hinein
(„3-mal“).

Die Seiten, die eine Kopie oder den neuen Master bekommen, werden gesperrt, bevor sich etwas ändert, in der Reihenfolge
ihrer IDs, und alle auf einmal, wenn eine Seite oder ein Raum in den Papierkorb geht (T-198): Wer eine von ihnen in dem
Moment schreibt, wartet oder wird abgewartet, statt einer Verklemmung. Auf eine Seite, die sie inzwischen einbettet und
von jemand anderem gehalten wird, wird nicht gewartet: Die Änderung antwortet 409 *noch einmal versuchen* und behält
nichts.

- API: `PUT …/blocks/{block} {"md", "ways"}`, `DELETE …/blocks/{block} {"ways"}`, `DELETE /api/objects/{id} {"ways"}`,
  mit `ways` nach Ziel (`b3.t2`), Adresse oder `*` für alle: `{"way": "everywhere" | "copies" | "master",
  "master": "<page>#<block>"}`. `POST /api/removed/{id}/restore`, `POST /api/removed/{id}/copy {"page"}`.
- Meldungen (`notices`, `GET /api/notices`) erscheinen im [Posteingang](page-kinds.de.md) der Eigentümerin, die sie durch
  Öffnen als gelesen markiert; der Dialog sagt, dass die Eigentümer benachrichtigt werden.
- Die Versionsgeschichte vermerkt, woher eine Kopie kam und wohin verschobener Text ging (`origin` einer Version), auch
  bei über die Zwischenablage kopiertem Text ([unten](#woher-eine-kopie-kam)).
- **Einen Block in eine andere Seite verschieben** (`POST …/blocks/{block}/move {"page", "after"}` oder `{"page", "end": true}` für hinter ihren letzten Block, wer beide Seiten
  ändern darf) nimmt seine Teile und seinen Abschnitt unter einer neuen Block-ID dort mit, und Kopien der Bilder und
  Anhänge, die er zeigt, unter neuen IDs jener Seite (T-175, [rights.de.md](rights.de.md)); jede Referenz wird in
  derselben Transaktion umgeschrieben, und die alten Adressen leiten weiter. Beide Seiten werden in der Reihenfolge ihrer
  IDs gesperrt, sodass zwei Verschiebungen in die Gegenrichtung aufeinander warten; eine, die trotzdem in eine
  Verklemmung gerät, antwortet 409 *noch einmal versuchen* und verschiebt nichts (B-33). Die Seiten, die einbetten, was
  verschoben wird, werden gesperrt, bevor sich etwas ändert (T-183); eine, die es während des Verschiebens einzubetten
  begann und in dem Moment von jemand anderem gehalten wird, behält ihren Text, und die Weiterleitung führt ihre
  Einbettung zum neuen Platz. Das Menü eines Blocks bietet es beim Lesen
  und beim Bearbeiten an (**In Seite verschieben**, dann eine Seite der Datenbank): Er geht ans Ende jener Seite. Beim
  Bearbeiten wird die Seite zuerst gespeichert, und der Editor öffnet neu auf dem, was bleibt. Das Menü wird zur Suche
  über die Seiten, jede mit ihrem Ort als zweiter Zeile; gefunden wird nach Name oder Ort: Die Pfeile wählen, Enter
  nimmt die gewählte Seite (nie eine, die niemand gewählt hat), Escape schließt das Menü, und der Knopf neben dem Feld
  führt zu ihm zurück.
- **Eine Seite im Papierkorb** behält nichts, was beim Gehen an einen neuen Master zog: Ein Block geht, ein Teil verlässt
  seinen Block mit seinen Markern, und die Version des Blocks sagt, wohin er ging. Die Seite wiederherzustellen bringt es
  nicht ein zweites Mal.

## Im Editor und beim Lesen

- **Markieren:** Mit markiertem Text in einem Absatz bietet die Leiste **Kopieren** (reiner Text ohne Verbindung, über den
  Auszug oben; über mehrere Blöcke das Markdown, wie es steht, ohne Marker), **Einbetten** (der Text wird ein Teil oder
  bleibt der, der er ist, und seine Adresse kommt in die Zwischenablage) und ein Feld **Als Wert benennen** mit seinem
  Knopf (dasselbe, mit Namen). Der Editor speichert zuerst, dann zieht der Server die Ränder und schreibt die Marker,
  und seine Antwort wird der Text des Blocks.
- **Einfügen** der Adresse eines Teils in einen Absatz bettet ihn dort ein (`:embed{ref=…}`); allein auf einer Zeile
  bettet jede Adresse als Block, Abschnitt (`#b3.section`) oder Teil ein.
- **Marker** von Teilen sind im Editor verborgen und atomar: Der Cursor springt darüber, und ein Marker kann nicht für
  sich gehen, solange Text seines Teils bleibt (er wird zurückgesetzt). Ist der ganze Text eines Teils weg, gehen beide
  Marker, und beim Speichern wird gefragt, was dort geschieht, wo der Teil benutzt wird.
- **Grenzen nur bei Bedarf:** Steht der Cursor in einem Teil, zeichnet der Editor einen leichten Umriss um seinen Text und
  eine Beschriftung, „An N Stellen benutzt“ oder „Sonst nirgends benutzt“, bei einem Wert mit „Wert <name>“ davor. Beim
  Lesen zeigen Zeiger oder Finger (Touchscreen) über dem Text eines Teils denselben Umriss und dieselbe Beschriftung
  (`parts.js`, über den Kästen des Bereichs zwischen den zwei Markern, sodass auch Teile, die durch Formatierung
  schneiden oder sich überlappen, ganz erscheinen).
- **Werte:** `GET /api/values` listet jeden Teil mit Namen in den Seiten, die die betrachtende Person sieht, mit Text,
  Adresse und Zahl der Verwendungsstellen (`uses`, in Seiten gezählt, die sie sieht).
- **Schnipsel:** `GET /api/snippets` listet die Teile ohne Namen, Abschnitte und Blöcke, die für sie sichtbare Seiten
  einbetten, mit kurzem Text und derselben Zahl. Seiten, die sie nicht sehen darf, werden weder gezählt noch genannt.
- **Der Tab Ressourcen** (ADR-15) zeigt beide mit einer Datenbank: Werte und Schnipsel listen sie, und jeder öffnet mit
  seiner Seite. Eine Gruppe ohne Inhalt erscheint nicht; Module können eigene Gruppen hinzufügen
  ([modules.de.md](modules.de.md#gruppen-in-den-ressourcen)). Datenbanken und externe Quellen sind noch nicht gebaut (M-4); ihre erfundenen Gruppen erscheinen nur
  unter `/dev/ui` (T-106).
- **Das Faktenfeld** einer Seite nennt, was sie einbettet, in einer eigenen Liste, jeden Eintrag mit seiner Art davor:
  Wert, Teil, Abschnitt, Block oder ganze Seite (`embeds` von `GET /api/doc/{id}`). Werte stehen zuerst, dann die
  anderen in der Reihenfolge der Blöcke; ein Wert wird mit Name und Heimatseite genannt. Das Feld listet auch, worauf
  die Seite verlinkt: Seiten und Dateien mit ihren Titeln, nur die, die der Leser lesen darf
  (`links`), und die Adressen anderswo, wie der Text sie führt (`ext`).

## Tabellen aus Tabellendateien

Ein Blatt, Bereich, definierter Name oder eine Excel-Tabelle einer Tabellendatei wird ebenso eingebettet, über eine
Adresse, die in ihrer Datei gilt, `<file>#x3`, und ein Name für eine Zelle in einem Absatz als Wert:
[tables.de.md](tables.de.md#tabellen-in-seiten).

## Diagramme

Ein Codeblock mit der Sprache `mermaid` ist ein Diagramm (T-3). Der Server markiert ihn (`figure[data-mermaid]`) und
behält seinen Text; ein Wert oder anderer Teil, der darin mit `:embed{ref="…"}` eingebettet ist, wird zu seinem Text wie
in einem Absatz, sodass die Änderung eines Werts in jedem Diagramm erscheint, das ihn nutzt. Der Browser zeichnet es mit
Mermaid 12, aus der Lockdatei in `web/mermaid` gebündelt und von UnderDoc selbst ausgeliefert.

- **Unter der strengen Richtlinie.** Mermaid schreibt Inline-Styles, die die Richtlinie des Arbeitsbereichs verbietet
  (kein `unsafe-inline`), und liest Text, den jeder geschrieben haben kann. Deshalb zeichnet es in einem eigenen Rahmen,
  `/assets/app/mermaid/frame.html`: in einer Sandbox ohne eigenen Ursprung (`sandbox allow-scripts`, im Attribut und in
  seiner eigenen Richtlinie), Skript nur von UnderDoc, Inline-Styles erlaubt, kein Inline-Skript, keine Verbindung, und
  nur UnderDoc darf ihn halten (`frame-ancestors 'self'`). Der Arbeitsbereich schickt den Text eines Diagramms und
  bekommt das SVG zurück, als XML mit eigener Größe, und zeigt es als Bild (`img-src data:`), in dem nichts laufen kann.
  Sein Skript ist das eine Asset, das von keinem Ursprung aus geladen werden darf (`Cross-Origin-Resource-Policy:
  cross-origin`); es enthält nichts als Mermaid.
- **Strenges Mermaid:** `securityLevel: strict`, Beschriftungen als SVG-Text, höchstens 50.000 Zeichen.
- **Layouts:** Mermaids ELK-Layout (elkjs, EPL-2.0 oder GPL-3.0) fehlt, wie in Mermaids eigenem Tiny-Build; ein Diagramm,
  das es verlangt oder als Vorgabe nimmt, wird mit dagre gesetzt.
- Ein Diagramm, das Mermaid nicht lesen kann, sagt warum und zeigt seinen Text. Das Thema des Arbeitsbereichs bestimmt
  die Farben.
- D2, das auf dem Server rendert, bleibt der Rückweg, falls der Rahmen einmal nicht genügt.

### Mindmaps

Eine Mindmap ist auch ein Diagramm: Der Block beginnt mit `mindmap`, und die Einrückung gibt die Ebenen. Text in
doppelten Klammern, `((…))`, zeichnet die Wurzel als Kreis. Ein Wert oder anderer Teil steht in einem Knoten wie in jedem
Diagramm, auf einer eigenen Zeile.

````markdown
```mermaid
mindmap
  root((Site network))
    Routers
      :embed{ref="<page>#b1.t1"}
    Switches
      core switch
      access switch
```
````

Ein mit `::icon(…)` benanntes Symbol erscheint nur, wenn seine Schrift da ist; UnderDoc lädt keine Symbolschrift, lass
Symbole also weg.

## Woher eine Kopie kam

Ein aus einer Seite von UnderDoc kopierter und in eine Seite eingefügter Text vermerkt seine Herkunft in der Version des
Blocks, in dem er landet (T-41, ADR-22): `copy of <page>#b3, version 4`, mehrere Stellen durch `;` getrennt. Eine Kopie
bleibt eine Kopie: Nichts bindet sie an ihre Quelle, die Quelle zählt sie nicht als Verwendung, und eine Änderung der
Quelle erreicht sie nicht.

- **Kopieren** beim Lesen (der markierte Text liegt in Blöcken einer Seite der Datenbank), im Editor (Strg+C oder Strg+X)
  oder mit **Kopieren** der Markierungsleiste legt neben dem Text die Seite und ihre Blöcke in die Zwischenablage
  (`application/x-underdoc-origin`, `{page, blocks, text}`). Im Editor zählen nur gespeicherte Blöcke; eine Kopie aus
  einem Block mit noch nicht gespeicherten Änderungen trägt keine Herkunft.
- **Einfügen** in den Editor vermerkt das Stück, in dem der Text gelandet ist, wenn der Text der Herkunft der eingefügte
  ist. Beim Speichern gehen die Stellen mit dem Block, in dem das Stück liegt, `PUT …/blocks/{block}` oder
  `POST …/blocks` mit `{"copied": ["<page>#b3", …]}`.
- **Der Server** nennt nur Blöcke von Seiten, die die schreibende Person sieht, die es gibt, mit der jeweils aktuellen
  Zahl der Versionen, höchstens 20; alles andere wird weggelassen, und ohne Rest gibt es keine Herkunft. Text von
  anderswo oder eine Herkunft neben anderem Text vermerkt nichts.
- **Die Versionen** (`GET /api/pages/{id}/versions`) zeigen eine Herkunft mit Links zu den Seiten, die die lesende Person
  sieht (`places`, je mit `ref` und `title`); eine Adresse einer Seite, die sie nicht sieht, liest sich „a page you do
  not see“, bei jeder Herkunft, die Adressen nennt (`copy of`, `moved from`, `moved to`).
