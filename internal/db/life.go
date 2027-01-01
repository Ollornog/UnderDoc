// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Ollornog/UnderDoc/internal/markdown"
)

// The end of something in use is chosen (ADR-22). Deleting a block, or the text of a part, that something embeds asks,
// and the viewer picks one of three ways, with nothing chosen in advance:
//
//   - everywhere: it goes, and every embedding shows who removed it and when; restoring it brings every use back,
//   - copies: every embedding becomes a copy of it, plain text in its page, in its place,
//   - master: the content moves into one page that embeds it, in place of its embedding, and every other reference is
//     rewritten to the new place; the old address answers with a redirect.
//
// Copies and a new master are written only into pages the viewer may change; an embedding in any other page shows a
// placeholder, and its owner gets a notice.

// The ways.
const (
	WayEverywhere = "everywhere"
	WayCopies     = "copies"
	WayMaster     = "master"
)

// Way is the choice for one thing in use. Master is the place for the new master, "<page>#<block>", one of its uses.
type Way struct {
	Way    string `json:"way"`
	Master string `json:"master,omitempty"`
}

// InUse is the answer to deleting something in use without a way for it: the addresses that need one.
type InUse struct{ Refs []string }

func (e *InUse) Error() string { return "in use elsewhere: " + strings.Join(e.Refs, ", ") }

// ErrWay is a way that cannot be taken: unknown, or a master that is no use the viewer may change.
var ErrWay = errors.New("choose delete everywhere, a copy for every use, or a new master among the uses you may change")

// Removed is what was deleted everywhere while in use.
type Removed struct {
	ID       int64
	Page     string
	Target   string
	Blocks   []Block
	After    string
	By       string
	At       time.Time
	ByName   string
	PageName string
}

// lost is something in use that a change takes away, with what it was.
type lost struct {
	target string
	// blocks are the blocks it took, as they were; for a part the one block holding the part's Markdown with its markers.
	blocks []Block
	after  string
	name   string
}

// usedTargets returns which of the given targets of a page something embeds, from pages not in the trash, leaving out
// embeddings from the block itself.
func usedTargets(ctx context.Context, tx pgx.Tx, page, block string, targets []string) ([]string, error) {
	rows, err := tx.Query(ctx, `SELECT DISTINCT r.target_block FROM refs r JOIN objects o ON o.id = r.page
		WHERE r.target = $1 AND r.target_block = ANY($2) AND o.deleted_at IS NULL AND NOT (r.page = $1 AND r.block = $3)
		ORDER BY 1`, page, targets, block)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// lostByEdit finds the parts in use that a new text of a block takes away.
func lostByEdit(ctx context.Context, tx pgx.Tx, page, block, old, body string) ([]lost, error) {
	var targets []string
	parts := map[string]markdown.Part{}
	for _, p := range markdown.Parts(old) {
		if _, still := markdown.FindPart(body, p.ID); !still {
			targets = append(targets, block+"."+p.ID)
			parts[block+"."+p.ID] = p
		}
	}
	if len(targets) == 0 {
		return nil, nil
	}
	used, err := usedTargets(ctx, tx, page, block, targets)
	if err != nil {
		return nil, err
	}
	var out []lost
	for _, t := range used {
		p := parts[t]
		md, err := markdown.PartMarkdown(old, p.ID)
		if err != nil {
			md = markdown.StripParts(p.Text(old))
		}
		out = append(out, lost{target: t, name: p.Name, blocks: []Block{{ID: block, Body: markedPart(p.ID, p.Name, md)}}})
	}
	return out, nil
}

func markedPart(id, name, md string) string {
	open := "<!-- part " + id
	if name != "" {
		open += ` name="` + name + `"`
	}
	return open + " -->" + md + "<!-- /part " + id + " -->"
}

// lostByDelete finds what deleting a block takes away while in use: the block, its parts and the section it opens. They
// go one way together.
func lostByDelete(ctx context.Context, tx pgx.Tx, page, block string) ([]lost, error) {
	all, err := pageBlocks(ctx, tx, page)
	if err != nil {
		return nil, err
	}
	at := slices.IndexFunc(all, func(b Block) bool { return b.ID == block })
	if at < 0 {
		return nil, ErrNotFound
	}
	targets := []string{block, block + "." + Section}
	for _, p := range markdown.Parts(all[at].Body) {
		targets = append(targets, block+"."+p.ID)
	}
	used, err := usedTargets(ctx, tx, page, block, targets)
	if err != nil || len(used) == 0 {
		return nil, err
	}
	after := ""
	if at > 0 {
		after = all[at-1].ID
	}
	var out []lost
	for _, t := range used {
		l := lost{target: t, blocks: []Block{all[at]}, after: after}
		if strings.HasSuffix(t, "."+Section) {
			bodies := make([]string, len(all)-at)
			for i, b := range all[at:] {
				bodies[i] = b.Body
			}
			if n := markdown.SectionEnd(bodies); n > 0 {
				l.blocks = slices.Clone(all[at : at+n])
			}
		} else if t != block {
			id := t[len(block)+1:]
			p, _ := markdown.FindPart(all[at].Body, id)
			md, err := markdown.PartMarkdown(all[at].Body, id)
			if err != nil {
				md = markdown.StripParts(p.Text(all[at].Body))
			}
			l.name = p.Name
			l.blocks = []Block{{ID: block, Body: markedPart(id, p.Name, md)}}
		}
		out = append(out, l)
	}
	return out, nil
}

func pageBlocks(ctx context.Context, tx pgx.Tx, page string) ([]Block, error) {
	rows, err := tx.Query(ctx, "SELECT id, body, coalesce(align, '') FROM blocks WHERE page = $1 ORDER BY position", page)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Block, error) {
		var b Block
		err := row.Scan(&b.ID, &b.Body, &b.Align)
		return b, err
	})
}

// copyOf is what an embedding of a lost thing becomes as a copy: plain Markdown without markers.
func (l lost) copyOf() string {
	if !strings.Contains(l.target, ".") || strings.HasSuffix(l.target, "."+Section) {
		bodies := make([]string, len(l.blocks))
		for i, b := range l.blocks {
			bodies[i] = markdown.StripParts(b.Body)
		}
		return strings.Join(bodies, "\n\n")
	}
	return markdown.StripParts(l.blocks[0].Body)
}

func (l lost) isPart() bool {
	return strings.Contains(l.target, ".") && !strings.HasSuffix(l.target, "."+Section)
}

// embedsOf finds the embeddings of one address in a block's Markdown: lines of ::embed and parts inside paragraphs.
func embedsOf(ref string) (line, inline *regexp.Regexp) {
	q := regexp.QuoteMeta(`{ref="` + ref + `"}`)
	return regexp.MustCompile(`(?m)^[ \t]*::embed` + q + `[ \t]*$`), regexp.MustCompile(`(^|[^:]):embed` + q)
}

