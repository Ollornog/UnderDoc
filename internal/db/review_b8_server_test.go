// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/pagekind"
)

// The review of B-8 by the team server (2026-12-14). Each test is the attack the finding describes.

// waitForLock waits until some transaction of the database waits for a lock, at most five seconds.
func waitForLock(t *testing.T, db *DB) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		var waiting bool
		if err := db.pool.QueryRow(inMain(), "SELECT EXISTS (SELECT 1 FROM pg_locks WHERE NOT granted)").Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("nothing waits for a lock")
}

// parentOf returns the parent of an object as the database holds it.
func parentOf(t *testing.T, db *DB, objectID string) string {
	t.Helper()
	var parent string
	if err := db.pool.QueryRow(inMain(), "SELECT coalesce(parent, '') FROM objects WHERE id = $1", objectID).Scan(&parent); err != nil {
		t.Fatal(err)
	}
	return parent
}

// Finding M1: a move read the object before its transaction and decided on that place. Meanwhile anna moves the page
// from P into Q, where bob reads nothing; bob, who edits in P, reorders it in P as he saw it. His move waited for anna's,
// then set the parent without a condition: the page went back into P, without the lock of moves, the check for a loop,
// delete in Q or create in P. Now the move decides on the place it finds under its lock.
func TestAMoveDecidesOnThePlaceItLocked(t *testing.T) {
	db, ctx := setup(t)
	space, _ := db.CreateCollection(ctx, anna, "Space", "")
	p, _ := db.CreateFolder(ctx, anna, "P", space.ID)
	q, _ := db.CreateFolder(ctx, anna, "Q", space.ID)
	page, _ := db.CreatePage(ctx, anna, "Plan", p.ID)
	other, _ := db.CreatePage(ctx, anna, "Other", p.ID)
	if err := db.SetInherit(ctx, q.ID, admin, false); err != nil {
		t.Fatal(err)
	}
	if err := db.SetGrant(ctx, space.ID, admin, ToPerson, bob.ID, RoleRead); err != nil {
		t.Fatal(err)
	}
	if err := db.SetGrant(ctx, p.ID, admin, ToPerson, bob.ID, RoleEdit); err != nil {
		t.Fatal(err)
	}
	// anna's move of the page into Q, as Move runs it, until just before its commit.
	tx, err := db.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := lockMoves(ctx, tx); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "SELECT 1 FROM objects WHERE id = ANY ($1::text[]) ORDER BY id FOR NO KEY UPDATE", []string{page.ID, q.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "UPDATE objects SET parent = $2 WHERE id = $1", page.ID, q.ID); err != nil {
		t.Fatal(err)
	}
	// bob reorders the page in P, after Other, as he sees it.
	done := make(chan error, 1)
	go func() {
		_, err := db.Move(asPerson(bob), page.ID, bob.ID, p.ID, other.ID)
		done <- err
	}()
	waitForLock(t, db)
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if moved := <-done; moved == nil {
		t.Error("bob's reordering in P took the page out of Q, where he may delete nothing")
	}
	if got := parentOf(t, db, page.ID); got != q.ID {
		t.Errorf("the page lies in %q, not in Q where anna moved it", got)
	}
}

// The same with a move bob may make: he moves the page from P into R, while anna moved it into Q. His move decides again
// from Q, where he may not delete it, instead of taking it from Q unchecked.
func TestAMoveFromAPlaceLeftMeanwhileDecidesAgain(t *testing.T) {
	db, ctx := setup(t)
	space, _ := db.CreateCollection(ctx, anna, "Space", "")
	p, _ := db.CreateFolder(ctx, anna, "P", space.ID)
	q, _ := db.CreateFolder(ctx, anna, "Q", space.ID)
	r, _ := db.CreateFolder(ctx, anna, "R", space.ID)
	page, _ := db.CreatePage(ctx, anna, "Plan", p.ID)
	for _, f := range []Object{p, r} {
		if err := db.SetGrant(ctx, f.ID, admin, ToPerson, bob.ID, RoleEdit); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.SetGrant(ctx, space.ID, admin, ToPerson, bob.ID, RoleRead); err != nil {
		t.Fatal(err)
	}
	tx, err := db.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := lockMoves(ctx, tx); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "UPDATE objects SET parent = $2 WHERE id = $1", page.ID, q.ID); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := db.Move(asPerson(bob), page.ID, bob.ID, r.ID, "")
		done <- err
	}()
	waitForLock(t, db)
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if moved := <-done; !errors.Is(moved, ErrNotAllowed) {
		t.Errorf("bob moved the page out of Q, where he only reads: %v", moved)
	}
	if got := parentOf(t, db, page.ID); got != q.ID {
		t.Errorf("the page lies in %q, not in Q", got)
	}
}

