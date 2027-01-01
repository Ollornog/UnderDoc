// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/pagekind"
)

// Reviewed places (T-35, ADR-33, M-20, docs/page-kinds.md#reviewed-folders). Whoever manages a collection, space or
// folder switches it to reviewed in the browser; it holds for everything below it, and nothing further down switches it
// off. There a change of an agent to human documentation does not change the page: it waits as a proposal, which a
// person who may change the page accepts with their own rights ("Checked") or drops ("Take back"). Readers see the page
// as it is. The agent side and structure pages never wait (ADR-33). Files, their versions and their notes are not
// changed by agents in a reviewed place at all (decision of the master, 2026-12-29: a file has no diff to check).
//
// A proposal is kept in a table of its own, never in blocks, block_versions or objects, which readers, versions, the
// search and the export read. Accepting runs the change a person makes in the browser, as that person. A guard in the
// database refuses at commit whatever an agent's connection changes there anyway (migration 086), so a door forgotten
// here refuses instead of publishing.

// lockReviewed is the lock of the mode: switching it takes the lock alone, every decision about it takes it shared
// (migration 086 names the same number).
const lockReviewed = 7272886

// Ops of a proposal.
const (
	ProposeBlock       = "block"
	ProposeTitle       = "title"
	ProposeTags        = "tags"
	ProposeKind        = "kind"
	ProposeDescription = "description"
	ProposeFields      = "fields"
	ProposeMove        = "move"
	ProposeTrash       = "trash"
	ProposePage        = "page"
	// Since T-124 (migration 123): what was refused before.
	ProposeFile      = "file"
	ProposeVersion   = "version"
	ProposeAttach    = "attach"
	ProposeNotes     = "notes"
	ProposeTerms     = "terms"
	ProposeBlockMove = "blockmove"
	ProposeSection   = "section"
	ProposeRestore   = "restore"
	ProposeRemoved   = "removed"
)

// placeOp tells whether a proposal names the place something goes into rather than what it changes: a new page, a new
// file, something brought back from the trash. Who may create in the place decides it; anything else is decided by who
// may change its object (proposalNeed). The SQL of placeOps says the same.
func placeOp(op string) bool { return op == ProposePage || op == ProposeFile || op == ProposeRestore }

// placeOps is placeOp in SQL, for a proposal p.
const placeOps = `p.op IN ('page', 'file', 'restore')`

// proposalNeed is the right a person needs on the object of a proposal to see it and decide it.
func proposalNeed(op string) string {
	if placeOp(op) {
		return ActCreate
	}
	return ActWrite
}

// Actions of the log of reviewed places, each kept.
const (
	LogReviewed         = "reviewed"
	LogProposalAccepted = "proposal accepted"
	LogProposalDropped  = "proposal dropped"
)

// maxProposals is how many proposals one person's agents keep waiting on one object at most.
const maxProposals = 500

// ErrReviewed is a change an agent may not make in a reviewed place, and that has no proposal: renaming, tagging or
// trashing a file, the trash of a folder that holds human documentation, a copy into the place, the layout of a page. A
// person makes it in the browser. Everything else an agent changes there waits as a proposal (T-35, T-124).
var ErrReviewed = fmt.Errorf("%w: this place is reviewed: agents propose changes to its human documentation and files (write, replace, create_page, set_front_matter, move, trash, restores, uploads, file notes); this change has no proposal, a person makes it in the browser", ErrNotAllowed)

// ErrProposalStale is accepting a proposal that is not what the person saw: the agent proposed anew, or the block
// changed since it was shown.
var ErrProposalStale = fmt.Errorf("%w: the proposal or its block changed since you opened it; open it again", ErrStale)

// Proposed is the answer of a change that waits as a proposal instead of changing the page: an error, so that no
// caller takes it for a change made. IDs name the proposals it left.
type Proposed struct {
	Object string
	IDs    []int64
	// Attachment is the ID a proposed attachment will have, for the text that names it (T-124).
	Attachment string
}

func (p *Proposed) Error() string {
	return "proposed, not saved: this place is reviewed, so the change waits for a person who may change the page; readers see it as it was"
}

// IsProposed tells whether an error is the answer of a change that waits as a proposal.
func IsProposed(err error) bool {
	var p *Proposed
	return errors.As(err, &p)
}

// ErrReviewedUse is a change of an agent that would write into a page in a reviewed place which embeds what it changes:
// a copy or a new master of a deletion or an edit (B-88), or the new address of a block it moves (B-89).
var ErrReviewedUse = fmt.Errorf("%w: a page that embeds this lies in a reviewed place, where what an agent writes waits for a person, and this change cannot wait there: nothing was changed. Ask the person to do it in the browser (a deletion may also go everywhere)", ErrNotAllowed)

// Refusal is an error of the database as the application names it: the refusal of the guard of reviewed places
// (SQLSTATE UD035) becomes ErrReviewed, that of places of people only (UD148, T-187) ErrPeopleOnly, a text that shows an attachment its writer does not see (UD067, migration 136)
// ErrAttachmentNotFound, anything else stays. A transaction PostgreSQL gave up for a deadlock (40P01) is ErrTryAgain,
// on whatever way it came (B-86): every answer of the browser's interface and of an agent's tools passes here.
func Refusal(err error) error {
	var pg *pgconn.PgError
	switch {
	case isDeadlock(err):
		return ErrTryAgain
	case errors.As(err, &pg) && pg.Code == "UD035":
		return ErrReviewed
	case errors.As(err, &pg) && pg.Code == "UD148":
		return ErrPeopleOnly
	case errors.As(err, &pg) && pg.Code == "UD067":
		return ErrAttachmentNotFound
	}
	return err
}

// ErrAttachmentNotFound is a text that shows an attachment of its page the writer does not see (T-67): one that only
// versions from before they began to read the page showed. It is not found, as for opening it.
var ErrAttachmentNotFound = fmt.Errorf("%w: the text shows an attachment of the page that is not found", ErrNotFound)

// waitsKind tells whether a change of an object of this kind waits in a reviewed place: a page of human documentation,
// or a file.
func waitsKind(kind, pageKind string) bool {
	return (kind == KindPage && pagekind.ForPeople(pageKind)) || kind == KindFile
}

// inReviewed tells whether an object lies in a reviewed place.
func inReviewed(ctx context.Context, q execer, objectID string) (bool, error) {
	var in bool
	err := q.QueryRow(ctx, "SELECT object_reviewed($1)", objectID).Scan(&in)
	return in, err
}

// proposes tells whether a change of the request to o waits as a proposal: one of an agent, of a page of human
// documentation in a reviewed place.
func proposes(ctx context.Context, q execer, o Object) (bool, error) {
	if !requestAgent(ctx) || o.Kind != KindPage || !pagekind.ForPeople(o.PageKind) {
		return false, nil
	}
	return inReviewed(ctx, q, o.ID)
}

// reviewedGuard refuses an agent what it may not do in a reviewed place: change or delete a page of human documentation
// or a file there (what waits is turned into a proposal before the check of rights, see proposeOr), or bring a file in.
// It runs in mayDo, so every door that checks a right refuses; the database refuses at commit what gets past.
func reviewedGuard(ctx context.Context, q execer, o Object, action string) error {
	if !requestAgent(ctx) {
		return nil
	}
	return reviewedRefuse(ctx, q, o, action)
}

