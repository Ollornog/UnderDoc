// SPDX-License-Identifier: MIT

package web

import (
	"errors"
	"html"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/datapage"
	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/markdown"
	"github.com/Ollornog/UnderDoc/internal/route"
	"github.com/Ollornog/UnderDoc/internal/transfer"
	"github.com/Ollornog/gridport"
	"go.yaml.in/yaml/v4"
)

// The Markdown export (T-102, docs/export.md) is for reading elsewhere: every page its reader may read as a file of
// plain Markdown with its pictures. What a page only shows, embedded parts and data computed from files, is written out
// as it reads for this reader now, and named. No password goes out: a reference reads as markdown.PasswordCell.

// The limits of a Markdown export, variables so that a test can reach them: the bytes of all it holds, uncompressed, and
// the embeddings it follows, since embeddings of embeddings multiply.
var (
	readableBytes  = int64(200 << 20)
	readableEmbeds = 5000
)

var errExportTooLarge = errors.New("the export is too large: export a smaller folder")

// pictureLink finds the address of an attachment or a file where a link or a picture of Markdown goes to it.
var pictureLink = regexp.MustCompile(`(\]\(\s*<?)(/api/(?:pages/([0-9a-hjkmnp-tv-z]{10})/attachments/(a[1-9][0-9]{0,8})|files/([0-9a-hjkmnp-tv-z]{10})/content)(?:\?v=([1-9][0-9]{0,8}))?)`)

// pictureTypes are the content types a picture goes out as, with the ending of its name.
var pictureTypes = map[string]string{"image/png": ".png", "image/jpeg": ".jpg", "image/gif": ".gif", "image/webp": ".webp",
	"image/avif": ".avif", "image/svg+xml": ".svg"}

type readableExport struct {
	h      *handler
	r      *http.Request
	viewer string
	day    string
	put    transfer.Put
	// left is what the zip may still take, made what the texts have grown to.
	left, made int64
	embeds     int
	// pictures are the names of those written, by their address; "" for an address that stays as it is.
	pictures map[string]string
	// up and named belong to the page written now.
	up    string
	named []string
	err   error
}

func (h *handler) readableExport(r *http.Request, tree *db.Node, put transfer.Put) error {
	user, _ := account.From(r.Context())
	x := &readableExport{h: h, r: r, viewer: user.ID, day: time.Now().UTC().Format("2006-01-02"),
		left: readableBytes, pictures: map[string]string{}}
	x.put = func(name string, data []byte) error {
		if x.left -= int64(len(data)); x.left < 0 {
			return errExportTooLarge
		}
		return put(name, data)
	}
	return transfer.Readable(tree, x.page, x.put)
}

// page is the file of one page.
func (x *readableExport) page(n *db.Node, up string) ([]byte, error) {
	x.up, x.named = up, nil
	front, err := yaml.Marshal(struct {
		Title       string   `yaml:"title"`
		Description string   `yaml:"description,omitempty"`
		Tags        []string `yaml:"tags,omitempty,flow"`
		Exported    string   `yaml:"exported"`
	}{n.Title, n.Description, n.Tags, x.day})
	if err != nil {
		return nil, err
	}
	var b strings.Builder
	b.WriteString("---\n" + string(front) + "---\n\n# " + escapeMarks(fold(n.Title)) + "\n")
	for _, block := range n.Blocks {
		if text := strings.Trim(x.block(block.Body, []string{n.ID, n.ID + "#" + block.ID}), "\r\n"); text != "" {
			b.WriteString("\n" + text + "\n")
		}
	}
	if n.Kind == db.KindPage {
		for _, a := range x.h.autoSections(x.r, n.Object, "en") {
			if a.Markdown != "" {
				x.named = append(x.named, escapeMarks(a.Name)+" (frozen data)")
				b.WriteString("\n## " + escapeMarks(a.Name) + "\n\n> **Frozen data** as of " + x.day + ".\n\n" + a.Markdown + "\n")
			}
		}
	}
	if len(x.named) > 0 {
		b.WriteString("\n---\n\nEmbedded and frozen content on this page, as of " + x.day + ":\n\n")
		for i, name := range x.named {
			if !slices.Contains(x.named[:i], name) {
				b.WriteString("- " + name + "\n")
			}
		}
	}
	return []byte(b.String()), x.err
}

