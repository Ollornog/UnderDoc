// SPDX-License-Identifier: MIT

package web

import (
	"context"
	"encoding/json"
	"errors"
	"html"
	"log/slog"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/document"
	"github.com/Ollornog/UnderDoc/internal/files"
	"github.com/Ollornog/UnderDoc/internal/id"
	"github.com/Ollornog/UnderDoc/internal/module"
	"github.com/Ollornog/UnderDoc/internal/pagekind"
	"github.com/Ollornog/UnderDoc/internal/route"
	"github.com/Ollornog/UnderDoc/internal/tree"
)

// The JSON the workspace in the browser reads (ADR-16). The workspace renders everything itself, as the approved mockup
// does; these answers only carry data.

type apiUser struct {
	ID       string   `json:"id"`
	Login    string   `json:"login"`
	Name     string   `json:"name"`
	Email    string   `json:"email"`
	Groups   []string `json:"groups"`
	Initials string   `json:"initials"`
	Admin    bool     `json:"admin"`
	// Agent tells that this request did not sign in as a session (ADR-36).
	Agent bool `json:"agent"`
	// Delegate tells that the gate gives the role of the delegated administrator (T-33).
	Delegate bool `json:"delegate"`
	// Accounts tells that this person may manage accounts through the gate's account API where they may (T-33); Reset
	// that they may have the access of an account reset, as a holder of the gate's approver role.
	Accounts bool `json:"accounts"`
	Reset    bool `json:"reset"`
	// Auditor tells that the gate makes this person an auditor, who reads the whole log (T-44); never an agent.
	Auditor bool `json:"auditor"`
	// Inbox tells that this person has an inbox (T-97): signed in as a session, with the database and Documents on.
	Inbox bool `json:"inbox,omitempty"`
}

// apiNode is one object in a list: a collection, folder or page, with what lies inside it.
type apiNode struct {
	ID      string `json:"id"`
	Title   string `json:"n"`
	Kind    string `json:"t"`
	Path    string `json:"path,omitempty"`
	Private bool   `json:"private,omitempty"`
	Owner   string `json:"owner,omitempty"`
	// Access is what the whole tenant is granted on this object itself; empty when nothing is granted here (ADR-29).
	Access string `json:"access,omitempty"`
	// Breaks tells that the object takes no roles from above (ADR-29).
	Breaks bool `json:"breaks,omitempty"`
	// Mine tells the workspace that the viewer owns it, so it offers what only the owner may do. Each change checks again.
	Mine bool `json:"mine,omitempty"`
	// Role is the viewer's role on it (ADR-29): read, comment, edit, manage or owner. The workspace greys out what it
	// does not allow; each change checks again.
	Role string   `json:"role,omitempty"`
	Tags []string `json:"tags,omitempty"`
	// Width and Contents say how a document of the database is shown, where they are set (ADR-16).
	Width    string `json:"width,omitempty"`
	Contents string `json:"contents,omitempty"`
	// Template tells that a page is offered as a template for new pages (M-8).
	Template bool `json:"template,omitempty"`
	// Archived tells that a space is archived, read only until it is restored; Archive that the viewer may archive or
	// restore it: its owner or an administrator, in the browser (T-34).
	Archived bool `json:"archived,omitempty"`
	Archive  bool `json:"archive,omitempty"`
	// PageKind is the kind of a page (ADR-33): a folder shows its overview on top (T-29).
	PageKind string    `json:"kind,omitempty"`
	Kids     []apiNode `json:"kids"`
}

type apiState struct {
	User        apiUser   `json:"user"`
	Collections []apiNode `json:"collections"`
	CanCreate   bool      `json:"canCreate"`
	// CanSpaces tells that the user may make collections at the top: an administrator or a holder of the role to create
	// spaces (B-3).
	CanSpaces bool `json:"canSpaces"`
	Problems  int  `json:"problems"`
	// Modules are all modules with their state for this user (ADR-25).
	Modules []apiModule `json:"modules"`
	// Settings are the account's settings of the workspace, as the browser saved them; absent without the database.
	Settings json.RawMessage `json:"settings,omitempty"`
	// Favorites are the account's favorites it may read now (T-219); null without the database.
	Favorites []apiFavorite `json:"favorites"`
	// Recents is what the instance allows of the list of what was viewed (T-225): off, optin or on; absent without the
	// database.
	Recents string `json:"recents,omitempty"`
	// Files tells that the view Files has the database and the content store behind it (ADR-28).
	Files bool `json:"files,omitempty"`
	// PDF tells that a page saves as PDF on the server, through the Office module (ADR-37); without, the browser prints.
	PDF bool `json:"pdf,omitempty"`
	// ShareRefused are the saves of this account over SMB that a quota or the largest size turned away (ADR-30).
	ShareRefused []apiRefused `json:"shareRefused,omitempty"`
}