// Finding N6: moving a folder into private notes locks its tree FOR UPDATE; someone writing below at that moment can
// deadlock with it, and the database refuses one of the two. The move answered that as an internal error (500); it is
// ErrTryAgain now (409, "try again"), and nothing of it was kept.
func TestADeadlockedMoveSaysTryAgain(t *testing.T) {
	db := open(t)
	ctx := inMain()
	team, _ := db.createShared(ctx, anna, "Team")
	folder, _ := db.CreateFolder(ctx, anna, "Drafts", team.ID)
	deep, _ := db.CreatePage(ctx, anna, "November", folder.ID)
	notes := myNotes(t, db, anna.ID)
	// The database refuses whichever of the two finds the deadlock; that is the move when the write starts waiting within
	// a second after it (deadlock_timeout). On a slow machine the write may be refused instead: then it is set up again.
	var moved error
	for round := 0; ; round++ {
		if round == 5 {
			t.Fatal("the move was never the one refused")
		}
		refused, err := deadlockAMove(ctx, t, db, folder.ID, deep.ID, notes.ID)
		if err != nil {
			t.Fatal(err)
		}
		if refused == nil {
			// The write was refused and the move went through: back, and again.
			if _, err := db.Move(ctx, folder.ID, anna.ID, team.ID, ""); err != nil {
				t.Fatal(err)
			}
			continue
		}
		moved = refused
		break
	}
	if !errors.Is(moved, ErrTryAgain) {
		t.Errorf("a deadlocked move = %v, want ErrTryAgain", moved)
	}
	if got := parentOf(t, db, folder.ID); got != team.ID {
		t.Errorf("the refused move left the folder in %q", got)
	}
	// Done again, it works.
	if _, err := db.Move(ctx, folder.ID, anna.ID, notes.ID, ""); err != nil {
		t.Errorf("the move done again: %v", err)
	}
}

// deadlockAMove moves folder into notes while a write below (a transaction that holds the key of deep, as a new block
// does) then asks for folder itself, which the move locked first. The move waits for deep in lockTree, the write for the
// move: a deadlock. It returns what the move answered, nil when the database refused the write instead.
func deadlockAMove(ctx context.Context, t *testing.T, db *DB, folder, deep, notes string) (error, error) {
	t.Helper()
	tx, err := db.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, "SELECT 1 FROM objects WHERE id = $1 FOR KEY SHARE", deep); err != nil {
		return nil, err
	}
	done := make(chan error, 1)
	go func() {
		_, err := db.Move(ctx, folder, anna.ID, notes, "")
		done <- err
	}()
	waitForLock(t, db)
	wrote := make(chan error, 1)
	go func() {
		_, err := tx.Exec(ctx, "SELECT 1 FROM objects WHERE id = $1 FOR SHARE", folder)
		wrote <- err
	}()
	// One of the two is refused. When it is the write, the move waits until its transaction ends; when it is the move,
	// the write gets the key once the move gave way.
	if err := <-wrote; err != nil {
		_ = tx.Rollback(ctx)
		if moved := <-done; moved != nil {
			return nil, moved
		}
		return nil, nil
	}
	moved := <-done
	if moved == nil {
		return nil, errors.New("the move went through while the write held the key below")
	}
	return moved, tx.Commit(ctx)
}

