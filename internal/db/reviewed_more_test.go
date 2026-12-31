// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/pagekind"
	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// TestReviewedRightsMatrix: who does not manage the place or may not change the page neither switches the mode nor sees,
// accepts or drops a proposal: a reader, the admin of a group that only reads, a delegated administrator, another
// tenant, a request in nobody's session and a session of one person acting for another.
func TestReviewedRightsMatrix(t *testing.T) {
	db, ctx := setup(t)
	team, folder, guide, _, second := reviewedGuide(t, db)
	if err := db.SetGrant(ctx, team.ID, Actor{ID: anna.ID}, ToTenant, "", RoleRead); err != nil {
		t.Fatal(err)
	}
	group, err := db.CreateGroup(asPerson(anna), admin, "Readers", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SetMember(asPerson(anna), admin, group.ID, bob.ID, true); err != nil {
		t.Fatal(err)
	}
	if err := db.SetGroupAdmin(asPerson(anna), admin, group.ID, bob.ID, true); err != nil {
		t.Fatal(err)
	}
	if err := db.SetGrant(ctx, team.ID, Actor{ID: anna.ID}, ToGroup, group.ID, RoleRead); err != nil {
		t.Fatal(err)
	}
	if err := db.SetGrant(ctx, team.ID, Actor{ID: anna.ID}, ToPerson, dora.ID, RoleNone); err != nil {
		t.Fatal(err)
	}
	_, err = db.EditBlock(asAgent(anna), guide.ID, second.ID, anna.ID, "1. Open the backup of last night.")
	id := proposed(t, err)[0]
	if _, err := db.CreateTenant(ctx, "acme", "Acme"); err != nil {
		t.Fatal(err)
	}
	acme := account.With(tenant.With(context.Background(), "acme"), account.User{ID: anna.ID, Login: "anna", Name: "Anna", AuthKind: account.AuthSession})
	for name, c := range map[string]struct {
		ctx    context.Context
		viewer string
		want   error
	}{
		"a reader":                        {asPerson(carl), carl.ID, ErrNotAllowed},
		"the admin of a group that reads": {asPerson(bob), bob.ID, ErrNotAllowed},
		"a delegated administrator":       {asPerson(dora), dora.ID, ErrNotFound},
		"another tenant":                  {acme, anna.ID, ErrNotFound},
		"nobody's session":                {inMain(), anna.ID, ErrSession},
		"carl's session for anna":         {asPerson(carl), anna.ID, ErrSession},
	} {
		if err := db.SetReviewed(c.ctx, folder.ID, Actor{ID: c.viewer}, false); !errors.Is(err, c.want) && !(c.want == ErrNotFound && errors.Is(err, ErrNotAllowed)) {
			t.Errorf("%s switches the mode: %v, want %v", name, err, c.want)
		}
		// Reading takes the viewer the request names, as every read does; the web passes the person signed in.
		if c.want != ErrSession {
			if list, err := db.Proposals(c.ctx, guide.ID, c.viewer); len(list) != 0 {
				t.Errorf("%s sees the proposals: %+v %v", name, list, err)
			}
		}
		if _, err := db.AcceptProposal(c.ctx, id, c.viewer, 0, nil); err == nil {
			t.Errorf("%s accepts", name)
		}
		if _, err := db.DropProposal(c.ctx, id, c.viewer); err == nil {
			t.Errorf("%s drops", name)
		}
	}
	if s, _ := db.ReviewStateOf(asPerson(anna), folder.ID, anna.ID); !s.Here {
		t.Error("the folder stays reviewed")
	}
	if p := proposalOf(t, db, guide.ID, anna.ID, id); p.Body != "1. Open the backup of last night." {
		t.Errorf("the proposal waits on: %+v", p)
	}
}

// TestAcceptEveryKindOfProposal: each kind of proposal, accepted by a person, does what it proposed, and is gone.
func TestAcceptEveryKindOfProposal(t *testing.T) {
	db := open(t)
	agent := asAgent(anna)
	team, folder, guide, first, second := reviewedGuide(t, db)
	elsewhere, _ := db.CreateFolder(asPerson(anna), anna, "Elsewhere", folder.ID)
	plus := People{"AB", "CD", "EF"}
	steps := []struct {
		name    string
		propose func() error
		holds   func() bool
	}{
		{"tags", func() error { _, err := db.SetTags(agent, guide.ID, anna.ID, []string{"backup"}); return err },
			func() bool {
				o, _ := db.Object(inMain(), guide.ID, bob.ID)
				return len(o.Tags) == 1 && o.Tags[0] == "backup"
			}},
		{"kind", func() error { _, err := db.SetPageKind(agent, guide.ID, anna.ID, pagekind.Tutorial); return err },
			func() bool { o, _ := db.Object(inMain(), guide.ID, bob.ID); return o.PageKind == pagekind.Tutorial }},
		{"description", func() error { _, err := db.SetDescription(agent, guide.ID, anna.ID, "How to restore."); return err },
			func() bool { o, _ := db.Object(inMain(), guide.ID, bob.ID); return o.Description == "How to restore." }},
		{"fields", func() error {
			_, err := db.SetPageFields(agent, guide.ID, anna.ID, Fields{Category: "ops", Plus: plus})
			return err
		}, func() bool {
			f, _ := db.PageFields(inMain(), guide.ID, bob.ID)
			return f.Category == "ops" && slices.Equal(f.Plus, plus)
		}},
		{"move within the place", func() error { _, err := db.Move(agent, guide.ID, anna.ID, elsewhere.ID, ""); return err },
			func() bool { o, _ := db.Object(inMain(), guide.ID, bob.ID); return o.Parent == elsewhere.ID }},
		{"block moved first", func() error { return db.MoveBlock(agent, guide.ID, second.ID, anna.ID, "") },
			func() bool {
				b := pageText(t, db, guide.ID, bob.ID)
				return len(b) == 2 && b[0] == second.ID+":"+second.Body
			}},
		{"block deleted", func() error { return db.DeleteBlock(agent, guide.ID, first.ID, anna.ID) },
			func() bool {
				b := pageText(t, db, guide.ID, bob.ID)
				return len(b) == 1 && b[0] == second.ID+":"+second.Body
			}},
	}
	for _, s := range steps {
		ids := proposed(t, s.propose())
		if s.holds() {
			t.Fatalf("%s: holds before it is accepted", s.name)
		}
		p := proposalOf(t, db, guide.ID, bob.ID, ids[0])
		if _, err := db.AcceptProposal(asPerson(bob), ids[0], bob.ID, p.Version, nil); err != nil {
			t.Fatalf("%s: accept: %v", s.name, err)
		}
		if !s.holds() {
			t.Errorf("%s: does not hold after it was accepted", s.name)
		}
		if list, _ := db.Proposals(inMain(), guide.ID, bob.ID); len(list) != 0 {
			t.Errorf("%s: still waits: %+v", s.name, list)
		}
	}
	_ = team
}

// TestAcceptWithTheRightsOfThePerson: accepting does the change as the person, so a move to a place the person may not
// change is refused, and the proposal waits for someone who may.
func TestAcceptWithTheRightsOfThePerson(t *testing.T) {
	db := open(t)
	_, _, guide, _, _ := reviewedGuide(t, db)
	// A space of its own that everyone only reads: its entry for the tenant takes the place of edit.
	closed, err := db.createShared(inMain(), anna, "Closed")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SetReviewed(asPerson(anna), closed.ID, Actor{ID: anna.ID}, true); err != nil {
		t.Fatal(err)
	}
	if err := db.SetGrant(inMain(), closed.ID, Actor{ID: anna.ID}, ToTenant, "", RoleRead); err != nil {
		t.Fatal(err)
	}
	_, err = db.Move(asAgent(anna), guide.ID, anna.ID, closed.ID, "")
	id := proposed(t, err)[0]
	if _, err := db.AcceptProposal(asPerson(bob), id, bob.ID, 0, nil); !errors.Is(err, ErrNotAllowed) {
		t.Errorf("bob may not put it there: %v", err)
	}
	if o, _ := db.Object(inMain(), guide.ID, anna.ID); o.Parent == closed.ID {
		t.Error("the page stays where it was")
	}
	if _, err := db.AcceptProposal(asPerson(anna), id, anna.ID, 0, nil); err != nil {
		t.Errorf("anna may: %v", err)
	}
	if o, _ := db.Object(inMain(), guide.ID, anna.ID); o.Parent != closed.ID {
		t.Error("anna's accept moved it")
	}
}

// TestAcceptingAtOnce: two people accept the same proposal at the same moment, and an agent proposes the same change
// again while a person accepts it: one wins, nothing hangs, nothing is applied twice.
func TestAcceptingAtOnce(t *testing.T) {
	db := open(t)
	_, _, guide, _, second := reviewedGuide(t, db)
	ctx, cancel := context.WithTimeout(inMain(), 30*time.Second)
	defer cancel()
	inTime := func(c context.Context, u account.User) context.Context {
		u.AuthKind = account.AuthSession
		return account.With(c, u)
	}
	for _, op := range []string{"block", "title"} {
		var id int64
		var version int64
		if op == "block" {
			_, err := db.EditBlock(asAgent(anna), guide.ID, second.ID, anna.ID, "1. Open it at once.")
			id = proposed(t, err)[0]
			version = proposalOf(t, db, guide.ID, anna.ID, id).Version
		} else {
			_, err := db.Rename(asAgent(anna), guide.ID, anna.ID, "Restore at once")
			id = proposed(t, err)[0]
		}
		var wg sync.WaitGroup
		errs := make([]error, 2)
		for k, u := range []account.User{anna, bob} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, errs[k] = db.AcceptProposal(inTime(ctx, u), id, u.ID, version, nil)
			}()
		}
		wg.Wait()
		if ctx.Err() != nil {
			t.Fatalf("%s: accepting at once hangs", op)
		}
		won := 0
		for _, err := range errs {
			if err == nil {
				won++
			} else if !errors.Is(err, ErrStale) && !errors.Is(err, ErrNotFound) {
				t.Errorf("%s: the loser gets another error: %v", op, err)
			}
		}
		if won != 1 {
			t.Errorf("%s: %d accepted, want 1: %v", op, won, errs)
		}
	}
	if v, _ := db.Versions(inMain(), guide.ID, anna.ID, 10); len(v) > 0 && v[0].Origin != "proposal of Anna Berg by an agent, accepted" {
		t.Errorf("the block was accepted once: %+v", v[0])
	}

	// An agent proposes the title anew while a person accepts the older one.
	for range 5 {
		_, err := db.Rename(asAgent(anna), guide.ID, anna.ID, "Older")
		id := proposed(t, err)[0]
		var wg sync.WaitGroup
		var acceptErr, proposeErr error
		wg.Add(2)
		go func() { defer wg.Done(); _, acceptErr = db.AcceptProposal(inTime(ctx, bob), id, bob.ID, 0, nil) }()
		go func() { defer wg.Done(); _, proposeErr = db.Rename(asAgent(anna), guide.ID, anna.ID, "Newer") }()
		wg.Wait()
		if ctx.Err() != nil {
			t.Fatal("accepting against a new proposal hangs")
		}
		if acceptErr != nil && !errors.Is(acceptErr, ErrStale) && !errors.Is(acceptErr, ErrNotFound) {
			t.Errorf("accept: %v", acceptErr)
		}
		if !IsProposed(proposeErr) {
			t.Errorf("the new proposal: %v", proposeErr)
		}
		list, _ := db.Proposals(inMain(), guide.ID, anna.ID)
		titles := 0
		for _, p := range list {
			if p.Op == ProposeTitle {
				titles++
				if p.Value != "Newer" {
					t.Errorf("what waits is the newer proposal: %+v", p)
				}
			}
		}
		if titles != 1 {
			t.Errorf("one title waits: %d", titles)
		}
		for _, p := range list {
			if _, err := db.DropProposal(asPerson(anna), p.ID, anna.ID); err != nil {
				t.Fatal(err)
			}
		}
	}
}

