//go:build browser

// SPDX-License-Identifier: MIT

package browsertest

import (
	"context"
	"net/http"
	"testing"
	"testing/fstest"

	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/db/pgtest"
	"github.com/Ollornog/UnderDoc/internal/module"
	"github.com/Ollornog/UnderDoc/internal/tenant"
	"github.com/Ollornog/UnderDoc/internal/web"
)

// cardScript is the script of the test module: a view Cards whose one section lists the cards through the module's
// route, the window of a card, and a section in the gear. It reaches the shell only through the register.
const cardScript = `(function(){
  let nodes = null, asked = false;
  const load = H => { if (asked) return; asked = true;
    H.api('/api/cards').then(r => r.json()).then(x => { nodes = x; H.render(); }); };
  UDModules.register({
    id: 'cards',
    sections: () => [{id: 'all', name: 'All cards', icon: 'list'}],
    list: (view, sec, H) => { load(H); return (nodes || []).map(node => ({node})); },
    resources: (group, H) => { load(H); return (nodes || []).map(node => ({node})); },
    body: (d, H) => '<p data-card-body>Card: ' + d.n + '</p>',
    facts: (d, H) => d.t === 'card' ? '<h3 data-card-facts>Card facts</h3>' : '',
  });
})();
`

// hookScript is the script of the test module with the hooks after the draw: mounted wires the body of a card, badge
// counts at its view, and a part that registers as the core brings a view of its own whose entry opens the card.
const hookScript = `(function(){
  let nodes = null, asked = false;
  const load = H => { if (asked) return; asked = true;
    H.api('/api/cards').then(r => r.json()).then(x => { nodes = x; H.render(); }); };
  UDModules.register({
    id: 'cards',
    sections: () => [{id: 'all', name: 'All cards', icon: 'list'}],
    list: (view, sec, H) => { load(H); return (nodes || []).map(node => ({node})); },
    body: (d, H) => d.t === 'cardnote' ? '<p data-note-body>Note: ' + d.n + '</p>' : '<p data-card-body>Card: ' + d.n + '</p>',
    mounted: (el, d, H) => { window.mounts = (window.mounts || 0) + 1; const p = el.querySelector('[data-card-body]');
      if (p) { p.dataset.wired = d.n; p.addEventListener('click', () => { window.clicked = d.n; }); } },
    badge: () => window.cardBadge || 0,
    kinds: [{id: 'cardnote', name: 'Card note', icon: 'list'}],
    actions: {note: (arg, H) => H.open(H.addNode({id: 'cards:note/1', t: 'cardnote', n: 'A note'}))},
  });
  UDModules.register({
    id: 'corething', core: true, views: [{id: 'corev', name: 'Core view', icon: 'list'}],
    sections: () => [{id: 's', name: 'Core section'}],
    list: () => [{act: 'go', name: 'Go to the card'}],
    badge: () => 2,
    actions: {go: (arg, H) => H.open(window.card)},
  });
})();
`

func cardsModule() web.Plugin {
	return cardsModuleWith(cardScript)
}

func cardsModuleWith(script string) web.Plugin {
	return web.Plugin{
		Module: module.Module{ID: "cards", Name: "Cards", Description: "Cards, for tests.", On: true,
			Kinds: []module.Kind{{ID: "card", Name: "Card", Icon: "page"}}, Views: []module.View{{ID: "cards", Name: "Cards", Icon: "list"}},
			Facts: []string{"card-facts"}},
		Routes: func(r web.Router, h web.Host) {
			r.HandleFunc("GET /api/cards", func(w http.ResponseWriter, req *http.Request) {
				list, err := h.Objects(req, "card")
				if h.Failed(w, err) {
					return
				}
				nodes := []any{}
				for _, o := range list {
					nodes = append(nodes, h.Node(req, o))
				}
				h.JSON(w, http.StatusOK, nodes)
			})
		},
		Assets: fstest.MapFS{web.ScriptName: {Data: []byte(script)}},
	}
}

