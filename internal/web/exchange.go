// SPDX-License-Identifier: MIT

package web

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"html"
	"io"
	"mime"
	"net/http"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/datapage"
	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/files"
	"github.com/Ollornog/UnderDoc/internal/id"
	"github.com/Ollornog/UnderDoc/internal/markdown"
	typed "github.com/Ollornog/UnderDoc/internal/plain"
	"github.com/Ollornog/UnderDoc/internal/route"
	"github.com/Ollornog/UnderDoc/internal/vault"
	"github.com/Ollornog/gridport"
)

// Data exchange (ADR-37, T-14): every table that shows downloads as CSV, XLSX or ODS with what its reader may read and
// values only; a page saves as PDF through the Office module; a foreign table becomes a new page of Markdown tables.
// Nothing of rights goes out or comes in.

// exportRows is the most rows a data table of a page downloads with: all a page would show and far more, but bounded,
// since a column of an outside system asks for each row.
const exportRows = 50_000

// tableFormats are the formats a table downloads as, by the value of ?format=.
var tableFormats = map[string]struct{ ext, contentType string }{
	"csv":  {".csv", "text/csv; charset=utf-8"},
	"xlsx": {".xlsx", gridport.TypeXLSX},
	"ods":  {".ods", gridport.TypeODS},
}

// tableFormat reads ?format=, CSV without it.
func tableFormat(r *http.Request) (string, bool) {
	f := strings.ToLower(r.URL.Query().Get("format"))
	if f == "" {
		f = "csv"
	}
	_, ok := tableFormats[f]
	return f, ok
}

// sendTable writes a workbook of one sheet in a format as a download named name (without extension).
func sendTable(w http.ResponseWriter, wb *gridport.Workbook, format, name string, l gridport.Lang) error {
	var out bytes.Buffer
	var err error
	switch format {
	case "xlsx":
		err = gridport.WriteXLSX(&out, wb)
	case "ods":
		err = gridport.WriteODS(&out, wb, l)
	default:
		s := &wb.Sheets[0]
		if used := s.Used(); used.R2 > 0 {
			err = gridport.WriteCSV(&out, wb, s, gridport.Rect{R1: 1, C1: 1, R2: used.R2, C2: used.C2})
		}
	}
	if err != nil {
		return err
	}
	header := w.Header()
	header.Set("Content-Type", tableFormats[format].contentType)
	header.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": fileName(name) + tableFormats[format].ext}))
	header.Set("Content-Security-Policy", fileCSP)
	header.Set("Cache-Control", "private, no-cache")
	header.Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(out.Bytes())
	return nil
}

// fileName makes a title a name a file system takes.
func fileName(title string) string {
	name := strings.TrimSpace(strings.Map(func(r rune) rune {
		if r < 0x20 || strings.ContainsRune(`<>:"/\|?*`, r) {
			return '_'
		}
		return r
	}, title))
	if name == "" {
		name = "table"
	}
	return name
}

// tooLarge answers a table beyond a limit of gridport in words.
func tooLarge(w http.ResponseWriter, err error) bool {
	var limit *gridport.LimitError
	if errors.As(err, &limit) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("the table is too large to download: more than %d %s; choose a smaller range", limit.Limit, limit.What)})
		return true
	}
	return false
}

// apiSheetExport sends a rectangle of a visible sheet of a file as CSV, XLSX or ODS: the visible cells only, values and
// number formats, nothing hidden (ADR-37). ?format= csv (the default), xlsx or ods.
func (h *handler) apiSheetExport(w http.ResponseWriter, r *http.Request) {
	format, ok := tableFormat(r)
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "format is csv, xlsx or ods"})
		return
	}
	if format == "csv" {
		h.apiSheetCSV(w, r)
		return
	}
	if !h.filesReady(w) {
		return
	}
	v, wb, err := h.fileWorkbook(r, r.PathValue("id"))
	if h.sheetFailed(w, err) {
		return
	}
	s, rect, problem := sheetRect(r, wb)
	if problem != "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": problem})
		return
	}
	part, err := wb.Extract(s, rect)
	if tooLarge(w, err) || h.failed(w, err, "export") {
		return
	}
	name := strings.TrimSuffix(v.Name, path.Ext(v.Name)) + " - " + s.Name
	if err := sendTable(w, part, format, name, gridport.LangOf(h.language(r))); tooLarge(w, err) || h.failed(w, err, "export") {
		return
	}
}

