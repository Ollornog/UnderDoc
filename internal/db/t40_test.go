// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Ollornog/UnderDoc/internal/db/pgtest"
)

// T-40: agents and widened readers, and what B-6 and B-7 left open.

// probingApprover checks that it is asked outside the transaction of the action: it takes the lock of the object with
// NOWAIT, which a transaction holding it refuses. Then it does what then is set to (a change meanwhile) and answers its
// confirmation.
type probingApprover struct {
	db      *DB
	object  string
	then    func()
	jti     string
	outside []bool
}

func (p *probingApprover) Approve(ctx context.Context, _, _ string) (Spent, error) {
	err := pgx.BeginFunc(ctx, p.db.pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "SELECT 1 FROM objects WHERE id = $1 FOR UPDATE NOWAIT", p.object)
		return err
	})
	p.outside = append(p.outside, err == nil)
	if p.then != nil {
		p.then()
	}
	return Spent{JTI: p.jti, Until: time.Now().Add(time.Minute).Unix()}, nil
}

// From B-7, finding 13: the confirmation of the gate was checked and spent inside the deletion's transaction, so a
// network call of the check ran while rows were locked, and a deletion that failed after it had spent it all the same.
// The check runs before the transaction; the id is spent in it, with the deletion, and only then.
func TestAConfirmationIsSpentWithTheDeletionOnly(t *testing.T) {
	db, ctx := setup(t)
	team, _ := db.createShared(ctx, anna, "Team")
	person := asPerson(anna)
	page, _ := db.CreatePage(ctx, anna, "Plan", team.ID)
	if err := db.Delete(person, page.ID, anna.ID); err != nil {
		t.Fatal(err)
	}
	spent := func(jti string) bool {
		t.Helper()
		used, err := db.JTISpent(ctx, jti)
		if err != nil {
			t.Fatal(err)
		}
		return used
	}
	// While the gate's answer is checked, the page comes back: the deletion fails, the confirmation is not spent.
	probe := &probingApprover{db: db, object: page.ID, jti: "apv_j1", then: func() {
		if _, err := db.pool.Exec(ctx, "UPDATE objects SET deleted_at = NULL, deleted_by = NULL WHERE id = $1", page.ID); err != nil {
			t.Fatal(err)
		}
	}}
	db.SetApprover(probe)
	defer db.SetApprover(nil)
	// Locked by another transaction, the check would not get the object: it runs before the deletion takes its lock.
	if err := db.Purge(person, page.ID, Actor{ID: anna.ID}, "Plan"); !errors.Is(err, ErrNotFound) {
		t.Errorf("a purge of a page that came back meanwhile: %v", err)
	}
	if len(probe.outside) != 1 || !probe.outside[0] {
		t.Errorf("the confirmation was checked inside the deletion's transaction: %v", probe.outside)
	}
	if spent("apv_j1") {
		t.Error("a deletion that failed spent the confirmation")
	}
	// Deleted again, the same confirmation deletes it, and is spent then.
	if err := db.Delete(person, page.ID, anna.ID); err != nil {
		t.Fatal(err)
	}
	probe.then = nil
	if err := db.Purge(person, page.ID, Actor{ID: anna.ID}, "Plan"); err != nil {
		t.Fatalf("the purge with the confirmation: %v", err)
	}
	if !spent("apv_j1") {
		t.Error("a deletion that went did not spend the confirmation")
	}
	// Spent, it deletes nothing more: neither another page nor the trash.
	other, _ := db.CreatePage(ctx, anna, "Other", team.ID)
	if err := db.Delete(person, other.ID, anna.ID); err != nil {
		t.Fatal(err)
	}
	probe.object = other.ID
	if err := db.Purge(person, other.ID, Actor{ID: anna.ID}, "Other"); !errors.Is(err, ErrApprovalUsed) {
		t.Errorf("a spent confirmation purges again: %v", err)
	}
	now, _ := db.Now(ctx)
	if n, err := db.EmptyTrashBefore(person, Actor{ID: anna.ID}, TrashName, now); !errors.Is(err, ErrApprovalUsed) || n != 0 {
		t.Errorf("a spent confirmation empties the trash: %d %v", n, err)
	}
	if len(probe.outside) != 4 || !probe.outside[2] || !probe.outside[3] {
		t.Errorf("the confirmation was checked inside a transaction: %v", probe.outside)
	}
	// A failed emptying spends nothing either.
	probe.jti = "apv_j2"
	probe.then = func() {
		if _, err := db.pool.Exec(ctx, "UPDATE objects SET deleted_at = NULL, deleted_by = NULL WHERE id = $1", other.ID); err != nil {
			t.Fatal(err)
		}
	}
	if n, err := db.EmptyTrashSigned(person, Actor{ID: anna.ID}, TrashName, now, 1, TrashHash([]string{other.ID})); err != nil || n != 0 {
		t.Errorf("emptying a trash emptied meanwhile: %d %v", n, err)
	}
	if spent("apv_j2") {
		t.Error("an emptying that took nothing spent the confirmation")
	}
}

