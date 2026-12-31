// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/db/pgtest"
	"github.com/Ollornog/UnderDoc/internal/pagekind"
)

// The review of B-7 (B-8). Each test is the attack round on the door it closes.

// Finding 1: two moves with locks on disjoint rows. One moves D into A2 (below A) and has not committed; the other moves
// A into C (below D). Each locks only what moves and where it goes and reads the way up without a lock, so neither sees
// the other's change, and together they make a loop that hangs in no space. Moves to another place now go one after the
// other within a tenant; the second finds the first.
func TestTwoMovesMakeNoLoopTogether(t *testing.T) {
	db, ctx := setup(t)
	space, _ := db.CreateCollection(ctx, anna, "Space", "")
	a, _ := db.CreateFolder(ctx, anna, "A", space.ID)
	a2, _ := db.CreateFolder(ctx, anna, "A2", a.ID)
	d, _ := db.CreateFolder(ctx, anna, "D", space.ID)
	c, _ := db.CreateFolder(ctx, anna, "C", d.ID)
	// The first move, as Move runs it, until just before its commit: D goes into A2.
	tx, err := db.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := lockMoves(ctx, tx); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "SELECT 1 FROM objects WHERE id = ANY ($1::text[]) ORDER BY id FOR NO KEY UPDATE", []string{d.ID, a2.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "UPDATE objects SET parent = $2 WHERE id = $1", d.ID, a2.ID); err != nil {
		t.Fatal(err)
	}
	// The second move: A into C.
	done := make(chan error, 1)
	go func() {
		_, err := db.Move(asPerson(anna), a.ID, anna.ID, c.ID, "")
		done <- err
	}()
	var moved error
	waited := true
	select {
	case moved = <-done:
		waited = false
		t.Errorf("the move of A into C did not wait for the move of D into A2: %v", moved)
	case <-time.After(300 * time.Millisecond):
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if waited {
		moved = <-done
	}
	if !errors.Is(moved, ErrPlace) {
		t.Errorf("A moved into C, which went below A meanwhile: %v", moved)
	}
	// Every object still reaches the top of its tree.
	var loose int
	if err := db.pool.QueryRow(ctx, `WITH RECURSIVE up AS (
			SELECT id AS start, parent, 0 AS depth FROM objects WHERE id = ANY ($1::text[])
			UNION ALL SELECT up.start, p.parent, up.depth + 1 FROM objects p JOIN up ON p.id = up.parent WHERE up.depth < 50
		) SELECT count(DISTINCT start) FROM up WHERE depth = 50`, []string{a.ID, a2.ID, c.ID, d.ID}).Scan(&loose); err != nil {
		t.Fatal(err)
	}
	if loose != 0 {
		t.Errorf("%d folders hang in a loop", loose)
	}
}

// Finding 2 (the database's part): a group admin who took a person into their group manages them only when the person
// belongs nowhere else. Besides other local groups, that is: a group the person administers, a group of the gate that
// gives something, and an entry of their own on a space or a collection. A role of the gate that gives nothing in
// UnderDoc does not count.
func TestGroupAdminsManageNobodyWhoBelongsElsewhere(t *testing.T) {
	db, ctx := setup(t)
	mine, _ := db.CreateGroup(asPerson(anna), admin, "Till", "", "")
	if err := db.SetGroupAdmin(asPerson(anna), admin, mine.ID, carl.ID, true); err != nil {
		t.Fatal(err)
	}
	if err := db.SetMember(asPerson(carl), Actor{ID: carl.ID}, mine.ID, dora.ID, true); err != nil {
		t.Fatal(err)
	}
	manages := func() bool {
		t.Helper()
		m, err := db.MayManagePerson(ctx, carl.ID, dora.ID)
		if err != nil {
			t.Fatal(err)
		}
		return m.Manages
	}
	// The gate names two groups of dora's: one only lets her sign in, the other is Staff.
	withGroups := dora
	withGroups.Groups = []string{"Sign-in", "Staff"}
	if err := db.SeeAccount(ctx, withGroups); err != nil {
		t.Fatal(err)
	}
	if !manages() {
		t.Fatal("carl does not manage dora, who is in none but his group and in groups of the gate that give nothing")
	}
	// dora administers a group of her own.
	office, _ := db.CreateGroup(asPerson(anna), admin, "Office", "", "")
	if err := db.SetGroupAdmin(asPerson(anna), admin, office.ID, dora.ID, true); err != nil {
		t.Fatal(err)
	}
	if manages() {
		t.Error("carl manages dora, who administers Office")
	}
	if err := db.SetGroupAdmin(asPerson(anna), admin, office.ID, dora.ID, false); err != nil {
		t.Fatal(err)
	}
	// Staff reads a space.
	var staff string
	if err := db.pool.QueryRow(ctx, "SELECT id FROM groups WHERE name = 'Staff' AND source = 'synced'").Scan(&staff); err != nil {
		t.Fatal(err)
	}
	space, _ := db.CreateCollection(ctx, anna, "Handbook", "")
	if err := db.SetGrant(ctx, space.ID, admin, ToGroup, staff, RoleRead); err != nil {
		t.Fatal(err)
	}
	if manages() {
		t.Error("carl manages dora, who is in Staff of the gate, which reads a space")
	}
	if err := db.SetGrant(ctx, space.ID, admin, ToGroup, staff, RoleNone); err != nil {
		t.Fatal(err)
	}
	// Staff is inside a local group.
	if err := db.SetSubgroup(asPerson(anna), admin, office.ID, staff, true); err != nil {
		t.Fatal(err)
	}
	if manages() {
		t.Error("carl manages dora, who is in Staff of the gate, which is inside Office")
	}
	if err := db.SetSubgroup(asPerson(anna), admin, office.ID, staff, false); err != nil {
		t.Fatal(err)
	}
	// dora has an entry of her own on a collection.
	if err := db.SetGrant(ctx, space.ID, admin, ToPerson, dora.ID, RoleEdit); err != nil {
		t.Fatal(err)
	}
	if manages() {
		t.Error("carl manages dora, who edits a space by an entry of her own")
	}
	if err := db.SetGrant(ctx, space.ID, admin, ToPerson, dora.ID, RoleNone); err != nil {
		t.Fatal(err)
	}
	if !manages() {
		t.Error("carl no longer manages dora once she belongs nowhere else again")
	}
}

// Finding 3: a read kept every account that read its object, and each write compared whole lists with every read. A read
// keeps now whether every person reads it, how many accounts do and the hash of its list; a list is kept once per tenant,
// and none for a read every person reads. Lists no read needs any more go after the window.
func TestReadsKeepEachListOnce(t *testing.T) {
	db, _, teamPage, narrow := readsSetup(t)
	ctx := inMain()
	other, _ := db.CreatePage(ctx, anna, "Bonuses", narrow.Parent)
	for _, read := range [][]string{{narrow.ID, other.ID}, {teamPage.ID}} {
		if err := db.NoteAgentRead(ctx, anna.ID, read...); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.NoteAgentRead(ctx, bob.ID, narrow.ID); err != nil {
		t.Fatal(err)
	}
	var sets, lists, everyone int
	if err := db.pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM reader_sets), count(DISTINCT readers_hash), count(*) FILTER (WHERE everyone)
		FROM agent_reads`).Scan(&sets, &lists, &everyone); err != nil {
		t.Fatal(err)
	}
	if sets != 1 || lists != 1 || everyone != 1 {
		t.Errorf("three reads of one list and one read of everyone keep %d lists (%d distinct in the reads), %d reads of everyone", sets, lists, everyone)
	}
	var count int
	if err := db.pool.QueryRow(ctx, "SELECT readers_count FROM agent_reads WHERE account = $1 AND object = $2", anna.ID, teamPage.ID).Scan(&count); err != nil || count < 4 {
		t.Errorf("the read of the team page counts %d readers: %v", count, err)
	}
	// After the window of anna (12 hours) her reads go; bob's read still needs the list.
	if _, err := db.pool.Exec(ctx, "UPDATE agent_reads SET at = now() - interval '13 hours' WHERE account = $1", anna.ID); err != nil {
		t.Fatal(err)
	}
	if err := db.ExpireAgentReads(ctx); err != nil {
		t.Fatal(err)
	}
	if err := db.pool.QueryRow(ctx, "SELECT (SELECT count(*) FROM reader_sets), (SELECT count(*) FROM agent_reads)").Scan(&sets, &count); err != nil || sets != 1 || count != 1 {
		t.Errorf("after anna's window: %d lists, %d reads: %v", sets, count, err)
	}
	if _, err := db.pool.Exec(ctx, "UPDATE agent_reads SET at = now() - interval '13 hours'"); err != nil {
		t.Fatal(err)
	}
	if err := db.ExpireAgentReads(ctx); err != nil {
		t.Fatal(err)
	}
	if err := db.pool.QueryRow(ctx, "SELECT (SELECT count(*) FROM reader_sets), (SELECT count(*) FROM agent_reads)").Scan(&sets, &count); err != nil || sets != 0 || count != 0 {
		t.Errorf("after every window: %d lists, %d reads: %v", sets, count, err)
	}
}

// Finding 9: an account that came in or was unlocked after a read made every later write wider, also from something
// every person read to something every person reads. Every person on both sides is the same, and such accounts do not
// count against a read; one that was there and did not read it still does.
func TestNewAccountsWidenNothing(t *testing.T) {
	db, team, teamPage, _ := readsSetup(t)
	ctx := inMain()
	if _, err := db.pool.Exec(ctx, "UPDATE accounts SET first_seen = now() - interval '1 week'"); err != nil {
		t.Fatal(err)
	}
	other, _ := db.CreatePage(ctx, anna, "Agenda", team.ID)
	// erik is locked when the agent reads.
	erik := account.User{ID: "u-erik", Login: "erik", Name: "Erik"}
	if err := db.SeeAccount(ctx, erik); err != nil {
		t.Fatal(err)
	}
	if _, err := db.pool.Exec(ctx, "UPDATE accounts SET first_seen = now() - interval '1 week' WHERE id = $1", erik.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.SetLocked(ctx, erik.ID, true, anna.ID); err != nil {
		t.Fatal(err)
	}
	if err := db.NoteAgentRead(ctx, anna.ID, teamPage.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, wider := againstTarget(t, db, other.ID); wider {
		t.Fatal("from a page every person reads to another one: wider")
	}
	// Meanwhile frank comes in and erik is unlocked.
	if err := db.SeeAccount(ctx, account.User{ID: "u-frank", Login: "frank", Name: "Frank"}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.SetLocked(ctx, erik.ID, false, anna.ID); err != nil {
		t.Fatal(err)
	}
	if _, differ, wider := againstTarget(t, db, other.ID); wider || differ {
		t.Errorf("every person read it, every person reads the target, one came in, one was unlocked: differ %v, wider %v", differ, wider)
	}
	// A read of something not every person reads: dora is denied the page, and the target is the team space.
	denied, _ := db.CreatePage(ctx, anna, "Plans", team.ID)
	if err := db.SetEntries(ctx, denied.ID, admin, ToPerson, dora.ID, entries(ActRead, Deny), true); err != nil {
		t.Fatal(err)
	}
	if _, err := db.pool.Exec(ctx, "DELETE FROM agent_reads"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.SetLocked(ctx, erik.ID, true, anna.ID); err != nil {
		t.Fatal(err)
	}
	if err := db.NoteAgentRead(ctx, anna.ID, denied.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.SetLocked(ctx, erik.ID, false, anna.ID); err != nil {
		t.Fatal(err)
	}
	if err := db.SeeAccount(ctx, account.User{ID: "u-gina", Login: "gina", Name: "Gina"}); err != nil {
		t.Fatal(err)
	}
	// erik (unlocked after the read) and gina (new) read the target; dora, there at the read, does too.
	if _, _, wider := againstTarget(t, db, other.ID); !wider {
		t.Error("dora reads the target and did not read the page, and it is not wider")
	}
	if err := db.SetEntries(ctx, other.ID, admin, ToPerson, dora.ID, entries(ActRead, Deny), true); err != nil {
		t.Fatal(err)
	}
	if _, _, wider := againstTarget(t, db, other.ID); wider {
		t.Error("only erik, unlocked after the read, and gina, new after it, read the target besides the readers of the page: wider")
	}
}

// Finding 3, the reads kept before: migration 045 takes their lists into reader_sets, once each, and a read whose list
// holds every person (no service account, not locked) counts as read by everyone.
func TestTheReadsKeptBeforeMoveOver(t *testing.T) {
	ctx := context.Background()
	url := pgtest.URL(t)
	conn, err := pgx.Connect(ctx, url.Migrate)
	if err != nil {
		t.Fatal(err)
	}
	if err := migrate(ctx, conn, 44); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(ctx, `SELECT set_config('underdoc.tenant', 'main', false);
		INSERT INTO accounts (id, login, name) VALUES ('u-anna', 'anna', 'Anna'), ('u-bob', 'bob', 'Bob'), ('u-carl', 'carl', 'Carl');
		INSERT INTO accounts (id, login, name, service) VALUES ('u-bot', 'bot', 'Bot', true);
		INSERT INTO accounts (id, login, name, locked) VALUES ('u-lo', 'lo', 'Lo', now());
		INSERT INTO agent_reads (account, object, readers, links) VALUES
			('u-anna', 'ccccccccc1', '{u-anna,u-bob,u-carl}', false),
			('u-anna', 'ccccccccc2', '{u-anna,u-bob}', true),
			('u-bob', 'ccccccccc3', '{u-anna,u-bob}', false),
			('u-bob', 'ccccccccc4', '{u-anna}', false),
			('u-bob', 'ccccccccc5', '{u-anna,u-bob,u-bot,u-carl}', false)`); err != nil {
		t.Fatal(err)
	}
	_ = conn.Close(ctx)
	db, err := Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	main := inMain()
	rows, err := db.pool.Query(main, `SELECT r.object, r.everyone, r.readers_count, r.links, coalesce(array_to_string(s.readers, ','), '-')
		FROM agent_reads r LEFT JOIN reader_sets s ON s.hash = r.readers_hash ORDER BY r.object`)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	var object, list string
	var everyone, links bool
	var count int
	if _, err := pgx.ForEachRow(rows, []any{&object, &everyone, &count, &links, &list}, func() error {
		got = append(got, fmt.Sprintf("%s %v %d %v %s", object, everyone, count, links, list))
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"ccccccccc1 true 3 false -",
		"ccccccccc2 false 2 true u-anna,u-bob",
		"ccccccccc3 false 2 false u-anna,u-bob",
		"ccccccccc4 false 1 false u-anna",
		"ccccccccc5 true 4 false u-anna,u-bob,u-bot,u-carl",
	}
	if !slices.Equal(got, want) {
		t.Errorf("the reads after the migration:\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	var sets int
	if err := db.pool.QueryRow(main, "SELECT count(*) FROM reader_sets").Scan(&sets); err != nil || sets != 3 {
		t.Errorf("%d lists kept: %v", sets, err)
	}
}

// Finding 4: the check of an agent's copies decided every account twice for every copy. Where no copy carries an entry
// of its own, only the readers of where the copies go count, and whoever took a link above it; each is still refused
// what they may not read in the original. An agent copies at most MaxAgentCopy objects at once.
func TestTheNarrowCheckOfCopiesStillHolds(t *testing.T) {
	db, ctx := setup(t)
	team, _ := db.CreateCollection(ctx, anna, "Team", "")
	if err := db.SetGrant(ctx, team.ID, admin, ToTenant, "", RoleRead); err != nil {
		t.Fatal(err)
	}
	// The page has no role for the tenant of its own: its copy carries no entry.
	page, _ := db.CreatePage(ctx, anna, "Salaries", team.ID)
	if err := db.SetEntries(ctx, page.ID, admin, ToPerson, dora.ID, entries(ActRead, Deny), true); err != nil {
		t.Fatal(err)
	}
	sales, _ := db.CreateGroup(ctx, admin, "Sales", "", "")
	room, _ := db.CreateCollection(ctx, anna, "Sales room", "")
	for _, step := range []error{
		db.SetMember(ctx, admin, sales.ID, dora.ID, true),
		db.SetEntries(ctx, room.ID, admin, ToGroup, sales.ID, entries(ActRead, Allow), true),
	} {
		if step != nil {
			t.Fatal(step)
		}
	}
	if _, err := db.Copy(asAgent(anna), page.ID, anna.ID, room.ID, ""); !errors.Is(err, ErrPublish) {
		t.Errorf("anna's agent copies the page denied to dora into the room dora reads: %v", err)
	}
	// Into a room nobody else reads, it goes.
	own, _ := db.CreateCollection(ctx, anna, "Own", "")
	if _, err := db.Copy(asAgent(anna), page.ID, anna.ID, own.ID, ""); err != nil {
		t.Errorf("anna's agent copies the page into her own collection: %v", err)
	}
	// bob made an edit link on a room that erik took; then bob lost the right to share the folder inside it. The link
	// lends erik nothing in the folder, but on a copy bob owns, it does: erik counts.
	erik := account.User{ID: "u-erik", Login: "erik", Name: "Erik"}
	if err := db.SeeAccount(ctx, erik); err != nil {
		t.Fatal(err)
	}
	shared, _ := db.CreateCollection(ctx, anna, "Shared", "")
	inside, _ := db.CreateFolder(ctx, anna, "Inside", shared.ID)
	secret, _ := db.CreatePage(ctx, anna, "Secret", team.ID)
	for _, step := range []error{
		db.SetGrant(ctx, shared.ID, admin, ToPerson, bob.ID, RoleManage),
		db.SetEntries(ctx, secret.ID, admin, ToPerson, erik.ID, entries(ActRead, Deny), true),
	} {
		if step != nil {
			t.Fatal(step)
		}
	}
	link, _, err := db.CreateLink(asPerson(bob), shared.ID, Actor{ID: bob.ID}, NewLink{Mode: LinkEdit})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.UseLink(ctx, link.ID, erik.ID); err != nil {
		t.Fatal(err)
	}
	if err := db.SetEntries(ctx, inside.ID, admin, ToPerson, bob.ID, entries(ActShare, Deny), true); err != nil {
		t.Fatal(err)
	}
	if may(t, db, ctx, inside.ID, erik.ID, ActRead) || may(t, db, ctx, secret.ID, erik.ID, ActRead) {
		t.Fatal("erik reads the folder or the secret page")
	}
	if _, err := db.Copy(asAgent(bob), secret.ID, bob.ID, inside.ID, ""); !errors.Is(err, ErrPublish) {
		t.Errorf("bob's agent copies the page denied to erik where bob's link shows it to erik: %v", err)
	}
	// Also when a link shows the page to anyone who has it: erik does not hold that one, he holds bob's.
	if _, _, err := db.CreateLink(asPerson(anna), team.ID, Actor{ID: anna.ID}, NewLink{Mode: LinkComment}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Copy(asAgent(bob), secret.ID, bob.ID, inside.ID, ""); !errors.Is(err, ErrPublish) {
		t.Errorf("bob's agent copies the page denied to erik, shown by a link of the team, where bob's link shows it to erik: %v", err)
	}
	// A link above where it goes shows the copy to anyone who has it, even when nobody took it yet.
	open, _ := db.CreateCollection(ctx, anna, "Open", "")
	openFolder, _ := db.CreateFolder(ctx, anna, "Folder", open.ID)
	if _, _, err := db.CreateLink(asPerson(anna), open.ID, Actor{ID: anna.ID}, NewLink{Mode: LinkComment}); err != nil {
		t.Fatal(err)
	}
	notes, _ := db.CreatePage(ctx, anna, "Notes", own.ID)
	if _, err := db.Copy(asAgent(anna), notes.ID, anna.ID, openFolder.ID, ""); !errors.Is(err, ErrPublish) {
		t.Errorf("anna's agent copies the page below a link that shows it to anyone: %v", err)
	}
	// A folder of more than MaxAgentCopy objects goes for a person, not for an agent.
	big, _ := db.CreateFolder(ctx, anna, "Big", own.ID)
	for i := range MaxAgentCopy {
		if _, err := db.CreatePage(ctx, anna, fmt.Sprintf("Page %d", i), big.ID); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Copy(asAgent(anna), big.ID, anna.ID, own.ID, ""); !errors.Is(err, ErrTooMany) {
		t.Errorf("an agent copies %d objects at once: %v", MaxAgentCopy+1, err)
	}
	if _, err := db.Copy(asPerson(anna), big.ID, anna.ID, own.ID, ""); err != nil {
		t.Errorf("anna copies %d objects: %v", MaxAgentCopy+1, err)
	}
}

// Finding 4, the originals: only the top and those that may shut out someone who reads the one above them are decided.
// Each way an original below shuts out a reader of the one above is a refused copy: an entry of its own, a break of the
// inheritance, a mark of private, and a deny on the one above for its owner, who reads that one as its owner.
func TestCopiesOfTreesKeepEveryShutOutReaderOut(t *testing.T) {
	db, ctx := setup(t)
	sales, _ := db.CreateGroup(ctx, admin, "Sales", "", "")
	room, _ := db.CreateCollection(ctx, anna, "Sales room", "")
	team, _ := db.CreateCollection(ctx, anna, "Team", "")
	for _, step := range []error{
		db.SetMember(ctx, admin, sales.ID, dora.ID, true),
		db.SetEntries(ctx, room.ID, admin, ToGroup, sales.ID, entries(ActRead, Allow), true),
		db.SetGrant(ctx, team.ID, admin, ToTenant, "", RoleRead),
	} {
		if step != nil {
			t.Fatal(step)
		}
	}
	tree := func(name string) (Object, Object) {
		t.Helper()
		folder, _ := db.CreateFolder(ctx, anna, name, team.ID)
		inner, _ := db.CreatePage(ctx, anna, "Inner", folder.ID)
		return folder, inner
	}
	refused := func(name string, folder Object) {
		t.Helper()
		if may(t, db, ctx, folder.ID, dora.ID, ActRead) == false {
			t.Fatalf("%s: dora does not read the folder", name)
		}
		if _, err := db.Copy(asAgent(anna), folder.ID, anna.ID, room.ID, ""); !errors.Is(err, ErrPublish) {
			t.Errorf("%s: anna's agent copies the folder into the room dora reads: %v", name, err)
		}
	}
	// Plain, it goes.
	plain, _ := tree("Plain")
	if _, err := db.Copy(asAgent(anna), plain.ID, anna.ID, room.ID, ""); err != nil {
		t.Errorf("a folder dora reads all of: %v", err)
	}
	folder, inner := tree("Entry")
	if err := db.SetEntries(ctx, inner.ID, admin, ToPerson, dora.ID, entries(ActRead, Deny), true); err != nil {
		t.Fatal(err)
	}
	refused("a deny on the page", folder)
	folder, inner = tree("Break")
	// Breaking it copies the entries from above; without them, the page has none left.
	if err := db.SetInherit(ctx, inner.ID, admin, false); err != nil {
		t.Fatal(err)
	}
	if _, err := db.pool.Exec(ctx, "DELETE FROM grants WHERE object = $1", inner.ID); err != nil {
		t.Fatal(err)
	}
	refused("a break of the inheritance on the page", folder)
	folder, inner = tree("Private")
	if _, err := db.pool.Exec(ctx, "UPDATE objects SET private = true WHERE id = $1", inner.ID); err != nil {
		t.Fatal(err)
	}
	refused("a mark of private on the page", folder)
	// dora owns the folder and is denied it: she reads it as its owner, the page below it she does not.
	folder, _ = tree("Owner")
	if _, err := db.pool.Exec(ctx, "UPDATE objects SET owner = $2 WHERE id = $1", folder.ID, dora.ID); err != nil {
		t.Fatal(err)
	}
	if err := db.SetEntries(ctx, folder.ID, admin, ToPerson, dora.ID, entries(ActRead, Deny), true); err != nil {
		t.Fatal(err)
	}
	refused("a deny on the folder for its owner", folder)
	// The top of what is copied is always decided: a folder of anna's own collection, with nothing of its own.
	own, _ := db.CreateCollection(ctx, anna, "Own", "")
	mine, _ := db.CreateFolder(ctx, anna, "Mine", own.ID)
	if _, err := db.CreatePage(ctx, anna, "Inner", mine.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Copy(asAgent(anna), mine.ID, anna.ID, room.ID, ""); !errors.Is(err, ErrPublish) {
		t.Errorf("anna's agent copies a folder of her own collection into the room dora reads: %v", err)
	}
}

// Finding 7: deleting a space locked it FOR UPDATE and then its pages; a write locks its page and then holds the space
// FOR KEY SHARE. Each waited for the other (40P01). Deleting locks FOR NO KEY UPDATE now, as every change but archiving.
// (Taking a tree into private notes stays FOR UPDATE: see lockTree.)
func TestDeletingASpaceDeadlocksWithNoWrite(t *testing.T) {
	db, ctx := setup(t)
	for name, do := range map[string]func(space string) error{
		"deleting the space": func(space string) error { return db.Delete(asPerson(anna), space, anna.ID) },
	} {
		space, _ := db.CreateCollection(ctx, anna, "Space", "")
		// The tree is locked in the order of the IDs: the page of the write comes after the space.
		page, _ := db.CreatePage(ctx, anna, "Plan", space.ID)
		for page.ID < space.ID {
			page, _ = db.CreatePage(ctx, anna, "Plan", space.ID)
		}
		// The write, step by step: the page is locked.
		tx, err := db.pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(ctx, "SELECT 1 FROM objects WHERE id = $1 FOR UPDATE", page.ID); err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() { done <- do(space.ID) }()
		time.Sleep(300 * time.Millisecond)
		// Now the write holds the space.
		if err := holdSpace(ctx, tx, page.ID); err != nil {
			t.Errorf("%s: the write does not hold the space: %v", name, err)
		}
		if err := tx.Commit(ctx); err != nil {
			t.Errorf("%s: the write: %v", name, err)
		}
		if err := <-done; err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// Finding 8: Remove from my groups took the person out of an archived group inside the admin's group as well; an archived
// group stays as it was until it is restored.
func TestRemovingLeavesArchivedGroupsAlone(t *testing.T) {
	db, ctx := setup(t)
	mine, _ := db.CreateGroup(asPerson(anna), admin, "Till", "", "")
	old, _ := db.CreateGroup(asPerson(anna), admin, "Old till", "", "")
	carlAsActor := Actor{ID: carl.ID}
	for _, step := range []error{
		db.SetGroupAdmin(asPerson(anna), admin, mine.ID, carl.ID, true),
		db.SetSubgroup(asPerson(anna), admin, mine.ID, old.ID, true),
		db.SetMember(asPerson(anna), admin, mine.ID, dora.ID, true),
		db.SetMember(asPerson(anna), admin, old.ID, dora.ID, true),
		db.ArchiveGroup(asPerson(anna), admin, old.ID),
	} {
		if step != nil {
			t.Fatal(step)
		}
	}
	n, err := db.RemoveFromMyGroups(asPerson(carl), carlAsActor, dora.ID)
	if err != nil || n != 1 {
		t.Errorf("carl takes dora out of his groups: %d %v", n, err)
	}
	if groups, _ := db.DirectGroupsOf(ctx, dora.ID); len(groups) != 1 || groups[0] != old.ID {
		t.Errorf("dora is in %v after carl took her out of his groups, the archived one included", groups)
	}
}

// Finding 10: checking a marked change ended the window of whoever checked it, not of the person whose agent wrote it,
// and a key or an app password checked as well as a browser. The window ends only for the author of the change, and
// checking or taking back needs a browser session.
func TestCheckingEndsOnlyTheAuthorsWindow(t *testing.T) {
	db, team, _, narrow := readsSetup(t)
	ctx := inMain()
	if err := db.SetGrant(ctx, team.ID, admin, ToTenant, "", RoleEdit); err != nil {
		t.Fatal(err)
	}
	guide, _ := db.CreatePageOf(asPerson(anna), anna, "Guide", team.ID, "", pagekind.HowTo)
	first, _ := db.AddBlock(asPerson(anna), guide.ID, anna.ID, "", "Before.")
	// bob's agent writes after reading narrower content; anna's agent has read something too.
	if _, err := db.EditBlock(WithWider(asAgent(bob)), guide.ID, first.ID, bob.ID, "Written by bob's agent."); err != nil {
		t.Fatal(err)
	}
	for _, who := range []string{anna.ID, bob.ID} {
		if err := db.NoteAgentRead(ctx, who, narrow.ID); err != nil {
			t.Fatal(err)
		}
	}
	changes, _ := db.AIChanges(ctx, guide.ID, anna.ID)
	c := changeOf(t, changes, first.ID)
	if c == nil || !c.Wider {
		t.Fatalf("no marked change: %+v", changes)
	}
	// Only anna herself, in her browser session, checks as anna: not a request without a person, not bob's session.
	for name, ctx := range map[string]context.Context{"no person": inMain(), "bob's session": asPerson(bob),
		"anna's key": account.With(inMain(), account.User{ID: anna.ID, AuthKind: account.AuthAPIKey})} {
		if err := db.CheckChange(ctx, guide.ID, first.ID, anna.ID, c.Head); !errors.Is(err, ErrSession) && !errors.Is(err, ErrAgent) {
			t.Errorf("%s checks as anna: %v", name, err)
		}
		if err := db.TakeBack(ctx, guide.ID, first.ID, anna.ID, c.Head, nil); !errors.Is(err, ErrSession) && !errors.Is(err, ErrAgent) {
			t.Errorf("%s takes back as anna: %v", name, err)
		}
	}
	if err := db.CheckChange(asPerson(anna), guide.ID, first.ID, anna.ID, c.Head); err != nil {
		t.Fatal(err)
	}
	reads := func(who string) int {
		t.Helper()
		var n int
		if err := db.pool.QueryRow(ctx, "SELECT count(*) FROM agent_reads WHERE account = $1", who).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if reads(anna.ID) != 1 {
		t.Error("anna's window ended when she checked the change of bob's agent")
	}
}

// Finding 12: the confirmation of emptying the trash bound only the number of items: one restored and another deleted
// in the meantime went with the same count. It names the hash of the IDs too; others than those take nothing.
func TestEmptyingTakesOnlyWhatWasSigned(t *testing.T) {
	db, ctx := setup(t)
	team, _ := db.createShared(ctx, anna, "Team")
	person := asPerson(anna)
	var ids []string
	for _, title := range []string{"One", "Two", "Three"} {
		p, _ := db.CreatePage(ctx, anna, title, team.ID)
		ids = append(ids, p.ID)
	}
	for _, id := range ids[:2] {
		if err := db.Delete(person, id, anna.ID); err != nil {
			t.Fatal(err)
		}
	}
	now, _ := db.Now(ctx)
	asked, err := db.PurgeableTrash(person, Actor{ID: anna.ID}, TrashName, now)
	if err != nil || len(asked) != 2 {
		t.Fatalf("what goes: %v %v", asked, err)
	}
	hash := TrashHash(asked)
	if TrashHash([]string{asked[1], asked[0]}) != hash {
		t.Error("the hash depends on the order")
	}
	// Meanwhile One comes back and Three goes to the trash, dated before the cutoff: two items, others.
	if _, err := db.Restore(person, ids[0], anna.ID); err != nil {
		t.Fatal(err)
	}
	if err := db.Delete(person, ids[2], anna.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.pool.Exec(ctx, "UPDATE objects SET deleted_at = $2 WHERE id = $1", ids[2], now.Add(-time.Second)); err != nil {
		t.Fatal(err)
	}
	if n, err := db.EmptyTrashSigned(person, Actor{ID: anna.ID}, TrashName, now, 2, hash); !errors.Is(err, ErrSignedItems) || n != 0 {
		t.Errorf("two others than the two signed: %d %v", n, err)
	}
	if list, _ := db.Trash(ctx, anna.ID); len(list) != 2 {
		t.Errorf("a refused emptying took %d", 2-len(list))
	}
	now, _ = db.Now(ctx)
	asked, _ = db.PurgeableTrash(person, Actor{ID: anna.ID}, TrashName, now)
	if n, err := db.EmptyTrashSigned(person, Actor{ID: anna.ID}, TrashName, now, 2, TrashHash(asked)); err != nil || n != 2 {
		t.Errorf("the two signed: %d %v", n, err)
	}
}

// Note of B-8: mayOpenUp counts the trash below (B-7), which the tree does not show; a refusal for that says so. One for
// a deny outside the trash stays the plain one.
func TestARefusalForTheTrashSaysSo(t *testing.T) {
	db, ctx := setup(t)
	team, _ := db.CreateCollection(ctx, anna, "Team", "")
	folder, _ := db.CreateFolder(ctx, anna, "Folder", team.ID)
	child, _ := db.CreatePage(ctx, anna, "Child", folder.ID)
	other, _ := db.CreatePage(ctx, anna, "Other", team.ID)
	for _, step := range []error{
		db.SetEntries(ctx, team.ID, admin, ToPerson, carl.ID, entries(ActRead, Allow, ActWrite, Allow, ActDelete, Allow, ActManage, Allow), true),
		db.SetEntries(ctx, child.ID, admin, ToPerson, carl.ID, entries(ActDelete, Deny), true),
		db.SetEntries(ctx, other.ID, admin, ToPerson, carl.ID, entries(ActDelete, Deny), true),
		db.Delete(asPerson(anna), child.ID, anna.ID),
	} {
		if step != nil {
			t.Fatal(step)
		}
	}
	carlActor := Actor{ID: carl.ID}
	if err := db.SetEntries(asPerson(carl), folder.ID, carlActor, ToPerson, dora.ID, entries(ActDelete, Allow), true); !errors.Is(err, ErrWidenTrash) || !errors.Is(err, ErrWiden) {
		t.Errorf("the deny in the trash is not named: %v", err)
	}
	if err := db.SetEntries(asPerson(carl), team.ID, carlActor, ToPerson, dora.ID, entries(ActDelete, Allow), true); !errors.Is(err, ErrWiden) || errors.Is(err, ErrWidenTrash) {
		t.Errorf("a deny outside the trash is named as one in the trash: %v", err)
	}
}
