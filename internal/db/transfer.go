// SPDX-License-Identifier: MIT

package db

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/id"
	"github.com/Ollornog/UnderDoc/internal/pagekind"
)

// Export and import (ADR-13, ADR-19): the database hands out whole trees and takes whole trees in. Turning a tree into
// files and back is the job of package transfer; this file only reads and writes the database.

// Node is an object with everything below it and, for a page, its blocks.
type Node struct {
	Object
	// Key is the name the links of an imported tree use for this node, as /o/<key>; Import puts its new ID in their place.
	Key string
	// NextBlock is the number the next block of a page gets, so an ID deleted at the end is not given out again.
	NextBlock int
	Blocks    []Block
	// History are versions of the blocks of a page from before the import, oldest first (T-109): they come before the
	// version of today's text, by whoever imports, with the name of who wrote them as their origin.
	History []BlockVersion
	Kids    []*Node
	// Entries are the entries of rights on it beyond the role of the tenant (Access), with names that mean the same on
	// another instance (T-15).
	Entries []RightsEntry
	// Source is how the object was written where an import took it from (T-28), a record of package transfer that the
	// database keeps as it is, with the object, and hands back to the export. Empty for none.
	Source []byte
	// CheckedName and CheckedAt mark every block of an imported page as checked by that name on that day, as a team wiki
	// keeps its check (T-28, db.MarkPageChecked); empty for none.
	CheckedName string
	CheckedAt   time.Time
	// Fields are the fields of a page (T-65, T-66), kept with it through an export and an import.
	Fields Fields
	// OwnerLogin is the login of the owner of the object in UnderDoc's own backup (T-75); an import with
	// ImportSet.Owners gives it to that account where it is here, else it belongs to the owner of what holds it.
	OwnerLogin string
	// Pictures are the pictures a page brings into a place (T-111).
	Pictures []Picture
	// List is the content of a list (T-107): its fields and rows, the accounts in it by login.
	List *ListData
	// Reviewed marks a reviewed place (T-35), and Proposals are what agents proposed and nobody accepted or dropped yet:
	// only UnderDoc's own backup carries them, and only its restore takes them (T-122).
	Reviewed bool
	// Writing is who writes a collection, folder or page, where a mode is set on it (T-187): people, together or agents.
	// The top of an exported subtree carries the one it holds from above.
	Writing   string
	Proposals []ProposalOut
	// Waiting is how many proposals of agents wait on it, for an export that does not carry them to name.
	Waiting int
	// Bookmark is the address of a bookmark in UnderDoc's own backup (T-118), nil for anything else.
	Bookmark *BookmarkOut
	// SavedSearch is the query of a saved search in UnderDoc's own backup (T-207), nil for anything else.
	SavedSearch *SavedSearchOut
}

// ProposalOut is a proposal of an agent as UnderDoc's own backup carries it (T-35, T-122): Base is the place of the
// version it was proposed on in the history of the page, nil for a new block, -1 where that version is not in it; For
// is whom the agent works for, by account ID out of the database and by login into it.
type ProposalOut struct {
	Op, Block          string
	Base               *int
	Body, Align, After *string
	Payload            []byte
	For                string
	Wider              bool
	At                 time.Time
	// Was is what it changes as it stood when it was proposed (T-124), for the check that it still is when accepted.
	Was []byte
}

// ProposalCarried tells whether UnderDoc's own backup carries a proposal of op (T-124): not one that brings the bytes
// of a file or names blocks, removals or objects of the trash by IDs a restore gives anew. A backup names those it leaves
// out, and a restore skips them.
func ProposalCarried(op string) bool {
	switch op {
	case ProposeFile, ProposeVersion, ProposeAttach, ProposeNotes, ProposeBlockMove, ProposeSection, ProposeRestore, ProposeRemoved:
		return false
	}
	return true
}

// MaxSource is the largest record of a source an object keeps (T-28).
const MaxSource = 16 << 20

// RightsEntry is an entry of rights as an export writes it (T-15): its holder by a name another instance knows (the login of
// a person, the name of a group; none for the tenant and Agents), and the actions it allows and denies.
type RightsEntry struct {
	Kind, Name  string
	Subgroups   bool
	Allow, Deny []string
	// Synced tells that the group is one taken over from the sign-in, so an import finds that one and never a local
	// group of the same name (T-75).
	Synced bool
}

// Owned is a private collection with the login of the account it belongs to.
type Owned struct {
	Login string
	Node  *Node
}

// MaxExport is how many objects the web exports at once. The command line has no limit.
const MaxExport = 5000

// exportLimit is MaxExport, lowered by a test.
var exportLimit = MaxExport

// ErrNoAccount is an import for an account that does not exist.
var ErrNoAccount = errors.New("no such account: it is made at the first sign-in")

// Everything reads every collection that is not in the trash, as an administrator on the server needs it for a full
// export: the shared ones in their order, and the private ones of every account with its login (ADR-20 keeps those from
// administrators in the web, not from whoever runs the server).
func (db *DB) Everything(ctx context.Context) (shared []*Node, private []Owned, err error) {
	rows, err := db.pool.Query(ctx, `SELECT `+columns+`, next_block FROM objects o WHERE `+alive+` AND area = 'docs' ORDER BY position, created, id`)
	if err != nil {
		return nil, nil, err
	}
	nodes, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (*Node, error) {
		n := &Node{}
		o := &n.Object
		err := row.Scan(append(fields(o), &n.NextBlock)...)
		return n, err
	})
	if err != nil {
		return nil, nil, err
	}
	byID := make(map[string]*Node, len(nodes))
	for _, n := range nodes {
		byID[n.ID] = n
	}
	if err := db.fillBlocks(ctx, byID); err != nil {
		return nil, nil, err
	}
	if err := db.fillEntries(ctx, byID); err != nil {
		return nil, nil, err
	}
	if err := db.fillSources(ctx, byID); err != nil {
		return nil, nil, err
	}
	if err := db.fillReview(ctx, byID, ""); err != nil {
		return nil, nil, err
	}
	if err := db.fillFields(ctx, byID); err != nil {
		return nil, nil, err
	}
	logins, err := db.logins(ctx)
	if err != nil {
		return nil, nil, err
	}
	if err := db.fillLists(ctx, byID, logins); err != nil {
		return nil, nil, err
	}
	for _, n := range nodes {
		// A shared collection at the top that grants the tenant nothing says so, since an export from before ADR-29 has
		// no level there and means edit.
		if n.Parent == "" && !n.Private && n.Access == "" {
			n.Access = AccessNone
		}
		switch {
		case n.Parent != "":
			if p := byID[n.Parent]; p != nil {
				p.Kids = append(p.Kids, n)
			}
		case n.Private:
			private = append(private, Owned{Login: logins[n.Owner], Node: n})
		default:
			shared = append(shared, n)
		}
	}
	return shared, private, nil
}

func (db *DB) fillBlocks(ctx context.Context, byID map[string]*Node) error {
	rows, err := db.pool.Query(ctx, "SELECT page, id, body, coalesce(align, '') FROM blocks ORDER BY page, position")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var page string
		var b Block
		if err := rows.Scan(&page, &b.ID, &b.Body, &b.Align); err != nil {
			return err
		}
		if n := byID[page]; n != nil {
			n.Blocks = append(n.Blocks, b)
		}
	}
	return rows.Err()
}

// fillSources gives each node the record of where it was imported from, if any (T-28).
func (db *DB) fillSources(ctx context.Context, byID map[string]*Node) error {
	rows, err := db.pool.Query(ctx, "SELECT object, source FROM import_sources")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var object string
		var source []byte
		if err := rows.Scan(&object, &source); err != nil {
			return err
		}
		if n := byID[object]; n != nil {
			n.Source = source
		}
	}
	return rows.Err()
}

