// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Ollornog/UnderDoc/internal/id"
)

// Native lists (T-107, ADR-27): a list is an object of the kind "list" of the module Lists, with typed fields and rows.
// The fields are data, the values of a row a JSON object keyed by the IDs of the fields, and every version of a row is
// kept. The rights are those of the object: whoever reads it reads its rows and their history (from their horizon on,
// T-67), whoever may write it changes fields and rows. Agents add and change fields and rows with the hint of AI (T-129,
// ADR-33, list_marks.go) and delete none; in a reviewed place they change no list (T-35). A deleted row or field goes
// into the trash of the list first (T-184, lists_trash.go).

// KindList is the kind of object of a native list; the module Lists registers it (ADR-38).
const KindList = "list"

// Types of fields.
const (
	FieldText        = "text"
	FieldNumber      = "number"
	FieldDate        = "date"
	FieldCheckbox    = "checkbox"
	FieldRating      = "rating"
	FieldSelect      = "select"
	FieldMultiSelect = "multiselect"
	FieldPerson      = "person"
)

var fieldTypes = []string{FieldText, FieldNumber, FieldDate, FieldCheckbox, FieldRating, FieldSelect, FieldMultiSelect, FieldPerson}

// Limits of a list.
const (
	MaxListFields  = 100
	MaxListChoices = 200
	MaxListText    = 10000
	MaxListRating  = 10
	// MaxListRows is the aim of ADR-27: a list of this many rows still feels quick.
	MaxListRows = 200000
	// MaxListPage is how many rows one request reads at most.
	MaxListPage = 500
)

var (
	// ErrList is a field or a value of a list that cannot be.
	ErrList = errors.New("this is not a field or a value of the list")
	// ErrRowChanged is a change of a row made against a version that is not the newest any more.
	ErrRowChanged = errors.New("the row was changed meanwhile: read it again")
)

// ListField is a field of a list.
type ListField struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Type    string   `json:"type"`
	Choices []string `json:"choices,omitempty"`
}

// ListRow is a row of a list: its values by the IDs of the fields; a field without a value is left out.
type ListRow struct {
	ID        string
	Version   int
	Data      map[string]any
	CreatedBy string
	Created   time.Time
	ChangedBy string
	Changed   time.Time
}

// ListRowVersion is one version of a row; Agent tells that an agent wrote it (T-129).
type ListRowVersion struct {
	Version int
	Data    map[string]any
	Author  string
	At      time.Time
	Agent   bool
}

// listObject returns the object of a list the viewer reads; anything else is not found.
func (db *DB) listObject(ctx context.Context, listID, viewer string) (Object, error) {
	o, err := db.Object(ctx, listID, viewer)
	if err == nil && o.Kind != KindList {
		err = ErrNotFound
	}
	return o, err
}

// listChange runs a change of a list: whoever may write the list, and not in an archived space; an agent not in a
// reviewed place (T-129), where the database refuses at commit what gets past. The changes of one list wait for each
// other, so two rows do not take one place, a row is not written against a field that goes, and the lock on the list is
// not raised by two at once.
func (db *DB) listChange(ctx context.Context, listID, viewer string, do func(tx pgx.Tx) error) error {
	o, err := db.listObject(ctx, listID, viewer)
	if err != nil {
		return err
	}
	if err := db.mayDo(ctx, o, viewer, ActWrite); err != nil {
		return err
	}
	if requestAgent(ctx) {
		if in, err := inReviewed(ctx, db.pool, listID); err != nil || in {
			if err == nil {
				err = ErrReviewed
			}
			return err
		}
	}
	return Refusal(pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		if err := holdSpace(ctx, tx, listID); err != nil {
			return err
		}
		var gone bool
		err := tx.QueryRow(ctx, "SELECT deleted_at IS NOT NULL FROM objects WHERE id = $1 FOR NO KEY UPDATE", listID).Scan(&gone)
		if errors.Is(err, pgx.ErrNoRows) || err == nil && gone {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		return do(tx)
	}))
}

// touchList sets when the list last changed, which orders it in the list of its module.
func touchList(ctx context.Context, tx pgx.Tx, listID string) error {
	_, err := tx.Exec(ctx, "UPDATE objects SET changed = now() WHERE id = $1", listID)
	return err
}

