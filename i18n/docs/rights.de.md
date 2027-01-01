# Rechte

<p><a href="../../docs/rights.md">English</a> · <b>Deutsch</b></p>

Wer was sieht und ändert, für Dokumente und Dateien gleichermaßen
([ADR-29](../../backlog/ADR-29-roles-on-groups-and-persons.md),
[ADR-36](../../backlog/ADR-36-nested-groups-and-rights-per-action-with-allow-and.md)). Das ersetzt die eine Stufe für
alle anderen aus ADR-20; der Besitzer, die privaten Sammlungen und die Regeln für Kommentare bleiben. Seit ADR-36 ist ein
Recht eine einzelne Aktion, die auf Erben, Erlauben oder Verbieten steht, und lokale Gruppen lassen sich verschachteln.

## Aktionen

| Aktion | Erlaubt |
|---|---|
| **read** | sehen und öffnen, Kommentare lesen, einbetten, was man liest |
| **comment** | Kommentare und Antworten hinzufügen, zur ganzen Seite oder zu einem Block |
| **create** | Kinder anlegen: Seiten, Ordner, Dateien, Uploads, Kopien hinein |
| **write** | Inhalt, Titel und Schlagwörter ändern, umsortieren, die Versionen sehen |
| **delete** | in den Papierkorb legen und wiederherstellen |
| **share** | Freigabelinks anlegen und widerrufen |
| **manage** | die Rechte des Objekts ändern, die Vererbung unterbrechen und wiederherstellen |

An einem Objekt steht jede Aktion je Person, Gruppe oder für den ganzen Mandanten auf **erben** (kein Eintrag, die
Vorgabe: von oben nehmen), **erlauben** oder **verbieten**. **Verschieben** an einen anderen Ort braucht delete dort, wo
das Objekt liegt, und create dort, wohin es geht, und delete auf allem darunter, wie es eine Löschung bräuchte; es wird
abgelehnt, wo es dem Verschiebenden dort ein Recht zum Teilen oder Verwalten gäbe, das er hier nicht hat (ihm würde
gehören, was darüber liegt). Umsortieren innerhalb des Elternteils braucht write.

### Voreinstellungen

Die Rollen aus ADR-29 bleiben, als Voreinstellungen von Aktionen. Der Rechtedialog zeigt zuerst die Voreinstellungen und
auf Wunsch die einzelnen Aktionen; Einträge, die keine Voreinstellung sind, erscheinen als **custom**.

| Voreinstellung | Aktionen |
|---|---|
| **Read** | read |
| **Comment** | read, comment |
| **Edit** | read, comment, create, write, delete |
| **Members** | read, comment, create, write, share, manage: alles außer delete (T-34) |
| **Manage** | alle sieben |
| **Owner** | alle sieben, dazu den Besitz übertragen und einen Raum archivieren; niemand nimmt es weg |

**Members** verwaltet, wer was darf (Mitglieder und Rechte), und bearbeitet, löscht aber nichts und archiviert nichts;
**Manage** behält delete. Der *moderator* des Teamwikis ist Members
([T-28](../../backlog/T-28-import-and-export-of-a-git-markdown-wiki-with-a-ro.md)).

**Niemand gibt, was er nicht hat** (T-34): Wer ein Objekt verwaltet, öffnet nur die Aktionen, die er dort selbst hat,
das heißt, er erlaubt eine oder nimmt ein Verbot einer zurück, auch für den ganzen Mandanten und über die Stufe des
Arbeitsbereichs (`/access`). Einschränken ist immer erlaubt: eine Erlaubnis zurücknehmen, verbieten. Wer Members hat,
gibt also Read, Comment und Members, nimmt jede Rolle zurück, gibt aber weder Edit noch Manage (`403`). Ein Eintrag
gilt auch unter dem Objekt, wo immer die Vererbung nicht unterbrochen ist, die Aktionen, die er öffnet, müssen also
auch an jedem davon gehalten werden: Wer als Verwalter auf einer Seite darin ein Verbot von delete hat, gibt niemandem
delete auf den Ordner darum (B-6). Die Einträge werden unter einer Sperre des Objekts gelesen, in der Transaktion, die
sie ändert, sodass ein im selben Augenblick gesetztes Verbot gesehen wird. **Die Vererbung wiederherzustellen** kann
alles von oben öffnen, deshalb darf das nur, wer dort alle sieben Aktionen hat; sie zu unterbrechen, kopiert, was gilt,
und steht jedem Verwalter offen. Ein **Link** zum Kommentieren oder Bearbeiten verleiht nur die Aktionen, die seine
Erstellerin am angefragten Objekt noch hat, solange sie es dort noch teilen darf (B-6). Administratoren verwalten
Rechte, gleich was sie selbst haben.

**Der Besitzer** ist je Objekt eine Person, wer es angelegt hat. Einträge gehen an

- **eine Person:** ein Konto des Mandanten;
- **eine Gruppe:** eine **lokale Gruppe** oder eine aus dem Gate **übernommene Gruppe** (seine Rollen in
  `Remote-Groups`): jeder Name, den eine Anmeldung mitbringt, ist eine Gruppe, und ihre Mitglieder sind die Konten,
  deren letzte Anmeldung ihn nannte. Eine übernommene Gruppe kann hier nur gelesen werden (unten);
- **den Mandanten:** jedes Konto des Mandanten;
- **Agents:** die eingebaute Gruppe der Agenten, der nur verboten wird (unten).

## Welcher Eintrag gewinnt

1. Für jede Aktion sucht UnderDoc das **nächste Objekt**, das für das Konto, für eine seiner Gruppen oder für den
   Mandanten einen Eintrag hat, Erlauben oder Verbieten. Es beginnt beim Objekt selbst und geht nach oben, solange das
   Objekt erbt.
2. Auf diesem Objekt **schlägt Verbot die Erlaubnis.**
3. Hat bis ganz nach oben kein Objekt einen Eintrag, ist die Aktion **verboten**.
4. **Unterbrochene Vererbung** bleibt: Von darüber kommt nichts.

Grenzen eines Verbots:

- **Der Besitzer** behält jede Aktion an seinem eigenen Objekt; ein Verbot für eine Gruppe, der er angehört, sperrt ihn
  nicht aus. Der Besitzer von etwas darüber hat dort jede Aktion als Erlaubnis auf jener Ebene, die ein Verbot auf
  derselben Ebene wie jede andere schlägt, sie erreicht die Objekte darunter also nur, solange nichts Näheres
  entscheidet.
- **Administratoren** verwalten Rechte, gleich was ein Verbot sagt, und lesen Inhalt nur, wo die Einträge es ihnen
  erlauben (unten).
- **Privates bleibt privat**: Dort wird nichts erlaubt oder verboten.
- **Ein Freigabelink** zum Kommentieren oder Bearbeiten, den ein Konto geöffnet hat, zählt als Erlaubnis seiner
  Voreinstellung am Objekt des Links.

Eine Gewährung an eine Gruppe gilt standardmäßig auch für die Gruppen darin (**mit Untergruppen**, ein Kästchen im
Rechtedialog); ohne das nur für die Personen und übernommenen Gruppen, die direkt in der Gruppe sind.

## Gruppen

- Eine **lokale Gruppe** enthält Personen, andere lokale Gruppen und aus der Anmeldung übernommene Gruppen. Eine
  übernommene Gruppe (eine Rolle des Gates) kann in einer lokalen Gruppe liegen, enthält selbst aber nichts (ADR-35).
  Die Mitgliedschaft wird nach unten weitergegeben: Wer in einer Gruppe in G ist, ist auch in G. Eine Gruppe kann nie
  in sich selbst liegen, auch nicht über andere: Die Datenbank lehnt es unter einer Sperre ab, zwei Änderungen zugleich
  können also keinen Kreis schließen.
- Eine lokale Gruppe hat **Gruppen-Admins**. Sie verwalten die Gruppe und jede Gruppe darin: Mitglieder, Gruppen darin,
  Admins, Name und das Anlegen einer neuen Gruppe darin. Administratoren des Mandanten verwalten alle Gruppen.
- Die Oberfläche sagt zu beiden Arten „Gruppe“ und markiert, woher jede kommt.

### Archivierte Gruppen

Eine lokale Gruppe wird **archiviert, nie gelöscht** (B-3). Sie behält ihre Mitglieder, die Gruppen darin, ihre Admins
und jeden an sie gewährten Eintrag, und **Wiederherstellen** bringt alles zurück. Nichts in UnderDoc löscht eine Gruppe
endgültig.

- **Wer:** Administratoren des Mandanten und beauftragte Administratoren (B-5, T-33). Gruppen-Admins archivieren oder
  wiederherstellen nie eine Gruppe, auch keine in der eigenen: Über die Verschachtelung (eine Gruppe hineinlegen, sich
  als ihr Admin herausnehmen, archivieren, wiederherstellen, sich wieder hineinnehmen) ließe sich jede Regel für sie
  umgehen. Agenten tun es nie.
- **Wann:** nur solange jede Gruppe darin schon archiviert (oder herausgenommen) ist; sonst `409`. Eine Gruppe kommt nur
  zurück, solange keine Gruppe, in der sie liegt, archiviert ist.
- **Was gilt, solange sie archiviert ist:**
  - ihre **Erlaubnis**-Einträge gelten für niemanden, und nichts geht durch sie nach oben: Ihre Mitglieder zählen nicht
    als Mitglieder der Gruppen, in denen sie liegt;
  - ihre **Verbots**-Einträge gelten weiter für alle darin, auch durch die Gruppen, in denen sie liegt. Archivieren gibt
    nie jemandem mehr: Ginge ein Verbot mit der Gruppe, könnte der nächste Eintrag darüber erlauben, was es verbot. Eine
    Erlaubnis, die für niemanden gilt, lässt die Entscheidung nur weiter nach oben gehen, was nie mehr erlaubt, als die
    Erlaubnis es tat;
  - eingeschränkte Passwörter ([secrets.md](secrets.de.md)) werden nicht durch sie aufgedeckt; ihre Admins verwalten
    nichts durch sie;
  - sie bekommt keinen neuen Eintrag, kein Mitglied, keinen Admin und keine Gruppe darin, wird in keine Gruppe gelegt,
    wird keine neue Leserin eines Passworts und wird nirgends für eine Gewährung angeboten. Ihre Einträge lassen sich
    weiter zurücknehmen, und eine Leserin eines Passworts, die sie schon ist, bleibt, während die Liste neu geschrieben
    wird (B-4).

## Archivierte Räume

Ein Raum wird **archiviert**, statt im Weg liegen zu bleiben oder gelöscht zu werden (T-34). Nur der Raum selbst, eine
Sammlung ganz oben bei den Dokumenten oder in Dateien, wird es: Ein Raum hat einen Besitzer, der für ihn verantwortlich
ist; was darin liegt, wird zuerst in einen eigenen Raum verschoben. Der Ordner des Arbeitsbereichs und die Ordner der
Benutzer unter Dateien und private Notizen werden nie archiviert.

- **Wer:** sein **Besitzer** oder ein **Administrator**, in einer **Browsersitzung** (`Remote-Auth: session`), nie ein
  Agent, ein Dienstkonto, ein Schlüssel oder ein App-Passwort, wie beim endgültigen Löschen. Weder Manage noch Members
  archiviert, auch Gruppen-Admins nicht. Wiederherstellen dürfen dieselben. Der Arbeitsbereich bietet es in der
  Übersicht des Raums an (`archive` in `/api/state`).
- **Bleibt:** alles darin, seine Einträge und seine Links, **ohne Frist**: Das Archiv ist nicht der Papierkorb, und
  nichts geht von selbst. Was schon im Papierkorb des Raums lag, wartet, solange er archiviert ist, da dann nichts davon
  wiederhergestellt werden kann: Seine 30 Tage ruhen, und die Wiederherstellung des Raums gibt sie zurück (B-6).
- **Verborgen:** Der Baum (`/api/state`, `/api/files`), die Suche und der Baum von MCP lassen archivierte Räume aus, außer
  auf Nachfrage (`archive=1`, der Knopf *Archiv zeigen* unter den Sammlungen und unter den Wurzeln von Dateien, der
  Filter *Auch im Archiv* der Ergebnisseite, `archived` der MCP-Werkzeuge `context` und `search`) oder wenn die Suche
  den Raum als ihre Sammlung nennt. Eine Adresse öffnet weiterhin, was darin liegt, für alle, die es lesen dürfen.
- **Für alle nur lesbar**, Besitzer und Administratoren eingeschlossen, bis er wiederhergestellt ist: Die eine Prüfung
  lehnt comment, create, write, delete und share darin ab (`archived` als entscheidender Eintrag der Zugriffsprüfung).
  So hält es jede Tür zugleich: die Weboberfläche, die API, MCP und seine Upload-Links (auch ein vorher erzeugter),
  Samba (für alle nur lesbar), Uploads im Browser (auch ein vorher begonnener), Freigabelinks (ein Link verleiht und
  öffnet nichts, solange seine Erstellerin nicht teilen darf, was im Archiv niemand darf; die Wiederherstellung bringt
  sie zurück, sofern sie nicht abgelaufen sind), Hineinkopieren, Verschieben hinein oder hinaus, Wiederherstellen aus
  dem Papierkorb hinein, Umbenennen. Ein Schreiben, das seine Rechte vor der Archivierung geprüft hat, landet auch nicht
  darin: Jedes Schreiben von Inhalt und Baum (Blöcke, auch von einem Agenten geschrieben, zurückgenommen oder geprüft;
  Versionen von Dateien, Anhänge, neue Objekte, eine Verschiebung dort, wo es liegt und wohin es geht, eine Löschung,
  ein neuer Name) hält in seiner Transaktion den Raum, nachdem es gesperrt hat, was es ändert, und das Archivieren
  sperrt den Raum zuerst zum Ändern, es wartet also auf ein solches Schreiben, oder das Schreiben findet das Archiv
  (`holdSpace`, B-6, B-7). Das Schreiben hält den Raum `FOR KEY SHARE`, und ein neuer Platz in einem Elternteil nimmt
  `FOR NO KEY UPDATE`, sodass ein Schreiben auf einer Seite direkt in einem Raum und eine Verschiebung in diesen Raum
  nicht verklemmen (B-7); ein abschließender Upload sperrt seinen Ordner `FOR NO KEY UPDATE`, sodass er nicht mit einem
  in denselben Ordner startenden Upload über den Speicherzähler verklemmt (B-7), und ein als Anhang endender Upload
  sperrt seine Seite, bevor er zählt, wie jeder, der die Seite schreibt (B-25); ein als neue Datei endender Upload und
  ein angenommener Anhang oder eine angenommene neue Datei sperren ihren Ordner oder ihre Seite ebenfalls, bevor sie
  zählen, wie eine Datei über Samba, während eine neue Version zählt, bevor sie ihre Datei sperrt, wie jeder, der
  Versionen schreibt (B-32). Eine Datei über Samba sperrt ihren Ordner ebenfalls `FOR NO KEY UPDATE`, bevor sie zählt:
  Ein Upload oder eine angenommene Datei darunter, die nach dem Zählen den Raum `FOR KEY SHARE` hält, und ein Vorschlag
  eines Agenten, dessen Zeile auf den Ordner verweist, kommen durch, während ein Upload mit demselben Namen, eine
  Umbenennung oder eine Verschiebung des Ordners weiter auf sie wartet (B-39). Lesen bleibt, wie die Einträge sagen,
  und **manage** ebenso: Wer das Archiv lesen darf, lässt sich noch setzen, wobei nur read und manage geöffnet werden
  (oben). Hinauskopieren braucht hier read und dort create. Besitzer und Administratoren übertragen ihn weiterhin.
