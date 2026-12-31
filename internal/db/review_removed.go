// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Ollornog/UnderDoc/internal/pagekind"
)

// What was deleted everywhere comes back with the hint of AI it had (T-170, ADR-33): text of an agent that nobody
// checked stays so when it is restored or a copy of it is kept. migration 153 keeps the hints with what was removed.

// removedHint is the open change of agents a block had when it was deleted everywhere.
type removedHint struct {
	// Base is the version before the change, nil when an agent made the block.
	Base   *int64    `json:"base"`
	Wider  bool      `json:"wider"`
	At     time.Time `json:"at"`
	Author string    `json:"author"`
}

// openHints is the SQL value of the open hints of the blocks $2 of page $1, by block ID.
const openHints = `coalesce((SELECT jsonb_object_agg(c.block, jsonb_build_object('base', c.base, 'wider', c.wider, 'at', c.at,
		'author', coalesce(nullif(c.author, ''), v.author)))
	FROM ai_changes c JOIN block_versions v ON v.version = c.head WHERE c.page = $1 AND c.block = ANY($2)), '{}'::jsonb)`

// oneHint puts the hints of several blocks into one, for the block that takes the content of all of them: the newest,
// marked as written after reading narrower content when any was.
func oneHint(hints map[string]removedHint) (removedHint, bool) {
	var one removedHint
	for _, h := range hints {
		wider := one.Wider || h.Wider
		if h.At.After(one.At) {
			one = h
		}
		one.Wider = wider
	}
	return one, len(hints) > 0
}

// reopenHint opens the hint again on the block that was just written with the content that had it, keeping for whom the
// agent worked, when, and the mark. own tells that the block itself came back whole: its text before is then what it was
// before the change of the agent, so taking back keeps what people wrote. Else the text before is what the block held
// before it took the content, nothing where it is new. As noteChange, it shows on human documentation, elsewhere only
// with the mark.
func reopenHint(ctx context.Context, tx pgx.Tx, pageID, blockID string, h removedHint, own bool) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO ai_changes (page, block, base, head, wider, at, author)
		SELECT $1, $2, CASE WHEN $7 THEN $8::bigint ELSE
				(SELECT CASE WHEN b.body IS NOT NULL THEN b.version END FROM block_versions b
				WHERE b.page = $1 AND b.block = $2 AND b.version < h.v ORDER BY b.version DESC LIMIT 1) END, h.v, $3, $4, $5
		FROM (SELECT max(version) AS v FROM block_versions WHERE page = $1 AND block = $2) h
		WHERE h.v IS NOT NULL AND ($3 OR EXISTS (SELECT 1 FROM objects WHERE id = $1 AND kind = 'page' AND page_kind = ANY($6)))
		ON CONFLICT (tenant, page, block) DO UPDATE SET head = EXCLUDED.head, wider = ai_changes.wider OR EXCLUDED.wider,
			author = CASE WHEN ai_changes.author = '' THEN EXCLUDED.author ELSE ai_changes.author END`,
		pageID, blockID, h.Wider, h.At, h.Author, pagekind.PeopleKinds, own, h.Base)
	return err
}
