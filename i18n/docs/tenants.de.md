# Mandanten

<p><a href="../../docs/tenants.md">English</a> · <b>Deutsch</b></p>

UnderDoc läuft für eine Person, für eine kleine Firma oder für einen Hoster, der es vielen Kunden in einer Instanz
anbietet ([ADR-23](../../backlog/ADR-23-tenants-and-sign-in.md)). Jede Tabelle trägt ihren Mandanten, und PostgreSQL hält
die Mandanten durch zeilenweise Sicherheit (Row-Level Security) auseinander.

## Zwei Betriebsarten

| `UNDERDOC_TENANTS` | Was es bedeutet |
|---|---|
| `one` (Vorgabe) | Ein Mandant, namens Main. Von Mandanten ist nichts zu sehen, jeder Hostname führt zu ihm. |
| `many` | Jeder Mandant wird über den Hostnamen der Anfrage gefunden, und das Gate nennt ihn (unten). Braucht die Datenbank und den signierten Modus des Gates (Vorgabe) oder den Header-Modus, nicht den Token-Modus. |

## Der Mandant kommt vom Gate

Alle melden sich über das Gate an ([ADR-32](../../backlog/ADR-32-sign-in-only-through-the-gate.md)), und das Gate hat
eigene Mandanten (ADR-20 von TinySesam): eine Kontendatenbank je Mandant, gewählt über den Hostnamen. Eine Person eines
Mandanten ist also keine Person eines anderen, und dieselbe dauerhafte ID (`Remote-Id`) bezeichnet in zwei Mandanten zwei
verschiedene Menschen. Sein Proxy gibt den Mandanten der Anfrage als `Remote-Tenant` weiter (T-45).

- UnderDoc findet den Mandanten über den Hostnamen, wie unten, und der Go-Client des Gates lässt die Anfrage nur durch, wo
  `Remote-Tenant` genau diesen Mandanten für genau diesen Host nennt (exakt verglichen, ein Wert). Eine Anfrage ohne ihn,
  mit einem anderen Mandanten oder mit einem Mandanten für einen anderen Host wird abgelehnt (403), durch jede Tür: das
  Web, seine API, die Suche, den Export, MCP. Ein Mandant, den das Gate für einen Host nennt, den UnderDoc nicht kennt,
  ist kein Mandant: Nichts antwortet (404), und keiner wird angelegt.
- Eine Person wird nur innerhalb des Mandanten an die dauerhafte ID gebunden (ADR-35): Konten, ihre Gruppen und was sie
  lesen, gehören dem Mandanten. Dieselbe ID in einem anderen Mandanten ist also ein anderes Konto, mit nichts vom ersten.
- Die Mandanten von UnderDoc und vom Gate sind über die ID dieselben: `acme` hier ist `acme` im Gate, und der Mandant
  `hoster` hier ist der Mandant des Gates für seinen Hoster-Host (`tenants.hoster_host`). Lege einen Mandanten in beiden
  an; wen das Gate nicht kennt, lässt niemanden herein, und wen UnderDoc nicht kennt, beantwortet nichts.
- Der Proxy gibt den ursprünglichen `Host` weiter und entfernt `Remote-Tenant` auf jedem Pfad (die Vorlagen des Gates und
  [`deploy/gate/Caddyfile`](../../deploy/gate/Caddyfile) tun das).
- Was das Gate nur in einem seiner Mandanten tut, bleibt vorerst außen vor, und der Start lehnt es ab: die Konto-API und
  die Freigaben (ein Schlüssel wirkt in einem Mandanten des Gates), Dienstkonten, die über ihre dauerhaften IDs erlaubt
  werden (`UNDERDOC_SERVICE_ACCOUNTS`: Eine ID nennt ein Konto nur eines Mandanten), und das Gate-Token (der Client prüft
  es je Host gegen Aussteller und Zielgruppe).
- Freigabelinks tragen keinen Mandanten des Gates: Sie sind offen und gehören dem Mandanten ihres Hosts.
- Samba geht nicht durch das Gate: Jeder Mandant hat einen eigenen Begleiter (`UNDERDOC_SAMBA=tenant=socket`,
  [samba.de.md](samba.de.md)), der nur das Verzeichnis dieses Mandanten erreicht, und seine App-Passwörter werden im Web
  dieses Mandanten angelegt, durch das Gate wie oben.

