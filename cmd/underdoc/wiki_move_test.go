// SPDX-License-Identifier: MIT

package main

import (
	"errors"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/transfer"
)

// moveWiki is a made-up team wiki of several spaces as the move brings it: a company space, a department, an archived
// department and a private space, each a repository, a store with a list, an earlier version and a web tool, and the
// rights with groups inside groups.
func moveWiki() map[string]string {
	png := "\x89PNG plan"
	old := "\x89PNG old plan"
	return map[string]string{
		"underdoc-wiki.yaml": "format: 1\nspaces:\n" +
			"    - dir: company\n      ref: company\n      title: Company\n" +
			"    - dir: dept-ops\n      ref: dept:OPS\n      title: 'Department: Ops'\n" +
			"    - dir: dept-old\n      ref: dept:OLD\n      title: Old department\n      archived: \"2026-06-01\"\n" +
			"    - dir: me-ab\n      ref: me:AB\n      title: Notes of AB\n      private: true\n",
		// Old addresses (T-192): a page, a page by an encoded path, a person's own space, one a route answers, one
		// that finds nothing.
		"underdoc-addresses.yaml": "format: 1\naddresses:\n    - {path: /old/company/Wiki/start.md, space: company, page: Wiki/start.md}\n" +
			"    - {path: \"/old/ops/Wiki/pl%C3%A4n.md\", space: \"dept:OPS\", page: Wiki/plan.md}\n" +
			"    - {path: /old/me/, space: \"me:AB\", only: AB}\n    - {path: /mcp, space: company}\n    - {path: /old/x, space: nowhere}\n" +
			"    - {path: /old/files/company/plan.png, space: company, file: dateien/plan.png}\n    - {path: /old/files/company/, space: company, file: .}\n",
		"spaces/company/repo/README.md":                                      "Company wiki.\n",
		"spaces/company/repo/log.md":                                         "# Log\n\n- 2026-12-01 started\n",
		"spaces/company/repo/open-points.md":                                 "# Open points\n\n- none\n",
		"spaces/company/repo/Wiki/start.md":                                  "---\ntype: Thema\nart: anleitung\n---\n# Start\n\nSee [the plan](dept:OPS:Wiki/plan.md) and ![plan](datei:plan.png).\n",
		"spaces/company/repo/Wiki/img/logo.svg":                              "<svg xmlns=\"\"/>\n",
		"spaces/company/store/meta.json":                                     `[{"ordner":"dateien","name":"plan.png","groesse":9,"sha256":"` + sha(png) + `","von":"AB","erstellt":"2026-12-01 09:05","notizen":"Floor two.","zusammenfassung":"A plan.","zus_ki":true}]`,
		"spaces/company/store/dateien/plan.png":                              png,
		"spaces/company/store/.text/dateien/plan.png.txt":                    "derived text, drawn anew here (B-22)",
		"spaces/company/store/.archiv/dateien/20261130-080000-plan.png":      old,
		"spaces/company/store/.archiv/dateien/20261130-080000-plan.png.json": `{"ordner":"dateien","name":"plan.png","groesse":13,"sha256":"` + sha(old) + `","von":"CD","erstellt":"2026-11-30 08:00"}`,
		"spaces/company/store/tools/calc/index.html":                         "<!doctype html><title>Calc</title>",
		"spaces/company/store/tools/.meta/calc.json":                         "{\n  \"name\": \"calc\",\n  \"titel\": \"Calc\",\n  \"version\": 1\n}",
		"spaces/dept-ops/repo/Wiki/plan.md":                                  "# Plan\n\nBack to [the start](company:Wiki/start.md).\n",
		"spaces/dept-ops/repo/Wiki/secret/keys.md":                           "# Keys\n\nOnly some.\n",
		"spaces/dept-old/repo/Wiki/old.md":                                   "# Old\n",
		"spaces/me-ab/repo/Wiki/mine.md":                                     "# Mine\n",
		"underdoc-rights.yaml": "format: 1\npeople:\n    AB: {id: \"301\"}\n    CD: {id: \"302\"}\n    EF: {id: \"303\"}\n" +
			"groups:\n    - {id: all, name: All}\n    - {id: ops, name: Ops, parent: all, leaders: [CD], members: [EF]}\n" +
			"spaces:\n" +
			"    company:\n        owner: AB\n        everyone: read\n        groups: [{group: all, role: write, subteams: true}]\n" +
			"    dept:OPS:\n        owner: CD\n        moderators: [AB]\n        groups: [{group: ops, role: write}]\n" +
			"        paths:\n            - {path: Wiki/secret, only: [CD], readonly: [CD]}\n" +
			"    dept:OLD:\n        owner: AB\n        read: [CD, EF]\n" +
			"    me:AB:\n        owner: AB\n",
	}
}

