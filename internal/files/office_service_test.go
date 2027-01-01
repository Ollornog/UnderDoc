// SPDX-License-Identifier: MIT

//go:build office

package files

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// TestTheOfficeModuleConverts sends a real spreadsheet through a real Gotenberg the way the preview does, and reads the
// text of the PDF it answers with. scripts/check-services.sh starts the Gotenberg of deploy/compose.yml and names it in
// UNDERDOC_TEST_OFFICE_URL; without it this test fails, because a skipped test is not a green one.
func TestTheOfficeModuleConverts(t *testing.T) {
	url := os.Getenv("UNDERDOC_TEST_OFFICE_URL")
	if url == "" {
		t.Fatal("UNDERDOC_TEST_OFFICE_URL is not set: run scripts/check-services.sh")
	}
	in, err := os.ReadFile(filepath.Join("..", "sheet", "testdata", "budget.xlsx"))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	var out bytes.Buffer
	xlsx := "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	if err := (Gotenberg{URL: url}).ToPDF(ctx, bytes.NewReader(in), xlsx, &out); err != nil {
		t.Fatalf("the office module does not convert: %v", err)
	}
	if !bytes.HasPrefix(out.Bytes(), []byte("%PDF-")) {
		t.Fatalf("the answer is not a PDF: %.40q", out.String())
	}
	text, err := ServerText(ctx, bytes.NewReader(out.Bytes()), int64(out.Len()), "application/pdf")
	if err != nil {
		t.Fatalf("the PDF has no text: %v", err)
	}
	for _, want := range []string{"Rent", "Coffee"} {
		if !strings.Contains(text, want) {
			t.Errorf("the PDF does not show %q: %.200q", want, text)
		}
	}
}

// TestTheOfficeModulePrintsAPage sends one HTML document through Gotenberg's Chromium the way a page is saved as PDF
// (ADR-37) and reads the text of the PDF. A picture with an address outside is not loaded: the Content Security Policy of
// the page forbids it, and Gotenberg allows Chromium local files only; the PDF still comes.
func TestTheOfficeModulePrintsAPage(t *testing.T) {
	url := os.Getenv("UNDERDOC_TEST_OFFICE_URL")
	if url == "" {
		t.Fatal("UNDERDOC_TEST_OFFICE_URL is not set: run scripts/check-services.sh")
	}
	page := `<!doctype html><html><head><meta charset="utf-8"><meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'">` +
		`<style>table{border-collapse:collapse}td{border:1px solid #000}</style></head><body><h1>Network plan</h1>` +
		`<table><tr><td>Router</td><td>9100</td></tr></table><img src="http://192.0.2.1/x.png" alt=""></body></html>`
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	var out bytes.Buffer
	if err := (Gotenberg{URL: url}).HTMLToPDF(ctx, []byte(page), &out); err != nil {
		t.Fatalf("the office module does not print: %v", err)
	}
	if !bytes.HasPrefix(out.Bytes(), []byte("%PDF-")) {
		t.Fatalf("the answer is not a PDF: %.40q", out.String())
	}
	text, err := ServerText(ctx, bytes.NewReader(out.Bytes()), int64(out.Len()), "application/pdf")
	if err != nil {
		t.Fatalf("the PDF has no text: %v", err)
	}
	for _, want := range []string{"Network plan", "Router", "9100"} {
		if !strings.Contains(text, want) {
			t.Errorf("the PDF does not show %q: %.200q", want, text)
		}
	}
}

// TestTheOfficeModulePrintsAFolder sends the pages of a folder as one HTML document the way a folder is saved as PDF
// (T-209): each page an article that begins a new sheet. The PDF shows them in their order, one sheet each.
func TestTheOfficeModulePrintsAFolder(t *testing.T) {
	url := os.Getenv("UNDERDOC_TEST_OFFICE_URL")
	if url == "" {
		t.Fatal("UNDERDOC_TEST_OFFICE_URL is not set: run scripts/check-services.sh")
	}
	var page strings.Builder
	page.WriteString(`<!doctype html><html><head><meta charset="utf-8"><meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'">` +
		`<style>[data-print-page]+[data-print-page]{break-before:page}</style></head><body>`)
	words := []string{"Charlie", "Inner", "Alpha"}
	for _, w := range words {
		page.WriteString(`<article data-print-page><h1>` + w + `</h1><p>` + w + `body</p></article>`)
	}
	page.WriteString(`</body></html>`)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	var out bytes.Buffer
	if err := (Gotenberg{URL: url}).HTMLToPDF(ctx, []byte(page.String()), &out); err != nil {
		t.Fatalf("the office module does not print: %v", err)
	}
	if n := len(sheet.FindAll(out.Bytes(), -1)); n != len(words) {
		t.Errorf("the PDF has %d sheets, want %d", n, len(words))
	}
	text, err := ServerText(ctx, bytes.NewReader(out.Bytes()), int64(out.Len()), "application/pdf")
	if err != nil {
		t.Fatalf("the PDF has no text: %v", err)
	}
	last := -1
	for _, w := range words {
		at := strings.Index(text, w+"body")
		if at <= last {
			t.Errorf("%s is not in its place: %.300q", w, text)
		}
		last = at
	}
}

// sheet finds the page objects of a PDF as Chromium writes them.
var sheet = regexp.MustCompile(`/Type\s*/Page\b[^s]`)
