// SPDX-License-Identifier: MIT

package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/store"
	"github.com/Ollornog/UnderDoc/internal/tenant"
	"github.com/Ollornog/UnderDoc/internal/transfer"
)

// openDatabase opens the database that export and import work on.
func openDatabase(ctx context.Context) (*db.DB, error) {
	urls, err := databaseURLs()
	if err != nil {
		return nil, err
	}
	if urls.App == "" {
		return nil, errors.New("no database: set UNDERDOC_DATABASE_URL and UNDERDOC_MIGRATE_DATABASE_URL, or their _FILE")
	}
	// An import brings back the objects of the kinds of modules, which the database must know (ADR-38).
	if err := learnKinds(); err != nil {
		return nil, err
	}
	return openDB(ctx, urls)
}

// export writes every collection of the tenant of ctx into dir, which must not exist yet or be empty, so nothing is
// ever overwritten. Private notes of every account go too: whoever runs this runs the server (docs/export.md).
func export(ctx context.Context, dir string, stdout, stderr io.Writer) error {
	entries, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if len(entries) > 0 {
		return fmt.Errorf("%s is not empty, export writes only into a new or empty directory", dir)
	}
	database, err := openDatabase(ctx)
	if err != nil {
		return err
	}
	defer database.Close()
	shared, private, err := database.Everything(ctx)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	backup, err := backupOf(ctx, database)
	if err != nil {
		return err
	}
	files := 0
	// A backup keeps where objects came from, so a wiki comes back as it was after it (T-56), and the owners and the
	// groups, so the rights come back with them (T-75).
	warnings, err := transfer.Write(transfer.Tree{Shared: shared, Private: private, Sources: true, Backup: backup}, func(name string, data []byte) error {
		if parent := path.Dir(name); parent != "." {
			if err := root.MkdirAll(parent, 0o755); err != nil {
				return err
			}
		}
		files++
		return root.WriteFile(name, data, 0o644)
	})
	if err != nil {
		return err
	}
	for _, w := range warnings {
		fmt.Fprintln(stderr, "warning:", w)
	}
	fmt.Fprintf(stdout, "exported %d collections and the private notes of %d accounts as %d files to %s\n", len(shared), accounts(private), files, dir)
	return exportFiles(ctx, database, root, stdout, stderr)
}

// backupOf reads what only the backup of the command line carries (transfer.BackupOf). Whoever runs the command line
// runs the server, so it hands over every group with its members.
func backupOf(ctx context.Context, database *db.DB) (*transfer.Backup, error) {
	return transfer.BackupOf(ctx, database)
}

// importBackup brings a whole export of `underdoc export` back (T-75, docs/export.md#a-whole-backup): the groups and
// every collection for its owner and the private notes in one transaction, then the files below files/ where there are
// some. --owner gets what belongs to an account that is not here; private notes of such an account are left out.
func importBackup(ctx context.Context, owner, dir string, stdout, stderr io.Writer) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	_, statErr := root.Stat(transfer.FilesDir)
	hasFiles := statErr == nil
	if hasFiles {
		// Without the store the files cannot come, and half a backup is not taken: say so before anything changes.
		if config, err := readFilesConfig(); err != nil {
			return err
		} else if config.Dir == "" {
			return errors.New("the backup holds files/, but there is no content store: set UNDERDOC_STORE_DIR")
		}
	}
	database, err := openDatabase(ctx)
	if err != nil {
		return err
	}
	done, err := transfer.Restore(ctx, database, root.FS(), owner)
	database.Close()
	if err != nil {
		return err
	}
	for _, w := range done.Warnings {
		fmt.Fprintln(stderr, "warning:", w)
	}
	for _, old := range slices.Sorted(maps.Keys(done.Renamed)) {
		fmt.Fprintf(stderr, "new id: %s was taken or not valid, it is %s now\n", old, done.Renamed[old])
	}
	for _, skipped := range done.Skipped {
		fmt.Fprintf(stderr, "rights: %s\n", skipped)
	}
	fmt.Fprintf(stdout, "imported %d collections with %d objects, %d got a new id\n", len(done.Tops), done.Objects, len(done.Renamed))
	if !hasFiles {
		return nil
	}
	// The attachments of a page that got a new ID come to that page, whose texts name them there (T-177).
	return importFiles(ctx, owner, filepath.Join(dir, transfer.FilesDir), stdout, stderr, done.Renamed)
}

