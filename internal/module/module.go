// SPDX-License-Identifier: MIT

// Package module knows the modules of UnderDoc and which of them are on (ADR-25). Every module can be switched: the
// hoster sets what is allowed and on by default (UNDERDOC_MODULES) and what each tenant may use, the administrator of a
// tenant switches among that, and each user can hide what is on. Switching off never deletes data: a module that is off
// leaves no entry, no route and no job behind, and is whole again when it comes back.
package module

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// Module is one module, with what it brings to the shell (ADR-38): its kinds of objects, its views in nav1, its groups
// in the view Resources and its sections of the facts behind the gear. Its routes, scripts and search sources are the
// web's (web.Plugin).
type Module struct {
	ID          string
	Name        string
	Description string
	// On tells whether the module is on for a tenant that has not switched it, where the hoster allows it.
	On bool
	// Kinds are the kinds of objects the module adds. A kind of a module is a leaf: it holds no children (ADR-38).
	Kinds []Kind
	// Views are its entries in nav1.
	Views []View
	// Groups are its groups in the view Resources (M-14). The script of the module gives the entries of each; a group
	// without entries does not show.
	Groups []Group
	// Facts are the IDs of its sections in the drawer of the gear, drawn by its script.
	Facts []string
}

// Kind is a kind of object a module adds, such as a bookmark or a list.
type Kind struct {
	// ID is what the objects carry as their kind: 2 to 31 lower case letters, digits and -, starting with a letter.
	ID   string
	Name string
	// Icon names an icon of the workspace.
	Icon string
}

// View is an entry of nav1 a module adds: nav1 opens it in nav2, nav2 its lists in nav3 (ADR-16).
type View struct {
	ID   string
	Name string
	Icon string
}

// Group is a group a module adds to the view Resources: nav2 names it, nav3 lists its entries (M-14, ADR-38).
type Group struct {
	// ID is 2 to 31 lower case letters, digits and -, starting with a letter, and the only one of its instance.
	ID   string
	Name string
	Icon string
}

// CoreGroups are the groups of Resources the core has or will have, which no module may take.
var CoreGroups = []string{"values", "snippets", "dbs", "ext"}

// CoreKinds are the kinds of the core, which no module may take.
var CoreKinds = []string{"collection", "folder", "page", "line", "space", "notes", "file"}

// validKind is the form of a kind, the same the database checks (migration 093).
var validKind = regexp.MustCompile(`^[a-z][a-z0-9-]{1,30}$`)

// The modules there are.
const (
	// Documents are collections, folders and pages with everything that belongs to them.
	Documents = "documents"
	// Files is the view Files: its roots, files with versions, and uploads (ADR-28).
	Files = "files"
	// Time is the time tracking: EightPerDay, embedded (docs/time-tracking.md).
	Time = "time"
	// Sources are outside systems searched and read through connectors (docs/connectors.md, T-31).
	Sources = "sources"
	// Lists are native tables among the documents: typed fields and rows (ADR-27, T-107). Off until the workspace shows
	// them (T-108).
	Lists = "lists"
	// SearchLearning lets the search learn synonyms and related searches from what several people searched, without
	// names (T-25, docs/search.md).
	SearchLearning = "search-learning"
	// Bookmarks adds the kind bookmark to the tree: an address with a title, tags and a description, imported from and
	// exported to a file of a browser (M-25, T-118, T-119, docs/bookmarks.md).
	Bookmarks = "bookmarks"
	// News adds the view News: feeds each person subscribes to for themselves, which the server fetches through a list of
	// its own (M-26, T-120, ADR-40, docs/news.md).
	News = "news"
	// AI asks the model the tenant set up, over what the person may read (ADR-39, docs/ai.md).
	AI = "ai"
	// SavedSearches adds the kind search to the tree: a query with its strategy and filters, placed and shared as any
	// document, that runs again with the rights of whoever opens it (ADR-16, ADR-50, T-207, docs/search.md).
	SavedSearches = "saved-searches"
)

