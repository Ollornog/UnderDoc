// SPDX-License-Identifier: MIT

package db

import (
	"testing"
	"time"

	"github.com/Ollornog/UnderDoc/internal/account"
)

// Review of the sprint "Gross" by the team server.

// M8: a link lends what its maker may read and share. When that grows through a change of the maker's account alone
// (a group left, a sign-in without a group, an unlock, a service account turned into a person), whoever took the link
// begins to read the page the maker was kept from now, not from when they took the link: the page has no row of its
// own, and the row of the space written when the link was taken would otherwise show them what was written in between.
func TestWhoTookALinkBeginsAnewWhenItsMakerReadsMore(t *testing.T) {
	ways := []struct {
		name string
		// keep keeps the maker from the page after the link was made; open lets it read the page again.
		keep, open func(t *testing.T, db *DB, maker, page string)
	}{
		{"group left", func(t *testing.T, db *DB, maker, page string) {
			ctx := inMain()
			g, err := db.CreateGroup(ctx, admin, "Kept", "", "")
			if err != nil {
				t.Fatal(err)
			}
			if err := db.SetEntries(ctx, page, admin, ToGroup, g.ID, entries(ActRead, Deny), true); err != nil {
				t.Fatal(err)
			}
			if err := db.SetMember(ctx, admin, g.ID, maker, true); err != nil {
				t.Fatal(err)
			}
		}, func(t *testing.T, db *DB, maker, _ string) {
			ctx := inMain()
			var g string
			if err := db.pool.QueryRow(ctx, "SELECT id FROM groups WHERE name = 'Kept'").Scan(&g); err != nil {
				t.Fatal(err)
			}
			if err := db.SetMember(ctx, admin, g, maker, false); err != nil {
				t.Fatal(err)
			}
		}},
		{"sign-in without the group", func(t *testing.T, db *DB, maker, page string) {
			ctx := inMain()
			if err := db.SeeAccount(ctx, account.User{ID: maker, Login: maker, Name: maker, Groups: []string{"KeptSync"}}); err != nil {
				t.Fatal(err)
			}
			var g string
			if err := db.pool.QueryRow(ctx, "SELECT id FROM groups WHERE name = 'KeptSync'").Scan(&g); err != nil {
				t.Fatal(err)
			}
			if err := db.SetEntries(ctx, page, admin, ToGroup, g, entries(ActRead, Deny), true); err != nil {
				t.Fatal(err)
			}
		}, func(t *testing.T, db *DB, maker, _ string) {
			if err := db.SeeAccount(inMain(), account.User{ID: maker, Login: maker, Name: maker}); err != nil {
				t.Fatal(err)
			}
		}},
		{"unlocked", func(t *testing.T, db *DB, maker, _ string) {
			if _, err := db.SetLocked(inMain(), maker, true, anna.ID); err != nil {
				t.Fatal(err)
			}
		}, func(t *testing.T, db *DB, maker, _ string) {
			if _, err := db.SetLocked(inMain(), maker, false, anna.ID); err != nil {
				t.Fatal(err)
			}
		}},
		{"service account turned into a person", func(t *testing.T, db *DB, maker, _ string) {
			if _, err := db.pool.Exec(inMain(), "UPDATE accounts SET service = true WHERE id = $1", maker); err != nil {
				t.Fatal(err)
			}
		}, func(t *testing.T, db *DB, _, _ string) {
			if err := db.SetServiceAccounts(inMain(), nil); err != nil {
				t.Fatal(err)
			}
		}},
	}
	for _, w := range ways {
		t.Run(w.name, func(t *testing.T) {
			db, ctx := setup(t)
			const maker = "t67-maker"
			if err := db.SeeAccount(ctx, account.User{ID: maker, Login: maker, Name: maker}); err != nil {
				t.Fatal(err)
			}
			space, _, page, _ := t67Space(t, db, ctx)
			if err := db.SetEntries(ctx, space.ID, admin, ToPerson, maker, entries(ActRead, Allow, ActComment, Allow, ActShare, Allow), true); err != nil {
				t.Fatal(err)
			}
			l, _, err := db.CreateLink(ctx, space.ID, Actor{ID: maker}, NewLink{Mode: LinkComment})
			if err != nil {
				t.Fatal(err)
			}
			w.keep(t, db, maker, page.ID)
			if err := db.UseLink(ctx, l.ID, carl.ID); err != nil {
				t.Fatal(err)
			}
			if may(t, db, ctx, page.ID, carl.ID, ActRead) {
				t.Fatal("carl reads the page the maker of his link is kept from")
			}
			// Locked or a service account, the maker lends nothing, also not the space; otherwise carl reads it.
			readSpace := may(t, db, ctx, space.ID, carl.ID, ActRead)
			_, spaceSince := sinceOf(t, db, ctx, space.ID, carl.ID)
			time.Sleep(5 * time.Millisecond)
			gap := clock(t, db, ctx)
			time.Sleep(5 * time.Millisecond)
			w.open(t, db, maker, page.ID)
			if !may(t, db, ctx, page.ID, carl.ID, ActRead) {
				t.Fatal("carl does not read the page through the link once its maker does")
			}
			if _, since := sinceOf(t, db, ctx, page.ID, carl.ID); since == nil || since.Before(gap) {
				t.Errorf("carl begins to read the page through the link from %v; want after %v", since, gap)
			}
			_, since := sinceOf(t, db, ctx, space.ID, carl.ID)
			switch {
			case readSpace && !sameSince(since, spaceSince):
				t.Errorf("carl read the space since %v; once the maker of the link reads more, the lookup tells %v", spaceSince, since)
			case !readSpace && (since == nil || since.Before(gap)):
				t.Errorf("carl begins to read the space through the link from %v; want after %v", since, gap)
			}
		})
	}
}

