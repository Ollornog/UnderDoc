// SPDX-License-Identifier: MIT

package transfer

import (
	"path"

	"github.com/Ollornog/UnderDoc/internal/db"
)

// PicturesDir is the directory of a readable export that holds the pictures its pages show.
const PicturesDir = "_pictures"

// Readable writes the pages of a tree as Markdown files to read elsewhere (T-102, docs/export.md): the names and folders
// of Write, and no record of UnderDoc, so nothing of it is imported back as it was. text gives the file of a page; up
// leads from that file to the top of the export, "" or "../" repeated, for what the page shows out of PicturesDir.
func Readable(top *db.Node, text func(n *db.Node, up string) ([]byte, error), put Put) error {
	var walk func(dir, up string, names *namer, n *db.Node) error
	walk = func(dir, up string, names *namer, n *db.Node) error {
		if db.IsDivider(n.Kind) {
			return nil
		}
		sub := path.Join(dir, names.take(n.Title))
		if n.Kind == db.KindPage || n.Kind == db.KindNotes {
			data, err := text(n, up)
			if err != nil {
				return err
			}
			if err := put(sub+".md", data); err != nil {
				return err
			}
		}
		below := newNamer()
		for _, k := range n.Kids {
			if err := walk(sub, up+"../", below, k); err != nil {
				return err
			}
		}
		return nil
	}
	return walk("", "", newNamer(PicturesDir), top)
}