// moveAccounts makes the accounts of the persons of the wiki before anyone signed in.
func moveAccounts(t *testing.T, database *db.DB) {
	t.Helper()
	for _, a := range [][3]string{{"301", "ab", "AB"}, {"302", "cd", "CD"}, {"303", "ef", "EF"}} {
		if _, _, err := database.AddAccount(inMain(), a[0], a[1], a[2], ""); err != nil {
			t.Fatal(err)
		}
	}
}

var tookLine = regexp.MustCompile(`(?m)^took .*\n`)

// TestWikiMove: the rehearsal of a move (T-189, T-190): a wiki of several spaces comes in with its rights, stores and web
// tools in one run, timed; a second run on the same database is refused, the dry run as well; the comparison finds no
// difference and names one made afterwards; on a fresh database the same import gives the same comparison.
func TestWikiMove(t *testing.T) {
	wiki := t.TempDir()
	writeFiles(t, wiki, moveWiki())
	first, url := database(t)
	moveAccounts(t, first)
	useDatabase(t, url)
	t.Setenv("UNDERDOC_STORE_DIR", t.TempDir())
	code, stdout, errOut := runCommand(t, "import", "--wiki", "--dry-run", "--owner", "anna", wiki)
	if code != 0 || !strings.Contains(stdout, "would import 18 objects in 4 spaces, 2 groups and 4 files") || !strings.Contains(stdout, "took ") ||
		!strings.Contains(stdout, "reading the wiki ") || !strings.Contains(stdout, "the dry run in the database ") {
		t.Fatalf("dry run: exit %d, %q %q", code, stdout, errOut)
	}
	// The old addresses: five kept, one a route answers and one without its space named (T-192).
	if !strings.Contains(stdout, "would keep 5 old addresses") ||
		!strings.Contains(stdout, "underdoc-addresses.yaml: /mcp: a route of UnderDoc answers it, it is left out") ||
		!strings.Contains(stdout, "underdoc-addresses.yaml: /old/x: ") {
		t.Errorf("dry run, old addresses: %q", stdout)
	}
	code, stdout, errOut = runCommand(t, "import", "--wiki", "--owner", "anna", wiki)
	imported := stdout
	if code != 0 || !strings.Contains(stdout, "imported 18 objects in 4 spaces and 2 groups") || !strings.Contains(stdout, `"Old department" (`) ||
		!strings.Contains(stdout, ", archived)") || !strings.Contains(stdout, ", private)") || !strings.Contains(stdout, "the content store ") ||
		!strings.Contains(stdout, "the database ") {
		t.Fatalf("import: exit %d, %q %q", code, stdout, errOut)
	}
	if !strings.Contains(stdout, "kept 5 old addresses") || !strings.Contains(errOut, "warning: underdoc-addresses.yaml: /mcp: a route") {
		t.Errorf("import, old addresses: %q %q", stdout, errOut)
	}
	ab, err := first.AccountByRemoteID(inMain(), "301")
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[string]string{}
	for path, want := range map[string]string{"/old/company/Wiki/start.md": "Start", "/old/ops/Wiki/plän.md": "Plan", "/old/me/": "Notes of AB",
		"/old/files/company/plan.png": "plan.png", "/old/files/company/": "Company"} {
		o, err := first.OldAddressFor(inMain(), path, ab.ID)
		if err != nil || o.Title != want {
			t.Errorf("old address %s: %q %v, want %q", path, o.Title, err, want)
		}
		kinds[path] = o.Kind + " " + o.ID
	}
	if spaceRoot, files := kinds["/old/files/company/"], kinds["/old/files/company/plan.png"]; !strings.HasPrefix(files, db.KindFile+" ") || spaceRoot == "" {
		t.Errorf("the file %q and the files of the space %q", files, spaceRoot)
	}
	// A second run would make every space twice: refused, and the dry run says the import would fail.
	for _, args := range [][]string{{"import", "--wiki", "--owner", "anna", wiki}, {"import", "--wiki", "--dry-run", "--owner", "anna", wiki}} {
		code, stdout, errOut := runCommand(t, args...)
		if code != 1 || !strings.Contains(errOut, `the spaces "company" (`) || !strings.Contains(errOut, "are here already") {
			t.Errorf("%v again: exit %d, %q %q", args, code, stdout, errOut)
		}
	}
	shared, _, err := first.Everything(inMain())
	if err != nil || len(shared) != 3 {
		t.Errorf("after the second run %d shared spaces, %v", len(shared), err)
	}
	code, compared, errOut := runCommand(t, "import", "--wiki", "--compare", wiki)
	if code != 0 || errOut != "" {
		t.Fatalf("compare: exit %d, %q %q", code, compared, errOut)
	}
	for _, want := range []string{
		"compared the wiki in " + wiki + " with this instance\n",
		"space company: pages 4, other files of the repository 1, files of the store 1, earlier versions in the store 2, files of web tools 2, lists of the store 1\n",
		"space dept-ops (dept:OPS): pages 2\n", "space dept-old (dept:OLD): pages 1\n", "space me-ab (me:AB): pages 1\n",
		"rights: 3 persons on ", "no differences\n", "took ", "the export of this instance ", "reading and comparing ",
	} {
		if !strings.Contains(compared, want) {
			t.Errorf("the comparison lacks %q:\n%s", want, compared)
		}
	}
	// A difference made after the import is named, and the comparison fails.
	cd, err := first.AccountByRemoteID(inMain(), "302")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := first.SetLocked(inMain(), cd.ID, true, ""); err != nil {
		t.Fatal(err)
	}
	code, stdout, errOut = runCommand(t, "import", "--wiki", "--compare", wiki)
	if code != 1 || !strings.Contains(stdout, "differences (1):\n  rights: person CD is not locked in the source and locked here\n") ||
		!strings.Contains(errOut, "the instance differs from the wiki in 1 places") {
		t.Errorf("compare after a lock: exit %d, %q %q", code, stdout, errOut)
	}
	// A right on the archived space beyond its owner: the file cannot carry it, the export names it, so it differs too.
	old := regexp.MustCompile(`"Old department" \(([^,]+), archived\)`).FindStringSubmatch(imported)
	if old == nil {
		t.Fatalf("no archived space in %q", imported)
	}
	ef, err := first.AccountByRemoteID(inMain(), "303")
	if err != nil {
		t.Fatal(err)
	}
	if err := first.SetGrant(inMain(), old[1], db.Actor{ID: "u-anna", Admin: true}, db.ToPerson, ef.ID, db.RoleRead); err != nil {
		t.Fatal(err)
	}
	code, stdout, errOut = runCommand(t, "import", "--wiki", "--compare", wiki)
	if code != 1 || !strings.Contains(stdout, "  the export names: rights: space Old department is archived, and nobody sees it in the wiki: only its owner goes out\n") {
		t.Errorf("compare after a grant on the archive: exit %d, %q %q", code, stdout, errOut)
	}
	if code, _, errOut := runCommand(t, "import", "--wiki", "--compare", wiki, "Title"); code != 1 || !strings.Contains(errOut, "give no title") {
		t.Errorf("compare with a title: exit %d, %q", code, errOut)
	}
	if code, _, errOut := runCommand(t, "import", "--wiki", "--compare", "--owner", "anna", wiki); code != 2 || !strings.Contains(errOut, "usage:") {
		t.Errorf("compare with an owner: exit %d, %q", code, errOut)
	}
	// The rehearsal again on a fresh database: the same import gives the same comparison.
	second, secondURL := database(t)
	moveAccounts(t, second)
	useDatabase(t, secondURL)
	t.Setenv("UNDERDOC_STORE_DIR", t.TempDir())
	if code, stdout, errOut := runCommand(t, "import", "--wiki", "--owner", "anna", wiki); code != 0 {
		t.Fatalf("import into a fresh database: exit %d, %q %q", code, stdout, errOut)
	}
	code, again, errOut := runCommand(t, "import", "--wiki", "--compare", wiki)
	if code != 0 || tookLine.ReplaceAllString(again, "") != tookLine.ReplaceAllString(compared, "") {
		t.Errorf("the second rehearsal: exit %d, %q %q, the first gave %q", code, again, errOut, compared)
	}
}

