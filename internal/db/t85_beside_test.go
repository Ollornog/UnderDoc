// SPDX-License-Identifier: MIT

package db

import (
	"testing"
	"time"

	"github.com/Ollornog/UnderDoc/internal/account"
)

// inBackground runs fn beside the test and returns a wait for its error.
func inBackground(t *testing.T, fn func() error) func() error {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- fn() }()
	return func() error {
		select {
		case err := <-done:
			return err
		case <-time.After(30 * time.Second):
			t.Fatal("the change beside the change of rights did not end")
			return nil
		}
	}
}

// Found beside T-85: the other changes of one account that may make it a reader settled without the lock of the rights,
// so a change of rights at the same moment and they did not see each other, as the sign-in did. Each is a real change
// of rights through the API held at its commit, and the change of the account beside it in another instance of
// UnderDoc (which shares no lock of the process); the account must not read the whole history afterwards. Taking a link, an unlock and a lock by a group admin wait for the change of rights now;
// a service account turned into a person at the start is a sign-in and is marked (T-85).
func TestChangesOfAnAccountBesideAChangeOfRights(t *testing.T) {
	db, ctx, owner, other := t85Setup(t)
	lena, err := db.BindGate(ctx, account.User{RemoteID: "8521", Login: "lena", Name: "Lena", Kind: account.KindPerson, AuthKind: account.AuthSession})
	if err != nil {
		t.Fatal(err)
	}
	asLena := Actor{ID: lena.ID}

	t.Run("a link taken while a deny of the taker is taken back", func(t *testing.T) {
		own, _ := db.CreateCollection(ctx, account.User{ID: lena.ID}, "Lena's", "")
		link, _, err := db.CreateLink(ctx, own.ID, asLena, NewLink{Mode: LinkEdit})
		if err != nil {
			t.Fatal(err)
		}
		if err := db.SetEntries(ctx, own.ID, asLena, ToPerson, bob.ID, entries(ActRead, Deny), true); err != nil {
			t.Fatal(err)
		}
		release := pausedRights(t, db, ctx, owner, func() error {
			return db.SetEntries(ctx, own.ID, asLena, ToPerson, bob.ID, entries(ActRead, Inherit), true)
		})
		took := inBackground(t, func() error { return other.UseLink(ctx, link.ID, bob.ID) })
		time.Sleep(200 * time.Millisecond)
		if err := release(); err != nil {
			t.Fatal(err)
		}
		if err := took(); err != nil {
			t.Fatal(err)
		}
		if !may(t, db, ctx, own.ID, bob.ID, ActRead) {
			t.Fatal("bob does not read through the link")
		}
		if !heldBack(t, db, ctx, own.ID, bob.ID) {
			t.Error("bob took the link beside the change of rights and reads the whole history")
		}
	})

	t.Run("an unlock while the tenant is given reading", func(t *testing.T) {
		space, _ := db.CreateCollection(ctx, anna, "Unlock", "")
		if _, err := db.SetLocked(ctx, carl.ID, true, anna.ID); err != nil {
			t.Fatal(err)
		}
		release := pausedRights(t, db, ctx, owner, func() error { return db.SetGrant(ctx, space.ID, admin, ToTenant, "", RoleRead) })
		unlocked := inBackground(t, func() error { _, err := other.SetLocked(ctx, carl.ID, false, anna.ID); return err })
		time.Sleep(200 * time.Millisecond)
		if err := release(); err != nil {
			t.Fatal(err)
		}
		if err := unlocked(); err != nil {
			t.Fatal(err)
		}
		if !may(t, db, ctx, space.ID, carl.ID, ActRead) {
			t.Fatal("carl does not read the space")
		}
		if !heldBack(t, db, ctx, space.ID, carl.ID) {
			t.Error("carl, unlocked beside the change of rights, reads the whole history")
		}
	})

	t.Run("a service account turned into a person at the start", func(t *testing.T) {
		bot, err := db.BindGate(ctx, account.User{RemoteID: "8522", Login: "bot", Name: "Bot", Kind: account.KindService, AuthKind: account.AuthSession})
		if err != nil {
			t.Fatal(err)
		}
		space, _ := db.CreateCollection(ctx, anna, "Bot", "")
		release := pausedRights(t, db, ctx, owner, func() error { return db.SetGrant(ctx, space.ID, admin, ToTenant, "", RoleRead) })
		if err := other.SetServiceAccounts(ctx, nil); err != nil {
			t.Fatal(err)
		}
		if err := release(); err != nil {
			t.Fatal(err)
		}
		if !may(t, db, ctx, space.ID, bot.ID, ActRead) {
			t.Fatal("the former service account does not read the space")
		}
		if !heldBack(t, db, ctx, space.ID, bot.ID) {
			t.Error("a service account turned into a person beside the change of rights reads the whole history")
		}
		if _, err := db.SettleSignIns(ctx); err != nil {
			t.Fatal(err)
		}
		if !began(t, db, ctx, space.ID, bot.ID) {
			t.Error("settled, the former service account reads the whole history")
		}
	})
}

