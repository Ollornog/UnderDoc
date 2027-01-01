// SPDX-License-Identifier: MIT

package web

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/module"
	"github.com/Ollornog/UnderDoc/internal/transfer"
)

// The tools that write (ADR-34): a page or a section against the version it was read at, a passage, a dry run of
// either, the title, tags and kind, a new page, moving and the trash. Every answer carries the check of the page
// (errors block, warnings come with their fix) and the diff of what changed; every write is logged (ADR-11) and its
// versions are an agent's (ADR-33), so changes of human documentation carry the hint "written by AI, not checked".

// mcpMaxDiff is how many lines of diff an answer shows at most.
const mcpMaxDiff = 80

type writeIn struct {
	Page     string   `json:"page" jsonschema:"the page, or underdoc:<id>#b3 to write only the section that block opens (or the block)"`
	Base     *int64   `json:"base" jsonschema:"the version you read; the write fails if the page changed since"`
	Markdown string   `json:"markdown" jsonschema:"the new Markdown, with the block markers you read; a block without a marker is new, a block left out is deleted"`
	DryRun   bool     `json:"dry_run,omitempty" jsonschema:"check and show the diff without saving"`
	Plain    flexList `json:"plain,omitempty" jsonschema:"values that look like passwords typed as text and are none, as the check named them; saved as typed"`
}

// write writes a page or one section of it against its version.
func (t *mcpTools) write(_ context.Context, _ *mcp.CallToolRequest, in writeIn) (*mcp.CallToolResult, any, error) {
	a, failed := t.pageRef(in.Page)
	if failed != nil {
		return failed, nil, nil
	}
	if in.Base == nil {
		return refusal("base: give the version you read (read names it); a write without it could overwrite another's."), nil, nil
	}
	if a.Sub == db.Section {
		a.Sub = ""
	}
	if a.Sub != "" {
		return refusal("page: write a part with replace, or its block, " + uri(db.Address{Object: a.Object, Block: a.Block}) + "."), nil, nil
	}
	front, blocks := transfer.ParseBlocks([]byte(unescapeMeta(in.Markdown)))
	note := ""
	if front.Found {
		if a.Block != "" {
			return refusal("markdown: a section has no front matter; set title, tags and kind with set_front_matter."), nil, nil
		}
		note = "The front matter was not written: title, tags and kind are set with set_front_matter.\n"
	}
	if refused := t.plainMCP(a.Object, blocks, in.Plain); refused != nil {
		return refused, nil, nil
	}
	ctx, readers := t.beforeWrite(a.Object)
	ctx, told := db.CountMentions(ctx)
	written, err := t.h.options.DB.WriteBlocks(ctx, a.Object, t.user().ID, *in.Base, a.Block, blocks, in.DryRun)
	if err != nil {
		return t.conflictOr(err, a.Object, *in.Base), nil, nil
	}
	return text(withReaders(note+t.writtenText(a.Object, written)+notifiedLine(written, told), readers)), nil, nil
}

type replaceIn struct {
	Page   string   `json:"page" jsonschema:"the page"`
	Base   *int64   `json:"base" jsonschema:"the version you read"`
	Old    string   `json:"old" jsonschema:"the passage as it stands, once in the page and inside one block"`
	New    string   `json:"new" jsonschema:"what it becomes; empty removes it"`
	DryRun bool     `json:"dry_run,omitempty" jsonschema:"check and show the diff without saving"`
	Plain  flexList `json:"plain,omitempty" jsonschema:"values that look like passwords typed as text and are none, as the check named them; saved as typed"`
}

