// SPDX-License-Identifier: MIT

package db

import "context"

// Proposals of what moves and comes back in reviewed places (T-124): moves of blocks and sections between pages,
// restores from the trash and of blocks deleted everywhere. Their doors still refuse an agent there; the ops are known so
// that the inbox, the backup and the CHECK of migration 123 already name them.

// describeMoved says what a proposal of a move of blocks or a restore brings; none is kept yet, so none is shown.
func (db *DB) describeMoved(_ context.Context, _ Object, _, _, _ string, _, _ []byte, s shown) (shown, error) {
	s.hidden = true
	return s, nil
}

// applyMoved makes the move or the restore a proposal holds; none is kept yet.
func (db *DB) applyMoved(_ context.Context, _ proposalRow, _ Object, _ string, _ map[string]Way, _ *string) error {
	return ErrNotFound
}
