# Passwörter im Text

<p><a href="../../docs/secrets.md">English</a> · <b>Deutsch</b></p>

Eine Seite kann Passwörter, Schlüssel und andere kurze Geheimnisse enthalten, die die Menschen brauchen, die etwas
betreiben: das Admin-Passwort eines Switches, den Schlüssel eines Funknetzes
([ADR-7](../../backlog/ADR-7-passwords-outside-markdown.md)). Der Text der Seite enthält nur einen Verweis,
`::secret{id="7k2m9q4x1c"}`; der Wert liegt versiegelt in der Datenbank und kommt nur auf einen Klick vom Server, und
jedes Mal wird protokolliert.

> **Das ist Betriebsdokumentation, kein Tresor.** Wer den Server betreibt und seinen Schlüssel hat, kann jeden Wert
> lesen. Es gibt keine Ende-zu-Ende-Verschlüsselung, kein Teilen außerhalb des Arbeitsbereichs, keinen
> Passwortgenerator und keine Integration in den Browser. Für Passwörter, die mehr zählen als die Dokumentation darum,
> nimm einen Passwortmanager und schreibe auf, wo sie zu finden sind.

## Im Arbeitsbereich

- **Schreiben:** „Passwort“ im Schrägstrich-Menü oder in der Leiste des Editors fragt den Wert in einem Feld ab, das ihn
  nicht zeigt, legt das Passwort an und schreibt seinen Verweis an die Stelle des Cursors, auch mitten in einem Satz.
- **Ein als Text getipptes Passwort** (2026-11-20): Eine Zeile wie `Router password: hunter2`, oder in einer Tabelle
  eine Zelle nach einer Zelle mit einem solchen Etikett, eine Zelle unter einem Kopf mit einem solchen Etikett (die
  Spalte Password, T-84) oder `label: value` innerhalb einer Zelle (in einer Tabelle mit zwei Spalten zählen die Köpfe
  ebenfalls als Paar, `| Password | hunter2 |`, und die Spalte unter Password zählt trotzdem: Kein Passwort wird wegen
  eines Hinweises zu viel, etwa eines Kopfes Notes, übersehen), hält im Editor die ganze Seite zurück, bevor etwas
  gesendet wird: Der Wert wird unterstrichen, der Status sagt „Nicht gespeichert: ist das ein Passwort?“, und unter der Zeile macht
  **Als Passwort behalten** aus dem Wert ein Passwort und setzt seinen Verweis an seine Stelle, **Es ist kein Passwort**
  speichert den Text wie getippt. Etiketten enden auf password, passwort oder kennwort oder sind passphrase, pw, pwd,
  pin, secret, geheimnis, token oder api key; der Wert ist ein Wort von 4 bis 200 Zeichen, kein Platzhalter wie `***`
  oder `<password>`; ein `*` oder `_` an seinem Rand gehört zu ihm, außer es ist Markdown (ein Paar um den Wert, wie in
  `**hunter2**`, oder der Schluss eines fetten Etiketts). Der Wert unter der Frage erscheint wie getippt, seine
  Markdown-Zeichen nicht verborgen (`pw-_x_` bleibt `pw-_x_`, nicht ein kursives `pw-x`), sodass nach dem gefragt wird,
  was versiegelt wird. Code (eingezäunt, eingerückt, ein Etikett in Code im Text) und Kommentare fragen nie, auch nicht
  ein Wert, den der gespeicherte Block schon enthält. Solange der Cursor auf einer solchen Zeile mit einem Wert von 1
  bis 3 Zeichen steht, wird nichts gespeichert, sodass die ersten Buchstaben nie eine Version erreichen. Ein noch
  wachsender Wert wird neu abgefragt: Danach getippte Buchstaben beenden die Frage nach seinem Anfang sofort. Den Editor
  vor der Antwort zu schließen, lässt den Wert aus (`…`) und speichert den Rest. **Ohne den Editor** (T-49) wendet der
  Server dieselbe Regel an (`internal/plain`, eine Portierung von `plain.js` des Editors mit seinen Tests): Ein über die
  API mit einem Schlüssel, App-Passwort oder OAuth geschriebener Block (`POST /api/pages/<id>/blocks`,
  `PUT …/blocks/<block>`), der einen solchen, in seinem Block neuen Wert enthält, wird mit 422 abgelehnt, mit Block und
  Zeile, nie dem Wert; `"plain": ["<value>", …]` speichert die genannten Werte wie getippt („Es ist kein Passwort“), und
  ein Passwort der Seite mit seinem Verweis an der Stelle hält es versiegelt („Als Passwort behalten“). MCP `write`,
  `replace` und `create_page` lehnen es ebenso ab und nehmen ebenfalls `plain`; Agenten legen keine Passwörter in Seiten
  an. Der Import eines Teamwikis benennt solche Notizen und Zusammenfassungen von Dateien nach derselben Regel. Eine
  Person im Browser wird vom Editor gefragt und nicht noch einmal geprüft; die Dateien von Dateien werden nicht
  angesehen (ADR-7).
