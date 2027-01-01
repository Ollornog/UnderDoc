# Seitenarten und Schreibregeln

<p><a href="../../docs/page-kinds.md">English</a> · <b>Deutsch</b></p>

Jede Seite nennt ihre Art, und die Art entscheidet, für wen die Seite geschrieben ist (T-20,
[ADR-33](../../backlog/ADR-33-ai-documentation-and-human-documentation.md)). Agenten dürfen jede Art schreiben; ihre
Änderungen an Doku für Menschen bleiben sichtbar, bis eine Person sie prüft
([Änderungen durch Agenten](#änderungen-durch-agenten)), und in einem [geprüften Ordner](#geprüfte-ordner) warten sie als
Vorschläge. Die Regeln jeder Art werden bei jedem Schreiben geprüft, durch jeden Zugang: den Web-Editor, die API und
später den MCP-Zugang (T-21) und den Import (T-28).
Die Regeln stehen einmal, in `internal/pagekind`; die Datenbank führt sie beim Schreiben aus.

## Arten

| Zielgruppe | Arten | Regeln |
|---|---|---|
| **Struktur und Datensätze** | `overview`, `register`, `record`, `plan`, `source` | keine Art verlangt; die Prüfung sieht nur auf die Struktur |
| **Doku für Agenten und Nachschlagewerk** | `reference`, `agent-notes` | kurz und dicht ist in Ordnung; eine Tatsache an einer Stelle; jeder Abschnitt hat eine stabile Überschrift oder Teil-ID |
| **Doku für Menschen** | `how-to`, `explanation`, `tutorial` | Stil zuerst: ein Eingangssatz für Menschen, nummerierte Schritte, das Bild an seinem Schritt, eine Überschrift je Fehler; Werte werden eingebettet, nie kopiert |

- Die Zielgruppe folgt aus der Art. Ein eigenes Feld dafür gibt es nicht.
- **Eine Seite ohne Art zählt als Doku für Menschen**, die strengere Seite. Sie bekommt eine Warnung, nie eine
  Ablehnung.
- Ein Board mit schnellen Notizen hat keine Art und keine Regeln.
- Arten werden auf Englisch geschrieben. Die Einstellungen einer Seite bieten sie in drei Gruppen an, und
  `PUT /api/pages/<id>/kind` `{"kind": "how-to"}` setzt eine (leer für keine). Eine neue Seite nimmt `kind` in
  `POST /api/pages`, oder die Art ihrer Vorlage: Anleitung und Runbook sind how-tos (Anleitungen), Entscheidung
  eine explanation (Erklärung), Besprechungsnotizen ein record (Datensatz).
- Die Art steht als `kind:` im Front Matter eines Exports, so wie ein Board mit schnellen Notizen `kind: notes` sagt,
  und ein Import liest sie zurück ([export.md](export.de.md)).

### Namen, die ein Import liest

`pagekind.Parse` liest die englischen Namen in beliebiger Groß- und Kleinschreibung, mit Leerzeichen, Unterstrichen oder
Bindestrichen (`How-to`, `agent notes`), und die deutschen Namen eines Team-Wikis:

| Deutsch | Art |
|---|---|
| `anleitung` | `how-to` |
| `erklärung`, `erklaerung` | `explanation` |
| `tutorial` | `tutorial` |
| `referenz` | `reference` |
| `agentennotizen`, `agent-notizen` | `agent-notes` |
| `übersicht`, `uebersicht` | `overview` |
| `register` | `register` |
| `datensatz` | `record` |
| `plan` | `plan` |
| `quelle` | `source` |

Ein Team-Wiki, das zwei Achsen führt, `type:` und `art:`, kommt über `pagekind.FromTeamWiki` zu einer Art, für den
Import (T-28):

| `type:` | `art:` | Art |
|---|---|---|
| `Register` | beliebig | `register` |
| `Plan` | beliebig | `plan` |
| `Quelle` | beliebig | `source` |
| `Regeln` oder `Thema` | `anleitung`, `referenz`, `erklärung`, `tutorial` | die Art, die art nennt |
| `Regeln` | keine | `agent-notes`: Regeln sind dort Konventionen und Anweisungen, denen Agenten folgen, und genau das sind Agentennotizen; Menschen dürfen sie weiterhin bearbeiten |
| `Thema` | keine | keine, also Doku für Menschen mit einer Warnung |

Teiladressen eines solchen Wikis benennen einen Teil als `#tN`; UnderDoc adressiert ihn als `#bN.tN`. Der Import muss
sie umschreiben.

## Die Prüfung beim Schreiben

Jedes Schreiben eines Blocks führt die Regeln aus. **Fehler blockieren das Schreiben**; **Warnungen kommen mit der
Antwort zurück**, jede mit einem Code, dem Block, in dem sie liegt, was falsch ist und wie man es behebt:

```json
{"code": "COPY", "level": "warning", "block": "b3",
 "message": "The value backup.example.com is copied from Network.",
 "fix": "Embed instead of copying: mark the value as a part there and embed it with :embed{ref=…}.",
 "source": "abcdefghjk#b1.t1"}
```

Ein abgelehntes Schreiben antwortet mit 400, mit `error` und `findings`. Die Antwort jedes geschriebenen Blocks
(`POST /api/pages/<id>/blocks`, `PUT …/blocks/<block>`) trägt die Warnungen der ganzen Seite in `findings`. Die Seite
zeigt sie eingeklappt über ihrem Text jedem, der sie ändern darf.

| Code | Stufe | Arten | Was er findet |
|---|---|---|---|
| `KIND` | error | alle | eine Art, die keine ist, wenn sie gesetzt wird |
| `FRONT-MATTER` | error | alle | einen Block, der mit Front Matter beginnt (`---`, ein Schlüssel wie `kind:` oder `title:`, `---`) |
| `ID` | error | alle | eine Teil-ID, die in einem Block zweimal geöffnet wird |
| `KIND-MISSING` | warning | keine | eine Seite mit Text und ohne Art |
| `START` | warning | how-to, explanation, tutorial | das Erste ist kein Absatz aus mindestens drei Wörtern |
| `STEPS` | warning | how-to | nirgends eine nummerierte Liste |
| `COPY` | warning | how-to, explanation | eine Adresse, E-Mail, URL, einen Pfad oder Hostnamen, der auch in einem Nachschlagewerk oder Datensatz steht, den die schreibende Person liest, mit seiner Quelle |
| `IMAGE-LINK` | warning | Doku für Menschen | einen Link auf ein Bild (`[plan](plan.png)`), statt es zu zeigen |
| `ERROR-TABLE` | warning | Doku für Menschen | eine Tabelle, deren Kopf Fehler nennt, mit drei Zeilen oder mehr |
| `STABLE-HEADINGS` | warning | reference | keine Überschriften oder Teile in einer Seite aus mehreren Blöcken, oder eine Überschrift doppelt |
| `EMBED` | warning | alle | eine Einbettung, die für die schreibende Person nichts findet |
| `DESCRIPTION` | warning | alle | eine Beschreibung mit mehr als 120 Zeichen |
| `OVERVIEW` | warning | Ordner | einen Ordner mit zwei Seiten oder mehr und keiner Seite der Art overview (nur in der Liste der Probleme) |
| `FOLDER-SIZE` | warning | Ordner | mehr als 25 Seiten direkt in einem Ordner (nur in der Liste der Probleme) |
| `PAGE-SIZE` | warning | alle | eine Seite mit mehr als 25 KB Text (ADR-34) |
| `LINK` | warning | alle | einen Link auf ein Objekt von UnderDoc (`/o/<id>`, `underdoc:<id>`), der für die schreibende Person nichts findet: „link to nowhere“ (ADR-34) |
| `UNLINKED-FILE` | warning | alle | eine an die Seite angehängte Datei, die kein Block zeigt oder verlinkt: „file nobody links to“ (ADR-34) |
| `REF` | warning | alle | ein Referenzfeld, das gar keine Seite nennt, etwa ein Kunde ohne Seite: nur ein Name oder eine Seite, die es nicht mehr gibt; nie eine, die der Schreibende nicht lesen darf (T-195, [data-pages.de.md](data-pages.de.md#referenzfelder)) |

**Warum so wenig blockiert:** Standardmäßig wartet nichts (ADR-33). Eine Seite wird Block für Block geschrieben, also
kann eine Regel über die ganze Seite (ein Eingangssatz, nummerierte Schritte) nicht gelten, während der erste Block
geschrieben wird. Die Heuristiken (kopierte Werte, Fehlertabellen) können falsch liegen, und eine Person darf nie durch
eine Vermutung aufgehalten werden. Ein Fehler ist nur, was sicher kaputt ist und sich immer im selben Schreiben beheben
lässt: eine Art, die es nicht gibt, Front Matter im Text, wo es nichts bedeutet, und eine Teil-ID, die nicht mehr
eindeutig ist.

**Kopierte Werte:** Werte sind, was sich ändert (Adressen, Ports mit ihrem Host, Pfade, Mail, URLs). Sie werden mit den
Nachschlagewerken und Datensätzen verglichen, die die schreibende Person lesen darf, so scheint eine verborgene Seite nie
durch eine Warnung durch. Steht der Wert in einem Teil, ist die Quelle der Teil, bereit zum Einbetten. Links auf andere
Seiten von UnderDoc zählen nicht.

### Codes des Team-Wikis

| Team-Wiki | UnderDoc |
|---|---|
| `ART-FEHLT` | `KIND-MISSING` |
| `ID` | `ID` (eine Teil-ID zweimal; Seiten-IDs vergibt UnderDoc) |
| `ANFANG` | `START` |
| `EINBETTUNG` | `EMBED` |
| `ABSCHRIFT` | `COPY` |
| `BILD-LINK` | `IMAGE-LINK` |
| `UEBERSICHT` | `OVERVIEW` |
| höchstens 25 Seiten in einem Ordner | `FOLDER-SIZE` |

## Für Menschen und für Agenten

- **Menschen** sehen oben die Beschreibung als Zusammenfassung, unter dem Titel die Art und die Zielgruppe, und den Text
  ohne Front Matter oder IDs.
- **Agenten** lesen die rohe Seite: `GET /api/pages/<id>/raw` liefert die Seite als ihre Markdown-Datei, mit ihrem Front
  Matter (`id`, `kind`, `title`, `description`, `tags` …) und der Markierung `<!-- block bN -->` vor jedem Block, so wie
  ein Export sie schreibt. Dafür braucht es das Recht, die Seite zu lesen.

## Änderungen durch Agenten

Jede Version eines Blocks hält fest, ob ein Agent sie schrieb (`block_versions.agent`, Migration 034). Das wird aus der
Anmeldung der Anfrage genommen, wie der Client des Gates sie geprüft hat (`account.User.Agent`, ADR-32, ADR-36), durch
einen Trigger in der Datenbank, nie aus etwas, das ein Client schickt. Die Liste der Versionen kennzeichnet eine solche
Änderung mit `(AI)`.

**Auf Doku für Menschen** (how-to, explanation, tutorial oder ohne Art):

- Jeder Block, den ein Agent geändert und niemand geprüft hat, trägt unter seinem Text den Hinweis
  **„Written by AI, not checked“**, für alle, die die Seite lesen, mit dem, für wen der Agent arbeitet, und wann. Ein
  Block, den ein Agent angelegt hat, sagt „Added by AI“, und ein Block, den ein Agent herausgenommen oder auf eine andere
  Seite verschoben hat, wird unter der Seite aufgeführt.
- Weitere Änderungen eines Agenten erweitern den Hinweis: Was eine Person im Diff sieht, ist alles, seit zuletzt eine
  Person den Block gesehen hat. Ein Block, den ein Agent angelegt und wieder herausgenommen hat, bevor jemand ihn geprüft
  hat, lässt nichts zu prüfen.
- Wer die Seite ändern darf, öffnet die Änderung als **Diff** (Review) und setzt entweder **Checked** oder **nimmt sie
  zurück**: Der Text davor kommt zurück, ein Block, den ein Agent angelegt hat, verschwindet, ein gelöschter Block kommt
  dort wieder, wo er stand, mit seiner ID. Ein Block, den ein Agent wegverschoben hat, wird von dort zurückverschoben,
  wohin er ging, deshalb wird für ihn nur Checked angeboten.
- Eine Prüfung nennt die Änderung, die sie gesehen hat (`{"version": n}`); eine ältere Änderung, die Änderung eines
  anderen Blocks oder eine, der ein Agent inzwischen nachgelegt hat, wird abgelehnt (409), so ist ein Klick nie blind.
  Änderungen werden einzeln geprüft: Ein „check all“ gibt es nicht.
- Die Seite zeigt **„Checked by … on …“** für ihre letzte Prüfung, und das Protokoll hält jede Prüfung und jedes
  Zurücknehmen fest.
- **Wenn eine Person einen Block selbst bearbeitet, verschwindet sein Hinweis**, denn sie hat ihn gerade gelesen.
- **Was überall gelöscht wurde, behält seine Hinweise** (T-170): Zurückgeholt oder als Kopie anstelle einer Einbettung
  behalten, will ein Block, den noch niemand geprüft hat, wieder geprüft werden.
- **Ein Agent prüft nie**, auch nicht im Namen seiner Person: Prüfen und Zurücknehmen lehnen jede Anfrage ab, die keine
  Sitzung ist (die Obergrenze der Gruppe Agenten, ADR-36). Ein Agent darf auch nicht die Art einer Seite, die Menschen
  geschrieben haben, auf eine Art der Agentenseite ändern, was ihre Hinweise verstecken würde; eine Seite, die nur
  Agenten geschrieben haben, darf er frei einordnen.

**Auf der Agentenseite** (reference, agent notes) sagt die Seite einmal **„Maintained by AI“** und trägt keinen Hinweis
je Änderung, außer einem: eine Änderung, die nach dem Lesen von etwas geschrieben wurde, das weniger lesen dürfen als
die Seite.

**Nach dem Lesen von etwas, das weniger lesen dürfen** (T-38, [mcp.de.md](mcp.de.md#wer-liest-was-ein-agent-schreibt)): Eine
Änderung eines Agenten, der kurz zuvor etwas gelesen hat, das weniger lesen dürfen als die Seite, trägt neben ihrem
Hinweis eine zweite Markierung, auf jeder Seitenart, und die Seite steht bei den zu prüfenden Änderungen. Sie bleibt, bis
eine Person den Block prüft, auch wenn eine spätere Änderung eines Agenten ohne sie kommt. Jeder Bereich schaltet die
Markierung (standardmäßig an, wo mehr als eine Person die Instanz nutzt).
Menschen dürfen die Seite weiterhin bearbeiten. Strukturseiten tragen keines von beiden.

| Zugang | Was |
|---|---|
| `GET /api/doc/<id>` | `blocks[].ai` (`version`, `by`, `at`, `added`), `removed`, `checked`, `maintainedByAI` |
| `GET /api/pages/<id>/blocks/<block>/change` | der Diff: `before`, `now`, `version`; für alle, die die Seite ändern dürfen |
| `POST /api/pages/<id>/blocks/<block>/check` | `{"version": n}`: Checked |
| `POST /api/pages/<id>/blocks/<block>/takeback` | `{"version": n}`: zurücknehmen; ein verwendeter Block braucht einen Weg, wie beim Löschen |
| `GET /api/search?check=ai` | der Filter **AI changes to check**: Seiten mit offenen Hinweisen, die die lesende Person lesen darf, mit oder ohne Wörter, und Listen mit einer Zeile oder einem Feld, das ein Agent änderte und niemand prüfte (T-152, [lists.md](lists.de.md#änderungen-durch-agenten)), solange ihr Modul an ist |

**Für den Import (T-28):** Ein Team-Wiki führt seine Prüfung als `geprüft: <KÜRZEL> <JJJJ-MM-TT>` im Front Matter einer
Seite. `pagekind.ParseChecked` liest sie, und `db.MarkPageChecked` gibt die Markierung jedem Block der Seite und beendet
ihre Hinweise. Sie hat keinen Zugang in der API, und Agenten dürfen sie nicht aufrufen.

Die [Inbox](#die-inbox) listet diese Hinweise für jede Seite, die die Person ändern darf, neben den Vorschlägen [geprüfter Ordner](#geprüfte-ordner).

## Geprüfte Ordner

Eine Sammlung, ein Bereich (Space) oder ein Ordner kann **geprüft** sein (T-35, M-20, Migration 086). Dort wird eine
Änderung eines Agenten an Doku für Menschen nicht gespeichert, sondern **wartet als Vorschlag**, bis eine Person sie
annimmt oder zurücknimmt. Lesende sehen die Seite, wie sie war, ebenso Suche, Exporte, Einbettungen und die Versionen:
Ein Vorschlag ist keine Version.

**Der Modus.** `objects.reviewed` auf einer Sammlung, einem Bereich oder Ordner; er gilt für alles darunter, und nichts
darunter schaltet ihn ab. Die Dateien, die ein Bereich benennt (die Wurzel der Ansicht Dateien, verlinkt als „files of
this space“, `space_files`), haben den Modus des Bereichs ebenfalls, und ein Agent darf nicht ändern, welche Wurzel ein
geprüfter Bereich benennt. Nur wer den Ort verwaltet, schaltet ihn, im Browser (`PUT /api/objects/<id>/reviewed`
`{"reviewed": true|false}`): nie ein Agent, ein Schlüssel oder ein App-Passwort, auch nicht auf einer Seite oder in
privaten Notizen. Ihn auszuschalten wendet nichts an: Was wartet, wartet weiter. Die Einstellungen des Bereichs oder
Ordners zeigen den Schalter, und der Kopf jeder Seite darunter sagt **Reviewed** und, wenn es von oben gilt, woher.

**Neben „Wer hier schreibt“.** Ein Ort sagt auch, wer ihn schreibt ([rights.md](rights.de.md#wer-hier-schreibt),
T-187): nur Menschen, gemeinsam oder nur KI. Beide Einstellungen sind getrennt. An einem Ort „nur Menschen“ wird die
Änderung eines Agenten abgewiesen und wartet nicht als Vorschlag. An einem Ort „nur KI“, der zugleich geprüft ist,
wartet die Änderung eines Agenten, und eine Person nimmt sie an oder verwirft sie; Menschen schreiben dort nicht selbst.
Das Umschalten der einen oder anderen Einstellung wendet nichts auf das an, was wartet.

**Was wartet und was nicht.** Von einem Agenten (`account.User.Agent`: OAuth, Schlüssel, App-Passwörter, jede
MCP-Anfrage):

| Änderung | An einem geprüften Ort |
|---|---|
| Text von Doku für Menschen (how-to, explanation, tutorial, ohne Art): ein Block hinzugefügt, geändert, gelöscht oder innerhalb der Seite verschoben; `write` und `replace` | wartet als Vorschläge, einer je Block |
| Titel, Tags, Art, Beschreibung, Felder, Suchbegriffe allein (T-124) einer solchen Seite; ihre Verschiebung an einen anderen Ort; ihr Papierkorb | wartet als Vorschlag der Seite |
| Eine neue Seite der Doku für Menschen (`create_page`, `POST /api/pages`, aus einer Vorlage) | wartet als Vorschlag ihres Orts: Es wird kein Objekt angelegt, im Baum zeigt sich nichts |
| Agentenseite (reference, agent notes) und Struktur (overview, register, record, plan, source), Ordner | ändert sich sofort (ADR-33) |
| Eine Seite der Agentenseite zu Doku für Menschen machen | wartet (die Art ist der Vorschlag) |
| Dateien: eine neue Datei, eine neue Version (auch über den Einmal-Link von MCP `upload_link`), Dateinotizen; ein Anhang von Doku für Menschen | wartet als Vorschlag mit seinen Bytes (siehe [Vorschläge von Dateien](#vorschläge-von-dateien)) |
| Dateien: umbenennen, Tags, Papierkorb, eine Verschiebung innerhalb des Orts | **verweigert**: Das tut eine Person |
| Listen: ein Feld oder eine Zeile hinzugefügt oder geändert (T-129) | **verweigert**; auch eine hineinkopierte Liste mit Feldern oder Zeilen |
| Doku für Menschen an den Ort verschoben, oder ein Ordner, der welche enthält, hinein- oder herausverschoben; ein Block oder Abschnitt auf eine andere Seite oder von dort verschoben (`move` mit einem Block oder Abschnitt) | wartet als Vorschlag dessen, was verschoben wird (siehe [Vorschläge von Verschiebungen](#vorschläge-von-verschiebungen)) |
| Doku für Menschen (oder ein Ordner, der welche enthält) aus dem Papierkorb an den Ort zurückgeholt; überall Gelöschtes in eine solche Seite zurückgeholt oder dort als Kopie behalten | wartet als Vorschlag (siehe [Vorschläge von Verschiebungen](#vorschläge-von-verschiebungen)) |
| Ein Ordner mit Doku für Menschen in den Papierkorb gelegt; Kopie an den Ort; Ausrichtung, Teile, Breite, Vorlage, Umwandeln | **verweigert**: Das tut eine Person |
| Kommentare | frei, wie überall |

**Ein Vorschlag** liegt in seiner eigenen Tabelle (`proposals`), nie in `blocks`, `block_versions` oder `objects`. Er
nennt sein Objekt, was er ändert (`op`: block, title, tags, kind, description, fields, move, trash, page; seit T-124 auch
file, version, attach, notes), bei einem Block die Version des Blocks, gegen die er gemacht wurde (`base`), beim Rest,
wie das Geänderte damals stand (`was`, Migration 123), und wessen Agent ihn gemacht hat. Ein Vorschlag je
Objekt, Änderungsart, Block und Person: Ein neuerer der Agenten derselben Person tritt unter neuer ID an die Stelle des
älteren, so nimmt eine Person nie an, was sie nicht gesehen hat. Neue Seiten sind die Ausnahme: Jedes `create_page` ist
ein eigener Vorschlag. Ein neuer Block bekommt die ID, die er haben wird, und den Block, nach dem er kommt. Höchstens 500
warten je Person und Objekt. Vorschläge zählen mit ihrem Text und Wert zum Speicher des Mandanten (`tenant_storage`,
Migration 088): Jenseits der Grenze des Hosters wird ein Vorschlag abgelehnt (`ErrQuota`) und nichts behalten, und einen
zurückzunehmen gibt seinen Platz wieder frei.

**Annehmen („Checked“) und Zurücknehmen.** Wer die Seite ändern darf (bei einer neuen Seite: an dem Ort anlegen darf),
sieht die Vorschläge im Kopf der Seite (**„n proposals by agents wait“**), öffnet sie als Diffs und nimmt jeden einzeln
an oder zurück. Annehmen spielt die Änderung durch den normalen Zugang erneut ab, **als diese Person**, mit ihren Rechten
und den Prüfungen der Art: Die Version ist ihre (Herkunft „proposal of … by an agent, accepted“), der Block ist von ihr
geprüft, und eine neue Seite gehört ihr. Annehmen nennt die Version des Blocks wie angezeigt (`{"version": n}`); hat sich
der Block inzwischen geändert, sagt der Vorschlag das (`stale`), und die ältere Ansicht anzunehmen wird abgelehnt (409).
Scheitert die Änderung beim Ausführen, auch weil der Browser die Anfrage abbrach, wartet der Vorschlag weiter wie zuvor
(N11). Zurücknehmen löscht den Vorschlag und ändert nichts. Nur eine Person im Browser nimmt an oder zurück: Agenten, Schlüssel
und App-Passwörter nie, auch nicht den eigenen Vorschlag. Eine lesende Person, die die Seite nicht ändern darf, sieht
keinen Vorschlag. Ein Vorschlag, der vor dem Horizont des Betrachters (T-67) entstand oder
gegen eine Version von davor, zeigt ihm keinen Text (`older`), und annehmen kann ihn nur der Besitzer oder wer die Seite
verwaltet. Beides wird protokolliert (`proposal accepted`, `proposal dropped`), ebenso das Umschalten des Modus
(`reviewed`).

### Vorschläge von Dateien

Seit T-124 (Migration 123) wartet die Datei eines Agenten als Vorschlag, wie Text (bis dahin wurde sie verweigert:
Dateien frei zu lassen hätte einen Agenten über die Anhänge ändern lassen, was eine geprüfte Seite zeigt).

- **Wo die Bytes liegen.** In der Inhaltsablage der Dateien, unter ihrem Hash, wie die Bytes jeder Version: Der Vorschlag
  nennt sie (`proposals.blob`, mit `size`, `name`, `content_type`) und hält sie in `blobs`, so behält das Aufräumen der
  Ablage (B-18, `blobRefs`) sie, solange er wartet, und gibt sie frei, sobald er zurückgenommen ist. Sie zählen zum
  Speicher des Mandanten (`tenant_storage`, der Trigger aus Migration 088, erweitert durch 123) und, solange sie warten,
  in der Quote der Wurzel der Dateien, in die sie gehen, und in der Quote des ganzen Mandanten (`UNDERDOC_FILES_QUOTA`),
  wie ein laufendes Hochladen: Ein Agent füllt einen geprüften Ordner nicht weiter als jeden anderen (M13). Das Annehmen
  prüft die Wurzel erneut; der Vorschlag verlässt die Zählung vorher, er zählt also nicht doppelt. Keine zweite Ablage,
  keine Kopie.
- **Was wartet.** Eine neue Datei in einem Ordner (`file`, ein Vorschlag des Ordners; eine mit gleichem Namen wird ein
  Vorschlag einer neuen `version` dieser Datei), eine neue Version einer Datei (`version`), ein Anhang einer Seite der
  Doku für Menschen (`attach`, mit der ID, die er haben wird, `a<n>`), Notizen und Zusammenfassung einer Datei (`notes`).
  Der Upload über den Einmal-Link von MCP wartet genauso: Der Link antwortet 202 mit `proposed`.
- **Wer die Bytes sieht.** `GET /api/proposals/<id>/content` liefert sie, wer über den Vorschlag entscheiden darf, im
  Browser, nie einem Agenten, und nur innerhalb seines Horizonts (T-67), abgeschottet wie jede Datei (`?download=1` als
  Download).
- **Annehmen** legt die Datei, die Version oder den Anhang als die Person an, in einer Transaktion mit den Bytes: Eine
  neue Datei gehört ihr. Er ist `stale` (409), wenn der Name inzwischen vergeben ist, die Datei eine neuere Version hat
  als die, die der Agent sah, die ID des Anhangs vergeben ist, sich die Notizen seither geändert haben oder der Ordner,
  die Datei oder die Seite inzwischen im Papierkorb liegt (N10). Ihr Text geht nach dem Annehmen in die Suche, nicht
  vorher.
- **Weiter verweigert:** eine Datei umbenennen, ihre Tags, ihr Papierkorb und eine Verschiebung innerhalb des geprüften
  Orts, ihr im Browser gelesener Text (M14) und eine neue ID einer Tabelle darin (N9; eine vorhandene ID liest er wie
  überall): Das tut eine Person.

### Vorschläge von Verschiebungen

Seit T-124 wartet auch, was ein Agent über die Grenze eines geprüften Orts verschiebt, als Vorschlag (bis dahin wurde es
verweigert):

- **In den Ort hinein oder aus ihm heraus.** Eine Seite Doku für Menschen, die in einen geprüften Ort verschoben wird,
  oder ein Ordner, der solche enthält, hinein oder heraus (`move`, ein Vorschlag dessen, was verschoben wird). Was
  hineinkommt, liegt bis zur Annahme frei, der Agent könnte es also noch ändern: Der Vorschlag merkt sich, wo es lag, und
  eine Prüfsumme davon und von allem darunter (Blöcke, Versionen, Anhänge, Dateiversionen und Notizen, Felder und Zeilen von Listen). Hat sich davon
  etwas geändert, ist er `stale`, auch wenn die Prüfsumme in der Verschiebung selbst noch einmal geprüft wird, mit allem
  gesperrt. Zur obersten Ebene des Arbeitsbereichs oder von dort bleibt es verweigert.
- **Ein Block oder ein Abschnitt zwischen Seiten**, von denen eine Doku für Menschen eines geprüften Orts ist
  (`blockmove`, `section`, ein Vorschlag der Seite, die er verlässt; über `move` von MCP und das Verschieben eines Blocks
  im Browser). Er zeigt den Text, den er mitnimmt, und die Seite, auf die er geht, und ist `stale`, sobald einer der
  Blöcke geändert wurde oder die Stelle, an die er soll, weg ist.
- **Annehmen** verschiebt durch denselben Zugang, als die Person: Sie braucht die Rechte der Verschiebung selbst (Löschen,
  wo es weggeht, Anlegen oder Schreiben, wo es ankommt), sonst wird es abgelehnt und wartet weiter.
- **Zurück aus dem Papierkorb** an einen geprüften Ort, was Doku für Menschen enthält (`restore`, ein Vorschlag des Orts,
  der nennt, was zurückkommt). Er ist `stale`, sobald es inzwischen zurückgekommen ist oder nach dem Vorschlag erneut
  gelöscht wurde; solange auch sein Ort im Papierkorb liegt, bleibt es verweigert. Was endgültig geht, gelöscht, mit
  dem geleerten Papierkorb oder wenn seine Frist abläuft, nimmt seine Vorschläge zum Zurückholen mit (T-156).
- **Überall Gelöschtes**, das in Doku für Menschen eines geprüften Orts zurückgeholt wird (`removed`, ein Vorschlag der
  Seite, der die Blöcke zeigt, für den Horizont so alt wie ihr Löschen), und eine Kopie davon, die dort an Stelle seiner
  Einbettungen behalten wird (Vorschläge der Blöcke, die es einbetten, wie jede Änderung eines Blocks).

**Die Wache der Datenbank.** Jedes Schreiben der Anwendung prüft den Modus in Go (`mayDo`, die Zugänge von Blöcken und
Seiten). Dahinter verweigern Constraint-Trigger auf `blocks`, `objects`, `attachments`, `file_versions`, `file_notes`,
`page_secrets`, `page_secret_versions`, `page_secret_readers` und `space_files` beim Commit, mit SQLSTATE `UD035`, jede
Änderung, die die Verbindung eines Agenten an Doku für Menschen eines geprüften Orts machen würde (`request_agent()`), so
verweigert auch ein Zugang, der die Prüfung vergisst. Ein Versuch, der zurückgerollt wird (ein Probelauf, das simulierte
Schreiben, aus dem ein Vorschlag entsteht), geht durch. Das Umschalten des Modus und die Entscheidung über die Änderung
eines Agenten nehmen dieselbe Sperre (`pg_advisory_xact_lock`), so landet eine Änderung, die an einem freien Ort
entschieden wurde, nie nach dem Umschalten.

**Bekannte Grenzen:**

- Eine geprüfte Seite, die einen Teil einer freien Seite einbettet, zeigt diesen Teil, wie er jetzt ist.
- Boards mit Notizen werden nicht geprüft.
- Vorschläge prüfen, dass das, was sie ändern, noch das ist, was der Agent gesehen hat (T-124): ein Block seine Version,
  eine Art den Text der Seite, Titel, Tags, Beschreibung, Felder und eine Verschiebung den Wert, wie er stand (`was`),
  eine neue Datei, dass ihr Name frei ist, eine Version die letzte Version, ein Anhang seine ID, Notizen ihre letzte
  Änderung, eine Verschiebung in den Ort hinein, was sie enthält, ein verschobener Block seine Version; sonst ist er `stale`, und Annehmen wird abgelehnt (409). Ein Papierkorb und eine neue Seite haben nichts zum
  Vergleichen. Vorschläge von vor T-124 haben kein `was` und werden nicht geprüft. Titel, Tags, Beschreibung, Felder,
  Suchbegriffe und eine Art werden zweimal geprüft: vorher und in der Transaktion der Tür, die die Änderung macht, mit
  gesperrter Zeile der Seite, damit eine Änderung, die eine Person im Moment dazwischen festschreibt, nicht blind
  überschrieben wird (N8 der Prüfrunde 8); der Vorschlag ist dann `stale` und zurück.
- Über die Samba-Freigabe gespeicherte Dateien (ADR-30, T-125) kommen als die Person herein, die sie gespeichert hat,
  denn die Freigabe benutzen Menschen: Ein geprüfter Ort nimmt sie sofort. Ein Dienstkonto ist überall ein Agent, wo es
  schreibt; an einem geprüften Ort werden seine Änderungen über SMB abgelehnt, nicht vorgeschlagen: Speichern,
  Umbenennen, Verschieben und Löschen werden auf der Platte zurückgesetzt, eine neue Datei oder ein neuer Ordner bleibt
  dort, ohne ein Objekt zu werden ([samba.de.md](samba.de.md#die-arbeitskopie)). Das gilt auch für eine Verschiebung über
  die Grenze, die ein Agent sonst vorschlägt (T-124): Keine Änderung über SMB wird als Vorschlag behalten.
- Agenten erreichen überhaupt kein Passwort einer Seite; die Wache der Datenbank schützt auch `page_secrets` und deren
  Versionen und Leser.
- Ein Vorschlag, etwas zurückzuholen, zeigt sich nur, wer es selbst zurückholen darf (wem es gehört oder wer es gelöscht
  hat), wie der Papierkorb; wer sonst am Ort anlegen darf, sieht und zählt ihn nicht.
- UnderDocs eigene Sicherung trägt keinen Vorschlag einer Datei (ihre Bytes liegen in keiner Datei der Sicherung) und
  keinen eines zwischen Seiten verschobenen Blocks oder Abschnitts, eines Zurückholens aus dem Papierkorb oder von überall
  Gelöschtem (sie nennen Blöcke, Löschungen und Objekte des Papierkorbs nach dem, was eine Wiederherstellung neu vergibt):
  `underdoc export` warnt vor jedem, den sie auslässt, je Seite oder je Objekt der Ansicht Dateien, und eine
  Wiederherstellung überspringt und nennt einen, den sie findet. Eine Verschiebung in einen geprüften Ort geht mit dem
  durch, was sie gesehen hat: Sie kommt `stale` zurück, wo sich ihre Seite geändert oder neue IDs bekommen hat, nie
  ungeprüft.

| Zugang | Was |
|---|---|
| `GET /api/doc/<id>` | `review`: `here`, `held`, `from`, `fromTitle`, `maySet`, `proposals[]` (`id`, `op`, `block`, `body`, `deleted`, `new`, `after`, `now`, `version`, `stale`, `value`, `current`, `page`, `file` (`name`, `type`, `size`, `attachment`, `url`), `by`, `at`, `wider`, `older`) |
| `GET /api/objects/<id>/reviewed` | dasselbe `review`, für jedes Objekt |
| `PUT /api/objects/<id>/reviewed` | `{"reviewed": bool}`: wer den Ort verwaltet, im Browser |
| `GET /api/objects/<id>/proposals` | die Vorschläge, über die die betrachtende Person entscheiden darf |
| `POST /api/proposals/<id>/accept` | `{"version": n, "ways": {…}}`: als diese Person annehmen; `ways` regeln die Verwendungen dessen, was er wegnimmt, wie beim Löschen |
| `POST /api/proposals/<id>/drop` | zurücknehmen |
| `GET /api/proposals/<id>/content` | die Bytes einer vorgeschlagenen Datei, für wer über sie entscheiden darf, im Browser (T-124) |
| jedes Schreiben eines Agenten | `202 {"proposed": [ids], "message"}` statt der Änderung; MCP antwortet „Proposed, not saved: …“ |

Die [Inbox](#die-inbox) listet sie für jeden Ort, über den die Person entscheiden darf; `db.Proposals` entscheidet für ein
Objekt, was sie sehen darf, und `AcceptProposal`/`DropProposal` sind neben dem Löschen seines Objekts die einzigen Wege,
einen Vorschlag zu beenden.

## Die Inbox

**Inbox** in nav1 (T-97, T-36) ist, was auf die Person wartet, mit der Zahl am Eintrag: die Vorschläge von Agenten zum
Entscheiden, die Änderungen von Agenten zum Prüfen und die ungelesenen Hinweise. Sie hat drei Abschnitte, das Neueste
zuerst:

- **Proposals** (Vorschläge): die Vorschläge in [geprüften Ordnern](#geprüfte-ordner) zu den Objekten, die die Person
  ändern darf (bei einer neuen Seite: an den Orten, an denen sie anlegen darf), mit dem Ort, für wen der Agent arbeitet,
  und ob er `older` (älter als der [Horizont](rights.de.md) der Person) oder `stale` ist. Sein Text steht nur
  auf seiner Seite, mit Checked und Take back; ein Vorschlag einer Datei (eine neue Datei, eine Version, Notizen; T-124)
  öffnet gleich die Vorschläge seiner Datei oder seines Ordners, denn die haben keine Seite.
- **To check** (zu prüfen): die offenen [Hinweise auf KI-Änderungen](#änderungen-durch-agenten) auf Seiten, die die
  Person ändern darf, ein Eintrag je Block: menschliche Dokumentation oder eine Seite für Agenten, die als nach dem
  Lesen engeren Inhalts geschrieben markiert ist (T-38). Eine [Liste](lists.de.md#änderungen-durch-agenten), die die
  Person ändern darf und die einen Hinweis an einer Zeile oder einem Feld hat, ist ein Eintrag, solange das Modul Lists an
  ist (T-169).
- **Notices** (Hinweise): was der Person mitgeteilt wurde (eine Seite in ihre verschoben, etwas Eingebettetes
  [gelöscht oder verschoben](parts.de.md), eine [Antwort](#antworten) auf ihren Kommentar), nur zu Seiten, die sie noch
  sieht. Öffnen markiert ihn als gelesen.

Jeder Eintrag öffnet seine Seite; entschieden wird dort, wie immer. Der Arbeitsbereich liest die Liste beim Start,
danach jede Minute und nachdem die Person etwas geprüft, zurückgenommen, angenommen oder verworfen oder einen Hinweis
geöffnet hat. Die Inbox gehört der Person allein: nur in ihrer Browsersitzung, nie für einen Agenten, einen Schlüssel
oder ein App-Passwort (403, ebenso `GET /api/notices`), und sie nennt nur, was die Person lesen und ändern darf. Sie
gehört zu den Dokumenten: Ist Documents für den Mandanten aus, antworten ihre Pfade mit 404, und nav1 zeigt keinen
Eintrag. Jede Liste zeigt höchstens 200 Einträge; die Zahlen sagen, wie viele es sind.

| Zugang | Was |
|---|---|
| `GET /api/inbox` | `{"notices", "toCheck", "proposals", "counts": {"notices", "unread", "toCheck", "proposals"}}` |
| `POST /api/inbox/notices/<id>/read` | markiert einen Hinweis der Person als gelesen |

Ein Hinweis ist `{"id", "kind", "page", "ref", "text", "by", "title", "agent", "at", "read"}`: `text` sagt ihn in
Worten, `by` und `title` nennen, wer und welche Seite, und `agent` sagt, dass ein Agent das, worum es geht, für `by`
geschrieben hat. Ein Hinweis auf etwas [Gelöschtes oder Verschobenes](parts.de.md) hat `source`, den Titel der Seite, auf
der es war oder jetzt liegt; wer es nicht lesen durfte, bekommt ihn ohne `ref`, `by` und `source`. Der Hinweis auf
eine Kopie, die nicht geschrieben werden konnte (`copy`), kommt für solche Personen ebenso ohne `ref` und `by`.

## Antworten

Eine Antwort auf einen Kommentar (T-216) benachrichtigt alle, die in diesem Faden geschrieben haben: wer den ersten
Kommentar verfasst und wer vorher geantwortet hat, auf einer Seite oder einer Datei. Über die eigene Antwort wird
niemand benachrichtigt. Was ein Agent für eine Person schreibt, ist nicht ihre eigene Antwort, also erfährt sie es auch,
als „ein Agent für …“.

Benachrichtigt wird nur, wer die Seite in diesem Moment lesen darf, jeweils als Person beurteilt, unabhängig davon, was
ihre Agenten dürfen. Ein Hinweis enthält weder Titel noch Text, und er erscheint nur, solange die Seite erscheint: Wer
das Lesen verliert, sieht weder den Hinweis noch seine Zahl, und solange die Seite im Papierkorb liegt, sieht ihn
niemand (wiederhergestellt erscheint er wieder).

Solange ein Hinweis ungelesen ist, zählt eine weitere Antwort auf derselben Seite in ihn hinein: eine Zeile im Eingang,
mit der Anzahl („3-mal“), der Zeit und dem Verfasser der letzten. Eine Flut von Kommentaren bleibt eine Zeile und
verdrängt nichts. Antworten und Erwähnungen werden getrennt gezählt, eine Person hat je Seite also höchstens eine
ungelesene Zeile von jeder Art. Die Anzahl zählt, was seit dem letzten Lesen benachrichtigt wurde, und sinkt nie: Ein
Hinweis, der für eine Antwort steht, geht mit dieser Antwort; einer, der für mehrere steht, bleibt, weil nicht
festgehalten ist, für welche anderen er steht.

## Erwähnungen

`@anmeldename` in einem Kommentar oder im Text einer Seite (T-217) benachrichtigt diese Person in ihrem Eingang. Ein
Anmeldename mit anderen Zeichen als Buchstaben, Ziffern, `.`, `_`, `+` und `-` (oder eine Adresse) wird als
`@"anmeldename"` geschrieben. Nur Fließtext erwähnt: nicht Code oder die Zeile, die einen Codeblock öffnet, nicht HTML,
seine Kommentare oder was in `<code>` und `<pre>` steht, nicht die Adresse eines Links, eine Mail-Adresse oder ein Pfad
und keine Formel (`$…$`, `$$…$$`). Ein Anmeldename, den sich zwei Konten teilen, erwähnt niemanden.

Ein Text benachrichtigt höchstens 50 Namen; wer im Browser schreibt, erfährt, dass die weiteren nicht benachrichtigt
werden.

Wer in einem Kommentarfeld einer Seite oder im Editor `@` tippt, bekommt Personen zur Wahl mit Pfeiltasten und Enter.
Angeboten werden nur die des Mandanten, die diese Seite lesen dürfen; wer schreibt, gesperrte Konten und Dienstkonten
werden nicht angeboten. Fragen kann nur eine Person im Browser, die dort kommentieren oder schreiben darf. Wird von Hand
jemand getippt, der nicht lesen darf, erfährt es der Schreibende („… darf das nicht lesen“), und nichts davon wird
gespeichert. Ein Kommentar an einer Datei, den die API annimmt, erwähnt auf dieselbe Weise.

Eine Erwähnung gibt kein Recht. Benachrichtigt wird nur, wer in diesem Moment lesen darf. Erneutes Speichern oder andere
Wörter ändern benachrichtigt niemanden zweimal; wird ein Name in einem Speichern ausgeschnitten und in einem anderen
eingefügt, nachdem sein Hinweis gelesen war, kann er noch einmal benachrichtigen. Der Hinweis enthält weder Titel noch
Text, und er erscheint nur, solange seine Seite oder Datei erscheint. Den Namen wieder herauszunehmen entfernt den
Hinweis, solange ihn niemand gelesen hat und er für diese eine Erwähnung steht, ein unterwegs gespeicherter halber Name
hinterlässt also nichts. Ungelesene Erwähnungen einer Person auf einer Seite sind eine Zeile, gezählt wie bei Antworten.
Eine Antwort, die jemanden aus ihrem Faden nennt, benachrichtigt ihn einmal, als Erwähnung. Eingebrachter Text (Importe,
Seiten aus einer Vorlage, Kopien, wiederhergestellter entfernter Inhalt, zurückgenommene Änderungen) benachrichtigt
niemanden.

Agenten dürfen erwähnen, über die API oder MCP: Was sie schreiben dürfen, folgt ihren Rechten und ihrem Modus, und eine
Erwähnung öffnet nichts. Der Hinweis sagt dann „ein Agent für …“, und die eigene Person des Agenten erfährt es auch.
Eine Änderung, die an einem geprüften Ort wartet, benachrichtigt bei der Annahme, im Namen dessen, der angenommen hat.
Ein Agent hat keine Liste zur Auswahl und kann nicht fragen, wen ein Text erwähnt. Die Antwort auf sein Schreiben sagt
nur, wie viele der neu geschriebenen Namen benachrichtigt wurden („1 of 2 notified“), und keinen Namen. Ein Schreiben,
das eine einzige Person neu nennt, zeigt allerdings, ob diese benachrichtigt wurde. Ein Name, den niemand hat, zählt wie
der von jemandem, der nicht lesen darf. Dasselbe gilt für jeden Aufrufer, der nicht die Browser-Sitzung einer Person ist.

| Tür | Was |
|---|---|
| `GET /api/objects/<id>/mentionable?q=` | nur Browser: bis zu 8 Personen zur Wahl: `login`, `name`, `insert` |
| `POST /api/objects/<id>/mentions` | nur Browser: `{"text": …}`: `mentioned` und `cannotRead`, nach Namen; `more` ab 51 Namen |
| `POST` und `PATCH` eines Kommentars | Browser: `mentioned`, `cannotRead`, `more`; sonst `notified`: `told`, `of` |
| `POST` und `PUT` eines Blocks | außer dem Browser: `notified`: `told`, `of` |
| MCP `write`, `replace`, `create_page` | eine Zeile „Mentions: k of n notified.“ |

## Favoriten

Ein Stern macht eine Sammlung, einen Ordner, eine Seite oder eine Datei zum Favoriten (T-219): im Kopf des Dokuments
(am Telefon in seinem Menü ⋯) und im Menü eines Eintrags. Die Favoriten stehen oben in nav2, und die Ansicht
**Favoriten** in nav1 zeigt alle. Sie gehören dem Konto und folgen ihm von Browser zu Browser; höchstens 500.

Ein Favorit gibt kein Recht. Einer, den das Konto nicht mehr lesen darf oder der im Papierkorb liegt, wird nicht gezeigt
und kommt mit dem Leserecht zurück. Kein anderes Konto sieht sie, auch keine Administratoren. Ist die Grenze erreicht,
nimmt das Setzen eines weiteren durch die Person zuerst die eigenen weg, die nicht mehr gezeigt werden, denn von Hand
könnte sie niemand entfernen.

Ein Programm mit einem Schlüssel des Kontos, ein Agent, darf sie lesen, setzen und entfernen: Es ändert keinen Inhalt und
kein Recht, und was er lesen darf, wird wie bei allem entschieden. Ein Agent, den seine Person auf **Lesen** begrenzt
(Profil, was deine Agenten dürfen), setzt und entfernt keine (`403`): Nur lesen heißt nur lesen. Das Setzen kommt nicht
ins Log. Die Liste **Zuletzt** ist Agenten ganz verschlossen
([log-and-co-determination.de.md](log-and-co-determination.de.md#zuletzt-angesehen)).

| Tür | Was |
|---|---|
| `GET /api/favorites` | `id`, `title`, `kind`, `area` je Eintrag |
| `PUT /api/favorites/<id>` | markiert; `404` für Unlesbares, Papierkorb oder Nichtvorhandenes |
| `DELETE /api/favorites/<id>` | nimmt den Stern weg; `204` auch ohne einen |

## Die Liste der Probleme

**Problems** im Arbeitsbereich führt neben dem, was sich nicht auflösen lässt, jede Seite und jeden Ordner auf, die die
betrachtende Person sieht und die eine Regel ihrer Art verletzen (`GET /api/problems`, `rules`). Sie prüft höchstens
2000 Seiten und Ordner und liest höchstens 5000 Blöcke von Nachschlagewerken und Datensätzen nach kopierten Werten;
`more` sagt, wenn es mehr gab.
