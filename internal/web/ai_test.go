// SPDX-License-Identifier: MIT

package web

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/ai"
	"github.com/Ollornog/UnderDoc/internal/ai/aitest"
	"github.com/Ollornog/UnderDoc/internal/connector"
	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/module"
	"github.com/Ollornog/UnderDoc/internal/search"
	"github.com/Ollornog/UnderDoc/internal/store"
	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// AI over the documents (T-112, T-113, ADR-39, docs/ai.md), against the test model, never a real API.

// staleEngine is an index that finds whatever it was told, for every query and every reader: an index as far behind
// the rights as it can be. Only the checks of UnderDoc keep a hit from the model.
type staleEngine struct {
	mu      sync.Mutex
	objects []string
	// byText, where set, finds per text of the query instead: what a text finds, or nothing.
	byText map[string][]string
	// docs, where set, are found instead of objects: records of any type, such as the text of an attachment of a page,
	// narrowed to the types a query asks for (T-139).
	docs []search.Doc
	// untyped, where set, is what a query without types finds instead of docs: two searches that rank differently.
	untyped []search.Doc
}

func (e *staleEngine) setDocs(docs ...search.Doc) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.docs = docs
}

func (e *staleEngine) set(ids ...string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.objects = ids
}

func (*staleEngine) Name() string                                                      { return "stale" }
func (*staleEngine) Prepare(context.Context, string) (bool, error)                     { return false, nil }
func (*staleEngine) Replace(context.Context, string, []search.Key, []search.Doc) error { return nil }
func (*staleEngine) Drop(context.Context, string) error                                { return nil }
func (*staleEngine) SetMark(context.Context, string, string) error                     { return nil }
func (*staleEngine) Mark(context.Context, string) (string, error)                      { return "", nil }

func (e *staleEngine) Search(_ context.Context, _ string, q search.Query) (search.Answer, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(q.Codes) > 0 {
		return search.Answer{}, nil
	}
	var found []search.Found
	if e.docs != nil {
		docs := e.docs
		if len(q.Filters.Types) == 0 && e.untyped != nil {
			docs = e.untyped
		}
		for _, d := range docs {
			if len(q.Filters.Types) == 0 || slices.Contains(q.Filters.Types, d.Type) {
				found = append(found, search.Found{Doc: d})
			}
		}
		return search.Answer{Found: found, Total: len(found)}, nil
	}
	ids := e.objects
	if e.byText != nil {
		ids = e.byText[q.Text]
	}
	for _, id := range ids {
		found = append(found, search.Found{Doc: search.Doc{Object: id, Type: "page", Title: "hit"}})
	}
	return search.Answer{Found: found, Total: len(found)}, nil
}

type aiSite struct {
	*site
	db     *db.DB
	model  *aitest.Server
	engine *staleEngine
}

// withAI is a site with a database, the vault, the modules named, the stale index and the test model, which the
// allowlist of the operator lets the gateway reach for this test only.
func withAI(t *testing.T, modules string) *aiSite {
	t.Helper()
	return withAIStore(t, modules, nil)
}

// withAIStore is withAI with the content store of files given, nil for none.
func withAIStore(t *testing.T, modules string, content *store.Store) *aiSite {
	t.Helper()
	return withAIEngine(t, modules, content, nil)
}

// withAIEngine is withAIStore with a search engine of its own, nil for the stale index.
func withAIEngine(t *testing.T, modules string, content *store.Store, engine search.Engine) *aiSite {
	t.Helper()
	s := &aiSite{model: aitest.New(t), engine: &staleEngine{}}
	if engine == nil {
		engine = s.engine
	}
	at, err := url.Parse(s.model.URL())
	if err != nil {
		t.Fatal(err)
	}
	targets, err := connector.ParseTargets(at.Host)
	if err != nil {
		t.Fatal(err)
	}
	connector.SetTargets(targets)
	t.Cleanup(func() { connector.SetTargets(connector.Targets{}) })
	policy, err := module.ParsePolicy(modules)
	if err != nil {
		t.Fatal(err)
	}
	s.site, s.db = dbSite(t, Options{Modules: policy})
	options := Options{DB: s.db, Vault: testVault(t), Modules: policy, Store: content}
	options.Search = search.NewService(engine, TitleFallback(s.db, s.store), tenant.Main, slog.New(slog.DiscardHandler))
	handler, err := New(s.store, slog.New(slog.DiscardHandler), options)
	if err != nil {
		t.Fatal(err)
	}
	s.http = handler
	s.send(http.MethodGet, "/api/state", "", plain)
	s.send(http.MethodGet, "/api/state", "", carlOf)
	return s
}