// block is a block of a page as it reads for this reader, in Markdown that needs nothing of UnderDoc.
func (x *readableExport) block(body string, trail []string) string {
	if x.err != nil {
		return ""
	}
	if datapage.IsBlock(body) {
		return x.dataTable(body)
	}
	// Addresses first: what an embedding brings in is rewritten by its own call. The embeddings of a line of their own
	// are cut out before those of a paragraph are looked for, which a line of a part or a table matches as well.
	out := markdown.OutsideCode(markdown.StripParts(body), func(s string) string {
		s = pictureLink.ReplaceAllStringFunc(s, x.picture)
		s = markdown.SecretRef.ReplaceAllLiteralString(s, markdown.PasswordCell)
		var out strings.Builder
		last := 0
		for _, m := range db.EmbedLine.FindAllStringSubmatchIndex(s, -1) {
			out.WriteString(x.inlines(s[last:m[0]], trail))
			ref := s[m[2]:m[3]]
			if m[4] >= 0 {
				ref += "#" + s[m[4]:m[5]]
			}
			out.WriteString(x.line(ref, trail))
			last = m[1]
		}
		out.WriteString(x.inlines(s[last:], trail))
		return out.String()
	})
	if x.grows(out) {
		return ""
	}
	return out
}

// grows counts what the texts have grown to and reports whether the export has failed; it stops where it grows too
// large, long before a file of it is written.
func (x *readableExport) grows(text string) bool {
	if x.made += int64(len(text)); x.made > readableBytes && x.err == nil {
		x.err = errExportTooLarge
	}
	return x.err != nil
}

// inlines puts the text of each embedding inside a paragraph in its place.
func (x *readableExport) inlines(s string, trail []string) string {
	return markdown.InlineEmbed.ReplaceAllStringFunc(s, func(m string) string {
		return x.inline(strings.TrimSuffix(strings.TrimPrefix(m, `:embed{ref="`), `"}`), trail)
	})
}

// line is an embedding on a line of its own: what it shows, quoted, under where it comes from.
func (x *readableExport) line(ref string, trail []string) string {
	a, _ := db.ParseAddress(ref)
	content, source, why := x.embedded(a, trail)
	if why != "" {
		return "> **Embedded content not included:** " + escapeMarks(why)
	}
	x.named = append(x.named, "Embedded: "+source)
	quoted := strings.ReplaceAll(strings.Trim(content, "\n"), "\n", "\n> ")
	return "> **Embedded** from " + source + ", as of " + x.day + ":\n>\n> " + quoted
}

// inline is an embedding inside a paragraph: the text it shows.
func (x *readableExport) inline(ref string, trail []string) string {
	a, _ := db.ParseAddress(ref)
	if x.counted() {
		return ""
	}
	var inner, label, why string
	if db.IsTableID(a.Block) {
		inner, label, why = x.h.inlineTable(x.r, a)
	} else {
		inner, label, why = x.h.embedded(x.r, a, trail)
	}
	if why != "" {
		return escapeMarks(why)
	}
	text := strings.Join(strings.Fields(html.UnescapeString(tags.ReplaceAllString(inner, " "))), " ")
	x.named = append(x.named, "“"+escapeMarks(text)+"” from "+sourceLink(a, label))
	return escapeMarks(text)
}

// counted counts an embedding and reports whether the export has too many.
func (x *readableExport) counted() bool {
	if x.embeds++; x.embeds > readableEmbeds && x.err == nil {
		x.err = errExportTooLarge
	}
	return x.err != nil
}