// fillReview marks the reviewed places among the nodes and counts the proposals of agents waiting on each (T-35, T-122),
// so every export carries the mode and names what it leaves out. For a viewer it counts only on what the viewer may
// change, as only they see proposals.
func (db *DB) fillReview(ctx context.Context, byID map[string]*Node, viewer string) error {
	rows, err := db.pool.Query(ctx, `SELECT o.id, o.reviewed, o.writing, (SELECT count(*) FROM proposals p WHERE p.object = o.id)::int FROM objects o
		WHERE o.id = ANY($1) AND (o.reviewed OR o.writing <> '' OR EXISTS (SELECT 1 FROM proposals p WHERE p.object = o.id))`, slices.Collect(maps.Keys(byID)))
	if err != nil {
		return err
	}
	type found struct {
		id       string
		reviewed bool
		writing  string
		waiting  int
	}
	all, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (found, error) {
		var f found
		err := row.Scan(&f.id, &f.reviewed, &f.writing, &f.waiting)
		return f, err
	})
	if err != nil {
		return err
	}
	for _, f := range all {
		n := byID[f.id]
		n.Reviewed = f.reviewed && n.Kind != KindPage
		n.Writing = f.writing
		if f.waiting > 0 && viewer != "" {
			write, err := db.May(ctx, f.id, viewer, ActWrite)
			if err != nil {
				return err
			}
			create, err := db.May(ctx, f.id, viewer, ActCreate)
			if err != nil {
				return err
			}
			if !write && !create {
				f.waiting = 0
			}
		}
		n.Waiting = f.waiting
	}
	return nil
}

// fillEntries gives each node the entries of rights on it (T-15): persons by their login, groups by their name, the tenant
// where its entries are no preset that Access names, and the denies on Agents. Nothing private has entries.
func (db *DB) fillEntries(ctx context.Context, byID map[string]*Node) error {
	ids := make([]string, 0, len(byID))
	for id := range byID {
		ids = append(ids, id)
	}
	rows, err := db.pool.Query(ctx, `SELECT g.object, g.kind, g.who, g.action, g.value, g.subgroups,
			coalesce(CASE g.kind WHEN 'person' THEN (SELECT login FROM accounts a WHERE a.id = g.who)
				WHEN 'group' THEN (SELECT name FROM groups r WHERE r.id = g.who) END, ''),
			g.kind = 'group' AND EXISTS (SELECT 1 FROM groups r WHERE r.id = g.who AND r.source = 'synced')
		FROM grants g WHERE g.object = ANY ($1::text[]) ORDER BY g.object, g.kind, g.who`, ids)
	if err != nil {
		return err
	}
	type key struct{ object, kind, who string }
	found := map[key]*RightsEntry{}
	var order []key
	err = func() error {
		defer rows.Close()
		for rows.Next() {
			var k key
			var action, value, name string
			var subgroups, synced bool
			if err := rows.Scan(&k.object, &k.kind, &k.who, &action, &value, &subgroups, &name, &synced); err != nil {
				return err
			}
			e := found[k]
			if e == nil {
				e = &RightsEntry{Kind: k.kind, Name: name, Subgroups: subgroups, Synced: synced}
				found[k] = e
				order = append(order, k)
			}
			if value == Deny {
				e.Deny = append(e.Deny, action)
			} else {
				e.Allow = append(e.Allow, action)
			}
		}
		return rows.Err()
	}()
	if err != nil {
		return err
	}
	byAction := func(a, b string) int { return slices.Index(Actions, a) - slices.Index(Actions, b) }
	for _, k := range order {
		n, e := byID[k.object], found[k]
		if n == nil || n.Private || (k.kind != ToTenant && k.kind != ToAgents && e.Name == "") {
			continue
		}
		// The role of the tenant goes out as access, when its entries are a preset; otherwise as entries, and access says
		// nothing (an import gives the tenant what the entries say).
		if k.kind == ToTenant && n.Access != "" && n.Access != AccessNone && n.Access != PresetCustom {
			continue
		}
		if k.kind == ToTenant && n.Access == PresetCustom {
			n.Access = ""
		}
		slices.SortFunc(e.Allow, byAction)
		slices.SortFunc(e.Deny, byAction)
		n.Entries = append(n.Entries, *e)
	}
	return nil
}

func (db *DB) logins(ctx context.Context) (map[string]string, error) {
	rows, err := db.pool.Query(ctx, "SELECT id, login FROM accounts")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var accountID, login string
		if err := rows.Scan(&accountID, &login); err != nil {
			return nil, err
		}
		out[accountID] = login
	}
	return out, rows.Err()
}

// Subtree reads an object with everything below it, as the viewer sees it, for an export from the web. More than
// MaxExport objects is ErrTooMany.
func (db *DB) Subtree(ctx context.Context, objectID, viewer string) (*Node, error) {
	o, err := db.Object(ctx, objectID, viewer)
	if err != nil {
		return nil, err
	}
	if o.Area != AreaDocs {
		return nil, ErrPlace
	}
	count := 0
	byID := map[string]*Node{}
	var read func(o Object) (*Node, error)
	read = func(o Object) (*Node, error) {
		if count++; count > exportLimit {
			return nil, ErrTooMany
		}
		n := &Node{Object: o}
		if HasBlocks(o.Kind) {
			if err := db.pool.QueryRow(ctx, "SELECT next_block FROM objects WHERE id = $1", o.ID).Scan(&n.NextBlock); err != nil {
				return nil, err
			}
			if n.Blocks, err = db.Blocks(ctx, o.ID, viewer); err != nil {
				return nil, err
			}
		}
		kids, err := db.Children(ctx, o.ID, viewer)
		if err != nil {
			return nil, err
		}
		for _, k := range kids {
			c, err := read(k)
			if err != nil {
				return nil, err
			}
			n.Kids = append(n.Kids, c)
		}
		byID[n.ID] = n
		return n, nil
	}
	top, err := read(o)
	if err != nil {
		return nil, err
	}
	// The top of a subtree that lies in a reviewed place is marked, so the place stays reviewed where it comes in.
	if err := db.fillReview(ctx, byID, viewer); err != nil {
		return nil, err
	}
	if !top.Reviewed && top.Kind != KindPage {
		if err := db.pool.QueryRow(ctx, "SELECT object_reviewed($1)", top.ID).Scan(&top.Reviewed); err != nil {
			return nil, err
		}
	}
	// So does the mode of writing it holds from above (T-187).
	if top.Writing == "" {
		if err := db.pool.QueryRow(ctx, "SELECT (object_writing($1)).mode", top.ID).Scan(&top.Writing); err != nil {
			return nil, err
		}
	}
	// Whoever sees an object reads its rights (RightsOf), so the export carries them as well.
	if err := db.fillEntries(ctx, byID); err != nil {
		return nil, err
	}
	return top, nil
}

// Imported says what an import did.
type Imported struct {
	// Top is the first new collection at the top; Tops are all of them, in the order given (ImportMany).
	Top  Object
	Tops []Object
	// Objects is how many objects were made, the top one included.
	Objects int
	// Renamed maps each ID that was taken or not valid to the new one it got instead.
	Renamed map[string]string
	// Skipped names the entries of rights that were left out, as a sentence each: a person or group not here, an entry
	// that cannot be (T-15).
	Skipped []string
	// Files says what came into the view Files with the tops (Top.Files).
	Files FilesImported
	// Tools is how many web tools came with the tops (Top.Tools, T-60).
	Tools int
	// Versions is how many versions from the history of the pages came with them (Node.History, T-109).
	Versions int
	// Pictures is how many pictures came as attachments of pages (T-111).
	Pictures int
	// Feeds is how many subscriptions of the module News came back (ImportSet.Feeds, T-120).
	Feeds int
	// Warnings is what an import that holds says beside, as a sentence each: statistics of the database not brought up
	// to date after it (T-80).
	Warnings []string
	// Accounts are the logins of the accounts it made (ImportSet.NewAccounts, T-189).
	Accounts []string
	// Addresses is how many old addresses of a wiki it wrote (ImportSet.Addresses, T-192).
	Addresses int
}

var blockID = regexp.MustCompile(`^b[1-9][0-9]{0,8}$`)