// replace replaces one passage of a page, which must stand there once.
func (t *mcpTools) replace(_ context.Context, _ *mcp.CallToolRequest, in replaceIn) (*mcp.CallToolResult, any, error) {
	a, failed := t.pageRef(in.Page)
	if failed != nil {
		return failed, nil, nil
	}
	if in.Base == nil {
		return refusal("base: give the version you read (read names it)."), nil, nil
	}
	in.Old, in.New = unescapeMeta(in.Old), unescapeMeta(in.New)
	if in.Old == "" {
		return refusal("old: name the passage to replace."), nil, nil
	}
	ctx, database, user := t.ctx(), t.h.options.DB, t.user()
	blocks, err := database.Blocks(ctx, a.Object, user.ID)
	if err != nil {
		return t.failure(err, "replace"), nil, nil
	}
	at, count := -1, 0
	for i, b := range blocks {
		if n := strings.Count(b.Body, in.Old); n > 0 {
			at, count = i, count+n
		}
	}
	switch {
	case count == 0:
		return refusal("old: the passage is not in the page as written; read the page again and copy it exactly."), nil, nil
	case count > 1:
		return refusal(fmt.Sprintf("old: the passage stands %d times; take more of the text around it, so it is found once.", count)), nil, nil
	}
	blocks[at].Body = strings.Replace(blocks[at].Body, in.Old, in.New, 1)
	if refused := t.plainMCP(a.Object, blocks[at:at+1], in.Plain); refused != nil {
		return refused, nil, nil
	}
	ctx, readers := t.beforeWrite(a.Object)
	ctx, told := db.CountMentions(ctx)
	written, err := database.WriteBlocks(ctx, a.Object, user.ID, *in.Base, "", blocks, in.DryRun)
	if err != nil {
		return t.conflictOr(err, a.Object, *in.Base), nil, nil
	}
	return text(withReaders(t.writtenText(a.Object, written)+notifiedLine(written, told), readers)), nil, nil
}

type frontIn struct {
	Page  string   `json:"page" jsonschema:"the page; a file of the view Files for its tags alone"`
	Title *string  `json:"title,omitempty" jsonschema:"a new title, 1 to 200 characters"`
	Tags  flexList `json:"tags,omitempty" jsonschema:"the tags as a whole list; an empty list removes them"`
	Kind  *string  `json:"kind,omitempty" jsonschema:"overview, register, record, plan, source, reference, agent-notes, how-to, explanation, tutorial, or empty for none"`
	// Description has a way in the browser since T-37, so agents set it too.
	Description *string `json:"description,omitempty" jsonschema:"one line of at most 120 characters saying what the page is for; empty removes it"`
	// Fields have a way in the browser since T-65, so agents set them too.
	Fields *db.Fields `json:"fields,omitempty" jsonschema:"all fields of the page at once (category, by, plus as a list of the names of the people who back it, status and owner of at most 80 characters, progress of at most 200, next_step a line of at most 500, netplan, netplan_target as underdoc:<id> of a YAML file; on an overview lists as here or underdoc:<id> of a folder to show its tables, lists_sort such as status=open, -plus, title; refs, a list of {key, to, name} that name other pages such as a customer; participants {code, cases, depth} on the page of a person, its short name, the folder of the cases as underdoc:<id> and how deep below it a case lies; refs and participants stay when not named); an empty one removes it"`
	// SearchTerms are what an agent that writes a page knows readers may type instead of its words (T-63).
	SearchTerms flexList `json:"search_terms,omitempty" jsonschema:"other spellings and abbreviations the page is also found by, at most 20, as a whole list; an empty list removes them"`
}

