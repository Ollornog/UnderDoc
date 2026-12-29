// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/pagekind"
	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// TestTheInboxOfAPerson (T-97, T-36): anna's inbox names her notices, the changes of agents to check on pages she may
// change, and the proposals she may decide, newest first, with counts; bob, who only reads, and carl, who sees nothing,
// get none of it; a notice about a page anna does not see is not hers to read; an agent, a key or a request without a
// browser session gets no list at all.
func TestTheInboxOfAPerson(t *testing.T) {
	db, ctx := setup(t)
	person, agent := asPerson(anna), asAgent(anna)
	own, err := db.CreateCollection(ctx, anna, "Own", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SetGrant(ctx, own.ID, Actor{ID: anna.ID}, ToPerson, bob.ID, RoleRead); err != nil {
		t.Fatal(err)
	}
	notes, err := db.CreatePageOf(person, anna, "Notes", own.ID, "", pagekind.HowTo)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.AddBlock(agent, notes.ID, anna.ID, "", "Written by an agent."); err != nil {
		t.Fatal(err)
	}
	folder, err := db.CreateFolder(person, anna, "Guides", own.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SetReviewed(person, folder.ID, Actor{ID: anna.ID}, true); err != nil {
		t.Fatal(err)
	}
	guide, err := db.CreatePageOf(person, anna, "Restore", folder.ID, "", pagekind.HowTo)
	if err != nil {
		t.Fatal(err)
	}
	first, _ := db.AddBlock(person, guide.ID, anna.ID, "", "Open the backup.")
	_, err = db.EditBlock(agent, guide.ID, first.ID, anna.ID, "Open the backup of last night.")
	proposal := proposed(t, err)[0]
	_, err = db.CreatePageOf(agent, anna, "Check", folder.ID, "", pagekind.HowTo)
	newPage := proposed(t, err)[0]
	// A notice about a page anna sees, and one about bob's own page, which she does not.
	bobs, err := db.CreateCollection(ctx, bob, "Bob's", "")
	if err != nil {
		t.Fatal(err)
	}
	var seen, unseen int64
	for _, n := range []struct {
		page string
		id   *int64
	}{{notes.ID, &seen}, {bobs.ID, &unseen}} {
		if err := db.pool.QueryRow(ctx, "INSERT INTO notices (account, kind, page, ref, by) VALUES ($1, 'copy', $2, 'Plan', $3) RETURNING id",
			anna.ID, n.page, bob.ID).Scan(n.id); err != nil {
			t.Fatal(err)
		}
	}

	in, err := db.InboxOf(person, anna.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(in.Notices) != 1 || in.Notices[0].ID != seen || in.Counts.Notices != 1 || in.Counts.Unread != 1 {
		t.Errorf("anna's notices are those of pages she sees: %+v %+v", in.Notices, in.Counts)
	}
	if len(in.ToCheck) != 1 || in.ToCheck[0].Page != notes.ID || in.ToCheck[0].Title != "Notes" || in.ToCheck[0].By != "Anna Berg" || in.Counts.ToCheck != 1 {
		t.Errorf("the change to check: %+v %+v", in.ToCheck, in.Counts)
	}
	if len(in.Proposals) != 2 || in.Proposals[0].ID != newPage || in.Proposals[1].ID != proposal || in.Proposals[1].Object != guide.ID || in.Counts.Proposals != 2 {
		t.Errorf("the proposals, newest first: %+v %+v", in.Proposals, in.Counts)
	}
	if err := db.ReadNotice(person, seen, anna.ID); err != nil {
		t.Fatal(err)
	}
	if in, _ := db.InboxOf(person, anna.ID); in.Counts.Unread != 0 || !in.Notices[0].Read {
		t.Errorf("read: %+v", in.Notices)
	}

	// Who only reads, or sees nothing, has nothing to check or decide here.
	for _, who := range []account.User{bob, carl} {
		in, err := db.InboxOf(asPerson(who), who.ID)
		if err != nil {
			t.Fatal(err)
		}
		if len(in.ToCheck)+len(in.Proposals)+in.Counts.ToCheck+in.Counts.Proposals+len(in.Notices) != 0 {
			t.Errorf("%s sees anna's inbox: %+v", who.ID, in)
		}
	}
	if err := db.ReadNotice(asPerson(bob), seen, bob.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("bob reads anna's notice: %v", err)
	}
	// The same login in another tenant has an inbox of its own, empty.
	if _, err := db.CreateTenant(ctx, "acme", "Acme"); err != nil {
		t.Fatal(err)
	}
	acme := account.With(tenant.With(context.Background(), "acme"), account.User{ID: anna.ID, Login: "anna", Name: "Anna", AuthKind: account.AuthSession})
	if in, err := db.InboxOf(acme, anna.ID); err != nil || len(in.Notices)+len(in.ToCheck)+len(in.Proposals) != 0 {
		t.Errorf("anna's inbox in another tenant: %+v %v", in, err)
	}
	// An agent, a key and no session get no list.
	for name, c := range map[string]error{"agent": ErrAgent, "no session": ErrSession} {
		var err error
		if name == "agent" {
			_, err = db.InboxOf(agent, anna.ID)
		} else {
			_, err = db.InboxOf(inMain(), anna.ID)
		}
		if !errors.Is(err, c) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := db.ReadNotice(agent, seen, anna.ID); !errors.Is(err, ErrAgent) {
		t.Errorf("an agent marks a notice: %v", err)
	}
}