// exportFiles writes the view Files and the attachments of pages below files/, with their content from the store: a
// backup of the database and the store together (ADR-28). Without a store there is nothing to write.
func exportFiles(ctx context.Context, database *db.DB, root *os.Root, stdout, stderr io.Writer) error {
	config, err := readFilesConfig()
	if err != nil || config.Dir == "" {
		return err
	}
	s, err := store.Open(config.Dir)
	if err != nil {
		return err
	}
	t, _ := tenant.From(ctx)
	roots, attachments, err := database.AllFiles(ctx)
	if err != nil {
		return err
	}
	tools, err := database.AllTools(ctx)
	if err != nil {
		return err
	}
	if err := root.Mkdir(transfer.FilesDir, 0o755); err != nil {
		return err
	}
	dir, err := root.OpenRoot(transfer.FilesDir)
	if err != nil {
		return err
	}
	defer func() { _ = dir.Close() }()
	done, err := transfer.WriteFiles(dir, roots, attachments, tools, func(sha string) (io.ReadCloser, error) { return s.Open(t, sha) })
	if err != nil {
		return err
	}
	for _, w := range done.Warnings {
		fmt.Fprintln(stderr, "warning:", w)
	}
	fmt.Fprintf(stdout, "exported %d roots of the files with %d files and %d further versions and attachments to %s/\n", done.Roots, done.Files, done.Blobs, transfer.FilesDir)
	if done.Tools > 0 {
		fmt.Fprintf(stdout, "exported %d web tools with their versions to %s/%s\n", done.Tools, transfer.FilesDir, transfer.FilesManifest)
	}
	return nil
}