// TestWikiMoveByOneOfItsPeople: whoever imports may be a person of the wiki whose account the import makes (B-21): on a
// database without that account the dry run and the import hold, and the import makes it and owns by it; a login
// nobody has and the wiki does not make still stops both.
func TestWikiMoveByOneOfItsPeople(t *testing.T) {
	files := moveWiki()
	files["underdoc-rights.yaml"] = strings.Replace(files["underdoc-rights.yaml"], `    AB: {id: "301"}`, `    AB: {id: "301", login: ab, name: AB}`, 1)
	wiki := t.TempDir()
	writeFiles(t, wiki, files)
	here, url := database(t)
	useDatabase(t, url)
	t.Setenv("UNDERDOC_STORE_DIR", t.TempDir())
	for _, args := range [][]string{{"import", "--wiki", "--dry-run", "--owner", "nobody", wiki}, {"import", "--wiki", "--owner", "nobody", wiki}} {
		if code, stdout, errOut := runCommand(t, args...); code != 1 || !strings.Contains(errOut, "no such account") {
			t.Errorf("%v: exit %d, %q %q", args, code, stdout, errOut)
		}
	}
	if code, stdout, errOut := runCommand(t, "import", "--wiki", "--dry-run", "--owner", "ab", wiki); code != 0 ||
		!strings.Contains(stdout, "accounts it would make, bound to their ids until the first sign-in (1):\n  ab\n") {
		t.Fatalf("dry run by ab: exit %d, %q %q", code, stdout, errOut)
	}
	if _, err := here.AccountByRemoteID(inMain(), "301"); err == nil {
		t.Fatal("the dry run made an account")
	}
	code, stdout, errOut := runCommand(t, "import", "--wiki", "--owner", "ab", wiki)
	if code != 0 || !strings.Contains(stdout, "made the accounts ab, bound to their ids until the first sign-in\n") {
		t.Fatalf("import by ab: exit %d, %q %q", code, stdout, errOut)
	}
	ab, err := here.AccountByRemoteID(inMain(), "301")
	if err != nil || ab.Login != "ab" {
		t.Fatalf("the account made for AB: %+v, %v", ab, err)
	}
	sources, err := here.TopSources(inMain())
	if err != nil {
		t.Fatal(err)
	}
	company, ok := transfer.WikiHere(sources)["company"]
	if !ok {
		t.Fatalf("no space company in %v", sources)
	}
	if o, err := here.Object(inMain(), company, ab.ID); err != nil || o.Owner != ab.ID {
		t.Errorf("company: %+v, %v, want the owner %s", o, err, ab.ID)
	}
}

