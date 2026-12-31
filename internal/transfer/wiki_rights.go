// SPDX-License-Identifier: MIT

package transfer

import (
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"
	"time"

	"go.yaml.in/yaml/v4"

	"github.com/Ollornog/UnderDoc/internal/db"
)

// The rights of a team wiki (T-28, docs/export.md#rights-of-a-wiki): its repositories do not hold them, so they come in
// WikiRights beside the manifest. People are named by the code the wiki uses and bound by the lasting ID of the gate
// (Remote-Id) alone; a name never stands in for one. Roles map onto the presets of UnderDoc (docs/rights.md): owner →
// owner, moderators and groups that manage → Members, write → Edit, read → Read, everyone → the tenant. A rule on a path
// stands alone, as in the wiki: the import breaks the inheritance there and writes the rights in full, from the roles of
// the space, never from a rule further out.

type wikiRights struct {
	Format int                        `yaml:"format"`
	People map[string]wikiPerson      `yaml:"people,omitempty"`
	Groups []wikiGroup                `yaml:"groups,omitempty"`
	Spaces map[string]wikiSpaceRights `yaml:"spaces,omitempty"`
	// Authors maps the mail address of an author in Git to the code of a person (T-109), so the versions of the history
	// show the name the person has; it gives no right.
	Authors map[string]string `yaml:"authors,omitempty"`
}

type wikiPerson struct {
	ID   string `yaml:"id"`
	Name string `yaml:"name,omitempty"`
	// Login makes the account of a person who has none yet, in the import, bound to its id before the first sign-in
	// (T-189); the gate brings the login and the name of the person at that sign-in.
	Login   string `yaml:"login,omitempty"`
	Locked  bool   `yaml:"locked,omitempty"`
	Invited string `yaml:"invited,omitempty"`
	Admin   bool   `yaml:"admin,omitempty"`
}

type wikiGroup struct {
	ID       string   `yaml:"id"`
	Name     string   `yaml:"name"`
	Parent   string   `yaml:"parent,omitempty"`
	Leaders  []string `yaml:"leaders,omitempty"`
	Members  []string `yaml:"members,omitempty"`
	Archived string   `yaml:"archived,omitempty"`
}

type wikiSpaceRights struct {
	Owner      string           `yaml:"owner,omitempty"`
	Moderators []string         `yaml:"moderators,omitempty"`
	Write      []string         `yaml:"write,omitempty"`
	Read       []string         `yaml:"read,omitempty"`
	Groups     []wikiGroupRight `yaml:"groups,omitempty"`
	Everyone   string           `yaml:"everyone,omitempty"`
	Paths      []wikiPathRule   `yaml:"paths,omitempty"`
}

type wikiGroupRight struct {
	Group    string `yaml:"group"`
	Role     string `yaml:"role"`
	Subteams bool   `yaml:"subteams"`
}

// wikiPathRule is the rule of the wiki on a folder or page: only these persons see it (each with the role the space
// gives them, nobody without one), these gain Edit ("*": everyone who reads there), these lose create, write and delete.
type wikiPathRule struct {
	Path     string   `yaml:"path"`
	Only     []string `yaml:"only,omitempty"`
	Write    []string `yaml:"write,omitempty"`
	ReadOnly []string `yaml:"readonly,omitempty"`
}

// Person finds the account bound to a lasting ID of the gate: its login and ID, false where none is bound.
type Person func(remoteID string) (login, accountID string, ok bool)

// roleRank orders the roles, the strongest last; a holder keeps the strongest it has.
var roleRank = []string{"", db.RoleRead, db.RoleEdit, db.RoleMembers, db.RoleManage}

func stronger(a, b string) string {
	if slices.Index(roleRank, b) > slices.Index(roleRank, a) {
		return b
	}
	return a
}

// grant is the role of one holder on an object, with what it is denied.
type grant struct {
	entry db.RightsEntry
	role  string
	deny  bool
}