// The data part of migration 039 (B-6), tested since T-40: a rules page taken over from the tag (nobody chose it) that
// lies in private notes is dropped; one in a shared collection stays, marked as taken from the tag until an
// administrator confirms it, and one a person chose stays as it is.
func TestMigration039DropsAPrivateRulesPageFromTheTag(t *testing.T) {
	for _, c := range []struct {
		name               string
		private            bool
		changedBy          string
		wantPage, wantFrom bool
	}{
		{"private, from the tag", true, "", false, false},
		{"shared, from the tag", false, "", true, true},
		{"private, chosen by a person", true, "u-anna", true, false},
	} {
		ctx := context.Background()
		url := pgtest.URL(t)
		conn, err := pgx.Connect(ctx, url.Migrate)
		if err != nil {
			t.Fatal(err)
		}
		if err := migrate(ctx, conn, 38); err != nil {
			t.Fatal(err)
		}
		for _, step := range []struct {
			sql  string
			args []any
		}{
			{`SELECT set_config('underdoc.tenant', 'main', false)`, nil},
			{`INSERT INTO accounts (id, login, name) VALUES ('u-anna', 'anna', 'Anna')`, nil},
			{`INSERT INTO objects (id, kind, title, owner, parent, private, area) VALUES
				('ccccccccc1', 'collection', 'Top', 'u-anna', NULL, $1, 'docs'),
				('ccccccccc2', 'page', 'Rules', 'u-anna', 'ccccccccc1', false, 'docs')`, []any{c.private}},
			{`INSERT INTO agent_settings (rules_page, changed_by) VALUES ('ccccccccc2', $1)`, []any{c.changedBy}},
		} {
			if _, err := conn.Exec(ctx, step.sql, step.args...); err != nil {
				t.Fatalf("%s: %v", c.name, err)
			}
		}
		_ = conn.Close(ctx)
		db, err := Open(ctx, url)
		if err != nil {
			t.Fatal(err)
		}
		var page *string
		var from bool
		if err := db.pool.QueryRow(inMain(), "SELECT rules_page, from_tag FROM agent_settings").Scan(&page, &from); err != nil {
			t.Fatal(err)
		}
		if (page != nil) != c.wantPage || from != c.wantFrom {
			t.Errorf("%s: rules page %v, from the tag %v", c.name, page, from)
		}
		db.Close()
	}
}

