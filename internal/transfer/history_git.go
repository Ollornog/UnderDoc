// SPDX-License-Identifier: MIT

package transfer

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/go-git/go-billy/v5/osfs"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/cache"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/go-git/go-git/v5/plumbing/storer"
	"github.com/go-git/go-git/v5/storage/filesystem"
)

// gitVersion is a state of a file in a commit: its content by hash, who wrote the commit and when.
type gitVersion struct {
	hash   plumbing.Hash
	author string
	// mail is the address of the author, for the map of authors (T-109); it is never kept.
	mail string
	at   time.Time
}

// gitHistory is the history of the pages of one repository: for each page by its path today its states, newest first,
// at most limit (none where it is 0 or less), and how many older ones were left out.
type gitHistory struct {
	limit    int
	store    *filesystem.Storage
	versions map[string][]gitVersion
	dropped  map[string]int
	warnings []string
}

// readGitHistory walks the history of the repository in dir, from its HEAD along the first parents, for the files
// pages lie in today. It reads the repository itself, with no git installed: only `.git` in dir, never one above it. A
// page follows its renames as git detects them (at least half of the text kept, as git's default), and else a move of
// .umzuege (movedFrom: the older paths a path came from), but never across a border of the rules of paths (sameRules
// tells whether two paths lie under the same one, review of T-109): a page that came from under other rules, `only`
// above all, would show its readers what lay there, so its history begins where it moved, and the warnings say so. A
// repository without `.git` has no history, and nil comes back. What cannot be read ends the history there, named, and never the import: a commit whose parent is missing (a
// shallow clone), a repository or a commit that is broken. A page keeps its newest limit states, all of them where limit
// is 0 or less.
func readGitHistory(ctx context.Context, dir string, limit int, pages []string, movedFrom func(string) []string, sameRules func(a, b string) bool) (*gitHistory, error) {
	gitDir := filepath.Join(dir, ".git")
	// A directory of its own, no link elsewhere and nothing read outside it.
	if info, err := os.Lstat(gitDir); err != nil || !info.IsDir() {
		return nil, nil
	}
	h := &gitHistory{limit: limit, store: filesystem.NewStorage(osfs.New(gitDir, osfs.WithBoundOS()), cache.NewObjectLRUDefault()),
		versions: map[string][]gitVersion{}, dropped: map[string]int{}}
	ends := func(format string, args ...any) { h.warnings = append(h.warnings, fmt.Sprintf(format, args...)) }
	ref, err := storer.ResolveReference(h.store, plumbing.HEAD)
	if errors.Is(err, plumbing.ErrReferenceNotFound) {
		// A repository without any commit.
		return h, nil
	} else if err != nil {
		ends("no history: the head of the repository cannot be read: %v", err)
		return h, nil
	}
	commit, err := object.GetCommit(h.store, ref.Hash())
	if err != nil {
		ends("no history: the head of the repository cannot be read: %v", err)
		return h, nil
	}
	// track is the path each page today had in the commit at hand.
	track := map[string]string{}
	for _, p := range pages {
		track[p] = p
	}
	for commit != nil && len(track) > 0 {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		tree, err := commit.Tree()
		if err != nil {
			ends("the history ends at commit %s, it cannot be read: %v", commit.Hash, err)
			break
		}
		var parent *object.Commit
		var before *object.Tree
		if commit.NumParents() > 0 {
			if parent, err = commit.Parent(0); err != nil {
				h.warnings = append(h.warnings, fmt.Sprintf("the history ends at commit %s, its parent is not in the repository (a shallow clone?)", commit.Hash))
				parent = nil
			} else if before, err = parent.Tree(); err != nil {
				ends("the history ends at commit %s, its parent cannot be read: %v", commit.Hash, err)
				parent = nil
			}
		}
		changes, err := object.DiffTreeWithOptions(ctx, before, tree, renames)
		if errors.Is(err, object.ErrCanceled) {
			return nil, ctx.Err()
		} else if err != nil {
			ends("the history ends at commit %s, it cannot be read: %v", commit.Hash, err)
			break
		}
		older := make(map[string]string, len(track))
		for at, today := range track {
			older[at] = today
		}
		// Which page came from where: first every path changed in the commit leaves, then the older paths come.
		came := map[string]string{}
		for _, c := range changes {
			to := c.To.Name
			today, ok := track[to]
			if to == "" || !ok || !c.To.TreeEntry.Mode.IsFile() {
				continue
			}
			h.add(today, gitVersion{hash: c.To.TreeEntry.Hash, author: commit.Author.Name, mail: commit.Author.Email, at: commit.Committer.When})
			delete(older, to)
			from := c.From.Name
			if from == "" {
				// Made in this commit, unless .umzuege says from where it moved.
				if moved := movedFrom(to); len(moved) == 1 {
					from = moved[0]
				}
			}
			switch {
			case from == "":
			case !sameRules(from, to):
				ends("%s: its history before commit %s was left out, it lay at %s under other rules of paths", today, commit.Hash, from)
			default:
				came[from] = today
			}
		}
		for at, today := range came {
			if _, taken := older[at]; !taken {
				older[at] = today
			}
		}
		track, commit = older, parent
	}
	return h, nil
}

// renames finds a rename as git does by default: a file deleted and one added that keep at least half of their text,
// compared for at most 1000 files of a commit. Below that a delete and an add are two pages, so the history of a page
// never goes to an unrelated one.
var renames = &object.DiffTreeOptions{DetectRenames: true, RenameScore: 50, RenameLimit: 1000}

// add keeps a state of a page, while it has fewer than the limit, if there is one.
func (h *gitHistory) add(page string, v gitVersion) {
	if h.limit <= 0 || len(h.versions[page]) < h.limit {
		h.versions[page] = append(h.versions[page], v)
	} else {
		h.dropped[page]++
	}
}

// content reads a state of a file, up to MaxPageBytes and one byte more.
func (h *gitHistory) content(v gitVersion) ([]byte, error) {
	blob, err := object.GetBlob(h.store, v.hash)
	if err != nil {
		return nil, err
	}
	r, err := blob.Reader()
	if err != nil {
		return nil, err
	}
	defer func() { _ = r.Close() }()
	return io.ReadAll(io.LimitReader(r, MaxPageBytes+1))
}
