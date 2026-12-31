# KI

<p><a href="../../docs/ai.md">English</a> · <b>Deutsch</b></p>

Das Modul **AI** beantwortet eine Frage aus den Dokumenten, die eine Person lesen darf, und nennt die Seiten, aus denen
die Antwort stammt ([ADR-39](../../backlog/ADR-39-ai-models-through-one-gateway.md), T-112, T-113, Migration 106). Es
ist standardmäßig aus ([docs/modules.md](../../docs/modules.md)). Eingeschaltet tut es nichts, bis ein Administrator ein
Modell einrichtet: Ohne das verlässt nichts den Server.

## Das Modell

Ein Modell je Mandant, in der Verwaltung des Profils unter **AI** (`/admin/ai`). Einrichten darf es nur ein
Administrator, der im Browser angemeldet ist, nie ein Agent, ein Schlüssel oder ein Job. Jeder Endpunkt, der die
Chat-API von OpenAI spricht, geht: ein gehosteter, Mistral oder einer im eigenen Netz (Ollama, vLLM, LocalAI).

| | |
|---|---|
| Address | die Basis der API, `https://…/v1`; UnderDoc sendet an `<address>/chat/completions` und sonst nirgends hin; ohne Benutzer, Query oder Fragment |
| Model | der Name, unter dem der Endpunkt das Modell kennt |
| Key | optional; versiegelt im Tresor als Geheimnis `ai:key` ([docs/secrets.md](../../docs/secrets.md)), gesendet als `Authorization: Bearer`, nie wieder gezeigt, weder in der Seite noch in der API noch im Log; braucht `UNDERDOC_SECRET_KEY` |
| Timeout | 5 bis 120 Sekunden, Standard 60 |
| Answer length | 100 bis 4000 Token, Standard 800 |
| Per person | 1 bis 1000 Nutzungen je Stunde, Standard 30 |
| Per workspace | 1 bis 100000 Nutzungen je Tag, Standard 1000 |