// apiBlockTable sends a table of a block of a page as CSV, XLSX or ODS (ADR-37): a data table as its reader would see
// it, all its rows up to exportRows, or the n-th Markdown table of the block (?n=, from 0), its cells as text. A
// password is written as markdown.PasswordCell, an embedded part as the text its reader may read.
func (h *handler) apiBlockTable(w http.ResponseWriter, r *http.Request) {
	if h.options.DB == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "this needs the database"})
		return
	}
	format, ok := tableFormat(r)
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "format is csv, xlsx or ods"})
		return
	}
	ctx := r.Context()
	user, _ := account.From(ctx)
	pageID, blockID := r.PathValue("id"), r.PathValue("block")
	// Blocks answers only for a page its reader may read.
	o, err := h.options.DB.Object(ctx, pageID, user.ID)
	if h.failed(w, err, "table") {
		return
	}
	blocks, err := h.options.DB.Blocks(ctx, pageID, user.ID)
	if h.failed(w, err, "table") {
		return
	}
	var body string
	found := false
	for _, b := range blocks {
		if b.ID == blockID {
			body, found = b.Body, true
		}
	}
	var rows [][]string
	name := o.Title
	if found && datapage.IsBlock(body) {
		spec, err := datapage.Parse(body)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		t := datapage.BuildWith(spec, h.dataReader(r, "en"), h.sourceFields(r, "en"), exportRows)
		if len(t.Head) > 0 {
			rows = append([][]string{t.Head}, t.Rows...)
		}
		if t.Title != "" {
			name = t.Title
		}
	} else if found {
		n, _ := strconv.Atoi(r.URL.Query().Get("n"))
		trail := []string{pageID, pageID + "#" + blockID}
		tables := markdown.Tables(body, func(ref string) string { return h.partText(r, ref, trail) })
		if n < 0 || n >= len(tables) {
			found = false
		} else {
			rows = tables[n]
		}
	}
	if !found {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "no such table"})
		return
	}
	h.noteOpen(r, o)
	wb, err := gridport.FromRows(name, rows)
	if tooLarge(w, err) || h.failed(w, err, "table") {
		return
	}
	if err := sendTable(w, wb, format, name, gridport.LangOf(h.language(r))); tooLarge(w, err) || h.failed(w, err, "table") {
		return
	}
}

// tags finds the markup of rendered HTML, for its text.
var tags = regexp.MustCompile(`<[^>]*>`)

// partText is the text of an embedded part as its reader may read it, or the words that say why it does not show.
func (h *handler) partText(r *http.Request, ref string, trail []string) string {
	a, ok := db.ParseAddress(ref)
	if !ok {
		return ""
	}
	var inner, why string
	if db.IsTableID(a.Block) {
		inner, _, why = h.inlineTable(r, a)
	} else {
		inner, _, why = h.embedded(r, a, trail)
	}
	if why != "" {
		return why
	}
	return strings.Join(strings.Fields(html.UnescapeString(tags.ReplaceAllString(inner, " "))), " ")
}

// --- A page as PDF

// pdfTime is how long the Office module may take for a page.
const pdfTime = 60 * time.Second

