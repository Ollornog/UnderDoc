// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/Ollornog/UnderDoc/internal/pagekind"
)

// Fields are the fields of a page (T-65, T-66, migration 066): short facts it holds besides its text, as a team wiki
// keeps them in its front matter. Category, By, Plus and Status make the tables of ideas and projects on overviews;
// NetPlan and NetPlanTarget name the YAML files of a network plan, the actual one and the target, by their address
// (`underdoc:<id>`, or `file:<name>` for a file an import has not found). Each is one line. SearchTerms are further
// spellings and abbreviations the search also finds the page by (T-63), as who writes it adds them.
type Fields struct {
	Category      string `json:"category,omitempty" yaml:"category,omitempty"`
	By            string `json:"by,omitempty" yaml:"by,omitempty"`
	Plus          *int   `json:"plus,omitempty" yaml:"plus,omitempty"`
	Status        string `json:"status,omitempty" yaml:"status,omitempty"`
	NetPlan       string `json:"netplan,omitempty" yaml:"netplan,omitempty"`
	NetPlanTarget string `json:"netplan_target,omitempty" yaml:"netplan_target,omitempty"`
	// Nil is a list that is not named, which keeps the stored one; an empty list removes it.
	SearchTerms []string `json:"search_terms,omitzero" yaml:"search_terms,omitempty"`
}

// Limits of the fields, in characters.
const (
	maxFieldText = 80
	maxFieldFile = 300
	// MaxSearchTerms is the most search terms a page has; each is one line of at most 80 characters.
	MaxSearchTerms = 20
	// MaxPlus is the highest count of plus.
	MaxPlus = 1_000_000
)

// ErrFields is a field that is not one line within its limit, or a count of plus out of its range.
var ErrFields = errors.New("a field is one line: category, by and status of at most 80 characters, a network plan file of at most 300, plus a count from 0 to 1000000, at most 20 search terms of at most 80 characters")

// Empty tells that a page holds no field.
func (f Fields) Empty() bool {
	return f.Category == "" && f.By == "" && f.Plus == nil && f.Status == "" && f.NetPlan == "" && f.NetPlanTarget == "" && len(f.SearchTerms) == 0
}

// Listed tells that a page holds a field the tables of ideas and projects show.
func (f Fields) Listed() bool {
	return f.Category != "" || f.By != "" || f.Plus != nil || f.Status != ""
}

// clean trims the fields and checks their limits.
func (f Fields) clean() (Fields, error) {
	for _, s := range []*string{&f.Category, &f.By, &f.Status, &f.NetPlan, &f.NetPlanTarget} {
		*s = strings.TrimSpace(*s)
		if strings.ContainsAny(*s, "\r\n") || !utf8.ValidString(*s) {
			return Fields{}, ErrFields
		}
	}
	for _, s := range []string{f.Category, f.By, f.Status} {
		if utf8.RuneCountInString(s) > maxFieldText {
			return Fields{}, ErrFields
		}
	}
	for _, s := range []string{f.NetPlan, f.NetPlanTarget} {
		if utf8.RuneCountInString(s) > maxFieldFile {
			return Fields{}, ErrFields
		}
	}
	if f.Plus != nil && (*f.Plus < 0 || *f.Plus > MaxPlus) {
		return Fields{}, ErrFields
	}
	var err error
	f.SearchTerms, err = cleanTerms(f.SearchTerms)
	return f, err
}

// cleanTerms trims the search terms, drops the empty ones and those that stand twice, however they are written, and
// checks the limits. Nil stays nil.
func cleanTerms(terms []string) ([]string, error) {
	if terms == nil {
		return nil, nil
	}
	out, seen := []string{}, map[string]bool{}
	for _, t := range terms {
		if strings.ContainsAny(t, "\r\n\x00") || !utf8.ValidString(t) {
			return nil, ErrFields
		}
		t = strings.Join(strings.Fields(t), " ")
		if t == "" || seen[strings.ToLower(t)] {
			continue
		}
		if utf8.RuneCountInString(t) > maxFieldText {
			return nil, ErrFields
		}
		seen[strings.ToLower(t)] = true
		out = append(out, t)
	}
	if len(out) > MaxSearchTerms {
		return nil, ErrFields
	}
	return out, nil
}

// CheckFields gives the fields as they are kept, trimmed, or ErrFields: what an import checks before it keeps them.
func CheckFields(f Fields) (Fields, error) { return f.clean() }

// stored is the fields as the database keeps them, checked.
func (f Fields) stored() ([]byte, error) {
	f, err := f.clean()
	if err != nil {
		return nil, err
	}
	return json.Marshal(f)
}

func decodeFields(raw []byte) (Fields, error) {
	var f Fields
	if len(raw) == 0 {
		return f, nil
	}
	err := json.Unmarshal(raw, &f)
	return f, err
}

// PageFields returns the fields of a page the viewer reads.
func (db *DB) PageFields(ctx context.Context, objectID, viewer string) (Fields, error) {
	if _, err := db.Object(ctx, objectID, viewer); err != nil {
		return Fields{}, err
	}
	var raw []byte
	if err := db.pool.QueryRow(ctx, `SELECT fields FROM objects WHERE id = $1`, objectID).Scan(&raw); err != nil {
		return Fields{}, err
	}
	return decodeFields(raw)
}

