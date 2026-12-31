// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Actions of the log (ADR-29). Opening and changing an object are kept once per account, object and hour; everything
// else each time.
const (
	LogOpen        = "open"
	LogChange      = "change"
	LogGrant       = "grant"
	LogInherit     = "inherit"
	LogOwner       = "owner"
	LogGroup       = "group"
	LogMember      = "member"
	LogAdmin       = "admin"
	LogLinkMade    = "link made"
	LogLinkRevoked = "link revoked"
	LogLinkRenewed = "link renewed"
	// LogLinkHistory is a change of what a link gives later readers of the history (T-91).
	LogLinkHistory  = "link history"
	LogLinkOpened   = "link opened"
	LogLinkUsed     = "link used"
	LogLinkPassword = "link wrong password"
	LogLinkUpload   = "link upload"
	LogKept         = "log kept"
	// LogRefused is an action a deny refused, with the deciding entry (ADR-36).
	LogRefused = "refused"
	// LogAgents is a change of what a person lets their agents do.
	LogAgents = "agents"
	// LogChecked and LogTakenBack are a check of a change by agents and its taking back (ADR-33), each kept.
	LogChecked   = "checked"
	LogTakenBack = "taken back"
	// LogPurge is deleting for good from the trash (B-3), each kept.
	LogPurge = "deleted for good"
	// Accounts through the gate's account API (T-33), each kept, with the person UnderDoc named to the gate as the one it
	// acted for (TinySesam-On-Behalf-Of).
	LogInvited    = "invited"
	LogSigninLink = "sign-in link"
	LogLocked     = "locked"
	LogUnlocked   = "unlocked"
	LogReset      = "access reset"
	LogAccount    = "account added"
	// LogInviteRefused is an invitation UnderDoc refused before the gate made anything, since a role of its allowlist
	// carries a permission it never gives with one, or the gate did not say what the roles carry (T-158); each kept.
	LogInviteRefused = "invitation refused"
	// LogRead is a reading of the log of others (T-44): who read, by which filter and why; each kept.
	LogRead = "log read"
	// LogAuditRole is the role of the auditor given to an account or taken from it by the gate, seen at a sign-in in a
	// session (T-44): no administrator gives it to themselves unseen. LogExport is a self-disclosure export.
	LogAuditRole = "audit role"
	LogExport    = "log export"
	// LogHistorySetting is a change of the setting of the tenant for later readers (T-67), with what it was before.
	LogHistorySetting = "history for later readers"
)

// LogExpired is the entry the expiry writes for what it deleted, per class (T-44): deleting the log is logged.
const LogExpired = "log expired"

// Classes of the log (T-44, docs/rights.md#the-log), each with its own retention and readers. The database decides the
// class of an entry from its action and whether an agent made it (log_class, migration 058).
const (
	// LogClassVersions is who changed which object when: the trail of the content.
	LogClassVersions = "versions"
	// LogClassAudit is rights, groups, accounts, invitations, locks, settings, share links, refusals, and everything an
	// agent did on behalf of a person.
	LogClassAudit = "audit"
	// LogClassAccess is who read which object. Off unless the tenant switched it on.
	LogClassAccess = "access"
	// LogClassAI is every use of an AI model (ADR-39): what went to the model, never a word of it, and how the call ended.
	LogClassAI = "ai"
	// LogClassFeeds is what the server fetched for the tenant (ADR-40): the host and how many fetches, never an address.
	LogClassFeeds = "feeds"
)

// hourly are the actions kept at most once per account, object and hour.
var hourly = map[string]bool{LogOpen: true, LogChange: true, LogLinkOpened: true, LogRefused: true}

// Log writes an entry of a person, or of nobody for a visitor without an account. Opening and changing are kept once per
// account, object and hour, so reading a page all day is one line an hour, not a thousand. A read (LogOpen) is written
// only while the tenant has the access class on (T-44: minimal by default).
func (db *DB) Log(ctx context.Context, actor, action, objectID, detail string) error {
	return writeLog(ctx, db.pool, actor, "", action, objectID, detail)
}

