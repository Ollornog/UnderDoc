// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/bookmarks"
)

// Bookmarks of the module Bookmarks (M-25, T-118, T-119, migration 113). A bookmark is an object of the kind bookmark
// (ADR-38): its title, tags, place and rights are those of the object, and this table holds its address and
// description. Nothing of the linked site is kept.

// KindBookmark is the kind of object of a bookmark.
const KindBookmark = "bookmark"

// Bookmark is a bookmark as its reader sees it.
type Bookmark struct {
	Object
	URL   string    `json:"url"`
	Note  string    `json:"note"`
	Added time.Time `json:"added"`
}

// BookmarksImported says what an import of bookmarks did.
type BookmarksImported struct {
	Top       Object // the folder the import made
	Folders   int
	Bookmarks int
	Known     int // bookmarks left out as their address is already a bookmark the person reads
	Refused   int // bookmarks left out as their address is no plain web link or their description too long
}

// ErrBookmarkURL is a bookmark without a plain http or https address (bookmarks.CheckURL).
var ErrBookmarkURL = errors.New("a bookmark needs a plain http or https address")

// ErrBookmarkNote is a description of a bookmark beyond bookmarks.MaxDescription characters or with a zero byte.
var ErrBookmarkNote = errors.New("the description of a bookmark is at most 4000 characters of text")

// checkBookmark returns the address as bookmarks.CheckURL writes it, and refuses a description the table does not take.
func checkBookmark(url, note string) (string, error) {
	u, err := bookmarks.CheckURL(url)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrBookmarkURL, err)
	}
	if utf8.RuneCountInString(note) > bookmarks.MaxDescription || !utf8.ValidString(note) || strings.ContainsRune(note, 0) {
		return "", ErrBookmarkNote
	}
	return u, nil
}

func insertBookmark(ctx context.Context, tx pgx.Tx, objectID, url, note string, added time.Time) error {
	var when *time.Time
	if !added.IsZero() {
		when = &added
	}
	_, err := tx.Exec(ctx, `INSERT INTO bookmarks (object, url, description, added) VALUES ($1, $2, $3, $4)`, objectID, url, note, when)
	return err
}

// CreateBookmark makes a bookmark inside parent, where the person may create, with its tags.
func (db *DB) CreateBookmark(ctx context.Context, owner account.User, parent, title, url, note string, tags []string) (Bookmark, error) {
	if !IsModuleKind(KindBookmark) {
		return Bookmark{}, ErrUnknownKind
	}
	url, err := checkBookmark(url, note)
	if err != nil {
		return Bookmark{}, err
	}
	clean, err := CleanTags(tags)
	if err != nil {
		return Bookmark{}, err
	}
	p, err := db.Object(ctx, parent, owner.ID)
	if err != nil {
		return Bookmark{}, err
	}
	if err := db.mayDo(ctx, p, owner.ID, ActCreate); err != nil {
		return Bookmark{}, err
	}
	if holdsNothing(p.Kind) || p.Area != AreaDocs {
		return Bookmark{}, ErrPlace
	}
	var out Bookmark
	err = pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		o, err := insertObject(ctx, tx, Object{Kind: KindBookmark, Title: title, Owner: owner.ID, Parent: parent, Tags: clean})
		if err != nil {
			return err
		}
		if err := insertBookmark(ctx, tx, o.ID, url, note, time.Time{}); err != nil {
			return err
		}
		out = Bookmark{Object: o, URL: url, Note: note}
		return nil
	})
	return out, err
}

// BookmarkOf returns a bookmark the viewer may read, or ErrNotFound. One made by New of the workspace as any object of a
// module (CreateObject) has no address yet: URL is empty until EditBookmark gives it one.
func (db *DB) BookmarkOf(ctx context.Context, objectID, viewer string) (Bookmark, error) {
	o, err := db.Object(ctx, objectID, viewer)
	if err != nil {
		return Bookmark{}, err
	}
	if o.Kind != KindBookmark {
		return Bookmark{}, ErrNotFound
	}
	b := Bookmark{Object: o}
	var added *time.Time
	err = db.pool.QueryRow(ctx, `SELECT url, description, added FROM bookmarks WHERE object = $1`, objectID).Scan(&b.URL, &b.Note, &added)
	if errors.Is(err, pgx.ErrNoRows) {
		return b, nil
	}
	if added != nil {
		b.Added = *added
	}
	return b, err
}

// EditBookmark changes the address and the description of a bookmark the viewer may change; its title and tags change
// as those of any object (Rename, SetTags). As a rename, it waits for nothing in an archived space and holds the object
// while it writes.
func (db *DB) EditBookmark(ctx context.Context, objectID, viewer, url, note string) (Bookmark, error) {
	b, err := db.BookmarkOf(ctx, objectID, viewer)
	if err != nil {
		return Bookmark{}, err
	}
	if err := db.mayDo(ctx, b.Object, viewer, ActWrite); err != nil {
		return Bookmark{}, err
	}
	if url, err = checkBookmark(url, note); err != nil {
		return Bookmark{}, err
	}
	err = pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT 1 FROM objects WHERE id = $1 FOR NO KEY UPDATE", objectID); err != nil {
			return err
		}
		if err := holdSpace(ctx, tx, objectID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO bookmarks (object, url, description) VALUES ($1, $2, $3)
			ON CONFLICT (tenant, object) DO UPDATE SET url = EXCLUDED.url, description = EXCLUDED.description`, objectID, url, note); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE objects SET changed = now() WHERE id = $1`, objectID)
		return err
	})
	if err != nil {
		return Bookmark{}, err
	}
	b.URL, b.Note = url, note
	return b, nil
}