// TestTheRestOfTheDoors: the doors the attack round of TestAgentsFindNoWayAroundTheReview leaves out: what was removed
// and comes back, a copy of it kept (both wait as proposals since T-124), the passwords in the text, the versions of a
// file, web tools.
func TestTheRestOfTheDoors(t *testing.T) {
	db := open(t)
	agent := asAgent(anna)
	person := asPerson(anna)
	team, _, guide, first, _ := reviewedGuide(t, db)
	free, _ := db.CreatePageOf(person, anna, "Free", team.ID, "", pagekind.HowTo)
	if _, err := db.AddBlock(person, guide.ID, anna.ID, first.ID, `::embed{ref="`+free.ID+`#b7"}`); err != nil {
		t.Fatal(err)
	}
	var gone, freeGone int64
	if err := db.pool.QueryRow(person, `INSERT INTO removed (page, target, blocks, after, removed_by) VALUES ($1, 'b7', '[{"id":"b7","body":"Old step."}]', $2, $3) RETURNING id`,
		guide.ID, first.ID, anna.ID).Scan(&gone); err != nil {
		t.Fatal(err)
	}
	if err := db.pool.QueryRow(person, `INSERT INTO removed (page, target, blocks, after, removed_by) VALUES ($1, 'b7', '[{"id":"b7","body":"Free step."}]', '', $2) RETURNING id`,
		free.ID, anna.ID).Scan(&freeGone); err != nil {
		t.Fatal(err)
	}
	seal := func(string) ([]byte, error) { return []byte("sealed"), nil }
	secret, err := db.CreatePageSecret(person, guide.ID, anna.ID, seal)
	if err != nil {
		t.Fatal(err)
	}
	before := placeState(t, db, guide.ID)
	for name, do := range map[string]func() error{
		"restore what was removed":       func() error { return db.RestoreRemoved(agent, gone, anna.ID) },
		"keep a copy in the guide":       func() error { return db.KeepCopy(agent, freeGone, guide.ID, anna.ID) },
		"a new password in the text":     func() error { _, err := db.CreatePageSecret(agent, guide.ID, anna.ID, seal); return err },
		"change a password":              func() error { return db.ChangePageSecret(agent, secret, anna.ID, seal) },
		"restore a password":             func() error { return db.RestorePageSecret(agent, secret, anna.ID, 1, nil) },
		"delete a password":              func() error { return db.DeletePageSecret(agent, secret, anna.ID) },
		"who reads a password":           func() error { return db.SetPageSecretReaders(agent, secret, anna.ID, true, nil) },
		"a web tool":                     func() error { _, err := db.PutTool(agent, anna.ID, ToolIn{Place: team.ID, Name: "t"}); return err },
		"an older version of a web tool": func() error { _, err := db.RestoreToolVersion(agent, "x", 1, anna.ID); return err },
	} {
		err := Refusal(do())
		// Agents reach no password of a page that exists (not found, not allowed); the rest is refused as reviewed.
		password := strings.Contains(name, "a password")
		if err == nil || !(IsProposed(err) && !password || errors.Is(err, ErrReviewed) || errors.Is(err, ErrAgent) || password && (errors.Is(err, ErrNotFound) || errors.Is(err, ErrNotAllowed))) {
			t.Errorf("%s: %v", name, err)
		}
		if now := placeState(t, db, guide.ID); now != before {
			t.Fatalf("%s: the guide changed:\n%s\nwas\n%s", name, now, before)
		}
	}
	// The guard of the database holds the passwords of the page too.
	if _, err := db.pool.Exec(agent, "UPDATE page_secrets SET restricted = NOT restricted WHERE id = $1", secret); !errors.Is(Refusal(err), ErrReviewed) {
		t.Errorf("the guard of the database keeps the passwords: %v", err)
	}
	if _, err := db.pool.Exec(agent, "DELETE FROM page_secret_versions WHERE secret = $1", secret); !errors.Is(Refusal(err), ErrReviewed) {
		t.Errorf("the guard of the database keeps the versions of a password: %v", err)
	}
	var versions int
	if err := db.pool.QueryRow(person, "SELECT count(*) FROM page_secret_versions WHERE secret = $1", secret).Scan(&versions); err != nil || versions != 1 {
		t.Errorf("the password keeps its one version: %d %v", versions, err)
	}

	// An older version of a file in a reviewed place comes back through a person only.
	inbox, file := notesFile(t, db)
	upload(t, db, anna.ID, UploadTarget{File: file.ID}, "offer.pdf", 10, sha(9))
	if err := db.SetReviewed(person, inbox.ID, Actor{ID: anna.ID}, true); err != nil {
		t.Fatal(err)
	}
	if _, err := db.RestoreVersion(agent, file.ID, anna.ID, 1); !errors.Is(Refusal(err), ErrReviewed) {
		t.Errorf("an agent restores a version of a file: %v", err)
	}
	if _, err := db.RestoreVersion(person, file.ID, anna.ID, 1); err != nil {
		t.Errorf("a person restores it: %v", err)
	}
}

