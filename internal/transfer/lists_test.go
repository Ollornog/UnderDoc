// SPDX-License-Identifier: MIT

package transfer

import (
	"context"
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// TestBackupCarriesLists: the backup of the command line brings a list back with its fields, rows in their order, their
// versions and history, and accounts by login; a person who is not here is left out and named. An export without the
// backup carries the rows as they stand, not their history (T-107, T-109).
func TestBackupCarriesLists(t *testing.T) {
	if err := db.AddKinds(db.KindList); err != nil {
		t.Fatal(err)
	}
	ctx := tenant.With(context.Background(), tenant.Main)
	first := open(t)
	if err := first.SeeAccount(ctx, dora); err != nil {
		t.Fatal(err)
	}
	ok := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	team := shared(t, first, anna, "Team")
	list := must[db.Object](t)(first.CreateObject(ctx, anna, db.KindList, "Orders", team.ID))
	add := func(name, kind string, choices ...string) string {
		t.Helper()
		return must[db.ListField](t)(first.AddListField(ctx, list.ID, anna.ID, db.ListField{Name: name, Type: kind, Choices: choices})).ID
	}
	item := add("Item", db.FieldText)
	count := add("Count", db.FieldNumber)
	who := add("Who", db.FieldPerson)
	state := add("State", db.FieldSelect, "open", "closed")
	values := func(pairs ...any) map[string]json.RawMessage {
		out := map[string]json.RawMessage{}
		for i := 0; i < len(pairs); i += 2 {
			b, err := json.Marshal(pairs[i+1])
			ok(err)
			out[pairs[i].(string)] = b
		}
		return out
	}
	// The link in the text follows the list to its new ID, if it gets one.
	cable := must[db.ListRow](t)(first.AddListRow(ctx, list.ID, anna.ID, values(item, "Cable, see /o/"+team.ID, count, 2, who, bob.ID, state, "open")))
	must[db.ListRow](t)(first.AddListRow(ctx, list.ID, anna.ID, values(item, "Plug", who, dora.ID)))
	must[db.ListRow](t)(first.ChangeListRow(ctx, list.ID, cable.ID, bob.ID, 1, values(count, 3, state, "closed")))
	// A choice taken away stays in the history and the rows that have it.
	must[db.ListField](t)(first.ChangeListField(ctx, list.ID, state, anna.ID, nil, []string{"closed", "lost"}))

	content := func(database *db.DB) *db.ListData {
		t.Helper()
		sharedNodes, _, err := database.Everything(ctx)
		ok(err)
		var found *db.ListData
		var walk func(n *db.Node)
		walk = func(n *db.Node) {
			if n.Kind == db.KindList {
				found = n.List
			}
			for _, k := range n.Kids {
				walk(k)
			}
		}
		for _, n := range sharedNodes {
			walk(n)
		}
		if found == nil {
			t.Fatal("no list")
		}
		return found
	}
	before := content(first)
	if len(before.Rows) != 2 || len(before.Rows[0].History) != 2 || before.Rows[0].Values[who] != "bob" || before.Rows[0].ChangedBy != "bob" {
		t.Fatalf("the content as exported: %+v", before)
	}

	files := backupFS(t, first, true)
	second := open(t)
	done, err := Restore(ctx, second, files, "anna")
	ok(err)
	after := content(second)
	// Dora is not here: the value naming her is left out and said so.
	if !slices.ContainsFunc(done.Skipped, func(w string) bool { return strings.Contains(w, "the person dora has no account here") }) {
		t.Errorf("skipped: %q", done.Skipped)
	}
	delete(before.Rows[1].Values, who)
	delete(before.Rows[1].History[0].Values, who)
	same := func(a, b any) bool {
		x, err := json.Marshal(a)
		ok(err)
		y, err := json.Marshal(b)
		ok(err)
		var p, q any
		ok(json.Unmarshal(x, &p))
		ok(json.Unmarshal(y, &q))
		return reflect.DeepEqual(p, q)
	}
	if !same(before, after) {
		x, _ := json.MarshalIndent(before, "", " ")
		y, _ := json.MarshalIndent(after, "", " ")
		t.Errorf("the list before\n%s\nand after\n%s", x, y)
	}

	// Without the backup of the command line: the rows as they stand, no history.
	web := backupFS(t, first, false)
	var text []byte
	for name, f := range web {
		if strings.HasSuffix(name, "/"+ListFile) {
			text = f.Data
		}
	}
	var plain db.ListData
	ok(json.Unmarshal(text, &plain))
	if len(plain.Rows) != 2 || plain.Rows[0].Version != 2 || len(plain.Rows[0].History) != 0 || strings.Contains(string(text), `"history"`) {
		t.Errorf("the export of the web: %s", text)
	}

	// A value that does not fit its field is left out and named.
	unfit := fstest.MapFS{}
	for file, f := range files {
		unfit[file] = f
		if strings.HasSuffix(file, "/"+ListFile) {
			unfit[file] = &fstest.MapFile{Data: []byte(`{"fields":[{"id":"a1","name":"N","type":"number"}],"rows":[{"id":"r1","version":1,"values":{"a1":"four","zz":1}}]}`)}
		}
	}
	fourth := open(t)
	done, err = Restore(ctx, fourth, unfit, "anna")
	ok(err)
	if rows := content(fourth).Rows; len(rows) != 1 || len(rows[0].Values) != 0 ||
		!slices.ContainsFunc(done.Skipped, func(w string) bool { return strings.Contains(w, "does not fit") }) {
		t.Errorf("a value that does not fit: %+v %q", rows, done.Skipped)
	}

	// The versions of the rows without the horizons of who reads them would show more of them than before (T-67).
	unbound := fstest.MapFS{}
	for file, f := range files {
		if file != ReadersFile && !strings.HasSuffix(file, "/"+HistoryFile) {
			unbound[file] = f
		}
	}
	if _, err := Restore(ctx, open(t), unbound, "anna"); err == nil || !strings.Contains(err.Error(), "not complete") {
		t.Errorf("rows with versions without %s: %v", ReadersFile, err)
	}

	// A plain import sets no horizons, so it brings the rows as they stand, not their versions.
	tree, _, err := Read(files)
	ok(err)
	fifth := open(t)
	_, err = fifth.ImportAll(ctx, "anna", db.ImportSet{Tops: []db.Top{{Title: "Imported", Node: tree}}})
	ok(err)
	for _, r := range content(fifth).Rows {
		if len(r.History) != 1 {
			t.Errorf("a plain import brought the versions of a row: %+v", r.History)
		}
	}

	// A list file that cannot be read stops the import, and so does a field that cannot be.
	for name, broken := range map[string]string{
		"no JSON":         `{"fields":`,
		"an unknown type": `{"fields":[{"id":"a1","name":"X","type":"formula"}],"rows":[]}`,
		"an ID not an ID": `{"fields":[{"id":"../x","name":"X","type":"text"}],"rows":[]}`,
		"a row twice":     `{"fields":[],"rows":[{"id":"r1","version":1},{"id":"r1","version":1}]}`,
	} {
		bad := fstest.MapFS{}
		for file, f := range files {
			bad[file] = f
			if strings.HasSuffix(file, "/"+ListFile) {
				bad[file] = &fstest.MapFile{Data: []byte(broken)}
			}
		}
		third := open(t)
		if _, err := Restore(ctx, third, bad, "anna"); err == nil {
			t.Errorf("%s: the restore went through", name)
		}
	}
}
