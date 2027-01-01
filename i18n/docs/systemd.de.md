# UnderDoc ohne Container betreiben

<p><a href="../../docs/systemd.md">English</a> · <b>Deutsch</b></p>

UnderDoc ist ein einzelnes Programm. Auf einem eigenen Host (Debian oder Ubuntu) läuft es unter systemd, mit PostgreSQL
aus den Paketen des PostgreSQL-Projekts (PGDG) und Meilisearch als Dienst daneben. Das Anmeldegate davor
([sign-in.de.md](sign-in.de.md)) läuft, wo es läuft; diese Seite behandelt UnderDoc und was es braucht.

Die Dateien liegen in [`deploy/systemd`](../../deploy/systemd): die Units von UnderDoc und Meilisearch und ein Beispiel
ihrer Einstellungen. Ein Test hält sie und diese Seite bei Einstellungen, die das Programm liest.

## Das Programm bauen

Es gibt noch keine Releases. Baue es aus den Quellen, auf einem Rechner mit Go und Node in den Versionen, die das
[`Dockerfile`](../../Dockerfile) nennt:

```bash
git clone https://github.com/Ollornog/UnderDoc && cd UnderDoc
scripts/build-js.sh            # Editor, PDF-Vorschau, Text aus Bildern und Diagramme, ins Programm eingebettet
go run ./cmd/golicenses        # die Lizenzhinweise, ebenfalls eingebettet
CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X github.com/Ollornog/UnderDoc/internal/version.Revision=$(git rev-parse HEAD)" \
  -o underdoc ./cmd/underdoc
```

Ein bloßes `go build` ohne die ersten beiden Schritte startet, hat aber keinen Editor. Kopiere `underdoc` auf den Host
und installiere es als `/usr/local/bin/underdoc`:

```bash
sudo install -m 0755 underdoc /usr/local/bin/underdoc
```

## PostgreSQL

Füge das Paketarchiv von PGDG hinzu und installiere die aktuelle Hauptversion:

```bash
sudo apt install -y postgresql-common
sudo /usr/share/postgresql-common/pgdg/apt.postgresql.org.sh
sudo apt install -y postgresql
```

