# The log, works councils and data protection

What UnderDoc logs, who reads it, and what an operator in Germany or Austria checks before running it in a company
([T-44](../backlog/T-44-log-classes-retention-audit-role-and-self-disclosu.md)). The mechanics are in
[rights.md](rights.md#the-log). German translation: [i18n/docs/log-and-co-determination.de.md](../i18n/docs/log-and-co-determination.de.md).

> **Not legal advice.** This page names the rules an operator meets and the places to look them up, as of December
> 2026. It does not replace a lawyer, a data protection officer or the works council. **Have it checked by a lawyer
> before publishing or introducing it, above all for Austria.** Laws, court rulings and the lists of the authorities
> change; check them before relying on them.

## What UnderDoc offers

| Point | How |
|---|---|
| Five classes, each with its own retention | `versions`, `audit`, `ai` (each use of the module AI: purpose, model, sizes, never the text, [ai.md](ai.md#the-log)) and `feeds` (what the server fetched for the module News: host and count, never an address, [news.md](news.md)) 365 days, `access` 90 days by default, set per tenant within bounds; older entries are deleted every hour, and the deletion is logged |
| Minimal by default | reads of people are off; an agent's read is never an entry, only the mark of what it read |
| An auditor separate from the administrator | the role `underdoc-audit` (or the permission `underdoc.audit`) in the gate; reads the whole log, the reads of others only within a release by two, changes nothing; an administrator who gives it to themselves shows in the audit (`audit role`) |
| Reads for the auditor alone | who read what (`access`) only the auditor reads; administrators and whoever manages an object read the other classes (versions, audit, AI, feeds) and of the reads only their own (T-186) |
| Pseudonymised for the auditor, released by two | the auditor reads the entries of others under a pseudonym; the names of a time span (optionally of one object or pseudonym) show for 24 hours after a second person, an administrator or another auditor, released them for a reason; never the one who asked, never an agent; every step is an entry of the class `audit` (T-133, [rights.md](rights.md#the-log)) |
| Reads only within a release | who read what (`access`) the auditor reads only within such a release, by name; outside one not at all, not under a pseudonym and not as a number, also as an administrator; nothing is deleted for it (T-201) |
| Access to the log is logged | each reading of the log of others by an administrator or an auditor, and each query by person of anyone (`log read`); a query by person needs a reason |
| Changes to the audit show | the class `audit` is a hash chain per tenant; `underdoc log [--tenant <id>] check` finds an entry changed, or deleted outside the retention while younger than 30 days (an older one within the retention set it does not see), and names the head of the chain, which the operator keeps outside (for instance with the works council) and gives to the next check with `--head <seq>:<hash>`, **at least every 30 days**, keeping the new head only after a green check: only so does a chain written anew show. The retention and the check count the age of an entry of the class from when it joined the chain, not from its own date, so an entry dated back can neither hide young entries deleted behind it nor age away at once when imported. The application itself changes and deletes no entry: its database role only reads and adds, the retention runs in functions of the owner that keep at least 30 days on the clock of the database; whoever has the rights of the owner still can, and the head kept outside shows it ([rights.md](rights.md#the-chain-of-the-audit), ADR-41, ADR-46) |
| Self-disclosure | everyone exports what the log holds about them, as JSON or CSV, in the tab Rights → Log, or `GET /api/log/mine?format=json\|csv`; the export is logged (`log export`) |
| No rankings | there is no report by person, no activity score, no leaderboard |
| Agents | an agent's action is an entry of the person it acts for, marked as an agent's, visible to that person |

**The retention of the classes covers the log only.** The versions of the content also keep author and time and are
not deleted by it: versions of pages stay with the page, versions of files are thinned ([files.md](files.md)) and by
default one per week is kept for good.

**Who manages an object reads what happened to it, not who did it.** Whoever manages an object reads the entries about
it; the entries of others show time, action and object, without who made them and without their detail, which names
people, on every page and for one object too. Their own entries stay whole. Who did it is a reading by person: it needs
a reason and is logged (`log read`), like a reading of an administrator. Administrators read entries whole, auditors
under pseudonyms, and the reads of others only within a release. Name this circle as recipients and cover it in the works agreement,
above all before switching reads on.

**The release of the audit view needs two people.** The auditor asks, with a reason, for the names of a time span,
optionally of one object or one pseudonym; an administrator or another auditor releases it, for 24 hours, fixed. Name
in the works agreement who releases (for instance a member of the works council and the data protection officer).
The steps of a release and the readings of the log show by name (the readings with their detail masked), and whoever
manages the object of a release does not read its steps; a reading by the pseudonym of a person is in their
self-disclosure. An entry under a pseudonym names its person by none of their identifiers, and who confirmed reads is
named to administrators only, everyone else reads the moment and the case. A release of an object covers what lay
below it both at the request and at the decision. The reads of others show only within a release, never under a pseudonym, so a release is
what an inquiry into reads needs: a reason and a time span, optionally an object. Three limits hold by design: once a
pseudonym was released, the auditor knows its person beyond the release; where UnderDoc shows a person beside a
moment (the versions of a page), the moment can tie a pseudonym to them; both concern the other classes only, never
the reads, since no read of others shows under a pseudonym (T-201). And in a tenant whose only person is
administrator and auditor at once, nobody can release, so the names stay hidden there and the reads of others unread.

**The self-disclosure** holds the person's own entries, also those of their agents, and the entries of others that
name them in a known form: put into or out of a group, made or no longer an administrator of the instance, locked or
unlocked, a role granted on an object, made owner, their log read. Not in the export: being made admin of a group, a
new sign-in link, a reset of access, an invitation. Those of others show `someone else` and what was done, never who
did it or who else is named, and a reading of their log shows when, not why. Time, action and object ID of every entry
always go out. Identifiers of others (names, logins and e-mail addresses in any case, and whatever stands where the
log writes an account, also of a person invited who never signed in or of an account gone since), reasons typed as
free text and the details of objects the person may not read now are masked, also in the person's own entries, and the entry says `masked`; object titles show only of what the
person may read now. What is masked goes out only on request to the controller, who weighs the rights of the others
(Art. 15 (4) GDPR). The head says how long each class keeps an entry.

**The export is not the full answer under Art. 15 (1) GDPR.** It lacks the purposes, the recipients, the origin, the
content of the versions and the backups, the entries of others in other forms, and readings filtered by an object
rather than by the person. The controller answers within one month (Art. 12 (3) GDPR), on readings with their dates and
purposes; who read only where that is essential for the person's rights, after weighing those of the reader (CJEU
C-579/21).

**The entry of the role expires:** `audit role` goes with the retention of the class `audit` like every entry; the
role the account holds stays. After a year an auditor of long standing has no entry left; keep the list of who holds
the role in the gate and in the works agreement, not only in the log.

**What stays out:** the content of private notes is never logged; opening and changing count once per person, object
and hour; a reading of the log is not in its own answer. Looking at the details of a collection or folder is no
opening: the panel asks `GET /api/objects/{id}/facts`, which answers the dates and who sees it, no content, and for no
other kind.

**What the workspace fetches.** The content of a page is never had without an entry (or one of the running hour), so
the workspace fetches only what stands before the person: moving a block to another page does not fetch that page
(`"end": true`), a tab behind another one is not loaded when the workspace opens, and a reload after a change of the
rights or of who writes loads the pages in view alone, the others once the person turns to them. A page in view that
loads again after the hour is logged again, as its content is delivered then.

## Recently viewed

A person may have a list **Recent** of what they opened themselves (T-220). It is a list of its own, kept for that
person, and it is never made from the access log. It says per person what was opened and when, and whoever runs the
database or holds its backups can read that. The operator therefore decides for the instance (T-225):

| `UNDERDOC_RECENTS` | What happens |
|---|---|
| `off` | nothing is kept, the view is gone and the profile says so; what was kept is deleted when the server starts, though backups made before keep it until they expire |
| `optin` (default) | nothing is kept until the person switches it on in their profile; lists of people who never did are deleted when the server starts, in older backups they stay until those expire |
| `on` | a list is kept unless the person switches it off |

The default is `optin`: such a record of a person's work needs an agreement where a works council has a say, and an
instance that never thought about it should not start one. The switch of a person holds on top, and the stricter of the
two counts. Administrators see the setting in their profile under Modules.

| Point | How |
|---|---|
| What is stored | the object and the time it was last opened; at most 50 per account, the oldest goes first |
| What makes an entry | opening a page, collection, folder or file: from a list, a link, a search, its address, by turning to a tab, or going back or forward to it; not a reload, a panel (also **Settings** in a menu), moving a tab or what the workspace loads on its own |
| Who sees it | the person, in their own browser session. No other account, administrator or auditor, and no agent with a key of the person. Whoever runs the database or holds its backups can read the table, as any other |
| After the reading is gone | an entry shows only while the person may read the object and it is not in the trash |
| Clearing | **Clear the list** in the view or in the profile |
| Switching off | the switch in the profile; it empties the list at once and nothing more is kept |

The request that adds an entry carries the object in its body, not in its address, so the log of requests does not name
it.

## Checklist for the operator

1. Name the purposes of each class (security, traceability of rights, the history of the content) and the legal
   basis; write down the balancing where it is a legitimate interest. Fix the purposes: do not use the log to monitor
   performance or behaviour; where a works council exists, never without an agreement, and an agreement must itself
   meet Art. 5 and 6 GDPR.
2. Germany: agree with the works council before going live, a works agreement or a ruling of the conciliation
   board. Austria: a works agreement, or without a works council the consent of each person where needed (below).
   Information alone never replaces co-determination.
3. Decide the retention per class and give a reason for each; keep it as short as the purpose allows. The software
   allows up to 3650 days; anything above a year needs a specific reason. The retention above does not cover logs kept
   outside UnderDoc (gate, proxy, container logs, the Samba companion with `UNDERDOC_SAMBA_AUDIT=all`) or backups; set
   their retention too.
4. Name the auditor (works council member or data protection officer) in the gate, not the administrator. Austria: a
   works council member as auditor reads the data of individual employees only with their consent unless the law
   gives an unrestricted right ([§ 91 (2) ArbVG](https://www.ris.bka.gv.at/NormDokument.wxe?Abfrage=Bundesnormen&Gesetzesnummer=10008329&Paragraf=91));
   otherwise name the data protection officer.
5. Keep reads (`access`) off unless the agreement covers them; switch them on only with its confirmation. The form
   asks for the case and names what is confirmed for it:

   | Case | Confirmed |
   |---|---|
   | Germany, with a works council | A works agreement on logging reads is in place, or a ruling of the conciliation board (§ 87 (1) no. 6 BetrVG). |
   | Germany, without a works council | The people were informed before reads are logged, and the legal basis is documented. |
   | Austria, with a works council | A works agreement on logging reads is in place (§ 96 (1) 3 ArbVG where human dignity is touched, otherwise § 96a ArbVG). |
   | Austria, without a works council | Each person consented in writing where human dignity is touched (§ 10 AVRAG), and the people were informed. |
6. Inform the people with the notice below, where they first sign in and in the intranet; name those who manage an
   object among the recipients.
7. Check the threshold for a data protection impact assessment (below) before processing starts.
8. No shared administrator accounts: each administrator signs in as themselves, so the log says who did what.
9. Put the log into the record of processing activities, with the retention and the readers.
10. Keep the access process (below) and tell the people how they get their self-disclosure; answer a request for
    access within one month (Art. 12 (3) GDPR), as the export is not the full answer.

## Germany and Austria

| | Germany | Austria |
|---|---|---|
| Co-determination | [§ 87 (1) no. 6 BetrVG](https://www.gesetze-im-internet.de/betrvg/__87.html): technical systems suited to monitor behaviour or performance; being suited is enough, no intent needed (BAG, 1 ABR 16/23, 2024). The version history and the audit count, not only reads | [§ 96 (1) 3 ArbVG](https://ris.bka.gv.at/eli/bgbl/1974/22/P96/NOR40123095): control measures touching human dignity need the works council's consent, which nothing replaces; [§ 96a ArbVG](https://ris.bka.gv.at/eli/bgbl/1974/22/P96a/NOR12097069): personnel data systems need a consent the arbitration board can replace (not needed where the use does not go beyond duties from law, collective rules or contract; § 96 applies besides). The audit is closer to § 96a, a log of reads by person possibly § 96 |
| Without a works council | inform the people; the legal basis is documented | [§ 10 AVRAG](https://www.ris.bka.gv.at/eli/bgbl/1993/459/P10/NOR12108893): where human dignity is touched, the consent of each person; unless its duration is agreed in writing, it can be terminated in writing at any time without notice |
| Legal basis | Art. 6 (1) b, c or f [GDPR](https://eur-lex.europa.eu/eli/reg/2016/679/oj) (public authorities not f in their tasks); [§ 26 (1) sentence 1 BDSG](https://www.gesetze-im-internet.de/bdsg_2018/__26.html) is no specific rule to rely on ([BAG 8 AZR 209/21](https://www.bundesarbeitsgericht.de/en/?p=2065556), following CJEU C-34/21 on a Hesse law), except where processing serves a statutory right of the works council ([BAG 1 ABR 14/22](https://www.bundesarbeitsgericht.de/entscheidung/1-abr-14-22/)); collective agreements: § 26 (4) BDSG; a works agreement must meet Art. 5, 6 and 88 (2) GDPR itself (CJEU C-65/23, 2024) | Art. 6 GDPR; the DSG has no rule of its own for employees: the works agreement is a condition under labour law, the basis under Art. 6 is documented besides |
| Impact assessment | [DSK list no. 8](https://datenschutz-hamburg.de/fileadmin/user_upload/HmbBfDI/Datenschutz/Informationen/DSFA_Muss-Liste_fuer_den_nicht-oeffentlicher_Bereich_-_Stand_17.10.2018.pdf): large-scale behavioural data of employees usable for assessments with consequences | [DSFA-V § 2](https://www.ris.bka.gv.at/eli/bgbl/ii/2018/278/P2/NOR40209192): monitoring (para 2 no. 3) needs both an aim of monitoring and one of the cases a to h (a: data collected over networks); employees (para 3 no. 4) count only with a second criterion. Where a works agreement or the consent of the staff representation exists, the ordinance does not by itself require an assessment in the employment context; the general test of Art. 35 (1) GDPR still applies ([explanations of the DSB](https://dsb.gv.at/sites/site0344/media/downloads/erlaeuterungen_zur_dsfa-v.pdf)). The exemption of the DSFA-AV for access management (A07) does not clearly cover the version history or reads |
| Works council reads | [§ 79a BetrVG](https://www.gesetze-im-internet.de/betrvg/__79a.html): the works council keeps data protection when it reads; the employer stays the controller | § 91 (2) ArbVG: the data of individual employees only with their consent, unless the law gives an unrestricted right |
| Public service, churches | [§ 80 (1) no. 21 BPersVG](https://www.gesetze-im-internet.de/bpersvg_2021/__80.html) or the law of the Land instead of the BetrVG; churches have their own rules | the public service and churches have their own rules |

**Impact assessment, a threshold aid:** assess before processing starts (Art. 35 (1) GDPR); employees count as
vulnerable; where appropriate seek the views of staff or their representatives (Art. 35 (9) GDPR). Likely needed when
reads are logged, when the log is evaluated by person, or when many people are logged over a long time; likely not
with the defaults (reads off, the audit for security, a year) in a small team. Decide and write down why either way.

**Retention:** the GDPR asks for as short as the purpose needs (Art. 5 (1) e) and names no number. Guidance for logs:
the module "Protokollieren" of the German Standard Data Protection Model
([SDM module 43, V2.0](https://www.datenschutz-mv.de/static/DS/Dateien/Datenschutzmodell/Bausteine/SDM-V3.1_Protokollieren_V2.0.pdf));
at most a year as a rule (the German authorities' guidance on logging, 2009, older law); 90 days for logs kept for
defence (BSI minimum standard for the federal administration). The defaults follow that; an operator gives a reason
for each, and the software allows up to 3650 days, where anything above a year needs a specific reason.

## Points for a works agreement

> **A pattern, not legal advice:** agree it with the works council and with legal counsel before using it.

**The log profile** is the attachment for the data of each class: in the tab Rights → Log, "The log profile", English
or German (`GET /api/log/profile?lang=en|de`), generated from the settings of the workspace on the day it is taken.
Take it again after a change of the settings.

Scope; the system and its modules; purposes; the data of each class (this page and [rights.md](rights.md#the-log)),
the version history of the content included; no monitoring of performance or behaviour, and the exceptions; no
rankings; whether reads are logged, on which occasion and how widely; roles (administrator, auditor, those who manage
an object) and whether a second person approves; that access to the log is logged; the process on an occasion, with
the works council; agents and what they log; exports and recipients; retention and deletion, backups and logs outside
UnderDoc included; information and the rights of the people; no use of what was obtained against the rules; technical
measures; changes and updates of UnderDoc; the works council's control; disputes; term and notice. Austria: give the
agreement a term, otherwise it can be terminated at any time (§ 96 (2) ArbVG); plan what happens when a person
withdraws their consent under § 10 AVRAG.

## The access process

1. An occasion (a suspected misuse, a complaint, a security incident) is written down before the log is read.
2. The auditor, an administrator or whoever manages the object reads by object or event first; by person only with a
   reason, which the log keeps.
3. Where the agreement says so, a second person or the works council is there. Who read what the auditor reads only
   within a release a second person decided, for a reason and a time span (T-201), never before.
4. What was read and why is in the log (`log read`); the person concerned may ask for the dates and purposes, and for
   who read where that is essential for their rights (CJEU C-579/21).
5. Results go only to whom the agreement names, and are deleted when the occasion is closed.

## Notice templates

> **A pattern, not legal advice:** agree it with the works council and with legal counsel before using it.

Shown where the data is collected: on the first sign-in, in the intranet, beside the works agreement. Fill in the
placeholders; delete what does not apply.

### English

> **The log of UnderDoc.** {Controller, address, contact} runs UnderDoc. {Our data protection officer: {contact}.}
> UnderDoc logs who changed which document when (log: {versions} days; the document's version history, with author
> and time: {as long as the document exists / our rule}), {each use of the AI, with purpose and model, without the
> text (kept {ai} days),} changes of rights, accounts and settings, secrets shown,
> changes over the network drive, the use of shared links, and what agents did on your behalf (kept {audit}
> days){, and who opened which document (kept {access} days; the auditor reads it only after a second person
> released it)}. Purposes: {security, traceability of rights, the
> history of the content}. Legal basis: {Art. 6 (1) (f) GDPR, our legitimate interest in …; the works agreement of
> {date}}. Recipients: administrators, those who manage a document (for that document), the auditor {name or role},
> {hoster}. {Transfer to a third country: none / …}. Logging is part of using the system; {whether you must provide
> the data and what follows if not}. The log is not used to monitor performance, to rank or to score anyone. It is
> read about a person only on a documented occasion as set out in {the works agreement / our procedure}. You may ask
> for access, rectification, erasure and restriction{, and, where we rely on a contract, portability}; you can lodge a
> complaint with {supervisory authority}. Your self-disclosure: tab Rights → Log → your own entries; it is not the full
> answer to a request for access, which we give within one month. No automated decisions are made.
>
> **Right to object:** where we rely on our legitimate interest, you may object at any time, on grounds relating to
> your particular situation (Art. 21 GDPR).

### Deutsch (Deutschland)

> **Das Protokoll von UnderDoc.** {Verantwortlicher, Anschrift, Kontakt} betreibt UnderDoc. {Unser
> Datenschutzbeauftragter: {Kontakt}.} UnderDoc protokolliert, wer welches Dokument wann geändert hat (Protokoll:
> {versions} Tage; Versionsverlauf des Dokuments mit Autor und Zeitpunkt: {solange das Dokument besteht / unsere
> Regel}), {jede Nutzung der KI mit Zweck und Modell, ohne den Text (Aufbewahrung {ai} Tage),} Änderungen an Rechten,
> Konten und Einstellungen, angezeigte Geheimnisse, Änderungen über das Netzlaufwerk,
> die Nutzung geteilter Links sowie Aktionen von Agenten in Ihrem Auftrag (Aufbewahrung {audit} Tage){ und wer welches
> Dokument geöffnet hat (Aufbewahrung {access} Tage; die Audit-Rolle liest es erst, nachdem eine zweite Person es
> freigegeben hat)}. Zwecke: {Sicherheit, Nachvollziehbarkeit der Rechte, Verlauf
> der Inhalte}. Rechtsgrundlage: {Art. 6 Abs. 1 lit. f DSGVO, unser berechtigtes Interesse an …; Betriebsvereinbarung
> vom {Datum}}. Empfänger: Administratoren, die Verwalter eines Dokuments (für dieses Dokument), die Audit-Rolle {Name
> oder Funktion}, {Hoster}. {Übermittlung in Drittländer: keine / …}. Die Protokollierung gehört zur Nutzung des
> Systems; {ob Sie die Daten bereitstellen müssen und was sonst folgt}. Das Protokoll dient nicht der
> Leistungskontrolle und keinem Ranking. Personenbezogen wird es nur aus dokumentiertem Anlass nach
> {Betriebsvereinbarung / Verfahren} ausgewertet. Sie können Auskunft, Berichtigung, Löschung und Einschränkung
> verlangen{ sowie, soweit wir uns auf einen Vertrag stützen, Datenübertragbarkeit} und sich bei {Aufsichtsbehörde}
> beschweren. Ihre Selbstauskunft: Reiter Rechte → Protokoll → Ihre eigenen Einträge; sie ist nicht die vollständige
> Auskunft, die wir binnen eines Monats geben. Es findet keine automatisierte Entscheidung statt.
>
> **Widerspruchsrecht:** Soweit wir uns auf unser berechtigtes Interesse stützen, können Sie jederzeit aus Gründen,
> die sich aus Ihrer besonderen Situation ergeben, widersprechen (Art. 21 DSGVO).

### Deutsch (Österreich)

> Wie oben, mit diesen Änderungen: Rechtsgrundlage nach Datenschutzrecht: {Art. 6 Abs. 1 lit. f DSGVO, Interesse an
> …}. Arbeitsrechtlich beruht die Einführung auf {der Betriebsvereinbarung nach § 96a {bzw. § 96 Abs. 1 Z 3} ArbVG vom
> {Datum}} {ohne Betriebsrat: Ihrer Zustimmung nach § 10 AVRAG; ohne schriftliche Vereinbarung über die Dauer können
> Sie sie jederzeit ohne Frist schriftlich kündigen}. Beschwerde bei der österreichischen Datenschutzbehörde
> ({Anschrift laut dsb.gv.at}).

## Sources

The norms above link to the official texts (gesetze-im-internet.de, RIS, EUR-Lex for the GDPR). Rulings: CJEU C-34/21
(30 March 2023), C-65/23 (19 December 2024), C-487/21 (4 May 2023) and C-579/21 (22 June 2023, on the copy and on logs
of access); BAG 1 ABR 16/23 (16 July 2024), 1 ABR 14/22 (9 May 2023), 8 AZR 209/21 (8 May 2025); OGH 8 ObA 288/01p
(13 June 2002). Open: a newer DSK list, WP 248, § 26 (1) sentence 2 BDSG (detecting crimes, for the access process on
a suspicion) and the reach of the last part of § 2 (2) DSFA-V were not checked again; changes to the GDPR by the EU
"digital omnibus" were not adopted as of this writing.
