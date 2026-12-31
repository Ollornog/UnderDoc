// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/Ollornog/UnderDoc/internal/id"
)

// Participation is what makes a page the page of a person whose cases list themselves on it (T-200, ADR-48): Code is
// the short name of the person, Cases the folder of the cases by its ID, and Depth how many levels below it a case
// lies (2 for cases in folders by year). A case is a page at that depth; a large case is a folder there, which counts
// by its first page, its overview, and not by the pages after it nor below a page. A case takes part where it names
// the short name as a word of its own or links the page. Nil keeps the stored one; an empty one removes it.
type Participation struct {
	Code  string `json:"code,omitempty" yaml:"code,omitempty"`
	Cases string `json:"cases,omitempty" yaml:"cases,omitempty"`
	Depth int    `json:"depth,omitempty" yaml:"depth,omitempty"`
}

// participantCode is a short name: letters and digits, no space, at most 40.
var participantCode = regexp.MustCompile(`^[\p{L}\p{N}]{1,40}$`)

// MaxCaseDepth is the deepest level below the folder of the cases at which a case lies.
const MaxCaseDepth = 10

// empty tells that the participation is the empty one, which removes the stored.
func (p Participation) empty() bool { return p == Participation{} }

// cleanParticipation trims a participation and checks it; nil stays nil, the empty one stays empty.
func cleanParticipation(p *Participation) (*Participation, error) {
	if p == nil {
		return nil, nil
	}
	c := Participation{Code: strings.TrimSpace(p.Code), Cases: strings.TrimSpace(p.Cases), Depth: p.Depth}
	if c.empty() {
		return &c, nil
	}
	if !participantCode.MatchString(c.Code) || c.Cases == "" || c.Depth < 1 || c.Depth > MaxCaseDepth {
		return nil, ErrFields
	}
	if rest, ok := strings.CutPrefix(c.Cases, "underdoc:"); ok {
		c.Cases = rest
	}
	return &c, nil
}

// Mentions tells whether a text names a short name as a word of its own, as a team wiki reads it: the short name as
// written, upper and lower case as they are, with no letter or digit of any script right before or after it. "(AB)",
// "AB_" and "AB-x" name AB; "XAB", "AB2" and "ÄAB" do not.
func Mentions(text, code string) bool {
	if code == "" {
		return false
	}
	for from := 0; ; {
		i := strings.Index(text[from:], code)
		if i < 0 {
			return false
		}
		at := from + i
		end := at + len(code)
		before, _ := utf8.DecodeLastRuneInString(text[:at])
		after, _ := utf8.DecodeRuneInString(text[end:])
		if !wordRune(before) && !wordRune(after) {
			return true
		}
		_, size := utf8.DecodeRuneInString(text[at:])
		from = at + size
	}
}

// wordRune is a letter or digit of any script; utf8.RuneError stands for the start or the end of the text.
func wordRune(r rune) bool {
	return r != utf8.RuneError && (unicode.IsLetter(r) || unicode.IsNumber(r))
}

