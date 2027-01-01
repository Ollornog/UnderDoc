// SPDX-License-Identifier: MIT

package transfer

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"slices"
	"strings"
	"time"

	"go.yaml.in/yaml/v4"

	"github.com/Ollornog/UnderDoc/internal/bookmarks"
	"github.com/Ollornog/UnderDoc/internal/db"
)

// GroupsFile is the file at the root of UnderDoc's own backup that holds the groups (T-75): every local group with its
// description, the groups it lies in, its admins and members by login and the time of its archive, and each group taken
// over from the sign-in that lies in a local group, with those groups only. Only the command line writes it.
const GroupsFile = ".underdoc-groups.yaml"

// Backup is what only the backup of the command line carries beside the tree (T-75): the logins of the accounts, so
// that the owners of the objects go with them, and the groups. The zip of the web has neither.
type Backup struct {
	Logins map[string]string
	// RemoteIDs are the lasting IDs of the gate by account (ADR-35): AccountsFile names each login with it, and a restore
	// finds an account by it first.
	RemoteIDs map[string]string
	Groups    []db.GroupOut
	// History are the versions of the blocks of each page by its ID, oldest first, and ReadSince when each account began
	// to read an object (T-109): they go together, so a restore shows no reader more of the history than before.
	History   map[string][]db.VersionOut
	ReadSince []db.ReadSince
	// Proposals are what agents proposed and nobody accepted or dropped yet, by object (T-35, T-122).
	Proposals map[string][]db.ProposalOut
	// Feeds are the subscriptions of the module News with their entries and what was read (T-120, FeedsFile).
	Feeds []db.FeedOut
	// Bookmarks are the addresses of the bookmarks by the ID of their objects (T-118, BookmarksFile).
	Bookmarks map[string]db.BookmarkOut
	// SavedSearches are the queries of the saved searches by the ID of their objects (T-207, SavedSearchesFile).
	SavedSearches map[string]db.SavedSearchOut
}

// BackupOf reads what only the backup of the command line carries from the database of ctx: the accounts by login and
// ID of the gate, the groups (T-75), the versions of the pages and when each account began to read (T-109).
func BackupOf(ctx context.Context, database *db.DB) (*Backup, error) {
	rights, err := database.RightsOut(ctx)
	if err != nil {
		return nil, err
	}
	b := &Backup{Logins: map[string]string{}, RemoteIDs: map[string]string{}, Groups: rights.Groups}
	for _, a := range rights.Accounts {
		b.Logins[a.ID] = a.Login
		if a.RemoteID != "" {
			b.RemoteIDs[a.ID] = a.RemoteID
		}
	}
	if b.History, b.ReadSince, err = database.HistoryOut(ctx); err != nil {
		return nil, err
	}
	if b.Feeds, err = database.FeedsOut(ctx); err != nil {
		return nil, err
	}
	if b.Bookmarks, err = database.BookmarksOut(ctx); err != nil {
		return nil, err
	}
	if b.SavedSearches, err = database.SavedSearchesOut(ctx); err != nil {
		return nil, err
	}
	if b.Proposals, err = database.ProposalsOut(ctx); err != nil {
		return nil, err
	}
	return b, nil
}

// HistoryFile lies at the root of each collection of UnderDoc's own backup and holds the versions of the blocks of its
// pages by the ID of the page, oldest first (T-109); ReadersFile at the root of the backup holds when each account began
// to read an object. Only the command line writes them, always both.
const (
	HistoryFile = ".underdoc-history.json"
	ReadersFile = ".underdoc-readers.json"
)

// ProposalsFile lies at the root of each collection of UnderDoc's own backup beside HistoryFile (T-122): the proposals of
// agents by the ID of their object (T-35), each proposal of a block with the place of the version it was made on in the
// HistoryFile. Only the command line writes it; the reviewed places go in every export, in MetaFile.
const ProposalsFile = ".underdoc-proposals.json"

type backupProposal struct {
	Op      string          `json:"op"`
	Block   string          `json:"block,omitempty"`
	Base    *int            `json:"base,omitempty"`
	Body    *string         `json:"body,omitempty"`
	Align   *string         `json:"align,omitempty"`
	After   *string         `json:"after,omitempty"`
	Payload json.RawMessage `json:"payload,omitempty"`
	For     string          `json:"for,omitempty"`
	Wider   bool            `json:"wider,omitempty"`
	At      time.Time       `json:"at"`
	Was     json.RawMessage `json:"was,omitempty"`
}

