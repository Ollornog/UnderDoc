// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"fmt"
	"math/rand/v2"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Ollornog/UnderDoc/internal/account"
)

// sinceOf returns what read_since tells of an account on an object by the rows alone: whether a row holds, and its
// moment, nil for the whole history.
func sinceOf(t *testing.T, db *DB, ctx context.Context, objectID, accountID string) (bool, *time.Time) {
	t.Helper()
	var found *bool
	var since *time.Time
	if err := db.pool.QueryRow(ctx, "SELECT r.found, r.since FROM read_since_of($1, $2) r", objectID, accountID).Scan(&found, &since); err != nil {
		t.Fatal(err)
	}
	return found != nil && *found, since
}

// clock returns the moment of the database clock, outside any transaction of a change.
func clock(t *testing.T, db *DB, ctx context.Context) time.Time {
	t.Helper()
	var now time.Time
	if err := db.pool.QueryRow(ctx, "SELECT clock_timestamp()").Scan(&now); err != nil {
		t.Fatal(err)
	}
	return now
}

// TestReadSinceFollowsAModel is the reference of the horizon per account (T-67): random sequences of changes of rights,
// made through the functions that make them (entries of every kind, the inheritance, moves, local groups joined and left,
// groups put inside others and taken out, archived and restored, groups of the sign-in, links taken and revoked, accounts
// locked and unlocked), and after every step, for every account and every object, the model knows the moment the
// account began to read it without a break, by object_decide alone. Where the account reads it and does not manage it,
// the lookup must tell exactly that moment; where it began to read at this step, a moment of this step, or the whole
// history where the step gave it along.
func TestReadSinceFollowsAModel(t *testing.T) {
	// UNDERDOC_T67_SEEDS runs more sequences, from a first seed: "<from>:<count>".
	from, count := uint64(0), uint64(16)
	if s := os.Getenv("UNDERDOC_T67_SEEDS"); s != "" {
		if _, err := fmt.Sscanf(s, "%d:%d", &from, &count); err != nil {
			t.Fatal(err)
		}
	}
	for seed := from; seed < from+count; seed++ {
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			readSinceModel(t, seed, 40)
		})
	}
}

