//go:build browser

// SPDX-License-Identifier: MIT

package browsertest

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/db/pgtest"
	"github.com/Ollornog/UnderDoc/internal/module"
	"github.com/Ollornog/UnderDoc/internal/web"
)

// listRows reads the grid as it stands: the cells of every row, rows apart by a semicolon.
const listRows = `[...document.querySelectorAll('[data-list] tbody tr')].map(tr => [...tr.querySelectorAll('td[data-field]')].map(td => td.textContent).join('|')).join(';')`

// The grid of a list (T-108): with the mouse and the keyboard, fields and rows are added, a row is edited and deleted,
// the rows are sorted and filtered; whoever only reads the list sorts and filters it, and finds no way to change it.
func TestTheGridOfAList(t *testing.T) {
	database, err := db.Open(context.Background(), pgtest.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(database.Close)
	policy, err := module.ParsePolicy("documents,files,lists")
	if err != nil {
		t.Fatal(err)
	}
	b, base := setupWith(t, web.Options{DB: database, Modules: policy}, nil)
	clean(t, "workspace", b.open(base+"/o/plan"))
	b.ready("Network plan")
	team := makeTeam(b)
	b.eval(`window.list = null; fetch('/api/objects', {method: 'POST', headers: {'Content-Type': 'application/json'},
		body: JSON.stringify({kind: 'list', title: 'Inventory', parent: '` + team + `'})}).then(r => r.json()).then(x => { window.list = x.id; })`)
	if !b.waitFor(`!!window.list`) {
		t.Fatal("a list")
	}
	list := b.eval(`window.list`)
	clean(t, "a list", b.open(base+"/o/"+list))
	b.ready("Inventory")

	shows := func(what, want string) {
		t.Helper()
		if !b.waitFor(listRows + ` === ` + strconv.Quote(want)) {
			t.Fatalf("%s: the grid shows %q, want %q; %s", what, b.eval(listRows), want,
				b.eval(`document.querySelector('[data-list]')?.textContent.slice(0, 300)`))
		}
	}
	closed := func() {
		t.Helper()
		if !b.waitFor(`!document.getElementById('udlists')?.open`) {
			t.Fatalf("the form stays: %s", b.eval(`document.getElementById('udlists').textContent`))
		}
		b.settled()
	}
	choose := func(selector, value string) {
		t.Helper()
		if !b.exists(selector) {
			t.Fatalf("%s is not there", selector)
		}
		b.eval(`(() => { const s = document.querySelector(` + strconv.Quote(selector) + `); s.value = ` + strconv.Quote(value) + `; s.dispatchEvent(new Event('change', {bubbles: true})); return s.value; })()`)
	}
	addField := func(name, kind string) {
		t.Helper()
		b.pressOn(`[data-list] [data-name="addField"]`)
		b.typeInto(`#udlists [data-field-name]`, name)
		choose(`#udlists [data-field-type]`, kind)
		b.pressOn(`#udlists [type="submit"]`)
		closed()
		if !b.waitFor(`[...document.querySelectorAll('[data-list] thead button')].some(n => n.textContent === ` + strconv.Quote(name) + `)`) {
			t.Fatalf("no column %s: %s", name, b.eval(`document.querySelector('[data-list]')?.textContent`))
		}
	}
	addField("Name", "text")
	addField("Count", "number")
	addField("Done", "checkbox")
	b.eval(`window.fields = null; fetch('/api/lists/` + list + `').then(r => r.json()).then(x => { window.fields = Object.fromEntries(x.fields.map(f => [f.name, f.id])); })`)
	if !b.waitFor(`!!window.fields`) {
		t.Fatal("the fields")
	}
	name, count, done := b.eval(`window.fields.Name`), b.eval(`window.fields.Count`), b.eval(`window.fields.Done`)
	input := func(field string) string { return `#udlists [data-value-of="` + field + `"]` }

	addRow := func(title, number string, ticked bool) {
		t.Helper()
		b.pressOn(`[data-list] [data-name="addRow"]`)
		b.typeInto(input(name), title)
		if number != "" {
			b.typeInto(input(count), number)
		}
		if ticked {
			b.pressOn(input(done))
		}
		b.pressOn(`#udlists [type="submit"]`)
		closed()
	}
	addRow("banana", "9", false)
	shows("one row", "banana|9|No")
	addRow("Apple", "10", false)
	addRow("cherry", "", true)
	shows("three rows", "banana|9|No;Apple|10|No;cherry||Yes")
	// The grid is not a table of a page: it gets no address of its own to copy.
	if got := b.eval(`String(document.querySelectorAll('[data-mod-body] [data-act="blocklink"], [data-mod-body] [data-comment]').length)`); got != "0" {
		t.Errorf("the grid is labelled as a table of a page: %s", got)
	}

	// Edit a row: the form holds its values; only what is changed is written.
	rowOf := func(title string) string {
		t.Helper()
		return `[data-list] tr[data-row="` + b.eval(`[...document.querySelectorAll('[data-list] tbody tr')].find(tr => tr.querySelector('td').textContent === `+strconv.Quote(title)+`).dataset.row`) + `"]`
	}
	b.pressOn(rowOf("banana") + ` [data-name="editRow"]`)
	if !b.waitFor(`document.querySelector('` + input(count) + `')?.value === '9' && document.querySelector('` + input(name) + `').value === 'banana'`) {
		t.Fatal("the form of a row holds its values")
	}
	b.eval(`(() => { const n = document.querySelector('` + input(count) + `'); n.value = ''; n.focus(); return ''; })()`)
	b.typeText("42")
	b.pressOn(`#udlists [type="submit"]`)
	closed()
	shows("edited", "banana|42|No;Apple|10|No;cherry||Yes")

	// Sort by a column: up, down, the order of the list again. A row without a value comes last.
	column := func(field string) string {
		return `[data-list] thead [data-head="` + field + `"] [data-name="sort"]`
	}
	b.pressOn(column(count))
	shows("by number", "Apple|10|No;banana|42|No;cherry||Yes")
	b.pressOn(column(count))
	shows("by number, down", "banana|42|No;Apple|10|No;cherry||Yes")
	b.pressOn(column(name))
	shows("by name", "Apple|10|No;banana|42|No;cherry||Yes")
	b.pressOn(column(name))
	b.pressOn(column(name))
	shows("the order of the list", "banana|42|No;Apple|10|No;cherry||Yes")

	// Filter: typed and confirmed with Enter, or chosen; clearing brings every row back.
	filter := func(field string) string { return `[data-list] [data-filter="` + field + `"]` }
	b.typeInto(filter(name), "an")
	b.press("Enter", "Enter", 13, 0)
	shows("a part of a name", "banana|42|No")
	if !b.waitFor(`document.querySelector('[data-list-count]').textContent === '1 of 1 rows' && document.querySelector('` + filter(name) + `').value === 'an'`) {
		t.Errorf("the count and the filter: %s", b.eval(`document.querySelector('[data-list]').textContent`))
	}
	b.pressOn(`[data-list] [data-name="clear"]`)
	shows("cleared", "banana|42|No;Apple|10|No;cherry||Yes")
	if got := b.eval(`document.querySelector('` + filter(name) + `').value`); got != "" {
		t.Errorf("the input keeps %q", got)
	}
	choose(filter(done), "false")
	shows("not ticked", "banana|42|No;Apple|10|No")
	choose(filter(done), "")
	shows("any", "banana|42|No;Apple|10|No;cherry||Yes")

	// Delete asks in place.
	apple := rowOf("Apple")
	b.pressOn(apple + ` [data-name="deleteRow"]`)
	if !b.waitFor(`document.querySelector('` + apple + ` [data-name="deleteRow"]')?.textContent === 'Really delete?'`) {
		t.Fatal("delete asks first")
	}
	shows("asked, not deleted", "banana|42|No;Apple|10|No;cherry||Yes")
	b.pressOn(apple + ` [data-name="deleteRow"]`)
	shows("deleted", "banana|42|No;cherry||Yes")
	b.settled()
	b.shot("list-grid")

	// Who only reads sorts and filters, and finds no way to change anything.
	b.eval(`window.shared = null; fetch('/api/objects/` + team + `/grants', {method: 'PUT', headers: {'Content-Type': 'application/json'},
		body: JSON.stringify({kind: 'tenant', role: 'read'})}).then(r => { window.shared = r.status; })`)
	if !b.waitFor(`!!window.shared`) {
		t.Fatal("the share")
	}
	b.signInAs("bob", "Bob")
	clean(t, "a reader", b.open(base+"/o/"+list))
	b.ready("Inventory")
	shows("the reader sees the rows", "banana|42|No;cherry||Yes")
	if got := b.eval(`[...document.querySelectorAll('[data-list] [data-name]')].map(n => n.dataset.name).filter(n => ['addRow', 'addField', 'editRow', 'deleteRow'].includes(n)).join(' ')`); got != "" {
		t.Errorf("a reader is offered %q", got)
	}
	b.pressOn(column(count))
	b.pressOn(column(count))
	shows("the reader sorts", "banana|42|No;cherry||Yes")
	b.typeInto(filter(name), "che")
	b.press("Enter", "Enter", 13, 0)
	shows("the reader filters", "cherry||Yes")
}

// A row an agent changed shows "Changed by AI, not checked" in words with what it held before, and a row it added "Added
// by AI"; the person takes the change back with the mouse and the values come back, and marks the added row Checked
// (T-129).
func TestAnAgentsChangeOfAListIsMarked(t *testing.T) {
	database, err := db.Open(context.Background(), pgtest.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(database.Close)
	policy, err := module.ParsePolicy("documents,files,lists")
	if err != nil {
		t.Fatal(err)
	}
	b, base := setupWith(t, web.Options{DB: database, Modules: policy}, nil)
	clean(t, "workspace", b.open(base+"/o/plan"))
	b.ready("Network plan")
	team := makeTeam(b)
	call := func(method, path, body string) string {
		t.Helper()
		b.eval(`window.got = null; fetch(` + strconv.Quote(path) + `, {method: ` + strconv.Quote(method) + `, headers: {'Content-Type': 'application/json'}, body: ` + strconv.Quote(body) + `})
			.then(r => r.json()).then(x => { window.got = x; })`)
		if !b.waitFor(`!!window.got`) {
			t.Fatalf("%s %s", method, path)
		}
		return b.eval(`JSON.stringify(window.got)`)
	}
	id := func(path, body string) string {
		t.Helper()
		call(http.MethodPost, path, body)
		return b.eval(`window.got.id`)
	}
	list := id("/api/objects", `{"kind":"list","title":"Inventory","parent":"`+team+`"}`)
	name := id("/api/lists/"+list+"/fields", `{"name":"Name","type":"text"}`)
	row := id("/api/lists/"+list+"/rows", `{"values":{"`+name+`":"banana"}}`)
	b.asAgent()
	call(http.MethodPatch, "/api/lists/"+list+"/rows/"+row, `{"version":1,"values":{"`+name+`":"bananas"}}`)
	added := id("/api/lists/"+list+"/rows", `{"values":{"`+name+`":"cherry"}}`)
	b.signIn(true)
	clean(t, "a list", b.open(base+"/o/"+list))
	b.ready("Inventory")

	mark := func(rowID string) string { return `[data-list] tr[data-row="` + rowID + `"] [data-ai-mark]` }
	if !b.waitFor(listRows+` === "bananas;cherry"`) || !b.exists(mark(row)) {
		t.Fatalf("the grid: %s", b.eval(`document.querySelector('[data-list]')?.textContent.slice(0, 300)`))
	}
	if got := b.eval(`document.querySelector('` + mark(row) + `').textContent`); !strings.Contains(got, "Changed by AI, not checked") ||
		!strings.Contains(got, "Before: Name: banana") || !strings.Contains(got, "For Anna Berg") {
		t.Errorf("the hint of the changed row: %q", got)
	}
	if got := b.eval(`document.querySelector('` + mark(added) + `').textContent`); !strings.Contains(got, "Added by AI, not checked") {
		t.Errorf("the hint of the added row: %q", got)
	}
	if got := b.eval(`document.querySelector('[data-list-marked]')?.textContent || ''`); !strings.Contains(got, "2 rows changed by AI") {
		t.Errorf("the count of the hints: %q", got)
	}
	b.pressOn(mark(row) + ` [data-name="takeBackRow"]`)
	if !b.waitFor(listRows+` === "banana;cherry"`) || !b.waitFor(`!document.querySelector('`+mark(row)+`')`) {
		t.Errorf("after taking back: %s", b.eval(listRows))
	}
	b.pressOn(mark(added) + ` [data-name="checkRow"]`)
	if !b.waitFor(`!document.querySelector('[data-ai-mark]') && !document.querySelector('[data-list-marked]')`) {
		t.Errorf("a hint stays after the check: %s", b.eval(`document.querySelector('[data-list]').textContent`))
	}
	if !b.waitFor(listRows + ` === "banana;cherry"`) {
		t.Errorf("the check changed the rows: %s", b.eval(listRows))
	}
}

// listCall sends a request of the API from the page and answers its JSON, "" for none.
func listCall(t *testing.T, b *browser, method, path, body string) string {
	t.Helper()
	sent := ""
	if body != "" {
		sent = `, headers: {'Content-Type': 'application/json'}, body: ` + strconv.Quote(body)
	}
	b.eval(`window.got = undefined; fetch(` + strconv.Quote(path) + `, {method: ` + strconv.Quote(method) + sent + `})
		.then(r => r.text()).then(x => { window.got = x; })`)
	if !b.waitFor(`window.got !== undefined`) {
		t.Fatalf("%s %s", method, path)
	}
	return b.eval(`window.got`)
}

// listFieldNames are the names of the fields of a list as the API answers them, in their order.
func listFieldNames(t *testing.T, b *browser, list string) string {
	t.Helper()
	listCall(t, b, http.MethodGet, "/api/lists/"+list, "")
	return b.eval(`JSON.parse(window.got).fields.map(f => f.name).join(',')`)
}

// The fields of a list change in the grid (T-140): whoever may change the list renames a field with its choices, moves
// it left and right, and deletes it after a question that says where it goes; whoever only reads finds none of it.
func TestTheFieldsOfAListInTheGrid(t *testing.T) {
	database, err := db.Open(context.Background(), pgtest.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(database.Close)
	policy, err := module.ParsePolicy("documents,files,lists")
	if err != nil {
		t.Fatal(err)
	}
	b, base := setupWith(t, web.Options{DB: database, Modules: policy}, nil)
	clean(t, "workspace", b.open(base+"/o/plan"))
	b.ready("Network plan")
	team := makeTeam(b)
	id := func(path, body string) string {
		t.Helper()
		listCall(t, b, http.MethodPost, path, body)
		return b.eval(`JSON.parse(window.got).id`)
	}
	list := id("/api/objects", `{"kind":"list","title":"Inventory","parent":"`+team+`"}`)
	name := id("/api/lists/"+list+"/fields", `{"name":"Name","type":"text"}`)
	count := id("/api/lists/"+list+"/fields", `{"name":"Count","type":"number"}`)
	kind := id("/api/lists/"+list+"/fields", `{"name":"Kind","type":"select","choices":["Fruit","Nut"]}`)
	id("/api/lists/"+list+"/rows", `{"values":{"`+name+`":"banana","`+count+`":3,"`+kind+`":"Fruit"}}`)
	clean(t, "a list", b.open(base+"/o/"+list))
	b.ready("Inventory")
	heads := `[...document.querySelectorAll('[data-list] thead [data-name="sort"]')].map(n => n.textContent).join(',')`
	shows := func(what, want string) {
		t.Helper()
		if !b.waitFor(heads + ` === ` + strconv.Quote(want)) {
			t.Fatalf("%s: the heads are %q, want %q", what, b.eval(heads), want)
		}
	}
	shows("the fields", "Name,Count,Kind")
	tool := func(field, name string) string {
		return `[data-list] [data-head="` + field + `"] [data-field-tools] [data-name="` + name + `"]`
	}
	closed := func() {
		t.Helper()
		if !b.waitFor(`!document.getElementById('udlists')?.open`) {
			t.Fatalf("the form stays: %s", b.eval(`document.getElementById('udlists').textContent`))
		}
		b.settled()
	}

	// Rename: the form holds the name and the choices.
	b.pressOn(tool(kind, "renameField"))
	if !b.waitFor(`document.querySelector('#udlists [data-field-name]')?.value === 'Kind' && document.querySelector('#udlists [data-field-choices]').value === 'Fruit, Nut'`) {
		t.Fatal("the form of a field holds its name and choices")
	}
	b.eval(`(() => { const n = document.querySelector('#udlists [data-field-name]'); n.value = ''; return ''; })()`)
	b.typeInto(`#udlists [data-field-name]`, "Sort")
	b.typeInto(`#udlists [data-field-choices]`, ", Seed")
	b.pressOn(`#udlists [type="submit"]`)
	closed()
	shows("renamed", "Name,Count,Sort")
	listCall(t, b, http.MethodGet, "/api/lists/"+list, "")
	if got := b.eval(`JSON.parse(window.got).fields[2].choices.join(',')`); got != "Fruit,Nut,Seed" {
		t.Errorf("the choices after renaming: %q", got)
	}

	// Move: left, then right; the first has no way left, the last none right.
	if b.exists(`[data-list] [data-head="`+name+`"] [data-name="moveField"][aria-label^="Move Name to the left"]`) ||
		b.exists(`[data-list] [data-head="`+kind+`"] [data-name="moveField"][aria-label^="Move Sort to the right"]`) {
		t.Error("a way to move past the edge")
	}
	b.pressOn(`[data-list] [data-head="` + count + `"] [data-name="moveField"][aria-label^="Move Count to the left"]`)
	shows("moved left", "Count,Name,Sort")
	b.pressOn(`[data-list] [data-head="` + name + `"] [data-name="moveField"][aria-label^="Move Name to the right"]`)
	shows("moved right", "Count,Sort,Name")
	if got := listFieldNames(t, b, list); got != "Count,Sort,Name" {
		t.Errorf("the order at the server: %q", got)
	}
	if got := b.eval(`[...document.querySelectorAll('[data-list] tbody td[data-field]')].map(n => n.textContent).join('|')`); got != "3|Fruit|banana" {
		t.Errorf("the cells follow their heads: %q", got)
	}

	// Delete asks in place and says where it goes.
	b.pressOn(tool(kind, "deleteField"))
	if !b.waitFor(`document.querySelector('` + tool(kind, "deleteField") + `')?.textContent.startsWith('Really delete? It goes to the trash')`) {
		t.Fatal("deleting a field asks first")
	}
	shows("asked, not deleted", "Count,Sort,Name")
	b.pressOn(tool(kind, "deleteField"))
	shows("deleted", "Count,Name")
	if got := listFieldNames(t, b, list); got != "Count,Name" {
		t.Errorf("the fields at the server: %q", got)
	}
	b.settled()
	b.shot("list-fields")

	// Who only reads sees no way to change a field.
	listCall(t, b, http.MethodPut, "/api/objects/"+team+"/grants", `{"kind":"tenant","role":"read"}`)
	b.signInAs("bob", "Bob")
	clean(t, "a reader", b.open(base+"/o/"+list))
	b.ready("Inventory")
	shows("the reader sees the fields", "Count,Name")
	if got := b.eval(`String(document.querySelectorAll('[data-list] [data-field-tools], [data-list] [data-name="renameField"], [data-list] [data-name="moveField"], [data-list] [data-name="deleteField"]').length)`); got != "0" {
		t.Errorf("a reader is offered %s ways to change a field", got)
	}
}

// The trash of a list in the grid (T-184): a deleted row and a deleted field show in it, each restored from there, and
// emptying it asks first; whoever only reads is offered none of it.
func TestTheTrashOfAListInTheGrid(t *testing.T) {
	database, err := db.Open(context.Background(), pgtest.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(database.Close)
	policy, err := module.ParsePolicy("documents,files,lists")
	if err != nil {
		t.Fatal(err)
	}
	b, base := setupWith(t, web.Options{DB: database, Modules: policy}, nil)
	clean(t, "workspace", b.open(base+"/o/plan"))
	b.ready("Network plan")
	team := makeTeam(b)
	id := func(path, body string) string {
		t.Helper()
		listCall(t, b, http.MethodPost, path, body)
		return b.eval(`JSON.parse(window.got).id`)
	}
	list := id("/api/objects", `{"kind":"list","title":"Inventory","parent":"`+team+`"}`)
	name := id("/api/lists/"+list+"/fields", `{"name":"Name","type":"text"}`)
	note := id("/api/lists/"+list+"/fields", `{"name":"Note","type":"text"}`)
	row := id("/api/lists/"+list+"/rows", `{"values":{"`+name+`":"banana","`+note+`":"ripe"}}`)
	id("/api/lists/"+list+"/rows", `{"values":{"`+name+`":"apple"}}`)
	clean(t, "a list", b.open(base+"/o/"+list))
	b.ready("Inventory")
	cells := `[...document.querySelectorAll('[data-list] tbody tr[data-row] td[data-field]')].map(n => n.textContent).join('|')`
	shows := func(what, want string) {
		t.Helper()
		if !b.waitFor(cells + ` === ` + strconv.Quote(want)) {
			t.Fatalf("%s: the cells are %q, want %q", what, b.eval(cells), want)
		}
		b.settled()
	}
	press := func(selector string) {
		t.Helper()
		if !b.waitFor(`document.querySelector(` + strconv.Quote(selector) + `) !== null`) {
			t.Fatalf("%s is not there: %s", selector, b.eval(`document.querySelector('[data-list]').textContent`))
		}
		b.pressOn(selector)
	}
	toggle := `[data-list] [data-name="toggleTrash"]`
	shows("two rows", "banana|ripe|apple|")
	if b.exists(toggle) {
		t.Error("a trash is offered while there is nothing in it")
	}

	// A row and a field go into it.
	del := `[data-list] tr[data-row="` + row + `"] [data-name="deleteRow"]`
	press(del)
	press(del)
	shows("a row deleted", "apple|")
	field := `[data-list] [data-head="` + note + `"] [data-name="deleteField"]`
	press(field)
	press(field)
	shows("a field deleted", "apple")
	if !b.waitFor(`document.querySelector('` + toggle + `')?.textContent === 'Trash (2)'`) {
		t.Fatal("the trash counts what is in it: " + b.eval(`document.querySelector('[data-list]').textContent`))
	}
	press(toggle)
	if !b.waitFor(`document.querySelectorAll('[data-list-trash] [data-trashed]').length === 2`) {
		t.Fatal("the trash shows the row and the field: " + b.eval(`document.querySelector('[data-list]').textContent`))
	}
	b.settled()
	b.shot("list-trash")

	// The field comes back first, then the row with its value of the field.
	press(`[data-list-trash] [data-trashed="` + note + `"] [data-name="restoreField"]`)
	shows("the field restored", "apple|")
	press(`[data-list-trash] [data-trashed="` + row + `"] [data-name="restoreRow"]`)
	shows("the row restored", "banana|ripe|apple|")

	// Emptying asks first.
	press(del)
	press(del)
	shows("deleted again", "apple|")
	empty := `[data-list-trash] [data-name="emptyTrash"]`
	press(empty)
	if !b.waitFor(`document.querySelector('` + empty + `')?.textContent === 'Really delete for good?'`) {
		t.Fatal("emptying asks first")
	}
	press(empty)
	if !b.waitFor(`document.querySelector('[data-list-trash]')?.textContent.includes('The trash is empty.')`) {
		t.Fatal("the trash is emptied: " + b.eval(`document.querySelector('[data-list]').textContent`))
	}
	b.settled()

	// Who only reads is offered no trash.
	press(`[data-list] tr[data-row] [data-name="deleteRow"]`)
	press(`[data-list] tr[data-row] [data-name="deleteRow"]`)
	if !b.waitFor(`document.querySelectorAll('[data-list] tbody tr[data-row]').length === 0`) {
		t.Fatal("the other row deleted")
	}
	listCall(t, b, http.MethodPut, "/api/objects/"+team+"/grants", `{"kind":"tenant","role":"read"}`)
	b.signInAs("bob", "Bob")
	clean(t, "a reader", b.open(base+"/o/"+list))
	b.ready("Inventory")
	if !b.waitFor(`document.querySelector('[data-list] [data-list-count]') !== null`) {
		t.Fatal("the reader sees the list")
	}
	if b.exists(toggle) {
		t.Error("a reader is offered the trash")
	}
}

// What an agent deleted from a list says so in its trash (T-185): the bar counts it, each row shows "Deleted by AI, not
// checked" with Checked and Take back; Checked leaves it in the trash with no hint, Take back brings it back.
func TestAnAgentsDeletionInTheTrashOfAList(t *testing.T) {
	database, err := db.Open(context.Background(), pgtest.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(database.Close)
	policy, err := module.ParsePolicy("documents,files,lists")
	if err != nil {
		t.Fatal(err)
	}
	b, base := setupWith(t, web.Options{DB: database, Modules: policy}, nil)
	clean(t, "workspace", b.open(base+"/o/plan"))
	b.ready("Network plan")
	team := makeTeam(b)
	id := func(path, body string) string {
		t.Helper()
		listCall(t, b, http.MethodPost, path, body)
		return b.eval(`JSON.parse(window.got).id`)
	}
	list := id("/api/objects", `{"kind":"list","title":"Inventory","parent":"`+team+`"}`)
	name := id("/api/lists/"+list+"/fields", `{"name":"Name","type":"text"}`)
	banana := id("/api/lists/"+list+"/rows", `{"values":{"`+name+`":"banana"}}`)
	cherry := id("/api/lists/"+list+"/rows", `{"values":{"`+name+`":"cherry"}}`)
	id("/api/lists/"+list+"/rows", `{"values":{"`+name+`":"apple"}}`)
	b.asAgent()
	listCall(t, b, http.MethodDelete, "/api/lists/"+list+"/rows/"+banana, "")
	listCall(t, b, http.MethodDelete, "/api/lists/"+list+"/rows/"+cherry, "")
	b.signIn(true)
	clean(t, "a list", b.open(base+"/o/"+list))
	b.ready("Inventory")
	press := func(selector string) {
		t.Helper()
		if !b.waitFor(`document.querySelector(` + strconv.Quote(selector) + `) !== null`) {
			t.Fatalf("%s is not there: %s", selector, b.eval(`document.querySelector('[data-list]').textContent`))
		}
		b.pressOn(selector)
	}
	if !b.waitFor(listRows+` === "apple"`) || !b.waitFor(`document.querySelector('[data-list-trash-ai]')?.textContent.includes('2 deleted by AI, not checked')`) {
		t.Fatalf("the grid counts what agents deleted: %s", b.eval(`document.querySelector('[data-list]')?.textContent.slice(0, 300)`))
	}
	press(`[data-list] [data-name="toggleTrash"]`)
	line := func(row string) string { return `[data-list-trash] [data-trashed="` + row + `"]` }
	if !b.waitFor(`document.querySelectorAll('[data-list-trash] [data-trashed-ai]').length === 2`) {
		t.Fatal("each deletion of the agent says so: " + b.eval(`document.querySelector('[data-list-trash]')?.textContent || ''`))
	}
	if got := b.eval(`document.querySelector('` + line(banana) + `').textContent`); !strings.Contains(got, "Deleted by AI, not checked") ||
		!strings.Contains(got, "Checked") || !strings.Contains(got, "Take back") {
		t.Errorf("the line of a deletion by AI: %q", got)
	}
	b.settled()
	b.shot("list-trash-ai")
	press(line(banana) + ` [data-name="checkTrashRow"]`)
	if !b.waitFor(`!document.querySelector('` + line(banana) + ` [data-trashed-ai]') && !!document.querySelector('` + line(banana) + `')`) {
		t.Errorf("checked, it stays in the trash with no hint: %s", b.eval(`document.querySelector('[data-list-trash]').textContent`))
	}
	press(line(cherry) + ` [data-name="restoreRow"]`)
	// The rows of the grid, not the lines of the trash below it.
	grid := `[...document.querySelectorAll('[data-list] tbody tr[data-row]')].map(tr => tr.querySelector('td[data-field]').textContent).sort().join(';')`
	if !b.waitFor(grid + ` === "apple;cherry"`) {
		t.Errorf("taken back, the row is there again: %s", b.eval(grid))
	}
	if !b.waitFor(`!document.querySelector('[data-list-trash-ai]')`) {
		t.Errorf("nothing of AI is left to check: %s", b.eval(`document.querySelector('[data-list]').textContent`))
	}
}

// One list in two columns keeps its own filters and order in each (T-142): a filter typed in one leaves the other as
// it was, through the draws that follow, and a change in one shows in both.
func TestOneListInTwoColumns(t *testing.T) {
	database, err := db.Open(context.Background(), pgtest.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(database.Close)
	policy, err := module.ParsePolicy("documents,files,lists")
	if err != nil {
		t.Fatal(err)
	}
	b, base := setupWith(t, web.Options{DB: database, Modules: policy}, nil)
	clean(t, "workspace", b.open(base+"/o/plan"))
	b.ready("Network plan")
	team := makeTeam(b)
	id := func(path, body string) string {
		t.Helper()
		listCall(t, b, http.MethodPost, path, body)
		return b.eval(`JSON.parse(window.got).id`)
	}
	list := id("/api/objects", `{"kind":"list","title":"Inventory","parent":"`+team+`"}`)
	name := id("/api/lists/"+list+"/fields", `{"name":"Name","type":"text"}`)
	for _, fruit := range []string{"banana", "apple", "cherry"} {
		id("/api/lists/"+list+"/rows", `{"values":{"`+name+`":"`+fruit+`"}}`)
	}
	clean(t, "a list", b.open(base+"/o/"+list))
	b.ready("Inventory")
	rows := func(win string) string {
		return `[...document.querySelectorAll('[data-win="` + win + `"] [data-list] tbody tr')].map(tr => tr.querySelector('td[data-field]').textContent).join(';')`
	}
	shows := func(what, win, want string) {
		t.Helper()
		if !b.waitFor(rows(win) + ` === ` + strconv.Quote(want)) {
			t.Fatalf("%s: window %s shows %q, want %q", what, win, b.eval(rows(win)), want)
		}
	}
	shows("one column", "0", "banana;apple;cherry")
	b.pressOn(`[data-win="0"] [data-act="split"]`)
	shows("the second column", "1", "banana;apple;cherry")

	filter := func(win string) string { return `[data-win="` + win + `"] [data-list] [data-filter="` + name + `"]` }
	b.typeInto(filter("0"), "an")
	b.press("Enter", "Enter", 13, 0)
	shows("filtered in the first", "0", "banana")
	shows("the second keeps every row", "1", "banana;apple;cherry")
	if got := b.eval(`document.querySelector('` + filter("1") + `').value`); got != "" {
		t.Errorf("the input of the second column holds %q", got)
	}
	b.pressOn(`[data-win="1"] [data-list] thead [data-name="sort"]`)
	shows("sorted in the second", "1", "apple;banana;cherry")
	shows("the first keeps its filter and order", "0", "banana")
	if got := b.eval(`document.querySelector('` + filter("0") + `').value`); got != "an" {
		t.Errorf("the input of the first column after a draw: %q", got)
	}

	// A row added in the second shows in both, each by its own filter and order.
	b.pressOn(`[data-win="1"] [data-list] [data-name="addRow"]`)
	b.typeInto(`#udlists [data-value-of="`+name+`"]`, "mango")
	b.pressOn(`#udlists [type="submit"]`)
	if !b.waitFor(`!document.getElementById('udlists')?.open`) {
		t.Fatal("the form stays")
	}
	shows("added, in the second", "1", "apple;banana;cherry;mango")
	shows("added, in the first", "0", "banana;mango")
	b.pressOn(`[data-win="0"] [data-list] [data-name="clear"]`)
	shows("cleared in the first", "0", "banana;apple;cherry;mango")
	shows("the second keeps its order", "1", "apple;banana;cherry;mango")
}
