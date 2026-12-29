# The log, works councils and data protection

What UnderDoc logs, who reads it, and what an operator in Germany or Austria checks before running it in a company
([T-44](../backlog/T-44-log-classes-retention-audit-role-and-self-disclosu.md)). The mechanics are in
[rights.md](rights.md#the-log). German translation: [i18n/docs/log-and-co-determination.de.md](../i18n/docs/log-and-co-determination.de.md).

> **Not legal advice.** This page names the rules an operator meets and the places to look them up, as of December
> 2026. It does not replace a lawyer, a data protection officer or the works council. Laws, court rulings and the lists
> of the authorities change; check them before relying on them.

## What UnderDoc offers

| Point | How |
|---|---|
| Three classes, each with its own retention | `versions` and `audit` 365 days, `access` 90 days by default, set per tenant within bounds; older entries are deleted every hour, and the deletion is logged |
| Minimal by default | reads of people are off; an agent's read is never an entry, only the mark of what it read |
| An auditor separate from the administrator | the role `underdoc-audit` (or the permission `underdoc.audit`) in the gate; reads the whole log, changes nothing; an administrator who gives it to themselves shows in the audit (`audit role`) |
| Access to the log is logged | each reading of the log of others by an administrator or an auditor (`log read`); a query by person needs a reason |
| Self-disclosure | everyone exports what the log holds about them, as JSON or CSV, in the tab Rights → Log, or `GET /api/log/mine?format=json\|csv`; the export is logged (`log export`) |
| No rankings | there is no report by person, no activity score, no leaderboard |
| Agents | an agent's action is an entry of the person it acts for, marked as an agent's, visible to that person |

**The self-disclosure** holds the person's own entries, also those of their agents, and the entries of others that
name them in a known form: put into or out of a group, made or no longer an administrator, locked or unlocked, a role
granted on an object, made owner, their log read. Those of others show `someone else` and what was done, never who
did it or who else is named, and a reading of their log shows when, not why: the reason may name others. Object
titles show only of what the person may read now. The head says how long each class keeps an entry. What the export
does not hold (who read and why, the content of the versions, backups) the controller answers on request (Art. 15).
Entries of others in other forms, and readings filtered by an object rather than by the person, are not in it either:
the export is what UnderDoc can tell without naming anyone else, not the whole answer. The person's own entries go out
as they are, also where they name others (whom an administrator put into a group, the reason they gave for a reading):
those are the person's own actions, a choice made on purpose (Art. 15 (4) GDPR protects the others where an entry is
theirs).

**The entry of the role expires:** `audit role` goes with the retention of the class `audit` like every entry; the
role the account holds stays. After a year an auditor of long standing has no entry left; keep the list of who holds
the role in the gate and in the works agreement, not only in the log.

**What stays out:** the content of private notes is never logged; opening and changing count once per person, object
and hour; a reading of the log is not in its own answer.

## Checklist for the operator

1. Name the purposes of each class (security, traceability of rights, the history of the content) and the legal
   basis; write down the balancing where it is a legitimate interest.
2. Germany: agree with the works council before going live, a works agreement or a ruling of the conciliation
   board. Austria: a works agreement, or without a works council the consent of each person where needed (below).
3. Decide the retention per class and give a reason for each; keep it as short as the purpose allows.
4. Name the auditor (works council member or data protection officer) in the gate, not the administrator.
5. Keep reads (`access`) off unless the agreement covers them; switch them on only with its confirmation.
6. Inform the people with the notice below, where they first sign in and in the intranet.
7. Check the threshold for a data protection impact assessment (below).
8. No shared administrator accounts: each administrator signs in as themselves, so the log says who did what.
9. Put the log into the record of processing activities, with the retention and the readers.
10. Keep the access process (below) and tell the people how they get their self-disclosure.

## Germany and Austria