// TestWikiMoveTrash: a file the wiki deleted comes in the trash of its store (B-23) as deleted by the owner of the
// space, who sees it there and brings it back; its last author and the others of the space do not see it, whoever
// imports not in a private space of someone else; an export for a person carries no trash, the export of the server
// writes it back to .archiv.
func TestWikiMoveTrash(t *testing.T) {
	source := moveWiki()
	for space, name := range map[string]string{"company": "gone.pdf", "me-ab": "mine.pdf"} {
		source["spaces/"+space+"/store/.archiv/dateien/20261120-100000-"+name] = "%PDF " + name
		source["spaces/"+space+"/store/.archiv/dateien/20261120-100000-"+name+".json"] = `{"ordner":"dateien","name":"` + name +
			`","groesse":9,"sha256":"aa","von":"EF","erstellt":"2026-11-20 10:00"}`
	}
	wiki := t.TempDir()
	writeFiles(t, wiki, source)
	here, url := database(t)
	moveAccounts(t, here)
	useDatabase(t, url)
	t.Setenv("UNDERDOC_STORE_DIR", t.TempDir())
	if code, stdout, errOut := runCommand(t, "import", "--wiki", "--owner", "anna", wiki); code != 0 ||
		!strings.Contains(errOut, "dateien/gone.pdf: deleted in the wiki, it comes in the trash of the store with 1 versions") {
		t.Fatalf("import: exit %d, %q %q", code, stdout, errOut)
	}
	ids := map[string]string{"anna": accountOf(t, here, "anna")}
	for _, login := range []string{"ab", "cd", "ef"} {
		ids[login] = accountOf(t, here, login)
	}
	trash := func(login string) []string {
		list, err := here.Trash(inMain(), ids[login])
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, x := range list {
			out = append(out, x.Title)
		}
		slices.Sort(out)
		return out
	}
	if got := trash("ab"); !slices.Equal(got, []string{"gone.pdf", "mine.pdf"}) {
		t.Errorf("the trash of the owner AB: %v", got)
	}
	// Whoever imports owns what the import made, as every file of it: the file of a space they read is in their trash
	// too, the one of a private space of someone else is not.
	if got := trash("anna"); !slices.Equal(got, []string{"gone.pdf"}) {
		t.Errorf("the trash of anna, who imports: %v", got)
	}
	for _, login := range []string{"cd", "ef"} {
		if got := trash(login); len(got) > 0 {
			t.Errorf("the trash of %s: %v", login, got)
		}
	}
	// Whoever runs the server writes it back to the archive; for a person, even one who reads the space, it is not there.
	all := filepath.Join(t.TempDir(), "all")
	if code, _, errOut := runCommand(t, "export", "--wiki", all); code != 0 {
		t.Fatalf("export: %q", errOut)
	}
	if got := files(t, all)["spaces/company/store/.archiv/dateien/20261120-100000-gone.pdf"]; got != "%PDF gone.pdf" {
		t.Errorf("the export of the server: %q", got)
	}
	mine := filepath.Join(t.TempDir(), "ef")
	if code, _, errOut := runCommand(t, "export", "--wiki", "--history", "--as", "ef", mine); code != 0 {
		t.Fatalf("export as ef: %q", errOut)
	}
	for name := range files(t, mine) {
		if strings.Contains(name, "gone.pdf") || strings.Contains(name, "mine.pdf") {
			t.Errorf("the export for ef holds %s", name)
		}
	}
	if code, stdout, errOut := runCommand(t, "import", "--wiki", "--compare", wiki); code != 0 {
		t.Errorf("compare: exit %d, %q %q", code, stdout, errOut)
	}
	// The owner brings it back, to its folder.
	list, err := here.Trash(inMain(), ids["ab"])
	if err != nil || len(list) != 2 {
		t.Fatalf("trash %v, %v", list, err)
	}
	back, err := here.Restore(inMain(), list[0].ID, ids["ab"])
	if err != nil || back.Parent == "" {
		t.Errorf("restored %+v, %v", back, err)
	}
}

