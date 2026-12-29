// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// The choice kept for later readers can be read, changed and taken back (T-91): on the entry for the whole tenant and
// on a link, in three states (as the tenant sets it, yes, no).

// keptOnTenant is the choice the rights show on the entry of the tenant of an object.
func keptOnTenant(t *testing.T, db *DB, ctx context.Context, objectID string) *bool {
	t.Helper()
	r, err := db.RightsOf(ctx, objectID, admin)
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range r.Own {
		if g.Kind == ToTenant {
			return g.History
		}
	}
	t.Fatalf("%s has no entry for the tenant", objectID)
	return nil
}

func word(b *bool) string {
	if b == nil {
		return "as the tenant sets it"
	}
	if *b {
		return "yes"
	}
	return "no"
}

// A no on the entry of the tenant holds against the setting, a choice taken back lets the setting hold again, and a
// change without a choice keeps what is kept.
func TestTheChoiceOnATenantEntryIsShownAndTakenBack(t *testing.T) {
	db, ctx := setup(t)
	actx, actor := asAdmin()
	space, _ := db.CreateCollection(ctx, anna, "Handbook", "")
	read := entries(ActRead, Allow)
	set := func(c context.Context) {
		t.Helper()
		if err := db.SetEntries(c, space.ID, admin, ToTenant, "", read, true); err != nil {
			t.Fatal(err)
		}
	}
	comes := func(id string) bool {
		t.Helper()
		if err := db.SeeAccount(ctx, account.User{ID: id, Login: id, Name: id}); err != nil {
			t.Fatal(err)
		}
		return sinceNow(t, db, ctx, space.ID, id)
	}
	if err := db.SetHistorySetting(actx, actor, true); err != nil {
		t.Fatal(err)
	}
	set(WithHistoryChoice(ctx, anna.ID, false))
	if got := keptOnTenant(t, db, ctx, space.ID); got == nil || *got {
		t.Fatalf("after a no the entry shows %s", word(got))
	}
	if !comes("t91-a") {
		t.Error("a no on the entry did not hold against the setting")
	}
	// The role changed, nothing said about the history: the no stays.
	set(ctx)
	if got := keptOnTenant(t, db, ctx, space.ID); got == nil || *got {
		t.Errorf("a change without a choice left %s", word(got))
	}
	set(WithHistoryCleared(ctx, anna.ID))
	if got := keptOnTenant(t, db, ctx, space.ID); got != nil {
		t.Fatalf("taken back, the entry shows %s", word(got))
	}
	if comes("t91-b") {
		t.Error("taken back, the setting of the tenant does not hold")
	}
	if !sinceNow(t, db, ctx, space.ID, "t91-a") {
		t.Error("taking the no back gave the history to whoever read already")
	}
	set(WithHistoryChoice(ctx, anna.ID, true))
	if got := keptOnTenant(t, db, ctx, space.ID); got == nil || !*got {
		t.Errorf("after a yes of the owner the entry shows %s", word(got))
	}
}

