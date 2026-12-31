# Konten

Deutsche Übersetzung von [docs/accounts.md](../../docs/accounts.md); maßgeblich ist das englische Original.

Angemeldet wird über die Anmeldeschranke vor UnderDoc, TinySesam ([sign-in.de.md](sign-in.de.md),
[ADR-32](../../backlog/ADR-32-sign-in-only-through-the-gate.md)). Die Schranke führt die Konten; UnderDoc hält keine
Zugangsdaten einer Person. Seit T-33 bittet UnderDoc die Schranke selbst über ihre **Konten-API**, eine Kollegin
einzuladen, einen neuen Anmeldelink zu geben, ein Konto zu sperren und zu entsperren und seinen Zugang zurückzusetzen, und
lässt endgültiges Löschen von den **Freigaben** der Schranke bestätigen
([ADR-35](../../backlog/ADR-35-what-the-gate-decides-and-what-the-app-decides.md)).

All das ist **optional**: Ohne die Einstellungen unten wird nichts angeboten, die Knöpfe fehlen, und eine Instanz hinter
einer Schranke ohne Konten-API für sie arbeitet wie bisher. Auch ohne sie gilt: die Sperre von UnderDoc (unten), der
delegierte Administrator und `underdoc account add`.

## Wer was darf

Die Schranke nimmt die Person, für die UnderDoc zu handeln angibt (`TinySesam-On-Behalf-Of`), auf Treu und Glauben; sie
prüft nur das Dienstkonto von UnderDoc, seine Scopes, seine Rollen-Allowlist und seine Grenzen. Deshalb **prüft UnderDoc
selbst**, wer was darf, bevor es die Schranke ruft:

