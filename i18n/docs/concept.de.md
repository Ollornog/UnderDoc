# Konzept von UnderDoc

<p><a href="../../docs/concept.md">English</a> · <b>Deutsch</b></p>

Stand: Vorschlag. Entscheidungen stehen in [`backlog/`](../../backlog/); widersprechen sich beide, gilt der Backlog.

## Ziel

Alles Wissen liegt an einem Ort. Seiten bestehen aus Blöcken, die sich immer als Markdown exportieren lassen, Medien werden
nur eingebettet, und jeder Fakt hat genau eine Quelle.
Wer Excel will, behält Excel auf einer Freigabe, und das Web zeigt dieselbe Datei.

## Grundsätze

Jede Funktion wird vor dem Bau an diesen geprüft, siehe [ADR-17](../../backlog/ADR-17-guiding-principles.md).

- **Dieselbe Aktion, dieselbe Reaktion, überall.** Ein Klick öffnet nur dieses, Strg mit Klick ergänzt eine Auswahl, ein
  Klick auf etwas mit Kindern öffnet sie, und ein Rechtsklick öffnet das Menü dessen, was unter dem Zeiger liegt.
- **Alles ist ein Objekt** mit stabiler ID, eigener Adresse und einer Möglichkeit, es anderswo einzubetten, bis hinunter zu
  einer Tabelle oder einem Absatz in einer Seite ([ADR-18](../../backlog/ADR-18-object-ids-and-addresses.md)).
- **Eine Quelle je Fakt,** auch für Teile eines Dokuments: einbetten, nie kopieren.
- **Handy und Desktop sind gleichrangig,** mit denselben Objekten und Aktionen und je einem eigenen Layout.
- **Später gebaut heißt ausgegraut, ausgeschaltet heißt weg.**

## Kernidee: Dokumente mit einem Eigentümer, Ordner ordnen sie nur

Ein Dokument hat eigene Identität, Typ, Rollen und Versionen. Wo es liegt, ist eine eigene Ebene: Ein Dokument zu
verschieben ändert, wo es erscheint, nicht, was es ist. Siehe [ADR-13](../../backlog/ADR-13-documents-and-folders.md) und
[ADR-15](../../backlog/ADR-15-workspace-of-typed-documents.md).

- **Rollen:** ein Eigentümer, dazu Verwalter, Bearbeiter, Kommentierende und Lesende, je Person, Gruppe, ganzem Mandanten
  oder Link, an jedem Objekt ([ADR-29](../../backlog/ADR-29-roles-on-groups-and-persons.md)).
- **Seiten liegen als Blöcke in der Datenbank**, jeder mit eigener ID, und Markdown ist der Weg hinein und hinaus
  ([ADR-19](../../backlog/ADR-19-pages-in-the-database.md)). Eine Excel-Datei bleibt die exakte Datei, unter ihrem Hash
  abgelegt. Jede Version bleibt erhalten.
- **Wer was sieht, vor den Rollen:** geteilte Sammlungen für alle Angemeldeten, private für ihren Benutzer, und für alle
  anderen Bearbeiten, Kommentieren oder Lesen, vererbt nach unten im Baum
  ([ADR-20](../../backlog/ADR-20-who-sees-what-before-roles.md)), bis die Rollen aus ADR-29 die Stufe für alle anderen
  ersetzen.
- **Die Freigabe ist eine Projektion:** Ausgewählte Ordner erscheinen als echte Dateien. Änderungen von dort werden neue
  Versionen.
- **Weg hinaus:** `underdoc export` schreibt jederzeit alles als normale Dateien.

```mermaid
flowchart LR
    win[Windows, Excel, LibreOffice] <-- SMB --> share[Share: real files]
    share <-- watcher --> docs
    folder[Folder source, read-only phase] --> docs
    editor[Web editor, later] --> docs
    docs[(Documents, roles, versions)] --- tree[(Workspace tree)]
    ext[Databases, Baserow, REST] --> cache[(Cache and index)]
    docs --> web[Web: wiki, notes, folders]
    tree --> web
    cache --> web
    docs --> public[Public sharing]
    docs --> out[API, exports, reports]
```

## Einbetten: Seiten verweisen nur auf ihre Quellen

