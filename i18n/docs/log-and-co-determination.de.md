# Protokoll, Betriebsrat und Datenschutz

Deutsche Übersetzung von [docs/log-and-co-determination.md](../../docs/log-and-co-determination.md); maßgeblich ist das
englische Original.

Was UnderDoc protokolliert, wer es liest und was ein Betreiber in Deutschland oder Österreich prüft, bevor er es in
einem Unternehmen betreibt ([T-44](../../backlog/T-44-log-classes-retention-audit-role-and-self-disclosu.md)). Die
Technik steht in [rights.md](../../docs/rights.md#the-log).

> **Keine Rechtsberatung.** Diese Seite nennt die Regeln, auf die ein Betreiber trifft, und wo sie nachzulesen sind,
> Stand Dezember 2026. Sie ersetzt weder Anwalt noch Datenschutzbeauftragte noch Betriebsrat. Gesetze, Rechtsprechung
> und die Listen der Behörden ändern sich; vor dem Verlassen darauf prüfen.

## Was UnderDoc bietet

| Punkt | Wie |
|---|---|
| Drei Klassen mit eigener Aufbewahrung | `versions` und `audit` 365 Tage, `access` 90 Tage als Vorgabe, je Mandant in Grenzen einstellbar; ältere Einträge werden stündlich gelöscht, die Löschung wird protokolliert |
| Sparsam als Vorgabe | Lesezugriffe von Personen sind aus; das Lesen eines Agenten ist nie ein Eintrag, nur die Markierung, was er gelesen hat |
| Eine Audit-Rolle getrennt vom Administrator | die Rolle `underdoc-audit` (oder die Berechtigung `underdoc.audit`) im Gate; liest das ganze Protokoll, ändert nichts; ein Administrator, der sie sich selbst gibt, steht im Audit (`audit role`) |
| Zugriffe auf das Protokoll werden protokolliert | jedes Lesen des Protokolls anderer durch Administrator oder Auditor (`log read`); eine Abfrage nach Person braucht einen Grund |
| Selbstauskunft | jede Person exportiert, was das Protokoll über sie enthält, als JSON oder CSV, im Reiter Rechte → Protokoll oder per `GET /api/log/mine?format=json\|csv`; der Export wird protokolliert (`log export`) |
| Keine Rankings | kein Bericht nach Person, kein Aktivitätswert, keine Bestenliste |
| Agenten | die Aktion eines Agenten ist ein Eintrag der Person, für die er handelt, als Agent markiert und für diese Person sichtbar |

**Die Selbstauskunft** enthält die eigenen Einträge der Person, auch die ihrer Agenten, und die Einträge anderer, die
sie in einer bekannten Form nennen: in eine Gruppe aufgenommen oder herausgenommen, zum Administrator gemacht oder
nicht mehr, gesperrt oder entsperrt, eine Rolle auf einem Objekt erhalten, zum Eigentümer gemacht, ihr Protokoll
gelesen. Bei Einträgen anderer steht `someone else` und was getan wurde, nie wer es tat oder wer sonst genannt ist; beim
Lesen ihres Protokolls steht, wann, nicht warum: der Grund kann andere nennen. Titel von Objekten erscheinen nur, wo die
Person sie heute lesen darf. Der Kopf nennt, wie lange jede Klasse einen Eintrag behält. Was der Export nicht enthält
(wer las und warum, den Inhalt der Versionen, Sicherungen), beantwortet der Verantwortliche auf Anfrage (Art. 15).
Einträge anderer in anderen Formen und Lesungen, die nach einem Objekt statt nach der Person filterten, fehlen ebenfalls:
Der Export ist, was UnderDoc sagen kann, ohne jemand anderen zu nennen, nicht die ganze Antwort. Die eigenen Einträge
der Person gehen unverändert hinaus, auch wo sie andere nennen (wen ein Administrator in eine Gruppe aufnahm, welchen
Grund er für eine Lesung angab): Das sind eigene Handlungen der Person, eine bewusste Entscheidung (Art. 15 Abs. 4 DSGVO
schützt die anderen dort, wo ein Eintrag ihrer ist).

**Der Eintrag zur Rolle verfällt:** `audit role` läuft mit der Aufbewahrung der Klasse `audit` ab wie jeder Eintrag;
die Rolle, die das Konto hält, bleibt. Nach einem Jahr hat ein langjähriger Auditor keinen Eintrag mehr; die Liste, wer
die Rolle hält, gehört ins Gate und in die Betriebsvereinbarung, nicht nur ins Protokoll.

**Was draußen bleibt:** Der Inhalt privater Notizen wird nie protokolliert; Öffnen und Ändern zählen einmal je Person,
Objekt und Stunde; das Lesen des Protokolls steht nicht in seiner eigenen Antwort.

## Prüfliste für den Betreiber

1. Die Zwecke jeder Klasse benennen (Sicherheit, Nachvollziehbarkeit der Rechte, Verlauf der Inhalte) und die
   Rechtsgrundlage; bei berechtigtem Interesse die Abwägung aufschreiben.
2. Deutschland: vor dem Start mit dem Betriebsrat einigen, Betriebsvereinbarung oder Spruch der Einigungsstelle.
   Österreich: Betriebsvereinbarung, ohne Betriebsrat wo nötig die Zustimmung jeder Person (unten).
3. Die Aufbewahrung je Klasse festlegen und je Klasse begründen; so kurz, wie der Zweck es erlaubt.
4. Den Auditor (Mitglied des Betriebsrats oder Datenschutzbeauftragte) im Gate benennen, nicht den Administrator.
5. Lesezugriffe (`access`) aus lassen, solange die Vereinbarung sie nicht abdeckt; nur mit ihrer Bestätigung einschalten.
6. Die Personen mit dem Hinweis unten informieren, bei der ersten Anmeldung und im Intranet.
7. Die Schwelle für eine Datenschutz-Folgenabschätzung prüfen (unten).
8. Keine geteilten Administratorkonten: Jeder Administrator meldet sich als er selbst an, damit das Protokoll sagt, wer
   was tat.
9. Das Protokoll ins Verzeichnis der Verarbeitungstätigkeiten aufnehmen, mit Aufbewahrung und Lesern.
10. Den Zugriffsprozess (unten) festhalten und den Personen sagen, wie sie ihre Selbstauskunft bekommen.

## Deutschland und Österreich

| | Deutschland | Österreich |
|---|---|---|
| Mitbestimmung | [§ 87 Abs. 1 Nr. 6 BetrVG](https://www.gesetze-im-internet.de/betrvg/__87.html): technische Einrichtungen, die zur Überwachung von Verhalten oder Leistung geeignet sind; die Eignung genügt, Absicht ist nicht nötig (BAG, 1 ABR 16/23, 2024). Versionsverlauf und Audit zählen, nicht erst Lesezugriffe | [§ 96 Abs. 1 Z 3 ArbVG](https://ris.bka.gv.at/eli/bgbl/1974/22/P96/NOR40123095): Kontrollmaßnahmen, die die Menschenwürde berühren, brauchen die Zustimmung des Betriebsrats, die nichts ersetzt; [§ 96a ArbVG](https://ris.bka.gv.at/eli/bgbl/1974/22/P96a/NOR12097069): Personaldatensysteme brauchen eine durch die Schlichtungsstelle ersetzbare Zustimmung. Das Audit liegt näher an § 96a, ein Lese-Protokoll nach Person womöglich an § 96 |
| Ohne Betriebsrat | die Personen informieren; die Rechtsgrundlage ist dokumentiert | [§ 10 AVRAG](https://www.ris.bka.gv.at/eli/bgbl/1993/459/P10/NOR12108893): wo die Menschenwürde berührt ist, die Zustimmung jeder Person, ohne vereinbarte Dauer jederzeit schriftlich widerrufbar |
| Rechtsgrundlage | Art. 6 Abs. 1 lit. b, c oder f DSGVO; § 26 Abs. 1 BDSG wird nicht mehr angewendet (EuGH C-34/21, 2023; BAG 8 AZR 209/21, 2025); eine Betriebsvereinbarung kann eine sein (Art. 88 DSGVO), muss aber selbst Art. 5, 6 und 88 Abs. 2 genügen (EuGH C-65/23, 2024) | Art. 6 DSGVO; das DSG hat keine eigene Regel für Beschäftigte: die Betriebsvereinbarung ist arbeitsrechtliche Voraussetzung, die Grundlage nach Art. 6 wird daneben dokumentiert |
| Folgenabschätzung | [DSK-Liste Nr. 8](https://datenschutz-hamburg.de/fileadmin/user_upload/HmbBfDI/Datenschutz/Informationen/DSFA_Muss-Liste_fuer_den_nicht-oeffentlicher_Bereich_-_Stand_17.10.2018.pdf): umfangreiche Verhaltensdaten von Beschäftigten, nutzbar für Bewertungen mit Folgen | [DSFA-V § 2](https://www.ris.bka.gv.at/eli/bgbl/ii/2018/278/P2/NOR40209192): Beschäftigte (Abs. 3 Z 4) brauchen ein zweites Kriterium; Überwachung (Abs. 2 Z 3) genügt allein. Die Ausnahme der DSFA-AV für die Zugriffsverwaltung (A07) deckt Versionsverlauf und Lesezugriffe nicht sicher ab |
| Betriebsrat liest | [§ 79a BetrVG](https://www.gesetze-im-internet.de/betrvg/__79a.html): der Betriebsrat wahrt beim Lesen den Datenschutz | — |

**Folgenabschätzung, eine Schwellenhilfe:** wahrscheinlich nötig, wenn Lesezugriffe protokolliert werden, wenn das
Protokoll nach Person ausgewertet wird oder wenn viele Personen lange protokolliert werden; mit den Vorgaben
(Lesezugriffe aus, Audit für die Sicherheit, ein Jahr) im kleinen Team wahrscheinlich nicht. In jedem Fall entscheiden
und begründen.

**Aufbewahrung:** Die DSGVO verlangt so kurz, wie der Zweck es braucht (Art. 5 Abs. 1 lit. e), und nennt keine Zahl.
Anhaltspunkte für Protokolle: in der Regel höchstens ein Jahr (Orientierungshilfe Protokollierung der deutschen
Aufsichtsbehörden, 2009, alte Rechtslage), 90 Tage für Protokolle zur Abwehr (BSI-Mindeststandard für die
Bundesverwaltung). Die Vorgaben folgen dem; ein Betreiber begründet jede.

## Punkte für eine Betriebsvereinbarung

> **Muster, keine Rechtsberatung:** mit dem Betriebsrat und einer Rechtsberatung abstimmen, bevor es verwendet wird.

Geltungsbereich; das System und seine Module; Zwecke; die Daten jeder Klasse (diese Seite und
[rights.md](../../docs/rights.md#the-log)); keine Leistungs- oder Verhaltenskontrolle, und die Ausnahmen; keine
Rankings; ob Lesezugriffe protokolliert werden, aus welchem Anlass und wie weit; Rollen (Administrator, Auditor) und ob
eine zweite Person zustimmt; dass Zugriffe auf das Protokoll protokolliert werden; das Verfahren bei einem Anlass, mit
dem Betriebsrat; Agenten und was sie protokollieren; Exporte und Empfänger; Aufbewahrung und Löschung, Sicherungen
eingeschlossen; Information und Rechte der Personen; kein Verwerten von regelwidrig Erlangtem; technische Maßnahmen;
Änderungen und Updates von UnderDoc; Kontrollrechte des Betriebsrats; Streitbeilegung; Laufzeit und Kündigung.

## Der Zugriffsprozess

1. Ein Anlass (Verdacht auf Missbrauch, Beschwerde, Sicherheitsvorfall) wird aufgeschrieben, bevor das Protokoll gelesen
   wird.
2. Der Auditor oder ein Administrator liest zuerst nach Objekt oder Ereignis; nach Person nur mit Grund, den das
   Protokoll behält.
3. Wo die Vereinbarung es vorsieht, ist eine zweite Person oder der Betriebsrat dabei.
4. Was gelesen wurde und warum, steht im Protokoll (`log read`); die betroffene Person kann danach fragen.
5. Ergebnisse gehen nur an die, die die Vereinbarung nennt, und werden gelöscht, wenn der Anlass abgeschlossen ist.

## Vorlagen für den Hinweis

> **Muster, keine Rechtsberatung:** mit dem Betriebsrat und einer Rechtsberatung abstimmen, bevor es verwendet wird.

Gezeigt, wo die Daten erhoben werden: bei der ersten Anmeldung, im Intranet, neben der Betriebsvereinbarung. Die
Platzhalter füllen; was nicht zutrifft, streichen. Die Vorlagen (englisch, deutsch für Deutschland, deutsch für
Österreich) stehen im [englischen Original](../../docs/log-and-co-determination.md#notice-templates); sie sind dort
schon in der jeweiligen Sprache.

## Quellen

Die Normen oben verlinken die amtlichen Texte (gesetze-im-internet.de, RIS, EUR-Lex). Entscheidungen: EuGH C-34/21
(30. März 2023), C-65/23 (19. Dezember 2024), C-487/21 und C-579/21 (zur Kopie und zu Zugriffsprotokollen); BAG
1 ABR 16/23 (16. Juli 2024), 8 AZR 209/21 (2025); OGH 8 ObA 288/01p (13. Juni 2002). Offen: eine neuere DSK-Liste wurde
nicht geprüft; Änderungen der DSGVO durch den „Digital Omnibus“ der EU waren bei Redaktionsschluss nicht beschlossen.
