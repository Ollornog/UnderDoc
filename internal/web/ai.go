// SPDX-License-Identifier: MIT

package web

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Ollornog/UnderDoc/internal/ai"
	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/search"
	"github.com/Ollornog/UnderDoc/internal/vault"
)

// AI (module ai, T-112, T-113, ADR-39, docs/ai.md). The administrators of a tenant set up one model; whoever is signed
// in asks it questions over what they may read. Every call goes through the gateway of package ai, which logs before it
// sends and reaches the model only through the targets the operator allows. Off, or without a model, nothing of it
// answers and nothing leaves the server.

// aiRoutes registers the routes of the module, each guarded by it: off, they answer as if they never were.
func (h *handler) aiRoutes(route func(string, http.HandlerFunc)) {
	if h.options.DB == nil {
		return
	}
	route("GET /api/ai", h.apiAI)
	route("POST /api/ai/answer", h.apiAIAnswer)
	route("POST /api/ai/suggest", h.apiAISuggest)
	route("GET /admin/ai", h.adminAI)
	route("POST /admin/ai", h.saveAdminAI)
}

// aiLedger writes the uses of a model by the person of a request to the log (ADR-39).
type aiLedger struct {
	h      *handler
	person string
}

func (l aiLedger) Reserve(ctx context.Context, m ai.Model, detail string) error {
	return l.h.options.DB.ReserveAI(ctx, l.person, m, detail)
}

func (l aiLedger) Done(ctx context.Context, detail string) {
	if err := l.h.options.DB.FinishAI(ctx, l.person, detail); err != nil {
		l.h.log.Error("log not written", slog.String("action", db.LogAIResult), slog.String("error", err.Error()))
	}
}

// aiKeys opens the key of the model, where the instance has a vault.
type aiKeys struct{ store vault.Store }

func (k aiKeys) Use(ctx context.Context, name string) (vault.Secret, error) {
	if k.store.Vault == nil {
		return nil, errors.New("no vault")
	}
	return k.store.Use(ctx, name)
}

// aiGateway is the gateway for the person of a request.
func (h *handler) aiGateway(r *http.Request) *ai.Gateway {
	return &ai.Gateway{Setup: h.options.DB, Keys: aiKeys{h.secretStore()}, Ledger: aiLedger{h: h, person: h.me(r).ID}}
}

type apiAIModel struct {
	URL           string `json:"url"`
	Model         string `json:"model"`
	Timeout       int    `json:"timeout_s"`
	MaxTokens     int    `json:"max_tokens"`
	PerPersonHour int    `json:"per_person_hour"`
	PerTenantDay  int    `json:"per_tenant_day"`
	// Key tells whether a key is set; its value never leaves UnderDoc.
	Key bool `json:"key"`
}