func readSinceModel(t *testing.T, seed uint64, steps int) {
	db, ctx := setup(t)
	rng := rand.New(rand.NewPCG(seed, 67))
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := db.pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	pick := func(list []string) string { return list[rng.IntN(len(list))] }
	// Accounts: persons of the gate, some with groups of the sign-in, and two service accounts.
	var accounts []string
	synced := map[string][]string{}
	for i := range 10 {
		id := fmt.Sprintf("r%d", i)
		accounts = append(accounts, id)
		var groups []string
		if rng.IntN(2) == 0 {
			groups = append(groups, "Sync0")
		}
		if rng.IntN(3) == 0 {
			groups = append(groups, "Sync1")
		}
		synced[id] = groups
		if err := db.SeeAccount(ctx, account.User{ID: id, Login: id, Name: id, Groups: groups}); err != nil {
			t.Fatal(err)
		}
		if i >= 8 {
			exec("UPDATE accounts SET service = true WHERE id = $1", id)
		}
	}
	for _, u := range []account.User{{ID: "r10", Login: "r10", Name: "r10", Groups: []string{"Sync1"}}} {
		if err := db.SeeAccount(ctx, u); err != nil {
			t.Fatal(err)
		}
		synced[u.ID] = u.Groups
		accounts = append(accounts, u.ID)
	}
	accounts = append(accounts, bob.ID, carl.ID, dora.ID)
	var groups []string
	for i := range 4 {
		g, err := db.CreateGroup(ctx, admin, fmt.Sprintf("Local%d", i), "", "")
		if err != nil {
			t.Fatal(err)
		}
		groups = append(groups, g.ID)
	}
	for _, name := range []string{"Sync0", "Sync1"} {
		var id string
		if err := db.pool.QueryRow(ctx, "SELECT id FROM groups WHERE name = $1", name).Scan(&id); err != nil {
			t.Fatal(err)
		}
		groups = append(groups, id)
	}
	// Objects: two spaces with folders and pages, some of other owners.
	var objects, places []string
	for s := range 2 {
		space, err := db.CreateCollection(ctx, anna, fmt.Sprintf("Space %d", s), "")
		if err != nil {
			t.Fatal(err)
		}
		objects = append(objects, space.ID)
		places = append(places, space.ID)
		for f := range 2 {
			folder, err := db.CreateFolder(ctx, anna, fmt.Sprintf("Folder %d", f), space.ID)
			if err != nil {
				t.Fatal(err)
			}
			sub, err := db.CreateFolder(ctx, anna, "Inner", folder.ID)
			if err != nil {
				t.Fatal(err)
			}
			objects = append(objects, folder.ID, sub.ID)
			places = append(places, folder.ID, sub.ID)
			for p := range 2 {
				parent := folder.ID
				if p == 1 {
					parent = sub.ID
				}
				page, err := db.CreatePage(ctx, anna, fmt.Sprintf("Page %d", p), parent)
				if err != nil {
					t.Fatal(err)
				}
				objects = append(objects, page.ID)
			}
		}
	}
	for _, o := range objects[1:] {
		if rng.IntN(5) == 0 {
			exec("UPDATE objects SET owner = $2 WHERE id = $1", o, pick(accounts))
		}
	}
	// The model: when each account began to read each object, nil for the whole history.
	type pair struct{ account, object string }
	began := map[pair]*time.Time{}
	reads := func() map[pair]bool {
		out := map[pair]bool{}
		for _, o := range objects {
			var ids []string
			if err := db.pool.QueryRow(ctx, "SELECT object_readers($1)", o).Scan(&ids); err != nil {
				t.Fatal(err)
			}
			for _, a := range ids {
				out[pair{a, o}] = true
			}
		}
		return out
	}
	for p := range reads() {
		began[p] = nil
	}
	links := []string{}
	// The makers of links taken: the changes of one account pick one of them every other time, so that whoever took a
	// link sees what its maker's change lends (M8).
	var makers []string
	subject := func(list []string) string {
		if len(makers) > 0 && rng.IntN(2) == 0 {
			if m := pick(makers); slices.Contains(list, m) {
				return m
			}
		}
		return pick(list)
	}
	history := func(c context.Context) context.Context {
		if rng.IntN(3) == 0 {
			return WithHistory(c, anna.ID)
		}
		return c
	}
	actions := []string{ActRead, ActRead, ActRead, ActShare, ActManage}
	values := []string{Allow, Allow, Deny, Inherit}
	for step := range steps {
		var what string
		gave := false
		t0 := clock(t, db, ctx)
		var err error
		switch rng.IntN(15) {
		case 0, 1:
			o, a, v := pick(objects), pick(actions), pick(values)
			c := history(ctx)
			gave = c != ctx
			kind, who := ToPerson, pick(accounts)
			switch rng.IntN(5) {
			case 0, 1:
				kind, who = ToGroup, pick(groups)
			case 2:
				// No choice kept on an entry of the tenant: whoever reads through it later begins from a moment, as the
				// setting of the tenant (off) says, which the model knows (the choice: TestTheChoiceOnATenantEntry...).
				kind, who, c, gave = ToTenant, "", ctx, false
			case 3:
				kind, who, v = ToAgents, "", pick([]string{Deny, Inherit})
			}
			e := entries(a, v)
			if kind != ToAgents && v != Deny && rng.IntN(3) == 0 {
				// What a link of its own needs (M8): reading, commenting and sharing.
				a, e = "read+comment+share", entries(ActRead, v, ActComment, v, ActShare, v)
			}
			what = fmt.Sprintf("entry %s %s %s=%s on %s", kind, who, a, v, o)
			err = db.SetEntries(c, o, admin, kind, who, e, rng.IntN(2) == 0)
		case 2:
			o := pick(objects[1:])
			c := history(ctx)
			gave = c != ctx
			on := rng.IntN(2) == 0
			what = fmt.Sprintf("inherit %v on %s", on, o)
			err = db.SetInherit(c, o, admin, on)
		case 3:
			o, to := pick(objects[1:]), pick(places)
			c := history(ctx)
			gave = c != ctx
			what = fmt.Sprintf("move %s into %s", o, to)
			_, err = db.Move(c, o, anna.ID, to, "")
		case 4, 5:
			g, a, on := pick(groups[:4]), subject(accounts), rng.IntN(3) > 0
			c := history(ctx)
			gave = c != ctx
			what = fmt.Sprintf("member %s in %s: %v", a, g, on)
			err = db.SetMember(c, admin, g, a, on)
		case 6:
			g, m, on := pick(groups[:4]), pick(groups), rng.IntN(2) == 0
			c := history(ctx)
			gave = c != ctx
			what = fmt.Sprintf("group %s in %s: %v", m, g, on)
			err = db.SetSubgroup(c, admin, g, m, on)
		case 7:
			g := pick(groups[:4])
			if rng.IntN(2) == 0 {
				what = "archive " + g
				err = db.ArchiveGroup(ctx, admin, g)
			} else {
				what = "restore " + g
				err = db.RestoreGroup(ctx, admin, g)
			}
		case 8:
			a := subject(accounts[:11])
			var gs []string
			for _, name := range []string{"Sync0", "Sync1"} {
				if rng.IntN(2) == 0 {
					gs = append(gs, name)
				}
			}
			what = fmt.Sprintf("sign-in of %s with %v", a, gs)
			err = db.SeeAccount(ctx, account.User{ID: a, Login: a, Name: a, Groups: gs})
		case 9:
			// Links of anna, and of the accounts whose rights the steps change (review by the team server, M8): a link
			// lends what its maker may read, so a group its maker leaves opens to whoever took it what the group was
			// denied. Where no account may make one, the step changes nothing.
			o, maker, mode := pick(objects), anna.ID, pick([]string{LinkComment, LinkEdit})
			var l Link
			if rng.IntN(3) > 0 {
				// One of the accounts that may make it, if any.
				for _, i := range rng.Perm(len(accounts)) {
					maker = accounts[i]
					if l, _, err = db.CreateLink(ctx, o, Actor{ID: maker}, NewLink{Mode: LinkComment}); err == nil {
						break
					}
				}
			} else {
				l, _, err = db.CreateLink(ctx, o, Actor{ID: maker}, NewLink{Mode: mode})
			}
			what = fmt.Sprintf("link of %s on %s", maker, o)
			if err == nil {
				links = append(links, l.ID)
				makers = append(makers, maker)
				a := pick(accounts)
				what = fmt.Sprintf("link of %s on %s taken by %s", maker, o, a)
				err = db.UseLink(ctx, l.ID, a)
			}
		case 10:
			if len(links) == 0 {
				continue
			}
			l := pick(links)
			if rng.IntN(2) == 0 {
				what = "link revoked " + l
				_, err = db.RevokeLink(ctx, l, admin)
			} else {
				a := pick(accounts)
				what = fmt.Sprintf("link %s taken by %s", l, a)
				err = db.UseLink(ctx, l, a)
			}
		case 11:
			a, lock := subject(accounts), rng.IntN(2) == 0
			what = fmt.Sprintf("%s locked %v", a, lock)
			_, err = db.SetLocked(ctx, a, lock, anna.ID)
		case 12:
			o, to := pick(objects), pick(accounts)
			what = fmt.Sprintf("%s given to %s", o, to)
			err = db.TransferOwner(asPerson(anna), o, admin, to)
		case 13:
			id := fmt.Sprintf("n%d", step)
			var gs []string
			if rng.IntN(2) == 0 {
				gs = append(gs, pick([]string{"Sync0", "Sync1"}))
			}
			what = fmt.Sprintf("new account %s with %v", id, gs)
			err = db.SeeAccount(ctx, account.User{ID: id, Login: id, Name: id, Groups: gs})
			accounts = append(accounts, id)
		default:
			// Service accounts turned into persons by the start (they have no ID of the gate), or one made a service
			// account again, which only narrows.
			if rng.IntN(2) == 0 {
				what = "service accounts turned into persons"
				err = db.SetServiceAccounts(ctx, nil)
			} else {
				a := subject(accounts[:11])
				what = a + " made a service account"
				exec("UPDATE accounts SET service = true WHERE id = $1", a)
			}
		}
		t1 := clock(t, db, ctx)
		now := map[pair]bool{}
		rows, qerr := db.pool.Query(ctx, `SELECT x.o, x.a, (object_decide(x.o, x.a, 'manage', false, true)).allowed, r.since
			FROM (SELECT o, unnest(object_readers(o)) AS a FROM unnest($1::text[]) o) x, LATERAL read_since_of(x.o, x.a) r`, objects)
		if qerr != nil {
			t.Fatal(qerr)
		}
		type seen struct {
			manages bool
			since   *time.Time
		}
		got := map[pair]seen{}
		var p pair
		var s seen
		if _, qerr := pgx.ForEachRow(rows, []any{&p.object, &p.account, &s.manages, &s.since}, func() error {
			now[p] = true
			got[p] = s
			return nil
		}); qerr != nil {
			t.Fatal(qerr)
		}
		for p := range began {
			if !now[p] {
				delete(began, p)
			}
		}
		for p := range now {
			manages, since := got[p].manages, got[p].since
			want, before := began[p]
			switch {
			case before:
				if !sameSince(since, want) && !manages {
					t.Errorf("step %d (%s, err %v): %s read %s since %v, the lookup tells %v", step, what, err, p.account, p.object, want, since)
				}
			case since == nil && gave:
				began[p] = nil
			case since == nil || since.Before(t0) || since.After(t1):
				if !manages {
					t.Errorf("step %d (%s, err %v): %s began to read %s now, the lookup tells %v", step, what, err, p.account, p.object, since)
				}
				began[p] = &t0
			default:
				began[p] = since
			}
		}
		if t.Failed() {
			return
		}
	}
}

