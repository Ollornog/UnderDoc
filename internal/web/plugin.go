// SPDX-License-Identifier: MIT

package web

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/module"
	"github.com/Ollornog/UnderDoc/internal/route"
)

// The one small interface of modules (ADR-38). A module of the binary is a Plugin: its module.Module with its kinds,
// views and facts, and what only the web has, its routes and its script. Its objects are found by the search of the
// database like any other, by title and tags, typed with their kind (ADR-38). The shell registers the
// routes of a module only where the instance allows it, guards each with the state of the tenant, serves its script only
// while it is on, and names the script in the page of the workspace only while it is on and not hidden for the person.

// Plugin is a module the binary adds to the built-in ones (web.Options.Plugins).
type Plugin struct {
	Module module.Module
	// Routes registers its addresses; each answers only while the module is on for the tenant of the request.
	Routes func(Router, Host)
	// Assets are its files, served below /assets/m/<id>/ while the module is on; script.js among them is loaded by the
	// workspace, after the register of modules (modules.js) and before the shell (demo.js).
	Assets fs.FS
}

// ScriptName is the script of a module the workspace loads.
const ScriptName = "script.js"

// Router takes the routes of a module: patterns as http.ServeMux reads them.
type Router interface {
	HandleFunc(pattern string, handler http.HandlerFunc)
}

// Host is what the shell gives a module: the person of the request and the objects as the one check of the rights lets
// that person see and change them (ADR-36), never the database itself (ADR-38). An agent gets through it only what the
// check lets agents do.
type Host interface {
	// Me is the person of the request.
	Me(r *http.Request) account.User
	// Object returns an object the person may read, ErrNotFound for one they may not or that is off.
	Object(r *http.Request, id string) (db.Object, error)
	// Children returns what lies in an object that the person may read, without what belongs to a module that is off or
	// hidden for them.
	Children(r *http.Request, id string) ([]db.Object, error)
	// Objects returns the objects of one of the module's own kinds that the person may read, the newest first, at most
	// 500.
	Objects(r *http.Request, kind string) ([]db.Object, error)
	// Node is an object as the workspace reads it in /api/state, for a list of the module.
	Node(r *http.Request, o db.Object) any
	// May tells whether the person may do an action on an object (db.ActRead, db.ActWrite, …).
	May(r *http.Request, id, action string) (bool, error)
	// Create makes an object of one of the module's own kinds in a place where the person may create.
	Create(r *http.Request, kind, title, parent string) (db.Object, error)
	// JSON answers with a value; Failed answers an error in the words of the shell and reports whether there was one.
	JSON(w http.ResponseWriter, status int, value any)
	Failed(w http.ResponseWriter, err error) bool
	Log() *slog.Logger
}

// ErrNoDatabase is a module asking for objects where the instance runs without a database.
var ErrNoDatabase = errors.New("this instance runs without a database")

// host is the Host of one module.
type host struct {
	h      *handler
	module module.Module
}

func (x host) Me(r *http.Request) account.User { return x.h.me(r) }

func (x host) Object(r *http.Request, id string) (db.Object, error) {
	if x.h.options.DB == nil {
		return db.Object{}, ErrNoDatabase
	}
	o, err := x.h.options.DB.Object(r.Context(), id, x.h.me(r).ID)
	if err != nil {
		return db.Object{}, err
	}
	if !x.h.kindOn(r.Context(), o.Kind) {
		return db.Object{}, db.ErrNotFound
	}
	return o, nil
}

func (x host) Children(r *http.Request, id string) ([]db.Object, error) {
	if _, err := x.Object(r, id); err != nil {
		return nil, err
	}
	kids, err := x.h.options.DB.Children(r.Context(), id, x.h.me(r).ID)
	if err != nil {
		return nil, err
	}
	shown := x.h.kindsShown(r.Context())
	return slices.DeleteFunc(kids, func(o db.Object) bool { return !shown(o.Kind) }), nil
}

func (x host) Objects(r *http.Request, kind string) ([]db.Object, error) {
	if x.h.options.DB == nil {
		return nil, ErrNoDatabase
	}
	if !slices.ContainsFunc(x.module.Kinds, func(k module.Kind) bool { return k.ID == kind }) {
		return nil, db.ErrUnknownKind
	}
	return x.h.options.DB.ObjectsOfKind(r.Context(), kind, x.h.me(r).ID, 500)
}