- **Beim Lesen wie beim Schreiben** erscheint der Verweis als Maske, `••••••••`, mit **Reveal** (aufdecken), das den Wert an Ort und
  Stelle zeigt, bis die Seite neu gezeichnet wird, und **Copy** (kopieren), das ihn in die Zwischenablage legt, ohne ihn zu
  zeigen.
- **Verborgen:** Wer die Seite liest, dieses Passwort aber nicht aufdecken darf, sieht „Password hidden“ (Passwort verborgen).
- **Hier nicht verfügbar:** Ein Verweis außerhalb der Seite seines Passworts, einer, dessen Passwort gelöscht wurde, und
  einer, der nichts nennt, sehen gleich aus, sodass eine kopierte oder geratene ID nichts verrät.
- **Die Passwörter einer Seite** stehen in ihren Einstellungen, jedes mit wann und von wem es zuletzt geändert wurde, ob
  der Text noch darauf verweist, seinen Versionen (um eine wiederherzustellen), wer es aufdecken darf, und dem Löschen.
  Den Verweis aus dem Text zu löschen, löscht das Passwort nicht, sodass Rückgängig und die Versionen des Blocks es noch
  finden.

## Wer was darf

Die Rechte kommen von der Seite, zu der das Passwort gehört ([rights.md](rights.de.md)), nie von dort, wo der Verweis
gezeigt wird.

| Wer | Darf |
|---|---|
| Wer die Seite liest (read, comment, edit, manage, Besitzer) | aufdecken und kopieren |
| Wer die Seite bearbeitet und das Passwort aufdecken darf | Passwörter anlegen, einen Wert ändern, Versionen sehen und wiederherstellen, löschen |
| Wer die Seite verwaltet | ein Passwort auf Personen und Gruppen einschränken oder die Einschränkung aufheben |

- **Eine Einschränkung** engt ein: Nur die genannten Personen und Gruppen, und davon nur die, die die Seite auch lesen,
  decken es auf; der Besitzer und die Verwalter ebenfalls nur, wenn sie genannt sind. Verwalter können sich selbst
  nennen, und das Protokoll behält es. Eine gelöschte Gruppe fällt aus der Einschränkung.
- **Eine über einen Freigabelink verliehene Rolle** zum Kommentieren oder Bearbeiten zählt hier nichts: Passwörter
  erreichen nie eine Freigabe.
- **Administratoren** verwalten Rechte, nicht Inhalt: Wo sie keine Rolle haben, decken sie nichts auf.
- **Im Papierkorb** deckt ein Passwort nichts auf; mit seiner Seite wiederhergestellt tut es das wieder; eine endgültig
  gelöschte Seite und ein gelöschter Mandant nehmen ihre Passwörter mit.

## Wohin ein Passwort geht und wohin nicht

- **Einbetten** eines Blocks oder einer Seite zeigt ihre Passwörter wie auf der eigenen Seite; das Aufdecken fragt die
  Seite des Passworts, ein Einbetten gewährt also nichts.
- **Kopien** nehmen nie Werte mit: Eine kopierte Seite oder ein Block, eine Vorlage, ein als Kopie je Verwendung
  behaltener Teil (ADR-22) und ein Import mit IDs von anderswo behalten die Verweise, die dort „hier nicht verfügbar“
  zeigen.
- **Das Verschieben eines Blocks** auf eine andere Seite nimmt seine Passwörter mit ihren Versionen und ihrer
  Einschränkung mit, wenn der Verschiebende jedes davon aufdecken darf; sonst wird die Verschiebung abgelehnt. Das
  Verschieben einer Seite behält ihre Passwörter, und wer sie aufdeckt, ändert sich mit den Rollen der Seite.
- **Nie:** die Suche (der Verweis wird entfernt, der Wert steht nie im Text), Exporte der Weboberfläche und der
  Kommandozeile (sie behalten die Verweise), die Liste der Probleme, die Versionen der Seite, eingefrorene Seiten von
  Freigabelinks („Passwort nicht geteilt“, ohne die ID), die Arbeitskopie von Samba (Seiten liegen nicht auf der
  Freigabe) und die Protokolle des Prozesses.

## Aufdecken

