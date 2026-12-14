// SPDX-License-Identifier: MIT

package main

import (
	"context"
	"fmt"
	"io"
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