// reviewedRefuse is reviewedGuard for an agent known otherwise than by the request: an upload through its one-time
// link, which carries no sign-in (ADR-34).
func reviewedRefuse(ctx context.Context, q execer, o Object, action string) error {
	switch {
	case waitsKind(o.Kind, o.PageKind) && (action == ActWrite || action == ActDelete):
	case o.Area == AreaFiles && action == ActCreate:
	default:
		return nil
	}
	in, err := inReviewed(ctx, q, o.ID)
	if err != nil || !in {
		return err
	}
	return ErrReviewed
}

// ReviewState is the mode of an object: whether it is set here, whether it holds (here or above), from where, and
// whether the viewer may switch it.
type ReviewState struct {
	Here, Held bool
	// From is the reviewed object above that it holds from, empty when it is set here or nowhere.
	From, FromTitle string
	// MaySet tells that the viewer may switch it here: who manages it, in the browser, on a collection, space or folder.
	MaySet bool
}

// ReviewStateOf returns the mode of an object the viewer sees.
func (db *DB) ReviewStateOf(ctx context.Context, objectID, viewer string) (ReviewState, error) {
	o, err := db.Object(ctx, objectID, viewer)
	if err != nil {
		return ReviewState{}, err
	}
	var s ReviewState
	if err := db.pool.QueryRow(ctx, `WITH RECURSIVE up AS (
			SELECT id, parent, reviewed, 0 AS depth FROM objects WHERE id = $1
			UNION ALL SELECT o.id, o.parent, o.reviewed, up.depth + 1 FROM objects o JOIN up ON o.id = up.parent WHERE NOT up.reviewed AND up.depth < 1000
		) SELECT coalesce((SELECT reviewed FROM up WHERE depth = 0), false), object_reviewed($1),
			coalesce((SELECT id FROM up WHERE reviewed AND depth > 0 LIMIT 1),
				-- The files of a reviewed space hold its mode (migration 087).
				(SELECT sf.space FROM space_files sf JOIN up ON sf.root = up.id WHERE space_reviewed(sf.space) LIMIT 1), '')
			FROM up LIMIT 1`, o.ID).Scan(&s.Here, &s.Held, &s.From); err != nil {
		return ReviewState{}, err
	}
	// Only a place above the viewer sees is named.
	if s.From != "" {
		if above, err := db.Object(ctx, s.From, viewer); err == nil {
			s.FromTitle = above.Title
		} else {
			s.From = ""
		}
	}
	if u, ok := account.From(ctx); ok && u.AuthKind == account.AuthSession && !u.Agent() && settable(o) {
		ok, err := db.May(ctx, o.ID, viewer, ActManage)
		s.MaySet = err == nil && ok && !requestAgent(ctx)
	}
	return s, nil
}

// settable tells whether the mode can be set on an object: a collection, a space or a folder.
func settable(o Object) bool { return o.Kind == KindCollection || o.Kind == KindFolder }

// SetReviewed switches the mode of a collection, space or folder: only who manages it, in the browser, never an agent.
// Switching it off applies nothing: what waits keeps waiting until a person accepts or drops it.
func (db *DB) SetReviewed(ctx context.Context, objectID string, actor Actor, on bool) error {
	if err := browserSession(ctx, actor.ID); err != nil {
		return err
	}
	o, err := db.forRights(ctx, objectID, actor)
	if err != nil {
		return err
	}
	if !settable(o) {
		return ErrPlace
	}
	if err := db.mayDo(ctx, o, actor.ID, ActManage); err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", lockReviewed); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "UPDATE objects SET reviewed = $2 WHERE id = $1", o.ID, on)
		return err
	})
}

// proposeOr turns a change of the page or file o by an agent into a proposal where it waits, and answers *Proposed;
// where it does not wait it answers nil, and the caller goes on. into tells that the change makes the page human
// documentation (a kind of that side), which waits as well. The agent's own right to do it is checked first, so a
// proposal is never a way into a place the agent may not change.
func (db *DB) proposeOr(ctx context.Context, o Object, viewer, op string, value any, into bool) error {
	if !requestAgent(ctx) || o.Kind != KindPage || (!pagekind.ForPeople(o.PageKind) && !into) {
		return nil
	}
	in, err := inReviewed(ctx, db.pool, o.ID)
	if err != nil || !in {
		return err
	}
	need := ActWrite
	if op == ProposeTrash {
		need = ActDelete
	}
	if err := db.mayDecide(ctx, o, viewer, need); err != nil {
		return err
	}
	return db.keepProposal(ctx, o, viewer, op, value)
}

// keepProposal keeps a proposal of an agent of op on o with its value, in place of what the same person's agents
// proposed of it before, with what it changes as it stands now (wasOf), and answers *Proposed.
func (db *DB) keepProposal(ctx context.Context, o Object, viewer, op string, value any) error {
	payload, err := json.Marshal(value)
	if err != nil {
		return err
	}
	was, err := db.wasOf(ctx, o, viewer, op)
	if err != nil {
		return err
	}
	var id int64
	err = pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		if err := roomForProposals(ctx, tx, o.ID, viewer); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "DELETE FROM proposals WHERE object = $1 AND op = $2 AND block = '' AND author = $3", o.ID, op, viewer); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, "INSERT INTO proposals (object, op, payload, author, wider, was) VALUES ($1, $2, $3, $4, $5, $6) RETURNING id",
			o.ID, op, payload, viewer, requestWider(ctx), was).Scan(&id); err != nil {
			return err
		}
		return withinStorage(ctx, tx)
	})
	if err != nil {
		return err
	}
	return &Proposed{Object: o.ID, IDs: []int64{id}}
}

// wasOf is what a proposal of op changes on o as it stands now, as JSON, for the check that it is still so when a person
// accepts it (T-124): nil where the op has its own check (a block, a kind) or changes nothing that could change meanwhile.
func (db *DB) wasOf(ctx context.Context, o Object, viewer, op string) ([]byte, error) {
	switch op {
	case ProposeTitle, ProposeTags, ProposeDescription:
		return wasValue(op, o.Title, o.Tags, o.Description, Fields{})
	case ProposeMove:
		w, err := wasOfMove(ctx, db.pool, o)
		if err != nil {
			return nil, err
		}
		return json.Marshal(w)
	case ProposeFields, ProposeTerms:
		f, err := db.PageFields(ctx, o.ID, viewer)
		if err != nil {
			return nil, err
		}
		return wasValue(op, "", nil, "", f)
	}
	return nil, nil
}

// wasValue is what a proposal of op on the title, the tags, the description or the fields remembers of them, as JSON:
// wasOf when it is made, and the door that makes it when it is accepted (stillAsSeen).
func wasValue(op, title string, tags []string, description string, f Fields) ([]byte, error) {
	var v any
	switch op {
	case ProposeTitle:
		v = title
	case ProposeTags:
		v = nonNil(tags)
	case ProposeDescription:
		v = description
	case ProposeFields:
		v = f
	case ProposeTerms:
		v = nonNil(f.SearchTerms)
	default:
		return nil, nil
	}
	return json.Marshal(v)
}

// seenKey carries into the door that makes an accepted proposal what the proposal remembers of its object (N8 of review
// round 8): Accept checks it before, the door again in its own transaction with the row of the object locked, so a
// change made in between is not set over blindly.
type seenKey struct{}

// proposalSeen is what a proposal of op on object remembers: was (a title, the tags, the description, the fields, the
// terms) or, for a kind, the time it was made at, against which the text must not have changed.
type proposalSeen struct {
	object, op string
	was        []byte
	at         time.Time
}