func (x host) Node(r *http.Request, o db.Object) any {
	return apiNode{ID: o.ID, Title: o.Title, Kind: o.Kind, Tags: o.Tags, Kids: []apiNode{}, Path: route.Object(o.ID),
		Owner: x.h.options.DB.AccountName(r.Context(), o.Owner), Mine: o.Owner == x.h.me(r).ID}
}

func (x host) May(r *http.Request, id, action string) (bool, error) {
	if _, err := x.Object(r, id); err != nil {
		return false, err
	}
	return x.h.options.DB.May(r.Context(), id, x.h.me(r).ID, action)
}

func (x host) Create(r *http.Request, kind, title, parent string) (db.Object, error) {
	if x.h.options.DB == nil {
		return db.Object{}, ErrNoDatabase
	}
	if !slices.ContainsFunc(x.module.Kinds, func(k module.Kind) bool { return k.ID == kind }) {
		return db.Object{}, db.ErrUnknownKind
	}
	return x.h.options.DB.CreateObject(r.Context(), x.h.me(r), kind, title, parent)
}

func (host) JSON(w http.ResponseWriter, status int, value any) { writeJSON(w, status, value) }

func (x host) Failed(w http.ResponseWriter, err error) bool { return x.h.failed(w, err, x.module.ID) }

func (x host) Log() *slog.Logger { return x.h.log.With(slog.String("module", x.module.ID)) }

// guardedRouter registers the routes of a module, each guarded by it.
type guardedRouter struct {
	h   *handler
	mux *http.ServeMux
	id  string
}

func (g guardedRouter) HandleFunc(pattern string, f http.HandlerFunc) {
	g.mux.HandleFunc(pattern, g.h.guard(g.id, f))
}

// offRouter takes the routes of a module the instance does not allow only for their paths, which answer 404.
type offRouter offPaths

func (o offRouter) HandleFunc(pattern string, _ http.HandlerFunc) { offPaths(o).add(pattern) }

// plugins registers what the modules of the binary bring, where the instance allows them: their routes, guarded, and
// their files.
func (h *handler) plugins(mux *http.ServeMux, off offPaths) {
	for _, p := range h.options.Plugins {
		id := p.Module.ID
		if !h.options.Modules.Allows(id) {
			if p.Routes != nil {
				p.Routes(offRouter(off), host{h: h, module: p.Module})
			}
			continue
		}
		if p.Routes != nil {
			p.Routes(guardedRouter{h: h, mux: mux, id: id}, host{h: h, module: p.Module})
		}
	}
	// The files of every module, of a plugin or built in, the same way: guarded where the instance allows the module, 404
	// under every method where it does not.
	for _, id := range slices.Sorted(maps.Keys(h.files)) {
		prefix := "/assets/m/" + id + "/"
		if !h.options.Modules.Allows(id) {
			off.add(prefix)
			continue
		}
		files := http.StripPrefix(prefix, staticAssets(h.assetVersion, http.FileServerFS(h.files[id])))
		mux.HandleFunc("GET "+prefix, h.guard(id, files.ServeHTTP))
	}
}

// scripts are the scripts of the modules on and not hidden for the person of the request, for the page of the workspace.
func (h *handler) scripts(r *http.Request) []string {
	var out []string
	for _, s := range h.moduleStates(r) {
		if !s.On || s.Hidden {
			continue
		}
		if f := h.files[s.ID]; f != nil {
			if _, err := fs.Stat(f, ScriptName); err == nil {
				out = append(out, "/assets/m/"+s.ID+"/"+ScriptName)
			}
		}
	}
	return out
}

// kindOn tells whether objects of a kind answer for the tenant of ctx: a kind of the core always, a kind of a module
// while its module is on. Hidden is not off: what a person hides still answers by its address (ADR-25).
func (h *handler) kindOn(ctx context.Context, kind string) bool {
	m, ok := h.options.Modules.KindOf(kind)
	return !ok || h.moduleOn(ctx, m.ID)
}