// All lists the built-in modules, in the order the settings show them; the modules the binary adds follow them
// (ParsePolicy, ADR-38). A module guards its routes and jobs with the state of its tenant and gets tests with itself on
// and off.
var All = []Module{
	{ID: Documents, Name: "Documents", Description: "Collections, folders and pages, with comments, embeddings, tags, the trash and the folder source.", On: true},
	{ID: Files, Name: "Files", Description: "The view Files: the folder of the workspace, a folder of each user and collections, with versions and uploads.", On: true},
	{ID: Time, Name: "Time tracking", Description: "Working time, leave and absences in the private area: privately, and for the organization of the workspace where its administrators manage it.", On: false},
	{ID: Sources, Name: "Sources", Description: "Outside systems connected as sources: searched and read in one way, also by agents, each showing only what the person may see there.", On: false},
	{ID: Lists, Name: "Lists", Description: "Tables of rows with typed fields among the documents, with the history of each row.", On: false,
		Kinds: []Kind{{ID: "list", Name: "List", Icon: "table"}}},
	{ID: SearchLearning, Name: "Search learning", Description: "Search learns synonyms and related searches from what several people searched, without names; searches are kept for 15 minutes. Hiding it keeps your own searches out.", On: false},
	{ID: Bookmarks, Name: "Bookmarks", Description: "Bookmarks as objects of the tree, with tags and a description, shared as pages are; imported from a browser and exported for one.", On: false,
		Kinds: []Kind{{ID: "bookmark", Name: "Bookmark", Icon: "link"}}},
	{ID: News, Name: "News", Description: "Feeds (RSS and Atom) each person subscribes to for themselves; the server fetches them only from the addresses the hoster allows.", On: false,
		Views: []View{{ID: "news", Name: "News", Icon: "list"}}},
	{ID: AI, Name: "AI", Description: "Answers with their sources from a language model the administrators set up, over what each person may read; nothing leaves the server without it.", On: false},
	{ID: SavedSearches, Name: "Saved searches", Description: "Searches saved under a name in a collection, shared as pages are; only the query is kept, and it runs again with the rights of whoever opens it.", On: false,
		Kinds: []Kind{{ID: "search", Name: "Saved search", Icon: "search"}}},
}

// Find returns a built-in module by its ID; Policy.Find knows the modules of the instance as well.
func Find(id string) (Module, bool) { return find(All, id) }

func find(list []Module, id string) (Module, bool) {
	i := slices.IndexFunc(list, func(m Module) bool { return m.ID == id })
	if i < 0 {
		return Module{}, false
	}
	return list[i], true
}

// Policy is what the hoster set for the instance: which modules are allowed, and which of them are on by default. It
// carries the modules of the instance: the built-in ones and those the binary adds (ADR-38).
type Policy struct {
	modules []Module
	allowed map[string]bool
	on      map[string]bool
}

// ParsePolicy reads UNDERDOC_MODULES: module IDs separated by commas, each allowed and on by default, or with ":off"
// allowed but off by default. A module not named is not allowed. Empty allows every module, with its own default. Extra
// are the modules the binary adds to the built-in ones; an ID or a kind taken twice is an error.
func ParsePolicy(value string, extra ...Module) (Policy, error) {
	list, err := join(extra)
	if err != nil {
		return Policy{}, err
	}
	p := Policy{modules: list, allowed: map[string]bool{}, on: map[string]bool{}}
	if strings.TrimSpace(value) == "" {
		for _, m := range list {
			p.allowed[m.ID], p.on[m.ID] = true, m.On
		}
		return p, nil
	}
	for _, part := range strings.Split(value, ",") {
		id, state, _ := strings.Cut(strings.TrimSpace(part), ":")
		if id == "" {
			continue
		}
		if _, ok := find(list, id); !ok {
			return Policy{}, fmt.Errorf("UNDERDOC_MODULES: no module %q (there are: %s)", id, strings.Join(p.IDs(), ", "))
		}
		switch state {
		case "", "on":
			p.on[id] = true
		case "off":
			p.on[id] = false
		default:
			return Policy{}, fmt.Errorf("UNDERDOC_MODULES: %q is neither on nor off", part)
		}
		p.allowed[id] = true
	}
	return p, nil
}

