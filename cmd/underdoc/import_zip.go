// SPDX-License-Identifier: MIT

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/store"
	"github.com/Ollornog/UnderDoc/internal/tenant"
	"github.com/Ollornog/UnderDoc/internal/transfer"
)

// importZip makes a folder of pages under the object into from a zip of folders of Markdown files (T-111,
// docs/export.md): the account with the login owner owns it and must be allowed to create there. With plain, values that
// look like passwords typed as text come in as text.
func importZip(ctx context.Context, owner, into, name, title string, plain bool, stdout, stderr io.Writer) error {
	f, err := os.Open(name)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	z, err := transfer.ReadZip(f, info.Size(), transfer.DefaultZipLimits)
	if err != nil {
		return err
	}
	if typed := z.Typed(); len(typed) > 0 && !plain {
		return fmt.Errorf("this looks like a password typed as text (%s): nothing was imported; take the values out, or add --plain if none of them is a password", strings.Join(typed, "; "))
	}
	if title == "" {
		title = z.Title
	}
	if title == "" {
		return errors.New("the zip holds more than one folder: give the folder of pages a title")
	}
	set := db.ImportSet{Tops: []db.Top{{Title: title, Node: z.Root}}, Into: into}
	config, err := readFilesConfig()
	if err != nil {
		return err
	}
	if z.HasPictures() {
		if config.Dir == "" {
			return errors.New("the zip holds pictures, but there is no content store: set UNDERDOC_STORE_DIR")
		}
		s, err := store.Open(config.Dir)
		if err != nil {
			return err
		}
		t, _ := tenant.From(ctx)
		if err := z.Store(func(picture io.Reader) (string, int64, error) {
			return s.Put(t, picture, transfer.DefaultZipLimits.Bytes)
		}); err != nil {
			return err
		}
		set.Have = func(sha string) bool { return s.Has(t, sha) }
	}
	database, err := openDatabase(ctx)
	if err != nil {
		return err
	}
	defer database.Close()
	database.SetLimits(config.Limits)
	done, err := database.ImportAll(ctx, owner, set)
	if err != nil {
		return err
	}
	for _, w := range append(slices.Clone(z.Warnings), done.Warnings...) {
		fmt.Fprintln(stderr, "warning:", w)
	}
	for _, skipped := range done.Skipped {
		fmt.Fprintln(stderr, "warning:", skipped)
	}
	fmt.Fprintf(stdout, "imported %d objects and %d pictures into %q (%s)\n", done.Objects, done.Pictures, done.Top.Title, done.Top.ID)
	return nil
}
