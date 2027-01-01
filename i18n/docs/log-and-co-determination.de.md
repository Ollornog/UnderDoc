# Protokoll, Betriebsrat und Datenschutz

Deutsche Übersetzung von [docs/log-and-co-determination.md](../../docs/log-and-co-determination.md); maßgeblich ist das
englische Original.

Was UnderDoc protokolliert, wer es liest und was ein Betreiber in Deutschland oder Österreich prüft, bevor er es in
einem Unternehmen betreibt ([T-44](../../backlog/T-44-log-classes-retention-audit-role-and-self-disclosu.md)). Die
Technik steht in [rights.md](rights.de.md#das-protokoll).

> **Keine Rechtsberatung.** Diese Seite nennt die Regeln, auf die ein Betreiber trifft, und wo sie nachzulesen sind,
> Stand Dezember 2026. Sie ersetzt weder Anwalt noch Datenschutzbeauftragte noch Betriebsrat. **Vor Veröffentlichung
> oder Einführung anwaltlich prüfen lassen, besonders für Österreich.** Gesetze, Rechtsprechung und die Listen der
> Behörden ändern sich; vor dem Verlassen darauf prüfen.

## Was UnderDoc bietet

| Punkt | Wie |
|---|---|
| Fünf Klassen mit eigener Aufbewahrung | `versions`, `audit`, `ai` (jede Nutzung des Moduls KI: Zweck, Modell, Größen, nie der Text, [ai.md](ai.de.md#das-log)) und `feeds` (was der Server für das Modul News abgerufen hat: Host und Anzahl, nie eine Adresse, [news.de.md](news.de.md)) 365 Tage, `access` 90 Tage als Vorgabe, je Mandant in Grenzen einstellbar; ältere Einträge werden stündlich gelöscht, die Löschung wird protokolliert |
| Sparsam als Vorgabe | Lesezugriffe von Personen sind aus; das Lesen eines Agenten ist nie ein Eintrag, nur die Markierung, was er gelesen hat |
| Eine Audit-Rolle getrennt vom Administrator | die Rolle `underdoc-audit` (oder die Berechtigung `underdoc.audit`) im Gate; liest das ganze Protokoll, die Lesezugriffe anderer nur innerhalb einer Freigabe durch zwei, ändert nichts; ein Administrator, der sie sich selbst gibt, steht im Audit (`audit role`) |
| Lesezugriffe nur für den Auditor | wer was gelesen hat (`access`), liest nur der Auditor; Administratoren und wer ein Objekt verwaltet lesen die übrigen Klassen (Versionen, Audit, KI, Feeds) und von den Lesezugriffen nur ihre eigenen (T-186) |
| Änderungen am Audit fallen auf | die Klasse `audit` ist je Mandant eine Hash-Kette; `underdoc log [--tenant <id>] check` findet einen geänderten Eintrag und einen außerhalb der Frist gelöschten, solange er jünger als 30 Tage ist (einen älteren innerhalb der eingestellten Frist sieht sie nicht), und nennt den Kopf der Kette, den der Betreiber außerhalb aufbewahrt (etwa beim Betriebsrat) und dem nächsten Prüfen mit `--head <seq>:<hash>` mitgibt, **mindestens alle 30 Tage**; den neuen Kopf erst nach einem grünen Lauf aufheben: nur so fällt eine neu geschriebene Kette auf. Frist und Prüfung rechnen das Alter eines Eintrags der Klasse ab seiner Aufnahme in die Kette, nicht ab seinem eigenen Datum: Ein rückdatierter Eintrag kann weder dahinter gelöschte junge Einträge verdecken, noch altert er beim Import sofort weg. Die Anwendung selbst ändert und löscht keinen Eintrag: Ihre Datenbankrolle liest und ergänzt nur, die Aufbewahrung läuft in Funktionen des Eigentümers, die nach der Uhr der Datenbank mindestens 30 Tage behalten; wer die Rechte des Eigentümers hat, kann es weiterhin, und der außerhalb aufbewahrte Kopf zeigt es ([rights.md](rights.de.md#die-kette-des-audits), ADR-41, ADR-46) |
| Pseudonymisiert für den Auditor, freigegeben von zweien | der Auditor liest die Einträge anderer unter einem Pseudonym; die Namen eines Zeitraums (optional eines Objekts oder Pseudonyms) zeigen sich 24 Stunden lang, nachdem eine zweite Person, eine Administratorin oder ein anderer Auditor, sie mit Grund freigegeben hat; nie wer gefragt hat, nie ein Agent; jeder Schritt ist ein Eintrag der Klasse `audit` (T-133, [rights.md](rights.de.md#das-protokoll)) |
| Lesezugriffe nur innerhalb einer Freigabe | wer was gelesen hat (`access`), liest der Auditor nur innerhalb einer solchen Freigabe, namentlich; außerhalb gar nicht, weder unter Pseudonym noch als Zahl, auch als Administrator; gelöscht wird dafür nichts (T-201) |
| Zugriffe auf das Protokoll werden protokolliert | jedes Lesen des Protokolls anderer durch Administrator oder Auditor und jede Abfrage nach Person, gleich durch wen (`log read`); eine Abfrage nach Person braucht einen Grund |
| Selbstauskunft | jede Person exportiert, was das Protokoll über sie enthält, als JSON oder CSV, im Reiter Rechte → Protokoll oder per `GET /api/log/mine?format=json\|csv`; der Export wird protokolliert (`log export`) |
| Keine Rankings | kein Bericht nach Person, kein Aktivitätswert, keine Bestenliste |
| Agenten | die Aktion eines Agenten ist ein Eintrag der Person, für die er handelt, als Agent markiert und für diese Person sichtbar |

**Die Fristen der Klassen gelten nur für das Protokoll.** Die Versionen der Inhalte behalten ebenfalls Autor und
Zeitpunkt und werden davon nicht gelöscht: Seitenversionen bleiben mit der Seite, Dateiversionen werden ausgedünnt
([files.md](files.de.md)), als Vorgabe bleibt je Woche eine dauerhaft.

**Wer ein Objekt verwaltet, liest, was damit geschah, nicht wer es tat.** Wer ein Objekt verwaltet, liest die Einträge
dazu; Einträge anderer zeigen Zeit, Aktion und Objekt, ohne wer sie schrieb und ohne ihr Detail, das Personen nennt,
auf jeder Seite und auch für ein einzelnes Objekt. Die eigenen Einträge bleiben vollständig. Wer es tat, ist ein Lesen
nach Person: Es braucht einen Grund und wird protokolliert (`log read`), wie das Lesen eines Administrators.
Administratoren lesen Einträge vollständig, Auditoren unter Pseudonymen und die Lesezugriffe anderer nur innerhalb
einer Freigabe. Diesen Kreis als Empfänger nennen und in der
Betriebsvereinbarung regeln, vor allem vor dem Einschalten der Lesezugriffe.

**Die Freigabe der Audit-Ansicht braucht zwei Personen.** Der Auditor beantragt mit Grund die Namen eines Zeitraums,
optional eines Objekts oder eines Pseudonyms; eine Administratorin oder ein anderer Auditor gibt sie frei, für 24
Stunden, fest. In der Betriebsvereinbarung nennen, wer freigibt (etwa ein Mitglied des Betriebsrats und die
Datenschutzbeauftragte). Die Schritte einer Freigabe und die Lesezugriffe auf das Protokoll erscheinen mit Namen (die
Lesezugriffe mit maskiertem Detail), und wer das Objekt einer Freigabe verwaltet, liest ihre Schritte nicht; ein
Lesezugriff über das Pseudonym einer Person steht in ihrer Selbstauskunft. Ein Eintrag unter Pseudonym nennt seine
Person mit keiner ihrer Kennungen, und wer die Lesezugriffe bestätigt hat, sehen nur Administratoren, alle anderen
Zeitpunkt und Fall. Eine Freigabe eines Objekts gilt für das, was beim Antrag und bei der Entscheidung darunter lag. Die Lesezugriffe
anderer zeigen sich nur innerhalb einer Freigabe, nie unter Pseudonym; eine Untersuchung von Lesezugriffen braucht also
eine Freigabe: Grund und Zeitraum, optional ein Objekt. Drei Grenzen gelten bewusst: Ist ein Pseudonym einmal
freigegeben, kennt der Auditor seine Person auch über die Freigabe hinaus; wo UnderDoc eine Person neben einem
Zeitpunkt zeigt (Versionen einer Seite), kann der Zeitpunkt ein Pseudonym zuordnen; beides betrifft nur die anderen
Klassen, nie die Lesezugriffe, da kein Lesezugriff anderer unter Pseudonym erscheint (T-201). Und in einem Mandanten,
dessen einzige Person zugleich Administrator und Auditor ist, kann niemand freigeben, dort bleiben die Namen verborgen
und die Lesezugriffe anderer ungelesen.

**Die Selbstauskunft** enthält die eigenen Einträge der Person, auch die ihrer Agenten, und die Einträge anderer, die
sie in einer bekannten Form nennen: in eine Gruppe aufgenommen oder herausgenommen, zum Administrator der Instanz
gemacht oder nicht mehr, gesperrt oder entsperrt, eine Rolle auf einem Objekt erhalten, zum Eigentümer gemacht, ihr
Protokoll gelesen. Nicht im Export: Ernennung zum Gruppen-Admin, neuer Anmeldelink, Zugangs-Reset, Einladung. Bei
Einträgen anderer steht `someone else` und was getan wurde, nie wer es tat oder wer sonst genannt ist; beim Lesen ihres
Protokolls steht, wann, nicht warum. Zeit, Aktion und Objekt-ID jedes Eintrags gehen immer hinaus. Kennungen Dritter
(Namen, Logins und E-Mail-Adressen in jeder Schreibweise, und was dort steht, wo das Protokoll ein Konto schreibt, auch
von einer eingeladenen Person, die sich nie angemeldet hat, oder einem inzwischen gelöschten Konto), als Freitext eingegebene Gründe und die Details von Objekten, die die Person heute nicht lesen darf, werden maskiert,
auch in den eigenen Einträgen der Person, und der Eintrag sagt `masked`; Titel von Objekten erscheinen nur, wo die
Person sie heute lesen darf. Unmaskiertes gibt es nur auf Antrag beim Verantwortlichen, der die Rechte der anderen
abwägt (Art. 15 Abs. 4 DSGVO). Der Kopf nennt, wie lange jede Klasse einen Eintrag behält.

**Der Export ist nicht die vollständige Auskunft nach Art. 15 Abs. 1 DSGVO.** Es fehlen Zwecke, Empfänger, Herkunft,
der Inhalt der Versionen und die Sicherungen, Einträge anderer in anderen Formen und Lesungen, die nach einem Objekt
statt nach der Person filterten. Der Verantwortliche antwortet binnen eines Monats (Art. 12 Abs. 3 DSGVO), zu Lesungen
mit Zeitpunkten und Zwecken; wer las, nur wenn für die Rechte der Person unerlässlich und nach Abwägung mit denen der
Lesenden (EuGH C-579/21).

**Der Eintrag zur Rolle verfällt:** `audit role` läuft mit der Aufbewahrung der Klasse `audit` ab wie jeder Eintrag;
die Rolle, die das Konto hält, bleibt. Nach einem Jahr hat ein langjähriger Auditor keinen Eintrag mehr; die Liste, wer
die Rolle hält, gehört ins Gate und in die Betriebsvereinbarung, nicht nur ins Protokoll.

**Was draußen bleibt:** Der Inhalt privater Notizen wird nie protokolliert; Öffnen und Ändern zählen einmal je Person,
Objekt und Stunde; das Lesen des Protokolls steht nicht in seiner eigenen Antwort. Die Details einer Sammlung oder
eines Ordners anzusehen ist kein Öffnen: Das Panel fragt `GET /api/objects/{id}/facts`, das die Daten und wer sie
sieht beantwortet, keinen Inhalt liefert und für keine andere Art antwortet.

**Was der Arbeitsbereich abruft.** Den Inhalt einer Seite gibt es nie ohne Eintrag (oder einen der laufenden Stunde),
deshalb ruft der Arbeitsbereich nur ab, was vor der Person steht: Einen Block in eine andere Seite zu verschieben ruft
diese Seite nicht ab (`"end": true`), ein Tab hinter einem anderen wird beim Öffnen des Arbeitsbereichs nicht geladen,
und ein Neuladen nach einer Änderung der Rechte oder dessen, wer schreibt, lädt allein die sichtbaren Seiten, die
übrigen erst, wenn die Person sich ihnen zuwendet. Eine sichtbare Seite, die nach der Stunde neu lädt, wird wieder
protokolliert, weil ihr Inhalt dann ausgeliefert wird.

## Zuletzt angesehen

Eine Person kann eine Liste **Zuletzt** dessen haben, was sie selbst geöffnet hat (T-220). Es ist eine eigene Liste, für
diese Person geführt, und sie entsteht nie aus dem Zugriffs-Log. Sie sagt je Person, was wann geöffnet wurde, und wer die
Datenbank betreibt oder ihre Sicherungen hat, kann das lesen. Darum entscheidet der Betrieb für die Instanz (T-225):

| `UNDERDOC_RECENTS` | Was passiert |
|---|---|
| `off` | nichts wird gespeichert, die Ansicht ist weg und das Profil sagt es; Vorhandenes wird beim Start des Servers gelöscht; ältere Sicherungen behalten es, bis sie verfallen |
| `optin` (Vorgabe) | nichts wird gespeichert, bis die Person es im Profil einschaltet; Listen von Personen, die das nie taten, werden beim Start gelöscht, in älteren Sicherungen bleiben sie bis zu deren Verfall |
| `on` | eine Liste wird geführt, bis die Person sie ausschaltet |

Vorgabe ist `optin`: Eine solche Aufzeichnung der Arbeit einer Person braucht eine Vereinbarung, wo ein Betriebsrat
mitbestimmt, und eine Instanz, die nie darüber nachgedacht hat, soll keine beginnen. Der Schalter der Person gilt
zusätzlich, und es zählt die strengere Seite. Administratoren sehen die Einstellung im Profil unter Module.

| Punkt | Wie |
|---|---|
| Was gespeichert wird | das Objekt und wann es zuletzt geöffnet wurde; höchstens 50 je Konto, der älteste fällt zuerst |
| Was einen Eintrag macht | eine Seite, Sammlung, einen Ordner oder eine Datei öffnen: aus einer Liste, über einen Link, die Suche, die Adresse beim Wechsel auf einen Tab oder mit Zurück und Vorwärts; nicht Neuladen, ein Panel (auch **Einstellungen** im Menü), das Verschieben eines Tabs oder was der Arbeitsbereich von selbst lädt |
| Wer sie sieht | die Person, in ihrer eigenen Sitzung im Browser. Kein anderes Konto, keine Administration, keine Prüfung und kein Agent mit einem Schlüssel der Person. Wer die Datenbank betreibt oder ihre Sicherungen hat, kann die Tabelle lesen wie jede andere |
| Wenn das Leserecht fehlt | ein Eintrag zeigt sich nur, solange die Person das Objekt lesen darf und es nicht im Papierkorb liegt |
| Leeren | **Liste leeren** in der Ansicht oder im Profil |
| Ausschalten | der Schalter im Profil; er leert die Liste sofort, und es wird nichts mehr gespeichert |

Die Anfrage, die einen Eintrag anlegt, trägt das Objekt im Rumpf, nicht in der Adresse, sodass das Log der Anfragen es
nicht nennt.

## Prüfliste für den Betreiber

1. Die Zwecke jeder Klasse benennen (Sicherheit, Nachvollziehbarkeit der Rechte, Verlauf der Inhalte) und die
   Rechtsgrundlage; bei berechtigtem Interesse die Abwägung aufschreiben. Zwecke festschreiben: keine Leistungs- oder
   Verhaltenskontrolle aus dem Protokoll; mit Betriebsrat nie ohne Vereinbarung, und auch sie muss Art. 5 und 6 DSGVO
   genügen.
2. Deutschland: vor dem Start mit dem Betriebsrat einigen, Betriebsvereinbarung oder Spruch der Einigungsstelle.
   Österreich: Betriebsvereinbarung, ohne Betriebsrat wo nötig die Zustimmung jeder Person (unten). Information allein
   ersetzt nie die Mitbestimmung.
3. Die Aufbewahrung je Klasse festlegen und je Klasse begründen; so kurz, wie der Zweck es erlaubt. Die Software
   erlaubt bis 3650 Tage; über ein Jahr braucht es einen konkreten Grund. Die Fristen erfassen weder Protokolle
   außerhalb von UnderDoc (Gate, Proxy, Container-Logs, Samba-Companion mit `UNDERDOC_SAMBA_AUDIT=all`) noch
   Sicherungen; auch dort Fristen festlegen.
4. Den Auditor (Mitglied des Betriebsrats oder Datenschutzbeauftragte) im Gate benennen, nicht den Administrator.
   Österreich: Ein Betriebsratsmitglied als Auditor darf in die Daten einzelner Beschäftigter nur mit deren Zustimmung
   Einsicht nehmen, soweit nicht das Gesetz ein unbeschränktes Einsichtsrecht gibt
   ([§ 91 Abs. 2 ArbVG](https://www.ris.bka.gv.at/NormDokument.wxe?Abfrage=Bundesnormen&Gesetzesnummer=10008329&Paragraf=91));
   sonst den Datenschutzbeauftragten benennen.
5. Lesezugriffe (`access`) aus lassen, solange die Vereinbarung sie nicht abdeckt; nur mit ihrer Bestätigung einschalten.
   Das Formular fragt nach dem Fall und nennt, was dafür bestätigt wird (die Oberfläche ist noch englisch):

   | Fall | Bestätigt wird |
   |---|---|
   | Deutschland, mit Betriebsrat | Eine Betriebsvereinbarung zur Protokollierung der Lesezugriffe liegt vor, oder ein Spruch der Einigungsstelle (§ 87 Abs. 1 Nr. 6 BetrVG). |
   | Deutschland, ohne Betriebsrat | Die Personen wurden informiert, bevor Lesezugriffe protokolliert werden, und die Rechtsgrundlage ist dokumentiert. |
   | Österreich, mit Betriebsrat | Eine Betriebsvereinbarung zur Protokollierung der Lesezugriffe liegt vor (§ 96 Abs. 1 Z 3 ArbVG, wo die Menschenwürde berührt ist, sonst § 96a ArbVG). |
   | Österreich, ohne Betriebsrat | Jede Person hat schriftlich zugestimmt, wo die Menschenwürde berührt ist (§ 10 AVRAG), und die Personen wurden informiert. |
6. Die Personen mit dem Hinweis unten informieren, bei der ersten Anmeldung und im Intranet; die Verwalter von
   Objekten unter den Empfängern nennen.
7. Die Schwelle für eine Datenschutz-Folgenabschätzung prüfen (unten), vor Beginn der Verarbeitung.
8. Keine geteilten Administratorkonten: Jeder Administrator meldet sich als er selbst an, damit das Protokoll sagt, wer
   was tat.
9. Das Protokoll ins Verzeichnis der Verarbeitungstätigkeiten aufnehmen, mit Aufbewahrung und Lesern.
10. Den Zugriffsprozess (unten) festhalten und den Personen sagen, wie sie ihre Selbstauskunft bekommen; eine
    Auskunftsanfrage binnen eines Monats beantworten (Art. 12 Abs. 3 DSGVO), denn der Export ist nicht die
    vollständige Auskunft.

## Deutschland und Österreich

| | Deutschland | Österreich |
|---|---|---|
| Mitbestimmung | [§ 87 Abs. 1 Nr. 6 BetrVG](https://www.gesetze-im-internet.de/betrvg/__87.html): technische Einrichtungen, die zur Überwachung von Verhalten oder Leistung geeignet sind; die Eignung genügt, Absicht ist nicht nötig (BAG, 1 ABR 16/23, 2024). Versionsverlauf und Audit zählen, nicht erst Lesezugriffe | [§ 96 Abs. 1 Z 3 ArbVG](https://ris.bka.gv.at/eli/bgbl/1974/22/P96/NOR40123095): Kontrollmaßnahmen, die die Menschenwürde berühren, brauchen die Zustimmung des Betriebsrats, die nichts ersetzt; [§ 96a ArbVG](https://ris.bka.gv.at/eli/bgbl/1974/22/P96a/NOR12097069): Personaldatensysteme brauchen eine durch die Schlichtungsstelle ersetzbare Zustimmung (entfällt, soweit die Verwendung nicht über Pflichten aus Gesetz, Kollektivrecht oder Arbeitsvertrag hinausgeht; § 96 gilt daneben). Das Audit liegt näher an § 96a, ein Lese-Protokoll nach Person womöglich an § 96 |
| Ohne Betriebsrat | die Personen informieren; die Rechtsgrundlage ist dokumentiert | [§ 10 AVRAG](https://www.ris.bka.gv.at/eli/bgbl/1993/459/P10/NOR12108893): wo die Menschenwürde berührt ist, die Zustimmung jeder Person; ohne schriftliche Vereinbarung über die Dauer jederzeit ohne Frist schriftlich kündbar |
| Rechtsgrundlage | Art. 6 Abs. 1 lit. b, c oder f [DSGVO](https://eur-lex.europa.eu/eli/reg/2016/679/oj) (Behörden bei ihren Aufgaben nicht lit. f); [§ 26 Abs. 1 Satz 1 BDSG](https://www.gesetze-im-internet.de/bdsg_2018/__26.html) ist keine tragfähige spezifischere Vorschrift ([BAG 8 AZR 209/21](https://www.bundesarbeitsgericht.de/en/?p=2065556) im Anschluss an EuGH C-34/21 zu hessischem Recht), außer wo die Verarbeitung ein gesetzliches Recht der Arbeitnehmervertretung erfüllt ([BAG 1 ABR 14/22](https://www.bundesarbeitsgericht.de/entscheidung/1-abr-14-22/)); Kollektivvereinbarungen: § 26 Abs. 4 BDSG; eine Betriebsvereinbarung muss selbst Art. 5, 6 und 88 Abs. 2 DSGVO genügen (EuGH C-65/23, 2024) | Art. 6 DSGVO; das DSG hat keine eigene Regel für Beschäftigte: die Betriebsvereinbarung ist arbeitsrechtliche Voraussetzung, die Grundlage nach Art. 6 wird daneben dokumentiert |
| Folgenabschätzung | [DSK-Liste Nr. 8](https://datenschutz-hamburg.de/fileadmin/user_upload/HmbBfDI/Datenschutz/Informationen/DSFA_Muss-Liste_fuer_den_nicht-oeffentlicher_Bereich_-_Stand_17.10.2018.pdf): umfangreiche Verhaltensdaten von Beschäftigten, nutzbar für Bewertungen mit Folgen | [DSFA-V § 2](https://www.ris.bka.gv.at/eli/bgbl/ii/2018/278/P2/NOR40209192): Überwachung (Abs. 2 Z 3) verlangt das Ziel der Überwachung und zusätzlich einen Fall der lit. a bis h (a: über Netzwerke erfasste Daten); Beschäftigte (Abs. 3 Z 4) zählen nur mit einem zweiten Kriterium. Liegt eine Betriebsvereinbarung oder Zustimmung der Personalvertretung vor, verlangt die Verordnung im Beschäftigungsverhältnis nicht schon deshalb eine Folgenabschätzung; die allgemeine Prüfung nach Art. 35 Abs. 1 DSGVO bleibt ([Erläuterungen der DSB](https://dsb.gv.at/sites/site0344/media/downloads/erlaeuterungen_zur_dsfa-v.pdf)). Die Ausnahme der DSFA-AV für die Zugriffsverwaltung (A07) deckt Versionsverlauf und Lesezugriffe nicht sicher ab |
| Betriebsrat liest | [§ 79a BetrVG](https://www.gesetze-im-internet.de/betrvg/__79a.html): der Betriebsrat wahrt beim Lesen den Datenschutz; Verantwortlicher bleibt der Arbeitgeber | § 91 Abs. 2 ArbVG: Daten einzelner Beschäftigter nur mit deren Zustimmung, soweit nicht das Gesetz ein unbeschränktes Einsichtsrecht gibt |
| Öffentlicher Dienst, Kirchen | [§ 80 Abs. 1 Nr. 21 BPersVG](https://www.gesetze-im-internet.de/bpersvg_2021/__80.html) bzw. Landesrecht statt BetrVG; für Kirchen gelten eigene Regeln | für den öffentlichen Dienst und die Kirchen gelten eigene Regeln |

**Folgenabschätzung, eine Schwellenhilfe:** vor Beginn prüfen (Art. 35 Abs. 1 DSGVO); Beschäftigte gelten als
schutzbedürftig; gegebenenfalls den Standpunkt der Beschäftigten oder ihrer Vertretung einholen (Art. 35 Abs. 9
DSGVO). Wahrscheinlich nötig, wenn Lesezugriffe protokolliert werden, wenn das Protokoll nach Person ausgewertet wird
oder wenn viele Personen lange protokolliert werden; mit den Vorgaben (Lesezugriffe aus, Audit für die Sicherheit, ein
Jahr) im kleinen Team wahrscheinlich nicht. In jedem Fall entscheiden und begründen.

**Aufbewahrung:** Die DSGVO verlangt so kurz, wie der Zweck es braucht (Art. 5 Abs. 1 lit. e), und nennt keine Zahl.
Anhaltspunkte für Protokolle: der Baustein „Protokollieren“ des Standard-Datenschutzmodells
([SDM-Baustein 43, V2.0](https://www.datenschutz-mv.de/static/DS/Dateien/Datenschutzmodell/Bausteine/SDM-V3.1_Protokollieren_V2.0.pdf));
in der Regel höchstens ein Jahr (Orientierungshilfe Protokollierung der deutschen Aufsichtsbehörden, 2009, alte
Rechtslage); 90 Tage für Protokolle zur Abwehr (BSI-Mindeststandard für die Bundesverwaltung). Die Vorgaben folgen dem;
ein Betreiber begründet jede, und die Software erlaubt bis 3650 Tage, wobei über ein Jahr ein konkreter Grund nötig ist.

## Punkte für eine Betriebsvereinbarung

> **Muster, keine Rechtsberatung:** mit dem Betriebsrat und einer Rechtsberatung abstimmen, bevor es verwendet wird.

**Das Protokollprofil** ist die Anlage zu den Daten jeder Klasse: im Reiter Rechte → Protokoll, „The log profile“,
englisch oder deutsch (`GET /api/log/profile?lang=en|de`), erzeugt aus den Einstellungen des Arbeitsbereichs am Tag des
Abrufs. Nach einer Änderung der Einstellungen neu abrufen.

Geltungsbereich; das System und seine Module; Zwecke; die Daten jeder Klasse (diese Seite und
[rights.md](rights.de.md#das-protokoll)), der Versionsverlauf der Inhalte eingeschlossen; keine Leistungs- oder
Verhaltenskontrolle, und die Ausnahmen; keine Rankings; ob Lesezugriffe protokolliert werden, aus welchem Anlass und
wie weit; Rollen (Administrator, Auditor, Verwalter eines Objekts) und ob eine zweite Person zustimmt; dass Zugriffe auf
das Protokoll protokolliert werden; das Verfahren bei einem Anlass, mit dem Betriebsrat; Agenten und was sie
protokollieren; Exporte und Empfänger; Aufbewahrung und Löschung, Sicherungen und Protokolle außerhalb von UnderDoc
eingeschlossen; Information und Rechte der Personen; kein Verwerten von regelwidrig Erlangtem; technische Maßnahmen;
Änderungen und Updates von UnderDoc; Kontrollrechte des Betriebsrats; Streitbeilegung; Laufzeit und Kündigung.
Österreich: Laufzeit vereinbaren, sonst jederzeit kündbar (§ 96 Abs. 2 ArbVG); regeln, was bei Kündigung einer
Einzelzustimmung nach § 10 AVRAG geschieht.

## Der Zugriffsprozess

1. Ein Anlass (Verdacht auf Missbrauch, Beschwerde, Sicherheitsvorfall) wird aufgeschrieben, bevor das Protokoll gelesen
   wird.
2. Der Auditor, ein Administrator oder wer das Objekt verwaltet, liest zuerst nach Objekt oder Ereignis; nach Person
   nur mit Grund, den das Protokoll behält.
3. Wo die Vereinbarung es vorsieht, ist eine zweite Person oder der Betriebsrat dabei. Wer was gelesen hat, liest der
   Auditor nur innerhalb einer Freigabe, die eine zweite Person mit Grund und Zeitraum entschieden hat (T-201), nie
   vorher.
4. Was gelesen wurde und warum, steht im Protokoll (`log read`); die betroffene Person kann nach Zeitpunkten und
   Zwecken fragen, nach den Lesenden nur, wo das für ihre Rechte unerlässlich ist (EuGH C-579/21).
5. Ergebnisse gehen nur an die, die die Vereinbarung nennt, und werden gelöscht, wenn der Anlass abgeschlossen ist.

## Vorlagen für den Hinweis

> **Muster, keine Rechtsberatung:** mit dem Betriebsrat und einer Rechtsberatung abstimmen, bevor es verwendet wird.

Gezeigt, wo die Daten erhoben werden: bei der ersten Anmeldung, im Intranet, neben der Betriebsvereinbarung. Die
Platzhalter füllen; was nicht zutrifft, streichen. Die Vorlagen (englisch, deutsch für Deutschland, deutsch für
Österreich) stehen im [englischen Original](../../docs/log-and-co-determination.md#notice-templates); sie sind dort
schon in der jeweiligen Sprache.

## Quellen

Die Normen oben verlinken die amtlichen Texte (gesetze-im-internet.de, RIS, EUR-Lex für die DSGVO). Entscheidungen:
EuGH C-34/21 (30. März 2023), C-65/23 (19. Dezember 2024), C-487/21 (4. Mai 2023) und C-579/21 (22. Juni 2023, zur
Kopie und zu Zugriffsprotokollen); BAG 1 ABR 16/23 (16. Juli 2024), 1 ABR 14/22 (9. Mai 2023), 8 AZR 209/21 (8. Mai
2025); OGH 8 ObA 288/01p (13. Juni 2002). Offen: eine neuere DSK-Liste, WP 248, § 26 Abs. 1 Satz 2 BDSG (Aufdeckung von
Straftaten, für den Zugriffsprozess bei Verdacht) und die Reichweite des Schlussteils von § 2 Abs. 2 DSFA-V wurden nicht
erneut geprüft; Änderungen der DSGVO durch den „Digital Omnibus“ der EU waren bei Redaktionsschluss nicht beschlossen.