// KnownBookmarks returns the addresses of the bookmarks the viewer may read, of the tenant, outside the trash: what an
// import leaves out. A bookmark the viewer may not read is not told apart from none.
func (db *DB) KnownBookmarks(ctx context.Context, viewer string) (map[string]bool, error) {
	rows, err := db.pool.Query(ctx, `SELECT b.url FROM bookmarks b JOIN objects o ON o.id = b.object
		WHERE `+alive+` AND `+visible, viewer)
	if err != nil {
		return nil, err
	}
	urls, err := pgx.CollectRows(rows, pgx.RowTo[string])
	known := make(map[string]bool, len(urls))
	for _, u := range urls {
		known[u] = true
	}
	return known, err
}

// ImportBookmarks makes one folder named title under into with the folders and bookmarks of a file of a browser
// (T-119): into is checked as every import into a place is (MayImportInto), a request of an agent is refused as every
// import is (a visitor of a share link has no account to import with), and the folder inherits the rights of its place.
// A bookmark whose address, by key, the viewer reads already as a bookmark, or that came earlier in the same file, is
// left out and counted in Known (bookmarks.Key). A bookmark whose address is no plain web link is left out and counted
// in Refused, and so are its tags that are none here, one by one.
func (db *DB) ImportBookmarks(ctx context.Context, viewer, into, title string, nodes []bookmarks.Node) (BookmarksImported, error) {
	if !IsModuleKind(KindBookmark) {
		return BookmarksImported{}, ErrUnknownKind
	}
	if err := noAgent(ctx); err != nil {
		return BookmarksImported{}, err
	}
	if _, err := db.MayImportInto(ctx, into, viewer); err != nil {
		return BookmarksImported{}, err
	}
	known, err := db.KnownBookmarks(ctx, viewer)
	if err != nil {
		return BookmarksImported{}, err
	}
	seen := map[string]bool{}
	for u := range known {
		seen[bookmarks.Key(u)] = true
	}
	var result BookmarksImported
	err = pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		top, err := insertObject(ctx, tx, Object{Kind: KindFolder, Title: title, Owner: viewer, Parent: into})
		if err != nil {
			return err
		}
		result.Top = top
		var add func(parent string, nodes []bookmarks.Node) error
		add = func(parent string, nodes []bookmarks.Node) error {
			for _, n := range nodes {
				var tags []string
				for _, tag := range n.Tags {
					// A tag a browser wrote that is none here is left out, not the bookmark.
					if one, err := CleanTags([]string{tag}); err == nil && len(one) == 1 && !slices.Contains(tags, one[0]) && len(tags) < MaxTags {
						tags = append(tags, one[0])
					}
				}
				if n.URL == "" {
					f, err := insertObject(ctx, tx, Object{Kind: KindFolder, Title: n.Title, Owner: viewer, Parent: parent})
					if err != nil {
						return err
					}
					result.Folders++
					if err := add(f.ID, n.Children); err != nil {
						return err
					}
					continue
				}
				u, err := checkBookmark(n.URL, n.Description)
				if err != nil {
					result.Refused++
					continue
				}
				if k := bookmarks.Key(u); seen[k] {
					result.Known++
					continue
				} else {
					seen[k] = true
				}
				o, err := insertObject(ctx, tx, Object{Kind: KindBookmark, Title: n.Title, Owner: viewer, Parent: parent, Tags: tags})
				if err != nil {
					return err
				}
				if err := insertBookmark(ctx, tx, o.ID, u, n.Description, n.Added); err != nil {
					return err
				}
				result.Bookmarks++
			}
			return nil
		}
		return add(top.ID, nodes)
	})
	if err != nil {
		return BookmarksImported{}, err
	}
	return result, nil
}

// BookmarksIn returns the bookmarks among objectIDs that the viewer may read, by ID: what an export for a browser writes
// of a tree (T-119). One the viewer may not read is not there.
func (db *DB) BookmarksIn(ctx context.Context, viewer string, objectIDs []string) (map[string]Bookmark, error) {
	rows, err := db.pool.Query(ctx, `SELECT b.object, b.url, b.description, b.added FROM bookmarks b JOIN objects o ON o.id = b.object
		WHERE o.id = ANY($2::text[]) AND `+alive+` AND `+visible, viewer, objectIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]Bookmark{}
	for rows.Next() {
		var id string
		var b Bookmark
		var added *time.Time
		if err := rows.Scan(&id, &b.URL, &b.Note, &added); err != nil {
			return nil, err
		}
		if added != nil {
			b.Added = *added
		}
		out[id] = b
	}
	return out, rows.Err()
}
