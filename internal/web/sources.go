// SPDX-License-Identifier: MIT

package web

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/connector"
	"github.com/Ollornog/UnderDoc/internal/datapage"
	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/module"
	"github.com/Ollornog/UnderDoc/internal/vault"
)

// Sources of outside systems (module Sources, T-31, docs/connectors.md). Administrators set them up; whoever a source
// is for searches and reads it, in the browser through these routes and as an agent through source_search and
// source_read (mcp_sources.go). A credential goes in and never comes out: it is sealed by the vault (ADR-7), and every
// answer says only whether one is there.

// sourceRoutes registers the routes of the module through src, which guards them by it: off, they answer as if they
// never were.
func (h *handler) sourceRoutes(src func(string, http.HandlerFunc)) {
	src("GET /api/sources", h.apiSources)
	src("GET /api/sources/search", h.apiSourceSearch)
	src("GET /api/sources/read", h.apiSourceRead)
	src("PUT /api/sources/{name}", h.apiPutSource)
	src("DELETE /api/sources/{name}", h.apiDeleteSource)
	src("PUT /api/sources/{name}/secret", h.apiSourceSecret)
	src("DELETE /api/sources/{name}/secret", h.apiSourceSecret)
	src("PUT /api/sources/{name}/my-secret", h.apiSourceSecret)
	src("DELETE /api/sources/{name}/my-secret", h.apiSourceSecret)
	src("POST /api/sources/{name}/actions/{action}", h.apiSourceAct)
}

// sources is the service of the sources for the person of a request: the sources of its tenant, the credentials from
// the vault, every call logged as theirs.
func (h *handler) sources(r *http.Request) *connector.Service {
	user := h.me(r)
	return &connector.Service{
		Sources: h.options.DB,
		Secrets: h.secretStore(),
		Log: func(ctx context.Context, detail string) {
			if err := h.options.DB.Log(ctx, user.ID, db.LogSource, "", detail); err != nil {
				h.log.Error("log not written", slog.String("action", db.LogSource), slog.String("error", err.Error()))
			}
		},
	}
}

func (h *handler) secretStore() vault.Store {
	return vault.Store{Vault: h.options.Vault, Rows: h.options.DB}
}

// sourcePerson is the person of a request as a source sees them: the account, its login, the names of its groups
// from the gate and of the local groups it belongs to, and whether an agent asks.
func (h *handler) sourcePerson(r *http.Request) (connector.Person, error) {
	user := h.me(r)
	p := connector.Person{ID: user.ID, Login: user.Login, Groups: slices.Clone(user.Groups), Agent: user.Agent() || user.MCP}
	if user.ID == "" {
		return p, nil
	}
	ids, err := h.options.DB.GroupsOf(r.Context(), user.ID)
	if err != nil {
		return p, err
	}
	if len(ids) > 0 {
		all, err := h.options.DB.Groups(r.Context())
		if err != nil {
			return p, err
		}
		for _, g := range all {
			if slices.Contains(ids, g.ID) && !g.Archived && !slices.Contains(p.Groups, g.Name) {
				p.Groups = append(p.Groups, g.Name)
			}
		}
	}
	return p, nil
}

type apiSource struct {
	Name       string `json:"name"`
	Title      string `json:"title"`
	Kind       string `json:"kind"`
	Credential string `json:"credential"`
	// Ready: the source can be used by the viewer; without, it waits for their credential.
	Ready bool `json:"ready"`
}

type apiSourceSetup struct {
	Name       string            `json:"name"`
	Kind       string            `json:"kind"`
	Title      string            `json:"title"`
	Settings   map[string]string `json:"settings"`
	Timeout    int               `json:"timeout_s"`
	Credential string            `json:"credential"`
	Everyone   bool              `json:"everyone"`
	Persons    []string          `json:"persons"`
	Groups     []string          `json:"groups"`
	NoAgents   bool              `json:"no_agents"`
	// Secret tells whether the credential for everyone is set; its value never leaves UnderDoc.
	Secret bool `json:"secret"`
}

type apiKind struct {
	ID          string              `json:"id"`
	Name        string              `json:"name"`
	Description string              `json:"description"`
	Settings    []connector.Setting `json:"settings"`
	Credentials []string            `json:"credentials"`
}

