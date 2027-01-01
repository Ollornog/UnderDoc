// SPDX-License-Identifier: MIT

package web

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/db"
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
		"a key from another site":                     signedInAs("apikey", map[string]string{"Sec-Fetch-Site": "cross-site"}),
	} {
		if got := s.program(http.MethodPost, "/api/uploads", start, headers); got.Code != http.StatusForbidden {
			t.Errorf("%s = %d %s", name, got.Code, got.Body)
		}
		// Reading never asked for an origin.
		if got := s.program(http.MethodGet, "/api/files", "", headers); got.Code != http.StatusOK {
			t.Errorf("%s reads = %d %s", name, got.Code, got.Body)
		}
	}
}
