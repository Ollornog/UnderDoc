// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Releases of the audit view (T-133, docs/rights.md#the-log): the auditor reads the entries of others under a pseudonym;
// a release a second person gives shows the names of the entries in its time span and filter, for 24 hours. Each step
// is an entry of the class audit.
const (
	LogReleaseAsked     = "log release asked"
	LogReleased         = "log released"
	LogReleaseRefused   = "log release refused"
	LogReleaseWithdrawn = "log release withdrawn"
)

// releaseActions are the steps of a release.
var releaseActions = []string{LogReleaseAsked, LogReleased, LogReleaseRefused, LogReleaseWithdrawn}

// LogReleaseFor is how long a release shows the names, from its decision, on the clock of the database. It is fixed:
// a setting would be one more thing a works agreement has to name.
const LogReleaseFor = 24 * time.Hour

// LogReleaseAsk is what an auditor asks to see by name: why, which time span of the log, and optionally which object
// (with everything below it) and which pseudonym.
type LogReleaseAsk struct {
	Reason       string
	Since, Until time.Time
	Object       string
	Pseudonym    string
}

// LogRelease is a release of the audit view as the administrators and auditors of the tenant see it. The account a
// pseudonym stands for is never part of it.
type LogRelease struct {
	ID                       int64
	AskedBy, AskedByName     string
	Reason                   string
	Since, Until, AskedAt    time.Time
	Object, ObjectTitle      string
	Pseudonym                string
	DecidedBy, DecidedByName string
	// DecidedAt, ExpiresAt and WithdrawnAt are zero while it has none.
	DecidedAt, ExpiresAt time.Time
	WithdrawnBy          string
	WithdrawnAt          time.Time
	State                string
}

// States of a release.
const (
	LogReleaseStateAsked     = "asked"
	LogReleaseStateReleased  = "released"
	LogReleaseStateRefused   = "refused"
	LogReleaseStateWithdrawn = "withdrawn"
	LogReleaseStateExpired   = "expired"
)

// ErrLogReleaseAsk is a release asked without a reason of at most 200 characters, with a time span that does not
// start before it ends, or with an object or a pseudonym the log does not know.
var ErrLogReleaseAsk = errors.New("a release of the log needs a reason of at most 200 characters, a time span that starts before it ends, and an object and a pseudonym that are known")

// ErrLogReleaseClosed is a decision on a release that was decided or withdrawn already, or a withdrawal of one that
// shows nothing any more.
var ErrLogReleaseClosed = errors.New("this release was decided or withdrawn already")

// ErrLogReleaseAsker is a release asked by anyone but an auditor.
var ErrLogReleaseAsker = fmt.Errorf("%w: only an auditor asks for a release of the log", ErrNotAllowed)

// ErrLogReleaseDecider is a decision by whoever may not give one: someone neither administrator nor auditor, a
// delegated administrator, or the one who asked.
var ErrLogReleaseDecider = fmt.Errorf("%w: another person decides on a release of the log, an administrator or an auditor, never the one who asked", ErrNotAllowed)

// mayDecide tells whether the actor may decide on a release, withdraw one and list them: an administrator, not a
// delegated one, or an auditor, never an agent.
func mayDecide(ctx context.Context, actor Actor) bool {
	return !requestAgent(ctx) && (actor.Admin && !actor.Delegate || actor.Auditor)
}

// logActorOf returns the account a pseudonym of the log stands for in the tenant, "" for none. Only the database knows
// the salt; the pool asks it for the pseudonym of each account that has an entry.
func logActorOf(ctx context.Context, q interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}, pseudonym string) (string, error) {
	if !strings.HasPrefix(pseudonym, "p-") {
		return "", nil
	}
	var actor string
	err := q.QueryRow(ctx, `SELECT a.actor FROM (SELECT DISTINCT actor FROM audit_log WHERE actor <> '') a
		WHERE log_pseudonym(a.actor) = $1 LIMIT 1`, pseudonym).Scan(&actor)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return actor, err
}