// setFrontMatter sets what the front matter of a page holds: title, tags, kind and description (the description since
// T-37, when the browser got a way to set it).
func (t *mcpTools) setFrontMatter(_ context.Context, _ *mcp.CallToolRequest, in frontIn) (*mcp.CallToolResult, any, error) {
	a, failed := t.pageRef(in.Page)
	if failed != nil {
		return failed, nil, nil
	}
	if a.Block != "" {
		return refusal("page: front matter belongs to the page, not to a block."), nil, nil
	}
	if in.Title == nil && in.Tags == nil && in.Kind == nil && in.Description == nil && in.Fields == nil && in.SearchTerms == nil {
		return refusal("Name title, tags, kind, description, fields or search_terms."), nil, nil
	}
	ctx, database, user := t.ctx(), t.h.options.DB, t.user()
	o, err := database.Object(ctx, a.Object, user.ID)
	// A file has tags too (T-101), while the module Files is on, and nothing else of a front matter.
	if err == nil && o.Kind != db.KindPage && !(o.Kind == db.KindFile && t.h.moduleOn(ctx, module.Files)) {
		err = db.ErrNotFound
	}
	if err != nil {
		return t.failure(err, "set the front matter"), nil, nil
	}
	if o.Kind == db.KindFile && (in.Title != nil || in.Kind != nil || in.Description != nil || in.Fields != nil || in.SearchTerms != nil) {
		return refusal("A file takes tags only here: nothing was changed."), nil, nil
	}
	// A title or tags carry content too: the agent learns the readers before it writes, as for blocks (B-7).
	ctx, readers := t.beforeWrite(a.Object)
	var done, waits []string
	// set applies one part; in a reviewed place it waits as a proposal (T-35), and the rest goes on.
	set := func(what string, changed db.Object, err error) *mcp.CallToolResult {
		switch {
		case db.IsProposed(db.Refusal(err)):
			waits = append(waits, what)
		case err != nil:
			return t.failure(err, "set the "+what)
		default:
			if changed.ID != "" {
				o = changed
			}
			done = append(done, what)
		}
		return nil
	}
	if in.Title != nil {
		changed, err := database.Rename(ctx, a.Object, user.ID, *in.Title)
		if failed := set("title", changed, err); failed != nil {
			return failed, nil, nil
		}
	}
	if in.Tags != nil {
		changed, err := database.SetTags(ctx, a.Object, user.ID, in.Tags)
		if failed := set("tags", changed, err); failed != nil {
			return failed, nil, nil
		}
	}
	if in.Kind != nil {
		changed, err := database.SetPageKind(ctx, a.Object, user.ID, *in.Kind)
		if failed := set("kind", changed, err); failed != nil {
			return failed, nil, nil
		}
	}
	if in.Description != nil {
		changed, err := database.SetDescription(ctx, a.Object, user.ID, *in.Description)
		if failed := set("description", changed, err); failed != nil {
			return failed, nil, nil
		}
	}
	if in.Fields != nil {
		f := *in.Fields
		if in.SearchTerms != nil {
			f.SearchTerms = in.SearchTerms
		}
		for _, v := range []*string{&f.NetPlan, &f.NetPlanTarget} {
			if *v, err = planAddress(*v); err != nil {
				return refusal("fields: " + err.Error() + "."), nil, nil
			}
		}
		if f.Lists, err = listsAddress(f.Lists); err != nil {
			return refusal("fields: " + err.Error() + "."), nil, nil
		}
		_, err := database.SetPageFields(ctx, a.Object, user.ID, f)
		if failed := set("fields", db.Object{}, err); failed != nil {
			return failed, nil, nil
		}
	}
	// Terms alone leave the other fields as they are.
	if in.Fields == nil && in.SearchTerms != nil {
		_, err := database.SetSearchTerms(ctx, a.Object, user.ID, in.SearchTerms)
		if failed := set("search terms", db.Object{}, err); failed != nil {
			return failed, nil, nil
		}
	}
	if len(waits) > 0 {
		note := fmt.Sprintf("Proposed, not saved: %s of %s, which lies in a reviewed place; a person who may change the page accepts it. Readers see it as it was.\n",
			strings.Join(waits, ", "), uri(db.Address{Object: o.ID}))
		if len(done) == 0 {
			return text(withReaders(note, readers)), nil, nil
		}
		readers = note + readers
	}
	t.h.noteChange(t.r, o.ID, "mcp front matter: "+strings.Join(done, ", "))
	found, _ := database.Findings(ctx, o.ID, user.ID)
	return text(withReaders(fmt.Sprintf("Set %s of %s: title %q, kind %q, tags %v, description %q.\n%s", strings.Join(done, ", "), uri(db.Address{Object: o.ID}),
		o.Title, o.PageKind, o.Tags, o.Description, findingLines(found)), readers)), nil, nil
}

type createIn struct {
	Parent   string   `json:"parent" jsonschema:"the collection, folder or page to make it in"`
	Title    string   `json:"title" jsonschema:"its title, 1 to 200 characters"`
	Kind     string   `json:"kind,omitempty" jsonschema:"its kind (see set_front_matter); choose one for prose"`
	Markdown string   `json:"markdown,omitempty" jsonschema:"its text; headings split it into blocks"`
	Plain    flexList `json:"plain,omitempty" jsonschema:"values that look like passwords typed as text and are none, as the check named them; saved as typed"`
}

