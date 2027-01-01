// SPDX-License-Identifier: MIT

package db

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"go.yaml.in/yaml/v4"

	"github.com/Ollornog/UnderDoc/internal/datapage"
	"github.com/Ollornog/UnderDoc/internal/id"
	"github.com/Ollornog/UnderDoc/internal/pagekind"
)

// Fields are the fields of a page (T-65, T-66, migration 066): short facts it holds besides its text, as a team wiki
// keeps them in its front matter. Category, By, Plus and Status make the tables of ideas and projects on overviews;
// Plus names the people who back an idea, each once (B-19). NetPlan and NetPlanTarget name the YAML files of a network
// plan, the actual one and the target, by their address (`underdoc:<id>`, or `file:<name>` for a file an import has not
// found). Lists turns on the tables of an overview (B-19): `here` for the pages below its own folder, or the address of
// a folder; ListsSort orders their rows (datapage.ParseSort). Each is one line. SearchTerms are further spellings and
// abbreviations the search also finds the page by (T-63), as who writes it adds them.
type Fields struct {
	Category string `json:"category,omitempty" yaml:"category,omitempty"`
	By       string `json:"by,omitempty" yaml:"by,omitempty"`
	Plus     People `json:"plus,omitempty" yaml:"plus,omitempty"`
	Status   string `json:"status,omitempty" yaml:"status,omitempty"`
	// Who does what (T-194): who owns the piece of work, how far it is, in words, and the next step, a line of at most
	// 500 characters.
	Owner         string `json:"owner,omitempty" yaml:"owner,omitempty"`
	Progress      string `json:"progress,omitempty" yaml:"progress,omitempty"`
	NextStep      string `json:"next_step,omitempty" yaml:"next_step,omitempty"`
	NetPlan       string `json:"netplan,omitempty" yaml:"netplan,omitempty"`
	NetPlanTarget string `json:"netplan_target,omitempty" yaml:"netplan_target,omitempty"`
	Lists         string `json:"lists,omitempty" yaml:"lists,omitempty"`
	ListsSort     string `json:"lists_sort,omitempty" yaml:"lists_sort,omitempty"`
	// Nil is a list that is not named, which keeps the stored one; an empty list removes it.
	SearchTerms []string `json:"search_terms,omitzero" yaml:"search_terms,omitempty"`
	// Refs name other pages by a field of their own (T-195, ADR-48): a case its customer and its region, say. The page
	// named lists the pages that name it. Nil keeps the stored ones, as for the search terms; an empty list removes them.
	Refs []FieldRef `json:"refs,omitzero" yaml:"refs,omitempty"`
	// Participants make the page the page of a person whose cases list themselves on it (T-200): its short name, the
	// folder of the cases and their depth. Nil keeps the stored one; an empty one removes it.
	Participants *Participation `json:"participants,omitempty" yaml:"participants,omitempty"`
}

// People are the people of a field such as plus, each a short name, each once (B-19). Until B-19 plus was a count; a
// count kept from then reads as no one, never as a person of that name.
type People []string

// UnmarshalJSON reads a list of names; a number, a count from before B-19, is no one.
func (p *People) UnmarshalJSON(raw []byte) error {
	if t := bytes.TrimSpace(raw); len(t) > 0 && (t[0] == '-' || t[0] >= '0' && t[0] <= '9') {
		*p = nil
		return nil
	}
	var list []string
	if err := json.Unmarshal(raw, &list); err != nil {
		return err
	}
	*p = list
	return nil
}

// UnmarshalYAML reads a list of names, or one line with the names apart by commas as PeopleOf reads it; a number, a
// count from before B-19 in an export, is no one.
func (p *People) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind == yaml.ScalarNode {
		if node.Tag == "!!int" || node.Tag == "!!float" {
			*p = nil
			return nil
		}
		*p = PeopleOf(node.Value)
		return nil
	}
	var list []string
	if err := node.Decode(&list); err != nil {
		return err
	}
	*p = list
	return nil
}

