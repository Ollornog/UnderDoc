// SPDX-License-Identifier: MIT

package web

import (
	"context"
	"net/http"
	"strconv"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/db/pgtest"
)

// TestTheInboxThroughTheAPI (T-97): anna's inbox names the proposal of her key with its counts; a key, an agent and a
// request from another site get 403, and only anna marks a notice of hers as read.
func TestTheInboxThroughTheAPI(t *testing.T) {
	url := pgtest.URL(t)
	database, err := db.Open(t.Context(), url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(database.Close)
	raw, err := pgx.Connect(t.Context(), url.Migrate)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = raw.Close(context.Background()) })
	s := reviewedOn(t, newSite(t, Options{DB: database}, sample))
	key := map[string]string{"Remote-Auth": "apikey", "Sec-Fetch-Site": "same-origin"}
	if got := s.send(http.MethodPut, "/api/pages/"+s.guide+"/blocks/"+s.blocks[1], `{"md":"1. Open the backup of last night."}`, key); got.Code != http.StatusAccepted {
		t.Fatalf("a key's edit waits = %d %s", got.Code, got.Body.String())
	}
	in := decode[apiInbox](t, s.get("/api/inbox"))
	if len(in.Proposals) != 1 || in.Proposals[0].Object != s.guide || in.Proposals[0].Op != "block" || in.Counts.Proposals != 1 {
		t.Fatalf("anna's inbox: %+v", in)
	}
	for name, headers := range map[string]map[string]string{"anna's agent": merged2(annasAgent, sameSite), "anna's key": key} {
		if got := s.send(http.MethodGet, "/api/inbox", "", headers); got.Code != http.StatusForbidden {
			t.Errorf("%s reads the inbox = %d %s", name, got.Code, got.Body.String())
		}
	}
	// The state names the inbox for anna in the browser, never for her key or her agent.
	if st := decode[apiState](t, s.get("/api/state")); !st.User.Inbox {
		t.Error("anna's state names no inbox")
	}
	for name, headers := range map[string]map[string]string{"anna's agent": merged2(annasAgent, sameSite), "anna's key": key} {
		if st := decode[apiState](t, s.send(http.MethodGet, "/api/state", "", headers)); st.User.Inbox {
			t.Errorf("%s has an inbox in the state", name)
		}
	}
	// The old list of notices answers a person in the browser alone too.
	for name, headers := range map[string]map[string]string{"anna's agent": merged2(annasAgent, sameSite), "anna's key": key} {
		if got := s.send(http.MethodGet, "/api/notices", "", headers); got.Code != http.StatusForbidden {
			t.Errorf("%s lists the notices = %d %s", name, got.Code, got.Body.String())
		}
	}
	var notice int64
	// A notice as the deletion of an embedded block leaves it (TestTheEndOfSomethingInUse), for anna about her guide.
	if err := raw.QueryRow(t.Context(), "INSERT INTO notices (tenant, account, kind, page, ref, by) VALUES ('main', $1, 'copy', $2, 'Plan', $1) RETURNING id",
		"1007", s.guide).Scan(&notice); err != nil {
		t.Fatal(err)
	}
	read := "/api/inbox/notices/" + strconv.FormatInt(notice, 10) + "/read"
	for name, headers := range map[string]map[string]string{"anna's key": key, "from another site": {"Sec-Fetch-Site": "cross-site"}} {
		if got := s.send(http.MethodPost, read, "", headers); got.Code != http.StatusForbidden {
			t.Errorf("%s marks a notice = %d %s", name, got.Code, got.Body.String())
		}
	}
	if in := decode[apiInbox](t, s.get("/api/inbox")); in.Counts.Unread != 1 || len(in.Notices) != 1 || in.Notices[0].Read {
		t.Fatalf("an unread notice: %+v", in.Notices)
	}
	if got := decode[[]apiNotice](t, s.get("/api/notices")); len(got) != 1 || got[0].ID != notice {
		t.Errorf("anna's notices: %+v", got)
	}
	if got := s.send(http.MethodPost, read, "", sameSite); got.Code != http.StatusOK {
		t.Fatalf("anna marks it = %d %s", got.Code, got.Body.String())
	}
	if in := decode[apiInbox](t, s.get("/api/inbox")); in.Counts.Unread != 0 || !in.Notices[0].Read {
		t.Errorf("read: %+v", in.Notices)
	}
}