// setUp sets the test model up as anna, an administrator in the browser, with a key and the limits given.
func (s *aiSite) setUp(perPerson string) {
	s.t.Helper()
	c := newClientWith(s.t, s.site, gateHeaders)
	r := c.form("/admin/ai", url.Values{"url": {s.model.URL()}, "model": {"test-model"}, "key": {"sk-hunter2key"}, "timeout_s": {"10"},
		"max_tokens": {"400"}, "per_person_hour": {perPerson}, "per_tenant_day": {"1000"}})
	if r.Code != http.StatusOK || !strings.Contains(r.Body.String(), "Saved.") {
		s.t.Fatalf("setting the model up: %d %s", r.Code, r.Body.String())
	}
}

func (s *aiSite) ask(question string, headers map[string]string) (int, apiAIAnswer, string) {
	s.t.Helper()
	body, _ := json.Marshal(map[string]string{"question": question})
	r := s.send(http.MethodPost, "/api/ai/answer", string(body), merged2(sameSite, headers))
	var out apiAIAnswer
	_ = json.Unmarshal(r.Body.Bytes(), &out)
	return r.Code, out, r.Body.String()
}

// Off, the module has no route; on without a model, the browser learns there is none, a question is refused, and in
// either case nothing reaches any model.
func TestAIOffOrWithoutAModelSendsNothing(t *testing.T) {
	// Off for the tenant, or not allowed by the operator at all: every address answers 404, under every method.
	sent := 0
	for _, modules := range []string{"documents,ai:off", "documents"} {
		off := withAI(t, modules)
		for _, target := range []string{"/api/ai", "/admin/ai"} {
			if got := off.get(target).Code; got != http.StatusNotFound {
				t.Errorf("%s: GET %s = %d", modules, target, got)
			}
		}
		if got := newClientWith(t, off.site, gateHeaders).form("/admin/ai", url.Values{"url": {off.model.URL()}}).Code; got != http.StatusNotFound {
			t.Errorf("%s: POST /admin/ai = %d", modules, got)
		}
		if code, _, _ := off.ask("What?", nil); code != http.StatusNotFound {
			t.Errorf("%s: a question = %d", modules, code)
		}
		if r := off.send(http.MethodPost, "/api/ai/suggest", `{"q":"pump"}`, sameSite); r.Code != http.StatusNotFound {
			t.Errorf("%s: a suggestion = %d", modules, r.Code)
		}
		sent += len(off.model.Requests())
	}
	on := withAI(t, "documents,ai")
	if got := decode[map[string]any](t, on.get("/api/ai")); got["ready"] != false || got["setup"] != nil {
		t.Errorf("without a model: %v", got)
	}
	if code, _, _ := on.ask("What?", nil); code != http.StatusConflict {
		t.Errorf("a question without a model = %d", code)
	}
	if n := sent + len(on.model.Requests()); n != 0 {
		t.Errorf("%d requests reached a model", n)
	}
}