- **In der Datenbank** markieren die Spalten `objects.archived` und `archived_by` (Migration 037) einen Raum; eine
  Prüfung hält sie auf einer nicht privaten Sammlung ganz oben. Das Protokoll nennt Archivieren und Wiederherstellen
  (`archive`).
- **Ein Import** bringt einen archivierten Raum archiviert: Ein Export markiert ihn (`archived: true` in seiner
  `.underdoc.yaml`), und `underdoc import --archived` archiviert, was er anlegt ([export.md](export.de.md)). Gruppen,
  die archiviert ankommen, legt `db.ImportGroup` an, das nur ohne Anfrage läuft, wie die Kommandozeile
  ([T-28](../../backlog/T-28-import-and-export-of-a-git-markdown-wiki-with-a-ro.md)).

```text
PUT /api/objects/<id>/archive    {"archived": true}   archives a space; false restores it: owner or administrator, session
GET /api/state?archive=1         the archived spaces of the documents too, after the others, each "archived": true
GET /api/files?archive=1         the archived collections of Files too
GET /api/search?…&archive=1      the archived spaces too
```

## Räume

Ein **Raum** ist eine Sammlung ganz oben, bei den Dokumenten oder in Dateien. Nur **Administratoren** und die Inhaber der
Rolle der App zum Anlegen von Räumen im Gate (`UNDERDOC_SPACES_ROLE`, `underdoc-spaces`, wenn nicht anders
konfiguriert, [sign-in.md](sign-in.de.md)) legen einen an (ADR-35, B-3), auch durch Kopieren einer Sammlung nach ganz
oben oder Verschieben dorthin; alle anderen bekommen `403`, und der Arbeitsbereich bietet es nirgends an (`canSpaces` in
`/api/state`). Kein Agent legt einen an, auch nicht mit einem Schlüssel, einem App-Passwort oder OAuth eines Inhabers der
Rolle (B-5). Innerhalb eines Raums entscheiden die Rechte wie überall. Die Kommandozeile (`underdoc import`) legt
Sammlungen ganz oben als diejenige an, die die Instanz betreibt.

## Die Gruppe Agents

- **Wer darin ist:** jede Anfrage, deren Anmeldung keine interaktive Sitzung ist. Der Weg kommt aus `Remote-Auth` des
  Gates (`session`, `oauth`, `apikey`, `app-password`), und ein fehlender oder unbekannter Wert zählt als Agent (im
  Zweifel geschlossen). Der Wert kommt nur aus dem Ergebnis, das der Go-Client des Gates geprüft hat
  ([sign-in.md](sign-in.de.md)), nie roh aus einer Kopfzeile. Im Code ist er `account.User.AuthKind`, und
  `account.User.Agent()` entscheidet.
