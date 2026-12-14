// SPDX-License-Identifier: MIT

package db

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/pagekind"
)

// TestBlocksAtAVersion: the page as it stood at a version, for the diff of a conflict (T-37): a block changed since has
// its old text, one made since is not there, one deleted since is. Old versions hold what was taken out, so only whoever
// may change the page reads them: bob, who only reads, and a stranger get nothing.
func TestBlocksAtAVersion(t *testing.T) {
	db, ctx := setup(t)
	team, _ := db.createShared(ctx, anna, "Team")
	page, _ := db.CreatePage(ctx, anna, "Plan", team.ID)
	one, _ := db.AddBlock(ctx, page.ID, anna.ID, "", "One.")
	two, _ := db.AddBlock(ctx, page.ID, anna.ID, one.ID, "Two.")
	v, _ := db.PageVersion(ctx, page.ID, anna.ID)
	if _, err := db.WriteBlocks(ctx, page.ID, anna.ID, v, "", []Block{{ID: one.ID, Body: "One, changed."}, {Body: "Three."}}, false); err != nil {
		t.Fatal(err)
	}
	then, err := db.BlocksAt(ctx, page.ID, anna.ID, v)
	if err != nil {
		t.Fatal(err)
	}
	if len(then) != 2 || then[0] != (Block{ID: one.ID, Body: "One."}) || then[1] != (Block{ID: two.ID, Body: "Two."}) {
		t.Errorf("the page at version %d: %+v", v, then)
	}
	now, _ := db.Blocks(ctx, page.ID, anna.ID)
	changes := ChangesSince(then, now)
	kinds := map[string]int{}
	for _, c := range changes {
		kinds[c.Kind]++
	}
	if len(changes) != 3 || kinds[ChangeAdded] != 1 || kinds[ChangeChanged] != 1 || kinds[ChangeDeleted] != 1 {
		t.Errorf("the changes since: %+v", changes)
	}
	if _, err := db.SetAccess(ctx, team.ID, Actor{ID: anna.ID}, "read"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.BlocksAt(ctx, page.ID, bob.ID, v); !errors.Is(err, ErrNotAllowed) {
		t.Errorf("bob, who only reads, reads the old version: %v", err)
	}
	mine, _ := db.CreateCollection(ctx, anna, "Mine", "")
	private, _ := db.CreatePage(ctx, anna, "Private", mine.ID)
	if _, err := db.BlocksAt(ctx, private.ID, bob.ID, 1<<40); !errors.Is(err, ErrNotFound) {
		t.Errorf("bob reads a page he does not see: %v", err)
	}
}

// TestMoveSectionTo: a section moves into another page whole, in its order, and its old addresses redirect; what embeds
// it follows. Attack: an agent moves a section to where more people read (B-5), a person who may only read the target
// moves into it, and a section is moved inside its own page.
func TestMoveSectionTo(t *testing.T) {
	db, ctx := setup(t)
	team, _ := db.createShared(ctx, anna, "Team")
	from, _ := db.CreatePage(ctx, anna, "Big", team.ID)
	to, _ := db.CreatePage(ctx, anna, "Part", team.ID)
	var ids []string
	after := ""
	for _, body := range []string{"Intro.", "## Network", "Switches.", "### Ports", "Port 9100.", "## Power", "UPS."} {
		b, err := db.AddBlock(ctx, from.ID, anna.ID, after, body)
		if err != nil {
			t.Fatal(err)
		}
		ids, after = append(ids, b.ID), b.ID
	}
	user, _ := db.CreatePage(ctx, anna, "User", team.ID)
	if _, err := db.AddBlock(ctx, user.ID, anna.ID, "", `::embed{ref="`+from.ID+`#`+ids[1]+`.section"}`); err != nil {
		t.Fatal(err)
	}
	moved, err := db.MoveSectionTo(ctx, from.ID, ids[1], anna.ID, to.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(moved) != 4 {
		t.Fatalf("moved %v", moved)
	}
	var left, there []string
	for _, b := range must(db.Blocks(ctx, from.ID, anna.ID)) {
		left = append(left, b.Body)
	}
	for _, b := range must(db.Blocks(ctx, to.ID, anna.ID)) {
		there = append(there, b.Body)
	}
	if !slices.Equal(left, []string{"Intro.", "## Power", "UPS."}) || !slices.Equal(there, []string{"## Network", "Switches.", "### Ports", "Port 9100."}) {
		t.Errorf("after the move: left %v, there %v", left, there)
	}
	if got, ok := db.Redirect(ctx, Address{Object: from.ID, Block: ids[3]}, anna.ID); !ok || got.Object != to.ID || got.Block != moved[2] {
		t.Errorf("the old address of a sub block: %+v %v", got, ok)
	}
	if body := must(db.Blocks(ctx, user.ID, anna.ID))[0].Body; body != `::embed{ref="`+to.ID+`#`+moved[0]+`.section"}` {
		t.Errorf("the embedding did not follow: %s", body)
	}
	if _, err := db.MoveSectionTo(ctx, to.ID, moved[0], anna.ID, to.ID, ""); !errors.Is(err, ErrSectionHere) {
		t.Errorf("a section moved inside its page: %v", err)
	}
	// An agent publishes nothing: from anna's own notes into the shared space.
	mine, _ := db.CreateCollection(ctx, anna, "Mine", "")
	draft, _ := db.CreatePage(ctx, anna, "Draft", mine.ID)
	secret, _ := db.AddBlock(ctx, draft.ID, anna.ID, "", "## Salaries")
	if _, err := db.AddBlock(ctx, draft.ID, anna.ID, secret.ID, "Band 4."); err != nil {
		t.Fatal(err)
	}
	if _, err := db.MoveSectionTo(asAgent(anna), draft.ID, secret.ID, anna.ID, to.ID, ""); !errors.Is(err, ErrNotAllowed) {
		t.Errorf("an agent moves a private section into a shared page: %v", err)
	}
	if n := len(must(db.Blocks(ctx, draft.ID, anna.ID))); n != 2 {
		t.Errorf("the draft lost %d blocks", 2-n)
	}
	// Bob may only read Team: he moves nothing out of or into it.
	if _, err := db.SetAccess(ctx, team.ID, Actor{ID: anna.ID}, "read"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.MoveSectionTo(ctx, from.ID, ids[5], bob.ID, to.ID, ""); !errors.Is(err, ErrNotAllowed) {
		t.Errorf("bob moves a section of a page he only reads: %v", err)
	}
	bobs, _ := db.CreateCollection(ctx, bob, "Bob's", "")
	own, _ := db.CreatePage(ctx, bob, "Own", bobs.ID)
	heading, _ := db.AddBlock(ctx, own.ID, bob.ID, "", "## Mine")
	if _, err := db.MoveSectionTo(ctx, own.ID, heading.ID, bob.ID, to.ID, ""); !errors.Is(err, ErrNotAllowed) {
		t.Errorf("bob moves his section into a page he only reads: %v", err)
	}
}

// TestPagesOfKind: the filter of a search by kind names the pages of the kind the viewer sees, never another's private
// page or one in the trash.
func TestPagesOfKind(t *testing.T) {
	db, ctx := setup(t)
	team, _ := db.createShared(ctx, anna, "Team")
	howto, _ := db.CreatePage(ctx, anna, "How", team.ID)
	other, _ := db.CreatePage(ctx, anna, "Ref", team.ID)
	mine, _ := db.CreateCollection(ctx, anna, "Mine", "")
	private, _ := db.CreatePage(ctx, anna, "Private how", mine.ID)
	for _, p := range []Object{howto, private} {
		if _, err := db.SetPageKind(ctx, p.ID, anna.ID, pagekind.HowTo); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.SetPageKind(ctx, other.ID, anna.ID, pagekind.Reference); err != nil {
		t.Fatal(err)
	}
	if got, more, err := db.PagesOfKind(ctx, anna.ID, pagekind.HowTo); err != nil || more || !slices.Equal(sorted(got), sorted([]string{howto.ID, private.ID})) {
		t.Errorf("anna's how-tos: %v %v %v", got, more, err)
	}
	if got, _, _ := db.PagesOfKind(ctx, bob.ID, pagekind.HowTo); !slices.Equal(got, []string{howto.ID}) {
		t.Errorf("bob finds anna's private page by its kind: %v", got)
	}
	if _, _, err := db.PagesOfKind(ctx, bob.ID, "recipe"); !errors.Is(err, ErrKind) {
		t.Errorf("an unknown kind: %v", err)
	}
}

func sorted(list []string) []string {
	out := slices.Clone(list)
	slices.Sort(out)
	return out
}

// TestSetDescription: whoever may change an object sets its description, one line of at most 120 characters; line
// breaks become spaces, empty takes it away. Attack: bob, who only reads, an agent limited to reading, and a description
// too long are refused, and nothing changes.
func TestSetDescription(t *testing.T) {
	db, ctx := setup(t)
	team, _ := db.createShared(ctx, anna, "Team")
	page, _ := db.CreatePage(ctx, anna, "Plan", team.ID)
	o, err := db.SetDescription(ctx, page.ID, anna.ID, "  What we\nbuild next.  ")
	if err != nil || o.Description != "What we build next." {
		t.Fatalf("set: %q %v", o.Description, err)
	}
	long := strings.Repeat("ä", MaxDescription+1)
	if _, err := db.SetDescription(ctx, page.ID, anna.ID, long); !errors.Is(err, ErrDescription) {
		t.Errorf("121 characters: %v", err)
	}
	if o, err := db.SetDescription(ctx, page.ID, anna.ID, long[:2*MaxDescription]); err != nil || len([]rune(o.Description)) != MaxDescription {
		t.Errorf("120 characters of two bytes each: %v", err)
	}
	if _, err := db.SetAccess(ctx, team.ID, Actor{ID: anna.ID}, "read"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.SetDescription(ctx, page.ID, bob.ID, "Bob's."); !errors.Is(err, ErrNotAllowed) {
		t.Errorf("bob, who only reads: %v", err)
	}
	if err := db.SetAgentLimit(ctx, anna.ID, []string{ActRead}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.SetDescription(asAgent(anna), page.ID, anna.ID, "An agent's."); !errors.Is(err, ErrNotAllowed) {
		t.Errorf("an agent limited to reading: %v", err)
	}
	if o, _ := db.Object(ctx, page.ID, anna.ID); o.Description != strings.Repeat("ä", MaxDescription) {
		t.Errorf("a refused description changed it: %q", o.Description)
	}
	if o, err := db.SetDescription(ctx, page.ID, anna.ID, ""); err != nil || o.Description != "" {
		t.Errorf("empty takes it away: %q %v", o.Description, err)
	}
}
