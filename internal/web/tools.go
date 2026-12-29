// SPDX-License-Identifier: MIT

package web

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"errors"
	"io"
	"mime"
	"net/http"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/db"
)

// Web tools (T-60, docs/web-tools.md): HTML tools of a collection or folder, listed in its gallery and started in a
// sandbox. A tool runs at /tools/<id>/<version>/<path> with a policy of its own that makes it a document without an
// origin (CSP sandbox, never allow-same-origin): it reads no cookie, reaches no API of the session, fetches nothing, and
// cannot move the window around it. The files a page of the tool names by a relative src or href come inside it, as
// data, so the tool needs no request of its own. What it cannot be kept from (review by the team server, N23): leading
// its own frame elsewhere, which the gallery answers by stopping it, and WebRTC; so what is typed into a tool can leave.

// toolCSP is the policy of every file of a tool. sandbox without allow-same-origin gives it no origin, whether framed
// or opened alone; without allow-top-navigation and allow-popups it cannot leave its frame; connect-src 'none' and no
// source but itself and data keep it from fetching anything. Without allow-modals it opens no alert, confirm or prompt,
// which could ask for a password in the name of UnderDoc (N23).
const toolCSP = "sandbox allow-scripts allow-forms allow-downloads; default-src 'none'; " +
	"script-src 'unsafe-inline' data:; style-src 'unsafe-inline' data:; img-src data: blob:; font-src data:; media-src data: blob:; " +
	"connect-src 'none'; worker-src 'none'; frame-src 'none'; object-src 'none'; form-action 'none'; base-uri 'none'; frame-ancestors 'self'"

// toolSandbox is the sandbox of the frame the gallery starts a tool in: the same as the policy says.
const toolSandbox = "allow-scripts allow-forms allow-downloads"

// apiTool is a tool as the gallery shows it.
type apiTool struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Title       string    `json:"title"`
	Description string    `json:"description,omitempty"`
	Version     int       `json:"version"`
	Size        int64     `json:"size"`
	Changed     time.Time `json:"changed"`
	Run         string    `json:"run"`
}

func toolOut(t db.Tool) apiTool {
	return apiTool{ID: t.ID, Name: t.Name, Title: t.Title, Description: t.Description, Version: t.Version, Size: t.Size, Changed: t.Changed,
		Run: toolRun(t.ID, t.Version, t.Start)}
}

// toolRun is the address a version of a tool starts at.
func toolRun(id string, version int, start string) string {
	return "/tools/" + id + "/" + strconv.Itoa(version) + "/" + start
}

// toolsReady answers that web tools need the database, and reports whether it is there. On the folder source alone
// there are none: what changes them says so through change, and runTool answers 404.
func (h *handler) toolsReady(w http.ResponseWriter) bool {
	if h.options.DB == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "web tools need the database"})
		return false
	}
	return true
}

// apiTools lists the tools of a collection or folder for its gallery, and says whether the reader may add some.
func (h *handler) apiTools(w http.ResponseWriter, r *http.Request) {
	if !h.toolsReady(w) {
		return
	}
	ctx := r.Context()
	user, _ := account.From(ctx)
	tools, err := h.options.DB.Tools(ctx, r.PathValue("id"), user.ID)
	if h.failed(w, err, "tools") {
		return
	}
	out := struct {
		Tools   []apiTool `json:"tools"`
		CanEdit bool      `json:"canEdit"`
		Sandbox string    `json:"sandbox"`
	}{Tools: []apiTool{}, Sandbox: toolSandbox}
	for _, t := range tools {
		out.Tools = append(out.Tools, toolOut(t))
	}
	if o, err := h.options.DB.Object(ctx, r.PathValue("id"), user.ID); err == nil {
		out.CanEdit = h.options.DB.MayEdit(ctx, o, user.ID)
	}
	writeJSON(w, http.StatusOK, out)
}

