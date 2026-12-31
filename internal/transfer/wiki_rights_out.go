// SPDX-License-Identifier: MIT

package transfer

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v4"

	"github.com/Ollornog/UnderDoc/internal/db"
)

// The export of the rights of a team wiki (T-58, docs/export.md#rights-of-a-wiki): the rights of the spaces go back
// into WikiRights in the form the import reads, so that an import of the export holds the same rights. Each space gives
// its owner and its roles; each folder, page and file whose rights differ from what it would inherit there gives a rule
// on its path. The export reads what it writes with the reader of the import and compares it with what the database
// holds: where the form cannot say it (a deny per action, a role that is no preset, a person given access on a path,
// Agents, share links, owners of single objects), it writes the nearest rights that are never wider and names it.

// held is what one holder is granted on an object: the actions it allows and denies, in the order of db.Actions, and for
// a group whether it holds for the groups inside it.
type held struct {
	allow, deny []string
	subgroups   bool
}

// holder is a person by login, a group by name, the tenant (no name) or Agents.
type holder struct{ kind, name string }

// heldSet is what every holder is granted on an object.
type heldSet map[holder]held

var tenantHolder = holder{db.ToTenant, ""}

func byAction(a, b string) int { return slices.Index(db.Actions, a) - slices.Index(db.Actions, b) }

func actionSet(actions []string) []string {
	out := slices.Clone(actions)
	slices.SortFunc(out, byAction)
	return slices.Compact(out)
}

func without(actions, minus []string) []string {
	return slices.DeleteFunc(slices.Clone(actions), func(a string) bool { return slices.Contains(minus, a) })
}

// ownRights is what an object grants by itself: the role of the tenant (access) and its entries.
func ownRights(access string, entries []db.RightsEntry) heldSet {
	h := heldSet{}
	if access != db.RoleOwner {
		if actions := db.PresetActions(access); len(actions) > 0 {
			h[tenantHolder] = held{allow: actionSet(actions)}
		}
	}
	for _, e := range entries {
		k := holder{e.Kind, e.Name}
		if e.Kind == db.ToTenant {
			k.name = ""
		}
		x := h[k]
		x.allow, x.deny = actionSet(append(x.allow, e.Allow...)), actionSet(append(x.deny, e.Deny...))
		x.subgroups = e.Kind == db.ToGroup && e.Subgroups
		h[k] = x
	}
	return h
}

// inherit is what an object holds that does not break the inheritance: per holder and action its own entry, else the
// one from above.
func inherit(above, own heldSet) heldSet {
	out := heldSet{}
	for k, v := range above {
		out[k] = v
	}
	for k, mine := range own {
		from, ok := out[k]
		if !ok {
			out[k] = mine
			continue
		}
		mentioned := append(slices.Clone(mine.allow), mine.deny...)
		out[k] = held{
			allow:     actionSet(append(without(from.allow, mentioned), mine.allow...)),
			deny:      actionSet(append(without(from.deny, mentioned), mine.deny...)),
			subgroups: mine.subgroups,
		}
	}
	return out
}

// sameHeld tells whether two holders hold the same; persons have no subgroups to tell apart.
func sameHeld(k holder, a held, aOK bool, b held, bOK bool) bool {
	if len(a.allow)+len(a.deny) == 0 {
		aOK = false
	}
	if len(b.allow)+len(b.deny) == 0 {
		bOK = false
	}
	if aOK != bOK {
		return false
	}
	return !aOK || slices.Equal(a.allow, b.allow) && slices.Equal(a.deny, b.deny) && (k.kind != db.ToGroup || a.subgroups == b.subgroups)
}

// sameRights tells whether two objects grant the same, Agents and the owner of the space aside: the denies on Agents
// are named on their own, and the owner passes every rule anyway.
func sameRights(a, b heldSet, owner string) bool {
	keys := map[holder]bool{}
	for k := range a {
		keys[k] = true
	}
	for k := range b {
		keys[k] = true
	}
	for k := range keys {
		if k.kind == db.ToAgents || k.kind == db.ToPerson && k.name == owner {
			continue
		}
		x, xOK := a[k]
		y, yOK := b[k]
		if !sameHeld(k, x, xOK, y, yOK) {
			return false
		}
	}
	return true
}