func listFields(ctx context.Context, q interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}, listID string) ([]ListField, error) {
	rows, err := q.Query(ctx, "SELECT id, name, type, choices FROM list_fields WHERE list = $1 AND deleted_at IS NULL ORDER BY position, id", listID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (ListField, error) {
		var f ListField
		err := row.Scan(&f.ID, &f.Name, &f.Type, &f.Choices)
		return f, err
	})
}

// ListFields returns the fields of a list the viewer reads.
func (db *DB) ListFields(ctx context.Context, listID, viewer string) ([]ListField, error) {
	if _, err := db.listObject(ctx, listID, viewer); err != nil {
		return nil, err
	}
	return listFields(ctx, db.pool, listID)
}

// checkField tidies the name and the choices of a field and refuses what cannot be.
func checkField(f *ListField) error {
	f.Name = strings.TrimSpace(f.Name)
	if n := len([]rune(f.Name)); n < 1 || n > 100 || !slices.Contains(fieldTypes, f.Type) {
		return ErrList
	}
	if f.Type != FieldSelect && f.Type != FieldMultiSelect {
		if len(f.Choices) != 0 {
			return ErrList
		}
		f.Choices = []string{}
		return nil
	}
	choices := []string{}
	for _, c := range f.Choices {
		c = strings.TrimSpace(c)
		if n := len([]rune(c)); n < 1 || n > 100 || slices.Contains(choices, c) {
			return ErrList
		}
		choices = append(choices, c)
	}
	if len(choices) == 0 || len(choices) > MaxListChoices {
		return ErrList
	}
	f.Choices = choices
	return nil
}

// sameName turns the refusal of a second field of one name into ErrList.
func sameName(err error) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" {
		return fmt.Errorf("%w: a field of this name is there already", ErrList)
	}
	return err
}

// AddListField adds a field after the others.
func (db *DB) AddListField(ctx context.Context, listID, viewer string, f ListField) (ListField, error) {
	if err := checkField(&f); err != nil {
		return ListField{}, err
	}
	f.ID = id.New()
	err := db.listChange(ctx, listID, viewer, func(tx pgx.Tx) error {
		var count, last int
		// A field in the trash counts for none of the fields of a list, and keeps its place in the order.
		if err := tx.QueryRow(ctx, "SELECT count(*) FILTER (WHERE deleted_at IS NULL), coalesce(max(position), 0) FROM list_fields WHERE list = $1", listID).Scan(&count, &last); err != nil {
			return err
		}
		if count >= MaxListFields {
			return ErrTooMany
		}
		if _, err := tx.Exec(ctx, "INSERT INTO list_fields (list, id, name, type, choices, position) VALUES ($1, $2, $3, $4, $5, $6)",
			listID, f.ID, f.Name, f.Type, f.Choices, last+1); err != nil {
			return sameName(err)
		}
		if err := noteField(ctx, tx, listID, f.ID, viewer, nil); err != nil {
			return err
		}
		return touchList(ctx, tx, listID)
	})
	if err != nil {
		return ListField{}, err
	}
	return f, nil
}

// ChangeListField gives a field a new name, and a select field new choices; nil leaves them. Its type stays. A choice
// taken away stays in the rows that have it until they are changed.
func (db *DB) ChangeListField(ctx context.Context, listID, fieldID, viewer string, name *string, choices []string) (ListField, error) {
	var f ListField
	err := db.listChange(ctx, listID, viewer, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, "SELECT id, name, type, choices FROM list_fields WHERE list = $1 AND id = $2 AND deleted_at IS NULL", listID, fieldID).
			Scan(&f.ID, &f.Name, &f.Type, &f.Choices)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		before := f
		if name != nil {
			f.Name = *name
		}
		if choices != nil {
			f.Choices = choices
		}
		if err := checkField(&f); err != nil {
			return err
		}
		if before.Name == f.Name && slices.Equal(before.Choices, f.Choices) {
			return nil
		}
		if _, err := tx.Exec(ctx, "UPDATE list_fields SET name = $3, choices = $4 WHERE list = $1 AND id = $2", listID, f.ID, f.Name, f.Choices); err != nil {
			return sameName(err)
		}
		if err := noteField(ctx, tx, listID, f.ID, viewer, &before); err != nil {
			return err
		}
		return touchList(ctx, tx, listID)
	})
	if err != nil {
		return ListField{}, err
	}
	return f, nil
}