// Import makes a new collection at the top from a tree read from files, owned by the account with that login, in one
// transaction. Every object keeps its ID where that is valid and free, and gets a new one where not; nothing that exists
// is ever touched. The kind of the top is always collection, its title the given one. Blocks keep their IDs, which the
// reader has made unique and valid in their page, and the next block of a page comes after the highest one and never
// before the NextBlock it brings. Every block starts its history as a version by the owner.
func (db *DB) Import(ctx context.Context, login, title string, top *Node) (Imported, error) {
	return db.ImportMany(ctx, login, []Top{{Title: title, Node: top}})
}

// Top is one new collection at the top of an import: its title and its tree, and the login of its owner where it is not
// the one of the import (T-28: the owner of a space of a team wiki).
type Top struct {
	Title string
	Node  *Node
	Owner string
	// Files is a root of the view Files the import makes with it, linked as the files of this space (T-28: the store of
	// a space of a team wiki); its blobs must be in the store already.
	Files *FileNode
	// Tools are web tools the import makes in this collection (T-60: the tools of the store of a space of a team wiki);
	// their blobs must be in the store already.
	Tools []ImportedTool
}

// importGroups makes the local groups of an import in its transaction, under the lock of the groups, each once by name:
// a name a local group has already keeps that group as it is. An archived group goes inside nothing and holds no group,
// as B-3 keeps it; the archive comes last, after its members.
func importGroups(ctx context.Context, tx pgx.Tx, groups []ImportedGroup, result *Imported) ([]groupArchive, error) {
	if len(groups) == 0 {
		return nil, nil
	}
	if _, ok := account.From(ctx); ok {
		return nil, ErrSession
	}
	if err := lockGroups(ctx, tx); err != nil {
		return nil, err
	}
	made := map[string]string{}
	var archive []groupArchive
	// parentOf is a local group by name that this import made before: only into such a group does it put another. Into
	// a group that is here it puts none, since its members would read all that group reads (review of T-75); Skipped
	// says so, and an administrator puts it there. A parent that is neither stops the import.
	parentOf := func(name, parent string) (string, bool, error) {
		if id, ok := made[parent]; ok {
			return id, true, nil
		}
		var id string
		err := tx.QueryRow(ctx, "SELECT id FROM groups WHERE name = $1 AND source = 'local' AND archived IS NULL", parent).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return "", false, fmt.Errorf("group %q: its parent %q is no local group here nor made before it", name, parent)
		} else if err != nil {
			return "", false, err
		}
		result.Skipped = append(result.Skipped, fmt.Sprintf("group %q was not put inside the group %q that is here already: that would let its members read what %q reads; an administrator puts it there", name, parent, parent))
		return "", false, nil
	}
	for _, g := range groups {
		name, description := strings.TrimSpace(g.Name), strings.TrimSpace(g.Description)
		if g.Synced {
			var id string
			err := tx.QueryRow(ctx, "SELECT id FROM groups WHERE name = $1 AND source = 'synced'", name).Scan(&id)
			if errors.Is(err, pgx.ErrNoRows) {
				if len(g.Parents) > 0 {
					result.Skipped = append(result.Skipped, fmt.Sprintf("group %q of the sign-in is not here yet, it was not put inside %s", name, strings.Join(g.Parents, ", ")))
				}
				continue
			} else if err != nil {
				return nil, err
			}
			for _, parent := range g.Parents {
				parentID, ok, err := parentOf(name, parent)
				if err != nil {
					return nil, err
				} else if !ok {
					continue
				}
				if _, err := tx.Exec(ctx, "INSERT INTO group_groups (grp, member) VALUES ($1, $2) ON CONFLICT DO NOTHING", parentID, id); err != nil {
					return nil, fmt.Errorf("group %q inside %q: %w", name, parent, err)
				}
			}
			continue
		}
		if n := len([]rune(name)); n < 1 || n > 200 || len([]rune(description)) > 1000 {
			return nil, fmt.Errorf("group %q: %w", g.Name, ErrGroupName)
		}
		var there string
		err := tx.QueryRow(ctx, "SELECT id FROM groups WHERE name = $1 AND source = 'local'", name).Scan(&there)
		if err == nil {
			result.Skipped = append(result.Skipped, fmt.Sprintf("group %q: a local group of that name is here, it was not changed", name))
			continue
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		var groupID string
		if err := tx.QueryRow(ctx, "INSERT INTO groups (id, name, source, description) VALUES (new_id(), $1, 'local', $2) RETURNING id",
			name, description).Scan(&groupID); err != nil {
			return nil, err
		}
		made[name] = groupID
		if parent := strings.TrimSpace(g.Parent); parent != "" {
			parentID, ok, err := parentOf(name, parent)
			if err != nil {
				return nil, err
			}
			switch {
			case !ok:
				// parentOf named it in Skipped.
			case g.Archived:
				result.Skipped = append(result.Skipped, fmt.Sprintf("group %q is archived, so it goes inside nothing, also not %q", name, parent))
			default:
				if _, err := tx.Exec(ctx, "INSERT INTO group_groups (grp, member) VALUES ($1, $2)", parentID, groupID); err != nil {
					return nil, fmt.Errorf("group %q inside %q: %w", name, parent, err)
				}
			}
		}
		// The groups of a backup: every one it lay in, also for an archived group, which is archived only at the end.
		for _, parent := range g.Parents {
			parentID, ok, err := parentOf(name, strings.TrimSpace(parent))
			if err != nil {
				return nil, err
			} else if !ok {
				continue
			}
			if _, err := tx.Exec(ctx, "INSERT INTO group_groups (grp, member) VALUES ($1, $2) ON CONFLICT DO NOTHING", parentID, groupID); err != nil {
				return nil, fmt.Errorf("group %q inside %q: %w", name, parent, err)
			}
		}
		members := append(slices.Clone(g.Members), g.Admins...)
		if g.Exact {
			members = g.Members
		}
		for _, list := range []struct {
			table    string
			accounts []string
		}{{"group_members", members}, {"group_admins", g.Admins}} {
			for _, accountID := range list.accounts {
				if _, err := tx.Exec(ctx, "INSERT INTO "+list.table+" (grp, account) VALUES ($1, $2) ON CONFLICT DO NOTHING", groupID, accountID); err != nil {
					return nil, fmt.Errorf("group %q: %w", name, err)
				}
			}
		}
		if g.Archived {
			archive = append(archive, groupArchive{groupID, g.ArchivedOn})
		}
	}
	return archive, nil
}

// groupArchive is a group an import archives at its end, after the entries of rights, so that the entries a group held
// before its archive come back with it: its denies keep holding (migration 035), and none is dropped as an entry of an
// archived group.
type groupArchive struct {
	id string
	on time.Time
}

// archiveGroups archives the groups of an import, each since its day where it has one, else since now.
func archiveGroups(ctx context.Context, tx pgx.Tx, archive []groupArchive) error {
	for _, a := range archive {
		on := &a.on
		if a.on.IsZero() {
			on = nil
		}
		if _, err := tx.Exec(ctx, "UPDATE groups SET archived = coalesce($2, now()) WHERE id = $1", a.id, on); err != nil {
			return err
		}
	}
	return nil
}

// ImportMany is Import for several new collections at once, in one transaction, so that links and embeddings between
// them point at the objects they become (T-28: the spaces of a team wiki link each other).
func (db *DB) ImportMany(ctx context.Context, login string, tops []Top) (Imported, error) {
	return db.ImportAll(ctx, login, ImportSet{Tops: tops})
}

// ImportSet is what ImportAll brings in: new collections at the top and the local groups their rights name (T-28).
// BlockVersion is a version of a block of a page from before an import (T-109): its text, nil where the block was
// taken out, the name of who wrote it where it came from, and when, never later than the import.
type BlockVersion struct {
	Block        string
	Body         *string
	OriginAuthor string
	At           time.Time
	// AuthorLogin is the account that wrote it, by login, and Origin where a copy came from (ADR-22): only UnderDoc's
	// own backup carries them, and only its restore takes them (ImportSet.Owners); a wiki never names an account.
	AuthorLogin, Origin string
	// Agent marks a version an agent wrote; a restore keeps the mark, and no import can take one away (migration 077).
	Agent bool
	// Open is the change of agents nobody checked yet whose latest version this is (ai_changes, T-20, T-122): only
	// UnderDoc's own backup carries it, and only its restore takes it.
	Open *OpenChange
}