| Objekt | Quelle der Wahrheit in der Nur-Lese-Phase | Einbettung in Markdown (Vorschlag) |
|---|---|---|
| Seite | `.md`-Datei mit `id:` im Front Matter | `[[Page]]`, aufgelöst über die ID |
| Datei | Datei im Ordner | `![[plan.pdf]]` |
| Excel-Tabelle | Benannte Tabelle in einer `.xlsx` | `::sheet{file="tower.xlsx" table="dimensions"}` |
| Snippet | Datei `_snippets/customers.sql` | `::snippet{id="customers"}` |
| Wert | `_values.yaml`, wahlweise eine benannte Excel-Zelle | `{{tower.height}}` erscheint als „50 m“ |
| Quelle, Ansicht | `_sources/*.yaml`, Zugangsdaten nur aus der Umgebung | `::view{id="open-tickets"}` |
| Native Liste | Datenbank, im Web bearbeitbar | `::view{list="contacts" filter="customer=4711"}`, `{{customers:4711.phone}}` |
| Passwort | Verschlüsselter Speicher, nie in Markdown | `::secret{id="router-admin"}` |

- **In der Nur-Lese-Phase kommt alles aus einer Ordnerquelle**, eine einzige Quelle funktioniert also ohne Editor.
- **Jedes Objekt zeigt „verwendet in“.** Das macht eine Änderung vorhersehbar.
- **Ein fehlender Wert ist ein sichtbarer Fehler** plus ein Eintrag in einer Liste kaputter Verweise, nie eine stille Lücke.
- Eine Ansicht kann ihr SQL aus einem Snippet nehmen, sodass Doku und Tabelle eine Abfrage teilen.
- Das Einbetten hat eine Tiefengrenze und erkennt Kreise.
- „Meine Notizen“ ist eine private Sammlung je Benutzer.

## Ideen aus anderen Werkzeugen

Nur Konzepte. Kein Code, Text, Übersetzung oder Material aus diesen Werkzeugen, siehe
[ADR-1](../../backlog/ADR-1-build-instead-of-fork.md).

| Idee | Gesehen in | In UnderDoc |
|---|---|---|
| Notizbuch, Abschnitt, Seite | OneNote | Oberster Ordner, Ordner, Seite. Keine freie Platzierung auf der Seite |
| Inhaltsverzeichnis neben der Seite | Outline, Docmost | M-1 |
| Backlinks | Outline | M-1 |
| Suchfeld auf `/` und Strg+K | Outline | M-1, eine Befehlspalette in M-12 |
| Zuletzt geändert | Outline | M-1 |
| Seitenverlauf und Wiederherstellen | Outline, Docmost, OneNote | M-2 |
| Öffentliche Freigabelinks | Outline, Docmost | M-5 |
| Kommentare | Outline, Docmost | M-5 |
| Favoriten, zuletzt angesehen | Outline | M-16 |
| Slash-Menü, Vorlagen | Outline, Docmost | M-8 |
| Schnellnotizen ohne Ortswahl | OneNote | M-8 |
| Diagramme in der Seite | Docmost | Mermaid in M-3, Zeichnen in M-11 |
| Durchsuchbare Tags, Text in Bildern | OneNote | M-12 |
| Sammlungen über einem meist offenen Baum | OneNote | M-14 |
| Dokumente nebeneinander | Code-Editoren | M-15 |
| Tabs mit Suche auf der Seite, Quelltextansicht und Wortzahl | Texteditoren | M-15 |
| Schnellnotizen als Karten auf einer Pinnwand | Google Keep | M-8 |
| Kanban-Board | Viele | M-6 |
| IP-Adressen, VLANs und Geräte | NetBox | M-23 |
| Lesezeichen mit Import aus dem Browser | Browser | M-25 |
| News aus abonnierten Feeds | Feedreader | M-26 |
| Ein Assistent neben dem offenen Dokument | Viele | M-13 |
| Erwähnungen mit Posteingang | Confluence | M-16 |
| Kalender im Wiki | Confluence | M-18, als Ansicht vorhandener Daten |
| Review, Kommentare und Issues zu Änderungen | Code-Forges | M-20, auf der Forge selbst |
| Seiten unter Seiten | Outline, Confluence | M-14, für jeden Dokumenttyp |
| Website-Baukasten aus Abschnitten | Google Sites | M-21 |

## Arbeitsbereich

Eine kleine Hülle hält alles, und Module stecken darin ([ADR-14](../../backlog/ADR-14-one-topic-at-a-time.md)). Varianten
werden als Mockups durchgeklickt, bevor etwas davon gebaut wird (T-5), und die Wahl steht in
[ADR-16](../../backlog/ADR-16-how-the-workspace-works.md).

