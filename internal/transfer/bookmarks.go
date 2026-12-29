// SPDX-License-Identifier: MIT

package transfer

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"path"

	"github.com/Ollornog/UnderDoc/internal/db"
)

// BookmarksFile lies at the root of each collection of UnderDoc's own backup that holds bookmarks (T-118): the address,
// description and date of each by the ID of its object. The object itself, with its title, tags and place, is in the
// tree as every object of a module is (ADR-38). Only the command line writes it.
const BookmarksFile = ".underdoc-bookmarks.json"

// writeBookmarks writes the BookmarksFile of a collection, none where it holds no bookmark.
func (w *writer) writeBookmarks(dir string, top *db.Node) error {
	found := map[string]db.BookmarkOut{}
	var walk func(n *db.Node)
	walk = func(n *db.Node) {
		if b, ok := w.backup.Bookmarks[n.ID]; ok && n.Kind == db.KindBookmark {
			found[n.ID] = b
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
	return w.put(path.Join(dir, BookmarksFile), data)
}

// readBookmarks puts the addresses of the BookmarksFile of a collection on its bookmarks (db.Node.Bookmark); the import
// checks each.
func readBookmarks(fsys fs.FS, top *db.Node) error {
	data, err := readBounded(fsys, BookmarksFile)
	if err != nil || data == nil {
		return err
	}
	var found map[string]db.BookmarkOut
	if err := json.Unmarshal(data, &found); err != nil {
		return fmt.Errorf("%s: %w", BookmarksFile, err)
	}
	var walk func(n *db.Node)
	walk = func(n *db.Node) {
		if b, ok := found[n.ID]; ok && n.Kind == db.KindBookmark {
			n.Bookmark = &b
		}
		for _, k := range n.Kids {
			walk(k)
		}
	}
	walk(top)
	return nil
}