// OpenChange is a change of a block by agents that nobody checked yet, as UnderDoc's own backup carries it on the version
// that is its head (T-122): Base is the place of the version before its first in the history of the page, nil where an
// agent made the block, -1 where that version is not in it; For is whom the agent worked for where the version does not
// say it (a copy, T-110), by account ID out of the database and by login into it.
type OpenChange struct {
	Base              *int
	Follows, Precedes string
	At                time.Time
	Wider             bool
	For               string
}

// ReadSince is when an account began to read an object (T-67): nil for the whole history. UnderDoc's own backup carries
// them with the history, so a restore gives no reader more of it than before (T-109).
type ReadSince struct {
	Login, Object string
	Since         *time.Time
}

// MaxOriginAuthor is how many characters of the name of an author of a version from elsewhere are kept.
const MaxOriginAuthor = 200

type ImportSet struct {
	Tops   []Top
	Groups []ImportedGroup
	// Locked are accounts the import locks, as the wiki had them locked: that only narrows.
	Locked []string
	// Have tells whether the content store holds a blob, for the files of the tops (Top.Files).
	Have func(sha string) bool
	// Owners gives each object to the account its Node.OwnerLogin names, where that is here (T-75: UnderDoc's own
	// backup); without it everything belongs to the owner of its top.
	Owners bool
	// DryRun runs the whole import with every check and rolls it back at the end (T-22a): the result says what it would
	// make and leave out, and nothing changes.
	DryRun bool
	// ReadSince are the horizons of the accounts of a backup (T-109), by the IDs the objects had there. Only with Owners.
	ReadSince []ReadSince
	// Accounts are the logins of a backup with the account here each names (resolveLogins, AccountsOfBackup); with
	// Owners they stand for every login of the import. Every account here none of them names never read what the backup
	// brings: it reads it from the restore on (T-109).
	Accounts map[string]string
	// Into makes the one top a folder under this object instead of a new collection (T-111): Viewer creates it and owns
	// it, it inherits the rights of its place, and nothing of the tree sets a right, an ID or anything of the top.
	Into   string
	Viewer string
	// Feeds are the subscriptions of the module News a backup brings (T-120), each with the account here it belongs to;
	// one without an account is left out.
	Feeds []FeedOut
	// NewAccounts are made first in the transaction, bound to the lasting IDs of persons before their first sign-in
	// (T-189); Locked and the groups name them by NewAccountRef until then, the tops and entries by their logins.
	NewAccounts []NewAccount
	// Addresses are the old addresses of a wiki (T-192), written after the objects they name.
	Addresses []OldAddress
	// Attachments tells that the attachments of the pages come after the import, to the IDs the pages get (ImportFiles
	// with the renames, T-177): the addresses of attachments in the texts then follow a page that got a new ID. Without
	// it they stay as written, as nothing brings the attachments to the new page.
	Attachments bool
}

// ImportedGroup is a local group an import makes: its parent a group made before it in the same import or a local group
// that is there, its admins and members accounts by ID (an admin is a member too), archived at the end where it says so,
// since ArchivedOn where that is set (T-58: the day a team wiki archived it), else since now.
type ImportedGroup struct {
	Name, Description, Parent string
	Admins, Members           []string
	Archived                  bool
	ArchivedOn                time.Time
	// Parents are more groups it lies in, by name: local groups made before it in the same import or there. Unlike
	// Parent they hold for an archived group too, which keeps the groups it lay in (T-75: UnderDoc's own backup).
	Parents []string
	// Exact takes Admins and Members as they are: an admin is no member unless Members names them (T-75), so a restore
	// lets nobody read what they could not read before (review M9).
	Exact bool
	// Synced marks a group taken over from the sign-in: none is made, it only goes into its Parents where a group of
	// the sign-in of that name is here, and the import names it where not (T-75).
	Synced bool
}

// accountOf is the account with a login, the one seen first where two share it.
func accountOf(ctx context.Context, q execer, login string) (string, error) {
	var id string
	var n int
	if err := q.QueryRow(ctx, "SELECT count(*), coalesce(min(id), '') FROM accounts WHERE login = $1", login).Scan(&n, &id); err != nil {
		return "", err
	}
	switch {
	case n == 0:
		return "", ErrNoAccount
	case n > 1:
		// Two accounts of the gate may share a login: it names neither, as in resolveLogins.
		return "", fmt.Errorf("the login %q names %d accounts: %w", login, n, ErrNoAccount)
	}
	return id, nil
}