// PeopleOf reads people as a team wiki writes them in one line: names apart by commas, the whole in square brackets or
// not. Empty names are left out; cleaning drops the doubles.
func PeopleOf(s string) People {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]") {
		s = s[1 : len(s)-1]
	}
	var out People
	for _, name := range strings.Split(s, ",") {
		if name = strings.TrimSpace(name); name != "" {
			out = append(out, name)
		}
	}
	return out
}

// String gives the people apart by commas, as PeopleOf reads them back.
func (p People) String() string { return strings.Join(p, ", ") }

// Limits of the fields, in characters.
const (
	maxFieldText = 80
	maxFieldFile = 300
	// MaxProgress is the longest progress (B-27): how far a piece of work is often takes a few words more than 80.
	MaxProgress = 200
	// MaxNextStep is the longest next step, longer than a short field: it says what comes next in a sentence.
	MaxNextStep = 500
	// MaxSearchTerms is the most search terms a page has; each is one line of at most 80 characters.
	MaxSearchTerms = 20
	// MaxPlus is the most people of plus; each name is one line of at most 80 characters.
	MaxPlus = 500
)

// ListsHere is the value of Lists that lists the pages below the overview's own folder.
const ListsHere = "here"

// ErrFields is a field that is not one line within its limit, or a count of plus out of its range.
var ErrFields = errors.New("a field is one line: category, by, status and owner of at most 80 characters, progress of at most 200, next_step of at most 500, a network plan file of at most 300, plus at most 500 names of at most 80 characters, lists here or a folder as underdoc:<id>, lists_sort an order such as status=open, -plus, title, at most 20 search terms of at most 80 characters, at most 50 refs each with a key such as customer and a page you may read or a name of at most 200 characters, participants with a short name of letters and digits, a folder of cases you may read in the same space and a depth from 1 to 10")

// Empty tells that a page holds no field.
func (f Fields) Empty() bool {
	return f.Category == "" && f.By == "" && len(f.Plus) == 0 && f.Status == "" && f.Owner == "" && f.Progress == "" && f.NextStep == "" &&
		f.NetPlan == "" && f.NetPlanTarget == "" && f.Lists == "" && f.ListsSort == "" && len(f.SearchTerms) == 0 && len(f.Refs) == 0 &&
		(f.Participants == nil || f.Participants.empty())
}

// clean trims the fields and checks their limits.
func (f Fields) clean() (Fields, error) {
	for _, s := range []*string{&f.Category, &f.By, &f.Status, &f.Owner, &f.Progress, &f.NextStep, &f.NetPlan, &f.NetPlanTarget, &f.Lists, &f.ListsSort} {
		*s = strings.TrimSpace(*s)
		if strings.ContainsAny(*s, "\r\n") || !utf8.ValidString(*s) {
			return Fields{}, ErrFields
		}
	}
	for _, s := range []string{f.Category, f.By, f.Status, f.Owner} {
		if utf8.RuneCountInString(s) > maxFieldText {
			return Fields{}, ErrFields
		}
	}
	if utf8.RuneCountInString(f.Progress) > MaxProgress {
		return Fields{}, ErrFields
	}
	if utf8.RuneCountInString(f.NextStep) > MaxNextStep {
		return Fields{}, ErrFields
	}
	for _, s := range []string{f.NetPlan, f.NetPlanTarget} {
		if utf8.RuneCountInString(s) > maxFieldFile {
			return Fields{}, ErrFields
		}
	}
	if _, ok := listsRoot(f.Lists); !ok && f.Lists != "" {
		return Fields{}, ErrFields
	}
	if strings.EqualFold(f.Lists, ListsHere) {
		f.Lists = ListsHere
	}
	if _, err := datapage.ParseSort(f.ListsSort); err != nil {
		return Fields{}, ErrFields
	}
	var err error
	if f.Plus, err = cleanPeople(f.Plus); err != nil {
		return Fields{}, err
	}
	if f.SearchTerms, err = cleanTerms(f.SearchTerms); err != nil {
		return Fields{}, err
	}
	if f.Refs, err = cleanRefs(f.Refs); err != nil {
		return Fields{}, err
	}
	f.Participants, err = cleanParticipation(f.Participants)
	return f, err
}

