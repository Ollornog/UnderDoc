// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
)

// The content of a list in an export and an import (T-107, ADR-38): accounts go by their login, which means the same on
// another instance. The backup of the command line carries the rows with their history (T-109); the zip of the web
// leaves the objects of modules out.

// ListData is the content of a list.
type ListData struct {
	Fields []ListField   `json:"fields"`
	Rows   []ListRowData `json:"rows"`
}

// ListRowData is a row of a list in an export, in its place.
type ListRowData struct {
	ID        string            `json:"id"`
	Version   int               `json:"version"`
	Values    map[string]any    `json:"values"`
	CreatedBy string            `json:"created_by,omitempty"`
	Created   time.Time         `json:"created"`
	ChangedBy string            `json:"changed_by,omitempty"`
	Changed   time.Time         `json:"changed"`
	History   []ListVersionData `json:"history,omitempty"`
}

// ListVersionData is an earlier or the newest version of a row.
type ListVersionData struct {
	Version int            `json:"version"`
	Values  map[string]any `json:"values"`
	Author  string         `json:"author,omitempty"`
	At      time.Time      `json:"at"`
}

// personsByLogin puts the login of its account in place of every person of values, by the person fields of a list; a
// person without an account is left out.
func personsByLogin(fields []ListField, values map[string]any, logins map[string]string) {
	for _, f := range fields {
		if account, ok := values[f.ID].(string); ok && f.Type == FieldPerson {
			if login := logins[account]; login != "" {
				values[f.ID] = login
			} else {
				delete(values, f.ID)
			}
		}
	}
}

// fillLists gives each list among the nodes its content, with the history of its rows.
func (db *DB) fillLists(ctx context.Context, byID map[string]*Node, logins map[string]string) error {
	for listID, n := range byID {
		if n.Kind != KindList {
			continue
		}
		fields, err := listFields(ctx, db.pool, listID)
		if err != nil {
			return err
		}
		n.List = &ListData{Fields: fields, Rows: []ListRowData{}}
		rows, err := db.pool.Query(ctx, "SELECT "+rowColumns+" FROM list_rows WHERE list = $1 ORDER BY position, id", listID)
		if err != nil {
			return err
		}
		found, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (ListRow, error) { return scanRow(row) })
		if err != nil {
			return err
		}
		at := map[string]int{}
		for _, r := range found {
			personsByLogin(fields, r.Data, logins)
			at[r.ID] = len(n.List.Rows)
			n.List.Rows = append(n.List.Rows, ListRowData{ID: r.ID, Version: r.Version, Values: r.Data,
				CreatedBy: logins[r.CreatedBy], Created: r.Created.UTC(), ChangedBy: logins[r.ChangedBy], Changed: r.Changed.UTC()})
		}
		versions, err := db.pool.Query(ctx, "SELECT row_id, version, data, author, at FROM list_row_history WHERE list = $1 ORDER BY row_id, version", listID)
		if err != nil {
			return err
		}
		var rowID, author string
		var v ListVersionData
		var data map[string]any
		if _, err := pgx.ForEachRow(versions, []any{&rowID, &v.Version, &data, &author, &v.At}, func() error {
			personsByLogin(fields, data, logins)
			i, ok := at[rowID]
			if ok {
				n.List.Rows[i].History = append(n.List.Rows[i].History, ListVersionData{Version: v.Version, Values: data, Author: logins[author], At: v.At.UTC()})
			}
			data = nil
			return nil
		}); err != nil {
			return err
		}
	}
	return nil
}

// listKey is the form of the ID of a field or a row, which an import keeps: they count within their list only.
var listKey = regexp.MustCompile(`^[a-z0-9]{1,40}$`)

