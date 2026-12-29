// SPDX-License-Identifier: MIT

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// checkLog walks the hash chain of the class audit of the tenant of ctx (T-134, ADR-41) and names each break: an entry
// deleted or changed outside the retention, an end cut off. With kept, the head an earlier check named, it also names
// that head gone, folded or changed (M12). It names the head of the chain either way, to keep outside the database and
// give to the next check; a break is an error, and so is a tenant that does not exist.
func checkLog(ctx context.Context, kept *db.ChainHead, stdout io.Writer) error {
	database, err := openDatabase(ctx)
	if err != nil {
		return err
	}
	defer database.Close()
	id, _ := tenant.From(ctx)
	if _, err := database.Tenant(ctx, id); errors.Is(err, db.ErrNotFound) {
		return fmt.Errorf("no tenant %q", id)
	} else if err != nil {
		return err
	}
	got, err := database.CheckLogChain(ctx, time.Now(), kept)
	if err != nil {
		return err
	}
	for _, p := range got.Problems {
		if _, err := fmt.Fprintln(stdout, "broken:", p); err != nil {
			return err
		}
	}
	if _, err := fmt.Fprintf(stdout, "%d entries of the class audit, %d places left by the retention\nhead %s\n", got.Entries, got.Gone, got.Head()); err != nil {
		return err
	}
	if len(got.Problems) > 0 {
		return fmt.Errorf("the chain of the log is broken in %d places", len(got.Problems))
	}
	return nil
}