| | Germany | Austria |
|---|---|---|
| Co-determination | [§ 87 (1) no. 6 BetrVG](https://www.gesetze-im-internet.de/betrvg/__87.html): technical systems suited to monitor behaviour or performance; being suited is enough, no intent needed (BAG, 1 ABR 16/23, 2024). The version history and the audit count, not only reads | [§ 96 (1) 3 ArbVG](https://ris.bka.gv.at/eli/bgbl/1974/22/P96/NOR40123095): control measures touching human dignity need the works council's consent, which nothing replaces; [§ 96a ArbVG](https://ris.bka.gv.at/eli/bgbl/1974/22/P96a/NOR12097069): personnel data systems need a consent the arbitration board can replace. The audit is closer to § 96a, a log of reads by person possibly § 96 |
| Without a works council | inform the people; the legal basis is documented | [§ 10 AVRAG](https://www.ris.bka.gv.at/eli/bgbl/1993/459/P10/NOR12108893): where human dignity is touched, the consent of each person, revocable in writing without an agreed term |
| Legal basis | Art. 6 (1) b, c or f GDPR; § 26 (1) BDSG is not applied any more (CJEU C-34/21, 2023; BAG 8 AZR 209/21, 2025); a works agreement can be one (Art. 88 GDPR), but it must meet Art. 5, 6 and 88 (2) itself (CJEU C-65/23, 2024) | Art. 6 GDPR; the DSG has no rule of its own for employees: the works agreement is a condition under labour law, the basis under Art. 6 is documented besides |
| Impact assessment | [DSK list no. 8](https://datenschutz-hamburg.de/fileadmin/user_upload/HmbBfDI/Datenschutz/Informationen/DSFA_Muss-Liste_fuer_den_nicht-oeffentlicher_Bereich_-_Stand_17.10.2018.pdf): large-scale behavioural data of employees usable for assessments with consequences | [DSFA-V § 2](https://www.ris.bka.gv.at/eli/bgbl/ii/2018/278/P2/NOR40209192): employees (Abs. 3 Z 4) need a second criterion; monitoring (Abs. 2 Z 3) is enough alone. The exemption of the DSFA-AV for access management (A07) does not clearly cover the version history or reads |
| Works council reads | [§ 79a BetrVG](https://www.gesetze-im-internet.de/betrvg/__79a.html): the works council keeps data protection when it reads | — |

**Impact assessment, a threshold aid:** likely needed when reads are logged, when the log is evaluated by person, or
when many people are logged over a long time; likely not with the defaults (reads off, the audit for security, a year)
in a small team. Decide and write down why either way.

**Retention:** the GDPR asks for as short as the purpose needs (Art. 5 (1) e) and names no number. Guidance for logs:
at most a year as a rule (the German authorities' guidance on logging, 2009, older law), 90 days for logs kept for
defence (BSI minimum standard for the federal administration). The defaults follow that; an operator gives a reason
for each.

## Points for a works agreement

> **A pattern, not legal advice:** agree it with the works council and with legal counsel before using it.

Scope; the system and its modules; purposes; the data of each class (this page and [rights.md](rights.md#the-log));
no monitoring of performance or behaviour, and the exceptions; no rankings; whether reads are logged, on which
occasion and how widely; roles (administrator, auditor) and whether a second person approves; that access to the log is
logged; the process on an occasion, with the works council; agents and what they log; exports and recipients;
retention and deletion, backups included; information and the rights of the people; no use of what was obtained
against the rules; technical measures; changes and updates of UnderDoc; the works council's control; disputes; term
and notice.

## The access process

1. An occasion (a suspected misuse, a complaint, a security incident) is written down before the log is read.
2. The auditor or an administrator reads by object or event first; by person only with a reason, which the log keeps.
3. Where the agreement says so, a second person or the works council is there.
4. What was read and why is in the log (`log read`); the person concerned may ask for it.
5. Results go only to whom the agreement names, and are deleted when the occasion is closed.

## Notice templates

> **A pattern, not legal advice:** agree it with the works council and with legal counsel before using it.

Shown where the data is collected: on the first sign-in, in the intranet, beside the works agreement. Fill in the
placeholders; delete what does not apply.

### English

> **The log of UnderDoc.** {Controller, address, contact} runs UnderDoc. Our data protection officer: {contact}.
> UnderDoc logs who changed which document when (kept {versions} days), changes of rights, accounts and settings and
> what agents did on your behalf (kept {audit} days){, and who opened which document (kept {access} days)}. Purposes:
> {security, traceability of rights, the history of the content}. Legal basis: {Art. 6 (1) (f) GDPR, our legitimate
> interest in …; the works agreement of {date}}. Recipients: administrators, the auditor {name or role}, {hoster}.
> {Transfer to a third country: none / …}. The log is not used to rank or score anyone. You may ask for access,
> rectification, erasure, restriction and portability, and object to the processing (Art. 21 GDPR); you can lodge a
> complaint with {supervisory authority}. Your self-disclosure: tab Rights → Log → your own entries. No automated
> decisions are made.

### Deutsch (Deutschland)

> **Das Protokoll von UnderDoc.** {Verantwortlicher, Anschrift, Kontakt} betreibt UnderDoc. Unser
> Datenschutzbeauftragter: {Kontakt}. UnderDoc protokolliert, wer welches Dokument wann geändert hat (Aufbewahrung
> {versions} Tage), Änderungen an Rechten, Konten und Einstellungen sowie Aktionen von Agenten in Ihrem Auftrag
> (Aufbewahrung {audit} Tage){ und wer welches Dokument geöffnet hat (Aufbewahrung {access} Tage)}. Zwecke: {Sicherheit,
> Nachvollziehbarkeit der Rechte, Verlauf der Inhalte}. Rechtsgrundlage: {Art. 6 Abs. 1 lit. f DSGVO, unser berechtigtes
> Interesse an …; Betriebsvereinbarung vom {Datum}}. Empfänger: Administratoren, die Audit-Rolle {Name oder Funktion},
> {Hoster}. {Übermittlung in Drittländer: keine / …}. Das Protokoll dient keiner Leistungs- oder Verhaltensbewertung und
> keinem Ranking. Sie haben das Recht auf Auskunft, Berichtigung, Löschung, Einschränkung und Datenübertragbarkeit
> sowie das Recht, der Verarbeitung zu widersprechen (Art. 21 DSGVO), und können sich bei {Aufsichtsbehörde}
> beschweren. Ihre Selbstauskunft: Reiter Rechte → Protokoll → Ihre eigenen Einträge. Es findet keine automatisierte
> Entscheidung statt.

### Deutsch (Österreich)

> Wie oben, mit diesen Änderungen: Rechtsgrundlage {Art. 6 Abs. 1 lit. f DSGVO; Betriebsvereinbarung nach § 96a ArbVG
> {bzw. § 96 Abs. 1 Z 3 ArbVG} vom {Datum}} {ohne Betriebsrat: Ihre Zustimmung nach § 10 AVRAG, die Sie jederzeit
> schriftlich widerrufen können}. Beschwerde bei der österreichischen Datenschutzbehörde ({Anschrift laut dsb.gv.at}).

## Sources

The norms above link to the official texts (gesetze-im-internet.de, RIS, EUR-Lex). Rulings: CJEU C-34/21
(30 March 2023), C-65/23 (19 December 2024), C-487/21 and C-579/21 (on the copy and on logs of access); BAG
1 ABR 16/23 (16 July 2024), 8 AZR 209/21 (2025); OGH 8 ObA 288/01p (13 June 2002). Open: a newer DSK list was not
checked; changes to the GDPR by the EU "digital omnibus" were not adopted as of this writing.