type apiDocument struct {
	ID          string     `json:"id"`
	Title       string     `json:"n"`
	Kind        string     `json:"t"`
	Description string     `json:"desc"`
	Tags        []string   `json:"tags"`
	Place       string     `json:"place"`
	Path        string     `json:"path"`
	Changed     string     `json:"ch"`
	Intro       string     `json:"intro"`
	Sections    [][]string `json:"secs"`
	UsedIn      []string   `json:"usedIn"`
	Links       []string   `json:"links"`
	// External are the addresses elsewhere a page of the database links to (T-204).
	External []string `json:"ext,omitempty"`
	Stable   bool     `json:"stable"`
	// Blocks, CanEdit and Owner belong to pages of the database. Blocks is there for an empty page too, as [], so the
	// workspace knows it for a page of the database and offers its kind (B-6); null for anything else.
	Blocks []apiBlock `json:"blocks"`
	// Embeds lists what a page of the database embeds, for its facts panel (M-3).
	Embeds  []apiEmbed `json:"embeds,omitempty"`
	CanEdit bool       `json:"canEdit,omitempty"`
	// CanReview tells that the viewer checks and takes back what agents changed: the right to write, also where only
	// agents write (T-187).
	CanReview bool   `json:"canReview,omitempty"`
	Owner     string `json:"owner,omitempty"`
	Created   string `json:"created,omitempty"`
	// Comments counts the open comments of a page of the database, on the whole page and on its blocks, also on blocks
	// that are gone; CanComment tells whether the viewer may add some (ADR-20).
	Comments   int  `json:"comments,omitempty"`
	CanComment bool `json:"canComment,omitempty"`
	// SeenBy names who sees an object of the database and with which role, for its facts panel (ADR-29).
	SeenBy []string `json:"seenBy,omitempty"`
	// PageKind is the kind of a page of the database and Audience the side it sets (T-20, ADR-33); Findings are the
	// writing rules it breaks, for whoever may change it.
	PageKind string             `json:"kind,omitempty"`
	Audience string             `json:"audience,omitempty"`
	Findings []pagekind.Finding `json:"findings,omitempty"`
	// Removed are the blocks agents took out of human documentation that nobody checked, Checked the last check of the
	// page, MaintainedByAI that the page is agent documentation, said once for the whole page (ADR-33).
	Removed        []apiRemoved `json:"removed,omitempty"`
	Checked        *apiChecked  `json:"checked,omitempty"`
	MaintainedByAI bool         `json:"maintainedByAI,omitempty"`
	// Archived tells that the object lies in an archived space, or is one, so it is read only; Archive that the viewer
	// may archive or restore the space it is (T-34).
	Archived bool `json:"archived,omitempty"`
	Archive  bool `json:"archive,omitempty"`
	// RulesPage tells that the page is the rules page for agents (B-5); RulesFromTag, for administrators, that it is still
	// the one taken over from the tag rules, not confirmed yet (B-6).
	RulesPage    bool `json:"rulesPage,omitempty"`
	RulesFromTag bool `json:"rulesFromTag,omitempty"`
	// Auto are the automatic sections of a page of the database, computed for the reader and never stored (T-30).
	Auto []apiAuto `json:"auto,omitempty"`
	// Fields are the fields of a page of the database (T-65, T-66), where it has some.
	Fields *db.Fields `json:"fields,omitempty"`
	// Review is the mode of a reviewed place and the proposals of agents waiting on the object (T-35).
	Review *apiReview `json:"review,omitempty"`
}

