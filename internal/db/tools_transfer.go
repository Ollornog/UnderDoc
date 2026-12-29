// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/id"
)

// The web tools of a team wiki on their way in and out (T-60, docs/export.md#the-file-store-of-a-wiki): the import makes
// each tool of the store of a space a web tool of the collection of that space, with all the versions it brings, and the
// export writes them back as the wiki keeps them, from the records kept with them.

// toolTypes are the media types of the files of a tool by their ending; anything else is served as bytes to download.
var toolTypes = map[string]string{
	".html": "text/html; charset=utf-8", ".htm": "text/html; charset=utf-8", ".js": "text/javascript; charset=utf-8",
	".mjs": "text/javascript; charset=utf-8", ".css": "text/css; charset=utf-8", ".json": "application/json",
	".svg": "image/svg+xml", ".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".gif": "image/gif",
	".webp": "image/webp", ".ico": "image/x-icon", ".woff": "font/woff", ".woff2": "font/woff2", ".txt": "text/plain; charset=utf-8",
	".csv": "text/csv; charset=utf-8", ".md": "text/plain; charset=utf-8",
}

// ToolType is the media type a file of a tool is served with, by the ending of its path.
func ToolType(p string) string {
	if t, ok := toolTypes[strings.ToLower(path.Ext(p))]; ok {
		return t
	}
	return "application/octet-stream"
}

// ImportedTool is a web tool an import brings: its name, title and description, its versions oldest first, and the record
// of where it came from.
type ImportedTool struct {
	Name, Title, Description string
	Versions                 []ImportedToolVersion
	Source                   json.RawMessage
}

// ImportedToolVersion is a version of an imported tool: its number (0 counts them from 1 in their order), its files, the
// one it starts with, who made it (a login, empty for the owner of the space) and when, and the record of where it came
// from.
type ImportedToolVersion struct {
	Number int
	Start  string
	Files  []ToolFile
	Author string
	At     time.Time
	Source json.RawMessage
}

// CheckImportedTool tells whether a tool an import brings can be a web tool: each version as an upload would be checked.
// The limit of five versions holds for uploads only; an import keeps all it brings.
func CheckImportedTool(t ImportedTool) error {
	if len(t.Versions) == 0 {
		return ErrTool
	}
	last := 0
	for _, v := range t.Versions {
		// Numbers, where given, rise.
		if v.Number != 0 && v.Number <= last || v.Number < 0 {
			return ErrTool
		}
		last = max(v.Number, last+1)
		in := ToolIn{Name: t.Name, Title: t.Title, Description: t.Description, Start: v.Start, Files: v.Files}
		if err := checkTool(&in); err != nil {
			return err
		}
		if in.Name != t.Name || in.Title != t.Title || in.Description != t.Description {
			return ErrTool
		}
	}
	return nil
}