// apiSources lists the sources the viewer may use; administrators also get every source with its setup and the kinds
// the program carries.
func (h *handler) apiSources(w http.ResponseWriter, r *http.Request) {
	if !h.sourcesReady(w) {
		return
	}
	p, err := h.sourcePerson(r)
	if h.failed(w, err, "sources") {
		return
	}
	usable, err := h.sources(r).Usable(r.Context(), p)
	if h.failed(w, err, "sources") {
		return
	}
	out := struct {
		Sources []apiSource      `json:"sources"`
		Setup   []apiSourceSetup `json:"setup,omitempty"`
		Kinds   []apiKind        `json:"kinds,omitempty"`
	}{Sources: []apiSource{}}
	for _, u := range usable {
		out.Sources = append(out.Sources, apiSource{Name: u.Name, Title: u.Title, Kind: u.Kind, Credential: u.Credential, Ready: u.Ready})
	}
	if administers(h.me(r)) {
		all, err := h.options.DB.Sources(r.Context())
		if h.failed(w, err, "sources") {
			return
		}
		store := h.secretStore()
		out.Setup = []apiSourceSetup{}
		for _, s := range all {
			out.Setup = append(out.Setup, apiSourceSetup{Name: s.Name, Kind: s.Kind, Title: s.Title, Settings: s.Settings,
				Timeout: int(s.Timeout / time.Second), Credential: s.Credential, Everyone: s.Everyone, Persons: s.Persons,
				Groups: s.Groups, NoAgents: s.NoAgents, Secret: s.Credential == connector.CredentialShared && store.Has(r.Context(), connector.SharedSecret(s.Name))})
		}
		out.Kinds = []apiKind{}
		for _, k := range connector.Kinds() {
			out.Kinds = append(out.Kinds, apiKind{ID: k.ID, Name: k.Name, Description: k.Description, Settings: k.Settings, Credentials: k.Credentials})
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// sourcesReady answers 501 where the sources cannot work: without the database or the vault, which seals credentials.
func (h *handler) sourcesReady(w http.ResponseWriter) bool {
	if h.options.DB == nil || !h.options.Vault.Ready() {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "sources need the database and UNDERDOC_SECRET_KEY"})
		return false
	}
	return true
}

// apiPutSource sets up a source or changes it: administrators in the browser only. The settings never hold a
// credential: a setting the kind does not name is refused.
func (h *handler) apiPutSource(w http.ResponseWriter, r *http.Request) {
	if !h.sourcesReady(w) {
		return
	}
	var in apiSourceSetup
	if _, ok := h.change(w, r, 5<<20, &in); !ok || !h.adminAPI(w, r) {
		return
	}
	s := connector.Source{Name: r.PathValue("name"), Kind: in.Kind, Title: in.Title, Settings: in.Settings,
		Timeout: time.Duration(in.Timeout) * time.Second, Credential: in.Credential, Everyone: in.Everyone,
		Persons: in.Persons, Groups: in.Groups, NoAgents: in.NoAgents}
	err := h.options.DB.PutSource(r.Context(), h.actor(r), s)
	if db.IsSourceError(err) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if h.failed(w, err, "source") {
		return
	}
	h.note(r, db.LogSource, "", "set up "+s.Name+" ("+s.Kind+")")
	w.WriteHeader(http.StatusNoContent)
}

// apiDeleteSource removes a source with all its credentials: administrators in the browser only.
func (h *handler) apiDeleteSource(w http.ResponseWriter, r *http.Request) {
	if !h.sourcesReady(w) {
		return
	}
	if _, ok := h.change(w, r, 0, nil); !ok || !h.adminAPI(w, r) {
		return
	}
	if h.failed(w, h.options.DB.DeleteSource(r.Context(), h.actor(r), r.PathValue("name")), "source") {
		return
	}
	h.note(r, db.LogSource, "", "removed "+r.PathValue("name"))
	w.WriteHeader(http.StatusNoContent)
}

// maxCredential is the most a credential may hold.
const maxCredential = 8 << 10

// apiSourceSecret sets or removes a credential: the one for everyone (…/secret, administrators) or the viewer's own
// (…/my-secret, whoever may use a source that takes one per person). A person in the browser only, never an agent or a
// key; the value is never answered, logged or kept anywhere but sealed.
func (h *handler) apiSourceSecret(w http.ResponseWriter, r *http.Request) {
	if !h.sourcesReady(w) {
		return
	}
	var in struct {
		Value string `json:"value"`
	}
	var into any
	if r.Method == http.MethodPut {
		into = &in
	}
	user, ok := h.change(w, r, 16<<10, into)
	if !ok {
		return
	}
	if user.Agent() || user.MCP || user.AuthKind != account.AuthSession {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "a credential is given by a person in the browser"})
		return
	}
	name := r.PathValue("name")
	mine := strings.HasSuffix(r.URL.Path, "/my-secret")
	all, err := h.options.DB.Sources(r.Context())
	if h.failed(w, err, "source") {
		return
	}
	i := slices.IndexFunc(all, func(s connector.Source) bool { return s.Name == name })
	var secret string
	switch {
	case mine:
		p, err := h.sourcePerson(r)
		if h.failed(w, err, "source") {
			return
		}
		if i < 0 || !all[i].Admits(p) || all[i].Credential != connector.CredentialPerson {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
			return
		}
		secret = connector.PersonSecret(name, user.ID)
	default:
		if !h.adminAPI(w, r) {
			return
		}
		if i < 0 || all[i].Credential != connector.CredentialShared {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
			return
		}
		secret = connector.SharedSecret(name)
	}
	store := h.secretStore()
	if r.Method == http.MethodDelete {
		if h.failed(w, store.Delete(r.Context(), secret), "credential") {
			return
		}
		h.note(r, db.LogSource, "", "credential removed: "+name)
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if strings.TrimSpace(in.Value) == "" || len(in.Value) > maxCredential || strings.ContainsAny(in.Value, "\r\n") {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "a credential is one line of up to 8 KiB"})
		return
	}
	if err := store.Put(r.Context(), secret, vault.Secret(in.Value)); err != nil {
		if gaveWay(w, err) {
			writeJSON(w, http.StatusConflict, map[string]string{"error": db.ErrTryAgain.Error()})
			return
		}
		h.log.Error("credential not kept", slog.String("source", name), slog.String("error", err.Error()))
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	h.note(r, db.LogSource, "", "credential set: "+name)
	w.WriteHeader(http.StatusNoContent)
}