// fromImport is what the import writes for a grant set: its entries and the role of everyone.
func fromImport(everyone string, entries []db.RightsEntry) heldSet {
	return ownRights(everyone, entries)
}

var wikiCode = regexp.MustCompile(`^[A-Z][A-Z0-9]{1,11}$`)

// rightsWriter works out the file of rights.
type rightsWriter struct {
	in       *db.RightsOut
	byID     map[string]db.Account
	byLogin  map[string]db.Account
	code     map[string]string // the code of each account by its ID
	kept     keptRights
	file     wikiRights
	all      map[string]wikiPerson // every account by its code, for reading the file back
	used     map[string]bool       // the codes the file names
	groupIDs map[string]string     // the id in the file of each group it writes, by name
	written  map[string]bool       // the spaces whose rights go out beyond their owner
	warnings []string
	warned   map[string]bool
}

func (w *rightsWriter) warn(message string) {
	if !w.warned[message] {
		w.warned[message] = true
		w.warnings = append(w.warnings, "rights: "+message)
	}
}

// newRightsWriter gives every account a code: the one the wiki gave it where it came from one, else one made of its
// login, so that a new account never takes the code of another; and every group the exporter administers an id. clean
// takes out of a login and a name what must not be written.
func newRightsWriter(in *db.RightsOut, kept []*keptRights, clean func(string) string) *rightsWriter {
	w := &rightsWriter{in: in, byID: map[string]db.Account{}, byLogin: map[string]db.Account{}, code: map[string]string{},
		kept: keptRights{People: map[string]keptPerson{}, Groups: map[string]string{}}, all: map[string]wikiPerson{},
		used: map[string]bool{}, groupIDs: map[string]string{}, written: map[string]bool{}, warned: map[string]bool{},
		file: wikiRights{Format: 1, People: map[string]wikiPerson{}, Spaces: map[string]wikiSpaceRights{}}}
	for _, k := range kept {
		if k == nil {
			continue
		}
		for remote, p := range k.People {
			if _, ok := w.kept.People[remote]; !ok {
				w.kept.People[remote] = p
			}
		}
		for name, id := range k.Groups {
			if _, ok := w.kept.Groups[name]; !ok {
				w.kept.Groups[name] = id
			}
		}
		for mail, remote := range k.Authors {
			if w.kept.Authors == nil {
				w.kept.Authors = map[string]string{}
			}
			if _, ok := w.kept.Authors[mail]; !ok {
				w.kept.Authors[mail] = remote
			}
		}
	}
	taken := map[string]bool{}
	accounts := slices.Clone(in.Accounts)
	slices.SortFunc(accounts, func(a, b db.Account) int { return strings.Compare(a.Login+"\x00"+a.ID, b.Login+"\x00"+b.ID) })
	for _, a := range accounts {
		w.byID[a.ID] = a
		if _, twice := w.byLogin[a.Login]; !twice {
			w.byLogin[a.Login] = a
		}
		if a.RemoteID == "" {
			continue
		}
		if p, ok := w.kept.People[a.RemoteID]; ok && p.Code != "" && !taken[p.Code] {
			w.code[a.ID] = p.Code
			taken[p.Code] = true
		}
	}
	for _, a := range accounts {
		if w.code[a.ID] != "" {
			continue
		}
		login := clean(a.Login)
		code := madeCode(login)
		for i := 2; taken[code]; i++ {
			suffix := strconv.Itoa(i)
			base := madeCode(login)
			if len(base)+len(suffix) > 12 {
				base = base[:12-len(suffix)]
			}
			code = base + suffix
		}
		taken[code] = true
		w.code[a.ID] = code
	}
	for _, a := range accounts {
		code := w.code[a.ID]
		w.all[code] = wikiPerson{ID: a.RemoteID, Name: clean(a.Name), Locked: a.Locked, Invited: w.kept.People[a.RemoteID].Invited, Admin: a.Admin}
	}
	return w
}

// madeCode makes a code of the wiki from a login: its letters and digits in capitals, starting with a letter.
func madeCode(login string) string {
	var b strings.Builder
	for _, r := range strings.ToUpper(login) {
		if r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' && b.Len() > 0 {
			b.WriteRune(r)
		}
	}
	code := b.String()
	if len(code) > 12 {
		code = code[:12]
	}
	if !wikiCode.MatchString(code) {
		code = "P" + code
		if !wikiCode.MatchString(code) {
			code = "PX"
		}
	}
	return code
}

