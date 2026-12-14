// SPDX-License-Identifier: MIT

package transfer

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// The rights of the synthetic wiki: persons by their code and lasting ID, groups nested and archived, roles per space,
// rules on paths. Codes and IDs are made up.
const wikiRightsText = `format: 1
people:
    AB: {id: "101", name: A B}
    CD: {id: "102"}
    EF: {id: "103"}
    OP: {id: "106", locked: true}
    GH: {id: "104", admin: true, invited: "2026-11-02 AB"}
    IJ: {id: "105"}
    KL: {name: without an id}
    MN: {id: "199"}
groups:
    - {id: vertrieb, name: Sales, parent: alle, leaders: [CD], members: [IJ]}
    - {id: alle, name: All}
    - {id: alt, name: Old, leaders: [AB], archived: "2026-01-01"}
spaces:
    firma:
        everyone: write
        paths:
            - {path: Wiki/geräte/, only: [AB, KL, MN]}
            - {path: Wiki/geräte/drucker.md, readonly: [AB]}
            - {path: Wiki/nowhere, only: [AB]}
            - {path: README.md, readonly: ["*"], write: ["*"]}
            - {path: ablage/dateien/manual.pdf, only: [AB]}
    team:
        owner: AB
        moderators: [CD]
        write: [EF]
        read: [GH]
        groups:
            - {group: alle, role: read, subteams: true}
            - {group: nobody, role: read}
        paths:
            - {path: Wiki/ideen, write: ["*"]}
            - {path: Wiki/netz, only: [GH, IJ, ZZ], readonly: [CD], write: [EF]}
            - {path: Wiki/notes.md, readonly: ["*"], write: [GH]}
            - {path: Wiki/bom.md, write: [IJ], readonly: [EF]}
            - {path: Wiki/latin.md, only: ["*"], readonly: [CD]}
            - {path: Wiki/leading.md, readonly: [GH], write: [GH, IJ]}
    abt:XY:
        owner: CD
        read: [GH]
    ich:AB:
        owner: AB
`

func rightsCorpus() map[string]string {
	files := wikiCorpus()
	files[WikiManifest] += `    - dir: ich-ab
      ref: ich:AB
      title: Notes of AB
      private: true
`
	files["ich-ab/notes.md"] = "# Mine\n\nPrivate.\n"
	files[WikiRights] = wikiRightsText
	return files
}