### Mit dem eingebauten Gate

Das eingebaute Gate ([sign-in.de.md](sign-in.de.md#das-eingebaute-gate)) trägt viele Mandanten, mit drei Ergänzungen:

- **Die Mandanten des Gates**: die Tabelle `[tenants]` der Vorlage von TinySesam für Mandanten (ihr
  `deploy/quickstart/tenants.toml`) am Ende von `deploy/gate/tinysesam.toml`, und jeden Mandanten über seine Hoster-API
  anlegen, mit einem eigenen Anmelde-Host zuerst und dem UnderDoc-Host dieses Mandanten danach, zum Beispiel
  `["acme.auth.example.com", "acme.wiki.example.com"]` (OPERATIONS.md von TinySesam, „Managing tenants“).
- **Die Sites von Caddy**: `TS_AUTH_HOST` und `TS_APP_HOST` des Dienstes `caddy` nennen mehr als eine Site, Caddy liest
  sie als Site-Adressen, zum Beispiel
  `TS_AUTH_HOST="auth.example.com, https://hoster.example.com, https://*.auth.example.com"` und
  `TS_APP_HOST="wiki.example.com, https://*.wiki.example.com"`. Setze sie in der Umgebung des Dienstes `caddy`, nicht in
  `.env`: Dort nimmt das Gate `TS_APP_HOST` als einen Host. Ein Platzhalter braucht `TS_TLS=dns` oder `internal`; sonst
  führe die Hosts einzeln auf. In einer Datei neben `compose.yml`, gestartet mit `-f compose.yml -f tenants.yml`:

  ```yaml
  services:
    caddy:
      environment:
        # each a list of site addresses for the Caddyfile: the gate's own host first, then the hoster and the tenants
        TS_AUTH_HOST: "auth.example.com, https://hoster.example.com, https://*.auth.example.com"
        TS_APP_HOST: "wiki.example.com, https://*.wiki.example.com"
    underdoc:
      environment:
        UNDERDOC_TENANTS: many
        UNDERDOC_TENANT_DOMAIN: wiki.example.com
        # signed mode (sign-in.md#signed-mode): each tenant's identity token comes from its sign-in host, the audience
        # is each host
        UNDERDOC_GATE_TENANT_ISSUER: "https://{tenant}.auth.example.com"
        UNDERDOC_GATE_HOSTER_ISSUER: https://hoster.example.com
        UNDERDOC_GATE_AUDIENCE: ""
  ```
- **UnderDoc**: `UNDERDOC_TENANTS=many`, `UNDERDOC_TENANT_DOMAIN=wiki.example.com`, im signierten Modus
  `UNDERDOC_GATE_TENANT_ISSUER` mit `{tenant}` an der Stelle, wo der Anmelde-Host des Mandanten seine ID hat (der
  Aussteller von main bleibt `UNDERDOC_GATE_ISSUER`), und jeden Mandanten auch hier anlegen
  (`underdoc tenant add acme "Acme"`). Konto-API, Freigaben und Dienstschlüssel des Gates bleiben aus, wie oben. Im
  signierten Modus prüft UnderDoc jeden Host mit eigenem Aussteller, eigener Zielgruppe und eigenem `ts_tenant`, aber alle
  Hosts teilen sich einen Zwischenspeicher für den Schlüsselsatz des Gates (`UNDERDOC_GATE_JWKS_URL`, für jeden Mandanten
  derselbe, T-159): Viele Mandanten holen ihn etwa einmal je Frischefenster, nicht einmal je Mandant. Ein Host, der auf
  eine Kennung (kid) trifft, die er mit dem neuesten Satz nicht kennt, fragt das Gate selbst, sodass ein vom Gate neu
  eingeführter Schlüssel beim nächsten Abruf zählt, den der Client erlaubt, höchstens etwa zehn Sekunden später; ein
  gescheiterter Abruf wird nie mit dem alten Satz beantwortet. Die Frische eines Hosts endet mit der des
  Zwischenspeichers, aber nie in weniger als den 60 Sekunden des Clients: Ein Schlüssel, den das Gate fallen lässt, kann
  bis zu eine Minute länger zählen als bei einem Mandanten.

`scripts/check-gate.sh` misst genau das, nach dem Stapel mit einem Mandanten, mit frischen Volumes (T-116): zwei Mandanten
des Gates, acme und globex, je mit einer Person, beide mit derselben dauerhaften ID. Jede arbeitet im eigenen
Arbeitsbereich durch jede Tür (der Start mit seinen Orten, eine Seite, die Suche, die Personen, der Export, `/o/`, MCP)
und findet nichts vom anderen. Sitzung, Automationsschlüssel und Passwort des einen erreichen UnderDoc auf den Hosts des
anderen nie: Das Gate schickt sie zur Anmeldung dieses Mandanten. Zwei weitere Hosts sind absichtliche Fehler:
`crossed.wiki.example.com` ist im Gate ein Host von acme und in UnderDoc der Mandant crossed, und dort lehnt UnderDoc die
Person von acme an jeder Tür ab (403), auch mit einem `Remote-Tenant`, das der Browser sendet;
`stray.wiki.example.com` ist im Gate ein Host von acme, den UnderDoc nicht kennt (404 von UnderDoc), und
`nobody.wiki.example.com` einer, den keiner kennt (404 vom Gate).

Der Proxy entfernt ein `Remote-Tenant`, das der Browser sendet, und setzt das des Gates an seine Stelle; die Prüfung
zeigt, dass das des Browsers nie entscheidet (ein Proxy, der beides vergisst, lässt die Person von acme in crossed, und
die Prüfung wird rot). Das Entfernen allein sieht sie durch UnderDoc nicht, denn der Wert des Gates ersetzt den des
Browsers auf jedem geschützten Pfad, und die offenen Pfade lesen keine Person.

### Hostnamen

Bei vielen Mandanten führt `acme.<UNDERDOC_TENANT_DOMAIN>` zum Mandanten `acme`, und ein Mandant darf daneben eigene
Domains haben. TLS für alle ist Aufgabe des vorgelagerten Proxys, der den Header `Host` unverändert weitergibt. Pfade
dienen nie dazu, Mandanten auseinanderzuhalten, denn Mandanten auf einem Host würden Cookies und die
Content-Security-Policy teilen.

- Ein unbekannter Hostname, die nackte Domain und ein archivierter Mandant antworten „Nothing here“ (404).
- Ein gesperrter Mandant antwortet „Locked“ (403) und behält alles.
- Der Mandant `hoster` ist den Hoster-Administratoren vorbehalten und nie ein Arbeitsbereich.
- Die Mandanten-ID `main` ist ebenfalls vorbehalten: Sie ist der eigene Mandant der Instanz, `main.<UNDERDOC_TENANT_DOMAIN>`
  führt also zu Main, mit der Ordnerquelle. Keine der beiden IDs kann ein neuer Mandant bekommen
  (`underdoc tenant add main …` und die Hoster-Seite lehnen sie ab). Im Gate ist `main` der Mandant des Hosts seiner
  `base_url` und `hoster` der seines `hoster_host`; auch ein Mandant des Gates nimmt nie eine der beiden IDs.
- Die Ordnerquelle (`UNDERDOC_DIR`) gehört der Instanz, also zeigt nur Main sie.

```bash
underdoc tenant add acme "Acme Ltd"                       # a new, empty tenant at acme.<domain>
underdoc export --tenant acme ./acme-backup                # everything of one tenant
underdoc import --tenant acme --owner anna ./dir "Team"    # into one tenant; without --tenant, Main
```

## Die Hoster-Verwaltung

Bei vielen Mandanten nennt `UNDERDOC_HOSTER_HOST` einen eigenen Host für den Hoster. Seine Administratoren kommen durch das
Gate als Konten des vorbehaltenen Mandanten `hoster` mit der Rolle der App auf diesem Host: die Hoster-Administratoren des
Gates, die das Gate für seinen Hoster-Host mit `Remote-Tenant: hoster` nennt. Auf diesem Host führt `/hoster` die Mandanten
mit ihrem Verbrauch auf, und nichts eines Arbeitsbereichs antwortet dort.

- **Mandanten anlegen**: ID (die Subdomain) und Name. Seine Administratoren sind die, denen das Gate auf seinem Host die
  Rolle der App gibt; es gibt keine Einladung.
- **Umbenennen** gibt ihm einen anderen Namen; die ID und damit die Subdomain bleiben.
- **Sperren** lässt niemanden des Mandanten herein; nichts geht verloren. **Archivieren** ist das Löschen des Hosters: Der
  Mandant ist von jedem Host verschwunden, seine Daten bleiben, und **Wiederherstellen** holt ihn ganz zurück.
- **Endgültig löschen**, nur bei einem Mandanten, der seit mindestens 30 Tagen archiviert ist (die kürzeste Aufbewahrung
  der Klasse audit, nach der Uhr der Datenbank, B-31), und nur mit eingetippter ID: Jede seiner Zeilen in jeder
  Tabelle, seine Adressen, seine Dateien im Inhaltsspeicher und sein Suchindex gehen, in einer Transaktion, die als dieser
  Mandant arbeitet, sodass die zeilenweise Sicherheit jeden anderen außer Reichweite hält. Jede Tabelle verweist auf
  `tenants`, also würde eine übrig gebliebene Zeile das Löschen stoppen, statt zu bleiben. Danach ist die ID wieder frei.
  Main und der Hoster-Mandant lassen sich nicht löschen.
- **Grenzen**: höchstens Benutzer und höchstens Speicher (die Bytes der aktuellen Blöcke seiner Seiten, dazu seine Dateien
  mit allen Versionen, Anhänge und laufende Uploads, die Web-Werkzeuge mit den Versionen, die sie behalten, und was
  Agenten an geprüften Orten vorschlagen; Versionen von Blöcken zählen nicht). Über der Grenze kommt kein neues Konto
  hinein, über das Gate oder auf der Kommandozeile angelegt, während die vorhandenen weiter anmelden; und kein Block, keine
  Kopie, kein Import, keine Vorlage und kein Upload vergrößert den Speicher, während Verkleinern immer geht. Die
  Kontingente der Dateien ([docs/files.md](../../docs/files.md)) gelten daneben. Der Speicher ist ein Zähler je Mandant,
  den Trigger führen (`tenant_storage`, Migration 021, Web-Werkzeuge 110, Vorschläge 088), auf welchem Weg auch immer ein
  Block, eine Dateiversion, ein Anhang, ein Upload, eine Version eines Werkzeugs oder ein Vorschlag kommt oder geht; eine
  Prüfung liest eine Zeile, und ein Schreibvorgang hält die Zeile seines Mandanten, bis er abschließt, sodass nicht zwei
  Schreibvorgänge, die jeder für sich passen, zusammen die Grenze überschreiten.
- Liste und Seite eines Mandanten zeigen verbraucht / Grenze mit einem Balken, ⚠ ab neun Zehnteln und ✗, wenn voll.
- **Module**, die er nutzen darf, aus denen, die die Instanz erlaubt ([docs/modules.md](../../docs/modules.md)).
- **Eigene Domains** neben der Subdomain.
- Der Hoster sieht Namen, Zustände und Zahlen, nie Inhalte. Seine Konten gehören dem Mandanten `hoster`, den die
  zeilenweise Sicherheit vor jedem anderen abschirmt.

## Wie die Trennung funktioniert

- Jede Tabelle außer `tenants`, `tenant_hosts` und `schema_migrations` hat eine Spalte `tenant`. Ihre Vorgabe ist die
  Einstellung `underdoc.tenant`, sodass ein Einfügen keinen anderen Mandanten nennen kann, und eine Richtlinie für Lesen
  und Schreiben erlaubt nur Zeilen dieser Einstellung: `tenant = current_setting('underdoc.tenant', true)`. Die
  zeilenweise Sicherheit ist an und erzwungen, gilt also auch für den Eigentümer der Tabellen.
- Jede Verbindung, die die Anwendung aus ihrem Pool nimmt, wird auf den Mandanten der Anfrage gesetzt, die sie bedient,
  und außerhalb einer Anfrage auf keinen. Eine Abfrage ohne Mandanten sieht nichts und schreibt nichts.
- Schlüssel und Verweise tragen den Mandanten: Eine Objekt-ID ist innerhalb ihres Mandanten eindeutig, ein Import
  kollidiert nie mit einem anderen Mandanten, und keine Zeile kann auf eine Zeile eines anderen zeigen.
- Aufgaben wie das Leeren des Papierkorbs laufen einmal je Mandant, jede als dieser Mandant.

**Die Datenbankrollen** (T-157, [ADR-46](../../backlog/ADR-46-the-pool-logs-in-as-a-role-of-its-own.md)). Der Pool
meldet sich als eigene Rolle an (`UNDERDOC_DATABASE_URL`), der nichts gehört und die in keiner Rolle Mitglied ist; der
Eigentümer der Tabellen oder ein Superuser (`UNDERDOC_MIGRATE_DATABASE_URL`) migriert das Schema und gibt dieser Rolle
bei jedem Start Lesen und Schreiben. UnderDoc startet nicht, wenn die Rolle des Pools Superuser ist, `BYPASSRLS` hat,
etwas vom Schema besitzt oder Mitglied einer Rolle ist; so gilt die zeilenweise Sicherheit für sie, und nichts in einer
Sitzung (`RESET ROLE`, `SET ROLE`, `set_config('role', …)`, `SET row_security = off`) hebt sie auf. Die Einrichtung
steht in [secrets.md](../../docs/secrets.md#two-roles-of-the-database). Der Pool setzt `underdoc.tenant` für jede
Anfrage selbst: Die Regeln halten gegen eine Abfrage, die ihren Mandanten vergisst, und alle Abfragen nehmen Werte als
Parameter.

**Migrationen, die Zeilen ändern**, laufen als Eigentümer der Tabellen unter `FORCE ROW LEVEL SECURITY`. Eine solche
Migration schaltet `FORCE` für ihre Tabelle in der eigenen Transaktion aus und wieder ein.

## Der Wächter

`TestEveryTableKeepsTenantsApart` in `internal/db` liest das Schema und schlägt bei jeder Tabelle fehl, auch einer später
hinzugefügten, der etwas davon fehlt:

- eine Spalte `tenant`, die nicht leer sein darf und sich aus der Einstellung füllt,
- zeilenweise Sicherheit, eingeschaltet und erzwungen,
- erlaubende Richtlinien, die alle für jeden Befehl beim Mandanten bleiben, beim Lesen und Schreiben,
- ein Primärschlüssel, der mit dem Mandanten beginnt,
- der Mandant auf beiden Seiten jedes Verweises auf eine andere Tabelle der Mandanten.

`TestNoTableShowsAnotherTenant` füllt einen Mandanten und liest jede Tabelle als ein anderer und als keiner. Der
Trennungstest durch jede Tür des Webs, `TestTenantsSeeNothingOfEachOther` in `internal/web`, arbeitet in zwei Mandanten
als dieselbe Person und prüft Baum, Seiten, Suche, Einbettungen, Links, Kommentare, Verwendungen, Versionen, Papierkorb,
Export und jede Änderung: Nichts eines Mandanten erreicht den anderen.

Die Tabellen der Zeiterfassung (`time_…`, die Migrationen von EightPerDay, [docs/time-tracking.md](../../docs/time-tracking.md))
unterliegen denselben Regeln: Der Wächter schlägt fehl, wenn er weniger als sechs davon findet, und ihr Zugriffsprotokoll
lässt einen endgültig gelöschten Mandanten seine Zeilen mitnehmen (`underdoc.tenant_erase`).

Eine neue Tabelle übernimmt das Muster von `internal/db/migrations/013_tenants.sql`: die Spalte, die Vorgabe, die zwei
`ALTER TABLE … ROW LEVEL SECURITY` und die Richtlinie `tenant_only`.

Sequenzen werden geteilt: Eine Kommentarnummer oder Versionsnummer verrät nichts außer, dass irgendein Mandant etwas
angelegt hat.