// codeOfLogin is the code of the account with a login, for the authors of files; empty for none.
func (w *rightsWriter) codeOfLogin(login string) string {
	if a, ok := w.byLogin[login]; ok {
		return w.code[a.ID]
	}
	return ""
}

// person reads the file back: the lasting ID of a code finds the account it is in the database.
func (w *rightsWriter) person(remote string) (string, string, bool) {
	for _, a := range w.in.Accounts {
		if a.RemoteID != "" && a.RemoteID == remote {
			return a.Login, a.ID, true
		}
	}
	return "", "", false
}

// use marks a code as named by the file.
func (w *rightsWriter) use(code string) string {
	w.used[code] = true
	return code
}

// groups writes the local groups the exporter administers, each inside its first parent the file holds.
func (w *rightsWriter) groups() {
	var out []wikiGroup
	ids := map[string]bool{}
	written := map[string]bool{}
	for _, g := range w.in.Groups {
		if g.Source == db.GroupLocal && g.Managed {
			written[g.Name] = true
		}
	}
	for _, g := range w.in.Groups {
		if !written[g.Name] {
			continue
		}
		id := w.kept.Groups[g.Name]
		if id == "" || ids[id] {
			base := wikiName(g.Name)
			id = base
			for i := 2; ids[id]; i++ {
				id = fmt.Sprintf("%s-%d", base, i)
			}
		}
		ids[id] = true
		w.groupIDs[g.Name] = id
	}
	berlinTime := berlin()
	for _, g := range w.in.Groups {
		if !written[g.Name] {
			continue
		}
		wg := wikiGroup{ID: w.groupIDs[g.Name], Name: g.Name}
		var parents []string
		for _, p := range g.Parents {
			if written[p] {
				parents = append(parents, p)
			} else {
				w.warn(fmt.Sprintf("group %q is inside %q, which the file does not hold", g.Name, p))
			}
		}
		if len(parents) > 0 {
			wg.Parent = w.groupIDs[parents[0]]
			if len(parents) > 1 {
				w.warn(fmt.Sprintf("group %q is inside %d groups, the file holds one: %q", g.Name, len(parents), parents[0]))
			}
		}
		// A leader of the file is an admin and a member (the import makes it both); an admin who is not in the group
		// reads nothing through it, and as a leader would read all of it after a round trip (review by the team server,
		// M9). The file has no such role: they stay out, named.
		var leaders []string
		for _, id := range g.Admins {
			if slices.Contains(g.Members, id) {
				leaders = append(leaders, id)
			} else if code := w.code[id]; code != "" {
				w.warn(fmt.Sprintf("group %q: %s administers it without being in it, which the file cannot say; left out", g.Name, code))
			}
		}
		for _, list := range []struct {
			accounts []string
			to       *[]string
		}{{leaders, &wg.Leaders}, {without(g.Members, leaders), &wg.Members}} {
			for _, id := range list.accounts {
				if code := w.code[id]; code != "" {
					*list.to = append(*list.to, w.use(code))
				}
			}
			slices.Sort(*list.to)
		}
		if !g.Archived.IsZero() {
			wg.Archived = g.Archived.In(berlinTime).Format("2006-01-02")
		}
		out = append(out, wg)
	}
	slices.SortFunc(out, func(a, b wikiGroup) int { return strings.Compare(a.ID, b.ID) })
	w.file.Groups = out
	for _, g := range w.in.Groups {
		if g.Source != db.GroupLocal {
			continue
		}
		if !g.Managed {
			w.warn(fmt.Sprintf("group %q is not one you administer, it stays out", g.Name))
		}
	}
}

// reader is the reader of the import over the file as it stands, with every account it could name.
func (w *rightsWriter) reader() *rightsReader {
	f := w.file
	f.People = w.all
	return newRightsReader(f, w.person)
}

// spaceOut is a space on its way into the file.
type spaceOut struct {
	ref, owner, ownerCode string
	sr                    wikiSpaceRights
	r                     *rightsReader
	roles                 spaceRoles
}

