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
    body: (d, H) => '<p data-card-body>Card: ' + d.n + '</p>',
    facts: (d, H) => d.t === 'card' ? '<h3 data-card-facts>Card facts</h3>' : '',
  });
})();
`

func cardsModule() web.Plugin {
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
		Assets: fstest.MapFS{web.ScriptName: {Data: []byte(cardScript)}},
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
	if got := b.eval(`String(!!document.querySelector('[data-act="view"][data-id="cards"]') || !!document.querySelector('script[src*="/assets/m/cards/"]') || !!window.UDModules.views().length)`); got != "false" {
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
