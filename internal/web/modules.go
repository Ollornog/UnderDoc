// SPDX-License-Identifier: MIT

package web

import (
	"context"
	"log/slog"
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/module"
)

// Modules (ADR-25): the hoster allows them per instance and per tenant, the administrator of a tenant switches them,
// and each user hides what is on. A module that is off has no route: its addresses answer 404 as if they never were,
// its entries are gone from the workspace, and its jobs do not run. Its data stays as it was.

// tenantModules returns what the tenant of ctx set, without the choice of a user.
func (h *handler) tenantModules(ctx context.Context) module.Tenant {
	if h.options.DB == nil {
		return module.Tenant{}
	}
	allowed, on, err := h.options.DB.TenantModules(ctx)
	if err != nil {
		h.queryFailed(ctx, "modules failed", err)
		return module.Tenant{Allowed: []string{}}
	}
	return module.Tenant{Allowed: allowed, On: on}
}

// moduleStates returns every module as the user of the request has it.
func (h *handler) moduleStates(r *http.Request) []module.State { return h.moduleStatesOf(r.Context()) }

// moduleStatesOf returns every module as the person of ctx has it.
func (h *handler) moduleStatesOf(ctx context.Context) []module.State {
	user, _ := account.From(ctx)
	t := h.tenantModules(ctx)
	if h.options.DB != nil {
		hidden, err := h.options.DB.HiddenModules(ctx, user.ID)
		if err != nil {
			h.queryFailed(ctx, "hidden modules failed", err)
		}
		t.Hidden = hidden
	}
	return h.options.Modules.States(t)
}

// ModuleOn returns whether a module is on for the tenant of a context, for the jobs that run outside a request.
func ModuleOn(database *db.DB, policy module.Policy, id string) func(context.Context) bool {
	return func(ctx context.Context) bool {
		allowed, on, err := database.TenantModules(ctx)
		return err == nil && policy.On(module.Tenant{Allowed: allowed, On: on}, id)
	}
}

// moduleOn tells whether a module is on for the tenant of ctx.
func (h *handler) moduleOn(ctx context.Context, id string) bool {
	return h.options.Modules.On(h.tenantModules(ctx), id)
}

// guard lets a request of a module through only while the module is on for its tenant.
func (h *handler) guard(id string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !h.moduleOn(r.Context(), id) {
			// A request the client gave up gets no answer (B-52): the module only reads as off because the query failed.
			if gaveUp(r.Context()) {
				return
			}
			h.moduleOff(w, r)
			return
		}
		next(w, r)
	}
}

// moduleOff answers a path of a module that is off: 404, in JSON below /api/.
func (h *handler) moduleOff(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/") {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	h.notFound(w, r)
}

// offPaths are the paths of the modules the instance does not allow (ADR-38).
type offPaths map[string]bool

// add takes the path of a pattern, without its method.
func (o offPaths) add(pattern string) {
	if _, path, ok := strings.Cut(pattern, " "); ok {
		pattern = path
	}
	o[pattern] = true
}

// offMethods are the methods a path of a module that is off answers 404 to: every method any route of UnderDoc has.
var offMethods = []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete}

// register lets every off path answer with off under every method, so that it answers like a path nobody registered
// and not 405, which would tell that another method is there.
func (o offPaths) register(mux *http.ServeMux, off http.HandlerFunc) {
	for _, p := range slices.Sorted(maps.Keys(o)) {
		for _, method := range offMethods {
			mux.HandleFunc(method+" "+p, off)
		}
	}
}

type apiModule struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Allowed     bool   `json:"allowed"`
	On          bool   `json:"on"`
	Hidden      bool   `json:"hidden"`
	// Kinds, Views, Groups and Facts are what the module brings to the shell (ADR-38), named only while it is on and not
	// hidden.
	Kinds  []apiModuleKind `json:"kinds,omitempty"`
	Views  []apiModuleKind `json:"views,omitempty"`
	Groups []apiModuleKind `json:"groups,omitempty"`
	Facts  []string        `json:"facts,omitempty"`
}