// forward is what the import makes of a rule on a path, or of the space itself where rule is nil.
func (s *spaceOut) forward(rule *wikiPathRule) heldSet {
	if rule == nil {
		persons, groups := s.r.base(s.roles)()
		return fromImport(s.roles.everyone, s.r.entries(persons, groups))
	}
	persons, groups, everyone := s.r.rule(s.ref, *rule, s.roles, s.r.base(s.roles))
	return fromImport(everyone, s.r.entries(persons, groups))
}

// bestRole is the strongest role of the form whose actions all lie in allowed: the moderators, write or read.
func bestRole(allowed []string) string {
	for _, role := range []string{db.RoleMembers, db.RoleEdit, db.RoleRead} {
		if len(without(db.PresetActions(role), allowed)) == 0 {
			return role
		}
	}
	return ""
}

// denied is every action a group or the tenant is denied on an object: such a deny may hold for any person there, so
// where one is, a grant goes out only without it, since the file has no deny to keep it. A deny of a person holds for
// that person alone, and one on Agents for no person.
func denied(h heldSet) []string {
	var out []string
	for k, v := range h {
		if k.kind == db.ToGroup || k.kind == db.ToTenant {
			out = append(out, v.deny...)
		}
	}
	return actionSet(out)
}

// spaceRights works out the owner and roles of a space from what its top holds, never wider.
func (w *rightsWriter) spaceRights(title, owner string, top heldSet) wikiSpaceRights {
	sr := wikiSpaceRights{}
	deny := denied(top)
	lists := map[string]*[]string{db.RoleRead: &sr.Read, db.RoleEdit: &sr.Write, db.RoleMembers: &sr.Moderators}
	keys := slices.SortedFunc(func(yield func(holder) bool) {
		for k := range top {
			if !yield(k) {
				return
			}
		}
	}, func(a, b holder) int { return strings.Compare(a.kind+"\x00"+a.name, b.kind+"\x00"+b.name) })
	for _, k := range keys {
		h := top[k]
		role := bestRole(without(h.allow, append(slices.Clone(h.deny), deny...)))
		switch k.kind {
		case db.ToPerson:
			a, ok := w.byLogin[k.name]
			if !ok || role == "" {
				continue
			}
			*lists[role] = append(*lists[role], w.use(w.code[a.ID]))
		case db.ToGroup:
			id := w.groupIDs[k.name]
			if id == "" {
				w.warn(fmt.Sprintf("space %s: the group %q is not in the file, its grant stays out", title, k.name))
				continue
			}
			if role == "" {
				continue
			}
			name := map[string]string{db.RoleRead: "read", db.RoleEdit: "write", db.RoleMembers: "manage"}[role]
			sr.Groups = append(sr.Groups, wikiGroupRight{Group: id, Role: name, Subteams: h.subgroups})
		case db.ToTenant:
			switch {
			case role == db.RoleEdit || role == db.RoleMembers && len(without(db.PresetActions(db.RoleEdit), h.allow)) == 0:
				sr.Everyone = "write"
			case role != "":
				sr.Everyone = "read"
			}
		}
	}
	for _, l := range lists {
		slices.Sort(*l)
	}
	slices.SortFunc(sr.Groups, func(a, b wikiGroupRight) int { return strings.Compare(a.Group, b.Group) })
	if a, ok := w.byID[owner]; ok {
		sr.Owner = w.use(w.code[a.ID])
	}
	return sr
}

// ruleModes are the ways a rule may act on everyone there, the plainest first: whether only narrows to persons, and
// whether readonly or write holds for everyone ("*").
var ruleModes = []struct{ only, readOnlyAll, writeAll bool }{
	{false, false, false}, {false, false, true}, {false, true, false}, {true, false, false}, {true, false, true}, {true, true, false},
}

// personFlags are the lists of a rule a code may stand in, the fewest first; only matters where only narrows.
var personFlags = []struct{ only, readOnly, write bool }{
	{false, false, false}, {true, false, false}, {false, false, true}, {true, false, true},
	{false, true, false}, {true, true, false}, {false, true, true}, {true, true, true},
}