// withSeen gives ctx what the proposal p on o remembers, for the door that makes it.
func withSeen(ctx context.Context, p proposalRow, o Object) context.Context {
	return context.WithValue(ctx, seenKey{}, proposalSeen{object: o.ID, op: p.op, was: p.was, at: p.at})
}

// stillAsSeen locks the row of objectID in tx and checks that what the proposal of op that ctx carries remembers of it
// is still so, else ErrProposalStale. Without a proposal of this object and op in ctx (a person's own change), it does
// nothing; a proposal from before T-124 remembers nothing and is not checked either.
func stillAsSeen(ctx context.Context, tx pgx.Tx, objectID, op string) error {
	s, ok := ctx.Value(seenKey{}).(proposalSeen)
	if !ok || s.object != objectID || s.op != op || (op != ProposeKind && len(s.was) == 0) {
		return nil
	}
	var title, description string
	var tags []string
	var raw []byte
	if err := tx.QueryRow(ctx, "SELECT title, tags, description, fields FROM objects WHERE id = $1 FOR NO KEY UPDATE", objectID).
		Scan(&title, &tags, &description, &raw); err != nil {
		return err
	}
	if op == ProposeKind {
		// A statement after the lock, so it sees what committed while it waited.
		stale, err := changedSince(ctx, tx, objectID, s.at)
		if err == nil && stale {
			err = ErrProposalStale
		}
		return err
	}
	f, err := decodeFields(raw)
	if err != nil {
		return err
	}
	now, err := wasValue(op, title, tags, description, f)
	if err != nil {
		return err
	}
	if !sameJSON(s.was, now) {
		return ErrProposalStale
	}
	return nil
}

// asSeen runs a change of objectID in one transaction, after stillAsSeen.
func (db *DB) asSeen(ctx context.Context, objectID, op string, change func(tx pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		if err := stillAsSeen(ctx, tx, objectID, op); err != nil {
			return err
		}
		return change(tx)
	})
}

// sameJSON tells whether two JSON values are the same value, whatever their spacing and the order of their keys.
func sameJSON(a, b []byte) bool {
	var x, y any
	if json.Unmarshal(a, &x) != nil || json.Unmarshal(b, &y) != nil {
		return false
	}
	return reflect.DeepEqual(x, y)
}

// wasChanged tells whether what a proposal remembers of its object (was) is no longer so: then accepting it would set a
// value over one somebody set since without seeing it, and it is stale. A proposal that remembers nothing is not.
func (db *DB) wasChanged(ctx context.Context, o Object, viewer, op string, was []byte) (bool, error) {
	if len(was) == 0 {
		return false, nil
	}
	now, err := db.wasOf(ctx, o, viewer, op)
	if err != nil || now == nil {
		return false, err
	}
	return !sameJSON(was, now), nil
}

// roomForProposals refuses a proposal beyond maxProposals of one person on one object, and any of the working copy of
// the Samba share: every proposal passes here before it is kept.
func roomForProposals(ctx context.Context, q execer, objectID, author string) error {
	if err := noProposalFromShare(ctx); err != nil {
		return err
	}
	var n int
	if err := q.QueryRow(ctx, "SELECT count(*) FROM proposals WHERE object = $1 AND author = $2", objectID, author).Scan(&n); err != nil {
		return err
	}
	if n >= maxProposals {
		return ErrTooMany
	}
	return nil
}

// movePayload, pagePayload: what a move and a new page propose.
type movePayload struct {
	Parent string `json:"parent"`
	After  string `json:"after"`
}

type pagePayload struct {
	Title  string  `json:"title"`
	Kind   string  `json:"kind"`
	Blocks []Block `json:"blocks"`
}

// proposeMove is proposeOr for a move: the agent must be allowed to take the page from where it lies and put it where
// it goes, and publish nothing by it (B-5).
func (db *DB) proposeMove(ctx context.Context, o Object, viewer, parent, after string) error {
	wait, err := proposes(ctx, db.pool, o)
	if err != nil {
		return err
	}
	if !wait {
		// Across the border of a reviewed place the move waits too (T-124), as a proposal of what moves.
		if err := crossesReview(ctx, db.pool, o, parent); !errors.Is(err, ErrReviewed) {
			return err
		}
		return db.crossingMove(ctx, o, viewer, parent, after)
	}
	if parent == "" {
		return ErrPlace
	}
	p, err := db.Object(ctx, parent, viewer)
	if err != nil {
		return err
	}
	need := ActCreate
	if parent == o.Parent {
		need = ActWrite
	} else if err := db.mayDecide(ctx, o, viewer, ActDelete); err != nil {
		return err
	}
	if err := db.mayDecide(ctx, p, viewer, need); err != nil {
		return err
	}
	if IsDivider(p.Kind) || p.Area != o.Area || p.Kind == KindFile {
		return ErrPlace
	}
	if parent != o.Parent {
		if err := db.agentNoWider(ctx, []string{o.ID}, parent, true); err != nil {
			return err
		}
	}
	return db.proposeOr(ctx, o, viewer, ProposeMove, movePayload{Parent: parent, After: after}, false)
}

// crossesReview tells (ErrReviewed) that an agent moves human documentation into a reviewed place, or a folder that
// holds some into or out of one: the move would take it past the review, so it waits as a proposal (crossingMove,
// T-124). The guard of the database refuses the same at commit.
func crossesReview(ctx context.Context, q execer, o Object, parent string) error {
	if !requestAgent(ctx) {
		return nil
	}
	var crosses bool
	err := q.QueryRow(ctx, `SELECT NOT o.reviewed
			AND coalesce(object_reviewed(o.parent), false) IS DISTINCT FROM (nullif($2, '') IS NOT NULL AND object_reviewed(nullif($2, '')))
			AND (reviewed_kind(o.kind, o.page_kind) OR EXISTS (WITH RECURSIVE down AS (
					SELECT id, kind, page_kind, 1 AS depth FROM objects WHERE parent = o.id
					UNION ALL SELECT c.id, c.kind, c.page_kind, down.depth + 1 FROM objects c JOIN down ON c.parent = down.id WHERE down.depth < 1000
				) SELECT 1 FROM down WHERE reviewed_kind(kind, page_kind)))
		FROM objects o WHERE o.id = $1`, o.ID, parent).Scan(&crosses)
	if err != nil || !crosses {
		return err
	}
	return ErrReviewed
}

// refuseHolder refuses an agent to put into the trash, or bring back from it, what holds human documentation in a
// reviewed place: a folder with such pages or files below, or such a page itself (whose trash otherwise waits as a
// proposal, see proposeOr). place is where it lies; the guard of the database refuses the same at commit.
func refuseHolder(ctx context.Context, q execer, id, place string) error {
	if !requestAgent(ctx) || place == "" {
		return nil
	}
	var holds bool
	err := q.QueryRow(ctx, `SELECT object_reviewed($2) AND EXISTS (WITH RECURSIVE down AS (
			SELECT id, kind, page_kind, 1 AS depth FROM objects WHERE id = $1
			UNION ALL SELECT c.id, c.kind, c.page_kind, down.depth + 1 FROM objects c JOIN down ON c.parent = down.id WHERE down.depth < 1000
		) SELECT 1 FROM down WHERE reviewed_kind(kind, page_kind))`, id, place).Scan(&holds)
	if err != nil || !holds {
		return err
	}
	return ErrReviewed
}