// t67Space is a space anna owns with a folder and a page in it, and versions "old" and "new" of the page, the one
// written before the moment mid and the other after it.
func t67Space(t *testing.T, db *DB, ctx context.Context) (space, folder, page Object, mid time.Time) {
	t.Helper()
	space, _ = db.CreateCollection(ctx, anna, "Space", "")
	folder, _ = db.CreateFolder(ctx, anna, "Folder", space.ID)
	page, _ = db.CreatePage(ctx, anna, "Page", folder.ID)
	if _, err := db.AddBlock(ctx, page.ID, anna.ID, "", "old"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(5 * time.Millisecond)
	mid = clock(t, db, ctx)
	time.Sleep(5 * time.Millisecond)
	return space, folder, page, mid
}

// The trap of the model (T-67, point 3 of the team server): carl reads the page by an entry of his own, from a moment
// or with the whole history; an entry above lets him read the space as well, later. The row written for the space must
// not hide from him what he read in the page before.
func TestWhoReadBelowKeepsItWhenTheSpaceOpens(t *testing.T) {
	for _, history := range []bool{false, true} {
		t.Run(fmt.Sprint(history), func(t *testing.T) {
			db, ctx := setup(t)
			space, _, page, _ := t67Space(t, db, ctx)
			give := ctx
			if history {
				give = WithHistory(ctx, anna.ID)
			}
			if err := db.SetGrant(give, page.ID, admin, ToPerson, carl.ID, RoleEdit); err != nil {
				t.Fatal(err)
			}
			_, before := sinceOf(t, db, ctx, page.ID, carl.ID)
			if (before == nil) != history {
				t.Fatalf("carl began to read the page from %v, with the history %v", before, history)
			}
			time.Sleep(5 * time.Millisecond)
			if err := db.SetGrant(ctx, space.ID, admin, ToPerson, carl.ID, RoleRead); err != nil {
				t.Fatal(err)
			}
			if _, after := sinceOf(t, db, ctx, page.ID, carl.ID); !sameSince(before, after) {
				t.Errorf("carl read the page since %v; once the space opened, the lookup tells %v", before, after)
			}
			if !began(t, db, ctx, space.ID, carl.ID) {
				t.Error("carl began to read the space with the whole history")
			}
		})
	}
}

// A row above a level that does not inherit holds nothing below it (T-67): carl reads the space from a moment, and a
// folder that breaks the inheritance with the whole history, which its manager gave him.
func TestARowAboveABreakHoldsNothingBelowIt(t *testing.T) {
	db, ctx := setup(t)
	space, folder, page, _ := t67Space(t, db, ctx)
	if err := db.SetGrant(ctx, space.ID, admin, ToPerson, carl.ID, RoleRead); err != nil {
		t.Fatal(err)
	}
	if !began(t, db, ctx, space.ID, carl.ID) {
		t.Fatal("carl began to read the space with the whole history")
	}
	if err := db.SetInherit(ctx, folder.ID, admin, false); err != nil {
		t.Fatal(err)
	}
	if err := db.SetGrant(ctx, folder.ID, admin, ToPerson, carl.ID, RoleNone); err != nil {
		t.Fatal(err)
	}
	if may(t, db, ctx, page.ID, carl.ID, ActRead) {
		t.Fatal("carl still reads the folder")
	}
	if _, err := db.pool.Exec(ctx, "DELETE FROM read_since WHERE object <> $1", space.ID); err != nil {
		t.Fatal(err)
	}
	if err := db.SetGrant(WithHistory(ctx, anna.ID), folder.ID, admin, ToPerson, carl.ID, RoleRead); err != nil {
		t.Fatal(err)
	}
	if found, since := sinceOf(t, db, ctx, page.ID, carl.ID); since != nil {
		t.Errorf("anna gave carl the whole history of the folder, which breaks the inheritance; the lookup tells %v %v", found, since)
	}
}

// Losing and gaining reading again is a new beginning (T-67): a row kept from an earlier time of reading below must not
// give back what was written while the account did not read.
func TestReadingAgainBeginsAnew(t *testing.T) {
	db, ctx := setup(t)
	space, folder, page, _ := t67Space(t, db, ctx)
	if err := db.SetGrant(ctx, folder.ID, admin, ToPerson, carl.ID, RoleEdit); err != nil {
		t.Fatal(err)
	}
	_, first := sinceOf(t, db, ctx, page.ID, carl.ID)
	if err := db.SetGrant(ctx, folder.ID, admin, ToPerson, carl.ID, RoleNone); err != nil {
		t.Fatal(err)
	}
	time.Sleep(5 * time.Millisecond)
	gap := clock(t, db, ctx)
	time.Sleep(5 * time.Millisecond)
	if err := db.SetGrant(ctx, space.ID, admin, ToPerson, carl.ID, RoleEdit); err != nil {
		t.Fatal(err)
	}
	_, again := sinceOf(t, db, ctx, page.ID, carl.ID)
	if again == nil || again.Before(gap) {
		t.Errorf("carl read since %v, stopped, and reads again from %v; want after %v", first, again, gap)
	}
}

// Breaking the inheritance keeps the moment of who reads on (T-67): the row above it no longer holds for it, so the
// moment is written on it.
func TestBreakingTheInheritanceKeepsTheMoment(t *testing.T) {
	db, ctx := setup(t)
	space, folder, page, _ := t67Space(t, db, ctx)
	if err := db.SetGrant(ctx, space.ID, admin, ToPerson, carl.ID, RoleRead); err != nil {
		t.Fatal(err)
	}
	_, before := sinceOf(t, db, ctx, page.ID, carl.ID)
	if before == nil {
		t.Fatal("carl began to read with no moment")
	}
	if err := db.SetInherit(ctx, folder.ID, admin, false); err != nil {
		t.Fatal(err)
	}
	if _, after := sinceOf(t, db, ctx, page.ID, carl.ID); !sameSince(before, after) {
		t.Errorf("carl read since %v; after the folder broke the inheritance the lookup tells %v", before, after)
	}
}

// An unlocked account read nothing while it was locked (T-67): it begins anew.
func TestAnUnlockedAccountBeginsAnew(t *testing.T) {
	db, ctx := setup(t)
	space, _, page, mid := t67Space(t, db, ctx)
	if err := db.SetGrant(ctx, space.ID, admin, ToTenant, "", RoleRead); err != nil {
		t.Fatal(err)
	}
	forgetReads(t, db, ctx)
	if _, err := db.SetLocked(ctx, carl.ID, true, anna.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.SetLocked(ctx, carl.ID, false, anna.ID); err != nil {
		t.Fatal(err)
	}
	if _, since := sinceOf(t, db, ctx, page.ID, carl.ID); since == nil || since.Before(mid) {
		t.Errorf("carl, unlocked, reads the page since %v", since)
	}
	if _, since := sinceOf(t, db, ctx, page.ID, dora.ID); since != nil {
		t.Errorf("dora, who read all along, reads since %v", since)
	}
}

// An agents' ceiling below where a service account reads (T-67): turned into a person, it begins to read below the
// ceiling now, not from when it began to read above it.
func TestAServiceAccountTurnedIntoAPersonBeginsBelowTheCeiling(t *testing.T) {
	db, ctx := setup(t)
	space, folder, page, _ := t67Space(t, db, ctx)
	bot, err := db.BindGate(ctx, account.User{RemoteID: "6703", Login: "bot", Name: "Bot", Kind: account.KindService, AuthKind: account.AuthSession})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SetEntries(ctx, space.ID, admin, ToPerson, bot.ID, entries(ActRead, Allow), true); err != nil {
		t.Fatal(err)
	}
	if err := db.SetEntries(ctx, folder.ID, admin, ToAgents, "", entries(ActRead, Deny), true); err != nil {
		t.Fatal(err)
	}
	if may(t, db, ctx, page.ID, bot.ID, ActRead) || !may(t, db, ctx, space.ID, bot.ID, ActRead) {
		t.Fatal("the service account reads below the agents' ceiling, or not the space")
	}
	time.Sleep(5 * time.Millisecond)
	flip := clock(t, db, ctx)
	if _, err := db.BindGate(ctx, account.User{RemoteID: "6703", Login: "bot", Name: "Bot", Kind: account.KindPerson, AuthKind: account.AuthSession}); err != nil {
		t.Fatal(err)
	}
	if _, since := sinceOf(t, db, ctx, page.ID, bot.ID); since == nil || since.Before(flip) {
		t.Errorf("turned into a person, it reads the page below the ceiling since %v, want from %v", since, flip)
	}
}

// A service account turned into a person begins to read what it was kept from (T-67): the tenant's allow, and below an
// agents' ceiling, also where a folder breaks the inheritance.
func TestAServiceAccountTurnedIntoAPersonBeginsAnew(t *testing.T) {
	db, ctx := setup(t)
	space, folder, page, mid := t67Space(t, db, ctx)
	if err := db.SetGrant(ctx, space.ID, admin, ToTenant, "", RoleRead); err != nil {
		t.Fatal(err)
	}
	bot, err := db.BindGate(ctx, account.User{RemoteID: "6701", Login: "bot", Name: "Bot", Kind: account.KindService, AuthKind: account.AuthSession})
	if err != nil {
		t.Fatal(err)
	}
	// The bot reads the folder by an entry of its own, but an agents' ceiling above keeps it out.
	if err := db.SetEntries(ctx, folder.ID, admin, ToPerson, bot.ID, entries(ActRead, Allow), true); err != nil {
		t.Fatal(err)
	}
	if err := db.SetEntries(ctx, space.ID, admin, ToAgents, "", entries(ActRead, Deny), true); err != nil {
		t.Fatal(err)
	}
	if may(t, db, ctx, page.ID, bot.ID, ActRead) {
		t.Fatal("the service account reads below the agents' ceiling")
	}
	if _, err := db.BindGate(ctx, account.User{RemoteID: "6701", Login: "bot", Name: "Bot", Kind: account.KindPerson, AuthKind: account.AuthSession}); err != nil {
		t.Fatal(err)
	}
	if !may(t, db, ctx, page.ID, bot.ID, ActRead) {
		t.Fatal("the person does not read the page")
	}
	if _, since := sinceOf(t, db, ctx, page.ID, bot.ID); since == nil || since.Before(mid) {
		t.Errorf("turned into a person, it reads the page since %v", since)
	}
}

// Taking the agents' ceiling away lets service accounts read, also below a break of the inheritance (T-67).
func TestTheAgentsCeilingTakenAwayBeginsAnew(t *testing.T) {
	db, ctx := setup(t)
	space, folder, page, mid := t67Space(t, db, ctx)
	bot, err := db.BindGate(ctx, account.User{RemoteID: "6701", Login: "bot", Name: "Bot", Kind: account.KindService, AuthKind: account.AuthSession})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SetInherit(ctx, folder.ID, admin, false); err != nil {
		t.Fatal(err)
	}
	if err := db.SetEntries(ctx, folder.ID, admin, ToPerson, bot.ID, entries(ActRead, Allow), true); err != nil {
		t.Fatal(err)
	}
	if err := db.SetEntries(ctx, space.ID, admin, ToAgents, "", entries(ActRead, Deny), true); err != nil {
		t.Fatal(err)
	}
	forgetReads(t, db, ctx)
	if err := db.SetEntries(ctx, space.ID, admin, ToAgents, "", entries(ActRead, Inherit), true); err != nil {
		t.Fatal(err)
	}
	if !may(t, db, ctx, page.ID, bot.ID, ActRead) {
		t.Fatal("the service account does not read the page")
	}
	if _, since := sinceOf(t, db, ctx, page.ID, bot.ID); since == nil || since.Before(mid) {
		t.Errorf("with the ceiling taken away, it reads the page since %v", since)
	}
}

// The ownership given to a service account: it reads it from now on and, as an agent, never manages it (T-67).
func TestAnOwnerThatDoesNotManageBeginsAnew(t *testing.T) {
	db, ctx := setup(t)
	_, _, page, mid := t67Space(t, db, ctx)
	bot, err := db.BindGate(ctx, account.User{RemoteID: "6701", Login: "bot", Name: "Bot", Kind: account.KindService, AuthKind: account.AuthSession})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.TransferOwner(asPerson(anna), page.ID, admin, bot.ID); err != nil {
		t.Fatal(err)
	}
	if may(t, db, ctx, page.ID, bot.ID, ActManage) || !may(t, db, ctx, page.ID, bot.ID, ActRead) {
		t.Fatal("the service account manages the page it owns, or does not read it")
	}
	if h, err := db.Horizon(ctx, page.ID, bot.ID); err != nil || h.Before(mid) {
		t.Errorf("the service account that owns the page sees it from %v: %v", h, err)
	}
	if h, err := db.Horizon(ctx, page.ID, anna.ID); err != nil || !h.IsZero() {
		t.Errorf("anna, who keeps edit but no longer owns it, sees it from %v: %v", h, err)
	}
}