Drei Ansichten auf eine Menge von Objekten ([ADR-15](../../backlog/ADR-15-workspace-of-typed-documents.md)):

| Ansicht | Zeigt | Beispiel |
|---|---|---|
| **Arbeitsbereich** | Meine Sammlungen und Hierarchie, so angeordnet, wie ich will | Eine Seite mit einer Tabelle und einer Excel-Datei darunter |
| **Dateien** | Die Ordnerstruktur auf der Platte oder Freigabe, nicht streng eins zu eins | Der Ordner mit den Bildern |
| **Ressourcen** | Was keinen Platz in einem Ordner hat, und jede Datenbank und Ansicht | Werte, Snippets, Verbindungen, externe Quellen |

- **Dokumenttypen:** Ordner, Seite, Tabelle, Aufgabenliste, Kanban-Board, Excel-Datei, PowerPoint-Datei, Video,
  Bildersammlung, Schnellnotizen, gespeicherte Suche, IP-Bereich, Geräteliste, Datenbankansicht, Datenbank und später
  Website. Jeder ist ein Modul.
- **Hierarchie:** Jedes Dokument kann Kinder haben. Ein Ordner ist ein Dokument ohne Inhalt, mit eigenem Symbol und mit
  Rollen wie jedes andere Dokument.
- **Drei Spalten:** Jede Ansicht nutzt nav1 für die Ansicht, nav2 für den Abschnitt und nav3 für die Liste. Ihre Ränder
  lassen sich ziehen, und eine Spalte schiebt die rechts von ihr. Nav1 und nav2 rasten ein auf Symbol, Symbol mit Text
  darunter, Text und Symbol mit Text daneben. Die privaten Ansichten und das Profil sitzen unten in nav1, und das Profil
  enthält die Einstellungen und die Verwaltung. Name, Neu und Suchfeld sitzen über den Spalten, und die Tabs teilen diese
  Zeile. Menüs schweben über den Listen, sodass sich darunter nichts verschiebt.
- **Eine Regel für Klicks:** In der Regel öffnet nav1 nav2, nav2 öffnet nav3, nav3 öffnet ins aktive Fenster. Alles hat
  sein eigenes Rechtsklick-Menü.
- **Sammlungen:** Favoriten sitzen in nav2, und „Sammlungen“ führt sie alle in nav3 auf, mit Sternen und Zahnrädern. Ein
  Klick öffnet nur diese, ein Doppelklick hält eine offen, und Strg mit Klick wählt mehrere, um sie zu verschieben oder
  zusammen zu öffnen. Offene stapeln sich in nav3. Dokumente öffnen sich von selbst bis zu einer festen Zahl von Kindern;
  ein geschlossenes zeigt, wie viele darin warten, und ein Hinweis unter dem Stapel nennt die Regel. Ein Plus fügt ein
  Dokument hinzu, das man dann an seinen Platz zieht.
- **Tabs:** Jedes Fenster hat einen allgemeinen Tab, immer als ersten, und eine Liste öffnet in den des aktiven Fensters.
  Das nächste Dokument ersetzt ihn, die älteren zeigen sich als Stapel mit einem Pfeil für die letzten 15, und Ziehen
  behält das Dokument als eigenen Tab. Ziehen sortiert Tabs, und sie rasten ein. Ein Rechtsklick bietet, was Code-Editoren
  bieten: andere schließen, rechts schließen, alle schließen, das Fenster schließen.
- **Fenster:** als Vorgabe eine Spalte. Einen Tab ins linke oder rechte Drittel eines Fensters zu ziehen öffnet dort eine
  neue Spalte, bis zu vier, mit Vorschau davor. Ein Fenster geht mit seinem letzten Tab, und das aktive hat oben eine
  Linie. Die Fenster und ihre Tabs stehen in der Adresse, sodass ein Neuladen oder ein geschickter Link dasselbe Layout
  öffnet; der Pfad ist das Dokument des aktiven Tabs, eine Datei der Ansicht Dateien eingeschlossen (`/o/<id>`).
- **Kopf:** Die Überschrift ist nicht Teil des Inhalts. Titel, Beschreibung, Daten und Tags sitzen darüber mit den
  Breadcrumbs.