- **Dienstkonten** sind immer darin (B-3, [unten](#dienstkonten)).
- **Ein Verbot für Agents ist eine Decke** nach der Auswertung oben: Eine Aktion, die Agents am Objekt oder irgendwo
  darüber verboten ist, wird abgelehnt, auch dem Besitzer, und das Unterbrechen der Vererbung darunter hebt sie nicht
  auf.
- **Agenten** verwalten **nie** Rechte oder Gruppen, teilen (Links), löschen endgültig (leeren den Papierkorb) oder lesen
  Passwörter (ADR-7). Read, create, write, comment und das Verschieben in den Papierkorb bleiben, wie ihre Person es darf.
- **Agenten veröffentlichen nie** (B-5): Sie verschieben oder kopieren nichts, keine Seite, keinen Ordner, keinen Block,
  dorthin, wo jemand lesen darf, der es dort, wo es jetzt ist, nicht lesen darf (`403`); das tut eine Person. Eine Kopie
  behält von ihrem Original nur die Rolle, die es dem ganzen Mandanten gewährt, keinen seiner Einträge für Personen oder
  Gruppen, seine Verbote oder eine Unterbrechung seiner Vererbung, deshalb wird jede Kopie innerhalb der Transaktion, die
  sie anlegt, mit ihrem eigenen Original verglichen: Darf irgendein Konto eine Kopie lesen, aber nicht ihr Original,
  wird nichts von der Kopie behalten (B-6, B-7). Wo keine Kopie einen eigenen Eintrag hat, zählen nur die Leser dessen,
  wohin die Kopien gehen (und wer darüber einen Link genommen hat), jeweils gegen die Originale, die einen Leser des
  darüber liegenden ausschließen könnten: das oberste und eines mit eigenem Eintrag, eigener Unterbrechung oder eigenem
  Privat-Vermerk oder unter einem Verbot; ein Agent kopiert höchstens 100 Objekte auf einmal (B-8; 20 Seiten bei 2000
  Konten: 1,8 s statt 24 s, seit B-14 0,4 s). Ein lebender Link, der sein Objekt am Ziel oder darüber zeigt (read,
  comment oder edit, nicht upload), zählt als unbegrenzt viele Leser, und ein Link einer dieser Arten auf etwas, das ein
  Agent verschiebt und das dort, wo es liegt, tot ist, weil seine Erstellerin es dort nicht teilen darf, zählt dort, wo
  sie das Ziel teilen darf (B-6, B-7). Sie legen keinen Raum an und verschieben keinen Raum in den Papierkorb, und die
  **Regelseite** ([mcp.md](mcp.de.md)) lesen sie nur, gleich was ihre Einträge sagen (entscheidender Eintrag
  `rules page`).
- **Was sie schreiben**, wo mehr Menschen lesen als lasen, was sie lasen, wird zum Prüfen durch eine Person markiert, und
  jedes Schreiben nennt die Leser seines Ziels ([mcp.md](mcp.de.md), T-38). Agenten bieten keine Seite als Vorlage an
  und legen aus einer Vorlage keine Seite an, die weniger lesen dürfen als die neue Seite.
- **Keine Agenten** auf einem Raum ist dort ein Verbot von read für Agents, gesetzt wie jeder Eintrag (Art `agents`). Der
  Rechtedialog bietet es als eine der Wahlen von [wer hier schreibt](#wer-hier-schreibt) an.
- **Jede Person begrenzt ihre eigenen Agenten** (`PUT /api/me/agents`), etwa auf Nur-Lesen; nur die Person in einer
  Sitzung ändert das, nie ein Agent.

### Dienstkonten

Ein Dienstkonto (`Remote-Kind: service`) kommt nur mit einer dauerhaften ID herein, die ein Administrator erlaubt hat
(`UNDERDOC_SERVICE_ACCOUNTS`, [sign-in.md](sign-in.de.md)); jedes andere wird abgelehnt (B-3). Dann gilt:

- es ist **immer ein Agent**, gleich was eine Anfrage oder ein Aufrufer sagt: Die eine Prüfung (`object_decide`) hält
  jedes Dienstkonto für einen Agenten, seine Decken gelten also in der Weboberfläche, der API, der Suche, dem Export und
  auf der Freigabe;
- es **gehört nie zu allen Angemeldeten**: Eine Erlaubnis für den Mandanten gilt für es nie, und auch keine für eine aus
  dem Gate übernommene Gruppe, da eine Rolle wie die, die das Nutzen von UnderDoc erlaubt, ebenfalls alle meint. Es
  sieht die Ordnerquelle leer;
- es bekommt, was **ihm gewährt** ist, und was einer **lokalen Gruppe** gewährt ist, in die es direkt gelegt wurde (nicht
  über eine übernommene Gruppe darin), und den lokalen Gruppen, in denen diese liegt, wie für alle (B-4);
- ein **Verbot** für den Mandanten oder für eine übernommene Gruppe gilt weiterhin für es;
- es **verwaltet nichts und legt keinen Raum an**, gleich welche Rollen ihm das Gate gibt (B-4): Die Anmeldung liest für
  es die Rollen der App nicht, und auch die Prüfungen der Verwaltung und der Räume lehnen es ab.

## Wer hier schreibt

Eine Sammlung, ein Raum, Ordner oder eine Seite sagt, wer sie schreibt (T-187,
[ADR-45](../../backlog/ADR-45-places-for-ai-who-writes-a-collection-folder-or-page.md), Migration 148). Der Rechtedialog
zeigt eine Wahl, **Wer hier schreibt**:

| Wahl | Was sie tut |
|---|---|
| Wie darüber | Hier ist nichts gesetzt: Es gilt der Modus des nächsten Ortes darüber. |
| Keine Agenten | Das Verbot von read für Agents ([oben](#die-gruppe-agents)). Unter einem Ort nur für Agenten setzt es auch „nur Menschen“, damit noch jemand schreibt. |
| Nur Menschen | Menschen schreiben, wie ihre Rechte es erlauben. Agenten lesen höchstens. |
| Gemeinsam | Menschen und Agenten schreiben, wie ihre Rechte es erlauben, wie ohne Modus. |
| Nur Agenten | Agenten schreiben, wie ihre Personen es dürfen. Menschen lesen, kommentieren, prüfen und nehmen zurück, schreiben aber nichts. |

- **Er wird nach den Rechten entschieden** und nach dem Weg der Anmeldung (`account.User.Agent()`), in der einen Prüfung
  (`object_decide`), nie als Verbot für eine Person. Er nimmt nur weg: Was die Rechte nicht erlauben, gibt kein Modus.
  Der entscheidende Eintrag ist `people only` oder `agents only`, und der Ort, der ihn setzt, nennt, woher er kommt.
- **Die Aktionen, die er berührt**, sind comment (nur Menschen), create, write und delete (in den Papierkorb legen).
  Read, share und manage bleiben, wie die Rechte sagen. Bei „nur Menschen“ kommentiert auch ein Agent nicht. Bei „nur
  Agenten“ kommentiert eine Person weiterhin.
- **Der nächste Modus gewinnt**, auf dem Weg vom Objekt nach oben, unabhängig davon, ob die Vererbung der Rollen
  unterbrochen ist. Eine Wurzel der Ansicht Dateien nimmt den Modus des Raums, der sie als seine Dateien nennt, wo sie
  selbst keinen setzt. Private Notizen haben keinen Modus.
- **Jede Tür hält ihn**, weil jede Tür die eine Prüfung fragt: der Editor, die API und MCP, Seiten und Ordner,
  Verschieben (beide Enden), Hineinkopieren, Papierkorb und Wiederherstellen (wo es landet), Uploads, Anhänge,
  Dateinotizen, Listen, Passwörter der Seite, die Freigabe über Samba (die ACL einer Person liest einen Ort nur für
  Agenten, ein Dienstkonto ist ein Agent) und der Import im Browser. Ein Baum, der in den Papierkorb geht oder
  verschoben wird, wird als Ganzes entschieden: Was darunter an einem für den Verschiebenden geschlossenen Ort liegt,
  geht nicht mit. Eine Wache in der Datenbank (`UD148`) lehnt das Schreiben eines Agenten an einen Ort nur für Menschen
  an jeder Tür vorbei ab, und sie entscheidet beim Commit erneut, sodass eine Umschaltung, die während des offenen
  Schreibens eines Agenten landet, dieses Schreiben abweist.
- **Die Prüfung bleibt bei den Menschen.** Die Änderung eines Agenten prüfen und zurücknehmen, Vorschläge annehmen und
  verwerfen, Versionen und den Posteingang sehen, die Version oder Notizen einer Datei prüfen und eine ältere Version
  wiederherstellen laufen als Prüfung, die ein Ort nur für Agenten nicht ablehnt. Sie brauchen dieselben Rechte wie
  zuvor: wer dort ohne den Modus schreiben dürfte. Die Seite beantwortet `canReview` für die Knöpfe, wo `canEdit` falsch
  ist.
- **Die Regelseite** ([mcp.md](mcp.de.md)) bleibt an einem Ort nur für Agenten bei den Menschen: Ein Agent schreibt nie
  die Regeln, denen er folgt.
- **Geprüfte Orte** ([page-kinds.md](page-kinds.de.md)) sind eine eigene Einstellung. Bei „nur Menschen“ wird die
  Änderung eines Agenten abgelehnt, nicht als Vorschlag behalten. Bei „nur Agenten“ wartet sie als Vorschlag, wo der Ort
  außerdem geprüft ist, und eine Person nimmt sie an.

### Setzen

- Nur **wer** das Objekt **verwaltet**, setzt ihn, im Browser (`PUT /api/objects/<id>/writing`,
  `{"mode": "people" | "together" | "agents" | "none" | ""}`). Nie ein Agent, ein Schlüssel oder ein App-Passwort, und
  nicht in privaten Notizen. Jede Umschaltung steht im Protokoll (`writing mode`; „Keine Agenten“ auch als `grant`).
- Ein **anderer Modus als der von oben** braucht zusätzlich manage dort, wo jener gesetzt ist (`403`). Der Besitzer einer
  Seite verwaltet sie, verlässt aber nicht auf eigene Faust eine Regel des Raums (F1 von ADR-45). Dasselbe gilt, wenn
  eine Seite oder ein Ordner mit eigenem Modus an einen Ort mit abweichendem Modus **verschoben** wird. Eine **Kopie**
  trägt keinen Modus: Sie nimmt den des Ortes, an dem sie landet. Ein unten **vor** dem Setzen oben gesetzter Modus
  bleibt, da der nächste gewinnt. Wer den Modus oben setzt, sieht ihn im Dialog des Ortes darunter.
- **Eine Umschaltung wendet nichts an.** Die offenen Hinweise auf Änderungen von Agenten und die dort wartenden
  Vorschläge bleiben, und Menschen prüfen, nehmen zurück, nehmen an oder verwerfen sie in jedem Modus. Ein vor der
  Umschaltung begonnener und danach beendeter Upload wird an seinem Ende entschieden.

### Wer den Modus sieht und woher er kommt

- Der **Kopf einer Seite** zeigt `People only` oder `Agents only` mit dem Ort, von dem an er gilt, für alle, die sie lesen
  (`/api/objects/<id>/reviewed`, Feld `writing`). Gemeinsam zeigt nichts.
- Der **Rechtedialog** zeigt den geltenden Modus, den Ort, von dem er kommt (nach Titel, nur wo die betrachtende Person
  diesen Ort sehen darf), und wer das Objekt verwaltet, die Wahl. Er warnt, wenn Agenten einen Ort nur für Agenten nicht
  schreiben oder lesen dürfen, weil ihn dann niemand schreibt.
- Die **Zugriffsprüfung** eines Administrators ([unten](#administratoren)) nennt den entscheidenden Eintrag `people only`
  oder `agents only` und den Ort, der ihn setzt, wie bei jedem Verbot. Das Protokoll nennt, wer umgeschaltet hat.
- Ein **Export** trägt `writing:` an jedem Ort, der einen Modus setzt, und an der Spitze eines exportierten Teilbaums den
  Modus, den er von oben hat. Ein Import setzt ihn wieder, wo die importierende Person darf (sonst sagt eine Warnung,
  dass er den Modus von oben nimmt). Ein Wiki hat keinen Modus: Sein Export warnt.

## Vererbung

Ein Objekt hat, was auf ihm und auf allem darüber entschieden ist, bis ganz nach oben oder bis zu einem Objekt, das die
**Vererbung unterbricht**. Das Unterbrechen kopiert auf das Objekt für jeden Inhaber und jede Aktion den nächsten
Eintrag von oben, Erlaubnis oder Verbot, sodass niemand etwas gewinnt; wo sich Einträge darüber überschneiden (eine
Erlaubnis für jemand Näheren, ein Verbot für eine seiner Gruppen weiter oben), gewinnt nun das Verbot auf der einen
Ebene, prüfe also nach dem Unterbrechen die Zugriffsprüfung. Nimm dann zurück, was nicht gelten soll. Die Vererbung
wiederherzustellen nimmt wieder von oben und behält die eigenen Einträge des Objekts. Verbote für Agents werden nicht
kopiert: Sie gelten ohnehin als Decke.

- **Eine neue Sammlung ganz oben gehört ihrem Besitzer allein**, bis er sie teilt (2026-11-19; vorher gab sie dem ganzen
  Mandanten edit): keine Rolle für sonst jemanden, auch nicht für den Mandanten. Sie ist nicht privat, wird also geteilt
  wie jede andere. Der Dialog, der sie anlegt, hat zwei Schritte, den Namen und dann **Teilen mit** (Enter im Namen legt
  sie sofort an, mit niemandem geteilt): alle im Arbeitsbereich, Gruppen und Personen, jeweils mit einer Rolle, als
  Vorgabe niemand; er gewährt über `PUT /api/objects/<id>/grants`, wie der Rechtedialog. Dasselbe gilt für eine neue
  Sammlung in Dateien und für eine ganz oben angelegte Kopie; eine Sammlung in einer anderen erbt. Vorher angelegte
  Sammlungen behalten, was sie gewährt haben.
- Eine Verschiebung behält die eigenen Einträge und den Besitzer des Objekts; was es erbt, ändert sich mit dem neuen
  Platz. **Verschieben an einen anderen Ort braucht delete** auf dem Objekt und allem darunter und create dort, wohin es
  geht, und macht den Verschiebenden nie zu jemandem, der es teilen oder verwalten darf (bis ADR-36: manage auf dem
  Objekt und edit dort, wohin es geht); innerhalb seines Elternteils sortiert write es um. Der Arbeitsbereich öffnet
  keine Lücke für eine Verschiebung, die man nicht machen darf.
- **Privates bleibt privat:** Meine Notizen, der Ordner jedes Benutzers in Dateien und alles darunter gehören allein
  ihrem Benutzer. Dort lässt sich nichts gewähren, und Administratoren sehen nichts davon. Nur sein Besitzer verschiebt
  ein Objekt in etwas Privates, und nur, wenn auch alles darunter ihm gehört; sonst wird die Verschiebung mit einer
  Meldung abgelehnt, und währenddessen kommt darunter nirgends Neues hinein. Seine Gewährungen und Links enden mit der
  Verschiebung, und das Protokoll behält jeden für den Besitzer.
- **Löschen nimmt nichts, was man nicht löschen darf:** Löschen oder endgültiges Löschen braucht delete auf dem Objekt
  und allem darunter. Eine Seite darunter, die die Vererbung unterbricht und die löschende Person aussperrt, lehnt die
  Löschung mit einer Meldung ab; ihr Besitzer verschiebt sie zuerst heraus.
- **Endgültiges Löschen** aus dem Papierkorb (B-3, ADR-35) ist nur seinem **Besitzer** oder einem **Administrator**
  erlaubt, in einer **Browsersitzung** (`Remote-Auth: session`, nie ein Agent, ein Schlüssel oder ein App-Passwort), mit
  **eingetipptem Namen**, den der Server genau prüft; das Leeren des Papierkorbs braucht das eingetippte `Trash` und
  nimmt nur, was die Person endgültig löschen darf. Wer es nur gelöscht hat, wartet auf seinen Besitzer oder darauf, dass
  sich der Papierkorb nach 30 Tagen selbst leert. Sobald das Gate Bestätigungen für Aktionen einer App unterschreibt,
  braucht es mit `UNDERDOC_APPROVALS=on` auch eine (T-33, [accounts.md](accounts.de.md), `db.SetApprover`): Was geht,
  wird zuerst gesperrt und geprüft, dann wird die Bestätigung erbeten, dann geht es, nichts dazwischen, eine Bestätigung
  wird also nur durch das verbraucht, was geht. Das Leeren des Papierkorbs erbittet eine Bestätigung, gebunden an einen
  Stichzeitpunkt, und nimmt nur, was zu diesem oder davor gelöscht wurde (B-6). Nichts Lebendes geht endgültig: Etwas
  Lebendes unter etwas im Papierkorb (übrig von einer Löschung im selben Augenblick, in dem etwas darin angelegt oder
  hineinverschoben wurde, bevor das geschlossen wurde) hält, was darüber liegt, dort; dessen endgültiges Löschen
  antwortet 409 und nennt es, das Leeren des Papierkorbs lässt es, und der Papierkorb, der sich nach 30 Tagen selbst
  leert, nimmt den Rest und warnt vor den dort lebenden Objekten, je Mandant, für wen die Instanz betreibt: eine
  Protokollzeile der Stufe `WARN` mit dem Mandanten, den Objekten und dem Weg, sie zu reparieren, einmal je Mandant und
  Menge von Objekten, erneut erst, wenn sich die Menge ändert oder nach einer Reparatur wiederkommt, und noch einmal
  nach einem Neustart (T-53). Solche Objekte repariert ein Administrator des Mandanten unter `/admin/trash` (Profil,
  Speicher und Sicherung, *Lebendig im Papierkorb*) oder auf der Kommandozeile mit
  `underdoc trash [--tenant <id>] repair [--dry-run]` (T-52): Jedes geht mit allem Lebenden darunter in den Papierkorb,
  als von dem gelöscht, der seinen Platz gelöscht hat, und zum Zeitpunkt der Reparatur, nicht dem seines Platzes, sodass
  sein Besitzer volle 30 Tage zum Wiederherstellen hat; es erscheint im Papierkorb beider und kommt dorthin zurück, wo es
  lag, sobald sein Platz zurück ist. Das Protokoll behält jedes (Aktion `into the trash after its place`). Keine
  Migration tut das von selbst: Es ist ein Weg für den Befehl, die Seite und die Tests, unter denselben Sperren wie eine
  Löschung, und wer repariert hat, steht im Protokoll.
- **Versionen sind für write:** Die Geschichte einer Seite oder Datei enthält, was herausgenommen wurde, wer also nur
  liest, bekommt den aktuellen Stand, nicht die Versionen.
- **Einbetten umgeht nichts:** Eine eingebettete Seite oder ein Block zeigt „nicht zu finden“ für alle, die ihn nicht
  lesen dürfen, auch bei einem Verbot; eine eingebettete Tabelle einer Tabellendatei ebenso, ohne den Namen ihrer Datei
  ([tables.md](tables.de.md)).
- **Passwörter im Text** ([secrets.md](secrets.de.md), ADR-7) deckt auf, wer ihre Seite liest, oder, enger, wen ihre
  Verwalter benennen; eine durch einen Freigabelink verliehene Rolle deckt keine auf.

## Bekannte Grenzen

Was die Rechte nicht tun, absichtlich oder noch nicht (B-6, B-7, B-8):

- **Verschiebungen an einen anderen Ort laufen nacheinander** in den Räumen, die sie berühren (B-8, T-54, eine Sperre der
  Datenbank je Raum), zwei Verschiebungen können also keinen Kreis zwischen sich schließen: Eine Verschiebung nimmt den
  Raum dessen, was wandert, und den Raum, in den es geht, in der Reihenfolge ihrer IDs, sodass zwei Verschiebungen
  zwischen denselben Räumen in entgegengesetzte Richtungen aufeinander warten statt zu verklemmen; eine, deren Objekt
  unterdessen mit etwas darüber in einen anderen Raum ging, nimmt diesen Raum und entscheidet neu. Verschiebungen in
  anderen Räumen laufen weiter (siehe die Messung unten). Eine Verschiebung entscheidet nach dem Platz, an dem ihr
  Objekt liegt, wenn seine Zeile gesperrt ist: Eine, die es unterdessen von jemand anderem verschoben findet,
  entscheidet von dort neu. Ebenso entscheidet sie nach dem Weg nach oben von dort, wohin es geht, wie er unter der
  Sperre ist (B-12): dort anlegen, etwas Privates darüber und was ein Agent veröffentlichen darf, folgen einem
  unterdessen verschobenen Ordner, und nichts geht an einen unterdessen gelöschten Ort. Ein Umsortieren, das sein Objekt
  wegverschoben findet, antwortet 409 und ändert nichts; es wird nie zu einer Verschiebung zurück. Ebenso wenig eines,
  das aus einer schon veralteten Ansicht gesendet wird (B-15): `POST /api/objects/<id>/move` nimmt `from`, wo der
  Aufrufer das Objekt gesehen hat (`""` für ganz oben), und antwortet 409 mit `"code": "moved_elsewhere"`, wenn es
  anderswo liegt (der Browser liest den Code, nicht die Worte), denen, die es umsortieren dürfen (alle anderen werden
  wie bei jeder Verschiebung abgewiesen, die Antwort sagt einem Leser also nichts über einen Ort, den er nicht lesen
  darf); Browser und MCP senden es. **Ohne `from`** nennt die Anfrage nur, wohin es geht, und das Objekt wandert dorthin,
  wo immer es liegt, wie vor B-15, sodass API-Clients, die es nicht senden, weiter funktionieren; ein Umsortieren aus
  ihrer veralteten Ansicht ist eine Verschiebung zurück. Einen ganzen Raum in private Notizen zu verschieben, während
  jemand darin schreibt, kann in einem Deadlock enden, den die Datenbank durch Ablehnen eines der beiden auflöst: Die
  Verschiebung antwortet dann 409 *noch einmal versuchen* und hat nichts geändert. Der Baum bleibt `FOR UPDATE`
  gesperrt, sodass nichts, was in dem Augenblick darunter angelegt wird, in privaten Notizen landet.
- **Eine Löschung und was darunter hineinkommt, laufen nacheinander** (eine Folge von B-12). Eine Löschung nimmt die
  Verschiebesperre ihres Raums, eine Verschiebung in den Baum wird also vor ihr abgeschlossen oder findet ihren Ort
  gelöscht, und eine Verschiebung im Baum endet nicht mehr in einem Deadlock mit ihr. Dann sperrt sie alles Lebende
  darunter, von oben nach unten, Runde für Runde, bevor sie irgendetwas prüft; etwas anzulegen hält seinen Ort
  `FOR SHARE`, eine in dem Augenblick darunter angelegte Seite wird also abgewartet und geht mit dem Rest in den
  Papierkorb, eine danach angelegte findet ihren Ort gelöscht (404). Eine Löschung, die dennoch in einen Deadlock
  gerät, antwortet 409 *noch einmal versuchen* und hat nichts geändert. Nebeneinander an einem Ort angelegte Seiten
  warten nicht aufeinander; etwas anzulegen wartet auf eine Änderung seines Ortes selbst.
- **Das Löschen eines großen Raums** hält die Verschiebesperre dieses Raums, solange es läuft; das Reparieren des
  Papierkorbs (T-52) hält die Sperre des ganzen Mandanten. Gemessen (T-54) mit einem Raum aus Ordnern mit je 200
  Seiten, gelöscht, während eine Seite eines anderen Raums immer wieder zwischen zwei Ordnern verschoben wird
  (`TestMovesElsewhereWhileASpaceIsDeleted`, `UNDERDOC_MEASURE_OBJECTS=<n>`, ein PostgreSQL 16 auf einem Desktop): Mit
  der Sperre des Mandanten wartete jede Verschiebung so lange wie die Löschung, 13 s bei 10.000 Objekten und 12 s bei
  50.000; mit der Sperre je Raum brauchte die längste Verschiebung 48 ms bei 10.000 (639 Verschiebungen währenddessen)
  und 242 ms bei 50.000 (246 Verschiebungen). Zuvor las die Prüfung einer Aktion die Entscheidung einmal je Objekt des
  Mandanten (`mayDo`, mit T-54 behoben): Eine Verschiebung brauchte 4,8 s in einem Mandanten mit 4.000 Objekten, die
  Löschung von 10.000 Objekten 29 s. Ob die betrachtende Person alles darunter löschen darf, wird für den ganzen Baum
  auf einmal entschieden (T-68, `object_tree_denied`, Migration 056), nach den Regeln von `object_decide`; nur ein
  Objekt, an dem ein genommener Link der Person entscheiden könnte, wird noch einzeln entschieden. Mit demselben Raum
  und der Statistik der Tabellen gemessen: Die Prüfung brauchte Objekt für Objekt 0,4 s, 2,1 s und 11 s bei 2.000, 10.000
  und 50.000 Objekten und braucht jetzt 5 ms, 13 ms und 0,1 s; die ganze Löschung braucht 0,5 s bei 10.000 Objekten und
  2 s bei 50.000. Ob ein Eintrag eine Aktion öffnet, die der Handelnde unter dem Objekt nicht hat (T-34), wird ebenso
  entschieden, je Aktion für den ganzen Baum (T-81): Auf einem Raum mit 5.000 Seiten ohne frische Statistik brauchten
  alle sieben Aktionen Objekt für Objekt 9,6 s und brauchen jetzt 0,6 s; ein Test hält es auf zufälligen Bäumen an die
  alte Antwort. Diese Pläne brauchen die Statistik der Tabellen (T-80): Die Rolle des Pools darf nicht analysieren,
  deshalb analysieren die messenden Tests als Besitzer (`db.Analyze`), wie es ein Import von mindestens 500 Objekten
  nach seinem Commit tut; ohne sie brauchte die Löschung von 10.000 Objekten 9,7 s, mit ihr 0,65 s
  (`UNDERDOC_MEASURE_OBJECTS=10000`, 2026-12-29).
- **Ein Link ist ein Link:** „Agenten veröffentlichen nie“ und die Markierung vergleichen, ob ein lebender Link ein
  Objekt zeigt, nicht welcher. Eine Kopie unter einem anderen Link erreicht auch die Inhaber jenes Links (B-8, ein
  Hinweis der Prüfung).
- **Wer eine Person eingeladen hat**, verwaltet sie als Gruppen-Admin nur, solange die Person nirgends sonst dazugehört,
  solange er irgendeine Gruppe verwaltet, nicht nur die, in die er eingeladen hat (B-8); einen neuen Anmeldelink gibt er
  nur vor der ersten Anmeldung der Person und setzt ihren Zugang nie zurück ([accounts.md](accounts.de.md)). Vor
  Migration 042 ausgesprochene Einladungen haben keinen Einladenden.

- **Änderungen von Rechten laufen nacheinander** in einem Mandanten (T-15): Einträge, Unterbrechen und Wiederherstellen
  der Vererbung und Übertragen des Besitzes warten aufeinander (eine Sperre der Datenbank, und innerhalb einer Instanz,
  bevor sie eine Verbindung nehmen), und jede entscheidet unter dieser Sperre erneut, ob ihr Handelnder das Objekt
  verwaltet. Die Vererbung tief unten zu unterbrechen, kopiert also ein im selben Augenblick oben gesetztes Verbot, statt
  es zu verlieren. Eine Übertragung des Besitzes liest den Besitzer unter der Sperre erneut: Von zwei Übertragungen
  zugleich durch denselben Besitzer wird die zweite abgelehnt, und der frühere Besitzer, der edit behält, ist der, dem
  das Objekt bei der Übertragung gehörte (B-10). Sie geschehen von Hand und selten; wer Rechte ändert, während eine
  andere Änderung läuft, wartet höchstens 30 Sekunden darauf, dann wird die Änderung als beschäftigt abgelehnt (`503`,
  nichts davon gemacht), statt die Anfrage endlos zu halten (B-10). Mandanten warten nicht aufeinander (T-126): Die
  Sperre der Datenbank nennt den Mandanten, die Reihe innerhalb einer Instanz ebenfalls, eine lange Änderung der Rechte
  in einem Mandanten hält also nie das Nehmen eines Links oder das Entsperren eines Kontos in einem anderen auf.
  Höchstens die Hälfte der Verbindungen des Pools hält zugleich Änderungen der Rechte aller Mandanten, da jede über den
  Pool liest, während sie ihre eigene hält.
- **Die Suche kann einem neuen Verbot** einen Augenblick hinterherhinken: Ihre Zahlen kommen aus dem Index, bis die
  Warteschlange abgearbeitet ist; die Treffer selbst werden jedes Mal geprüft.
- **Members auf Samba:** Wer Members hat, schreibt im Browser, die Freigabe kennt Rechte aber nur je Ordner und zeigt sie
  dort als nur lesbar.
- **Ein Import** (`underdoc import --archived`, nur die Kommandozeile) archiviert ohne die Prüfung der festen Wurzeln,
  die die Weboberfläche macht; die Prüfung der Datenbank (eine nicht private Sammlung ganz oben) gilt weiter.
- **Gruppen-Admins geben über die Mitgliedschaft weiter**, was sie selbst nicht haben: Jemanden in eine Gruppe zu legen,
  gibt ihm, was die Gruppe hat. Die Regel „niemand gibt, was er nicht hat“ gilt für Einträge, nicht für
  Mitgliedschaften.
- **Eine Kopie behält die Schlagwörter**, ein Agent kann also eine Seite mit dem Schlagwort `rules` anlegen; seit B-5
  macht das Schlagwort keine Regelseite.
- **„Agenten veröffentlichen nie“** gilt für Verschieben, Kopieren, Verschieben von Blöcken und Vorlagen. Ein Agent, der
  etwas liest und anderswo neu schreibt, wird nicht gehindert, ein solches Schreiben wird aber markiert
  ([T-38](../../backlog/T-38-attack-round-an-agent-makes-something-readable-to.md)); was eine Person ihm im Chat gesagt
  hat, kann keine Markierung sehen, deshalb nennt jedes Schreiben seine Leser.
- **Versionen und der Horizont je Konto** (T-40, T-67): Jedes Konto sieht die Versionen einer Seite oder Datei ab dem
  Augenblick, seit dem es sie ohne Unterbrechung liest; der Besitzer und wer sie verwaltet, sehen alle, und der aktuelle
  Text und die aktuelle Version einer Datei gehören jedem Leser. Wer ein Objekt schon las, behält, was er sah, wenn mehr
  hinzukommen: Eine neue Kollegin, die sich zum ersten Mal anmeldet, verbirgt die Geschichte nicht mehr vor allen, die
  seit Jahren lesen (T-40 hatte einen Horizont je Objekt, den jeder neue Leser für alle verschob). Der Augenblick wird
  einmal geschrieben, bei der Änderung, die das Konto zum Leser gemacht hat, als Zeile `read_since (account, object,
  since)` auf der Ebene dieser Änderung, `since` NULL für die ganze Geschichte; die Zeile, die für ein Objekt gilt, ist
  die nächste auf ihm oder darüber, bis zur ersten Ebene, die nicht erbt, und keine Zeile bedeutet die ganze Geschichte.
  Aus den Zeitstempeln der Rechtetabellen wird nichts abgeleitet. Die Änderungen, die Leser schaffen, jede für alle
  abgeschlossen, die durch sie zu lesen beginnen: ein Eintrag, der Lesen oder Teilen öffnet (Teilen für die Inhaber
  eines Links seines Erstellers), die aufgehobene Decke der Agenten, die wiederhergestellte oder unterbrochene
  Vererbung, eine Verschiebung an einen anderen Ort, der an jemand anderen gegebene Besitz, ein genommener Link zum
  Kommentieren oder Bearbeiten (nicht erzeugt: wer ohne Konto durch einen Link liest, liest keine Versionen), eine
  Person oder Gruppe, die in eine lesende Gruppe gelegt wird, eine Gruppe zurück aus dem Archiv, eine Person oder Gruppe,
  die aus einer verbietenden Gruppe genommen wird (M7), eine Anmeldung, die eine Gruppe neu oder nicht mehr nennt, die
  erste Anmeldung eines neuen Kontos, ein entsperrtes Konto und ein in eine Person verwandeltes Dienstkonto. Da ein Link
  verleiht, was seine Erstellerin lesen und teilen darf, wird eine Änderung am Konto der Erstellerin selbst unter diesen
  (eine Gruppe betreten oder verlassen, eine Anmeldung, ein Entsperren, ein in eine Person verwandeltes Dienstkonto)
  auch für alle abgeschlossen, die einen ihrer Links genommen haben, unter den Objekten der Links bis dorthin, wo die
  Vererbung unterbrochen ist, und gibt ihnen, was der Link einem späteren Leser gibt (Prüfung durch den Team-Server,
  M8). Jede solche Änderung vergleicht, wer davor und danach liest, mengenbasiert wie `object_readers` (B-14): Ein Konto,
  das zu lesen beginnt, bekommt den Zeitpunkt der Änderung; eines, das vorher las, behält seinen Zeitpunkt, auch wo eine
  oben für die Änderung geschriebene Zeile ihn verdecken würde (auf dieser Ebene wird eine Zeile mit dem geschrieben, was
  sie hielt), und auch über eine Verschiebung, bei der der Zeitpunkt mit dem Objekt wandert; Zeilen werden nur
  geschrieben, wo die nächste Zeile etwas anderes sagen würde, eine Verschiebung in einem Raum schreibt also keine.
  Lesen zu verlieren und wiederzugewinnen ist ein neuer Anfang, sodass, was vor einer Ausweitung herausgenommen wurde,
  die neuen Leser nie erreicht. Wer ausweitet, wird gefragt, ob die alten Versionen mitgehen (*Die alten Versionen an
  neu Lesende mitgeben* im Rechtedialog, `"history": true` bei `PUT /api/objects/<id>/grants`, `/inherit`,
  `POST /api/objects/<id>/move`, und im Gruppendialog *Die alten Versionen mitgeben, wo du sie verwaltest* bei
  `PUT /api/groups/<id>/members/<account>` und `/groups/<group>`); die Vorgabe ist nein. Der Wunsch zählt nur vom
  Besitzer oder einem Verwalter der Ebene, die den Leser schafft, der alles davon sieht (`"history": true` in den Rechten
  des Objekts, T-51); von jedem anderen, ein Administrator, der es nicht verwaltet, eingeschlossen, wird er ignoriert.
  Eine Gruppe zurück aus dem Archiv, eine Anmeldung, die eine Gruppe nennt, und eine Einladung geben keine Geschichte:
  Niemand wurde gefragt. **Spätere Leser durch einen Eintrag für den ganzen Mandanten oder einen Link** (ein neues Konto,
  ein entsperrtes Konto, ein in eine Person verwandeltes Dienstkonto, ein genommener Link) bekommen die Geschichte, wie
  der Mandant es festlegt (entschieden vom Maintainer, 2026-12-14): Eine auf dem Eintrag oder Link behaltene Wahl dessen,
  der ihn gab, gilt stattdessen, wo es eine gibt. Die Wahl wird dort behalten, wo sie getroffen wird (`"history": true`
  oder `false` bei `PUT /api/objects/<id>/grants` und `POST /api/objects/<id>/links`; ohne sie wird nichts behalten);
  nur der Besitzer oder ein Verwalter des Objekts behält ja, und auf einem Link gilt ja nur, solange seine Erstellerin
  das Objekt noch verwaltet, wenn der Link genommen wird; ein Nein gilt immer, da es nur einschränkt (Prüfung durch den
  Team-Server, N21). Der Rechtedialog zeigt die behaltene Wahl neben dem Eintrag für alle Lesenden und neben jedem Link,
  in drei Zuständen (T-91, 2026-12-29): *wie der Mandant es festlegt*, mit dem, was er festlegt, in Klammern; *alte
  Versionen für spätere Leser*, nur dem angeboten, der die ganze Geschichte sieht; *keine alten Versionen*.
  `"history": null` nimmt eine behaltene Wahl zurück, am Eintrag oder an einem Link (`PUT /api/links/<id>/history`, von
  wem das Objekt verwaltet, oder einem Administrator, da es auf das ausweiten kann, was der Mandant festlegt; ein Nein
  von jedem, der den Link ändern darf). Eine Änderung der Wahl geht ins Protokoll (`grant`, `link history`). Beide werden
  aufgelöst, wenn das Konto zu lesen beginnt, und in `read_since` geschrieben: Die Einstellung oder die Wahl später zu
  ändern, gibt nichts an jemanden zurück, der schon liest, und nimmt nichts weg. **Die Einstellung des Mandanten ist eine
  bewusste Ausnahme:** Ein Administrator entscheidet dort für Objekte, die er vielleicht nicht verwaltet, gegen die
  Regel, dass nur, wer die ganze Geschichte sieht, sie mitgibt. Sie wird unter `/admin/history` gesetzt (von der Seite
  der Module verlinkt), standardmäßig aus; jede Änderung geht mit ihrem Urheber und dem vorherigen Wert ins Protokoll
  (Aktion `history for later readers`). Eine Anmeldung nimmt die Sperre der Rechte nur, wo sie frei ist, und schließt
  dennoch ab: Sie wartet nie auf eine Änderung von Rechten und scheitert nie als beschäftigt. **Eine Anmeldung neben
  einer Änderung der Rechte** (T-85, 2026-12-29): Wo die Sperre belegt ist, sehen Änderung und Anmeldung einander nicht,
  und ein in genau diesem Augenblick an eine Gruppe, die die Anmeldung neu nennt, oder bei einer ersten Anmeldung an den
  ganzen Mandanten gegebener Eintrag machte einen Leser, den keine von beiden abschloss, der die ganze Geschichte las.
  Eine solche Anmeldung schließt jetzt nichts ab (sie schriebe `read_since` neben der Änderung und wartete an ihrem
  Schlüssel auf deren Commit; Prüfung von T-85) und markiert ihr Konto nur als *nicht abgeschlossen*, mit dem, was das
  Konto davor war (seine Gruppen der Anmeldung, ein Dienstkonto, neu; die der ersten solchen Anmeldung, bis es
  abgeschlossen ist; ein in eine Person verwandeltes Dienstkonto behält seine Gruppen). Solange es markiert ist, sieht
  das Konto Versionen von nichts von vor jetzt, ebenso, wer einen seiner Links genommen hat; Besitzer und Verwalter sehen
  alle, wie immer. Eine Änderung der Rechte währenddessen schließt ein solches Konto auf dieselbe Weise ab (eine
  Funktion, `read_held`): Wo es ein Objekt ohne Zeile las, bekommt es den Zeitpunkt der Änderung, nicht die ganze
  Geschichte; eine Zeile, die es vor seiner Markierung hatte, bleibt. Die nächste Anmeldung, die die Sperre frei findet,
  schließt es ab (die Tür bindet ein nicht abgeschlossenes Konto bei seiner nächsten Anfrage neu, statt es Minuten zu
  behalten), und ebenso der stündliche Auftrag des Papierkorbs für eines, das nicht wiederkommt (jedes Konto in eigener
  Transaktion: eines, das scheitert, wird gemeldet und beim nächsten Mal erneut versucht, die anderen werden trotzdem
  abgeschlossen): vom behaltenen Stand zu dem, was dann gilt, gegen jede inzwischen committete Änderung der Rechte, mit
  dem Zeitpunkt des Abschlusses. Gewählt statt die Anmeldung auf die Sperre warten zu lassen (sie würde so lange
  blockieren, wie eine große Änderung der Rechte läuft, und eine Verbindung halten, die die Änderung braucht) und statt
  eines kurzen Wartens zuerst (dasselbe, nur kürzer): Das Markieren engt nur ein, für einen Augenblick, und nichts
  wartet. Die Zeile des Kontos wird `FOR NO KEY UPDATE` gelesen, zwei Anmeldungen eines Kontos laufen also
  nacheinander, aber keine wartet auf eine Änderung, die eine sie nennende Zeile geschrieben hat. Ein Warten bleibt und
  ist hingenommen, weil es selten ist: Eine Anmeldung, die eine synchronisierte Gruppe nennt, die eine Änderung der
  Rechte in diesem Augenblick anlegt, wartet beim Namen der Gruppe, bis diese Änderung committet. Eine Anmeldung, die
  nichts ändert, schreibt nichts; eine, die einen Deadlock gegen eine Löschung, eine Verschiebung oder eine Änderung der
  Rechte verliert, wird erneut gemacht, bis zu dreimal (Prüfung durch den Team-Server, N19). Ein Beitritt oder Austritt,
  ein genommener Link, ein Entsperren und **Aus meinen Gruppen entfernen** (das das Verlassen einer verbietenden Gruppe
  abschließt, wie ein Austritt) warten auf eine gleichzeitig laufende Änderung der Rechte, auch in einer anderen Instanz
  (neben T-85 gefunden). Eine Verschiebung an einen anderen Ort und eine Wiederherstellung aus dem Papierkorb nehmen
  keine Sperre der Rechte, halten aber den Weg nach oben bis dorthin, wohin sie gehen, den auch eine Änderung der
  Einträge dort und ein Beitritt, der es ausweitet, halten, sie warten also auf diese und schließen gegen sie ab. Der
  Text vor einer offenen Änderung eines Agenten ist ebenfalls eine Version: Ist er älter als der Horizont des Kontos,
  sagt sein Vergleich das, statt ihn zu zeigen, und nur der Besitzer oder ein Verwalter nimmt die Änderung zurück.
  **Die Anhänge einer Seite** halten sich ebenfalls an den Horizont (neben T-139 gefunden, Migration 136): Einer, den nur
  Versionen von vor dem Lesebeginn des Kontos zeigten, ist Geschichte, für Besitzer und Verwalter, auf jedem Weg zu ihm
  (die Liste, Öffnen und Herunterladen, sein Text, die Suche, `list_files` und `read_file_page`, die KI, die Funde der
  Seite, eine Kopie). Ein Leser sieht einen Anhang, wo eine Version eines Blocks ihn zeigte, die beim Hinzukommen der
  Text war oder danach kam, der heutige Text eingeschlossen, oder wo er seitdem hinzugefügt wurde; einer, den keine
  Version je zeigte (ein noch nicht in den Text gesetzter Upload), ist in keiner Geschichte und gehört jedem Leser; nie
  über den Namen oder den Inhalt eines anderen. Der Grund (entschieden 2026-12-30): Der Horizont verbirgt die
  Vergangenheit, nicht, was jetzt steht. Ein Anhang, der heute an der Seite hängt und nicht gelöscht ist, gehört zu dem,
  was jetzt steht, wie die aktuelle Version; verborgen ist nur, was allein in der Geschichte vor dem Horizont lebt, ein
  Anhang, dessen Block aus dem Text genommen wurde, auch wenn er noch an der Seite hängt. Die Suche hält die Anhänge
  dessen, was jetzt steht (heute gezeigt oder nie gezeigt), und prüft jeden Treffer darin gegen den Leser; eine Kopie
  nimmt mit, was jetzt steht, da keine Versionen mitgehen, in der ein nur von alten Versionen gezeigter Anhang in keiner
  Geschichte und jedem Leser der Kopie gehören würde; ein Link zum Lesen einer Seite sendet einen Anhang nur, wo seine
  Erstellerin ihn sieht. Ein auf eine andere Seite verschobener Block nimmt Kopien der Anhänge mit, die er zeigt, unter
  neuen IDs dieser Seite, und sein Text nennt sie (T-175): Wer die Zielseite liest, sieht sie von da an. Die Anhänge
  bleiben als Geschichte bei der ersten Seite, wo ihre alten Versionen sie zeigen. Eine Kopie teilt die Bytes und zählt
  wie ein Upload auf das Kontingent des Mandanten; ohne Platz wird die Verschiebung abgelehnt. Die Adresse eines
  Anhangs, den man nicht sieht, in die Seite zu tippen, wird als nicht gefunden abgelehnt (`UD067`, bei jeder
  geschriebenen Version geprüft), was einem Schreibenden nur sagt, dass es einen Anhang dieser Nummer gibt, da die
  Nummern ohnehin der Reihe nach vergeben werden; eine Version, die eine Sicherung mit eigener Zeit zurückbringt, wird
  nicht erneut geprüft. Eine Regel für alles, `attachment_seen`, aus dem einen Horizont, `version_horizon`. Welche
  Version welchen Anhang zeigt, wird beim Schreiben behalten (`attachment_shows`, Migration 139: je Anhang und Block,
  der ihn je zeigte, seit wann der Block ohne ihn weiterging), die Regel ist also ein Nachschlagen und liest keine
  Geschichte, und die Liste, das Öffnen eines Anhangs und die Namen, die die Suche prüft, finden den Horizont einmal je
  Seite: Eine Liste von 300 Anhängen einer Seite mit 6.000 Versionen brauchte für einen späteren Leser vorher Sekunden
  (M15 der Prüfrunde 11a). **Verwalter** sind nicht an den Horizont gebunden: Wer später Manage bekommt, sieht die ganze
  Geschichte, wie ein neuer Besitzer (eine bekannte Grenze). Gemessen mit 10.000 Konten auf einem belasteten Desktop
  (`TestMeasureReadSince`, Build-Tag `measure`): dem Mandanten Lesen auf einen Raum mit 220 Objekten geben 3,2 s (10.003
  Zeilen, eine je neuem Leser), eine Seite aus diesem Raum in einen verschoben, den ein Viertel liest, 0,28 s (2.501
  Zeilen: die Zeitpunkte, die das Viertel behält) und zurück 0,74 s (7.502 neue Leser), eine Seite zwischen zwei Ordnern
  des Raums verschoben 0,46 s (2 Zeilen), eine Person in eine Gruppe 0,18 s, die erste Anmeldung einer neuen Person in
  einer Gruppe der Anmeldung 0,17 s (7 Zeilen), eine Anmeldung mit denselben Gruppen 0,6 ms, der Horizont von 20 Seiten
  für einen Leser 29 ms.
- **Wiederherstellen aus dem Papierkorb** bringt ein Objekt nur dorthin zurück, wo es lag (T-40). Was für sich gelöscht
  wurde, bevor sein Platz in den Papierkorb ging, kommt zu seinem Besitzer zurück, eng, in seine privaten Notizen, mit
  beendeten Einträgen und Links, wenn alles davon ihm gehört; was mit seinem Platz ging, etwas in der Ansicht Dateien
  oder etwas mit dem eines anderen darunter wartet auf den Platz. Eine Person stellt an einen Ort wieder her, dessen
  Leser seitdem gewachsen sind; ein **Agent** nicht: Wo sein Platz oder einer darüber nach der Löschung weiter wurde,
  wird die Wiederherstellung abgelehnt (`403`).
- **Dateien**, die ein Agent herunterlädt und wieder hochlädt (T-40): Nichts wird abgelehnt, da ein geändertes Byte oder
  ein anderes Format es umginge und eine Ablehnung verriete, dass der Inhalt existiert. Ein Upload eines Agenten (ein
  Schlüssel, OAuth, ein App-Passwort oder ein von ihm erbetener einmaliger Upload-Link), der den Inhalt einer Datei
  enthält, die der Agent in seinem Fenster gelesen hat, dorthin, wo mehr sie lesen dürfen als diese Datei, markiert die
  Version oder den Anhang *nach dem Lesen dessen, was weniger lesen dürfen* (*Geprüft* nimmt es weg, in den Versionen
  der Datei und in den Anhängen der Seite), wo der Raum die Schreiben von Agenten markiert. Was der Agent gelesen hat,
  zählt und nichts sonst: die Version einer Datei, die die aktuelle war, als er die Datei las, und die Anhänge einer
  Seite, die er las (Prüfung durch den Team-Server); nie eine ältere Version, die er nicht las (das verriete, ob eine
  verborgene Version einen Inhalt enthält), nie eine andere Datei des Mandanten; ein geändertes Byte ist eine neue Datei,
  wie zuvor. Ein Lesen wird je Konto und Objekt einmal behalten, zum letzten Zeitpunkt: Ein Agent, der eine Datei las,
  eine neue Version hochlud und sie wieder las, zählt nur noch die neue Version, und ein Upload des alten Inhalts
  anderswohin bleibt unmarkiert (B-12). Die Markierung ist **eine Hilfe gegen genaue Kopien, keine Sperre**: Sie zeigt
  die Kopien, die ein Agent unverändert macht, und wer sie umgehen will, tut es mit einem geänderten Byte.
- **Die Markierung der Schreiben von Agenten** (T-38) folgt Agenten nur über MCP, nicht einem Schlüssel über die
  REST-API, WebDAV oder Samba, und sie fällt offen aus: Wenn sich die Leser oder das Gelesene nicht sagen lassen, geht
  das Schreiben ohne sie (B-7, [mcp.md](mcp.de.md)).
- **Eine Sperre** gilt sofort für die Rechte (die eine Prüfung lehnt dem Konto alles ab), aber die Tür einer anderen
  Instanz von UnderDoc behält bis zu 5 Minuten, was sie über ein Konto gelernt hat, und eine vor der Sperre geöffnete
  Samba-Sitzung bleibt offen, bis die Freigabe davon erfährt (B-7, [accounts.md](accounts.de.md)).

## Auf der Samba-Freigabe

In einer über Samba freigegebenen Bibliothek ([samba.md](samba.de.md), ADR-30) werden die Aktionen jedes Kontos ACLs je
Ordner: Lesen, wo es read darf, Schreiben, wo es read, create, write und delete darf. Jedes Konto wird für sich
entschieden, ein Verbot auf einem Ordner gilt also auf der Freigabe wie in der Weboberfläche. Samba kennt Rechte nur je
Ordner (T-1): Eine Erlaubnis auf einer einzelnen Datei gilt nur in der Weboberfläche, und der Rechtedialog sagt das; ein
Verbot auf einer einzelnen Datei oder das Unterbrechen ihrer Vererbung wird dort abgelehnt (`409`), da die Freigabe
zeigen würde, was die Weboberfläche verbirgt. Ein Ordner kann beides. Ein Ordner, in dem jemand lesen darf, ohne den
Ordner darüber zu lesen, ist für ihn eine eigene Freigabe.

## Administratoren

Administratoren des Mandanten ([sign-in.md](sign-in.de.md)) **verwalten Rechte, nicht Inhalt.** Sie lesen und ändern die
Einträge jedes nicht privaten Objekts, gleich was ein Verbot sagt, unterbrechen und stellen seine Vererbung wieder her
und übertragen seinen Besitz, und sie legen lokale Gruppen an und verwalten sie. Den Inhalt eines Objekts lesen sie nur,
wo die Einträge es ihnen erlauben, wie alle anderen. Ihre Agenten verwalten nichts.

**Beauftragte Administratoren** (`UNDERDOC_DELEGATE_ROLE`, T-33) verwalten die Konten jeder Gruppe über das Gate, sehen
die Benutzer und die Mitglieder jeder Gruppe und archivieren und stellen Gruppen wieder her; sonst nichts eines
Administrators, und nie das Konto eines Administrators ([accounts.md](accounts.de.md)). **Gruppen-Admins** verwalten nur
die Konten von Personen, die nirgends sonst dazugehören oder die sie eingeladen haben, und sperren niemanden: Ihre Sperre
nimmt die Person aus ihren nicht archivierten Gruppen (B-7, B-8, [accounts.md](accounts.de.md)).

**Den Besitz übertragen** dürfen der Besitzer und Administratoren, nur in einer Browsersitzung (T-34): nie ein Agent, ein
Dienstkonto, ein Schlüssel oder ein App-Passwort.

**Gesperrte Konten** (T-33): Ein von UnderDoc gesperrtes Konto kommt auf keinem Weg herein und darf nichts, die eine
Prüfung lehnt ihm jede Aktion ab (entscheidender Eintrag `locked`), und seine Links verleihen nichts, bis es entsperrt
wird ([accounts.md](accounts.de.md)).

**Was jemand hinterlassen hat:** Das Gate oder der Identitätsanbieter beendet die Anmeldung, oder UnderDoc sperrt das
Konto. Ein Administrator fragt im Reiter Rechte „was darf er“ für dieses Konto, was auflistet, was es nach Titel besitzt,
und überträgt jedes an Ort und Stelle an ein anderes Konto, das das Formular ungewählt lässt, bis der Administrator
wählt. Das Übertragen zeigt dem Administrator nichts vom Inhalt, außer er gibt es sich selbst; das Protokoll behält jede
Übertragung (`owner`).

## Im Arbeitsbereich

- **Rechte und Teilen** in den Einstellungen einer Seite und in der Übersicht einer Sammlung öffnet den Rechtedialog:
  den Besitzer und die Übertragung des Besitzes, ob es die Rollen von oben nimmt, die hier gewährten Rollen (an alle, eine
  Gruppe oder Person, an Ort und Stelle geändert oder zurückgenommen), was es erbt, und seine Freigabelinks mit einem
  Formular für einen neuen. Wer nur liest, sieht dasselbe, ohne die Mittel zum Ändern. Die Einträge jedes Inhabers
  erscheinen als Voreinstellung; **Aktionen** öffnet die sieben Aktionen, jede erben, erlauben oder verbieten, mit dem
  Kästchen **mit Untergruppen** für eine Gruppe. **Keine Agenten** verbietet Agents dort das Lesen.
- **Die Faktenleiste** einer Seite nennt ihren Besitzer und wer sie mit welcher Rolle sieht („Sichtbar für“).
- **Der Reiter Rechte** in Nav1: **Gruppen** (Administratoren legen lokale Gruppen an, Gruppen-Admins Gruppen in den
  eigenen; beide nehmen Mitglieder, Gruppen und Admins hinein und heraus; Gruppen aus der Anmeldung sind markiert und nur
  lesbar; alle anderen sehen die Gruppen, denen sie angehören, und die, die sie verwalten), **Meine Agenten** (was die
  eigenen Agenten dürfen), **Benutzer** (Administratoren sehen jedes Konto mit seiner Anmeldeweise und seinen Gruppen,
  machen ein lokales Konto zum Administrator oder nehmen das zurück und fragen, was ein Konto darf, mit der Übertragung
  seines Besitzes an Ort und Stelle), **Freigabelinks** (Administratoren alle, alle anderen ihre und die auf dem, was sie
  verwalten, jeder an Ort und Stelle widerrufen) und die **Zugriffsprüfung** („was darf jemand“: wo ein Konto eigene
  Einträge hat, über eine Gruppe oder als alle; „wer sieht etwas“: die Einträge eines Objekts und für ein Konto, auch als
  Agent, jede Aktion mit ✅ oder ❌, dem entscheidenden Eintrag und dem Objekt, an dem er steht).
- **Die Verwaltung im Profil** zeigt Benutzer und Gruppen ebenso (ADR-16).
- **Administratoren** haben die Rolle der App im Gate ([sign-in.md](sign-in.de.md)). **Zurücknehmen** geht für die
  Markierung, die die Kommandozeile im Notfall gibt, durch einen anderen Administrator, nie für die eigene; die Datenbank
  entscheidet es unter einer Sperre, und ein Administrator ohne die Rolle muss dabei noch markiert sein. Die
  Weboberfläche markiert niemanden. Wer aufhört, den Mandanten zu verwalten, hört auf, dessen Organisation in der
  Zeiterfassung zu verwalten, wo UnderDoc ihn dazu gemacht hat ([time-tracking.md](time-tracking.de.md)).

```text
GET  /api/rights/check?object=<id>&account=<id>[&agent=1]   each action of an account (or its agent) on an object, with
                                                   the deciding entry: via, object, kind, who, value
GET  /api/rights/held[?account=<id>]               where an account holds entries of its own that hold for it: an allow
                                                   through an archived group, and for a service account one for the
                                                   tenant or a role of the gate, is left out, its denies stay (B-4)
GET  /api/me/agents                                what one's own agents may do: {"actions": [...], "possible": [...]}
PUT  /api/me/agents                                {"actions": ["read"]}   in a session only
GET  /api/users                                    administrators: every account with its source and administration
PUT  /api/users/<id>/admin                         {"admin": false}   administrators, local accounts, not oneself
```

## Das Protokoll

Zugriffe und Änderungen werden protokolliert ([ADR-29](../../backlog/ADR-29-roles-on-groups-and-persons.md), Migration
024, Tabelle `audit_log`): ein Objekt öffnen und ändern (jede Änderung der API, die durchging, ein Upload, etwas anlegen;
nicht das Kopieren eines Ausschnitts eines Blocks oder die Frage, was ein neuer Text wegnähme, die nichts ändern, Review
von T-201) einmal je Konto, Objekt und Stunde; Rollen, Vererbung, Besitzer, Gruppen, Mitglieder, Administratoren und Links jedes
Mal, mit dem, was getan wurde; ein Link geöffnet, genutzt, ein falsches Passwort eines Links und ein Upload über einen
Link, mit leerem Handelnden für jemanden ohne Konto; Gewährungen und Links, die eine Verschiebung in etwas Privates
zurücknimmt oder widerruft, für ihren Besitzer sichtbar; eine Aktion, die ein Verbot abgelehnt hat (`refused`), mit dem
entscheidenden Eintrag, einmal je Konto, Objekt und Stunde; eine Änderung dessen, was jemand seine Agenten tun lässt
(`agents`); und jedes Mal, wenn ein Passwort des Textes angelegt, aufgedeckt, kopiert, geändert, wiederhergestellt,
eingeschränkt, verschoben oder gelöscht wird ([secrets.md](secrets.de.md)), nie sein Wert. Nichts, was in etwas Privatem
liegt, wird protokolliert. Ein Eintrag behält die bloßen IDs, er überlebt also, was er nennt.

**Klassen** ([T-44](../../backlog/T-44-log-classes-retention-audit-role-and-self-disclosu.md), Migration 058): Jeder
Eintrag gehört zu einer Klasse, die die Datenbank aus seiner Aktion ableitet (`log_class`):

| Klasse | Was | Vorgabe der Aufbewahrung | Grenzen |
|---|---|---|---|
| `versions` | wer wann welches Objekt geändert hat (`change`), die Spur neben den Versionen des Inhalts | 365 Tage | 30 bis 3650 |
| `audit` | alles Übrige: Rechte, Gruppen, Konten, Einladungen, Sperren, Einstellungen, Freigabelinks, Ablehnungen, Passwörter und jede Aktion eines Agenten im Namen einer Person | 365 Tage | 30 bis 3650 |
| `access` | wer welches Objekt gelesen hat (`open`) | 90 Tage | 7 bis 365 |
| `ai` | jede Nutzung des Modells des Moduls KI (`ai`, `ai result`): Zweck, Modell, Größen, Tokens, nie der Text ([ai.md](ai.de.md)); auch die eines Agenten | 365 Tage | 30 bis 3650 |
| `feeds` | was der Server für den Mandanten in einer Runde des Moduls News geholt hat (`feeds`): der Host und wie viele Abrufe, nie eine Adresse oder was ein Feed enthielt ([news.md](news.de.md), ADR-40) | 365 Tage | 30 bis 3650 |

**Von Haus aus sparsam:** Das Lesen von Personen wird nicht protokolliert. Administratoren schalten die Klasse `access`
nur mit der Bestätigung ein, dass die Voraussetzungen erfüllt sind: mit Betriebsrat eine Betriebsvereinbarung
(Deutschland: oder ein Spruch der Einigungsstelle); ohne ihn die Information der Personen und, in Österreich, wo die
Menschenwürde berührt ist, die Zustimmung jeder Person. Information allein ersetzt die Mitbestimmung nie
([log-and-co-determination.md](log-and-co-determination.de.md)). Der Administrator wählt den Fall
([T-136](../../backlog/T-136-switching-on-access-logging-names-the-four-cases.md), `case`: `de-council`, `de-none`,
`at-council`, `at-none`), und das Formular nennt, was dafür bestätigt wird (`GET /api/log/settings` → `cases`); ohne
bekannten Fall wird nichts eingeschaltet (400). Das Protokoll nennt, wer bestätigt hat, wann und in welchem Fall. Die
Bestätigung bleibt, solange das Protokollieren des Lesens an ist, und das Abschalten verwirft sie. Zuvor protokolliertes
Lesen bleibt, bis seine Klasse es löscht. Die Aktion eines Agenten ist ein Eintrag der Person, für die er handelt, als
die eines Agenten markiert (`via = 'agent'`, `"agent": true`), und immer `audit` (eine Nutzung der KI bleibt `ai`); ein
Lesen eines Agenten ist nie ein Eintrag, nur der Stand dessen, was er las (`agent_reads`, T-38).

Administratoren und Auditoren lesen das ganze Protokoll im Reiter Rechte (und unter Audit-Log in der Verwaltung des
Profils), alle anderen, was sie getan haben und was mit dem geschah, was sie verwalten. **Wer was gelesen hat (die Klasse
`access`), liest nur der Auditor**
([T-186](../../backlog/T-186-only-the-auditor-reads-the-access-log-admins-see.md), Entscheidung des Maintainers vom
2026-12-30), und nur innerhalb einer Freigabe durch zwei (T-201, unten): Administratoren, beauftragte Administratoren
und wer ein Objekt verwaltet, lesen die anderen Klassen und
nichts von den Lesezugriffen anderer, weder nach Objekt noch nach Person noch auf irgendeiner Seite; jeder liest die
eigenen Lesezugriffe. `GET /api/log[?object=<id>&actor=<id>&before=<entry>&limit=<n>&reason=<text>]` antwortet mit den
neuesten Einträgen zuerst, jeder mit seiner `class`. **Das Lesen des Protokolls anderer wird protokolliert** (T-44):
Jedes Lesen eines Administrators oder Auditors ist ein Eintrag `log read` der Klasse `audit`, mit seinem Filter (`all`,
`actor <id>`, `before <entry>`) und seinem Objekt; ein Lesen nach einer anderen Person (`actor=` jemand anderes) braucht
`reason=` (höchstens 200 Zeichen, sonst 400), die der Eintrag behält, und ist ein solcher Eintrag auch von dem, der nur
Objekte verwaltet (Review von T-44). Ohne `actor=` lesen sie die Einträge anderer über das, was sie verwalten, ohne wer
sie gemacht hat: `actor` leer, `actorName` `someone`, kein `detail`, `"masked": true`, auf jeder Seite (`before=`) und
nach Objekt, ohne Begründung und unprotokolliert (Prüfrunde 5 von T-44); die eigenen Einträge bleiben ganz. Was jemand
von den eigenen Einträgen liest, wird nicht protokolliert. Der Eintrag wird nach dem Lesen geschrieben (er steht nicht
in der eigenen Antwort), und wo er nicht geschrieben werden kann, gibt es keine Antwort; Administratoren, Auditoren und
wer gelesen hat, sehen ihn, die Verwalter des Objekts, dessen Protokoll gelesen wurde, nicht.

**Der Auditor** (T-44, [ADR-35](../../backlog/ADR-35-what-the-gate-decides-and-what-the-app-decides.md)): Ein
Betriebsrat oder eine Datenschutzbeauftragte liest das ganze Protokoll, die Lesezugriffe anderer nur innerhalb einer
Freigabe (T-201), und ändert dafür nichts, weder seine
Einstellungen noch ein Recht. Das Gate macht zum Auditor, über die Rolle `UNDERDOC_AUDIT_ROLE` (`underdoc-audit`) oder
das Recht `underdoc.audit` ([sign-in.md](sign-in.de.md)); ein Administrator ist dadurch keiner, und ein Agent ist keiner,
auch nicht der eines Auditors. UnderDoc protokolliert die Rolle selbst: Eine Anmeldung in einer Sitzung, die sie mitbringt
oder nicht mehr mitbringt, schreibt einen Eintrag `audit role` (`given by the gate`, `taken by the gate`) des Kontos, in
derselben Transaktion wie das, was die Anmeldung von der Rolle behält (`accounts.auditor`, Migration 116), ein
Administrator, der sich die Rolle im Gate selbst gibt, zeigt sich also bei seiner nächsten Anmeldung im Audit. Ein
Dienstkonto hat keine Rolle; ein Konto, das eines wird, verliert sie mit einem Eintrag. Das Gate entscheidet bei jeder
Anfrage: Wer die Rolle im Gate verloren hat, liest von da an nichts mehr, und der Eintrag folgt bei seiner nächsten
Anmeldung in einer Sitzung. Der Eintrag `audit role` geht mit der Aufbewahrung der Klasse `audit` wie jeder andere; die
Rolle, die das Konto behält (`accounts.auditor`), bleibt, ein langjähriger Auditor hat also keinen Eintrag mehr, sobald
er abgelaufen ist, und der nächste wird geschrieben, wenn das Gate die Rolle wieder ändert.

**Von Haus aus pseudonymisiert, von zweien freigegeben**
([T-133](../../backlog/T-133-two-people-release-the-audit-view-pseudonymised-by.md), Migration 141). Der Auditor liest
die Einträge anderer unter einem Pseudonym: `actor` und `actorName` sind `p-` und zwölf Hexziffern, `"pseudonym"` sagt
es, `"masked": true`, und das Detail nennt niemanden des Mandanten außer dem Lesenden (wie die Selbstauskunft es
maskiert). Ein Administrator, der auch Auditor ist, liest namentlich, was ein Administrator liest. **Wer was gelesen
hat, nur innerhalb einer Freigabe** ([T-201](../../backlog/T-201-the-auditor-reads-the-access-class-only-within-a.md),
Option C des Maintainers vom 2026-12-31): Die Lesezugriffe anderer (die Klasse `access`) liest der Auditor, auch ein
Administrator, der Auditor ist, nur innerhalb einer Freigabe, die eine zweite Person entschieden hat, namentlich;
außerhalb gar nicht, weder unter Pseudonym noch mit einem Filter noch auf irgendeiner Seite (die Datenbank lässt sie vor
dem Limit weg, über `log_released()`). Ein festes Pseudonym eines Lesezugriffs neben den Versionen derselben Seite, die
Namen zeigen, band es an die Person und damit jeden ihrer Lesezugriffe. Der Eintrag des Verfalls der Klasse `access`
sagt, dass Lesezugriffe gingen, nicht wie viele (`access: entries older than 90 days`; der gespeicherte Eintrag behält
seine Zahl, in der Kette). Dafür wird nichts gelöscht: Die Lesezugriffe bleiben für die Aufbewahrung ihrer Klasse,
Kette, Verfall und das Löschen eines Mandanten sind wie zuvor. Das Pseudonym ist der SHA-256 eines Salts des Mandanten und des Kontos: in jedem Lesen
dasselbe, in einem anderen Mandanten ein anderes. Das Salt verlässt die Datenbank nie: Die Rolle des Pools hat kein
Recht auf `log_salts`, und `log_pseudonym()`, mit den Rechten seines Besitzers und an den Mandanten der Verbindung
gebunden, gibt das Pseudonym und nie das Salt; es steht in keiner Antwort der API, keinem Export und keinem Protokoll.
`?actor=` nimmt auch ein Pseudonym, mit einer Begründung wie jedes Lesen nach Person; für den Auditor trifft ein Name
oder eine ID nur die Einträge, die er namentlich liest, ein Pseudonym nur die darunter, sodass kein Filter verrät, für
wen ein Pseudonym steht. Eine Freigabe: Der Auditor fragt mit einer Begründung, einem Zeitraum und wahlweise einem
Objekt (mit allem, was sowohl beim Antrag als auch bei der Entscheidung darunter lag: Was dazwischen darunter
verschoben oder dort angelegt wird, bleibt draußen, ebenso, was dazwischen herausgeschoben wird, B-42; was später
darunter verschoben wird, bleibt draußen, was später herausgeschoben wird, bleibt drin, B-30; Migration 174) und einem
Pseudonym (`POST /api/log/releases`); eine zweite Person, ein Administrator (kein
beauftragter) oder ein anderer Auditor, gibt frei oder lehnt ab (`POST /api/log/releases/{id}/release|refuse`), nie, wer
gefragt hat, und nie ein Agent. 24 Stunden ab der Freigabe, nach der Uhr der Datenbank und nicht zu setzen, liest der
Auditor, der gefragt hat, und sonst niemand, die Einträge in ihrem Zeitraum, unter ihrem Objekt und ihres Pseudonyms
namentlich, die Lesezugriffe anderer darunter; ein Eintrag außerhalb bleibt unter seinem Pseudonym, ein Lesezugriff
anderer außerhalb ungesehen. Ein Antrag braucht keinen Lesezugriff zu sehen: Begründung und Zeitraum genügen, Objekt und
Pseudonym grenzen ein; ein Pseudonym stammt aus den anderen Klassen, daher grenzen ein Administrator, der auch Auditor
ist und diese namentlich liest, und wer eine Person sucht, die nur gelesen hat, eine Freigabe über Objekt und Zeitraum
ein, nicht über die Person. Wer gefragt hat oder entscheiden darf, zieht sie vorher
zurück (`…/withdraw`). Administratoren und Auditoren listen die Freigaben (`GET /api/log/releases`); den Titel eines
Objekts in etwas Privatem nur, wer es lesen darf. Jede Anfrage, Freigabe, Ablehnung und Rücknahme ist ein Eintrag der
Klasse `audit`, namentlich zu lesen, da die Liste nennt, wer gefragt und wer entschieden hat: Derselbe Schritt unter
einem Pseudonym verriete, für wen es steht. Aus demselben Grund zeigt ein Lesen des Protokolls sich namentlich, mit
maskiertem Detail (wer fragt oder entscheidet, liest das Protokoll unmittelbar davor). Wer das Objekt einer Freigabe
verwaltet, liest keinen ihrer Schritte, auch nicht nach Person, wie kein Lesen des Protokolls. Ein Lesen nach dem
Pseudonym einer Person steht in ihrer Selbstauskunft wie jedes Lesen ihrer Einträge. Eine abgeschlossene Freigabe
(abgelehnt, zurückgezogen, abgelaufen) geht mit der Aufbewahrung der Klasse `audit`, mindestens 30 Tage nach der
Anfrage. Grenzen, so gewollt: Sobald ein Pseudonym freigegeben war, weiß der Auditor, für wen es steht, auch in
Einträgen außerhalb der Freigabe, solange das Salt bleibt; wo UnderDoc selbst eine Person neben einem Zeitpunkt zeigt
(die Versionen einer Seite, wer bestätigt hat, dass Lesen protokolliert wird), kann der Zeitpunkt ein Pseudonym an sie
binden. Seit T-201 gilt beides nur für die anderen Klassen: Kein Lesezugriff anderer zeigt sich unter Pseudonym, also
bindet keins von beiden die Lesezugriffe einer Person an sie; was eine Freigabe an Lesezugriffen zeigte, bleibt dem
Auditor, der gefragt hat, bekannt. In einem Mandanten, dessen einzige Person zugleich Administrator und Auditor ist, kann
niemand freigeben, und niemand liest die Lesezugriffe anderer. Die Nummern der Einträge (`id`, der Zeiger von
`before=`) laufen durch das ganze Protokoll, eine Lücke zwischen zwei gelesenen Einträgen verrät also, wie viele
Einträge dazwischen liegen, die man nicht liest, nicht wessen oder zu welchem Objekt: Einträge anderer für wen nur
verwaltet, privater Objekte für alle und Lesezugriffe außerhalb einer Freigabe für den Auditor, wie für Administratoren
seit T-186. Wer alle anderen Klassen liest, ein Administrator, der auch Auditor ist, kann so die Lesezugriffe eines
Zeitraums ungefähr zählen, nie einen an eine Person oder ein Objekt binden. Ein Administrator kann den Zugang eines
anderen Administrators oder Auditors zurücksetzen (mit Bestätigung im Gate) und hält dann beide Rollen, die für eine
Freigabe zu zweit nötig sind; die Freigabe durch zwei schützt also vor einer Person, nicht vor einem Administrator, der
ein zweites Konto übernimmt. Die Spur dafür ist `access reset` im Protokoll, mit Namen für alle Administratoren
(Entscheidung 2027-01-01).

**Selbstauskunft** (T-44): `GET /api/log/mine?format=json|csv` (im Reiter Rechte, Abschnitt Protokoll) gibt, wer fragt,
in einer Sitzung, was das Protokoll über ihn enthält: die eigenen Einträge, auch über die eigenen Agenten, und die
Einträge anderer, die ihn in bekannter Form nennen (Gruppe, Administrator, Sperre, Rolle, Besitzer, ein Lesen seines
Protokolls), mit `by` `someone else`, umgeschrieben auf das, was sie über die Person sagen, und nichts davon, wer es tat
oder wer sonst genannt ist; die Begründung eines Lesens entfällt. Zeit, Aktion und Objekt-ID gehen immer hinaus. Auch in
den eigenen Einträgen der Person sind die Kennungen anderer Konten (ID, Anmeldename, Name, E-Mail-Adresse, das Konto im
Gate, Samba-Benutzer, jeweils in jeder Schreibung; Kennungen aus Ziffern nur, wo eine Kennung steht, eine Anzahl bleibt)
und was immer dort steht, wo das Protokoll ein Konto schreibt (das Gate, in wessen Namen, die Person eines Rechts, der
Handelnde eines Lesens, der neue Besitzer, der erste Wert einer Einladung, eines Anmeldelinks, einer Gruppe oder
Sperre), außer es ist die eigene Person, auch die, die kein Konto (mehr) hat, die Begründung eines Lesens und das Detail
eines Eintrags zu einem Objekt, das die Person jetzt nicht lesen darf (auch ein gelöschtes), maskiert (`someone`,
`[reason withheld]`, `[withheld: …]`), und der Eintrag sagt `"masked": true` (CSV: Spalte `masked`); der Verantwortliche
gibt sie auf Anfrage heraus. Titel von Objekten zeigen sich nur für das, was die Person jetzt lesen darf; JSON nennt, wie
lange jede Klasse einen Eintrag behält, und unter `note`, was maskiert ist und dass der Export nicht die vollständige
Auskunft nach Art. 15 ist. Ein Text, den eine Tabellenkalkulation ausführen würde, wird im CSV entschärft. Der Export ist
ein Eintrag `log export`, vor der Antwort geschrieben: Ohne ihn gibt es keinen. Er nennt das Format, nie, wie viele
Einträge hinausgingen: Sie enthalten die eigenen Lesezugriffe der Person, und zwei Zahlen sagten einer Administration
oder der Audit-Rolle, wie viele Seiten die Person dazwischen geöffnet hat (Review von T-201); ein früher geschriebener
Eintrag mit Zahl zeigt sie nur der Person selbst. Ein Agent holt keinen (403). Was ein
Betreiber prüft, mit Vorlagen für die Information: [log-and-co-determination.md](log-and-co-determination.de.md).

**Das Protokollprofil** ([T-135](../../backlog/T-135-the-log-profile-as-an-attachment-for-the-works.md)):
`GET /api/log/profile?lang=en|de` (im Reiter Rechte, Abschnitt Protokoll) ist eine Markdown-Datei, die aus den laufenden
Einstellungen erzeugt wird: jede Klasse, was sie enthält, wer sie liest und wie lange sie bleibt, ob Lesen protokolliert
wird und wer es in welchem Fall bestätigt hat, und was immer gilt (Lesen nach Person wird protokolliert, der Auditor,
Agenten, was die Aufbewahrung nicht abdeckt). Sie ist als Anlage zu einer Betriebsvereinbarung gedacht; jeder darf sie
holen, ein Agent nicht (403); eine andere Sprache ist 400. Eine Klasse ohne ihren Text im Profil lässt seinen Test
scheitern.

**Aufbewahrung:** Jeder Mandant behält die Einträge jeder Klasse so lange, wie die Tabelle sagt (bei einem Mandanten:
die Instanz). Administratoren setzen die Tage im Abschnitt Protokoll des Reiters Rechte; die Änderung wird protokolliert
(`log kept`, mit den Einstellungen davor und danach). Der Auftrag, der den Papierkorb leert, löscht beim Start und dann
stündlich ältere Einträge jedes Mandanten, Klasse für Klasse (die Klasse `audit` danach, wann ein Eintrag in ihre Kette
kam, siehe unten), und protokolliert, was er gelöscht hat (`log expired`: die Klasse, wie viele, älter als wie viele
Tage; diese Einträge gehen mit der Klasse `audit`, der letzte bleibt). Tabelle `log_settings`, Migrationen 026, 058, 106
und 115.

### Die Kette des Audits

Die Klasse `audit` ist je Mandant eine Hash-Kette (T-134,
[ADR-41](../../backlog/ADR-41-the-audit-class-is-a-hash-chain-the-retention-leaves-places-in.md), Migration 120). Die
Datenbank verkettet jeden Eintrag der Klasse beim Commit seiner Transaktion, wer auch immer ihn schreibt: die nächste
Stelle (`chain_seq`) und ein SHA-256 über den Hash davor, die Stelle, die Zeit und den Hash von Mandant, ID, Handelndem,
via, Aktion, Objekt und Detail (`chain_hash`); die Zeile des Mandanten in `audit_chain` hält den Kopf und ist die letzte
Sperre des Commits. Die Aufbewahrung löscht durch die Kette: Ein Eintrag, der geht, lässt seine Stelle, seine Zeit und
den Hash seiner Felder in `audit_chain_gone` zurück, nichts davon, was er sagte, und die Stellen vom Anfang her falten
sich in den Anker. `underdoc log [--tenant <id>] check [--head <seq>:<hash>]` geht die Kette zu einem Zeitpunkt vom Anker
ab und nennt jeden Bruch, Exit 1 (auch für einen Mandanten, den es nicht gibt):

```text
broken: the entry at place 3 was deleted outside the retention
broken: the entry at place 5 (id 812) was changed
broken: the entry at place 7 was deleted outside the retention, younger than any retention
broken: the entry at place 9 was deleted at the end of the chain
broken: 1 entries of the class audit are not in the chain
broken: the head kept outside, place 38, was folded into the start of the chain at place 40: entries were deleted outside the retention, unless the head was kept more than 30 days ago
41 entries of the class audit, 2 places left by the retention
head 43:9f2c…
```

Sie zeigt, was wer die Tabellen schreibt, tun kann, ein abgeschalteter Trigger eingeschlossen, und eine Stelle, die wie
von der Aufbewahrung hinterlassen ist, während der Eintrag jünger als 30 Tage ist, die kürzeste Aufbewahrung der Klasse.
Unsichtbar bleibt: ein Eintrag, der älter als 30 Tage, aber innerhalb der gesetzten Aufbewahrung ist, gelöscht mit
seiner Stelle, wie die Aufbewahrung sie ließe, oder der Anfang darüber hinweggeschoben. Wer jede Tabelle schreiben kann,
kann eine ganz neue Kette schreiben: Nur der draußen aufbewahrte Kopf, beim nächsten Prüfen verglichen, zeigt das.

**Der draußen aufbewahrte Kopf (M12).** Die letzte Zeile nennt den Kopf, wie `--head` ihn nimmt. Bewahre ihn außerhalb
der Datenbank auf (ein Ticket, eine Mail an den Betriebsrat) und gib ihn der nächsten Prüfung, **mindestens alle 30
Tage**; bewahre den neuen Kopf erst nach einer grünen Prüfung auf. Mit `--head` muss die Stelle noch mit diesem Hash da
sein: lebend, von der Aufbewahrung hinterlassen oder der Anker selbst (dessen Alter wie zuvor geprüft wird). Liegt sie
jenseits des Kopfes der Kette, wurde abgeschnitten oder die Kette neu geschrieben; in den Anker gefaltet, wurden
Einträge außerhalb der Aufbewahrung gelöscht, auch die jungen, hinter einem danach zurückdatierten Eintrag; nach einer
Lücke lässt sie sich nicht bestätigen; anderswo ist sie spurlos weg. Da der Gang nicht sagen kann, wann der Kopf
aufbewahrt wurde, kann ein Kopf, der älter als 30 Tage ist, von der Aufbewahrung selbst gefaltet worden sein; vergleiche
rechtzeitig. `0:` ist der Kopf einer Kette ohne Stelle. Nach einer Wiederherstellung aus einem Dump ist die Kette, wie
sie beim Dump war: Ein davor aufbewahrter Kopf hält, ein späterer liegt hinter ihrem Ende, bewahre also den neuen Kopf
der wiederhergestellten Datenbank auf.

**Der Pool ändert keinen Eintrag (T-157,
[ADR-46](../../backlog/ADR-46-the-pool-logs-in-as-a-role-of-its-own.md), Migration 140).** Der Pool meldet sich als
eigene Rolle an ([secrets.md](secrets.de.md)), die das Protokoll liest und Einträge mit Inhalt und eigener Zeit
hinzufügt, nie mit Stelle, Hash oder Zeit der Kette (T-199), und kein UPDATE oder DELETE auf `audit_log` und kein
Schreiben auf `audit_chain` und `audit_chain_gone` hat; sie kann den Trigger nicht abschalten. Die Aufbewahrung läuft in
Funktionen des Besitzers (`audit_expire`, `log_expire`): nur der Mandant der Verbindung und nichts Jüngeres als die
kleinste Aufbewahrung der Klasse nach der Uhr der Datenbank (30 Tage für das Audit, 7 für das Lesen), was die
Einstellungen oder der Aufrufer auch sagen; das Protokoll eines Mandanten geht mit dem Mandanten, sobald er archiviert
ist (`log_purge`). Die Anwendung, oder wer ihre Verbindung übernimmt, kann also weder junge Einträge löschen noch falten
oder eine Zeit der Kette zurücksetzen. Wer die Rechte des Besitzers hat, kann es weiterhin, und der Prozess von UnderDoc
hat sie für seine Migrationen: Der draußen aufbewahrte Kopf zeigt, was mit den Stellen bis zu ihm geschehen ist.
Unsichtbar bleibt (ADR-41): der Inhalt von Einträgen nach dem aufbewahrten Kopf, neu gemacht mit jedem Hash danach.

**Die Zeit der Kette (M12, Migration 126).** Jeder Eintrag wird gestempelt, wenn er in die Kette kommt (`chained_at`,
die Uhr der Datenbank beim Commit, nie vor der Stelle davor), und der Hash deckt auch diese Zeit ab. Die Aufbewahrung der
Klasse `audit` zählt ab ihr, nicht ab der Zeit des Eintrags: **Ein zurückdatiert importierter oder geschriebener Eintrag
altert nicht sofort weg**, er bleibt die Tage der Klasse ab seinem Hinzukommen. Der Gang zählt das Alter einer
hinterlassenen Stelle und des Ankers ab ihr und nennt eine Zeit, die zurückgeht (`broken: the time of the chain goes
back at place 12`). Ein zurückdatierter Eintrag kann also nicht mehr für gelöschte und dahinter gefaltete junge Einträge
einstehen, mit oder ohne aufbewahrten Kopf. Da die Zeit der Kette nie zurückgeht, gibt eine Uhr, die einmal vorausging
(ein Start vor dem NTP-Abgleich oder `last_chained` mit den Rechten des Besitzers vorgestellt), ihre Zeit an jeden
späteren Eintrag weiter, und die Aufbewahrung hält sie um so viel zu lange. Der Gang nennt eine Zeit der Kette, einer
Stelle, des Ankers oder des Kopfes, die mehr als fünf Minuten nach der Uhr des Ganges liegt (nie der der Datenbank: Sie
hat die Zeit gestempelt und verbärge sich selbst, während sie vorausgeht), einmal, an der ersten Stelle:
`broken: the time of the chain at place 12 is 2027-12-30T01:00:00Z, ahead of the clock: …`. Fünf Minuten liegen weit
über der Abweichung zweier von NTP geführter Uhren und sind nichts gegen die Tage einer Aufbewahrung; ein Rückschritt
der Uhr darin wird ohne Bruch mitgenommen.

```text
GET  /api/log/settings   {"classes": [{"name": "versions", "days": 365, "default": 365, "min": 30, "max": 3650}, …],
                          "accessOn": false}
PUT  /api/log/settings   {"versions": 365, "audit": 730, "access": 90, "ai": 365, "feeds": 365, "accessOn": true, "confirm": true,
                          "case": "de-council"}   administrators
```

## Eine Prüfung

Eine Funktion in der Datenbank, `object_decide`, entscheidet eine Aktion eines Kontos an einem Objekt (mit `object_may`
für das Konto der Anfrage), und jede Abfrage, die Objekte listet, findet oder öffnet, fragt sie: Baum, Suche,
Einbettungen, Verweise, Papierkorb, Exporte und API. Ob die Anfrage eine eines Agenten ist, erreicht die Datenbank mit
jeder Verbindung, die die Anfrage nimmt (`underdoc.agent`, gesetzt aus `account.User.Agent()`). `object_role` nennt die
Voreinstellung, die ein Konto für das hat, was die Oberfläche zeigt; sie entscheidet nichts.

Der Baum des Arbeitsbereichs (`/api/state`) fragt sie je Ebene (B-44): Was in allen Objekten einer Ebene liegt, kommt
aus einer Abfrage mit `object_may`, danach die Rollen aller seiner Objekte, die Namen ihrer Besitzer und wer die Räume
archivieren darf aus je einer Abfrage. Der Baum braucht so dieselben rund zwanzig Abfragen, gleich wie viele Objekte er
hat; der Gang von Objekt zu Objekt brauchte vier bis sechs je Objekt. Erfunden: Ein Teamwiki aus 42 Räumen mit 115
Ordnern und 578 Seiten, von dem eine Person 15 Räume sieht (274 Objekte), brauchte auf einem Entwicklerrechner 1639
Abfragen und 0,89 s, danach 22 und 0,72 s; was blieb, war `object_role`, die `object_decide` einmal für Lesen und einmal
für jede der sieben Aktionen fragt (630 ms davon). Die Rollen des Baums kommen jetzt aus `object_roles` (T-211,
Migration 179), die für jedes von vielen Objekten gibt, was `object_role` für es allein gibt, in einem Durchgang: die
Gruppen und Einstellungen des Kontos einmal, den Weg nach oben aller Objekte auf einmal und über diese Wege die Regeln von
`object_decide` für alle sieben Aktionen. Ein Objekt, auf dessen Weg ein Freigabelink liegt, den der Betrachter geöffnet
hat, überlässt sie `object_role`, weil ein Link nur leiht, was sein Ersteller an diesem Objekt hat. Sie läuft mit den
Rechten der Rolle des Pools, wie `object_role`. An einem großen erzeugten Baum mit verschachtelten Gruppen und Regeln auf
Pfaden sind die Rollen so nicht mehr das, worauf der Baum wartet (`TestMeasureTheTreeOfALargeGeneratedTree`, Build-Tag
`measure`). `TestTheRolesInOnePassAreThoseOneByOne` hält `object_roles` an `object_role`, über einen erzeugten Baum mit
jedem Weg, auf dem `object_decide` entscheidet, für jede Art Konto und jede Art zu fragen (eine Person, ein Agent, eine
Person bei der Prüfung); ein einzelnes Objekt fragt weiter `object_role`, die die auf `object_decide` gebaute bleibt.
`TestTheTreeIsTheWalkObjectByObject` hält
den Baum an den Gang von Objekt zu Objekt, für einen Administrator, mit Archiv, einen Leser mit Regeln auf Pfaden, einen
Agenten und jemanden eines anderen Mandanten; `TestTheTreeOfALargeImportTakesFewQueries` schreibt die Zeit ins Protokoll
und schlägt fehl, wenn die Zahl der Abfragen mit dem Baum wächst.

Wer ein Objekt liest (`object_readers`: die Leser, die ein Agent genannt bekommt, was ein Lesen eines Agenten behält, und
die Prüfungen von Verschiebungen und Kopien durch Agenten), wird für jedes Konto in einer Abfrage nach denselben Regeln
entschieden, nicht indem `object_decide` einmal je Konto gefragt wird (B-14): bei 2000 Konten 3 ms statt 0,5 s je Objekt,
bei 10 000 Konten 9 ms statt 2,3 s. Zwei Tests halten beide an dieselbe Antwort, für jedes Konto und Objekt zufällig
gebauter Bäume und in den Ecken, die solche Bäume selten erreichen; nichts wird zwischengespeichert, keine Änderung der
Rechte kann also auf eine alte Antwort treffen. Die Prüfungen der Agenten vergleichen zwei solche Listen über eine
Mengendifferenz (`readers_within`, Migration 057), nicht mit `<@`, das jeden Eintrag der einen mit den Einträgen der
anderen vergleicht: Die Kopie eines Agenten von 20 Seiten mit eigenen Einträgen brauchte bei 10 000 Konten 9,4 s und
braucht 0,4 bis 0,8 s (T-71).

Der Suchindex hält, wer einen Datensatz lesen darf, als Stufen (`object_access`, Version 6 der Suchquelle): den Besitzer,
der ihn immer findet, dann, vom Datensatz nach oben, jedes Objekt mit Einträgen auf read und die dort erlaubten und
verbotenen Tokens (`all` für den Mandanten, `account:<id>`, `group:<id>` für eine Gruppe mit ihren Untergruppen,
`direct:<id>` für ihre direkten Mitglieder), und ob ihn kein Agent finden darf. Meilisearch und OpenSearch filtern nach
derselben Regel: Die erste Stufe, die ein Token des Lesers nennt, entscheidet, Verbot vor Erlaubnis. Stufen, die nie
entscheiden können, werden weggelassen; ein Datensatz mit mehr als sechs verbleibenden Stufen wird nur von seinem
Besitzer gefunden. Jeder Treffer wird noch einmal gegen `object_may` geprüft, bevor er sich zeigt, ein Verbot gilt also
sofort, auch während der Index nachzieht. Eine Änderung der Einträge, der Vererbung oder des Besitzers reiht das Objekt
und alles darunter ein. Der Pfad eines Datensatzes nennt nur die Ebenen darüber, die jeder seiner Leser sieht, im
Zweifel streng beurteilt (eine Ebene, die jemandem verbietet, ist immer „…“).

Die Tabellen `groups`, `group_members`, `group_groups`, `group_admins`, `agent_limits`, `grants`, `share_links`,
`share_link_users`, `share_link_passes`, `audit_log` und `log_settings` tragen ihren Mandanten unter Sicherheit auf
Zeilenebene wie alle anderen ([tenants.md](tenants.de.md)). Eine Zeile von `grants` ist eine Aktion eines Inhabers
(`kind`, `who`) mit `value` allow oder deny und `subgroups`. Die Spalte `objects.inherit` sagt, ob ein Objekt etwas von
oben nimmt.

## API

```text
GET    /api/objects/<id>/rights              owner, own entries, inherited entries, denies on Agents above, the viewer's role
                                             and actions; each holder with its "role" (preset or "custom"), "actions" and
                                             "subgroups"; "history": whether the viewer may give the old versions along
                                             (T-51)
PUT    /api/objects/<id>/grants              {"kind": "person|group|tenant", "who": "<id>", "role": "read|comment|edit|members|manage|"}
PUT    /api/objects/<id>/grants              {"kind": "person|group|tenant|agents", "who": "<id>",
                                              "actions": {"read": "allow", "write": "deny"}, "subgroups": true}
                                             both: "history": true|false gives the history along now and keeps the choice
                                             for whoever reads through the entry later (T-67); null takes a kept choice
                                             back (T-91); left out, the kept choice stays. The entry of the tenant shows
                                             it as "history" (absent: none kept), the rights as "laterReaders" what the
                                             tenant sets, for who manages
PUT    /api/objects/<id>/inherit             {"inherit": false}   break; true restores
PUT    /api/objects/<id>/owner               {"to": "<account id>"}   owner or administrator, in a browser session
PUT    /api/objects/<id>/archive             {"archived": true|false}   a space: owner or administrator, session (above)
POST   /api/objects/<id>/access              {"access": "edit|comment|read|"}   the level for the whole tenant (ADR-20)
GET    /api/people                           accounts and groups to grant roles to
GET    /api/groups                           administrators: all; everyone else: their own and those they manage
GET    /api/groups/<id>                      the group, its persons, groups inside it, groups it is in, its admins
POST   /api/groups                           {"name", "description", "parent"}   administrators; group admins inside theirs
PATCH  /api/groups/<id>                      {"name", "description"}   administrators and group admins, local groups
DELETE /api/groups/<id>                      archives a local group (B-3): administrators and the admins of a group it is
                                             inside, while every group inside it is archived; 409 otherwise
POST   /api/groups/<id>/restore              brings an archived group back, the same people
DELETE /api/trash/<id>                       {"confirm": "<its name>"}   deletes for good: owner or administrator, session
DELETE /api/trash                            {"confirm": "Trash"}   empties what the person may delete for good
GET    /api/groups/<id>/members              administrators, members and group admins
PUT    /api/groups/<id>/members/<account>    {"member": true, "history": false}   administrators and group admins, local groups
PUT    /api/groups/<id>/groups/<group>       {"member": true, "history": false}   a group inside a local group; a cycle answers 409
PUT    /api/groups/<id>/admins/<account>     {"admin": true}    administrators and group admins
```

Eine leere Rolle oder keine Aktion nimmt jeden Eintrag dieses Inhabers zurück; eine in "actions" ausgelassene Aktion
erbt. Eine Voreinstellung schreibt Erlaubnis-Einträge ihrer Aktionen und nichts sonst. Die Stufe aus ADR-20 (`/access`)
bleibt für die Einstellungen des Arbeitsbereichs: Eine engere Stufe als die darüber unterbricht die Vererbung und gewährt
dem Mandanten diese Stufe; eine leere nimmt die Gewährung des Mandanten zurück und stellt die Vererbung wieder her. Ganz
oben, wo nichts darüber ist, überlässt eine leere die Sammlung ihrem Besitzer und wer eine eigene Rolle hat („Niemand“ in
ihrer Übersicht, 2026-11-19; vorher bedeutete sie edit).

## Freigabelinks

Wer ein Objekt verwaltet, legt Links darauf an ([ADR-29](../../backlog/ADR-29-roles-on-groups-and-persons.md)), nie auf
etwas Privates. Die Adresse `/s/<token>` trägt 32 zufällige Bytes; die Datenbank behält nur ihren SHA-256, die Adresse
wird also einmal gezeigt, beim Anlegen des Links. Ein Link hat wahlweise ein Ablaufdatum und ein Passwort (Argon2id, mit
der Grenze gegen Raten der Anmeldung; ein Browser, der es gab, bekommt ein Cookie nur für diesen Link, für einen Tag).
Ein abgelaufener, widerrufener, auf etwas im Papierkorb liegender Link oder einer, dessen Erstellerin ihr Objekt nicht
mehr verwaltet, antwortet wie einer, den es nie gab, und verleiht niemandem eine Rolle. Das Protokoll nennt `/s/…` ohne
das Token. Ein Link zum Kommentieren oder Bearbeiten wird hinter dem Gate genommen, unter `/link/<token>`
([sign-in.md](sign-in.de.md)).

| Art | Für | Was er tut |
|---|---|---|
| **read** | alle mit dem Link | eine Seite **eingefroren**; eine Datei oder ein Ordner der Dateien mit allem darunter, wie es jetzt ist, und nur, was die Erstellerin des Links jetzt sieht, für jeden Ordner und jede Datei geprüft |
| **upload** | alle mit dem Link | in einen Ordner der Dateien: Jede Datei kommt unter einem Namen an, den dort beim Anlegen nichts hat, als Datei dessen, wer den Link angelegt hat, nie als Version von etwas Vorhandenem; wer besucht, sieht nichts vom Ordner |
| **comment**, **edit** | Konten des Mandanten | wer den Link angemeldet öffnet, hat diese Rolle am Objekt und darunter, solange der Link lebt und nur, wo seine Erstellerin jede Aktion noch hat, am angefragten Objekt selbst (ein Verbot für die Erstellerin auf einer Seite darunter gilt auch für den Link, B-6); ohne Konto fordert der Link zur Anmeldung auf |

- **Eingefroren:** Eine Seite wird beim Anlegen des Links gezeichnet, wie ihre Erstellerin sie dann sieht, und der Link
  zeigt genau das, bis ein Verwalter ihn erneuert. Jede Seite, die sie einbettet, direkt oder über das Eingebettete, wird
  aufgelistet (`/shareables`) und zeigt sich nur, wenn sie freigegeben wurde; der Rest sagt „Nicht geteilt“. Eine
  Sammlung oder ein Ordner der Dokumente bekommt keinen Link zum Lesen.
- **Aufgelistet und widerrufen:** `/api/links` listet die Links mit Erstellerin, Zeitpunkt, Gültigkeit und wie viele
  Konten sie geöffnet haben; Administratoren sehen jeden Link, alle anderen die selbst angelegten und die auf dem, was sie
  verwalten. Wer einen Link angelegt hat, wer sein Objekt verwaltet und Administratoren widerrufen ihn.
- **Anhänge und Links einer eingefrorenen Seite** (2026-11-20): Die in die Seite und in die freigegebenen Seiten
  eingefügten Bilder kommen über die Adresse des Links, `/s/<token>/p/<page>/attachments/<id>`: nur die, die die
  eingefrorene Seite zeigt, und nur, solange die Erstellerin des Links ihre Seite sieht. Ein Link der Seite in den
  Arbeitsbereich (`/o/…` und jede andere Adresse der Anwendung) wird zu reinem Text, markiert „Nicht Teil dieses Links“,
  da, wer den Link hat, dort keinen Weg hinein hat; ein Link auf eine Überschrift der Seite selbst bleibt. Eine in der
  Seite gezeigte Datei von Dateien gehört nicht zu einem Link.

```text
GET    /api/objects/<id>/shareables          the pages a page embeds, to release one by one
POST   /api/objects/<id>/links               {"mode", "expires": "2026-12-31", "password", "released": ["<id>"], "history": true|false}
                                             → the link with its address; "history" is kept for whoever takes it (T-67)
GET    /api/links[?object=<id>]              the links the viewer may see
POST   /api/links/<id>/renew                 {"released": [...]}   freeze the page again
PUT    /api/links/<id>/history               {"history": true|false|null}   what the link keeps for whoever takes it
                                             later (T-91); a link shows it as "history", absent for none
DELETE /api/links/<id>                       revoke
GET    /s/<token>                            the link; POST /s/<token>/password, GET /s/<token>/f/<file>, POST /s/<token>/upload
GET    /s/<token>/p/<page>/attachments/<id>  an attachment the frozen page shows
```

## Export und Import

Der Export enthält, was die exportierende Person lesen darf, ein Verbot eingeschlossen, und schreibt die Voreinstellung
des Mandanten auf einem Objekt als `access` (`none` bei einer geteilten Sammlung ganz oben, die dem Mandanten nichts
gewährt, bei den Dokumenten und seit B-11 auch bei den Dateien: vorher kam eine Sammlung von Dateien, die niemand geteilt
hat, für den ganzen Mandanten offen zurück) und `inherit: false`, wo ein Objekt die Vererbung unterbricht. ~~Einträge von
Personen und Gruppen, Einträge des Mandanten, die keine Voreinstellung sind (custom), und Verbote werden noch nicht
geschrieben~~ (bis 2026-11-24): Jeder andere Eintrag geht als `rights` hinaus (T-15, [export.md](export.de.md)),
Personen nach Anmeldename und Gruppen nach Name, da IDs sich zwischen Instanzen unterscheiden; die Einträge des
Mandanten, die keine Voreinstellung sind, und die Verbote für Agents ebenfalls. Ein Import gibt dem Mandanten, was
`access` sagt (edit ganz oben bei einem vor ADR-29 gemachten Export), und jeden Eintrag dem Inhaber dieses Namens hier;
ein Eintrag, dessen Inhaber nicht hier ist, bleibt draußen und wird genannt, niemand bekommt also mehr, als der Export
sagt. Eine Gruppe wird wie überall nach ihrem Namen gefunden: die lokale, sonst die übernommene.

## Aus ADR-20

Migration 022 verwandelt jede Stufe für alle anderen in Gewährungen: Eine Stufe ganz oben oder eine weitere als die
darüber wird eine Gewährung an den Mandanten; eine engere unterbricht die Vererbung und gewährt dem Mandanten diese
Stufe. Der Ordner des Mandanten in Dateien gewährt dem Mandanten read und seiner Gruppe der Schreiber edit. Migration 025
ergänzt, was 022 ausließ: Die Schreiber behalten edit in den Ordnern darunter, deren Vererbung eine engere Stufe
unterbrach, wie unter ADR-20. Niemand sieht mehr oder weniger als zuvor, außer dass der Besitzer eines Objekts nun
verwaltet, was darunter liegt.

## Aus ADR-29

Migration 030 verwandelt jede Gewährung einer Rolle in Erlaubnis-Einträge ihrer Voreinstellung, mit wer sie wann gewährt
hat; ein Objekt, das die Vererbung unterbrach, unterbricht sie weiter, und Gruppen und ihre Mitglieder bleiben. Niemand
hat mehr oder weniger als zuvor. Sie legt außerdem die Tabellen der verschachtelten Gruppen, der Gruppen-Admins und der
Grenzen der Agenten an, und die Suchquelle geht auf Version 6, sodass jeder Index einmal neu gefüllt wird.