// toolUpload is a new tool or a new version of one: its files with their content in base64.
type toolUpload struct {
	Name        string `json:"name"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Start       string `json:"start"`
	Files       []struct {
		Path    string `json:"path"`
		Content string `json:"content"`
	} `json:"files"`
}

// apiPutTool makes a tool in a collection or folder, or a new version of the tool of that name there.
func (h *handler) apiPutTool(w http.ResponseWriter, r *http.Request) {
	var in toolUpload
	user, ok := h.change(w, r, db.MaxToolSize/3*4+1<<20, &in)
	if !ok {
		return
	}
	if h.options.Store == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "web tools need the store of the files"})
		return
	}
	ctx := r.Context()
	// The place first, so that nobody who may not write there fills the store.
	if o, err := h.options.DB.Object(ctx, r.PathValue("id"), user.ID); err != nil || !h.options.DB.MayEdit(ctx, o, user.ID) {
		if err == nil {
			err = db.ErrNotAllowed
		}
		h.failed(w, err, "tool")
		return
	}
	tool := db.ToolIn{Place: r.PathValue("id"), Name: in.Name, Title: in.Title, Description: in.Description, Start: in.Start}
	if tool.Start == "" {
		tool.Start = "index.html"
	}
	if len(in.Files) == 0 || len(in.Files) > db.MaxToolFiles {
		h.failed(w, db.ErrTool, "tool")
		return
	}
	var total int64
	for _, f := range in.Files {
		content, err := base64.StdEncoding.DecodeString(f.Content)
		if err != nil || !db.ToolPath(f.Path) || len(content) > db.MaxToolFile {
			h.failed(w, db.ErrTool, "tool")
			return
		}
		if total += int64(len(content)); total > db.MaxToolSize {
			h.failed(w, db.ErrTool, "tool")
			return
		}
		sha, size, err := h.options.Store.Put(h.tenant(r), bytes.NewReader(content), db.MaxToolFile)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "the file could not be kept"})
			return
		}
		tool.Files = append(tool.Files, db.ToolFile{Path: f.Path, Blob: sha, Size: size, Type: db.ToolType(f.Path)})
	}
	t, err := h.options.DB.PutTool(ctx, user.ID, tool)
	if h.failed(w, err, "tool") {
		return
	}
	writeJSON(w, http.StatusOK, toolOut(t))
}

// apiTool answers a tool with its versions.
func (h *handler) apiTool(w http.ResponseWriter, r *http.Request) {
	if !h.toolsReady(w) {
		return
	}
	ctx := r.Context()
	user, _ := account.From(ctx)
	t, err := h.options.DB.Tool(ctx, r.PathValue("id"), user.ID)
	if h.failed(w, err, "tool") {
		return
	}
	versions, err := h.options.DB.ToolVersions(ctx, t.ID, user.ID)
	if h.failed(w, err, "tool") {
		return
	}
	type version struct {
		Number int       `json:"number"`
		Files  int       `json:"files"`
		Size   int64     `json:"size"`
		Author string    `json:"author"`
		At     time.Time `json:"at"`
		Run    string    `json:"run"`
	}
	out := struct {
		apiTool
		Versions []version `json:"versions"`
	}{apiTool: toolOut(t)}
	for _, v := range versions {
		out.Versions = append(out.Versions, version{Number: v.Number, Files: len(v.Files), Size: v.Size, Author: v.AuthorName, At: v.At,
			Run: toolRun(t.ID, v.Number, v.Start)})
	}
	writeJSON(w, http.StatusOK, out)
}

// apiChangeTool sets the title and description of a tool.
func (h *handler) apiChangeTool(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Title       string `json:"title"`
		Description string `json:"description"`
	}
	user, ok := h.change(w, r, 4<<10, &in)
	if !ok {
		return
	}
	t, err := h.options.DB.SetToolInfo(r.Context(), r.PathValue("id"), user.ID, in.Title, in.Description)
	if h.failed(w, err, "tool") {
		return
	}
	writeJSON(w, http.StatusOK, toolOut(t))
}

// apiRestoreTool makes an earlier version of a tool its newest again.
func (h *handler) apiRestoreTool(w http.ResponseWriter, r *http.Request) {
	user, ok := h.change(w, r, 0, nil)
	if !ok {
		return
	}
	n, err := strconv.Atoi(r.PathValue("n"))
	if err != nil || n < 1 {
		h.failed(w, db.ErrNotFound, "tool")
		return
	}
	t, err := h.options.DB.RestoreToolVersion(r.Context(), r.PathValue("id"), n, user.ID)
	if h.failed(w, err, "tool") {
		return
	}
	writeJSON(w, http.StatusOK, toolOut(t))
}

// apiDeleteTool removes a tool with its versions.
func (h *handler) apiDeleteTool(w http.ResponseWriter, r *http.Request) {
	user, ok := h.change(w, r, 0, nil)
	if !ok {
		return
	}
	if h.failed(w, h.options.DB.DeleteTool(r.Context(), r.PathValue("id"), user.ID), "tool") {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// apiExportTool sends a version of a tool as a ZIP of its files (T-89), the newest unless ?version= names one the
// reader may see. It is a download: nothing of it runs in UnderDoc.
func (h *handler) apiExportTool(w http.ResponseWriter, r *http.Request) {
	if !h.toolsReady(w) {
		return
	}
	if h.options.Store == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "web tools need the store of the files"})
		return
	}
	ctx := r.Context()
	user, _ := account.From(ctx)
	number := 0
	if s := r.URL.Query().Get("version"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 {
			h.failed(w, db.ErrNotFound, "tool")
			return
		}
		number = n
	}
	t, err := h.options.DB.Tool(ctx, r.PathValue("id"), user.ID)
	if h.failed(w, err, "export tool") {
		return
	}
	v, err := h.options.DB.ToolVersion(ctx, t.ID, number, user.ID)
	if h.failed(w, err, "export tool") {
		return
	}
	var out bytes.Buffer
	archive := zip.NewWriter(&out)
	for _, f := range v.Files {
		content, err := h.toolContent(r, f)
		if h.failed(w, err, "export tool") {
			return
		}
		entry, err := archive.CreateHeader(&zip.FileHeader{Name: f.Path, Method: zip.Deflate, Modified: v.At})
		if err == nil {
			_, err = entry.Write(content)
		}
		if h.failed(w, err, "export tool") {
			return
		}
	}
	if h.failed(w, archive.Close(), "export tool") {
		return
	}
	h.noteToolRead(r, t, user.ID)
	hd := w.Header()
	hd.Set("Content-Type", "application/zip")
	hd.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": t.Name + ".zip"}))
	hd.Set("Content-Security-Policy", fileCSP)
	hd.Set("X-Content-Type-Options", "nosniff")
	hd.Set("Cache-Control", "private, no-cache")
	_, _ = w.Write(out.Bytes())
}

// noteToolRead logs that the files of a tool left: as opening its place, whose rights the tool has.
func (h *handler) noteToolRead(r *http.Request, t db.Tool, viewer string) {
	if o, err := h.options.DB.Object(r.Context(), t.Place, viewer); err == nil {
		h.noteOpen(r, o)
	}
}

// runTool serves a file of a version of a tool, sandboxed by its policy. A page of the tool gets the files it names by a
// relative src or href inside it, as data.
func (h *handler) runTool(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user, _ := account.From(ctx)
	n, err := strconv.Atoi(r.PathValue("version"))
	if err != nil || n < 1 || h.options.DB == nil || h.options.Store == nil {
		h.notFound(w, r)
		return
	}
	v, err := h.options.DB.ToolVersion(ctx, r.PathValue("id"), n, user.ID)
	if err != nil {
		h.notFound(w, r)
		return
	}
	files := map[string]db.ToolFile{}
	for _, f := range v.Files {
		files[f.Path] = f
	}
	f, ok := files[r.PathValue("path")]
	if !ok {
		h.notFound(w, r)
		return
	}
	content, err := h.toolContent(r, f)
	if err != nil {
		http.Error(w, "this file of the tool cannot be read now", http.StatusInternalServerError)
		return
	}
	if strings.HasPrefix(f.Type, "text/html") {
		content = inlineTool(content, path.Dir(f.Path), files, func(f db.ToolFile) ([]byte, error) { return h.toolContent(r, f) })
		content = watchTool(content)
	}
	hd := w.Header()
	hd.Set("Content-Security-Policy", toolCSP)
	hd.Del("X-Frame-Options")
	hd.Set("Content-Type", f.Type)
	hd.Set("X-Content-Type-Options", "nosniff")
	hd.Set("Referrer-Policy", "no-referrer")
	hd.Set("Cache-Control", "private, no-cache")
	if f.Type == "application/octet-stream" {
		hd.Set("Content-Disposition", "attachment")
	}
	_, _ = w.Write(content)
}

func (h *handler) toolContent(r *http.Request, f db.ToolFile) ([]byte, error) {
	file, err := h.options.Store.Open(h.tenant(r), f.Blob)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, db.MaxToolFile+1))
	if err == nil && len(data) > db.MaxToolFile {
		err = errors.New("larger than a file of a tool may be")
	}
	return data, err
}

// toolWatch lets the gallery tell whether the page it started is what loaded in its frame (T-92): a tool that leads its
// frame away before that gives the frame one load only. It runs before any code of the tool, hands the gallery one end of
// a channel and says over the other that this page has loaded. The end it keeps is out of reach of the tool, and the
// gallery listens to the first message of the frame only, so the tool cannot say it in its place.
const toolWatch = `<script>(()=>{const s=document.currentScript;if(parent!==window){const c=new MessageChannel();` +
	`parent.postMessage('udtool','*',[c.port2]);const p=c.port1,say=p.postMessage.bind(p);` +
	`addEventListener('load',e=>{if(e.isTrusted)say('loaded')})}s.remove()})()</script>`

// toolLead is what may stand before the watch: a byte order mark, space, comments without a ">" inside and a doctype.
// Nothing of it can run, and the watch behind a doctype leaves the page its rendering mode.
var toolLead = regexp.MustCompile(`^\x{FEFF}?(?:\s|<!--[^>]*-->)*(?:<!(?i:doctype)[^>]*>)?`)

// watchTool puts the watch in front of everything a page of a tool can run.
func watchTool(page []byte) []byte {
	n := len(toolLead.Find(page))
	out := make([]byte, 0, len(page)+len(toolWatch))
	return append(append(append(out, page[:n]...), toolWatch...), page[n:]...)
}

// toolRef finds a src or href in a page of a tool, its value in double or single quotes.
var toolRef = regexp.MustCompile(`(?i)(\s(?:src|href)\s*=\s*)(?:"([^"]*)"|'([^']*)')`)

