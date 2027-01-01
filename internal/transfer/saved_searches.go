// SPDX-License-Identifier: MIT

package transfer

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"path"

	"github.com/Ollornog/UnderDoc/internal/db"
)

// SavedSearchesFile lies at the root of each collection of UnderDoc's own backup that holds saved searches (T-207): the
// query of each by the ID of its object, never a hit. The object itself, with its title and place, is in the tree as
// every object of a module is (ADR-38). Only the command line writes it.
const SavedSearchesFile = ".underdoc-saved-searches.json"

// writeSavedSearches writes the SavedSearchesFile of a collection, none where it holds no saved search.
func (w *writer) writeSavedSearches(dir string, top *db.Node) error {
	found := map[string]db.SavedSearchOut{}
	var walk func(n *db.Node)
	walk = func(n *db.Node) {
		if s, ok := w.backup.SavedSearches[n.ID]; ok && n.Kind == db.KindSearch {
			found[n.ID] = s
		}
		for _, k := range n.Kids {
			walk(k)
		}
	}
	walk(top)
	if len(found) == 0 {
		return nil
	}
	data, err := json.Marshal(found)
	if err != nil {
		return err
	}
	return w.put(path.Join(dir, SavedSearchesFile), data)
}

// readSavedSearches puts the queries of the SavedSearchesFile of a collection on its saved searches
// (db.Node.SavedSearch); the import checks each.
func readSavedSearches(fsys fs.FS, top *db.Node) error {
	data, err := readBounded(fsys, SavedSearchesFile)
	if err != nil || data == nil {
		return err
	}
	var found map[string]db.SavedSearchOut
	if err := json.Unmarshal(data, &found); err != nil {
		return fmt.Errorf("%s: %w", SavedSearchesFile, err)
	}
	var walk func(n *db.Node)
	walk = func(n *db.Node) {
		if s, ok := found[n.ID]; ok && n.Kind == db.KindSearch {
			n.SavedSearch = &s
		}
		for _, k := range n.Kids {
			walk(k)
		}
	}
	walk(top)
	return nil
}