// apiEmbed is one thing a page embeds: a value (a part with a name), a part, a section, a block or a whole page.
type apiEmbed struct {
	Kind  string `json:"kind"`
	Name  string `json:"name,omitempty"`
	Title string `json:"title"`
	Ref   string `json:"ref"`
	URL   string `json:"url"`
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

// gaveUp tells that the client gave the request up, as a reload of the page does (B-45): what fails then fails for that,
// and is no error of the server. A deadline that passed is one, and stays an error.
func gaveUp(ctx context.Context) bool { return errors.Is(ctx.Err(), context.Canceled) }

// queryFailed logs a query of a request that failed: as an error, unless the client gave the request up, which the line
// of the request then says once (B-45, accessLog).
func (h *handler) queryFailed(ctx context.Context, msg string, err error) {
	if !gaveUp(ctx) {
		h.log.Error(msg, slog.String("error", err.Error()))
	}
}

// folderID marks a folder of the folder source, so it can never clash with the ID of a document.
func folderID(path string) string { return "f:" + path }

// apiState returns who is signed in and every collection with its tree: those of the database first, then the folders
// at the top of the folder source, and the pages directly in its root as "Home".
func (h *handler) apiState(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user, _ := account.From(ctx)
	lib := h.library(r.Context())
	modules := h.moduleStates(r)
	documents := slices.ContainsFunc(modules, func(m module.State) bool { return m.ID == module.Documents && m.On && !m.Hidden })
	if !documents {
		// Switched off or hidden: no entry of Documents in the workspace (ADR-25).
		lib = h.noFolder
	}
	state := apiState{
		User: apiUser{ID: user.ID, Login: user.Login, Name: user.Name, Email: user.Email, Groups: user.Groups, Initials: user.Initials(),
			Admin: user.Admin, Agent: user.Agent(), Delegate: user.Delegate && user.Has(account.PermAccounts),
			Accounts: h.accountsOn() && personAtWork(user), Reset: h.mayReset(user), Auditor: user.Has(account.PermAudit),
			Inbox: h.options.DB != nil && documents && user.AuthKind == account.AuthSession && !user.Agent()},
		CanCreate: h.options.DB != nil && documents,
		CanSpaces: h.options.DB != nil && documents && (user.Admin || user.Spaces) && !user.Agent(),
		Problems:  len(lib.Problems()),
		Files: h.options.DB != nil && h.options.Store != nil &&
			slices.ContainsFunc(modules, func(m module.State) bool { return m.ID == module.Files && m.On && !m.Hidden }),
		Modules: apiModules(modules, h.language(r)),
	}
	if _, ok := h.options.Office.(files.HTMLConverter); ok && h.options.DB != nil {
		state.PDF = true
	}
	if h.options.Share != nil && h.options.DB != nil {
		if refused := h.refusedOf(r.Context(), user.ID); len(refused) > 0 {
			state.ShareRefused = refused
		}
	}
	if state.User.Groups == nil {
		state.User.Groups = []string{}
	}
	if h.options.DB != nil {
		var collections []db.Object
		var err error
		if documents {
			collections, err = h.options.DB.Collections(ctx, user.ID)
		}
		if err != nil {
			h.queryFailed(ctx, "collections failed", err)
		}
		// The archive (T-34) comes only when asked for, after the others.
		if documents && err == nil && r.URL.Query().Get("archive") == "1" {
			var archived []db.Object
			archived, err = h.options.DB.ArchivedSpaces(ctx, user.ID)
			if err != nil {
				h.queryFailed(ctx, "archive failed", err)
			}
			collections = append(collections, slices.DeleteFunc(archived, func(o db.Object) bool { return o.Area != db.AreaDocs })...)
		}
		if len(collections) > 0 && !gaveUp(ctx) {
			if state.Collections, err = h.databaseTree(r, collections); err != nil {
				h.queryFailed(ctx, "tree failed", err)
			}
		}
		state.Recents = string(h.options.DB.RecentsMode())
		if !gaveUp(ctx) {
			if state.Settings, err = h.options.DB.Settings(ctx, user.ID); err != nil {
				h.queryFailed(ctx, "settings failed", err)
			}
		}
		if !gaveUp(ctx) {
			if state.Favorites, err = h.favorites(r, user.ID); err != nil {
				h.queryFailed(ctx, "favorites failed", err)
			}
		}
	}
	// A request the client gave up, as a reload of the page does, gets no answer; the line of the request says so (B-45).
	if gaveUp(ctx) {
		return
	}
	root := lib.Tree().Root()
	if len(root.Documents) > 0 {
		home := apiNode{ID: folderID(""), Title: homeLabel, Kind: "collection", Path: "the folder"}
		for _, docID := range root.Documents {
			home.Kids = append(home.Kids, documentNode(lib.Document, docID))
		}
		state.Collections = append(state.Collections, home)
	}
	for _, sub := range root.Folders {
		node := folderNode(lib.Document, sub)
		node.Kind = "collection"
		state.Collections = append(state.Collections, node)
	}
	if state.Collections == nil {
		state.Collections = []apiNode{}
	}
	writeJSON(w, http.StatusOK, state)
}

// treeDepth is how deep the tree of the workspace goes below a collection at the top: what lies deeper shows in its
// parent, not in the tree.
const treeDepth = 9

// databaseNode is one object of the database with what lies in it, for the answer of a change.
func (h *handler) databaseNode(r *http.Request, o db.Object) apiNode {
	nodes, err := h.databaseTree(r, []db.Object{o})
	if err != nil {
		h.queryFailed(r.Context(), "tree failed", err)
		return apiNode{ID: o.ID, Title: o.Title, Kind: o.Kind, Kids: []apiNode{}}
	}
	return nodes[0]
}

// databaseTree builds objects of the database with what lies in them, down to treeDepth, from a fixed number of queries
// whatever their number (B-44): one for each level, then one for the roles, one for the names of the owners and one for
// the right to archive the spaces among them. Every query checks the rights in the database, as the walk object by
// object did.
func (h *handler) databaseTree(r *http.Request, tops []db.Object) ([]apiNode, error) {
	ctx := r.Context()
	user, _ := account.From(ctx)
	// What belongs to a module that is off or hidden for the person shows nowhere in the workspace (ADR-38).
	shown := h.kindsShown(ctx)
	kids := map[string][]db.Object{}
	every := slices.Clone(tops)
	level := tops
	for depth := 0; depth < treeDepth && len(level) > 0; depth++ {
		parents := make([]string, 0, len(level))
		for _, o := range level {
			parents = append(parents, o.ID)
		}
		children, err := h.options.DB.ChildrenOf(ctx, parents, user.ID)
		if err != nil {
			return nil, err
		}
		var next []db.Object
		for _, o := range level {
			for _, c := range children[o.ID] {
				if shown(c.Kind) {
					kids[o.ID] = append(kids[o.ID], c)
					next = append(next, c)
				}
			}
		}
		every = append(every, next...)
		level = next
	}
	ids, owners, spaces := make([]string, 0, len(every)), []string{}, []string{}
	for _, o := range every {
		ids = append(ids, o.ID)
		if !slices.Contains(owners, o.Owner) {
			owners = append(owners, o.Owner)
		}
	}
	for _, o := range tops {
		if o.Parent == "" && o.Kind == db.KindCollection && !o.Private {
			spaces = append(spaces, o.ID)
		}
	}
	roles, err := h.options.DB.Roles(ctx, ids, user.ID)
	if err != nil {
		return nil, err
	}
	names, err := h.options.DB.AccountNames(ctx, owners)
	if err != nil {
		return nil, err
	}
	archive, err := h.options.DB.MayArchiveSpaces(ctx, spaces, h.actor(r))
	if err != nil {
		return nil, err
	}
	var node func(o db.Object) apiNode
	node = func(o db.Object) apiNode {
		owner, known := names[o.Owner]
		if !known {
			owner = o.Owner
		}
		n := apiNode{ID: o.ID, Title: o.Title, Kind: o.Kind, Private: o.Private, Owner: owner, Access: o.Access, Breaks: o.Breaks,
			Mine: o.Owner == user.ID, Role: roles[o.ID], Tags: o.Tags, Width: o.Width, Contents: o.Contents, Template: o.Template,
			Archived: o.Archived, PageKind: o.PageKind, Kids: []apiNode{}}
		for _, c := range kids[o.ID] {
			n.Kids = append(n.Kids, node(c))
		}
		return n
	}
	out := make([]apiNode, 0, len(tops))
	for _, o := range tops {
		n := node(o)
		n.Archive = archive[o.ID]
		out = append(out, n)
	}
	return out, nil
}

func folderNode(get func(document.ID) (*document.Document, bool), folder *tree.Folder) apiNode {
	node := apiNode{ID: folderID(folder.Path), Title: folder.Name, Kind: "folder", Path: folder.Path + "/", Kids: []apiNode{}}
	for _, sub := range folder.Folders {
		node.Kids = append(node.Kids, folderNode(get, sub))
	}
	for _, docID := range folder.Documents {
		node.Kids = append(node.Kids, documentNode(get, docID))
	}
	return node
}

func documentNode(get func(document.ID) (*document.Document, bool), docID document.ID) apiNode {
	doc, _ := get(docID)
	return apiNode{ID: string(docID), Title: doc.Title, Kind: "page", Path: doc.Source, Kids: []apiNode{}}
}

var (
	h2Start = regexp.MustCompile(`<h2[\s>]`)
	tag     = regexp.MustCompile(`<[^>]*>`)
)

// splitSections cuts a rendered page at its second-level headings: the text before the first one, and each heading with
// what follows it. The workspace builds its contents, its source view and its counts from these parts, as the mockup does.
func splitSections(body string) (string, [][]string) {
	starts := h2Start.FindAllStringIndex(body, -1)
	if len(starts) == 0 {
		return body, [][]string{}
	}
	intro := body[:starts[0][0]]
	sections := make([][]string, 0, len(starts))
	for i, start := range starts {
		end := len(body)
		if i+1 < len(starts) {
			end = starts[i+1][0]
		}
		part := body[start[0]:end]
		close := strings.Index(part, "</h2>")
		if close < 0 {
			continue
		}
		title := html.UnescapeString(tag.ReplaceAllString(part[:close], ""))
		sections = append(sections, []string{strings.TrimSpace(title), part[close+len("</h2>"):]})
	}
	return intro, sections
}

// apiFacts are the facts of a collection or folder of the database for the details panel (B-55).
type apiFacts struct {
	Path    string   `json:"path"`
	Changed string   `json:"ch"`
	Created string   `json:"created"`
	SeenBy  []string `json:"seenBy"`
}

// apiFactsOf answers what the details panel says about a collection or folder. Looking at the details is no opening, so
// it writes nothing to the log of access, and it must stay unable to hide one: it gives no content and answers for no
// other kind, so a page can only be read where reading is logged.
func (h *handler) apiFactsOf(w http.ResponseWriter, r *http.Request) {
	if h.options.DB == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "this needs the database"})
		return
	}
	user, _ := account.From(r.Context())
	o, err := h.options.DB.Object(r.Context(), r.PathValue("id"), user.ID)
	if err == nil && o.Kind != db.KindCollection && o.Kind != db.KindFolder {
		err = db.ErrNotFound
	}
	if h.failed(w, err, "facts") {
		return
	}
	writeJSON(w, http.StatusOK, apiFacts{Path: "not a file, lives in the database", Changed: stamp(o.Changed),
		Created: stamp(o.Created), SeenBy: h.seenBy(r, o)})
}