// ImportAll is ImportMany with the local groups the rights of the import name (T-28), all in one transaction: first the
// groups, then the collections, so their entries find the groups. A group whose name a local group has already is not
// made and not changed; the entries name the one that is there, and Skipped says so. A top may name its own owner.
func (db *DB) ImportAll(ctx context.Context, login string, set ImportSet) (Imported, error) {
	tops := set.Tops
	if len(tops) == 0 {
		return Imported{}, errors.New("nothing to import")
	}
	if err := noAgent(ctx); err != nil {
		return Imported{}, err
	}
	owner, err := set.Viewer, error(nil)
	// Whoever imports may be one of the people the import makes the accounts of (B-21): then the owner is found in the
	// transaction, after makeAccounts, never before.
	ownerMade := false
	if set.Into == "" || owner == "" {
		if owner, err = accountOf(ctx, db.pool, login); err != nil {
			if !errors.Is(err, ErrNoAccount) || set.Into != "" || !slices.ContainsFunc(set.NewAccounts, func(a NewAccount) bool { return a.Login == login }) {
				return Imported{}, err
			}
			ownerMade = true
		}
	}
	if set.Into != "" {
		if err := checkInto(set); err != nil {
			return Imported{}, err
		}
		if _, err := db.MayImportInto(ctx, set.Into, owner); err != nil {
			return Imported{}, err
		}
	}
	// The owner of each top, in the transaction, after the accounts the import makes (T-189), so one of them owns too.
	owners := make([]string, len(tops))
	ownersOf := func(q execer) error {
		for i, t := range tops {
			owners[i] = owner
			if id, ok := set.Accounts[t.Owner]; ok && set.Owners {
				owners[i] = id
			} else if t.Owner != "" {
				id, err := accountOf(ctx, q, t.Owner)
				if err != nil {
					return fmt.Errorf("the owner %q of %q: %w", t.Owner, t.Title, err)
				}
				owners[i] = id
			}
		}
		return nil
	}
	result := Imported{Renamed: map[string]string{}}
	// logins are the accounts by login: those of a backup as its restore found them, else every login one account has.
	logins := func(tx pgx.Tx) (map[string]string, error) {
		if set.Owners && set.Accounts != nil {
			return set.Accounts, nil
		}
		return accountsByLogin(ctx, tx)
	}
	// The ID each node of a tree into a place brought, for the links that name it.
	before := map[*Node]string{}
	err = pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		if set.Into != "" {
			// The locks of the quotas and of the store come first, as for a copy.
			if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", lockQuota); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock_shared($1)", lockBlobs); err != nil {
				return err
			}
		}
		accounts, err := makeAccounts(ctx, tx, &set)
		if err != nil {
			return err
		}
		result.Accounts = accounts
		if ownerMade {
			if owner, err = accountOf(ctx, tx, login); err != nil {
				return err
			}
		}
		if err := ownersOf(tx); err != nil {
			return err
		}
		archive, err := importGroups(ctx, tx, set.Groups, &result)
		if err != nil {
			return err
		}
		if len(set.Locked) > 0 {
			if _, err := tx.Exec(ctx, "UPDATE accounts SET locked = coalesce(locked, now()) WHERE id = ANY($1)", set.Locked); err != nil {
				return err
			}
		}
		// The files first, so the links of the pages, which name their IDs, find them.
		var roots []*FileNode
		for _, t := range tops {
			if t.Files != nil {
				if t.Files.ID == "" {
					return fmt.Errorf("%s: the root of its files needs its ID before the import", t.Title)
				}
				t.Files.OwnerLogin = cmp.Or(t.Owner, login)
				t.Files.Private = t.Node.Private
				roots = append(roots, t.Files)
			}
		}
		if len(roots) > 0 {
			if set.Have == nil {
				return errors.New("files to import, but no content store")
			}
			accounts, err := logins(tx)
			if err != nil {
				return err
			}
			result.Files.Renamed = map[string]string{}
			if err := importFilesIn(ctx, tx, accounts, owner, roots, nil, set.Have, &result.Files); err != nil {
				return err
			}
		}
		// First every object, so each has its ID; then the blocks, with the links between the imported pages and their
		// embeddings pointing at those IDs.
		type made struct {
			n     *Node
			id    string
			owner string
		}
		var all []made
		ids := map[string]string{}
		var byLogin map[string]string
		if set.Owners {
			if byLogin, err = logins(tx); err != nil {
				return err
			}
		}
		var write func(n *Node, parent string, position int) (Object, error)
		write = func(n *Node, parent string, position int) (Object, error) {
			o := n.Object
			// An owner of its own, in a backup (T-75); what it holds belongs to it in turn.
			if login := strings.TrimSpace(n.OwnerLogin); set.Owners && login != "" {
				if id, ok := byLogin[login]; ok {
					defer func(before string) { owner = before }(owner)
					owner = id
				} else {
					result.Skipped = append(result.Skipped, fmt.Sprintf("%s: its owner %s has no account here, it belongs to the owner of what holds it", n.Title, login))
				}
			}
			o.Owner, o.Parent, o.Position = owner, parent, position
			o.Private = o.Private && parent == ""
			if IsDivider(o.Kind) {
				o.Title, o.Description, o.Access, o.Tags = o.Kind, "", "", nil
			}
			if clean, err := CleanTags(o.Tags); err == nil {
				o.Tags = clean
			} else {
				o.Tags = nil
			}
			m, err := insertWithID(ctx, tx, o)
			if err != nil {
				return Object{}, err
			}
			if o.ID != "" {
				ids[o.ID] = m.ID
				if m.ID != o.ID {
					result.Renamed[o.ID] = m.ID
				}
			}
			if n.Key != "" {
				ids[n.Key] = m.ID
			}
			if was := before[n]; was != "" {
				ids[was] = m.ID
			}
			result.Objects++
			all = append(all, made{n, m.ID, owner})
			for i, k := range n.Kids {
				if _, err := write(k, m.ID, i); err != nil {
					return Object{}, err
				}
			}
			return m, nil
		}
		var position int
		if set.Into != "" {
			if position, err = intoPosition(ctx, tx, set.Into); err != nil {
				return err
			}
		} else if err := tx.QueryRow(ctx, "SELECT coalesce(max(position) + 1, 0) FROM objects WHERE parent IS NULL").Scan(&position); err != nil {
			return err
		}
		private := map[*Node]bool{}
		for i, t := range tops {
			root := *t.Node
			root.Kind, root.Title = KindCollection, t.Title
			if set.Into != "" {
				intoTree(&root, before)
			}
			owner = owners[i]
			first := len(all)
			m, err := write(&root, set.Into, position+i)
			if err != nil {
				return err
			}
			for _, a := range all[first:] {
				private[a.n] = root.Private
			}
			// An archived space arrives archived (T-34); nothing below the top is.
			if set.Into == "" && t.Node.Archived && !root.Private {
				if _, err := tx.Exec(ctx, "UPDATE objects SET archived = now() WHERE id = $1", m.ID); err != nil {
					return err
				}
				m.Archived = true
			}
			result.Tops = append(result.Tops, m)
			if t.Files != nil {
				root := cmp.Or(result.Files.Renamed[t.Files.ID], t.Files.ID)
				if _, err := tx.Exec(ctx, "INSERT INTO space_files (space, root) VALUES ($1, $2)", m.ID, root); err != nil {
					return err
				}
			}
			if len(t.Tools) > 0 {
				accounts, err := logins(tx)
				if err != nil {
					return err
				}
				if err := importTools(ctx, tx, m.ID, owner, t.Tools, accounts, set.Have); err != nil {
					return fmt.Errorf("%s: %w", t.Title, err)
				}
				result.Tools += len(t.Tools)
			}
		}
		result.Top = result.Tops[0]
		// A large import into new spaces brings the statistics of the planner up to date inside its transaction, once its
		// objects are in and as its texts come (T-213, migration 180): else the planner may take the tables for empty and
		// read every object for each entry of rights. Not into a place, whose instance has statistics, not in a dry run,
		// which changes nothing, and only once the planner counts fewer objects than the import made. That is asked at
		// each step, as ANALYZE writes the count in place: a failed run leaves it high, and an autovacuum may take it back.
		unknown := false
		statistics := func() error {
			if set.Into != "" || set.DryRun || len(all) < AnalyzeAfter {
				return nil
			}
			if !unknown {
				err := tx.QueryRow(ctx, "SELECT reltuples < $1 FROM pg_class WHERE oid = 'objects'::regclass", len(all)).Scan(&unknown)
				if err != nil || !unknown {
					return err
				}
			}
			_, err := tx.Exec(ctx, "SELECT import_statistics()")
			return err
		}
		if err := statistics(); err != nil {
			return err
		}
		// The records of where each object came from (T-28), kept as they are.
		for _, a := range all {
			if len(a.n.Source) == 0 {
				continue
			}
			if len(a.n.Source) > MaxSource {
				return fmt.Errorf("%s: the record of its source is larger than %d MiB", a.n.Title, MaxSource>>20)
			}
			if _, err := tx.Exec(ctx, "INSERT INTO import_sources (object, source) VALUES ($1, $2)", a.id, a.n.Source); err != nil {
				return err
			}
		}
		// The fields of the pages (T-65, T-66), checked as when they are set.
		for _, a := range all {
			if a.n.Fields.Empty() || a.n.Kind != KindPage {
				continue
			}
			// The pages the references name by their IDs here, on a copy: the set may be imported again (T-195).
			f := a.n.Fields
			f.Refs = slices.Clone(f.Refs)
			if err := importRefs(ctx, tx, f.Refs, ids, a.id, a.owner, a.n.Title, &result.Warnings); err != nil {
				return err
			}
			if f.Participants, err = importParticipation(ctx, tx, f.Participants, ids, a.id, a.owner); err != nil {
				return err
			}
			raw, err := f.stored()
			if err != nil {
				return fmt.Errorf("%s: %w", a.n.Title, err)
			}
			if _, err := tx.Exec(ctx, "UPDATE objects SET fields = $2 WHERE id = $1", a.id, raw); err != nil {
				return err
			}
		}
		// The entries of rights, each holder by its name here (T-15); nothing private gets any.
		for _, a := range all {
			if len(a.n.Entries) == 0 {
				continue
			}
			if private[a.n] || IsDivider(a.n.Kind) {
				result.Skipped = append(result.Skipped, fmt.Sprintf("%s: its entries of rights were left out, as nothing private has any", a.n.Title))
				continue
			}
			for _, e := range a.n.Entries {
				if why := importEntry(ctx, tx, a.id, a.owner, e); why != "" {
					result.Skipped = append(result.Skipped, fmt.Sprintf("%s: the entry of %s was left out: %s", a.n.Title, holderName(e), why))
				}
			}
		}
		if err := archiveGroups(ctx, tx, archive); err != nil {
			return err
		}
		// When the accounts of a backup began to read, on the objects as they are here now (T-109).
		if set.Owners {
			for _, r := range set.ReadSince {
				account, object := byLogin[r.Login], ids[r.Object]
				if account == "" || object == "" {
					continue
				}
				if _, err := tx.Exec(ctx, `INSERT INTO read_since (account, object, since) VALUES ($1, $2, least($3::timestamptz, now()))
					ON CONFLICT (tenant, account, object) DO UPDATE SET since = EXCLUDED.since`, account, object, r.Since); err != nil {
					return err
				}
			}
			// An account the backup did not know never read the objects there: it reads from now on, on every level
			// whose rows hold for what lies below it (read_levels, T-67), as when it begins to read anything.
			if set.Accounts != nil {
				made := make([]string, len(all))
				for i, a := range all {
					made[i] = a.id
				}
				known := slices.Collect(maps.Values(set.Accounts))
				if _, err := tx.Exec(ctx, `INSERT INTO read_since (account, object, since)
					SELECT a.id, o.id, now() FROM accounts a CROSS JOIN objects o
					WHERE o.id = ANY($1) AND (o.parent IS NULL OR NOT o.inherit) AND NOT (a.id = ANY($2))
					ON CONFLICT (tenant, account, object) DO NOTHING`, made, known); err != nil {
					return err
				}
			}
		}
		// The lists, now that every object has its ID, which their texts may link (T-107).
		for _, a := range all {
			if a.n.List == nil {
				continue
			}
			accounts, err := logins(tx)
			if err != nil {
				return err
			}
			if err := importList(ctx, tx, a.id, a.owner, a.n, accounts, byLogin, ids, &result); err != nil {
				return fmt.Errorf("%s: %w", a.n.Title, err)
			}
		}
		// The subscriptions of the module News, each of its account (T-120).
		if result.Feeds, err = importFeeds(ctx, tx, set.Feeds); err != nil {
			return err
		}
		// The addresses of the bookmarks, on their objects as they are here now (T-118).
		for _, a := range all {
			if err := importBookmark(ctx, tx, a.id, a.n, &result); err != nil {
				return err
			}
		}
		// The queries of the saved searches, on their objects as they are here now (T-207).
		searchers := byLogin
		for _, a := range all {
			if a.n.SavedSearch != nil && searchers == nil {
				if searchers, err = logins(tx); err != nil {
					return err
				}
			}
			if err := importSavedSearch(ctx, tx, a.id, a.n, ids, searchers, &result); err != nil {
				return err
			}
		}
		// numbers are the versions the history of each page became here, for its proposals (T-122).
		numbers := map[string][]int64{}
		// The tables of the texts grow from nothing: their statistics follow after 64 objects and each fourfold after.
		again := 64
		for i, a := range all {
			if i == again {
				if err := statistics(); err != nil {
					return err
				}
				again *= 4
			}
			next := max(a.n.NextBlock, 1)
			// The history first, oldest first, so the version of today's text is the newest (T-109).
			kept, last, versions, err := importHistory(ctx, tx, a.id, a.owner, a.n, byLogin, ids, set.Attachments, &result)
			if err != nil {
				return err
			}
			numbers[a.id] = versions
			next = max(next, kept)
			var pictures *strings.Replacer
			if len(a.n.Pictures) > 0 {
				if set.Into == "" {
					return errors.New("pictures of pages come only into a place")
				}
				if pictures, err = db.addPictures(ctx, tx, a.id, a.owner, a.n.Pictures, set.Have); err != nil {
					return err
				}
				result.Pictures += len(a.n.Pictures)
			}
			for i, b := range a.n.Blocks {
				if !blockID.MatchString(b.ID) {
					return errors.New("block ID " + strconv.Quote(b.ID) + " is not valid")
				}
				body := relink(b.Body, ids, set.Attachments)
				if pictures != nil {
					body = pictures.Replace(body)
				}
				if err := checkBody(body); err != nil {
					return err
				}
				// A tree into a place meets the writing rules that block a write (T-20), as its text would in the editor.
				if set.Into != "" {
					if err := refuse(b.ID, body); err != nil {
						return fmt.Errorf("%s: %w", a.n.Title, err)
					}
				}
				number, _ := strconv.Atoi(b.ID[1:])
				next = max(next, number+1)
				if !ValidAlign(b.Align) {
					return errors.New("block " + b.ID + ": alignment " + strconv.Quote(b.Align) + " is not center or right")
				}
				if _, err := tx.Exec(ctx, "INSERT INTO blocks (page, id, position, body, align) VALUES ($1, $2, $3, $4, nullif($5, ''))", a.id, b.ID, i, body, b.Align); err != nil {
					return err
				}
				if err := syncRefs(ctx, tx, a.id, b.ID, body); err != nil {
					return err
				}
				// A backup brings the version of today's text in its history: no second one by the restore (T-109).
				if v, ok := last[b.ID]; set.Owners && ok && v != nil && *v == body {
					continue
				}
				if _, err := tx.Exec(ctx, "INSERT INTO block_versions (page, block, body, author) VALUES ($1, $2, $3, $4)", a.id, b.ID, body, a.owner); err != nil {
					return err
				}
			}
			if _, err := tx.Exec(ctx, "UPDATE objects SET next_block = $2 WHERE id = $1", a.id, next); err != nil {
				return err
			}
			if set.Owners {
				if err := importOpenChanges(ctx, tx, a.id, a.n, versions, byLogin, &result); err != nil {
					return err
				}
			}
			// The check a team wiki kept goes onto every block, as db.MarkPageChecked gives it (T-28).
			if name := strings.TrimSpace(a.n.CheckedName); name != "" && !a.n.CheckedAt.IsZero() {
				if len([]rune(name)) > 200 {
					return fmt.Errorf("%s: the name of its check is longer than 200 characters", a.n.Title)
				}
				if _, err := tx.Exec(ctx, "UPDATE blocks SET checked_by = '', checked_name = $2, checked_at = $3 WHERE page = $1", a.id, name, a.n.CheckedAt); err != nil {
					return err
				}
			}
		}
		// The proposals of agents, only from UnderDoc's own backup, and only then the reviewed places (T-35, T-122), so
		// nothing the import writes waits as a proposal. No agent imports (noAgent above), so none switches a place.
		var reviewed []string
		for _, a := range all {
			if set.Owners {
				if err := importProposals(ctx, tx, a.id, a.n, numbers[a.id], byLogin, ids, set.Attachments, &result); err != nil {
					return err
				}
			}
			if a.n.Reviewed && a.n.Kind != KindPage {
				reviewed = append(reviewed, a.id)
			}
		}
		if _, err := tx.Exec(ctx, "UPDATE objects SET reviewed = true WHERE id = ANY($1)", reviewed); err != nil {
			return err
		}
		if err := importWriting(ctx, tx, owner, all, func(m made) (string, string, string, string) {
			return m.id, m.n.Kind, m.n.Writing, m.n.Title
		}, &result.Warnings); err != nil {
			return err
		}
		if err := withinStorage(ctx, tx); err != nil {
			return err
		}
		// The old addresses of a wiki, after the objects they lead to (T-192).
		if err := importAddresses(ctx, tx, set, ids, &result); err != nil {
			return err
		}
		if set.DryRun {
			return errDryRun
		}
		return nil
	})
	if set.DryRun && errors.Is(err, errDryRun) {
		err = nil
	}
	// A large import changes the tables more than the statistics of the planner know until autovacuum comes by, and the
	// recursive queries of the rights go quadratic without them (T-80): it brings them up to date, after the commit, at
	// most once in analyzeEvery; a dry run committed nothing.
	if err == nil && !set.DryRun && result.Objects >= AnalyzeAfter {
		if warning := db.analyzeImport(ctx); warning != "" {
			result.Warnings = append(result.Warnings, warning)
		}
	}
	return result, err
}