// settle takes the chosen way for each thing in use that a change of page takes away, inside the change's transaction.
// locked says the pages of the uses were locked already (lockUses, by the trash of several pages): another page settled
// before may hold the counter of the storage, and locking them here would wait after it.
func (db *DB) settle(ctx context.Context, tx pgx.Tx, page, viewer string, gone []lost, ways map[string]Way, locked bool) error {
	var missing []string
	for _, l := range gone {
		w, ok := ways[l.target]
		if !ok {
			w, ok = ways["*"]
		}
		if !ok || (w.Way != WayEverywhere && w.Way != WayCopies && w.Way != WayMaster) {
			missing = append(missing, Address{Object: page, Block: BlockOf(l.target), Sub: subOf(l.target)}.String())
		}
	}
	if len(missing) > 0 {
		return &InUse{Refs: missing}
	}
	var writes [][2]string
	for _, l := range gone {
		if w, ok := ways[l.target]; !locked && ((ok && w.Way != WayEverywhere) || (!ok && ways["*"].Way != WayEverywhere)) {
			writes = append(writes, [2]string{page, l.target})
		}
	}
	if err := lockUses(ctx, tx, writes); err != nil {
		return err
	}
	moved := map[string]Address{}
	mastered := false
	told := newToldPages()
	for _, l := range gone {
		w, ok := ways[l.target]
		if !ok {
			w = ways["*"]
		}
		if _, done := moved[l.target]; done {
			continue
		}
		// One choice for all of a block (ways["*"]): its new master is the place of the first thing in use; whatever
		// else of it is in use and did not move with it becomes a copy where it is used.
		if w.Way == WayMaster && mastered && !ok {
			w.Way = WayCopies
		}
		switch w.Way {
		case WayEverywhere:
			if err := told.gone(ctx, tx, page, l.target, blockIDs(l.blocks), nil); err != nil {
				return err
			}
			if err := keepRemoved(ctx, tx, page, viewer, l); err != nil {
				return err
			}
		case WayCopies:
			if err := db.copyEverywhere(ctx, tx, page, viewer, l); err != nil {
				return err
			}
		case WayMaster:
			to, err := db.newMaster(ctx, tx, page, viewer, l, w.Master)
			if err != nil {
				return err
			}
			mastered = true
			for k, v := range to {
				moved[k] = v
			}
		}
	}
	return told.send(ctx, tx, "removed", viewer)
}

func subOf(target string) string {
	_, sub, _ := strings.Cut(target, ".")
	return sub
}

func keepRemoved(ctx context.Context, tx pgx.Tx, page, viewer string, l lost) error {
	blocks, err := json.Marshal(l.blocks)
	if err != nil {
		return err
	}
	// The open hints of the blocks go along (T-170), read before the change that takes them ends or extends them.
	_, err = tx.Exec(ctx, "INSERT INTO removed (hints, page, target, blocks, after, removed_by) VALUES ("+openHints+", $1, $3, $4, $5, $6)",
		page, blockIDs(l.blocks), l.target, blocks, l.after, viewer)
	return err
}

// lockUses locks the pages that embed the given things (a page and a target in it) and get a copy or a new master, in
// the order of their IDs, before anything of a change is written (T-198). A copy and a new master write into those pages
// in the transaction of the change; the first of them took the counter of the tenant's storage (migration 021), so a
// page locked after it met a person who held it and waited for the counter in a deadlock, as a move did before T-183.
// FOR UPDATE, as a new master locks its page.
func lockUses(ctx context.Context, tx pgx.Tx, things [][2]string) error {
	if len(things) == 0 {
		return nil
	}
	pages, targets := make([]string, len(things)), make([]string, len(things))
	for i, t := range things {
		pages[i], targets[i] = t[0], t[1]
	}
	_, err := tx.Exec(ctx, `SELECT 1 FROM objects WHERE id IN (
			SELECT r.page FROM refs r JOIN unnest($1::text[], $2::text[]) AS t (page, target) ON r.target = t.page AND r.target_block = t.target
			WHERE r.page <> t.page)
		AND deleted_at IS NULL ORDER BY id FOR UPDATE`, pages, targets)
	return err
}

// takeUse locks the page of a use about to get a copy or the new master. lockUses locked it before anything changed,
// unless it came to embed the thing meanwhile; someone may hold such a page and wait for the counter of the storage
// that this change may hold by now. So it does not wait (SKIP LOCKED): the change answers ErrTryAgain and keeps nothing.
func takeUse(ctx context.Context, tx pgx.Tx, page string) error {
	var one int
	err := tx.QueryRow(ctx, "SELECT 1 FROM objects WHERE id = $1 FOR UPDATE SKIP LOCKED", page).Scan(&one)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrTryAgain
	}
	return err
}

// use is one block that embeds a lost thing.
type use struct{ page, block, owner string }

func usesIn(ctx context.Context, tx pgx.Tx, page, target string) ([]use, error) {
	rows, err := tx.Query(ctx, `SELECT DISTINCT r.page, r.block, o.owner FROM refs r JOIN objects o ON o.id = r.page
		WHERE r.target = $1 AND r.target_block = $2 AND o.deleted_at IS NULL ORDER BY 1, 2`, page, target)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (use, error) {
		var u use
		err := row.Scan(&u.page, &u.block, &u.owner)
		return u, err
	})
}

// rewriteBlock changes the Markdown of a block outside the change at hand, with a version and its references. It locks
// the row of the page before the row of the block, as every writer does (T-183): the other way round, a person writing
// the block met the move of a block it embeds in a deadlock.
func rewriteBlock(ctx context.Context, tx pgx.Tx, page, block, viewer, origin string, change func(string) string) error {
	if _, err := tx.Exec(ctx, "SELECT 1 FROM objects WHERE id = $1 FOR NO KEY UPDATE", page); err != nil {
		return err
	}
	var body string
	if err := tx.QueryRow(ctx, "SELECT body FROM blocks WHERE page = $1 AND id = $2 FOR UPDATE", page, block).Scan(&body); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	}
	next := change(body)
	if next == body {
		return nil
	}
	if err := checkBody(next); err != nil {
		return err
	}
	if err := roomForBytes(ctx, tx, int64(len(next)-len(body))); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "UPDATE blocks SET body = $3 WHERE page = $1 AND id = $2", page, block, next); err != nil {
		return err
	}
	if err := syncRefs(ctx, tx, page, block, next); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "UPDATE objects SET changed = now() WHERE id = $1", page); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, "INSERT INTO block_versions (page, block, body, author, origin) VALUES ($1, $2, $3, $4, $5)", page, block, next, viewer, origin)
	return err
}

// copyInto writes a copy of what is in use into a block in place of its embeddings, as a version that says "copy of
// <address>". Copying is no check, and a copy an agent writes is a write of an agent (T-128): it carries the hint of a
// change by an agent and the mark of reading narrower content as any other, where the block really changed. A person's
// copy leaves the hints of the block as they are. Whoever copies, an open hint of the blocks copied from (from, of the
// page fromPage) goes along into the block (T-150), where the block really changed.
func copyInto(ctx context.Context, tx pgx.Tx, page, block, viewer, ref, fromPage string, from []string, change func(string) string) error {
	changed := false
	if err := rewriteBlock(ctx, tx, page, block, viewer, "copy of "+ref, func(body string) string {
		next := change(body)
		changed = next != body
		return next
	}); err != nil || !changed {
		return err
	}
	return tookOver(ctx, tx, fromPage, from, page, block)
}

// blockIDs are the IDs of blocks.
func blockIDs(blocks []Block) []string {
	ids := make([]string, len(blocks))
	for i, b := range blocks {
		ids[i] = b.ID
	}
	return ids
}