```text
GET    /api/pages/<id>/secrets                  the secrets of a page, with what the viewer may do; "vault": false without a key
POST   /api/pages/<id>/secrets                  {"value"}   → {"id", "ref"}; edit on the page
GET    /api/secrets/<id>                        one secret, with readers and versions as far as the viewer may know them
POST   /api/secrets/<id>/reveal                 {"purpose": "show|copy", "version": n}   → {"value"}
PUT    /api/secrets/<id>                        {"value"}   a new version
POST   /api/secrets/<id>/versions/<n>/restore   the value of version n as a new version
PUT    /api/secrets/<id>/readers                {"restricted": true, "readers": [{"kind": "person|group", "who": "<id>"}]}
DELETE /api/secrets/<id>                        the secret and every version
```

Das Aufdecken ist die einzige Antwort, die einen Wert trägt: ein `POST` von einer Seite dieser Anwendung, für ein
angemeldetes Konto, beantwortet mit `Cache-Control: no-store`, höchstens 20-mal pro Minute je Konto (dann `429` mit
`Retry-After`) und erst, nachdem das Protokoll es in derselben Transaktion festgehalten hat. Ein Passwort, das man nicht
aufdecken darf, antwortet `404`, wie eines, das es nicht gibt. Ein Wert hat 1 bis 16384 Zeichen. Die Grenze pro Minute
wird im Protokoll gezählt, in der Transaktion, die das Aufdecken protokolliert, unter einer Sperre je Konto
(2026-11-20), mehrere Instanzen hinter einer Adresse teilen sie also, und ein Neustart setzt sie nicht zurück; der
Speicher jeder Instanz weist einen Schwall vor der Datenbank ab und begrenzt allein, was in etwas Privatem liegt, was
nicht protokolliert wird.

## Das Protokoll