// listsRoot reads the value of Lists: here (the overview's folder, "") or a folder by its address; ok is false for
// anything else, also for no value.
func listsRoot(v string) (folder string, ok bool) {
	if strings.EqualFold(v, ListsHere) {
		return "", true
	}
	if rest, found := strings.CutPrefix(v, "underdoc:"); found && id.Valid(rest) {
		return rest, true
	}
	return "", false
}

// cleanPeople trims the names, drops the empty ones and those that stand twice, however they are written, and checks
// the limits. No one is nil.
func cleanPeople(people People) (People, error) {
	var out People
	seen := map[string]bool{}
	for _, name := range people {
		if strings.ContainsAny(name, "\r\n\x00") || !utf8.ValidString(name) {
			return nil, ErrFields
		}
		name = strings.Join(strings.Fields(name), " ")
		if name == "" || seen[strings.ToLower(name)] {
			continue
		}
		if utf8.RuneCountInString(name) > maxFieldText {
			return nil, ErrFields
		}
		seen[strings.ToLower(name)] = true
		out = append(out, name)
	}
	if len(out) > MaxPlus {
		return nil, ErrFields
	}
	return out, nil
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
	if f.Participants != nil && f.Participants.empty() {
		f.Participants = nil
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
// remove them, but the search terms, the references and the participants stay unless they are named. Only a page has fields.
func (db *DB) SetPageFields(ctx context.Context, objectID, viewer string, f Fields) (Fields, error) {
	f, err := f.clean()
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
	// A page it names anew is one the viewer reads (T-195), also in what an agent proposes.
	if err := db.checkNewRefs(ctx, objectID, viewer, f.Refs); err != nil {
		return Fields{}, err
	}
	// So is the folder of the cases of a person (T-200), in the same space.
	if err := db.checkNewParticipation(ctx, objectID, viewer, f.Participants); err != nil {
		return Fields{}, err
	}
	if err := db.proposeOr(ctx, o, viewer, ProposeFields, f, false); err != nil {
		return Fields{}, err
	}
	if err := db.mayDo(ctx, o, viewer, ActWrite); err != nil {
		return Fields{}, err
	}
	keepParticipants := f.Participants == nil
	if f.Participants != nil && f.Participants.empty() {
		f.Participants = nil
	}
	raw, err := json.Marshal(f)
	if err != nil {
		return Fields{}, err
	}
	var stored []byte
	if err := db.asSeen(ctx, objectID, ProposeFields, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `UPDATE objects SET fields = $2::jsonb
			|| CASE WHEN $3 AND fields ? 'search_terms' THEN jsonb_build_object('search_terms', fields -> 'search_terms') ELSE '{}'::jsonb END
			|| CASE WHEN $4 AND fields ? 'refs' THEN jsonb_build_object('refs', fields -> 'refs') ELSE '{}'::jsonb END
			|| CASE WHEN $5 AND fields ? 'participants' THEN jsonb_build_object('participants', fields -> 'participants') ELSE '{}'::jsonb END,
			changed = now()
			WHERE id = $1 RETURNING fields`, objectID, raw, f.SearchTerms == nil, f.Refs == nil, keepParticipants).Scan(&stored)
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

// FieldPages returns the pages an overview lists in its tables (B-19): only where its field lists turns them on, the
// pages below its own folder (here) or below the folder it names, down to 20 levels, whatever fields they hold, that
// the viewer reads and that are not in the trash, the overview itself and the pages of the kind overview left out: the
// ideas and projects of a team wiki. Folder by folder in their order, in each by title, or in the order of lists_sort.
// Only a page of the kind overview or register has them. At most maxAuto pages, the first by title.
func (db *DB) FieldPages(ctx context.Context, overviewID, viewer string) ([]FieldPage, error) {
	o, err := db.Object(ctx, overviewID, viewer)
	if err != nil {
		return nil, err
	}
	if o.Kind != KindPage || (o.PageKind != pagekind.Overview && o.PageKind != pagekind.Register) || o.Parent == "" {
		return nil, nil
	}
	own, err := db.PageFields(ctx, o.ID, viewer)
	if err != nil {
		return nil, err
	}
	root, ok := listsRoot(own.Lists)
	if !ok {
		return nil, nil
	}
	if root == "" {
		root = o.Parent
	}
	// The title of each folder is decided once per folder, not per page (B-14).
	rows, err := db.pool.Query(ctx, `WITH RECURSIVE below AS (
			SELECT id, 1 AS depth FROM objects WHERE parent = $2
			UNION ALL SELECT c.id, b.depth + 1 FROM objects c JOIN below b ON c.parent = b.id WHERE b.depth < 20
		), pages AS MATERIALIZED (
			SELECT o.id FROM objects o WHERE o.id IN (SELECT id FROM below) AND o.kind = 'page' AND o.id <> $3 AND o.page_kind <> $5 AND `+alive+`
		), hits AS MATERIALIZED (
			-- The rights of the pages and of their folders in one pass each (T-211, B-51).
			SELECT o.id, o.title, o.description, o.fields, o.parent, p.position AS folder_position
			FROM object_roles($1, ARRAY(SELECT id FROM pages)) r JOIN objects o ON o.id = r.object JOIN objects p ON p.id = o.parent
			WHERE r.role >= 1
			ORDER BY p.position, o.parent, lower(o.title), o.id LIMIT $4
		), folders AS MATERIALIZED (
			-- Each folder once: object_roles answers once for every ID asked, also the same one again.
			SELECT f.id, f.title FROM object_roles($1, ARRAY(SELECT DISTINCT parent FROM hits)) r JOIN objects f ON f.id = r.object WHERE r.role >= 1
		)
		SELECT h.id, h.title, h.description, h.fields, h.parent, coalesce(f.title, '') FROM hits h LEFT JOIN folders f ON f.id = h.parent
		ORDER BY h.folder_position, h.parent, lower(h.title), h.id`, viewer, root, o.ID, maxAuto, pagekind.Overview)
	if err != nil {
		return nil, err
	}
	pages, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (FieldPage, error) {
		var p FieldPage
		var raw []byte
		if err := row.Scan(&p.ID, &p.Title, &p.Description, &raw, &p.Folder, &p.FolderTitle); err != nil {
			return p, err
		}
		p.Fields, err = decodeFields(raw)
		return p, err
	})
	if err != nil {
		return nil, err
	}
	// The order of lists_sort holds within each folder; a stored order is checked, so it reads.
	order, _ := datapage.ParseSort(own.ListsSort)
	for start := 0; start < len(pages); {
		end := start
		for end < len(pages) && pages[end].Folder == pages[start].Folder {
			end++
		}
		datapage.SortRows(order, pages[start:end], FieldPage.Cell)
		start = end
	}
	return pages, nil
}

// Cell is the text of a page in a column of its table, by the name of a field (title, category, by, description, plus,
// status), as an order compares it: plus by the number of its people.
func (p FieldPage) Cell(column string) string {
	switch strings.ToLower(strings.TrimSpace(column)) {
	case "title", "page":
		return p.Title
	case "category":
		return p.Fields.Category
	case "by":
		return p.Fields.By
	case "description":
		return p.Description
	case "plus":
		if len(p.Fields.Plus) == 0 {
			return ""
		}
		return strconv.Itoa(len(p.Fields.Plus))
	case "status":
		return p.Fields.Status
	}
	return ""
}
