// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"
)

// Self-disclosure (T-44): what the log holds about a person, for them to take away (GDPR Art. 15). Their own entries,
// and the entries of others that name them in a known form, with those others blacked out.

// aboutYou are the forms in which an entry of another names an account, by action: the account's ID stands for ME. A
// form matches the whole detail, so an ID that begins another one (12 and 123) names nothing; an entry of another in
// no known form is left out. Each turns into what it says of the account, without who did it or who else is named.
var aboutYou = map[string][]struct{ form, says string }{
	LogMember: {
		{`^ME (into|out of) (\S+)$`, "you $1 $2"},
		{`^ME taken out of ([0-9]+) of the groups of \S+ instead of a lock; on behalf of .*$`, "you taken out of $1 groups instead of a lock"},
	},
	LogAdmin:    {{`^ME (made an administrator|no longer an administrator)$`, "you $1"}},
	LogLocked:   {{`^ME locked \(gate .*\); on behalf of .*$`, "you locked"}},
	LogUnlocked: {{`^ME unlocked \(gate .*\); on behalf of .*$`, "you unlocked"}},
	LogGrant:    {{`^person ME (.+)$`, "you $1"}},
	LogOwner:    {{`^to ME$`, "to you"}},
	// The reason of a reading is left out: it may name others. Who read is the controller's to tell (EuGH C-579/21).
	LogRead: {{`^actor ME(, before [0-9]+)?(: .*)?$`, "your entries were read"}},
}

// Disclosure returns the entries of the log about an account, oldest first: those it made (also through its agents),
// with the titles of the objects it may read now, and those of others in the forms of aboutYou, without who made them.
func (db *DB) Disclosure(ctx context.Context, accountID string) ([]Entry, error) {
	actions := make([]string, 0, len(aboutYou))
	for action := range aboutYou {
		actions = append(actions, action)
	}
	rows, err := db.pool.Query(ctx, `SELECT l.id, l.at, l.actor, l.via = 'agent', l.class, l.action, l.object,
			CASE WHEN o.id IS NOT NULL AND object_may(l.object, $1, 'read') THEN o.title ELSE '' END, l.detail
		FROM audit_log l LEFT JOIN objects o ON o.id = l.object
		WHERE l.actor = $1 OR (l.action = ANY ($2::text[]) AND (starts_with(l.detail, $1 || ' ') OR starts_with(l.detail, 'actor ' || $1)
			OR starts_with(l.detail, 'person ' || $1 || ' ') OR l.detail = 'to ' || $1))
		ORDER BY l.id`, accountID, actions)
	if err != nil {
		return nil, err
	}
	all, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Entry, error) {
		var e Entry
		err := row.Scan(&e.ID, &e.At, &e.Actor, &e.Agent, &e.Class, &e.Action, &e.Object, &e.ObjectTitle, &e.Detail)
		return e, err
	})
	if err != nil {
		return nil, err
	}
	type form struct {
		re   *regexp.Regexp
		says string
	}
	forms := map[string][]form{}
	quoted := regexp.QuoteMeta(accountID)
	for action, list := range aboutYou {
		for _, f := range list {
			forms[action] = append(forms[action], form{regexp.MustCompile(strings.Replace(f.form, "ME", quoted, 1)), f.says})
		}
	}
	out := all[:0]
	for _, e := range all {
		if e.Actor == accountID {
			out = append(out, e)
			continue
		}
		for _, f := range forms[e.Action] {
			if f.re.MatchString(e.Detail) {
				e.Detail = f.re.ReplaceAllString(e.Detail, f.says)
				e.Actor, e.ActorName, e.Agent = "", "", false
				out = append(out, e)
				break
			}
		}
	}
	return out, nil
}