// tookOver keeps the hints of a block that just took over content of other blocks (from, of the page fromPage, none for
// what has no blocks any more): a copy into a use (T-150), a move or a new master (T-149). A write of an agent opens or
// extends its hint as any other, and an open hint of the blocks it came from goes along, whoever wrote it.
func tookOver(ctx context.Context, tx pgx.Tx, fromPage string, from []string, page, block string) error {
	if requestAgent(ctx) {
		if err := noteChange(ctx, tx, page, block, [2]string{}); err != nil {
			return err
		}
	}
	if len(from) == 0 {
		return nil
	}
	return carryHints(ctx, tx, fromPage, from, page, block)
}

// copyEverywhere turns every embedding the viewer may change into a copy; every other one keeps a placeholder, and the
// owner of its page gets a notice.
func (db *DB) copyEverywhere(ctx context.Context, tx pgx.Tx, page, viewer string, l lost) error {
	ref := Address{Object: page, Block: BlockOf(l.target), Sub: subOf(l.target)}.String()
	uses, err := usesIn(ctx, tx, page, l.target)
	if err != nil {
		return err
	}
	text := l.copyOf()
	line, inline := embedsOf(ref)
	kept := false
	for _, u := range uses {
		if u.page == page && u.block == BlockOf(l.target) {
			continue
		}
		may, err := mayEditIn(ctx, tx, u.page, viewer)
		if err != nil {
			return err
		}
		if !may {
			kept = true
			if err := tellNoCopy(ctx, tx, page, u, ref, viewer); err != nil {
				return err
			}
			continue
		}
		if err := refuseReviewed(ctx, tx, []string{u.page}); err != nil {
			return err
		}
		if err := takeUse(ctx, tx, u.page); err != nil {
			return err
		}
		if err := copyInto(ctx, tx, u.page, u.block, viewer, ref, page, blockIDs(l.blocks), func(body string) string {
			body = line.ReplaceAllLiteralString(body, text)
			return inline.ReplaceAllString(body, "${1}"+strings.ReplaceAll(strings.ReplaceAll(text, "$", "$$"), "\n", " "))
		}); err != nil {
			return err
		}
	}
	if kept && l.target != "" {
		return keepRemoved(ctx, tx, page, viewer, l)
	}
	return nil
}

// repointed holds for a reference r whose text is rewritten when what it names moves: a page in an archived space and
// the rules page keep theirs (B-6).
const repointed = "NOT object_archived(r.page) AND r.page IS DISTINCT FROM (SELECT rules_page FROM agent_settings)"

// refuseReviewed answers ErrReviewedUse where an agent's ways would write into one of pages and it is documentation in
// a reviewed place (B-88): the guard of reviewed places would end the whole change at its commit. A proposal for that
// page is no way out: the original would be gone, or moved, while the copy or the new master still waits.
func refuseReviewed(ctx context.Context, tx pgx.Tx, pages []string) error {
	if !requestAgent(ctx) {
		return nil
	}
	var reviewed bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM objects o WHERE o.id = ANY ($1) AND object_reviewed(o.id)
		AND reviewed_kind(o.kind, o.page_kind))`, pages).Scan(&reviewed); err != nil {
		return err
	}
	if reviewed {
		return ErrReviewedUse
	}
	return nil
}

// mayEditIn tells whether the viewer may change a page, asked in the transaction of a change (B-77): a look through the
// pool would wait for a connection while this one holds locks. An error is an error, not a "no".
func mayEditIn(ctx context.Context, tx pgx.Tx, page, viewer string) (bool, error) {
	var may bool
	err := asCaller(ctx, tx, func() error {
		return tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM objects o WHERE o.id = $2 AND `+alive+` AND `+visible+`
			AND object_may(o.id, $1, 'write'))`, viewer, page).Scan(&may)
	})
	return may, err
}

// asCaller runs ask in tx with the standing of ctx, not with that of the connection the transaction was taken on
// (B-83, B-87). Accepting a proposal carries the review in its context, so everything it writes holds the rights and
// not the mode of the place (ADR-45), copies and a new master included. A taking back does not: review() marks only its
// own context and the one of the transaction, while the ways run with the context TakeBack was called with, so they are
// judged as the person's own writing although the connection is one of a review.
func asCaller(ctx context.Context, tx pgx.Tx, ask func() error) error {
	var had string
	if err := tx.QueryRow(ctx, "SELECT coalesce(current_setting('underdoc.agent', true), '')").Scan(&had); err != nil {
		return err
	}
	want := agentSetting(ctx)
	if had == want {
		return ask()
	}
	set := func(state string) error {
		_, err := tx.Exec(ctx, "SELECT set_config('underdoc.agent', $1, true)", state)
		return err
	}
	if err := set(want); err != nil {
		return err
	}
	err := ask()
	// A failed statement has ended the transaction and the setting with it: then the error of ask stands.
	if back := set(had); err == nil {
		err = back
	}
	return err
}

// tellNoCopy tells the owner of a page that a copy could not be written there. The address of what went is kept only if
// that owner may read the page it was in, as with what is deleted everywhere (B-79, T-223); what an agent did for a
// person is not their own.
func tellNoCopy(ctx context.Context, tx pgx.Tx, source string, u use, ref, by string) error {
	agent := requestAgent(ctx)
	if u.owner == by && !agent {
		return nil
	}
	readers, err := peopleWhoRead(ctx, tx, source, []string{u.owner})
	if err != nil {
		return err
	}
	if len(readers) == 0 {
		ref = ""
	}
	return queueNotice(ctx, tx, pendingNotice{account: u.owner, kind: "copy", page: u.page, block: u.block, ref: ref, by: by, agent: agent})
}

// notify queues a notice. Nobody is told of what they did themselves; what an agent did for a person is not their own
// (B-82).
func notify(ctx context.Context, tx pgx.Tx, account, kind, page, block, ref, by string) error {
	agent := requestAgent(ctx)
	if account == by && !agent {
		return nil
	}
	return queueNotice(ctx, tx, pendingNotice{account: account, kind: kind, page: page, block: block, ref: ref, by: by, agent: agent})
}