UnderDoc nutzt zwei Rollen ([Two roles of the database](secrets.de.md#zwei-rollen-der-datenbank)): Der Eigentümer der Datenbank führt die Migrationen
aus, und der Server verbindet sich mit einer Rolle ohne eigene Rechte. `--pwprompt` fragt nach jedem Passwort, so steht
es in keinem Verlauf; nimm Buchstaben und Ziffern (`openssl rand -hex 24`), die in einer Adresse nicht kodiert werden
müssen:

```bash
sudo -u postgres createuser --pwprompt underdoc
sudo -u postgres createuser --pwprompt underdoc_app
sudo -u postgres createdb --owner underdoc underdoc
```

UnderDoc gibt der Rolle des Servers bei jedem Start, was sie braucht. PostgreSQL aus diesen Paketen lauscht auf
Loopback und fragt dort nach dem Passwort; lass es so.

## Meilisearch

Die Suche (ADR-24, [search.md](search.de.md)) läuft als eigener Dienst. Nimm die Version, die
[`deploy/compose.yml`](../../deploy/compose.yml) festlegt, gegen die auch die Tests laufen, und vergleiche die Prüfsumme
mit der auf ihrer Release-Seite bei GitHub:

```bash
version=$(sed -n 's#^    image: getmeili/meilisearch:\(v[0-9.]*\)@.*#\1#p' deploy/compose.yml)
curl -fLO "https://github.com/meilisearch/meilisearch/releases/download/$version/meilisearch-linux-amd64"
sha256sum meilisearch-linux-amd64
sudo install -m 0755 meilisearch-linux-amd64 /usr/local/bin/meilisearch
sudo useradd --system --home-dir /var/lib/meilisearch --shell /usr/sbin/nologin meilisearch
sudo install -D -m 0600 deploy/systemd/meilisearch.env.example /etc/underdoc/meilisearch.env   # dann den Schlüssel setzen
sudo install -m 0644 deploy/systemd/meilisearch.service /etc/systemd/system/
sudo systemctl daemon-reload && sudo systemctl enable --now meilisearch
```

Eine neuere Version hebt ihre Datenbank beim Start selbst an (`MEILI_UPGRADE_DB`); mache vorher einen Snapshot, wie
[Updating Meilisearch](services.de.md#meilisearch-aktualisieren) sagt.

## UnderDoc

```bash
sudo useradd --system --home-dir /var/lib/underdoc --shell /usr/sbin/nologin underdoc
sudo install -d -m 0755 /srv/underdoc
sudo install -D -m 0600 deploy/systemd/underdoc.env.example /etc/underdoc/underdoc.env   # dann ausfüllen
sudo install -m 0644 deploy/systemd/underdoc.service /etc/systemd/system/
sudo systemctl daemon-reload && sudo systemctl enable --now underdoc
curl http://127.0.0.1:8081/healthz      # ok, die Revision der Quellen und die letzte Migration
journalctl -u underdoc                  # warum es nicht startete
```

- **Die Einstellungen** stehen allein in `/etc/underdoc/underdoc.env` (das Beispiel nennt jede). Sie enthält Passwörter
  und Schlüssel: systemd liest sie als root, also bleibt sie `0600 root:root`. Eine Datei, die eine Einstellung *nennt*
  (ein Zertifikat, ein Skill, eine Schlüsseldatei), liest UnderDoc selbst, also muss der Nutzer `underdoc` sie lesen
  können.
- **Das Journal** hält eine Zeile je Anfrage (`request`, auf INFO, ohne die Abfrage und die Adresse des Clients) und
  ein ERROR für das, was auf dem Server fehlschlug. Eine Anfrage, die der Client aufgab, wie es ein Neuladen der Seite
  tut, ist ihre Zeile mit `given_up=true` und sonst nichts: Was deshalb fehlschlug, ist kein Fehler (B-45). Ihr Status
  ist 499 (Client hat die Anfrage geschlossen), wenn noch nichts gesendet war, sonst der gesendete (B-47). Eine
  abgelaufene Frist ist ein Fehler.
- **Die Unit** führt UnderDoc als eigenen Nutzer aus, ohne neue Rechte oder Capabilities, mit dem System nur lesend und
  versteckten Home-Ordnern. Geschrieben wird nur der Inhaltsspeicher, `/var/lib/underdoc` (`ReadWritePaths`); für einen
  Speicher an anderer Stelle ändere `ReadWritePaths` zusammen mit `UNDERDOC_STORE_DIR`.
- **Der Proxy des Gates** auf demselben Host erreicht `127.0.0.1:8080`. Auf einem anderen Host setze `UNDERDOC_ADDR` auf
  die Adresse dieses Hosts in ihrem Netz und `UNDERDOC_GATE_PROXIES` auf die Adresse des Proxys.
- **Samba** ([samba.de.md](samba.de.md)) braucht einen eigenen Hilfsprozess und gehört nicht zu dieser Unit.

Die Befehle des Programms (Import, Export, Konten, [sign-in.de.md](sign-in.de.md)) brauchen dieselben Einstellungen.
Führe sie als Nutzer des Dienstes mit derselben Datei aus:

```bash
sudo systemd-run --pipe --wait --collect -p User=underdoc -p Group=underdoc \
  -p EnvironmentFile=/etc/underdoc/underdoc.env /usr/local/bin/underdoc account list
```

Ordner, die sie lesen oder schreiben, liest und schreibt der Nutzer `underdoc`.

### Aktualisieren

Baue das neue Programm, installiere es über das alte und `sudo systemctl restart underdoc`: Der Start führt die
Migrationen aus. Sichere vorher Datenbank und Speicher ([export.md](export.de.md)).

## Ein Gate mit eigenem Zertifikat

UnderDoc holt die Identitätsschlüssel des Gates und spricht mit seiner Konten-API über TLS. Einem Gate, dessen
Zertifikat von einer eigenen Stelle kommt (etwa Caddys `tls internal`), wird vertraut, wenn der Host dieser Stelle
vertraut:

- **für den ganzen Host:** Kopiere ihr Wurzelzertifikat nach `/usr/local/share/ca-certificates/<name>.crt` und führe
  `sudo update-ca-certificates` aus;
- **nur für UnderDoc:** Setze `SSL_CERT_FILE=/etc/underdoc/gate-ca.crt` in den Einstellungen. UnderDoc liest diese Datei
  *anstelle* der Bündeldatei des Systems; der Zertifikatsordner des Systems (`/etc/ssl/certs`) wird weiter gelesen, so
  gelten unter Debian und Ubuntu die öffentlichen Zertifikate weiter.

Die Datei muss der Nutzer `underdoc` lesen können. UnderDoc prüft sie beim Start nicht: Die Schlüssel werden bei der
ersten Anmeldung geholt, ein falscher Pfad oder ein falsches Zertifikat zeigt sich also dann, im Journal.

## Eine Instanz an eine andere Adresse umziehen

Die Adresse einer Instanz steht an mehr Stellen als im DNS-Eintrag. Ändere sie zusammen, starte dann Gate und UnderDoc
neu:

| Wo | Was die alte Adresse nennt |
|---|---|
| UnderDoc | `UNDERDOC_GATE_AUDIENCE`, allein der Host von UnderDoc, ohne `https://`: Im [signierten Modus](sign-in.de.md#signierter-modus) kommt mit einem Token für einen anderen Host niemand herein. Mit mehreren Mandanten `UNDERDOC_TENANT_DOMAIN` und `UNDERDOC_HOSTER_HOST`. `UNDERDOC_GATE_ISSUER`, `UNDERDOC_GATE_JWKS_URL` und `UNDERDOC_GATE_URL` nur, wenn auch das Gate umzieht |
| Der Proxy | die Site von UnderDoc, mit demselben Forward-Auth und der Route von `/.well-known/oauth-protected-resource*` zum Gate |
| Das Gate | `forward_apps`, die geschützten Hosts, `apps.underdoc.hosts`, die `return_urls` der Freigaben und `oauth_resources` mit `https://<neuer Host>/mcp` ([`deploy/gate/tinysesam.toml`](../../deploy/gate/tinysesam.toml)) |

- **MCP-Clients melden sich neu an.** Ein Token gilt für eine Ressource, `https://<alter Host>/mcp`, und keine andere:
  Jede Person fügt den Server mit seiner neuen Adresse hinzu ([mcp.de.md](mcp.de.md#anmeldung)).
- **Links.** Links zwischen Seiten nennen keinen Host und gehen weiter. Freigabelinks, Lesezeichen und in eine Seite
  geschriebene Adressen nennen den alten Host: Lass den Proxy ihn auf den neuen umleiten, mit dem Pfad. Das hilft
  Browsern, nicht MCP-Clients.