// importHistory writes the versions of a page from before the import (T-109), by the account that imports, with the
// name of their author as their origin, at their time but never later than now. A version whose text cannot be a block
// is left out and named, and so is the rest of the history of its block. Links to objects of the import follow them, as
// in today's text. It returns the next block after the blocks of the history and the last text of each block.
func importHistory(ctx context.Context, tx pgx.Tx, pageID, by string, n *Node, byLogin, ids map[string]string, attachments bool, result *Imported) (int, map[string]*string, []int64, error) {
	next := 1
	broken := map[string]bool{}
	last := map[string]*string{}
	// numbers are the versions each entry of the history became here, 0 for one left out: the open changes of agents
	// name them (T-122).
	numbers := make([]int64, len(n.History))
	for i, v := range n.History {
		if !blockID.MatchString(v.Block) {
			return 0, nil, nil, errors.New("block ID " + strconv.Quote(v.Block) + " of the history is not valid")
		}
		number, _ := strconv.Atoi(v.Block[1:])
		next = max(next, number+1)
		if broken[v.Block] {
			continue
		}
		if v.Body != nil {
			body := relink(*v.Body, ids, attachments)
			v.Body = &body
			err := checkBody(*v.Body)
			if err == nil && (strings.ContainsRune(*v.Body, 0) || !utf8.ValidString(*v.Body)) {
				// An old state of a file that is no text: the database takes no such bytes.
				err = errors.New("it is no text in UTF-8")
			}
			if err != nil {
				broken[v.Block] = true
				result.Skipped = append(result.Skipped, fmt.Sprintf("%s: the history of block %s from %s on was left out: %v", n.Title, v.Block, v.At.Format(time.DateOnly), err))
				continue
			}
		}
		// The account of a version of a backup where it is here (byLogin only for a backup); else whoever imports.
		account := by
		if v.AuthorLogin != "" {
			if id, ok := byLogin[v.AuthorLogin]; ok {
				account = id
			} else if v.OriginAuthor == "" {
				// Its writer is not here: their text is still theirs, not the owner's (an agent is told so).
				v.OriginAuthor = v.AuthorLogin
			}
		}
		author := oneLineName(v.OriginAuthor, MaxOriginAuthor)
		if err := tx.QueryRow(ctx, `INSERT INTO block_versions (page, block, body, author, origin_author, at, origin, agent)
			VALUES ($1, $2, $3, $4, $5, least($6::timestamptz, now()), $7, $8) RETURNING version`, pageID, v.Block, v.Body, account, author, v.At, v.Origin, v.Agent).Scan(&numbers[i]); err != nil {
			return 0, nil, nil, err
		}
		last[v.Block] = v.Body
		result.Versions++
	}
	return next, last, numbers, nil
}

