// SPDX-License-Identifier: MIT

package main

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/transfer"
)

// phases times the steps of an import or a comparison, so a move can be rehearsed with the time it takes (T-190).
type phases struct {
	start, last time.Time
	names       []string
	took        []time.Duration
}

func newPhases() *phases {
	now := time.Now()
	return &phases{start: now, last: now}
}

// done ends a step.
func (p *phases) done(name string) {
	now := time.Now()
	p.names, p.took = append(p.names, name), append(p.took, now.Sub(p.last))
	p.last = now
}

// print writes the time of the whole and of each step, rounded to milliseconds.
func (p *phases) print(w io.Writer) {
	parts := make([]string, len(p.names))
	for i, name := range p.names {
		parts[i] = fmt.Sprintf("%s %s", name, p.took[i].Round(time.Millisecond))
	}
	fmt.Fprintf(w, "took %s: %s\n", time.Since(p.start).Round(time.Millisecond), strings.Join(parts, ", "))
}

// wikiNotHere refuses an import of a wiki whose spaces are here already, by the name others link them by (T-189): an
// import makes new spaces and never changes what is there, so a second run would make each space twice.
func wikiNotHere(ctx context.Context, database *db.DB, refs []string) error {
	if len(refs) == 0 {
		return nil
	}
	sources, err := database.TopSources(ctx)
	if err != nil {
		return err
	}
	here := transfer.WikiHere(sources)
	var found []string
	for _, ref := range refs {
		if id, ok := here[ref]; ok {
			found = append(found, fmt.Sprintf("%q (%s)", ref, id))
		}
	}
	if len(found) == 0 {
		return nil
	}
	return fmt.Errorf("the spaces %s of this wiki are here already: an import only makes new spaces, so it would make them twice; "+
		"import into a fresh database, or put them into the trash first", strings.Join(found, ", "))
}

// compareWiki compares a wiki in dir with what this instance holds of it (T-190, docs/export.md#compare-an-import-with-its-source):
// it exports the spaces of a wiki into a directory of its own below the directory for temporary files, compares that with dir
// file by file and the rights person by person, names every difference and the time each step took. Differences make it
// fail, so a rehearsal of the move can stop on them.
func compareWiki(ctx context.Context, dir, title, ref string, archived bool, stdout, stderr io.Writer) error {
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
	clock := newPhases()
	tmp, err := os.MkdirTemp("", "underdoc-compare-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	here := filepath.Join(tmp, "here")
	var warnings bytes.Buffer
	if err := exportWiki(ctx, here, io.Discard, &warnings); err != nil {
		return fmt.Errorf("the export of this instance: %w", err)
	}
	clock.done("the export of this instance")
	// What the export names is what the files cannot carry as the instance holds it, such as a right on a private or
	// archived space beyond its owner: a difference too. A space that came from no wiki is only named.
	var named []string
	for line := range strings.Lines(warnings.String()) {
		line = strings.TrimRight(line, "\n")
		if w, ok := strings.CutPrefix(line, "warning: "); ok {
			named = append(named, "the export names: "+w)
			continue
		}
		fmt.Fprintln(stderr, "export:", line)
	}
	hereRoot, err := os.OpenRoot(here)
	if err != nil {
		return err
	}
	defer func() { _ = hereRoot.Close() }()
	cmp, err := transfer.CompareWiki(root.FS(), hereRoot.FS(), transfer.WikiOptions{Title: title, Ref: ref, Archived: archived})
	if err != nil {
		return err
	}
	cmp.Differences = append(named, cmp.Differences...)
	clock.done("reading and comparing")
	out := bufio.NewWriter(stdout)
	fmt.Fprintf(out, "compared the wiki in %s with this instance\n", dir)
	for _, s := range cmp.Spaces {
		var counts []string
		for _, kind := range transfer.CompareKinds {
			src, got := s.Source[kind], s.Here[kind]
			switch {
			case src == 0 && got == 0:
			case src == got:
				counts = append(counts, fmt.Sprintf("%s %d", kind, src))
			default:
				counts = append(counts, fmt.Sprintf("%s %d in the source, %d here", kind, src, got))
			}
		}
		name := s.Dir
		if s.Ref != "" && s.Ref != s.Dir {
			name += " (" + s.Ref + ")"
		}
		if len(counts) == 0 {
			counts = []string{"no files"}
		}
		fmt.Fprintf(out, "space %s: %s\n", name, strings.Join(counts, ", "))
	}
	if cmp.Persons > 0 {
		fmt.Fprintf(out, "rights: %d persons on %d places, %d checks\n", cmp.Persons, cmp.Places, cmp.Checks)
	}
	if len(cmp.Differences) == 0 {
		fmt.Fprintln(out, "no differences")
	} else {
		fmt.Fprintf(out, "differences (%d):\n", len(cmp.Differences))
		for _, d := range cmp.Differences {
			fmt.Fprintln(out, "  "+d)
		}
	}
	clock.print(out)
	if err := out.Flush(); err != nil {
		return err
	}
	if n := len(cmp.Differences); n > 0 {
		return fmt.Errorf("the instance differs from the wiki in %d places", n)
	}
	return nil
}