func hashOf(r io.Reader) (string, error) {
	h := sha256.New()
	if _, err := io.Copy(h, r); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// importFiles reads a files/ directory of an export back: the content into the store, checked against its hash, then the
// roots, files, versions and attachments into the database in one transaction (docs/files.md).
func importFiles(ctx context.Context, owner, dir string, stdout, stderr io.Writer, pages map[string]string) error {
	config, err := readFilesConfig()
	if err != nil {
		return err
	}
	if config.Dir == "" {
		return errors.New("no content store: set UNDERDOC_STORE_DIR")
	}
	s, err := store.Open(config.Dir)
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	in, err := transfer.ReadFiles(root)
	if err != nil {
		return err
	}
	database, err := openDatabase(ctx)
	if err != nil {
		return err
	}
	defer database.Close()
	t, _ := tenant.From(ctx)
	// Every copy of every content is checked against its hash, so a backup changed by hand is found, not half taken.
	for _, sha := range slices.Sorted(maps.Keys(in.Sources)) {
		for i, name := range in.Sources[sha] {
			f, err := root.Open(name)
			if err != nil {
				return err
			}
			var got string
			if i == 0 && !s.Has(t, sha) {
				got, _, err = s.Put(t, f, math.MaxInt64-1)
				if err == nil && got != sha {
					_ = s.Remove(t, got)
				}
			} else {
				got, err = hashOf(f)
			}
			_ = f.Close()
			if err != nil {
				return err
			}
			if got != sha {
				return fmt.Errorf("%s: the content does not match its hash %s", name, sha)
			}
		}
	}
	for i, a := range in.Attachments {
		if id, ok := pages[a.Page]; ok {
			in.Attachments[i].Page = id
		}
	}
	done, err := database.ImportFiles(ctx, owner, in.Roots, in.Attachments, func(sha string) bool { return s.Has(t, sha) })
	if err != nil {
		return err
	}
	for _, w := range done.Warnings {
		fmt.Fprintln(stderr, "warning:", w)
	}
	for _, old := range slices.Sorted(maps.Keys(done.Renamed)) {
		fmt.Fprintf(stderr, "new id: %s was taken or not valid, it is %s now\n", old, done.Renamed[old])
	}
	fmt.Fprintf(stdout, "imported %d roots with %d objects, %d versions and %d attachments, %d got a new id\n",
		done.Roots, done.Objects, done.Versions, done.Attachments, len(done.Renamed))
	// The web tools of the documents, into the collections and folders imported before (T-60).
	if len(in.Tools) > 0 {
		tools, err := database.ImportTools(ctx, owner, in.Tools, func(sha string) bool { return s.Has(t, sha) })
		if err != nil {
			return err
		}
		for _, w := range tools.Skipped {
			fmt.Fprintln(stderr, "warning:", w)
		}
		fmt.Fprintf(stdout, "imported %d web tools\n", tools.Tools)
	}
	return nil
}

func accounts(private []db.Owned) int {
	seen := map[string]bool{}
	for _, o := range private {
		seen[o.Login] = true
	}
	return len(seen)
}

// importTree reads dir into a new collection of the account with the login owner, in the tenant of ctx. It never
// changes what exists. With archived, or where the export says so, the new space is archived (T-34).
func importTree(ctx context.Context, owner, dir, title string, archived bool, stdout, stderr io.Writer) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	tree, warnings, err := transfer.Read(root.FS())
	if err != nil {
		return err
	}
	database, err := openDatabase(ctx)
	if err != nil {
		return err
	}
	defer database.Close()
	tree.Archived = tree.Archived || archived
	done, err := database.Import(ctx, owner, title, tree)
	if err != nil {
		return err
	}
	for _, w := range append(warnings, done.Warnings...) {
		fmt.Fprintln(stderr, "warning:", w)
	}
	for _, old := range slices.Sorted(maps.Keys(done.Renamed)) {
		fmt.Fprintf(stderr, "new id: %s was taken or not valid, it is %s now\n", old, done.Renamed[old])
	}
	// Entries of rights whose holder is not here (T-15): nobody here holds them, so nobody gets more, but whoever
	// imports should know.
	for _, skipped := range done.Skipped {
		fmt.Fprintf(stderr, "rights: %s\n", skipped)
	}
	state := ""
	if done.Top.Archived {
		state = ", archived"
	}
	fmt.Fprintf(stdout, "imported %d objects into %q (%s%s), %d got a new id\n", done.Objects, done.Top.Title, done.Top.ID, state, len(done.Renamed))
	return nil
}

// takeFlag takes --name <value> or --name=<value> from anywhere in the arguments and returns the rest. It reports false
// only for the flag without its value.
func takeFlag(args []string, name string) (value string, rest []string, ok bool) {
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--"+name || a == "-"+name:
			if i+1 >= len(args) {
				return "", nil, false
			}
			value = args[i+1]
			i++
		case strings.HasPrefix(a, "--"+name+"="), strings.HasPrefix(a, "-"+name+"="):
			_, value, _ = strings.Cut(a, "=")
		default:
			rest = append(rest, a)
		}
	}
	return value, rest, true
}

// tenantFlag takes --tenant <id> from the arguments, Main without it, and returns a context of that tenant.
func tenantFlag(ctx context.Context, args []string) (context.Context, []string, error) {
	id, rest, ok := takeFlag(args, "tenant")
	if !ok {
		return ctx, nil, errors.New("--tenant needs the ID of a tenant")
	}
	if id == "" {
		id = tenant.Main
	}
	if !tenant.Valid(id) {
		return ctx, nil, tenant.ErrID
	}
	return tenant.With(ctx, id), rest, nil
}

