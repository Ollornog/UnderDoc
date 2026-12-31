// SPDX-License-Identifier: MIT

package web

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/files"
	"github.com/Ollornog/UnderDoc/internal/search"
	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// A file and an attachment of another tenant never reach the model (T-165), from an index that finds them. They belong
// to an account of the same ID as anna's, so no right keeps them from her: only the separation of the tenants does.
func TestAnAnswerNeverReadsTheFilesOfAnotherTenant(t *testing.T) {
	s := withAIFiles(t)
	if _, err := s.db.CreateTenant(inMain(), "acme", "Acme"); err != nil {
		t.Fatal(err)
	}
	ctx := tenant.With(context.Background(), "acme")
	twin := account.User{ID: "1007", Login: "anna", Name: "Anna of Acme"}
	if err := s.db.SeeAccount(ctx, twin); err != nil {
		t.Fatal(err)
	}
	team, err := s.db.CreateCollection(ctx, twin, "Acme titleforeign", "")
	if err != nil {
		t.Fatal(err)
	}
	page, err := s.db.CreatePage(ctx, twin, "Plans titleforeign", team.ID)
	if err != nil {
		t.Fatal(err)
	}
	// upload puts a file into a folder or an attachment onto a page of acme, with the text named.
	upload := func(target db.UploadTarget, name, text string) db.Finished {
		t.Helper()
		up, err := s.db.StartUpload(ctx, twin.ID, target, name, int64(len(text)))
		if err != nil {
			t.Fatal(err)
		}
		if err := s.db.Received(ctx, up.ID, twin.ID, 0, int64(len(text))); err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256([]byte(text))
		sha := hex.EncodeToString(sum[:])
		done, err := s.db.FinishUpload(ctx, up.ID, twin.ID, sha, int64(len(text)), "text/plain", func() error { return nil })
		if err != nil {
			t.Fatal(err)
		}
		job := db.TextJob{Blob: sha, Way: files.TextServer, Account: twin.ID, ContentType: "text/plain"}
		if err := s.db.FinishTextJob(ctx, job, files.TextServer, text, nil); err != nil {
			t.Fatal(err)
		}
		return done
	}
	folder, err := s.db.CreateFileCollection(ctx, twin, "Acme files")
	if err != nil {
		t.Fatal(err)
	}
	file := upload(db.UploadTarget{Parent: folder.ID}, "titleforeign-file.txt", "Acme file, markerforeignfile.").File.ID
	summary := "Acme summary, markerforeignsummary."
	if _, err := s.db.SetFileNotes(ctx, file, twin.ID, db.NotesChange{Summary: &summary}); err != nil {
		t.Fatal(err)
	}
	attached := upload(db.UploadTarget{Page: page.ID}, "titleforeign-att.txt", "Acme attachment, markerforeignatt.")
	wants := []db.AIFileWant{{Object: file}, {Object: page.ID, Name: "titleforeign-att.txt"}}
	// In acme they are there, so it is nothing but the tenant that keeps them from Main.
	got, err := s.db.AIFiles(ctx, wants, twin.ID)
	if err != nil || len(got) != 2 || got[0].Summary == "" || got[1].Attachment != attached.Attachment {
		t.Fatalf("in acme: %+v %v", got, err)
	}
	if got, err := s.db.AIFiles(inMain(), wants, twin.ID); err != nil || len(got) != 0 {
		t.Errorf("from Main: %+v %v", got, err)
	}

	own := s.file(`"parent":"`+s.files.root(nil, db.RootTenant).ID+`"`, "own.txt", "Our plan, markerown.")
	s.model.Reply = obedient
	s.engine.setDocs(fileDoc(own), fileDoc(file), fieldDoc(file, search.HeadingSummary), attachmentDoc(page.ID, "titleforeign-att.txt", ""))
	code, answer, raw := s.ask("What is the plan?", nil)
	sent := s.model.Requests()
	if code != http.StatusOK || len(sent) != 1 || !strings.Contains(sent[0].Body, "markerown") || len(answer.Sources) != 1 {
		t.Fatalf("anna: %d %s", code, raw)
	}
	for _, word := range []string{"markerforeign", "titleforeign", file, page.ID} {
		if strings.Contains(sent[0].Body, word) || strings.Contains(raw, word) {
			t.Errorf("anna: %s of another tenant reached the model or the answer", word)
		}
	}
}
