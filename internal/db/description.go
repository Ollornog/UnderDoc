// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

// MaxDescription is the most characters a description has (ADR-34): one line that says what an object is for, as an
// agent reads it in a list and a person in the drawer.
const MaxDescription = 120

// ErrDescription is a description longer than MaxDescription.
var ErrDescription = errors.New("a description is one line of at most 120 characters")

// SetDescription sets the description of an object the viewer may change (T-37): in the browser, through MCP and the
// import alike. Line breaks become spaces; an empty one removes it.
func (db *DB) SetDescription(ctx context.Context, objectID, viewer, description string) (Object, error) {
	description = strings.Join(strings.Fields(description), " ")
	if utf8.RuneCountInString(description) > MaxDescription || !utf8.ValidString(description) {
		return Object{}, ErrDescription
	}
	o, err := db.Object(ctx, objectID, viewer)
	if err != nil {
		return Object{}, err
	}
	if IsDivider(o.Kind) {
		return Object{}, ErrPlace
	}
	if err := db.proposeOr(ctx, o, viewer, ProposeDescription, description, false); err != nil {
		return Object{}, err
	}
	if err := db.mayDo(ctx, o, viewer, ActWrite); err != nil {
		return Object{}, err
	}
	var described Object
	err = db.asSeen(ctx, objectID, ProposeDescription, func(tx pgx.Tx) error {
		described, err = scan(tx.QueryRow(ctx, "UPDATE objects SET description = $2, changed = now() WHERE id = $1 RETURNING "+columns, objectID, description))
		return err
	})
	return described, err
}