// Only an administrator, as a person in the browser, sets the model up, at an address the operator allows; the key goes
// in and never comes out, not in an answer and not in the log.
func TestOnlyAdministratorsSetTheModelUp(t *testing.T) {
	s := withAI(t, "documents,ai")
	values := url.Values{"url": {s.model.URL()}, "model": {"test-model"}, "key": {"sk-hunter2key"}, "timeout_s": {"10"},
		"max_tokens": {"400"}, "per_person_hour": {"5"}, "per_tenant_day": {"100"}}
	for name, headers := range map[string]map[string]string{"bob": plain, "anna's agent": merged2(gateHeaders, asAgentOf)} {
		if r := newClientWith(t, s.site, headers).form("/admin/ai", values); r.Code != http.StatusNotFound {
			t.Errorf("%s sets the model up: %d", name, r.Code)
		}
	}
	anna := newClientWith(t, s.site, gateHeaders)
	elsewhere := url.Values{}
	for k, v := range values {
		elsewhere[k] = v
	}
	elsewhere.Set("url", "https://192.0.2.1/v1")
	if r := anna.form("/admin/ai", elsewhere); r.Code != http.StatusBadRequest || !strings.Contains(r.Body.String(), "UNDERDOC_SOURCE_TARGETS") {
		t.Errorf("a model the operator does not allow: %d", r.Code)
	}
	if got := decode[map[string]any](t, s.get("/api/ai")); got["ready"] != false {
		t.Errorf("a refused model is set up: %v", got)
	}
	s.setUp("5")
	if page := anna.get("/admin/ai").Body.String(); strings.Contains(page, "hunter2") || !strings.Contains(page, "set; leave empty to keep it") {
		t.Errorf("the page of the administrators shows the key, or not that it is set")
	}
	state := s.get("/api/ai")
	if strings.Contains(state.Body.String(), "hunter2") {
		t.Errorf("the key comes out: %s", state.Body.String())
	}
	if got := decode[map[string]any](t, state); got["ready"] != true || got["setup"].(map[string]any)["key"] != true {
		t.Errorf("anna sees the setup: %v", got)
	}
	if got := decode[map[string]any](t, s.getWith("/api/ai", plain)); got["ready"] != true || got["setup"] != nil {
		t.Errorf("bob sees that there is a model, not its setup: %v", got)
	}
	if code, _, _ := s.ask("What?", nil); code != http.StatusOK {
		t.Errorf("anna asks: %d", code)
	}
	if got := s.model.Requests(); len(got) != 0 {
		// Nothing was found, so nothing was sent.
		t.Errorf("a question nothing answers reached the model: %d", len(got))
	}
	log := s.get("/api/log").Body.String()
	if strings.Contains(log, "hunter2") || !strings.Contains(log, "ai: model test-model at "+s.model.URL()+", key set") {
		t.Errorf("the log of the setup: %s", log)
	}
	if r := anna.form("/admin/ai", url.Values{"action": {"remove"}}); r.Code != http.StatusOK {
		t.Errorf("removing the model: %d", r.Code)
	}
	if got := decode[map[string]any](t, s.get("/api/ai")); got["ready"] != false {
		t.Errorf("removed, the model is still there: %v", got)
	}
	if (vaultCheck{s}).has(ai.KeyName) {
		t.Error("the key outlives its model")
	}
}

type vaultCheck struct{ s *aiSite }

func (v vaultCheck) has(name string) bool {
	_, err := v.s.db.SealedSecret(inMain(), name)
	return err == nil
}

