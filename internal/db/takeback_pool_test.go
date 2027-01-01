// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/account"
)

// TestManyTakeBacksAtOnceOnASmallPool (B-81): how far back a person sees is asked in the transaction of the taking
// back, not through the pool while it holds locks.
func TestManyTakeBacksAtOnceOnASmallPool(t *testing.T) {
	var space string
	atOnce(t, "take back", func(t *testing.T, db *DB, ctx context.Context, i int) func(context.Context, *DB) error {
		t.Helper()
		if i == 0 {
			c, err := db.CreateCollection(ctx, anna, "Team", "")
			if err != nil {
				t.Fatal(err)
			}
			space = c.ID
		}
		page, block := pageWithBlock(t, db, ctx, space, i)
		if _, err := db.EditBlock(asAgent(anna), page, block, anna.ID, "changed by an agent"); err != nil {
			t.Fatal(err)
		}
		changes, err := db.AIChanges(asPerson(anna), page, anna.ID)
		if err != nil || len(changes) != 1 {
			t.Fatalf("changes: %+v %v", changes, err)
		}
		return func(ctx context.Context, db *DB) error {
			user := anna
			user.AuthKind = account.AuthSession
			return db.TakeBack(account.With(ctx, user), page, block, anna.ID, changes[0].Head, nil)
		}
	})
}