// newMaster moves the content into the page of one of its uses, in place of its embedding, rewrites every other reference
// and keeps redirects. It returns the new address of each target that moved.
func (db *DB) newMaster(ctx context.Context, tx pgx.Tx, page, viewer string, l lost, master string) (map[string]Address, error) {
	at, ok := ParseAddress(master)
	if !ok || at.Block == "" || at.Sub != "" {
		return nil, ErrWay
	}
	uses, err := usesIn(ctx, tx, page, l.target)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(uses, func(u use) bool { return u.page == at.Object && u.block == at.Block })
	if i < 0 || (at.Object == page && at.Block == BlockOf(l.target)) {
		return nil, ErrWay
	}
	may, err := mayEditIn(ctx, tx, at.Object, viewer)
	if err != nil {
		return nil, err
	}
	if !may {
		return nil, ErrWay
	}
	// A new master writes into its own page and repoints every address of what moves, also in pages nobody chose.
	targets := []string{l.target}
	if !l.isPart() {
		for _, b := range l.blocks {
			targets = append(targets, b.ID, b.ID+"."+Section)
			for _, p := range markdown.Parts(b.Body) {
				targets = append(targets, b.ID+"."+p.ID)
			}
		}
	}
	rows, err := tx.Query(ctx, "SELECT DISTINCT r.page FROM refs r WHERE r.target = $1 AND r.target_block = ANY ($2) AND "+repointed, page, targets)
	if err != nil {
		return nil, err
	}
	referring, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	if err := refuseReviewed(ctx, tx, append(referring, at.Object)); err != nil {
		return nil, err
	}
	if err := takeUse(ctx, tx, at.Object); err != nil {
		return nil, err
	}
	old := Address{Object: page, Block: BlockOf(l.target), Sub: subOf(l.target)}
	line, inline := embedsOf(old.String())
	moved := map[string]Address{}
	origin := "moved from " + old.String()
	if l.isPart() {
		floor, err := nextPartFloor(ctx, tx, at.Object, at.Block)
		if err != nil {
			return nil, err
		}
		var body string
		if err := tx.QueryRow(ctx, "SELECT body FROM blocks WHERE page = $1 AND id = $2", at.Object, at.Block).Scan(&body); err != nil {
			return nil, err
		}
		id := markdown.NextPartID(body, floor)
		p, _ := markdown.FindPart(l.blocks[0].Body, old.Sub)
		marked := markedPart(id, l.name, markdown.StripParts(p.Text(l.blocks[0].Body)))
		moved[l.target] = Address{Object: at.Object, Block: at.Block, Sub: id}
		placed := false
		if err := rewriteBlock(ctx, tx, at.Object, at.Block, viewer, origin, func(body string) string {
			if loc := inline.FindStringSubmatchIndex(body); loc != nil {
				placed = true
				return body[:loc[3]] + marked + body[loc[1]:]
			}
			if loc := line.FindStringIndex(body); loc != nil {
				placed = true
				return body[:loc[0]] + marked + body[loc[1]:]
			}
			return body
		}); err != nil {
			return nil, err
		}
		if !placed {
			return nil, ErrWay
		}
		// The new master is a write there, and moving is no check (T-149).
		if err := tookOver(ctx, tx, page, []string{l.blocks[0].ID}, at.Object, at.Block); err != nil {
			return nil, err
		}
	} else {
		var body string
		if err := tx.QueryRow(ctx, "SELECT body FROM blocks WHERE page = $1 AND id = $2", at.Object, at.Block).Scan(&body); err != nil {
			return nil, err
		}
		loc := line.FindStringIndex(body)
		if loc == nil {
			return nil, ErrWay
		}
		blocks := l.blocks
		after := at.Block
		var ids []string
		if strings.TrimSpace(body[:loc[0]]+body[loc[1]:]) == "" {
			// The embedding is the whole block: the first block of the content takes its place and its ID.
			if err := rewriteBlock(ctx, tx, at.Object, at.Block, viewer, origin, func(string) string { return blocks[0].Body }); err != nil {
				return nil, err
			}
			// Each block of the new master is a write there, and moving is no check (T-149).
			if err := tookOver(ctx, tx, page, []string{blocks[0].ID}, at.Object, at.Block); err != nil {
				return nil, err
			}
			ids = append(ids, at.Block)
			blocks = blocks[1:]
		} else {
			if err := rewriteBlock(ctx, tx, at.Object, at.Block, viewer, origin, func(body string) string {
				return strings.TrimSpace(body[:loc[0]]) + "\n\n" + strings.TrimSpace(body[loc[1]:])
			}); err != nil {
				return nil, err
			}
			if err := tookOver(ctx, tx, page, nil, at.Object, at.Block); err != nil {
				return nil, err
			}
		}
		for _, b := range blocks {
			if len(ids) > 0 {
				after = ids[len(ids)-1]
			}
			id, err := insertBlock(ctx, tx, at.Object, after, b.Body, viewer, origin)
			if err != nil {
				return nil, err
			}
			if err := tookOver(ctx, tx, page, []string{b.ID}, at.Object, id); err != nil {
				return nil, err
			}
			ids = append(ids, id)
		}
		for i, b := range l.blocks {
			moved[b.ID] = Address{Object: at.Object, Block: ids[i]}
			moved[b.ID+"."+Section] = Address{Object: at.Object, Block: ids[i], Sub: Section}
			for _, p := range markdown.Parts(b.Body) {
				moved[b.ID+"."+p.ID] = Address{Object: at.Object, Block: ids[i], Sub: p.ID}
			}
		}
		// The rest of a section goes from its old page with it.
		for _, b := range l.blocks[1:] {
			near, err := neighbours(ctx, tx, page, b.ID)
			if err != nil {
				return nil, err
			}
			if _, err := tx.Exec(ctx, "DELETE FROM blocks WHERE page = $1 AND id = $2", page, b.ID); err != nil {
				return nil, err
			}
			if _, err := tx.Exec(ctx, "INSERT INTO block_versions (page, block, body, author, origin) VALUES ($1, $2, NULL, $3, $4)", page, b.ID, viewer, "moved to "+moved[b.ID].String()); err != nil {
				return nil, err
			}
			// What an agent takes out of human documentation stays visible there (ADR-33), as for the first block.
			if err := noteChange(ctx, tx, page, b.ID, near); err != nil {
				return nil, err
			}
		}
	}
	if err := db.redirectAll(ctx, tx, page, viewer, moved); err != nil {
		return nil, err
	}
	if err := notify(ctx, tx, uses[i].owner, "master", at.Object, at.Block, moved[l.target].String(), viewer); err != nil {
		return nil, err
	}
	return moved, nil
}

// insertBlock puts a new block after another inside a change, with its version, and returns its ID.
func insertBlock(ctx context.Context, tx pgx.Tx, page, after, body, viewer, origin string) (string, error) {
	if err := checkBody(body); err != nil {
		return "", err
	}
	if err := roomForBytes(ctx, tx, int64(len(body))); err != nil {
		return "", err
	}
	position := 0
	if after != "" {
		if err := tx.QueryRow(ctx, "SELECT position + 1 FROM blocks WHERE page = $1 AND id = $2", page, after).Scan(&position); err != nil {
			return "", err
		}
	}
	var next int
	if err := tx.QueryRow(ctx, "UPDATE objects SET next_block = next_block + 1, changed = now() WHERE id = $1 RETURNING next_block - 1", page).Scan(&next); err != nil {
		return "", err
	}
	id := "b" + strconv.Itoa(next)
	if _, err := tx.Exec(ctx, "UPDATE blocks SET position = position + 1 WHERE page = $1 AND position >= $2", page, position); err != nil {
		return "", err
	}
	if _, err := tx.Exec(ctx, "INSERT INTO blocks (page, id, position, body) VALUES ($1, $2, $3, $4)", page, id, position, body); err != nil {
		return "", err
	}
	if err := syncRefs(ctx, tx, page, id, body); err != nil {
		return "", err
	}
	_, err := tx.Exec(ctx, "INSERT INTO block_versions (page, block, body, author, origin) VALUES ($1, $2, $3, $4, $5)", page, id, body, viewer, origin)
	return id, err
}

// lockEmbedders locks, in the order of their IDs, the pages whose blocks refer to the blocks of page, or to a part or the
// section of one: those whose embeddings a move rewrites (redirectAll). A move takes them before it changes anything
// (T-183): every write that changes the size of a block takes the counter of the tenant's storage (migration 021) and
// holds it until it commits, so a page locked after that met a person who held it and waited for the counter in a
// deadlock. Archived pages and the rules page keep their text and are not taken.
func lockEmbedders(ctx context.Context, tx pgx.Tx, page string, blocks []string) error {
	_, err := tx.Exec(ctx, `SELECT 1 FROM objects WHERE id IN (
			SELECT r.page FROM refs r WHERE r.target = $1 AND split_part(r.target_block, '.', 1) = ANY ($2) AND r.page <> $1
				AND NOT object_archived(r.page) AND r.page IS DISTINCT FROM (SELECT rules_page FROM agent_settings))
		ORDER BY id FOR NO KEY UPDATE`, page, blocks)
	return err
}

