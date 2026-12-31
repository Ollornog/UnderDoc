// SPDX-License-Identifier: MIT

package web

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"slices"

	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/module"
	"github.com/Ollornog/UnderDoc/internal/search"
)

// Search learns from use (T-25, module search-learning): synonyms from reformulations, searches made together, and
// searches without hits, learned only from what several people did and never with a name. Nothing it learned may tell a
// reader of something they may not read: a synonym shows only by the hits it found for them, and a related search only
// when it finds something for them.

const (
	// maxRelated is how many related searches are offered, of at most maxRelatedTried tried.
	maxRelated      = 3
	maxRelatedTried = 5
	maxLearnedShown = 200
)

// learningFor tells whether search learns from, and offers what it learned to, the user of a request: the module is on
// for the tenant, the user is a person and not an agent or a service account, and has not hidden the module.
func (h *handler) learningFor(r *http.Request) bool {
	if h.options.DB == nil || h.me(r).Agent() {
		return false
	}
	states := h.moduleStates(r)
	i := slices.IndexFunc(states, func(s module.State) bool { return s.ID == module.SearchLearning })
	return i >= 0 && states[i].On && !states[i].Hidden
}

// apiAlso is a learned synonym a search also searched, shown only when it found something the reader may read.
type apiAlso struct {
	Q string `json:"q"`
	// Checked tells that an administrator confirmed it; otherwise it is learned, not checked.
	Checked bool `json:"checked"`
}

// alsoFor returns the learned synonyms a query also searches, and which of them an administrator confirmed.
func (h *handler) alsoFor(ctx context.Context, text string) ([]string, map[string]bool) {
	q := search.LearnQuery(text)
	keys := search.LearnKeys(q)
	if len(keys) == 0 {
		return nil, nil
	}
	synonyms, err := h.options.DB.LearnedSynonyms(ctx, keys)
	if err != nil {
		h.log.Error("learned synonyms failed", slog.String("error", err.Error()))
		return nil, nil
	}
	pairs := make([][2]string, len(synonyms))
	for i, s := range synonyms {
		pairs[i] = [2]string{s.From, s.To}
	}
	also, from := search.Also(q, pairs)
	checked := map[string]bool{}
	for i, alt := range also {
		checked[alt] = synonyms[from[i]].Checked
	}
	return also, checked
}

// alsoShown lists the synonyms whose hits the reader is shown, in the order they were searched.
func alsoShown(also []string, checked map[string]bool, hits []search.Hit) []apiAlso {
	var out []apiAlso
	for _, alt := range also {
		if slices.ContainsFunc(hits, func(h search.Hit) bool { return h.Via == alt }) {
			out = append(out, apiAlso{Q: alt, Checked: checked[alt]})
		}
	}
	return out
}