// sourceLink names where something embedded comes from, as a link to it in this UnderDoc.
func sourceLink(a db.Address, label string) string {
	to := route.Object(a.Object)
	if a.Block != "" {
		to += "#" + a.Target()
	}
	return "[" + escapeMarks(fold(label)) + "](" + to + ")"
}

// embedded is what an address shows this reader, as Markdown, with the link to its source, or why it does not show. It
// follows handler.embedded, with the same words, which never name what the reader may not read.
func (x *readableExport) embedded(a db.Address, trail []string) (content, source, why string) {
	if x.counted() {
		return "", "", errExportTooLarge.Error()
	}
	ref, ctx := a.String(), x.r.Context()
	loop := slices.Contains(trail, ref) || slices.Contains(trail, a.Object)
	if a.Block == "" {
		loop = loop || slices.ContainsFunc(trail, func(t string) bool { return strings.HasPrefix(t, a.Object+"#") })
	} else {
		loop = loop || slices.Contains(trail, a.Object+"#"+a.Block)
	}
	if loop {
		return "", "", "This embeds itself: " + ref
	}
	if len(trail) > maxEmbed {
		return "", "", "Embedded too deep: " + ref
	}
	missing := "Not to be found: " + ref
	o, err := x.h.options.DB.Object(ctx, a.Object, x.viewer)
	if err == nil && o.Kind == db.KindFile && db.IsTableID(a.Block) && x.h.options.Store != nil {
		return x.fileTable(o, a)
	}
	if err != nil || o.Kind != db.KindPage || db.IsTableID(a.Block) {
		return "", "", missing
	}
	if a.Sub != "" && a.Sub != db.Section {
		inner, label, why := x.h.embedded(x.r, a, trail)
		if why != "" {
			return "", "", why
		}
		text := strings.Join(strings.Fields(html.UnescapeString(tags.ReplaceAllString(inner, " "))), " ")
		return escapeMarks(text), sourceLink(a, label), ""
	}
	blocks, err := x.h.options.DB.Blocks(ctx, a.Object, x.viewer)
	if err != nil {
		return "", "", missing
	}
	at := slices.IndexFunc(blocks, func(b db.Block) bool { return b.ID == a.Block })
	if a.Block != "" && at < 0 {
		if to, moved := x.h.options.DB.Redirect(ctx, a, x.viewer); moved {
			return x.embedded(to, trail)
		}
		return "", "", "Block #" + a.Block + " is no longer in " + o.Title
	}
	label := o.Title
	switch {
	case a.Block == "":
	case a.Sub == "":
		blocks, label = blocks[at:at+1], label+" · #"+a.Block
	default:
		bodies := make([]string, len(blocks)-at)
		for i, b := range blocks[at:] {
			bodies[i] = b.Body
		}
		n := markdown.SectionEnd(bodies)
		if n == 0 {
			if to, moved := x.h.options.DB.Redirect(ctx, a, x.viewer); moved {
				return x.embedded(to, trail)
			}
			return "", "", "Block #" + a.Block + " opens no section in " + o.Title
		}
		_, heading := markdown.OpeningHeading(blocks[at].Body)
		blocks, label = blocks[at:at+n], label+" · "+heading
	}
	parts := make([]string, 0, len(blocks))
	for _, b := range blocks {
		parts = append(parts, strings.Trim(x.block(b.Body, append(slices.Clone(trail), ref, a.Object+"#"+b.ID)), "\r\n"))
	}
	return strings.Join(parts, "\n\n"), sourceLink(a, label), ""
}