// createPage makes a page, empty or with text. A space at the top is never made through MCP (B-4).
func (t *mcpTools) createPage(_ context.Context, _ *mcp.CallToolRequest, in createIn) (*mcp.CallToolResult, any, error) {
	ref, err := parseRef(in.Parent)
	if err != nil || ref.Folder != "" || ref.FilePage != 0 || ref.Address.Block != "" {
		return refusal("parent: the address of a collection, folder or page."), nil, nil
	}
	database, user := t.h.options.DB, t.user()
	// The page and its text in one transaction (B-5): a text the checks refuse makes no page.
	var blocks []db.Block
	if strings.TrimSpace(in.Markdown) != "" {
		_, blocks = transfer.ParseBlocks([]byte(unescapeMeta(in.Markdown)))
	}
	if refused := t.plainMCP("", blocks, in.Plain); refused != nil {
		return refused, nil, nil
	}
	// The new page has the readers of its parent.
	ctx, readers := t.beforeWrite(ref.Address.Object)
	ctx, told := db.CountMentions(ctx)
	made, written, err := database.CreatePageWithBlocks(ctx, user, in.Title, ref.Address.Object, in.Kind, blocks)
	if err != nil {
		return t.writeFailure(err), nil, nil
	}
	t.h.noteChange(t.r, made.ID, "made through mcp")
	return text(fmt.Sprintf("Made %s %q in %s.\n", uri(db.Address{Object: made.ID}), made.Title, uri(db.Address{Object: ref.Address.Object})) +
		withReaders(t.writtenText(made.ID, written)+notifiedLine(written, told), readers)), nil, nil
}

// notifiedLine says how many of the names a write newly mentions were notified, as counts alone (T-217); nothing of a
// dry run or a proposal, which told nobody.
func notifiedLine(w db.Written, told *db.Notified) string {
	if w.DryRun || w.Waits || told.Of == 0 {
		return ""
	}
	return fmt.Sprintf("Mentions: %d of %d notified.\n", told.Told, told.Of)
}

// plainMCP refuses a write of an agent that holds a new value looking like a password typed as text (T-49), as the
// editor asks a person: agents keep no passwords in pages. pageID is the page written ("" for a new one), whose stored
// blocks are not asked about again.
func (t *mcpTools) plainMCP(pageID string, blocks []db.Block, ok []string) *mcp.CallToolResult {
	stored := map[string]string{}
	if pageID != "" {
		var err error
		if stored, err = t.h.storedBlocks(t.ctx(), pageID, t.user().ID); err != nil {
			return t.failure(err, "write")
		}
	}
	hits := plainNew(stored, blocks, ok)
	if len(hits) == 0 {
		return nil
	}
	return refusal(capital(plainWords(hits, "Agents keep no passwords in pages: leave the value out and tell the person, who keeps it as a password of the page in the browser. If it is no password, write again with plain: the values that are none.")))
}

// bareBlock is a block named without its page, such as b3.
var bareBlock = regexp.MustCompile(`^b[1-9][0-9]{0,8}$`)

type moveIn struct {
	Object string `json:"object" jsonschema:"what to move: an object, a block (underdoc:<id>#b3) or the section a heading opens (underdoc:<id>#b3.section) to move into another page"`
	To     string `json:"to" jsonschema:"where it goes: a collection, folder or page; for a block the page"`
	After  string `json:"after,omitempty" jsonschema:"the entry or block it comes after (for a block: b3 of the page it goes to); first if empty"`
	From   string `json:"from,omitempty" jsonschema:"for an object: the collection, folder or page you saw it in, or top for the top of the workspace; if someone moved it meanwhile, nothing moves"`
}

