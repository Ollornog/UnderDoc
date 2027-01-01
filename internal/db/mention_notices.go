// SPDX-License-Identifier: MIT

package db

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// Notices that one person's writing sends to another (M-16, docs/page-kinds.md#replies). Whoever is told must be able to
// read the object at that moment; the inbox asks again each time it shows a notice (noticeSeen). A notice holds no title
// and no text.

// peopleWhoRead returns those of the accounts that may read the object, each judged as the person at work, not as the
// request that writes: an agent's write must not judge its reader as an agent, so object_may, which asks request_agent,
// is not used. Locked accounts and service accounts read no inbox and are left out.
func peopleWhoRead(ctx context.Context, tx pgx.Tx, objectID string, accounts []string) ([]string, error) {
	rows, err := tx.Query(ctx, `SELECT a.id FROM accounts a WHERE a.id = ANY($2::text[]) AND a.locked IS NULL AND NOT a.service
		AND (object_decide($1, a.id, 'read', false, true)).allowed ORDER BY a.id`, objectID, nonNil(accounts))
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// tellReply tells everyone who wrote in the thread root about its new reply: the author of the first comment and those
// who answered before. A person is not told of their own reply; what an agent wrote for a person is not their own, so
// its person is told too.
func tellReply(ctx context.Context, tx pgx.Tx, page, block string, root, reply int64, by string) error {
	agent := requestAgent(ctx)
	rows, err := tx.Query(ctx, `SELECT DISTINCT author FROM comments
		WHERE (id = $1 OR parent = $1) AND id <> $2 AND ($3 OR author <> $4)`, root, reply, agent, by)
	if err != nil {
		return err
	}
	writers, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	readers, err := peopleWhoRead(ctx, tx, page, writers)
	if err != nil || len(readers) == 0 {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO notices (account, kind, page, block, by, comment, agent)
		SELECT unnest($1::text[]), 'reply', $2, $3, $4, $5, $6`, readers, page, block, by, reply, agent)
	return err
}
