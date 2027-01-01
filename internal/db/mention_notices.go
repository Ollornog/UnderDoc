// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/Ollornog/UnderDoc/internal/markdown"
)

// Notices that one person's writing sends to another (M-16, docs/page-kinds.md#replies): a reply to a comment and a
// mention, @login in a comment or in the text of a page. Whoever is told must be able to read the object at that moment;
// the inbox asks again each time it shows a notice (noticeSeen). A notice holds no title and no text, it grants
// nothing, and it is all that is kept of a mention: of someone who may not read, nothing is.
//
// Who reads is object_readers: every account judged as a person, never as the request that writes, so an agent's write
// does not judge its reader as an agent. Locked accounts read nothing; service accounts have no inbox.

// maxMentions is how many names one text mentions at most.
const maxMentions = 50

// maxSuggestions is how many people the picker offers at once.
const maxSuggestions = 8

// mentionPattern is a login after @: of letters, digits and ._+- (ending in none of the signs, so the full stop of a
// sentence is not part of it), perhaps the login of a mail address, or any other login in double quotes.
var mentionPattern = regexp.MustCompile(`@(?:"([^"\n]{1,200})"|([\p{L}\p{N}_](?:[\p{L}\p{N}._+-]{0,198}[\p{L}\p{N}_])?(?:@[\p{L}\p{N}-]+(?:\.[\p{L}\p{N}-]+)+)?))`)

// mentionsIn returns the logins a text mentions, lower-case, each once, in order. Code mentions nobody, and an @ inside
// a word, a mail address or a path is none.
func mentionsIn(source string) []string {
	var out []string
	seen := map[string]bool{}
	markdown.OutsideCode(source, func(stretch string) string {
		for _, m := range mentionPattern.FindAllStringSubmatchIndex(stretch, -1) {
			if len(out) == maxMentions {
				break
			}
			if before, _ := utf8.DecodeLastRuneInString(stretch[:m[0]]); m[0] > 0 &&
				(unicode.IsLetter(before) || unicode.IsDigit(before) || strings.ContainsRune(`_.-+/\@`, before)) {
				continue
			}
			from, to := m[2], m[3]
			if from < 0 {
				from, to = m[4], m[5]
			}
			if login := strings.ToLower(stretch[from:to]); !seen[login] {
				seen[login] = true
				out = append(out, login)
			}
		}
		return stretch
	})
	return out
}

// mentionAs is how a login is mentioned: @login, or in quotes where the plain form would not name it whole.
func mentionAs(login string) string {
	if m := mentionsIn("@" + login); len(m) == 1 && m[0] == strings.ToLower(login) &&
		mentionPattern.FindString("@"+login) == "@"+login {
		return "@" + login
	}
	return `@"` + login + `"`
}

// without returns the entries of a that are not in b.
func without(a, b []string) []string {
	return slices.DeleteFunc(slices.Clone(a), func(x string) bool { return slices.Contains(b, x) })
}

// Mention is a person a text mentions, or may mention.
type Mention struct {
	ID, Login, Name string
	// Write is how the text mentions them.
	Write string
}

// named returns the people the logins name, split by whether they may read the object. A login that two accounts share
// names nobody, as no one can say which of them is meant.
func named(ctx context.Context, q interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}, objectID string, logins []string) (readers, others []Mention, err error) {
	if len(logins) == 0 {
		return nil, nil, nil
	}
	rows, err := q.Query(ctx, `WITH r AS MATERIALIZED (SELECT object_readers($1) AS ids)
		SELECT min(a.id), min(a.login), min(a.name), bool_and(a.id = ANY (r.ids))
		FROM accounts a CROSS JOIN r WHERE lower(a.login) = ANY ($2::text[]) AND NOT a.service
		GROUP BY lower(a.login) HAVING count(*) = 1 ORDER BY 3, 2`, objectID, logins)
	if err != nil {
		return nil, nil, err
	}
	var p Mention
	var reads bool
	_, err = pgx.ForEachRow(rows, []any{&p.ID, &p.Login, &p.Name, &reads}, func() error {
		p.Write = mentionAs(p.Login)
		if reads {
			readers = append(readers, p)
		} else {
			others = append(others, p)
		}
		return nil
	})
	return readers, others, err
}

