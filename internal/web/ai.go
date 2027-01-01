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
	"github.com/Ollornog/UnderDoc/internal/files"
	"github.com/Ollornog/UnderDoc/internal/library"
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
	N int `json:"n"`
	// ID is the page or the file; Attachment the attachment of the page, with its Name (T-139).
	ID         string `json:"id"`
	Attachment string `json:"attachment,omitempty"`
	Name       string `json:"name,omitempty"`
	// Anchor is the block of a page to open, or page=<n> of a file; Page the page of the text of a file or an
	// attachment the passage starts at.
	Anchor string `json:"anchor,omitempty"`
	Page   int    `json:"page,omitempty"`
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

// aiCandidate is a hit an answer may take a passage from: a page from the block it points to, or the text of a file or
// an attachment of a page from the page of the text it points to (T-139).
type aiCandidate struct {
	hit search.Hit
	// file is set for a hit in the text of a file or an attachment; name is the name of the attachment the hit shows.
	file bool
	name string
	page int
	// field is the heading of a hit that stands in the summary or the notes of a file (T-163).
	field string
}

// aiCandidates merges the hits of the search with those of a second search over the texts of files alone, turn about,
// one per page or text: the search keeps one hit per object, so the text of an attachment is hidden behind its page
// when the page ranks first (T-139). Pages of the folder source are not of the database and give none.
func aiCandidates(hits, fileHits []search.Hit) []aiCandidate {
	var out []aiCandidate
	seen := map[string]bool{}
	add := func(hit search.Hit) {
		if hit.Object == "" || hit.Collection == library.FolderCollection {
			return
		}
		c := aiCandidate{hit: hit, file: hit.Type == search.TypeFile}
		key := "page " + hit.Object
		if c.file {
			c.name, c.page = aiTextPlace(hit)
			if hit.Anchor == "" && (hit.Heading == search.HeadingSummary || hit.Heading == search.HeadingNotes) {
				c.field = hit.Heading
			}
			key = "file " + hit.Object + " " + c.name
		}
		if !seen[key] {
			seen[key] = true
			out = append(out, c)
		}
	}
	for i := range max(len(hits), len(fileHits)) {
		if i < len(hits) {
			add(hits[i])
		}
		if i < len(fileHits) {
			add(fileHits[i])
		}
	}
	return out
}

// aiTextPlace reads where a hit in the text of a file stands: the name of the attachment its heading shows ("name" or
// "name · page 3", search.FileSections) and the page of the text, from the heading or the anchor (page=3); 1 without.
func aiTextPlace(hit search.Hit) (string, int) {
	name, page := hit.Heading, 0
	if at := strings.LastIndex(name, " · page "); at > 0 {
		page, _ = strconv.Atoi(name[at+len(" · page "):])
		name = name[:at]
	}
	if n, ok := strings.CutPrefix(hit.Anchor, "page="); ok && page == 0 {
		page, _ = strconv.Atoi(n)
	}
	return name, max(page, 1)
}

// aiFileText is the text of a file the model is given, from the page of the text a hit points to on, in whole pages,
// so the cleaning of passwords sees each page whole before the gateway cuts it to the limit.
func aiFileText(text string, page int) string {
	pages := files.Pages(text)
	from := min(page, len(pages)) - 1
	var b strings.Builder
	for _, p := range pages[from:] {
		if b.Len() >= ai.MaxPassage {
			break
		}
		if b.Len() > 0 {
			b.WriteString("\n\n")
		}
		b.WriteString(strings.TrimSpace(p))
	}
	return b.String()
}