// apiDocument returns one page of the folder source with its parts, place and links, or a collection of the database.
func (h *handler) apiDocument(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user, _ := account.From(ctx)
	objectID := r.PathValue("id")
	if h.options.DB != nil && id.Valid(objectID) {
		o, err := h.options.DB.Object(ctx, objectID, user.ID)
		// An object of a module that is off is gone, as its module is (ADR-38).
		if err == nil && !h.kindOn(ctx, o.Kind) {
			err = db.ErrNotFound
		}
		if err == nil {
			h.noteOpen(r, o)
		}
		if err == nil && db.HasBlocks(o.Kind) {
			h.pageDocument(w, r, o)
			return
		}
		if err == nil {
			writeJSON(w, http.StatusOK, apiDocument{ID: o.ID, Title: o.Title, Kind: o.Kind, Description: o.Description, Tags: tagList(o.Tags),
				Path: "not a file, lives in the database", Changed: stamp(o.Changed), Intro: "", Sections: [][]string{},
				UsedIn: []string{}, Links: []string{}, Stable: true, Owner: h.options.DB.AccountName(ctx, o.Owner), Created: stamp(o.Created), SeenBy: h.seenBy(r, o),
				Archived: h.inArchive(r, o), Archive: o.Parent == "" && h.mayArchive(r, o), Review: h.reviewOf(r, o)})
			return
		}
		if !errors.Is(err, db.ErrNotFound) {
			h.queryFailed(r.Context(), "object failed", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
			return
		}
	}
	lib := h.library(r.Context())
	doc, ok := lib.Document(document.ID(objectID))
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "no such page"})
		return
	}
	folder, _ := lib.Tree().Location(doc.ID)
	var place []string
	if folder != nil {
		for _, f := range tree.Ancestors(folder)[1:] {
			place = append(place, f.Name)
		}
	}
	if len(place) == 0 {
		place = []string{homeLabel}
	}
	intro, sections := splitSections(withoutFirstHeading(brokenIn(h.language(r), h.noPasswords(r, doc.HTML)), doc.StartsWithTitle))
	answer := apiDocument{ID: string(doc.ID), Title: doc.Title, Kind: "page", Description: doc.Description, Tags: doc.Tags,
		Place: strings.Join(place, " › "), Path: doc.Source, Changed: stamp(doc.Modified), Intro: intro, Sections: sections,
		UsedIn: []string{}, Links: []string{}, Stable: doc.Stable}
	if answer.Tags == nil {
		answer.Tags = []string{}
	}
	for _, other := range doc.Backlinks {
		if d, ok := lib.Document(other); ok {
			answer.UsedIn = append(answer.UsedIn, d.Title)
		}
	}
	for _, other := range doc.Links {
		if d, ok := lib.Document(other); ok {
			answer.Links = append(answer.Links, d.Title)
		}
	}
	writeJSON(w, http.StatusOK, answer)
}

