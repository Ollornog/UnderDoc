// SPDX-License-Identifier: MIT

package transfer

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/go-git/go-billy/v5"
	"github.com/go-git/go-billy/v5/memfs"
	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/cache"
	"github.com/go-git/go-git/v5/plumbing/filemode"
	"github.com/go-git/go-git/v5/plumbing/format/index"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/go-git/go-git/v5/storage/filesystem"

	"github.com/Ollornog/UnderDoc/internal/db"
)

// The versions of the pages go out as the Git history of the repository of their space (T-123), so that an import of
// the export brings the same versions. A commit is one moment and one author: what that author changed in the pages of
// the space then. The addresses of the authors are all the same made-up one, so no account's address ever leaves, and
// the import shows each author by the name of the commit.

const (
	// historyMail is the address of every author of a commit of the export.
	historyMail = "history@underdoc.invalid"
	// historyNobody writes what is not a change of a person: the text from before the history, and the last commit.
	historyNobody = "UnderDoc export"
)

// pageState is a page at a moment of its history.
type pageState struct {
	at     time.Time
	author string
	blocks []db.Block
}

// pageStates gives the states of a page from the versions its history holds, oldest first. today are the blocks of the
// page now. A block with no version in the history has had its text since before it, so it stands there from the
// start; one whose versions begin later stands there only from then on, its older text stays out. A version that looks
// like a password typed as text, and is not the text of today, leaves its block out (ADR-7).
func pageStates(today []db.Block, h db.PageHistory) (states []pageState, secrets, agents int) {
	current := map[string]db.Block{}
	order := map[string]int{}
	for i, b := range today {
		current[b.ID], order[b.ID] = b, i
	}
	seen := map[string]bool{}
	for _, v := range h.Versions {
		seen[v.Block] = true
		if _, ok := order[v.Block]; !ok {
			order[v.Block] = len(order)
		}
	}
	present := map[string]string{}
	for _, b := range today {
		if !seen[b.ID] {
			present[b.ID] = b.Body
		}
	}
	snapshot := func(at time.Time, author string) {
		ids := slices.SortedFunc(maps.Keys(present), func(a, b string) int { return cmp.Compare(order[a], order[b]) })
		blocks := make([]db.Block, 0, len(ids))
		for _, id := range ids {
			b := current[id]
			b.ID, b.Body = id, present[id]
			blocks = append(blocks, b)
		}
		states = append(states, pageState{at: at, author: author, blocks: blocks})
	}
	if len(h.Versions) > 0 && len(present) > 0 {
		at := h.Since
		if at.IsZero() {
			at = h.Versions[0].At
		}
		snapshot(at.Truncate(time.Second), historyNobody)
	}
	for i, v := range h.Versions {
		if v.Agent {
			agents++
		}
		switch {
		case v.Body == nil:
			delete(present, v.Block)
		case looksLikePassword(*v.Body) && *v.Body != current[v.Block].Body:
			secrets++
			delete(present, v.Block)
		default:
			present[v.Block] = *v.Body
		}
		at := v.At.Truncate(time.Second)
		if i+1 < len(h.Versions) && h.Versions[i+1].At.Truncate(time.Second).Equal(at) && h.Versions[i+1].Author == v.Author {
			continue
		}
		snapshot(at, v.Author)
	}
	return states, secrets, agents
}

// pageChange is what a commit does to one file.
type pageChange struct {
	at      time.Time
	author  string
	path    string
	content []byte
}

