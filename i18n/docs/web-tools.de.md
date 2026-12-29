# Web-Tools

<p><a href="../../docs/web-tools.md">English</a> · <b>Deutsch</b></p>

Eine Sammlung oder ein Ordner der Dokumente kann **Web-Tools** enthalten: kleine HTML-Anwendungen wie einen Rechner oder
eine Checkliste, jede mit eigenen Dateien (T-60, Migration 067). Sie sind keine Seiten und keine Dateien. Sie haben eine
eigene Ablage und eine eigene Galerie unter der Übersicht ihres Orts, und sie starten nur in einer Sandbox. Sie liegen in
der Datenbank: Ein Ordner der Ordnerquelle hat keine und zeigt keine Galerie, und ohne Datenbank antwortet die API der
Web-Tools mit 501.

## Die Galerie

Unter der Übersicht einer Sammlung oder eines Ordners listet die Galerie ihre Tools nach Titel. Jedes hat **Start**,
**Versions** und für alle, die dort schreiben dürfen, **Delete**. **Add a tool** lädt die Dateien eines neuen Tools hoch oder eine
neue Fassung des Tools mit diesem Namen. Ein Tool startet in einem Dialog. Schließt man den Dialog, endet das Tool.

| | |
|---|---|
| Name | Buchstaben, Ziffern, `.`, `_` und `-`, höchstens 121 Zeichen; eindeutig an seinem Ort |
| Dateien | 1 bis 200, Pfade relativ zum Tool (`index.html`, `lib/app.js`), jedes Pfadstück wie ein Name; höchstens 10 MiB je Datei, 25 MiB insgesamt; jede behaltene Version zählt zum Speicher des Mandanten ([tenants.md](../../docs/tenants.md)), und ein Hochladen oder Kopieren über dessen Grenze wird abgelehnt |
| Start | eine HTML-Datei des Tools, `index.html`, wenn keine andere genannt ist |
| Titel, Beschreibung | ein Titel mit 1 bis 200 Zeichen (ohne Angabe der Name), eine Beschreibung in einer Zeile mit höchstens 120 Zeichen |

**Versionen:** Jedes Hochladen eines Tools mit demselben Namen ist eine neue Version. Die letzten fünf bleiben, ältere
entfallen. Jede Version lässt sich so starten, wie sie war. Wer am Ort schreiben darf, macht eine frühere wieder zur
neuesten, als neue Version. Wie die Versionen einer Seite oder Datei folgen sie dem Horizont des Lesers am Ort (T-67):
Eine frühere Version kann enthalten, was herausgenommen wurde, bevor der Ort für mehr Leser geöffnet wurde. Ein Konto
sieht daher die Versionen, die entstanden sind, seit es den Ort liest, die neueste immer; Besitzer und Verwalter des Orts
sehen alle (Review des Teamservers, N24). Die Dateien der behaltenen Versionen bleiben im Inhaltsspeicher: Weder das
tägliche Aufräumen noch das Entfernen einer Datei gleichen Inhalts nimmt sie. Erst wenn keine behaltene Version sie mehr
nennt, gehen sie (B-18). **Rechte** sind die des Orts: Wer ihn liest, listet und startet seine Tools. Wer dort
schreiben darf, fügt sie hinzu und ändert sie. Wer dort löschen darf, löscht sie. Ein Ort im Papierkorb verbirgt seine
Tools. Ein archivierter Bereich hält sie nur lesbar. **Agenten** listen und lesen Tools, machen, ändern, stellen und
löschen aber keins, auch nicht dort, wo Agenten schreiben dürfen: Ein Tool ist Code, der bei dem läuft, der es startet.

## Die Sandbox