// DeleteListField puts a field into the trash of the list, with its values in every row and every version (T-184). An
// agent deletes no field (T-129).
func (db *DB) DeleteListField(ctx context.Context, listID, fieldID, viewer string) error {
	// Asked after the list is found: to a stranger's agent it is not there.
	return db.listChange(ctx, listID, viewer, func(tx pgx.Tx) error {
		if err := noAgent(ctx); err != nil {
			return err
		}
		if err := trashField(ctx, tx, listID, fieldID, viewer); err != nil {
			return err
		}
		return touchList(ctx, tx, listID)
	})
}

// MoveListField puts a field after another, or first where after is empty (T-140). An agent moves no field: no hint of
// AI could show or take back an order. A person's move ends no hint, it changes neither a name nor a value.
func (db *DB) MoveListField(ctx context.Context, listID, fieldID, viewer, after string) error {
	// Asked after the list is found: to a stranger's agent it is not there.
	return db.listChange(ctx, listID, viewer, func(tx pgx.Tx) error {
		if err := noAgent(ctx); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, "SELECT id FROM list_fields WHERE list = $1 AND deleted_at IS NULL ORDER BY position, id", listID)
		if err != nil {
			return err
		}
		order, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}
		at := slices.Index(order, fieldID)
		if at < 0 || after == fieldID || after != "" && !slices.Contains(order, after) {
			return ErrNotFound
		}
		order = slices.Delete(order, at, at+1)
		place := 0
		if after != "" {
			place = slices.Index(order, after) + 1
		}
		order = slices.Insert(order, place, fieldID)
		if _, err := tx.Exec(ctx, `UPDATE list_fields f SET position = x.n FROM unnest($2::text[]) WITH ORDINALITY AS x(id, n)
			WHERE f.list = $1 AND f.id = x.id AND f.position <> x.n`, listID, order); err != nil {
			return err
		}
		return touchList(ctx, tx, listID)
	})
}

// validValue tells whether v, as JSON reads it, is a value of the field f; whether a person is an account is for the
// caller to ask. anyChoice lets a select hold a choice the field no longer offers, as a row keeps it until it is changed.
func validValue(f ListField, v any, anyChoice bool) bool {
	choice := func(item any) bool {
		s, ok := item.(string)
		return ok && (slices.Contains(f.Choices, s) || anyChoice && len([]rune(s)) <= 100 && !strings.ContainsRune(s, 0))
	}
	switch f.Type {
	case FieldText:
		s, ok := v.(string)
		return ok && len([]rune(s)) <= MaxListText && !strings.ContainsRune(s, 0)
	case FieldNumber:
		_, ok := v.(float64)
		return ok
	case FieldDate:
		s, ok := v.(string)
		_, err := time.Parse(time.DateOnly, s)
		return ok && err == nil
	case FieldCheckbox:
		_, ok := v.(bool)
		return ok
	case FieldRating:
		n, ok := v.(float64)
		return ok && n == math.Trunc(n) && n >= 0 && n <= MaxListRating
	case FieldSelect:
		return choice(v)
	case FieldMultiSelect:
		list, ok := v.([]any)
		if !ok || len(list) > MaxListChoices || !anyChoice && len(list) > len(f.Choices) {
			return false
		}
		var seen []any
		for _, item := range list {
			if !choice(item) || slices.Contains(seen, item) {
				return false
			}
			seen = append(seen, item)
		}
		return true
	case FieldPerson:
		_, ok := v.(string)
		return ok
	}
	return false
}

// applyValues checks the values of a change against the fields and puts them into data: a value of null takes the
// field out. A person is an account of the tenant.
func applyValues(ctx context.Context, tx pgx.Tx, fields []ListField, data map[string]any, values map[string]json.RawMessage) error {
	for fieldID, raw := range values {
		i := slices.IndexFunc(fields, func(f ListField) bool { return f.ID == fieldID })
		if i < 0 {
			return fmt.Errorf("%w: there is no field %q", ErrList, fieldID)
		}
		f := fields[i]
		var v any
		if err := json.Unmarshal(raw, &v); err != nil {
			return ErrList
		}
		if v == nil {
			delete(data, fieldID)
			continue
		}
		ok := validValue(f, v, false)
		if person, isText := v.(string); ok && f.Type == FieldPerson && isText {
			if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM accounts WHERE id = $1)", person).Scan(&ok); err != nil {
				return err
			}
		}
		if !ok {
			return fmt.Errorf("%w: a value of the field %q", ErrList, f.Name)
		}
		data[fieldID] = v
	}
	return nil
}