// The model reads only what the asking person may read, and only what their agent may read too (ADR-39): a page denied
// to the person, a space with no agents, a page in the trash and an object of another tenant never reach it, not as
// text, not as a title, not as a source and not in a count, even from an index that finds them all. A password of a page
// never reaches it either, also not inside code.
func TestAnAnswerReadsOnlyWhatThePersonAndTheirAgentMayRead(t *testing.T) {
	s := withAI(t, "documents,ai")
	s.setUp("100")
	team := s.sharedCollection(`{"title":"Team"}`, sameSite)
	open := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Pump manual","parent":"`+team.ID+`"}`, sameSite))
	addBlocks(t, s.site, open.ID, "# Pump\n\nThe pump is red, markeropen.", "```yaml\npassword: hunter2code\n```", "Router password: hunter2prose")
	hidden := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Salaries titlehidden","parent":"`+team.ID+`"}`, sameSite))
	addBlocks(t, s.site, hidden.ID, "Anna 100, markerhidden.")
	if got := s.send(http.MethodPut, "/api/objects/"+hidden.ID+"/grants", `{"kind":"person","who":"1002","actions":{"read":"deny"}}`, sameSite); got.Code != http.StatusNoContent {
		t.Fatalf("deny for bob: %d", got.Code)
	}
	vaultRoom := s.sharedCollection(`{"title":"Vault room"}`, sameSite)
	if got := s.send(http.MethodPut, "/api/objects/"+vaultRoom.ID+"/grants", `{"kind":"agents","actions":{"read":"deny"}}`, sameSite); got.Code != http.StatusNoContent {
		t.Fatalf("no agents: %d", got.Code)
	}
	closed := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Codes titlenoagents","parent":"`+vaultRoom.ID+`"}`, sameSite))
	addBlocks(t, s.site, closed.ID, "The door code, markernoagents.")
	trashed := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Old titletrashed","parent":"`+team.ID+`"}`, sameSite))
	addBlocks(t, s.site, trashed.ID, "Gone, markertrashed.")
	if got := s.send(http.MethodDelete, "/api/objects/"+trashed.ID, "", sameSite).Code; got >= 300 {
		t.Fatalf("to the trash: %d", got)
	}
	foreign := foreignPage(t, s.db)

	everything := []string{hidden.ID, closed.ID, trashed.ID, foreign, open.ID}
	never := []string{"markerhidden", "titlehidden", "markernoagents", "titlenoagents", "markertrashed", "titletrashed", "markerforeign", "titleforeign", "hunter2"}
	s.engine.set(everything...)
	for name, headers := range map[string]map[string]string{"bob": plain, "anna": nil, "anna's agent": asAgentOf, "carl": carlOf} {
		before := len(s.model.Requests())
		code, answer, raw := s.ask("What colour is the pump?", headers)
		if code != http.StatusOK || answer.Answer != "Answer [1]." {
			t.Errorf("%s: %d %s", name, code, raw)
		}
		sent := s.model.Requests()[before:]
		if len(sent) != 1 || !strings.Contains(sent[0].Body, "markeropen") {
			t.Fatalf("%s: the readable page reached the model: %+v", name, sent)
		}
		wantSources := []string{open.ID}
		if name == "anna" || name == "anna's agent" || name == "carl" {
			wantSources = []string{hidden.ID, open.ID}
		}
		var ids []string
		for _, src := range answer.Sources {
			ids = append(ids, src.ID)
		}
		if !slices.Equal(ids, wantSources) || !answer.Sources[0].Cited {
			t.Errorf("%s: the sources: %+v", name, answer.Sources)
		}
		for _, word := range never {
			if name != "bob" && (word == "markerhidden" || word == "titlehidden") {
				continue
			}
			if strings.Contains(sent[0].Body, word) || strings.Contains(raw, word) {
				t.Errorf("%s: %s reached the model or the answer", name, word)
			}
		}
	}
	if !strings.Contains(s.model.Requests()[0].Body, "[password removed]") || s.model.Requests()[0].Authorization != "Bearer sk-hunter2key" {
		t.Errorf("the passwords are taken out, the key goes along: %s", s.model.Requests()[0].Body)
	}
	// Nothing readable is the same answer as nothing found, without a number, and asks no model.
	before := len(s.model.Requests())
	s.engine.set(hidden.ID, closed.ID, trashed.ID, foreign)
	_, _, onlyHidden := s.ask("What colour is the pump?", plain)
	s.engine.set()
	_, _, nothing := s.ask("What colour is the pump?", plain)
	if onlyHidden != nothing || !strings.Contains(nothing, "Nothing you may read answers this.") || len(s.model.Requests()) != before {
		t.Errorf("only what bob may not read: %s; nothing: %s; %d requests", onlyHidden, nothing, len(s.model.Requests())-before)
	}

	// The log holds every use as of the class ai, marked for the agent, never a word of what was sent.
	entries := decode[[]apiEntry](t, s.get("/api/log"))
	uses, results, agents := 0, 0, 0
	for _, e := range entries {
		if e.Action != db.LogAI && e.Action != db.LogAIResult {
			continue
		}
		if e.Class != db.LogClassAI || e.Object != "" {
			t.Errorf("an entry of AI: %+v", e)
		}
		for _, word := range append(never, "markeropen", "pump", "Pump", "colour") {
			if strings.Contains(e.Detail, word) {
				t.Errorf("the log holds %q: %+v", word, e)
			}
		}
		if e.Action == db.LogAI {
			uses++
		} else {
			results++
		}
		if e.Agent {
			agents++
		}
	}
	if uses != 4 || results != 4 || agents != 2 {
		t.Errorf("four uses, four results, one of an agent each: %d %d %d", uses, results, agents)
	}
}