// findRule finds the rule on a path whose import holds exactly what the object holds (want), or, where none does, the
// nearest one that is never wider; false for the second.
func (s *spaceOut) findRule(w *rightsWriter, at string, want heldSet) (wikiPathRule, bool) {
	// The persons a rule could name: who holds something there, and whom the space names.
	var codes []string
	for k := range want {
		if a, ok := w.byLogin[k.name]; ok && k.kind == db.ToPerson && k.name != s.owner {
			codes = append(codes, w.code[a.ID])
		}
	}
	for code := range s.roles.persons {
		if w.all[code].ID != "" {
			if login, _, ok := w.person(w.all[code].ID); ok && login != s.owner {
				codes = append(codes, code)
			}
		}
	}
	slices.Sort(codes)
	codes = slices.Compact(codes)
	loginOf := func(code string) string {
		login, _, _ := w.person(w.all[code].ID)
		return login
	}
	star := func(rule *wikiPathRule, readOnlyAll, writeAll bool) {
		if readOnlyAll {
			rule.ReadOnly = []string{"*"}
		}
		if writeAll {
			rule.Write = []string{"*"}
		}
	}
	add := func(rule *wikiPathRule, code string, only, readOnly, write bool) {
		if only {
			rule.Only = append(rule.Only, code)
		}
		if readOnly && !slices.Contains(rule.ReadOnly, "*") {
			rule.ReadOnly = append(rule.ReadOnly, code)
		}
		if write && !slices.Contains(rule.Write, "*") {
			rule.Write = append(rule.Write, code)
		}
	}
	finish := func(rule *wikiPathRule, narrow bool) {
		if narrow && len(rule.Only) == 0 {
			// Only nobody: the owner, who passes every rule anyway.
			rule.Only = []string{s.ownerCode}
		}
	}
	for _, m := range ruleModes {
		rule := wikiPathRule{Path: at}
		star(&rule, m.readOnlyAll, m.writeAll)
		ok := true
		for _, code := range codes {
			k := holder{db.ToPerson, loginOf(code)}
			goal, has := want[k]
			found := false
			for _, f := range personFlags {
				// Without narrowing, only plays no part; with it, a code outside only gets nothing, whatever else names it.
				if !m.only && f.only || m.only && !f.only && (f.readOnly || f.write) {
					continue
				}
				if m.only && !f.only {
					if found = !has || len(goal.allow)+len(goal.deny) == 0; found {
						break
					}
					continue
				}
				trial := wikiPathRule{Path: at}
				star(&trial, m.readOnlyAll, m.writeAll)
				add(&trial, code, f.only, f.readOnly, f.write)
				got, gotOK := s.forward(&trial)[k]
				if sameHeld(k, got, gotOK, goal, has) {
					add(&rule, code, f.only, f.readOnly, f.write)
					found = true
					break
				}
			}
			if !found {
				ok = false
				break
			}
		}
		if !ok {
			continue
		}
		finish(&rule, m.only)
		if sameRights(s.forward(&rule), want, s.owner) {
			return rule, true
		}
	}
	// Nothing says it exactly: in each way of acting, each person with the most the form gives that lies within what
	// they hold, less everything denied there to anyone; of the ways whose every holder stays within what it holds, the
	// one that gives the most. Narrowing to the owner alone always does.
	deny := denied(want)
	within := func(k holder, got held) bool {
		goal := want[k]
		return len(without(without(got.allow, got.deny), without(goal.allow, append(slices.Clone(goal.deny), deny...)))) == 0
	}
	best, bestGives := wikiPathRule{Path: at, Only: []string{s.ownerCode}}, -1
	for _, m := range ruleModes {
		rule := wikiPathRule{Path: at}
		star(&rule, m.readOnlyAll, m.writeAll)
		for _, code := range codes {
			k := holder{db.ToPerson, loginOf(code)}
			most, mostFlags := -1, personFlags[0]
			for _, f := range personFlags {
				if !m.only && f.only || m.only && !f.only {
					continue
				}
				trial := wikiPathRule{Path: at}
				star(&trial, m.readOnlyAll, m.writeAll)
				add(&trial, code, f.only, f.readOnly, f.write)
				got := s.forward(&trial)[k]
				if gives := len(without(got.allow, got.deny)); within(k, got) && gives > most {
					most, mostFlags = gives, f
				}
			}
			if most > 0 {
				add(&rule, code, mostFlags.only, mostFlags.readOnly, mostFlags.write)
			}
		}
		finish(&rule, m.only)
		gives, fits := 0, true
		for k, got := range s.forward(&rule) {
			if k.kind == db.ToPerson && k.name == s.owner {
				continue
			}
			if !within(k, got) {
				fits = false
				break
			}
			gives += len(without(got.allow, got.deny))
		}
		if fits && gives > bestGives {
			best, bestGives = rule, gives
		}
	}
	return best, false
}

