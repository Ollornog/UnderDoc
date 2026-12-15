// SPDX-License-Identifier: MIT

package db

import (
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"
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