// importList writes the content of a list made by an import. It goes through the checks of the API: a field that cannot
// be stops the import, a value that does not fit is left out and named. A person is found by login in accounts, never
// guessed; whoever made or changed a row is found in authors, which only a backup has, else it is the owner. Links to
// objects of the import in texts follow them.
func importList(ctx context.Context, tx pgx.Tx, listID, owner string, n *Node, accounts, authors, ids map[string]string, result *Imported) error {
	if n.Kind != KindList {
		return fmt.Errorf("%w: only a list has fields and rows", ErrList)
	}
	data := n.List
	if len(data.Fields) > MaxListFields || len(data.Rows) > MaxListRows {
		return ErrTooMany
	}
	fields := map[string]ListField{}
	for i, f := range data.Fields {
		if _, twice := fields[f.ID]; twice || !listKey.MatchString(f.ID) {
			return fmt.Errorf("%w: the ID %q of a field", ErrList, f.ID)
		}
		if err := checkField(&f); err != nil {
			return err
		}
		fields[f.ID] = f
		if _, err := tx.Exec(ctx, "INSERT INTO list_fields (list, id, name, type, choices, position) VALUES ($1, $2, $3, $4, $5, $6)",
			listID, f.ID, f.Name, f.Type, f.Choices, i+1); err != nil {
			return sameName(err)
		}
	}
	// Each thing left out is named once, not once for every row and version.
	named := map[string]bool{}
	leftOut := func(what string) {
		if !named[what] {
			named[what] = true
			result.Skipped = append(result.Skipped, fmt.Sprintf("%s: %s", n.Title, what))
		}
	}
	values := func(in map[string]any) map[string]any {
		out := map[string]any{}
		for fieldID, v := range in {
			f, ok := fields[fieldID]
			if !ok || v == nil || !validValue(f, v, true) {
				leftOut(fmt.Sprintf("a value that does not fit its field %q was left out", f.Name))
				continue
			}
			switch {
			case f.Type == FieldPerson:
				login, _ := v.(string)
				account, ok := accounts[login]
				if !ok {
					leftOut(fmt.Sprintf("the person %s has no account here, the values naming them were left out", login))
					continue
				}
				v = account
			case f.Type == FieldText:
				text, _ := v.(string)
				v = relink(text, ids)
			}
			out[fieldID] = v
		}
		return out
	}
	author := func(login string) string {
		if account, ok := authors[login]; ok {
			return account
		}
		if login != "" && authors != nil {
			leftOut(fmt.Sprintf("%s has no account here, what they wrote counts as the owner's", login))
		}
		return owner
	}
	now := time.Now()
	when := func(at time.Time) time.Time {
		if at.IsZero() || at.After(now) {
			return now
		}
		return at
	}
	seen := map[string]bool{}
	for i, r := range data.Rows {
		if seen[r.ID] || !listKey.MatchString(r.ID) {
			return fmt.Errorf("%w: the ID %q of a row", ErrList, r.ID)
		}
		seen[r.ID] = true
		version := max(r.Version, 1)
		if _, err := tx.Exec(ctx, `INSERT INTO list_rows (list, id, position, version, data, created_by, created, changed_by, changed)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
			listID, r.ID, i+1, version, values(r.Values), author(r.CreatedBy), when(r.Created), author(r.ChangedBy), when(r.Changed)); err != nil {
			return err
		}
		// The earlier versions of a backup; as for pages, a plain import brings the rows as they stand only, since it sets
		// no horizons for who reads them. The one that stands is written from the row itself.
		var versions []ListVersionData
		if authors != nil {
			versions = slices.Clone(r.History)
		}
		slices.SortFunc(versions, func(a, b ListVersionData) int { return a.Version - b.Version })
		last := 0
		for _, v := range versions {
			if v.Version <= last || v.Version >= version {
				continue
			}
			last = v.Version
			if _, err := tx.Exec(ctx, "INSERT INTO list_row_history (list, row_id, version, data, author, at) VALUES ($1, $2, $3, $4, $5, $6)",
				listID, r.ID, v.Version, values(v.Values), author(v.Author), when(v.At)); err != nil {
				return err
			}
		}
		if err := keepImported(ctx, tx, listID, r.ID); err != nil {
			return err
		}
	}
	return nil
}