// AskLogRelease asks for a release of the audit view: only an auditor does, never an agent. The entry names the
// pseudonym, never whom it stands for.
func (db *DB) AskLogRelease(ctx context.Context, actor Actor, in LogReleaseAsk) (int64, error) {
	if requestAgent(ctx) {
		return 0, ErrAgent
	}
	if !actor.Auditor {
		return 0, ErrLogReleaseAsker
	}
	in.Reason, in.Object, in.Pseudonym = strings.TrimSpace(in.Reason), strings.TrimSpace(in.Object), strings.TrimSpace(in.Pseudonym)
	if in.Reason == "" || len([]rune(in.Reason)) > 200 || in.Since.IsZero() || in.Until.IsZero() || !in.Since.Before(in.Until) {
		return 0, ErrLogReleaseAsk
	}
	var id int64
	err := pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		if in.Object != "" {
			var known bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM objects o WHERE o.id = $1 AND (NOT object_private(o.id) OR object_may(o.id, $2, 'read')))`,
				in.Object, actor.ID).Scan(&known); err != nil {
				return err
			}
			if !known {
				return ErrLogReleaseAsk
			}
		}
		of := ""
		if in.Pseudonym != "" {
			var err error
			if of, err = logActorOf(ctx, tx, in.Pseudonym); err != nil {
				return err
			}
			if of == "" {
				return ErrLogReleaseAsk
			}
		}
		if err := tx.QueryRow(ctx, `INSERT INTO log_releases (asked_by, reason, since, until, object, pseudonym, actor)
			VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`, actor.ID, in.Reason, in.Since, in.Until, in.Object, in.Pseudonym, of).Scan(&id); err != nil {
			return err
		}
		return writeLog(ctx, tx, actor.ID, "", LogReleaseAsked, in.Object, releaseDetail(id, in))
	})
	return id, err
}

// releaseDetail says what a release covers, for its entry: "release <id>: <since> to <until>, pseudonym <p>: <reason>".
func releaseDetail(id int64, in LogReleaseAsk) string {
	out := fmt.Sprintf("release %d: %s to %s", id, in.Since.UTC().Format(time.RFC3339), in.Until.UTC().Format(time.RFC3339))
	if in.Pseudonym != "" {
		out += ", pseudonym " + in.Pseudonym
	}
	return out + ": " + in.Reason
}

// DecideLogRelease releases a release asked for, or refuses it: an administrator, not a delegated one, or an auditor
// does, never the one who asked and never an agent. A release shows the names for LogReleaseFor from now.
func (db *DB) DecideLogRelease(ctx context.Context, actor Actor, id int64, release bool) error {
	if requestAgent(ctx) {
		return ErrAgent
	}
	if !mayDecide(ctx, actor) {
		return ErrLogReleaseDecider
	}
	return pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		var asker, askerName, object string
		err := tx.QueryRow(ctx, `UPDATE log_releases r SET decided_by = $2, decided_at = now(), released = $3,
				expires_at = CASE WHEN $3 THEN now() + make_interval(secs => $4) END
			WHERE r.id = $1 AND r.decided_by IS NULL AND r.withdrawn_at IS NULL AND r.asked_by <> $2
			RETURNING r.asked_by, coalesce((SELECT a.name FROM accounts a WHERE a.id = r.asked_by), r.asked_by), r.object`,
			id, actor.ID, release, LogReleaseFor.Seconds()).Scan(&asker, &askerName, &object)
		if errors.Is(err, pgx.ErrNoRows) {
			return releaseRefusal(ctx, tx, actor, id)
		}
		if err != nil {
			return err
		}
		action := LogReleaseRefused
		if release {
			action = LogReleased
		}
		return writeLog(ctx, tx, actor.ID, "", action, object, fmt.Sprintf("release %d of person %s (%s)", id, askerName, asker))
	})
}

// releaseRefusal tells why a release could not be decided on or withdrawn: there is none, the actor asked for it, or it
// is closed.
func releaseRefusal(ctx context.Context, tx pgx.Tx, actor Actor, id int64) error {
	var asker string
	err := tx.QueryRow(ctx, "SELECT asked_by FROM log_releases WHERE id = $1", id).Scan(&asker)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return ErrNotFound
	case err != nil:
		return err
	case asker == actor.ID:
		return ErrLogReleaseDecider
	}
	return ErrLogReleaseClosed
}

// WithdrawLogRelease ends a release before its time, or one still asked for: whoever may decide on one does, the one
// who asked included, never an agent.
func (db *DB) WithdrawLogRelease(ctx context.Context, actor Actor, id int64) error {
	if requestAgent(ctx) {
		return ErrAgent
	}
	if !mayDecide(ctx, actor) {
		return ErrLogReleaseDecider
	}
	return pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		var object string
		err := tx.QueryRow(ctx, `UPDATE log_releases SET withdrawn_by = $2, withdrawn_at = now()
			WHERE id = $1 AND withdrawn_at IS NULL AND (decided_by IS NULL OR released AND expires_at > now())
			RETURNING object`, id, actor.ID).Scan(&object)
		if errors.Is(err, pgx.ErrNoRows) {
			var known bool
			if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM log_releases WHERE id = $1)", id).Scan(&known); err != nil {
				return err
			}
			if !known {
				return ErrNotFound
			}
			return ErrLogReleaseClosed
		}
		if err != nil {
			return err
		}
		return writeLog(ctx, tx, actor.ID, "", LogReleaseWithdrawn, object, fmt.Sprintf("release %d", id))
	})
}

// LogReleases lists the releases of the tenant, the newest first, for whoever may decide on one. The title of an object
// in something private shows only to who may read it.
func (db *DB) LogReleases(ctx context.Context, actor Actor) ([]LogRelease, error) {
	if requestAgent(ctx) {
		return nil, ErrAgent
	}
	if !mayDecide(ctx, actor) {
		return nil, ErrLogReleaseDecider
	}
	rows, err := db.pool.Query(ctx, `SELECT r.id, r.asked_by, coalesce(a.name, r.asked_by), r.reason, r.since, r.until, r.asked_at,
			r.object, CASE WHEN o.id IS NULL OR NOT object_private(o.id) OR object_may(o.id, $1, 'read') THEN coalesce(o.title, '') ELSE '' END,
			r.pseudonym, coalesce(r.decided_by, ''), coalesce(d.name, r.decided_by, ''), r.decided_at, r.expires_at,
			coalesce(r.withdrawn_by, ''), r.withdrawn_at,
			CASE WHEN r.withdrawn_at IS NOT NULL THEN $2 WHEN r.decided_at IS NULL THEN $3 WHEN NOT r.released THEN $4
				WHEN r.expires_at > now() THEN $5 ELSE $6 END
		FROM log_releases r LEFT JOIN accounts a ON a.id = r.asked_by LEFT JOIN accounts d ON d.id = r.decided_by
			LEFT JOIN objects o ON o.id = r.object
		ORDER BY r.id DESC LIMIT 200`, actor.ID, LogReleaseStateWithdrawn, LogReleaseStateAsked, LogReleaseStateRefused,
		LogReleaseStateReleased, LogReleaseStateExpired)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (LogRelease, error) {
		var r LogRelease
		var decided, expires, withdrawn *time.Time
		err := row.Scan(&r.ID, &r.AskedBy, &r.AskedByName, &r.Reason, &r.Since, &r.Until, &r.AskedAt, &r.Object, &r.ObjectTitle,
			&r.Pseudonym, &r.DecidedBy, &r.DecidedByName, &decided, &expires, &r.WithdrawnBy, &withdrawn, &r.State)
		for _, t := range []struct {
			from *time.Time
			to   *time.Time
		}{{decided, &r.DecidedAt}, {expires, &r.ExpiresAt}, {withdrawn, &r.WithdrawnAt}} {
			if t.from != nil {
				*t.to = *t.from
			}
		}
		return r, err
	})
}