// rightsReader turns the file of rights into groups, owners and entries.
type rightsReader struct {
	rights   wikiRights
	person   Person
	groupOf  map[string]string // the name in UnderDoc of each group of the wiki, by its id
	warnings []string
	warned   map[string]bool
	// Locked are the accounts the file marks locked, Admins the lasting IDs it names administrators.
	Locked, Admins []string
	// authorNames is the name of each author of Git by mail address, lower case, and authorRemote the lasting ID of the
	// person it names (readAuthors).
	authorNames, authorRemote map[string]string
	// planned are the accounts the import makes, by lasting ID: persons with a login and no account yet (T-189).
	planned map[string]db.NewAccount
}

func (r *rightsReader) warn(message string) {
	if !r.warned[message] {
		r.warned[message] = true
		r.warnings = append(r.warnings, "rights: "+message)
	}
}

// readRights reads the file of rights; an unknown format stops the import, since rights read wrong could open things.
func readRights(data []byte, person Person) (*rightsReader, error) {
	var rights wikiRights
	if err := yaml.Unmarshal(data, &rights); err != nil {
		return nil, fmt.Errorf("rights: %w", err)
	}
	if rights.Format != 1 {
		return nil, fmt.Errorf("rights: format %d is not known, only 1", rights.Format)
	}
	return newRightsReader(rights, person), nil
}

// newRightsReader reads rights already parsed: the names of the groups here, the locked accounts and the
// administrators. The export of the rights reads what it writes with it, to see that it comes back (T-58).
func newRightsReader(rights wikiRights, person Person) *rightsReader {
	r := &rightsReader{rights: rights, person: person, groupOf: map[string]string{}, warned: map[string]bool{}, planned: map[string]db.NewAccount{}}
	names := map[string]bool{}
	for _, g := range r.rights.Groups {
		name := strings.TrimSpace(g.Name)
		if name == "" || names[strings.ToLower(name)] {
			name = strings.TrimSpace(g.Name + " (" + g.ID + ")")
		}
		names[strings.ToLower(name)] = true
		r.groupOf[g.ID] = name
	}
	for _, code := range slices.Sorted(mapKeys(r.rights.People)) {
		p := r.rights.People[code]
		if p.Admin {
			r.Admins = append(r.Admins, p.ID)
		}
		if p.Locked {
			if _, accountID, ok := r.account(code); ok {
				r.Locked = append(r.Locked, accountID)
			}
		}
	}
	r.readAuthors()
	return r
}

// readAuthors reads the map of authors (T-109): the mail address of an author in Git to the code of a person of the
// wiki, so that the versions of the history show the name the person has, from people or else the login of the account
// its lasting ID binds. A mail mapped to two codes, or to a code the people do not hold, names nobody, and the warnings
// say so. It only names: the versions stay those of whoever imports, shown as imported, so no right follows from a mail
// address in Git, which anyone can write into a commit.
func (r *rightsReader) readAuthors() {
	r.authorNames, r.authorRemote = map[string]string{}, map[string]string{}
	codes := map[string][]string{}
	for mail, code := range r.rights.Authors {
		key, code := strings.ToLower(strings.TrimSpace(mail)), strings.TrimSpace(code)
		if key != "" && code != "" && !slices.Contains(codes[key], code) {
			codes[key] = append(codes[key], code)
		}
	}
	for _, key := range slices.Sorted(mapKeys(codes)) {
		found := codes[key]
		if len(found) > 1 {
			slices.Sort(found)
			r.warn(fmt.Sprintf("authors: an address is mapped to %s, it names none of them", strings.Join(found, " and ")))
			continue
		}
		code := found[0]
		p, ok := r.rights.People[code]
		if !ok {
			r.warn(fmt.Sprintf("authors: %q is not in people, it names nobody", code))
			continue
		}
		name := strings.TrimSpace(p.Name)
		if name == "" {
			if login, _, ok := r.account(code); ok {
				name = login
			}
		}
		if name == "" {
			continue
		}
		r.authorNames[key] = name
		if remote := strings.TrimSpace(p.ID); remote != "" {
			r.authorRemote[key] = remote
		}
	}
}