// inlineTool puts each file of the tool that a page names by a relative src or href into the page as a data URL, at most
// db.MaxToolSize of them: the tool then needs no request of its own, which its policy would refuse.
func inlineTool(page []byte, dir string, files map[string]db.ToolFile, read func(db.ToolFile) ([]byte, error)) []byte {
	var budget int64 = db.MaxToolSize
	return toolRef.ReplaceAllFunc(page, func(m []byte) []byte {
		parts := toolRef.FindSubmatch(m)
		value := string(parts[2])
		if value == "" {
			value = string(parts[3])
		}
		ref, _, _ := strings.Cut(value, "#")
		ref, _, _ = strings.Cut(ref, "?")
		if ref == "" || strings.Contains(ref, ":") || strings.HasPrefix(ref, "/") {
			return m
		}
		f, ok := files[path.Clean(path.Join(dir, ref))]
		if !ok || f.Size > budget || strings.HasPrefix(f.Type, "text/html") {
			return m
		}
		data, err := read(f)
		if err != nil {
			return m
		}
		budget -= f.Size
		typ, _, _ := strings.Cut(f.Type, ";")
		return append(append([]byte{}, parts[1]...), []byte(`"data:`+typ+`;base64,`+base64.StdEncoding.EncodeToString(data)+`"`)...)
	})
}