// apiCreateCollection makes a collection, from the workspace, and answers with it.
func (h *handler) apiCreateCollection(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Title  string `json:"title"`
		Parent string `json:"parent"`
	}
	user, ok := h.change(w, r, 8<<10, &in)
	if !ok {
		return
	}
	created, err := h.options.DB.CreateCollection(r.Context(), user, in.Title, in.Parent)
	if h.failed(w, err, "collection") {
		return
	}
	h.noteMade(r, created.ID)
	writeJSON(w, http.StatusCreated, apiNode{ID: created.ID, Title: created.Title, Kind: created.Kind, Kids: []apiNode{}, Path: route.Object(created.ID)})
}

// apiRename gives an object of the database a new title.
func (h *handler) apiRename(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Title string `json:"title"`
	}
	user, ok := h.change(w, r, 8<<10, &in)
	if !ok {
		return
	}
	o, err := h.options.DB.Rename(r.Context(), r.PathValue("id"), user.ID, in.Title)
	if h.failed(w, err, "rename") {
		return
	}
	writeJSON(w, http.StatusOK, apiNode{ID: o.ID, Title: o.Title, Kind: o.Kind, Kids: []apiNode{}})
}

// tagList is never null in JSON.
func tagList(tags []string) []string {
	if tags == nil {
		return []string{}
	}
	return tags
}