// importWiki reads a Git Markdown wiki in dir into new spaces of the account with the login owner (T-28): the spaces its
// manifest names, or dir as one space with the title, the name others link it by (ref) and archived as given. The spaces
// come in visible to their owner only. Every page the export would not write back the same, and every link and
// embedding that finds nothing, is named on stderr.
func importWiki(ctx context.Context, owner, dir, title, ref string, archived, dry bool, versions int, stdout, stderr io.Writer) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	_, statErr := root.Stat(transfer.WikiManifest)
	switch {
	case statErr == nil && (title != "" || ref != "" || archived):
		return fmt.Errorf("%s names the spaces, their titles and whether they are archived: give no title, --ref or --archived", transfer.WikiManifest)
	case statErr != nil && title == "":
		return fmt.Errorf("%s has no %s, so it is one space and needs a title", dir, transfer.WikiManifest)
	}
	database, err := openDatabase(ctx)
	if err != nil {
		return err
	}
	defer database.Close()
	// People of the wiki are bound by the lasting ID of the gate alone, as accounts made with `underdoc account add`.
	person := func(remoteID string) (string, string, bool) {
		a, err := database.AccountByRemoteID(ctx, remoteID)
		if err != nil {
			return "", "", false
		}
		return a.Login, a.ID, true
	}
	// The Git history of each repository comes along as the versions of its pages (T-109): read from its .git, with
	// no git installed.
	history := func(repo string) string { return filepath.Join(dir, filepath.FromSlash(repo)) }
	clock := newPhases()
	read, err := transfer.ReadWiki(root.FS(), transfer.WikiOptions{Title: title, Ref: ref, Archived: archived, Person: person, Git: history, Versions: versions})
	if err != nil {
		return err
	}
	if err := keepUnrouted(&read); err != nil {
		return err
	}
	clock.done("reading the wiki")
	// An import only makes new spaces: a second run on the same database would double them (T-189).
	if err := wikiNotHere(ctx, database, read.Refs); err != nil {
		if dry {
			return fmt.Errorf("the import would fail: %w", err)
		}
		return err
	}
	if dry {
		err := dryRunWiki(ctx, database, owner, read, stdout)
		if err == nil {
			clock.done("the dry run in the database")
			clock.print(stdout)
		}
		return err
	}
	if len(read.Blobs) > 0 {
		// The files of the stores go into the content store first, each checked against its hash.
		config, err := readFilesConfig()
		if err != nil {
			return err
		}
		if config.Dir == "" {
			return errors.New("the wiki has files in its stores: set UNDERDOC_STORE_DIR")
		}
		s, err := store.Open(config.Dir)
		if err != nil {
			return err
		}
		t, _ := tenant.From(ctx)
		for _, b := range read.Blobs {
			if s.Has(t, b.SHA256) {
				continue
			}
			f, err := root.Open(b.Path)
			if err != nil {
				return err
			}
			got, _, err := s.Put(t, f, math.MaxInt64-1)
			_ = f.Close()
			if err != nil {
				return err
			}
			if got != b.SHA256 {
				_ = s.Remove(t, got)
				return fmt.Errorf("%s changed while it was read", b.Path)
			}
		}
		read.Set.Have = func(sha string) bool { return s.Has(t, sha) }
		clock.done("the content store")
	}
	done, err := database.ImportAll(ctx, owner, read.Set)
	if err != nil {
		return err
	}
	clock.done("the database")
	for _, w := range append(slices.Clone(read.Warnings), done.Warnings...) {
		fmt.Fprintln(stderr, "warning:", w)
	}
	for _, skipped := range done.Skipped {
		fmt.Fprintf(stderr, "rights: %s\n", skipped)
	}
	// Administrators pass every rule of a wiki; here only a person makes someone one, never an import.
	for _, remoteID := range read.Admins {
		fmt.Fprintf(stderr, "administrator in the wiki, not here: underdoc admin grant %s\n", remoteID)
	}
	for _, top := range done.Tops {
		state := ""
		if top.Archived {
			state = ", archived"
		}
		if top.Private {
			state += ", private"
		}
		fmt.Fprintf(stdout, "imported the space %q (%s%s)\n", top.Title, top.ID, state)
	}
	if len(done.Accounts) > 0 {
		// Bound to their ids like `underdoc account add`: the first sign-in brings the login and the name of the gate.
		fmt.Fprintf(stdout, "made the accounts %s, bound to their ids until the first sign-in\n", strings.Join(done.Accounts, ", "))
	}
	fmt.Fprintf(stdout, "imported %d objects in %d spaces and %d groups, locked %d accounts; nothing is wider to read than in the wiki\n",
		done.Objects, len(done.Tops), len(read.Set.Groups), len(read.Locked))
	if done.Versions > 0 {
		fmt.Fprintf(stdout, "brought %d versions of the Git history; they belong to %s and name their authors, who get no right from them\n", done.Versions, owner)
	}
	if done.Addresses > 0 {
		fmt.Fprintf(stdout, "kept %d old addresses; each leads there whoever may read where it leads\n", done.Addresses)
	}
	clock.print(stdout)
	return nil
}

