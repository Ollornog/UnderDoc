// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/Ollornog/UnderDoc/internal/tenant"
)

func toolIn(place, name string, n int) ToolIn {
	return ToolIn{Place: place, Name: name, Start: "index.html", Files: []ToolFile{
		{Path: "index.html", Blob: fmt.Sprintf("b%d", n), Size: 10, Type: "text/html"},
		{Path: "lib/app.js", Blob: "js", Size: 5, Type: "text/javascript"},
	}}
}

// TestWebTools: a tool of a place, its versions (the last five kept, one made again from an earlier), its title. Attack:
// bob, who only reads the place, lists and reads but neither makes, changes nor deletes; nobody sees the tools of a place
// they may not read; an agent where Agents may not write makes none; nothing lands in an archived space; a page is no
// place; paths that climb out and names with a slash are refused.
func TestWebTools(t *testing.T) {
	db, ctx := setup(t)
	team, _ := db.createShared(ctx, anna, "Team")
	tool, err := db.PutTool(ctx, anna.ID, toolIn(team.ID, "rechner", 1))
	if err != nil || tool.Version != 1 || tool.Title != "rechner" || tool.Start != "index.html" || tool.Size != 15 {
		t.Fatalf("a new tool: %+v %v", tool, err)
	}
	for n := 2; n <= 7; n++ {
		if tool, err = db.PutTool(ctx, anna.ID, toolIn(team.ID, "rechner", n)); err != nil || tool.Version != n {
			t.Fatalf("version %d: %+v %v", n, tool, err)
		}
	}
	versions := must(db.ToolVersions(ctx, tool.ID, anna.ID))
	var numbers []int
	for _, v := range versions {
		numbers = append(numbers, v.Number)
	}
	if !slices.Equal(numbers, []int{7, 6, 5, 4, 3}) || versions[0].Files[0].Blob != "b7" || versions[0].AuthorName != "Anna Berg" {
		t.Errorf("the versions kept: %v %+v", numbers, versions[0])
	}
	if tool, err = db.RestoreToolVersion(ctx, tool.ID, 3, anna.ID); err != nil || tool.Version != 8 || must(db.ToolVersion(ctx, tool.ID, 0, anna.ID)).Files[0].Blob != "b3" {
		t.Errorf("version 3 made again: %+v %v", tool, err)
	}
	if _, err := db.RestoreToolVersion(ctx, tool.ID, 1, anna.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("a version no longer kept: %v", err)
	}
	if tool, err = db.SetToolInfo(ctx, tool.ID, anna.ID, "Rechner", "Rechnet die Kabel."); err != nil || tool.Title != "Rechner" || tool.Description != "Rechnet die Kabel." {
		t.Errorf("title and description: %+v %v", tool, err)
	}

	// Rules of the files.
	for name, in := range map[string]ToolIn{
		"climbing out":     {Place: team.ID, Name: "x", Start: "../index.html", Files: []ToolFile{{Path: "../index.html", Blob: "b", Size: 1}}},
		"absolute":         {Place: team.ID, Name: "x", Start: "/index.html", Files: []ToolFile{{Path: "/index.html", Blob: "b", Size: 1}}},
		"a slash in name":  {Place: team.ID, Name: "a/b", Start: "index.html", Files: []ToolFile{{Path: "index.html", Blob: "b", Size: 1}}},
		"start not there":  {Place: team.ID, Name: "x", Start: "main.html", Files: []ToolFile{{Path: "index.html", Blob: "b", Size: 1}}},
		"start no HTML":    {Place: team.ID, Name: "x", Start: "app.js", Files: []ToolFile{{Path: "app.js", Blob: "b", Size: 1}}},
		"a file too large": {Place: team.ID, Name: "x", Start: "index.html", Files: []ToolFile{{Path: "index.html", Blob: "b", Size: MaxToolFile + 1}}},
		"no files":         {Place: team.ID, Name: "x", Start: "index.html"},
		"twice the path":   {Place: team.ID, Name: "x", Start: "index.html", Files: []ToolFile{{Path: "index.html", Blob: "b", Size: 1}, {Path: "index.html", Blob: "c", Size: 1}}},
	} {
		if _, err := db.PutTool(ctx, anna.ID, in); !errors.Is(err, ErrTool) {
			t.Errorf("%s: %v", name, err)
		}
	}
	page, _ := db.CreatePage(ctx, anna, "Page", team.ID)
	if _, err := db.PutTool(ctx, anna.ID, toolIn(page.ID, "x", 1)); !errors.Is(err, ErrPlace) {
		t.Errorf("a tool on a page: %v", err)
	}

	// Bob only reads Team.
	if err := db.SetGrant(ctx, team.ID, Actor{ID: anna.ID}, ToTenant, "", RoleRead); err != nil {
		t.Fatal(err)
	}
	if got := must(db.Tools(ctx, team.ID, bob.ID)); len(got) != 1 || got[0].Name != "rechner" {
		t.Errorf("bob lists the tools: %+v", got)
	}
	if _, err := db.ToolVersion(ctx, tool.ID, 0, bob.ID); err != nil {
		t.Errorf("bob reads the tool: %v", err)
	}
	if _, err := db.PutTool(ctx, bob.ID, toolIn(team.ID, "rechner", 9)); !errors.Is(err, ErrNotAllowed) {
		t.Errorf("bob makes a version: %v", err)
	}
	if _, err := db.PutTool(ctx, bob.ID, toolIn(team.ID, "neu", 9)); !errors.Is(err, ErrNotAllowed) {
		t.Errorf("bob makes a tool: %v", err)
	}
	if _, err := db.SetToolInfo(ctx, tool.ID, bob.ID, "Bob", ""); !errors.Is(err, ErrNotAllowed) {
		t.Errorf("bob renames the tool: %v", err)
	}
	if _, err := db.RestoreToolVersion(ctx, tool.ID, 4, bob.ID); !errors.Is(err, ErrNotAllowed) {
		t.Errorf("bob restores a version: %v", err)
	}
	if err := db.DeleteTool(ctx, tool.ID, bob.ID); !errors.Is(err, ErrNotAllowed) {
		t.Errorf("bob deletes the tool: %v", err)
	}
	// Anna's private collection: bob sees nothing of its tools.
	mine, _ := db.CreateCollection(ctx, anna, "Mine", "")
	secret := must(db.PutTool(ctx, anna.ID, toolIn(mine.ID, "geheim", 1)))
	if _, err := db.Tools(ctx, mine.ID, bob.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("bob lists anna's private tools: %v", err)
	}
	for name, err := range map[string]error{
		"tool": func() error { _, err := db.Tool(ctx, secret.ID, bob.ID); return err }(), "versions": func() error { _, err := db.ToolVersions(ctx, secret.ID, bob.ID); return err }(),
		"delete": db.DeleteTool(ctx, secret.ID, bob.ID),
	} {
		if !errors.Is(err, ErrNotFound) {
			t.Errorf("bob reaches anna's private %s: %v", name, err)
		}
	}
	// An agent where Agents may not write.
	if err := db.SetEntries(ctx, mine.ID, Actor{ID: anna.ID}, ToAgents, "", entries(ActWrite, Deny), true); err == nil {
		if _, err := db.PutTool(asAgent(anna), anna.ID, toolIn(mine.ID, "agent", 1)); !errors.Is(err, ErrNotAllowed) {
			t.Errorf("anna's agent makes a tool where Agents may not write: %v", err)
		}
	} else if !errors.Is(err, ErrPrivate) {
		t.Fatal(err)
	}
	ops, _ := db.createShared(ctx, anna, "Ops")
	if err := db.SetEntries(ctx, ops.ID, Actor{ID: anna.ID}, ToAgents, "", entries(ActWrite, Deny), true); err != nil {
		t.Fatal(err)
	}
	if _, err := db.PutTool(asAgent(anna), anna.ID, toolIn(ops.ID, "agent", 1)); !errors.Is(err, ErrNotAllowed) {
		t.Errorf("anna's agent makes a tool where Agents may not write: %v", err)
	}
	// Agents read tools but make, change and delete none, also where Agents may write (T-60): a tool is code that runs for
	// whoever starts it.
	agent := asAgent(anna)
	if got := must(db.Tools(agent, team.ID, anna.ID)); len(got) != 1 {
		t.Errorf("anna's agent lists %d tools of Team", len(got))
	}
	for name, err := range map[string]error{
		"makes":    func() error { _, err := db.PutTool(agent, anna.ID, toolIn(team.ID, "byagent", 1)); return err }(),
		"versions": func() error { _, err := db.PutTool(agent, anna.ID, toolIn(team.ID, "rechner", 9)); return err }(),
		"restores": func() error { _, err := db.RestoreToolVersion(agent, tool.ID, 8, anna.ID); return err }(),
		"renames":  func() error { _, err := db.SetToolInfo(agent, tool.ID, anna.ID, "Agent", ""); return err }(),
		"deletes":  db.DeleteTool(agent, tool.ID, anna.ID),
	} {
		if !errors.Is(err, ErrAgent) {
			t.Errorf("anna's agent %s a tool: %v", name, err)
		}
	}
	// An agent is refused before anything is looked up, also for a version that is not there: PutTool, which refuses
	// agents too, is never reached then (T-60 tests).
	if _, err := db.RestoreToolVersion(agent, tool.ID, 99, anna.ID); !errors.Is(err, ErrAgent) {
		t.Errorf("anna's agent restores a missing version of a tool: %v", err)
	}
	// An archived space is read only.
	if err := db.SetArchived(asPerson(anna), ops.ID, Actor{ID: anna.ID}, true); err != nil {
		t.Fatal(err)
	}
	if _, err := db.PutTool(ctx, anna.ID, toolIn(ops.ID, "late", 1)); !errors.Is(err, ErrNotAllowed) {
		t.Errorf("a tool in an archived space: %v", err)
	}

	// An archiving that holds its space first: a new version waits for it and then finds the space archived (B-6).
	lab, _ := db.createShared(ctx, anna, "Lab")
	held := begin(t, db)
	if _, err := held.Exec(inMain(), "SELECT 1 FROM objects WHERE id = $1 FOR UPDATE", lab.ID); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { _, err := db.PutTool(ctx, anna.ID, toolIn(lab.ID, "spaet", 1)); done <- err }()
	select {
	case err := <-done:
		t.Fatalf("a new tool did not wait for the archiving: %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	if _, err := held.Exec(inMain(), "UPDATE objects SET archived = now() WHERE id = $1", lab.ID); err != nil {
		t.Fatal(err)
	}
	if err := held.Commit(inMain()); err != nil {
		t.Fatal(err)
	}
	if err := <-done; !errors.Is(err, ErrArchived) {
		t.Errorf("a new tool in a space archived meanwhile: %v", err)
	}

	// The owner deletes: the tool and its versions go.
	if err := db.DeleteTool(ctx, tool.ID, anna.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Tool(ctx, tool.ID, anna.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("a deleted tool: %v", err)
	}
	// A place in the trash hides its tools.
	if err := db.DeleteWays(ctx, mine.ID, anna.ID, nil); err == nil {
		if _, err := db.Tool(ctx, secret.ID, anna.ID); !errors.Is(err, ErrNotFound) {
			t.Errorf("a tool of a place in the trash: %v", err)
		}
	}
}

// TestWebToolVersionsSideBySide: versions made at the same moment, in transactions of their own, get each a number of
// their own: none fails, and the newest is the seventeenth.
func TestWebToolVersionsSideBySide(t *testing.T) {
	db, ctx := setup(t)
	team, _ := db.createShared(ctx, anna, "Team")
	if _, err := db.PutTool(ctx, anna.ID, toolIn(team.ID, "zugleich", 0)); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 16)
	start := make(chan struct{})
	for n := range 16 {
		wg.Go(func() {
			<-start
			if _, err := db.PutTool(ctx, anna.ID, toolIn(team.ID, "zugleich", n+1)); err != nil {
				errs <- err
			}
		})
	}
	close(start)
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
	tools := must(db.Tools(ctx, team.ID, anna.ID))
	if len(tools) != 1 {
		t.Fatalf("tools: %+v", tools)
	}
	versions := must(db.ToolVersions(ctx, tools[0].ID, anna.ID))
	if len(versions) != MaxToolVersions || versions[0].Number != 17 || tools[0].Version != 17 || versions[len(versions)-1].Number != 13 {
		t.Errorf("versions side by side: newest %d, kept %d", tools[0].Version, len(versions))
	}
}

// TestWebToolVersionsHoldToTheHorizon (review by the team server, N24): an older version of a tool may hold what was
// taken out before its place was opened to more readers. carl, who begins to read the place after two versions, gets
// the newest and those made after; with the history given along, all of them; anna, who owns the place, all of them.
func TestWebToolVersionsHoldToTheHorizon(t *testing.T) {
	db, ctx := setup(t)
	team, err := db.CreateCollection(ctx, anna, "Team", "")
	if err != nil {
		t.Fatal(err)
	}
	for n := range 2 {
		if _, err := db.PutTool(ctx, anna.ID, toolIn(team.ID, "rechner", n)); err != nil {
			t.Fatal(err)
		}
	}
	tools := must(db.Tools(ctx, team.ID, anna.ID))
	numbers := func(viewer string) []int {
		t.Helper()
		var out []int
		for _, v := range must(db.ToolVersions(ctx, tools[0].ID, viewer)) {
			out = append(out, v.Number)
		}
		return out
	}
	time.Sleep(5 * time.Millisecond)
	if err := db.SetGrant(ctx, team.ID, admin, ToPerson, carl.ID, RoleRead); err != nil {
		t.Fatal(err)
	}
	if got := numbers(carl.ID); !slices.Equal(got, []int{2}) {
		t.Errorf("carl began to read the place after two versions and gets %v, want the newest alone", got)
	}
	if _, err := db.ToolVersion(ctx, tools[0].ID, 1, carl.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("carl starts the first version: %v", err)
	}
	time.Sleep(5 * time.Millisecond)
	if _, err := db.PutTool(ctx, anna.ID, toolIn(team.ID, "rechner", 2)); err != nil {
		t.Fatal(err)
	}
	if got := numbers(carl.ID); !slices.Equal(got, []int{3}) {
		t.Errorf("carl gets %v, want the version made after he began to read and not the one before", got)
	}
	if got := numbers(anna.ID); !slices.Equal(got, []int{3, 2, 1}) {
		t.Errorf("anna, who owns the place, gets %v", got)
	}
	if err := db.SetGrant(WithHistory(ctx, anna.ID), team.ID, admin, ToPerson, dora.ID, RoleRead); err != nil {
		t.Fatal(err)
	}
	if got := numbers(dora.ID); !slices.Equal(got, []int{3, 2, 1}) {
		t.Errorf("anna gave dora the history along, and dora gets %v", got)
	}
}

// TestWebToolFilesStayInTheStore: what a kept version of a tool names is not taken out of the store, neither by the
// daily sweep of blobs the database does not know nor when a file of the same content goes (T-89). Once no kept version
// names it, it goes.
func TestWebToolFilesStayInTheStore(t *testing.T) {
	db, ctx := setup(t)
	if err := db.EnsureRoots(ctx, anna, false, ""); err != nil {
		t.Fatal(err)
	}
	team, _ := db.createShared(ctx, anna, "Team")
	tool := must(db.PutTool(ctx, anna.ID, ToolIn{Place: team.ID, Name: "rechner", Start: "index.html", Files: []ToolFile{
		{Path: "index.html", Blob: sha(61), Size: 10, Type: "text/html"}, {Path: "logo.svg", Blob: sha(62), Size: 5, Type: "image/svg+xml"}}}))
	stored := []string{sha(61), sha(62), sha(63)}
	sweep := func() []string {
		t.Helper()
		var gone []string
		old := time.Now().Add(-48 * time.Hour)
		if _, err := db.SweepStore(ctx, func(fn func(string, time.Time) error) error {
			for _, s := range stored {
				if err := fn(s, old); err != nil {
					return err
				}
			}
			return nil
		}, func(s string) error { gone = append(gone, s); return nil }, 24*time.Hour); err != nil {
			t.Fatal(err)
		}
		return gone
	}
	if got := sweep(); !slices.Equal(got, []string{sha(63)}) {
		t.Errorf("the sweep took %v, only the blob nothing names should go", got)
	}
	// A file of the same content comes and goes: the blob the tool names stays.
	mine := rootOfRole(t, db, anna.ID, RootUser)
	file := upload(t, db, anna.ID, UploadTarget{Parent: mine.ID}, "logo.svg", 5, sha(62)).File
	collect := func() []string {
		t.Helper()
		var gone []string
		if _, err := db.CollectBlobs(ctx, func(s string) error { gone = append(gone, s); return nil }); err != nil {
			t.Fatal(err)
		}
		return gone
	}
	if _, err := db.pool.Exec(ctx, "DELETE FROM file_versions WHERE file = $1", file.ID); err != nil {
		t.Fatal(err)
	}
	if got := collect(); len(got) != 0 {
		t.Errorf("collected %v, which a tool names", got)
	}
	if err := db.DeleteTool(ctx, tool.ID, anna.ID); err != nil {
		t.Fatal(err)
	}
	if got := collect(); !slices.Equal(got, []string{sha(62)}) {
		t.Errorf("collected after the tool went: %v", got)
	}
	stored = []string{sha(61), sha(63)} // the collection took sha(62) out of the store
	if got := sweep(); !slices.Equal(got, []string{sha(61), sha(63)}) {
		t.Errorf("swept after the tool went: %v", got)
	}
}

// TestAToolIsNotMadeWhileTheStoreIsCleaned (B-18): a tool takes its reference to blobs under the lock of the store, so it
// waits for a sweep that runs and no cleaning passes between.
func TestAToolIsNotMadeWhileTheStoreIsCleaned(t *testing.T) {
	db, ctx := setup(t)
	team, _ := db.createShared(ctx, anna, "Team")
	inside, leave := make(chan struct{}), make(chan struct{})
	swept := make(chan error, 1)
	go func() {
		_, err := db.SweepStore(ctx, func(func(string, time.Time) error) error {
			close(inside)
			<-leave
			return nil
		}, func(string) error { return nil }, time.Hour)
		swept <- err
	}()
	<-inside
	made := make(chan error, 1)
	go func() {
		_, err := db.PutTool(ctx, anna.ID, toolIn(team.ID, "rechner", 1))
		made <- err
	}()
	select {
	case err := <-made:
		t.Errorf("the tool was made while the store was swept: %v", err)
		made <- err
	case <-time.After(500 * time.Millisecond):
	}
	close(leave)
	if err := <-swept; err != nil {
		t.Fatal(err)
	}
	if err := <-made; err != nil {
		t.Fatal(err)
	}
}

// TestCopyCarriesTheWebTools (T-89): the copy of a place, and of the places below it, has its tools, each with its newest
// version as the first, made by whoever copies; the originals stay. A tool counts as an object against the limit of a
// copy. An agent copies the places without their tools: it never makes one (T-60).
func TestCopyCarriesTheWebTools(t *testing.T) {
	db, ctx := setup(t)
	if err := db.EnsureRoots(ctx, anna, false, ""); err != nil {
		t.Fatal(err)
	}
	team, _ := db.createShared(ctx, anna, "Team")
	sub := must(db.CreateFolder(ctx, anna, "Sub", team.ID))
	must(db.PutTool(ctx, anna.ID, toolIn(team.ID, "rechner", 1)))
	in := toolIn(team.ID, "rechner", 2)
	in.Title, in.Description = "Rechner", "Rechnet."
	must(db.PutTool(ctx, anna.ID, in))
	must(db.PutTool(ctx, anna.ID, toolIn(sub.ID, "liste", 3)))

	copied, err := db.Copy(ctx, team.ID, anna.ID, "", "")
	if err != nil {
		t.Fatal(err)
	}
	tools := must(db.Tools(ctx, copied.ID, anna.ID))
	if len(tools) != 1 || tools[0].Name != "rechner" || tools[0].Title != "Rechner" || tools[0].Description != "Rechnet." || tools[0].Version != 1 ||
		tools[0].CreatedBy != anna.ID {
		t.Fatalf("the tools of the copy: %+v", tools)
	}
	if v := must(db.ToolVersions(ctx, tools[0].ID, anna.ID)); len(v) != 1 || v[0].Files[0].Blob != "b2" || v[0].Author != anna.ID {
		t.Errorf("the versions of the copy: %+v", v)
	}
	kids := must(db.Children(ctx, copied.ID, anna.ID))
	if len(kids) != 1 || len(must(db.Tools(ctx, kids[0].ID, anna.ID))) != 1 {
		t.Errorf("the tools of the folder below: %+v", kids)
	}
	if got := must(db.Tools(ctx, team.ID, anna.ID)); len(got) != 1 || got[0].Version != 2 {
		t.Errorf("the original: %+v", got)
	}

	// Two places and two tools are four: one more than the limit.
	defer func(n int) { copyLimit = n }(copyLimit)
	copyLimit = 3
	if _, err := db.Copy(ctx, team.ID, anna.ID, "", ""); !errors.Is(err, ErrTooMany) {
		t.Errorf("four at a limit of three: %v", err)
	}
	copyLimit = MaxCopy

	agentCopy, err := db.Copy(asAgent(anna), sub.ID, anna.ID, team.ID, "")
	if err != nil {
		t.Fatalf("an agent copies a folder: %v", err)
	}
	if got := must(db.Tools(ctx, agentCopy.ID, anna.ID)); len(got) != 0 {
		t.Errorf("a copy by an agent has tools: %+v", got)
	}
}

// TestWebToolsCountAgainstTheQuota: the files of web tools count in the storage of their tenant; a version, and the copy
// of a place with its tools, past the limit of the hoster or of the instance is refused and leaves nothing. A version
// that pushes an old one out of the history needs only the room of the difference.
func TestWebToolsCountAgainstTheQuota(t *testing.T) {
	db, ctx := setup(t)
	if err := db.EnsureRoots(ctx, anna, false, ""); err != nil {
		t.Fatal(err)
	}
	team, _ := db.createShared(ctx, anna, "Team")
	used := func() int64 {
		t.Helper()
		u, err := db.TenantUsage(context.Background(), tenant.Main)
		if err != nil {
			t.Fatal(err)
		}
		return u.Storage
	}
	one := toolIn(team.ID, "rechner", 1)
	var size int64
	for _, f := range one.Files {
		size += f.Size
	}
	empty := used()
	if _, err := db.PutTool(ctx, anna.ID, one); err != nil {
		t.Fatal(err)
	}
	if got := used() - empty; got != size || size == 0 {
		t.Fatalf("a tool of %d bytes counts %d", size, got)
	}
	// limit sets the room left for the tool of each way of limiting; 0 lifts the limit again.
	ways := map[string]func(left int64){
		"the hoster": func(left int64) {
			var max *int64
			if left >= 0 {
				n := used() + left
				max = &n
			}
			if err := db.SetTenantLimits(ctx, tenant.Main, HosterLimits{MaxStorage: max}); err != nil {
				t.Fatal(err)
			}
		},
		"the instance": func(left int64) {
			var n int64
			if left >= 0 {
				if err := db.pool.QueryRow(ctx, `SELECT coalesce(sum(size), 0) FROM web_tool_versions`).Scan(&n); err != nil {
					t.Fatal(err)
				}
				n += left
			}
			db.SetLimits(Limits{Tenant: n})
		},
	}
	n := 2
	for name, limit := range ways {
		limit(size - 1)
		before := used()
		if _, err := db.PutTool(ctx, anna.ID, toolIn(team.ID, "zu-gross", n)); !errors.Is(err, ErrQuota) {
			t.Errorf("%s: a tool past the limit: %v", name, err)
		}
		if _, err := db.PutTool(ctx, anna.ID, toolIn(team.ID, "rechner", n)); !errors.Is(err, ErrQuota) {
			t.Errorf("%s: a version past the limit: %v", name, err)
		}
		if _, err := db.Copy(ctx, team.ID, anna.ID, "", ""); !errors.Is(err, ErrQuota) {
			t.Errorf("%s: a copy of the place past the limit: %v", name, err)
		}
		if tools := must(db.Tools(ctx, team.ID, anna.ID)); len(tools) != 1 || used() != before {
			t.Errorf("%s: what was refused stays: %d tools, %d bytes more", name, len(tools), used()-before)
		}
		limit(size)
		if _, err := db.PutTool(ctx, anna.ID, toolIn(team.ID, "passt-"+strconv.Itoa(n), n)); err != nil {
			t.Errorf("%s: a tool within the limit: %v", name, err)
		}
		for _, tool := range must(db.Tools(ctx, team.ID, anna.ID)) {
			if tool.Name != "rechner" {
				if err := db.DeleteTool(ctx, tool.ID, anna.ID); err != nil {
					t.Fatal(err)
				}
			}
		}
		limit(-1)
		n++
	}
	// With the history full, the next version replaces the oldest: no room more than before is needed.
	for i := range MaxToolVersions {
		must(db.PutTool(ctx, anna.ID, toolIn(team.ID, "voll", 10+i)))
	}
	ways["the hoster"](0)
	if _, err := db.PutTool(ctx, anna.ID, toolIn(team.ID, "voll", 30)); err != nil {
		t.Errorf("a version in place of the oldest: %v", err)
	}
}