// LogAgent writes an entry of an agent acting for the person actor (T-44): it is audit, whatever the action, and shows
// the person and that an agent did it. An agent's read is no entry at all: only the state of what it read is kept
// (agent_reads, T-38), never a history.
func (db *DB) LogAgent(ctx context.Context, actor, action, objectID, detail string) error {
	if action == LogOpen {
		return nil
	}
	return writeLog(ctx, db.pool, actor, "agent", action, objectID, detail)
}

// logWriter writes an entry: the pool, or a transaction whose change and entry go in together or not at all.
type logWriter interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

func writeLog(ctx context.Context, w logWriter, actor, via, action, objectID, detail string) error {
	if len([]rune(detail)) > 1000 {
		detail = string([]rune(detail)[:1000])
	}
	// The class decides in the database, in the same statement: a read goes in only while the access class is on.
	const allowed = `(log_class($2, $5) <> 'access' OR coalesce((SELECT access_on FROM log_settings), false))`
	if hourly[action] {
		_, err := w.Exec(ctx, `INSERT INTO audit_log (actor, action, object, detail, via)
			SELECT $1, $2, $3, $4, $5 WHERE `+allowed+` AND NOT EXISTS (SELECT 1 FROM audit_log WHERE actor = $1 AND action = $2
				AND object = $3 AND via = $5 AND at > now() - interval '1 hour')`, actor, action, objectID, detail, via)
		return err
	}
	_, err := w.Exec(ctx, `INSERT INTO audit_log (actor, action, object, detail, via) SELECT $1, $2, $3, $4, $5 WHERE `+allowed,
		actor, action, objectID, detail, via)
	return err
}

// Entry is one line of the log, with the names of who and what where they are known.
type Entry struct {
	ID               int64
	At               time.Time
	Actor, ActorName string
	// Agent tells that an agent did it on behalf of Actor (T-44).
	Agent               bool
	Class               string
	Action              string
	Object, ObjectTitle string
	Detail              string
	// Masked tells that something of the entry was masked: of the detail in the self-disclosure (Disclosure), the
	// actor and the detail of an entry of another read without a person (LogEntries); and the entry of another the auditor
	// reads under a pseudonym (T-133).
	Masked bool
	// Pseudonym is what stands for the actor where the auditor reads under a pseudonym (T-133): Actor and ActorName are
	// it then. Empty where the entry shows its actor.
	Pseudonym string
}

// LogFilter narrows the log: to one object, to one actor, and to before an entry, for the next page.
type LogFilter struct {
	Object, Actor string
	Before        int64
	Limit         int
	// Reason says why the log of another person is read (T-44); a query by person needs one.
	Reason string
}

// ErrLogReason is a query of the log by another person without a reason, or with one longer than 200 characters.
var ErrLogReason = errors.New("reading the log of another person needs a reason, at most 200 characters")