// printCSS is the style of a page printed on the server: plain, black on white, tables with lines.
const printCSS = `@page{size:A4;margin:18mm 16mm}body{font-family:"DejaVu Sans","Liberation Sans",Arial,sans-serif;font-size:10.5pt;line-height:1.45;color:#000;background:#fff}
h1{font-size:18pt;margin:0 0 4mm}h2{font-size:14pt;margin:6mm 0 2mm}h3{font-size:12pt;margin:5mm 0 2mm}
table{border-collapse:collapse;margin:3mm 0;width:auto;max-width:100%}th,td{border:0.5pt solid #777;padding:1mm 2mm;text-align:left;vertical-align:top}
th{background:#eee}td[data-type=number],th[data-type=number]{text-align:right}pre,code{font-family:"DejaVu Sans Mono",monospace;font-size:9pt}
pre{white-space:pre-wrap;border:0.5pt solid #ccc;padding:2mm}figure{margin:3mm 0}figcaption{font-size:9pt;color:#444}
.badge{border:0.5pt solid #777;border-radius:2mm;padding:0 1.5mm;font-size:8.5pt}.text-muted-foreground{color:#444}
[data-print-meta]{color:#444;font-size:9pt;margin-bottom:6mm}img{display:none}[data-print-page]+[data-print-page]{break-before:page}`

// noLoad keeps a printed page from loading anything: it holds no script and no address of a stylesheet or a picture,
// and Chromium is told so as well.
const noLoad = "default-src 'none'; style-src 'unsafe-inline'"

// images and their alternative texts, which a printed page names instead of loading them.
var (
	images = regexp.MustCompile(`(?is)<img\b[^>]*>`)
	altOf  = regexp.MustCompile(`(?is)\balt="([^"]*)"`)
	// Elements that load or run something never reach the converter: those with content each with its own end, then
	// what is left of their tags and the empty ones.
	loaderPairs = func() []*regexp.Regexp {
		var out []*regexp.Regexp
		for _, name := range []string{"script", "style", "iframe", "object", "video", "audio", "picture", "svg", "template"} {
			out = append(out, regexp.MustCompile(`(?is)<`+name+`\b[^>]*>.*?</`+name+`\s*>`))
		}
		return out
	}()
	loaderTags = regexp.MustCompile(`(?is)</?(?:script|style|iframe|object|embed|link|video|audio|source|track|picture|svg|template|base|meta|frame|frameset|applet|portal)\b[^>]*>`)
)

// printable is rendered HTML of a block without anything that loads or runs something; a picture is named by its
// alternative text instead. Rendered Markdown holds none of these (raw HTML is dropped), so this is the second wall,
// with the Content Security Policy of the page and the settings of Gotenberg.
func printable(rendered, lang string) string {
	for _, pair := range loaderPairs {
		rendered = pair.ReplaceAllString(rendered, "")
	}
	rendered = loaderTags.ReplaceAllString(rendered, "")
	return images.ReplaceAllStringFunc(rendered, func(img string) string {
		if m := altOf.FindStringSubmatch(img); m != nil && m[1] != "" {
			return `<span class="badge">` + translate(lang, "Picture: %s", m[1]) + `</span>` // the value is escaped already
		}
		return `<span class="badge">` + translate(lang, "Picture") + `</span>`
	})
}

// printHTML is a page as its reader sees it, as one HTML document that names nothing outside itself.
func (h *handler) printHTML(r *http.Request, o db.Object, blocks []db.Block) string {
	return printDocument(o.Title, h.printPage(r, o, blocks, time.Now().UTC().Format("2006-01-02")))
}

// printDocument wraps what is printed in the document that goes to the converter.
func printDocument(title, body string) string {
	return `<!doctype html><html><head><meta charset="utf-8"><meta http-equiv="Content-Security-Policy" content="` + noLoad + `">` +
		`<title>` + html.EscapeString(title) + `</title><style>` + printCSS + `</style></head><body>` + body + `</body></html>`
}

// What a printed page shows that is computed for its reader when it is printed (T-210): data tables, embedded blocks
// and parts, values of spreadsheets. Each is named by what the page shows of it; what the reader may not see shows only
// why, and is not named.
var (
	printedDataTable = regexp.MustCompile(`<figure data-datatable>(?:<figcaption class="font-semibold">([^<]*)</figcaption>)?`)
	printedEmbed     = regexp.MustCompile(`<figure class="editor-embed" data-ref="[^"]*">`)
	printedEmbedFrom = regexp.MustCompile(`<figcaption><a href="[^"]*">([^<]*)</a></figcaption></figure>`)
	printedPart      = regexp.MustCompile(`<span data-embed-part="[^"]*" title="([^"]*)">`)
)

