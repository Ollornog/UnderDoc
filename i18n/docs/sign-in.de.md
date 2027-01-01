# Anmeldung

<p><a href="../../docs/sign-in.md">English</a> · <b>Deutsch</b></p>

UnderDoc meldet nur über das Gate davor an, TinySesam
([ADR-32](../../backlog/ADR-32-sign-in-only-through-the-gate.md)). Das Gate führt die Wege hinein (Passkeys, Passwörter
mit TOTP, OIDC, LDAP, App-Passwörter, API-Schlüssel, OAuth für Programme), die Sitzungen, die Abmeldung, den
Kontenlebenszyklus und die Freigaben; UnderDoc führt nichts davon und hat keine eigene Anmeldeseite. Wo die Konto-API des
Gates eingerichtet ist, laden Gruppenadministratoren Kollegen ein, geben neue Anmeldelinks und sperren Konten aus UnderDoc
([accounts.de.md](accounts.de.md)). Was eine Person eingerichtet hat, ändert sie auf der Kontoseite des Gates. Das Profil
meldet am Gate ab (`/.tinysesam/logout`).

Vor ADR-32 wählte jeder Mandant seinen Weg hinein ([ADR-23](../../backlog/ADR-23-tenants-and-sign-in.md)): lokale Konten
mit Passkey oder Passwort, OIDC oder das Gate. Migration 032 hat diese Tabellen entfernt; wie Konten von damals
hereinkommen, steht unter [Früher angelegte Konten](#früher-angelegte-konten).

## Das eingebaute Gate

UnderDoc bringt ein eigenes Gate mit (T-39): [`deploy/gate/compose.yml`](../../deploy/gate/compose.yml) lässt den Server
von TinySesam und seinen Caddy vor UnderDoc laufen, mit PostgreSQL, so wie Seafile, Immich oder Paperless ihre Anmeldung
mitbringen. Eine Installation arbeitet für sich, mit lokalen Konten, einem OpenID-Connect-Provider (PocketID, Keycloak,
Entra, …) oder beidem auf einer Anmeldeseite, und die Anmeldung bleibt an einem gehärteten Ort: im Gate, nicht in
UnderDoc.

| Dienst | Was |
|---|---|
| `tinysesam` | Das Gate: das veröffentlichte Abbild `ghcr.io/ollornog/tinysesam` von TinySesam, festgelegt per Tag und Digest, eingerichtet über [`deploy/gate/tinysesam.toml`](../../deploy/gate/tinysesam.toml) (`TINYSESAM_CONFIG`). Etwa 70 MiB, CPU im Leerlauf nahe null |
| `caddy` | Sein Proxy, das veröffentlichte `ghcr.io/ollornog/tinysesam-caddy-gate`, mit [`deploy/gate/Caddyfile`](../../deploy/gate/Caddyfile): fragt das Gate bei jeder Anfrage und gibt die Remote-Header weiter; Freigabelinks (`/s/…`) und die Assets bleiben offen |
| `underdoc` | UnderDoc, aus dem Checkout gebaut (oder ein veröffentlichtes Abbild), nur über Caddy erreichbar und ohne eigenen Port; es glaubt den Headern nur mit dem Identitäts-Token, das das Gate für sie signiert hat ([signierter Modus](#signierter-modus)), und nur von der festen Adresse von Caddy (`UNDERDOC_GATE_PROXIES`), und erreicht PostgreSQL in einem eigenen Netz ohne Weg nach außen |
| `postgres` | PostgreSQL 19 |

```bash
cp deploy/gate/example.env deploy/gate/.env && chmod 600 deploy/gate/.env   # host names, TLS, Caddy's addresses; the secrets below
# replace auth.example.com and wiki.example.com in deploy/gate/tinysesam.toml as well
docker compose -f deploy/gate/compose.yml up -d --build
```

**Die Adressen von Caddy.** Caddy hat in jedem seiner zwei Netze eine feste Adresse (`UNDERDOC_GATE_CADDY_IP`,
`UNDERDOC_EDGE_CADDY_IP`, erforderlich), und Gate und UnderDoc glauben nur dieser einen Adresse (`/32`), nie dem Netz: Das
Gateway eines Docker-Netzes ist der Host, ein Netz würde also jedem Prozess auf dieser Maschine glauben, und UnderDoc
würde von ihm die Header eines Administrators annehmen. `example.env` sagt, welche Adresse man nimmt; die anderen
Container bekommen ihre aus der unteren Hälfte jedes Netzes.

**Geheimnisse** sind Dateien, jeder Ordner unter `deploy/gate/secrets/` nur in seinen Container eingehängt (T-130): das
Client-Geheimnis eines Providers für das Gate (`secrets/gate/`), die Passwörter von PostgreSQL
(`secrets/postgres/password` des Eigentümers, gelesen als `POSTGRES_PASSWORD_FILE`, und `secrets/postgres/app-password`
der Rolle des Pools, auf einer neuen Datenbank angelegt von
[postgres-init/app-role.sql](../../deploy/gate/postgres-init/app-role.sql)) und die beiden Datenbankadressen von UnderDoc
mit diesen Passwörtern ([secrets.md](secrets.de.md#zwei-rollen-der-datenbank)): die des Pools
(`secrets/underdoc/database-url`, `UNDERDOC_DATABASE_URL_FILE`) und die des Eigentümers für die Migrationen
(`secrets/underdoc/migrate-database-url`, `UNDERDOC_MIGRATE_DATABASE_URL_FILE`), der optionale Schlüssel, mit dem UnderDoc
Geheimnisse versiegelt (`secrets/underdoc/secret-key`, `UNDERDOC_SECRET_KEY_FILE`), sein Schlüssel der Konto-API und die
CA. Jede Datei enthält den Wert und sonst nichts, Modus 0600 und lesbar für den Benutzer ihres Containers (PostgreSQL UID
70, UnderDoc UID 65532, das Gate UID 1000). Eines ist noch eine Variable in `.env` (Modus 0600), weil Caddy es nur so
liest: `TS_DNS_API_TOKEN`.

```bash
cd deploy/gate && mkdir -p secrets/postgres secrets/underdoc && pw="$(openssl rand -hex 24)" && app="$(openssl rand -hex 24)"
printf '%s\n' "$pw" > secrets/postgres/password
printf '%s\n' "$app" > secrets/postgres/app-password
printf 'postgres://underdoc:%s@postgres:5432/underdoc?sslmode=disable\n' "$pw" > secrets/underdoc/migrate-database-url
printf 'postgres://underdoc_app:%s@postgres:5432/underdoc?sslmode=disable\n' "$app" > secrets/underdoc/database-url
openssl rand -base64 32 > secrets/underdoc/secret-key      # then UNDERDOC_SECRET_KEY_FILE=/run/underdoc/secret-key in .env
```

**Der erste Administrator.** Das Gate schreibt neben seine Datenbank ein Einmal-Token für sein Panel. Sein Abbild hat
keine Shell:

```bash
docker compose -f deploy/gate/compose.yml exec tinysesam python -c "print(open('/data/gateway.db.claim').read())"
```

Öffne damit `https://<auth host>/auth/claim-admin`. Der Administrator des Gates ist kein Administrator von UnderDoc: Gib im
Panel deinem Konto die Rolle `underdoc-admin` und anderen `underdoc-delegate` oder `underdoc-spaces`
([unten](#das-gate)). Die Rollen stehen in `available_roles` der Datei.

**Lokale Konten** sind die Vorgabe der Datei: Passwort mit TOTP, die Kontoseite, Einladungen per Anmeldelink, keine
Registrierung. Ein Administrator des Gates legt Konten in seinem Panel an; die Gruppenadministratoren von UnderDoc laden
über die Konto-API ein, sobald sie eingeschaltet ist (unten).

**Mit einem Identity-Provider.** Entferne das `#` vor jeder `oidc_`-Zeile der Datei, setze Aussteller und Client-ID des
Providers (seine Redirect-Adresse ist `https://<auth host>/auth/oidc/callback`) und lege das Client-Geheimnis in
`deploy/gate/secrets/gate/oidc-client-secret` (sonst nichts darin, Modus 0600, lesbar für UID 1000 des Gates): Das Gate
liest es als Datei (`oidc_client_secret_file`), nie aus einer Variable. Seine Leute melden sich auf derselben Seite an wie
die lokalen Konten; `oidc_group_role_map` macht aus einer Gruppe des Providers bei jeder Anmeldung eine Rolle der App und
nimmt sie weg, wenn die Gruppe geht. Ordne nie eine Gruppe `underdoc-user` zu: Diese Rolle gehört zu den Einladungen von
UnderDoc, und das Gate lehnt eine Rolle mit zwei Quellen ab. **Nur der Provider**: Setze außerdem
`password_enabled = false` und `totp_enabled = false`.

**Die Konto-API und Freigaben** (Gruppenadministratoren laden ein und sperren, endgültiges Löschen wartet auf eine
Bestätigung, [accounts.de.md](accounts.de.md)): Lege im Panel des Gates das Dienstkonto `svc-underdoc` an und gib ihm
einen Automationsschlüssel; lege den Schlüssel in `deploy/gate/secrets/underdoc/gate-service.key` (sonst nichts darin,
Modus 0600, lesbar für UID 65532), setze die vier Zeilen am Ende von `example.env` in `.env` und starte neu. UnderDoc
erreicht das Gate unter dessen eigener Adresse durch Caddy. Mit `TS_TLS=internal` vertraut es der Wurzel der eigenen CA
von Caddy: Kopiere sie neben den Schlüssel und setze `UNDERDOC_GATE_CA=/run/underdoc/gate-ca.crt`:

```bash
docker compose -f deploy/gate/compose.yml exec caddy cat /data/caddy/pki/authorities/local/root.crt > deploy/gate/secrets/underdoc/gate-ca.crt
```

**Ein Gate vor mehreren Anwendungen** bleibt möglich: Lass `deploy/gate` weg und betreibe UnderDoc hinter jenem Gate wie
[unten](#das-gate); die Einrichtung der App ist der Abschnitt `[apps.underdoc]` derselben Datei.

Die Sitzung bleibt auf dem Host des Gates; der Host von UnderDoc bekommt über einen Code-Austausch (`/.tinysesam/start`,
T-26 von TinySesam) ein eigenes Verbindungs-Cookie, sodass kein Cookie des Gates auf einer übergeordneten Domain liegt.
`scripts/check-gate.sh` (in `scripts/check-services.sh`) startet diese Datei, wie sie ist, mit den veröffentlichten
Abbildern und spielt den Browser durch Caddy über TLS: Die drei Wege der Datei laden, niemand kommt ohne das Gate herein,
welche Header er auch sendet, ein lokales Konto meldet sich mit seinem Passwort an und eine Person eines erfundenen
Providers über diesen, UnderDoc übernimmt Person und Rolle der App allein vom Gate, und Konto-API, Zurücksetzen des
Zugangs und Freigaben antworten an der Adresse des Gates.

## Das Gate

Was durch das Gate kommt, prüft der Go-Client des Gates (TinySesam `clients/go`, festgelegt per Modul-Tag
`clients/go/v0.40.0`). UnderDoc liest nie aus einem Header allein, wer jemand ist, wie er sich angemeldet hat oder welche
Art von Konto er hat.

| Einstellung | Bedeutung | Vorgabe |
|---|---|---|
| `UNDERDOC_GATE_MODE` | `signed`: die Remote-Header, die der Proxy des Gates setzt, nur mit dem Identitäts-Token geglaubt, das das Gate für sie signiert hat ([unten](#signierter-modus), T-117); das eingebaute Gate läuft so. Ohne `UNDERDOC_GATE_ISSUER`, `UNDERDOC_GATE_AUDIENCE` und die Identitätsschlüssel stoppt der Start und nennt sie. `header`: dieselben Header, geglaubt nach der Adresse, von der sie kommen (Forward-Auth oder die Claims eines Gate-Tokens, das der Proxy geprüft hat); nur mit Namen und nur mit `UNDERDOC_GATE_PROXIES`. `token`: UnderDoc prüft das Gate-Token selbst und ignoriert jeden Remote-Header | `signed` |
| `UNDERDOC_GATE_PROXIES` | Header- und signierter Modus: die Adressen oder Netze, von denen der Proxy verbindet, durch Komma getrennt. Eine Anfrage von anderer Adresse wird abgelehnt. Nicht das Docker-Netz des Proxys: Sein Gateway ist der Host, und alles dort würde geglaubt; die feste Adresse des Proxys mit `/32` | keine: Der Header-Modus startet nicht; der signierte Modus glaubt einem signierten Header von jeder Adresse, mit einer Warnung beim Start, wo UnderDoc über Loopback hinaus lauscht |
| `UNDERDOC_GATE_HEADER_USER`, `_NAME`, `_EMAIL`, `_GROUPS`, `_ID`, `_AUTH`, `_KIND`, `_PERMISSIONS` | Header-Modus: die Namen der Header, wo `forward_headers` des Gates sie umbenennt. Der Proxy muss dann jeden umbenannten aus dem entfernen, was der Client sendet, auf jedem Pfad: Seine `-Remote-*`-Zeilen (die Vorlagen des Gates, [`deploy/gate/Caddyfile`](../../deploy/gate/Caddyfile)) entfernen nur die Remote-Namen, also füge für jeden eine Zeile hinzu; der Start warnt mit ihren Namen | `Remote-User`, … |
| `UNDERDOC_GATE_ISSUER`, `UNDERDOC_GATE_AUDIENCE` | Token-Modus: die Basisadresse des Gates und die Zielgruppe, die der Proxy nennt. Signierter Modus: die Basisadresse des Gates und der Host von UnderDoc | keine |
| `UNDERDOC_GATE_KEYS` oder `UNDERDOC_GATE_JWKS_URL` | Token-Modus: die öffentlichen Schlüssel des Gates (`tinysesam gate-key`, durch Komma getrennt) oder die Adresse seines Schlüsselsatzes. Signierter Modus: die Identitätsschlüssel des Gates oder ihr Schlüsselsatz `https://<gate>/auth/identity/jwks.json`, nie der des Gate-Tokens | keine |
| `UNDERDOC_GATE_TENANT_ISSUER` | Signierter Modus mit vielen Mandanten: der Aussteller jedes Mandanten außer main, mit `{tenant}` für seine ID, z. B. `https://{tenant}.auth.example.com` ([Mandanten](#mandanten)) | keine |
| `UNDERDOC_GATE_HOSTER_ISSUER` | Signierter Modus mit vielen Mandanten: der Aussteller des Mandanten hoster, des Hoster-Hosts des Gates (`tenants.hoster_host`), z. B. `https://hoster.example.com` | `UNDERDOC_GATE_TENANT_ISSUER` mit `hoster` |
| `UNDERDOC_GATE_COOKIE` oder `UNDERDOC_GATE_TOKEN_HEADER` | Token-Modus: woher das Token kommt | das Gate-Cookie |
| `UNDERDOC_GATE_KIND` | Leer oder `required`: Eine Anfrage ohne `Remote-Kind` oder mit einem anderen Wert als `user` oder `service` wird abgelehnt (403). `legacy`: der Weg zurück für einen Proxy, der `Remote-Kind` noch nicht setzt, nur im Header-Modus, mit Warnung beim Start | `required` |
| `UNDERDOC_ADMIN_ROLE` | Die Rolle der App im Gate, deren Träger UnderDoc verwalten (`UNDERDOC_ADMIN_GROUP` wird noch als alter Name gelesen). Die eigene `admin` des Gates ist es nie, und sie zu nennen stoppt den Start | `underdoc-admin` |
| `UNDERDOC_SPACES_ROLE` | Die Rolle der App im Gate, deren Träger Bereiche anlegen dürfen, die Sammlungen ganz oben ([rights.md](rights.de.md#räume)). Administratoren dürfen es ohnehin | `underdoc-spaces` |
| `UNDERDOC_DELEGATE_ROLE` | Die Rolle der App im Gate, deren Träger delegierte Administratoren sind: die Konten jeder Gruppe und das Archivieren von Gruppen, sonst nichts eines Administrators ([accounts.de.md](accounts.de.md)). Nie die Rolle des Administrators oder die `admin` des Gates | `underdoc-delegate` |
| `UNDERDOC_AUDIT_ROLE` | Die Rolle der App im Gate, deren Träger das Audit-Protokoll lesen (T-44, `account.PermAudit`). Ein Administrator liest es nicht, weil er einer ist; nie die `admin` des Gates oder eine Rolle der Administratoren, und nie auf der Erlaubnisliste der Einladungen (`UNDERDOC_ACCOUNTS_ROLES`): Gib sie jedem Prüfer im Gate | `underdoc-audit` |
| `UNDERDOC_GATE_PERMISSIONS` | `on`: Die zwei Ebenen der Verwaltung folgen den Berechtigungen der App im Gate statt den zwei Rollen ([unten](#die-ebenen-aus-den-berechtigungen-des-gates), T-98). Nur hinter einem Proxy des Gates, der `Remote-Permissions` entfernt | `off` |
| `UNDERDOC_SERVICE_ACCOUNTS` | Die dauerhaften IDs (`Remote-Id`) der erlaubten Dienstkonten, durch Komma getrennt. Jedes andere Dienstkonto wird abgelehnt (403) | keine |

**Wenn das Gate neue Schlüssel bekommt** (TinySesam T-111, T-72), sind der Automationsschlüssel des Dienstkontos von
UnderDoc und jeder noch nicht benutzte Anmeldelink sofort ungültig; das Gate antwortet mit 401, bis UnderDoc den neuen
Schlüssel hat. UnderDoc sagt das, statt es wie ein Gate zu behandeln, das nicht antwortet. Was zu tun ist:
[accounts.de.md](accounts.de.md) (B-8).

Die Namen der Claims eines Gate-Tokens (`ts_user`, `ts_id`, `ts_auth`, `ts_kind`, …) legt die Spezifikation des Gates
fest. `UNDERDOC_GATE` gibt es nicht mehr: Eine Instanz mit `UNDERDOC_GATE=off` startet nicht, da sich niemand anmelden
könnte.

**Die Pflichten des Proxys** im Header-Modus, wie das Gate sie nennt: Er entfernt jeden Remote-Header, den der Browser
sendet, auf jedem Pfad, und setzt sie nur aus der Antwort des Gates; UnderDoc ist nur durch den Proxy erreichbar. Der
Header-Modus startet nur mit den Adressen des Proxys in `UNDERDOC_GATE_PROXIES`, sodass Header von anderswo nichts zählen:
Ohne sie wäre jeder, der UnderDoc neben dem Proxy erreicht, wen immer seine Header nennen, auch ein Administrator, und
eine Warnung im Protokoll würde das nicht verhindern. Offen am Gate sind nur die Adressen der Freigabelinks (`/s/…`);
alles andere, `/link/…` eingeschlossen, braucht dort eine Anmeldung.

### Signierter Modus

Im Header-Modus glaubt UnderDoc den Remote-Headern wegen der Adresse, von der sie kommen. Im signierten Modus
(`UNDERDOC_GATE_MODE=signed`, der signierte Header-Modus von TinySesam, ADR-21, T-117) glaubt es ihnen nur zusammen mit
dem Identitäts-Token, das das Gate für jede durchgelassene Anfrage signiert, für eine Sitzung, einen API-Schlüssel, einen
OAuth-Agenten wie für ein App-Passwort: signiert mit dem Identitätsschlüssel des Gates, für den Host von UnderDoc (die
Zielgruppe), so lange, wie `identity_token_ttl_sec` des Gates sagt (60 Sekunden als Vorgabe; der Client nimmt kein Token,
das länger als 300 Sekunden lebt, und erlaubt 10 Sekunden Uhrabweichung), und jeder Header muss genau sagen, was das Token
sagt. Ein Header ohne Token, ein neben einem gültigen Token geänderter Header, ein Token eines anderen Hosts oder ein
abgelaufenes lässt niemanden herein (403 für Header, die das Gate nicht signiert hat, 401 für ein Token, das nicht hält).
Was er braucht:

- das Gate: `identity_token_enabled = true` ([`deploy/gate/tinysesam.toml`](../../deploy/gate/tinysesam.toml));
- den Proxy: Er entfernt das `X-TinySesam-Identity`, das der Browser sendet, auf jedem Pfad, und gibt das eigene des Gates
  mit den Remote-Headern weiter ([`deploy/gate/Caddyfile`](../../deploy/gate/Caddyfile), die Vorlagen von TinySesam);
- UnderDoc: `UNDERDOC_GATE_ISSUER` (die Basisadresse des Gates), `UNDERDOC_GATE_AUDIENCE` (sein eigener Host) und
  `UNDERDOC_GATE_JWKS_URL=https://<gate>/auth/identity/jwks.json`, das es über TLS holt (im eingebauten Gate durch Caddy).
  `UNDERDOC_GATE_KIND=legacy` wird abgelehnt: Das Token trägt die Art immer.

Eine falsche Zielgruppe zeigt sich im Log von UnderDoc so, je Grund höchstens einmal in zehn Minuten:
`{"time":"…","level":"WARN","msg":"identity token refused","reason":"audience does not match","expected_audience":"wiki.example.org"}`.
Ein falscher Aussteller nennt `expected_issuer`; das Token selbst steht nie im Log. Ein Programm bekommt unter `/mcp` und
`/api/` `401` als JSON mit `WWW-Authenticate: Bearer resource_metadata="…", error="invalid_token"`, ein Browser die Seite
*Nicht angemeldet*. Gegen eine falsche Einstellung hilft neues Anmelden nicht.

Der signierte Modus ist die Vorgabe: Eine Instanz, die keinen Modus nennt, läuft so und stoppt beim Start, wo Aussteller,
Zielgruppe oder Schlüssel des Gates fehlen. Die Identitätsschlüssel kommen aus dem Schlüsselsatz, den der Client für die
`max-age` behält, die das Gate sendet (300 Sekunden ohne sie, zwischen 60 Sekunden und einer Stunde), ein vom Gate fallen
gelassener Schlüssel zählt also noch so lange; wo das Gate nicht antwortet, wenn die Zeit um ist, macht der Client bis zu
eine Stunde länger mit dem Satz weiter, den er hat. Bei vielen Mandanten behält jeder Host seinen Aussteller, seine
Zielgruppe und seinen Mandanten, und alle teilen sich einen Zwischenspeicher für den Schlüsselsatz
([tenants.de.md](tenants.de.md), T-159); dort kann ein vom Gate fallen gelassener Schlüssel bis zu eine Minute länger
zählen.

`UNDERDOC_GATE_PROXIES` zählt auch im signierten Modus: Ein aus einer Anfrage kopiertes Token ließe sich mit seinen
Headern wiederholen, bis es abläuft, von dort aus, wo UnderDoc neben dem Proxy erreichbar ist. Ohne die Liste warnt der
Start, wo UnderDoc über Loopback hinaus lauscht (`UNDERDOC_ADDR`); auf Loopback erreicht ihn nur der Host selbst.
`scripts/check-gate.sh` startet UnderDoc einmal ohne sie, sodass nur die Signatur steht, und schickt diese Angriffe direkt
dagegen.

**Wer jemand ist.** Eine Person ist an die dauerhafte ID ihres Kontos im Gate gebunden (`Remote-Id`, `ts_id` des Tokens),
nie an Login, Name oder Mail. Eine Anfrage ohne sie ist nicht angemeldet. Bei der ersten Anfrage wird das Konto von
UnderDoc angelegt, nach dieser ID; ein neuer Login im Gate behält das Konto. Die Rollen in `Remote-Groups` werden zu
Gruppen, die nur gelesen werden können; eine Anfrage, die nicht als Sitzung angemeldet ist, trägt nur einen Teil der
Rollen, also ändert nur eine Sitzung die Gruppen eines Kontos.

**Administratoren** haben die Rolle der App (`UNDERDOC_ADMIN_ROLE`), exakt verglichen; **delegierte Administratoren**
eine eigene Rolle (`UNDERDOC_DELEGATE_ROLE`, [accounts.de.md](accounts.de.md)). Ein Konto kann auch auf der Kommandozeile
als Administrator markiert werden, der Notzugang unten. Administratoren im Web nehmen eine solche Markierung zurück; sie
geben sie niemandem.

### Die Ebenen aus den Berechtigungen des Gates

Mit `UNDERDOC_GATE_PERMISSIONS=on` (T-98) folgen die zwei Ebenen der Berechtigungsschicht von TinySesam statt den zwei
Rollen: Das Gate gibt weiter, was eine Person für den Host von UnderDoc hat (`Remote-Permissions`, im Token-Modus der
Claim `ts_perms`), und der Client vergleicht es exakt.

| Berechtigung der App | Macht |
|---|---|
| `underdoc.administer` | einen Administrator |
| `underdoc.accounts` | einen delegierten Administrator: die Konten jeder Gruppe und das Archivieren von Gruppen |
| `underdoc.audit` | einen Prüfer, der das Audit-Protokoll liest (T-44), statt `UNDERDOC_AUDIT_ROLE` |

- UnderDoc deklariert beide in der Konfiguration des Gates als Manifest der App (`permissions` in `[apps.underdoc]` von
  [`deploy/gate/tinysesam.toml`](../../deploy/gate/tinysesam.toml); Deklarieren erlaubt nichts). Der Betreiber weist sie
  im Panel des Gates Rollen zu, zum Beispiel `underdoc.administer` an `underdoc-admin`; nie an `underdoc-user` oder eine
  andere Rolle der Erlaubnisliste von UnderDoc, sonst würde jede Einladung einen Administrator machen. Die eigene `admin`
  des Gates hat keine davon (`admin_implies_permissions` bleibt aus).
- Die Rollen `UNDERDOC_ADMIN_ROLE` und `UNDERDOC_DELEGATE_ROLE` bewirken dann nichts; `UNDERDOC_SPACES_ROLE` bleibt eine
  Rolle. Ein Dienstkonto und ein Agent haben keine der Ebenen, was das Gate ihnen auch gibt (B-4, ADR-36).
- Ob ein anderes Konto das eines Administrators oder Delegierten ist, für einen Delegierten, der es verwaltet, sagt die
  Berechtigungs-API des Gates (`GET /auth/api/users/{id}/permissions`, der Scope `permissions:read` in `permission_scopes`
  der App; der Start lehnt ohne ihn ab, wo die Konto-API an ist). Was das Gate bei der letzten Anmeldung in einer Sitzung
  aus einem Konto gemacht hat, bleibt als Hinweis stehen, sodass ein Delegierter einen Administrator auch dann nicht
  sperren kann, wenn das Gate nicht antwortet. Ohne die Konto-API ist dieser Hinweis alles: Ein seit seiner letzten
  Anmeldung im Gate zum Administrator gemachtes Konto zählt für einen Delegierten als keiner, bis es sich wieder anmeldet
  ([accounts.de.md](accounts.de.md)).
- Aus, die Vorgabe, bewirkt ein `Remote-Permissions` nichts: Ein Proxy des Gates, der älter ist als seine Berechtigungen
  (vor TinySesam 0.35), gibt ein vom Client gesendetes weiter. Schalte es nur hinter einem ein, der es entfernt, wie die
  Vorlagen des Gates und das Caddyfile des eingebauten Gates es tun. Ein äußeres Gate ohne Berechtigungen arbeitet weiter
  mit den Rollen.

**Wie sich jemand angemeldet hat.** Der Client liest `Remote-Auth` (`session`, `oauth`, `apikey`, `app-password`). Jede
Anfrage, die nicht als Sitzung angemeldet ist, gehört zur eingebauten Gruppe Agenten, ein fehlender oder unbekannter Wert
eingeschlossen ([rights.md](rights.de.md#die-gruppe-agents)): Sie darf nie Rechte verwalten, teilen, endgültig
löschen oder Passwörter lesen, und der Agent eines Administrators verwaltet nichts. Ein Gate-Token von vor TinySesam
0.26.3 hat kein `ts_auth`, ist also ein Agent, bis es abläuft.

**Welche Art von Konto.** `Remote-Kind` sagt Person (`user`) oder Dienstkonto (`service`). Die Proxys des Gates setzen ihn
bei jeder Anfrage und entfernen, was der Browser gesendet hat (TinySesam, 2026-11-23), also ist er erforderlich: Eine
Anfrage ohne ihn, leer oder mit einem anderen Wert wird abgelehnt (403), wie der Client des Gates sie ablehnt.
`UNDERDOC_GATE_KIND=legacy` ist der Weg zurück für einen Proxy, der ihn noch nicht setzt: Ein fehlender `Remote-Kind` wird
dann als `user` ergänzt, damit der Client alles andere prüft, und als unbekannt behalten; ein unbekannter Wert bleibt
abgelehnt. Ein Dienstkonto, das niemand erlaubt hat, wird dort nur abgelehnt, wenn der Proxy seine Art sendet; ohne sie
kommt es als Person herein, was die Warnung beim Start sagt (B-4). Ein erlaubtes bleibt in beiden Fällen ein Dienstkonto.
Im Token-Modus ist die Art signiert und immer erforderlich.

**Dienstkonten** kommen nur mit einer dauerhaften ID herein, die ein Administrator in `UNDERDOC_SERVICE_ACCOUNTS` erlaubt
hat; jede andere Anfrage, die das Gate ein Dienstkonto nennt, wird abgelehnt (403, die Seite „Refused“). Eine erlaubte ID
ist ein Dienstkonto, welche Art eine Anfrage auch nennt, und ein Dienstkonto ist immer ein Agent
([rights.md](rights.de.md#dienstkonten)): Es gehört nie zu allen Angemeldeten oder zu einer Rolle des Gates,
sieht die Ordnerquelle leer und bekommt nur, was ihm selbst oder einer lokalen Gruppe, in die es kommt, gewährt wird. Die
Liste wird beim Start gelesen, der die Konten dieser IDs in der Datenbank markiert, sodass sie für jede Entscheidung über
sie gilt.

Eine Anfrage ohne das Gate bekommt die Seite „Not signed in“ (401), die API eingeschlossen. Eine Anfrage, die das Gate
durchgelassen hat, die der Client aber ablehnt (ein fehlerhafter Remote-Header oder Claim, eine fehlende oder unbekannte
Art), und ein Dienstkonto, das niemand erlaubt hat, bekommen die Seite „Refused“ (403). `UNDERDOC_DEV_USER` steht auf
einer Maschine für das Gate, als das Konto mit der dauerhaften ID 1 und der Rolle der App.

### Ein Programm ändert ohne Herkunft

Eine Anfrage, die über die API etwas ändert, muss von UnderDocs eigenen Seiten kommen (`Sec-Fetch-Site`, sonst ein
`Origin` dieses Hosts), denn das Gate meldet Browser mit einem Cookie an, das eine Seite eines anderen Ursprungs
mitschicken würde. Ein Programm, das mit einem Schlüssel angemeldet ist, hat keine solche Seite (B-58): Wo das Gate
`apikey` oder `oauth` sagt und die Anfrage weder `Origin` noch `Sec-Fetch-Site` nennt und kein Cookie mitbringt, geht sie
ohne durch ([files.md](files.de.md#aus-einem-skript)). Es entscheidet die Art, die das Gate geprüft hat, nicht der Header
`Authorization`: Das eingebaute Gate nimmt den Schlüssel und seine eigenen Cookies heraus, bevor UnderDoc die Anfrage
sieht. Eine Sitzung, ein App-Passwort (Basic, das ein Browser von selbst mitschickt) und eine Anmeldung unbekannter Art
bleiben unter der Prüfung, ebenso die Formulare des Browsers. Ein eigener Proxy reicht `Remote-Auth` weiter, wie das Gate
ihn nennt; ohne ihn wird nichts durchgelassen.

## Freigabelinks

Ein Link trägt ein eigenes Token und braucht keine Anmeldung ([rights.md](rights.de.md)). Ein Link zum
Kommentieren oder Bearbeiten wird von einem Konto des Mandanten angenommen: Seine Seite führt zu `/link/<token>`, hinter
das Gate, wo die angemeldete Person die Rolle ab dann hält; ein Agent nimmt nie einen an. Das Passwort eines Links gilt
für beide Adressen.

## Der Notzugang

Für ein Gate, das die Rolle der App verloren hat, markiert der Betreiber der Instanz auf der Kommandozeile ein Konto als
Administrator, nach der dauerhaften ID des Gates, auch vor seiner ersten Anmeldung:

```bash
underdoc admin [--tenant <id>] grant <remote-id>    # marks the account of that lasting ID; made if need be
underdoc admin [--tenant <id>] revoke <remote-id>   # takes the mark back
underdoc account [--tenant <id>] list               # every account, its lasting ID, its source and its mark
```

Konten, die es im Gate vor ihrer ersten Anmeldung gibt, für einen Import oder vom Betreiber des Gates an UnderDoc
übergeben, werden mit `underdoc account add` und `underdoc account adopt` angelegt
([accounts.de.md](accounts.de.md)), nur nach der dauerhaften ID und ohne Markierung.

Die Markierung gilt nur für eine Sitzung dieser ID: Wer denselben Login und eine andere ID hat, ist kein Administrator,
und sein Agent verwaltet nichts. Nimm die Markierung zurück, sobald das Gate die Rolle wieder gibt.

## Früher angelegte Konten

Migration 031 bindet jedes Konto des Gates, das UnderDoc nach seiner ID geschlüsselt hat, an diese ID. Jedes andere Konto
(eines des Gates, nach seinem Login geschlüsselt, weil das Gate keine ID sandte, ein lokales Konto, ein Konto von OIDC)
behält alles, was ihm gehört, aber niemand kommt hinein, bis der Betreiber der Instanz es an die dauerhafte ID seiner
Person im Gate bindet:

```bash
underdoc account bind [--tenant <id>] <key|login> <remote-id>
```

Eine an ein anderes Konto gebundene ID oder ein an eine andere ID gebundenes Konto wird abgelehnt, sodass niemand das
Konto eines anderen übernimmt. Bis es gebunden ist, kommt seine Person als neues Konto herein. Ein lokaler Administrator
bleibt markiert und verwaltet wieder, sobald er gebunden ist.

## Mandanten

Mit `UNDERDOC_TENANTS=many` nennt das Gate den Mandanten jeder Anfrage (`Remote-Tenant`, ADR-20 von TinySesam, T-45), und
der Client des Gates nimmt eine Anfrage nur an, wo das der Mandant ihres Hosts ist; ohne ihn, mit einem anderen oder mit
einem Mandanten für einen anderen Host wird sie abgelehnt (403) ([tenants.de.md](tenants.de.md#der-mandant-kommt-vom-gate)).
Mit einem Mandanten wird `Remote-Tenant` nicht gelesen. Im signierten Modus signiert das Gate das Token jedes Mandanten mit
der Adresse des Anmelde-Hosts des Mandanten: `UNDERDOC_GATE_ISSUER` ist der von main, `UNDERDOC_GATE_TENANT_ISSUER` der
jedes anderen Mandanten mit `{tenant}` für seine ID, und die Zielgruppe ist jeweils der Host selbst, sodass
`UNDERDOC_GATE_AUDIENCE` leer bleibt.

## Geheimnisse fremder Systeme

Was ein Mandant für fremde Systeme einträgt (Quellen, später Postfächer und Dateiquellen), wird mit AES-256-GCM unter
`UNDERDOC_SECRET_KEY` versiegelt (32 Zufallsbytes in base64, zum Beispiel `openssl rand -base64 32`), gebunden an seinen
Mandanten und Namen, sodass ein anderswohin kopierter versiegelter Wert sich nicht öffnet. Er lässt sich schreiben und
nutzen, nie wieder anzeigen, und er erreicht nie ein Protokoll. Ohne den Schlüssel werden die Wege, die ihn brauchen,
nicht angeboten. Das Paket `vault` ist der Baustein für spätere Module: `vault.Store{Vault, Rows: db}` mit `Put`, `Has`,
`Use` und `Delete`. Derselbe Tresor versiegelt die Passwörter im Text und die NT-Hashes von Samba. **Den Schlüssel
wechseln** (2026-11-20): Starte mit dem neuen Schlüssel in `UNDERDOC_SECRET_KEY` und dem alten in
`UNDERDOC_SECRET_KEY_OLD`, führe `underdoc rekey` aus und entferne dann den alten
([secrets.md](secrets.de.md#der-schlüssel)).

## Bibliotheken

| Bibliothek | Version | Lizenz | Wofür |
|---|---|---|---|
| [TinySesam-Gate-Client](https://github.com/Ollornog/TinySesam/tree/main/clients/go) | `v0.40.0` | MIT | das Gate: Header und Gate-Token und die Prüfung seiner Freigaben (`VerifyApproval`, [accounts.de.md](accounts.de.md)); nur die Standardbibliothek |
| [golang.org/x/crypto](https://github.com/golang/crypto) | 0.59.0 | BSD-3-Clause | Argon2id der Passwörter von Freigabelinks |
