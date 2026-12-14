// SPDX-License-Identifier: MIT

package web

import (
	"net/http"
	"strings"
	"testing"
)

// TestSourceKindsForTheForm: the form of the browser builds the fields of a kind from its settings (T-61), so the list of
// sources names them with the keys of the rest of the API; they came as Go's field names before.
func TestSourceKindsForTheForm(t *testing.T) {
	s := withSources(t, "documents,files,sources")
	got := s.getWith("/api/sources", merged2(gateHeaders, sameSite))
	if got.Code != http.StatusOK {
		t.Fatalf("the sources = %d", got.Code)
	}
	body := got.Body.String()
	for _, want := range []string{`"id":"records"`, `"settings":[{"name":"records","description":"`, `"required":true`, `"name":"url"`} {
		if !strings.Contains(body, want) {
			t.Errorf("the kinds lack %s: %s", want, body)
		}
	}
	if strings.Contains(body, `"Name"`) {
		t.Errorf("a key of Go in the answer: %s", body)
	}
}