const rowColumns = "id, version, data, created_by, created, changed_by, changed"

func scanRow(row pgx.Row) (ListRow, error) {
	var r ListRow
	err := row.Scan(&r.ID, &r.Version, &r.Data, &r.CreatedBy, &r.Created, &r.ChangedBy, &r.Changed)
	return r, err
}

// ListQuery says which rows of a list are read: a page of those every filter lets through, in the order of one field or
// else in their own order.
type ListQuery struct {
	Offset, Limit int
	// Sort is the ID of the field to sort by, Desc turns it round; rows without a value come last either way.
	Sort    string
	Desc    bool
	Filters []ListFilter
}

// ListFilter keeps the rows whose value of a field has Value: a text that contains it, whatever its case; a number,
// date, rating, checkbox, person or choice that is it; several choices that include it.
type ListFilter struct {
	Field, Value string
}

// MaxListFilters is how many filters one request takes.
const MaxListFilters = 10

// listSQL builds the condition and the order of a query. What a request gives goes in as arguments; only the words of
// the order, chosen by the type of the field here, are part of the statement.
func listSQL(listID string, fields []ListField, q ListQuery) (where, order string, args []any, sortArg any, err error) {
	field := func(fieldID string) (ListField, error) {
		i := slices.IndexFunc(fields, func(f ListField) bool { return f.ID == fieldID })
		if i < 0 {
			return ListField{}, fmt.Errorf("%w: there is no field %q", ErrList, fieldID)
		}
		return fields[i], nil
	}
	if len(q.Filters) > MaxListFilters {
		return "", "", nil, nil, ErrTooMany
	}
	args = []any{listID}
	where = "list = $1 AND deleted_at IS NULL"
	arg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}
	for _, filter := range q.Filters {
		f, err := field(filter.Field)
		if err != nil {
			return "", "", nil, nil, err
		}
		if len([]rune(filter.Value)) > MaxListText || strings.ContainsRune(filter.Value, 0) {
			return "", "", nil, nil, ErrList
		}
		key := arg(f.ID) + "::text"
		switch f.Type {
		case FieldText:
			where += " AND strpos(lower(data->>" + key + "), lower(" + arg(filter.Value) + "::text)) > 0"
		case FieldMultiSelect:
			where += " AND (data->" + key + ") ? " + arg(filter.Value) + "::text"
		case FieldCheckbox:
			// A box never ticked has no value and is not ticked.
			where += " AND coalesce(data->>" + key + ", 'false') = " + arg(filter.Value) + "::text"
		case FieldNumber, FieldRating:
			n, err := strconv.ParseFloat(filter.Value, 64)
			if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
				return "", "", nil, nil, fmt.Errorf("%w: a number for the field %q", ErrList, f.Name)
			}
			where += " AND (data->>" + key + ")::numeric = " + arg(n)
		default:
			where += " AND data->>" + key + " = " + arg(filter.Value) + "::text"
		}
	}
	order = "position, id"
	if q.Sort == "" {
		return where, order, args, nil, nil
	}
	f, err := field(q.Sort)
	if err != nil {
		return "", "", nil, nil, err
	}
	// The argument of the order follows those of the condition, which the count uses alone.
	key := fmt.Sprintf("$%d::text", len(args)+1)
	value := "data->>" + key
	switch f.Type {
	case FieldNumber, FieldRating:
		value = "(data->>" + key + ")::numeric"
	case FieldText, FieldSelect:
		value = "lower(data->>" + key + ")"
	case FieldCheckbox:
		value = "coalesce(data->>" + key + ", 'false')"
	case FieldPerson:
		value = "(SELECT lower(a.name) FROM accounts a WHERE a.id = data->>" + key + ")"
	}
	way := " ASC"
	if q.Desc {
		way = " DESC"
	}
	return where, value + way + " NULLS LAST, position, id", args, f.ID, nil
}