**Der Weg nach außen ist die Allowlist des Betreibers.** Das Modell wird nur über denselben Client erreicht wie die
Quellen (`UNDERDOC_SOURCE_TARGETS`, [connectors.de.md](connectors.de.md#erlaubte-ziele)): Eine Adresse
außerhalb wird beim Einrichten und bei jeder Verbindung abgelehnt; ein Modell im eigenen Netz braucht sein Netz in der
Liste, und ein anderer Port als 443 oder 80 seinen Port (`192.0.2.7:11434` für ein Ollama). UnderDoc folgt keiner Weiterleitung und liest höchstens 1 MiB einer Antwort. **Remove the model** löscht das
Modell samt Schlüssel.

## Fragen

```text
GET  /api/ai           {"ready": true}; für Administratoren auch "setup" (ohne den Schlüssel, nur ob einer gesetzt ist)
POST /api/ai/answer    {"question": "…"}  →  {"answer": "…", "sources": [{"n": 1, "id": "…", "anchor": "…", "title": "…", "cited": true}]}
                       eine Datei oder ein Anhang als Quelle hat auch "page" (ihres Textes), ein Anhang "attachment" und "name"
```

Fragen darf eine angemeldete Person oder ihr Agent, nicht der Besucher eines Freigabelinks. Eine Frage hat höchstens
1000 Zeichen.

**Das Modell liest als Agent der Person.** UnderDoc sucht die Frage mit den Rechten der Person (die Suche aus
[docs/search.md](../../docs/search.md), ohne Archiv und Papierkorb) und liest die Treffer dann in einer Abfrage noch
einmal aus der Datenbank, jeden mit `object_decide(…, 'read', agent => true)`. Was die Person nicht lesen darf, was ihre
Agenten nicht lesen dürfen (*No agents*, [docs/rights.md](../../docs/rights.md)), was im Papierkorb liegt und was einem
anderen Mandanten gehört, erreicht das Modell nie, auch wenn der Index der Suche hinterherhinkt. Der Text ist der
gespeicherte Text der Seite, ab dem Block, auf den der Treffer zeigt; höchstens sechs Seiten, je 6000 Zeichen und
insgesamt 24000. Ein Vorschlag eines Agenten, der in einem geprüften Ordner wartet, gehört nicht zur Seite und wird nie gesendet.

**Dateien und Anhänge sind ebenfalls Quellen** (T-139, [ADR-44](../../backlog/ADR-44-agents-ask-the-ai-and-files-as-sources.md)).
Die Suche behält einen Treffer je Objekt, der Text eines Anhangs verschwände also hinter seiner Seite; die Frage wird
deshalb ein zweites Mal nur über die Texte von Dateien gesucht, und die Treffer beider Suchen werden abwechselnd genommen.
Ein Treffer in einer Datei der Ansicht Dateien gibt den Text ihrer **aktuellen Version**, die jeder ihrer Leser liest,
nie eine ältere (der Horizont aus T-67); ein Treffer in einem Anhang einer Seite gibt den Text dieses Anhangs, nach den
Rechten seiner Seite und dem Horizont des Lesers darauf (einer, den nur Versionen von vor seinem Kommen zeigten, ist
nicht seiner, [rights.md](../../docs/rights.md#known-limits)), gefunden über die Seite und den Namen, den die Suche zeigt, nie eine Datei, die ein Block der Seite
nur anzeigt (`/api/files/<id>/content`): Eine solche Datei ist nur über einen eigenen Treffer Quelle, mit ihren eigenen
Rechten. Der Text ist der beste des Inhalts, was er selbst sagt vor dem, was in Pixeln erkannt wurde (OCR), ab der Seite
des Textes, auf die der Treffer zeigt, in ganzen Seiten. Es gilt dieselbe Prüfung wie für eine Seite, in derselben einen
Abfrage: Eine Datei oder ein Anhang, den die Person oder ihre Agenten nicht lesen dürfen, einer im Papierkorb und einer
eines anderen Mandanten erreicht das Modell nie, weder als Text noch als Name, Quelle oder Anzahl; ein verborgener Anhang
ändert also weder die Antwort noch den Eintrag im Log. Ein Anhang mit demselben Inhalt wie eine Datei, die die Person nicht
lesen darf, gibt den Text, den der Server aus diesen Bytes gelesen hat, aber nie den Namen oder die Adresse dieser Datei
und nie einen Text, den ein Browser dieser Datei gegeben hat: Der gehört der Datei allein (Prüfung Runde 8, M14). Text in
einer Datei ist Inhalt wie der Text einer Seite und nicht vertrauenswürdig: Der des Servers kommt aus Bytes, die jeder
hochgeladen haben kann, der eines Browsers von dem, der die Datei ändern darf (Prüfung N7). Was immer er dem Modell sagt, es bekommt nichts anderes, und eine Quelle,
die es nennt, ohne sie bekommen zu haben, wird gestrichen. Vorerst Seiten, Notiz-Boards, Dateien und Anhänge.

**Zusammenfassung und Notizen einer Datei sind ebenfalls Quellen** (T-163, [files.md](../../docs/files.md#notes-and-a-summary)):
Wer die Datei liest, liest sie, und das Modell bekommt sie nach derselben Prüfung. Ein Treffer in der Zusammenfassung oder
in den Notizen gibt dieses Feld, ein Treffer im Text den Text; die Quelle heißt `<Datei> › Summary` oder
`<Datei> › Notes` und öffnet die Datei, deren Fenster sie zeigt. So kann auch eine Datei ohne eigenen Text, etwa ein
Bild, darüber antworten.

**Passwörter erreichen das Modell nie.** Bevor etwas gekürzt wird, fällt jeder Verweis auf ein Passwort der Seite
(`::secret{…}`) heraus, und jedes als Text getippte Passwort, das die Regel aus [docs/secrets.md](../../docs/secrets.md)
findet, wird durch `[password removed]` ersetzt, auch in Code-Blöcken; ebenso Schlüssel in JSON oder YAML,
`--password`-Optionen, Passwörter in Adressen und Bearer-Token. Die Frage wird genauso gesäubert.

**Die Quellen sind die gesendeten Passagen.** Das Modell soll mit Nummern zitieren; UnderDoc behält nur Nummern der
gesendeten Passagen, streicht jede andere aus der Antwort und listet die Quellen selbst, mit `cited` für die, die die
Antwort nennt. Die Quelle eines Anhangs heißt `<Seite> › <Name>` und öffnet ihre Seite, am Block, der ihn zeigt, wo der
Treffer einen nennt; die Quelle einer Datei öffnet die Datei, bei einem PDF an der Seite, auf die der Treffer zeigt. Die Antwort ist reiner Text, nie HTML. Passt nichts, was die Person lesen darf, lautet die Antwort immer
gleich: `"notice": "Nothing you may read answers this."`, ohne Quellen und ohne Anzahl, ob nichts gefunden wurde oder
nur Verborgenes. Dann wird kein Modell gefragt.

| Antwort | Wann |
|---|---|
| 404 | das Modul ist aus oder niemand ist angemeldet |
| 409 | kein Modell eingerichtet |
| 400 | eine leere oder zu lange Frage |
| 429 | die Stunde der Person oder der Tag des Arbeitsbereichs ist aufgebraucht |
| 502 | das Modell ist gescheitert, gesagt in einem Satz (*did not answer in time*, *answered with an error (503)*, *not allowed*) |

## Für Agenten über MCP

Ein Agent fragt über das Werkzeug `ask_ai` des MCP-Servers ([docs/mcp.md](../../docs/mcp.md#tools), T-138,
[ADR-44](../../backlog/ADR-44-agents-ask-the-ai-and-files-as-sources.md)), das es nur bei eingeschaltetem Modul gibt. Es
ist derselbe Weg wie `POST /api/ai/answer`: die Suche der Person, noch einmal als ihr Agent gelesen, dieselbe Säuberung,
dieselben Grenzen und dasselbe Log. *No agents*, die Grenzen, die eine Person ihren eigenen Agenten setzt
(`PUT /api/me/agents`), und jedes Verbot gelten also; wer seinen Agenten das Lesen nimmt, lässt ihnen nichts zu fragen.
Die Nutzung zählt für die Person und wird als die eines Agenten protokolliert.

- Die Antwort steht innerhalb der Grenze der MCP-Antworten (B-7, [docs/mcp.md](../../docs/mcp.md#who-reads-what-an-agent-writes)):
  Sie entsteht aus dem, was Menschen schrieben, daher wird eine Zeile darin, die wie eine von UnderDoc aussieht, maskiert.
- Darunter eine Zeile je Quelle: Nummer, Titel, Adresse (`underdoc:<id>#<block>`, ein Anhang so, wie `read_file_page` ihn
  liest, `underdoc:<page>#a3#page=2`) und `· cited`, wo die Antwort sie nennt.
- Jede gesendete Quelle zählt für den nächsten Schreibvorgang des Agenten als gelesen, zitiert oder nicht (T-38): Wer
  nach einer Frage über Engeres dorthin schreibt, wo mehr lesen, bekommt die Leser genannt, und die Änderung wird zur
  Prüfung durch eine Person markiert.
- Ohne Modell lehnt es ab (*No AI model is set up in this workspace*), ebenso eine zu lange Frage oder eine aufgebrauchte
  Stunde; nichts Lesbares ist derselbe Text wie nichts gefunden: `Nothing you may read answers this.`

## In der Suche

Ist das Modul an und ein Modell eingerichtet, hat die Ergebnisseite der Suche über den Treffern einen Knopf **Ask the AI
about „…“**: Vor dem Drücken wird nichts gefragt, denn jede Nutzung zählt gegen die Stunde. Die Antwort erscheint als
Text, mit dem Hinweis, sie zu prüfen, darunter ihre Quellen (Seiten, Dateien und Anhänge). Jede öffnet ihre Seite oder Datei dort, wo der Treffer hinzeigte, und
ist als *cited* markiert, wenn die Antwort sie nennt. Eine Suche ohne Treffer hat stattdessen **Ask the AI for other
searches**, und jeder Vorschlag, der etwas findet, ist ein Knopf, der ihn sucht. Das Skript des Moduls
(`internal/web/modassets/ai/script.js`) steht nur in der Seite, solange das Modul an und für die Person nicht versteckt
ist ([docs/modules.md](../../docs/modules.md#the-script-of-a-module)). Administratoren erreichen die Einrichtung des
Modells unter Administration › AI.

## Vorschläge für eine Suche ohne Treffer

```text
POST /api/ai/suggest   {"q": "…"}  →  {"suggestions": ["…", "…"]}
```

Für eine Suche ohne Treffer schlägt das Modell bis zu drei andere Suchen vor (T-64): andere Wörter, Synonyme, eine
korrigierte Schreibweise. **Nur die Suche geht hinaus**, von Passwörtern gesäubert wie eine Frage und höchstens 200
Zeichen, nie ein Wort einer Seite: Das Modell weiß nichts davon, was da ist. UnderDoc sucht danach jeden Vorschlag mit
den Rechten der Person und gibt nur die zurück, die etwas finden, ohne Anzahl. So verrät ein Vorschlag nie eine Seite,
die die Person nicht lesen darf. Antworten, Grenzen und Log sind die einer Frage (Zweck `suggest`).

## Das Log

Jede Nutzung ist ein Eintrag der Klasse `ai` ([docs/rights.md](../../docs/rights.md)) und wird **vor** dem Senden
geschrieben: Lässt er sich nicht schreiben, wird nichts gesendet. Der Eintrag `ai` nennt Zweck, Modell, Zahl der
Passagen und Zeichen; `ai result` die verbrauchten Token oder den Fehler. Nie die Frage, ein Wort einer Seite, einen
Titel oder eine ID. Die Nutzung eines Agenten ist die der Person, als die eines Agenten markiert. Die Grenzen zählen
diese Einträge unter einer Sperre je Mandant, sodass mehrere Instanzen, die gleichzeitig fragen, sie nie gemeinsam
überschreiten. Administratoren behalten die Klasse 30 bis 3650 Tage, Standard 365 (`"ai"` in `PUT /api/log/settings`).
Das Einrichten, Ändern und Entfernen des Modells wird in der Klasse `audit` protokolliert, der Schlüssel nur als
*key set*.

## Noch nicht

Andere Objektarten als Quellen (Listen, Tabellen von Datenseiten).
