// SPDX-License-Identifier: MIT

package files

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestAPageGoesToChromium: a page saved as PDF (ADR-37) goes to Gotenberg's route of Chromium as index.html, the one
// file that route takes as the page, and the answer is passed on, at most MaxPDF bytes; an error of the service is one.
func TestAPageGoesToChromium(t *testing.T) {
	var path, name, body string
	status := http.StatusOK
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		if f, h, err := r.FormFile("files"); err == nil {
			name = h.Filename
			b, _ := io.ReadAll(f)
			body = string(b)
		}
		w.WriteHeader(status)
		_, _ = io.WriteString(w, "%PDF-1.7 page")
	}))
	defer server.Close()
	var out bytes.Buffer
	if err := (Gotenberg{URL: server.URL + "/"}).HTMLToPDF(context.Background(), []byte("<h1>Plan</h1>"), &out); err != nil {
		t.Fatal(err)
	}
	if path != "/forms/chromium/convert/html" || name != "index.html" || body != "<h1>Plan</h1>" || out.String() != "%PDF-1.7 page" {
		t.Errorf("sent to %s as %s: %q, answered %q", path, name, body, out.String())
	}
	status = http.StatusServiceUnavailable
	if err := (Gotenberg{URL: server.URL}).HTMLToPDF(context.Background(), []byte("x"), io.Discard); err == nil || !strings.Contains(err.Error(), "503") {
		t.Errorf("an error of the service: %v", err)
	}
}