type apiSourceHit struct {
	URI     string `json:"uri"`
	Source  string `json:"source"`
	Title   string `json:"title"`
	Excerpt string `json:"excerpt"`
}

// apiSourceSearch searches the sources the viewer may use (or those named in source, repeated) for q.
func (h *handler) apiSourceSearch(w http.ResponseWriter, r *http.Request) {
	if !h.sourcesReady(w) {
		return
	}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "q: say what to find"})
		return
	}
	p, err := h.sourcePerson(r)
	if h.failed(w, err, "sources") {
		return
	}
	found, err := h.sources(r).Search(r.Context(), p, q, r.URL.Query()["source"], mcpMaxRows)
	if errors.Is(err, connector.ErrNoSource) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "no such source"})
		return
	}
	if h.failed(w, err, "sources") {
		return
	}
	out := struct {
		Hits     []apiSourceHit `json:"hits"`
		Problems []string       `json:"problems"`
	}{Hits: []apiSourceHit{}, Problems: found.Problems}
	if out.Problems == nil {
		out.Problems = []string{}
	}
	for _, hit := range found.Hits {
		out.Hits = append(out.Hits, apiSourceHit{URI: hit.URI(), Source: hit.Source, Title: hit.Title, Excerpt: hit.Excerpt})
	}
	writeJSON(w, http.StatusOK, out)
}

// apiSourceRead reads one record by its address. Not there and not for the viewer answer the same.
func (h *handler) apiSourceRead(w http.ResponseWriter, r *http.Request) {
	if !h.sourcesReady(w) {
		return
	}
	p, err := h.sourcePerson(r)
	if h.failed(w, err, "sources") {
		return
	}
	rec, err := h.sources(r).Read(r.Context(), p, r.URL.Query().Get("uri"))
	switch {
	case errors.Is(err, connector.ErrNotFound), errors.Is(err, connector.ErrNoSource):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	case errors.Is(err, connector.ErrNoCredential):
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	case err != nil:
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"uri": r.URL.Query().Get("uri"), "title": rec.Title, "text": rec.Text})
}

// apiSourceAct runs an action of a source (a tool that acts in the outside system) for the viewer: {"input": {…}}.
func (h *handler) apiSourceAct(w http.ResponseWriter, r *http.Request) {
	if !h.sourcesReady(w) {
		return
	}
	var in struct {
		Input map[string]string `json:"input"`
	}
	if _, ok := h.change(w, r, 256<<10, &in); !ok {
		return
	}
	p, err := h.sourcePerson(r)
	if h.failed(w, err, "source action") {
		return
	}
	out, err := h.sources(r).Act(r.Context(), p, r.PathValue("name"), r.PathValue("action"), in.Input)
	switch {
	case errors.Is(err, connector.ErrNotFound), errors.Is(err, connector.ErrNoSource):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	case errors.Is(err, connector.ErrNoCredential):
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	case err != nil:
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"text": out})
}

// sourceFields gives a data page (T-30) the fields of outside systems for the reader of a request (datapage.Fields), or
// nil where the module Sources is off, so the table says that the system is not connected. A system that is not there
// and one the reader may not use answer the same sentence.
func (h *handler) sourceFields(r *http.Request, lang string) datapage.Fields {
	if h.options.DB == nil || !h.options.Vault.Ready() || !h.moduleOn(r.Context(), module.Sources) {
		return nil
	}
	var person *connector.Person
	return func(system, field string, keys []string) ([]string, error) {
		if person == nil {
			p, err := h.sourcePerson(r)
			if err != nil {
				return nil, errors.New(translate(lang, "%s: cannot be read now", system))
			}
			person = &p
		}
		values, err := h.sources(r).Field(r.Context(), *person, system, field, keys)
		switch {
		case errors.Is(err, connector.ErrNoSource):
			return nil, errors.New(translate(lang, "%s is no source you may use, so %s:%s stays empty.", system, system, field))
		case errors.Is(err, connector.ErrNoCredential):
			return nil, errors.New(system + ": " + translate(lang, err.Error()))
		}
		return values, fieldsError(lang, system, err)
	}
}