// apiModuleKind is a kind, a view or a group of Resources of a module: its ID, name and icon.
type apiModuleKind struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Icon string `json:"icon,omitempty"`
}

// apiModules answers the modules in the language of the browser that asks: the workspace names them in nav (T-179).
func apiModules(states []module.State, lang string) []apiModule {
	out := make([]apiModule, 0, len(states))
	for _, s := range states {
		m := apiModule{ID: s.ID, Name: translate(lang, s.Name), Description: translate(lang, s.Description), Allowed: s.Allowed, On: s.On, Hidden: s.Hidden}
		if s.On && !s.Hidden {
			for _, k := range s.Kinds {
				m.Kinds = append(m.Kinds, apiModuleKind{ID: k.ID, Name: translate(lang, k.Name), Icon: k.Icon})
			}
			for _, v := range s.Views {
				m.Views = append(m.Views, apiModuleKind{ID: v.ID, Name: translate(lang, v.Name), Icon: v.Icon})
			}
			for _, g := range s.Groups {
				m.Groups = append(m.Groups, apiModuleKind{ID: g.ID, Name: translate(lang, g.Name), Icon: g.Icon})
			}
			m.Facts = s.Facts
		}
		out = append(out, m)
	}
	return out
}

// --- Pages

type modulesView struct {
	Version string
	Title   string
	Tenant  string
	Error   string
	Notice  string
	Modules []module.State
	Admin   bool
}

func (h *handler) modulesPage(w http.ResponseWriter, r *http.Request, name, title string, status int, notice string) {
	h.page(w, r, status, name, modulesView{Version: h.assetVersion, Title: title, Tenant: h.tenantName(r.Context()), Notice: notice,
		Modules: h.moduleStates(r), Admin: h.me(r).Admin})
}

// adminModules shows the modules of the tenant to its administrator.
func (h *handler) adminModules(w http.ResponseWriter, r *http.Request) {
	if !h.adminOnly(w, r) {
		return
	}
	h.modulesPage(w, r, "admin-modules", "Modules", http.StatusOK, "")
}

// saveModules switches the modules of the tenant. What the hoster does not allow stays off; nothing is deleted.
func (h *handler) saveModules(w http.ResponseWriter, r *http.Request) {
	if !h.adminOnly(w, r) || !h.formOK(w, r) {
		return
	}
	ctx := r.Context()
	var on []string
	for _, s := range h.options.Modules.States(h.tenantModules(ctx)) {
		if s.Allowed && slices.Contains(r.PostForm["module"], s.ID) {
			on = append(on, s.ID)
		}
	}
	if err := h.options.DB.SetTenantModules(ctx, on); err != nil {
		h.failedPage(w, err, "modules")
		return
	}
	h.log.Info("modules switched", slog.String("by", h.me(r).Login), slog.Any("on", on))
	h.modulesPage(w, r, "admin-modules", "Modules", http.StatusOK, "Saved. Nothing was deleted: a module switched on again has everything back.")
}

// myModules shows the modules that are on, for the user to hide or show.
func (h *handler) myModules(w http.ResponseWriter, r *http.Request) {
	if h.options.DB == nil {
		h.notFound(w, r)
		return
	}
	h.modulesPage(w, r, "my-modules", "My modules", http.StatusOK, "")
}

// saveMyModules keeps what the user hides.
func (h *handler) saveMyModules(w http.ResponseWriter, r *http.Request) {
	if h.options.DB == nil || !h.formOK(w, r) {
		return
	}
	var hidden []string
	for _, id := range r.PostForm["hide"] {
		if _, ok := h.options.Modules.Find(id); ok {
			hidden = append(hidden, id)
		}
	}
	if err := h.options.DB.SetHiddenModules(r.Context(), h.me(r).ID, hidden); err != nil && err != db.ErrNotFound {
		h.failedPage(w, err, "modules")
		return
	}
	h.modulesPage(w, r, "my-modules", "My modules", http.StatusOK, "Saved.")
}