// apiAI tells whether the workspace has a model, so the browser shows the AI only then; administrators also get its
// setup, without the key.
func (h *handler) apiAI(w http.ResponseWriter, r *http.Request) {
	user := h.me(r)
	if user.ID == "" {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	m, err := h.options.DB.AIModel(r.Context())
	if err != nil && !errors.Is(err, ai.ErrNotSetUp) {
		h.failed(w, err, "ai")
		return
	}
	out := map[string]any{"ready": err == nil}
	if administers(user) && err == nil {
		out["setup"] = apiAIModel{URL: m.URL, Model: m.Name, Timeout: int(m.Timeout / time.Second), MaxTokens: m.MaxTokens,
			PerPersonHour: m.PerPersonHour, PerTenantDay: m.PerTenantDay, Key: h.options.Vault != nil && h.secretStore().Has(r.Context(), ai.KeyName)}
	}
	writeJSON(w, http.StatusOK, out)
}

// apiAISource is a passage an answer was given: the page and the place in it to open, and whether the answer cites it.
type apiAISource struct {
	N      int    `json:"n"`
	ID     string `json:"id"`
	Anchor string `json:"anchor,omitempty"`
	Title  string `json:"title"`
	Cited  bool   `json:"cited"`
}

type apiAIAnswer struct {
	// Answer is text, never HTML: the browser shows it as text and links only the numbers of the sources.
	Answer  string        `json:"answer"`
	Sources []apiAISource `json:"sources"`
	// Notice says why there is no answer, without a number.
	Notice string `json:"notice,omitempty"`
}

// aiSearchHits is how many hits of the search an answer looks through for passages.
const aiSearchHits = 20

// apiAIAnswer answers a question with its sources (T-113) through aiAnswer.
func (h *handler) apiAIAnswer(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Question string `json:"question"`
	}
	user, ok := h.change(w, r, 16<<10, &in)
	if !ok {
		return
	}
	if user.ID == "" {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	out, err := h.aiAnswer(r, in.Question)
	if h.aiRefused(w, err) {
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// aiNothing is the notice of a question nothing the person may read answers: the same whether nothing matched or only
// what is hidden, without a number.
const aiNothing = "Nothing you may read answers this."

// aiAnswer is the one way to an answer with its sources, for the web and for MCP (T-113, T-138): the search of the
// person finds the pages, the database gives of them what the model may read for the person, as their agent would
// (db.AIPages), and the gateway sends it cleaned. The sources are the passages sent, never what the model names. Where
// nothing the person may read answers, it is the notice and no model is asked.
func (h *handler) aiAnswer(r *http.Request, question string) (apiAIAnswer, error) {
	question = strings.TrimSpace(question)
	if question == "" || len([]rune(question)) > ai.MaxQuestion {
		return apiAIAnswer{}, ai.ErrQuestion
	}
	g := h.aiGateway(r)
	if !g.Ready(r.Context()) {
		return apiAIAnswer{}, ai.ErrNotSetUp
	}
	passages, sources, err := h.aiPassages(r, question)
	if err != nil {
		return apiAIAnswer{}, err
	}
	answer, err := g.Answer(r.Context(), question, passages)
	if errors.Is(err, ai.ErrNothing) {
		return apiAIAnswer{Sources: []apiAISource{}, Notice: aiNothing}, nil
	}
	if err != nil {
		return apiAIAnswer{}, err
	}
	out := apiAIAnswer{Answer: answer.Text, Sources: []apiAISource{}}
	for i, at := range answer.Sent {
		s := sources[at]
		s.N, s.Cited = i+1, slices.Contains(answer.Cited, i+1)
		out.Sources = append(out.Sources, s)
	}
	return out, nil
}

// apiAISuggest suggests other searches for a search that found nothing (T-64): only the search goes to the model, and
// of what it suggests only those searches come back that find something with the rights of the person, without a count.
func (h *handler) apiAISuggest(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Q string `json:"q"`
	}
	user, ok := h.change(w, r, 4<<10, &in)
	if !ok {
		return
	}
	if user.ID == "" {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	q := strings.TrimSpace(in.Q)
	if q == "" || len([]rune(q)) > ai.MaxSearch {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": ai.ErrQuestion.Error()})
		return
	}
	g := h.aiGateway(r)
	if !g.Ready(r.Context()) {
		writeJSON(w, http.StatusConflict, map[string]string{"error": ai.ErrNotSetUp.Error()})
		return
	}
	suggested, err := g.Suggest(r.Context(), q)
	if h.aiRefused(w, err) {
		return
	}
	out := []string{}
	if h.options.Search != nil {
		for _, s := range suggested {
			result, err := h.searchAs(r.Context(), search.Request{Text: s, Limit: 1}, false)
			if h.failed(w, err, "ai") {
				return
			}
			if len(result.Hits) > 0 {
				out = append(out, s)
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string][]string{"suggestions": out})
}

// aiRefused answers what keeps the gateway from answering, in one sentence, and reports whether it did.
func (h *handler) aiRefused(w http.ResponseWriter, err error) bool {
	var failure *ai.Failure
	switch {
	case err == nil:
		return false
	case errors.Is(err, ai.ErrQuestion):
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
	case errors.Is(err, ai.ErrQuota):
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": err.Error()})
	case errors.Is(err, ai.ErrNotSetUp):
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
	case errors.As(err, &failure):
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": failure.Says})
	default:
		return h.failed(w, err, "ai")
	}
	return true
}

// aiPassages finds the passages for a question: the hits of the person's own search, one per page, and of them only
// the pages the model may read for the person, from their stored blocks, from the block a hit points to on.
func (h *handler) aiPassages(r *http.Request, question string) ([]ai.Passage, []apiAISource, error) {
	if h.options.Search == nil {
		return nil, nil, nil
	}
	result, err := h.searchAs(r.Context(), search.Request{Text: question, Limit: aiSearchHits}, false)
	if err != nil {
		return nil, nil, err
	}
	var ids []string
	anchors := map[string]string{}
	for _, hit := range result.Hits {
		if hit.Object == "" || slices.Contains(ids, hit.Object) {
			continue
		}
		ids = append(ids, hit.Object)
		anchors[hit.Object] = hit.Anchor
	}
	pages, err := h.options.DB.AIPages(r.Context(), ids, h.me(r).ID)
	if err != nil {
		return nil, nil, err
	}
	var passages []ai.Passage
	var sources []apiAISource
	for _, p := range pages {
		from := 0
		anchor := anchors[p.ID]
		if i := slices.IndexFunc(p.Blocks, func(b db.AIBlock) bool { return b.ID == anchor }); i >= 0 {
			from = i
		} else {
			anchor = ""
		}
		bodies := make([]string, 0, len(p.Blocks)-from)
		for _, b := range p.Blocks[from:] {
			bodies = append(bodies, b.Body)
		}
		passages = append(passages, ai.Passage{Title: p.Title, Text: strings.Join(bodies, "\n\n")})
		sources = append(sources, apiAISource{ID: p.ID, Anchor: anchor, Title: p.Title})
	}
	return passages, sources, nil
}

// The page of the administrators (Profile › Administration › AI).

type aiView struct {
	Version string
	Title   string
	Tenant  string
	Error   string
	Notice  string
	Set     bool
	Key     bool
	Vault   bool
	Model   apiAIModel
	Bounds  aiBounds
}

type aiBounds struct {
	MinTimeout, MaxTimeout, MinTokens, MaxTokens, MaxPerPerson, MaxPerTenant int
}

func (h *handler) aiPage(w http.ResponseWriter, r *http.Request, status int, notice, failure string, typed *apiAIModel) {
	view := aiView{Version: h.assetVersion, Title: "AI", Tenant: h.tenantName(r.Context()), Notice: notice, Error: failure,
		Vault: h.options.Vault != nil, Bounds: aiBounds{int(ai.MinTimeout / time.Second), int(ai.MaxTimeout / time.Second), ai.MinTokens, ai.MaxTokens,
			ai.MaxPerPersonHour, ai.MaxPerTenantDay}}
	m, err := h.options.DB.AIModel(r.Context())
	switch {
	case err == nil:
		view.Set = true
	case errors.Is(err, ai.ErrNotSetUp):
		m = ai.Defaults()
	default:
		h.failedPage(w, err, "ai")
		return
	}
	view.Model = apiAIModel{URL: m.URL, Model: m.Name, Timeout: int(m.Timeout / time.Second), MaxTokens: m.MaxTokens,
		PerPersonHour: m.PerPersonHour, PerTenantDay: m.PerTenantDay}
	if typed != nil {
		view.Model = *typed
	}
	view.Key = view.Vault && h.secretStore().Has(r.Context(), ai.KeyName)
	h.page(w, status, "admin-ai", view)
}

// adminAI shows the model of the tenant to its administrators.
func (h *handler) adminAI(w http.ResponseWriter, r *http.Request) {
	if !h.adminOnly(w, r) {
		return
	}
	h.aiPage(w, r, http.StatusOK, "", "", nil)
}

// saveAdminAI sets up the model, removes it with its key, or sets or removes the key alone; every change is logged,
// never the key.
func (h *handler) saveAdminAI(w http.ResponseWriter, r *http.Request) {
	if !h.adminOnly(w, r) || !h.formOK(w, r) {
		return
	}
	ctx, form := r.Context(), r.PostForm
	switch form.Get("action") {
	case "remove":
		if err := h.options.DB.DeleteAIModel(ctx, h.actor(r)); err != nil {
			h.aiFailed(w, r, err, nil)
			return
		}
		h.note(r, db.LogAdmin, "", "ai: model removed with its key")
		h.aiPage(w, r, http.StatusOK, "The model is removed with its key. Nothing is sent to it any more.", "", nil)
		return
	case "remove-key":
		if err := h.aiKey(r, nil); err != nil {
			h.aiFailed(w, r, err, nil)
			return
		}
		h.note(r, db.LogAdmin, "", "ai: key removed")
		h.aiPage(w, r, http.StatusOK, "The key is removed.", "", nil)
		return
	}
	number := func(name string) int {
		n, _ := strconv.Atoi(strings.TrimSpace(form.Get(name)))
		return n
	}
	typed := apiAIModel{URL: strings.TrimSpace(form.Get("url")), Model: strings.TrimSpace(form.Get("model")), Timeout: number("timeout_s"),
		MaxTokens: number("max_tokens"), PerPersonHour: number("per_person_hour"), PerTenantDay: number("per_tenant_day")}
	m := ai.Model{URL: typed.URL, Name: typed.Model, Timeout: time.Duration(typed.Timeout) * time.Second, MaxTokens: typed.MaxTokens,
		PerPersonHour: typed.PerPersonHour, PerTenantDay: typed.PerTenantDay}
	key := form.Get("key")
	if key != "" && h.options.Vault == nil {
		h.aiPage(w, r, http.StatusBadRequest, "", "A key needs the vault: start UnderDoc with UNDERDOC_SECRET_KEY.", &typed)
		return
	}
	if err := h.options.DB.PutAIModel(ctx, h.actor(r), m); err != nil {
		h.aiFailed(w, r, err, &typed)
		return
	}
	detail := "ai: model " + m.Name + " at " + m.URL
	if key != "" {
		if err := h.aiKey(r, vault.Secret(key)); err != nil {
			h.aiFailed(w, r, err, &typed)
			return
		}
		detail += ", key set"
	}
	h.note(r, db.LogAdmin, "", detail)
	h.aiPage(w, r, http.StatusOK, "Saved.", "", nil)
}

// aiKey sets the key of the model, or removes it with nil: an administrator as a person in the browser only.
func (h *handler) aiKey(r *http.Request, key vault.Secret) error {
	if err := h.options.DB.MaySetAIKey(r.Context(), h.actor(r)); err != nil {
		return err
	}
	if key == nil {
		if h.options.Vault == nil {
			return nil
		}
		return h.secretStore().Rows.DeleteSecret(r.Context(), ai.KeyName)
	}
	return h.secretStore().Put(r.Context(), ai.KeyName, key)
}

func (h *handler) aiFailed(w http.ResponseWriter, r *http.Request, err error, typed *apiAIModel) {
	switch {
	case errors.Is(err, ai.ErrSetup):
		h.aiPage(w, r, http.StatusBadRequest, "", capital(strings.TrimPrefix(err.Error(), ai.ErrSetup.Error()+": "))+".", typed)
	case errors.Is(err, db.ErrNotAllowed):
		h.aiPage(w, r, http.StatusForbidden, "", "Only an administrator signed in in the browser sets up the model.", typed)
	default:
		h.failedPage(w, err, "ai")
	}
}