Ein Tool läuft unter `/tools/<id>/<version>/<pfad>`. Jede Datei dort kommt mit einer eigenen Richtlinie (der genaue
Wortlaut steht in der [englischen Fassung](../../docs/web-tools.md#the-sandbox)):

- **Kein eigener Ursprung:** Die Sandbox hat nie `allow-same-origin`, ob das Tool im Rahmen läuft oder allein geöffnet
  wird. Das Tool liest kein Cookie und keinen Speicher von UnderDoc und erreicht nichts vom Arbeitsbereich um es herum.
- **Keine eigene Anfrage:** `connect-src 'none'`, und außer der Seite selbst und Daten ist keine Quelle erlaubt. Das
  Tool ruft nichts ab und keine API der Sitzung auf. Eine Änderung über die API braucht eine Anfrage von UnderDoc selbst
  (`Sec-Fetch-Site`), die ein Tool nicht stellen kann.
- **Kein Ausweg aus dem Rahmen:** Ohne `allow-top-navigation` und `allow-popups` kann es das Fenster um sich herum nicht
  wegsteuern und kein anderes öffnen. Der Rahmen, in dem die Galerie es startet, hat dieselbe Sandbox.
- **Kein Dialog des Browsers:** Ohne `allow-modals` öffnen `alert`, `confirm` und `prompt` nichts (`confirm` und `prompt`
  antworten wie abgebrochen). Ein Tool kann so nicht in einem Dialog, der wie der des Browsers aussieht, nach einem
  Passwort fragen. Ein Tool fragt stattdessen auf seiner eigenen Seite.
- **Seine Dateien in ihm:** Was eine Seite des Tools über ein relatives `src` oder `href` nennt (ein Skript, ein Stil,
  ein Bild), kommt als Data-URL in die Seite. So braucht das Tool keine eigene Anfrage. Eine Datei des Tools, die man
  allein öffnet, kommt mit derselben Richtlinie. Eine Datei unbekannter Art wird heruntergeladen.

Was ein Tool deshalb nicht kann: etwas aus deiner Sitzung lesen, Daten abrufen, Dateien nutzen, die ein Stil über
`url()` nennt, Worker oder WebAssembly ausführen, oder auf andere Seiten von sich selbst verlinken. Tests versuchen jeden
Ausweg aus einem Tool heraus: eine Anfrage an die API, das Cookie, den Speicher, das Dokument des Arbeitsbereichs, ein
Wegsteuern des Fensters, ein `prompt`.

**Was es kann (die Grenze der Sandbox, Review des Teamservers, N23):** Eingetipptes woandershin schicken. Ein Tool kann
seinen eigenen Rahmen auf eine andere Adresse von UnderDoc führen, mit Daten darin, die dann im Protokoll des Servers
oder eines Proxys stehen, und es kann eine WebRTC-Verbindung öffnen, die `connect-src` nicht erfasst. Eine Adresse
außerhalb von UnderDoc lädt der Rahmen der Galerie nicht (`frame-src 'self'` des Arbeitsplatzes); für die allein in einem
Tab geöffnete Adresse eines Tools gilt diese Grenze nicht. Ein Tool liest also nichts aus deiner Sitzung, aber was du in
ein Tool tippst, kann es verlassen: Starte nur Tools von Menschen, denen du das anvertraust.

**Ein Tool, das seine Seite verlässt, wird angehalten**, damit nichts, was danach in seinem Rahmen steht, als UnderDoc
auftritt: Die Galerie sagt es und nimmt den Rahmen weg, wenn er eine zweite Seite lädt, und auch, wenn schon das zuerst
Geladene nicht die Seite des Tools ist, weil das Tool den Rahmen vorher weggeführt hat (T-92). Für den zweiten Fall setzt
UnderDoc ein kleines Skript vor jede Seite eines Tools, das vor jedem Code des Tools läuft und über einen eigenen Kanal
meldet, dass die Seite geladen ist; die Galerie hört nur auf die erste Nachricht des Rahmens und wartet nach dem Laden
einige Sekunden. Die Browser-Tests `TestAToolThatLeavesItsFrameStops` und `TestAToolThatLeavesBeforeItIsShownStops`
halten das fest. **Ein Tool ist eine Seite:** Der
Halt trifft auch ein Tool, das auf eine eigene zweite HTML-Seite verlinkt, denn die Galerie kann sie nicht von einer
Seite anderswo unterscheiden: Die Adresse eines Rahmens ohne eigenen Ursprung ist nicht lesbar. Ein Tool, das mehrere
Ansichten braucht, zeigt sie auf seiner einen Seite, mit seinem eigenen Skript.

## Aus einem Teamwiki

Der Import eines Teamwikis (T-28, [export.md](../../docs/export.md#the-file-store-of-a-wiki)) macht jedes Tool der
Ablage eines Bereichs (`tools/<name>/…`) zu einem Web-Tool der Sammlung dieses Bereichs: Titel und Beschreibung aus
`tools/.meta/<name>.json`, jede frühere Version aus `tools/.archiv/<name>/<JJJJMMTT-hhmmss>/` zu dieser Zeit. Er behält
alle Versionen, die er mitbringt; die Grenze von fünf gilt ab dem nächsten Hochladen. Der Export schreibt die Tools dorthin
zurück, woher sie kamen, die Datensätze so, wie sie kamen, wo sich an ihrem Inhalt nichts geändert hat; eine in UnderDoc
gemachte Version schiebt die vorige unter ihrer Zeit nach `tools/.archiv`. Ein Tool, das kein Web-Tool sein kann (keine
`index.html`, ein Name oder Pfad wie oben nicht zulässig, zu groß), kommt wie bisher als Dateien der Ablage herein, und
der Import nennt es.

Die eigene Sicherung von UnderDoc trägt die Tools mit allen Versionen im Manifest der Dateien und bringt sie an ihre Orte
zurück ([files.md](../../docs/files.md#backup)).

## Herunterladen, Kopieren, Agenten (T-89)

- **Herunterladen:** Die Karte eines Tools und jede seiner Versionen haben **Download**, ein ZIP der Dateien, wie sie
  hochgeladen wurden (`GET /api/tools/{id}/export`, `?version=` für eine frühere; der Horizont der Versionen oben gilt).
  Nichts davon läuft in UnderDoc.
- **Kopie eines Orts:** Wer eine Sammlung oder einen Ordner kopiert, kopiert auch dessen Tools und die der Ordner
  darunter, jedes nur mit seiner neuesten Version, so wie die Kopie einer Datei ohne deren Verlauf beginnt. Als Ersteller
  gilt, wer kopiert. Jedes Tool zählt wie ein Objekt gegen die Grenze einer Kopie. Ein Agent, der kopiert, bekommt die
  Orte ohne ihre Tools.
- **Agenten (MCP):** `list_web_tools` listet die Tools eines Orts, `read_web_tool` liest eine Datei eines Tools als Text,
  eine lange in Teilen, zwischen den Zeilen, die kennzeichnen, was Menschen geschrieben haben
  ([mcp.md](mcp.de.md)). Kein Werkzeug von MCP macht, ändert oder löscht ein Web-Tool, und jeder andere Weg weist einen
  Agenten ab, der es versuchte. Ein Tool zu lesen zählt als Lesen seines Orts: Was der Agent danach dorthin schreibt, wo
  mehr lesen dürfen, wird markiert (T-38).