// move puts an object somewhere else, or a block into another page. The address of an object never changes, and a moved
// block leaves a redirect, so what links or embeds it follows (ADR-18, ADR-22).
func (t *mcpTools) move(_ context.Context, _ *mcp.CallToolRequest, in moveIn) (*mcp.CallToolResult, any, error) {
	what, err := parseRef(in.Object)
	if err != nil || what.Folder != "" || what.FilePage != 0 || (what.Address.Sub != "" && what.Address.Sub != db.Section) {
		return refusal("object: the address of an object, a block (#b3) or the section a heading opens (#b3.section)."), nil, nil
	}
	to, err := parseRef(in.To)
	if err != nil || to.Folder != "" || to.FilePage != 0 || to.Address.Block != "" {
		return refusal("to: the address of a collection, folder or page; a space at the top is made in the browser."), nil, nil
	}
	after := ""
	switch bare := strings.TrimPrefix(in.After, "#"); {
	case in.After == "":
	case what.Address.Block != "" && bareBlock.MatchString(bare):
		// A block of the page it goes to, named alone (b3 or #b3), as the tool says (B-5).
		after = bare
	default:
		ref, err := parseRef(in.After)
		if err != nil || ref.Folder != "" {
			return refusal("after: the address of an entry, or a block such as b3."), nil, nil
		}
		after = ref.Address.Object
		if what.Address.Block != "" {
			after = ref.Address.Block
		}
	}
	database, user := t.h.options.DB, t.user()
	ctx, readers := t.beforeWrite(to.Address.Object)
	if what.Address.Block != "" {
		if after == "" && in.After != "" {
			return refusal("after: name a block of the page it goes to."), nil, nil
		}
		if what.Address.Sub == db.Section {
			return t.moveSection(ctx, what.Address, to.Address.Object, after, readers), nil, nil
		}
		block, err := database.MoveBlockTo(ctx, what.Address.Object, what.Address.Block, user.ID, to.Address.Object, after)
		if err != nil {
			return t.writeFailure(err), nil, nil
		}
		t.h.noteChange(t.r, what.Address.Object, "mcp moved #"+what.Address.Block+" to "+to.Address.Object)
		moved := db.Address{Object: to.Address.Object, Block: block}
		return text(fmt.Sprintf("Moved %s to %s; the old address leads there, and what embedded it follows.\n", uri(what.Address), uri(moved)) + readers), nil, nil
	}
	var o db.Object
	if in.From != "" {
		// Where the agent saw it (B-15): moved meanwhile by someone else, it stays where it lies now. "top" is the top of
		// the workspace, where the spaces stand.
		seenAt := ""
		if in.From != "top" {
			seen, perr := parseRef(in.From)
			if perr != nil || seen.Folder != "" || seen.FilePage != 0 || seen.Address.Block != "" {
				return refusal("from: the address of the collection, folder or page it lay in when you saw it, or top."), nil, nil
			}
			seenAt = seen.Address.Object
		}
		o, err = database.MoveSeen(ctx, what.Address.Object, user.ID, seenAt, to.Address.Object, after)
	} else {
		o, err = database.Move(ctx, what.Address.Object, user.ID, to.Address.Object, after)
	}
	if err != nil {
		return t.failure(err, "move"), nil, nil
	}
	t.h.noteChange(t.r, o.ID, "mcp moved to "+to.Address.Object)
	return text(fmt.Sprintf("Moved %q to %s. Its address %s stays, so every link to it still leads there.\n", o.Title,
		t.h.place(t.r, o), uri(db.Address{Object: o.ID})) + readers), nil, nil
}

// moveSection moves the section a heading block opens, with every block below it, into another page in one change
// (T-37): the way to split a page that PAGE-SIZE finds too large. Each old address leads to the new one.
func (t *mcpTools) moveSection(ctx context.Context, from db.Address, toPage, after, readers string) *mcp.CallToolResult {
	ids, err := t.h.options.DB.MoveSectionTo(ctx, from.Object, from.Block, t.user().ID, toPage, after)
	if errors.Is(err, db.ErrSectionHere) {
		return refusal(err.Error() + ".")
	}
	if err != nil {
		return t.writeFailure(err)
	}
	t.h.noteChange(t.r, from.Object, fmt.Sprintf("mcp moved #%s.section (%d blocks) to %s", from.Block, len(ids), toPage))
	moved := db.Address{Object: toPage, Block: ids[0], Sub: db.Section}
	return text(fmt.Sprintf("Moved %s, %d blocks, to %s; the old addresses lead there, and what embedded them follows.\n", uri(from), len(ids), uri(moved)) + readers)
}

