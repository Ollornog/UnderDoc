//go:build browser

// SPDX-License-Identifier: MIT

package browsertest

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Ollornog/UnderDoc/internal/ai/aitest"
	"github.com/Ollornog/UnderDoc/internal/connector"
	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/db/pgtest"
	"github.com/Ollornog/UnderDoc/internal/files"
	"github.com/Ollornog/UnderDoc/internal/folder"
	"github.com/Ollornog/UnderDoc/internal/library"
	"github.com/Ollornog/UnderDoc/internal/module"
	"github.com/Ollornog/UnderDoc/internal/search"
	"github.com/Ollornog/UnderDoc/internal/search/meili"
	"github.com/Ollornog/UnderDoc/internal/search/searchtest"
	"github.com/Ollornog/UnderDoc/internal/store"
	"github.com/Ollornog/UnderDoc/internal/tenant"
	"github.com/Ollornog/UnderDoc/internal/vault"
	"github.com/Ollornog/UnderDoc/internal/web"
)

// A source of an AI answer that is an attachment (T-139, T-164, docs/ai.md), against a real search service and the text
// the server takes out of the attachment: a click opens the page at the block that shows it.

func TestAClickOnAnAttachmentSourceOpensItsBlock(t *testing.T) {
	model := aitest.New(t)
	targets, err := connector.ParseTargets(strings.TrimSuffix(strings.TrimPrefix(model.URL(), "http://"), "/v1"))
	if err != nil {
		t.Fatal(err)
	}
	connector.SetTargets(targets)
	t.Cleanup(func() { connector.SetTargets(connector.Targets{}) })
	model.Reply = func(aitest.Request) (int, string) { return http.StatusOK, "The north gate reports it [1]." }

	ctx, cancel := context.WithCancel(tenant.With(context.Background(), tenant.Main))
	t.Cleanup(cancel)
	database, err := db.Open(ctx, pgtest.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(database.Close)
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		t.Fatal(err)
	}
	keys, err := vault.New(base64.StdEncoding.EncodeToString(raw))
	if err != nil {
		t.Fatal(err)
	}
	policy, err := module.ParsePolicy("documents,files,ai")
	if err != nil {
		t.Fatal(err)
	}
	content, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	engine := meili.New(searchtest.URL(t, searchtest.EnvMeilisearch), "", searchtest.Prefix())
	t.Cleanup(func() { _ = engine.Drop(context.Background(), tenant.Main) })
	log := slog.New(slog.DiscardHandler)
	pages := library.NewStore(folder.New(t.TempDir()), log)
	if err := pages.Refresh(); err != nil {
		t.Fatal(err)
	}
	indexer := search.NewIndexer(engine, database, tenant.Main, log, database.SearchSource())
	indexer.Poll = 50 * time.Millisecond
	go indexer.Run(ctx)
	b, base := setupWith(t, web.Options{DevUI: true, DB: database, Vault: keys, Modules: policy, Store: content,
		Search: search.NewService(engine, web.TitleFallback(database, pages), tenant.Main, log), GateClient: gateWithRole(t, "ops")}, nil)
	b.open(base + "/")
	b.ready("")

	// A page long enough that the block of its attachment is below the fold.
	page := aiPage(b, model)
	const scan = "%PDF-1.7 a scan of the minutes"
	got := b.await(`(async () => {
		const post = async (u, body) => { const r = await fetch(u, {method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify(body)}); return r.json(); };
		const bytes = ` + quote(scan) + `;
		const up = await post('/api/uploads', {page: '` + page + `', name: 'protokoll.pdf', size: bytes.length});
		await fetch('/api/uploads/' + up.id, {method: 'PATCH', headers: {'Upload-Offset': '0'}, body: bytes});
		const done = await (await fetch('/api/uploads/' + up.id + '/finish', {method: 'POST'})).json();
		const made = await post('/api/pages/` + page + `/blocks', {after: '', md: '[protokoll](/api/pages/` + page + `/attachments/' + done.attachment + ')'});
		// A block added after nothing goes to the top, so these push the block of the attachment below the fold.
		const filler = 'A paragraph that only takes room, so the page has to scroll. '.repeat(30);
		for (const md of [filler, filler, filler]) await post('/api/pages/` + page + `/blocks', {after: '', md});
		const doc = await (await fetch('/api/doc/` + page + `')).json();
		const block = [...doc.blocks].reverse().find(x => (x.md || '').includes('/attachments/'));
		return done.attachment + ',' + (block ? block.id : JSON.stringify(doc).slice(0, 300) + JSON.stringify(made));
	})()`)
	attachment, block, ok := strings.Cut(got, ",")
	if !ok || attachment == "" || strings.ContainsAny(block, " {") {
		t.Fatalf("attaching: %s", got)
	}
	sum := sha256.Sum256([]byte(scan))
	job := db.TextJob{Blob: hex.EncodeToString(sum[:]), Way: files.TextServer, ContentType: "application/pdf"}
	if err := database.FinishTextJob(ctx, job, files.TextServer, "Deckblatt\fSchranke Nord meldet Zebrafink-3301.", nil); err != nil {
		t.Fatal(err)
	}
	b.indexed("Zebrafink-3301")

	below := `(() => { const x = document.querySelector('article.typeset [data-block="` + block + `"]');
		return !!x && x.getBoundingClientRect().top >= innerHeight; })()`
	b.open(base + "/o/" + page)
	b.ready("Pump manual")
	if !b.waitFor(below) {
		t.Fatal("the block of the attachment is in view without a jump, so the test would show nothing")
	}
	b.open(base + "/")
	b.ready("")
	b.searchFor("Zebrafink")
	if !b.waitFor(`!!document.querySelector('[data-ai-answer] [data-ai-ask]')`) {
		t.Fatalf("no button to ask: %s", b.eval(`document.getElementById('sres')?.innerText || 'none'`))
	}
	b.clickOn(`[data-ai-answer] [data-ai-ask]`, 1)
	if !b.waitFor(`!!document.querySelector('[data-ai-sources] button')`) {
		t.Fatalf("no sources: %s", b.eval(aiText))
	}
	const title = "[1] Pump manual › protokoll.pdf · cited"
	if got := b.eval(`[...document.querySelectorAll('[data-ai-sources] button')].map(x => x.textContent).join('|')`); got != title {
		t.Fatalf("the sources: %q", got)
	}
	b.clickOn(probe(b, `[data-ai-sources] button`, title), 1)
	shown := `(() => { const x = document.querySelector('article.typeset [data-block="` + block + `"]'); if (!x) return false;
		const r = x.getBoundingClientRect(); return location.pathname === '/o/` + page + `' && r.top >= 0 && r.top < innerHeight; })()`
	if !b.waitFor(shown) {
		t.Fatalf("the source does not open the page at the block of the attachment: %s %s", b.eval(`location.pathname`),
			b.eval(`JSON.stringify([...document.querySelectorAll('article.typeset [data-block]')].map(x => x.dataset.block + ':' + Math.round(x.getBoundingClientRect().top)))`))
	}
}