// dryRunWiki runs the import of a wiki with every check and changes nothing (T-22a): it says what the import would make,
// which links would break, which entries of rights it would leave out, and what else it would warn about. No file goes
// into the content store; a file of a store counts as there.
func dryRunWiki(ctx context.Context, database *db.DB, owner string, read transfer.WikiImport, stdout io.Writer) error {
	blobs := map[string]bool{}
	for _, b := range read.Blobs {
		blobs[b.SHA256] = true
	}
	read.Set.DryRun = true
	read.Set.Have = func(sha string) bool { return blobs[sha] }
	done, err := database.ImportAll(ctx, owner, read.Set)
	if err != nil {
		return fmt.Errorf("the import would fail: %w", err)
	}
	fmt.Fprintln(stdout, "dry run, nothing changed")
	for _, top := range done.Tops {
		state := ""
		if top.Archived {
			state = " (archived)"
		}
		if top.Private {
			state += " (private)"
		}
		fmt.Fprintf(stdout, "would import the space %q%s\n", top.Title, state)
	}
	links, other := read.Broken, slices.DeleteFunc(slices.Clone(read.Warnings), func(w string) bool { return slices.Contains(read.Broken, w) })
	section := func(title string, lines []string) {
		if len(lines) == 0 {
			return
		}
		fmt.Fprintf(stdout, "%s (%d):\n", title, len(lines))
		for _, l := range lines {
			fmt.Fprintln(stdout, "  "+l)
		}
	}
	section("accounts it would make, bound to their ids until the first sign-in", done.Accounts)
	section("links that would break", links)
	section("entries of rights it would leave out", done.Skipped)
	section("other warnings", append(other, done.Warnings...))
	for _, remoteID := range read.Admins {
		fmt.Fprintf(stdout, "administrator in the wiki, not here: underdoc admin grant %s\n", remoteID)
	}
	fmt.Fprintf(stdout, "would import %d objects in %d spaces, %d groups and %d files, lock %d accounts, break %d links\n",
		done.Objects, len(done.Tops), len(read.Set.Groups), len(blobs), len(read.Locked), len(links))
	if done.Versions > 0 {
		fmt.Fprintf(stdout, "would bring %d versions of the Git history\n", done.Versions)
	}
	if done.Addresses > 0 {
		fmt.Fprintf(stdout, "would keep %d old addresses\n", done.Addresses)
	}
	return nil
}

// exportWiki writes the spaces that came from a Git Markdown wiki back as that wiki into dir, which must not exist yet or
// be empty (T-28), with their rights in the form the import reads (T-58). Whoever runs it runs the server and reads every
// space; a private space goes only where it came from a wiki, other private notes never.
func exportWiki(ctx context.Context, dir string, stdout, stderr io.Writer) error {
	return exportWikiAs(ctx, dir, "", stdout, stderr)
}