// printPage is a page as its reader sees it, for a printed document: its title, where it is and when it changed, and
// its blocks. What was frozen for the print says so with the day, and the end
// of the page lists it, as the Markdown export does (T-210). The texts captured from the rendered HTML are escaped
// already.
func (h *handler) printPage(r *http.Request, o db.Object, blocks []db.Block, day string) string {
	lang := h.language(r)
	var b strings.Builder
	var named []string
	name := func(s string) {
		if !slices.Contains(named, s) {
			named = append(named, s)
		}
	}
	frozen := func(what string) string {
		return `<p class="text-muted-foreground" data-frozen>` + translate(lang, "Frozen data as of %s: %s", day, what) + `</p>`
	}
	b.WriteString(`<h1>` + html.EscapeString(o.Title) + `</h1>`)
	b.WriteString(`<p data-print-meta>` + html.EscapeString(route.Object(o.ID)) + ` · ` + html.EscapeString(o.Changed.In(time.UTC).Format("2006-01-02")) + `</p>`)
	for _, blk := range blocks {
		page := printable(h.render(r, blk.Body, []string{o.ID, o.ID + "#" + blk.ID}), lang)
		var here []string
		for _, m := range printedDataTable.FindAllStringSubmatch(page, -1) {
			here = append(here, translate(lang, "Data table: %s", cmp.Or(m[1], translate(lang, "untitled"))))
		}
		if printedEmbed.MatchString(page) {
			for _, m := range printedEmbedFrom.FindAllStringSubmatch(page, -1) {
				here = append(here, translate(lang, "Embedded: %s", m[1]))
			}
		}
		for _, m := range printedPart.FindAllStringSubmatch(page, -1) {
			here = append(here, translate(lang, "Embedded value: %s", m[1]))
		}
		b.WriteString(`<div>`)
		if len(here) > 0 {
			b.WriteString(frozen(strings.Join(slices.Compact(slices.Clone(here)), "; ")))
			for _, s := range here {
				name(s)
			}
		}
		b.WriteString(page + `</div>`)
	}
	if len(named) > 0 {
		b.WriteString(`<section data-frozen-list><p>` + translate(lang, "Embedded and frozen content on this page, as of %s:", day) + `</p><ul>`)
		for _, s := range named {
			b.WriteString(`<li>` + s + `</li>`)
		}
		b.WriteString(`</ul></section>`)
	}
	return b.String()
}

// apiPagePDF sends a page as PDF, made by the Office module (Gotenberg's Chromium) from the page as its reader sees it
// (ADR-37). Without a module that converts HTML it answers 404 and the browser prints.
func (h *handler) apiPagePDF(w http.ResponseWriter, r *http.Request) {
	conv, ok := h.options.Office.(files.HTMLConverter)
	if h.options.DB == nil || !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "a page saves as PDF with the Office module; print it from the browser instead"})
		return
	}
	ctx := r.Context()
	user, _ := account.From(ctx)
	// Blocks answers only for a page its reader may read.
	o, err := h.options.DB.Object(ctx, r.PathValue("id"), user.ID)
	if h.failed(w, err, "pdf") {
		return
	}
	blocks, err := h.options.DB.Blocks(ctx, o.ID, user.ID)
	if h.failed(w, err, "pdf") {
		return
	}
	h.noteOpen(r, o)
	page := h.printHTML(r, o, blocks)
	cctx, cancel := context.WithTimeout(ctx, pdfTime)
	defer cancel()
	var out bytes.Buffer
	if err := conv.HTMLToPDF(cctx, []byte(page), &out); err != nil {
		h.log.Warn("page not printed", "error", err.Error())
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "the Office module could not make the PDF now"})
		return
	}
	header := w.Header()
	header.Set("Content-Type", "application/pdf")
	header.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": fileName(o.Title) + ".pdf"}))
	header.Set("Content-Security-Policy", fileCSP)
	header.Set("Cache-Control", "private, no-cache")
	header.Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(out.Bytes())
}