// proposePage turns a new page of human documentation an agent makes in a reviewed place into a proposal of the place:
// no object is made, so nothing of it shows in the tree, the search or anywhere else. The agent must be allowed to
// create there.
func (db *DB) proposePage(ctx context.Context, parent Object, viewer, title, kind string, blocks []Block) error {
	if !requestAgent(ctx) || !pagekind.ForPeople(kind) {
		return nil
	}
	in, err := inReviewed(ctx, db.pool, parent.ID)
	if err != nil || !in {
		return err
	}
	if err := db.mayDecide(ctx, parent, viewer, ActCreate); err != nil {
		return err
	}
	title = strings.TrimSpace(title)
	if n := len([]rune(title)); n < 1 || n > 200 {
		return ErrTitle
	}
	if len(blocks) > 2000 {
		return ErrTooMany
	}
	payload, err := json.Marshal(pagePayload{Title: title, Kind: kind, Blocks: blocks})
	if err != nil {
		return err
	}
	var id int64
	err = pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		if err := roomForProposals(ctx, tx, parent.ID, viewer); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, "INSERT INTO proposals (object, op, payload, author, wider) VALUES ($1, 'page', $2, $3, $4) RETURNING id",
			parent.ID, payload, viewer, requestWider(ctx)).Scan(&id); err != nil {
			return err
		}
		return withinStorage(ctx, tx)
	})
	if err != nil {
		return err
	}
	return &Proposed{Object: parent.ID, IDs: []int64{id}}
}

// blockPlan is what an agent proposes for one block: its new text (nil to delete it), its alignment (nil to keep it),
// the block it comes after (nil to keep its place, "" for first). base is the version of the block it was proposed
// against, 0 for a new one. Keep leaves the text as an earlier proposal of the same person has it, or as it stands:
// a block only moved.
type blockPlan struct {
	Block string
	Base  int64
	Body  *string
	Keep  bool
	Align *string
	After *string
}

// headOf returns the latest version of a block of a page, 0 when it has none.
func headOf(ctx context.Context, q execer, pageID, blockID string) (int64, error) {
	var head int64
	err := q.QueryRow(ctx, "SELECT coalesce(max(version), 0) FROM block_versions WHERE page = $1 AND block = $2", pageID, blockID).Scan(&head)
	return head, err
}

// storeBlockPlans keeps the plans of an agent for blocks of a page inside the transaction of its change, each in place
// of what the same person's agents proposed for that block before, and answers *Proposed.
func storeBlockPlans(ctx context.Context, tx pgx.Tx, pageID, viewer string, plans []blockPlan) error {
	if err := roomForProposals(ctx, tx, pageID, viewer); err != nil {
		return err
	}
	out := &Proposed{Object: pageID}
	for _, p := range plans {
		// What the same person's agents proposed for the block before gives way, but for what this one leaves as it is.
		var was struct {
			found        bool
			body         *string
			align, after *string
		}
		err := tx.QueryRow(ctx, "DELETE FROM proposals WHERE object = $1 AND op = 'block' AND block = $2 AND author = $3 RETURNING body, align, after",
			pageID, p.Block, viewer).Scan(&was.body, &was.align, &was.after)
		switch {
		case err == nil:
			was.found = true
		case !errors.Is(err, pgx.ErrNoRows):
			return err
		}
		if p.Keep {
			if was.found && was.body != nil {
				p.Body = was.body
			} else {
				var now string
				if err := tx.QueryRow(ctx, "SELECT body FROM blocks WHERE page = $1 AND id = $2", pageID, p.Block).Scan(&now); err != nil {
					return err
				}
				p.Body = &now
			}
		}
		if was.found && p.Body != nil {
			if p.Align == nil {
				p.Align = was.align
			}
			if p.After == nil {
				p.After = was.after
			}
		}
		var base *int64
		if p.Base > 0 {
			base = &p.Base
		}
		var id int64
		if err := tx.QueryRow(ctx, `INSERT INTO proposals (object, op, block, base, body, align, after, author, wider)
			VALUES ($1, 'block', $2, $3, $4, $5, $6, $7, $8) RETURNING id`, pageID, p.Block, base, p.Body, p.Align, p.After, viewer, requestWider(ctx)).Scan(&id); err != nil {
			return err
		}
		out.IDs = append(out.IDs, id)
	}
	// Proposals count in the storage of the tenant (migration 088).
	if err := withinStorage(ctx, tx); err != nil {
		return err
	}
	return out
}

// newBlockID gives out the next ID of a block of a page, inside the transaction of its change.
func newBlockID(ctx context.Context, tx pgx.Tx, pageID string) (string, error) {
	var next int
	if err := tx.QueryRow(ctx, "UPDATE objects SET next_block = next_block + 1 WHERE id = $1 RETURNING next_block - 1", pageID).Scan(&next); err != nil {
		return "", err
	}
	return "b" + strconv.Itoa(next), nil
}

// changeOrPropose is change for the doors of blocks that have a proposal: where the change of an agent waits, propose
// runs in its place inside the same transaction, with the page locked, and do does not; nothing of the page changes.
// The agent's own right to change the page is checked either way.
func (db *DB) changeOrPropose(ctx context.Context, pageID, viewer string, do, propose func(tx pgx.Tx) error) error {
	o, err := db.page(ctx, pageID, viewer)
	if err != nil {
		return err
	}
	if err := db.mayDecide(ctx, o, viewer, ActWrite); err != nil {
		return err
	}
	var proposed error
	err = db.beginNoticing(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT 1 FROM objects WHERE id = $1 FOR UPDATE", pageID); err != nil {
			return err
		}
		if err := holdSpace(ctx, tx, pageID); err != nil {
			return err
		}
		wait, err := proposesIn(ctx, tx, o)
		if err != nil {
			return err
		}
		if wait {
			err := propose(tx)
			if IsProposed(err) {
				// The proposal is kept: the transaction commits, and the caller hears that it waits.
				proposed = err
				return nil
			}
			return err
		}
		if err := reviewedGuard(ctx, tx, o, ActWrite); err != nil {
			return err
		}
		if err := do(tx); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "UPDATE objects SET changed = now() WHERE id = $1", pageID)
		return err
	})
	if err == nil {
		err = proposed
	}
	return err
}

// proposesIn is proposes inside the transaction of a change, under the lock of the mode, so a switch of the mode waits
// for it or it for the switch.
func proposesIn(ctx context.Context, tx pgx.Tx, o Object) (bool, error) {
	if !requestAgent(ctx) {
		return false, nil
	}
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock_shared($1)", lockReviewed); err != nil {
		return false, err
	}
	return proposes(ctx, tx, o)
}

