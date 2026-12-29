// SPDX-License-Identifier: MIT

package main

import (
	"context"
	"fmt"
	"io"
	"time"
)

// checkLog walks the hash chain of the class audit of the tenant of ctx (T-134, ADR-41) and names each break: an entry
// deleted or changed outside the retention, an end cut off. It names the head of the chain either way, to keep outside
// and compare with the next check; a break is an error.
func checkLog(ctx context.Context, stdout io.Writer) error {
	database, err := openDatabase(ctx)
	if err != nil {
		return err
	}
	defer database.Close()
	got, err := database.CheckLogChain(ctx, time.Now())
	if err != nil {
		return err
	}
	for _, p := range got.Problems {
		if _, err := fmt.Fprintln(stdout, "broken:", p); err != nil {
			return err
		}
	}
	if _, err := fmt.Fprintf(stdout, "%d entries of the class audit, %d places left by the retention, head %d %s\n", got.Entries, got.Gone, got.HeadSeq, got.HeadHash); err != nil {
		return err
	}
	if len(got.Problems) > 0 {
		return fmt.Errorf("the chain of the log is broken in %d places", len(got.Problems))
	}
	return nil
}