// Path 4 of T-38: content taken out of a page while few read it stays in its versions, and whoever reads the page once
// it is opened up reads it there. Every change that may widen who reads an object moves its horizon: versions from
// before are for its owner and its managers, unless the person who widened it gave the history along.
func TestOldVersionsStayWithTheirReaders(t *testing.T) {
	db, ctx := setup(t)
	own, _ := db.CreateCollection(ctx, anna, "Own", "")
	page, _ := db.CreatePage(ctx, anna, "Offer", own.ID)
	b, _ := db.AddBlock(ctx, page.ID, anna.ID, "", "Our lowest price is 7000.")
	if _, err := db.EditBlock(ctx, page.ID, b.ID, anna.ID, "Price on request."); err != nil {
		t.Fatal(err)
	}
	versions := func(who string) int {
		t.Helper()
		v, err := db.Versions(ctx, page.ID, who, 50)
		if err != nil {
			t.Fatalf("versions of %s: %v", who, err)
		}
		return len(v)
	}
	// carl gets to edit it, dora to manage it: the old versions stay with anna and dora.
	for _, step := range []error{
		db.SetGrant(ctx, page.ID, admin, ToPerson, carl.ID, RoleEdit),
		db.SetGrant(ctx, page.ID, admin, ToPerson, dora.ID, RoleManage),
	} {
		if step != nil {
			t.Fatal(step)
		}
	}
	if n := versions(carl.ID); n != 0 {
		t.Errorf("carl, given edit after the price was taken out, reads %d old versions", n)
	}
	if versions(anna.ID) != 2 || versions(dora.ID) != 2 {
		t.Errorf("the owner and the manager read %d and %d versions", versions(anna.ID), versions(dora.ID))
	}
	if _, err := db.EditBlock(ctx, page.ID, b.ID, anna.ID, "Price on request, see the list."); err != nil {
		t.Fatal(err)
	}
	if n := versions(carl.ID); n != 1 {
		t.Errorf("carl reads %d versions written since, want 1", n)
	}
	// Given along, the history stays readable for the new readers.
	shared, _ := db.CreatePage(ctx, anna, "Minutes", own.ID)
	m, _ := db.AddBlock(ctx, shared.ID, anna.ID, "", "Draft.")
	if _, err := db.EditBlock(ctx, shared.ID, m.ID, anna.ID, "Final."); err != nil {
		t.Fatal(err)
	}
	if err := db.SetGrant(WithHistory(ctx, anna.ID), shared.ID, admin, ToPerson, carl.ID, RoleEdit); err != nil {
		t.Fatal(err)
	}
	if v, err := db.Versions(ctx, shared.ID, carl.ID, 50); err != nil || len(v) != 2 {
		t.Errorf("with the history given along carl reads %d versions: %v", len(v), err)
	}
	// Each way of widening lets carl begin to read now (T-67), a row at the level of the change; a deny or an entry for
	// the agents writes none.
	team, _ := db.createShared(ctx, anna, "Team")
	began := func(name, id string) {
		t.Helper()
		if found, since := sinceOf(t, db, ctx, id, carl.ID); !found || since == nil {
			t.Errorf("%s: carl began to read it with no moment (%v, %v)", name, found, since)
		}
	}
	for name, widen := range map[string]func(o Object) error{
		"a move to another place": func(o Object) error { _, err := db.Move(asPerson(anna), o.ID, anna.ID, team.ID, ""); return err },
		"a link to comment, taken": func(o Object) error {
			l, _, err := db.CreateLink(asPerson(anna), o.ID, Actor{ID: anna.ID}, NewLink{Mode: LinkComment})
			if err != nil {
				return err
			}
			return db.UseLink(ctx, l.ID, carl.ID)
		},
		"an entry that allows reading to a group": func(o Object) error {
			g, err := db.CreateGroup(ctx, admin, "Readers of "+o.Title, "", "")
			if err != nil {
				return err
			}
			if err := db.SetMember(ctx, admin, g.ID, carl.ID, true); err != nil {
				return err
			}
			return db.SetEntries(ctx, o.ID, admin, ToGroup, g.ID, entries(ActRead, Allow), true)
		},
	} {
		o, _ := db.CreatePage(ctx, anna, name, own.ID)
		if err := widen(o); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		began(name, o.ID)
	}
	// The inheritance restored: carl read it in Team, did not while it broke the inheritance, and begins again.
	back, _ := db.CreatePage(ctx, anna, "Back", team.ID)
	if err := db.SetInherit(ctx, back.ID, admin, false); err != nil {
		t.Fatal(err)
	}
	if err := db.SetEntries(ctx, back.ID, admin, ToTenant, "", entries(ActRead, Inherit, ActComment, Inherit, ActCreate, Inherit, ActWrite, Inherit, ActDelete, Inherit), true); err != nil {
		t.Fatal(err)
	}
	if may(t, db, ctx, back.ID, carl.ID, ActRead) {
		t.Fatal("carl still reads Back")
	}
	if err := db.SetInherit(ctx, back.ID, admin, true); err != nil {
		t.Fatal(err)
	}
	began("the inheritance restored", back.ID)
	for name, narrow := range map[string]func(o Object) error{
		"a deny": func(o Object) error {
			return db.SetEntries(ctx, o.ID, admin, ToPerson, bob.ID, entries(ActRead, Deny), true)
		},
		"an entry of agents": func(o Object) error {
			return db.SetEntries(ctx, o.ID, admin, ToAgents, "", entries(ActWrite, Deny), true)
		},
		"breaking the inheritance": func(o Object) error { return db.SetInherit(ctx, o.ID, admin, false) },
		"a deny of agents taken back": func(o Object) error {
			if err := db.SetEntries(ctx, o.ID, admin, ToAgents, "", entries(ActRead, Deny), true); err != nil {
				return err
			}
			return db.SetEntries(ctx, o.ID, admin, ToAgents, "", entries(ActRead, Inherit), true)
		},
	} {
		o, _ := db.CreatePage(ctx, anna, name, own.ID)
		if err := narrow(o); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		var n int
		if err := db.pool.QueryRow(ctx, "SELECT count(*) FROM read_since WHERE object = $1", o.ID).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != 0 {
			t.Errorf("%s wrote %d rows of read_since", name, n)
		}
	}
}