// apiSearchSeen records that a person saw the hits of a search, and whether they opened one (not which). The browser
// sends it once a search has stood for a moment, and when a hit opens. Agents and service accounts are never recorded,
// nor anyone who hid the module; the answer is the same either way.
func (h *handler) apiSearchSeen(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Q      string `json:"q"`
		Opened bool   `json:"opened"`
	}
	user, ok := h.change(w, r, 4<<10, &in)
	if !ok {
		return
	}
	q := search.LearnQuery(in.Q)
	if q == "" || !h.learningFor(r) {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	found := in.Opened
	if !found {
		also, _ := h.alsoFor(r.Context(), q)
		result, err := h.searchAs(r.Context(), search.Request{Text: q, Limit: 1, Also: also}, false)
		if h.failed(w, err, "search") {
			return
		}
		found = len(result.Hits) > 0 && result.Notice == ""
		if result.Notice != "" {
			// Only titles answered: whether the search finds something is not known.
			w.WriteHeader(http.StatusNoContent)
			return
		}
	}
	if h.failed(w, h.options.DB.LearnSearch(r.Context(), user.ID, db.SearchSeen{Query: q, Found: found, Opened: in.Opened}), "search") {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// apiSearchRelated offers what others also searched with a query: only searches that find something the reader may
// read, so a suggestion never names what is hidden from them.
func (h *handler) apiSearchRelated(w http.ResponseWriter, r *http.Request) {
	out := struct {
		Related []string `json:"related"`
	}{Related: []string{}}
	q := search.LearnQuery(r.URL.Query().Get("q"))
	if !h.learningFor(r) || !search.Learnable(q) {
		writeJSON(w, http.StatusOK, out)
		return
	}
	candidates, err := h.options.DB.RelatedSearches(r.Context(), q, maxRelatedTried)
	if h.failed(w, err, "search") {
		return
	}
	for _, c := range candidates {
		if len(out.Related) >= maxRelated {
			break
		}
		result, err := h.searchAs(r.Context(), search.Request{Text: c, Limit: 1}, false)
		if h.failed(w, err, "search") {
			return
		}
		if result.Notice == "" && len(result.Hits) > 0 {
			out.Related = append(out.Related, c)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// learnedView is the page where administrators see what search learned.
type learnedView struct {
	Version  string
	Title    string
	Tenant   string
	Error    string
	Notice   string
	Synonyms []db.Learned
	Related  []db.Learned
	NoHits   []db.Learned
	People   int
}

func (h *handler) learnedPage(w http.ResponseWriter, r *http.Request, status int, notice, failure string) {
	list, err := h.options.DB.LearnedList(r.Context(), maxLearnedShown)
	if err != nil {
		h.failedPage(w, err, "learned searches")
		return
	}
	view := learnedView{Version: h.assetVersion, Title: "What search learned", Tenant: h.tenantName(r.Context()), Notice: notice, Error: failure, People: db.LearnPeople}
	for _, l := range list {
		switch l.Kind {
		case db.LearnSynonym:
			view.Synonyms = append(view.Synonyms, l)
		case db.LearnRelated:
			view.Related = append(view.Related, l)
		case db.LearnNoHits:
			view.NoHits = append(view.NoHits, l)
		}
	}
	h.page(w, r, status, "admin-search", view)
}

// adminSearch shows the administrators of the tenant what search learned.
func (h *handler) adminSearch(w http.ResponseWriter, r *http.Request) {
	if !h.adminOnly(w, r) {
		return
	}
	h.learnedPage(w, r, http.StatusOK, "", "")
}

// saveAdminSearch confirms, discards or deletes what search learned, or forgets all of it.
func (h *handler) saveAdminSearch(w http.ResponseWriter, r *http.Request) {
	if !h.adminOnly(w, r) || !h.formOK(w, r) {
		return
	}
	ctx := r.Context()
	kind, a, b := r.PostForm.Get("kind"), r.PostForm.Get("a"), r.PostForm.Get("b")
	var err error
	notice := "Saved."
	switch action := r.PostForm.Get("action"); action {
	case "confirm":
		err = h.options.DB.SetLearnedState(ctx, kind, a, b, db.LearnConfirmed)
	case "discard":
		err = h.options.DB.SetLearnedState(ctx, kind, a, b, db.LearnDiscarded)
		notice = "Discarded. It is not learned again."
	case "delete":
		err = h.options.DB.DeleteLearned(ctx, kind, a, b)
		notice = "Deleted. When people search like this again, it can be learned again."
	case "forget":
		err = h.options.DB.ForgetSearches(ctx)
		notice = "Everything search learned in this workspace is deleted, with every search it kept."
	default:
		err = db.ErrLearnState
	}
	switch {
	case errors.Is(err, db.ErrNotFound), errors.Is(err, db.ErrLearnState):
		h.learnedPage(w, r, http.StatusBadRequest, "", "That is not there, or cannot be done.")
		return
	case err != nil:
		h.failedPage(w, err, "learned searches")
		return
	}
	h.log.Info("learned searches changed", slog.String("by", h.me(r).Login), slog.String("action", r.PostForm.Get("action")))
	h.learnedPage(w, r, http.StatusOK, notice, "")
}
