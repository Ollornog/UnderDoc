// SPDX-License-Identifier: MIT

package db

import (
	"testing"
	"time"

	"github.com/Ollornog/UnderDoc/internal/account"
)

// A sign-in never waits for a change of rights (T-48), also not for one that makes its account a reader (review of
// T-85): signInReads read the account FOR UPDATE, which conflicts with the FOR KEY SHARE every insert of a row naming
// the account takes (read_since, group_members, blocks, ...), so the sign-in of a reader of a large change waited for
// the whole change, holding a connection of the pool. Here: an entry for the whole tenant, held at its commit after it
// wrote the account's row of read_since, and a sign-in of the same account (no new groups) beside it.
func TestASignInDoesNotWaitForAChangeOfRightsThatMakesItAReader(t *testing.T) {
	db, ctx, owner, _ := t85Setup(t)
	u := account.User{RemoteID: "8591", Login: "rita", Name: "Rita", Kind: account.KindPerson, AuthKind: account.AuthSession}
	a, err := db.BindGate(ctx, u)
	if err != nil {
		t.Fatal(err)
	}
	space, err := db.CreateCollection(ctx, anna, "Space rita", "")
	if err != nil {
		t.Fatal(err)
	}
	release := pausedRights(t, db, ctx, owner, func() error { return db.SetGrant(ctx, space.ID, admin, ToTenant, "", RoleRead) })
	defer func() {
		if err := release(); err != nil {
			t.Error(err)
		}
	}()
	// pausedRights holds the change at its commit, after it wrote her row of read_since (FOR KEY SHARE on her account).
	done := make(chan error, 1)
	go func() { _, err := db.BindGate(ctx, u); done <- err }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatalf("the sign-in of %s waited for the change of rights that reads her (FOR UPDATE on accounts)", a.Login)
	}
}