// sameRules tells for a space whether two of its paths lie under the same rule of paths (review of T-109): the
// deepest rule that holds for each, a folder for what lies below it, a page for itself, or none for both. A history
// follows a page only so, so no version reaches readers the rule where it lay kept it from. Without rights every path
// lies under the same rules.
func (r *rightsReader) sameRules(space string) func(a, b string) bool {
	var rules []string
	if r != nil {
		for _, rule := range r.rights.Spaces[space].Paths {
			if at := strings.ToLower(path.Clean(strings.Trim(rule.Path, "/"))); at != "." && at != "" {
				rules = append(rules, at)
			}
		}
	}
	under := func(p string) string {
		p, deepest := strings.ToLower(path.Clean(p)), ""
		for _, at := range rules {
			if (p == at || strings.HasPrefix(p, at+"/")) && len(at) > len(deepest) {
				deepest = at
			}
		}
		return deepest
	}
	return func(a, b string) bool { return under(a) == under(b) }
}

// authorName is the name a version of the Git history shows for its author: the one the map of authors gives its mail
// address, else its name in Git.
func (r *rightsReader) authorName(gitName, mail string) string {
	if r != nil {
		if name, ok := r.authorNames[strings.ToLower(strings.TrimSpace(mail))]; ok {
			return name
		}
	}
	return gitName
}

// kept is what the export of the rights needs again of the file: the code of each person with a lasting ID, and the id
// of each group by its name here.
func (r *rightsReader) kept() *keptRights {
	k := &keptRights{People: map[string]keptPerson{}, Groups: map[string]string{}}
	for _, code := range slices.Sorted(mapKeys(r.rights.People)) {
		p := r.rights.People[code]
		if remote := strings.TrimSpace(p.ID); remote != "" && k.People[remote].Code == "" {
			k.People[remote] = keptPerson{Code: code, Invited: p.Invited}
		}
	}
	for id, name := range r.groupOf {
		k.Groups[name] = id
	}
	// The authors by the lasting ID of their person, so the export writes them back under the code it gives.
	if len(r.authorRemote) > 0 {
		k.Authors = maps.Clone(r.authorRemote)
	}
	return k
}

// account finds the account of a code of the wiki through its lasting ID; each code that finds none is named.
func (r *rightsReader) account(code string) (string, string, bool) {
	remote := strings.TrimSpace(r.rights.People[code].ID)
	if remote == "" {
		r.warn(fmt.Sprintf("%q has no id in people, it gets nothing", code))
		return "", "", false
	}
	if login, accountID, ok := r.bound(code, remote); ok {
		return login, accountID, true
	}
	r.warn(fmt.Sprintf("%q: no account is bound to its id and it has no login to make one, it gets nothing (underdoc account add)", code))
	return "", "", false
}

// bound finds the account of a lasting ID, or plans the one the import makes for a person with a login (T-189): it stands
// for its ID until the import made it (db.NewAccountRef).
func (r *rightsReader) bound(code, remote string) (string, string, bool) {
	if r.person != nil {
		if login, accountID, ok := r.person(remote); ok {
			return login, accountID, true
		}
	}
	if n, ok := r.planned[remote]; ok {
		return n.Login, db.NewAccountRef(remote), true
	}
	p := r.rights.People[code]
	login := strings.TrimSpace(p.Login)
	if login == "" || r.person == nil {
		return "", "", false
	}
	r.planned[remote] = db.NewAccount{RemoteID: remote, Login: login, Name: strings.TrimSpace(p.Name)}
	return login, db.NewAccountRef(remote), true
}