// LogEntries returns the newest entries first. Administrators and auditors read the whole log (auditors only read it,
// T-44); everyone else what they did themselves and what happened to the objects they manage (ADR-29). Who read what
// (the class access) only the auditor reads (T-186): administrators and managers read the other classes, everyone their
// own reads. Reading the log
// of others is logged itself (T-44, action "log read", with the filter and the reason): a query of an administrator or
// an auditor, and a query by another person of anyone, which needs a reason.
// Such an entry is read by administrators and by who read, not by the managers of the object whose log was read.
// The auditor reads the entries of others under pseudonyms, with the detail masked, but where a release of a second
// person shows them (T-133, LogRelease); ?actor= takes a pseudonym too. The reads of others (the class access) the
// auditor reads only within such a release, by name, and outside one not at all, under no pseudonym and in no number
// (T-201): a stable pseudonym beside the versions of the same page, which show names, would tell whom it stands for.
func (db *DB) LogEntries(ctx context.Context, actor Actor, f LogFilter) ([]Entry, error) {
	if f.Limit <= 0 || f.Limit > 500 {
		f.Limit = 100
	}
	f.Reason = strings.TrimSpace(f.Reason)
	all := actor.Admin || actor.Auditor
	// By person, the log of another needs a reason, also of whoever only manages objects (review of T-44): they read
	// what that person did to them, and a team lead reading by person is what the works council asks about.
	byPerson := f.Actor != "" && f.Actor != actor.ID
	if len([]rune(f.Reason)) > 200 || byPerson && f.Reason == "" {
		return nil, ErrLogReason
	}
	// The auditor reads the entries of others under a pseudonym (T-133), but those a release they asked for shows; an
	// administrator who is an auditor too reads by name what an administrator reads. The class access of others shows
	// only where a release shows names (h.hidden false), in its time span, on the objects kept at its decision (B-30),
	// which lay below its object at its request too (B-42), and of its pseudonym, and is left out otherwise, in the statement, before the limit, so that no page comes short
	// (T-201).
	// The steps of a release show by name: the list of the releases names who asked and who decided, and the same
	// release under a pseudonym would tell whom it stands for. Whoever manages the object of a release reads none of
	// its steps, as no reading of the log (an inquiry may be about them). A reading of the log shows by name too, with
	// its detail masked: whoever asks or decides reads the log right before, and a reading under a pseudonym next to
	// the step by name would tell whom the pseudonym stands for.
	// The database decides per entry, before the limit, and a filter by person meets only what the reader sees of it:
	// a name or an ID only the entries shown by name, a pseudonym only the entries shown under it. Otherwise the answer
	// to a filter would tell whom a pseudonym stands for.
	byName, byPseudonym := f.Actor, ""
	if strings.HasPrefix(f.Actor, "p-") {
		byName = ""
		var err error
		if byPseudonym, err = logActorOf(ctx, db.pool, f.Actor); err != nil {
			return nil, err
		}
	}
	var entries []Entry
	var named []bool // readings of the log by name with their detail masked
	if byName != "" || byPseudonym != "" || f.Actor == "" {
		rows, err := db.pool.Query(ctx, `SELECT l.id, l.at, l.actor, coalesce(a.name, l.actor), l.via = 'agent', l.class, l.action, l.object, coalesce(o.title, ''), l.detail,
				m.masked, CASE WHEN m.masked AND l.actor <> '' THEN log_pseudonym(l.actor) ELSE '' END, h.hidden AND NOT m.masked
			FROM audit_log l LEFT JOIN accounts a ON a.id = l.actor LEFT JOIN objects o ON o.id = l.object
			CROSS JOIN LATERAL (SELECT CASE WHEN $10 AND (NOT $11 OR l.class = $8) AND l.actor <> $1 AND NOT l.action = ANY($13)
				THEN NOT log_released(l.at, l.object, l.actor, $1) ELSE false END AS hidden) h
			CROSS JOIN LATERAL (SELECT h.hidden AND l.action <> $7 AS masked) m
			WHERE ($2 = '' OR l.object = $2) AND ($3 = '' OR l.actor = $3 AND NOT m.masked) AND ($12 = '' OR l.actor = $12 AND m.masked)
			  AND ($4 = 0 OR l.id < $4)
			  AND ($5 OR l.actor = $1 OR (l.object <> '' AND l.action <> $7 AND NOT l.action = ANY($13) AND object_may(l.object, $1, 'manage')))
			  AND (l.object = '' OR o.id IS NULL OR NOT object_private(l.object) OR object_may(l.object, $1, 'read'))
			  AND (l.class <> $8 OR l.actor = $1 OR $9 AND NOT h.hidden)
			ORDER BY l.id DESC LIMIT $6`, actor.ID, f.Object, byName, f.Before, all, f.Limit, LogRead, LogClassAccess, actor.Auditor,
			actor.Auditor, actor.Admin, byPseudonym, releaseActions)
		if err != nil {
			return nil, err
		}
		if entries, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (Entry, error) {
			var e Entry
			var n bool
			err := row.Scan(&e.ID, &e.At, &e.Actor, &e.ActorName, &e.Agent, &e.Class, &e.Action, &e.Object, &e.ObjectTitle, &e.Detail,
				&e.Masked, &e.Pseudonym, &n)
			named = append(named, n)
			return e, err
		}); err != nil {
			return nil, err
		}
	}
	// Under a pseudonym the entry shows neither who nor whom: the detail names nobody of the tenant but the reader.
	var mask func(string) string
	actorMasks := map[string]func(string) string{}
	for i := range entries {
		e := &entries[i]
		if !e.Masked && !named[i] {
			continue
		}
		if mask == nil {
			var err error
			if mask, err = db.maskOthers(ctx, actor.ID); err != nil {
				return nil, err
			}
		}
		detail := e.Detail
		if e.Action != LogExpired {
			e.Detail = mask(e.Detail)
		}
		if named[i] {
			continue
		}
		if e.Actor != "" {
			// maskOthers keeps what is the reader's and masks an ID of digits only where an ID stands: the actor behind
			// the pseudonym is named nowhere in the detail, by no identifier (B-29).
			if e.Action != LogExpired {
				actorMask, ok := actorMasks[e.Actor]
				if !ok {
					var err error
					if actorMask, err = db.maskAccount(ctx, e.Actor); err != nil {
						return nil, err
					}
					actorMasks[e.Actor] = actorMask
				}
				e.Detail = actorMask(e.Detail)
			}
			e.Actor, e.ActorName = e.Pseudonym, e.Pseudonym
		} else {
			// Of nobody (an expiry, a visitor of a link) only a detail that named someone is masked.
			e.Masked = e.Detail != detail
		}
	}
	// The expiry of the class access says that reads went, not how many (T-201): an hour's count of the reads that went
	// is a count of the reads of an hour 90 days before, outside any release. The entry itself stays as it is, in the
	// chain of the class audit.
	// Likewise a self-disclosure export of another says its format, not how many entries went out (review of T-201):
	// the export holds the person's own reads, so two counts told how many pages they opened in between. The export
	// writes no count since; an entry written before keeps it for its actor only.
	for i := range entries {
		e := &entries[i]
		if rest, ok := strings.CutPrefix(e.Detail, LogClassAccess+": "); ok && e.Action == LogExpired {
			if _, tail, ok := strings.Cut(rest, " "); ok {
				e.Detail, e.Masked = LogClassAccess+": "+tail, true
			}
		}
		if format, _, ok := strings.Cut(e.Detail, ", "); ok && e.Action == LogExport && e.Actor != actor.ID {
			e.Detail, e.Masked = format, true
		}
	}
	var err error
	// Without ?actor= whoever only manages objects reads what happened to them, not who did it (review round 5 of T-44):
	// the entries of others lose their actor and their detail, which names people. Who it was is a reading by person,
	// with a reason and its entry; the person's own entries stay whole.
	if err == nil && !all && f.Actor == "" {
		for i := range entries {
			if e := &entries[i]; e.Actor != actor.ID {
				e.Actor, e.ActorName, e.Detail, e.Masked = "", MaskedSomeone, "", true
			}
		}
	}
	// The reading is written after it, so that it is not in its own answer; without its entry there is no answer.
	if err == nil && (all && f.Actor != actor.ID || byPerson) {
		if err := db.Log(ctx, actor.ID, LogRead, f.Object, logReadDetail(f)); err != nil {
			return nil, err
		}
	}
	return entries, err
}