// writeHistory writes the repository of one space, its .git, through put: the changes as commits in their order, and a
// last commit where the files as they go out differ from the last state of the history.
func writeHistory(root string, changes []pageChange, files map[string][]byte, now time.Time, put Put) error {
	slices.SortStableFunc(changes, func(a, b pageChange) int { return a.at.Compare(b.at) })
	// The .git lies below the working tree, as in any checkout: apart from it, go-git would write core.worktree into
	// the config, and git would look for the files elsewhere.
	worktree := memfs.New()
	dot, err := worktree.Chroot(".git")
	if err != nil {
		return err
	}
	storage := filesystem.NewStorage(dot, cache.NewObjectLRUDefault())
	repo, err := git.Init(storage, worktree)
	if err != nil {
		return err
	}
	// go-git writes no config where there is nothing to say; git itself takes one for granted.
	cfg, err := repo.Config()
	if err != nil {
		return err
	}
	if err := repo.SetConfig(cfg); err != nil {
		return err
	}
	blobs := map[string]plumbing.Hash{}
	blob := func(content []byte) (plumbing.Hash, error) {
		o := storage.NewEncodedObject()
		o.SetType(plumbing.BlobObject)
		w, err := o.Writer()
		if err != nil {
			return plumbing.ZeroHash, err
		}
		if _, err := w.Write(content); err != nil {
			return plumbing.ZeroHash, err
		}
		if err := w.Close(); err != nil {
			return plumbing.ZeroHash, err
		}
		return storage.SetEncodedObject(o)
	}
	var parent plumbing.Hash
	var tree plumbing.Hash
	commit := func(at time.Time, author string) error {
		built, err := writeTree(storage.NewEncodedObject, storage.SetEncodedObject, blobs)
		if err != nil {
			return err
		}
		if built == tree && !parent.IsZero() {
			return nil
		}
		tree = built
		who := object.Signature{Name: commitName(author), Email: historyMail, When: at.UTC()}
		c := &object.Commit{Author: who, Committer: who, Message: "Change\n", TreeHash: built}
		if !parent.IsZero() {
			c.ParentHashes = []plumbing.Hash{parent}
		}
		o := storage.NewEncodedObject()
		if err := c.Encode(o); err != nil {
			return err
		}
		parent, err = storage.SetEncodedObject(o)
		return err
	}
	for i, c := range changes {
		if blobs[c.path], err = blob(c.content); err != nil {
			return err
		}
		if i+1 < len(changes) && changes[i+1].at.Equal(c.at) && changes[i+1].author == c.author {
			continue
		}
		if err := commit(c.at, c.author); err != nil {
			return err
		}
	}
	for name, content := range files {
		if blobs[name], err = blob(content); err != nil {
			return err
		}
	}
	if err := commit(now, historyNobody); err != nil {
		return err
	}
	const main = plumbing.ReferenceName("refs/heads/main")
	if err := repo.Storer.SetReference(plumbing.NewHashReference(main, parent)); err != nil {
		return err
	}
	if err := repo.Storer.SetReference(plumbing.NewSymbolicReference(plumbing.HEAD, main)); err != nil {
		return err
	}
	// The index of the files as they lie there, so a checkout shows nothing changed.
	idx := &index.Index{Version: 2}
	for _, name := range slices.Sorted(maps.Keys(blobs)) {
		idx.Entries = append(idx.Entries, &index.Entry{Name: name, Hash: blobs[name], Mode: filemode.Regular})
	}
	if err := storage.SetIndex(idx); err != nil {
		return err
	}
	return copyOut(dot, ".", path.Join(root, ".git"), put)
}

var mailAddress = regexp.MustCompile(`[^\s<>()\[\],;:"']*@[^\s<>()\[\],;:"']*`)

// noAddress takes anything that reads as a mail address out of a name: a gate may give an address as the name or the
// login of a person, and none leaves with an export with history.
func noAddress(name string) string {
	return strings.Join(strings.Fields(mailAddress.ReplaceAllString(name, " ")), " ")
}

// commitName is a name a commit takes: one line, without an address or the marks around one.
func commitName(name string) string {
	name = strings.TrimSpace(strings.Map(func(r rune) rune {
		if r == '<' || r == '>' || r < ' ' {
			return ' '
		}
		return r
	}, noAddress(name)))
	return cmp.Or(name, "unknown")
}