// fileTable is a table of a spreadsheet as this reader sees it, its values frozen.
func (x *readableExport) fileTable(o db.Object, a db.Address) (content, source, why string) {
	view, err := x.h.tableOf(x.r, o.ID, a.Block)
	if err != nil {
		return "", "", "Not to be found: " + a.String()
	}
	if view.problem != nil {
		return "", "", view.problem("en")
	}
	grid := view.wb.Grid(view.sheet, view.rect, gridport.LangOf(x.h.language(x.r)), 0, exportRows)
	content = mdTable(grid, func(_, _ int, text string) string { return mdEscape(text) })
	if view.rec.Changed {
		content = "The first row of this range changed since it was chosen.\n\n" + content
	}
	if grid.More > 0 {
		content += "\n\n" + strconv.Itoa(grid.More) + " more rows are not included."
	}
	if x.grows(content) {
		return "", "", x.err.Error()
	}
	return content, sourceLink(a, view.title+" · "+view.rec.Label()), ""
}

// dataTable is a data block as this reader sees it now: its values frozen.
func (x *readableExport) dataTable(body string) string {
	spec, err := datapage.Parse(body)
	if err != nil {
		return "> **Data table not included:** " + escapeMarks(err.Error())
	}
	t := datapage.BuildWith(spec, x.h.dataReader(x.r, "en"), x.h.sourceFields(x.r, "en"), exportRows)
	title := escapeMarks(fold(t.Title))
	if title == "" {
		title = "Data table"
	}
	x.named = append(x.named, "Data table: "+title+" (frozen data)")
	var b strings.Builder
	b.WriteString("> **Frozen data** as of " + x.day + ": " + title + "\n")
	for _, note := range t.Notes {
		b.WriteString(">\n> " + escapeMarks(fold(note)) + "\n")
	}
	if len(t.Head) > 0 {
		row := func(cells []string) {
			b.WriteString("|")
			for _, c := range cells {
				b.WriteString(" " + mdEscape(c) + " |")
			}
			b.WriteString("\n")
		}
		b.WriteString("\n")
		row(t.Head)
		b.WriteString("|" + strings.Repeat(" --- |", len(t.Head)) + "\n")
		for _, cells := range t.Rows {
			row(cells)
		}
	}
	b.WriteString("\n" + rowsText("en", t))
	if x.grows(b.String()) {
		return ""
	}
	return b.String()
}

// picture writes the picture an address shows this reader and answers the link with its place in the export; an address
// of no picture, or of one the reader may not read, stays as it is.
func (x *readableExport) picture(link string) string {
	m := pictureLink.FindStringSubmatch(link)
	open, address := m[1], m[2]
	name, seen := x.pictures[address]
	if !seen {
		name = x.writePicture(m[3], m[4], m[5], m[6])
		x.pictures[address] = name
	}
	if name == "" {
		return link
	}
	return open + x.up + transfer.PicturesDir + "/" + name
}

func (x *readableExport) writePicture(page, attachment, file, version string) string {
	store := x.h.options.Store
	if store == nil || x.err != nil {
		return ""
	}
	var blob, contentType, stem string
	var size int64
	ctx := x.r.Context()
	if file == "" {
		a, err := x.h.options.DB.GetAttachment(ctx, page, attachment, x.viewer)
		if err != nil {
			return ""
		}
		blob, contentType, size, stem = a.Blob, a.ContentType, a.Size, page+"-"+attachment
	} else {
		number, _ := strconv.Atoi(version)
		v, err := x.h.options.DB.FileVersion(ctx, file, x.viewer, number)
		if err != nil {
			return ""
		}
		blob, contentType, size, stem = v.Blob, v.ContentType, v.Size, file
		if number > 0 {
			stem += "-v" + version
		}
	}
	ending, ok := pictureTypes[contentType]
	if !ok {
		return ""
	}
	if size > x.left {
		x.err = errExportTooLarge
		return ""
	}
	f, err := store.Open(x.h.tenant(x.r), blob)
	if err != nil {
		x.err = err
		return ""
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, size))
	if err == nil {
		err = x.put(transfer.PicturesDir+"/"+stem+ending, data)
	}
	if err != nil {
		x.err = err
		return ""
	}
	return stem + ending
}
