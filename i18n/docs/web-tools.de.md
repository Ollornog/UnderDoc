# Web-Tools

<p><a href="../../docs/web-tools.md">English</a> · <b>Deutsch</b></p>

Eine Sammlung oder ein Ordner der Dokumente kann **Web-Tools** enthalten: kleine HTML-Anwendungen wie einen Rechner oder
eine Checkliste, jede mit eigenen Dateien (T-60, Migration 067). Sie sind keine Seiten und keine Dateien. Sie haben eine
eigene Ablage und eine eigene Galerie unter der Übersicht ihres Orts, und sie starten nur in einer Sandbox.

## Die Galerie

Unter der Übersicht einer Sammlung oder eines Ordners listet die Galerie ihre Tools nach Titel. Jedes hat **Start**,
**Versions** und für alle, die dort schreiben dürfen, **Delete**. **Add a tool** lädt die Dateien eines neuen Tools hoch oder eine
neue Fassung des Tools mit diesem Namen. Ein Tool startet in einem Dialog. Schließt man den Dialog, endet das Tool.

| | |
|---|---|
| Name | Buchstaben, Ziffern, `.`, `_` und `-`, höchstens 121 Zeichen; eindeutig an seinem Ort |
| Dateien | 1 bis 200, Pfade relativ zum Tool (`index.html`, `lib/app.js`), jedes Pfadstück wie ein Name; höchstens 10 MiB je Datei, 25 MiB insgesamt |
| Start | eine HTML-Datei des Tools, `index.html`, wenn keine andere genannt ist |
| Titel, Beschreibung | ein Titel mit 1 bis 200 Zeichen (ohne Angabe der Name), eine Beschreibung in einer Zeile mit höchstens 120 Zeichen |

**Versionen:** Jedes Hochladen eines Tools mit demselben Namen ist eine neue Version. Die letzten fünf bleiben, ältere
entfallen. Jede Version lässt sich so starten, wie sie war. Wer am Ort schreiben darf, macht eine frühere wieder zur
neuesten, als neue Version. **Rechte** sind die des Orts: Wer ihn liest, listet und startet seine Tools. Wer dort
schreiben darf, fügt sie hinzu und ändert sie. Wer dort löschen darf, löscht sie. Ein Ort im Papierkorb verbirgt seine
Tools. Ein archivierter Bereich hält sie nur lesbar.

## Die Sandbox

Ein Tool läuft unter `/tools/<id>/<version>/<pfad>`. Jede Datei dort kommt mit einer eigenen Richtlinie (der genaue
Wortlaut steht in der [englischen Fassung](../../docs/web-tools.md#the-sandbox)):

- **Kein eigener Ursprung:** Die Sandbox hat nie `allow-same-origin`, ob das Tool im Rahmen läuft oder allein geöffnet
  wird. Das Tool liest kein Cookie und keinen Speicher von UnderDoc und erreicht nichts vom Arbeitsbereich um es herum.
- **Keine Anfrage:** `connect-src 'none'`, und außer der Seite selbst und Daten ist keine Quelle erlaubt. Das Tool ruft
  keine API der Sitzung auf und lädt nichts von irgendwo. Eine Änderung über die API braucht eine Anfrage von UnderDoc
  selbst (`Sec-Fetch-Site`), die ein Tool nicht stellen kann.
- **Kein Ausweg:** Ohne `allow-top-navigation` und `allow-popups` kann es das Fenster um sich herum nicht wegsteuern und
  kein anderes öffnen. Der Rahmen, in dem die Galerie es startet, hat dieselbe Sandbox.
- **Seine Dateien in ihm:** Was eine Seite des Tools über ein relatives `src` oder `href` nennt (ein Skript, ein Stil,
  ein Bild), kommt als Data-URL in die Seite. So braucht das Tool keine eigene Anfrage. Eine Datei des Tools, die man
  allein öffnet, kommt mit derselben Richtlinie. Eine Datei unbekannter Art wird heruntergeladen.

Was ein Tool deshalb nicht kann: Daten abrufen, Dateien nutzen, die ein Stil über `url()` nennt, Worker oder WebAssembly
ausführen, oder auf andere Seiten von sich selbst verlinken. Tests versuchen jeden Ausweg aus einem Tool heraus: eine
Anfrage an die API, das Cookie, den Speicher, das Dokument des Arbeitsbereichs, ein Wegsteuern des Fensters.

## Noch nicht

Tools eines Teamwikis (`tools/<name>/…` in seiner Ablage, T-28) kommen noch als Dateien der Ablage herein. Ihre Übernahme
als Web-Tools, ihr Export als Anhang, MCP und das Kopieren eines Orts mit seinen Tools folgen.