// newAccounts are the accounts the import makes, by lasting ID.
func (r *rightsReader) newAccounts() []db.NewAccount {
	var out []db.NewAccount
	for _, remote := range slices.Sorted(mapKeys(r.planned)) {
		out = append(out, r.planned[remote])
	}
	return out
}

// groups are the local groups the file names, in an order that puts each parent before its children.
func (r *rightsReader) groups() []db.ImportedGroup {
	byID := map[string]wikiGroup{}
	for _, g := range r.rights.Groups {
		byID[g.ID] = g
	}
	var out []db.ImportedGroup
	done := map[string]bool{}
	var add func(g wikiGroup, depth int)
	add = func(g wikiGroup, depth int) {
		if done[g.ID] || depth > len(byID) {
			return
		}
		done[g.ID] = true
		parent := ""
		if g.Parent != "" {
			if p, ok := byID[g.Parent]; ok {
				add(p, depth+1)
				parent = r.groupOf[g.Parent]
			} else {
				r.warn(fmt.Sprintf("group %q: its parent %q is not in the file, it goes inside nothing", g.ID, g.Parent))
			}
		}
		ig := db.ImportedGroup{Name: r.groupOf[g.ID], Description: "", Parent: parent, Archived: strings.TrimSpace(g.Archived) != ""}
		if ig.Archived {
			// Archived since that day where it names one, so the export writes the same day back.
			if on, err := time.ParseInLocation(time.DateOnly, strings.TrimSpace(g.Archived), berlin()); err == nil {
				ig.ArchivedOn = on
			}
		}
		for _, list := range []struct {
			codes []string
			to    *[]string
		}{{g.Leaders, &ig.Admins}, {g.Members, &ig.Members}} {
			for _, code := range list.codes {
				if _, accountID, ok := r.account(code); ok {
					*list.to = append(*list.to, accountID)
				}
			}
		}
		out = append(out, ig)
	}
	for _, g := range r.rights.Groups {
		add(g, 0)
	}
	return out
}

// inGroup tells whether a code is a leader or member of a group of the file, or, where subteams holds, of a group inside
// it.
func (r *rightsReader) inGroup(code, groupID string, subteams bool) bool {
	for _, g := range r.rights.Groups {
		switch {
		case g.ID == groupID && (slices.Contains(g.Leaders, code) || slices.Contains(g.Members, code)):
			return true
		case subteams && g.Parent == groupID && g.ID != groupID && r.inGroup(code, g.ID, true):
			return true
		}
	}
	return false
}

func groupRole(role string) (string, bool) {
	switch role {
	case "manage":
		return db.RoleMembers, true
	case "write":
		return db.RoleEdit, true
	case "read":
		return db.RoleRead, true
	}
	return "", false
}

// spaceRoles reads the roles of a space: persons by code, groups by id, and the role of everyone.
type spaceRoles struct {
	persons  map[string]string
	groups   map[string]wikiGroupRight
	everyone string
}

func (r *rightsReader) roles(key string, sr wikiSpaceRights) spaceRoles {
	out := spaceRoles{persons: map[string]string{}, groups: map[string]wikiGroupRight{}}
	for _, list := range []struct {
		codes []string
		role  string
	}{{sr.Read, db.RoleRead}, {sr.Write, db.RoleEdit}, {sr.Moderators, db.RoleMembers}} {
		for _, code := range list.codes {
			out.persons[code] = stronger(out.persons[code], list.role)
		}
	}
	for _, g := range sr.Groups {
		role, ok := groupRole(g.Role)
		if !ok || r.groupOf[g.Group] == "" {
			r.warn(fmt.Sprintf("space %s: group %q with role %q is not a group of the file with manage, write or read, it gets nothing", key, g.Group, g.Role))
			continue
		}
		g.Role = stronger(out.groups[g.Group].Role, role)
		out.groups[g.Group] = g
	}
	switch strings.TrimSpace(sr.Everyone) {
	case "":
	case "read":
		out.everyone = db.RoleRead
	case "write":
		out.everyone = db.RoleEdit
	default:
		r.warn(fmt.Sprintf("space %s: everyone %q is not read or write, everyone gets nothing", key, sr.Everyone))
	}
	return out
}