// Who may change what a link keeps: no from whoever may change the link, yes only from who manages the object, and
// taking it back (which may widen to what the tenant sets) from who manages it or an administrator. Agents, delegates,
// who only reads, and another tenant never.
func TestWhoChangesTheChoiceOnALink(t *testing.T) {
	db, ctx := setup(t)
	actx, actor := asAdmin()
	space, _ := db.CreateCollection(ctx, anna, "Space", "")
	page, _ := db.CreatePage(ctx, anna, "Plan", space.ID)
	if err := db.SetEntries(ctx, space.ID, admin, ToPerson, bob.ID, entries(ActRead, Allow, ActComment, Allow, ActShare, Allow), true); err != nil {
		t.Fatal(err)
	}
	if err := db.SetGrant(ctx, space.ID, admin, ToPerson, carl.ID, RoleRead); err != nil {
		t.Fatal(err)
	}
	l, _, err := db.CreateLink(asPerson(bob), page.ID, Actor{ID: bob.ID}, NewLink{Mode: LinkComment})
	if err != nil {
		t.Fatal(err)
	}
	kept := func() *bool {
		t.Helper()
		links, err := db.Links(ctx, admin, page.ID)
		if err != nil || len(links) != 1 {
			t.Fatalf("links %v, %v", links, err)
		}
		return links[0].History
	}
	yes, no := true, false
	bobA := Actor{ID: bob.ID}
	for _, c := range []struct {
		name  string
		ctx   context.Context
		actor Actor
		to    *bool
		want  error
	}{
		{"bob, who made it and shares, says yes", asPerson(bob), bobA, &yes, ErrNotAllowed},
		{"bob says no", asPerson(bob), bobA, &no, nil},
		{"bob takes it back", asPerson(bob), bobA, nil, ErrNotAllowed},
		{"carl, who only reads, says no", asPerson(carl), Actor{ID: carl.ID}, &no, ErrNotAllowed},
		{"carl as a delegate takes it back", asPerson(carl), Actor{ID: carl.ID, Delegate: true}, nil, ErrNotAllowed},
		{"an administrator who does not manage says yes", asPerson(carl), Actor{ID: carl.ID, Admin: true}, &yes, ErrNotAllowed},
		{"an agent of the owner says yes", asAgent(anna), Actor{ID: anna.ID}, &yes, ErrAgent},
		{"an agent of the owner takes it back", asAgent(anna), Actor{ID: anna.ID}, nil, ErrAgent},
	} {
		_, err := db.SetLinkHistory(c.ctx, l.ID, c.actor, c.to)
		if !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", c.name, err, c.want)
		}
	}
	if got := kept(); got == nil || *got {
		t.Fatalf("after the refusals the link keeps %s, want no", word(got))
	}
	// The setting says yes; the no on the link holds for whoever takes it.
	if err := db.SetHistorySetting(actx, actor, true); err != nil {
		t.Fatal(err)
	}
	take := func(id string) bool {
		t.Helper()
		if err := db.SeeAccount(ctx, account.User{ID: id, Login: id, Name: id}); err != nil {
			t.Fatal(err)
		}
		if err := db.UseLink(ctx, l.ID, id); err != nil {
			t.Fatal(err)
		}
		return sinceNow(t, db, ctx, page.ID, id)
	}
	if !take("t91-x") {
		t.Error("the no on the link did not hold against the setting")
	}
	// An administrator who does not manage takes it back: the setting holds again.
	if _, err := db.SetLinkHistory(asPerson(carl), l.ID, Actor{ID: carl.ID, Admin: true}, nil); err != nil {
		t.Fatal(err)
	}
	if got := kept(); got != nil {
		t.Fatalf("taken back, the link keeps %s", word(got))
	}
	if take("t91-y") {
		t.Error("taken back, the setting of the tenant does not hold for whoever takes the link")
	}
	if !sinceNow(t, db, ctx, page.ID, "t91-x") {
		t.Error("taking the no back gave the history to whoever took the link before")
	}
	// The owner keeps yes; the same link ID in another tenant is not found.
	if _, err := db.SetLinkHistory(asPerson(anna), l.ID, Actor{ID: anna.ID}, &yes); err != nil {
		t.Fatal(err)
	}
	if got := kept(); got == nil || !*got {
		t.Errorf("the owner said yes, the link keeps %s", word(got))
	}
	if _, err := db.CreateTenant(ctx, "acme", "Acme"); err != nil {
		t.Fatal(err)
	}
	acme := account.With(tenant.With(context.Background(), "acme"), account.User{ID: anna.ID, AuthKind: account.AuthSession})
	if _, err := db.SetLinkHistory(acme, l.ID, Actor{ID: anna.ID, Admin: true}, &no); !errors.Is(err, ErrNotFound) {
		t.Errorf("another tenant changed the link: %v", err)
	}
	if got := kept(); got == nil || !*got {
		t.Errorf("after another tenant tried, the link keeps %s", word(got))
	}
}
