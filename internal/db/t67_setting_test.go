// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/account"
)

// The history for later readers (T-67, decided by the maintainer on 2026-12-14): a setting of the tenant, overridden by
// a choice kept on the entry or the link, resolved when the account begins to read.

// asAdmin is anna as an administrator in a browser session.
func asAdmin() (context.Context, Actor) {
	return asPerson(anna), Actor{ID: anna.ID, Admin: true}
}

// sinceNow tells whether the account reads the object from a moment, not with the whole history.
func sinceNow(t *testing.T, db *DB, ctx context.Context, objectID, accountID string) bool {
	t.Helper()
	if !may(t, db, ctx, objectID, accountID, ActRead) {
		t.Fatalf("%s does not read %s", accountID, objectID)
	}
	_, since := sinceOf(t, db, ctx, objectID, accountID)
	return since != nil
}

// The setting holds at the moment an account begins to read and is never applied again: "without", an account comes,
// "with", it still has no history; one that comes now gets it, and keeps it once the setting is "without" again.
func TestTheSettingHoldsWhenTheAccountComes(t *testing.T) {
	db, ctx := setup(t)
	space, _ := db.CreateCollection(ctx, anna, "Handbook", "")
	if err := db.SetGrant(ctx, space.ID, admin, ToTenant, "", RoleRead); err != nil {
		t.Fatal(err)
	}
	come := func(id string) {
		t.Helper()
		if err := db.SeeAccount(ctx, account.User{ID: id, Login: id, Name: id}); err != nil {
			t.Fatal(err)
		}
	}
	if s, err := db.HistorySettingOf(ctx); err != nil || s.LaterReaders || !s.Changed.IsZero() {
		t.Fatalf("the default is %+v, %v; want no history, never changed", s, err)
	}
	come("t67-first")
	if !sinceNow(t, db, ctx, space.ID, "t67-first") {
		t.Error("without the history, a new account reads the space with it")
	}
	actx, actor := asAdmin()
	if err := db.SetHistorySetting(actx, actor, true); err != nil {
		t.Fatal(err)
	}
	if !sinceNow(t, db, ctx, space.ID, "t67-first") {
		t.Error("the setting turned on gave the history back to an account that came before")
	}
	come("t67-second")
	if sinceNow(t, db, ctx, space.ID, "t67-second") {
		t.Error("with the history, a new account reads the space without it")
	}
	if err := db.SetHistorySetting(actx, actor, false); err != nil {
		t.Fatal(err)
	}
	if sinceNow(t, db, ctx, space.ID, "t67-second") {
		t.Error("the setting turned off took the history from an account that came with it")
	}
	// An unlocked account is a later reader too.
	if err := db.SetHistorySetting(actx, actor, true); err != nil {
		t.Fatal(err)
	}
	if _, err := db.SetLocked(ctx, "t67-first", true, anna.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.SetLocked(ctx, "t67-first", false, anna.ID); err != nil {
		t.Fatal(err)
	}
	if sinceNow(t, db, ctx, space.ID, "t67-first") {
		t.Error("with the history, an unlocked account reads the space without it")
	}
}

// Every change of the setting is in the log, with who, when and what it was before; setting what holds logs nothing.
// Only an administrator in the browser sets it.
func TestTheSettingIsLogged(t *testing.T) {
	db, ctx := setup(t)
	actx, actor := asAdmin()
	if err := db.SetHistorySetting(actx, actor, true); err != nil {
		t.Fatal(err)
	}
	if err := db.SetHistorySetting(actx, actor, true); err != nil {
		t.Fatal(err)
	}
	if err := db.SetHistorySetting(actx, actor, false); err != nil {
		t.Fatal(err)
	}
	rows, err := db.pool.Query(ctx, "SELECT actor, detail FROM audit_log WHERE action = $1 ORDER BY id", LogHistorySetting)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for rows.Next() {
		var who, detail string
		if err := rows.Scan(&who, &detail); err != nil {
			t.Fatal(err)
		}
		got = append(got, who+": "+detail)
	}
	want := []string{anna.ID + ": without the history → with the history", anna.ID + ": with the history → without the history"}
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("the log holds %q, want %q", got, want)
	}
	if s, err := db.HistorySettingOf(ctx); err != nil || s.LaterReaders || s.By != anna.Name || s.Changed.IsZero() {
		t.Errorf("the setting is %+v, %v", s, err)
	}
	for name, try := range map[string]func() error{
		"a person who does not administer": func() error { return db.SetHistorySetting(asPerson(bob), Actor{ID: bob.ID}, true) },
		"an agent of the administrator":    func() error { return db.SetHistorySetting(asAgent(anna), actor, true) },
		"no browser session":               func() error { return db.SetHistorySetting(ctx, actor, true) },
	} {
		if err := try(); err == nil {
			t.Errorf("%s set it", name)
		}
	}
	if s, _ := db.HistorySettingOf(ctx); s.LaterReaders {
		t.Error("a refused change was made")
	}
}