// LogSettings are how long each class of the log keeps an entry, in days, and whether reads are logged at all (T-44).
type LogSettings struct {
	AuditDays, VersionsDays, AccessDays, AIDays, FeedsDays int
	// AccessOn logs who read which object. Switching it on needs AccessConfirmed: who confirmed that its requirements
	// are met (ErrLogConfirm).
	AccessOn        bool
	AccessConfirmed string
	Changed         time.Time
}

// LogClass is a class of the log with the default and the bounds of its retention, a proposal an operator checks against
// its own rules (docs/rights.md#the-log).
type LogClass struct {
	Name                 string
	DefaultDays, MinDays int
	MaxDays              int
}

// LogClasses are the classes of the log: versions, audit, the uses of AI and what the server fetched a year by default
// (ADR-29, 2026-11-19; ADR-39; ADR-40), reads 90 days.
var LogClasses = []LogClass{
	{Name: LogClassVersions, DefaultDays: 365, MinDays: 30, MaxDays: 3650},
	{Name: LogClassAudit, DefaultDays: 365, MinDays: 30, MaxDays: 3650},
	{Name: LogClassAccess, DefaultDays: 90, MinDays: 7, MaxDays: 365},
	{Name: LogClassAI, DefaultDays: 365, MinDays: 30, MaxDays: 3650},
	{Name: LogClassFeeds, DefaultDays: 365, MinDays: 30, MaxDays: 3650},
}