type trashIn struct {
	Object string `json:"object" jsonschema:"what to move to the trash, with everything below it"`
}

// trash moves an object to the trash: a person can restore it there, and only a person deletes it for good (ADR-36).
func (t *mcpTools) trash(_ context.Context, _ *mcp.CallToolRequest, in trashIn) (*mcp.CallToolResult, any, error) {
	ref, err := parseRef(in.Object)
	if err != nil || ref.Folder != "" || ref.FilePage != 0 || ref.Address.Block != "" {
		return refusal("object: the address of an object; a block is taken out with write."), nil, nil
	}
	ctx, database, user := t.ctx(), t.h.options.DB, t.user()
	o, err := database.Object(ctx, ref.Address.Object, user.ID)
	if err != nil {
		return t.failure(err, "move to the trash"), nil, nil
	}
	if err := database.DeleteWays(ctx, o.ID, user.ID, nil); err != nil {
		return t.writeFailure(err), nil, nil
	}
	t.h.noteChange(t.r, o.ID, "mcp moved to the trash")
	return text(fmt.Sprintf("Moved %q to the trash. A person can restore it there for %d days; nothing is deleted for good by an agent.",
		o.Title, db.TrashDays)), nil, nil
}

// pageRef reads the address of a page of the database a tool writes.
func (t *mcpTools) pageRef(s string) (db.Address, *mcp.CallToolResult) {
	ref, err := parseRef(s)
	if err != nil {
		return db.Address{}, refusal("page: " + err.Error())
	}
	if ref.Folder != "" {
		return db.Address{}, refusal("page: the folder source is read only.")
	}
	if ref.FilePage != 0 {
		return db.Address{}, refusal("page: a file is not written here; upload a new version.")
	}
	return ref.Address, nil
}

// writeFailure answers what a write refuses: a conflict, something in use, an error of the check, or what failure says.
func (t *mcpTools) writeFailure(err error) *mcp.CallToolResult {
	var changed *db.ErrChanged
	var used *db.InUse
	switch {
	case errors.As(err, &changed):
		return refusal("Conflict: " + changed.Error() + ".")
	case errors.As(err, &used):
		var where []string
		for _, ref := range used.Refs {
			if a, ok := db.ParseAddress(ref); ok {
				where = append(where, uri(a))
			}
		}
		return refusal("In use elsewhere: " + strings.Join(where, ", ") + ". Keep it, or move it with move so what embeds it follows; a person decides in the browser what becomes of the uses.")
	}
	return t.failure(err, "write")
}

// conflictOr answers a write refused because the page changed since its version was read with the diff of the blocks
// between that version and now (T-37), so the agent writes its change into the page as it is without reading it again;
// any other refusal as writeFailure. The diff is text people wrote, so it stands inside the border (B-7), and it counts
// as read (T-38).
func (t *mcpTools) conflictOr(err error, pageID string, base int64) *mcp.CallToolResult {
	var changed *db.ErrChanged
	if !errors.As(err, &changed) {
		return t.writeFailure(err)
	}
	ctx, database, user := t.ctx(), t.h.options.DB, t.user()
	then, errThen := database.BlocksAt(ctx, pageID, user.ID, base)
	now, errNow := database.Blocks(ctx, pageID, user.ID)
	if errThen != nil || errNow != nil {
		return t.writeFailure(err)
	}
	changes := db.ChangesSince(then, now)
	t.noteRead(pageID)
	var b strings.Builder
	fmt.Fprintf(&b, "Conflict: %s.\nWhat changed since version %d (blocks: %s); write your change into it with base %d:\n", changed.Error(), changed.Base,
		changeCounts(changes), changed.Now)
	b.WriteString(t.wrap("changes since your version", changeDiff(changes)))
	result := refusal(clip(b.String()))
	return result
}

// changeCounts names how many blocks were added, changed and deleted, or "none".
func changeCounts(changes []db.BlockChange) string {
	var counts []string
	for _, kind := range []string{db.ChangeAdded, db.ChangeChanged, db.ChangeDeleted} {
		if n := countChanges(changes, kind); n > 0 {
			counts = append(counts, fmt.Sprintf("%d %s", n, kind))
		}
	}
	if len(counts) == 0 {
		return "none"
	}
	return strings.Join(counts, ", ")
}