// writeProposals writes the ProposalsFile of a collection, where it has a proposal.
func (w *writer) writeProposals(dir string, top *db.Node) error {
	file := map[string][]backupProposal{}
	var walk func(n *db.Node)
	walk = func(n *db.Node) {
		for _, p := range w.backup.Proposals[n.ID] {
			// A proposal of a file, or one that names blocks or objects by IDs a restore gives anew, stays out, named (T-124).
			if !db.ProposalCarried(p.Op) {
				w.warnings = append(w.warnings, fmt.Sprintf("%s: a proposal of an agent (%s) stays out of the backup", n.Title, p.Op))
				continue
			}
			out := backupProposal{Op: p.Op, Block: p.Block, Base: p.Base, Body: p.Body, Align: p.Align, After: p.After,
				Payload: p.Payload, Wider: p.Wider, At: p.At.UTC(), Was: p.Was}
			if p.For != "" {
				out.For = cmp.Or(w.backup.Logins[p.For], p.For)
			}
			file[n.ID] = append(file[n.ID], out)
		}
		for _, k := range n.Kids {
			walk(k)
		}
	}
	walk(top)
	if len(file) == 0 {
		return nil
	}
	data, err := json.Marshal(file)
	if err != nil {
		return err
	}
	return w.put(path.Join(dir, ProposalsFile), data)
}

// readProposals gives the objects of a collection read from a backup their proposals from its ProposalsFile (T-122), by
// the IDs they had there.
func readProposals(fsys fs.FS, top *db.Node) error {
	data, err := readBounded(fsys, ProposalsFile)
	if err != nil || data == nil {
		return err
	}
	var file map[string][]backupProposal
	if err := json.Unmarshal(data, &file); err != nil {
		return fmt.Errorf("%s: %w", ProposalsFile, err)
	}
	var walk func(n *db.Node)
	walk = func(n *db.Node) {
		for _, p := range file[n.ID] {
			n.Proposals = append(n.Proposals, db.ProposalOut{Op: p.Op, Block: p.Block, Base: p.Base, Body: p.Body, Align: p.Align,
				After: p.After, Payload: p.Payload, For: p.For, Wider: p.Wider, At: p.At, Was: p.Was})
		}
		for _, k := range n.Kids {
			walk(k)
		}
	}
	walk(top)
	return nil
}

// AccountsFile at the root of UnderDoc's own backup names every account the backup knows: its login, and the lasting ID
// of the gate where it has one (review of T-75). A restore finds the account of each login by it (db.AccountsOfBackup),
// and every account here that none names reads what it brings from the restore on (T-109). Only the command line writes
// it.
const AccountsFile = ".underdoc-accounts.json"

// FeedsFile at the root of UnderDoc's own backup holds the subscriptions of the module News (T-120, ADR-40): the login of
// each person, the address, the title they gave, the entries of the feed and which of them they read. Only the command
// line writes it; a restore gives each to the account of its login and leaves out, with a warning, those of a login
// that has no account here.
const FeedsFile = ".underdoc-feeds.json"

// maxHistory bounds the HistoryFile of a collection and the ReadersFile.
const maxHistory = 1 << 30

type historyVersion struct {
	Block        string    `json:"block"`
	Body         *string   `json:"body"`
	Author       string    `json:"author,omitempty"`
	OriginAuthor string    `json:"origin_author,omitempty"`
	At           time.Time `json:"at"`
	Origin       string    `json:"origin,omitempty"`
	Agent        bool      `json:"agent,omitempty"`
	// Open is the change of agents nobody checked yet whose head this version is (T-122).
	Open *historyOpen `json:"open,omitempty"`
}

// historyOpen is an open change of agents (ai_changes): base is the place in the list of the page of the version before
// its first, null where an agent made the block; for is the login of whom the agent worked for where the version does not
// say it.
type historyOpen struct {
	Base     *int      `json:"base"`
	Follows  string    `json:"follows,omitempty"`
	Precedes string    `json:"precedes,omitempty"`
	At       time.Time `json:"at"`
	Wider    bool      `json:"wider,omitempty"`
	For      string    `json:"for,omitempty"`
}

// readersFile is the ReadersFile: when each account began to read an object.
type readersFile struct {
	Readers []historyReader `json:"readers"`
}

type historyReader struct {
	Login  string     `json:"login"`
	Object string     `json:"object"`
	Since  *time.Time `json:"since"`
}