// TestWikiMoveAccounts: persons of the wiki with a login and no account get one in the import itself (T-189), bound to
// their ids; the dry run names them and makes none; their first sign-in keeps the account, with the login and the name
// of the gate, and the rights the wiki gave them; a login another account has here stops the import.
func TestWikiMoveAccounts(t *testing.T) {
	files := moveWiki()
	files["underdoc-rights.yaml"] = strings.Replace(files["underdoc-rights.yaml"],
		`    CD: {id: "302"}`+"\n"+`    EF: {id: "303"}`, `    CD: {id: "302", login: cd, name: CD}`+"\n"+`    EF: {id: "303", login: ef, locked: true}`, 1)
	// An old address for CD alone, whose account the import makes (T-192).
	files["underdoc-addresses.yaml"] += "    - {path: /old/mine/, space: \"dept:OPS\", page: Wiki/plan.md, only: CD}\n"
	wiki := t.TempDir()
	writeFiles(t, wiki, files)
	here, url := database(t)
	if _, _, err := here.AddAccount(inMain(), "301", "ab", "AB", ""); err != nil {
		t.Fatal(err)
	}
	useDatabase(t, url)
	t.Setenv("UNDERDOC_STORE_DIR", t.TempDir())
	code, stdout, errOut := runCommand(t, "import", "--wiki", "--dry-run", "--owner", "anna", wiki)
	if code != 0 || !strings.Contains(stdout, "accounts it would make, bound to their ids until the first sign-in (2):\n  cd\n  ef\n") ||
		strings.Contains(errOut+stdout, "no account is bound") {
		t.Fatalf("dry run: exit %d, %q %q", code, stdout, errOut)
	}
	if _, err := here.AccountByRemoteID(inMain(), "302"); err == nil {
		t.Fatal("the dry run made an account")
	}
	code, stdout, errOut = runCommand(t, "import", "--wiki", "--owner", "anna", wiki)
	if code != 0 || !strings.Contains(stdout, "made the accounts cd, ef, bound to their ids until the first sign-in\n") ||
		!strings.Contains(stdout, "imported 18 objects in 4 spaces and 2 groups, locked 1 accounts") {
		t.Fatalf("import: exit %d, %q %q", code, stdout, errOut)
	}
	cd, err := here.AccountByRemoteID(inMain(), "302")
	if err != nil || cd.Login != "cd" || cd.Name != "CD" || cd.Locked {
		t.Fatalf("the account made for CD: %+v, %v", cd, err)
	}
	// An account the import makes for a person the wiki locked is locked from the start.
	if ef, err := here.AccountByRemoteID(inMain(), "303"); err != nil || !ef.Locked {
		t.Fatalf("the account made for EF: %+v, %v", ef, err)
	}
	if code, stdout, errOut := runCommand(t, "import", "--wiki", "--compare", wiki); code != 0 || !strings.Contains(stdout, "no differences") {
		t.Fatalf("compare: exit %d, %q %q", code, stdout, errOut)
	}
	ab, err := here.AccountByRemoteID(inMain(), "301")
	if err != nil {
		t.Fatal(err)
	}
	mine := func(when string) {
		t.Helper()
		if o, err := here.OldAddressFor(inMain(), "/old/mine/", cd.ID); err != nil || o.Title != "Plan" {
			t.Errorf("%s: the address of CD alone leads CD to %q, %v", when, o.Title, err)
		}
		if o, err := here.OldAddressFor(inMain(), "/old/mine/", ab.ID); !errors.Is(err, db.ErrNotFound) {
			t.Errorf("%s: the address of CD alone leads AB to %q, %v", when, o.Title, err)
		}
	}
	mine("after the import")
	// The first sign-in of CD: the same account, with the login and the name of the gate, and still the owner of its
	// department.
	signed, err := here.BindGate(inMain(), account.User{RemoteID: "302", Login: "carla.d", Name: "Carla D.", Kind: account.KindPerson, AuthKind: account.AuthSession})
	if err != nil || signed.ID != cd.ID || signed.Login != "carla.d" || signed.Name != "Carla D." {
		t.Fatalf("the first sign-in: %+v, %v; the import made %s", signed, err, cd.ID)
	}
	mine("after the first sign-in")
	sources, err := here.TopSources(inMain())
	if err != nil {
		t.Fatal(err)
	}
	ops, ok := transfer.WikiHere(sources)["dept:OPS"]
	if !ok {
		t.Fatalf("no space dept:OPS in %v", sources)
	}
	if o, err := here.Object(inMain(), ops, signed.ID); err != nil || o.Owner != cd.ID {
		t.Fatalf("the department after the sign-in: %+v, %v", o, err)
	}
	if code, stdout, errOut := runCommand(t, "import", "--wiki", "--compare", wiki); code != 0 || !strings.Contains(stdout, "no differences") {
		t.Errorf("compare after the sign-in: exit %d, %q %q", code, stdout, errOut)
	}
	// A login another account has here would name neither: the import stops, and makes nothing.
	other, otherURL := database(t)
	if _, _, err := other.AddAccount(inMain(), "301", "ab", "AB", ""); err != nil {
		t.Fatal(err)
	}
	if _, _, err := other.AddAccount(inMain(), "399", "ef", "Someone else", ""); err != nil {
		t.Fatal(err)
	}
	useDatabase(t, otherURL)
	code, stdout, errOut = runCommand(t, "import", "--wiki", "--owner", "anna", wiki)
	if code != 1 || !strings.Contains(errOut, `the account for 303: another account has the login "ef" here`) {
		t.Errorf("import with a login taken: exit %d, %q %q", code, stdout, errOut)
	}
	if _, err := other.AccountByRemoteID(inMain(), "302"); err == nil {
		t.Error("the failed import made an account")
	}
}