// writtenText is the answer of a write: saved or not, the version, the changes with their diff, and the check.
func (t *mcpTools) writtenText(pageID string, w db.Written) string {
	var b strings.Builder
	switch {
	case w.DryRun && w.Waits:
		fmt.Fprintf(&b, "Dry run, nothing saved: %s stays at version %d. It lies in a reviewed place, so this write would wait as a proposal for a person.\n",
			uri(db.Address{Object: pageID}), w.Version)
	case w.Waits && len(w.Proposed) > 0:
		fmt.Fprintf(&b, "Proposed, not saved: %s lies in a reviewed place, so your change waits for a person who may change the page "+
			"(%d proposals); readers see version %d as it is. A new write against version %d takes the place of what you proposed for that part.\n",
			uri(db.Address{Object: pageID}), len(w.Proposed), w.Version, w.Version)
	case w.DryRun:
		fmt.Fprintf(&b, "Dry run, nothing saved: %s stays at version %d.\n", uri(db.Address{Object: pageID}), w.Version)
	case len(w.Changes) > 0 && !w.Waits:
		fmt.Fprintf(&b, "Saved %s: version %d. Write against it next.\n", uri(db.Address{Object: pageID}), w.Version)
		t.h.noteChange(t.r, pageID, "mcp write")
	}
	if counts := changeCounts(w.Changes); counts == "none" {
		b.WriteString("Nothing changed.\n")
	} else {
		b.WriteString("Blocks: " + counts + ".\n")
		b.WriteString(changeDiff(w.Changes))
	}
	b.WriteString(findingLines(w.Findings))
	return clip(b.String())
}

func countChanges(changes []db.BlockChange, kind string) int {
	n := 0
	for _, c := range changes {
		if c.Kind == kind {
			n++
		}
	}
	return n
}

// changeDiff writes the changed blocks as a diff, line by line, at most mcpMaxDiff lines.
func changeDiff(changes []db.BlockChange) string {
	var lines []string
	for _, c := range changes {
		if c.Kind == db.ChangeKept {
			continue
		}
		lines = append(lines, fmt.Sprintf("@@ %s %s", c.Block, c.Kind))
		lines = append(lines, lineDiff(splitLines(c.Before), splitLines(c.After))...)
	}
	if len(lines) > mcpMaxDiff {
		lines = append(lines[:mcpMaxDiff], fmt.Sprintf("… %d more lines of diff", len(lines)-mcpMaxDiff))
	}
	return strings.Join(lines, "\n") + "\n"
}

func splitLines(s string) []string {
	s = strings.Trim(s, "\n")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

// lineDiff is the shortest edit between two texts line by line: "-" for a line taken out, "+" for one put in, the
// lines both share left out. Blocks are short, so the quadratic table is cheap; a pair too large is shown whole.
func lineDiff(a, b []string) []string {
	if len(a)*len(b) > 1_000_000 {
		var out []string
		for _, l := range a {
			out = append(out, "-"+l)
		}
		for _, l := range b {
			out = append(out, "+"+l)
		}
		return out
	}
	lcs := make([][]int, len(a)+1)
	for i := range lcs {
		lcs[i] = make([]int, len(b)+1)
	}
	for i := len(a) - 1; i >= 0; i-- {
		for j := len(b) - 1; j >= 0; j-- {
			if a[i] == b[j] {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else {
				lcs[i][j] = max(lcs[i+1][j], lcs[i][j+1])
			}
		}
	}
	var out []string
	i, j := 0, 0
	for i < len(a) || j < len(b) {
		switch {
		case i < len(a) && j < len(b) && a[i] == b[j]:
			i, j = i+1, j+1
		case j < len(b) && (i == len(a) || lcs[i][j+1] >= lcs[i+1][j]):
			out = append(out, "+"+b[j])
			j++
		default:
			out = append(out, "-"+a[i])
			i++
		}
	}
	return slices.Clip(out)
}