// ListRows returns a page of the rows of a list the viewer reads, as the query asks, and how many rows its filters let
// through.
func (db *DB) ListRows(ctx context.Context, listID, viewer string, q ListQuery) ([]ListRow, int, error) {
	if _, err := db.listObject(ctx, listID, viewer); err != nil {
		return nil, 0, err
	}
	fields, err := listFields(ctx, db.pool, listID)
	if err != nil {
		return nil, 0, err
	}
	where, order, args, sortArg, err := listSQL(listID, fields, q)
	if err != nil {
		return nil, 0, err
	}
	var total int
	if err := db.pool.QueryRow(ctx, "SELECT count(*) FROM list_rows WHERE "+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	if sortArg != nil {
		args = append(args, sortArg)
	}
	args = append(args, max(q.Offset, 0), min(max(q.Limit, 1), MaxListPage))
	rows, err := db.pool.Query(ctx, fmt.Sprintf("SELECT %s FROM list_rows WHERE %s ORDER BY %s OFFSET $%d LIMIT $%d",
		rowColumns, where, order, len(args)-1, len(args)), args...)
	if err != nil {
		return nil, 0, err
	}
	found, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (ListRow, error) { return scanRow(row) })
	return found, total, err
}

// keepImported keeps the row as it is now in its history; an import checks the storage of the tenant once, at its end.
func keepImported(ctx context.Context, tx pgx.Tx, listID, rowID string) error {
	return keepImportedAs(ctx, tx, listID, rowID, false)
}

// keepImportedAs is keepImported with the mark of an agent a backup gives the version (T-151); the request marks it too
// where an agent writes (migration 077).
func keepImportedAs(ctx context.Context, tx pgx.Tx, listID, rowID string, agent bool) error {
	// The values of fields in the trash go into the version too, so restoring the field brings them back in it (T-184).
	_, err := tx.Exec(ctx, `INSERT INTO list_row_history (list, row_id, version, data, trashed, author, at, agent)
		SELECT list, id, version, data, trashed, changed_by, changed, $3 FROM list_rows WHERE list = $1 AND id = $2`, listID, rowID, agent)
	return err
}

// keepVersion keeps the row as it is now in its history. A version counts in the storage of the tenant (ADR-23), so a
// change past its limit fails here; taking rows and fields away does not come here and always works.
func keepVersion(ctx context.Context, tx pgx.Tx, listID, rowID string) error {
	if err := keepImported(ctx, tx, listID, rowID); err != nil {
		return err
	}
	return withinStorage(ctx, tx)
}

// AddListRow adds a row after the others.
func (db *DB) AddListRow(ctx context.Context, listID, viewer string, values map[string]json.RawMessage) (ListRow, error) {
	var made ListRow
	err := db.listChange(ctx, listID, viewer, func(tx pgx.Tx) error {
		fields, err := listFields(ctx, tx, listID)
		if err != nil {
			return err
		}
		data := map[string]any{}
		if err := applyValues(ctx, tx, fields, data, values); err != nil {
			return err
		}
		var count, last int64
		if err := tx.QueryRow(ctx, "SELECT count(*) FILTER (WHERE deleted_at IS NULL), coalesce(max(position), 0) FROM list_rows WHERE list = $1", listID).Scan(&count, &last); err != nil {
			return err
		}
		if count >= MaxListRows {
			return ErrTooMany
		}
		made, err = scanRow(tx.QueryRow(ctx, `INSERT INTO list_rows (list, id, position, data, created_by, changed_by)
			VALUES ($1, $2, $3, $4, $5, $5) RETURNING `+rowColumns, listID, id.New(), last+1, data, viewer))
		if err != nil {
			return err
		}
		if err := keepVersion(ctx, tx, listID, made.ID); err != nil {
			return err
		}
		if err := noteRow(ctx, tx, listID, made.ID, viewer, nil, made.Version); err != nil {
			return err
		}
		return touchList(ctx, tx, listID)
	})
	if err != nil {
		return ListRow{}, err
	}
	return made, nil
}

