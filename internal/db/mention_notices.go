// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"maps"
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
// nothing, and it is all that is kept of a mention: of someone who may not read, nothing is. One unread notice of each
// of the two kinds stands per person and page; what comes after counts into it. times counts what was told since it was
// last read and never goes down: a notice that stands for one goes with what it told of, one for more stays, as which
// others it stands for is not kept.
//
// Who reads is object_readers: every account judged as a person, never as the request that writes, so an agent's write
// does not judge its reader as an agent. Locked accounts read nothing; service accounts have no inbox.

// maxMentions is how many names of one text are told.
const maxMentions = 50

// maxSuggestions is how many people the picker offers at once.
const maxSuggestions = 8

// mentionPattern is a login after @: of letters, digits and ._+- (ending in none of the signs, so the full stop of a
// sentence is not part of it), perhaps the login of a mail address, or any other login in double quotes.
var mentionPattern = regexp.MustCompile(`@(?:"([^"\n\x00]{1,200})"|([\p{L}\p{N}_](?:[\p{L}\p{N}._+-]{0,198}[\p{L}\p{N}_])?(?:@[\p{L}\p{N}-]+(?:\.[\p{L}\p{N}-]+)+)?))`)

// mentionsIn returns the logins a text mentions, lower-case, each once, in order. Only running text mentions
// (markdown.Prose), and an @ inside a word, a mail address, a path or a query is none.
func mentionsIn(source string) []string {
	if !strings.Contains(source, "@") {
		return nil
	}
	prose := markdown.Prose(source)
	var out []string
	seen := map[string]bool{}
	for _, m := range mentionPattern.FindAllStringSubmatchIndex(prose, -1) {
		if before, _ := utf8.DecodeLastRuneInString(prose[:m[0]]); m[0] > 0 &&
			(unicode.IsLetter(before) || unicode.IsDigit(before) || strings.ContainsRune(`_.-+/\@=&`, before)) {
			continue
		}
		from, to := m[2], m[3]
		if from < 0 {
			from, to = m[4], m[5]
		}
		if login := strings.ToLower(prose[from:to]); !seen[login] {
			seen[login] = true
			out = append(out, login)
		}
	}
	return out
}

// toTell are the names of a text that are told: the first maxMentions.
func toTell(names []string) []string { return names[:min(len(names), maxMentions)] }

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

