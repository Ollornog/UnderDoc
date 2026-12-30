# Quellen fremder Systeme

<p><a href="../../docs/connectors.md">English</a> · <b>Deutsch</b></p>

UnderDoc erreicht fremde Systeme, etwa ein CRM, ein Ticketsystem oder ein Postfach, als **Quellen** (Modul **Quellen**,
[T-31](../../backlog/T-31-connectors-to-outside-systems-through-an-extension.md), [ADR-34](../../backlog/ADR-34-underdoc-as-an-mcp-server-for-its-documents-and-ot.md)).
Suchen und Lesen gehen für jede Quelle denselben Weg, mit einer einzigen Rechteprüfung. Eine Art von Konnektor kann
Aktionen mitbringen, die in ihrem System etwas ändern, und die Spalten `<system>:<feld>` von Datenseiten lesen seine
Felder ([data-pages.md](../../docs/data-pages.md)). Agenten nutzen dasselbe über MCP ([mcp.de.md](mcp.de.md)).

Das Modul ist standardmäßig aus. Wer die Instanz betreibt, erlaubt es (`UNDERDOC_MODULES=…,sources`), und die
Administratoren eines Mandanten schalten es ein ([modules.md](../../docs/modules.md)). Ausgeschaltet bleibt keine Route
und kein Werkzeug, und die eingerichteten Quellen bleiben, wie sie waren. Quellen brauchen den Tresor
(`UNDERDOC_SECRET_KEY`), der ihre Zugangsdaten versiegelt. Ein fremdes System wird nur erreicht, wo es der Betreiber der
Instanz erlaubt: [erlaubte Ziele](#erlaubte-ziele).

## Arten und Quellen

Eine **Art** kennt eine Sorte von System. UnderDoc bringt zwei mit:

| Art | Was | Zugangsdaten |
|---|---|---|
| `records` | Datensätze, als JSON-Liste in die Einstellung geschrieben; kein fremdes System. Zum Ausprobieren von Quellen, für eine kurze Liste von anderswo und für Tests. | keine |
| `remote` | Ein eigener Dienst, der das Protokoll unten über HTTPS spricht: der Weg, einen privaten Konnektor ohne einen Build von UnderDoc anzuschließen. Er erreicht nur [erlaubte Ziele](#erlaubte-ziele). | keine, gemeinsame oder je Person |

Eine **Quelle** ist ein System, das ein Administrator einrichtet, von einer Art, unter einem **Namen**, der das Schema
seiner Adressen ist: Die Quelle `crm` hat Datensätze wie `crm:4711`. Der Name hat 2 bis 31 Kleinbuchstaben, Ziffern und
`-`, beginnt mit einem Buchstaben und ist keines von `underdoc`, `http`, `https`, `mailto`, `file`, `data`,
`javascript`, `blob`, `ftp`, `tel`, `urn`, `about`, `folder`.

| Feld | Bedeutung |
|---|---|
| `kind` | Die Art |
| `title` | Ein Titel, den Menschen sehen |
| `settings` | Die Einstellungen der Art, nach Namen; nur die, die sie nennt (Zugangsdaten sind nie eine Einstellung) |
| `timeout_s` | Wie lange ein Aufruf dauern darf, 1 bis 60 Sekunden, 10 als Vorgabe |
| `credential` | `none`, `shared` (eine für alle, von einem Administrator gegeben) oder `person` (jeder gibt die eigene) |
| `everyone`, `persons`, `groups` | Wer sie nutzen darf: alle des Mandanten, Konten nach ihrer ID, Gruppen nach ihrem Namen (vom Gate oder lokal) |
| `no_agents` | Hält Agenten draußen: Die Quelle ist nur für Menschen im Browser |

## Erlaubte Ziele

Die Administratoren eines Mandanten richten Quellen ein. Was eine Quelle erreichen darf, entscheidet aber der Betreiber
der Instanz, in `UNDERDOC_SOURCE_TARGETS`: eine Liste von Hostnamen, Adressen und Netzen, durch Komma oder Leerzeichen
getrennt. **Ein Eintrag ohne Port lässt Quellen nur die Ports 443 und 80 erreichen.** Jeder andere Port steht im
Eintrag, als `host:port` oder `netz:port`.

```text
UNDERDOC_SOURCE_TARGETS=crm-bridge.example.com, desk.example.com:8443, fd00:1234::/64
```

**Ohne die Liste erreichen Quellen nichts.** Eine Quelle der Art `records` erreicht kein fremdes System und braucht
keine. Das Modell des Moduls KI geht durch dieselbe Liste und denselben Client ([ai.de.md](ai.de.md)): Es hat keinen
eigenen Weg nach draußen.

| Eintrag | Lässt Quellen erreichen |
|---|---|
| Ein Hostname (`desk.example.com`) | Diesen Namen, an den öffentlichen Adressen, zu denen er auflöst, auf 443 und 80 |
| Eine Adresse oder ein Netz (`192.0.2.7`, `fd00:1234::/64`) | Diese Adressen, unter jedem Namen, der zu ihnen auflöst, auf 443 und 80 |
| Mit Port (`desk.example.com:8443`, `192.0.2.7:5000`, `[fd00::7]:5000`, `fd00:1234::/64:8443`) | Dasselbe, nur auf diesem Port; für einen weiteren Port den Eintrag erneut aufführen |

- **Private und Loopback-Adressen brauchen ihr Netz oder ihre Adresse in der Liste.** Ein gelisteter Name, der zu einer
  solchen auflöst, wird ohne das abgelehnt, ebenso Link-Local-Adressen (dort liefern Clouds ihre Metadaten), geteilte,
  Multicast-, Dokumentations- und Benchmark-Bereiche und IPv6 außerhalb des öffentlichen Bereichs, etwa übersetzte
  IPv4-Adressen. Ein Dienst im eigenen Netz steht also mit Netz oder Adresse in der Liste, nicht nur mit Namen.
- **Die Adresse wird beim Verbindungsaufbau geprüft**, nach der Auflösung des Namens: Ein Name, der beim nächsten Mal
  anderswohin auflöst, umgeht die Liste nicht.
- **Keine Umleitung führt nach draußen.** Die Art `remote` folgt keiner; eine eigene Art, die Umleitungen folgt, wird bei
  jeder Verbindung geprüft.
- **Kein Proxy der Umgebung wird genutzt** (`HTTP_PROXY`), denn er würde selbst auflösen und verbinden.
- **Der Port wird wie die Adresse geprüft**, bei jeder Verbindung: Eine Umleitung auf einen anderen Port eines erlaubten
  Hosts wird abgelehnt, solange dieser Port nicht gelistet ist.
- Ein Name steht ohne Schema und ohne `*`, ein internationaler in seiner `xn--`-Form; eine IPv6-Adresse mit Port steht in
  eckigen Klammern. `0.0.0.0/0` und `::/0` öffnen die Ports 443 und 80 von allem, Loopback und die Metadaten einer Cloud
  eingeschlossen.

Eine Quelle, deren Adresse die Liste nicht erreichen lässt, wird beim Einrichten abgelehnt. Eine, die vor einer Änderung
der Liste eingerichtet wurde, bleibt, und ihre Aufrufe scheitern, bis die Liste ihr Ziel wieder nennt.

### Feeds haben eine eigene Liste

Die Feeds des Moduls News holt der Server durch dieselbe Prüfung, mit einer eigenen Liste, `UNDERDOC_FEED_TARGETS`
(ADR-40). Sie nimmt dieselben Einträge und einen weiteren: `public`, jeden Hostnamen an öffentlichen Adressen, der Weg,
um Menschen Feeds aus dem Internet abonnieren zu lassen. Eine private oder Loopback-Adresse braucht weiterhin ihr Netz
oder ihre Adresse in der Liste. `public` erreicht nur die Ports 443 und 80; ein anderer Port braucht einen Eintrag, der
ihn nennt. `public` wird in `UNDERDOC_SOURCE_TARGETS` abgelehnt, und keine der Listen öffnet die andere.

```text
UNDERDOC_FEED_TARGETS=public, 192.0.2.0/24
```

## Rechte

- **Wer eine Quelle nutzen darf**, wird an der Quelle festgelegt. Ein anderer erfährt nichts von ihr: Sie fehlt in jeder
  Liste, und wer sie nennt, bekommt dieselbe Antwort wie bei einer Quelle, die es nicht gibt.
- **Jeder Datensatz zeigt sich nur denen, für die ihn das fremde System nennt.** Eine Art filtert nach der Person, so weit
  ihr System es kann, und gibt für jeden Datensatz das Publikum an (Logins und Gruppen). UnderDoc prüft dieses Publikum
  erneut, bevor etwas hinausgeht, in einer Suche, beim Lesen und bei einem Feld einer Datenseite. Ein Datensatz, den es
  nicht gibt, und einer, den die Person nicht sehen darf, antworten gleich.
- **Bei Zugangsdaten je Person** trägt jeder Aufruf die eigenen der Person, sodass das fremde System zeigt, was es ihr
  zeigt. Bis sie ihre gibt, wartet die Quelle darauf und sagt es.
- **Agenten** nutzen die Quellen, die eine Person nutzen darf, außer eine Quelle hält sie draußen; ihre Aufrufe sind als
  die eines Agenten markiert.

## Zugangsdaten

Zugangsdaten gehen hinein und kommen nie wieder heraus (ADR-7): Der Tresor versiegelt sie unter `connector:<name>`
(gemeinsam) oder `connector:<name>:<Hash des Kontos>` (je Person), jede Antwort sagt nur, ob welche gesetzt sind, und
sie stehen in keinem Protokoll. Nur ein Mensch im Browser gibt sie, nie ein Agent, ein Schlüssel oder ein App-Passwort.
Wird eine Quelle entfernt, gehen alle ihre Zugangsdaten mit.

## Jeder Aufruf wird protokolliert

Jede Suche, jedes Lesen, Feld und jede Aktion ist ein Eintrag im Protokoll (Aktion `source`) als die der Person:
`search crm: 3 hits`, `read crm:4711`, `field crm.status: 12 keys`, `act desk.note` oder
`… failed (did not answer within 10s)`. Was ein scheiternder Konnektor selbst gesagt hat, bleibt drinnen: Eine Antwort
und das Protokoll nennen nur ein Zeitlimit, den Status, den das fremde System geantwortet hat, oder dass die Quelle
nicht richtig eingerichtet ist.

## Im Browser

Nur solange das Modul an ist (T-61):

- **Profil › Verwaltung › Quellen:** Administratoren richten eine Quelle ein (Name, Art, Titel, die Einstellungen der Art,
  Zeitlimit, Weg der Zugangsdaten, wer sie nutzen darf, Agenten draußen), ändern und entfernen sie und geben oder
  entfernen die Zugangsdaten für alle. Eine Quelle sagt nur, ob diese gesetzt sind.
- **Profil › Konto:** die Quellen, die die Person nutzen darf, jede **Bereit** oder **Wartet auf deine Zugangsdaten**, und
  ein Feld für die eigenen Zugangsdaten, wo eine Quelle sie je Person nimmt. Das Feld wird nach dem Absenden geleert; der
  Wert kommt nie zurück.
- **Suche:** Die Ergebnisseite führt die Treffer der Quellen unter denen von UnderDoc auf, unter *Fremde Systeme*, mit
  einer Zeile für eine Quelle, die nicht geantwortet hat; **Öffnen** zeigt den Text eines Datensatzes an Ort und Stelle.

## API

```text
GET    /api/sources                              die Quellen, die der Betrachter nutzen darf (bereit oder wartend auf
                                                 seine Zugangsdaten); Administratoren bekommen auch jede Einrichtung
PUT    /api/sources/<name>                       Administratoren: eine Quelle einrichten oder ändern
DELETE /api/sources/<name>                       Administratoren: sie samt allen Zugangsdaten entfernen
PUT    /api/sources/<name>/secret                Administratoren: {"value": "…"} die gemeinsamen Zugangsdaten; DELETE entfernt sie
PUT    /api/sources/<name>/my-secret             {"value": "…"} die eigenen Zugangsdaten; DELETE entfernt sie
GET    /api/sources/search?q=…[&source=crm]      höchstens 20 Treffer je Quelle und die Quellen, die nicht geantwortet haben
GET    /api/sources/read?uri=crm:4711            ein Datensatz: Titel und Text
POST   /api/sources/<name>/actions/<action>      {"input": {…}} führt eine Aktion der Quelle aus
```

## Das Protokoll von `remote`

Die Einstellung `url` nennt den Dienst, etwa `https://crm-bridge.example.com/underdoc`. UnderDoc schickt JSON per POST an
drei Pfade darunter, mit `Authorization: Bearer <Zugangsdaten>`, wo die Quelle welche hat, folgt keiner Umleitung und
liest höchstens 4 MiB einer Antwort. `person` ist, wer fragt: der Login, die Namen der Gruppen und ob ein Agent fragt.

```text
POST <url>/search  {"query": "pump", "limit": 20, "person": {"login": "anna", "groups": ["Sales"], "agent": false}}
               ->  {"hits": [{"ref": "4711", "title": "…", "excerpt": "…", "logins": [], "groups": ["Sales"]}]}
POST <url>/read    {"ref": "4711", "person": {…}}
               ->  {"ref": "4711", "title": "…", "text": "…", "logins": [], "groups": []}   or 404
POST <url>/field   {"field": "status", "keys": ["4711", "4712"], "person": {…}}
               ->  {"values": [{"value": "open", "logins": [], "groups": []}, {"value": ""}]}
```

`logins` und `groups` sind das Publikum eines Datensatzes; sind sie leer, ist er für alle, die die Quelle nutzen dürfen.
Jede Antwort außer 200 (und 404 beim Lesen) wird nur über ihren Status gemeldet.

## Eine eigene Art

Eine Art ist ein Go-Paket, das sich in seinem `init` mit `connector.Register` anmeldet: eine ID, ihre Einstellungen, die
Wege der Zugangsdaten, die sie nimmt, und `New`, das aus den Einstellungen eine Quelle baut. Sie implementiert `Search`
und `Read`, dazu `Field` für Datenseiten und `Actions` für handelnde Werkzeuge, wo sie diese hat. Sie erreicht ihr System
mit `connector.HTTPClient()`, das nur zu [erlaubten Zielen](#erlaubte-ziele) verbindet, und darf eine Adresse beim
Einrichten mit `connector.CheckTarget` ablehnen; eine Art, die selbst Verbindungen aufbaut, hält die Liste nicht. Ein eigener Build
importiert das Paket neben `internal/connector/builtin` in `cmd/underdoc`; sonst ändert sich nichts. Nur die Quellen, die
ein Mandant eingerichtet hat, werden je Aufruf erzeugt; eine Art, die niemand nutzt, tut nichts.