// foreignPage is a page of another tenant, for an index that would find it.
func foreignPage(t *testing.T, database *db.DB) string {
	t.Helper()
	if _, err := database.CreateTenant(inMain(), "acme", "Acme"); err != nil {
		t.Fatal(err)
	}
	inAcme := tenant.With(context.Background(), "acme")
	user := account.User{ID: "u-acme", Login: "zoe", Name: "Zoe"}
	if err := database.SeeAccount(inAcme, user); err != nil {
		t.Fatal(err)
	}
	team, err := database.CreateCollection(inAcme, user, "Acme", "")
	if err != nil {
		t.Fatal(err)
	}
	page, err := database.CreatePage(inAcme, user, "Plans titleforeign", team.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := database.AddBlock(inAcme, page.ID, user.ID, "", "Acme plans, markerforeign."); err != nil {
		t.Fatal(err)
	}
	return page.ID
}

// A model that names a passage it was not given gets it taken out: the sources are the passages sent.
func TestAnAnswerNamesNoMadeUpSource(t *testing.T) {
	s := withAI(t, "documents,ai")
	s.setUp("100")
	team := s.sharedCollection(`{"title":"Team"}`, sameSite)
	page := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Pump manual","parent":"`+team.ID+`"}`, sameSite))
	addBlocks(t, s.site, page.ID, "The pump is red.")
	// A page with nothing but a reference to a password is empty once cleaned and goes to no model: the numbers of the
	// sources follow the passages sent.
	empty := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Only a password","parent":"`+team.ID+`"}`, sameSite))
	addBlocks(t, s.site, empty.ID, `::secret{id="nothing"}`)
	s.engine.set(empty.ID, page.ID)
	s.model.Reply = func(aitest.Request) (int, string) { return http.StatusOK, "Red [1], see the secret page [4]." }
	_, answer, _ := s.ask("Colour?", plain)
	if answer.Answer != "Red [1], see the secret page ." || len(answer.Sources) != 1 || answer.Sources[0].ID != page.ID || answer.Sources[0].N != 1 {
		t.Errorf("the answer: %+v", answer)
	}
	s.model.Reply = func(aitest.Request) (int, string) { return http.StatusServiceUnavailable, "" }
	code, _, raw := s.ask("Colour?", plain)
	if code != http.StatusBadGateway || !strings.Contains(raw, "The AI answered with an error (503).") {
		t.Errorf("a failing model: %d %s", code, raw)
	}
	entries := decode[[]apiEntry](t, s.get("/api/log"))
	if !slices.ContainsFunc(entries, func(e apiEntry) bool { return e.Action == db.LogAIResult && e.Detail == "answer · failed: status 503" }) {
		t.Errorf("the failure is logged: %+v", entries)
	}
}

// The limits hold across parallel requests: of many questions of one person at once, only as many as the hour allows
// reach the model, the others are told to wait.
func TestTheLimitsOfAPersonHoldAtOnce(t *testing.T) {
	s := withAI(t, "documents,ai")
	s.setUp("3")
	team := s.sharedCollection(`{"title":"Team"}`, sameSite)
	page := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Pump manual","parent":"`+team.ID+`"}`, sameSite))
	addBlocks(t, s.site, page.ID, "The pump is red.")
	s.engine.set(page.ID)
	var wg sync.WaitGroup
	codes := make([]int, 8)
	for i := range codes {
		wg.Go(func() { codes[i], _, _ = s.ask("Colour?", plain) })
	}
	wg.Wait()
	ok, waiting := 0, 0
	for _, c := range codes {
		switch c {
		case http.StatusOK:
			ok++
		case http.StatusTooManyRequests:
			waiting++
		}
	}
	if ok != 3 || waiting != 5 || len(s.model.Requests()) != 3 {
		t.Errorf("three of eight: %v, %d requests", codes, len(s.model.Requests()))
	}
	if code, _, _ := s.ask("Colour?", carlOf); code != http.StatusOK {
		t.Errorf("carl has his own hour: %d", code)
	}
}

// A question needs a signed-in person asking from the application: not another site, not without a sign-in, and not
// too long.
func TestWhoMayAsk(t *testing.T) {
	s := withAI(t, "documents,ai")
	s.setUp("100")
	team := s.sharedCollection(`{"title":"Team"}`, sameSite)
	page := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Pump manual","parent":"`+team.ID+`"}`, sameSite))
	addBlocks(t, s.site, page.ID, "The pump is red.")
	s.engine.set(page.ID)
	if code, _, _ := s.ask("Colour?", map[string]string{"Sec-Fetch-Site": "cross-site"}); code != http.StatusForbidden {
		t.Errorf("from another site: %d", code)
	}
	if code, _, _ := s.ask(strings.Repeat("x", ai.MaxQuestion+1), nil); code != http.StatusBadRequest {
		t.Errorf("too long: %d", code)
	}
	r := newClientWith(t, s.site, map[string]string{}).post("/api/ai/answer", `{"question":"Colour?"}`)
	if r.Code == http.StatusOK {
		t.Errorf("without a sign-in: %d", r.Code)
	}
	if n := len(s.model.Requests()); n != 0 {
		t.Errorf("%d refused questions reached the model", n)
	}
}

// A proposal of an agent in a reviewed folder (T-35) waits for a person and is never a source: the model reads the page
// as it stands, not what an agent asked for, also when the agent asks.
func TestAProposalIsNeverASource(t *testing.T) {
	s := withAI(t, "documents,ai")
	s.setUp("100")
	team := s.sharedCollection(`{"title":"Team"}`, sameSite)
	folder := decode[apiNode](t, s.send(http.MethodPost, "/api/folders", `{"title":"Guides","parent":"`+team.ID+`"}`, sameSite))
	guide := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Pump guide","parent":"`+folder.ID+`","kind":"how-to"}`, sameSite))
	blocks := addBlocks(t, s.site, guide.ID, "The pump is red.")
	if got := s.send(http.MethodPut, "/api/objects/"+folder.ID+"/reviewed", `{"reviewed":true}`, sameSite); got.Code != http.StatusNoContent {
		t.Fatalf("reviewed: %d %s", got.Code, got.Body.String())
	}
	key := map[string]string{"Remote-Auth": "apikey", "Sec-Fetch-Site": "same-origin"}
	if got := s.send(http.MethodPut, "/api/pages/"+guide.ID+"/blocks/"+blocks[0], `{"md":"The pump is green, markerproposal."}`, key); got.Code != http.StatusAccepted {
		t.Fatalf("the proposal waits: %d %s", got.Code, got.Body.String())
	}
	if got := s.send(http.MethodPost, "/api/pages/"+guide.ID+"/blocks", `{"after":"`+blocks[0]+`","md":"A new block, markernewproposal."}`, key); got.Code != http.StatusAccepted {
		t.Fatalf("the new block waits: %d %s", got.Code, got.Body.String())
	}
	s.engine.set(guide.ID)
	for name, headers := range map[string]map[string]string{"anna": nil, "anna's agent": asAgentOf, "bob": plain} {
		before := len(s.model.Requests())
		code, answer, raw := s.ask("What colour is the pump?", headers)
		sent := s.model.Requests()[before:]
		if code != http.StatusOK || len(sent) != 1 || !strings.Contains(sent[0].Body, "The pump is red.") || len(answer.Sources) != 1 {
			t.Fatalf("%s: %d %s", name, code, raw)
		}
		if strings.Contains(sent[0].Body, "markerproposal") || strings.Contains(sent[0].Body, "markernewproposal") || strings.Contains(raw, "markerproposal") {
			t.Errorf("%s: a proposal reached the model", name)
		}
	}
}

// A search without hits gets other searches from the model (T-64): only the search goes out, never a word of a page,
// and only those suggestions come back that find something the person may read; nothing readable, no suggestion.
func TestSuggestionsFindWhatThePersonMayRead(t *testing.T) {
	s := withAI(t, "documents,ai")
	s.setUp("100")
	team := s.sharedCollection(`{"title":"Team"}`, sameSite)
	open := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Pump manual","parent":"`+team.ID+`"}`, sameSite))
	addBlocks(t, s.site, open.ID, "The pump is red, markeropen.")
	hidden := decode[apiNode](t, s.send(http.MethodPost, "/api/pages", `{"title":"Salaries","parent":"`+team.ID+`"}`, sameSite))
	addBlocks(t, s.site, hidden.ID, "markerhidden")
	if got := s.send(http.MethodPut, "/api/objects/"+hidden.ID+"/grants", `{"kind":"person","who":"1002","actions":{"read":"deny"}}`, sameSite); got.Code != http.StatusNoContent {
		t.Fatalf("deny for bob: %d", got.Code)
	}
	s.engine.set()
	s.engine.byText = map[string][]string{"pump": {open.ID}, "wages": {hidden.ID}}
	s.model.Reply = func(aitest.Request) (int, string) {
		return http.StatusOK, "1. pump\n- wages\n\"nothing here\"\npump\nPUMPE password: hunter2"
	}
	suggest := func(headers map[string]string) (int, []string, string) {
		r := s.send(http.MethodPost, "/api/ai/suggest", `{"q":"pumpe rot"}`, merged2(sameSite, headers))
		var out struct{ Suggestions []string }
		_ = json.Unmarshal(r.Body.Bytes(), &out)
		return r.Code, out.Suggestions, r.Body.String()
	}
	if code, got, raw := suggest(nil); code != http.StatusOK || !slices.Equal(got, []string{"pump", "wages"}) {
		t.Errorf("anna: %d %s", code, raw)
	}
	if code, got, raw := suggest(plain); code != http.StatusOK || !slices.Equal(got, []string{"pump"}) {
		t.Errorf("bob gets a search that finds only what he may not read: %d %s", code, raw)
	}
	for _, req := range s.model.Requests() {
		if !strings.Contains(req.Body, "pumpe rot") || strings.Contains(req.Body, "marker") || strings.Contains(req.Body, "Pump manual") {
			t.Errorf("more than the search went to the model: %s", req.Body)
		}
	}
	entries := decode[[]apiEntry](t, s.get("/api/log"))
	uses := 0
	for _, e := range entries {
		if e.Action == db.LogAI && strings.HasPrefix(e.Detail, "suggest · ") {
			uses++
		}
		if strings.Contains(e.Detail, "pumpe") || strings.Contains(e.Detail, "wages") {
			t.Errorf("the log holds the search: %+v", e)
		}
	}
	if uses != 2 {
		t.Errorf("two uses logged: %d", uses)
	}
	off := withAI(t, "documents,ai:off")
	if r := off.send(http.MethodPost, "/api/ai/suggest", `{"q":"pumpe"}`, sameSite); r.Code != http.StatusNotFound || len(off.model.Requests()) != 0 {
		t.Errorf("off: %d", r.Code)
	}
}