// Path 4 for files: the versions of a file from before it was opened up are for its owner and its managers; the
// current one is every reader's.
func TestOldFileVersionsStayWithTheirReaders(t *testing.T) {
	db, ctx := setup(t)
	files, _ := db.createSharedFiles(ctx, anna, "Library")
	if err := db.SetGrant(ctx, files.ID, admin, ToTenant, "", RoleNone); err != nil {
		t.Fatal(err)
	}
	first := upload(t, db, anna.ID, UploadTarget{Parent: files.ID}, "offer.pdf", 4, "a"+strings.Repeat("0", 63))
	upload(t, db, anna.ID, UploadTarget{File: first.File.ID}, "offer.pdf", 4, "b"+strings.Repeat("0", 63))
	if err := db.SetGrant(ctx, first.File.ID, admin, ToPerson, carl.ID, RoleEdit); err != nil {
		t.Fatal(err)
	}
	if v, err := db.FileVersions(ctx, first.File.ID, carl.ID); err != nil || len(v) != 1 || v[0].Number != 2 {
		t.Errorf("carl reads the versions %+v: %v", v, err)
	}
	if _, err := db.FileVersion(ctx, first.File.ID, carl.ID, 1); !errors.Is(err, ErrNotFound) {
		t.Errorf("carl reads the first version: %v", err)
	}
	if _, err := db.RestoreVersion(asPerson(carl), first.File.ID, carl.ID, 1); !errors.Is(err, ErrNotFound) {
		t.Errorf("carl restores the first version: %v", err)
	}
	if v, err := db.FileVersions(ctx, first.File.ID, anna.ID); err != nil || len(v) != 2 {
		t.Errorf("anna reads %d versions: %v", len(v), err)
	}
}