// apiTags gives an object of the database its tags, as a whole list.
func (h *handler) apiTags(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Tags []string `json:"tags"`
	}
	user, ok := h.change(w, r, 8<<10, &in)
	if !ok {
		return
	}
	o, err := h.options.DB.SetTags(r.Context(), r.PathValue("id"), user.ID, in.Tags)
	if h.failed(w, err, "tags") {
		return
	}
	writeJSON(w, http.StatusOK, map[string][]string{"tags": tagList(o.Tags)})
}

// apiFileTags gives a file its tags (T-101), as apiTags does, under the module Files: a file is tagged where Documents
// is off too.
func (h *handler) apiFileTags(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Tags []string `json:"tags"`
	}
	user, ok := h.change(w, r, 8<<10, &in)
	if !ok {
		return
	}
	o, err := h.options.DB.Object(r.Context(), r.PathValue("id"), user.ID)
	if err == nil && o.Kind != db.KindFile {
		err = db.ErrNotFound
	}
	if err == nil {
		o, err = h.options.DB.SetTags(r.Context(), o.ID, user.ID, in.Tags)
	}
	if h.failed(w, err, "tags") {
		return
	}
	writeJSON(w, http.StatusOK, map[string][]string{"tags": tagList(o.Tags)})
}

// apiDescription sets the description of an object (T-37): one line, at most 120 characters, shown on top of a page and
// read by agents; who may change the object sets it.
func (h *handler) apiDescription(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Description string `json:"description"`
	}
	user, ok := h.change(w, r, 2<<10, &in)
	if !ok {
		return
	}
	o, err := h.options.DB.SetDescription(r.Context(), r.PathValue("id"), user.ID, in.Description)
	if h.failed(w, err, "description") {
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"description": o.Description})
}

