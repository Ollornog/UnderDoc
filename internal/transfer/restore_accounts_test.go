// SPDX-License-Identifier: MIT

package transfer

import (
	"context"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// TestRestoreFindsOneAccountPerLogin: a login is unique only among local accounts; two accounts of the gate may share
// one (review of T-75). A restore finds the account of each login of the backup once, for owners, groups and private
// notes alike: by the lasting ID of the gate where the backup names one, else by a login one account alone has. A login
// without such an ID that names two accounts here names neither: the warnings say so, it goes into no group and its
// private notes stay out. An ID whose account has another login here gives it nothing.
func TestRestoreFindsOneAccountPerLogin(t *testing.T) {
	ctx := tenant.With(context.Background(), tenant.Main)
	admin := db.Actor{ID: anna.ID, Admin: true}
	backup := func(t *testing.T, lisa account.User, others ...account.User) fstest.MapFS {
		first := open(t)
		see(t, first, lisa)
		for _, u := range others {
			see(t, first, u)
		}
		team := must[db.Group](t)(first.CreateGroup(ctx, admin, "Team", "", ""))
		lisaID := idOf(t, first, lisa.RemoteID, lisa.ID)
		if err := first.SetMember(ctx, admin, team.ID, lisaID, true); err != nil {
			t.Fatal(err)
		}
		for _, o := range must[[]db.Object](t)(first.Collections(ctx, lisaID)) {
			if o.Private {
				diary := must[db.Object](t)(first.CreatePage(ctx, account.User{ID: lisaID, Login: "lisa"}, "Diary", o.ID))
				if _, err := first.AddBlock(ctx, diary.ID, lisaID, "", "dear diary"); err != nil {
					t.Fatal(err)
				}
			}
		}
		shared(t, first, anna, "Shared")
		return backupFS(t, first, true)
	}
	// restore gives where lisa of the backup went: her place in Team and her private notes, "" for none.
	// writer is the account of the versions of her diary, "" where none.
	var writer string
	restore := func(t *testing.T, files fstest.MapFS, here ...account.User) (string, string, []string) {
		writer = ""
		second := open(t)
		for i, u := range here {
			see(t, second, u)
			here[i].ID = idOf(t, second, u.RemoteID, u.ID)
		}
		done, err := Restore(ctx, second, files, "anna")
		if err != nil {
			t.Fatal(err)
		}
		team := ""
		for _, g := range must[[]db.Group](t)(second.Groups(ctx)) {
			if g.Name == "Team" && g.Source == db.GroupLocal {
				members := must[[]db.Member](t)(second.GroupMembers(ctx, g.ID))
				if len(members) > 1 {
					t.Fatalf("Team holds %v", members)
				} else if len(members) == 1 {
					team = members[0].ID
				}
			}
		}
		diary := ""
		for _, u := range here {
			for _, o := range must[[]db.Object](t)(second.Collections(ctx, u.ID)) {
				if o.Private && o.Owner == u.ID {
					for _, k := range must[[]db.Object](t)(second.Children(ctx, o.ID, u.ID)) {
						if k.Title == "Diary" {
							diary = u.ID
							for _, a := range must[[]db.BlockAuthor](t)(second.BlockAuthors(ctx, k.ID)) {
								writer = a.Account
							}
						}
					}
				}
			}
		}
		return team, diary, done.Warnings
	}
	t.Run("a login two accounts share names neither", func(t *testing.T) {
		files := backup(t, account.User{ID: "u-lisa", Login: "lisa", Name: "Lisa"})
		older := account.User{ID: "u-zz-lisa", Login: "lisa", Name: "Lisa Z", RemoteID: "901"}
		newer := account.User{ID: "u-aa-lisa", Login: "lisa", Name: "Lisa A", RemoteID: "902"}
		team, diary, warnings := restore(t, files, older, newer)
		if team != "" || diary != "" || !slices.ContainsFunc(warnings, func(w string) bool { return strings.Contains(w, "the login lisa names 2 accounts here") }) {
			t.Errorf("Team %q, private notes %q, warnings %q", team, diary, warnings)
		}
	})
	t.Run("the ID of the gate finds the one", func(t *testing.T) {
		files := backup(t, account.User{ID: "903", Login: "lisa", Name: "Lisa", RemoteID: "903"})
		other := account.User{ID: "u-aa-lisa", Login: "lisa", Name: "Lisa A", RemoteID: "902"}
		same := account.User{ID: "u-zz-lisa", Login: "lisa", Name: "Lisa Z", RemoteID: "903"}
		team, diary, warnings := restore(t, files, other, same)
		if team == "" || diary != team || writer != team || team == "u-aa-lisa" || team == "902" {
			t.Errorf("Team %q, private notes %q, want the account of 903 (warnings %q)", team, diary, warnings)
		}
	})
	t.Run("a login two accounts of the backup share names neither", func(t *testing.T) {
		files := backup(t, account.User{ID: "905", Login: "lisa", Name: "Lisa", RemoteID: "905"}, account.User{ID: "906", Login: "lisa", Name: "Lisa B", RemoteID: "906"})
		team, diary, warnings := restore(t, files, account.User{ID: "905", Login: "lisa", Name: "Lisa", RemoteID: "905"})
		if team != "" || diary != "" || !slices.ContainsFunc(warnings, func(w string) bool { return strings.Contains(w, "the backup has 2 accounts with the login lisa") }) {
			t.Errorf("Team %q, private notes %q, warnings %q", team, diary, warnings)
		}
	})
	t.Run("--owner names one account", func(t *testing.T) {
		files := backup(t, account.User{ID: "u-lisa", Login: "lisa", Name: "Lisa"})
		second := open(t)
		see(t, second, account.User{ID: "904", Login: "anna", Name: "Anna of the gate", RemoteID: "904"})
		if _, err := Restore(ctx, second, files, "anna"); err == nil || !strings.Contains(err.Error(), "--owner") {
			t.Errorf("a restore for a login two accounts share: %v", err)
		}
		if _, err := second.ImportAll(ctx, "anna", db.ImportSet{Tops: []db.Top{{Title: "T", Node: &db.Node{Object: db.Object{Kind: db.KindCollection, Title: "T"}}}}}); err == nil {
			t.Error("an import for a login two accounts share")
		}
	})
	t.Run("an ID with another login gives nothing", func(t *testing.T) {
		files := backup(t, account.User{ID: "903", Login: "lisa", Name: "Lisa", RemoteID: "903"})
		renamed := account.User{ID: "u-lisa", Login: "elisabeth", Name: "Lisa", RemoteID: "903"}
		namesake := account.User{ID: "u-other", Login: "lisa", Name: "Other Lisa"}
		team, diary, warnings := restore(t, files, renamed, namesake)
		if team != "" || diary != "" || !slices.ContainsFunc(warnings, func(w string) bool { return strings.Contains(w, "has the login elisabeth here") }) {
			t.Errorf("Team %q, private notes %q, warnings %q", team, diary, warnings)
		}
	})
}

// idOf is the ID of the account bound to remote, or id for a local one.
func idOf(t *testing.T, database *db.DB, remote, id string) string {
	t.Helper()
	for _, a := range must[[]db.Account](t)(database.Accounts(tenant.With(context.Background(), tenant.Main))) {
		if remote != "" && a.RemoteID == remote || remote == "" && a.ID == id {
			return a.ID
		}
	}
	t.Fatalf("no account %q %q", remote, id)
	return ""
}

// see makes an account: of the gate where it has a lasting ID, else local.
func see(t *testing.T, database *db.DB, u account.User) {
	t.Helper()
	ctx := tenant.With(context.Background(), tenant.Main)
	var err error
	if u.RemoteID != "" {
		_, err = database.BindGate(ctx, u)
	} else {
		err = database.SeeAccount(ctx, u)
	}
	if err != nil {
		t.Fatal(err)
	}
}

// TestRestoreNamesWhatTheOrderLeavesOut: a directory at the root of a backup that its order does not name is no
// collection of it; the restore leaves it out and names it (review of T-75).
func TestRestoreNamesWhatTheOrderLeavesOut(t *testing.T) {
	ctx := tenant.With(context.Background(), tenant.Main)
	first := open(t)
	shared(t, first, anna, "Shared")
	files := backupFS(t, first, true)
	files["Stray/.underdoc.yaml"] = &fstest.MapFile{Data: []byte("kind: collection\ntitle: Stray\n")}
	files["Stray/Page.md"] = &fstest.MapFile{Data: []byte("text\n")}
	done, err := Restore(ctx, open(t), files, "anna")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(done.Warnings, func(w string) bool { return strings.HasPrefix(w, "Stray: the order of") }) ||
		slices.ContainsFunc(done.Warnings, func(w string) bool { return strings.HasPrefix(w, PrivateDir+":") || strings.HasPrefix(w, "Shared:") }) {
		t.Errorf("warnings %q", done.Warnings)
	}
}