// --- A folder as PDF

// folderPDFBytes is the most HTML a folder sends to the converter; folderPDFTime how long the converter may take.
var folderPDFBytes = 16 << 20

const folderPDFTime = 3 * pdfTime

// apiFolderPDF answers a collection, folder or page with everything below it as one PDF, in the order of the tree
// (T-209): each page as its PDF shows it, on a new sheet. It reads the tree as the reader sees it, so a page they may
// not read is not in it and not named; objects of modules and dividers are left out.
func (h *handler) apiFolderPDF(w http.ResponseWriter, r *http.Request) {
	conv, ok := h.options.Office.(files.HTMLConverter)
	if h.options.DB == nil || !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "a folder saves as PDF with the Office module"})
		return
	}
	user, _ := account.From(r.Context())
	tree, err := h.options.DB.Subtree(r.Context(), r.PathValue("id"), user.ID)
	if err == nil && (db.IsDivider(tree.Kind) || !db.IsCoreKind(tree.Kind)) {
		err = db.ErrNotFound
	}
	if h.failed(w, err, "pdf") {
		return
	}
	day := time.Now().UTC().Format("2006-01-02")
	var body strings.Builder
	var walk func(n *db.Node) bool
	walk = func(n *db.Node) bool {
		if db.IsDivider(n.Kind) || !db.IsCoreKind(n.Kind) {
			return true
		}
		body.WriteString(`<article data-print-page>` + h.printPage(r, n.Object, n.Blocks, day) + `</article>`)
		if body.Len() > folderPDFBytes {
			return false
		}
		for _, k := range n.Kids {
			if !walk(k) {
				return false
			}
		}
		return true
	}
	if !walk(tree) {
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "this folder is too large for one PDF: save a folder below it"})
		return
	}
	h.noteOpen(r, tree.Object)
	cctx, cancel := context.WithTimeout(r.Context(), folderPDFTime)
	defer cancel()
	var out bytes.Buffer
	if err := conv.HTMLToPDF(cctx, []byte(printDocument(tree.Title, body.String())), &out); err != nil {
		h.log.Warn("folder not printed", "error", err.Error())
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "the Office module could not make the PDF now"})
		return
	}
	header := w.Header()
	header.Set("Content-Type", "application/pdf")
	header.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": fileName(tree.Title) + ".pdf"}))
	header.Set("Content-Security-Policy", fileCSP)
	header.Set("Cache-Control", "private, no-cache")
	header.Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(out.Bytes())
}

// --- A foreign table in

// importLimit is the largest file a table is imported from.
const importLimit = 20 << 20