Ein Passwort anlegen, aufdecken, kopieren, ändern, wiederherstellen, einschränken, verschieben und löschen wird jeweils
an seiner Seite protokolliert (`secret made`, `secret revealed`, `secret copied`, …), mit der ID des Passworts und der
Version, wo eine genannt wurde, nie einem Wert; der Reiter Rechte zeigt sie wie jeden Eintrag
([rights.md](rights.de.md#das-protokoll)), in der Klasse `audit`, 365 Tage lang, außer die Administratoren setzen 30 bis
3650. Von einer privaten Seite wird nichts protokolliert, wie bei allem Privaten. Eine Verschiebung wird auf beiden
Seiten protokolliert, sodass die Seite, die ein Passwort verlässt, die Spur behält: Sie nennt die Seite, auf die es ging,
oder sagt nur „in etwas Privates“.

## Der Schlüssel

Werte sind mit AES-256-GCM der Go-Standardbibliothek unter `UNDERDOC_SECRET_KEY` versiegelt, demselben Tresor, der die
Geheimnisse fremder Systeme und die NT-Hashes von Samba versiegelt
([sign-in.md](sign-in.de.md#geheimnisse-fremder-systeme)). Jede Version ist an ihren Mandanten, ihr Passwort und ihre Nummer gebunden,
ein in eine andere Zeile kopierter versiegelter Wert lässt sich also nicht öffnen.

- **Ohne Schlüssel** werden Passwörter weder angelegt noch aufgedeckt; der Editor und die API sagen das, und nichts fällt
  auf Klartext zurück. **Ein falscher Schlüssel** deckt nichts auf.
- **Eine Sicherung der Datenbank** enthält die Werte nur versiegelt. Bewahre den Schlüssel getrennt von den Sicherungen
  auf: Jedes allein ist nutzlos, beides zusammen ist alles.
- **Den Schlüssel wechseln:**

  ```bash
  openssl rand -base64 32                           # the new key
  # restart UnderDoc with UNDERDOC_SECRET_KEY=<new> and UNDERDOC_SECRET_KEY_OLD=<old>: everything still opens
  underdoc rekey                                    # every sealed value of every tenant sealed again under the new key
  # restart without UNDERDOC_SECRET_KEY_OLD
  ```

  **Der Schlüssel in einer Datei** (T-130): `UNDERDOC_SECRET_KEY_FILE` und `UNDERDOC_SECRET_KEY_OLD_FILE` nennen
  Dateien, die den Schlüssel und sonst nichts enthalten, statt der Variablen, zum Beispiel Docker-Secrets; ein auf beide
  Weisen gesetzter Schlüssel hält den Start an, und ein Fehler nennt die Datei, nie ihren Inhalt.
  `UNDERDOC_DATABASE_URL_FILE` und `UNDERDOC_MIGRATE_DATABASE_URL_FILE` tun dasselbe für die beiden Adressen der
  Datenbank, die ihre Passwörter tragen ([unten](#zwei-rollen-der-datenbank)).

  `underdoc rekey` nimmt die Passwörter der Seiten mit jeder Version, die Geheimnisse fremder Systeme und die
  Samba-Hashes, eine Transaktion je Mandant. Ein Wert, der sich mit keinem der beiden Schlüssel öffnet, hält es an, und
  dieser Mandant behält alles, wie es war. Es kann erneut laufen; was der neue Schlüssel schon öffnet, bleibt in Ruhe.

Die Tabellen sind `page_secrets`, `page_secret_versions` und `page_secret_readers` (Migration 028), unter Sicherheit auf
Zeilenebene wie alle anderen; die Datenbankfunktion `secret_may` entscheidet, wer aufdeckt.

## Zwei Rollen der Datenbank

UnderDoc verbindet sich mit PostgreSQL als zwei Rollen (T-157,
[ADR-46](../../backlog/ADR-46-the-pool-logs-in-as-a-role-of-its-own.md)):

| Einstellung | Rolle | Wofür |
| --- | --- | --- |
| `UNDERDOC_DATABASE_URL` oder `UNDERDOC_DATABASE_URL_FILE` | eine eigene `LOGIN`-Rolle ohne weiteres Attribut | jede Anfrage, jeder Auftrag und Befehl (der Pool) |
| `UNDERDOC_MIGRATE_DATABASE_URL` oder `UNDERDOC_MIGRATE_DATABASE_URL_FILE` | der Besitzer der Tabellen (am besten eine Rolle, der die Datenbank gehört und die kein Superuser ist) oder ein Superuser | die Migrationen, die Rechte der Rolle des Pools, die Statistik nach einem großen Import; jedes Mal eine eigene Verbindung |

Beide oder keine: Eine Adresse allein hält den Server und jeden Befehl an. Der Besitzer gibt der Rolle des Pools bei
jedem Start Lesen und Schreiben der Tabellen und nimmt ihr jedes andere Recht, sodass nichts von Hand ein `GRANT`
braucht. UnderDoc weigert sich zu starten, wenn die Rolle des Pools ein Superuser ist, `BYPASSRLS`, `CREATEROLE` oder
`REPLICATION` hat, Mitglied irgendeiner Rolle ist, ihr die Datenbank, ein Schema, eine Tabelle, eine Funktion oder ein
Typ gehört, sie im Schema `public` anlegen darf, dieselbe Rolle wie der Besitzer ist oder die beiden Adressen zu
verschiedenen Datenbanken führen. Dann bleibt ein Trigger wie die Kette des Audits an, was der Besitzer entzogen hat,
bleibt entzogen, und die Sicherheit auf Zeilenebene gilt, auch nach `RESET ROLE` oder `set_config('role', …)` in einer
Sitzung. Die Rolle des Pools liest das Protokoll und fügt ihm hinzu und ändert oder löscht keinen Eintrag davon und
keine Zeile der Kette des Audits: Die Aufbewahrung und das Löschen eines Mandanten laufen in Funktionen des Besitzers,
die nur die Rolle des Pools aufrufen darf ([rights.md](rights.de.md#die-kette-des-audits)).

**Eine neue Datenbank**, als Superuser von PostgreSQL (die Namen sind Beispiele):

```sql
CREATE ROLE underdoc LOGIN PASSWORD '…';      -- the owner: UNDERDOC_MIGRATE_DATABASE_URL
CREATE ROLE underdoc_app LOGIN PASSWORD '…';  -- the pool: UNDERDOC_DATABASE_URL, nothing else
CREATE DATABASE underdoc OWNER underdoc;
```

**Von einer Adresse umziehen** (vor T-157): Setze `UNDERDOC_MIGRATE_DATABASE_URL` auf die alte URL und
`UNDERDOC_DATABASE_URL` auf eine `LOGIN`-Rolle ohne Rechte. Eine Einrichtung, deren alte Adresse ein Superuser war, hat
schon eine Rolle `underdoc_app` ohne Anmeldung: Gib ihr eine mit `ALTER ROLE underdoc_app LOGIN PASSWORD '…'` statt mit
`CREATE ROLE`. Der Stack von [deploy/gate](../../deploy/gate/compose.yml) legt die Rolle an, wenn seine Datenbank neu
ist; auf einem Volume, das schon eine Datenbank hat, führe die Anweisung einmal aus
(`docker compose exec postgres psql -U underdoc`).

**Sicherungen.** Ein Dump (`pg_dump`) enthält die an die Rolle des Pools gegebenen Rechte unter ihrem Namen: Stelle ihn
dort wieder her, wo diese Rolle existiert, oder mit `--no-privileges`; UnderDoc gewährt beim nächsten Start so oder so
neu.