// writeTree stores the trees of the files by their paths and returns the hash of the top one.
func writeTree(newObject func() plumbing.EncodedObject, set func(plumbing.EncodedObject) (plumbing.Hash, error), files map[string]plumbing.Hash) (plumbing.Hash, error) {
	dirs := map[string]map[string]plumbing.Hash{}
	var entries []object.TreeEntry
	for name, hash := range files {
		dir, rest, nested := strings.Cut(name, "/")
		if !nested {
			entries = append(entries, object.TreeEntry{Name: name, Mode: filemode.Regular, Hash: hash})
			continue
		}
		if dirs[dir] == nil {
			dirs[dir] = map[string]plumbing.Hash{}
		}
		dirs[dir][rest] = hash
	}
	for dir, below := range dirs {
		hash, err := writeTree(newObject, set, below)
		if err != nil {
			return plumbing.ZeroHash, err
		}
		entries = append(entries, object.TreeEntry{Name: dir, Mode: filemode.Dir, Hash: hash})
	}
	// Git orders the entries of a tree by their names, a directory as if its name ended in a slash.
	key := func(e object.TreeEntry) string {
		if e.Mode == filemode.Dir {
			return e.Name + "/"
		}
		return e.Name
	}
	slices.SortFunc(entries, func(a, b object.TreeEntry) int { return strings.Compare(key(a), key(b)) })
	o := newObject()
	if err := (&object.Tree{Entries: entries}).Encode(o); err != nil {
		return plumbing.ZeroHash, err
	}
	return set(o)
}

// copyOut hands every file below dir of fs to put, below to.
func copyOut(fs billy.Filesystem, dir, to string, put Put) error {
	infos, err := fs.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, info := range infos {
		name := path.Join(dir, info.Name())
		if info.IsDir() {
			if err := copyOut(fs, name, path.Join(to, info.Name()), put); err != nil {
				return err
			}
			continue
		}
		f, err := fs.Open(name)
		if err != nil {
			return err
		}
		var b bytes.Buffer
		_, err = io.Copy(&b, f)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return err
		}
		if err := put(path.Join(to, info.Name()), b.Bytes()); err != nil {
			return err
		}
	}
	return nil
}

// WikiReader is the person an export with history goes to (T-123): what they may do on an object, from when on they
// see the versions of it, and whether they administer the tenant.
type WikiReader struct {
	May   func(id, action string) (bool, error)
	Since func(id string) (time.Time, error)
	Admin bool
}