// SetPageFields sets all fields of a page the viewer may change, in the browser and through MCP alike; empty fields
// remove them, but the search terms stay unless the list is named. Only a page has fields.
func (db *DB) SetPageFields(ctx context.Context, objectID, viewer string, f Fields) (Fields, error) {
	raw, err := f.stored()
	if err != nil {
		return Fields{}, err
	}
	o, err := db.Object(ctx, objectID, viewer)
	if err != nil {
		return Fields{}, err
	}
	if o.Kind != KindPage {
		return Fields{}, ErrPlace
	}
	if err := db.proposeOr(ctx, o, viewer, ProposeFields, f, false); err != nil {
		return Fields{}, err
	}
	if err := db.mayDo(ctx, o, viewer, ActWrite); err != nil {
		return Fields{}, err
	}
	var stored []byte
	if err := db.asSeen(ctx, objectID, ProposeFields, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `UPDATE objects SET fields = CASE WHEN $3 AND fields ? 'search_terms'
			THEN $2::jsonb || jsonb_build_object('search_terms', fields -> 'search_terms') ELSE $2::jsonb END, changed = now()
			WHERE id = $1 RETURNING fields`, objectID, raw, f.SearchTerms == nil).Scan(&stored)
	}); err != nil {
		return Fields{}, err
	}
	return decodeFields(stored)
}

// SetSearchTerms sets the spellings and abbreviations a page is also found by (T-63) and leaves its other fields as they
// are; an empty list removes them. Who may change the page may set them. In a reviewed place an agent may not
// (ErrReviewed): the terms would reach the search before a person has seen them.
func (db *DB) SetSearchTerms(ctx context.Context, objectID, viewer string, terms []string) (Fields, error) {
	terms, err := cleanTerms(terms)
	if err != nil {
		return Fields{}, err
	}
	o, err := db.Object(ctx, objectID, viewer)
	if err != nil {
		return Fields{}, err
	}
	if o.Kind != KindPage {
		return Fields{}, ErrPlace
	}
	// In a reviewed place the terms of an agent wait as a proposal (T-124).
	if err := db.proposeOr(ctx, o, viewer, ProposeTerms, nonNil(terms), false); err != nil {
		return Fields{}, err
	}
	if err := db.mayDo(ctx, o, viewer, ActWrite); err != nil {
		return Fields{}, err
	}
	patch := map[string]any{}
	if len(terms) > 0 {
		patch["search_terms"] = terms
	}
	var raw []byte
	if err := db.asSeen(ctx, objectID, ProposeTerms, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `UPDATE objects SET fields = (fields - 'search_terms') || $2::jsonb, changed = now()
			WHERE id = $1 RETURNING fields`, objectID, patch).Scan(&raw)
	}); err != nil {
		return Fields{}, Refusal(err)
	}
	return decodeFields(raw)
}

// fillFields gives each node the fields it holds, for an export.
func (db *DB) fillFields(ctx context.Context, byID map[string]*Node) error {
	rows, err := db.pool.Query(ctx, "SELECT id, fields FROM objects WHERE fields <> '{}'::jsonb")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var raw []byte
		if err := rows.Scan(&id, &raw); err != nil {
			return err
		}
		if n := byID[id]; n != nil {
			if n.Fields, err = decodeFields(raw); err != nil {
				return err
			}
		}
	}
	return rows.Err()
}

// FieldPage is a page with fields that an overview lists (T-66): its folder, by which the tables group it, with the
// folder's title where the viewer reads the folder.
type FieldPage struct {
	ID, Title, Description string
	Fields                 Fields
	Folder, FolderTitle    string
}

// FieldPages returns the pages with fields of the tables (category, by, plus or status) below the folder of an overview,
// the overview's own folder included, that the viewer reads and that are not in the trash: the ideas and projects a start
// page or the overview of a folder lists, folder by folder in their order. Only a page of the kind overview or register
// has them. At most maxAuto pages.
func (db *DB) FieldPages(ctx context.Context, overviewID, viewer string) ([]FieldPage, error) {
	o, err := db.Object(ctx, overviewID, viewer)
	if err != nil {
		return nil, err
	}
	if o.Kind != KindPage || (o.PageKind != pagekind.Overview && o.PageKind != pagekind.Register) || o.Parent == "" {
		return nil, nil
	}
	// The title of each folder is decided once per folder, not per page (B-14).
	rows, err := db.pool.Query(ctx, `WITH RECURSIVE below AS (
			SELECT id, 1 AS depth FROM objects WHERE parent = $2
			UNION ALL SELECT c.id, b.depth + 1 FROM objects c JOIN below b ON c.parent = b.id WHERE b.depth < 20
		), hits AS MATERIALIZED (
			SELECT o.id, o.title, o.description, o.fields, o.parent, p.position AS folder_position FROM objects o JOIN objects p ON p.id = o.parent
			WHERE o.id IN (SELECT id FROM below) AND o.kind = 'page' AND o.id <> $3
			  AND (o.fields ?| array['category', 'by', 'plus', 'status']) AND `+alive+` AND `+visible+`
			ORDER BY p.position, o.parent, lower(o.title), o.id LIMIT $4
		), folders AS MATERIALIZED (
			SELECT f.id, f.title FROM objects f WHERE f.id IN (SELECT DISTINCT parent FROM hits) AND object_may(f.id, $1, 'read')
		)
		SELECT h.id, h.title, h.description, h.fields, h.parent, coalesce(f.title, '') FROM hits h LEFT JOIN folders f ON f.id = h.parent
		ORDER BY h.folder_position, h.parent, lower(h.title), h.id`, viewer, o.Parent, o.ID, maxAuto)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (FieldPage, error) {
		var p FieldPage
		var raw []byte
		if err := row.Scan(&p.ID, &p.Title, &p.Description, &raw, &p.Folder, &p.FolderTitle); err != nil {
			return p, err
		}
		p.Fields, err = decodeFields(raw)
		return p, err
	})
}
