// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sync"

	"github.com/jackc/pgx/v5"

	"github.com/Ollornog/UnderDoc/internal/account"
)

// Kinds of objects that modules add (ADR-38). The database checks only the form of a kind (migration 093); which kinds
// there are is the register of the modules, which the binary hands to the database at start (AddKinds), before the web,
// the command line or an import writes anything. A kind is never forgotten while the process runs, and the objects of a
// module that is switched off or gone stay as they are: nothing is deleted.

// coreKinds are the kinds of the core, each with its own way of being made.
var coreKinds = []string{KindCollection, KindFolder, KindPage, KindLine, KindSpace, KindNotes, KindFile}

// kindForm is the form of a kind, the same the database checks.
var kindForm = regexp.MustCompile(`^[a-z][a-z0-9-]{1,30}$`)

var (
	kindsMu sync.RWMutex
	// moduleKinds are the kinds of modules this process knows; they are leaves.
	moduleKinds = map[string]bool{}
)

// ErrUnknownKind is an object of a kind no module of this binary registers: it is neither made nor brought in.
var ErrUnknownKind = fmt.Errorf("%w: no module of this instance knows this kind of object", ErrPlace)

// AddKinds makes kinds of modules known (ADR-38). A kind of the core or one of the wrong form is an error; one known
// already is fine.
func AddKinds(kinds ...string) error {
	kindsMu.Lock()
	defer kindsMu.Unlock()
	for _, k := range kinds {
		if !kindForm.MatchString(k) {
			return fmt.Errorf("the kind %q is not 2 to 31 lower case letters, digits and -", k)
		}
		if slices.Contains(coreKinds, k) {
			return fmt.Errorf("the kind %q belongs to the core", k)
		}
		moduleKinds[k] = true
	}
	return nil
}

// IsModuleKind tells a kind a module added. Such an object is a leaf: nothing goes inside it.
func IsModuleKind(kind string) bool {
	kindsMu.RLock()
	defer kindsMu.RUnlock()
	return moduleKinds[kind]
}

// IsCoreKind tells a kind of the core.
func IsCoreKind(kind string) bool { return slices.Contains(coreKinds, kind) }

// knownKind tells a kind the database may write: one of the core or one a module added.
func knownKind(kind string) bool { return slices.Contains(coreKinds, kind) || IsModuleKind(kind) }

// holdsNothing tells a kind nothing can go inside: the dividers, files and the kinds of modules.
func holdsNothing(kind string) bool { return IsDivider(kind) || kind == KindFile || IsModuleKind(kind) }

// CreateObject makes an object of a kind of a module inside parent, where the person may create (ADR-36), last in its
// place. Kinds of the core have their own ways (CreatePage, CreateFolder, …), and none stands at the top: only a
// collection does.
func (db *DB) CreateObject(ctx context.Context, owner account.User, kind, title, parent string) (Object, error) {
	if !IsModuleKind(kind) {
		return Object{}, ErrUnknownKind
	}
	if parent == "" {
		return Object{}, ErrPlace
	}
	p, err := db.Object(ctx, parent, owner.ID)
	if err != nil {
		return Object{}, err
	}
	if err := db.mayDo(ctx, p, owner.ID, ActCreate); err != nil {
		return Object{}, err
	}
	if holdsNothing(p.Kind) || p.Area != AreaDocs {
		return Object{}, ErrPlace
	}
	return insertObject(ctx, db.pool, Object{Kind: kind, Title: title, Owner: owner.ID, Parent: parent})
}

// KindOf returns the kind of an object of the tenant, alive or in the trash, without asking who may see it: the shell
// uses it only to treat objects of a module that is off as gone (ADR-38), never to show anything.
func (db *DB) KindOf(ctx context.Context, objectID string) (string, error) {
	var kind string
	err := db.pool.QueryRow(ctx, "SELECT kind FROM objects WHERE id = $1", objectID).Scan(&kind)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	return kind, err
}

// ObjectsOfKind returns the objects of a kind of a module that the viewer may read, outside the trash, the newest
// first, at most limit: the list of a view of the module (ADR-38).
func (db *DB) ObjectsOfKind(ctx context.Context, kind, viewer string, limit int) ([]Object, error) {
	if !IsModuleKind(kind) {
		return nil, ErrUnknownKind
	}
	return db.list(ctx, `SELECT `+columns+` FROM objects o WHERE o.kind = $2 AND `+alive+` AND `+visible+`
		ORDER BY o.changed DESC, o.id LIMIT $3`, viewer, kind, limit)
}