- **Dokumentwerkzeuge:** alle auf einer Ebene unter den Tabs: Inhalt, Suche auf der Seite, Quelltextansicht, Teilen,
  Zahnrad und mehr, darunter eine Wortzahl.
- **Zahnrad am Dokument:** Inhaltsverzeichnis, Breite, Tags und Metadaten bleiben dahinter und werden je Dokument
  gespeichert. Das Inhaltsverzeichnis ist ein Marker, ein Seitenpanel oder verborgen. Die Breite ist schmal, breit oder
  voll, wobei voll den ganzen Platz im Fenster nutzt; wer ein Dokument nicht ändern darf, probiert dort eine andere
  Breite, was nichts speichert und mit dem nächsten Laden endet. Der Inhalt beginnt links, neben der Navigation.
- **Module:** Ein Administrator schaltet sie in der Verwaltung ein und aus, etwa Mail oder einen Dokumenttyp. Aus heißt
  weg, ohne dass Daten angefasst werden.
- **Neu:** landet immer in einer gewählten Sammlung oder in den Schnellnotizen, und Tippen reicht.
- **Privat:** Ansichten, die nur ihr Benutzer sieht, mit Aufgaben, Kalender, Stechuhr, Urlaubsplanung und Notizen, jede
  mit eigenen Listen in nav2.
- **Dateien** führt den eigenen Ordner des Benutzers, die Freigabe und später weitere Quellen auf. **Lesezeichen** und
  **News** sind eigene Ansichten.
- **Metadaten:** Name, Typ, beide Orte, wer es angelegt hat, wer es sehen kann und was es verwendet: externe und interne
  Links, interne Daten, Werte, Datenbanken. Sie wachsen mit jedem Modul.
- **Tags:** Jedes Objekt kann sie tragen, und ein Klick führt auf, was eines trägt.

## Zwei Arten von Daten

Manche Daten kann man einfach ändern: Ein Speichern wird zur aktuellen Version. Andere, etwa Code, brauchen jemanden, der
eine Änderung prüft und bestätigt. Die erste Empfehlung ist eine selbst gehostete Forge neben UnderDoc, etwa Forgejo,
sodass Review und Issues dort bleiben, statt hier nachgebaut zu werden, und niemand ein GitHub-Konto braucht (T-7).

## Reihenfolge der Arbeit

Ein Thema nach dem anderen. Jedes beginnt mit einem Gespräch mit dem Maintainer und endet mit seiner Abnahme. Nummern sind
IDs, keine Reihenfolge.

| Block | Meilensteine | Warum hier |
|---|---|---|
| 1. Lesen und erster Bau | M-1, M-28, M-14, M-15 | Das Vorhandene fertigstellen, dann Anmeldung, Konten, Sammlungen und Dokumente als Objekte mit einem ersten Teil der Hülle, dann den Rest der Hülle. M-28 zieht die Datenbank vor |
| 2. Fundament | M-2, M-3 | Datenbank, Versionen, Dateien und Excel, das größte technische Risiko, dann Werte und Snippets |
| 3. Menschen | M-5, M-16 | Rollen vor allem Geteilten oder Angeschlossenen, damit sie nicht nachträglich dazukommen |
| 4. Bearbeiten | M-6, M-8, M-10, M-20 | Zuerst Tabellen, die keine JavaScript-Werkzeugkette brauchen, dann der Editor, gemeinsames Arbeiten und Review |
| 5. Verbundene Daten | M-4, M-9, M-18, M-19 | Quellen unter echten Rollen, dann Bearbeiten an Ort und Stelle, Kalender und Formulare |
| 6. Hinein und hinaus | M-7, M-17 | API, Berichte, WebDAV, Import und Export |
| 7. Extras | M-21, M-11, M-12, M-13, M-22, M-23, M-24, M-25, M-26, M-27 | Website-Baukasten, Zeichnen, richtige Suche, KI, Mail, Netzdokumentation, privater Bereich, Lesezeichen, News, weitere Dateiquellen |

Die Reihenfolge darf sich zwischen den Themen ändern, nicht während eines. Vor allem M-12 kann vorrücken, sobald es genug zu
durchsuchen gibt.

## Bausteine

