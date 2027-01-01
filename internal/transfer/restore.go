// SPDX-License-Identifier: MIT

package transfer

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"
	"time"

	"go.yaml.in/yaml/v4"

	"github.com/Ollornog/UnderDoc/internal/db"
)

// hasHistory tells whether a page of the tops brings versions.
func hasHistory(tops []db.Top) bool {
	var has func(n *db.Node) bool
	has = func(n *db.Node) bool {
		// The rows of a list carry their versions too (T-107).
		rows := n.List != nil && slices.ContainsFunc(n.List.Rows, func(r db.ListRowData) bool { return len(r.History) > 0 })
		return len(n.History) > 0 || rows || slices.ContainsFunc(n.Kids, has)
	}
	return slices.ContainsFunc(tops, func(t db.Top) bool { return has(t.Node) })
}

// Restored is what Restore brought back, with what it names: what was left out and why, and what it gave to whom
// instead.
type Restored struct {
	db.Imported
	Warnings []string
}

// Restore reads UnderDoc's own backup in fsys back into the database of ctx (T-75, docs/export.md#a-whole-backup): the
// groups of GroupsFile, every collection in the order of the root MetaFile for the owner it names, and the private notes
// of each account below PrivateDir for that account, in one transaction. An owner who has no account here gives the
// collection or object to fallback, and the warnings say so; private notes of an account that is not here are left out,
// never given to someone else. The files below FilesDir are not read here: the command line brings them after it.
func Restore(ctx context.Context, database *db.DB, fsys fs.FS, fallback string) (Restored, error) {
	var out Restored
	warn := func(format string, args ...any) { out.Warnings = append(out.Warnings, fmt.Sprintf(format, args...)) }
	// One account for each login, for owners, groups, private notes, versions and horizons alike: by the ID of the gate
	// that AccountsFile gives, else by a login one account alone has here (db.AccountsOfBackup).
	refs, err := readAccounts(fsys)
	if err != nil {
		return out, err
	}
	byLogin, problems, err := database.AccountsOfBackup(ctx, refs)
	if err != nil {
		return out, err
	}
	for _, p := range problems {
		warn("%s", p)
	}
	if here, _, err := database.AccountsOfBackup(ctx, nil); err != nil {
		return out, err
	} else if _, ok := here[fallback]; !ok {
		return out, fmt.Errorf("--owner %q names no account here, or more than one: %w", fallback, db.ErrNoAccount)
	}
	var root dirMeta
	data, err := fs.ReadFile(fsys, MetaFile)
	if err != nil {
		return out, fmt.Errorf("%s: %w, this is no backup of UnderDoc", MetaFile, err)
	}
	if err := yaml.Unmarshal(data, &root); err != nil {
		return out, fmt.Errorf("%s: not valid YAML: %w", MetaFile, err)
	}
	var set db.ImportSet
	collection := func(dir, owner string, private bool) error {
		sub, err := fs.Sub(fsys, dir)
		if err != nil {
			return err
		}
		tree, warnings, err := Read(sub)
		if err != nil {
			return fmt.Errorf("%s: %w", dir, err)
		}
		for _, w := range warnings {
			warn("%s: %s", dir, w)
		}
		if private {
			// An account gets its private notes when it signs in first; a restore never changes them, so the notes of
			// the backup come beside them.
			mine, err := database.Collections(ctx, byLogin[owner])
			if err != nil {
				return err
			}
			for _, o := range mine {
				if o.Private && o.Owner == byLogin[owner] && o.Title == tree.Title {
					warn("%s: %s has private notes %q already, those of the backup come beside them", dir, owner, tree.Title)
					break
				}
			}
		}
		// The versions of its pages, with when each account began to read (below): never one without the other (T-109).
		if err := readHistory(sub, tree); err != nil {
			return fmt.Errorf("%s: %w", dir, err)
		}
		if err := readBookmarks(sub, tree); err != nil {
			return fmt.Errorf("%s: %w", dir, err)
		}
		if err := readSavedSearches(sub, tree); err != nil {
			return fmt.Errorf("%s: %w", dir, err)
		}
		// The owner of the top is the owner of the collection, found above.
		tree.OwnerLogin = ""
		set.Tops = append(set.Tops, db.Top{Title: tree.Title, Node: tree, Owner: owner})
		return nil
	}
	ordered := map[string]bool{PrivateDir: true, FilesDir: true}
	for _, e := range root.Order {
		ordered[e.Name] = true
	}
	// A directory the order does not name is no collection of the backup; it is left out, named (review of T-75).
	top, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return out, err
	}
	for _, d := range top {
		if d.IsDir() && !ordered[d.Name()] && !strings.HasPrefix(d.Name(), ".") {
			warn("%s: the order of %s does not name it, it was left out", d.Name(), MetaFile)
		}
	}
	for _, e := range root.Order {
		if e.Name == "" {
			continue
		}
		if info, err := fs.Stat(fsys, e.Name); err != nil || !info.IsDir() {
			warn("%s: the order names it, but there is no such directory", e.Name)
			continue
		}
		meta := readMeta(fsys, e.Name)
		owner := meta.Owner
		if _, ok := byLogin[owner]; !ok {
			if owner == "" {
				warn("%s: it names no owner, it belongs to %s", e.Name, fallback)
			} else {
				warn("%s: its owner %s has no account here, it belongs to %s", e.Name, owner, fallback)
			}
			owner = fallback
		}
		if err := collection(e.Name, owner, false); err != nil {
			return out, err
		}
	}
	if logins, err := fs.ReadDir(fsys, PrivateDir); err == nil {
		for _, l := range logins {
			if !l.IsDir() {
				continue
			}
			dir := path.Join(PrivateDir, l.Name())
			if _, ok := byLogin[l.Name()]; !ok {
				warn("%s: the account %s is not here, its private notes were left out", dir, l.Name())
				continue
			}
			spaces, err := fs.ReadDir(fsys, dir)
			if err != nil {
				return out, err
			}
			for _, s := range spaces {
				if s.IsDir() && !strings.HasPrefix(s.Name(), ".") {
					if err := collection(path.Join(dir, s.Name()), l.Name(), true); err != nil {
						return out, err
					}
				}
			}
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return out, err
	}
	if len(set.Tops) == 0 {
		return out, errors.New("the backup holds no collection")
	}
	if set.Groups, err = readGroups(fsys, byLogin, warn); err != nil {
		return out, err
	}
	set.Owners, set.Accounts = true, byLogin
	// The attachments of the pages come with files/, so their addresses follow a page to a new ID (T-177).
	if _, err := fs.Stat(fsys, FilesDir); err == nil {
		set.Attachments = true
	}
	if set.ReadSince, err = readReaders(fsys); err != nil {
		return out, err
	}
	if (set.ReadSince == nil || refs == nil) && hasHistory(set.Tops) {
		// The history without the horizons, or without the accounts it knew, would show readers more of it (T-67).
		return out, fmt.Errorf("the backup holds versions but no %s or %s: it is not complete", ReadersFile, AccountsFile)
	}
	if set.Feeds, err = readFeeds(fsys, byLogin, warn); err != nil {
		return out, err
	}
	done, err := database.ImportAll(ctx, fallback, set)
	if err != nil {
		return out, err
	}
	out.Imported = done
	out.Warnings = append(out.Warnings, done.Warnings...)
	return out, nil
}

