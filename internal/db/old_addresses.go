// SPDX-License-Identifier: MIT

package db

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

// OldAddress is an address a wiki had before it moved in (T-192, migration 145): the path a request names, decoded,
// the object it became, and the account it holds for alone, "" for everyone. In ImportSet.Addresses Object is the key
// of a node of the import (Node.Key) or the ID it brings, and Person may stand for an account the import makes
// (NewAccountRef).
type OldAddress struct {
	Path, Object, Person string
}

// MaxOldAddress is how long the path of an old address may be.
const MaxOldAddress = 2000

// checkOldPath checks the path of an old address: with its leading slash, one line, at most MaxOldAddress bytes.
func checkOldPath(p string) error {
	if !strings.HasPrefix(p, "/") || len(p) > MaxOldAddress || !utf8.ValidString(p) || strings.ContainsAny(p, "\x00\r\n") {
		return fmt.Errorf("the old address %q is no path of a request", p)
	}
	return nil
}

// importAddresses writes the old addresses of an import in its transaction, after its objects (ids: what each key or
// ID of the import became). One whose object the import did not make is left out and named, as is a second one for the
// same path and person: the first holds.
func importAddresses(ctx context.Context, tx pgx.Tx, set ImportSet, ids map[string]string, result *Imported) error {
	// A file, folder or root of the view Files of a space is named by the ID it brings (FileNode.ID), as its import
	// may have renamed it.
	files := map[string]bool{}
	var walk func(n *FileNode)
	walk = func(n *FileNode) {
		files[n.ID] = true
		for _, k := range n.Kids {
			walk(k)
		}
	}
	for _, t := range set.Tops {
		if t.Files != nil {
			walk(t.Files)
		}
	}
	seen := map[[2]string]bool{}
	for _, a := range set.Addresses {
		if err := checkOldPath(a.Path); err != nil {
			return err
		}
		object, ok := ids[a.Object]
		if !ok && files[a.Object] {
			object, ok = cmp.Or(result.Files.Renamed[a.Object], a.Object), true
		}
		if !ok {
			result.Warnings = append(result.Warnings, fmt.Sprintf("old address %s: the import made nothing it names", a.Path))
			continue
		}
		at := [2]string{a.Path, a.Person}
		if seen[at] {
			result.Warnings = append(result.Warnings, fmt.Sprintf("old address %s: named twice, the first holds", a.Path))
			continue
		}
		seen[at] = true
		tag, err := tx.Exec(ctx, `INSERT INTO old_addresses (path, person, object) VALUES ($1, $2, $3)
			ON CONFLICT (tenant, path, person) DO NOTHING`, a.Path, a.Person, object)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			result.Warnings = append(result.Warnings, fmt.Sprintf("old address %s: here already, it keeps where it leads", a.Path))
			continue
		}
		result.Addresses++
	}
	return nil
}

// OldAddressFor is where an old address leads the viewer (T-192): the object, where the viewer may read it, of the entry
// for the viewer alone, else of the one for everyone. ErrNotFound where there is none, or where the viewer may not read
// it, in the trash or not: the same answer, so an old address tells nobody what they may not see.
func (db *DB) OldAddressFor(ctx context.Context, path, viewer string) (Object, error) {
	if viewer == "" || checkOldPath(path) != nil {
		return Object{}, ErrNotFound
	}
	var object string
	err := db.pool.QueryRow(ctx, `SELECT object FROM old_addresses WHERE path = $1 AND person IN ('', $2)
		ORDER BY person = '' LIMIT 1`, path, viewer).Scan(&object)
	if errors.Is(err, pgx.ErrNoRows) {
		return Object{}, ErrNotFound
	}
	if err != nil {
		return Object{}, err
	}
	return db.Object(ctx, object, viewer)
}