| Teil | Wahl | Grund |
|---|---|---|
| Server | Go | Ein Binary, starke Standardbibliothek |
| Nur-Lese-Oberfläche | `html/template`, HTMX, Designsystem C22 | Keine JS-Werkzeugkette, strenge CSP möglich |
| Markdown | goldmark mit eigenen Direktiven | Erweiterbar |
| Excel lesen | excelize | Liest gespeicherte Ergebnisse, rechnet selbst nichts |
| Datenbank | Postgres | Native Listen, Volltextsuche, viele Schreibende |
| Anmeldung | TinySesam als Gate davor | OIDC, SAML, LDAP, Gruppenzuordnung, unabhängig von der Sprache |
| Editor | CodeMirror 6 mit Live-Vorschau (ADR-21); Yjs und Hocuspocus für gemeinsames Bearbeiten später (ADR-26) | Vorhandene Teile, Lizenz jedes Pakets prüfen |
| Excel im Browser (optional, später) | Collabora über WOPI | Erst seine Grenzen prüfen |
| Review und Issues (optional, später) | Forgejo als eigener Dienst, zu entscheiden in T-7 | Selbst gehostet, mit API |

## Excel und die Freigabe

- **Desktop-Excel auf SMB kennt kein gemeinsames Schreiben.** Eine Person schreibt, andere lesen. Echtes paralleles
  Arbeiten braucht native Listen oder den späteren Weg im Browser.
- **Bearbeiten beginnt im Ordner.** Öffne die Datei in Excel oder LibreOffice. Das Web zeigt ihren Pfad mit einem Knopf zum
  Kopieren.
- **Office speichert über Umbenennungen.** Der Wächter wartet auf Ruhe, ignoriert Temp- und Sperrdateien (`~$…`,
  `.~lock.…#`), prüft das ZIP vor dem Lesen und zeigt bei Fehlern die letzte gute Version. Die Inode ist keine Identität.
- **Verschieben im Explorer:** Derselbe Hash an neuem Pfad gilt als Verschieben desselben Dokuments, alles andere als
  „verwaist“.
- **Adressen:** Benannte Tabellen und Zellen sind stabil, `A1:D20` verrutscht.
- **Nicht von Excel geschriebene Dateien** haben vielleicht keine gespeicherten Formelergebnisse, was die Oberfläche
  kennzeichnet.