// readMeta is the MetaFile of a directory, empty where it has none or one that is not YAML (Read names that).
func readMeta(fsys fs.FS, dir string) dirMeta {
	var m dirMeta
	if data, err := fs.ReadFile(fsys, path.Join(dir, MetaFile)); err == nil {
		_ = yaml.Unmarshal(data, &m)
	}
	return m
}

// readGroups reads the GroupsFile of a backup into the groups of an import, their admins and members by account; a
// person who has no account here is named and left out.
func readGroups(fsys fs.FS, byLogin map[string]string, warn func(string, ...any)) ([]db.ImportedGroup, error) {
	data, err := fs.ReadFile(fsys, GroupsFile)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	var f groupsFile
	if err := yaml.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("%s: not valid YAML: %w", GroupsFile, err)
	}
	if f.Format > Format {
		return nil, fmt.Errorf("%s: format %d is newer than this UnderDoc reads (%d)", GroupsFile, f.Format, Format)
	}
	var out []db.ImportedGroup
	for _, g := range f.Groups {
		ids := func(logins []string, what string) []string {
			var found []string
			for _, login := range logins {
				if id, ok := byLogin[login]; ok {
					found = append(found, id)
				} else {
					warn("%s: group %q: the %s %s has no account here, it was left out", GroupsFile, g.Name, what, login)
				}
			}
			return found
		}
		ig := db.ImportedGroup{Name: g.Name, Description: g.Description, Parents: g.Parents, Exact: true, Synced: g.Synced,
			Admins: ids(g.Admins, "admin"), Members: ids(g.Members, "member")}
		if g.Archived != "" {
			on, err := time.Parse(time.RFC3339Nano, g.Archived)
			if err != nil {
				return nil, fmt.Errorf("%s: group %q: archived %q is no time: %w", GroupsFile, g.Name, g.Archived, err)
			}
			ig.Archived, ig.ArchivedOn = true, on
		}
		out = append(out, ig)
	}
	return out, nil
}