// apiFields sets the fields of a page (T-65, T-66): category, by, plus and status, and the files of its network plan by
// their address; who may change the page sets them, all at once, an empty one removes it.
func (h *handler) apiFields(w http.ResponseWriter, r *http.Request) {
	var in db.Fields
	// All fields at their longest in the longest UTF-8 and escaped: 500 people of plus are the most of it (B-19).
	user, ok := h.change(w, r, 256<<10, &in)
	if !ok {
		return
	}
	for _, f := range []*string{&in.NetPlan, &in.NetPlanTarget} {
		v, err := planAddress(*f)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		*f = v
	}
	lists, err := listsAddress(in.Lists)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	in.Lists = lists
	f, err := h.options.DB.SetPageFields(r.Context(), r.PathValue("id"), user.ID, in)
	if h.failed(w, err, "fields") {
		return
	}
	writeJSON(w, http.StatusOK, f)
}

// listsAddress reads what an overview lists (B-19) as people write it: here, or a folder by its address as planAddress
// reads one, which it gives as `underdoc:<id>`.
func listsAddress(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" || strings.EqualFold(s, db.ListsHere) {
		return strings.ToLower(s), nil
	}
	ref, err := parseRef(s)
	if err != nil || ref.Folder != "" || ref.FilePage != 0 || ref.Address.Block != "" || ref.Address.Object == "" {
		return "", errors.New("lists is here, or a folder by its address, such as underdoc:<id>")
	}
	return uriScheme + ref.Address.Object, nil
}

// planAddress reads the address of the file of a network plan as people write it (`underdoc:<id>`, `/o/<id>`, the ID
// alone, `file:<name>`) and gives it as the fields keep it: `underdoc:<id>`, or `file:<name>` as it is.
func planAddress(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" || strings.HasPrefix(s, "file:") {
		return s, nil
	}
	ref, err := parseRef(s)
	if err != nil || ref.Folder != "" || ref.FilePage != 0 || ref.Address.Block != "" || ref.Address.Object == "" {
		return "", errors.New("the file of a network plan is named by its address, such as underdoc:<id>")
	}
	return uriScheme + ref.Address.Object, nil
}

// apiView keeps how a document of the database is shown: its width, where its contents show, or both (ADR-16).
func (h *handler) apiView(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Width    *string `json:"width"`
		Contents *string `json:"contents"`
	}
	user, ok := h.change(w, r, 1<<10, &in)
	if !ok {
		return
	}
	o, err := h.options.DB.SetView(r.Context(), r.PathValue("id"), user.ID, in.Width, in.Contents)
	if h.failed(w, err, "view") {
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"width": o.Width, "contents": o.Contents})
}

// apiUses says, before deleting, where an object or anything below it is embedded from outside of it.
func (h *handler) apiUses(w http.ResponseWriter, r *http.Request) {
	if h.options.DB == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "this needs the database"})
		return
	}
	user, _ := account.From(r.Context())
	if _, err := h.options.DB.Object(r.Context(), r.PathValue("id"), user.ID); h.failed(w, err, "uses") {
		return
	}
	if target := r.URL.Query().Get("ref"); target != "" {
		h.usesOf(w, r, r.PathValue("id"), target)
		return
	}
	titles, hidden, err := h.options.DB.Uses(r.Context(), r.PathValue("id"), user.ID)
	if h.failed(w, err, "uses") {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"usedIn": titles, "hidden": hidden})
}

// stamp writes a moment for the browser: in UTC, as RFC 3339. The browser shows it in the time zone of its device, so the
// server needs to know none (2026-11-09).
func stamp(t time.Time) string { return t.UTC().Format(time.RFC3339) }