// TestWikiRights: the rights of a wiki come in as the wiki had them, never wider (T-28): roles map onto the presets, a
// rule on a path stands alone and only narrows or lifts Read to Edit, readonly beats write, a private space belongs to
// its owner, an archived one to its owner only; groups nest and archive; nobody is bound by a name, no one becomes an
// administrator by the import, and what is left out is named.
func TestWikiRights(t *testing.T) {
	database := open(t)
	ctx := tenant.With(context.Background(), tenant.Main)
	ids := map[string]string{}
	for code, remote := range map[string]string{"AB": "101", "CD": "102", "EF": "103", "GH": "104", "IJ": "105", "OP": "106"} {
		a, _, err := database.AddAccount(ctx, remote, strings.ToLower(code), code, "")
		if err != nil {
			t.Fatal(err)
		}
		ids[code] = a.ID
	}
	if err := database.SeeAccount(ctx, account.User{ID: "u-kl", Login: "kl", Name: "KL"}); err != nil {
		t.Fatal(err)
	}
	person := func(remote string) (string, string, bool) {
		a, err := database.AccountByRemoteID(ctx, remote)
		if err != nil {
			return "", "", false
		}
		return a.Login, a.ID, true
	}
	done, read := importWikiWith(t, database, rightsCorpus(), person)
	var warnings []string
	for _, w := range read.Warnings {
		if !expectedWarning(w) {
			warnings = append(warnings, w)
		}
	}
	for _, want := range []string{
		`rights: "KL" has no id in people`, `rights: "MN": no account is bound to its id`, `Wiki/netz: "ZZ" has no role on the space, only gives it nothing`,
		`space firma names no owner, whoever imports owns it`, `"Wiki/nowhere" is no folder, page or file of the space`,
		`space abt:XY is archived, and nobody sees it in the wiki`, `group "nobody" with role "read" is not a group of the file`,
	} {
		if !slices.ContainsFunc(warnings, func(w string) bool { return strings.Contains(w, want) }) {
			t.Errorf("no warning %q in %v", want, warnings)
		}
	}
	if !slices.Equal(read.Locked, []string{ids["OP"]}) || !slices.Equal(read.Admins, []string{"104"}) {
		t.Errorf("locked %v, administrators %v", read.Locked, read.Admins)
	}
	if a, err := database.AccountByID(ctx, ids["OP"]); err != nil || !a.Locked {
		t.Errorf("OP is not locked: %+v %v", a, err)
	}
	at := wikiPages(t, database)
	may := func(code, place, action string, want bool) {
		t.Helper()
		n := at[place]
		if n == nil {
			t.Fatalf("no %s", place)
		}
		got, err := database.May(ctx, n.ID, ids[code], action)
		if err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("%s may %s %s: %v, want %v", code, action, place, got, want)
		}
	}
	// The company: everyone writes; the folder of devices only AB sees, with the role the space gives (Edit through
	// everyone); its printer page has a rule of its own, which stands alone: everyone writes there again, AB only reads.
	may("GH", "company/start.md", "write", true)
	may("AB", "company/Wiki/geräte/übersicht.md", "write", true)
	may("CD", "company/Wiki/geräte/übersicht.md", "read", false)
	may("CD", "company/Wiki/geräte/drucker.md", "write", true)
	may("AB", "company/Wiki/geräte/drucker.md", "read", true)
	may("AB", "company/Wiki/geräte/drucker.md", "write", false)
	// The team: AB owns it, CD moderates (Members: no delete), EF writes, GH reads, IJ reads through Sales inside All.
	if team := at["team/Wiki/notes.md"]; team == nil {
		t.Fatal("no team")
	}
	for _, top := range done.Tops {
		if top.Title == "Team" && top.Owner != ids["AB"] {
			t.Errorf("the team is owned by %s, not AB", top.Owner)
		}
		if top.Title == "Company" && top.Owner == ids["AB"] {
			t.Error("the company has no owner in the file, whoever imports owns it")
		}
	}
	may("CD", "team/log.md", "manage", true)
	may("CD", "team/log.md", "delete", false)
	may("EF", "team/log.md", "delete", true)
	may("GH", "team/log.md", "read", true)
	may("GH", "team/log.md", "write", false)
	may("IJ", "team/log.md", "read", true)
	may("IJ", "team/log.md", "write", false)
	// write "*" lifts everyone who reads there to Edit.
	may("GH", "team/Wiki/ideen/idee-1.md", "write", true)
	may("IJ", "team/Wiki/ideen/idee-1.md", "write", true)
	// only narrows: GH and IJ (through the group) keep reading, the moderator does not see it, ZZ gets nothing.
	may("GH", "team/Wiki/netz/plan.md", "read", true)
	may("IJ", "team/Wiki/netz/plan.md", "read", true)
	may("CD", "team/Wiki/netz/plan.md", "read", false)
	// readonly and write act only inside only: they give nobody outside it a way in.
	may("EF", "team/Wiki/netz/plan.md", "read", false)
	// readonly "*" beats write "*", also for everyone.
	may("GH", "company/README.md", "write", false)
	may("GH", "company/README.md", "read", true)
	// readonly "*" beats write: nobody writes, also not GH.
	may("GH", "team/Wiki/notes.md", "write", false)
	may("CD", "team/Wiki/notes.md", "write", false)
	may("CD", "team/Wiki/notes.md", "read", true)
	// write lifts IJ, who reads through a group; readonly takes writing from EF only.
	may("IJ", "team/Wiki/bom.md", "write", true)
	may("EF", "team/Wiki/bom.md", "write", false)
	may("EF", "team/Wiki/bom.md", "read", true)
	may("GH", "team/Wiki/bom.md", "write", false)
	// only "*" keeps everyone with a role; readonly still holds.
	may("GH", "team/Wiki/latin.md", "read", true)
	may("CD", "team/Wiki/latin.md", "write", false)
	may("EF", "team/Wiki/latin.md", "write", true)
	// readonly beats write for the same person; write still lifts the other.
	may("GH", "team/Wiki/leading.md", "write", false)
	may("GH", "team/Wiki/leading.md", "read", true)
	may("IJ", "team/Wiki/leading.md", "write", true)
	// A code without an id is bound by nothing, also not by an account whose login looks like it.
	if got, err := database.May(ctx, at["company/Wiki/geräte/übersicht.md"].ID, "u-kl", "read"); err != nil || got {
		t.Errorf("kl reads the folder only AB sees: %v %v", got, err)
	}
	// The files of the company: everyone writes them as the space says; the manual only AB sees, by its rule.
	roots, _, err := database.AllFiles(ctx)
	if err != nil {
		t.Fatal(err)
	}
	stored := map[string]string{}
	var walk func(n *db.FileNode)
	walk = func(n *db.FileNode) {
		stored[n.Title] = n.ID
		for _, k := range n.Kids {
			walk(k)
		}
	}
	for _, r := range roots {
		walk(r)
	}
	for _, c := range []struct {
		code, file, action string
		want               bool
	}{{"GH", "lid.png", "write", true}, {"AB", "manual.pdf", "read", true}, {"GH", "manual.pdf", "read", false}, {"CD", "manual.pdf", "read", false}} {
		if got, err := database.May(ctx, stored[c.file], ids[c.code], c.action); err != nil || got != c.want {
			t.Errorf("%s may %s %s: %v %v, want %v", c.code, c.action, c.file, got, err, c.want)
		}
	}
	// The archived department: its owner only, GH does not see it.
	may("GH", "dept-xy/Wiki/plan.md", "read", false)
	may("CD", "dept-xy/Wiki/plan.md", "read", true)
	// The private space is AB's alone.
	may("AB", "ich-ab/notes.md", "read", true)
	may("CD", "ich-ab/notes.md", "read", false)
	// Groups: Sales inside All, CD its admin and member, Old archived with AB as admin.
	groups, err := database.Groups(ctx)
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]db.Group{}
	for _, g := range groups {
		byName[g.Name] = g
	}
	if byName["Sales"].ID == "" || byName["All"].ID == "" || !byName["Old"].Archived || byName["Sales"].Archived {
		t.Fatalf("groups %+v", groups)
	}
	admins, err := database.GroupAdmins(ctx, byName["Sales"].ID)
	if err != nil || len(admins) != 1 || admins[0].ID != ids["CD"] {
		t.Errorf("admins of Sales %+v, %v", admins, err)
	}
	members, err := database.GroupMembers(ctx, byName["Sales"].ID)
	if err != nil || len(members) != 2 {
		t.Errorf("members of Sales %+v, %v", members, err)
	}
	// No one became an administrator through the import.
	for code, id := range ids {
		if a, err := database.AccountByID(ctx, id); err != nil || a.Admin {
			t.Errorf("%s is an administrator after the import: %+v %v", code, a, err)
		}
	}
	// The round trip holds with the rights and the private space; the file of rights goes back too, the same in effect
	// (TestWikiRightsRoundTrip).
	got, _ := exportWiki(t, database)
	if got[WikiRights] == "" {
		t.Error("the export wrote no rights")
	}
	delete(got, WikiRights)
	want := wikiExpected()
	want[WikiManifest] = rightsCorpus()[WikiManifest]
	want["ich-ab/notes.md"] = "# Mine\n\nPrivate.\n"
	compareFiles(t, got, want)
}