// proposeWrite keeps what the trial of a write of an agent would change as proposals of its blocks (T-35): a block made
// gets the ID it will have and the block it comes after, a block changed its new text, a block left out its deletion, a
// block put elsewhere among those there the block it comes after now. The write states what the agent wants of the part
// it wrote, so it takes the place of what the same person's agents proposed there before: of every block of the part,
// and of the new blocks that would come after one of them or after the block before the part.
func proposeWrite(ctx context.Context, tx pgx.Tx, pageID, viewer string, part trialPart, out Written) error {
	inPart := map[string]bool{}
	for _, b := range part.current[part.start:part.end] {
		inPart[b.ID] = true
	}
	anchors := map[string]bool{}
	for id := range inPart {
		anchors[id] = true
	}
	if part.start > 0 {
		anchors[part.current[part.start-1].ID] = true
	} else {
		anchors[""] = true
	}
	rows, err := tx.Query(ctx, "SELECT block, coalesce(after, '') FROM proposals WHERE object = $1 AND op = 'block' AND author = $2 AND base IS NULL", pageID, viewer)
	if err != nil {
		return err
	}
	type added struct{ block, after string }
	earlier, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (added, error) {
		var a added
		err := row.Scan(&a.block, &a.after)
		return a, err
	})
	if err != nil {
		return err
	}
	var drop []string
	for grew := true; grew; {
		grew = false
		for _, a := range earlier {
			if anchors[a.after] && !anchors[a.block] {
				anchors[a.block], grew = true, true
				drop = append(drop, a.block)
			}
		}
	}
	for id := range inPart {
		drop = append(drop, id)
	}
	if _, err := tx.Exec(ctx, "DELETE FROM proposals WHERE object = $1 AND op = 'block' AND author = $2 AND block = ANY ($3::text[])", pageID, viewer, drop); err != nil {
		return err
	}

	before := map[string]Block{}
	for _, b := range part.current {
		before[b.ID] = b
	}
	kind := map[string]string{}
	for _, c := range out.Changes {
		kind[c.Block] = c.Kind
	}
	// Where each block there stood among those that stay, and where it stands after the write.
	prevOld := map[string]string{}
	last := ""
	for _, b := range part.current {
		if kind[b.ID] == ChangeDeleted {
			continue
		}
		prevOld[b.ID], last = last, b.ID
	}
	var plans []blockPlan
	lastExisting, lastAny := "", ""
	for _, b := range out.Blocks {
		if kind[b.ID] == ChangeAdded {
			id, err := newBlockID(ctx, tx, pageID)
			if err != nil {
				return err
			}
			body, after := b.Body, lastAny
			plan := blockPlan{Block: id, Body: &body, After: &after}
			if b.Align != "" {
				align := b.Align
				plan.Align = &align
			}
			plans = append(plans, plan)
			lastAny = id
			continue
		}
		was := before[b.ID]
		prev := lastExisting
		lastExisting, lastAny = b.ID, b.ID
		if was.Body == b.Body && was.Align == b.Align && prevOld[b.ID] == prev {
			continue
		}
		head, err := headOf(ctx, tx, pageID, b.ID)
		if err != nil {
			return err
		}
		body := b.Body
		plan := blockPlan{Block: b.ID, Base: head, Body: &body}
		if was.Align != b.Align {
			align := b.Align
			plan.Align = &align
		}
		if prevOld[b.ID] != prev {
			plan.After = &prev
		}
		plans = append(plans, plan)
	}
	for _, c := range out.Changes {
		if c.Kind != ChangeDeleted {
			continue
		}
		head, err := headOf(ctx, tx, pageID, c.Block)
		if err != nil {
			return err
		}
		plans = append(plans, blockPlan{Block: c.Block, Base: head})
	}
	if len(plans) == 0 {
		return nil
	}
	return storeBlockPlans(ctx, tx, pageID, viewer, plans)
}

// Proposal is one change agents proposed and nobody accepted or dropped yet, with what stands there now, for whoever may
// change what it changes.
type Proposal struct {
	ID int64
	// Object is what it changes: a page, or for a new page the place it goes.
	Object string
	Op     string
	// Block, Body, Deleted, New, Align and After are a proposal of a block: its ID, its proposed text, that it takes the
	// block out, that it makes it, its alignment and the block it comes after, where set.
	Block   string
	Body    string
	Deleted bool
	New     bool
	Align   *string
	After   *string
	// Now is the text of the block as readers see it, Version its latest version (0 when it has none), which accepting
	// names, Stale that the block changed since the agent proposed it, or for a kind that the text of the page did.
	Now     string
	Version int64
	Stale   bool
	// Value is what a change of the page proposes (title, tags, kind, description, fields, where it moves, a new page);
	// Current is what it is now, both as words to show.
	Value, Current string
	// Page is the new page a proposal of a page makes.
	Page *NewPage
	// By is whom the agent works for, Author the account; At when it proposed it last; Wider that it read what fewer may
	// read before (T-38).
	By, Author string
	At         time.Time
	Wider      bool
	// Older tells that the proposal, or the version of the block it was made against, is older than the horizon of the
	// viewer (T-67): it shows no text and cannot be accepted by them, as the change of an agent older than it (T-40).
	Older bool
	// File is the file a proposal of a file, a version or an attachment brings (T-124); its bytes are read with
	// ProposalContent.
	File *ProposedFile
	// Blocks are the blocks a move of a section or a restore of what was deleted everywhere takes along, as they stand
	// (T-124).
	Blocks []Block
}

// ProposedFile is the file a proposal brings: its name, size and type, and for an attachment the ID it will have.
type ProposedFile struct {
	Name, ContentType string
	Size              int64
	Attachment        string
}

// changedSince tells whether the text of a page changed after at, for a proposal of its kind (review of T-35).
func changedSince(ctx context.Context, q execer, pageID string, at time.Time) (bool, error) {
	var changed bool
	err := q.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM block_versions WHERE page = $1 AND at > $2)", pageID, at).Scan(&changed)
	return changed, err
}

// ErrProposalOlder is accepting a proposal older than the horizon of the viewer.
var ErrProposalOlder = fmt.Errorf("%w: this proposal is older than what you may read of the page; its owner or whoever manages it decides it", ErrNotAllowed)

// proposalOlder tells whether a proposal made at at, against the version base of its block (0: none), is older than
// the horizon of the viewer on the object.
func (db *DB) proposalOlder(ctx context.Context, objectID, viewer string, at time.Time, base int64) (bool, error) {
	horizon, err := db.Horizon(ctx, objectID, viewer)
	if err != nil || horizon.IsZero() {
		return false, err
	}
	if at.Before(horizon) {
		return true, nil
	}
	return db.olderThanHorizon(ctx, db.pool, objectID, viewer, base)
}

// NewPage is the page a proposal of a page makes.
type NewPage struct {
	Title, Kind string
	Blocks      []Block
}