// effective is the strongest role a person has on a space: directly, through a group, or as everyone.
func (r *rightsReader) effective(code string, roles spaceRoles) string {
	role := stronger(roles.persons[code], roles.everyone)
	for id, g := range roles.groups {
		if r.inGroup(code, id, g.Subteams) {
			role = stronger(role, g.Role)
		}
	}
	return role
}

// entries writes the grants of an object as entries, persons and groups in a fixed order.
func (r *rightsReader) entries(persons map[string]*grant, groups map[string]*grant) []db.RightsEntry {
	var out []db.RightsEntry
	for _, set := range []map[string]*grant{persons, groups} {
		for _, k := range slices.Sorted(mapKeys(set)) {
			g := set[k]
			e := g.entry
			if g.role != "" {
				e.Allow = db.PresetActions(g.role)
			}
			if g.deny {
				e.Allow = slices.DeleteFunc(e.Allow, func(a string) bool { return a == db.ActCreate || a == db.ActWrite || a == db.ActDelete })
				e.Deny = []string{db.ActCreate, db.ActWrite, db.ActDelete}
			}
			if len(e.Allow)+len(e.Deny) > 0 {
				out = append(out, e)
			}
		}
	}
	return out
}

// space gives a space its owner, its entries and the level of everyone, and every folder and page a rule names its own
// rights in full. An archived space keeps its owner only: in the wiki nobody sees it.
func (r *rightsReader) space(key string, top *db.Top, private, archived bool, byPath map[string]*db.Node, files map[string]*db.FileNode) {
	sr, ok := r.rights.Spaces[key]
	if !ok {
		if private {
			r.warn(fmt.Sprintf("space %s is private and the file names no owner of it", key))
		}
		return
	}
	switch {
	case sr.Owner == "":
		r.warn(fmt.Sprintf("space %s names no owner, whoever imports owns it", key))
	default:
		if login, _, ok := r.account(sr.Owner); ok {
			top.Owner = login
		} else {
			r.warn(fmt.Sprintf("space %s: its owner %q has no account, whoever imports owns it", key, sr.Owner))
		}
	}
	if private || archived {
		if len(sr.Moderators)+len(sr.Write)+len(sr.Read)+len(sr.Groups)+len(sr.Paths) > 0 || sr.Everyone != "" {
			why := "private"
			if !private {
				why = "archived, and nobody sees it in the wiki"
			}
			r.warn(fmt.Sprintf("space %s is %s: only its owner has it, its other rights were left out", key, why))
		}
		return
	}
	roles := r.roles(key, sr)
	base := r.base(roles)
	persons, groups := base()
	top.Node.Entries = r.entries(persons, groups)
	top.Node.Access = roles.everyone
	if top.Node.Access == "" {
		top.Node.Access = db.AccessNone
	}
	for _, rule := range sr.Paths {
		at := strings.ToLower(path.Clean(strings.Trim(rule.Path, "/")))
		var o *db.Object
		var entries *[]db.RightsEntry
		if n := byPath[at]; n != nil {
			o, entries = &n.Object, &n.Entries
		} else if f := files[at]; f != nil {
			// A rule on ablage/<folder>/<name> holds for the file of the store.
			o, entries = &f.Object, &f.Entries
		} else {
			r.warn(fmt.Sprintf("space %s: %q is no folder, page or file of the space, its rule was left out", key, rule.Path))
			continue
		}
		persons, groups, everyone := r.rule(key, rule, roles, base)
		o.Breaks, o.Access = true, everyone
		*entries = r.entries(persons, groups)
	}
}