// A choice kept on an entry for the whole tenant overrides the setting: yes only from who manages the object, no from
// anyone; an administrator who does not manage it keeps none, and the setting holds.
func TestTheChoiceOnATenantEntryOverridesTheSetting(t *testing.T) {
	db, ctx := setup(t)
	if _, err := db.pool.Exec(ctx, "UPDATE accounts SET admin = true WHERE id = $1", bob.ID); err != nil {
		t.Fatal(err)
	}
	actx, actor := asAdmin()
	space := func(title string, c context.Context, who Actor) string {
		t.Helper()
		s, _ := db.CreateCollection(ctx, anna, title, "")
		if err := db.SetGrant(c, s.ID, who, ToTenant, "", RoleRead); err != nil {
			t.Fatal(err)
		}
		return s.ID
	}
	given := space("Given", WithHistoryChoice(ctx, anna.ID, true), admin)
	refused := space("Refused", WithHistoryChoice(ctx, anna.ID, false), admin)
	notHis := space("Not his", WithHistoryChoice(ctx, bob.ID, true), Actor{ID: bob.ID, Admin: true})
	none := space("None", ctx, admin)
	var stored []*bool
	for _, id := range []string{given, refused, notHis, none} {
		var h *bool
		if err := db.pool.QueryRow(ctx, "SELECT history FROM grants WHERE object = $1 AND kind = 'tenant' AND action = 'read'", id).Scan(&h); err != nil {
			t.Fatal(err)
		}
		stored = append(stored, h)
	}
	if stored[0] == nil || !*stored[0] || stored[1] == nil || *stored[1] || stored[2] != nil || stored[3] != nil {
		t.Fatalf("kept on the entries: %v %v %v %v; want true, false, none, none", stored[0], stored[1], stored[2], stored[3])
	}
	if err := db.SeeAccount(ctx, account.User{ID: "t67-a", Login: "t67-a", Name: "A"}); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]bool{given: false, refused: true, notHis: true, none: true} {
		if got := sinceNow(t, db, ctx, id, "t67-a"); got != want {
			t.Errorf("without the setting, the new account reads %s from a moment %v, want %v", id, got, want)
		}
	}
	if err := db.SetHistorySetting(actx, actor, true); err != nil {
		t.Fatal(err)
	}
	if err := db.SeeAccount(ctx, account.User{ID: "t67-b", Login: "t67-b", Name: "B"}); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]bool{given: false, refused: true, notHis: false, none: false} {
		if got := sinceNow(t, db, ctx, id, "t67-b"); got != want {
			t.Errorf("with the setting, the new account reads %s from a moment %v, want %v", id, got, want)
		}
	}
}

// A choice kept on a link: yes only from who manages the object, and it holds when the link is taken only while its
// maker still manages it; otherwise the setting holds.
func TestTheChoiceOnALinkHoldsWhileItsMakerManages(t *testing.T) {
	db, ctx := setup(t)
	space, _ := db.CreateCollection(ctx, anna, "Space", "")
	page, _ := db.CreatePage(ctx, anna, "Plan", space.ID)
	if err := db.SetGrant(ctx, space.ID, admin, ToPerson, dora.ID, RoleManage); err != nil {
		t.Fatal(err)
	}
	if err := db.SetEntries(ctx, space.ID, admin, ToPerson, bob.ID, entries(ActRead, Allow, ActComment, Allow, ActShare, Allow), true); err != nil {
		t.Fatal(err)
	}
	link := func(who string) string {
		t.Helper()
		l, _, err := db.CreateLink(WithHistory(asPerson(account.User{ID: who}), who), page.ID, Actor{ID: who}, NewLink{Mode: LinkComment})
		if err != nil {
			t.Fatal(err)
		}
		return l.ID
	}
	byAnna, byBob, byDora := link(anna.ID), link(bob.ID), link(dora.ID)
	var bobs *bool
	if err := db.pool.QueryRow(ctx, "SELECT history FROM share_links WHERE id = $1", byBob).Scan(&bobs); err != nil || bobs != nil {
		t.Fatalf("bob, who does not manage the page, kept %v on his link: %v", bobs, err)
	}
	// dora no longer manages it when the link is taken.
	if err := db.SetEntries(ctx, space.ID, admin, ToPerson, dora.ID, entries(ActRead, Allow, ActComment, Allow, ActShare, Allow), true); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		link, taker string
		since       bool
	}{{byAnna, "t67-x", false}, {byBob, "t67-y", true}, {byDora, "t67-z", true}} {
		if err := db.SeeAccount(ctx, account.User{ID: c.taker, Login: c.taker, Name: c.taker}); err != nil {
			t.Fatal(err)
		}
		if err := db.UseLink(ctx, c.link, c.taker); err != nil {
			t.Fatal(err)
		}
		if got := sinceNow(t, db, ctx, page.ID, c.taker); got != c.since {
			t.Errorf("%s took a link and reads from a moment %v, want %v", c.taker, got, c.since)
		}
	}
}