// importParticipation gives the folder of the cases its ID here, from the key of the import or an ID that is there,
// which the owner of the page reads, in the same space as the page and not the page itself, as checkNewParticipation
// holds it in the browser and MCP (review of T-200); else the participation goes.
func importParticipation(ctx context.Context, tx pgx.Tx, p *Participation, ids map[string]string, page, owner string) (*Participation, error) {
	if p == nil || p.empty() {
		return nil, nil
	}
	c := *p
	if to, ok := ids[c.Cases]; ok {
		c.Cases = to
		return &c, nil
	}
	if !id.Valid(c.Cases) || c.Cases == page {
		return nil, nil
	}
	var there bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM objects o WHERE o.id = $2 AND `+alive+` AND `+visible+`)`, owner, c.Cases).Scan(&there); err != nil || !there {
		return nil, err
	}
	if same, err := sameSpaceIn(ctx, tx, page, c.Cases); err != nil || !same {
		return nil, err
	}
	return &c, nil
}

// checkNewParticipation: a folder of cases set anew is one the viewer reads, in the same space as the page, and not the
// page itself. The same words whether it is not there or not to be read.
func (db *DB) checkNewParticipation(ctx context.Context, page, viewer string, p *Participation) error {
	if p == nil || p.empty() {
		return nil
	}
	before, err := db.storedFields(ctx, page)
	if err != nil {
		return err
	}
	if before.Participants != nil && before.Participants.Cases == p.Cases {
		return nil
	}
	if p.Cases == page {
		return ErrFields
	}
	if _, err := db.Object(ctx, p.Cases, viewer); err != nil {
		return ErrFields
	}
	same, err := db.sameSpace(ctx, page, p.Cases)
	if err != nil || !same {
		return ErrFields
	}
	return nil
}

// sameSpace tells whether two objects lie in the same space; nothing of either is told to anyone.
func (db *DB) sameSpace(ctx context.Context, a, b string) (bool, error) {
	return sameSpaceIn(ctx, db.pool, a, b)
}

// sameSpaceIn is sameSpace in a transaction, which sees what it made.
func sameSpaceIn(ctx context.Context, q interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}, a, b string) (bool, error) {
	var same bool
	err := q.QueryRow(ctx, `WITH RECURSIVE up AS (
			SELECT o.id AS start, o.id, o.parent, 0 AS depth FROM objects o WHERE o.id = ANY(ARRAY[$1, $2]::text[])
			UNION ALL SELECT u.start, o.id, o.parent, u.depth + 1 FROM up u JOIN objects o ON o.id = u.parent WHERE u.depth < 50
		), tops AS (SELECT start, id FROM up WHERE parent IS NULL)
		SELECT count(DISTINCT id) = 1 AND count(*) = 2 FROM tops`, a, b).Scan(&same)
	return same, err
}

// TakesPart returns the cases a person takes part in, for the page of the person, which the viewer reads: the cases of
// its participation below the folder of its cases (Participation), in the same space, that name its short name (Mentions)
// in their title, description, fields or text, or link the page; only those the viewer reads and that are not in the
// trash, the last in the tree first, at most maxAuto. Rights are decided for each page before the limit, so a page the
// viewer may not read is in no row and in no count. The short name comes back with the pages; without a participation
// there are none.
func (db *DB) TakesPart(ctx context.Context, personID, viewer string) (string, []NamedPage, error) {
	if _, err := db.Object(ctx, personID, viewer); err != nil {
		return "", nil, err
	}
	f, err := db.storedFields(ctx, personID)
	if err != nil || f.Participants == nil || f.Participants.empty() {
		return "", nil, err
	}
	p := *f.Participants
	if same, err := db.sameSpace(ctx, personID, p.Cases); err != nil || !same {
		return "", nil, err
	}
	// The tree down to the depth of the cases, and one level more below a folder there: a large case.
	rows, err := db.pool.Query(ctx, `WITH RECURSIVE tree AS (
			SELECT o.id, o.kind, 0 AS depth, ''::text AS place FROM objects o WHERE o.id = $3 AND `+alive+`
			UNION ALL SELECT o.id, o.kind, t.depth + 1, t.place || '/' || `+placeOf("o")+` FROM tree t JOIN objects o ON o.parent = t.id
			WHERE (t.depth < $4 OR t.depth = $4 AND t.kind = 'folder') AND `+alive+`
		), hits AS (
			SELECT o.id, o.title, coalesce(o.page_kind, '') AS page_kind, o.description, o.created, o.changed, o.fields, t.place,
				EXISTS (SELECT 1 FROM page_links l WHERE l.page = o.id AND l.target = $2) AS linked,
				o.title || E'\n' || coalesce(o.description, '') || E'\n' || coalesce(o.fields::text, '') || E'\n' ||
					coalesce((SELECT string_agg(b.body, E'\n' ORDER BY b.position) FROM blocks b WHERE b.page = o.id), '') AS text
			FROM tree t JOIN objects o ON o.id = t.id
			WHERE o.kind = 'page' AND o.id <> $2 AND `+visible+` AND (t.depth = $4 OR t.depth = $4 + 1 AND o.id = (
				SELECT c.id FROM objects c WHERE c.parent = o.parent AND c.kind = 'page' AND c.deleted_at IS NULL ORDER BY c.position, c.id LIMIT 1))
		)
		SELECT id, title, page_kind, description, created, changed, fields, linked, CASE WHEN linked THEN '' ELSE text END
		FROM hits WHERE linked OR strpos(text, $5) > 0
		ORDER BY place COLLATE "C" DESC, id`, viewer, personID, p.Cases, p.Depth, p.Code)
	if err != nil {
		return "", nil, err
	}
	type hit struct {
		page   NamedPage
		linked bool
		text   string
	}
	hits, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (hit, error) {
		var h hit
		var raw []byte
		if err := row.Scan(&h.page.ID, &h.page.Title, &h.page.Kind, &h.page.Description, &h.page.Created, &h.page.Changed, &raw,
			&h.linked, &h.text); err != nil {
			return h, err
		}
		h.page.Fields, err = decodeFields(raw)
		return h, err
	})
	if err != nil {
		return "", nil, err
	}
	// The word of its own is decided here, by the letters and digits of every script, then the limit.
	var out []NamedPage
	for _, h := range hits {
		if len(out) == maxAuto {
			break
		}
		if h.linked || Mentions(h.text, p.Code) {
			h.page.Key = "participants"
			out = append(out, h.page)
		}
	}
	return p.Code, out, nil
}