// RestrictWiki cuts what goes out to what the reader may read, spaces, folders, pages, files and web tools, and the
// earlier versions of files and tools to those the reader may see: none for whoever may not change the object, none
// from before their horizon. What the import kept of a space beside its content (files that are no pages, front matter,
// records of files and tools, former names) goes out only where the reader manages the space and nothing of it is left
// out, since UnderDoc shows none of it to anybody else; the file of rights needs that of every space and an
// administrator besides. No mail address goes out: the map of authors stays home, names and the codes made of logins
// lose what reads as one. It returns what is left and what it has to say.
func RestrictWiki(spaces []*db.Node, store *WikiStore, r WikiReader) ([]*db.Node, []string, error) {
	var warnings []string
	left := 0
	var count func(n *db.Node)
	count = func(n *db.Node) {
		left++
		for _, k := range n.Kids {
			count(k)
		}
	}
	var pages func(nodes []*db.Node) ([]*db.Node, error)
	pages = func(nodes []*db.Node) ([]*db.Node, error) {
		var out []*db.Node
		for _, n := range nodes {
			may, err := r.May(n.ID, db.ActRead)
			if err != nil {
				return nil, err
			}
			if !may {
				count(n)
				continue
			}
			kept := *n
			if kept.Kids, err = pages(n.Kids); err != nil {
				return nil, err
			}
			out = append(out, &kept)
		}
		return out, nil
	}
	// since is the horizon of the versions of an object, and whether the reader gets any earlier one at all.
	since := func(id string) (time.Time, bool, error) {
		may, err := r.May(id, db.ActWrite)
		if err != nil || !may {
			return time.Time{}, false, err
		}
		at, err := r.Since(id)
		return at, err == nil, err
	}
	var files func(n *db.FileNode) (*db.FileNode, error)
	files = func(n *db.FileNode) (*db.FileNode, error) {
		may, err := r.May(n.ID, db.ActRead)
		if err != nil || !may {
			left++
			return nil, err
		}
		out := *n
		out.Kids = nil
		if len(n.Versions) > 0 {
			from, earlier, err := since(n.ID)
			if err != nil {
				return nil, err
			}
			out.Versions = nil
			for i, v := range n.Versions {
				if i == len(n.Versions)-1 || earlier && !v.At.Before(from) {
					out.Versions = append(out.Versions, v)
				}
			}
		}
		for _, k := range n.Kids {
			child, err := files(k)
			if err != nil {
				return nil, err
			}
			if child != nil {
				out.Kids = append(out.Kids, child)
			}
		}
		return &out, nil
	}
	roots := map[string]*db.FileNode{}
	tools := map[string][]db.ToolRecord{}
	var kept []*db.Node
	whole := true
	for _, space := range spaces {
		var src wikiSource
		if len(space.Source) > 0 {
			if err := json.Unmarshal(space.Source, &src); err != nil {
				return nil, nil, fmt.Errorf("%s: the record of its source is not readable: %w", space.Title, err)
			}
		}
		// A space that came from no wiki does not go out: it neither counts as left out nor narrows the others.
		before := left
		read, err := pages([]*db.Node{space})
		if err != nil {
			return nil, nil, err
		}
		if len(read) == 0 {
			if src.Area == nil {
				left = before
			} else {
				whole = false
			}
			continue
		}
		s := read[0]
		kept = append(kept, s)
		if src.Area == nil {
			left = before
			continue
		}
		manages, err := r.May(s.ID, db.ActManage)
		if err != nil {
			return nil, nil, err
		}
		if root := store.Roots[s.ID]; root != nil {
			if root, err = files(root); err != nil {
				return nil, nil, err
			}
			if root != nil {
				roots[s.ID] = root
			}
		}
		from, earlier, err := since(s.ID)
		if err != nil {
			return nil, nil, err
		}
		for _, t := range store.Tools[s.ID] {
			var versions []db.ToolVersionRecord
			for i, v := range t.Versions {
				if i == len(t.Versions)-1 || earlier && !v.At.Before(from) {
					versions = append(versions, v)
				}
			}
			t.Versions = versions
			tools[s.ID] = append(tools[s.ID], t)
		}
		spaceWhole := manages && left == before
		if !spaceWhole {
			whole = false
			forgetRecords(roots[s.ID], tools[s.ID])
			warnings = append(warnings, s.Title+": what the import kept beside the pages is left out, the person does not manage all of the space")
		}
		if err := cutSources(s, spaceWhole, true); err != nil {
			return nil, nil, err
		}
	}
	store.Roots, store.Tools = roots, tools
	if left > 0 {
		warnings = append(warnings, fmt.Sprintf("%d objects are left out, the person may not read them", left))
	}
	if store.Rights != nil && !(whole && r.Admin) {
		store.Rights = nil
		warnings = append(warnings, "the file of rights is left out: it goes only to an administrator who manages everything")
	}
	// The entries of rights name accounts by their logins, so those stay as they are here; what is written loses the
	// addresses (WikiStore.noAddresses).
	store.noAddresses = true
	return kept, warnings, nil
}

// forgetRecords drops the records of the files and web tools of a space, so they go out as what UnderDoc made itself.
func forgetRecords(root *db.FileNode, tools []db.ToolRecord) {
	var files func(n *db.FileNode)
	files = func(n *db.FileNode) {
		n.Source = nil
		for _, k := range n.Kids {
			files(k)
		}
	}
	if root != nil {
		files(root)
	}
	for i := range tools {
		tools[i].Source = nil
		for j := range tools[i].Versions {
			tools[i].Versions[j].Source = nil
		}
	}
}

// cutSources takes out of the records of where a space and what is in it came from what an export with history must not
// hold: the addresses of authors always, and where the space is not whole everything but what names the space itself,
// so its pages go out as what UnderDoc made itself. The nodes are copies of RestrictWiki.
func cutSources(n *db.Node, whole, space bool) error {
	switch {
	case space:
		var src wikiSource
		if err := json.Unmarshal(n.Source, &src); err != nil {
			return fmt.Errorf("%s: the record of its source is not readable: %w", n.Title, err)
		}
		if src.Area.Rights != nil {
			src.Area.Rights.Authors = nil
		}
		if !whole {
			a := *src.Area
			a.Files, a.Rights = nil, nil
			src = wikiSource{Area: &a}
		}
		data, err := json.Marshal(src)
		if err != nil {
			return err
		}
		n.Source = data
	case !whole:
		n.Source = nil
	}
	for _, k := range n.Kids {
		if err := cutSources(k, whole, false); err != nil {
			return err
		}
	}
	return nil
}
