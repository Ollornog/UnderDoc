// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Ollornog/UnderDoc/internal/id"
)

// Web tools (T-60, migration 067, docs/web-tools.md): HTML tools of a collection or folder, a place of the documents.
// A tool has the rights of its place: whoever reads the place lists and starts its tools, whoever may write there makes
// and changes them. Each change of its files is a version; the last MaxToolVersions are kept. The files are blobs of the
// content store, which the web side writes before it names them here. A tool runs only in a sandbox (package web).

// Limits of a web tool.
const (
	MaxToolVersions = 5
	MaxToolFiles    = 200
	MaxToolFile     = 10 << 20
	MaxToolSize     = 25 << 20
	maxToolPath     = 300
)

// Tool is a web tool with its newest version.
type Tool struct {
	ID, Place, Name, Title, Description string
	CreatedBy                           string
	Created, Changed                    time.Time
	Version                             int
	Start                               string
	Size                                int64
}

// ToolFile is a file of a version of a tool: its path in the tool, the blob of its content, its size and media type.
type ToolFile struct {
	Path string `json:"path"`
	Blob string `json:"blob"`
	Size int64  `json:"size"`
	Type string `json:"type"`
}

// ToolVersion is one version of a tool.
type ToolVersion struct {
	Number     int
	Files      []ToolFile
	Start      string
	Size       int64
	Author     string
	AuthorName string
	At         time.Time
}

// ToolIn is what makes a tool or a new version of it: its place, its name there, and its files with the one it starts
// with. Title and Description are set where given; a new tool without a title takes its name.
type ToolIn struct {
	Place, Name, Title, Description string
	Start                           string
	Files                           []ToolFile
}

var (
	// ErrTool is a tool whose name, title, paths, start or sizes break the rules of docs/web-tools.md.
	ErrTool = errors.New("a web tool has a name of letters, digits, . _ and - (at most 121), a title of 1 to 200 characters, " +
		"1 to 200 files with relative paths, an HTML file to start with, at most 10 MiB a file and 25 MiB in all")
	// toolName is a name as the team wiki allows it for its files and tools.
	toolName = regexp.MustCompile(`^[\p{L}\p{N}][\p{L}\p{N}._-]{0,120}$`)
)

// checkTool cleans what makes a tool and checks it.
func checkTool(in *ToolIn) error {
	in.Name, in.Title, in.Description = strings.TrimSpace(in.Name), strings.TrimSpace(in.Title), strings.Join(strings.Fields(in.Description), " ")
	if !toolName.MatchString(in.Name) || utf8.RuneCountInString(in.Title) > 200 || utf8.RuneCountInString(in.Description) > MaxDescription {
		return ErrTool
	}
	if len(in.Files) == 0 || len(in.Files) > MaxToolFiles {
		return ErrTool
	}
	var total int64
	seen := map[string]bool{}
	start := false
	for _, f := range in.Files {
		if !ToolPath(f.Path) || seen[f.Path] || f.Size < 0 || f.Size > MaxToolFile || f.Blob == "" {
			return ErrTool
		}
		seen[f.Path] = true
		total += f.Size
		if f.Path == in.Start {
			start = true
		}
	}
	ext := strings.ToLower(path.Ext(in.Start))
	if !start || total > MaxToolSize || ext != ".html" && ext != ".htm" {
		return ErrTool
	}
	return nil
}

// ToolPath tells a path of a file in a tool: relative, of segments as a name of the team wiki, at most 300 bytes.
func ToolPath(p string) bool {
	if p == "" || len(p) > maxToolPath || !utf8.ValidString(p) {
		return false
	}
	for _, seg := range strings.Split(p, "/") {
		if !toolName.MatchString(seg) {
			return false
		}
	}
	return true
}

// mayPlace returns the place of tools the viewer may do action on: a collection or folder of the documents, alive.
func (db *DB) mayPlace(ctx context.Context, placeID, viewer, action string) (Object, error) {
	o, err := db.Object(ctx, placeID, viewer)
	if err != nil {
		return Object{}, err
	}
	if o.Kind != KindCollection && o.Kind != KindFolder || o.Area != AreaDocs {
		return Object{}, ErrPlace
	}
	if action != ActRead {
		if err := db.mayDo(ctx, o, viewer, action); err != nil {
			return Object{}, err
		}
	}
	return o, nil
}

const toolColumns = `t.id, t.place, t.name, t.title, t.description, t.created_by, t.created, t.changed,
	v.number, v.start, v.size`

const toolJoin = ` FROM web_tools t JOIN LATERAL (SELECT number, start, size FROM web_tool_versions w WHERE w.tool = t.id
	ORDER BY number DESC LIMIT 1) v ON true JOIN objects o ON o.id = t.place`

func scanTool(row pgx.CollectableRow) (Tool, error) {
	var t Tool
	err := row.Scan(&t.ID, &t.Place, &t.Name, &t.Title, &t.Description, &t.CreatedBy, &t.Created, &t.Changed, &t.Version, &t.Start, &t.Size)
	return t, err
}