// Finding M5: a read every person read counted as wide as any target, and every person leaves out service accounts. A
// target a service account reads, after a source it may not read, was never wider: content went unmarked to a service
// account. A read every person read keeps its list where a service account reads it too, and a target is compared with
// it by its service accounts.
func TestServiceAccountsStillCountAfterAReadOfEveryone(t *testing.T) {
	db, team, _, _ := readsSetup(t)
	ctx := inMain()
	bot := account.User{ID: "u-bot", Login: "bot", Name: "Bot"}
	if err := db.SeeAccount(ctx, bot); err != nil {
		t.Fatal(err)
	}
	if _, err := db.pool.Exec(ctx, "UPDATE accounts SET service = true, first_seen = now() - interval '1 week' WHERE id = $1", bot.ID); err != nil {
		t.Fatal(err)
	}
	source, _ := db.CreatePage(ctx, anna, "Plans", team.ID)
	if err := db.SetEntries(ctx, source.ID, admin, ToPerson, bot.ID, entries(ActRead, Deny), true); err != nil {
		t.Fatal(err)
	}
	target, _ := db.CreatePage(ctx, anna, "Minutes", team.ID)
	if err := db.SetGrant(ctx, target.ID, admin, ToPerson, bot.ID, RoleRead); err != nil {
		t.Fatal(err)
	}
	other, _ := db.CreatePage(ctx, anna, "Agenda", team.ID)
	if err := db.SetGrant(ctx, other.ID, admin, ToPerson, bot.ID, RoleRead); err != nil {
		t.Fatal(err)
	}
	r, err := db.ReadersOf(ctx, source.ID)
	if err != nil || !r.Everyone || slices.Contains(r.IDs, bot.ID) {
		t.Fatalf("every person but not the bot reads the source: %+v %v", r, err)
	}
	if r, _ := db.ReadersOf(ctx, target.ID); !r.Everyone || !slices.Contains(r.IDs, bot.ID) {
		t.Fatalf("every person and the bot read the target: %+v", r)
	}
	if err := db.NoteAgentRead(ctx, anna.ID, source.ID); err != nil {
		t.Fatal(err)
	}
	if _, differ, wider := againstTarget(t, db, target.ID); !wider || !differ {
		t.Errorf("the bot reads the target and not the source: differ %v, wider %v", differ, wider)
	}
	// A read the bot read too keeps its list: a target it reads as well is no wider.
	if _, err := db.pool.Exec(ctx, "DELETE FROM agent_reads"); err != nil {
		t.Fatal(err)
	}
	if err := db.NoteAgentRead(ctx, anna.ID, target.ID); err != nil {
		t.Fatal(err)
	}
	if _, differ, wider := againstTarget(t, db, other.ID); wider || differ {
		t.Errorf("every person and the bot read both: differ %v, wider %v", differ, wider)
	}
	// From there to the source: narrower, not wider.
	if _, _, wider := againstTarget(t, db, source.ID); wider {
		t.Error("from what the bot read too to what it does not: wider")
	}
	// Another service account that did not read it is compared by the list too.
	crawler := account.User{ID: "u-crawler", Login: "crawler", Name: "Crawler"}
	if err := db.SeeAccount(ctx, crawler); err != nil {
		t.Fatal(err)
	}
	if _, err := db.pool.Exec(ctx, "UPDATE accounts SET service = true, first_seen = now() - interval '1 week' WHERE id = $1", crawler.ID); err != nil {
		t.Fatal(err)
	}
	if err := db.SetGrant(ctx, other.ID, admin, ToPerson, crawler.ID, RoleRead); err != nil {
		t.Fatal(err)
	}
	if _, _, wider := againstTarget(t, db, other.ID); !wider {
		t.Error("the crawler reads the target and did not read what the agent read: not wider")
	}
}