// redirectAll rewrites every reference to the old addresses, in every page but those of archived spaces and the rules
// page, and keeps a redirect for each, so links and bookmarks to the old place keep working (ADR-22, B-6). It runs in the transaction of the move.
// The owners of the pages it rewrites that the mover may not change are told (T-223).
func (db *DB) redirectAll(ctx context.Context, tx pgx.Tx, page, viewer string, moved map[string]Address) error {
	if len(moved) == 0 {
		return nil
	}
	var targets []string
	for t := range moved {
		targets = append(targets, t)
	}
	slices.Sort(targets)
	if err := tellMoved(ctx, tx, page, viewer, targets, moved); err != nil {
		return err
	}
	// A page in an archived space and the rules page keep their text: archived is read only, and nobody writes into the
	// rules page in passing, under the name of whoever moved the block (B-6). The redirect leads them to the new place.
	rows, err := tx.Query(ctx, `SELECT DISTINCT r.page, r.block FROM refs r WHERE r.target = $1 AND r.target_block = ANY($2)
		AND `+repointed+` ORDER BY 1, 2`, page, targets)
	if err != nil {
		return err
	}
	type at struct{ page, block string }
	places, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (at, error) {
		var x at
		err := row.Scan(&x.page, &x.block)
		return x, err
	})
	if err != nil {
		return err
	}
	// A move of an agent that would rewrite an address in a reviewed place says so, as its other ways do (B-89).
	referring := make([]string, len(places))
	for i, x := range places {
		referring[i] = x.page
	}
	if err := refuseReviewed(ctx, tx, referring); err != nil {
		return err
	}
	replacer := make([]string, 0, 2*len(moved))
	for _, t := range targets {
		old := Address{Object: page, Block: BlockOf(t), Sub: subOf(t)}
		replacer = append(replacer, `ref="`+old.String()+`"`, `ref="`+moved[t].String()+`"`)
	}
	r := strings.NewReplacer(replacer...)
	// The pages found here were locked before the move changed anything (lockEmbedders, T-183). One that came to embed a
	// block since and is held by someone else now is left as it is, as archived pages are: waiting for it here, after
	// the move took the counter of the tenant's storage, met its writer in a deadlock. The redirect leads it to the new
	// place.
	skipped := map[string]bool{}
	for _, x := range places {
		if skipped[x.page] {
			continue
		}
		var held int
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM (SELECT 1 FROM objects WHERE id = $1 FOR NO KEY UPDATE SKIP LOCKED) x", x.page).Scan(&held); err != nil {
			return err
		}
		if held == 0 {
			skipped[x.page] = true
			continue
		}
		if err := rewriteBlock(ctx, tx, x.page, x.block, viewer, "", r.Replace); err != nil {
			return err
		}
	}
	for _, t := range targets {
		to := moved[t]
		if _, err := tx.Exec(ctx, `INSERT INTO redirects (from_page, from_target, to_page, to_target, moved_by) VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (tenant, from_page, from_target) DO UPDATE SET to_page = excluded.to_page, to_target = excluded.to_target, moved_by = excluded.moved_by, moved_at = now()`,
			page, t, to.Object, to.Target(), viewer); err != nil {
			return err
		}
	}
	return nil
}

// Redirect follows the redirects of an address to where its content lives now, or reports false. It reports false too
// where the viewer may not see the page it leads to, so an answer never names a place the viewer cannot see (ADR-29,
// B-5).
func (db *DB) Redirect(ctx context.Context, a Address, viewer string) (Address, bool) {
	to, moved := db.redirect(ctx, a)
	if !moved {
		return a, false
	}
	if _, err := db.Object(ctx, to.Object, viewer); err != nil {
		return a, false
	}
	return to, true
}

func (db *DB) redirect(ctx context.Context, a Address) (Address, bool) {
	moved := false
	for range 10 {
		var to Address
		var target string
		err := db.pool.QueryRow(ctx, "SELECT to_page, to_target FROM redirects WHERE from_page = $1 AND from_target = $2", a.Object, a.Target()).Scan(&to.Object, &target)
		if err != nil {
			break
		}
		to.Block, to.Sub = BlockOf(target), subOf(target)
		a, moved = to, true
	}
	return a, moved
}

// RemovedAt returns what was deleted everywhere at an address, the latest, if it is not back: for a part or the section
// of a block also what went with the whole block. Only in a page the viewer sees.
func (db *DB) RemovedAt(ctx context.Context, a Address, viewer string) (Removed, bool) {
	var r Removed
	var blocks []byte
	err := db.pool.QueryRow(ctx, `SELECT r.id, r.page, r.target, r.blocks, r.after, r.removed_by, r.removed_at, coalesce(a.name, r.removed_by), o.title
		FROM removed r JOIN accounts a ON a.id = r.removed_by JOIN objects o ON o.id = r.page
		WHERE r.page = $1 AND (r.target = $2 OR r.target = $3) AND o.deleted_at IS NULL AND `+strings.ReplaceAll(visible, "$1", "$4")+`
		ORDER BY r.removed_at DESC, r.id DESC LIMIT 1`,
		a.Object, a.Target(), a.Block, viewer).Scan(&r.ID, &r.Page, &r.Target, &blocks, &r.After, &r.By, &r.At, &r.ByName, &r.PageName)
	if err != nil {
		return Removed{}, false
	}
	if err := json.Unmarshal(blocks, &r.Blocks); err != nil {
		return Removed{}, false
	}
	return r, true
}