// writeHistory writes the HistoryFile of a collection: the versions of every page in it, the accounts by login; and its
// ProposalsFile, whose proposals name those versions.
func (w *writer) writeHistory(dir string, top *db.Node) error {
	if err := w.writeProposals(dir, top); err != nil {
		return err
	}
	pages := map[string][]historyVersion{}
	var walk func(n *db.Node)
	walk = func(n *db.Node) {
		for _, v := range w.backup.History[n.ID] {
			out := historyVersion{Block: v.Block, Body: v.Body, Author: w.backup.Logins[v.Author],
				OriginAuthor: v.OriginAuthor, At: v.At.UTC(), Origin: v.Origin, Agent: v.Agent}
			if c := v.Open; c != nil {
				out.Open = &historyOpen{Base: c.Base, Follows: c.Follows, Precedes: c.Precedes, At: c.At.UTC(), Wider: c.Wider}
				if c.For != "" {
					out.Open.For = cmp.Or(w.backup.Logins[c.For], c.For)
				}
			}
			pages[n.ID] = append(pages[n.ID], out)
		}
		for _, k := range n.Kids {
			walk(k)
		}
	}
	walk(top)
	if len(pages) == 0 {
		return nil
	}
	data, err := json.Marshal(pages)
	if err != nil {
		return err
	}
	return w.put(path.Join(dir, HistoryFile), data)
}

// writeAccounts writes the AccountsFile, by login and ID.
func (w *writer) writeAccounts() error {
	refs := []db.AccountRef{}
	for id, login := range w.backup.Logins {
		if login != "" {
			refs = append(refs, db.AccountRef{Login: login, RemoteID: w.backup.RemoteIDs[id]})
		}
	}
	slices.SortFunc(refs, func(a, b db.AccountRef) int {
		return cmp.Or(cmp.Compare(a.Login, b.Login), cmp.Compare(a.RemoteID, b.RemoteID))
	})
	data, err := json.Marshal(refs)
	if err != nil {
		return err
	}
	return w.put(AccountsFile, data)
}

// readAccounts reads the AccountsFile of a backup, nil where it has none.
func readAccounts(fsys fs.FS) ([]db.AccountRef, error) {
	data, err := readBounded(fsys, AccountsFile)
	if err != nil || data == nil {
		return nil, err
	}
	refs := []db.AccountRef{}
	if err := json.Unmarshal(data, &refs); err != nil {
		return nil, fmt.Errorf("%s: %w", AccountsFile, err)
	}
	return refs, nil
}

// writeReaders writes the ReadersFile.
func (w *writer) writeReaders() error {
	file := readersFile{Readers: []historyReader{}}
	for _, r := range w.backup.ReadSince {
		file.Readers = append(file.Readers, historyReader{Login: r.Login, Object: r.Object, Since: r.Since})
	}
	data, err := json.Marshal(file)
	if err != nil {
		return err
	}
	return w.put(ReadersFile, data)
}

// readHistory gives the pages of a collection read from a backup their versions from its HistoryFile (T-109), by the
// IDs they had there.
func readHistory(fsys fs.FS, top *db.Node) error {
	if err := readProposals(fsys, top); err != nil {
		return err
	}
	data, err := readBounded(fsys, HistoryFile)
	if err != nil || data == nil {
		return err
	}
	var pages map[string][]historyVersion
	if err := json.Unmarshal(data, &pages); err != nil {
		return fmt.Errorf("%s: %w", HistoryFile, err)
	}
	var walk func(n *db.Node)
	walk = func(n *db.Node) {
		for _, v := range pages[n.ID] {
			b := db.BlockVersion{Block: v.Block, Body: v.Body, AuthorLogin: v.Author,
				OriginAuthor: v.OriginAuthor, At: v.At, Origin: v.Origin, Agent: v.Agent}
			if c := v.Open; c != nil {
				b.Open = &db.OpenChange{Base: c.Base, Follows: c.Follows, Precedes: c.Precedes, At: c.At, Wider: c.Wider, For: c.For}
			}
			n.History = append(n.History, b)
		}
		for _, k := range n.Kids {
			walk(k)
		}
	}
	walk(top)
	return nil
}

// readReaders reads the ReadersFile of a backup: the horizons, nil without one.
func readReaders(fsys fs.FS) ([]db.ReadSince, error) {
	data, err := readBounded(fsys, ReadersFile)
	if err != nil || data == nil {
		return nil, err
	}
	var file readersFile
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("%s: %w", ReadersFile, err)
	}
	out := make([]db.ReadSince, len(file.Readers))
	for i, r := range file.Readers {
		out[i] = db.ReadSince{Login: r.Login, Object: r.Object, Since: r.Since}
	}
	return out, nil
}