// Finding N1: only an entry of the person's own on a space or a collection counted as belonging elsewhere. An entry on a
// single folder or page, or a link the person took, is something someone else gave them too, so their group admin
// manages them no longer; neither does whoever invited them (finding M2).
func TestAnEntryAnywhereOrATakenLinkIsBelongingElsewhere(t *testing.T) {
	db, ctx := setup(t)
	mine, _ := db.CreateGroup(asPerson(anna), admin, "Till", "", "")
	if err := db.SetGroupAdmin(asPerson(anna), admin, mine.ID, carl.ID, true); err != nil {
		t.Fatal(err)
	}
	if err := db.SetMember(asPerson(carl), Actor{ID: carl.ID}, mine.ID, dora.ID, true); err != nil {
		t.Fatal(err)
	}
	if err := db.MarkInvited(ctx, dora.ID, carl.ID); err != nil {
		t.Fatal(err)
	}
	manages := func() Managed {
		t.Helper()
		m, err := db.MayManagePerson(ctx, carl.ID, dora.ID)
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	if m := manages(); !m.Manages || !m.Invited {
		t.Fatalf("carl invited dora, who is in his group only: %+v", m)
	}
	space, _ := db.CreateCollection(ctx, anna, "Space", "")
	folder, _ := db.CreateFolder(ctx, anna, "Plans", space.ID)
	page, _ := db.CreatePage(ctx, anna, "Plan", folder.ID)
	for _, o := range []Object{folder, page} {
		if err := db.SetGrant(ctx, o.ID, admin, ToPerson, dora.ID, RoleRead); err != nil {
			t.Fatal(err)
		}
		if m := manages(); m.Manages || m.Invited {
			t.Errorf("anna gave dora an entry on %s: carl still manages her: %+v", o.Title, m)
		}
		if err := db.SetGrant(ctx, o.ID, admin, ToPerson, dora.ID, RoleNone); err != nil {
			t.Fatal(err)
		}
	}
	if m := manages(); !m.Manages {
		t.Fatalf("the entries ended: %+v", m)
	}
	link, _, err := db.CreateLink(ctx, page.ID, admin, NewLink{Mode: LinkComment})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.UseLink(ctx, link.ID, dora.ID); err != nil {
		t.Fatal(err)
	}
	if m := manages(); m.Manages || m.Invited {
		t.Errorf("dora took anna's link: carl still manages her: %+v", m)
	}
}

// Finding N3: checking a marked change ended the window of the author of its latest version only. When another person's
// agent changes the block after the agent that wrote it after reading narrower content, the latest version is the other
// person's: checking ended their window, and never the one of whom the marked write was for. Any version of agents
// within the open change counts now; a person's own change ends the open change, so it is never one of them.
func TestCheckingEndsTheWindowOfWhomTheMarkedWriteWasFor(t *testing.T) {
	db, team, _, narrow := readsSetup(t)
	ctx := inMain()
	if err := db.SetGrant(ctx, team.ID, admin, ToTenant, "", RoleEdit); err != nil {
		t.Fatal(err)
	}
	guide, _ := db.CreatePageOf(asPerson(anna), anna, "Guide", team.ID, "", pagekind.HowTo)
	first, _ := db.AddBlock(asPerson(anna), guide.ID, anna.ID, "", "Before.")
	// bob's agent writes after reading narrower content, then carl's agent changes the block once more.
	if _, err := db.EditBlock(WithWider(asAgent(bob)), guide.ID, first.ID, bob.ID, "Written by bob's agent."); err != nil {
		t.Fatal(err)
	}
	if _, err := db.EditBlock(asAgent(carl), guide.ID, first.ID, carl.ID, "Changed by carl's agent."); err != nil {
		t.Fatal(err)
	}
	for _, who := range []string{bob.ID, dora.ID} {
		if err := db.NoteAgentRead(ctx, who, narrow.ID); err != nil {
			t.Fatal(err)
		}
	}
	changes, _ := db.AIChanges(ctx, guide.ID, bob.ID)
	c := changeOf(t, changes, first.ID)
	if c == nil || !c.Wider {
		t.Fatalf("no marked change: %+v", changes)
	}
	reads := func(who string) int {
		t.Helper()
		var n int
		if err := db.pool.QueryRow(ctx, "SELECT count(*) FROM agent_reads WHERE account = $1", who).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	// dora, whose agent wrote nothing of it, checks it first: nobody's window ends.
	if err := db.CheckChange(asPerson(dora), guide.ID, first.ID, dora.ID, c.Head); err != nil {
		t.Fatal(err)
	}
	if reads(dora.ID) != 1 || reads(bob.ID) != 1 {
		t.Errorf("dora checked a change no agent of hers wrote: her reads %d, bob's %d", reads(dora.ID), reads(bob.ID))
	}
	// Again, and bob checks it.
	if _, err := db.EditBlock(WithWider(asAgent(bob)), guide.ID, first.ID, bob.ID, "Written by bob's agent again."); err != nil {
		t.Fatal(err)
	}
	if _, err := db.EditBlock(asAgent(carl), guide.ID, first.ID, carl.ID, "Changed by carl's agent again."); err != nil {
		t.Fatal(err)
	}
	changes, _ = db.AIChanges(ctx, guide.ID, bob.ID)
	c = changeOf(t, changes, first.ID)
	if err := db.CheckChange(asPerson(bob), guide.ID, first.ID, bob.ID, c.Head); err != nil {
		t.Fatal(err)
	}
	if reads(bob.ID) != 0 {
		t.Error("bob checked the marked change his agent wrote, and his window did not end")
	}
}

// Finding N5: a read that is kept while the hourly upkeep takes away the lists no read needs, and that commits after the
// upkeep's statement began but before it came to the read's list, made the deletion fail on the read's reference
// (23503): the whole round of the upkeep failed and was logged as an error. That is no error: the list is needed again.
func TestTheUpkeepGivesWayToAReadKeptMeanwhile(t *testing.T) {
	db, _, _, narrow := readsSetup(t)
	ctx := inMain()
	// Many lists no read needs, then the one of the narrow page, needed by no read either: the upkeep comes to it last,
	// in the order of the table and of its key.
	if _, err := db.pool.Exec(ctx, `INSERT INTO reader_sets (hash, readers)
		SELECT '\x00'::bytea || sha256(convert_to('orphan ' || i, 'UTF8')), ARRAY['u-nobody'] FROM generate_series(1, 200000) i`); err != nil {
		t.Fatal(err)
	}
	if err := db.NoteAgentRead(ctx, anna.ID, narrow.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.pool.Exec(ctx, "DELETE FROM agent_reads"); err != nil {
		t.Fatal(err)
	}
	// anna's agent reads the narrow page again, as NoteAgentRead keeps it, until just before its commit.
	tx, err := db.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, noteReadSQL, anna.ID, []string{narrow.ID}); err != nil {
		t.Fatal(err)
	}
	// The owner of the database sees what the application's role runs.
	watch, err := pgx.ConnectConfig(ctx, db.pool.Config().ConnConfig.Copy())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = watch.Close(ctx) }()
	// The plan of the upkeep stays the same whenever the database looks at the tables on its own.
	if _, err := watch.Exec(ctx, "ANALYZE reader_sets, agent_reads"); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- db.ExpireAgentReads(ctx) }()
	// Once the upkeep deletes lists, the read commits.
	deadline := time.Now().Add(10 * time.Second)
	for {
		var running bool
		if err := watch.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_stat_activity
			WHERE state = 'active' AND query LIKE 'DELETE FROM reader_sets%')`).Scan(&running); err != nil {
			t.Fatal(err)
		}
		if running {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the upkeep never deleted lists")
		}
		time.Sleep(time.Millisecond)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Errorf("the upkeep failed on a read kept meanwhile: %v", err)
	}
	var reads int
	if err := db.pool.QueryRow(ctx, `SELECT count(*) FROM agent_reads r JOIN reader_sets s ON s.hash = r.readers_hash
		WHERE r.account = $1`, anna.ID).Scan(&reads); err != nil || reads != 1 {
		t.Errorf("anna's read and its list: %d, %v", reads, err)
	}
}
