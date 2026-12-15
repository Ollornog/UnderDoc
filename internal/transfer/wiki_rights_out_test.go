// SPDX-License-Identifier: MIT

package transfer

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// wikiPeople are the accounts of the synthetic wiki by code, with their lasting IDs; QR is in no file. Their logins are
// not their codes, so a code that comes back is the one the wiki gave, not one made of the login.
var wikiPeople = map[string]string{"AB": "101", "CD": "102", "EF": "103", "GH": "104", "IJ": "105", "OP": "106", "QR": "107"}

// peopleIn makes the accounts of the wiki in a database, bound by their lasting IDs, and gives their IDs by code with
// the reader of the import that finds them.
func peopleIn(t *testing.T, database *db.DB) (map[string]string, Person) {
	t.Helper()
	ctx := tenant.With(context.Background(), tenant.Main)
	ids := map[string]string{"anna": anna.ID, "bob": bob.ID}
	for _, code := range slices.Sorted(maps.Keys(wikiPeople)) {
		a, _, err := database.AddAccount(ctx, wikiPeople[code], "u"+strings.ToLower(code), code, "")
		if err != nil {
			t.Fatal(err)
		}
		ids[code] = a.ID
	}
	return ids, func(remote string) (string, string, bool) {
		a, err := database.AccountByRemoteID(ctx, remote)
		if err != nil {
			return "", "", false
		}
		return a.Login, a.ID, true
	}
}

// places are the folders, pages and files of a database by their place in their space: pages and folders by the path
// they came from, files by the titles of their folders below the title of their root.
func places(t *testing.T, database *db.DB) map[string]string {
	t.Helper()
	out := map[string]string{}
	for at, n := range wikiPages(t, database) {
		out[at] = n.ID
	}
	roots, _, err := database.AllFiles(tenant.With(context.Background(), tenant.Main))
	if err != nil {
		t.Fatal(err)
	}
	var walk func(n *db.FileNode, at string)
	walk = func(n *db.FileNode, at string) {
		out[at] = n.ID
		for _, k := range n.Kids {
			walk(k, at+"/"+k.Title)
		}
	}
	for _, r := range roots {
		walk(r, "files:"+r.Title)
	}
	return out
}

// effective is every action of every account of the wiki on every place, as the database decides it.
func effective(t *testing.T, database *db.DB, ids map[string]string) map[string]bool {
	t.Helper()
	ctx := tenant.With(context.Background(), tenant.Main)
	out := map[string]bool{}
	for at, id := range places(t, database) {
		for code, accountID := range ids {
			for _, action := range db.Actions {
				ok, err := database.May(ctx, id, accountID, action)
				if err != nil {
					t.Fatal(err)
				}
				out[at+" "+code+" "+action] = ok
			}
		}
	}
	return out
}

// groupState is every local group with its place, admins, members by code and the day it was archived.
func groupState(t *testing.T, database *db.DB, ids map[string]string) map[string]string {
	t.Helper()
	codes := map[string]string{}
	for code, id := range ids {
		codes[id] = code
	}
	rights, err := database.RightsOut(tenant.With(context.Background(), tenant.Main))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, g := range rights.Groups {
		var admins, members []string
		for _, id := range g.Admins {
			admins = append(admins, codes[id])
		}
		for _, id := range g.Members {
			members = append(members, codes[id])
		}
		slices.Sort(admins)
		slices.Sort(members)
		out[g.Name] = strings.Join([]string{g.Source, strings.Join(g.Parents, ","), strings.Join(admins, ","), strings.Join(members, ","),
			g.Archived.In(berlin()).Format("2006-01-02")}, " | ")
	}
	return out
}