// importProposals writes the proposals of agents a backup carries on an object (T-122): the version a proposal of a block
// was made on becomes the one it is here, so it is stale exactly where it was; one that matches no version of its block
// here is kept stale, so accepting it is refused, never applied to another text. Links in its text and the place of a
// move follow the new IDs. Whom the agent works for whose account is not here is named as imported. A person accepts a
// proposal with their own rights, so nothing in it gives one.
func importProposals(ctx context.Context, tx pgx.Tx, objectID string, n *Node, numbers []int64, byLogin, ids map[string]string, attachments bool, result *Imported) error {
	for _, p := range n.Proposals {
		if !ProposalCarried(p.Op) {
			result.Skipped = append(result.Skipped, fmt.Sprintf("%s: a proposal of an agent (%s) a backup does not carry is left out", n.Title, p.Op))
			continue
		}
		forWhom := ""
		if p.For != "" {
			if id, ok := byLogin[p.For]; ok {
				forWhom = id
			} else if forWhom = oneLineName(p.For, MaxOriginAuthor); !strings.HasSuffix(forWhom, " (imported)") {
				forWhom += " (imported)"
			}
		}
		var base *int64
		if p.Op == ProposeBlock && p.Base != nil {
			stale := int64(0)
			base = &stale
			if b := *p.Base; b >= 0 && b < len(numbers) && n.History[b].Block == p.Block && numbers[b] != 0 {
				base = &numbers[b]
			} else {
				result.Skipped = append(result.Skipped, fmt.Sprintf("%s: the proposal of an agent for block %s matches no version of it here, accepting it is refused", n.Title, p.Block))
			}
		}
		var body *string
		if p.Body != nil {
			b := relink(*p.Body, ids, attachments)
			body = &b
		}
		payload := p.Payload
		if len(payload) == 0 {
			payload = []byte("{}")
		}
		was := p.Was
		if len(was) == 0 {
			was = nil
		}
		switch p.Op {
		case ProposeMove:
			var v movePayload
			if err := json.Unmarshal(payload, &v); err == nil {
				v.Parent, v.After = cmp.Or(ids[v.Parent], v.Parent), cmp.Or(ids[v.After], v.After)
				payload, _ = json.Marshal(v)
			}
			// Where it lay, by its ID here; a move into a reviewed place keeps the digest of what it moves (T-124), which
			// a restore beside itself, with new IDs, no longer matches: such a proposal comes back stale, never unchecked.
			var from string
			var into movedWas
			if err := json.Unmarshal(was, &from); err == nil {
				was, _ = json.Marshal(cmp.Or(ids[from], from))
			} else if err := json.Unmarshal(was, &into); err == nil && into.Tree != "" {
				into.Parent = cmp.Or(ids[into.Parent], into.Parent)
				was, _ = json.Marshal(into)
			}
		case ProposePage:
			var v pagePayload
			if err := json.Unmarshal(payload, &v); err == nil {
				for i := range v.Blocks {
					v.Blocks[i].Body = relink(v.Blocks[i].Body, ids, attachments)
				}
				payload, _ = json.Marshal(v)
			}
		}
		at := p.At
		if at.IsZero() || at.After(time.Now()) {
			at = time.Now()
		}
		if _, err := tx.Exec(ctx, `INSERT INTO proposals (object, op, block, base, body, align, after, payload, author, wider, at, was)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)`,
			objectID, p.Op, p.Block, base, body, p.Align, p.After, payload, forWhom, p.Wider, at, was); err != nil {
			return fmt.Errorf("%s: a proposal of an agent: %w", n.Title, err)
		}
	}
	return nil
}

// importOpenChanges writes the changes of agents nobody checked yet that a backup carries on the versions of a page
// (T-122), with base and head as the versions they became here, so that the check of each shows what stood before and
// what the agent wrote, and for whom it worked. A head left out of the history (its text could not be a block) keeps the
// hint on the newest version of the block, as a change of an agent does, so a hint is never lost; so does a base that
// is no older version of the same block. Whom an agent worked for whose account is not here is named as imported.
func importOpenChanges(ctx context.Context, tx pgx.Tx, pageID string, n *Node, numbers []int64, byLogin map[string]string, result *Imported) error {
	for i, v := range n.History {
		c := v.Open
		if c == nil {
			continue
		}
		forWhom := ""
		if c.For != "" {
			if id, ok := byLogin[c.For]; ok {
				forWhom = id
			} else if forWhom = oneLineName(c.For, MaxOriginAuthor); !strings.HasSuffix(forWhom, " (imported)") {
				// A name a restore before gave stays as it is.
				forWhom += " (imported)"
			}
		} else if v.AuthorLogin != "" {
			if _, ok := byLogin[v.AuthorLogin]; !ok {
				forWhom = oneLineName(v.AuthorLogin, MaxOriginAuthor) + " (imported)"
			}
		}
		head := numbers[i]
		var base *int64
		exact := head != 0
		if c.Base != nil {
			if b := *c.Base; b >= 0 && b < i && n.History[b].Block == v.Block && numbers[b] != 0 {
				base = &numbers[b]
			} else {
				exact = false
			}
		}
		at := c.At
		if at.IsZero() || at.After(time.Now()) {
			at = time.Now()
		}
		if !exact {
			// The newest text of the block is not the agent's version, so the hint names whom the agent worked for.
			if id, ok := byLogin[v.AuthorLogin]; forWhom == "" && ok {
				forWhom = id
			}
			result.Skipped = append(result.Skipped, fmt.Sprintf("%s: the open change of an agent of block %s was not in its history whole, it stays marked on the newest text of the block", n.Title, v.Block))
			if _, err := tx.Exec(ctx, `INSERT INTO ai_changes (page, block, base, head, follows, precedes, at, wider, author)
				SELECT $1, $2, CASE WHEN $3 THEN NULL ELSE (SELECT max(version) FROM block_versions WHERE page = $1 AND block = $2 AND version < h.v) END,
					h.v, $4, $5, $6, $7, $8
				FROM (SELECT max(version) AS v FROM block_versions WHERE page = $1 AND block = $2) h WHERE h.v IS NOT NULL
				ON CONFLICT (tenant, page, block) DO UPDATE SET base = EXCLUDED.base, head = EXCLUDED.head, follows = EXCLUDED.follows,
					precedes = EXCLUDED.precedes, at = EXCLUDED.at, wider = ai_changes.wider OR EXCLUDED.wider, author = EXCLUDED.author`,
				pageID, v.Block, c.Base == nil, c.Follows, c.Precedes, at, c.Wider, forWhom); err != nil {
				return err
			}
			continue
		}
		if _, err := tx.Exec(ctx, `INSERT INTO ai_changes (page, block, base, head, follows, precedes, at, wider, author)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
			ON CONFLICT (tenant, page, block) DO UPDATE SET base = EXCLUDED.base, head = EXCLUDED.head, follows = EXCLUDED.follows,
				precedes = EXCLUDED.precedes, at = EXCLUDED.at, wider = ai_changes.wider OR EXCLUDED.wider, author = EXCLUDED.author`,
			pageID, v.Block, base, head, c.Follows, c.Precedes, at, c.Wider, forWhom); err != nil {
			return err
		}
	}
	return nil
}

