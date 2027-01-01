// SPDX-License-Identifier: MIT

package db

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// The tree of the workspace (B-44) is read a level at a time: what lies in all objects of one level in one query, then
// the roles of every object and the names of their owners in one query each, so its cost does not grow with the number
// of objects. Each query decides with the same check as the one it stands for (Children, Role, AccountName, MayArchive);
// the roles come from object_roles, which a test holds to object_role (T-211).

// ChildrenOf returns what lies directly inside each of parents that the viewer may see, by parent, each in its order:
// Children for many parents at once. A parent the viewer may not see is for the caller to leave out.
func (db *DB) ChildrenOf(ctx context.Context, parents []string, viewer string) (map[string][]Object, error) {
	out := map[string][]Object{}
	if len(parents) == 0 {
		return out, nil
	}
	children, err := db.list(ctx, `SELECT `+columns+` FROM objects o WHERE parent = ANY ($2::text[]) AND `+alive+` AND `+visible+`
		ORDER BY position, created`, viewer, parents)
	for _, c := range children {
		out[c.Parent] = append(out[c.Parent], c)
	}
	return out, err
}

// Roles returns the role of ADR-29 the viewer holds on each of objectIDs, as Role does; RoleNone where it sees nothing.
// The database works them all out in one pass (object_roles, T-211), not object by object: the account's groups once,
// every way up at once.
func (db *DB) Roles(ctx context.Context, objectIDs []string, viewer string) (map[string]string, error) {
	out := map[string]string{}
	if len(objectIDs) == 0 {
		return out, nil
	}
	rows, err := db.pool.Query(ctx, "SELECT object, role FROM object_roles($1, $2)", viewer, objectIDs)
	if err != nil {
		return out, err
	}
	var objectID string
	var rank int
	_, err = pgx.ForEachRow(rows, []any{&objectID, &rank}, func() error {
		out[objectID] = roleOf(rank)
		return nil
	})
	return out, err
}

// AccountNames returns the display names of accounts by their ID; an unknown account is missing, so the caller shows
// its ID, as AccountName does.
func (db *DB) AccountNames(ctx context.Context, accountIDs []string) (map[string]string, error) {
	out := map[string]string{}
	if len(accountIDs) == 0 {
		return out, nil
	}
	rows, err := db.pool.Query(ctx, "SELECT id, name FROM accounts WHERE id = ANY ($1::text[])", accountIDs)
	if err != nil {
		return out, err
	}
	var accountID, name string
	_, err = pgx.ForEachRow(rows, []any{&accountID, &name}, func() error {
		out[accountID] = name
		return nil
	})
	return out, err
}

// MayArchiveSpaces tells for each of objectIDs whether the actor of the request may archive or restore it, as
// MayArchive does for one (the rule of forArchive): a person in a browser session, never an agent; a space that is a
// collection at the top, not private and no fixed root of Files; its owner or an administrator, who finds every space
// that is not private. Only the IDs it may are in the answer.
func (db *DB) MayArchiveSpaces(ctx context.Context, objectIDs []string, actor Actor) (map[string]bool, error) {
	out := map[string]bool{}
	if len(objectIDs) == 0 || browserSession(ctx, actor.ID) != nil {
		return out, nil
	}
	rows, err := db.pool.Query(ctx, `SELECT o.id FROM objects o WHERE o.id = ANY ($2::text[]) AND `+alive+`
		AND (`+visible+` OR $3 AND NOT o.private)
		AND o.parent IS NULL AND o.kind = 'collection' AND NOT o.private AND (o.owner = $1 OR $3)
		AND NOT EXISTS (SELECT 1 FROM file_roots f WHERE f.object = o.id AND f.role IN ('tenant', 'user'))`, actor.ID, objectIDs, actor.Admin)
	if err != nil {
		return out, err
	}
	var objectID string
	_, err = pgx.ForEachRow(rows, []any{&objectID}, func() error {
		out[objectID] = true
		return nil
	})
	return out, err
}