// peopleWhoRead returns those of the accounts that may read the object.
func peopleWhoRead(ctx context.Context, tx pgx.Tx, objectID string, accounts []string) ([]string, error) {
	if len(accounts) == 0 {
		return nil, nil
	}
	rows, err := tx.Query(ctx, `WITH r AS MATERIALIZED (SELECT object_readers($1) AS ids)
		SELECT a.id FROM accounts a CROSS JOIN r WHERE a.id = ANY ($2::text[]) AND NOT a.service AND a.id = ANY (r.ids)
		ORDER BY a.id`, objectID, accounts)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// tell keeps one notice of a kind for each of the accounts.
func tell(ctx context.Context, tx pgx.Tx, kind, page, block string, comment int64, by string, accounts []string) error {
	if len(accounts) == 0 {
		return nil
	}
	_, err := tx.Exec(ctx, `INSERT INTO notices (account, kind, page, block, by, comment, agent)
		SELECT unnest($1::text[]), $2, $3, $4, $5, nullif($6, 0), $7`, accounts, kind, page, block, by, comment, requestAgent(ctx))
	return err
}

// mentioned are the accounts of the readers to tell: a person is never told of their own words; what an agent wrote for
// a person is not their own, so its person is told too.
func mentioned(ctx context.Context, readers []Mention, by string) []string {
	var out []string
	for _, p := range readers {
		if p.ID != by || requestAgent(ctx) {
			out = append(out, p.ID)
		}
	}
	return out
}

// tellReply tells everyone who wrote in the thread root about its new reply: the author of the first comment and those
// who answered before, but not those of skip, whom the reply tells otherwise. A person is not told of their own reply.
func tellReply(ctx context.Context, tx pgx.Tx, page, block string, root, reply int64, by string, skip []string) error {
	rows, err := tx.Query(ctx, `SELECT DISTINCT author FROM comments
		WHERE (id = $1 OR parent = $1) AND id <> $2 AND ($3 OR author <> $4)`, root, reply, requestAgent(ctx), by)
	if err != nil {
		return err
	}
	writers, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	readers, err := peopleWhoRead(ctx, tx, page, without(writers, skip))
	if err != nil {
		return err
	}
	return tell(ctx, tx, "reply", page, block, reply, by, readers)
}

// mentionComment tells those a comment newly mentions, before being its text until now, and takes back the unread
// notices of those it no longer does. It answers whom it told.
func mentionComment(ctx context.Context, tx pgx.Tx, page, block string, comment int64, by, before, body string) ([]string, error) {
	was, is := mentionsIn(before), mentionsIn(body)
	if gone := without(was, is); len(gone) > 0 {
		if _, err := tx.Exec(ctx, `DELETE FROM notices n USING accounts a WHERE a.id = n.account AND lower(a.login) = ANY ($2::text[])
			AND n.kind = 'mention' AND n.comment = $1 AND n.read_at IS NULL`, comment, gone); err != nil {
			return nil, err
		}
	}
	readers, _, err := named(ctx, tx, page, without(is, was))
	if err != nil {
		return nil, err
	}
	told := mentioned(ctx, readers, by)
	return told, tell(ctx, tx, "mention", page, block, comment, by, told)
}

type carriedKey struct{}

// carried marks a context whose writes tell nobody: text that is carried over, not written to someone, as an import or
// taking a change back.
func carried(ctx context.Context) context.Context { return context.WithValue(ctx, carriedKey{}, true) }

// mentionBlock tells those a block of a page newly mentions, before being its text until now ("" for a new block, body
// "" for a deleted one). Nobody is told again whom the page mentions already, so that moving text between blocks and
// saving again stay silent; one the page no longer mentions anywhere loses the unread notice, as the editor saves while
// a name is still being typed. It runs in the transaction of the change, after the change.
func mentionBlock(ctx context.Context, tx pgx.Tx, page, block, by, before, body string) error {
	was, is := mentionsIn(before), mentionsIn(body)
	added, gone := without(is, was), without(was, is)
	if ctx.Value(carriedKey{}) != nil {
		added = nil
	}
	if len(added) == 0 && len(gone) == 0 {
		return nil
	}
	rows, err := tx.Query(ctx, "SELECT body FROM blocks WHERE page = $1 AND id <> $2 AND strpos(body, '@') > 0", page, block)
	if err != nil {
		return err
	}
	others, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	var elsewhere []string
	for _, other := range others {
		elsewhere = append(elsewhere, mentionsIn(other)...)
	}
	if gone = without(gone, elsewhere); len(gone) > 0 {
		if _, err := tx.Exec(ctx, `DELETE FROM notices n USING accounts a WHERE a.id = n.account AND lower(a.login) = ANY ($2::text[])
			AND n.kind = 'mention' AND n.page = $1 AND n.comment IS NULL AND n.read_at IS NULL`, page, gone); err != nil {
			return err
		}
	}
	readers, _, err := named(ctx, tx, page, without(added, elsewhere))
	if err != nil {
		return err
	}
	told := mentioned(ctx, readers, by)
	if len(told) == 0 {
		return nil
	}
	rows, err = tx.Query(ctx, `SELECT account FROM notices WHERE kind = 'mention' AND page = $1 AND comment IS NULL
		AND read_at IS NULL AND account = ANY ($2::text[])`, page, told)
	if err != nil {
		return err
	}
	waiting, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	return tell(ctx, tx, "mention", page, block, 0, by, without(told, waiting))
}

// mayMention returns the object of a page or file the viewer may write words on that mention people.
func (db *DB) mayMention(ctx context.Context, objectID, viewer string) error {
	if _, err := db.commentable(ctx, objectID, viewer); err != nil {
		return err
	}
	for _, action := range []string{ActComment, ActWrite} {
		ok, err := db.May(ctx, objectID, viewer, action)
		if err != nil || ok {
			return err
		}
	}
	return ErrNotAllowed
}

// Mentionable returns the people a writer on an object may mention, by what they typed after @: those of the tenant who
// may read it, whose login starts with it or whose name holds it, without the writer. It is the picker of a person in
// the browser; only who may comment on the object or write it asks.
func (db *DB) Mentionable(ctx context.Context, objectID, viewer, query string) ([]Mention, error) {
	if err := browserSession(ctx, viewer); err != nil {
		return nil, err
	}
	if err := db.mayMention(ctx, objectID, viewer); err != nil {
		return nil, err
	}
	rows, err := db.pool.Query(ctx, `WITH r AS MATERIALIZED (SELECT object_readers($1) AS ids)
		SELECT a.id, a.login, a.name FROM accounts a CROSS JOIN r
		WHERE a.id = ANY (r.ids) AND NOT a.service AND a.id <> $2 AND strpos(a.login, '"') = 0
			AND (starts_with(lower(a.login), lower($3)) OR strpos(lower(a.name), lower($3)) > 0)
			AND NOT EXISTS (SELECT 1 FROM accounts b WHERE lower(b.login) = lower(a.login) AND b.id <> a.id AND NOT b.service)
		ORDER BY lower(a.name), a.login LIMIT $4`, objectID, viewer, query, maxSuggestions)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Mention, error) {
		var p Mention
		err := row.Scan(&p.ID, &p.Login, &p.Name)
		p.Write = mentionAs(p.Login)
		return p, err
	})
}

// Mentioned tells a writer whom a text on an object mentions: who may read it and is told, and who may not and is not.
// The writer is in neither list. Only who may comment on the object or write it asks.
func (db *DB) Mentioned(ctx context.Context, objectID, viewer, text string) (readers, others []Mention, err error) {
	if err := db.mayMention(ctx, objectID, viewer); err != nil {
		return nil, nil, err
	}
	readers, others, err = named(ctx, db.pool, objectID, mentionsIn(text))
	self := func(p Mention) bool { return p.ID == viewer }
	return slices.DeleteFunc(readers, self), slices.DeleteFunc(others, self), err
}