// RestoreRemoved puts what was deleted everywhere back into its page, so every embedding shows it again: blocks with
// their IDs where they were, a part as a paragraph of its own at the end of its block. Open hints of changes by agents
// the blocks had come back with them (T-170).
func (db *DB) RestoreRemoved(ctx context.Context, id int64, viewer string) error {
	var page string
	if err := db.pool.QueryRow(ctx, "SELECT page FROM removed WHERE id = $1", id).Scan(&page); err != nil {
		return ErrNotFound
	}
	// Into human documentation of a reviewed place, an agent proposes it (T-124).
	if err := db.proposeRemoved(ctx, id, page, viewer); err != nil {
		return err
	}
	return db.change(ctx, page, viewer, func(tx pgx.Tx) error {
		var target, after string
		var raw []byte
		var hints map[string]removedHint
		if err := tx.QueryRow(ctx, "DELETE FROM removed WHERE id = $1 RETURNING target, blocks, after, hints", id).Scan(&target, &raw, &after, &hints); err != nil {
			return ErrNotFound
		}
		var blocks []Block
		if err := json.Unmarshal(raw, &blocks); err != nil {
			return err
		}
		// back keeps the hints of a block just written. An agent's restore is a write of an agent. A block that was gone
		// loses a hint of its deletion when a person brings it back; one that only takes a part keeps its own hints. Then
		// the hint the content had when it was deleted opens again (T-170).
		back := func(block string, wasGone bool) error {
			h, had := hints[block]
			if requestAgent(ctx) || (wasGone && !had) {
				if err := noteChange(ctx, tx, page, block, [2]string{}); err != nil {
					return err
				}
			}
			if !had {
				return nil
			}
			// A part comes back as a paragraph, not as the block the hint was on.
			part := strings.Contains(target, ".") && !strings.HasSuffix(target, "."+Section)
			return reopenHint(ctx, tx, page, block, h, wasGone && !part)
		}
		have, err := pageBlocks(ctx, tx, page)
		if err != nil {
			return err
		}
		exists := func(id string) bool { return slices.ContainsFunc(have, func(b Block) bool { return b.ID == id }) }
		if strings.Contains(target, ".") && !strings.HasSuffix(target, "."+Section) {
			if exists(blocks[0].ID) {
				if err := rewriteBlock(ctx, tx, page, blocks[0].ID, viewer, "restored", func(body string) string {
					return strings.TrimRight(body, "\n") + "\n\n" + blocks[0].Body
				}); err != nil {
					return err
				}
				return back(blocks[0].ID, false)
			}
			blocks = blocks[:1]
		}
		if !exists(after) {
			after = ""
			if len(have) > 0 {
				after = have[len(have)-1].ID
			}
		}
		for _, b := range blocks {
			if exists(b.ID) {
				after = b.ID
				continue
			}
			position := 0
			if after != "" {
				if err := tx.QueryRow(ctx, "SELECT position + 1 FROM blocks WHERE page = $1 AND id = $2", page, after).Scan(&position); err != nil {
					return err
				}
			}
			if _, err := tx.Exec(ctx, "UPDATE blocks SET position = position + 1 WHERE page = $1 AND position >= $2", page, position); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, "INSERT INTO blocks (page, id, position, body, align) VALUES ($1, $2, $3, $4, nullif($5, ''))", page, b.ID, position, b.Body, b.Align); err != nil {
				return err
			}
			if err := syncRefs(ctx, tx, page, b.ID, b.Body); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, "INSERT INTO block_versions (page, block, body, author, origin) VALUES ($1, $2, $3, $4, 'restored')", page, b.ID, b.Body, viewer); err != nil {
				return err
			}
			if err := back(b.ID, true); err != nil {
				return err
			}
			after = b.ID
		}
		return nil
	})
}

// KeepCopy writes, in a page the viewer may change, a copy of what was deleted everywhere in place of its embeddings:
// the choice the owner of a page has when a copy could not be written there.
func (db *DB) KeepCopy(ctx context.Context, id int64, page, viewer string) error {
	var from, target string
	var raw []byte
	var hints map[string]removedHint
	if err := db.pool.QueryRow(ctx, "SELECT page, target, blocks, hints FROM removed WHERE id = $1", id).Scan(&from, &target, &raw, &hints); err != nil {
		return ErrNotFound
	}
	// One block takes the content of all that was removed, and with it their open hints as one (T-170).
	hint, hinted := oneHint(hints)
	l := lost{target: target}
	if err := json.Unmarshal(raw, &l.blocks); err != nil {
		return err
	}
	if _, err := db.Object(ctx, from, viewer); err != nil {
		return err
	}
	ref := Address{Object: from, Block: BlockOf(target), Sub: subOf(target)}.String()
	line, inline := embedsOf(ref)
	text := l.copyOf()
	copied := func(body string) string {
		body = line.ReplaceAllLiteralString(body, text)
		return inline.ReplaceAllString(body, "${1}"+strings.ReplaceAll(strings.ReplaceAll(text, "$", "$$"), "\n", " "))
	}
	using := func(tx pgx.Tx) ([]string, error) {
		rows, err := tx.Query(ctx, "SELECT DISTINCT block FROM refs WHERE page = $1 AND target = $2 AND target_block = $3", page, from, target)
		if err != nil {
			return nil, err
		}
		blocks, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err == nil && len(blocks) == 0 {
			err = ErrNotFound
		}
		return blocks, err
	}
	return db.changeOrPropose(ctx, page, viewer, func(tx pgx.Tx) error {
		blocks, err := using(tx)
		if err != nil {
			return err
		}
		for _, b := range blocks {
			// The blocks that were removed are gone with their hints; the ones kept with them open again where the copy
			// really changed the block (T-170).
			changed := false
			if err := copyInto(ctx, tx, page, b, viewer, ref, "", nil, func(body string) string {
				next := copied(body)
				changed = next != body
				return next
			}); err != nil {
				return err
			}
			if hinted && changed {
				if err := reopenHint(ctx, tx, page, b, hint, false); err != nil {
					return err
				}
			}
		}
		return nil
	}, func(tx pgx.Tx) error {
		// In human documentation of a reviewed place the copies wait as proposals of their blocks (T-124).
		blocks, err := using(tx)
		if err != nil {
			return err
		}
		var plans []blockPlan
		for _, b := range blocks {
			var body string
			if err := tx.QueryRow(ctx, "SELECT body FROM blocks WHERE page = $1 AND id = $2", page, b).Scan(&body); err != nil {
				return err
			}
			next := copied(body)
			if next == body {
				continue
			}
			head, err := headOf(ctx, tx, page, b)
			if err != nil {
				return err
			}
			plans = append(plans, blockPlan{Block: b, Base: head, Body: &next})
		}
		if len(plans) == 0 {
			return nil
		}
		return storeBlockPlans(ctx, tx, page, viewer, plans)
	})
}

// Notice is something a person is told about a page (M-16 shows them in the inbox).
type Notice struct {
	ID                     int64
	Kind, Page, Block, Ref string
	By, PageTitle          string
	// SourceTitle names the page of what was deleted or moved (T-223), while the account may read it; else it is empty.
	SourceTitle string
	// Agent tells that an agent wrote what the notice is about, for the account in By.
	Agent bool
	At    time.Time
	Read  bool
	// Times is how many replies or mentions the notice stands for while it was not read; At and By are those of the last.
	Times int
}

// Notices returns the latest notices of an account about pages it still sees (or about none), newest first: a notice
// never names the title of a page the account lost (T-97). The list of a person is NoticesOf; an agent learns only how
// many are unread (MCP).
func (db *DB) Notices(ctx context.Context, account string, limit int) ([]Notice, error) {
	rows, err := db.pool.Query(ctx, `SELECT n.id, n.kind, n.page, n.block, n.ref, coalesce(a.name, n.by), coalesce(o.title, ''), n.agent, n.at, n.read_at IS NOT NULL, n.times,
			coalesce(s.title, '')
		FROM notices n LEFT JOIN accounts a ON a.id = n.by LEFT JOIN objects o ON o.id = n.page
		LEFT JOIN objects s ON n.kind IN ('removed', 'moved') AND s.id = split_part(n.ref, '#', 1) AND object_may(s.id, $1, 'read')
		WHERE `+noticeSeen+` ORDER BY n.at DESC, n.id DESC LIMIT $2`, account, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Notice, error) {
		var n Notice
		err := row.Scan(&n.ID, &n.Kind, &n.Page, &n.Block, &n.Ref, &n.By, &n.PageTitle, &n.Agent, &n.At, &n.Read, &n.Times, &n.SourceTitle)
		// Without an address the owner could not read what went or moved: nor is who did it said (T-223).
		if (n.Kind == "removed" || n.Kind == "moved" || n.Kind == "copy") && n.Ref == "" {
			n.By, n.Agent = "", false
		}
		return n, err
	})
}

