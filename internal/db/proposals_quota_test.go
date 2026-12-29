// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/account"
)

// uploadErr runs an upload of 10 bytes as the person of ctx and answers the error of its start or its end.
func uploadErr(t *testing.T, db *DB, ctx context.Context, target UploadTarget, name, hash string) error {
	t.Helper()
	user, _ := account.From(ctx)
	u, err := db.StartUpload(ctx, user.ID, target, name, 10)
	if err != nil {
		return err
	}
	if err := db.Received(inMain(), u.ID, user.ID, 0, 10); err != nil {
		t.Fatal(err)
	}
	_, err = db.FinishUpload(ctx, u.ID, user.ID, hash, 10, "application/pdf", func() error { return nil })
	return err
}

// TestAWaitingProposalTakesRoom (M13 of review round 8, T-124): the bytes of a file an agent proposed in a reviewed
// folder count in the quota of the root and in the limit of the instance while they wait. Before, they left the count
// as the upload became a proposal, and an agent that kept uploading filled the disk past both.
func TestAWaitingProposalTakesRoom(t *testing.T) {
	for name, limit := range map[string]func(db *DB, inbox Object){
		"root quota": func(db *DB, inbox Object) {
			if err := db.SetQuota(inMain(), inbox.ID, 25); err != nil {
				t.Fatal(err)
			}
		},
		"instance limit": func(db *DB, _ Object) {
			db.SetLimits(Limits{Tenant: 25})
		},
	} {
		t.Run(name, func(t *testing.T) {
			db, _ := setup(t)
			inbox, _ := reviewedInbox(t, db)
			// The root holds the file of 10 bytes: with a limit of 25 one more of 10 fits, a second no longer.
			limit(db, inbox)
			var waiting []int64
			refused := 0
			for i := range 5 {
				err := uploadErr(t, db, asAgent(anna), UploadTarget{Parent: inbox.ID}, fmt.Sprintf("p%d.pdf", i), sha(80+i))
				var p *Proposed
				switch {
				case errors.As(err, &p):
					waiting = append(waiting, p.IDs...)
				case errors.Is(err, ErrQuota):
					refused++
				default:
					t.Fatalf("upload %d: %v", i, err)
				}
			}
			if len(waiting) != 1 || refused != 4 {
				t.Fatalf("%d proposals of 10 bytes wait in a room of 25 that holds 10 already, %d refused", len(waiting), refused)
			}
			// Taking the proposal back gives its room back.
			if _, err := db.DropProposal(asPerson(anna), waiting[0], anna.ID); err != nil {
				t.Fatal(err)
			}
			err := uploadErr(t, db, asAgent(anna), UploadTarget{Parent: inbox.ID}, "again.pdf", sha(90))
			var p *Proposed
			if !errors.As(err, &p) {
				t.Fatalf("after the drop the room is free again: %v", err)
			}
			// Accepting takes the room of the proposal, not that and its own: it fits as the proposal did.
			if _, err := db.AcceptProposal(asPerson(bob), p.IDs[0], bob.ID, 0, nil); err != nil {
				t.Errorf("accepting a proposal that fits: %v", err)
			}
			if err := uploadErr(t, db, asAgent(anna), UploadTarget{Parent: inbox.ID}, "full.pdf", sha(91)); !errors.Is(err, ErrQuota) {
				t.Errorf("the accepted file takes the room: %v", err)
			}
		})
	}
}

// TestTheRoomOfARootCountsWaitingProposals (M13): what a root still takes, as the view Files and Samba show it, counts
// the bytes of the proposals in it.
func TestTheRoomOfARootCountsWaitingProposals(t *testing.T) {
	db, _ := setup(t)
	inbox, _ := reviewedInbox(t, db)
	if err := db.SetQuota(inMain(), inbox.ID, 100); err != nil {
		t.Fatal(err)
	}
	if err := uploadErr(t, db, asAgent(anna), UploadTarget{Parent: inbox.ID}, "plan.pdf", sha(92)); err == nil {
		t.Fatal("the upload waits as a proposal")
	}
	room, err := db.RootRoom(inMain(), inbox.ID)
	if err != nil {
		t.Fatal(err)
	}
	if room.Free != 80 {
		t.Errorf("the root of 100 holds a file of 10 and a proposal of 10: free %d", room.Free)
	}
	r, err := db.FileRoot(asPerson(anna), inbox.ID, anna.ID)
	if err != nil {
		t.Fatal(err)
	}
	if r.Used != 20 {
		t.Errorf("used %d, not 20", r.Used)
	}
}