// aiPassages finds the passages for a question: the hits of the person's own search, merged with those of the search
// over the texts of files (aiCandidates), and of them only what the model may read for the person, as their agent:
// pages from their stored blocks, from the block a hit points to on (db.AIPages); files and attachments of pages from
// the best text of their current content, from the page of the text a hit points to on (db.AIFiles, T-139); a hit in
// the summary or the notes of a file gives that field (T-163).
func (h *handler) aiPassages(r *http.Request, question string) ([]ai.Passage, []apiAISource, error) {
	if h.options.Search == nil {
		return nil, nil, nil
	}
	ctx, viewer := r.Context(), h.me(r).ID
	// The model reads no lists, so their hits take none of the places (B-48).
	result, err := h.searchAs(ctx, search.Request{Text: question, Limit: aiSearchHits,
		Filters: search.Filters{NotTypes: []string{db.KindList}}}, false)
	if err != nil {
		return nil, nil, err
	}
	inFiles, err := h.searchAs(ctx, search.Request{Text: question, Limit: aiSearchHits, Filters: search.Filters{Types: []string{search.TypeFile}}}, false)
	if err != nil {
		return nil, nil, err
	}
	candidates := aiCandidates(result.Hits, inFiles.Hits)
	var ids []string
	var wants []db.AIFileWant
	for _, c := range candidates {
		if c.file {
			wants = append(wants, db.AIFileWant{Object: c.hit.Object, Name: c.name})
		} else {
			ids = append(ids, c.hit.Object)
		}
	}
	pages, err := h.options.DB.AIPages(ctx, ids, viewer)
	if err != nil {
		return nil, nil, err
	}
	texts, err := h.options.DB.AIFiles(ctx, wants, viewer)
	if err != nil {
		return nil, nil, err
	}
	var passages []ai.Passage
	var sources []apiAISource
	// A file is one passage for its text and one for each of its summary and notes, whichever sections the hits found.
	sent := map[[3]string]bool{}
	for _, c := range candidates {
		if !c.file {
			i := slices.IndexFunc(pages, func(p db.AIPage) bool { return p.ID == c.hit.Object })
			if i < 0 {
				continue
			}
			p := pages[i]
			from, anchor := 0, c.hit.Anchor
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
			continue
		}
		for _, f := range texts {
			if f.Object != c.hit.Object || (f.Attachment != "" && f.Name != c.name) {
				continue
			}
			// The field the hit stands in; a field emptied since the index read it leaves the text.
			field, text := "", ""
			if f.Attachment == "" && c.field == search.HeadingSummary {
				field, text = c.field, f.Summary
			} else if f.Attachment == "" && c.field == search.HeadingNotes {
				field, text = c.field, f.Notes
			}
			if text == "" {
				field, text = "", f.Text
				if text != "" {
					text = aiFileText(text, c.page)
				}
			}
			if key := [3]string{f.Object, f.Attachment, field}; text == "" || sent[key] {
				continue
			} else {
				sent[key] = true
			}
			source := apiAISource{ID: f.Object, Title: f.Title, Page: c.page}
			if field != "" {
				source.Title, source.Page = f.Title+" › "+field, 0
			} else if f.Attachment != "" {
				// An attachment opens its page at the block that shows it, where the hit names one.
				source.Attachment, source.Name, source.Title = f.Attachment, f.Name, f.Title+" › "+f.Name
				if !strings.HasPrefix(c.hit.Anchor, "page=") {
					source.Anchor = c.hit.Anchor
				}
			} else if c.page > 1 {
				source.Anchor = search.PageAnchor(c.page)
			}
			passages = append(passages, ai.Passage{Title: source.Title, Text: text})
			sources = append(sources, source)
		}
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
	h.page(w, r, status, "admin-ai", view)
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
		h.aiPage(w, r, http.StatusBadRequest, "", capital(modelReason(h.language(r), strings.TrimPrefix(err.Error(), ai.ErrSetup.Error()+": ")))+".", typed)
	case errors.Is(err, db.ErrNotAllowed):
		h.aiPage(w, r, http.StatusForbidden, "", "Only an administrator signed in in the browser sets up the model.", typed)
	default:
		h.failedPage(w, err, "ai")
	}
}
