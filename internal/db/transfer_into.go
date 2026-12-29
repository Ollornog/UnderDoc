// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// An import into a place (T-111): a tree read from a file of a stranger, such as a zip of Markdown folders, becomes one
// folder under an object the importer may create in. It inherits the rights of that place, and nothing in the tree
// grants a right, makes something private, names an owner or claims where it came from. Its text is held to what the
// editor holds it to.

// Picture is a picture a page brings (T-111): its blocks show it by Token, which the import replaces with the address of
// the attachment it makes. File is where the reader of the tree found it; Blob and Size say where it is in the store.
type Picture struct {
	Token, File, Name, ContentType string
	Blob                           string
	Size                           int64
}

// MayImportInto returns the place a tree may come into (ImportSet.Into): a collection, folder or page of the documents
// the viewer sees and may create in. Ask it before the files of an import are stored.
func (db *DB) MayImportInto(ctx context.Context, into, viewer string) (Object, error) {
	p, err := db.Object(ctx, into, viewer)
	if err != nil {
		return Object{}, err
	}
	if err := db.mayDo(ctx, p, viewer, ActCreate); err != nil {
		return Object{}, err
	}
	if p.Area == AreaFiles || (p.Kind != KindCollection && p.Kind != KindFolder && p.Kind != KindPage) {
		return Object{}, ErrPlace
	}
	return p, nil
}

// checkInto tells whether a set is one an import into a place takes: one tree and nothing beside it.
func checkInto(set ImportSet) error {
	if len(set.Tops) != 1 || len(set.Groups) > 0 || len(set.Locked) > 0 || set.Owners || set.Tops[0].Owner != "" ||
		set.Tops[0].Files != nil || len(set.Tops[0].Tools) > 0 {
		return errors.New("an import into a place takes one tree of pages")
	}
	return nil
}

// intoTree takes out of a tree what must not come into a place: rights, privacy, owners, IDs, checks and records of a
// source. A collection becomes a folder. before gets the ID each node brought, so links by it still find the node.
func intoTree(n *Node, before map[*Node]string) {
	if n.ID != "" {
		before[n], n.ID = n.ID, ""
	}
	if n.Kind == KindCollection {
		n.Kind = KindFolder
	}
	n.Access, n.Breaks, n.Private, n.Archived, n.Template = "", false, false, false, false
	n.Entries, n.OwnerLogin, n.Source, n.History = nil, "", nil, nil
	n.CheckedName, n.CheckedAt = "", time.Time{}
	for _, k := range n.Kids {
		intoTree(k, before)
	}
}

// intoPosition holds the place as anything new in it does and returns the position after what it holds.
func intoPosition(ctx context.Context, tx pgx.Tx, into string) (int, error) {
	if err := holdParent(ctx, tx, into); err != nil {
		return 0, err
	}
	var position int
	err := tx.QueryRow(ctx, "SELECT coalesce(max(position) + 1, 0) FROM objects WHERE parent = $1", into).Scan(&position)
	return position, err
}

// addPictures makes the attachments of a page an import brings and returns what puts their addresses into its text.
func (db *DB) addPictures(ctx context.Context, tx pgx.Tx, page, author string, pictures []Picture, have func(string) bool) (*strings.Replacer, error) {
	var pairs []string
	for _, p := range pictures {
		if p.Blob == "" || have == nil || !have(p.Blob) {
			return nil, fmt.Errorf("the picture %s is not in the content store", p.File)
		}
		if err := db.checkRoom(ctx, tx, "", p.Size); err != nil {
			return nil, fmt.Errorf("the picture %s: %w", p.File, err)
		}
		if _, err := tx.Exec(ctx, "INSERT INTO blobs (sha256, size) VALUES ($1, $2) ON CONFLICT (tenant, sha256) DO NOTHING", p.Blob, p.Size); err != nil {
			return nil, err
		}
		attachment, err := addAttachment(ctx, tx, page, author, p.Blob, p.Size, p.Name, p.ContentType)
		if err != nil {
			return nil, err
		}
		pairs = append(pairs, p.Token, AttachmentPath(page, attachment))
	}
	return strings.NewReplacer(pairs...), nil
}
