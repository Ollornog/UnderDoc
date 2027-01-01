// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// TestAPageIsDeletedAfterAnEmbeddedBlockOfItWentEverywhere (B-84): the reference to a block that was deleted
// everywhere stays, and deleting its page later takes no choice about it, only about what is still there.
func TestAPageIsDeletedAfterAnEmbeddedBlockOfItWentEverywhere(t *testing.T) {
	for _, c := range []struct {
		name string
		ways func(left string) map[string]Way
	}{
		{"no ways", nil},
		{"a way for what is left", func(left string) map[string]Way { return map[string]Way{left: {Way: WayCopies}} }},
		{"copies for all", func(string) map[string]Way { return map[string]Way{"*": {Way: WayCopies}} }},
	} {
		t.Run(c.name, func(t *testing.T) {
			db, ctx := setup(t)
			_, page, first, second := source(t, db, ctx)
			use := embedding(t, db, ctx, anna, page.ID+"#"+first.ID, page.ID+"#"+second.ID)
			if err := db.DeleteBlockWays(ctx, page.ID, first.ID, anna.ID, map[string]Way{"*": {Way: WayEverywhere}}); err != nil {
				t.Fatal(err)
			}
			left := page.ID + "#" + second.ID
			var ways map[string]Way
			if c.ways != nil {
				ways = c.ways(left)
			}
			err := db.DeleteWays(ctx, page.ID, anna.ID, ways)
			if c.ways == nil {
				var inUse *InUse
				if !errors.As(err, &inUse) || len(inUse.Refs) != 1 || inUse.Refs[0] != left {
					t.Fatalf("want a choice to be asked about %s only, got %v", left, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			var bodies string
			if err := asOwner(t, db).QueryRow(context.Background(), "SELECT string_agg(body, '|' ORDER BY position) FROM blocks WHERE page = $1", use.ID).Scan(&bodies); err != nil ||
				!strings.Contains(bodies, "The network is down.") {
				t.Errorf("want the copy of what was left, got %q %v", bodies, err)
			}
		})
	}
}