// lockedAndOwners are the locked accounts by code and the owner of each space by its title.
func lockedAndOwners(t *testing.T, database *db.DB, ids map[string]string) []string {
	t.Helper()
	ctx := tenant.With(context.Background(), tenant.Main)
	var out []string
	for code, id := range ids {
		if a, err := database.AccountByID(ctx, id); err != nil || a.Locked {
			out = append(out, "locked "+code)
		}
	}
	codes := map[string]string{}
	for code, id := range ids {
		codes[id] = code
	}
	shared, private, err := database.Everything(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range private {
		shared = append(shared, p.Node)
	}
	for _, s := range shared {
		out = append(out, s.Title+" owned by "+codes[s.Owner])
	}
	slices.Sort(out)
	return out
}

// TestWikiRightsRoundTrip: the rights go back into underdoc-rights.yaml in the form the import reads (T-58), so that an
// import of the export holds the same rights: every action of every account on every folder, page and file, the
// groups nested, with their admins, members and the day of their archive, the locked accounts and the owners. The
// corpus has groups inside groups, subteams, everyone, rules with only, readonly and write, "*", a rule on a file of
// the store, a private and an archived space. A second export writes the same file again.
func TestWikiRightsRoundTrip(t *testing.T) {
	first := open(t)
	ids1, person1 := peopleIn(t, first)
	importWikiWith(t, first, rightsCorpus(), person1)
	files, written := exportWiki(t, first)
	if !written.Rights || files[WikiRights] == "" {
		t.Fatal("no file of rights")
	}
	// anna owns the company, since the wiki named no owner, and has no lasting ID: the only thing the export names.
	if len(written.Warnings) != 1 || !strings.Contains(written.Warnings[0], `"ANNA" has no lasting ID of the gate`) {
		t.Errorf("warnings of the export %q", written.Warnings)
	}
	for _, want := range []string{"    - id: alt\n      name: Old\n      leaders:\n        - AB\n      archived: \"2026-01-01\"\n",
		"invited: 2026-11-02 AB", "subteams: true", "everyone: write", "- path: ablage/dateien/manual.pdf\n"} {
		if !strings.Contains(files[WikiRights], want) {
			t.Errorf("the file of rights lacks %q:\n%s", want, files[WikiRights])
		}
	}
	second := open(t)
	ids2, person2 := peopleIn(t, second)
	importWikiWith(t, second, files, person2)
	before, after := effective(t, first, ids1), effective(t, second, ids2)
	if len(before) != len(after) || len(before) < 1000 {
		t.Errorf("%d decisions before, %d after", len(before), len(after))
	}
	differ := 0
	for _, k := range slices.Sorted(maps.Keys(before)) {
		if got, ok := after[k]; !ok || got != before[k] {
			if differ++; differ < 20 {
				t.Errorf("%s: %v before, %v after", k, before[k], after[k])
			}
		}
	}
	if g1, g2 := groupState(t, first, ids1), groupState(t, second, ids2); !maps.Equal(g1, g2) {
		t.Errorf("groups before %v, after %v", g1, g2)
	}
	if o1, o2 := lockedAndOwners(t, first, ids1), lockedAndOwners(t, second, ids2); !slices.Equal(o1, o2) {
		t.Errorf("locked and owners before %v, after %v", o1, o2)
	}
	again, _ := exportWiki(t, second)
	compareFiles(t, again, files)
}

// TestWikiRightsNarrower: what UnderDoc says finer than the form goes out never wider and named: a deny per action, a
// person given access on a path who has no role on the space, a role of the tenant that is no role of the wiki, a deny
// on Agents, a share link, a page of another owner.
func TestWikiRightsNarrower(t *testing.T) {
	first := open(t)
	ids1, person1 := peopleIn(t, first)
	importWikiWith(t, first, rightsCorpus(), person1)
	ctx := tenant.With(context.Background(), tenant.Main)
	at := places(t, first)
	admin := db.Actor{ID: ids1["AB"], Admin: true}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(first.SetEntries(ctx, at["team/log.md"], admin, db.ToPerson, ids1["EF"], map[string]string{db.ActComment: db.Deny}, false))
	must(first.SetGrant(ctx, at["team/Wiki/ideen/idee-1.md"], admin, db.ToPerson, ids1["QR"], db.RoleRead))
	must(first.SetGrant(ctx, wikiTop(t, first, "Team"), admin, db.ToTenant, "", db.RoleComment))
	must(first.SetEntries(ctx, at["company/start.md"], admin, db.ToAgents, "", map[string]string{db.ActWrite: db.Deny}, false))
	if _, _, err := first.CreateLink(ctx, at["company/README.md"], db.Actor{ID: anna.ID}, db.NewLink{Mode: "read"}); err != nil {
		t.Fatal(err)
	}
	ab := account.User{ID: ids1["AB"], Login: "uab", Name: "AB"}
	if _, err := first.CreatePage(ctx, ab, "Of AB", wikiTop(t, first, "Company")); err != nil {
		t.Fatal(err)
	}
	// A deny of a group holds for anyone in it: Sales may not write the empty page, so CD, its leader, may not. QR
	// administers Sales without being in it (M9): a leader of the file would be both, and read what Sales reads.
	groups, err := first.Groups(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range groups {
		if g.Name == "Sales" {
			must(first.SetEntries(ctx, at["team/Wiki/empty.md"], admin, db.ToGroup, g.ID, map[string]string{db.ActWrite: db.Deny}, true))
			must(first.SetGroupAdmin(ctx, admin, g.ID, ids1["QR"], true))
		}
	}
	// A page below the notes, which everyone only reads: it goes into a directory beside the notes, which inherits
	// from the team, so it needs a rule of its own.
	child, err := first.CreatePage(ctx, ab, "Child", at["team/Wiki/notes.md"])
	if err != nil {
		t.Fatal(err)
	}
	files, written := exportWiki(t, first)
	for _, want := range []string{
		"space Team: what it grants is finer than the file can say",
		"space Team, log.md: its rights are finer than a rule can say",
		"space Team, Wiki/ideen/idee-1.md: its rights are finer than a rule can say",
		"space Company, start.md: the denies on Agents are not in the file",
		"space Company, README.md: 1 share links are not in the file",
		"space Company, of-ab.md: owned by uab",
		`group "Sales": UQR administers it without being in it`,
	} {
		if !slices.ContainsFunc(written.Warnings, func(w string) bool { return strings.Contains(w, want) }) {
			t.Errorf("no warning %q in %q", want, written.Warnings)
		}
	}
	second := open(t)
	ids2, person2 := peopleIn(t, second)
	importWikiWith(t, second, files, person2)
	before, after := effective(t, first, ids1), effective(t, second, ids2)
	for _, k := range slices.Sorted(maps.Keys(after)) {
		// The new pages had no place in the wiki before; the child is checked below.
		if after[k] && !before[k] && !strings.Contains(k, "of-ab.md") && !strings.HasPrefix(k, "team/Wiki/notes/") && !strings.HasPrefix(k, "team/Wiki/notes ") {
			t.Errorf("%s: wider after the export", k)
		}
	}
	// What the form says still holds: GH reads the team, IJ through the group, the tenant reads it (it commented).
	for _, k := range []string{"team/Wiki/empty.md GH read", "team/Wiki/empty.md IJ read", "team/Wiki/empty.md bob read",
		"team/Wiki/ideen/idee-1.md GH write", "team/log.md GH read", "team/log.md CD write"} {
		if !after[k] {
			t.Errorf("%s is lost", k)
		}
	}
	// EF edits the log without comment, which no role of the form says: the form could only give EF Edit or read with
	// comment, both wider, so the log goes to whom it can say exactly, and EF, the group and the tenant lose it.
	for _, k := range []string{"team/Wiki/empty.md bob comment", "team/log.md EF comment", "team/log.md EF read", "team/log.md bob read",
		"team/Wiki/empty.md CD write"} {
		if after[k] {
			t.Errorf("%s is wider", k)
		}
	}
	if s := groupState(t, second, ids2)["Sales"]; strings.Contains(s, "QR") {
		t.Errorf("QR administered Sales without being in it; after the export: %s", s)
	}
	if ok, err := first.May(ctx, child.ID, ids1["CD"], db.ActWrite); err != nil || ok {
		t.Fatalf("CD writes the child before: %v %v", ok, err)
	}
	if id := places(t, second)["team/Wiki/notes/child.md"]; id == "" {
		t.Error("no child after")
	} else if ok, err := second.May(ctx, id, ids2["CD"], db.ActWrite); err != nil || ok {
		t.Errorf("CD writes the child after: %v %v", ok, err)
	}
}

func wikiTop(t *testing.T, database *db.DB, title string) string {
	t.Helper()
	shared, _, err := database.Everything(tenant.With(context.Background(), tenant.Main))
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range shared {
		if s.Title == title {
			return s.ID
		}
	}
	t.Fatalf("no space %q", title)
	return ""
}

// TestWikiRightsOnlyWhatOneManages: a person exports only the rights of what they manage and the groups they
// administer; an agent none; another tenant nothing of this one.
func TestWikiRightsOnlyWhatOneManages(t *testing.T) {
	database := open(t)
	ids, person := peopleIn(t, database)
	importWikiWith(t, database, rightsCorpus(), person)
	base := tenant.With(context.Background(), tenant.Main)
	as := func(code string) context.Context {
		return account.With(base, account.User{ID: ids[code], Login: "u" + strings.ToLower(code), AuthKind: account.AuthSession})
	}
	agent := account.With(base, account.User{ID: ids["CD"], Login: "ucd", MCP: true})
	if _, err := database.RightsOut(agent); !errors.Is(err, db.ErrAgent) {
		t.Errorf("an agent reads the rights for an export: %v", err)
	}
	// AB owns the team and manages all of it, but the team names the group All, which AB does not administer (AB leads
	// only an archived group, which gives its admins nothing): the team stays out, as the company, where AB only writes.
	files, written := exportWikiAs(t, database, as("AB"))
	rights := files[WikiRights]
	if strings.Contains(rights, "    team:\n") || strings.Contains(rights, "    firma:\n") || strings.Contains(rights, "groups:\n") {
		t.Errorf("AB exports:\n%s", rights)
	}
	for _, want := range []string{"space Company: you do not manage all of it", "space Team: you do not manage all of it",
		`group "All" is not one you administer`, `group "Old" is not one you administer`} {
		if !slices.ContainsFunc(written.Warnings, func(w string) bool { return strings.Contains(w, want) }) {
			t.Errorf("no warning %q in %q", want, written.Warnings)
		}
	}
	// CD moderates the team and leads Sales, but does not see the network plan, whose rule only lets others in: the team
	// stays out, since leaving that rule out would open it wider; Sales goes out with its members.
	files, written = exportWikiAs(t, database, as("CD"))
	rights = files[WikiRights]
	cd, err := database.RightsOut(as("CD"))
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range cd.Groups {
		if g.Name != "Sales" && len(g.Admins)+len(g.Members) > 0 {
			t.Errorf("CD reads who is in %s: %+v", g.Name, g)
		}
	}
	if strings.Contains(rights, "    team:\n") || strings.Contains(rights, "    firma:\n") || strings.Contains(rights, "name: All") ||
		!strings.Contains(rights, "    - id: vertrieb\n      name: Sales\n      leaders:\n        - CD\n      members:\n        - IJ\n") {
		t.Errorf("CD exports:\n%s", rights)
	}
	if !slices.ContainsFunc(written.Warnings, func(w string) bool { return strings.Contains(w, "space Team: you do not manage all of it") }) {
		t.Errorf("warnings %q", written.Warnings)
	}
	// Both lead All now, so the team names no group they do not administer. CD still does not manage the network plan:
	// the team stays out. AB, its owner, manages all of it: the team goes out as whoever runs the server writes it.
	groups, err := database.Groups(base)
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range groups {
		if g.Name == "All" {
			for _, code := range []string{"AB", "CD"} {
				if err := database.SetGroupAdmin(base, db.Actor{ID: ids["AB"], Admin: true}, g.ID, ids[code], true); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	files, written = exportWikiAs(t, database, as("CD"))
	if rights = files[WikiRights]; strings.Contains(rights, "    team:\n") || !strings.Contains(rights, "name: All") {
		t.Errorf("CD exports:\n%s", rights)
	}
	if !slices.ContainsFunc(written.Warnings, func(w string) bool { return strings.Contains(w, "space Team: you do not manage all of it") }) {
		t.Errorf("warnings %q", written.Warnings)
	}
	team := func(rights string) string {
		_, after, _ := strings.Cut(rights, "    team:\n")
		return after
	}
	all, _ := exportWiki(t, database)
	files, _ = exportWikiAs(t, database, as("AB"))
	if got := team(files[WikiRights]); got == "" || got != team(all[WikiRights]) {
		t.Errorf("AB exports the team:\n%s\nwhoever runs the server:\n%s", got, team(all[WikiRights]))
	}
	// GH only reads: no space, no group.
	files, _ = exportWikiAs(t, database, as("GH"))
	if strings.Contains(files[WikiRights], "team:") || strings.Contains(files[WikiRights], "groups:") {
		t.Errorf("GH exports:\n%s", files[WikiRights])
	}
	// An administrator manages every shared space and group: the export is the one of whoever runs the server, the
	// private space of another aside.
	if _, err := database.MarkAdmin(base, wikiPeople["GH"], true); err != nil {
		t.Fatal(err)
	}
	all, _ = exportWiki(t, database)
	files, _ = exportWikiAs(t, database, as("GH"))
	if want := strings.Replace(all[WikiRights], "    ich:AB:\n        owner: AB\n", "", 1); files[WikiRights] != want {
		t.Errorf("the administrator exports:\n%s\nwhoever runs the server:\n%s", files[WikiRights], want)
	}
	// Another tenant sees nothing of this one.
	other, err := database.RightsOut(tenant.With(context.Background(), "other"))
	if err != nil {
		t.Fatal(err)
	}
	if len(other.Accounts)+len(other.Groups)+len(other.Links) > 0 {
		t.Errorf("another tenant reads %+v", other)
	}
}