// Tools lists the tools of a place the viewer reads, by title.
func (db *DB) Tools(ctx context.Context, placeID, viewer string) ([]Tool, error) {
	if _, err := db.mayPlace(ctx, placeID, viewer, ActRead); err != nil {
		return nil, err
	}
	rows, err := db.pool.Query(ctx, `SELECT `+toolColumns+toolJoin+` WHERE t.place = $1 ORDER BY lower(t.title), t.id`, placeID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanTool)
}

// Tool returns a tool whose place the viewer reads, alive.
func (db *DB) Tool(ctx context.Context, toolID, viewer string) (Tool, error) {
	rows, err := db.pool.Query(ctx, `SELECT `+toolColumns+toolJoin+` WHERE t.id = $2 AND `+alive+` AND `+visible, viewer, toolID)
	if err != nil {
		return Tool{}, err
	}
	t, err := pgx.CollectExactlyOneRow(rows, scanTool)
	if errors.Is(err, pgx.ErrNoRows) {
		return Tool{}, ErrNotFound
	}
	return t, err
}

// ToolVersions returns the versions of a tool, newest first, for whoever reads it: what each holds is the tool itself.
// Like the versions of a page or a file, they hold to the horizon of the reader on the place of the tool (T-40, T-67;
// review by the team server, N24): an older version may hold what was taken out before the place was opened to them, so
// they get those from the moment they began to read the place on, the newest always; its owner and its managers all.
func (db *DB) ToolVersions(ctx context.Context, toolID, viewer string) ([]ToolVersion, error) {
	t, err := db.Tool(ctx, toolID, viewer)
	if err != nil {
		return nil, err
	}
	horizon, err := db.Horizon(ctx, t.Place, viewer)
	if err != nil {
		return nil, err
	}
	rows, err := db.pool.Query(ctx, `SELECT v.number, v.files, v.start, v.size, v.author,
			coalesce((SELECT a.name FROM accounts a WHERE a.id = v.author), v.author), v.at
		FROM web_tool_versions v WHERE v.tool = $1
			AND (v.at >= $2 OR v.number = (SELECT max(number) FROM web_tool_versions WHERE tool = $1))
		ORDER BY v.number DESC`, toolID, horizon)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (ToolVersion, error) {
		var v ToolVersion
		var files []byte
		if err := row.Scan(&v.Number, &files, &v.Start, &v.Size, &v.Author, &v.AuthorName, &v.At); err != nil {
			return v, err
		}
		return v, json.Unmarshal(files, &v.Files)
	})
}

// ToolVersion returns one version of a tool the viewer reads; 0 is the newest.
func (db *DB) ToolVersion(ctx context.Context, toolID string, number int, viewer string) (ToolVersion, error) {
	versions, err := db.ToolVersions(ctx, toolID, viewer)
	if err != nil {
		return ToolVersion{}, err
	}
	for _, v := range versions {
		if number == 0 || v.Number == number {
			return v, nil
		}
	}
	return ToolVersion{}, ErrNotFound
}

// PutTool makes a tool in its place, or, where the place has a tool of that name, a new version of it; the versions
// beyond the last MaxToolVersions go. Whoever may write in the place does it.
func (db *DB) PutTool(ctx context.Context, viewer string, in ToolIn) (Tool, error) {
	// A tool is code that runs for whoever starts it: agents read tools, they never make or change one (T-60).
	if err := noAgent(ctx); err != nil {
		return Tool{}, err
	}
	if err := checkTool(&in); err != nil {
		return Tool{}, err
	}
	if _, err := db.mayPlace(ctx, in.Place, viewer, ActWrite); err != nil {
		return Tool{}, err
	}
	files, err := json.Marshal(in.Files)
	if err != nil {
		return Tool{}, err
	}
	var size int64
	for _, f := range in.Files {
		size += f.Size
	}
	var toolID string
	err = pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		// The quota is checked below, after what the version replaces has gone; this lock first, as for a file.
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", lockQuota); err != nil {
			return err
		}
		// The cleaning of the store waits for this reference to its blobs, or comes after it.
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock_shared($1)", lockBlobs); err != nil {
			return err
		}
		if err := db.holdPlace(ctx, tx, in.Place); err != nil {
			return err
		}
		// The row of the tool is locked, so versions made side by side take their numbers one after the other (the update
		// of its title below would lock it too; this says so where it counts).
		err := tx.QueryRow(ctx, `SELECT id FROM web_tools WHERE place = $1 AND name = $2 FOR UPDATE`, in.Place, in.Name).Scan(&toolID)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			title := in.Title
			if title == "" {
				title = in.Name
			}
			toolID = id.New()
			if _, err := tx.Exec(ctx, `INSERT INTO web_tools (id, place, name, title, description, created_by) VALUES ($1, $2, $3, $4, $5, $6)`,
				toolID, in.Place, in.Name, title, in.Description, viewer); err != nil {
				var pg *pgconn.PgError
				if errors.As(err, &pg) && pg.Code == "23505" {
					return ErrTryAgain
				}
				return err
			}
		case err != nil:
			return err
		default:
			if _, err := tx.Exec(ctx, `UPDATE web_tools SET title = coalesce(nullif($2, ''), title),
				description = CASE WHEN $3 = '' THEN description ELSE $3 END, changed = now() WHERE id = $1`, toolID, in.Title, in.Description); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `INSERT INTO web_tool_versions (tool, number, files, start, size, author)
			VALUES ($1, (SELECT coalesce(max(number), 0) + 1 FROM web_tool_versions WHERE tool = $1), $2, $3, $4, $5)`,
			toolID, files, in.Start, size, viewer); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `DELETE FROM web_tool_versions WHERE tool = $1 AND number <= (SELECT max(number) FROM web_tool_versions WHERE tool = $1) - $2`,
			toolID, MaxToolVersions); err != nil {
			return err
		}
		return db.withinQuota(ctx, tx)
	})
	if err != nil {
		return Tool{}, err
	}
	return db.Tool(ctx, toolID, viewer)
}