// TestProposalsCountInTheStorage: what an agent proposes counts in the storage of the tenant, with its text and value;
// past the limit of the hoster it is refused and nothing is kept, and taking a proposal back gives the room back
// (migration 088).
func TestProposalsCountInTheStorage(t *testing.T) {
	db := open(t)
	main, agent, person := inMain(), asAgent(anna), asPerson(anna)
	_, folder, guide, _, second := reviewedGuide(t, db)
	used := func() int64 {
		t.Helper()
		var n int64
		if err := db.pool.QueryRow(main, `SELECT `+storageUsed).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	count := func() int {
		t.Helper()
		var n int
		if err := db.pool.QueryRow(main, "SELECT count(*) FROM proposals").Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	before := used()
	text := "1. Open the backup of last night."
	_, err := db.EditBlock(agent, guide.ID, second.ID, anna.ID, text)
	edit := proposed(t, err)[0]
	if grown := used() - before; grown != int64(len(text))+2 {
		t.Errorf("a proposal of a block takes its text: grew by %d", grown)
	}
	// The limit is what is used now: no proposal of any kind fits any more, and none is kept.
	full := used()
	if err := db.SetTenantLimits(main, tenant.Main, HosterLimits{MaxStorage: &full}); err != nil {
		t.Fatal(err)
	}
	n := count()
	if _, err := db.AddBlock(agent, guide.ID, anna.ID, second.ID, "2. Copy the files back."); !errors.Is(err, ErrQuota) {
		t.Errorf("a block past the limit: %v", err)
	}
	if _, err := db.Rename(agent, guide.ID, anna.ID, "Restore a backup"); !errors.Is(err, ErrQuota) {
		t.Errorf("a title past the limit: %v", err)
	}
	if _, err := db.CreatePageOf(agent, anna, "Check a backup", folder.ID, "", pagekind.HowTo); !errors.Is(err, ErrQuota) {
		t.Errorf("a new page past the limit: %v", err)
	}
	if count() != n || used() != full {
		t.Errorf("nothing is kept past the limit: %d proposals (were %d), %d bytes (were %d)", count(), n, used(), full)
	}
	// Taking one back gives its room back.
	if _, err := db.DropProposal(person, edit, anna.ID); err != nil {
		t.Fatal(err)
	}
	if used() != before {
		t.Errorf("a proposal taken back frees its room: %d, was %d", used(), before)
	}
	_, err = db.Rename(agent, guide.ID, anna.ID, "Restore a backup")
	proposed(t, err)
}

// TestAProposalShowsNothingOlderThanTheHorizon (review of T-35, as M4 of T-40 for diffs): an agent of anna proposes a
// change to a block that names a price only anna reads; anna takes the price out herself. Then carl may edit the page,
// without the history. The proposal shows him no text from before he came and he cannot accept it; anna still decides it.
func TestAProposalShowsNothingOlderThanTheHorizon(t *testing.T) {
	db, ctx := setup(t)
	own, err := db.CreateCollection(ctx, anna, "Own", "")
	if err != nil {
		t.Fatal(err)
	}
	folder, err := db.CreateFolder(asPerson(anna), anna, "Offers", own.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SetReviewed(asPerson(anna), folder.ID, Actor{ID: anna.ID}, true); err != nil {
		t.Fatal(err)
	}
	page, err := db.CreatePageOf(asPerson(anna), anna, "Offer", folder.ID, "", pagekind.HowTo)
	if err != nil {
		t.Fatal(err)
	}
	b, err := db.AddBlock(asPerson(anna), page.ID, anna.ID, "", "Our lowest price is 7000.")
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.EditBlock(asAgent(anna), page.ID, b.ID, anna.ID, "Our lowest price is 7000. Call us.")
	ids := proposed(t, err)
	_, err = db.Rename(asAgent(anna), page.ID, anna.ID, "Offer at 7000")
	title := proposed(t, err)[0]
	if _, err := db.EditBlock(asPerson(anna), page.ID, b.ID, anna.ID, "Price on request."); err != nil {
		t.Fatal(err)
	}
	time.Sleep(5 * time.Millisecond)
	if err := db.SetGrant(ctx, page.ID, admin, ToPerson, carl.ID, RoleEdit); err != nil {
		t.Fatal(err)
	}
	// The counter-check: carl reads no version from before he came.
	for _, v := range must(db.Versions(ctx, page.ID, carl.ID, 100)) {
		if strings.Contains(v.Body, "7000") {
			t.Fatalf("carl reads the price in the versions already: %+v", v)
		}
	}
	for _, id := range []int64{ids[0], title} {
		p := proposalOf(t, db, page.ID, carl.ID, id)
		if !p.Older || strings.Contains(p.Body, "7000") || strings.Contains(p.Now, "7000") || strings.Contains(p.Value, "7000") {
			t.Errorf("carl, who began to read after the price went, reads it in the proposal: %+v", p)
		}
		version := int64(0)
		if p.Op == ProposeBlock {
			version = p.Version
		}
		if _, err := db.AcceptProposal(asPerson(carl), id, carl.ID, version, nil); !errors.Is(err, ErrProposalOlder) {
			t.Errorf("carl accepts a proposal from before he came (%s): %v", p.Op, err)
		}
	}
	// Anna reads the whole page and decides it.
	if p := proposalOf(t, db, page.ID, anna.ID, title); p.Older || p.Value == "" {
		t.Errorf("anna sees the proposal: %+v", p)
	}
	if _, err := db.AcceptProposal(asPerson(anna), title, anna.ID, 0, nil); err != nil {
		t.Errorf("anna accepts: %v", err)
	}
}

// TestAnAgentKeepsNoTableOfAReviewedFile (review of T-35): confirming that a range of a file changed is a person's, so in
// a reviewed place an agent does not reset its anchor and the hint of the pages that embed it.
func TestAnAgentKeepsNoTableOfAReviewedFile(t *testing.T) {
	db := open(t)
	inbox, file := notesFile(t, db)
	rng := FileTable{Kind: TableRange, Sheet: "S1", Range: "A1:B1", Anchor: []string{"a", "b"}, FoundBlob: sha(1)}
	table, _, err := db.ChooseTable(inMain(), file.ID, anna.ID, rng)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SetReviewed(asPerson(anna), inbox.ID, Actor{ID: anna.ID}, true); err != nil {
		t.Fatal(err)
	}
	if err := db.KeepTable(asAgent(anna), file.ID, table.ID, anna.ID, []string{"c", "d"}); !errors.Is(err, ErrReviewed) {
		t.Errorf("an agent keeps a table in a reviewed place: %v", err)
	}
	if got, err := db.FileTableOf(inMain(), file.ID, table.ID, anna.ID); err != nil || got.Anchor[0] != "a" {
		t.Errorf("the anchor stays: %+v %v", got, err)
	}
	if err := db.KeepTable(asPerson(anna), file.ID, table.ID, anna.ID, []string{"c", "d"}); err != nil {
		t.Errorf("a person keeps it: %v", err)
	}
}

// TestAProposalThatFailsStays (review of T-35): accepting a change of a page takes the proposal and makes the change
// through its door; when the change fails, the proposal is there again as it was, and when it is made, the proposal is
// gone and not accepted twice.
func TestAProposalThatFailsStays(t *testing.T) {
	db := open(t)
	agent, person := asAgent(anna), asPerson(anna)
	_, folder, guide, _, _ := reviewedGuide(t, db)
	target, err := db.CreateFolder(person, anna, "Older", folder.ID)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Move(agent, guide.ID, anna.ID, target.ID, "")
	id := proposed(t, err)[0]
	before := proposalOf(t, db, guide.ID, anna.ID, id)
	if err := db.Delete(person, target.ID, anna.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.AcceptProposal(person, id, anna.ID, 0, nil); err == nil {
		t.Fatal("a move into a folder in the trash is accepted")
	}
	if again := proposalOf(t, db, guide.ID, anna.ID, id); again.Op != before.Op || again.Author != before.Author || !again.At.Equal(before.At) {
		t.Errorf("the proposal is back as it was: %+v, was %+v", again, before)
	}
	if _, err := db.Restore(person, target.ID, anna.ID); err != nil {
		t.Fatal(err)
	}
	if p := proposalOf(t, db, guide.ID, anna.ID, id); p.Value != before.Value {
		t.Errorf("where it moves, again: %q, was %q", p.Value, before.Value)
	}
	if _, err := db.AcceptProposal(person, id, anna.ID, 0, nil); err != nil {
		t.Fatalf("accepted once the folder is back: %v", err)
	}
	if moved, err := db.Object(inMain(), guide.ID, anna.ID); err != nil || moved.Parent != target.ID {
		t.Errorf("the guide moved: %+v %v", moved, err)
	}
	if _, err := db.AcceptProposal(person, id, anna.ID, 0, nil); !errors.Is(err, ErrProposalStale) {
		t.Errorf("accepted twice: %v", err)
	}
}

// TestAKindIsAcceptedForTheTextAsItWas (review of T-35): an agent proposes to make its reference page a how-to, then
// goes on changing the page, which is still its own side. Accepting the kind would make text the person did not see
// human documentation, so the proposal says it is stale and is refused until the agent proposes anew.
func TestAKindIsAcceptedForTheTextAsItWas(t *testing.T) {
	db := open(t)
	agent, person := asAgent(anna), asPerson(anna)
	_, folder, _, _, _ := reviewedGuide(t, db)
	ref, err := db.CreatePageOf(agent, anna, "API", folder.ID, "", pagekind.Reference)
	if err != nil {
		t.Fatal(err)
	}
	b, err := db.AddBlock(agent, ref.ID, anna.ID, "", "GET /api/doc")
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.SetPageKind(agent, ref.ID, anna.ID, pagekind.HowTo)
	id := proposed(t, err)[0]
	if p := proposalOf(t, db, ref.ID, anna.ID, id); p.Stale {
		t.Errorf("nothing changed yet: %+v", p)
	}
	time.Sleep(5 * time.Millisecond)
	if _, err := db.EditBlock(agent, ref.ID, b.ID, anna.ID, "GET /api/doc and more the person never saw"); err != nil {
		t.Fatal(err)
	}
	if p := proposalOf(t, db, ref.ID, anna.ID, id); !p.Stale {
		t.Errorf("the kind of a page changed since: %+v", p)
	}
	if _, err := db.AcceptProposal(person, id, anna.ID, 0, nil); !errors.Is(err, ErrProposalStale) {
		t.Errorf("a kind accepted over text the person did not see: %v", err)
	}
	// Proposed anew, it is accepted.
	_, err = db.SetPageKind(agent, ref.ID, anna.ID, pagekind.HowTo)
	again := proposed(t, err)[0]
	if _, err := db.AcceptProposal(person, again, anna.ID, 0, nil); err != nil {
		t.Errorf("proposed anew: %v", err)
	}
}