// writeRights adds the rights of the spaces of an export to the file and gives it, or nil where nothing calls for one:
// no space came with rights, none has more than its owner, and one account owns them all.
func writeRights(in *db.RightsOut, areas []*wikiOut, single bool, clean func(string) string) (*rightsWriter, []byte, error) {
	var kept []*keptRights
	for _, a := range areas {
		kept = append(kept, a.src.Rights)
	}
	w := newRightsWriter(in, kept, clean)
	w.groups()
	called := len(w.file.Groups) > 0 && slices.ContainsFunc(kept, func(k *keptRights) bool { return k != nil })
	owners := map[string]bool{}
	for _, a := range areas {
		if a.src.Rights != nil {
			called = true
		}
		owners[a.space.Owner] = true
		w.space(a)
	}
	if len(owners) > 1 || len(w.written) > 0 {
		called = true
	}
	if single {
		if len(w.written) > 0 {
			w.warn("a wiki of one space has no file of rights: its rights beyond its owner stay out")
		}
		return w, nil, nil
	}
	if !called {
		return w, nil, nil
	}
	// Whoever administers the tenant writes every person of the wiki and every locked account as well, so a lock
	// comes back.
	if in.Admin {
		for _, a := range in.Accounts {
			if _, ofWiki := w.kept.People[a.RemoteID]; a.Locked || ofWiki && a.RemoteID != "" {
				w.use(w.code[a.ID])
			}
		}
	}
	for _, code := range slices.Sorted(mapKeys(w.used)) {
		w.file.People[code] = w.all[code]
		if w.all[code].ID == "" {
			w.warn(fmt.Sprintf("%q has no lasting ID of the gate, an import binds nobody to it", code))
		}
	}
	// The map of authors comes back for the persons the file names, under the code it gives them (T-109).
	for mail, remote := range w.kept.Authors {
		for _, a := range in.Accounts {
			if code := w.code[a.ID]; a.RemoteID == remote && w.used[code] {
				if w.file.Authors == nil {
					w.file.Authors = map[string]string{}
				}
				w.file.Authors[mail] = code
			}
		}
	}
	data, err := yaml.Marshal(w.file)
	return w, data, err
}

