// SPDX-License-Identifier: MIT

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"

	"github.com/Ollornog/UnderDoc/internal/db"
)

// repairTrash puts every object of a tenant alive below something in the trash into the trash after its place, as
// deleted by whoever deleted that place, now (T-52, docs/rights.md); with dryRun it only lists them. Deletions before
// B-13 could leave such objects; the expiry of the trash tells of them. The log keeps each.
func repairTrash(ctx context.Context, dryRun bool, stdout io.Writer) error {
	database, err := openDatabase(ctx)
	if err != nil {
		return err
	}
	defer database.Close()
	list, err := database.Orphans(ctx)
	if err == nil && !dryRun {
		list, err = database.RepairOrphans(ctx, "")
	}
	if err != nil {
		return err
	}
	for _, o := range list {
		line := fmt.Sprintf("%s %q alive in %q (%s), deleted by %s", o.ID, o.Title, o.ParentTitle, o.Parent, o.DeletedByName)
		if !dryRun {
			line += fmt.Sprintf(": into the trash with %d objects", o.Objects)
		}
		if _, err := fmt.Fprintln(stdout, line); err != nil {
			return err
		}
	}
	verb := "put into the trash"
	if dryRun {
		verb = "would go into the trash"
	}
	_, err = fmt.Fprintf(stdout, "%d objects alive below something in the trash %s\n", len(list), verb)
	return err
}

// trashFailure tells what went wrong while the trash empties itself. Something alive in the trash of a tenant is a
// warning of its own, told once per set of objects (T-53), with the way to repair it; anything else failed.
func trashFailure(log *slog.Logger) func(error) {
	return func(err error) {
		var alive *db.AliveInTrash
		if errors.As(err, &alive) {
			log.Warn("something alive lies in the trash, so what lies above it stays there; an administrator repairs it at /admin/trash or with underdoc trash --tenant <id> repair",
				slog.String("tenant", alive.Tenant), slog.Any("objects", alive.IDs))
			return
		}
		log.Error("emptying the trash failed", slog.String("error", err.Error()))
	}
}