// Proposals returns the proposals of agents on an object the viewer sees: on a page what changes it, on a place the
// new pages that go there. Only who may change the page sees them (who may create in the place for a new page), as
// they hold text no reader has seen.
func (db *DB) Proposals(ctx context.Context, objectID, viewer string) ([]Proposal, error) {
	// People decide proposals in every mode of a place (T-187).
	ctx = reviewing(ctx)
	o, err := db.Object(ctx, objectID, viewer)
	if err != nil {
		return nil, err
	}
	write, err := db.May(ctx, o.ID, viewer, ActWrite)
	if err != nil {
		return nil, err
	}
	create, err := db.May(ctx, o.ID, viewer, ActCreate)
	if err != nil {
		return nil, err
	}
	if !write && !create {
		return nil, nil
	}
	rows, err := db.pool.Query(ctx, `SELECT p.id, p.op, p.block, p.base IS NULL, p.body, p.body IS NULL, p.align, p.after, p.payload,
			coalesce(b.body, ''), (SELECT coalesce(max(version), 0) FROM block_versions v WHERE v.page = p.object AND v.block = p.block),
			p.author, coalesce(a.name, p.author), p.at, p.wider, coalesce(p.base, 0), p.was, p.size, coalesce(p.name, ''),
			coalesce(p.content_type, '')
		FROM proposals p LEFT JOIN blocks b ON b.page = p.object AND b.id = p.block AND p.op IN ('block', 'blockmove', 'section')
		LEFT JOIN accounts a ON a.id = p.author
		LEFT JOIN blocks after ON after.page = p.object AND after.id = p.after
		WHERE p.object = $1 AND (`+placeOps+` AND $3 OR NOT `+placeOps+` AND $2)
		ORDER BY p.op <> 'block', coalesce(b.position, after.position, 1000000), p.id`, o.ID, write, create)
	if err != nil {
		return nil, err
	}
	type row struct {
		p          Proposal
		body       *string
		payload    []byte
		base       int64
		was        []byte
		size       int64
		name, kind string
	}
	found, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (row, error) {
		var x row
		err := r.Scan(&x.p.ID, &x.p.Op, &x.p.Block, &x.p.New, &x.body, &x.p.Deleted, &x.p.Align, &x.p.After, &x.payload,
			&x.p.Now, &x.p.Version, &x.p.Author, &x.p.By, &x.p.At, &x.p.Wider, &x.base, &x.was, &x.size, &x.name, &x.kind)
		return x, err
	})
	if err != nil {
		return nil, err
	}
	out := make([]Proposal, 0, len(found))
	for _, x := range found {
		p := x.p
		p.Object = o.ID
		if x.body != nil {
			p.Body = *x.body
		}
		at := p.At
		switch p.Op {
		case ProposeBlock:
			p.Stale = !p.New && x.base != p.Version
		case ProposeKind:
			p.Value, p.Current, p.Page = db.describe(ctx, o, viewer, p.Op, x.payload)
			if p.Stale, err = changedSince(ctx, db.pool, o.ID, p.At); err != nil {
				return nil, err
			}
		default:
			show, err := db.describeMore(ctx, o, viewer, x.p.Op, x.p.Block, x.name, x.payload, x.was)
			if err != nil {
				return nil, err
			}
			if show.hidden {
				continue
			}
			p.Value, p.Current, p.Page, p.Blocks, p.Stale = show.value, show.current, show.page, show.blocks, show.stale
			if !show.at.IsZero() && show.at.Before(at) {
				at = show.at
			}
		}
		if p.Op == ProposeFile || p.Op == ProposeVersion || p.Op == ProposeAttach {
			var v filePayload
			_ = json.Unmarshal(x.payload, &v)
			p.File = &ProposedFile{Name: x.name, ContentType: x.kind, Size: x.size, Attachment: v.Attachment}
		}
		if p.Older, err = db.proposalOlder(ctx, o.ID, viewer, at, x.base); err != nil {
			return nil, err
		}
		if p.Older {
			// Nothing from before the horizon: no text, and of a file not even its name or size (T-124).
			p.Body, p.Value, p.Page, p.Blocks, p.Now, p.File = "", "", nil, nil, "", nil
		}
		out = append(out, p)
	}
	return out, nil
}

// shown is what a proposal of the page says in words (describeMore): hidden where the viewer may not learn of it at all,
// at the time of the oldest text it brings back, where that is older than the proposal.
type shown struct {
	value, current string
	page           *NewPage
	blocks         []Block
	stale, hidden  bool
	at             time.Time
}

// describeMore is describe for every op that is not a block or a kind, with whether it is stale: what it remembers of
// its object changed since (T-124), or for an op with a check of its own, that.
func (db *DB) describeMore(ctx context.Context, o Object, viewer, op, item, name string, payload, was []byte) (shown, error) {
	var s shown
	s.value, s.current, s.page = db.describe(ctx, o, viewer, op, payload)
	var err error
	switch op {
	case ProposeFile, ProposeVersion, ProposeAttach, ProposeNotes:
		s, err = db.describeFile(ctx, o, op, name, payload, was, s)
	case ProposeBlockMove, ProposeSection, ProposeRestore, ProposeRemoved:
		s, err = db.describeMoved(ctx, o, viewer, op, item, payload, was, s)
	default:
		s.stale, err = db.wasChanged(ctx, o, viewer, op, was)
	}
	return s, err
}

// describe says in words what a proposal of the page proposes and what it is now.
func (db *DB) describe(ctx context.Context, o Object, viewer, op string, payload []byte) (value, current string, page *NewPage) {
	switch op {
	case ProposeTitle, ProposeKind, ProposeDescription:
		_ = json.Unmarshal(payload, &value)
		current = map[string]string{ProposeTitle: o.Title, ProposeKind: o.PageKind, ProposeDescription: o.Description}[op]
	case ProposeTags:
		var tags []string
		_ = json.Unmarshal(payload, &tags)
		value, current = strings.Join(tags, ", "), strings.Join(o.Tags, ", ")
	case ProposeTerms:
		var terms []string
		_ = json.Unmarshal(payload, &terms)
		value = strings.Join(terms, ", ")
		if f, err := db.PageFields(ctx, o.ID, viewer); err == nil {
			current = strings.Join(f.SearchTerms, ", ")
		}
	case ProposeFields:
		value = string(payload)
		if f, err := db.PageFields(ctx, o.ID, viewer); err == nil {
			if raw, err := json.Marshal(f); err == nil {
				current = string(raw)
			}
		}
	case ProposeMove:
		var m movePayload
		_ = json.Unmarshal(payload, &m)
		value = db.placeTitle(ctx, m.Parent, viewer)
		current = db.placeTitle(ctx, o.Parent, viewer)
	case ProposePage:
		var p pagePayload
		_ = json.Unmarshal(payload, &p)
		value = p.Title
		page = &NewPage{Title: p.Title, Kind: p.Kind, Blocks: p.Blocks}
	}
	return value, current, page
}

// placeTitle names a place the viewer sees by its title, and one they do not see by nothing.
func (db *DB) placeTitle(ctx context.Context, objectID, viewer string) string {
	if objectID == "" {
		return ""
	}
	p, err := db.Object(ctx, objectID, viewer)
	if err != nil {
		return ""
	}
	return p.Title
}

// proposalRow is a proposal as it is kept.
type proposalRow struct {
	id                 int64
	object, op, block  string
	base               *int64
	body, align, after *string
	payload            []byte
	author, authorName string
	wider              bool
	at                 time.Time
	// was, blob, size, name and contentType: what it remembers of its object, and the file it brings (T-124).
	was                     []byte
	blob, name, contentType string
	size                    int64
}

func (db *DB) proposal(ctx context.Context, q execer, id int64, lock bool) (proposalRow, error) {
	var p proposalRow
	sql := `SELECT p.id, p.object, p.op, p.block, p.base, p.body, p.align, p.after, p.payload, p.author, coalesce(a.name, p.author), p.wider, p.at,
			p.was, coalesce(p.blob, ''), coalesce(p.name, ''), coalesce(p.content_type, ''), p.size
		FROM proposals p LEFT JOIN accounts a ON a.id = p.author WHERE p.id = $1`
	if lock {
		sql += " FOR UPDATE OF p"
	}
	err := q.QueryRow(ctx, sql, id).Scan(&p.id, &p.object, &p.op, &p.block, &p.base, &p.body, &p.align, &p.after, &p.payload, &p.author, &p.authorName, &p.wider, &p.at,
		&p.was, &p.blob, &p.name, &p.contentType, &p.size)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, ErrProposalStale
	}
	return p, err
}

// mayReview checks that the viewer may accept or drop a proposal: a person in the browser (never an agent, a key or an
// app password, B-8) who sees what it changes and may change it, or create in the place of a new page.
func (db *DB) mayReview(ctx context.Context, id int64, viewer string) (proposalRow, Object, error) {
	if err := browserSession(ctx, viewer); err != nil {
		return proposalRow{}, Object{}, err
	}
	ctx = reviewing(ctx)
	p, err := db.proposal(ctx, db.pool, id, false)
	if err != nil {
		return p, Object{}, err
	}
	o, err := db.Object(ctx, p.object, viewer)
	if err != nil {
		return p, Object{}, err
	}
	return p, o, db.mayDo(ctx, o, viewer, proposalNeed(p.op))
}

