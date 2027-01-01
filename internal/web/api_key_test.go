// SPDX-License-Identifier: MIT

package web

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	tinysesam "github.com/Ollornog/TinySesam/clients/go"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/account/gatetest"
	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/db/pgtest"
	"github.com/Ollornog/UnderDoc/internal/store"
)

// signedInAs are the headers of anna as the gate sends them for a request signed in this way, with nothing a browser adds.
func signedInAs(auth string, more map[string]string) map[string]string {
	return merged2(map[string]string{"Remote-Auth": auth}, more)
}

// program sends a request as a script does: no Origin, no Sec-Fetch-Site and no cookie but those given.
func (s *filesSite) program(method, target, body string, headers map[string]string) *httptest.ResponseRecorder {
	s.t.Helper()
	return s.send(method, target, body, headers)
}

// A script with an API key uploads a file with the three calls, without an Origin (B-58). The gate takes the key out
// before UnderDoc sees the request, so only the kind of sign-in the gate checked says how it came.
func TestAProgramWithAKeyChangesWithoutAnOrigin(t *testing.T) {
	s := withFiles(t)
	mine := s.root(nil, db.RootUser)
	start := fmt.Sprintf(`{"parent":%q,"name":"script.txt","size":5}`, mine.ID)

	for _, auth := range []string{"apikey", "oauth"} {
		t.Run(auth, func(t *testing.T) {
			got := s.program(http.MethodPost, "/api/uploads", start, signedInAs(auth, nil))
			if got.Code != http.StatusCreated {
				t.Fatalf("start = %d %s", got.Code, got.Body)
			}
			u := decode[apiUpload](t, got)
			got = s.program(http.MethodPatch, "/api/uploads/"+u.ID, "hello", signedInAs(auth, map[string]string{"Upload-Offset": "0"}))
			if got.Code != http.StatusOK {
				t.Fatalf("chunk = %d %s", got.Code, got.Body)
			}
			if got = s.program(http.MethodPost, "/api/uploads/"+u.ID+"/finish", "", signedInAs(auth, nil)); got.Code != http.StatusCreated {
				t.Errorf("finish = %d %s", got.Code, got.Body)
			}
		})
	}

	// A proxy of its own may pass the key on, and an empty Cookie is what is left of the gate's after it is taken out.
	passed := signedInAs("apikey", map[string]string{"Authorization": "Bearer example", "Cookie": ""})
	if got := s.program(http.MethodPost, "/api/uploads", start, passed); got.Code != http.StatusCreated {
		t.Errorf("a key passed on, with an empty Cookie = %d %s", got.Code, got.Body)
	}
}

// Everything a browser can send along on its own, or that names where it comes from, stays under the check of the origin.
func TestAChangeFromElsewhereStaysRefused(t *testing.T) {
	s := withFiles(t)
	mine := s.root(nil, db.RootUser)
	start := fmt.Sprintf(`{"parent":%q,"name":"script.txt","size":5}`, mine.ID)
	bearer := map[string]string{"Authorization": "Bearer example"}
	cookie := map[string]string{"Cookie": "session=1"}
	foreign := map[string]string{"Origin": "https://evil.example.org"}

	for name, headers := range map[string]map[string]string{
		"a session, its cookie taken out by the gate": signedInAs("session", nil),
		"a session with a cookie":                     signedInAs("session", cookie),
		"a session with a cookie and a key":           signedInAs("session", merged2(cookie, bearer)),
		"a session with a Bearer header alone":        signedInAs("session", bearer),
		"a session of another origin, with a cookie":  signedInAs("session", merged2(cookie, foreign)),
		"an app password, which a browser sends":      signedInAs("app-password", nil),
		"no kind of sign-in":                          signedInAs("", bearer),
		"an unknown kind of sign-in":                  signedInAs("basic", bearer),
		"a key with a cookie":                         signedInAs("apikey", cookie),
		"a key with a cookie and Bearer":              signedInAs("apikey", merged2(cookie, bearer)),
		"a key of another origin":                     signedInAs("apikey", foreign),
		"a key of the origin null":                    signedInAs("apikey", map[string]string{"Origin": "null"}),
		"a key from another site":                     signedInAs("apikey", map[string]string{"Sec-Fetch-Site": "cross-site"}),
		"a key from a site beside this one":           signedInAs("apikey", map[string]string{"Sec-Fetch-Site": "same-site"}),
		"a key a browser was told to use by hand":     signedInAs("apikey", map[string]string{"Sec-Fetch-Site": "none"}),
		"a key with a Sec-Fetch-Site nobody knows":    signedInAs("apikey", map[string]string{"Sec-Fetch-Site": "elsewhere"}),
	} {
		if got := s.program(http.MethodPost, "/api/uploads", start, headers); got.Code != http.StatusForbidden {
			t.Errorf("%s = %d %s", name, got.Code, got.Body)
		}
		// Reading never asked for an origin.
		if got := s.program(http.MethodGet, "/api/files", "", headers); got.Code != http.StatusOK {
			t.Errorf("%s reads = %d %s", name, got.Code, got.Body)
		}
	}

	// A cookie counts in whichever Cookie header it comes, not only in the first.
	request := httptest.NewRequest(http.MethodPost, "/api/uploads", strings.NewReader(start))
	for name, value := range merged2(gateHeaders, signedInAs("apikey", nil)) {
		request.Header.Set(name, value)
	}
	request.Header.Add("Cookie", "")
	request.Header.Add("Cookie", "session=1")
	got := httptest.NewRecorder()
	s.http.ServeHTTP(got, request)
	if got.Code != http.StatusForbidden {
		t.Errorf("a key with a cookie in a second Cookie header = %d %s", got.Code, got.Body)
	}
}

// In signed mode, as the built-in gate runs, the kind of sign-in is what the gate signed: a Remote-Auth beside it that
// says a key counts for nothing.
func TestAProgramIsWhatTheGateSigned(t *testing.T) {
	database, err := db.Open(context.Background(), pgtest.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(database.Close)
	files, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	gate := gateOf(t, account.GateConfig{Mode: account.GateSigned, Issuer: gatetest.Issuer, Audience: gatetest.Audience,
		Keys: []string{gatetest.PublicKey()}})
	s := &filesSite{site: newSite(t, Options{DB: database, Store: files, GateClient: gate}, sample), db: database, store: files}

	// passed are the headers of anna as the gate's proxy passes them on, signed as claim says and named as header says.
	passed := func(claim, header string) map[string]string {
		token := gatetest.Identity("1007", map[string]any{"ts_user": "anna", "ts_name": "Anna Berg",
			"ts_email": "anna@example.com", "ts_groups": gateHeaders["Remote-Groups"], "ts_auth": claim})
		return signedInAs(header, map[string]string{tinysesam.DefaultIdentityHeader: token})
	}
	start := fmt.Sprintf(`{"parent":%q,"name":"script.txt","size":5}`, s.root(passed("apikey", "apikey"), db.RootUser).ID)

	if got := s.program(http.MethodPost, "/api/uploads", start, passed("apikey", "apikey")); got.Code != http.StatusCreated {
		t.Errorf("a signed key = %d %s", got.Code, got.Body)
	}
	if got := s.program(http.MethodPost, "/api/uploads", start, passed("session", "apikey")); got.Code != http.StatusForbidden {
		t.Errorf("a signed session beside a header that says key = %d %s", got.Code, got.Body)
	}
	if got := s.program(http.MethodPost, "/api/uploads", start, passed("session", "session")); got.Code != http.StatusForbidden {
		t.Errorf("a signed session without an origin = %d %s", got.Code, got.Body)
	}
}