// readBounded reads a file of a backup up to maxHistory; nil where there is none.
func readBounded(fsys fs.FS, name string) ([]byte, error) {
	f, err := fsys.Open(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, maxHistory+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxHistory {
		return nil, fmt.Errorf("%s: larger than %d MiB", name, maxHistory>>20)
	}
	return data, nil
}

type groupsFile struct {
	Format int           `yaml:"format"`
	Groups []backupGroup `yaml:"groups"`
}

type backupGroup struct {
	Name        string `yaml:"name"`
	Description string `yaml:"description,omitempty"`
	// Synced marks a group taken over from the sign-in: it is never made, only put inside its groups where it is here.
	Synced  bool     `yaml:"synced,omitempty"`
	Parents []string `yaml:"parents,omitempty,flow"`
	Admins  []string `yaml:"admins,omitempty,flow"`
	Members []string `yaml:"members,omitempty,flow"`
	// Archived is the time of the archive, RFC 3339 in UTC.
	Archived string `yaml:"archived,omitempty"`
}

// writeGroups writes the GroupsFile: the local groups with every group they lie in before them, then the groups of the
// sign-in that lie in one. Nothing where there is neither.
func (w *writer) writeGroups(b *Backup) error {
	var local, synced []db.GroupOut
	for _, g := range b.Groups {
		switch {
		case g.Source == "local":
			local = append(local, g)
		case len(g.Parents) > 0:
			synced = append(synced, g)
		}
	}
	if len(local) == 0 && len(synced) == 0 {
		return nil
	}
	byName := map[string]db.GroupOut{}
	for _, g := range local {
		byName[g.Name] = g
	}
	logins := func(ids []string) []string {
		var out []string
		for _, id := range ids {
			if login := b.Logins[id]; login != "" {
				out = append(out, login)
			}
		}
		slices.Sort(out)
		return out
	}
	out := groupsFile{Format: Format}
	done := map[string]bool{}
	var add func(g db.GroupOut)
	add = func(g db.GroupOut) {
		if done[g.Name] {
			return
		}
		done[g.Name] = true
		for _, p := range g.Parents {
			if parent, ok := byName[p]; ok {
				add(parent)
			}
		}
		e := backupGroup{Name: g.Name, Description: g.Description, Parents: slices.Clone(g.Parents), Admins: logins(g.Admins), Members: logins(g.Members)}
		if !g.Archived.IsZero() {
			e.Archived = g.Archived.UTC().Format(time.RFC3339Nano)
		}
		out.Groups = append(out.Groups, e)
	}
	for _, g := range local {
		add(g)
	}
	for _, g := range synced {
		out.Groups = append(out.Groups, backupGroup{Name: g.Name, Synced: true, Parents: slices.Clone(g.Parents)})
	}
	data, err := yaml.Marshal(out)
	if err != nil {
		return err
	}
	return w.put(GroupsFile, data)
}

type feedsFile struct {
	Feeds []db.FeedOut `json:"feeds"`
}

// writeFeeds writes the FeedsFile of a backup, also when it is empty.
func (w *writer) writeFeeds() error {
	file := feedsFile{Feeds: w.backup.Feeds}
	if file.Feeds == nil {
		file.Feeds = []db.FeedOut{}
	}
	data, err := json.Marshal(file)
	if err != nil {
		return err
	}
	return w.put(FeedsFile, data)
}

// readFeeds reads the FeedsFile of a backup and gives each subscription the account of its login (byLogin, from
// db.AccountsOfBackup, the one way logins are resolved); one of a login that has no account here, or with an address
// that is no plain http or https link, is left out and named. The address shows without its query, which may hold a
// token.
func readFeeds(fsys fs.FS, byLogin map[string]string, warn func(string, ...any)) ([]db.FeedOut, error) {
	data, err := readBounded(fsys, FeedsFile)
	if err != nil || data == nil {
		return nil, err
	}
	var file feedsFile
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("%s: %w", FeedsFile, err)
	}
	var out []db.FeedOut
	for _, f := range file.Feeds {
		u, err := bookmarks.CheckURL(f.URL)
		if err != nil {
			warn("%s: a subscription of %s is not an address of the web, it was left out", FeedsFile, f.Login)
			continue
		}
		account, ok := byLogin[f.Login]
		if !ok {
			warn("%s: the account %s is not here, its subscription of %s was left out", FeedsFile, f.Login, withoutQuery(u))
			continue
		}
		f.Account, f.URL = account, u
		if f.Site, err = bookmarks.CheckURL(f.Site); err != nil {
			f.Site = ""
		}
		for i := range f.Entries {
			f.Entries[i].Link, _ = bookmarks.CheckURL(f.Entries[i].Link) // empty where it is no plain web link
		}
		out = append(out, f)
	}
	return out, nil
}

// withoutQuery is an address without its query and fragment.
func withoutQuery(u string) string {
	if i := strings.IndexAny(u, "?#"); i >= 0 {
		return u[:i]
	}
	return u
}