// base gives the grants the roles of a space make, anew at each call.
func (r *rightsReader) base(roles spaceRoles) func() (map[string]*grant, map[string]*grant) {
	return func() (map[string]*grant, map[string]*grant) {
		persons, groups := map[string]*grant{}, map[string]*grant{}
		for code, role := range roles.persons {
			if login, _, ok := r.account(code); ok {
				persons[code] = &grant{entry: db.RightsEntry{Kind: db.ToPerson, Name: login, Subgroups: true}, role: role}
			}
		}
		for id, g := range roles.groups {
			groups[id] = &grant{entry: db.RightsEntry{Kind: db.ToGroup, Name: r.groupOf[id], Subgroups: g.Subteams}, role: g.Role}
		}
		return persons, groups
	}
}

// quietAccount is account without naming what finds nothing: for the authors of files, who need no account.
func (r *rightsReader) quietAccount(code string) (string, string, bool) {
	remote := strings.TrimSpace(r.rights.People[code].ID)
	if remote == "" {
		return "", "", false
	}
	return r.bound(code, remote)
}

// rule works out the rights of one rule on a path, from the roles of the space alone: first only, then readonly, and
// write only for whom readonly did not take. Each list acts only on whoever has a role on the space (it narrows, or lifts
// Read to Edit, never gives access); "*" in a list means everyone there.
func (r *rightsReader) rule(key string, rule wikiPathRule, roles spaceRoles,
	base func() (map[string]*grant, map[string]*grant)) (map[string]*grant, map[string]*grant, string) {
	persons, groups := base()
	everyone := roles.everyone
	where := fmt.Sprintf("space %s, %s", key, rule.Path)
	// person finds the grant of a code on this path, made from its role on the space where it has none of its own yet;
	// nil where the code has no role there or no account.
	person := func(code, list string) *grant {
		if g := persons[code]; g != nil {
			return g
		}
		role := r.effective(code, roles)
		if role == "" {
			r.warn(fmt.Sprintf("%s: %q has no role on the space, %s gives it nothing", where, code, list))
			return nil
		}
		login, _, ok := r.account(code)
		if !ok {
			return nil
		}
		g := &grant{entry: db.RightsEntry{Kind: db.ToPerson, Name: login, Subgroups: true}, role: role}
		persons[code] = g
		return g
	}
	if len(rule.Only) > 0 && !slices.Contains(rule.Only, "*") {
		// Only these persons see it, each with the role the space gives them.
		all := persons
		persons, groups, everyone = map[string]*grant{}, map[string]*grant{}, ""
		for _, code := range rule.Only {
			if g := all[code]; g != nil {
				persons[code] = g
				continue
			}
			person(code, "only")
		}
	}
	inside := func(code string) bool {
		return len(rule.Only) == 0 || slices.Contains(rule.Only, "*") || persons[code] != nil
	}
	// readonly marks whom it names; entries takes create, write and delete from them whatever write lifts, so readonly
	// beats write.
	readOnlyAll := slices.Contains(rule.ReadOnly, "*")
	if readOnlyAll {
		for _, set := range []map[string]*grant{persons, groups} {
			for _, g := range set {
				g.deny = true
			}
		}
		if everyone != "" {
			everyone = db.RoleRead
		}
	} else {
		for _, code := range rule.ReadOnly {
			if !inside(code) {
				continue
			}
			if g := person(code, "readonly"); g != nil {
				g.deny = true
			}
		}
	}
	switch {
	case readOnlyAll:
	case slices.Contains(rule.Write, "*"):
		for _, set := range []map[string]*grant{persons, groups} {
			for _, g := range set {
				g.role = stronger(g.role, db.RoleEdit)
			}
		}
		if everyone != "" {
			everyone = stronger(everyone, db.RoleEdit)
		}
	default:
		for _, code := range rule.Write {
			if !inside(code) {
				continue
			}
			if g := person(code, "write"); g != nil {
				g.role = stronger(g.role, db.RoleEdit)
			}
		}
	}
	return persons, groups, everyone
}
