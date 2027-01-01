// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

// An upload of a new file that meets a file of its name becomes a new version of that one, which is only known under the
// lock of the folder, inside the transaction. What is asked there asks through the transaction (B-80): a look through the
// pool would wait for a connection while the transaction holds locks, and enough uploads at once held them all.

// uploadChecks is what finishing an upload asks about the file of its name.
type uploadChecks struct {
	// named is the file of that name the share was asked about before the transaction, openErr its answer.
	named   string
	openErr error
	// refused is a refusal to log once the transaction is over.
	refused *refusal
}

// askShare asks the share whether the file of the upload's name is open, before the transaction: the share reads the
// database through the pool on its own.
func (db *DB) askShare(ctx context.Context, parent, name string) (uploadChecks, error) {
	var c uploadChecks
	if db.guard == nil {
		return c, nil
	}
	existing, err := fileNamed(ctx, db.pool, parent, name)
	if errors.Is(err, pgx.ErrNoRows) {
		return c, nil
	}
	if err != nil || existing.Kind != KindFile {
		return c, err
	}
	c.named, c.openErr = existing.ID, db.guardFile(ctx, existing)
	return c, nil
}

// fileNamed is what lies in parent under a name, a file before anything else.
func fileNamed(ctx context.Context, q execer, parent, name string) (Object, error) {
	return scan(q.QueryRow(ctx, `SELECT `+columns+` FROM objects o WHERE parent = $1 AND lower(title) = lower($2) AND `+alive+`
		ORDER BY kind = 'file' DESC LIMIT 1`, parent, name))
}

// errNotAsked ends a finishing that met a file the share was not asked about: it came between the question and the lock,
// and the finishing goes again (finishUpload).
var errNotAsked = errors.New("the share was not asked about this file")

// asked refuses, with errNotAsked, a file the share was not asked about.
func (db *DB) asked(ctx context.Context, c *uploadChecks, existing Object) error {
	if db.guarded(ctx, existing) && existing.ID != c.named {
		return errNotAsked
	}
	return nil
}

// openInShare is guardFile for the file of the upload's name, by the answer askShare got.
func (db *DB) openInShare(ctx context.Context, c *uploadChecks, existing Object) error {
	if err := db.asked(ctx, c, existing); err != nil || !db.guarded(ctx, existing) {
		return err
	}
	return c.openErr
}
