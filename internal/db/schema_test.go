// SPDX-License-Identifier: MIT

package db

import (
	"io/fs"
	"strconv"
	"strings"
	"testing"
)

// The schema version is the last migration of UnderDoc itself, not of the time tracking, whose versions stand higher.
func TestSchemaVersionIsTheLastOwnMigration(t *testing.T) {
	db := open(t)
	files, err := fs.Glob(migrations, "migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	last := 0
	for _, name := range files {
		n, err := strconv.Atoi(strings.SplitN(strings.TrimPrefix(name, "migrations/"), "_", 2)[0])
		if err != nil {
			t.Fatal(err)
		}
		last = max(last, n)
	}
	got, err := db.SchemaVersion(inMain())
	if err != nil || got != last {
		t.Errorf("schema version %d, %v, want %d", got, err, last)
	}
	var tracked int
	if err := db.pool.QueryRow(inMain(), "SELECT count(*) FROM schema_migrations WHERE version >= $1", timeVersions).Scan(&tracked); err != nil || tracked == 0 {
		t.Errorf("the time tracking has no version above, the case is not tested: %d, %v", tracked, err)
	}
}