// TestWikiPrivate: a private space whose owner the rights do not name stays out, since it would show someone's notes to
// whoever imports; a file of rights in an unknown format stops the import.
func TestWikiPrivate(t *testing.T) {
	files := rightsCorpus()
	files[WikiRights] = strings.Replace(wikiRightsText, "    ich:AB:\n        owner: AB\n", "", 1)
	read, err := ReadWiki(mapFS(files), WikiOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, top := range read.Set.Tops {
		if top.Node.Private {
			t.Errorf("the private space %q came in without its owner", top.Title)
		}
	}
	if !slices.ContainsFunc(read.Warnings, func(w string) bool { return strings.Contains(w, "a private space whose owner the rights do not name") }) {
		t.Errorf("warnings %v", read.Warnings)
	}
	files[WikiRights] = strings.Replace(wikiRightsText, "format: 1", "format: 2", 1)
	if _, err := ReadWiki(mapFS(files), WikiOptions{}); err == nil || !strings.Contains(err.Error(), "format 2 is not known") {
		t.Errorf("rights of format 2: %v", err)
	}
}

// TestWikiNoAgent: an agent never imports, also not through the database directly; groups need a request of nobody.
func TestWikiNoAgent(t *testing.T) {
	database := open(t)
	read, err := ReadWiki(mapFS(wikiCorpus()), WikiOptions{})
	if err != nil {
		t.Fatal(err)
	}
	ctx := tenant.With(context.Background(), tenant.Main)
	agent := account.With(ctx, account.User{ID: anna.ID, Login: anna.Login, MCP: true})
	if _, err := database.ImportAll(agent, "anna", read.Set); !errors.Is(err, db.ErrAgent) {
		t.Errorf("an agent imports: %v", err)
	}
	person := account.With(ctx, account.User{ID: anna.ID, Login: anna.Login, AuthKind: account.AuthSession})
	set := read.Set
	set.Groups = []db.ImportedGroup{{Name: "G"}}
	if _, err := database.ImportAll(person, "anna", set); !errors.Is(err, db.ErrSession) {
		t.Errorf("groups made in a request: %v", err)
	}
}