// DefaultLogSettings are the settings of a tenant that set none: access off.
func DefaultLogSettings() LogSettings {
	return LogSettings{VersionsDays: LogClasses[0].DefaultDays, AuditDays: LogClasses[1].DefaultDays, AccessDays: LogClasses[2].DefaultDays,
		AIDays: LogClasses[3].DefaultDays, FeedsDays: LogClasses[4].DefaultDays}
}

// ErrLogKeep is a retention outside the bounds of its class.
var ErrLogKeep = errors.New("a class of the log keeps its entries within its bounds: versions, audit, ai and feeds 30 to 3650 days, access 7 to 365")

// ErrLogConfirm is switching the access class on without confirming that its requirements are met: with a works
// council a works agreement; without one the information of the people, and in Austria, where human dignity is
// touched, the consent of each person. Information alone never replaces co-determination (review of T-44).
var ErrLogConfirm = errors.New("logging reads needs the case it is switched on in and a confirmation that its requirements are met: with a works council a works agreement; without one the people informed and, in Austria where human dignity is touched, the consent of each person")

// LogCase is one of the cases in which reads are switched on (T-136): where, with or without a works council, and what
// the administrator confirms for it. Information alone never replaces co-determination, so no case with a works
// council confirms only that the people were informed.
type LogCase struct {
	Key, Where, Confirm string
}

// LogCases are the four cases, Germany and Austria, each with and without a works council
// (docs/log-and-co-determination.md).
var LogCases = []LogCase{
	{Key: "de-council", Where: "Germany, with a works council",
		Confirm: "A works agreement on logging reads is in place, or a ruling of the conciliation board (§ 87 (1) no. 6 BetrVG)."},
	{Key: "de-none", Where: "Germany, without a works council",
		Confirm: "The people were informed before reads are logged, and the legal basis is documented."},
	{Key: "at-council", Where: "Austria, with a works council",
		Confirm: "A works agreement on logging reads is in place (§ 96 (1) 3 ArbVG where human dignity is touched, otherwise § 96a ArbVG)."},
	{Key: "at-none", Where: "Austria, without a works council",
		Confirm: "Each person consented in writing where human dignity is touched (§ 10 AVRAG), and the people were informed."},
}

// LogCaseOf returns the case of a key, and whether there is one.
func LogCaseOf(key string) (LogCase, bool) {
	for _, c := range LogCases {
		if c.Key == key {
			return c, true
		}
	}
	return LogCase{}, false
}

// LogSettingsOf returns the settings of the log of the tenant of ctx.
func (db *DB) LogSettingsOf(ctx context.Context) (LogSettings, error) {
	s := DefaultLogSettings()
	err := db.pool.QueryRow(ctx, "SELECT keep_days, versions_days, access_days, ai_days, feeds_days, access_on, access_confirmed, changed FROM log_settings").
		Scan(&s.AuditDays, &s.VersionsDays, &s.AccessDays, &s.AIDays, &s.FeedsDays, &s.AccessOn, &s.AccessConfirmed, &s.Changed)
	if errors.Is(err, pgx.ErrNoRows) {
		return DefaultLogSettings(), nil
	}
	return s, err
}

