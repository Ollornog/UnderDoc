# Zeiterfassung

<p><a href="../../docs/time-tracking.md">English</a> · <b>Deutsch</b></p>

Das Modul **Zeiterfassung** (`time`, standardmäßig aus, [modules.de.md](modules.de.md)) ist
[EightPerDay](https://github.com/Ollornog/EightPerDay), als Go-Bibliothek in einer festgehaltenen Version (`go.mod`)
eingebettet: Sein Kern hält die Daten, und seine eigene Weboberfläche läuft in UnderDoc. Nichts davon wird nach
UnderDoc kopiert.

## Wo es läuft

- Seine Oberfläche antwortet unter `/time/` (`internal/web/timetracking.go`), solange das Modul für den Mandanten an
  ist; aus, antwortet jede seiner Adressen mit 404, auch `/api/time/…`, und nichts wird gelöscht.
- Es läuft mit der Anmeldung von UnderDoc: Wer im Arbeitsbereich angemeldet ist, ist dort angemeldet, ohne eigene
  Anmelde-, Konto- oder Verwaltungsseite. Ohne die Anmeldung von UnderDoc antwortet nichts davon.
- Es läuft im Mandanten der Anfrage: Sein Speicher arbeitet auf dem Pool von UnderDoc, dessen Verbindungen
  `underdoc.tenant` tragen, sodass die Row-Level-Security die Mandanten trennt wie bei jeder anderen Tabelle.
- Seine Seiten dürfen nur von Seiten desselben Ursprungs gerahmt werden (`frame-ancestors 'self'`); die Seiten von
  UnderDoc erlauben Rahmen ihres eigenen Ursprungs (`frame-src 'self'`). Die Seiten folgen dem Thema des
  Arbeitsbereichs (`ud.theme`).

## Im Arbeitsbereich

Mit eingeschaltetem Modul sind **Zeit** und **Urlaub** im privaten Bereich von Nav1 die Zeiterfassung; ausgeschaltet
fehlen sie in Nav1. Ihre Liste in Nav3 nennt die Seiten von EightPerDay (das Blatt, die Woche nach Modus, alle
Arbeitgeber, Berichte und Export, Organisationen; die Urlaubsplanung unter Urlaub), und jede öffnet wie ein Dokument im
aktiven Fenster. Das Fenster zeigt die Seite in einem Rahmen desselben Ursprungs, in dem alles von EightPerDay wie
eigenständig funktioniert, seine Tab-Leiste eingeschlossen. Der Arbeitsbereich zeichnet seine Fenster als Ganzes neu,
deshalb lebt der Rahmen außerhalb davon, einer je Fenster, über die Stelle gelegt, die sein Tab freihält
(`assets/app/timetracking.js`); ein Neuzeichnen lässt ihn und das darin Getippte unverändert. Der Browsertest
`TestTimeTrackingInTheWorkspace` schaltet das Modul ein, erfasst per Maus und Tastatur eine Woche auf dem Blatt im
Rahmen und prüft, dass ein anderer Mandant nichts davon sieht.

## Mandanten, Organisationen und Personen

- **Der Mandant ist eine Organisation** in EightPerDay, mit der ID und dem Namen des Mandanten (`db.MapTenant`, beim
  Eintreten aktuell gehalten).
- **Ein Konto ist eine Person**: seine ID, wo EightPerDay sie annimmt (Buchstaben, Ziffern, `-` und `_`, bis 64),
  sonst `a-` und ein gleichbleibender Hash davon (`db.Person`).
- **Ein Administrator des Mandanten verwaltet die Organisation**: Die Abbildung gibt ihm einmal die Mitgliedschaft eines
  Administrators (ihre ID beginnt mit `ud-admin-`). Wer den Mandanten nicht mehr verwaltet, verliert diese
  Mitgliedschaft beim nächsten Eintritt in die Zeiterfassung, und sofort, wenn ein Administrator sie in UnderDoc
  entzieht (ADR-29): Sie endet am Vortag oder wird eine einfache Mitgliedschaft, wenn sie heute begann. Mitgliedschaften,
  die sich die Organisation selbst gegeben hat, und die, die die Abbildung vor dem 2026-11-19 angelegt hat, bleiben. Wer
  sonst zur Organisation gehört und wer sie außerdem verwaltet, entscheiden ihre Administratoren auf ihrer Seite in der
  Zeiterfassung und wählen unter den Konten des Mandanten.

## Privat und geführt zugleich

- **Privat**: Was eine Person für Arbeitgeber, Kunden oder eigene Arbeit erfasst, gehört nur ihr. Niemand sonst sieht
  es, auch Administratoren des Mandanten nicht; die Organisation liest nur ihre geführten Arbeitgeber
  (`Store.Managed`).
- **Geführt**: Ein Mitglied der Organisation erfasst die Zeit seiner Anstellung dort bei einem geführten Arbeitgeber.
  Ihre Administratoren sehen diesen Teil nach den Regeln von EightPerDay: Mitglieder, Pläne, Lohn, die Firmenfunktionen
  (Freigabe, Sicht der Vorgesetzten), die aus sind, solange sie nicht mit Verweis auf eine Betriebsvereinbarung
  eingeschaltet werden, und jedes Lesen der Daten eines Mitglieds landet in dessen Zugriffsprotokoll.
- Die Übersicht einer Person über alle Arbeitgeber, mit den Hinweisen zum Arbeitszeitgesetz, wird nur der Person selbst
  gezeigt.
- Eine abgegebene oder freigegebene Woche ist als Ganzes festgeschrieben: Stunden, Notizen, Projekte, die Angaben eines
  Tages (Ort, Kilometer, Bereitschaft) und seine Einnahmen ändern sich nur durch einen Änderungsantrag mit Begründung,
  über den die Organisation entscheidet. Der Kern lehnt die Angaben und Einnahmen eines gesperrten Tages selbst ab
  (`core.ErrLocked`), auch im Speicher von UnderDoc, und die Seite sagt dem Mitglied warum, statt zu scheitern
  (`TestTimeTrackingLockedDayIsTold`). Eine Notiz bei einem geführten Arbeitgeber sagt, dass die Organisation sie
  sieht.

## Datenbank

- Die Migrationen von EightPerDay laufen im eigenen Ablauf von UnderDoc nach dessen Migrationen, mit dem Präfix `time_`
  und der Einstellung `underdoc.tenant` erzeugt (`db.TimeOptions`), als Versionen ab 1001 in `schema_migrations`. Jede
  Tabelle bekommt danach einen Verweis auf `tenants`, wie jede Tabelle eines Mandanten. Die eigenen Migrationen von
  UnderDoc fassen diese Tabellen nie an.
- Der Wächter aus ADR-23 (`TestEveryTableKeepsTenantsApart`) liest sie wie jede andere Tabelle und schlägt fehl, wenn
  weniger als sechs gefunden werden; `TestNoTableShowsAnotherTenant` füllt sie, und `TestTenantsSeeNothingOfEachOther`
  geht auch durch die Tür „time tracking“ der Weboberfläche.
- Das Zugriffsprotokoll der Zeiterfassung lässt eine Zeile erst nach zwei Jahren los. Wird ein Mandant endgültig
  gelöscht (`PurgeTenant`), setzt die Transaktion `underdoc.tenant_erase` auf diesen Mandanten, was die Zeilen dieses
  einen Mandanten freigibt.

## Für den Kalender

`GET /api/time/absences?from=2026-01-01&to=2026-12-31` listet die Abwesenheiten der angemeldeten Person über alle ihre
Arbeitgeber, private und geführte, wie `core.CalendarAbsences` sie liefert: Art und ihr Name, Arbeitgeber, Tage, halbe
Tage, Status, ob sie als Urlaub zählen und ob die Art Gesundheitsdaten verrät, nie eine Notiz. Höchstens zwei Jahre auf
einmal. Das ist die Schnittstelle für den Kalender aus M-18; den Kalender selbst gibt es noch nicht.