// DropProposal drops a proposal ("Take back"): nothing of it reaches the page.
func (db *DB) DropProposal(ctx context.Context, id int64, viewer string) (string, error) {
	p, _, err := db.mayReview(ctx, id, viewer)
	if err != nil {
		return "", err
	}
	tag, err := db.pool.Exec(ctx, "DELETE FROM proposals WHERE id = $1", id)
	if err == nil && tag.RowsAffected() == 0 {
		err = ErrProposalStale
	}
	return p.object, err
}

// AcceptProposal accepts a proposal ("Checked"): the change is made as the viewer's own, with the viewer's rights, and
// the proposal goes in the same step. version is the latest version of the block the viewer saw (0 for none), so a
// block changed since is never accepted blind; ways settle the uses of what it takes away (ADR-22). The block is marked
// checked by the viewer. It answers the object it changed, or the page it made.
func (db *DB) AcceptProposal(ctx context.Context, id int64, viewer string, version int64, ways map[string]Way) (string, error) {
	a, err := db.Accept(ctx, id, viewer, version, ways)
	return a.Object, err
}

// Accepted is what accepting a proposal made: the object it changed or made, and for a file, a version or an attachment
// what came of it, so the caller reads its text for the search as it does after an upload (T-124).
type Accepted struct {
	Object            string
	File              *Finished
	Blob, ContentType string
}

// Accept is AcceptProposal, with what it made.
func (db *DB) Accept(ctx context.Context, id int64, viewer string, version int64, ways map[string]Way) (Accepted, error) {
	// Accepting is checking: people do it in every mode of a place, and the doors it replays through let the person's
	// write through where only agents write (T-187), nowhere else.
	if err := browserSession(ctx, viewer); err != nil {
		return Accepted{}, err
	}
	ctx = reviewing(ctx)
	p, o, err := db.mayReview(ctx, id, viewer)
	if err != nil {
		return Accepted{}, err
	}
	// What the viewer may not read they may not accept either: it would bring in a text from before their horizon.
	base := int64(0)
	if p.base != nil {
		base = *p.base
	}
	if older, err := db.proposalOlder(ctx, o.ID, viewer, p.at, base); err != nil || older {
		if err == nil {
			err = ErrProposalOlder
		}
		return Accepted{}, err
	}
	switch p.op {
	case ProposeBlock:
		return Accepted{Object: o.ID}, db.acceptBlock(ctx, p, o, viewer, version, ways)
	case ProposeKind:
		// A kind makes the whole text human documentation (or takes it out): only the text as it stood when it was
		// proposed.
		if stale, err := changedSince(ctx, db.pool, o.ID, p.at); err != nil || stale {
			if err == nil {
				err = ErrProposalStale
			}
			return Accepted{}, err
		}
	default:
		// What it changes must still be what the agent saw (T-124), and what it brings back no older than the horizon.
		show, err := db.describeMore(ctx, o, viewer, p.op, p.block, p.name, p.payload, p.was)
		switch {
		case err != nil:
			return Accepted{}, err
		case show.hidden || show.stale:
			return Accepted{}, ErrProposalStale
		case !show.at.IsZero():
			if older, err := db.proposalOlder(ctx, o.ID, viewer, show.at, 0); err != nil || older {
				if err == nil {
					err = ErrProposalOlder
				}
				return Accepted{}, err
			}
		}
	}
	// A file, a version or an attachment is made in one transaction with the end of its proposal, so its bytes are never
	// without a reference the cleaning of the store keeps.
	if p.op == ProposeFile || p.op == ProposeVersion || p.op == ProposeAttach {
		return db.acceptFile(ctx, p, o, viewer)
	}
	// The change runs through the normal doors, each in a transaction of its own, so the proposal is taken first: once,
	// and never left standing after its change was made (review of T-35). If the change fails it is put back as it was,
	// every column of it.
	var kept []byte
	err = pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		if _, err := db.proposal(ctx, tx, id, true); err != nil {
			return err
		}
		return tx.QueryRow(ctx, "DELETE FROM proposals p WHERE id = $1 RETURNING to_jsonb(p)", id).Scan(&kept)
	})
	if err != nil {
		return Accepted{}, err
	}
	made := o.ID
	if err := db.applyProposal(ctx, p, o, viewer, ways, &made); err != nil {
		// Put back even where the request was broken off: the change failed with it, and the proposal must not be lost
		// with nothing made (N11 of review round 8). The context of the request ends with it, so this runs without its
		// cancellation, within a bound of its own.
		back, cancel := context.WithTimeout(context.WithoutCancel(ctx), putBackTime)
		defer cancel()
		if _, failed := db.pool.Exec(back, `INSERT INTO proposals OVERRIDING SYSTEM VALUE
			SELECT * FROM jsonb_populate_record(NULL::proposals, $1)`, kept); failed != nil {
			return Accepted{}, errors.Join(err, failed)
		}
		return Accepted{}, err
	}
	// The change is made: its window ends, also where the request was broken off just now.
	end, cancel := context.WithTimeout(context.WithoutCancel(ctx), putBackTime)
	defer cancel()
	return Accepted{Object: made}, pgx.BeginFunc(end, db.pool, func(tx pgx.Tx) error { return endWindow(end, tx, p, viewer) })
}

// putBackTime bounds putting a proposal back, or ending its window, once the request that accepted it ended.
const putBackTime = 30 * time.Second

// applyProposal makes a change of the page that a proposal holds, as the viewer.
func (db *DB) applyProposal(ctx context.Context, p proposalRow, o Object, viewer string, ways map[string]Way, made *string) error {
	// The door checks again what the proposal remembers, in its own transaction (stillAsSeen).
	ctx = withSeen(ctx, p, o)
	var err error
	switch p.op {
	case ProposeTitle:
		var v string
		if err = json.Unmarshal(p.payload, &v); err == nil {
			_, err = db.Rename(ctx, o.ID, viewer, v)
		}
	case ProposeTags:
		var v []string
		if err = json.Unmarshal(p.payload, &v); err == nil {
			_, err = db.SetTags(ctx, o.ID, viewer, v)
		}
	case ProposeKind:
		var v string
		if err = json.Unmarshal(p.payload, &v); err == nil {
			_, err = db.SetPageKind(ctx, o.ID, viewer, v)
		}
	case ProposeDescription:
		var v string
		if err = json.Unmarshal(p.payload, &v); err == nil {
			_, err = db.SetDescription(ctx, o.ID, viewer, v)
		}
	case ProposeFields:
		var v Fields
		if err = json.Unmarshal(p.payload, &v); err == nil {
			_, err = db.SetPageFields(ctx, o.ID, viewer, v)
		}
	case ProposeMove:
		var v movePayload
		if err = json.Unmarshal(p.payload, &v); err != nil {
			return err
		}
		// From where the agent saw it (T-124): moved meanwhile by someone, it stays, and the proposal is stale; moved
		// into a reviewed place, also when anything of it changed since. A proposal from before T-124 saw nothing.
		if len(p.was) == 0 {
			_, err = db.Move(ctx, o.ID, viewer, v.Parent, v.After)
			break
		}
		w, ok := movedFrom(p.was)
		if !ok {
			err = ErrProposalStale
			break
		}
		if _, err = db.move(ctx, o.ID, viewer, &moveSeen{parent: w.Parent, tree: w.Tree}, v.Parent, v.After); errors.Is(err, ErrMovedElsewhere) {
			err = ErrProposalStale
		}
	case ProposeTrash:
		err = db.Delete(ctx, o.ID, viewer)
	case ProposePage:
		var v pagePayload
		if err = json.Unmarshal(p.payload, &v); err != nil {
			return err
		}
		user, ok := account.From(ctx)
		if !ok || user.ID != viewer {
			return ErrSession
		}
		var page Object
		if page, _, err = db.CreatePageWithBlocks(ctx, user, v.Title, o.ID, v.Kind, v.Blocks); err != nil {
			return err
		}
		*made = page.ID
		_, err = db.pool.Exec(ctx, `UPDATE blocks SET checked_by = $2, checked_name = coalesce((SELECT name FROM accounts WHERE id = $2), $2),
			checked_at = now() WHERE page = $1`, page.ID, viewer)
	case ProposeTerms:
		var v []string
		if err = json.Unmarshal(p.payload, &v); err == nil {
			_, err = db.SetSearchTerms(ctx, o.ID, viewer, v)
		}
	case ProposeNotes:
		err = db.applyNotes(ctx, p, o, viewer)
	case ProposeBlockMove, ProposeSection, ProposeRestore, ProposeRemoved:
		err = db.applyMoved(ctx, p, o, viewer, ways, made)
	default:
		err = ErrNotFound
	}
	return err
}

