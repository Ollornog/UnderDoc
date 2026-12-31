// SPDX-License-Identifier: MIT

package db

import (
	"strings"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/account"
)

// TestReviewAnIDOfDigitsStaysInADetailUnderAPseudonym: the gate gives IDs of digits (1007). maskOthers masked such an ID
// only at a place of idPlaces; the lock of a person instead of a lock writes the ID of who did it behind "groups of "
// (accounts.go), which was none, so the auditor read the ID of the actor beside their pseudonym (review of wave 1, B-29).
// An entry under a pseudonym names its actor by no identifier, wherever it stands.
func TestReviewAnIDOfDigitsStaysInADetailUnderAPseudonym(t *testing.T) {
	db, ctx := setup(t)
	auditor := Actor{ID: carl.ID, Auditor: true}
	zed := account.User{ID: "1077", Login: "zed", Name: "Zed", RemoteID: "g-77"}
	if err := db.SeeAccount(ctx, zed); err != nil {
		t.Fatal(err)
	}
	if err := db.Log(ctx, zed.ID, LogMember, "", bob.ID+" taken out of 2 of the groups of "+zed.ID+" instead of a lock; on behalf of g-77"); err != nil {
		t.Fatal(err)
	}
	e := entryOf(t, db, ctx, auditor, "someone taken out of")
	if e.Pseudonym == "" || strings.Contains(e.Detail, zed.ID) {
		t.Errorf("the entry of zed under %q names zed: %q", e.Pseudonym, e.Detail)
	}
	// Anywhere in the detail, not only where an identifier stands, and by each of its identifiers.
	for _, detail := range []string{"made 1077 of them", "kept by zed", "a note of Zed (1077)"} {
		if err := db.Log(ctx, zed.ID, LogGrant, "", "probe "+detail); err != nil {
			t.Fatal(err)
		}
		e := entryOf(t, db, ctx, auditor, "probe ")
		if e.Pseudonym == "" || strings.Contains(e.Detail, "1077") || strings.Contains(strings.ToLower(e.Detail), "zed") {
			t.Errorf("the entry of zed under %q names zed: %q", e.Pseudonym, e.Detail)
		}
	}
	// An administrator reads the same entry whole.
	if e := entryOf(t, db, ctx, admin, "probe a note of Zed (1077)"); e.Actor != zed.ID {
		t.Errorf("the administrator reads the entry of zed: %+v", e)
	}
}