// tell keeps a notice of a kind for each of the accounts, which are all different. Whom an unread one of that kind and
// page already waits for, it counts into that one and gives it the time, writer and place of this one.
func tell(ctx context.Context, tx pgx.Tx, kind, page, block string, comment int64, by string, accounts []string) error {
	if len(accounts) == 0 {
		return nil
	}
	_, err := tx.Exec(ctx, `INSERT INTO notices (account, kind, page, block, by, comment, agent)
		SELECT unnest($1::text[]), $2, $3, $4, $5, nullif($6, 0), $7
		ON CONFLICT (tenant, account, kind, page) WHERE read_at IS NULL AND kind IN ('reply', 'mention', 'removed', 'moved')
		DO UPDATE SET times = notices.times + 1, at = now(), block = excluded.block, by = excluded.by,
			comment = excluded.comment, agent = excluded.agent`, accounts, kind, page, block, by, comment, requestAgent(ctx))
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

// retract takes back the unread mention notices of those logins that stand for one mention alone, and of them those
// where names them, whose $1 is source.
func retract(ctx context.Context, tx pgx.Tx, where string, source any, logins []string) error {
	_, err := tx.Exec(ctx, `DELETE FROM notices n USING accounts a WHERE a.id = n.account AND lower(a.login) = ANY ($2::text[])
		AND n.kind = 'mention' AND n.read_at IS NULL AND n.times = 1 AND `+where, source, logins)
	return err
}

// Notified counts what the writes of one request told: Told accounts, of Of names they wrote newly. It names nobody.
type Notified struct{ Told, Of int }

type notifiedKey struct{}

// CountMentions returns a context under which writes count whom they tell. What a transaction counted that was rolled
// back, as a dry run or a proposal, was told nobody: the caller drops it then.
func CountMentions(ctx context.Context) (context.Context, *Notified) {
	n := &Notified{}
	return context.WithValue(ctx, notifiedKey{}, n), n
}

func countTold(ctx context.Context, told, of int) {
	if n, ok := ctx.Value(notifiedKey{}).(*Notified); ok {
		n.Told, n.Of = n.Told+told, n.Of+of
	}
}

// mentionComment tells those a comment newly mentions, before being its text until now, and takes the mention back from
// those it no longer does. It answers whom it told.
func mentionComment(ctx context.Context, tx pgx.Tx, page, block string, comment int64, by, before, body string) ([]string, error) {
	was, is := mentionsIn(before), mentionsIn(body)
	if gone := without(was, is); len(gone) > 0 {
		if err := retract(ctx, tx, "n.comment = $1", comment, gone); err != nil {
			return nil, err
		}
	}
	readers, _, err := named(ctx, tx, page, without(toTell(is), was))
	if err != nil {
		return nil, err
	}
	told := mentioned(ctx, readers, by)
	countTold(ctx, len(told), len(without(is, was)))
	return told, tell(ctx, tx, "mention", page, block, comment, by, told)
}

type carriedKey struct{}

// carried marks a context whose writes tell nobody: text that is carried over, not written to someone, as an import or
// taking a change back.
func carried(ctx context.Context) context.Context { return context.WithValue(ctx, carriedKey{}, true) }

// blockChange is the text of a block before and after a write, "" for a block that was not there or is gone. Carried
// text tells nobody.
type blockChange struct {
	block, before, body string
	carried             bool
}

type gatherKey struct{}

type gathered struct {
	page    string
	changes []blockChange
}

// gatherMentions lets a write of many blocks of a page tell its mentions at once: mentionBlock only notes each block of
// that page under the context it answers, and flush, called in the same transaction after the last, looks at the page
// one time.
func gatherMentions(ctx context.Context, page string) (context.Context, func(tx pgx.Tx, by string) error) {
	g := &gathered{page: page}
	gathering := context.WithValue(ctx, gatherKey{}, g)
	return gathering, func(tx pgx.Tx, by string) error { return mentionPage(ctx, tx, page, by, g.changes) }
}

// mentionBlock tells those a block of a page newly mentions, before being its text until now ("" for a new block, body
// "" for a deleted one). It runs in the transaction of the change, after the change.
func mentionBlock(ctx context.Context, tx pgx.Tx, page, block, by, before, body string) error {
	change := blockChange{block, before, body, ctx.Value(carriedKey{}) != nil}
	if g, ok := ctx.Value(gatherKey{}).(*gathered); ok && g.page == page {
		g.changes = append(g.changes, change)
		return nil
	}
	return mentionPage(ctx, tx, page, by, []blockChange{change})
}

// mentionPage tells the mentions of one write of a page. Nobody is told again whom the page mentioned before it, in a
// block of the write or in another, so that moving text between blocks and saving again stay silent; one the page no
// longer mentions anywhere loses that mention from the unread notice, as the editor saves while a name is still being
// typed. Only a write that changes the names of its blocks reads the rest of the page, and of it only the blocks that
// hold one of those names.
func mentionPage(ctx context.Context, tx pgx.Tx, page, by string, changes []blockChange) error {
	was, is := map[string]bool{}, map[string]bool{}
	// first is the block that names a login which is to be told: among the first names of its text, not carried.
	first := map[string]string{}
	added, gone := map[string]bool{}, map[string]bool{}
	touched := make([]string, 0, len(changes))
	for _, c := range changes {
		touched = append(touched, c.block)
		for _, name := range mentionsIn(c.before) {
			was[name] = true
		}
		names := mentionsIn(c.body)
		for _, name := range names {
			is[name] = true
			if !c.carried {
				added[name] = true
			}
		}
		for _, name := range toTell(names) {
			if _, ok := first[name]; !ok && !c.carried {
				first[name] = c.block
			}
		}
	}
	maps.DeleteFunc(added, func(name string, _ bool) bool { return was[name] })
	for name := range was {
		if !is[name] {
			gone[name] = true
		}
	}
	if len(added) == 0 && len(gone) == 0 {
		return nil
	}
	rest := slices.Collect(maps.Keys(added))
	rest = slices.AppendSeq(rest, maps.Keys(gone))
	rows, err := tx.Query(ctx, `SELECT body FROM blocks WHERE page = $1 AND NOT id = ANY ($2::text[]) AND strpos(body, '@') > 0
		AND EXISTS (SELECT 1 FROM unnest($3::text[]) name WHERE strpos(lower(body), name) > 0)`, page, touched, rest)
	if err != nil {
		return err
	}
	// The rows are read one by one, until every name was found.
	for (len(added) > 0 || len(gone) > 0) && rows.Next() {
		var other string
		if err := rows.Scan(&other); err != nil {
			rows.Close()
			return err
		}
		for _, name := range mentionsIn(other) {
			delete(added, name)
			delete(gone, name)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if len(gone) > 0 {
		if err := retract(ctx, tx, "n.page = $1 AND n.comment IS NULL", page, slices.Sorted(maps.Keys(gone))); err != nil {
			return err
		}
	}
	names := slices.Sorted(maps.Keys(added))
	readers, _, err := named(ctx, tx, page, slices.DeleteFunc(slices.Clone(names), func(name string) bool { return first[name] == "" }))
	if err != nil {
		return err
	}
	// One by one in the order named gives, in which a comment takes them too, so that two writes at once do not wait for
	// each other's notices.
	told := 0
	for _, account := range readers {
		for _, id := range mentioned(ctx, []Mention{account}, by) {
			if err := tell(ctx, tx, "mention", page, first[strings.ToLower(account.Login)], 0, by, []string{id}); err != nil {
				return err
			}
			told++
		}
	}
	countTold(ctx, told, len(names))
	return nil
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

// MentionReport is what a text mentions, as its writer in the browser is told.
type MentionReport struct {
	// Readers are told, Others may not read the object and are not. The writer is in neither.
	Readers, Others []Mention
	// More tells that the text names more than are told.
	More bool
}

// Mentioned tells a person writing on an object whom their text mentions. Only in their browser session, as the picker:
// who reads an object is no answer for a program (Reach is). Only who may comment on the object or write it asks.
func (db *DB) Mentioned(ctx context.Context, objectID, viewer, text string) (MentionReport, error) {
	if err := browserSession(ctx, viewer); err != nil {
		return MentionReport{}, err
	}
	if err := db.mayMention(ctx, objectID, viewer); err != nil {
		return MentionReport{}, err
	}
	names := mentionsIn(text)
	readers, others, err := named(ctx, db.pool, objectID, toTell(names))
	self := func(p Mention) bool { return p.ID == viewer }
	return MentionReport{Readers: slices.DeleteFunc(readers, self), Others: slices.DeleteFunc(others, self), More: len(names) > maxMentions}, err
}

// InBrowser tells whether the request is the viewer's own browser session, which alone is told names and who may not
// read (Mentionable, Mentioned); any other is told counts (CountMentions).
func InBrowser(ctx context.Context, viewer string) bool { return browserSession(ctx, viewer) == nil }
