// SPDX-License-Identifier: MIT

package db

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"slices"
	"strings"
	"testing"
)

// poolAllowed are the places that ask the pool inside a transaction and may, as "function: what it calls", with why.
var poolAllowed = map[string]string{
	"SetEntries: forRights": "under db.rights, which lets at most half the pool change rights at once (T-126)",
	"SetInherit: forRights": "under db.rights, as SetEntries (T-126)",
	"SetInherit: RightsOf":  "under db.rights, as SetEntries (T-126)",
}

// receiverOf names the type a method belongs to, "" for a plain function.
func receiverOf(fd *ast.FuncDecl) string {
	if fd.Recv == nil {
		return ""
	}
	t := fd.Recv.List[0].Type
	if star, ok := t.(*ast.StarExpr); ok {
		t = star.X
	}
	if id, ok := t.(*ast.Ident); ok {
		return id.Name
	}
	return "?"
}

// poolInTx lists where a function that holds a pgx.Tx asks the pool, as "function: what". Asking the pool there waits
// for a connection while the transaction holds locks; enough of that at once and no connection comes (B-77 to B-81).
//
// It reads the source, by names: a method of *DB asks the pool if it names db.pool or db.time (EightPerDay's store, on
// the same pool), calls db.guard (the share, which reads through the pool), or calls or takes as a value a method of
// *DB or a plain function that does. Every method of *DB names its receiver db (checked), so "db.x" is a member of DB.
// It does not see a call through an interface, through a value kept in a variable or a field, through a method of
// another type, or through another package that holds the *DB.
func poolInTx(files []*ast.File) []string {
	// Methods of *DB are "db.x", plain functions "x", methods of other types "T.x", which nothing here calls by name.
	decls := map[string]*ast.FuncDecl{}
	for _, f := range files {
		for _, d := range f.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok && fd.Body != nil {
				switch r := receiverOf(fd); r {
				case "":
					decls[fd.Name.Name] = fd
				case "DB":
					decls["db."+fd.Name.Name] = fd
				default:
					decls[r+"."+fd.Name.Name] = fd
				}
			}
		}
	}
	pooled := map[string]bool{"db.pool": true, "db.time": true}
	// names is the pooled thing a node stands for: db.x, or a call of a plain function of the package.
	names := func(n ast.Node) (string, bool) {
		switch x := n.(type) {
		case *ast.SelectorExpr:
			if id, ok := x.X.(*ast.Ident); ok && id.Name == "db" && pooled["db."+x.Sel.Name] {
				return x.Sel.Name, true
			}
		case *ast.CallExpr:
			// db.guard is pooled only when called: asking whether there is one reads nothing.
			if s, ok := x.Fun.(*ast.SelectorExpr); ok && s.Sel.Name == "guard" {
				if id, ok := s.X.(*ast.Ident); ok && id.Name == "db" {
					return "guard", true
				}
			}
			if id, ok := x.Fun.(*ast.Ident); ok && pooled[id.Name] {
				return id.Name, true
			}
		}
		return "", false
	}
	for changed := true; changed; {
		changed = false
		for key, fd := range decls {
			ast.Inspect(fd.Body, func(n ast.Node) bool {
				if _, ok := names(n); ok && !pooled[key] {
					pooled[key], changed = true, true
				}
				return true
			})
		}
	}
	holdsTx := func(ft *ast.FuncType) bool {
		return slices.ContainsFunc(ft.Params.List, func(f *ast.Field) bool {
			s, ok := f.Type.(*ast.SelectorExpr)
			return ok && s.Sel.Name == "Tx"
		})
	}
	found := map[string]bool{}
	scan := func(owner string, body ast.Node) {
		ast.Inspect(body, func(n ast.Node) bool {
			if what, ok := names(n); ok {
				found[owner+": "+what] = true
			}
			return true
		})
	}
	for _, fd := range decls {
		name := fd.Name.Name
		if holdsTx(fd.Type) {
			scan(name, fd.Body)
			continue
		}
		ast.Inspect(fd.Body, func(n ast.Node) bool {
			if lit, ok := n.(*ast.FuncLit); ok && holdsTx(lit.Type) {
				scan(name, lit.Body)
				return false
			}
			return true
		})
	}
	var out []string
	for where := range found {
		out = append(out, where)
	}
	slices.Sort(out)
	return out
}

// TestNothingAsksThePoolInsideATransaction holds the sources of the package to poolInTx.
func TestNothingAsksThePoolInsideATransaction(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	set := token.NewFileSet()
	var files []*ast.File
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		f, err := parser.ParseFile(set, e.Name(), nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, f)
	}
	for _, f := range files {
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if ok && receiverOf(fd) == "DB" && (len(fd.Recv.List[0].Names) != 1 || fd.Recv.List[0].Names[0].Name != "db") {
				t.Errorf("%s: a method of *DB names its receiver db, or the check of the pool misses it", fd.Name.Name)
			}
		}
	}
	got := poolInTx(files)
	for _, where := range got {
		if poolAllowed[where] == "" {
			t.Errorf("%s asks the pool inside a transaction: ask through tx, or before or after it", where)
		}
	}
	for where := range poolAllowed {
		if !slices.Contains(got, where) {
			t.Errorf("%s no longer asks the pool inside a transaction: take it off poolAllowed", where)
		}
	}
}

// TestThePoolCheckFindsWhatItShould: the check finds the ways a pool call has slipped into a transaction, and leaves
// alone what only looks like one. A method of another type with the name of one of *DB hides nothing, in either order.
func TestThePoolCheckFindsWhatItShould(t *testing.T) {
	src := `package db
func (db *DB) Object() { db.pool.QueryRow() }
func (db *DB) May() { db.Object() }
func helper(db *DB) { db.May() }
func change() {}
func (db *DB) change() { db.pool.Exec() }
func (db *DB) direct(tx pgx.Tx) { db.pool.Exec() }
func (db *DB) through() { pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error { helper(db); return nil }) }
func (db *DB) value() { run(func(tx pgx.Tx) { may := db.May; may() }) }
func (db *DB) share(tx pgx.Tx) { db.guard() }
func (db *DB) shared() bool { return db.guard != nil }
func (db *DB) asks(tx pgx.Tx) { db.shared() }
func clean(tx pgx.Tx, change func()) { tx.Exec(); change() }
func (db *DB) after() { pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error { return nil }); db.May() }
func (db *DB) Files() { db.pool.Query() }
func (s *Store) Files() {}
func (s *Store) Other() {}
func (db *DB) Other() { db.pool.Query() }
func (db *DB) both(tx pgx.Tx) { db.Files(); db.Other() }
func (db *DB) times(tx pgx.Tx) { db.time.Organization() }
`
	f, err := parser.ParseFile(token.NewFileSet(), "x.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"both: Files", "both: Other", "direct: pool", "share: guard", "through: helper", "times: time", "value: May"}
	if got := poolInTx([]*ast.File{f}); !slices.Equal(got, want) {
		t.Errorf("want %q, got %q", want, got)
	}
}