// kindGuard answers 404 for a request on an object, named by {id} in its pattern, whose module is off for the tenant:
// the routes of the core that change or show any object treat it as gone, as its own routes are (ADR-38). Without kinds
// of modules it costs nothing.
func (h *handler) kindGuard(next http.HandlerFunc) http.HandlerFunc {
	if len(h.options.Modules.Kinds()) == 0 || h.options.DB == nil {
		return next
	}
	return func(w http.ResponseWriter, r *http.Request) {
		if key := r.PathValue("id"); key != "" {
			if kind, err := h.options.DB.KindOf(r.Context(), key); err == nil && !h.kindOn(r.Context(), kind) {
				notFoundJSON(w, r)
				return
			}
		}
		next(w, r)
	}
}

// apiCreateObject makes an object of a kind of a module that is on, in a place where the person may create (ADR-38).
func (h *handler) apiCreateObject(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Kind   string `json:"kind"`
		Title  string `json:"title"`
		Parent string `json:"parent"`
	}
	user, ok := h.change(w, r, 8<<10, &in)
	if !ok {
		return
	}
	if m, known := h.options.Modules.KindOf(in.Kind); !known || !h.moduleOn(r.Context(), m.ID) {
		h.failed(w, db.ErrUnknownKind, "object")
		return
	}
	created, err := h.options.DB.CreateObject(r.Context(), user, in.Kind, in.Title, in.Parent)
	if h.failed(w, err, "object") {
		return
	}
	h.noteMade(r, created.ID)
	writeJSON(w, http.StatusCreated, apiNode{ID: created.ID, Title: created.Title, Kind: created.Kind, Kids: []apiNode{}, Path: route.Object(created.ID)})
}

// kindsShown returns whether objects of a kind show in the lists of the person of the request: a kind of the core
// always, a kind of a module while it is on and not hidden for them.
func (h *handler) kindsShown(ctx context.Context) func(kind string) bool {
	if len(h.options.Modules.Kinds()) == 0 {
		return func(string) bool { return true }
	}
	off := h.kindsOff(ctx)
	return func(kind string) bool { return !slices.Contains(off, kind) }
}

// kindsOff are the kinds of the modules that are off or hidden for the person of the request, which lists and the
// search leave out.
func (h *handler) kindsOff(ctx context.Context) []string {
	var off []string
	if len(h.options.Modules.Kinds()) == 0 {
		return nil
	}
	for _, s := range h.moduleStatesOf(ctx) {
		if !s.On || s.Hidden {
			for _, k := range s.Kinds {
				off = append(off, k.ID)
			}
		}
	}
	return off
}

// builtinModuleFiles holds the files of the built-in modules: modassets/<module ID>/, script.js among them. A built-in
// module joins the register of the browser by its folder there, with no line of its own anywhere else (ADR-38).
//
//go:embed all:modassets
var builtinModuleFiles embed.FS

// moduleFiles gives the files of the modules of the binary by their ID: of a built-in module its folder in builtin (nil
// takes modassets), of a plugin its Assets. A folder for an ID no module of the binary has is an error, so a misspelled
// folder does not lie there unused.
func moduleFiles(plugins []Plugin, builtin fs.FS) (map[string]fs.FS, error) {
	if builtin == nil {
		sub, err := fs.Sub(builtinModuleFiles, "modassets")
		if err != nil {
			return nil, err
		}
		builtin = sub
	}
	out := map[string]fs.FS{}
	entries, err := fs.ReadDir(builtin, ".")
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if !slices.ContainsFunc(module.All, func(m module.Module) bool { return m.ID == e.Name() }) {
			return nil, fmt.Errorf("modassets/%s: no built-in module has this ID", e.Name())
		}
		sub, err := fs.Sub(builtin, e.Name())
		if err != nil {
			return nil, err
		}
		out[e.Name()] = sub
	}
	for _, p := range plugins {
		if p.Assets != nil {
			out[p.Module.ID] = p.Assets
		}
	}
	return out, nil
}

// filesOf returns the files of the modules in the order of their IDs, for the version of the assets.
func filesOf(files map[string]fs.FS) []fs.FS {
	var out []fs.FS
	for _, id := range slices.Sorted(maps.Keys(files)) {
		out = append(out, files[id])
	}
	return out
}

// pluginModules returns the modules of the plugins, for the policy.
func pluginModules(plugins []Plugin) []module.Module {
	out := make([]module.Module, len(plugins))
	for i, p := range plugins {
		out[i] = p.Module
	}
	return out
}

// isModuleAsset tells a request for the files of a module, which the shell guards like its routes.
func isModuleAsset(path string) bool { return strings.HasPrefix(path, "/assets/m/") }