// A module made for the test adds a kind and a view through the register alone (ADR-38): its view in nav1 lists its
// cards in nav3, a card opens in the window as the module draws it with its section in the gear, and New in a
// collection offers it. Switched off by the administrator, nothing of it shows and no script of it loads; switched on
// again, the card is back.
func TestAModuleOfItsOwnWithTheMouse(t *testing.T) {
	database, err := db.Open(context.Background(), pgtest.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(database.Close)
	p := cardsModule()
	policy, err := module.ParsePolicy("", p.Module)
	if err != nil {
		t.Fatal(err)
	}
	b, base := setupWith(t, web.Options{DB: database, Plugins: []web.Plugin{p}, Modules: policy, GateClient: gateWithRole(t, "ops")}, nil)
	clean(t, "workspace with a module", b.open(base+"/"))
	team := makeTeam(b)
	b.eval(`window.card = null; fetch('/api/objects', {method: 'POST', headers: {'Content-Type': 'application/json'},
		body: JSON.stringify({kind: 'card', title: 'Blue card', parent: '` + team + `'})}).then(r => r.json()).then(x => { window.card = x.id; })`)
	if !b.waitFor(`!!window.card`) {
		t.Fatal("a card")
	}
	card := b.eval(`window.card`)
	clean(t, "workspace with a card", b.open(base+"/"))
	if !b.waitFor(`!!document.querySelector('[aria-label=Nav1] [data-act="view"][data-id="cards"]')`) {
		t.Fatalf("nav1 has the view of the module: %s", b.eval(`document.querySelector('[aria-label=Nav1]')?.textContent`))
	}
	b.clickOn(`[aria-label=Nav1] [data-act="view"][data-id="cards"]`, 1)
	if !b.waitFor(`(document.querySelector('[aria-label=Nav2]')?.textContent || '').includes('All cards')`) {
		t.Fatalf("nav2 has its section: %s", b.eval(`document.querySelector('[aria-label=Nav2]')?.textContent`))
	}
	if !b.waitFor(`(document.querySelector('[aria-label=Nav3]')?.textContent || '').includes('Blue card')`) {
		t.Fatalf("nav3 lists the card: %s", b.eval(`document.querySelector('[aria-label=Nav3]')?.textContent`))
	}
	b.clickOn(`[aria-label=Nav3] button[data-act="open"][title="Blue card"]`, 1)
	if !b.waitFor(`(document.querySelector('[data-card-body]')?.textContent || '') === 'Card: Blue card'`) {
		t.Fatalf("the window shows the card as the module draws it: %s", b.eval(`document.querySelector('.workspace-main')?.textContent`))
	}
	b.clickOn(`[data-act="gear"]`, 1)
	if !b.waitFor(`!!document.querySelector('[data-card-facts]')`) {
		t.Error("the gear has the section of the module")
	}
	b.shot("module-card")
	// New in the collection offers the kind of the module, and the new card opens.
	b.eval(`openNew(SID['` + team + `'] || '` + team + `', document.querySelector('[aria-label=Nav3]')); render()`)
	if !b.waitFor(`!!document.querySelector('[data-act="addmod"][data-id="card"]')`) {
		t.Fatalf("New offers a card: %s", b.eval(`document.querySelector('[role=menu]')?.textContent`))
	}
	// Clicked where it is: the menu hangs where the opening button was, which this test did not press.
	b.eval(`document.querySelector('[data-act="addmod"][data-id="card"]').click()`)
	if !b.waitFor(`(document.querySelector('[data-card-body]')?.textContent || '') === 'Card: New card'`) {
		t.Fatalf("the new card opens: %s; toast: %s", b.eval(`document.querySelector('.workspace-main')?.textContent`), b.eval(`S.toast`))
	}

	if err := database.SetTenantModules(tenant.With(context.Background(), tenant.Main), []string{module.Documents}); err != nil {
		t.Fatal(err)
	}
	clean(t, "workspace without the module", b.open(base+"/"))
	if !b.waitFor(`!!document.querySelector('#root [aria-label=Nav1] > div')`) {
		t.Fatal("the workspace without the module")
	}
	if got := b.eval(`String(!!document.querySelector('[data-act="view"][data-id="cards"]') || !!document.querySelector('script[src*="/assets/m/cards/"]') || window.UDModules.views().some(v => v.module === 'cards'))`); got != "false" {
		t.Error("off, no view and no script of it")
	}
	if got := b.eval(`(document.querySelector('[aria-label=Nav3]')?.textContent || '').includes('Blue card')`); got != "false" {
		t.Error("off, the card shows nowhere")
	}
	if err := database.SetTenantModules(tenant.With(context.Background(), tenant.Main), []string{module.Documents, "cards"}); err != nil {
		t.Fatal(err)
	}
	clean(t, "the card by its address", b.open(base+"/o/"+card))
	if !b.waitFor(`(document.querySelector('[data-card-body]')?.textContent || '') === 'Card: Blue card'`) {
		t.Errorf("on again, the card is back at its address: %s", b.eval(`document.querySelector('#root')?.textContent.slice(0, 300)`))
	}
	if !b.waitFor(`!!document.querySelector('[data-act="view"][data-id="cards"]')`) {
		t.Error("on again, the view is back")
	}
}

// A module adds a group to Resources (M-14): it shows once it has an entry, its entry opens in the window, and with the
// module off it is gone while Resources still draws, also without Documents and so without values and snippets.
func TestAModuleAddsAGroupToResourcesWithTheMouse(t *testing.T) {
	database, err := db.Open(context.Background(), pgtest.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(database.Close)
	p := cardsModule()
	p.Module.Groups = []module.Group{{ID: "decks", Name: "Decks", Icon: "box"}}
	policy, err := module.ParsePolicy("", p.Module)
	if err != nil {
		t.Fatal(err)
	}
	b, base := setupWith(t, web.Options{DB: database, Plugins: []web.Plugin{p}, Modules: policy, GateClient: gateWithRole(t, "ops")}, nil)
	clean(t, "workspace with a module", b.open(base+"/"))
	resources := `[aria-label=Nav1] [data-act="view"][data-id="resources"]`
	nav2 := `[...document.querySelectorAll('[aria-label=Nav2] [data-act="sec"]')].map(x => x.textContent.trim()).join(', ')`
	nav3 := `(document.querySelector('[aria-label=Nav3]')?.textContent || '')`
	open := func(what string) {
		t.Helper()
		clean(t, what, b.open(base+"/"))
		if !b.waitFor(`!!document.querySelector('` + resources + `')`) {
			t.Fatalf("%s: no Resources in nav1", what)
		}
		b.clickOn(resources, 1)
	}
	open("no card yet")
	if !b.waitFor(nav3 + `.includes('Nothing') && ` + nav2 + ` === ''`) {
		t.Fatalf("a group without an entry does not show: %s | %s", b.eval(nav2), b.eval(nav3))
	}
	team := makeTeam(b)
	b.eval(`window.card = null; fetch('/api/objects', {method: 'POST', headers: {'Content-Type': 'application/json'},
		body: JSON.stringify({kind: 'card', title: 'Blue card', parent: '` + team + `'})}).then(r => r.json()).then(x => { window.card = x.id; })`)
	if !b.waitFor(`!!window.card`) {
		t.Fatal("a card")
	}
	open("a card")
	if !b.waitFor(nav2 + ` === 'Decks' && ` + nav3 + `.includes('Blue card')`) {
		t.Fatalf("the group and its entry: %s | %s", b.eval(nav2), b.eval(nav3))
	}
	b.shot("resources-module-group")
	b.clickOn(`[aria-label=Nav3] button[data-act="open"][title="Blue card"]`, 1)
	if !b.waitFor(`(document.querySelector('[data-card-body]')?.textContent || '') === 'Card: Blue card'`) {
		t.Fatalf("the entry opens: %s", b.eval(`document.querySelector('.workspace-main')?.textContent`))
	}

	main := tenant.With(context.Background(), tenant.Main)
	if err := database.SetTenantModules(main, []string{"cards"}); err != nil {
		t.Fatal(err)
	}
	// Without clean: the shell asks for the templates of Documents here too and gets a 404 for them.
	b.open(base + "/")
	if !b.waitFor(`!!document.querySelector('` + resources + `')`) {
		t.Fatal("without Documents: no Resources in nav1")
	}
	b.clickOn(resources, 1)
	if !b.waitFor(nav2 + ` === 'Decks'`) {
		t.Fatalf("the group stands without the core's: %s", b.eval(nav2))
	}
	if got := b.eval(`String(` + nav3 + `.includes('tower.height'))`); got != "false" {
		t.Error("nothing made up stands in nav3")
	}
	if err := database.SetTenantModules(main, []string{module.Documents}); err != nil {
		t.Fatal(err)
	}
	open("without the module")
	if !b.waitFor(nav3 + `.includes('Nothing') && ` + nav2 + ` === ''`) {
		t.Fatalf("off, no group: %s | %s", b.eval(nav2), b.eval(nav3))
	}
	if got := b.eval(`String(!!document.querySelector('script[src*="/assets/m/cards/"]'))`); got != "false" {
		t.Error("off, no script of it")
	}
}

// The hooks after the draw (ADR-38): mounted gets the body of each window of a kind of the module after every draw, the
// count of badge stands at its entry in nav1, and a part of the core that registers with core: true brings its own view,
// whose entry opens an object by its ID through H.open.
func TestModuleHooksAfterTheDraw(t *testing.T) {
	database, err := db.Open(context.Background(), pgtest.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(database.Close)
	p := cardsModuleWith(hookScript)
	policy, err := module.ParsePolicy("", p.Module)
	if err != nil {
		t.Fatal(err)
	}
	b, base := setupWith(t, web.Options{DB: database, Plugins: []web.Plugin{p}, Modules: policy, GateClient: gateWithRole(t, "ops")}, nil)
	clean(t, "workspace with a module", b.open(base+"/"))
	team := makeTeam(b)
	b.eval(`window.card = null; fetch('/api/objects', {method: 'POST', headers: {'Content-Type': 'application/json'},
		body: JSON.stringify({kind: 'card', title: 'Blue card', parent: '` + team + `'})}).then(r => r.json()).then(x => { window.card = x.id; })`)
	if !b.waitFor(`!!window.card`) {
		t.Fatal("a card")
	}
	card := b.eval(`window.card`)
	clean(t, "workspace with a card", b.open(base+"/"))
	b.eval(`window.card = '` + card + `'`)
	core := `[aria-label=Nav1] [data-act="view"][data-id="corev"]`
	if !b.waitFor(`document.querySelector('` + core + ` [data-count]')?.textContent === '2'`) {
		t.Fatalf("the view of the core with its count: %s", b.eval(`document.querySelector('[aria-label=Nav1]')?.innerHTML`))
	}
	cards := `[aria-label=Nav1] [data-act="view"][data-id="cards"]`
	if got := b.eval(`String(!!document.querySelector('` + cards + ` [data-count]'))`); got != "false" {
		t.Error("no count, no badge")
	}
	b.eval(`window.cardBadge = 5; render(); 1`)
	if !b.waitFor(`document.querySelector('` + cards + ` [data-count]')?.textContent === '5'`) {
		t.Error("the count of the module after a draw")
	}
	// The entry of the view of the core opens the card by its ID.
	b.clickOn(core, 1)
	if !b.waitFor(`(document.querySelector('[aria-label=Nav3]')?.textContent || '').includes('Go to the card')`) {
		t.Fatalf("nav3 of the view of the core: %s", b.eval(`document.querySelector('[aria-label=Nav3]')?.textContent`))
	}
	b.eval(`window.stayed = true; 1`)
	b.clickOn(probe(b, `[aria-label=Nav3] button[data-act="modact"]`, "Go to the card"), 1)
	if !b.waitFor(`document.querySelector('[data-card-body]')?.dataset.wired === 'Blue card'`) {
		t.Fatalf("the card opens and its body is wired: %s", b.eval(`document.querySelector('.workspace-main')?.innerHTML`))
	}
	if got := b.eval(`String(window.stayed === true)`); got != "true" {
		t.Error("a card the workspace holds opens in place, without loading the page anew")
	}
	b.eval(`window.mounts = 0; render(); 1`)
	if !b.waitFor(`window.mounts > 0 && document.querySelector('[data-card-body]')?.dataset.wired === 'Blue card'`) {
		t.Error("mounted runs again after the next draw")
	}
	b.clickOn(`[data-card-body]`, 1)
	if !b.waitFor(`window.clicked === 'Blue card'`) {
		t.Error("what mounted wired answers the mouse")
	}
	// A kind of the script itself is no object: it opens in a tab as its module draws it, and New does not offer it.
	b.eval(`UDModules.act('cards', 'note'); 1`)
	if !b.waitFor(`(document.querySelector('[data-note-body]')?.textContent || '') === 'Note: A note'`) {
		t.Errorf("the entry of the module opens: %s", b.eval(`document.querySelector('.workspace-main')?.innerHTML`))
	}
	b.eval(`openNew(SID['` + team + `'] || '` + team + `', document.querySelector('[aria-label=Nav3]')); render()`)
	if !b.waitFor(`!!document.querySelector('[data-act="addmod"][data-id="card"]')`) {
		t.Fatalf("New offers a card: %s", b.eval(`document.querySelector('[role=menu]')?.textContent`))
	}
	if got := b.eval(`String(!!document.querySelector('[data-act="addmod"][data-id="cardnote"]'))`); got != "false" {
		t.Error("New offers what is no object")
	}
	if _, errors := b.drain(); len(errors) != 0 {
		t.Errorf("the page: %v", errors)
	}
}