// source names what went or moved as an embedding shows it, "Errors · #b2", or by its address where the title is not
// to be told.
func (n Notice) source() string {
	if n.SourceTitle == "" {
		return n.Ref
	}
	if _, target, ok := strings.Cut(n.Ref, "#"); ok {
		return n.SourceTitle + " · #" + target
	}
	return n.SourceTitle
}

// String says what a notice is about, in words.
func (n Notice) String() string {
	if n.Times > 1 {
		once := n
		once.Times = 1
		return fmt.Sprintf("%s (%d times)", once.String(), n.Times)
	}
	who := n.By
	if n.Agent {
		who = "an agent for " + n.By
	}
	switch n.Kind {
	case "reply":
		return fmt.Sprintf("%s replied to your comment on %s", who, n.PageTitle)
	case "mention":
		return fmt.Sprintf("%s mentioned you on %s", who, n.PageTitle)
	case "removed":
		if n.Ref == "" {
			return fmt.Sprintf("something %s embeds was deleted", n.PageTitle)
		}
		return fmt.Sprintf("%s deleted %s, which %s embeds", who, n.source(), n.PageTitle)
	case "moved":
		if n.Ref == "" {
			return fmt.Sprintf("something %s embeds was moved", n.PageTitle)
		}
		return fmt.Sprintf("%s moved something %s embeds to %s", who, n.PageTitle, n.source())
	case "master":
		return fmt.Sprintf("%s moved %s into %s, which you own", who, n.Ref, n.PageTitle)
	default:
		if n.Ref == "" {
			return fmt.Sprintf("something %s embeds was deleted", n.PageTitle)
		}
		return fmt.Sprintf("%s deleted %s, which %s embeds; keep a copy there or remove the embedding", who, n.Ref, n.PageTitle)
	}
}

// TrashedAt says who put a page into the trash and when, for the placeholder of an embedding of it; only for a page the
// viewer could see: of anything else nothing is told, not even that it was there.
func (db *DB) TrashedAt(ctx context.Context, page, viewer string) (by string, at time.Time, ok bool) {
	err := db.pool.QueryRow(ctx, `SELECT coalesce(a.name, o.deleted_by), o.deleted_at FROM objects o LEFT JOIN accounts a ON a.id = o.deleted_by
		WHERE o.id = $2 AND o.deleted_at IS NOT NULL AND `+visible, viewer, page).Scan(&by, &at)
	return by, at, err == nil
}

// DeleteWays puts an object into the trash, as Delete does, after the way chosen for each thing of it that is embedded
// from outside, keyed by its address or "*" for all (ADR-22): everywhere leaves a placeholder that restoring from the trash
// takes away again, copies writes a copy into each page that embeds it, master moves it into one of them. Without a way
// for something in use it answers *InUse.
func (db *DB) DeleteWays(ctx context.Context, objectID, viewer string, ways map[string]Way) error {
	return db.deleteObject(ctx, objectID, viewer, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `WITH RECURSIVE down AS (
				SELECT id FROM objects WHERE id = $1
				UNION ALL SELECT c.id FROM objects c JOIN down ON c.parent = down.id WHERE c.deleted_at IS NULL
			)
			SELECT DISTINCT r.target, r.target_block FROM refs r JOIN objects o ON o.id = r.page
			WHERE r.target IN (SELECT id FROM down) AND r.page NOT IN (SELECT id FROM down) AND o.deleted_at IS NULL
			ORDER BY 1, 2`, objectID)
		if err != nil {
			return err
		}
		used, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) ([2]string, error) {
			var x [2]string
			err := row.Scan(&x[0], &x[1])
			return x, err
		})
		if err != nil || len(used) == 0 {
			return err
		}
		// What goes everywhere stays in the trash, and the owners of the pages that embed it are told (T-223).
		everywhere := [][2]string{}
		// A thing without a way makes settle answer *InUse, before anything changed.
		byPage := map[string][]string{}
		var pages []string
		for _, u := range used {
			if _, seen := byPage[u[0]]; !seen {
				pages = append(pages, u[0])
			}
			byPage[u[0]] = append(byPage[u[0]], u[1])
		}
		// The pages of all the uses that get a copy or a new master are locked first, in the order of their IDs (T-198):
		// settling the things of one page writes, and takes the counter of the storage, before the next page is settled.
		var writes [][2]string
		for _, u := range used {
			w, ok := ways[Address{Object: u[0], Block: BlockOf(u[1]), Sub: subOf(u[1])}.String()]
			if !ok {
				w = ways["*"]
			}
			if w.Way != WayEverywhere {
				writes = append(writes, u)
			}
		}
		if err := lockUses(ctx, tx, writes); err != nil {
			return err
		}
		for _, page := range pages {
			if _, err := tx.Exec(ctx, "SELECT 1 FROM objects WHERE id = $1 FOR UPDATE", page); err != nil {
				return err
			}
			all, err := pageBlocks(ctx, tx, page)
			if err != nil {
				return err
			}
			local := map[string]Way{}
			var gone []lost
			moving := map[string]bool{}
			movingParts := map[string][]string{}
			for _, t := range byPage[page] {
				// A block deleted everywhere before is still referred to, and nothing of it is left to settle (B-84).
				if t != "" && !slices.ContainsFunc(all, func(b Block) bool { return b.ID == BlockOf(t) }) {
					continue
				}
				ref := Address{Object: page, Block: BlockOf(t), Sub: subOf(t)}.String()
				w, ok := ways[ref]
				if !ok {
					w = ways["*"]
				}
				if w.Way == WayEverywhere {
					everywhere = append(everywhere, [2]string{page, t})
					continue // the trash keeps it, and the placeholder says so
				}
				if t == "" {
					if w.Way == WayMaster {
						return ErrWay // a whole page has no place inside another
					}
					local[t] = w
					gone = append(gone, lost{target: "", blocks: all})
					continue
				}
				local[t] = w
				found, err := lostByDelete(ctx, tx, page, BlockOf(t))
				if err != nil {
					return err
				}
				for _, l := range found {
					if l.target == t {
						gone = append(gone, l)
						switch {
						case w.Way == WayMaster && !l.isPart():
							moving[BlockOf(t)] = true
						case w.Way == WayMaster:
							movingParts[BlockOf(t)] = append(movingParts[BlockOf(t)], subOf(t))
						}
					}
				}
			}
			if err := db.settle(ctx, tx, page, viewer, gone, local, true); err != nil {
				return err
			}
			// What moved to a new master leaves the page in the trash, so restoring it does not bring it twice: a block
			// goes, a part leaves its block with its markers, and the version says where it went.
			for block := range moving {
				if _, err := tx.Exec(ctx, "DELETE FROM blocks WHERE page = $1 AND id = $2", page, block); err != nil {
					return err
				}
			}
			for block, parts := range movingParts {
				if moving[block] {
					continue
				}
				if err := cutMovedParts(ctx, tx, page, block, viewer, parts); err != nil {
					return err
				}
			}
		}
		return tellTrashed(ctx, tx, objectID, viewer, everywhere)
	})
}