// copyTools gives the copy of a place the tools of its original (T-89), made by whoever copies: each with its newest
// version only, as the copy of a file starts without its history, and without the record a wiki brought. An agent never
// makes a tool (T-60), so the caller copies none for it.
func copyTools(ctx context.Context, tx pgx.Tx, from, to, viewer string) error {
	rows, err := tx.Query(ctx, `SELECT id FROM web_tools WHERE place = $1 ORDER BY id`, from)
	if err != nil {
		return err
	}
	originals, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil || len(originals) == 0 {
		return err
	}
	// The copies name the same blobs: the cleaning of the store waits for these references.
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock_shared($1)", lockBlobs); err != nil {
		return err
	}
	for _, original := range originals {
		made := id.New()
		if _, err := tx.Exec(ctx, `INSERT INTO web_tools (id, place, name, title, description, created_by)
			SELECT $1, $2, name, title, description, $3 FROM web_tools WHERE id = $4`, made, to, viewer, original); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO web_tool_versions (tool, number, files, start, size, author)
			SELECT $1, 1, files, start, size, $2 FROM web_tool_versions WHERE tool = $3 ORDER BY number DESC LIMIT 1`, made, viewer, original); err != nil {
			return err
		}
	}
	return nil
}

// holdPlace holds the space of a place against an archiving meanwhile (B-6) and checks under that lock that the place is
// alive, as a new object in it does (insertObject).
func (db *DB) holdPlace(ctx context.Context, tx pgx.Tx, place string) error {
	if err := holdSpace(ctx, tx, place); err != nil {
		return err
	}
	var gone bool
	if err := tx.QueryRow(ctx, "SELECT deleted_at IS NOT NULL FROM objects WHERE id = $1 FOR SHARE", place).Scan(&gone); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if gone {
		return ErrNotFound
	}
	return nil
}

// RestoreToolVersion makes an earlier version of a tool its newest again, as a new version.
func (db *DB) RestoreToolVersion(ctx context.Context, toolID string, number int, viewer string) (Tool, error) {
	if err := noAgent(ctx); err != nil {
		return Tool{}, err
	}
	t, err := db.Tool(ctx, toolID, viewer)
	if err != nil {
		return Tool{}, err
	}
	v, err := db.ToolVersion(ctx, toolID, number, viewer)
	if err != nil || number == 0 {
		return Tool{}, ErrNotFound
	}
	return db.PutTool(ctx, viewer, ToolIn{Place: t.Place, Name: t.Name, Start: v.Start, Files: v.Files})
}

// SetToolInfo sets the title and the description of a tool.
func (db *DB) SetToolInfo(ctx context.Context, toolID, viewer, title, description string) (Tool, error) {
	if err := noAgent(ctx); err != nil {
		return Tool{}, err
	}
	t, err := db.Tool(ctx, toolID, viewer)
	if err != nil {
		return Tool{}, err
	}
	title, description = strings.TrimSpace(title), strings.Join(strings.Fields(description), " ")
	if n := utf8.RuneCountInString(title); n < 1 || n > 200 || utf8.RuneCountInString(description) > MaxDescription {
		return Tool{}, ErrTool
	}
	if _, err := db.mayPlace(ctx, t.Place, viewer, ActWrite); err != nil {
		return Tool{}, err
	}
	if _, err := db.pool.Exec(ctx, `UPDATE web_tools SET title = $2, description = $3, changed = now() WHERE id = $1`, toolID, title, description); err != nil {
		return Tool{}, err
	}
	return db.Tool(ctx, toolID, viewer)
}

// DeleteTool removes a tool with all its versions: whoever may delete in its place.
func (db *DB) DeleteTool(ctx context.Context, toolID, viewer string) error {
	if err := noAgent(ctx); err != nil {
		return err
	}
	t, err := db.Tool(ctx, toolID, viewer)
	if err != nil {
		return err
	}
	if _, err := db.mayPlace(ctx, t.Place, viewer, ActDelete); err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		if err := db.holdPlace(ctx, tx, t.Place); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `DELETE FROM web_tools WHERE id = $1`, toolID)
		if err == nil && tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return err
	})
}

// String names a tool for messages.
func (t Tool) String() string { return fmt.Sprintf("%s (%s)", t.Title, t.Name) }