// Found beside T-85: a lock by a group admin took the person out of the admin's groups without settling anything, so
// leaving a group that denies a space everyone else reads opened its whole history (as M7 was for SetMember).
func TestALockByAGroupAdminSettlesWhatItOpens(t *testing.T) {
	db, ctx := setup(t)
	extern, err := db.CreateGroup(ctx, admin, "Extern", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SetGroupAdmin(ctx, admin, extern.ID, bob.ID, true); err != nil {
		t.Fatal(err)
	}
	if err := db.SetMember(ctx, admin, extern.ID, carl.ID, true); err != nil {
		t.Fatal(err)
	}
	open, _ := db.CreateCollection(ctx, anna, "Open", "")
	if err := db.SetGrant(ctx, open.ID, admin, ToTenant, "", RoleRead); err != nil {
		t.Fatal(err)
	}
	if err := db.SetEntries(ctx, open.ID, admin, ToGroup, extern.ID, entries(ActRead, Deny), true); err != nil {
		t.Fatal(err)
	}
	// Carl read the space before the deny came; his row stays, so the moment he reads it again is what counts.
	deny := clock(t, db, ctx)
	if n, err := db.RemoveFromMyGroups(ctx, Actor{ID: bob.ID}, carl.ID); err != nil || n != 1 {
		t.Fatalf("the lock by the group admin: %d %v", n, err)
	}
	if !may(t, db, ctx, open.ID, carl.ID, ActRead) {
		t.Fatal("carl does not read the space after leaving the group that denied it")
	}
	if _, since := sinceOf(t, db, ctx, open.ID, carl.ID); since == nil || since.Before(deny) {
		t.Errorf("carl, taken out of a denying group by a lock of its admin, reads the space from %v, before he read it again (%v)", since, deny)
	}
	// Agents take nobody out of a group (B-7), and an admin of another group takes nobody out of this one.
	if _, err := db.RemoveFromMyGroups(asAgent(bob), Actor{ID: bob.ID}, dora.ID); err == nil {
		t.Error("an agent took a person out of groups")
	}
	if err := db.SetMember(ctx, admin, extern.ID, dora.ID, true); err != nil {
		t.Fatal(err)
	}
	other, err := db.CreateGroup(ctx, admin, "Other", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SetGroupAdmin(ctx, admin, other.ID, carl.ID, true); err != nil {
		t.Fatal(err)
	}
	if n, err := db.RemoveFromMyGroups(ctx, Actor{ID: carl.ID}, dora.ID); err != nil || n != 0 {
		t.Errorf("the admin of another group took a person out of this one: %d %v", n, err)
	}
}

// Looked at beside T-85: a move to another place takes no lock of the rights, but it holds the way up from where it goes
// (B-12), which a change of entries there holds as well, so it waits for that change and settles against it. Where the
// object keeps a row from an earlier time an account read it, the moment it reads it again counts, not that row.
func TestAMoveBesideAChangeOfRights(t *testing.T) {
	db, ctx, owner, _ := t85Setup(t)
	team, err := db.CreateGroup(ctx, admin, "Team", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SetMember(ctx, admin, team.ID, carl.ID, true); err != nil {
		t.Fatal(err)
	}
	space, _ := db.CreateCollection(ctx, anna, "Space", "")
	elsewhere, _ := db.CreateCollection(ctx, anna, "Elsewhere", "")
	page, _ := db.CreatePage(ctx, anna, "Page", elsewhere.ID)
	folder, _ := db.CreateFolder(ctx, anna, "Folder", space.ID)
	// Carl read the page once, then no longer: his row stays (a gain again is a new beginning).
	if err := db.SetEntries(ctx, page.ID, admin, ToPerson, carl.ID, entries(ActRead, Allow), true); err != nil {
		t.Fatal(err)
	}
	if err := db.SetEntries(ctx, page.ID, admin, ToPerson, carl.ID, entries(ActRead, Inherit), true); err != nil {
		t.Fatal(err)
	}
	lost := clock(t, db, ctx)
	release := pausedRights(t, db, ctx, owner, func() error {
		return db.SetEntries(ctx, space.ID, admin, ToGroup, team.ID, entries(ActRead, Allow), true)
	})
	done := make(chan error, 1)
	go func() { _, err := db.Move(ctx, page.ID, anna.ID, folder.ID, ""); done <- err }()
	time.Sleep(300 * time.Millisecond)
	select {
	case err := <-done:
		t.Fatalf("the move did not wait for the change of rights of the place it goes to: %v", err)
	default:
	}
	if err := release(); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if !may(t, db, ctx, page.ID, carl.ID, ActRead) {
		t.Fatal("carl does not read the page in its new place")
	}
	if _, since := sinceOf(t, db, ctx, page.ID, carl.ID); since == nil || since.Before(lost) {
		t.Errorf("carl reads the page from %v, before he read it again (%v)", since, lost)
	}
}

// Looked at beside T-85: a move to another place and a person joining a group that reads the place it goes to. The
// join marks the place widened, which the move holds on its way up, so the move waits for it and settles against it:
// where the object keeps a row from an earlier time the person read it, the moment they read it again counts.
func TestAMoveBesideAJoin(t *testing.T) {
	db, ctx, owner, _ := t85Setup(t)
	team, err := db.CreateGroup(ctx, admin, "Team", "", "")
	if err != nil {
		t.Fatal(err)
	}
	space, _ := db.CreateCollection(ctx, anna, "Space", "")
	if err := db.SetEntries(ctx, space.ID, admin, ToGroup, team.ID, entries(ActRead, Allow), true); err != nil {
		t.Fatal(err)
	}
	elsewhere, _ := db.CreateCollection(ctx, anna, "Elsewhere", "")
	page, _ := db.CreatePage(ctx, anna, "Page", elsewhere.ID)
	if err := db.SetEntries(ctx, page.ID, admin, ToPerson, carl.ID, entries(ActRead, Allow), true); err != nil {
		t.Fatal(err)
	}
	if err := db.SetEntries(ctx, page.ID, admin, ToPerson, carl.ID, entries(ActRead, Inherit), true); err != nil {
		t.Fatal(err)
	}
	lost := clock(t, db, ctx)
	release := pausedRights(t, db, ctx, owner, func() error { return db.SetMember(ctx, admin, team.ID, carl.ID, true) })
	moved := inBackground(t, func() error { _, err := db.Move(ctx, page.ID, anna.ID, space.ID, ""); return err })
	time.Sleep(300 * time.Millisecond)
	if err := release(); err != nil {
		t.Fatal(err)
	}
	if err := moved(); err != nil {
		t.Fatal(err)
	}
	if !may(t, db, ctx, page.ID, carl.ID, ActRead) {
		t.Fatal("carl does not read the page in its new place")
	}
	if _, since := sinceOf(t, db, ctx, page.ID, carl.ID); since == nil || since.Before(lost) {
		t.Errorf("carl reads the page from %v, before he read it again (%v)", since, lost)
	}
}

// Looked at beside T-85: restoring from the trash takes no lock of the rights either. A person joining a group that
// reads the place it comes back to at the same moment: the moment they read it again counts, not an older row.
func TestARestoreBesideAJoin(t *testing.T) {
	db, ctx, owner, _ := t85Setup(t)
	team, err := db.CreateGroup(ctx, admin, "Team", "", "")
	if err != nil {
		t.Fatal(err)
	}
	space, _ := db.CreateCollection(ctx, anna, "Space", "")
	page, _ := db.CreatePage(ctx, anna, "Page", space.ID)
	if err := db.SetEntries(ctx, page.ID, admin, ToPerson, carl.ID, entries(ActRead, Allow), true); err != nil {
		t.Fatal(err)
	}
	if err := db.SetEntries(ctx, page.ID, admin, ToPerson, carl.ID, entries(ActRead, Inherit), true); err != nil {
		t.Fatal(err)
	}
	if err := db.SetEntries(ctx, space.ID, admin, ToGroup, team.ID, entries(ActRead, Allow), true); err != nil {
		t.Fatal(err)
	}
	if err := db.Delete(ctx, page.ID, anna.ID); err != nil {
		t.Fatal(err)
	}
	lost := clock(t, db, ctx)
	release := pausedRights(t, db, ctx, owner, func() error { return db.SetMember(ctx, admin, team.ID, carl.ID, true) })
	restored := inBackground(t, func() error { _, err := db.Restore(ctx, page.ID, anna.ID); return err })
	time.Sleep(300 * time.Millisecond)
	if err := release(); err != nil {
		t.Fatal(err)
	}
	if err := restored(); err != nil {
		t.Fatal(err)
	}
	if !may(t, db, ctx, page.ID, carl.ID, ActRead) {
		t.Fatal("carl does not read the page restored")
	}
	if _, since := sinceOf(t, db, ctx, page.ID, carl.ID); since == nil || since.Before(lost) {
		t.Errorf("carl reads the page from %v, before he read it again (%v)", since, lost)
	}
}
