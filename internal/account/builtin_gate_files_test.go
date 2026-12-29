// SPDX-License-Identifier: MIT

//go:build gate

package account_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"testing"
)

// TestTheBuiltInGateKeepsAFileInAFreshVolume: the content store lies in the image's folder for it (/var/lib/underdoc),
// and a fresh volume there takes over its owner from the image (T-132). A person uploads a file through Caddy into the
// stack's fresh volume and reads it back; with a folder of the image that UnderDoc's user does not own, the upload fails.
func TestTheBuiltInGateKeepsAFileInAFreshVolume(t *testing.T) {
	s := builtInGate(t)
	b := s.withSession("lead")
	wiki := "https://" + wikiHost
	do := func(method, target string, body []byte, header map[string]string) answer {
		t.Helper()
		req, err := http.NewRequest(method, wiki+target, bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Sec-Fetch-Site", "same-origin")
		for k, v := range header {
			req.Header.Set(k, v)
		}
		resp, err := b.Do(req)
		if err != nil {
			t.Fatalf("%s %s: %v", method, target, err)
		}
		defer func() { _ = resp.Body.Close() }()
		raw, _ := io.ReadAll(resp.Body)
		return answer{status: resp.StatusCode, url: resp.Request.URL, body: string(raw), header: resp.Header}
	}
	var roots struct {
		Roots []struct {
			ID   string `json:"id"`
			Role string `json:"role"`
		} `json:"roots"`
	}
	a := do(http.MethodGet, "/api/files", nil, nil)
	if a.status != http.StatusOK || a.url.Host != wikiHost || json.Unmarshal([]byte(a.body), &roots) != nil {
		t.Fatalf("the files of lead: %d at %s: %.300s", a.status, a.url, a.body)
	}
	mine := ""
	for _, r := range roots.Roots {
		if r.Role == "user" {
			mine = r.ID
		}
	}
	if mine == "" {
		t.Fatalf("lead has no files of their own: %.300s", a.body)
	}
	content := []byte("a file in a fresh volume\n")
	a = do(http.MethodPost, "/api/uploads", fmt.Appendf(nil, `{"parent":%q,"name":"fresh.txt","size":%d}`, mine, len(content)),
		map[string]string{"Content-Type": "application/json"})
	var upload struct {
		ID string `json:"id"`
	}
	if a.status != http.StatusCreated || json.Unmarshal([]byte(a.body), &upload) != nil || upload.ID == "" {
		t.Fatalf("the upload does not start: %d %.300s", a.status, a.body)
	}
	if a = do(http.MethodPatch, "/api/uploads/"+upload.ID, content, map[string]string{"Upload-Offset": "0"}); a.status != http.StatusOK {
		t.Fatalf("the chunk is not stored: %d %.300s", a.status, a.body)
	}
	a = do(http.MethodPost, "/api/uploads/"+upload.ID+"/finish", nil, nil)
	var file struct {
		ID string `json:"id"`
	}
	if a.status >= 300 || json.Unmarshal([]byte(a.body), &file) != nil || file.ID == "" {
		t.Fatalf("the file is not made: %d %.300s", a.status, a.body)
	}
	if a = do(http.MethodGet, "/api/files/"+file.ID+"/content", nil, nil); a.status != http.StatusOK || a.body != string(content) {
		t.Errorf("the file read back: %d %q", a.status, a.body)
	}
}