// ChangeListRow changes the values named of a row, made against its version; the others stay. A change that changes
// nothing makes no version.
func (db *DB) ChangeListRow(ctx context.Context, listID, rowID, viewer string, version int, values map[string]json.RawMessage) (ListRow, error) {
	var changed ListRow
	err := db.listChange(ctx, listID, viewer, func(tx pgx.Tx) error {
		row, err := scanRow(tx.QueryRow(ctx, "SELECT "+rowColumns+" FROM list_rows WHERE list = $1 AND id = $2 AND deleted_at IS NULL FOR UPDATE", listID, rowID))
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if row.Version != version {
			return ErrRowChanged
		}
		fields, err := listFields(ctx, tx, listID)
		if err != nil {
			return err
		}
		before, err := json.Marshal(row.Data)
		if err != nil {
			return err
		}
		if err := applyValues(ctx, tx, fields, row.Data, values); err != nil {
			return err
		}
		after, err := json.Marshal(row.Data)
		if err != nil {
			return err
		}
		if string(before) == string(after) {
			changed = row
			return nil
		}
		changed, err = scanRow(tx.QueryRow(ctx, `UPDATE list_rows SET data = $3, version = version + 1, changed_by = $4, changed = now()
			WHERE list = $1 AND id = $2 RETURNING `+rowColumns, listID, rowID, row.Data, viewer))
		if err != nil {
			return err
		}
		if err := keepVersion(ctx, tx, listID, rowID); err != nil {
			return err
		}
		if err := noteRow(ctx, tx, listID, rowID, viewer, &row.Version, changed.Version); err != nil {
			return err
		}
		return touchList(ctx, tx, listID)
	})
	if err != nil {
		return ListRow{}, err
	}
	return changed, nil
}

// DeleteListRow puts a row into the trash of the list, with its versions and its hint of AI (T-184). An agent deletes no
// row (T-129).
func (db *DB) DeleteListRow(ctx context.Context, listID, rowID, viewer string) error {
	// Asked after the list is found: to a stranger's agent it is not there.
	return db.listChange(ctx, listID, viewer, func(tx pgx.Tx) error {
		if err := noAgent(ctx); err != nil {
			return err
		}
		if err := trashRow(ctx, tx, listID, rowID, viewer); err != nil {
			return err
		}
		return touchList(ctx, tx, listID)
	})
}

// ListRowHistory returns the versions of a row the viewer sees, the newest first: those from their horizon on (T-67),
// and always the one that stands.
func (db *DB) ListRowHistory(ctx context.Context, listID, rowID, viewer string) ([]ListRowVersion, error) {
	if _, err := db.listObject(ctx, listID, viewer); err != nil {
		return nil, err
	}
	horizon, err := db.Horizon(ctx, listID, viewer)
	if err != nil {
		return nil, err
	}
	rows, err := db.pool.Query(ctx, `SELECT h.version, h.data, h.author, h.at, h.agent FROM list_row_history h
		JOIN list_rows r ON r.list = h.list AND r.id = h.row_id
		WHERE h.list = $1 AND h.row_id = $2 AND r.deleted_at IS NULL AND (h.at >= $3 OR h.version = r.version) ORDER BY h.version DESC`, listID, rowID, horizon)
	if err != nil {
		return nil, err
	}
	versions, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (ListRowVersion, error) {
		var v ListRowVersion
		err := row.Scan(&v.Version, &v.Data, &v.Author, &v.At, &v.Agent)
		return v, err
	})
	if err == nil && len(versions) == 0 {
		err = ErrNotFound
	}
	return versions, err
}

// copyList gives the copy of a list its fields and its rows as they stand, without their history, made by whoever
// copies: as the copy of a file starts without its history. What lies in the trash of the list stays behind (T-184).
func copyList(ctx context.Context, tx pgx.Tx, from, to, viewer string) error {
	if _, err := tx.Exec(ctx, `INSERT INTO list_fields (list, id, name, type, choices, position)
		SELECT $2, id, name, type, choices, position FROM list_fields WHERE list = $1 AND deleted_at IS NULL`, from, to); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO list_rows (list, id, position, data, created_by, changed_by)
		SELECT $2, id, position, data, $3, $3 FROM list_rows WHERE list = $1 AND deleted_at IS NULL`, from, to, viewer); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO list_row_history (list, row_id, version, data, author, at)
		SELECT list, id, version, data, changed_by, changed FROM list_rows WHERE list = $1`, to); err != nil {
		return err
	}
	return copyListMarks(ctx, tx, from, to, viewer)
}
