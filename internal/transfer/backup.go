// SPDX-License-Identifier: MIT

package transfer

import (
	"slices"
	"time"

	"go.yaml.in/yaml/v4"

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
	Groups []db.GroupOut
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