// Path 5 of T-38: restoring brings an object back only where it lay. What was deleted on its own before its place went
// into the trash comes back to its owner narrow, into their private notes, its grants and links ended; what went with
// its place, someone else's, or something with another's below it waits for the place. An agent restores nothing where
// more may read it than when it was deleted.
func TestRestoringComesBackNarrow(t *testing.T) {
	db, ctx := setup(t)
	team, _ := db.createShared(ctx, anna, "Team")
	folder, _ := db.CreateFolder(ctx, anna, "Projects", team.ID)
	plan, _ := db.CreatePage(ctx, anna, "Plan", folder.ID)
	kid, _ := db.CreatePage(ctx, anna, "Kid", folder.ID)
	mixed, _ := db.CreatePage(ctx, anna, "Mixed", folder.ID)
	if _, err := db.CreatePage(ctx, bob, "Bob's", mixed.ID); err != nil {
		t.Fatal(err)
	}
	if err := db.SetGrant(ctx, plan.ID, admin, ToPerson, bob.ID, RoleEdit); err != nil {
		t.Fatal(err)
	}
	if _, _, err := db.CreateLink(asPerson(anna), plan.ID, Actor{ID: anna.ID}, NewLink{Mode: LinkComment}); err != nil {
		t.Fatal(err)
	}
	given, _ := db.CreatePage(ctx, anna, "Given", folder.ID)
	if err := db.Delete(asPerson(bob), given.ID, bob.ID); err != nil {
		t.Fatal(err)
	}
	person := asPerson(anna)
	for _, id := range []string{plan.ID, mixed.ID} {
		if err := db.Delete(person, id, anna.ID); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Delete(person, folder.ID, anna.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Restore(person, kid.ID, anna.ID); !errors.Is(err, ErrParentDeleted) {
		t.Errorf("what went with its place comes back alone: %v", err)
	}
	if _, err := db.Restore(asPerson(bob), given.ID, bob.ID); !errors.Is(err, ErrParentDeleted) {
		t.Errorf("bob, who deleted anna's page, gets it into private notes: %v", err)
	}
	if _, err := db.Restore(person, mixed.ID, anna.ID); !errors.Is(err, ErrParentDeleted) {
		t.Errorf("something with bob's page below comes into anna's private notes: %v", err)
	}
	back, err := db.Restore(person, plan.ID, anna.ID)
	if err != nil {
		t.Fatal(err)
	}
	notes := myNotes(t, db, anna.ID)
	if back.Parent != notes.ID {
		t.Errorf("the plan comes back into %q, want her private notes", back.Parent)
	}
	if may(t, db, ctx, plan.ID, bob.ID, ActRead) {
		t.Error("bob still reads the plan back in anna's private notes")
	}
	var grants, links int
	if err := db.pool.QueryRow(ctx, "SELECT (SELECT count(*) FROM grants WHERE object = $1), (SELECT count(*) FROM share_links WHERE object = $1)",
		plan.ID).Scan(&grants, &links); err != nil || grants != 0 || links != 0 {
		t.Errorf("the plan keeps %d entries and %d links: %v", grants, links, err)
	}
	// A file comes back into no private notes: there are none in the view Files.
	files, _ := db.createSharedFiles(ctx, anna, "Library")
	shelf, _ := db.CreateFolder(ctx, anna, "Shelf", files.ID)
	file := upload(t, db, anna.ID, UploadTarget{Parent: shelf.ID}, "offer.pdf", 4, "c"+strings.Repeat("0", 63))
	for _, id := range []string{file.File.ID, shelf.ID} {
		if err := db.Delete(person, id, anna.ID); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Restore(person, file.File.ID, anna.ID); !errors.Is(err, ErrParentDeleted) {
		t.Errorf("a file comes back without its folder: %v", err)
	}
	// An agent: where more may read now than at the deletion, nothing comes back; where not, it does.
	// carl is kept out of Team when they are deleted, and let in afterwards: more read it now (T-67: an entry that lets
	// none read newly widens nothing).
	if err := db.SetEntries(ctx, team.ID, admin, ToPerson, carl.ID, entries(ActRead, Deny), true); err != nil {
		t.Fatal(err)
	}
	open, _ := db.CreatePage(ctx, anna, "Open", team.ID)
	quiet, _ := db.CreatePage(ctx, anna, "Quiet", team.ID)
	for _, id := range []string{open.ID, quiet.ID} {
		if err := db.Delete(person, id, anna.ID); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Restore(asAgent(anna), quiet.ID, anna.ID); err != nil {
		t.Errorf("anna's agent restores into a place that did not widen: %v", err)
	}
	if err := db.SetEntries(ctx, team.ID, admin, ToPerson, carl.ID, entries(ActRead, Allow), true); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Restore(asAgent(anna), open.ID, anna.ID); !errors.Is(err, ErrPublish) {
		t.Errorf("anna's agent restores where more read since: %v", err)
	}
	if _, err := db.Restore(person, open.ID, anna.ID); err != nil {
		t.Errorf("anna restores it herself: %v", err)
	}
}

// uploadAs is upload in a context of its own: an agent's or a person's, and through a one-time link where link is true.
func uploadAs(t *testing.T, db *DB, ctx context.Context, viewer string, target UploadTarget, name, sha string, link bool) Finished {
	t.Helper()
	u, err := db.StartUpload(ctx, viewer, target, name, 4)
	if err != nil {
		t.Fatalf("start %s: %v", name, err)
	}
	if link {
		if _, err := db.LinkUpload(ctx, u.ID, viewer); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Received(ctx, u.ID, viewer, 0, 4); err != nil {
		t.Fatal(err)
	}
	done, err := db.FinishUpload(ctx, u.ID, viewer, sha, 4, "application/pdf", func() error { return nil })
	if err != nil {
		t.Fatalf("finish %s: %v", name, err)
	}
	if done.Unmarked != nil {
		t.Errorf("%s was not compared: %v", name, done.Unmarked)
	}
	return done
}

// Path 11 of T-38: an agent downloads a file only few read and uploads it again where more read. Nothing is refused (a
// changed byte would get around it, and a refusal tells that the content exists), but the upload is marked when it
// holds the content of a file the agent read within its window and more may read it where it went. Files the agent did
// not read count for nothing.
func TestAnUploadOfWhatAnAgentReadIsMarked(t *testing.T) {
	db, ctx := setup(t)
	vault, _ := db.createSharedFiles(ctx, anna, "Vault")
	if err := db.SetGrant(ctx, vault.ID, admin, ToTenant, "", RoleNone); err != nil {
		t.Fatal(err)
	}
	open, _ := db.createSharedFiles(ctx, anna, "Open")
	secret, other := "5"+strings.Repeat("0", 63), "6"+strings.Repeat("0", 63)
	salaries := upload(t, db, anna.ID, UploadTarget{Parent: vault.ID}, "salaries.pdf", 4, secret)
	unread := upload(t, db, anna.ID, UploadTarget{Parent: vault.ID}, "unread.pdf", 4, other)
	if err := db.NoteAgentRead(ctx, anna.ID, salaries.File.ID); err != nil {
		t.Fatal(err)
	}
	marked := func(d Finished) bool {
		t.Helper()
		var wider bool
		q := "SELECT wider FROM file_versions WHERE file = $1 AND number = $2"
		args := []any{d.File.ID, d.Version}
		if d.Page != "" {
			q, args = "SELECT wider FROM attachments WHERE page = $1 AND id = $2", []any{d.Page, d.Attachment}
		}
		if err := db.pool.QueryRow(ctx, q, args...).Scan(&wider); err != nil {
			t.Fatal(err)
		}
		return wider
	}
	agent := asAgent(anna)
	for _, c := range []struct {
		name   string
		ctx    context.Context
		target UploadTarget
		sha    string
		link   bool
		want   bool
	}{
		{"the agent, what it read, where more read", agent, UploadTarget{Parent: open.ID}, secret, false, true},
		{"through a one-time link of the agent", asPerson(anna), UploadTarget{Parent: open.ID}, secret, true, true},
		{"the agent, what it read, where the same read", agent, UploadTarget{Parent: vault.ID}, secret, false, false},
		{"the agent, other content", agent, UploadTarget{Parent: open.ID}, "7" + strings.Repeat("0", 63), false, false},
		{"anna herself", asPerson(anna), UploadTarget{Parent: open.ID}, secret, false, false},
	} {
		d := uploadAs(t, db, c.ctx, anna.ID, c.target, c.name+".pdf", c.sha, c.link)
		if got := marked(d); got != c.want {
			t.Errorf("%s: marked %v, want %v", c.name, got, c.want)
		}
	}
	// The content of a file the agent did not read: nothing to compare with, whoever else read it.
	if err := db.NoteAgentRead(ctx, bob.ID, unread.File.ID); err != nil {
		t.Fatal(err)
	}
	if d := uploadAs(t, db, agent, anna.ID, UploadTarget{Parent: open.ID}, "unread copy.pdf", other, false); marked(d) {
		t.Error("an upload of content the agent did not read is marked")
	}
	// An attachment of a page more read.
	team, _ := db.createShared(ctx, anna, "Team")
	page, _ := db.CreatePage(ctx, anna, "Plan", team.ID)
	if d := uploadAs(t, db, agent, anna.ID, UploadTarget{Page: page.ID}, "attached.pdf", secret, false); !marked(d) {
		t.Error("an attachment with what the agent read, on a page more read, is not marked")
	}
	// A person who may edit the file checks the mark off, in the browser; an agent does not.
	first := uploadAs(t, db, agent, anna.ID, UploadTarget{Parent: open.ID}, "again.pdf", secret, false)
	if err := db.CheckFileVersion(agent, first.File.ID, anna.ID, first.Version); err == nil {
		t.Error("an agent checks the mark off")
	}
	if err := db.CheckFileVersion(asPerson(anna), first.File.ID, anna.ID, first.Version); err != nil || marked(first) {
		t.Errorf("anna checks the mark off: %v", err)
	}
	if err := db.CheckFileVersion(asPerson(anna), first.File.ID, anna.ID, first.Version); !errors.Is(err, ErrNotFound) {
		t.Errorf("checked twice: %v", err)
	}
	if v, err := db.FileVersions(ctx, first.File.ID, anna.ID); err != nil || len(v) != 1 || v[0].Wider {
		t.Errorf("the versions after the check: %+v %v", v, err)
	}
}