// apiImportTable makes a new page of the tables of a file the person sends (ADR-37): under the collection, folder or
// page of the address, which they must be allowed to create in; each visible sheet a heading and a Markdown table, the
// first row the head, cells as they show in the reader's language. The page inherits the rights of its place. Values
// that look like passwords typed as text stop it unless the form says plain=1.
func (h *handler) apiImportTable(w http.ResponseWriter, r *http.Request) {
	user, ok := h.change(w, r, 0, nil)
	if !ok {
		return
	}
	// A place the person cannot see is not there, before a byte of the file is read.
	if _, err := h.options.DB.Object(r.Context(), r.PathValue("id"), user.ID); h.failed(w, err, "import") {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, importLimit+64<<10)
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("send the file as the form field file, at most %d MiB", importLimit>>20)})
		return
	}
	defer func() { _ = r.MultipartForm.RemoveAll() }()
	f, head, err := r.FormFile("file")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "send the file as the form field file"})
		return
	}
	defer func() { _ = f.Close() }()
	content, err := io.ReadAll(io.LimitReader(f, importLimit+1))
	if err != nil || len(content) > importLimit {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("the file is larger than %d MiB", importLimit>>20)})
		return
	}
	contentType := files.Detect(head.Filename, content[:min(len(content), 512)])
	if !gridport.Readable(contentType) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "this is no CSV, TSV, XLSX, XLSM or ODS file"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	wb, err := gridport.Read(ctx, bytes.NewReader(content), int64(len(content)), contentType, head.Filename)
	if err != nil {
		var limit *gridport.LimitError
		switch {
		case errors.As(err, &limit):
			writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": limit.Error()})
		case errors.Is(err, gridport.ErrBomb):
			writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": "this file cannot be read as tables: it unpacks to far more than it is"})
		default:
			writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": gridport.ErrUnreadable.Error()})
		}
		return
	}
	title := strings.TrimSpace(r.FormValue("title"))
	if title == "" {
		title = strings.TrimSuffix(path.Base(head.Filename), path.Ext(head.Filename))
	}
	// keep=1 keeps each value that looks like a password as a password of the new page (ADR-7), as the editor's Keep it
	// as a password does; plain=1 takes them as text. The value is sealed at once and is in no version of the text.
	var secrets []db.NewSecret
	// A value found is one word of at most 200 characters (internal/plain), far below the limit of a password.
	var keep func(string) string
	if r.FormValue("keep") == "1" {
		if !h.vaultReady(w) {
			return
		}
		keep = func(value string) string {
			secretID := id.New()
			secrets = append(secrets, db.NewSecret{ID: secretID, Seal: h.sealer(r, vault.Secret(value))})
			return SecretRef(secretID)
		}
	}
	blocks, hits, problem := importBlocks(wb, gridport.LangOf(h.language(r)), keep)
	if problem != "" {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": problem})
		return
	}
	if len(hits) > 0 && keep == nil && r.FormValue("plain") != "1" {
		var at []string
		for _, h := range hits {
			at = append(at, fmt.Sprintf("sheet %q, row %d, column %s", h.Sheet, h.Row, gridport.ColName(h.Col)))
		}
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": "this looks like a password typed as text (" + strings.Join(at, "; ") +
			"): nothing was imported. Keep them as passwords of the page (keep=1), or import them as text only if none of them is a password (plain=1).",
			"plain": hits})
		return
	}
	made, _, err := h.options.DB.CreatePageWithSecrets(r.Context(), user, title, r.PathValue("id"), "", blocks, secrets)
	if h.failed(w, err, "import") {
		return
	}
	h.noteMade(r, made.ID)
	writeJSON(w, http.StatusCreated, apiNode{ID: made.ID, Title: made.Title, Kind: made.Kind, Kids: []apiNode{}, Path: route.Object(made.ID)})
}

// importHit is a cell of an import that looks like a password typed as text (T-49), by where it stands; the value is
// never named back.
type importHit struct {
	Sheet string `json:"sheet"`
	Row   int    `json:"row"`
	Col   int    `json:"col"`
}

// cellValues finds the passwords typed as text in a cell, by the rule of the editor for a cell of a table
// (internal/plain.Cell, T-84), as spans of its text with its white space folded: the whole cell where the cell to its
// left or the head of its column names a password, else a label and its value within the cell, as the editor and the
// API find them in the table the import writes. A value only partly in the cell does not count.
func cellValues(text, left, head string) []typed.Value {
	return slices.DeleteFunc(typed.Cell(text, left, head), func(v typed.Value) bool { return v.Partial })
}

// fold is the text of a cell as a page holds it: its white space, line breaks too, as single spaces.
func fold(s string) string { return strings.Join(strings.Fields(s), " ") }