// exportWikiAs is exportWiki for the account with the login as, where given (T-123): only what it may read goes out,
// with the versions of the pages as Git commits as far as it may see them (transfer.RestrictWiki).
func exportWikiAs(ctx context.Context, dir, as string, stdout, stderr io.Writer) error {
	entries, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if len(entries) > 0 {
		return fmt.Errorf("%s is not empty, export writes only into a new or empty directory", dir)
	}
	database, err := openDatabase(ctx)
	if err != nil {
		return err
	}
	defer database.Close()
	shared, private, err := database.Everything(ctx)
	if err != nil {
		return err
	}
	// A private space that came from the wiki goes back into it; other private notes never leave.
	spaces := shared
	for _, p := range private {
		if len(p.Node.Source) > 0 {
			spaces = append(spaces, p.Node)
		}
	}
	// The stores of the spaces: their roots of the files and the content store. Whoever runs the server gets the files in
	// the trash too, which go back to the archive of their store (B-23); an export for a person never: may read is no
	// check of the trash, and the trash is not theirs.
	allFiles := database.AllFilesWithTrash
	if as != "" {
		allFiles = database.AllFiles
	}
	roots, _, err := allFiles(ctx)
	if err != nil {
		return err
	}
	links, err := database.AllSpaceFiles(ctx)
	if err != nil {
		return err
	}
	// The rights go out with them, in the form the import reads; whoever runs the server manages every one.
	rights, err := database.RightsOut(ctx)
	if err != nil {
		return err
	}
	stores := transfer.WikiStore{Roots: map[string]*db.FileNode{}, Rights: &rights}
	// The web tools of the spaces go into their stores (T-60).
	if stores.Tools, err = database.AllTools(ctx); err != nil {
		return err
	}
	for _, r := range roots {
		for space, root := range links {
			if root == r.ID {
				stores.Roots[space] = r
			}
		}
	}
	if config, err := readFilesConfig(); err != nil {
		return err
	} else if config.Dir != "" {
		s, err := store.Open(config.Dir)
		if err != nil {
			return err
		}
		t, _ := tenant.From(ctx)
		stores.Open = func(sha string) (io.ReadCloser, error) { return s.Open(t, sha) }
	}
	if as != "" {
		account, err := database.AccountOfLogin(ctx, as)
		if err != nil {
			return err
		}
		var warnings []string
		admin := stores.Rights != nil && slices.ContainsFunc(stores.Rights.Accounts, func(a db.Account) bool { return a.ID == account && a.Admin })
		spaces, warnings, err = transfer.RestrictWiki(spaces, &stores, transfer.WikiReader{
			Admin: admin,
			May:   func(id, action string) (bool, error) { return database.May(ctx, id, account, action) },
			Since: func(id string) (time.Time, error) { return database.Horizon(ctx, id, account) },
		})
		if err != nil {
			return err
		}
		for _, w := range warnings {
			fmt.Fprintln(stderr, "warning:", w)
		}
		stores.History = func(page string) (db.PageHistory, error) { return database.PageHistoryOut(ctx, page, account) }
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	done, err := transfer.WriteWiki(spaces, stores, func(name string, data []byte) error {
		if parent := path.Dir(name); parent != "." {
			if err := root.MkdirAll(parent, 0o755); err != nil {
				return err
			}
		}
		return root.WriteFile(name, data, 0o644)
	})
	if err != nil {
		return err
	}
	for _, w := range done.Warnings {
		fmt.Fprintln(stderr, "warning:", w)
	}
	for _, left := range done.Left {
		fmt.Fprintf(stderr, "left out: the space %q did not come from a wiki\n", left)
	}
	fmt.Fprintf(stdout, "exported %d spaces of a wiki with %d pages and %d other files to %s\n", done.Spaces, done.Pages, done.Files, dir)
	if done.Rights {
		fmt.Fprintf(stdout, "wrote their rights to %s; what the file cannot say is named above\n", transfer.WikiRights)
	}
	return nil
}

// ownerFlag takes --owner <login> or --owner=<login> from anywhere in the arguments and returns the rest.
func ownerFlag(args []string) (owner string, rest []string, ok bool) {
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--owner" || a == "-owner":
			if i+1 >= len(args) {
				return "", nil, false
			}
			owner = args[i+1]
			i++
		case strings.HasPrefix(a, "--owner="), strings.HasPrefix(a, "-owner="):
			_, owner, _ = strings.Cut(a, "=")
		case strings.HasPrefix(a, "-") && len(a) > 1:
			return "", nil, false
		default:
			rest = append(rest, a)
		}
	}
	return owner, rest, owner != ""
}