| Wer | Lädt ein | Neuer Link, sperren, entsperren | Setzt Zugang zurück |
|---|---|---|---|
| **Administrator** (`UNDERDOC_ADMIN_ROLE`) | in jede lokale Gruppe | jedes Konto außer dem eigenen | jedes Konto, als Freigeber der Schranke |
| **Delegierter Administrator** (`UNDERDOC_DELEGATE_ROLE`) | in jede lokale Gruppe | jedes Konto außer dem eines Administrators, eines anderen Delegierten oder dem eigenen | nein |
| **Gruppen-Admin** | in die Gruppen, die er verwaltet | die Personen, die nur in seinen Gruppen sind ([unten](#gruppen-admins-b-7)); einen neuen Link nur für die, die er eingeladen hat, vor der ersten Anmeldung | nein |
| Alle anderen | nein | nein | nein |

- **Nur eine Person im Browser**, angemeldet als Sitzung (`Remote-Auth: session`): nie ein Agent, ein Schlüssel, ein
  App-Passwort, OAuth, MCP oder ein Dienstkonto, gleich welche Rollen es trägt (ADR-36, B-4). MCP hat dafür kein Werkzeug.
- **Nie ein Dienstkonto** als betroffenes Konto, und nie das eigene Konto.
- **Eine Gruppe** aus der Schranke oder eine archivierte Gruppe nimmt keine Einladung.
- **Ob ein Konto einem Administrator oder Delegierten gehört**, sagen die Markierung der Kommandozeile, die Rollen seiner
  letzten Anmeldung und die Rollen, die die Schranke ihm jetzt gibt, wo sie UnderDoc das Konto sehen lässt (B-7): Ein
  Konto aus `add` oder `adopt` oder eines, das seit seiner letzten Anmeldung befördert wurde, zählt als das, was die
  Schranke sagt. Die Freigeber-Rolle der Schranke unter den Rollen seiner letzten Anmeldung zählt ebenfalls als Hinweis
  (B-8). Antwortet die Schranke nicht oder lässt sie UnderDoc das Konto nicht sehen, sind seine Rollen dort unbekannt:
  Dann handelt nur ein Administrator daran, außer beim Sperren, das auch ohne Schranke geht, und ein Delegierter sperrt
  nur ein Konto ohne jeden dieser Hinweise. Ohne die Konten-API (`UNDERDOC_GATE_URL` nicht gesetzt) kann UnderDoc die
  Schranke nicht fragen: Dann zählen allein die Rollen, mit `UNDERDOC_GATE_PERMISSIONS=on` die Berechtigungen, seiner
  letzten Anmeldung in einer Sitzung. Ein Konto, das die Schranke seitdem zum Administrator gemacht hat, zählt für einen
  Delegierten also als keins, bis es sich wieder anmeldet (Review zu T-98; mit den Rollen war es schon so).
- **Rollen:** Eine Einladung gibt nur Rollen der Allowlist von UnderDoc (`UNDERDOC_ACCOUNTS_ROLES`), nie die Rolle eines
  Administrators, des delegierten Administrators, derer, die Bereiche anlegen, des Auditors (`UNDERDOC_AUDIT_ROLE`) oder
  die Freigeber-Rolle der Schranke; der Start lehnt eine solche Liste ab. Die Schranke führt ihre eigene Allowlist und
  lehnt alles außerhalb ebenfalls ab. **Auditoren** lesen das Audit-Protokoll aller Personen: Ihre Rolle vergibt man in
  der Schranke jedem einzeln, nie über die Allowlist, damit keine Einladung jemanden dazu macht.

<a id="gruppen-admins"></a>
### Gruppen-Admins (B-7)

Ein Gruppen-Admin kann jedes Konto in seine Gruppe aufnehmen; das allein gibt ihm also nichts über die Person. Er verwaltet:

- die Personen, die **nirgends sonst dazugehören** (B-8): in keiner lokalen Gruppe außer seinen, Admin keiner anderen
  Gruppe, in keiner Gruppe aus der Schranke, die in UnderDoc etwas gibt (einen Eintrag an einem Objekt oder einen Platz
  in einer lokalen Gruppe; eine Rolle, die nur die Anmeldung erlaubt, zählt nicht), ohne eigenen Eintrag an irgendeinem
  Objekt und ohne einen Freigabelink, den sie angenommen haben, und die in einer seiner Gruppen sind oder **die er
  eingeladen hat**: UnderDoc merkt sich, wer ein Konto eingeladen hat (`accounts.invited_by`, Migration 042).

Einladen gibt keinen dauerhaften Zugriff auf die Person (B-8, Review des Team-Servers): Sobald sie woanders dazugehört (ein
Administrator nimmt sie in eine andere Gruppe auf, jemand gibt ihr einen Eintrag), verwaltet sie auch der Einladende nicht
mehr, wie jeder andere Gruppen-Admin.

Von den Personen, die er verwaltet, gibt ein Gruppen-Admin einen **neuen Anmeldelink** nur denen, die er eingeladen hat,
und nur **vor ihrer ersten Anmeldung**; danach nichts mehr: Ein neuer Link meldet als die Person an, dann helfen ihr nur
ein Administrator oder ein Delegierter wieder hinein. Ein Gruppen-Admin **setzt nie einen Zugang zurück**, auch nicht bei
denen, die er eingeladen hat, und auch nicht mit der Freigeber-Rolle der Schranke: Ein Zurücksetzen endet in einem
Anmeldelink als die Person, nachdem sie sich selbst angemeldet hat. Administrator und delegierter Administrator geben einen
Link jedem, den sie verwalten. Und ein Gruppen-Admin **sperrt niemanden**: **Remove from my groups** (die Sperre eines
Gruppen-Admins) nimmt die Person aus jeder Gruppe, die er verwaltet, und sperrt weder das Konto in UnderDoc noch das in der
Schranke; zu entsperren gibt es nichts, er nimmt die Person wieder in die Gruppe auf.

## Einladen

Ein Gruppen-Admin öffnet im Reiter **Rights** eine Gruppe, **Members**, und lädt eine Kollegin mit Login, Name und auf
Wunsch Mailadresse ein. UnderDoc bittet die Schranke, das Konto anzulegen (`POST /auth/api/users`, mit den Rollen von
UnderDoc), und die Schranke antwortet mit seiner dauerhaften ID und einem Einmal-Anmeldelink. UnderDoc **bindet sofort ein
Profil an diese ID** und nimmt es in die Gruppe auf, so ist alles, was mit der Gruppe geteilt ist, bei der ersten Anmeldung
da. Der Link wird **einmal** gezeigt, zum Übergeben; UnderDoc speichert und protokolliert ihn nirgends. Ein Profil wird nur
über die dauerhafte ID der Schranke gebunden: Eine Einladung unter dem Login von jemandem in UnderDoc legt ein anderes
Konto an und übernimmt nie dessen Konto.

## Neuer Anmeldelink, sperren, Zugang zurücksetzen

**Account** neben einer Person in einer Gruppe, und bei den Benutzern für Administratoren und Delegierte, zeigt das Konto
in UnderDoc und in der Schranke, mit dem, was der Betrachter darf:

- **New sign-in link:** nur vor der ersten Anmeldung und nicht, solange das Konto gesperrt ist; ältere Links verfallen.
  Nach der ersten Anmeldung wäre ein Link eine Übernahme, und die Schranke lehnt ihn ab.
- **Lock** und **Unlock** (Administratoren und Delegierte): in der Schranke, wo sie es UnderDoc erlaubt (sie verwaltet nur
  Konten, die UnderDoc angelegt hat oder übergeben bekam), und **immer in UnderDoc** (die Sperre von UnderDoc). Gesperrt
  wird erst in UnderDoc, dann in der Schranke; entsperrt erst in der Schranke, dann in UnderDoc, so bleibt das Konto bei
  einem Fehler unterwegs gesperrt (B-7). Ein Konto, das der Betreiber der Schranke gesperrt hat, entsperrt nur der
  Betreiber. Einem Gruppen-Admin wird stattdessen **Remove from my groups** angeboten ([oben](#gruppen-admins-b-7)).
- **Reset access** (neues Telefon, vergessenes Passwort), nach der ersten Anmeldung: UnderDoc bittet die Schranke um ihre
  Freigabe `tinysesam.account.reset_access`, und wer gefragt hat, **bestätigt sie in der Schranke** mit dem angezeigten
  Code und einem eigenen Step-up. Die Schranke lässt nur einen Inhaber ihrer Freigeber-Rolle bestätigen, die ADR-35 auf die
  Administratorrolle von UnderDoc setzt; deshalb wird es nur ihren Inhabern angeboten, und diese Rolle steht nie in der
  Allowlist. Es endet in einem neuen Anmeldelink als die Person, gilt also nur für Administratoren und Delegierte, nie
  für einen Gruppen-Admin, auch nicht für den, der die Person eingeladen hat (B-8). Danach sind Passwort, Faktoren, Schlüssel und
  Sitzungen des Kontos weg, und UnderDoc holt den neuen Anmeldelink **einmal** ab und zeigt ihn dem, der gefragt hat,
  nachdem es noch einmal geprüft hat, dass er ihm weiter zusteht.

## Die Sperre von UnderDoc

Ein gesperrtes Konto kommt über **keinen Weg** herein: Arbeitsbereich, API, MCP und seine Upload-Links antworten *Locked*
(403), sein Samba-Benutzer wird von der Freigabe genommen, und die eine Prüfung der Rechte verweigert ihm jede Aktion
(`locked` als entscheidender Eintrag), also geben weder eigene Objekte noch Einträge noch Links, die es angelegt oder
genommen hat, etwas her: Ein Freigabelink von ihm antwortet, solange es gesperrt ist, wie einer, den es nie gab. Nichts
geht verloren; Entsperren bringt alles zurück. Die Sperre gilt für sich, auch wo die Schranke nicht sperrt, und bis ein
Schranken-Token des Kontos abläuft. In der Datenbank: `accounts.locked`, `locked_by` (Migration 040).

Grenzen (B-7): Die Rechte gelten sofort, aber eine andere Instanz von UnderDoc vor derselben Datenbank behält an ihrer Tür
bis zu **5 Minuten**, was sie über ein Konto weiß; ein gesperrtes Konto kann dort so lange noch Seiten öffnen (die eine
Prüfung verweigert ihm trotzdem jede Aktion), und eine **Samba-Sitzung**, die vor der Sperre offen war, bleibt offen, bis
die Freigabe den Benutzer abnimmt.

## Zwei Stufen der Verwaltung

- Der **Administrator** trägt die Rolle der App `UNDERDOC_ADMIN_ROLE` (`underdoc-admin`) oder die Marke der
  Kommandozeile. Er darf alles unten und mehr.
- Der **delegierte Administrator** trägt die eigene Rolle der App `UNDERDOC_DELEGATE_ROLE` (`underdoc-delegate`), weder
  die des Administrators noch die zum Anlegen von Bereichen (der Start lehnt beides ab, B-7):
  - verwaltet die Konten aller Gruppen: lädt in jede lokale Gruppe ein, gibt neue Anmeldelinks, sperrt und entsperrt;
  - sieht die Benutzer und die Mitglieder jeder Gruppe;
  - archiviert Gruppen und stellt sie wieder her (B-5).

  Nicht: Module, wie lange das Protokoll Einträge behält, die Regelseite, die Marken der Administratoren, Rechte an
  Objekten über die eigenen hinaus, die Konten von Administratoren und Delegierten, Zugang zurücksetzen.
- Ein Dienstkonto ist keins von beiden, gleich welche Rollen ihm die Schranke gibt, und ein Agent von beiden hat nichts
  davon (B-4).

Die Rechte werden an einer Stelle entschieden (`account.User.Has` mit `PermAccounts`, `PermArchiveGroups`,
`PermAdminister`). Wer auf welcher Stufe steht, sagen die beiden Rollen oder mit `UNDERDOC_GATE_PERMISSIONS=on`
stattdessen die Berechtigungen der App in der Schranke, `underdoc.administer` und `underdoc.accounts`
([sign-in.de.md](sign-in.de.md#die-ebenen-aus-den-berechtigungen-des-gates), T-98), ohne dass sich der Rest von UnderDoc
ändert. Sie trägt der Betreiber im Panel der Schranke Rollen zu, nie `underdoc-user` oder einer anderen Rolle der
Allowlist. Ob ein anderes Konto einem Administrator gehört, sagt dann die Berechtigungs-API der Schranke (Scope
`permissions:read`); was die letzte Anmeldung aus ihm machte, bleibt als Hinweis, falls die Schranke nicht antwortet. Aus
(die Vorgabe) zählt ein `Remote-Permissions` nicht: Ein Proxy der Schranke vor ihren Berechtigungen reicht einen vom
Client gesendeten durch.

## Endgültig löschen mit Freigabe

Mit `UNDERDOC_APPROVALS=on` brauchen endgültiges Löschen aus dem Papierkorb und das Leeren des Papierkorbs zusätzlich eine
**signierte Einmal-Freigabe der Schranke** (B-3): Der Go-Client der Schranke prüft sie (`VerifyApproval`), ihre ID
(`jti`) gilt einmal (Tabelle `approval_jti`).

1. Im Papierkorb **Delete for good** mit eingetipptem Namen (oder **Empty the trash** mit `Trash`). UnderDoc prüft zuerst
   alles: Besitzer oder Administrator, Browser-Sitzung, der Name, alles darunter darf weg.
2. Erst dann fragt UnderDoc die Schranke (`<app>.object.purge` mit Objekt und Titel, oder `<app>.trash.empty` mit der Zahl
   der Einträge und einem **Stichtag**) und schickt den Browser auf die Seite der Schranke. Dort vergleicht die Person den
   Code und bestätigt mit einem Step-up.
3. Die Schranke schickt den Browser zurück an `/approvals/return`. Zurück kommt nur der Browser, der gefragt hat (ein
   Cookie mit dem Zustand, verglichen mit dem, den die Schranke zurückgibt, und dem, den UnderDoc behalten hat), nur das
   Konto, das gefragt hat, einmal.
4. UnderDoc holt die Bestätigung ab, prüft die Aktion, prüft dann die Bestätigung (diese Aktion, diese Felder, diese
   Person, dieser Browser, noch nicht verbraucht) außerhalb jeder Transaktion, da die Schlüssel der Schranke abgerufen
   werden können (T-40); dann sperrt es, was gelöscht wird, **prüft erneut**, löscht und verbraucht die Bestätigung in
   derselben Transaktion: Sie ist genau dann verbraucht, wenn das Löschen festgeschrieben wird, und ein Löschen, das
   scheitert, verbraucht nichts. Ein Löschen, das die Prüfung auf dem Rückweg
   ablehnt, verbraucht keine Bestätigung; das Leeren nimmt nur, was bis zum Stichtag gelöscht wurde, nie, was danach kam
   (B-6). Der Stichtag kommt von der Uhr der Datenbank, die auch die Löschzeitpunkte setzt, und würde mehr gelöscht, als
   die Bestätigung nennt, wird nichts gelöscht (B-7). Die Bestätigung nennt auch den Hash der IDs, die gehen (Feld `ids`,
   SHA-256 der sortierten IDs): Würden andere gehen, eine zurückgeholt und eine andere inzwischen gelöscht, geht ebenfalls
   nichts (B-8).

Ohne die Einstellung bleibt endgültiges Löschen wie bisher: Besitzer oder Administrator, im Browser, mit eingetipptem
Namen.

<a id="ein-neuer-schluessel-der-schranke"></a>
## Ein neuer Schlüssel der Schranke

UnderDoc handelt in der Schranke mit dem Automationsschlüssel seines Dienstkontos. Bekommt die Schranke neue Schlüssel
(ein neuer Schlüssel des Dienstkontos oder ein Schlüsselbruch der Schranke, TinySesam T-111 und T-72), sind der alte
Schlüssel von UnderDoc und jeder noch nicht benutzte Anmeldelink sofort ungültig (B-8). Bis UnderDoc den neuen Schlüssel
hat, antwortet die Schranke mit 401: Die Benutzer zeigen *the gate refuses UnderDoc's key*, ein neuer Link, eine Sperre in
der Schranke, ein Zurücksetzen und endgültiges Löschen mit Freigabe antworten ebenso (502), und das Log von UnderDoc
meldet es als Fehler. Das ist keine Schranke, die nicht antwortet: Erneut versuchen hilft nicht. Welche Rollen ein Konto
in der Schranke hat, ist so lange unbekannt; Delegierte und Gruppen-Admins sperren dann nur (in UnderDoc).

1. Der Betreiber erzeugt in der Schranke einen neuen Automationsschlüssel für das Dienstkonto von UnderDoc.
2. Er legt ihn in die Datei von `UNDERDOC_GATE_SERVICE_KEY_FILE` (Modus 0600, sonst nichts darin) und startet UnderDoc neu;
   der Start prüft ihn ([unten](#einstellungen)).
3. Vorher ausgegebene, noch nicht benutzte Einladungen und Anmeldelinks sind ungültig: Wer sich noch nicht angemeldet hat,
   bekommt einen neuen Link (*New sign-in link*) oder wird neu eingeladen.

## Konten, die es schon gibt

Die Konten-API der Schranke zeigt UnderDoc nur die Konten, die es selbst angelegt hat. Bestehende Konten übergibt der
**Betreiber der Schranke** an UnderDoc (`tinysesam accounts adopt --app underdoc …` oder *Take over for …* im Panel der
Schranke). Danach:

```bash
underdoc account [--tenant <id>] adopt [--dry-run]                # ein Konto je Konto, das die Schranke UnderDoc zeigt
underdoc account [--tenant <id>] add <remote-id> <login> <name>   # ein Konto, gebunden an eine dauerhafte ID, für einen Import
underdoc account [--tenant <id>] list                             # alle Konten mit ID, Herkunft und Marke
```

Beide binden nur über die dauerhafte ID und geben keine Administratormarke; eine schon gebundene ID behält ihr Konto.

## Einstellungen

| Einstellung | Bedeutung | Vorgabe |
|---|---|---|
| `UNDERDOC_GATE_URL` | Die eigene Adresse der Schranke, ihre `base_url`: Die Aufrufe gehen direkt dorthin, nicht über den Proxy von UnderDoc. https, reines http nur zur eigenen Maschine | keine |
| `UNDERDOC_GATE_SERVICE_KEY_FILE` | Eine Datei, die den Automationsschlüssel des Dienstkontos von UnderDoc in der Schranke enthält und sonst nichts (Modus 0600). Nie der Schlüssel selbst in der Umgebung und nie in einem Log | keine |
| `UNDERDOC_GATE_APP` | Die ID von UnderDoc in den `apps` der Schranke | `underdoc` |
| `UNDERDOC_ACCOUNTS_ROLES` | Die Rollen, die UnderDoc einer eingeladenen Person gibt, durch Kommas getrennt, ein Teil der Allowlist der Schranke. Gesetzt, schaltet sie die Konten ein | keine: aus |
| `UNDERDOC_APPROVALS` | `on`: endgültiges Löschen wartet auf eine Freigabe der Schranke | aus |
| `UNDERDOC_DELEGATE_ROLE` | Die Rolle der App, die einen delegierten Administrator macht | `underdoc-delegate` |

**Beim Start** fragt UnderDoc die Schranke, was sein Schlüssel darf (`GET /auth/api/provisioning`), und startet nicht, wenn
die App eine andere ist, ein Scope fehlt (`users:read`, `users:invite`, `users:disable`; `users:reset` schaltet das
Zurücksetzen ein), eine Rolle aus `UNDERDOC_ACCOUNTS_ROLES` nicht auf der Allowlist der Schranke steht oder eine davon die
Freigeber-Rolle, eine Rolle von Administratoren oder die des Auditors ist. Folgen die Stufen der Verwaltung den
Berechtigungen der Schranke (`UNDERDOC_GATE_PERMISSIONS=on`), fragt es zusätzlich die Rollen-API der Schranke, was jede
Rolle trägt (`GET /auth/api/apps/underdoc/permissions`, TinySesam 0.40.0, Scope `permissions:read`), und startet nicht,
wenn eine Rolle aus `UNDERDOC_ACCOUNTS_ROLES` `underdoc.administer`, `underdoc.accounts` oder `underdoc.audit` trägt
oder die Rollen-API nicht wie erwartet antwortet (eine ältere Schranke, ein Fehler, die Zuordnung einer anderen App):
Eine Rolle für die Eingeladenen macht nie Administratoren oder Auditoren (T-131). **Vor jeder Einladung** fragt es die
Rollen-API erneut (T-158), ohne Cache: Eine Berechtigung, die der Betreiber einer solchen Rolle nach dem Start gegeben
hat, verweigert die nächste Einladung (409, mit Rolle und Berechtigung), ebenso eine Rollen-API, die nicht antwortet
(502, fail closed). Beides erreicht die Konten-API der Schranke nicht; jedes ist eine Warnung im Log des Servers und ein
Eintrag `invitation refused` im Audit-Log. Ist die Berechtigung wieder von der Rolle genommen, gehen Einladungen ohne
Neustart weiter. Offen bleibt nur der Augenblick zwischen dieser Abfrage und dem Anlegen des Kontos in der Schranke.
Konten und Freigaben brauchen die Datenbank.

**In der Schranke** richtet der Betreiber die App so ein, wie es die Doku der Schranke sagt. Die Schranke, die UnderDoc
mitbringt ([sign-in.de.md](sign-in.de.md#das-eingebaute-gate)), hat das in ihrer Konfigurationsdatei
[`deploy/gate/tinysesam.toml`](../../deploy/gate/tinysesam.toml), Abschnitt `[apps.underdoc]`: das Dienstkonto
`svc-underdoc`, die Allowlist `underdoc-user` (nie eine Rolle von Administratoren), die Scopes, die Freigeber-Rolle
`underdoc-admin` (die Administratoren von UnderDoc, ADR-35), die Rücksprungadresse der Freigaben und die beiden Typen
`underdoc.object.purge` und `underdoc.trash.empty` mit ihren Feldern. Eine Schranke vor mehreren Anwendungen bekommt
denselben Abschnitt in ihre eigene Konfiguration.

UnderDoc selbst spricht mit der Schranke nur HTTP und nutzt ihren Go-Client, nie die Python-API von TinySesam. Der Test
dieses Repos fährt genau diese Datei im veröffentlichten Abbild der Schranke (`scripts/check-gate.sh`, in
`scripts/check-services.sh`): Konten-API, Zurücksetzen des Zugangs und Freigaben an der eigenen Adresse der Schranke
durch ihren Proxy über TLS, dazu den Start von UnderDoc, der dort seinen Schlüssel prüft.

## Das Protokoll

Jeder dieser Vorgänge ist eine Zeile im Protokoll (ADR-11), mit der dauerhaften ID, die UnderDoc der Schranke als die
Person nannte, für die es handelte: `invited`, `sign-in link`, `locked`, `unlocked`, `access reset`, `account added`
(Kommandozeile und adopt) und `deleted for good` mit *confirmed in the gate*. Ein Anmeldelink steht nie darin.