// space works out the rights of a space and the rules of its paths.
func (w *rightsWriter) space(a *wikiOut) {
	top := a.space
	title := a.space.Title
	ref := a.src.Ref
	if ref == "" {
		w.warn(fmt.Sprintf("space %q has no name others link it by, its rights stay out", title))
		return
	}
	s := &spaceOut{ref: ref}
	if o, ok := w.byID[top.Owner]; ok {
		s.owner, s.ownerCode = o.Login, w.code[o.ID]
	}
	topHeld := ownRights(top.Access, top.Entries)
	// The rules a space needs, worked out first, so a space whose rights the exporter does not all manage stays out.
	type ruled struct {
		id, at string
		want   heldSet
	}
	var rules []ruled
	var problems []string
	paths := map[*db.Node]string{}
	for _, n := range a.nodes {
		paths[n.n] = n.path
	}
	var walk func(n *db.Node, above, inherited heldSet)
	walk = func(n *db.Node, above, inherited heldSet) {
		for _, k := range n.Kids {
			at, placed := paths[k]
			if !placed {
				continue
			}
			mine := ownRights(k.Access, k.Entries)
			here := inherit(above, mine)
			if k.Breaks {
				here = mine
			}
			w.notes(title, at, k.ID, k.Owner, top.Owner, k.Entries, &problems)
			if !sameRights(here, inherited, s.owner) {
				rules = append(rules, ruled{id: k.ID, at: at, want: here})
			}
			// A page with children gets a directory of its name beside it, which inherits what the page inherits.
			next := here
			if k.Kind == db.KindPage {
				next = inherited
			}
			walk(k, here, next)
		}
	}
	walk(top, topHeld, topHeld)
	if a.files != nil {
		rootHeld := ownRights(a.files.Access, a.files.Entries)
		w.notes(title, "ablage", a.files.ID, "", top.Owner, a.files.Entries, &problems)
		var walkFiles func(n *db.FileNode, at string, above, inherited heldSet)
		walkFiles = func(n *db.FileNode, at string, above, inherited heldSet) {
			for _, k := range n.Kids {
				p := at + "/" + k.Title
				mine := ownRights(k.Access, k.Entries)
				here := inherit(above, mine)
				if k.Breaks {
					here = mine
				}
				w.notes(title, p, k.ID, "", top.Owner, k.Entries, &problems)
				if !sameRights(here, inherited, s.owner) {
					rules = append(rules, ruled{id: k.ID, at: p, want: here})
				}
				walkFiles(k, p, here, here)
			}
		}
		// The import gives the store what the space holds; what it holds beyond goes as rules on its folders.
		walkFiles(a.files, "ablage", rootHeld, topHeld)
	}
	w.notes(title, "", top.ID, top.Owner, top.Owner, top.Entries, &problems)
	if w.in.Manages != nil {
		// A person exports a space only where they manage all of it and administer every group it names: leaving a rule
		// or the members of a group out would open it wider on the way back.
		foreign := func(h heldSet) bool {
			for k := range h {
				if k.kind == db.ToGroup && w.groupIDs[k.name] == "" {
					return true
				}
			}
			return false
		}
		if !w.in.Manages(top.ID) || foreign(topHeld) || slices.ContainsFunc(rules, func(r ruled) bool { return !w.in.Manages(r.id) || foreign(r.want) }) {
			w.warn(fmt.Sprintf("space %s: you do not manage all of it and every group it names, its rights stay out", title))
			return
		}
	}
	for _, p := range problems {
		w.warn(p)
	}
	if top.Private || top.Archived {
		s.sr.Owner = w.use(s.ownerCode)
		w.file.Spaces[ref] = s.sr
		if len(topHeld)+len(rules) > 0 {
			why := "private"
			if !top.Private {
				why = "archived, and nobody sees it in the wiki"
			}
			w.warn(fmt.Sprintf("space %s is %s: only its owner goes out", title, why))
		}
		return
	}
	s.sr = w.spaceRights(title, top.Owner, topHeld)
	s.r = w.reader()
	s.roles = s.r.roles(ref, s.sr)
	if !sameRights(s.forward(nil), topHeld, s.owner) {
		w.warn(fmt.Sprintf("space %s: what it grants is finer than the file can say (a deny, a role that is no preset of the wiki, a group not in the file), it goes out narrower", title))
	}
	for _, r := range rules {
		rule, exact := s.findRule(w, r.at, r.want)
		if !exact {
			w.warn(fmt.Sprintf("space %s, %s: its rights are finer than a rule can say (a person given access there, a deny, a role that is no preset), it goes out narrower", title, r.at))
		}
		for _, list := range [][]string{rule.Only, rule.ReadOnly, rule.Write} {
			for _, code := range list {
				if code != "*" {
					w.use(code)
				}
			}
		}
		s.sr.Paths = append(s.sr.Paths, rule)
	}
	w.file.Spaces[ref] = s.sr
	if len(s.sr.Moderators)+len(s.sr.Write)+len(s.sr.Read)+len(s.sr.Groups)+len(s.sr.Paths) > 0 || s.sr.Everyone != "" {
		w.written[ref] = true
	}
}

// notes names what an object holds that the file has no place for: denies on Agents, share links, and for a folder or
// page an owner of its own (the author of a file goes out in the list of its store).
func (w *rightsWriter) notes(title, at, id, owner, spaceOwner string, entries []db.RightsEntry, problems *[]string) {
	where := "space " + title
	if at != "" {
		where += ", " + at
	}
	if slices.ContainsFunc(entries, func(e db.RightsEntry) bool { return e.Kind == db.ToAgents }) {
		*problems = append(*problems, where+": the denies on Agents are not in the file")
	}
	if n := w.in.Links[id]; n > 0 {
		*problems = append(*problems, fmt.Sprintf("%s: %d share links are not in the file", where, n))
	}
	if owner != "" && owner != spaceOwner && at != "" {
		login := owner
		if a, ok := w.byID[owner]; ok {
			login = a.Login
		}
		*problems = append(*problems, fmt.Sprintf("%s: owned by %s, the file knows only the owner of the space", where, login))
	}
}