// cutMovedParts takes parts that moved to a new master out of their block, text and markers, one at a time and found
// again after each cut, since parts can lie inside each other. The version of the block names where they went.
func cutMovedParts(ctx context.Context, tx pgx.Tx, page, block, viewer string, ids []string) error {
	var went []string
	for _, id := range ids {
		var toPage, toTarget string
		err := tx.QueryRow(ctx, "SELECT to_page, to_target FROM redirects WHERE from_page = $1 AND from_target = $2",
			page, block+"."+id).Scan(&toPage, &toTarget)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if err == nil {
			went = append(went, Address{Object: toPage, Block: BlockOf(toTarget), Sub: subOf(toTarget)}.String())
		}
	}
	slices.Sort(went)
	return rewriteBlock(ctx, tx, page, block, viewer, "moved to "+strings.Join(went, ", "), func(body string) string {
		for _, id := range ids {
			if p, ok := markdown.FindPart(body, id); ok {
				body = body[:p.Open[0]] + body[p.Close[1]:]
			}
		}
		return body
	})
}

// Lost says, without changing anything, what in use a change of a block would take away: a new text (body) or, with body
// nil, deleting it. The workspace asks before it saves, so the question comes before the change and not as an error.
func (db *DB) Lost(ctx context.Context, pageID, blockID, viewer string, body *string) ([]string, error) {
	if _, err := db.page(ctx, pageID, viewer); err != nil {
		return nil, err
	}
	var refs []string
	err := pgx.BeginTxFunc(ctx, db.pool, pgx.TxOptions{AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		var gone []lost
		var err error
		if body == nil {
			gone, err = lostByDelete(ctx, tx, pageID, blockID)
		} else {
			var old string
			if err := tx.QueryRow(ctx, "SELECT body FROM blocks WHERE page = $1 AND id = $2", pageID, blockID).Scan(&old); err != nil {
				return ErrNotFound
			}
			gone, err = lostByEdit(ctx, tx, pageID, blockID, old, *body)
		}
		for _, l := range gone {
			refs = append(refs, Address{Object: pageID, Block: BlockOf(l.target), Sub: subOf(l.target)}.String())
		}
		return err
	})
	return refs, err
}

// MoveBlockTo moves a block into another page, after the block named by after or first (ADR-22). Its text, its parts and
// the section it opens go with it under a new block ID there; every reference to them is rewritten in the same
// transaction, and the old addresses redirect. The viewer must be able to change both pages.
func (db *DB) MoveBlockTo(ctx context.Context, pageID, blockID, viewer, toPage, after string) (string, error) {
	if toPage == pageID {
		return blockID, db.MoveBlock(ctx, pageID, blockID, viewer, after)
	}
	// Between pages of which one is human documentation of a reviewed place, the move of an agent waits (T-124).
	if err := db.proposeBlockMove(ctx, pageID, blockID, viewer, toPage, after, false); err != nil {
		return "", err
	}
	return db.moveBlockTo(ctx, pageID, blockID, viewer, toPage, after, nil)
}

// moveBlockTo is MoveBlockTo between two pages; seen, when given, is what a proposal of the move saw (T-124), checked
// with the page locked.
func (db *DB) moveBlockTo(ctx context.Context, pageID, blockID, viewer, toPage, after string, seen []sectionBlock) (string, error) {
	to, err := db.page(ctx, toPage, viewer)
	if err != nil {
		return "", err
	}
	if err := db.mayDo(ctx, to, viewer, ActWrite); err != nil {
		return "", err
	}
	// An agent publishes no block by moving it to a page more people read (B-5).
	if err := db.agentNoWider(ctx, []string{pageID}, toPage, false); err != nil {
		return "", err
	}
	quota, err := db.showsAttachments(ctx, pageID, blockID, false)
	if err != nil {
		return "", err
	}
	var id string
	// Both pages are locked in the order of their IDs (B-33).
	err = db.changePages(ctx, pageID, viewer, quota, toPage, func(tx pgx.Tx) error {
		if err := sameBlocks(ctx, tx, pageID, blockID, false, seen); err != nil {
			return err
		}
		if err := lockEmbedders(ctx, tx, pageID, []string{blockID}); err != nil {
			return err
		}
		var body string
		if err := tx.QueryRow(ctx, "SELECT body FROM blocks WHERE page = $1 AND id = $2", pageID, blockID).Scan(&body); err == nil {
			if err := quotaTaken(quota, pageID, body); err != nil {
				return err
			}
		}
		id, err = db.moveBlockTx(ctx, tx, pageID, blockID, viewer, toPage, after)
		return err
	})
	return id, err
}

// moveBlockTx moves one block into another page inside the transaction of a change, after the block named by after or
// first, and returns its new ID there: its passwords go with it (ADR-7), its attachments as copies (T-175), the old
// address redirects (ADR-22), and what an agent takes out of human documentation stays visible (ADR-33). The caller
// checked the rights and locked both pages.
func (db *DB) moveBlockTx(ctx context.Context, tx pgx.Tx, pageID, blockID, viewer, toPage, after string) (string, error) {
	var b Block
	if err := tx.QueryRow(ctx, "SELECT body, coalesce(align, '') FROM blocks WHERE page = $1 AND id = $2", pageID, blockID).Scan(&b.Body, &b.Align); err != nil {
		return "", ErrNotFound
	}
	if after != "" {
		var n int
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM blocks WHERE page = $1 AND id = $2", toPage, after).Scan(&n); err != nil || n == 0 {
			return "", ErrNotFound
		}
	}
	// The passwords of the block go with it, or the block stays (ADR-7).
	if err := moveSecrets(ctx, tx, pageID, toPage, b.Body, viewer); err != nil {
		return "", err
	}
	// Its pictures and attachments go along as copies (T-175).
	body, err := db.takeAttachments(ctx, tx, pageID, toPage, b.Body)
	if err != nil {
		return "", err
	}
	b.Body = body
	id, err := insertBlock(ctx, tx, toPage, after, b.Body, viewer, "moved from "+Address{Object: pageID, Block: blockID}.String())
	if err != nil {
		return "", err
	}
	if b.Align != "" {
		if _, err := tx.Exec(ctx, "UPDATE blocks SET align = $3 WHERE page = $1 AND id = $2", toPage, id, b.Align); err != nil {
			return "", err
		}
	}
	// What an agent moves into a page is a write of an agent there (T-149), and moving is no check: an open hint of the
	// block goes along, before the source ends it.
	if err := tookOver(ctx, tx, pageID, []string{blockID}, toPage, id); err != nil {
		return "", err
	}
	moved := map[string]Address{
		blockID:                 {Object: toPage, Block: id},
		blockID + "." + Section: {Object: toPage, Block: id, Sub: Section},
	}
	for _, p := range markdown.Parts(b.Body) {
		moved[blockID+"."+p.ID] = Address{Object: toPage, Block: id, Sub: p.ID}
	}
	near, err := neighbours(ctx, tx, pageID, blockID)
	if err != nil {
		return "", err
	}
	if _, err := tx.Exec(ctx, "DELETE FROM blocks WHERE page = $1 AND id = $2", pageID, blockID); err != nil {
		return "", err
	}
	if _, err := tx.Exec(ctx, "INSERT INTO block_versions (page, block, body, author, origin) VALUES ($1, $2, NULL, $3, $4)", pageID, blockID, viewer, "moved to "+moved[blockID].String()); err != nil {
		return "", err
	}
	// What an agent takes out of human documentation stays visible there until a person checks it (ADR-33).
	if err := noteChange(ctx, tx, pageID, blockID, near); err != nil {
		return "", err
	}
	return id, db.redirectAll(ctx, tx, pageID, viewer, moved)
}
