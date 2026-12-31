// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"regexp"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
)

// Self-disclosure (T-44): what the log holds about a person, for them to take away (GDPR Art. 15). Their own entries,
// and the entries of others that name them in a known form, with those others blacked out. The time, the action and
// the object of an entry always go out; in the person's own entries too, identifiers of others, reasons typed as free
// text and the details of objects the person may not read now are masked (review of T-44): what is masked the
// controller gives on request, after weighing the rights of the others (Art. 15 (4) GDPR).

// What stands in the detail of an entry instead of what is masked.
const (
	MaskedSomeone = "someone"
	MaskedReason  = "[reason withheld]"
	MaskedObject  = "[withheld: you may not read this object now]"
)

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
	// An auditor reads by the pseudonym of the person (T-133): that reading is about them too.
	var own string
	if err := db.pool.QueryRow(ctx, "SELECT log_pseudonym($1)", accountID).Scan(&own); err != nil {
		return nil, err
	}
	rows, err := db.pool.Query(ctx, `SELECT l.id, l.at, l.actor, l.via = 'agent', l.class, l.action, l.object,
			o.id IS NOT NULL AND object_may(l.object, $1, 'read'), o.title, l.detail
		FROM audit_log l LEFT JOIN objects o ON o.id = l.object
		WHERE l.actor = $1 OR (l.action = ANY ($2::text[]) AND (starts_with(l.detail, $1 || ' ') OR starts_with(l.detail, 'actor ' || $1)
			OR $3 <> '' AND starts_with(l.detail, 'actor ' || $3) OR starts_with(l.detail, 'person ' || $1 || ' ') OR l.detail = 'to ' || $1))
		ORDER BY l.id`, accountID, actions, own)
	if err != nil {
		return nil, err
	}
	all, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Entry, error) {
		var e Entry
		var readable bool
		var title *string
		err := row.Scan(&e.ID, &e.At, &e.Actor, &e.Agent, &e.Class, &e.Action, &e.Object, &readable, &title, &e.Detail)
		if readable && title != nil {
			e.ObjectTitle = *title
		} else if e.Object != "" && e.Actor == accountID && e.Detail != "" {
			// What the entry says of an object the person may not read now (a path, a name) stays with the controller.
			e.Detail, e.Masked = MaskedObject, true
		}
		return e, err
	})
	if err != nil {
		return nil, err
	}
	mask, err := db.maskOthers(ctx, accountID)
	if err != nil {
		return nil, err
	}
	type form struct {
		re   *regexp.Regexp
		says string
	}
	forms := map[string][]form{}
	quoted := regexp.QuoteMeta(accountID)
	if own != "" {
		quoted = "(?:" + quoted + "|" + regexp.QuoteMeta(own) + ")"
	}
	for action, list := range aboutYou {
		for _, f := range list {
			forms[action] = append(forms[action], form{regexp.MustCompile(strings.Replace(f.form, "ME", quoted, 1)), f.says})
		}
	}
	out := all[:0]
	for _, e := range all {
		if e.Actor == accountID {
			if !e.Masked {
				detail := e.Detail
				if e.Action == LogRead {
					// The reason of a reading is typed as free text, and may name or suspect others.
					if head, _, ok := strings.Cut(detail, ": "); ok {
						detail = head + ": " + MaskedReason
					}
				}
				detail = mask(detail)
				e.Masked = detail != e.Detail
				e.Detail = detail
			}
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

// idPlaces are where an identifier of an account stands in the details the log writes (group 2): the account of the
// gate, on whose behalf, the person of a right, the actor of a reading, the new owner, the person of a reset or a Samba
// user, and the account a detail of an invitation, a sign-in link, a group or a lock begins with. What stands there is
// masked unless it is the person's own, also when no account has it (any more): an invited person who never signed in,
// an account gone (review round 5 of T-44).
var idPlaces = []*regexp.Regexp{
	regexp.MustCompile(`(\(gate |behalf of |person |person:|actor |^to |access of |Samba user |user \S+ of |^new sign-in link for |confirmed by |groups of )([^\s,;:()]+)`),
	regexp.MustCompile(`(^)([^\s,;:()]+) (\(gate |locked |unlocked |into |out of |made an administrator|no longer an administrator|taken out of )`),
}

// namedPerson is "Name (ID)" behind "person " as DescribeDecision writes it; the name may be of several words and hold
// brackets. It never reaches past a ";", which ends what the line says of one.
var namedPerson = regexp.MustCompile(`^([^;]*?) \(([^\s()]+)\)( on |;|$)`)

// maskOthers returns what masks the identifiers of every other account of the tenant in a detail of the person's own
// entries: the ID, the login, the name, the e-mail address, the account in the gate and the Samba users, each where it
// stands as a whole word, in any case, but those of digits only; and whatever stands where an identifier stands
// (idPlaces), but the person's own.
// maskAccount masks every identifier of one account wherever it stands as a word, its ID of digits too (B-29): an entry
// shown under the pseudonym of its actor names them nowhere, or the detail would tell whom the pseudonym stands for.
func (db *DB) maskAccount(ctx context.Context, accountID string) (func(string) string, error) {
	rows, err := db.pool.Query(ctx, `SELECT unnest(ARRAY[id, login, name, email, coalesce(remote_id, '')]) FROM accounts WHERE id = $1
		UNION SELECT name FROM samba_accounts WHERE account = $1`, accountID)
	if err != nil {
		return nil, err
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	words := []string{regexp.QuoteMeta(accountID)}
	for _, n := range names {
		if n = strings.TrimSpace(n); n != "" && n != accountID {
			words = append(words, regexp.QuoteMeta(n))
		}
	}
	slices.SortFunc(words, func(a, b string) int { return len(b) - len(a) })
	word := regexp.MustCompile(`(?i)(^|[^\p{L}\p{N}_@.-])(` + strings.Join(words, "|") + `)($|[^\p{L}\p{N}_@.-])`)
	return func(detail string) string {
		for range 2 {
			detail = word.ReplaceAllString(detail, "${1}"+MaskedSomeone+"${3}")
		}
		return detail
	}, nil
}

func (db *DB) maskOthers(ctx context.Context, accountID string) (func(string) string, error) {
	rows, err := db.pool.Query(ctx, `SELECT a.id FROM accounts a WHERE a.id <> $1
		UNION SELECT a.login FROM accounts a WHERE a.id <> $1
		UNION SELECT a.name FROM accounts a WHERE a.id <> $1
		UNION SELECT a.email FROM accounts a WHERE a.id <> $1
		UNION SELECT a.remote_id FROM accounts a WHERE a.id <> $1 AND a.remote_id IS NOT NULL
		UNION SELECT s.name FROM samba_accounts s WHERE s.account <> $1`, accountID)
	if err != nil {
		return nil, err
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	// Who the person is stays: a name or login another shares is theirs too.
	rows, err = db.pool.Query(ctx, `SELECT unnest(ARRAY[id, login, name, email, coalesce(remote_id, '')]) FROM accounts WHERE id = $1
		UNION SELECT name FROM samba_accounts WHERE account = $1`, accountID)
	if err != nil {
		return nil, err
	}
	own, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	isOwn := func(n string) bool {
		return slices.ContainsFunc(own, func(o string) bool { return o != "" && strings.EqualFold(o, n) })
	}
	// An own name of several words stands whole at a place, where only its first word is matched: it ends at the end of
	// the detail or at a separator, such as " (" before the ID, so that a longer name of another stays masked.
	ownName := func(rest string) bool {
		return slices.ContainsFunc(own, func(o string) bool {
			if !strings.Contains(o, " ") || len(rest) < len(o) || !strings.EqualFold(rest[:len(o)], o) {
				return false
			}
			after := rest[len(o):]
			return after == "" || strings.HasPrefix(after, " (") || strings.ContainsRune(",;:)", rune(after[0]))
		})
	}
	var words []string
	for _, n := range names {
		// Digits alone are a count elsewhere: an identifier of digits is masked where an identifier stands.
		if n = strings.TrimSpace(n); n != "" && !isOwn(n) && strings.Trim(n, "0123456789") != "" {
			words = append(words, regexp.QuoteMeta(n))
		}
	}
	// The longest first, so that "Anna Berg" is masked whole and not as "Anna".
	slices.SortFunc(words, func(a, b string) int { return len(b) - len(a) })
	var word *regexp.Regexp
	if len(words) > 0 {
		word = regexp.MustCompile(`(?i)(^|[^\p{L}\p{N}_@.-])(` + strings.Join(words, "|") + `)($|[^\p{L}\p{N}_@.-])`)
	}
	return func(detail string) string {
		if word != nil {
			// A match takes the character after it, so that two names side by side need a second pass.
			for range 2 {
				detail = word.ReplaceAllString(detail, "${1}"+MaskedSomeone+"${3}")
			}
		}
		for _, place := range idPlaces {
			var b strings.Builder
			last := 0
			for _, at := range place.FindAllStringSubmatchIndex(detail, -1) {
				// A place inside a name that was just taken whole.
				if at[4] < last {
					continue
				}
				if detail[at[2]:at[3]] == "person " {
					if m := namedPerson.FindStringSubmatch(detail[at[4]:]); m != nil {
						// The ID tells whose the whole is. Of an account that is gone nobody knows the name any more,
						// so all of it goes (T-181), but a name the person bears themselves.
						if !isOwn(m[2]) {
							name := MaskedSomeone
							if isOwn(m[1]) {
								name = m[1]
							}
							b.WriteString(detail[last:at[4]])
							b.WriteString(name + " (" + MaskedSomeone + ")")
							last = at[4] + len(m[1]+" ("+m[2]+")")
						}
						continue
					}
				}
				if v := detail[at[4]:at[5]]; v != MaskedSomeone && !isOwn(v) && !ownName(detail[at[4]:]) {
					b.WriteString(detail[last:at[4]])
					b.WriteString(MaskedSomeone)
					last = at[5]
				}
			}
			detail = b.String() + detail[last:]
		}
		return detail
	}, nil
}