// endWindow ends the window of the reads of the viewer's agents when the viewer accepts what their own agent wrote after
// reading what fewer may read, as a check does (B-7, B-8).
func endWindow(ctx context.Context, tx pgx.Tx, p proposalRow, viewer string) error {
	if !p.wider || p.author != viewer {
		return nil
	}
	_, err := tx.Exec(ctx, "DELETE FROM agent_reads WHERE account = $1", viewer)
	return err
}

// acceptBlock makes the change of a block a proposal holds, as the viewer, in one transaction with the page locked.
func (db *DB) acceptBlock(ctx context.Context, p proposalRow, o Object, viewer string, version int64, ways map[string]Way) error {
	if !HasBlocks(o.Kind) {
		return ErrNotFound
	}
	if p.body != nil {
		if err := checkBody(*p.body); err != nil {
			return err
		}
		if err := refuse(p.block, *p.body); err != nil {
			return err
		}
	}
	origin := "proposal of " + p.authorName + " by an agent, accepted"
	return db.beginNoticing(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT 1 FROM objects WHERE id = $1 FOR UPDATE", o.ID); err != nil {
			return err
		}
		if err := holdSpace(ctx, tx, o.ID); err != nil {
			return err
		}
		if _, err := db.proposal(ctx, tx, p.id, true); err != nil {
			return err
		}
		head, err := headOf(ctx, tx, o.ID, p.block)
		if err != nil {
			return err
		}
		if head != version {
			return ErrProposalStale
		}
		var now *string
		if err := tx.QueryRow(ctx, "SELECT body FROM blocks WHERE page = $1 AND id = $2", o.ID, p.block).Scan(&now); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		switch {
		case p.body == nil:
			if now == nil {
				return ErrProposalStale
			}
			if err := db.deleteBlock(ctx, tx, o.ID, p.block, viewer, ways); err != nil {
				return err
			}
		case p.base == nil:
			if now != nil || head != 0 {
				return ErrProposalStale
			}
			after := ""
			if p.after != nil {
				after = *p.after
			}
			if err := insertAt(ctx, tx, o.ID, p.block, after, *p.body, viewer, origin); err != nil {
				return err
			}
		default:
			if now == nil {
				return ErrProposalStale
			}
			if *now != *p.body {
				if err := db.editBlock(ctx, tx, o.ID, p.block, viewer, *p.body, ways, origin); err != nil {
					return err
				}
			}
			if p.after != nil {
				if err := placeAfter(ctx, tx, o.ID, p.block, *p.after); err != nil {
					return err
				}
			}
		}
		if p.body != nil {
			if p.align != nil {
				if _, err := tx.Exec(ctx, "UPDATE blocks SET align = nullif($3, '') WHERE page = $1 AND id = $2", o.ID, p.block, *p.align); err != nil {
					return err
				}
			}
			if _, err := tx.Exec(ctx, `UPDATE blocks SET checked_by = $3, checked_name = coalesce((SELECT name FROM accounts WHERE id = $3), $3),
				checked_at = now() WHERE page = $1 AND id = $2`, o.ID, p.block, viewer); err != nil {
				return err
			}
		}
		if err := endWindow(ctx, tx, p, viewer); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "DELETE FROM proposals WHERE id = $1", p.id); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "UPDATE objects SET changed = now() WHERE id = $1", o.ID)
		return err
	})
}

// insertAt puts a new block with its ID after the block named by after, first when after is empty, at the end when that
// block is gone, and keeps its first version.
func insertAt(ctx context.Context, tx pgx.Tx, pageID, blockID, after, body, viewer, origin string) error {
	if err := roomForBytes(ctx, tx, int64(len(body))); err != nil {
		return err
	}
	var position int
	if err := tx.QueryRow(ctx, `SELECT CASE WHEN $2 = '' THEN 0 ELSE coalesce(
			(SELECT position + 1 FROM blocks WHERE page = $1 AND id = $2),
			(SELECT max(position) + 1 FROM blocks WHERE page = $1), 0) END`, pageID, after).Scan(&position); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "UPDATE blocks SET position = position + 1 WHERE page = $1 AND position >= $2", pageID, position); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "INSERT INTO blocks (page, id, position, body) VALUES ($1, $2, $3, $4)", pageID, blockID, position, body); err != nil {
		return err
	}
	if err := syncRefs(ctx, tx, pageID, blockID, body); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "INSERT INTO block_versions (page, block, body, author, origin) VALUES ($1, $2, $3, $4, $5)", pageID, blockID, body, viewer, origin); err != nil {
		return err
	}
	if err := mentionBlock(ctx, tx, pageID, blockID, viewer, "", body); err != nil {
		return err
	}
	return noteChange(ctx, tx, pageID, blockID, [2]string{})
}

// placeAfter puts a block after another of its page, first when after is empty; a block that is gone leaves it where it
// is.
func placeAfter(ctx context.Context, tx pgx.Tx, pageID, blockID, after string) error {
	rows, err := tx.Query(ctx, "SELECT id FROM blocks WHERE page = $1 ORDER BY position, id", pageID)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	from := slices.Index(ids, blockID)
	if from < 0 || (after != "" && !slices.Contains(ids, after)) || after == blockID {
		return nil
	}
	ids = slices.Delete(ids, from, from+1)
	to := 0
	if after != "" {
		to = slices.Index(ids, after) + 1
	}
	ids = slices.Insert(ids, to, blockID)
	_, err = tx.Exec(ctx, "UPDATE blocks b SET position = o.n - 1 FROM unnest($2::text[]) WITH ORDINALITY o(id, n) WHERE b.page = $1 AND b.id = o.id", pageID, ids)
	return err
}

// noProposalFromShare refuses a proposal of a change that comes over SMB (FromShare): in a reviewed place the share
// refuses what a service account changes and puts it back on disk, it proposes nothing (T-125), whichever door of a
// proposal the change reaches (a move across the border since T-124).
func noProposalFromShare(ctx context.Context) error {
	if ctx.Value(fromShareKey{}) != nil {
		return ErrReviewed
	}
	return nil
}