// The way of M8 gives what the link gives a later reader: its maker's choice of the whole history while it manages the
// object.
func TestWhoTookALinkGetsItsHistoryWhenItsMakerReadsMore(t *testing.T) {
	db, ctx := setup(t)
	space, _, page, _ := t67Space(t, db, ctx)
	if err := db.SetGrant(ctx, space.ID, admin, ToPerson, dora.ID, RoleManage); err != nil {
		t.Fatal(err)
	}
	g, err := db.CreateGroup(ctx, admin, "Kept", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SetEntries(ctx, page.ID, admin, ToGroup, g.ID, entries(ActRead, Deny), true); err != nil {
		t.Fatal(err)
	}
	if err := db.SetMember(ctx, admin, g.ID, dora.ID, true); err != nil {
		t.Fatal(err)
	}
	l, _, err := db.CreateLink(WithHistory(asPerson(dora), dora.ID), space.ID, Actor{ID: dora.ID}, NewLink{Mode: LinkComment})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.UseLink(ctx, l.ID, carl.ID); err != nil {
		t.Fatal(err)
	}
	if may(t, db, ctx, page.ID, carl.ID, ActRead) {
		t.Fatal("carl reads the page dora is kept from")
	}
	if err := db.SetMember(ctx, admin, g.ID, dora.ID, false); err != nil {
		t.Fatal(err)
	}
	if !may(t, db, ctx, page.ID, carl.ID, ActRead) {
		t.Fatal("carl does not read the page through the link")
	}
	if _, since := sinceOf(t, db, ctx, page.ID, carl.ID); since != nil {
		t.Errorf("dora gave the whole history along on her link and manages the space; carl reads the page from %v", since)
	}
}

// N21: a no kept on a link holds when it is taken also once its maker no longer manages the object: it only narrows.
// The setting of the tenant gives the history; the no of the link wins over it.
func TestANoOnALinkHoldsWithoutManaging(t *testing.T) {
	db, ctx := setup(t)
	space, _ := db.CreateCollection(ctx, anna, "Space", "")
	page, _ := db.CreatePage(ctx, anna, "Plan", space.ID)
	if err := db.SetGrant(ctx, space.ID, admin, ToPerson, dora.ID, RoleManage); err != nil {
		t.Fatal(err)
	}
	l, _, err := db.CreateLink(WithHistoryChoice(asPerson(dora), dora.ID, false), page.ID, Actor{ID: dora.ID}, NewLink{Mode: LinkComment})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SetEntries(ctx, space.ID, admin, ToPerson, dora.ID, entries(ActRead, Allow, ActComment, Allow, ActShare, Allow), true); err != nil {
		t.Fatal(err)
	}
	actx, actor := asAdmin()
	if err := db.SetHistorySetting(actx, actor, true); err != nil {
		t.Fatal(err)
	}
	if err := db.UseLink(ctx, l.ID, carl.ID); err != nil {
		t.Fatal(err)
	}
	if !sinceNow(t, db, ctx, page.ID, carl.ID) {
		t.Error("dora said no on her link; carl took it after she stopped managing the page and reads it with the history")
	}
}

// N25: the way of M8 asks the link that lends reading, as object_decide does: a live one that lends it (comment or
// edit). Carl took two links of dora on the space; the one with the whole history has expired, or only shows (read), and
// the one that lends reading says no. The other must not give him the history, also when it sorts first.
func TestOnlyTheLinkThatLendsGivesHistoryWhenItsMakerReadsMore(t *testing.T) {
	for name, set := range map[string]string{
		"expired": "expires = now() - interval '1 hour'",
		"read":    "mode = 'read'",
	} {
		t.Run(name, func(t *testing.T) {
			db, ctx := setup(t)
			space, _, page, _ := t67Space(t, db, ctx)
			if err := db.SetGrant(ctx, space.ID, admin, ToPerson, dora.ID, RoleManage); err != nil {
				t.Fatal(err)
			}
			g, err := db.CreateGroup(ctx, admin, "Kept", "", "")
			if err != nil {
				t.Fatal(err)
			}
			if err := db.SetEntries(ctx, page.ID, admin, ToGroup, g.ID, entries(ActRead, Deny), true); err != nil {
				t.Fatal(err)
			}
			if err := db.SetMember(ctx, admin, g.ID, dora.ID, true); err != nil {
				t.Fatal(err)
			}
			var links []string
			for range 2 {
				l, _, err := db.CreateLink(WithHistoryChoice(asPerson(dora), dora.ID, false), space.ID, Actor{ID: dora.ID}, NewLink{Mode: LinkComment})
				if err != nil {
					t.Fatal(err)
				}
				if err := db.UseLink(ctx, l.ID, carl.ID); err != nil {
					t.Fatal(err)
				}
				links = append(links, l.ID)
			}
			// The one that sorts first gives the whole history but lends no reading; the other lends it and says no.
			if _, err := db.pool.Exec(ctx, "UPDATE share_links SET history = true, "+set+" WHERE id = $1", min(links[0], links[1])); err != nil {
				t.Fatal(err)
			}
			if err := db.SetMember(ctx, admin, g.ID, dora.ID, false); err != nil {
				t.Fatal(err)
			}
			if !sinceNow(t, db, ctx, page.ID, carl.ID) {
				t.Errorf("the %s link of dora with the whole history gave it to carl; the link that lends reading says no", name)
			}
		})
	}
}