- **Versionsverlauf:** Der Server behält eine Kopie jeder Änderung, die einer bloßen Freigabe fehlt. Siehe
  [Versionen und Audit](#versionen-und-audit).
- **Der Wächter sieht nur lokale Platten.** Eine lokale Samba-Freigabe nutzt inotify, ein entfernter Dateiserver Polling.
- **Grenze:** Wer die Freigabe nicht erreicht, kann nur lesen und herunterladen, bis das Bearbeiten an Ort und Stelle
  kommt.

## Listen

- **Jede Liste hat eine Quelle der Wahrheit:** native Liste, Excel-Datei oder externe Quelle, nie zwei. Der Wechsel von
  Excel zu nativ ist ein einmaliger Import.
- **Feldtypen:** Text, Zahl, Datum, Auswahl, E-Mail, Telefon, Datei und **Links zu anderen Listen**.
- **Bearbeiten im Web von Anfang an**, als bewusste Ausnahme von „erst nur lesen“, mit serverseitig gerenderten Formularen
  und HTMX.
- **Für Excel-Nutzer:** ein geplanter Export auf die Freigabe, als schreibgeschützte Kopie gekennzeichnet, ohne Weg zurück.
- **Speicherung:** ein JSONB-Datensatz je Zeile plus eine Verknüpfungstabelle, mit Verlauf für jede Änderung.
- **Personenbezogene Daten:** Rechte je Liste, Audit-Protokoll, Löschen, das Verlauf und Exporte einschließt,
  Aufbewahrung von Sicherungen.
- **Bewusst kein CRM:** keine Vertriebspipeline, keine Mailkampagnen.

## Diagramme

- **Mermaid** lebt als Text im Markdown, ausgeliefert von unserem eigenen Ursprung.
- Werte und Snippets funktionieren in Diagrammen: Ein eingebetteter Wert wird vor dem Rendern ersetzt und escaped.
- Für Netztopologien ist `flowchart` mit `subgraph` die stabile Basis, denn `architecture-beta` ist noch Beta.
- **Entschieden am 2026-11-24 (T-3):** Die Inline-Stile von Mermaid widersprechen der strengen CSP, daher zeichnet Mermaid in
  einem abgeschotteten, sandboxed Frame, und der Arbeitsbereich zeigt das Ergebnis als Bild
  ([parts.md](../../docs/parts.md#diagrams)). D2 bleibt die Rückfallebene, da es auf dem Server rendert.
- **Mindmaps** sind die `mindmap` von Mermaid, auf dieselbe Weise gezeichnet ([parts.md](../../docs/parts.md#mind-maps),
  T-100).
- **Später:** Zeichnen über Excalidraw und draw.io, als Dateien im Ordner gespeichert.

## Passwörter im Text

- **Der Wert kommt nie ins Markdown.** Er läge sonst im Klartext auf der Freigabe, in der Suche, in Versionen, Exporten und
  Sicherungen. Der Text enthält nur den Verweis `::secret{id="…"}`.
- **Speicherung:** verschlüsselt in der Datenbank mit einem Schlüssel aus der Umgebung: der Tresor aus ADR-23
  (AES-256-GCM der Go-Standardbibliothek, `UNDERDOC_SECRET_KEY`), ein Schlüssel für alles Versiegelte.
- **Eine Berechtigung je Passwort:** als Vorgabe wer seine Seite liest, je Passwort enger auf Personen und Gruppen
  (entschieden in ADR-7 am 2026-11-20; der Plan davor sagte, die Seite zu lesen reiche nie). Der Wert kommt auf Klick vom
  Server, nie im HTML der Seite, und jedes Aufdecken wird protokolliert. Gebaut: [secrets.md](../../docs/secrets.md).
- **Nie enthalten** in Suche, Exporten, Berichten, öffentlichen Freigaben oder der API.
- **Später:** eine Warnung, wenn Markdown aussieht, als enthielte es ein Passwort.
- **Ehrliche Grenze:** Wer Server und Schlüssel hat, kann alles lesen. Das ist bequeme Betriebsdokumentation, kein
  Tresor. Ende-zu-Ende-Verschlüsselung mit Gruppen ist nicht vorgesehen.

## Berechtigungen

- **Rollen gehören zum Objekt:** Eigentümer, Verwalten, Bearbeiten, Kommentieren, Lesen, an Personen, Gruppen, den ganzen
  Mandanten oder einen Link ([ADR-29](../../backlog/ADR-29-roles-on-groups-and-persons.md)). Alles unter einem Objekt erbt
  seine Rollen; es gibt nur das Erlauben, und enger heißt, die Vererbung zu brechen. Private Notizen bleiben privat, auch
  vor Administratoren.
- **Gruppen** sind lokal oder von OIDC oder dem Gate übernommen (dort nur lesbar) und verschachteln nicht.
- **Ein Verschieben ändert nur geerbte Rollen**, und die Oberfläche sagt das vorher. Das Eigentum lässt sich auf eine andere
  Person übertragen.
- **Administratoren verwalten Rechte, nicht Inhalte:** Sie sehen und ändern, wer welche Rolle hält, und lesen nur dort, wo
  sie eine halten.
- **Welcher Baum entscheidet (T-9):** der, in dem ein Objekt lebt; über Samba oder WebDAV freigegebene Ordner setzen eine
  Grenze, die die Oberfläche zeigt.
- **Zwei Türen, ein Modell:** Web und SMB müssen übereinstimmen. Die App ist die Quelle der Wahrheit und leitet die
  Samba-Rechte daraus ab. Eigentümer, Verwalter und Bearbeiter dürfen schreiben, Kommentierende und Lesende lesen, und
  Kommentieren gibt es nur im Web.
- **Unbelegt:** ob Rechte je Datei das Speichern von Office über Umbenennungen überstehen (T-1). Wenn nicht, fallen
  freigegebene Ordner auf Rechte je Ordner zurück, und die Oberfläche sagt das.
- **SMB kann kein OIDC.** Windows-Zugriff braucht eine Domäne (AD, Kerberos) oder ein eigenes Freigabepasswort je
  Benutzer. Ohne Domäne heißt das NTLMv2, das Microsoft als veraltet führt, obwohl es vorerst weiter funktioniert.
- **Einbetten umgeht nichts:** Ohne Recht an einer eingebetteten Ansicht sieht der Leser „Kein Zugriff“.
- **Öffentliches Teilen:** ein eigener Weg mit Token, optionalem Ablauf und Passwort. Alle eingebetteten Objekte werden
  aufgelistet und ausdrücklich freigegeben. Öffentliche Seiten zeigen nur eingefrorene Daten, nie eine Live-Abfrage.
- **Quellen:** Abfragen laufen nur auf dem Server, mit Nur-Lese-Konten, Zeit- und Zeilengrenzen und einer Erlaubnisliste
  der Ziele.

## Versionen und Audit

Wer was wann geändert hat, an jeder Tür, ab M-2. Siehe [ADR-11](../../backlog/ADR-11-versions-and-audit.md).

- **Was und wann:** Jede Änderung ist eine gespeicherte Version mit Hash, Pfad, Größe und Zeit. Gelöschte Dateien lassen
  sich wiederherstellen.
- **Wer:** Die App kennt den Benutzer bei Web, WebDAV und Check-out. Bei SMB protokolliert `vfs_full_audit` von Samba
  Benutzer, IP, Vorgang und Datei, und die App ordnet das der Version zu. Sonst sagt sie „Benutzer unbekannt“, statt zu
  raten.
- **Native Listen** führen einen Verlauf je Zeile.
- **Grenzen:** Schnelle Speicherungen können zu einer Version verschmelzen, und root auf dem Server kann das Protokoll
  ändern.
- **Personenbezogene Daten:** Die Aufbewahrung ist einstellbar, und Arbeitgeber müssen vor dem Einsatz ihre eigenen Regeln
  prüfen.

## Wege zu den Dateien

| Tür | Für wen | Grenzen |
|---|---|---|
| SMB mit Passwort je Benutzer | Windows im lokalen Netz | Nicht fürs Internet, ohne Domäne NTLMv2 |
| SMB in einer Domäne | Firmen, die den Beitritt erlauben | Braucht die Zustimmung ihrer IT |
| WebDAV über HTTPS, von der App geliefert | Außerhalb des Netzes, macOS, Linux, rclone | Der Windows-Dienst WebClient ist veraltet und standardmäßig aus |
| Check-out im Browser | Jeder, ohne Client | Von Hand: herunterladen, bearbeiten, hochladen |

| Plattform | Weg | Hinweis |
|---|---|---|
| Windows | SMB im Netz, sonst rclone mit WebDAV | |
| Linux | SMB oder WebDAV | |
| Android | Web, dazu eine Dateimanager-App mit WebDAV oder SMB | Keine Offline-Synchronisation |
| iOS | Web, dazu eine App mit WebDAV. Prüfen, ob die Dateien-App SMB erreicht | Keine Offline-Synchronisation |

Alle Türen enden im selben Rechtemodell. Siehe [ADR-10](../../backlog/ADR-10-file-access-doors.md).

## Betrieb

Eine Instanz je Kunde, keine Mandanten im Code. Das vermeidet die teuerste Fehlerklasse, Daten, die über Kundengrenzen
wandern. Webserver und Samba auf einem Host ist der einfachste Aufbau.

## Suche und KI, später

- **Suche:** Seiten, Dateiinhalte, Tabellen, Listen und zwischengespeicherte Ansichten, und nur, was der Leser lesen darf.
  Zuerst PostgreSQL, ein eigener Dienst nur, wenn Messungen es verlangen ([M-12](../../backlog/M-12-search.md)).
- **KI:** optional und standardmäßig aus, mit einem einstellbaren und womöglich selbst gehosteten Modell. Es schöpft nur aus
  dem, was der fragende Benutzer lesen darf, nennt seine Quellen und sieht nie Passwörter
  ([M-13](../../backlog/M-13-ai.md)).

## Risiken

1. **Umfang:** Das ist ein Wiki, ein Listenwerkzeug, ein Dateiserver und ein Kalender in einem, neben einer Code-Forge.
   Jeder Meilenstein muss für sich nutzbar sein, einer ist zur Zeit offen, und was ein gutes Werkzeug schon tut, bleibt
   dort (Issues, Groupware, CRM).
2. **Die SMB-Identität** ist je Umgebung anders.
3. **Die Freigabe neben einem Echtzeit-Editor:** Offene Sitzungen und Änderungen von außen kollidieren. Gelöst in M-10, bis
   dahin eine Sperre je Seite.
4. **Markdown-Hin-und-zurück:** Der Editor darf keine Direktiven verlieren. Vor M-8 testen.
5. **Freigabe und Speicher im Gleichschritt halten:** Die Projektion ist der heikelste Teil des Modells und braucht Tests
   für jeden Fehlerfall.
6. **Zwei Bäume:** Arbeitsbereich und Dateien können verwirren, und sie können bei Rechten auseinandergehen (T-9).