// SetLogSettings sets the settings of the log of the tenant of ctx. Only administrators do; the caller checks and logs
// it. Switched off, the confirmation is dropped; reads logged before stay until their class expires them.
func (db *DB) SetLogSettings(ctx context.Context, s LogSettings) error {
	for _, c := range []struct {
		days  int
		class LogClass
	}{{s.VersionsDays, LogClasses[0]}, {s.AuditDays, LogClasses[1]}, {s.AccessDays, LogClasses[2]}, {s.AIDays, LogClasses[3]}, {s.FeedsDays, LogClasses[4]}} {
		if c.days < c.class.MinDays || c.days > c.class.MaxDays {
			return ErrLogKeep
		}
	}
	s.AccessConfirmed = strings.TrimSpace(s.AccessConfirmed)
	if !s.AccessOn {
		s.AccessConfirmed = ""
	} else if s.AccessConfirmed == "" {
		return ErrLogConfirm
	}
	if len([]rune(s.AccessConfirmed)) > 200 {
		s.AccessConfirmed = string([]rune(s.AccessConfirmed)[:200])
	}
	_, err := db.pool.Exec(ctx, `INSERT INTO log_settings (keep_days, versions_days, access_days, ai_days, feeds_days, access_on, access_confirmed)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (tenant) DO UPDATE SET keep_days = EXCLUDED.keep_days, versions_days = EXCLUDED.versions_days,
			access_days = EXCLUDED.access_days, ai_days = EXCLUDED.ai_days, feeds_days = EXCLUDED.feeds_days, access_on = EXCLUDED.access_on,
			access_confirmed = EXCLUDED.access_confirmed, changed = now()`, s.AuditDays, s.VersionsDays, s.AccessDays, s.AIDays, s.FeedsDays, s.AccessOn, s.AccessConfirmed)
	return err
}

// ExpireLog deletes the entries of the log of the tenant of ctx that their class keeps no longer and returns how many
// went; the class audit counts from when an entry joined its chain (M12). What went is logged, per class, as one entry
// of the audit class (T-44). The pool may not delete from the log (T-157): the functions of migration 140 do, on the
// clock of the database and never younger than the least retention of the class, whatever the settings say.
func (db *DB) ExpireLog(ctx context.Context) (int64, error) {
	s, err := db.LogSettingsOf(ctx)
	if err != nil {
		return 0, err
	}
	var total int64
	for _, c := range []struct {
		class string
		days  int
	}{{LogClassVersions, s.VersionsDays}, {LogClassAudit, s.AuditDays}, {LogClassAccess, s.AccessDays}, {LogClassAI, s.AIDays}, {LogClassFeeds, s.FeedsDays}} {
		var n int64
		if c.class == LogClassAudit {
			// The class audit is a chain (T-134): what goes leaves its place behind. Its age counts from when it joined
			// the chain (M12), so an entry dated back does not go at once.
			err = db.pool.QueryRow(ctx, "SELECT audit_expire($1, false)", c.days).Scan(&n)
		} else {
			err = db.pool.QueryRow(ctx, "SELECT log_expire($1, $2)", c.class, c.days).Scan(&n)
		}
		if err != nil {
			return total, err
		}
		if n > 0 {
			total += n
			detail := fmt.Sprintf("%s: %d entries older than %d days", c.class, n, c.days)
			if err := writeLog(ctx, db.pool, "", "", LogExpired, "", detail); err != nil {
				return total, err
			}
		}
	}
	// A release goes with the class audit, which holds its steps (T-133): its reason, who took part and the account
	// behind its pseudonym are kept no longer than they are. That holds for one nobody decided too (B-34); only a
	// release that shows names now stays until it runs out.
	if _, err := db.pool.Exec(ctx, `DELETE FROM log_releases WHERE asked_at < now() - make_interval(days => greatest($1, 30))
		AND NOT (released AND withdrawn_at IS NULL AND expires_at > now())`, s.AuditDays); err != nil {
		return total, err
	}
	// The entries of the expiry itself go with the audit class, but never the last one: it says what went before.
	var n int64
	err = db.pool.QueryRow(ctx, "SELECT audit_expire($1, true)", s.AuditDays).Scan(&n)
	return total, err
}

// Private tells whether an object lies in something private.
func (db *DB) Private(ctx context.Context, objectID string) (bool, error) {
	return isPrivate(ctx, db.pool, objectID)
}

// logReadDetail says the filter of a reading of the log in words, for its entry: "actor <id>, object <id>, before
// <entry>: <reason>", or "all" for the newest entries of everyone.
func logReadDetail(f LogFilter) string {
	var parts []string
	if f.Actor != "" {
		parts = append(parts, "actor "+f.Actor)
	}
	if f.Before != 0 {
		parts = append(parts, fmt.Sprintf("before %d", f.Before))
	}
	out := strings.Join(parts, ", ")
	if out == "" {
		out = "all"
	}
	if f.Reason != "" {
		out += ": " + f.Reason
	}
	return out
}