// importTools makes the tools of an import in a place made by the same import, in its transaction. Every content must be
// in the content store already.
func importTools(ctx context.Context, tx pgx.Tx, place, owner string, tools []ImportedTool, accounts map[string]string, have func(sha string) bool) error {
	if len(tools) > 0 {
		// As PutTool: the cleaning of the store does not pass between the content that is there and its new reference.
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock_shared($1)", lockBlobs); err != nil {
			return err
		}
	}
	for _, t := range tools {
		if err := CheckImportedTool(t); err != nil {
			return fmt.Errorf("the web tool %s: %w", t.Name, err)
		}
		title := t.Title
		if title == "" {
			title = t.Name
		}
		toolID := id.New()
		if _, err := tx.Exec(ctx, `INSERT INTO web_tools (id, place, name, title, description, created_by, source) VALUES ($1, $2, $3, $4, $5, $6, $7)`,
			toolID, place, t.Name, title, t.Description, owner, nullJSON(t.Source)); err != nil {
			return fmt.Errorf("the web tool %s: %w", t.Name, err)
		}
		number := 0
		for _, v := range t.Versions {
			number = max(v.Number, number+1)
			var size int64
			for _, f := range v.Files {
				if have == nil || !have(f.Blob) {
					return fmt.Errorf("the web tool %s: the content of %s is not in the content store", t.Name, f.Path)
				}
				size += f.Size
			}
			files, err := json.Marshal(v.Files)
			if err != nil {
				return err
			}
			author := owner
			if a := accounts[v.Author]; a != "" {
				author = a
			}
			at := v.At
			if at.IsZero() {
				at = time.Now()
			}
			if _, err := tx.Exec(ctx, `INSERT INTO web_tool_versions (tool, number, files, start, size, author, at, source)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`, toolID, number, files, v.Start, size, author, at, nullJSON(v.Source)); err != nil {
				return fmt.Errorf("the web tool %s: %w", t.Name, err)
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE web_tools SET created = (SELECT min(at) FROM web_tool_versions WHERE tool = $1),
			changed = (SELECT max(at) FROM web_tool_versions WHERE tool = $1) WHERE id = $1`, toolID); err != nil {
			return err
		}
	}
	return nil
}

// ImportTools makes the web tools of a backup in the collections and folders they belong to, by their IDs, in one
// transaction (T-60): a restore, after the collections and the files. A place that is not there, in the trash, or no
// collection or folder of the documents keeps none of them, and Skipped says so; a tool of a name its place has already
// is left out too. Whoever runs the server does it, never a request of a person or an agent.
func (db *DB) ImportTools(ctx context.Context, ownerLogin string, byPlace map[string][]ImportedTool, have func(sha string) bool) (ToolsImported, error) {
	var done ToolsImported
	if _, ok := account.From(ctx); ok {
		return done, ErrSession
	}
	owner, err := accountOf(ctx, db.pool, ownerLogin)
	if err != nil {
		return done, err
	}
	err = pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		accounts, err := accountsByLogin(ctx, tx)
		if err != nil {
			return err
		}
		for _, place := range slices.Sorted(maps.Keys(byPlace)) {
			var kind, area string
			var gone bool
			err := tx.QueryRow(ctx, "SELECT kind, area, deleted_at IS NOT NULL FROM objects WHERE id = $1 FOR SHARE", place).Scan(&kind, &area, &gone)
			if errors.Is(err, pgx.ErrNoRows) || err == nil && (gone || kind != KindCollection && kind != KindFolder || area != AreaDocs) {
				done.Skipped = append(done.Skipped, fmt.Sprintf("the web tools of %s were left out: no collection or folder of the documents with that ID is here", place))
				continue
			} else if err != nil {
				return err
			}
			var tools []ImportedTool
			for _, t := range byPlace[place] {
				var taken bool
				if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM web_tools WHERE place = $1 AND name = $2)", place, t.Name).Scan(&taken); err != nil {
					return err
				}
				if taken {
					done.Skipped = append(done.Skipped, fmt.Sprintf("the web tool %s of %s was left out: its place has a tool of that name", t.Name, place))
					continue
				}
				tools = append(tools, t)
			}
			if err := importTools(ctx, tx, place, owner, tools, accounts, have); err != nil {
				return err
			}
			done.Tools += len(tools)
		}
		return nil
	})
	return done, err
}

// ToolsImported says what ImportTools made and what it left out.
type ToolsImported struct {
	Tools   int
	Skipped []string
}

// nullJSON is a record as the database keeps it: NULL for none.
func nullJSON(raw json.RawMessage) any {
	if len(raw) == 0 {
		return nil
	}
	return []byte(raw)
}

// ToolRecord is a web tool as an export writes it: the tool with every version it keeps, oldest first.
type ToolRecord struct {
	Tool
	Source   json.RawMessage
	Versions []ToolVersionRecord
}

// ToolVersionRecord is a version of a tool as an export writes it, its author by login.
type ToolVersionRecord struct {
	ToolVersion
	AuthorLogin string
	Source      json.RawMessage
}

// AllTools reads every web tool whose place is not in the trash, by place, each with all its versions, as an export on
// the server needs them.
func (db *DB) AllTools(ctx context.Context) (map[string][]ToolRecord, error) {
	logins, err := db.logins(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := db.pool.Query(ctx, `SELECT `+toolColumns+`, coalesce(t.source, 'null'::jsonb)`+toolJoin+` WHERE `+alive+` ORDER BY t.place, t.name`)
	if err != nil {
		return nil, err
	}
	tools, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (ToolRecord, error) {
		var r ToolRecord
		t := &r.Tool
		var source []byte
		err := row.Scan(&t.ID, &t.Place, &t.Name, &t.Title, &t.Description, &t.CreatedBy, &t.Created, &t.Changed, &t.Version, &t.Start, &t.Size, &source)
		if string(source) != "null" {
			r.Source = source
		}
		return r, err
	})
	if err != nil {
		return nil, err
	}
	out := map[string][]ToolRecord{}
	for _, t := range tools {
		rows, err := db.pool.Query(ctx, `SELECT number, files, start, size, author, at, coalesce(source, 'null'::jsonb)
			FROM web_tool_versions WHERE tool = $1 ORDER BY number`, t.ID)
		if err != nil {
			return nil, err
		}
		t.Versions, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (ToolVersionRecord, error) {
			var v ToolVersionRecord
			var files, source []byte
			if err := row.Scan(&v.Number, &files, &v.Start, &v.Size, &v.Author, &v.At, &source); err != nil {
				return v, err
			}
			v.AuthorLogin = logins[v.Author]
			if string(source) != "null" {
				v.Source = source
			}
			return v, json.Unmarshal(files, &v.Files)
		})
		if err != nil {
			return nil, err
		}
		out[t.Place] = append(out[t.Place], t)
	}
	return out, nil
}
