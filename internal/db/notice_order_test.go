// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// execs records the notices written through it, in their order.
type execs struct {
	pgx.Tx
	written []string
}

func (e *execs) Exec(_ context.Context, _ string, args ...any) (pgconn.CommandTag, error) {
	e.written = append(e.written, fmt.Sprintf("%s %s %s %s", args[1], args[2], args[0], args[3]))
	return pgconn.CommandTag{}, nil
}

// TestTheNoticesOfAChangeAreWrittenInAFixedOrder (B-85): by kind, page and person, whatever order the change met them
// in, so two changes that tell the same people do not wait for each other in a circle (B-77).
func TestTheNoticesOfAChangeAreWrittenInAFixedOrder(t *testing.T) {
	ctx := context.Background()
	under := &execs{}
	tx := &noticeTx{Tx: under}
	for _, n := range []pendingNotice{
		{kind: "removed", page: "p2", account: "bob", block: "b1"},
		{kind: "removed", page: "p1", account: "carl", block: "b1"},
		{kind: "moved", page: "p2", account: "bob", block: "b1"},
		{kind: "removed", page: "p1", account: "bob", block: "b1"},
		{kind: "copy", page: "p1", account: "bob", block: "b2"},
		{kind: "copy", page: "p1", account: "bob", block: "b1"},
	} {
		if err := queueNotice(ctx, tx, n); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.flush(ctx); err != nil {
		t.Fatal(err)
	}
	// Two of one kind, page and person keep the order they came in.
	want := []string{"copy p1 bob b2", "copy p1 bob b1", "moved p2 bob b1", "removed p1 bob b1", "removed p1 carl b1", "removed p2 bob b1"}
	if !slices.Equal(under.written, want) {
		t.Errorf("want %q, got %q", want, under.written)
	}
}