// importBlocks are the blocks of a page made of the visible sheets of a workbook: with more than one sheet, a heading of
// its name before each table. A table that does not fit a block, or a workbook of no visible cell, is refused with words.
// It names the cells that look like passwords typed as text; with keep, each such value goes into the table as the
// reference keep gives for it (a password of the new page), never as text.
func importBlocks(wb *gridport.Workbook, l gridport.Lang, keep func(value string) string) ([]db.Block, []importHit, string) {
	var blocks []db.Block
	var hits []importHit
	visible := wb.Visible()
	for _, name := range visible {
		s, _ := wb.Sheet(name)
		used := s.Used()
		if used.R2 == 0 {
			continue
		}
		if len(visible) > 1 {
			blocks = append(blocks, db.Block{Body: "## " + mdEscape(name)})
		}
		grid := wb.Grid(s, used, l, 0, gridport.MaxRows)
		if grid.More > 0 || grid.MoreCols > 0 {
			return nil, nil, fmt.Sprintf("the sheet %q is too large for a page; keep the file and show it as a data table", name)
		}
		texts := make([]map[int]string, len(grid.Rows))
		for i, r := range grid.Rows {
			texts[i] = map[int]string{}
			for _, c := range r.Cells {
				texts[i][c.Col] = fold(c.Text)
			}
		}
		var heads []string
		if len(texts) > 0 {
			for _, col := range grid.Cols {
				heads = append(heads, texts[0][col])
			}
		}
		pair := typed.PairHead(heads)
		table := mdTable(grid, func(row, col int, text string) string {
			text = fold(text)
			// The first row holds the heads: they name columns, so neither a head nor a cell to the left counts there,
			// as the editor reads the table this writes; only the second of two heads after one that names a password
			// counts as a value too (typed.PairHead).
			left, above := "", ""
			if row > 0 {
				above = texts[0][col]
			}
			if k := slices.Index(grid.Cols, col); k > 0 && (row > 0 || pair) {
				left = texts[row][grid.Cols[k-1]]
			}
			values := cellValues(text, left, above)
			if len(values) == 0 {
				return mdEscape(text)
			}
			hits = append(hits, importHit{Sheet: name, Row: grid.Rows[row].N, Col: col})
			if keep == nil {
				return mdEscape(text)
			}
			runes := []rune(text)
			var b strings.Builder
			at := 0
			for _, v := range values {
				b.WriteString(escapeMarks(string(runes[at:v.From])))
				b.WriteString(keep(string(runes[v.From:v.To])))
				at = v.To
			}
			b.WriteString(escapeMarks(string(runes[at:])))
			return b.String()
		})
		if len([]rune(table)) > db.MaxBlock {
			return nil, nil, fmt.Sprintf("the sheet %q is too large for a page (more than %d characters as a table); keep the file and show it as a data table", name, db.MaxBlock)
		}
		blocks = append(blocks, db.Block{Body: table})
	}
	if len(blocks) == 0 {
		return nil, nil, "the file holds no visible cell to import"
	}
	return blocks, hits, ""
}

// mdTable writes a grid as a Markdown table, its first row the head; a merged cell stands in its first cell. cell gives
// the Markdown of a cell by its row in the grid, its column and its text.
func mdTable(g gridport.Grid, cell func(row, col int, text string) string) string {
	var b strings.Builder
	at := make(map[int]int, len(g.Cols))
	for i, c := range g.Cols {
		at[c] = i
	}
	line := func(cells []string) {
		b.WriteString("|")
		for _, c := range cells {
			b.WriteString(" " + c + " |")
		}
		b.WriteString("\n")
	}
	for i, row := range g.Rows {
		cells := make([]string, len(g.Cols))
		for _, c := range row.Cells {
			cells[at[c.Col]] = cell(i, c.Col, c.Text)
		}
		line(cells)
		if i == 0 {
			rule := make([]string, len(g.Cols))
			for k := range rule {
				rule[k] = "---"
			}
			line(rule)
		}
	}
	return strings.TrimSuffix(b.String(), "\n")
}

// mdEscape keeps a text of a cell as text in Markdown: every mark of inline Markdown escaped, a line break as a space,
// so nothing in a file becomes a link, an embedding, a password reference or HTML.
func mdEscape(s string) string { return escapeMarks(fold(s)) }

// escapeMarks escapes every mark of inline Markdown of a text and leaves its spaces as they are.
func escapeMarks(s string) string {
	var b strings.Builder
	for _, r := range s {
		if strings.ContainsRune("\\`*_[]{}()<>#+!|~&:=", r) {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}