// join adds the modules of the binary to the built-in ones and checks that no ID and no kind is taken twice, that no
// module takes a kind of the core, and that every kind has the form the database takes.
func join(extra []Module) ([]Module, error) {
	list := slices.Clone(All)
	kinds := map[string]string{}
	for _, k := range CoreKinds {
		kinds[k] = "the core"
	}
	groups := map[string]string{}
	for _, g := range CoreGroups {
		groups[g] = "the core"
	}
	for _, m := range All {
		for _, k := range m.Kinds {
			kinds[k.ID] = m.ID
		}
		for _, g := range m.Groups {
			groups[g.ID] = m.ID
		}
	}
	for _, m := range extra {
		if !validKind.MatchString(m.ID) {
			return nil, fmt.Errorf("module %q: an ID is 2 to 31 lower case letters, digits and -", m.ID)
		}
		if _, ok := find(list, m.ID); ok {
			return nil, fmt.Errorf("module %q: there is a module with this ID", m.ID)
		}
		for _, k := range m.Kinds {
			if !validKind.MatchString(k.ID) {
				return nil, fmt.Errorf("module %q: the kind %q is not 2 to 31 lower case letters, digits and -", m.ID, k.ID)
			}
			if by, ok := kinds[k.ID]; ok {
				return nil, fmt.Errorf("module %q: the kind %q belongs to %s", m.ID, k.ID, by)
			}
			kinds[k.ID] = m.ID
		}
		for _, g := range m.Groups {
			if !validKind.MatchString(g.ID) {
				return nil, fmt.Errorf("module %q: the group %q is not 2 to 31 lower case letters, digits and -", m.ID, g.ID)
			}
			if by, ok := groups[g.ID]; ok {
				return nil, fmt.Errorf("module %q: the group %q belongs to %s", m.ID, g.ID, by)
			}
			groups[g.ID] = m.ID
		}
		list = append(list, m)
	}
	return list, nil
}

// IDs returns the IDs of the built-in modules.
func IDs() []string { return ids(All) }

func ids(list []Module) []string {
	out := make([]string, len(list))
	for i, m := range list {
		out[i] = m.ID
	}
	return out
}

// Modules returns every module of the instance, built-in ones first. A zero policy knows the built-in ones.
func (p Policy) Modules() []Module {
	if p.modules == nil {
		return All
	}
	return p.modules
}

// IDs returns the IDs of every module of the instance.
func (p Policy) IDs() []string { return ids(p.Modules()) }

// Find returns a module of the instance by its ID.
func (p Policy) Find(id string) (Module, bool) { return find(p.Modules(), id) }

// KindOf returns the module a kind of a module belongs to; false for a kind of the core or one nobody knows.
func (p Policy) KindOf(kind string) (Module, bool) {
	for _, m := range p.Modules() {
		if slices.ContainsFunc(m.Kinds, func(k Kind) bool { return k.ID == kind }) {
			return m, true
		}
	}
	return Module{}, false
}

// Kinds returns every kind the modules of the instance add, whether they are on or not: the database must know each of
// them, so that switching a module off deletes nothing.
func (p Policy) Kinds() []Kind {
	var out []Kind
	for _, m := range p.Modules() {
		out = append(out, m.Kinds...)
	}
	return out
}

// State is a module as one user of one tenant has it.
type State struct {
	Module
	// Allowed: the hoster lets the tenant use it. On: the tenant has it switched on. Hidden: the user hides it.
	Allowed, On, Hidden bool
}

// Tenant is what a tenant and its user set: allowed is the choice of the hoster for the tenant, nil for everything the
// instance allows; on is the choice of the administrator, nil for the defaults; hidden is the choice of the user.
type Tenant struct {
	Allowed []string
	On      []string
	Hidden  []string
}

// States returns every module with its state for a tenant and a user.
func (p Policy) States(t Tenant) []State {
	out := make([]State, 0, len(p.Modules()))
	for _, m := range p.Modules() {
		s := State{Module: m}
		s.Allowed = p.allowed[m.ID] && (t.Allowed == nil || slices.Contains(t.Allowed, m.ID))
		if t.On == nil {
			s.On = s.Allowed && p.on[m.ID]
		} else {
			s.On = s.Allowed && slices.Contains(t.On, m.ID)
		}
		s.Hidden = s.On && slices.Contains(t.Hidden, m.ID)
		out = append(out, s)
	}
	return out
}

// On tells whether a module is on for a tenant.
func (p Policy) On(t Tenant, id string) bool {
	for _, s := range p.States(t) {
		if s.ID == id {
			return s.On
		}
	}
	return false
}

// IsZero tells a policy that was never read, which allows nothing.
func (p Policy) IsZero() bool { return p.allowed == nil }

// Allows tells whether the instance allows a module at all.
func (p Policy) Allows(id string) bool { return p.allowed[id] }
