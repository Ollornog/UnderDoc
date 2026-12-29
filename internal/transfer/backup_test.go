// SPDX-License-Identifier: MIT

package transfer

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/tenant"
)

var (
	// carl gets the group Sales from the sign-in, the same name as a local group; dora is only in the first database.
	carl = account.User{ID: "u-carl", Login: "carl", Name: "Carl", Groups: []string{"Sales"}}
	dora = account.User{ID: "u-dora", Login: "dora", Name: "Dora"}
)

// backupFS writes everything of a database as `underdoc export` does, with the owners and groups only the command
// line writes (T-75), into a map of files.
func backupFS(t *testing.T, database *db.DB, withBackup bool) fstest.MapFS {
	t.Helper()
	ctx := tenant.With(context.Background(), tenant.Main)
	shared, private, err := database.Everything(ctx)
	if err != nil {
		t.Fatal(err)
	}
	tree := Tree{Shared: shared, Private: private, Sources: withBackup}
	if withBackup {
		rights, err := database.RightsOut(ctx)
		if err != nil {
			t.Fatal(err)
		}
		tree.Backup = &Backup{Logins: map[string]string{}, Groups: rights.Groups}
		for _, a := range rights.Accounts {
			tree.Backup.Logins[a.ID] = a.Login
		}
		if tree.Backup.History, tree.Backup.ReadSince, err = database.HistoryOut(ctx); err != nil {
			t.Fatal(err)
		}
	}
	out := fstest.MapFS{}
	if _, err := Write(tree, func(name string, data []byte) error {
		out[name] = &fstest.MapFile{Data: data}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return out
}

// objectsByPlace are the objects of the documents by the titles of the path to them, private notes under private/<login>.
func objectsByPlace(t *testing.T, database *db.DB) map[string]db.Object {
	t.Helper()
	shared, private, err := database.Everything(tenant.With(context.Background(), tenant.Main))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]db.Object{}
	var walk func(n *db.Node, at string)
	walk = func(n *db.Node, at string) {
		at += "/" + n.Title
		out[at] = n.Object
		for _, k := range n.Kids {
			walk(k, at)
		}
	}
	for _, s := range shared {
		walk(s, "")
	}
	for _, p := range private {
		walk(p.Node, "private/"+p.Login)
	}
	return out
}

// decisions are every action of each account on every object, and the owner of every object by login.
func decisions(t *testing.T, database *db.DB, users ...account.User) map[string]string {
	t.Helper()
	ctx := tenant.With(context.Background(), tenant.Main)
	logins := map[string]string{}
	for _, u := range users {
		logins[u.ID] = u.Login
	}
	out := map[string]string{}
	for at, o := range objectsByPlace(t, database) {
		out[at+" owner"] = logins[o.Owner]
		for _, u := range users {
			for _, action := range db.Actions {
				ok, err := database.May(ctx, o.ID, u.ID, action)
				if err != nil {
					t.Fatal(err)
				}
				out[at+" "+u.Login+" "+action] = map[bool]string{true: "yes", false: "no"}[ok]
			}
		}
	}
	return out
}

// TestBackupCarriesGroupsAndOwners: UnderDoc's own backup brings the local groups and the owners back (T-75). The
// first database has local groups inside one or two others, an admin who is no member, an archived group whose deny
// still holds, a group of the sign-in inside a local one and named like another local one, entries of each, a page
// with an owner of its own and a collection of another account. Exported and restored into an empty database, every
// action of every account on every object, every owner, and the groups with their places, admins, members and
// archive are the same.
func TestBackupCarriesGroupsAndOwners(t *testing.T) {
	ctx := tenant.With(context.Background(), tenant.Main)
	first := open(t)
	for _, u := range []account.User{carl, dora} {
		if err := first.SeeAccount(ctx, u); err != nil {
			t.Fatal(err)
		}
	}
	admin := db.Actor{ID: anna.ID, Admin: true}
	ok := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	team := shared(t, first, anna, "Team")
	plans := must[db.Object](t)(first.CreateFolder(ctx, anna, "Plans", team.ID))
	budget := must[db.Object](t)(first.CreatePage(ctx, anna, "Budget", plans.ID))
	bobs := must[db.Object](t)(first.CreatePage(ctx, anna, "Bob's page", team.ID))
	must[db.Object](t)(first.CreatePage(ctx, anna, "Below Bob's", bobs.ID))
	ok(first.TransferOwner(account.With(ctx, account.User{ID: anna.ID, Login: "anna", AuthKind: account.AuthSession}), bobs.ID, admin, bob.ID))
	space := must[db.Object](t)(first.CreateCollection(ctx, bob, "Bob's space", ""))
	must[db.Object](t)(first.CreatePage(ctx, bob, "Notes of Bob", space.ID))
	doras := must[db.Object](t)(first.CreateCollection(ctx, dora, "Dora's space", ""))

	all := must[db.Group](t)(first.CreateGroup(ctx, admin, "All", "Everyone of the team", ""))
	sales := must[db.Group](t)(first.CreateGroup(ctx, admin, "Sales", "", all.ID))
	ops := must[db.Group](t)(first.CreateGroup(ctx, admin, "Ops", "Operations", all.ID))
	ok(first.SetSubgroup(ctx, admin, sales.ID, ops.ID, true))
	old := must[db.Group](t)(first.CreateGroup(ctx, admin, "Old", "", ""))
	ok(first.SetMember(ctx, admin, ops.ID, bob.ID, true))
	ok(first.SetMember(ctx, admin, sales.ID, dora.ID, true))
	ok(first.SetGroupAdmin(ctx, admin, ops.ID, carl.ID, true))
	ok(first.SetMember(ctx, admin, old.ID, bob.ID, true))
	var synced db.Group
	for _, g := range must[[]db.Group](t)(first.Groups(ctx)) {
		if g.Name == "Sales" && g.Source == db.GroupSynced {
			synced = g
		}
	}
	if synced.ID == "" {
		t.Fatal("no group Sales from the sign-in")
	}
	ok(first.SetSubgroup(ctx, admin, all.ID, synced.ID, true))
	// Ops reads Bob's space: its admin carl is no member and must not read it. The synced Sales manages the budget:
	// bob, in Ops inside the local Sales, must not. The archived Old denies bob to write the plans.
	ok(first.SetEntries(ctx, space.ID, db.Actor{ID: bob.ID}, db.ToGroup, ops.ID, map[string]string{db.ActRead: db.Allow}, true))
	ok(first.SetEntries(ctx, budget.ID, admin, db.ToGroup, synced.ID, map[string]string{db.ActManage: db.Allow}, true))
	ok(first.SetEntries(ctx, plans.ID, admin, db.ToGroup, old.ID, map[string]string{db.ActWrite: db.Deny}, true))
	ok(first.SetEntries(ctx, team.ID, admin, db.ToGroup, sales.ID, map[string]string{db.ActShare: db.Allow}, true))
	ok(first.SetEntries(ctx, doras.ID, db.Actor{ID: dora.ID}, db.ToPerson, bob.ID, map[string]string{db.ActRead: db.Allow}, false))
	ok(first.ArchiveGroup(ctx, admin, old.ID))

	files := backupFS(t, first, true)
	if files[GroupsFile] == nil {
		t.Fatal("no file of groups")
	}
	second := open(t)
	ok(second.SeeAccount(ctx, carl))
	done, err := Restore(ctx, second, files, "anna")
	if err != nil {
		t.Fatal(err)
	}
	// Dora is not here: her space goes to anna, her private notes stay out, her place in Sales is left out.
	for _, want := range []string{"Dora's space: its owner dora has no account here, it belongs to anna",
		"private/dora: the account dora is not here, its private notes were left out", `group "Sales": the member dora has no account here`} {
		if !slices.ContainsFunc(done.Warnings, func(w string) bool { return strings.Contains(w, want) }) {
			t.Errorf("warnings lack %q: %q", want, done.Warnings)
		}
	}
	users := []account.User{anna, bob, carl}
	before, after := decisions(t, first, users...), decisions(t, second, users...)
	// What dora had cannot be compared: her space belongs to anna now, and her private notes are not here.
	for k := range before {
		if strings.Contains(k, "Dora's space") || strings.HasPrefix(k, "private/dora") {
			delete(before, k)
			delete(after, k)
		}
	}
	if len(before) < 100 || len(before) != len(after) {
		t.Errorf("%d decisions before, %d after", len(before), len(after))
	}
	differ := 0
	for _, k := range slices.Sorted(maps.Keys(before)) {
		if before[k] != after[k] {
			if differ++; differ < 20 {
				t.Errorf("%s: %s before, %s after", k, before[k], after[k])
			}
		}
	}
	// The cases themselves, so that a test that sees nothing fails.
	for k, want := range map[string]string{"/Team/Bob's page owner": "bob", "/Team/Bob's page/Below Bob's owner": "anna",
		"/Bob's space carl read": "no", "/Bob's space bob read": "yes", "/Team/Plans/Budget carl manage": "yes",
		"/Team/Plans/Budget bob manage": "no", "/Team/Plans bob write": "no", "/Team carl share": "no", "/Team bob share": "yes"} {
		if after[k] != want {
			t.Errorf("after the restore %s = %q, want %q", k, after[k], want)
		}
	}
	g1, g2 := groupsOf(t, first, "dora"), groupsOf(t, second, "")
	if !maps.Equal(g1, g2) {
		t.Errorf("groups before %v, after %v", g1, g2)
	}
	if !strings.Contains(g2["local/Ops"], "admins carl | members bob") || !strings.Contains(g2["synced/Sales"], "in All") ||
		!strings.Contains(g2["local/Ops"], "in All,Sales") || !strings.Contains(g2["local/Old"], "archived 20") {
		t.Errorf("groups after the restore %v", g2)
	}
}

// groupsOf is every group by its source and name with its parents, its admins and members by login (without the one
// left out) and the time of its archive.
func groupsOf(t *testing.T, database *db.DB, without string) map[string]string {
	t.Helper()
	rights, err := database.RightsOut(tenant.With(context.Background(), tenant.Main))
	if err != nil {
		t.Fatal(err)
	}
	logins := map[string]string{}
	for _, a := range rights.Accounts {
		logins[a.ID] = a.Login
	}
	names := func(ids []string) string {
		var out []string
		for _, id := range ids {
			if l := logins[id]; l != without {
				out = append(out, l)
			}
		}
		slices.Sort(out)
		return strings.Join(out, ",")
	}
	out := map[string]string{}
	for _, g := range rights.Groups {
		members := names(g.Members)
		if g.Source == db.GroupSynced {
			// Who is in a group of the sign-in the sign-in says, not the backup.
			members = ""
		}
		archived := ""
		if !g.Archived.IsZero() {
			archived = g.Archived.UTC().Format("2006-01-02T15:04:05.000000Z")
		}
		out[g.Source+"/"+g.Name] = fmt.Sprintf("%s | in %s | admins %s | members %s | archived %s", g.Description,
			strings.Join(g.Parents, ","), names(g.Admins), members, archived)
	}
	return out
}

// TestBackupOnlyFromTheCommandLine: the zip of the web, and an export without the part of the command line, write no
// owner and no groups; the import of one collection gives everything to the account it is given, whatever owners the
// files name (T-75).
func TestBackupOnlyFromTheCommandLine(t *testing.T) {
	ctx := tenant.With(context.Background(), tenant.Main)
	first := open(t)
	team := shared(t, first, anna, "Team")
	page := must[db.Object](t)(first.CreatePage(ctx, anna, "Bob's page", team.ID))
	if err := first.TransferOwner(account.With(ctx, account.User{ID: anna.ID, Login: "anna", AuthKind: account.AuthSession}), page.ID,
		db.Actor{ID: anna.ID, Admin: true}, bob.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := first.CreateGroup(ctx, db.Actor{ID: anna.ID, Admin: true}, "All", "", ""); err != nil {
		t.Fatal(err)
	}
	for name, f := range backupFS(t, first, false) {
		if name == GroupsFile || strings.Contains(string(f.Data), "owner:") {
			t.Errorf("%s: an export without the part of the command line names owners or groups:\n%s", name, f.Data)
		}
	}
	files := backupFS(t, first, true)
	if !strings.Contains(string(files["Team/Bob's page.md"].Data), "owner: bob") {
		t.Fatalf("the backup names no owner of the page:\n%s", files["Team/Bob's page.md"].Data)
	}
	sub := fstest.MapFS{}
	for name, f := range files {
		if rest, ok := strings.CutPrefix(name, "Team/"); ok {
			sub[rest] = f
		}
	}
	tree, _, err := Read(sub)
	if err != nil {
		t.Fatal(err)
	}
	second := open(t)
	done, err := second.Import(ctx, "anna", "Team", tree)
	if err != nil {
		t.Fatal(err)
	}
	for at, o := range objectsByPlace(t, second) {
		if o.Owner != anna.ID && !strings.HasPrefix(at, "private/") {
			t.Errorf("%s belongs to %s after the import of one collection for anna", at, o.Owner)
		}
	}
	if len(done.Tops) != 1 {
		t.Errorf("tops %v", done.Tops)
	}
}