// oneLineName is a name from elsewhere as it may be shown: on one line, without control characters, at most max
// characters.
func oneLineName(name string, limit int) string {
	name = strings.Join(strings.FieldsFunc(name, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }), " ")
	if r := []rune(name); len(r) > limit {
		name = string(r[:limit])
	}
	return name
}

// importEntry writes one entry of rights of an import on the object it was made as, the holder found by its name here,
// and says why not where it cannot: no such person or group, or an entry that cannot be (an unknown action, an allow for
// Agents, who are only ever narrowed).
func importEntry(ctx context.Context, tx pgx.Tx, objectID, by string, e RightsEntry) string {
	who := ""
	switch e.Kind {
	case ToPerson:
		err := tx.QueryRow(ctx, "SELECT id FROM accounts WHERE login = $1 ORDER BY first_seen LIMIT 1", e.Name).Scan(&who)
		if errors.Is(err, pgx.ErrNoRows) {
			return "there is no such account here"
		} else if err != nil {
			return err.Error()
		}
	case ToGroup:
		// As everywhere a group is named (groupNamed): the local one, else the one taken over from the sign-in; none is
		// made, and an archived one gets no new entries.
		// An entry of a group of the sign-in finds only such a group (T-75).
		err := tx.QueryRow(ctx, `SELECT id FROM groups WHERE name = $1 AND archived IS NULL AND (NOT $2 OR source = 'synced')
			ORDER BY source = 'local' DESC LIMIT 1`, e.Name, e.Synced).Scan(&who)
		if errors.Is(err, pgx.ErrNoRows) {
			return "there is no such group here"
		} else if err != nil {
			return err.Error()
		}
	case ToTenant, ToAgents:
	default:
		return "no such kind of holder"
	}
	actions := map[string]string{}
	for _, list := range []struct {
		names []string
		value string
	}{{e.Allow, Allow}, {e.Deny, Deny}} {
		for _, a := range list.names {
			if !IsAction(a) || (e.Kind == ToAgents && list.value == Allow) {
				return "the action " + strconv.Quote(a) + " cannot be " + list.value + "ed there"
			}
			if _, twice := actions[a]; twice {
				return "the action " + strconv.Quote(a) + " is allowed and denied"
			}
			actions[a] = list.value
		}
	}
	keys := make([]string, 0, len(actions))
	for _, a := range Actions {
		if _, ok := actions[a]; ok {
			keys = append(keys, a)
		}
	}
	if len(keys) == 0 {
		return "it names no action"
	}
	if err := setEntries(ctx, tx, objectID, e.Kind, who, keys, actions, e.Subgroups || e.Kind != ToGroup, by); err != nil {
		return err.Error()
	}
	return ""
}

// holderName names the holder of an entry in a sentence.
func holderName(e RightsEntry) string {
	switch e.Kind {
	case ToTenant:
		return "everyone"
	case ToAgents:
		return "Agents"
	}
	return e.Kind + " " + strconv.Quote(e.Name)
}

var (
	objectLink = regexp.MustCompile(`(/o/)([^\s)#/"?<>]+)`)
	// Both the line ::embed and the inline :embed of a part (ADR-22).
	embedRef = regexp.MustCompile(`(:embed\{ref=")([^"#]+)`)
	// The address of an attachment names its page (T-177).
	attachmentPage = regexp.MustCompile(`(/api/pages/)([0-9a-hjkmnp-tv-z]{10})(/attachments/)`)
)

// relink points the links and embeddings of an imported block at the IDs its pages got: /o/<old> and ref="<old>" become
// the new ID wherever the old one, or the key of an imported page, is known. With attachments, as the import brings the
// attachments of its pages to their new IDs (ImportSet.Attachments, T-177), so does the page in the address of an
// attachment. Everything else stays as written.
func relink(body string, ids map[string]string, attachments bool) string {
	res := []*regexp.Regexp{objectLink, embedRef}
	if attachments {
		res = append(res, attachmentPage)
	}
	for _, re := range res {
		body = re.ReplaceAllStringFunc(body, func(m string) string {
			parts := re.FindStringSubmatch(m)
			if id, ok := ids[parts[2]]; ok {
				return parts[1] + id + strings.Join(parts[3:], "")
			}
			return m
		})
	}
	return body
}

// insertWithID inserts an object with the ID it brings if that is valid and not taken by anything, the trash included,
// and with a new one otherwise. Its position is the one it brings.
func insertWithID(ctx context.Context, tx pgx.Tx, o Object) (Object, error) {
	if n := len([]rune(o.Title)); n < 1 || n > 200 {
		return Object{}, ErrTitle
	}
	// An object of a kind no module of this binary knows is not brought in, and says so (ADR-38).
	if !knownKind(o.Kind) {
		return Object{}, fmt.Errorf("%q (%s): %w", o.Title, o.Kind, ErrUnknownKind)
	}
	want := o.ID
	for attempt := 0; ; attempt++ {
		o.ID = want
		if attempt > 0 || !id.Valid(want) {
			o.ID = id.New()
		}
		made, err := scan(tx.QueryRow(ctx, `
			INSERT INTO objects (id, kind, title, description, owner, parent, position, inherit, private, tags, width, contents, template, area, page_kind)
			VALUES ($1, $2, $3, $4, $5, nullif($6, ''), $7, $8, $9, $10, nullif($11, ''), nullif($12, ''), $13,
				coalesce((SELECT area FROM objects WHERE id = nullif($6, '')), $14), $15)
			ON CONFLICT (tenant, id) DO NOTHING
			RETURNING `+columns, o.ID, o.Kind, o.Title, o.Description, o.Owner, o.Parent, o.Position, !(o.Breaks && o.Parent != ""), o.Private, tagsOf(o),
			o.Width, o.Contents, o.Template && o.Kind == KindPage, areaOf(o), kindOfPageIn(o)))
		if errors.Is(err, pgx.ErrNoRows) && attempt < 6 {
			continue
		}
		if err != nil {
			return made, err
		}
		access := importedAccess(o)
		if access == "" {
			return made, nil
		}
		if err := setGrant(ctx, tx, made.ID, ToTenant, "", access, o.Owner); err != nil {
			return Object{}, err
		}
		made.Access = access
		return made, nil
	}
}

// AccessNone marks in an export a shared collection at the top that grants the whole tenant nothing.
const AccessNone = "none"

// importedAccess is the role an imported object grants the whole tenant: what it brings; at the top of the shared tree
// edit where it brings nothing, as an export from before ADR-29 means; nothing on something private or a divider.
func importedAccess(o Object) string {
	switch {
	case o.Private || IsDivider(o.Kind) || o.Access == AccessNone:
		return ""
	case grantable(o.Access):
		return o.Access
	case o.Parent == "" && o.Access == "":
		return RoleEdit
	}
	return ""
}

// kindOfPageIn is the kind of a page an import keeps: only a page has one, and only a kind there is (T-20).
func kindOfPageIn(o Object) string {
	if o.Kind != KindPage || !pagekind.Valid(o.PageKind) {
		return ""
	}
	return o.PageKind
}
