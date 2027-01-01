// SPDX-License-Identifier: MIT

package transfer

import (
	"bytes"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
	"golang.org/x/net/html/charset"

	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/markdown"
)

// An HTML file becomes a page (T-208, docs/export.md): it is read into Markdown by an allowlist. Headings, paragraphs,
// lists, tables, quotes, code, emphasis, links and pictures are kept; everything else gives only its text, and what
// runs, styles or loads (scripts, styles, frames, objects, forms) is left out with what it holds. No attribute survives
// but the address of a link or a picture and the text of a picture, and an address only of a kind the renderer shows.
// Nothing is fetched: a picture of another site becomes a link to it.

// isHTML tells whether a file is read as an HTML page.
func isHTML(name string) bool {
	switch strings.ToLower(path.Ext(name)) {
	case ".html", ".htm":
		return true
	}
	return false
}

// maxHTMLDepth is how deep the elements of an HTML page are followed; below, only their text is kept.
const maxHTMLDepth = 64

// htmlDropped are the elements left out with all they hold: what runs, styles, loads or asks for input, and the head.
var htmlDropped = map[atom.Atom]bool{
	atom.Script: true, atom.Style: true, atom.Template: true, atom.Noscript: true, atom.Iframe: true, atom.Frame: true,
	atom.Frameset: true, atom.Object: true, atom.Embed: true, atom.Applet: true, atom.Svg: true, atom.Math: true,
	atom.Canvas: true, atom.Audio: true, atom.Video: true, atom.Source: true, atom.Track: true, atom.Head: true,
	atom.Link: true, atom.Meta: true, atom.Base: true, atom.Title: true, atom.Input: true, atom.Select: true,
	atom.Textarea: true, atom.Button: true, atom.Option: true, atom.Optgroup: true, atom.Datalist: true,
	atom.Output: true, atom.Progress: true, atom.Meter: true, atom.Map: true, atom.Area: true, atom.Param: true,
}

// htmlBlocks are the elements that hold blocks: each starts a new paragraph.
var htmlBlocks = map[atom.Atom]bool{
	atom.Html: true, atom.Body: true, atom.Div: true, atom.Section: true, atom.Article: true, atom.Main: true,
	atom.Header: true, atom.Footer: true, atom.Nav: true, atom.Aside: true, atom.Figure: true, atom.Figcaption: true,
	atom.Address: true, atom.Details: true, atom.Summary: true, atom.Dl: true, atom.Dt: true, atom.Dd: true,
	atom.Form: true, atom.Fieldset: true, atom.Legend: true, atom.Center: true, atom.P: true, atom.Hgroup: true,
	atom.Search: true, atom.Caption: true, atom.Li: true, atom.Dialog: true, atom.Tr: true, atom.Td: true, atom.Th: true,
	atom.Thead: true, atom.Tbody: true, atom.Tfoot: true,
}

// isBlockElement tells whether an element makes a block of its own.
func isBlockElement(n *html.Node) bool {
	if n.Type != html.ElementNode {
		return false
	}
	switch n.DataAtom {
	case atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6, atom.Ul, atom.Ol, atom.Menu, atom.Table, atom.Pre,
		atom.Blockquote, atom.Hr:
		return true
	}
	return htmlBlocks[n.DataAtom]
}

// htmlPage is an HTML file read as Markdown.
type htmlPage struct {
	Title    string
	Markdown string
	Warnings []string
}

// HTMLPage is an HTML file that came alone, read as a page (T-208).
type HTMLPage struct {
	Title    string
	Blocks   []db.Block
	Warnings []string
}

// IsHTML tells whether a file is taken as an HTML page, by its name.
func IsHTML(name string) bool { return isHTML(name) }

// ReadHTMLPage reads an HTML file that came alone as a page, as a zip reads one; a picture beside it cannot come with
// it, so only its text is kept.
func ReadHTMLPage(content []byte, name string) HTMLPage {
	if len(content) > MaxPageBytes {
		content = content[:MaxPageBytes]
	}
	p := parseHTMLPage(content, name, true)
	return HTMLPage{Title: p.Title, Blocks: p.Blocks, Warnings: p.Warnings}
}

// Typed tells whether the page holds a value that looks like a password typed as text (T-49), by the rule of the
// editor.
func (p HTMLPage) Typed() bool {
	return looksLikePassword(p.Title) || slices.ContainsFunc(p.Blocks, func(b db.Block) bool { return looksLikePassword(b.Body) })
}

// parseHTMLPage reads an HTML file as a page: its title from <title>, else from its first heading, else from the name
// of the file; its blocks split before each heading of level 1 to 3, as a Markdown file without markers. Nothing of it
// is read as front matter or as a marker of a block.
func parseHTMLPage(content []byte, fileName string, single bool) page {
	h := readHTML(content, single)
	p := page{Warnings: h.Warnings, Title: h.Title}
	if p.Title == "" {
		p.Title = cleanTitle(markdown.Parse([]byte(h.Markdown)).Heading)
	}
	if p.Title == "" {
		p.Title = cleanTitle(strings.TrimSuffix(fileName, path.Ext(fileName)))
	}
	if p.Title == "" {
		p.Title = "Untitled"
	}
	lines := strings.Split(h.Markdown, "\n")
	rest := dropTitle(lines, p.Title)
	if len(rest) < len(lines) {
		p.TitleHeading = titleLine.FindStringSubmatch(lines[len(lines)-len(rest)-1])[1]
	}
	p.fill(splitHeadings(rest))
	return p
}

// htmlReader follows one HTML file.
type htmlReader struct {
	// single is a file that came alone: no picture of it can be taken, as nothing lies beside it.
	single bool
	// inLink and inTable tell what the text being read lies in.
	inLink, inTable bool
	warnings        []string
}

func (c *htmlReader) warn(message string) {
	if !slices.Contains(c.warnings, message) {
		c.warnings = append(c.warnings, message)
	}
}

// readHTML reads an HTML file as Markdown. Its encoding is found as a browser finds it (byte order mark, meta charset),
// UTF-8 where it says none.
func readHTML(content []byte, single bool) htmlPage {
	if e, _, _ := charset.DetermineEncoding(content, "text/html"); e != nil {
		if decoded, err := e.NewDecoder().Bytes(content); err == nil {
			content = decoded
		}
	}
	content = bytes.ToValidUTF8(bytes.TrimPrefix(content, []byte("\xef\xbb\xbf")), []byte("\uFFFD"))
	doc, err := html.Parse(bytes.NewReader(content))
	c := &htmlReader{single: single}
	if err != nil {
		return htmlPage{Warnings: []string{"it cannot be read as HTML, it came in empty"}}
	}
	var out htmlPage
	for n := range doc.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		switch {
		case n.DataAtom == atom.Title && out.Title == "":
			out.Title = cleanTitle(textOf(n))
		case htmlDropped[n.DataAtom] && n.DataAtom != atom.Title && n.DataAtom != atom.Meta && n.DataAtom != atom.Head &&
			n.DataAtom != atom.Link && n.DataAtom != atom.Base:
			c.warn("scripts, styles, frames, embedded objects and form fields were left out")
		}
	}
	out.Markdown = strings.Join(c.blocks(doc, 0), "\n\n")
	out.Warnings = c.warnings
	return out
}

// attr is the value of an attribute of an element, "" where it has none.
func attr(n *html.Node, name string) string {
	for _, a := range n.Attr {
		if a.Namespace == "" && a.Key == name {
			return a.Val
		}
	}
	return ""
}

// textOf is the text an element holds, without what is left out, as one line.
func textOf(n *html.Node) string {
	var b strings.Builder
	stack := []*html.Node{n}
	for len(stack) > 0 {
		x := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		switch {
		case x.Type == html.TextNode:
			b.WriteString(x.Data)
			b.WriteByte(' ')
		case x.Type == html.ElementNode && x != n && htmlDropped[x.DataAtom]:
		default:
			for k := x.LastChild; k != nil; k = k.PrevSibling {
				stack = append(stack, k)
			}
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

// rawText is the text of preformatted code, its line ends kept.
func rawText(n *html.Node) string {
	var b strings.Builder
	stack := []*html.Node{n}
	for len(stack) > 0 {
		x := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		switch {
		case x.Type == html.TextNode:
			b.WriteString(x.Data)
		case x.Type == html.ElementNode && x.DataAtom == atom.Br:
			b.WriteByte('\n')
		case x.Type == html.ElementNode && x != n && htmlDropped[x.DataAtom]:
		default:
			for k := x.LastChild; k != nil; k = k.PrevSibling {
				stack = append(stack, k)
			}
		}
	}
	return b.String()
}

// hasBlock tells whether an element holds an element that makes a block, so that it is read as a box of blocks.
func hasBlock(n *html.Node, depth int) bool {
	if depth > maxHTMLDepth {
		return false
	}
	for k := n.FirstChild; k != nil; k = k.NextSibling {
		if k.Type == html.ElementNode && !htmlDropped[k.DataAtom] && (isBlockElement(k) || hasBlock(k, depth+1)) {
			return true
		}
	}
	return false
}

// lineBreak stands for a <br> while a paragraph is put together; no text holds it, as the parser turns NUL into U+FFFD.
const lineBreak = "\x00"

// blocks reads what an element holds as blocks of Markdown.
func (c *htmlReader) blocks(n *html.Node, depth int) []string {
	var out []string
	var run strings.Builder
	flush := func() {
		if p := paragraph(run.String()); p != "" {
			out = append(out, p)
		}
		run.Reset()
	}
	for k := n.FirstChild; k != nil; k = k.NextSibling {
		switch {
		case k.Type == html.TextNode:
			run.WriteString(c.inline(k, depth+1))
		case k.Type != html.ElementNode || htmlDropped[k.DataAtom]:
		case depth > maxHTMLDepth:
			run.WriteString(" " + escapeText(textOf(k)) + " ")
		case isBlockElement(k):
			flush()
			out = append(out, c.block(k, depth+1)...)
		case k.DataAtom != atom.A && hasBlock(k, depth+1):
			// An inline element around blocks (a <font> around a table) is a box of them.
			flush()
			out = append(out, c.blocks(k, depth+1)...)
		default:
			run.WriteString(c.inline(k, depth+1))
		}
	}
	flush()
	return out
}

// block reads an element that makes blocks of its own.
func (c *htmlReader) block(n *html.Node, depth int) []string {
	switch n.DataAtom {
	case atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6:
		text := strings.ReplaceAll(c.inlines(n, depth), lineBreak, " ")
		text = strings.Join(strings.Fields(text), " ")
		if text == "" {
			return nil
		}
		return []string{strings.Repeat("#", int(n.Data[1]-'0')) + " " + text}
	case atom.Ul, atom.Ol, atom.Menu:
		if list := c.list(n, depth); list != "" {
			return []string{list}
		}
		return nil
	case atom.Table:
		return c.table(n, depth)
	case atom.Pre:
		if code := fenced(rawText(n)); code != "" {
			return []string{code}
		}
		return nil
	case atom.Blockquote:
		inner := strings.Join(c.blocks(n, depth), "\n\n")
		if inner == "" {
			return nil
		}
		lines := strings.Split(inner, "\n")
		for i, l := range lines {
			lines[i] = strings.TrimRight("> "+l, " ")
		}
		return []string{strings.Join(lines, "\n")}
	case atom.Hr:
		// Not ---, which after a line of text makes it a heading.
		return []string{"***"}
	}
	return c.blocks(n, depth)
}

// inlines reads the text an element holds, its blocks side by side.
func (c *htmlReader) inlines(n *html.Node, depth int) string {
	var b strings.Builder
	for k := n.FirstChild; k != nil; k = k.NextSibling {
		b.WriteString(c.inline(k, depth+1))
	}
	return b.String()
}

// spaces are the runs of white space HTML shows as one space.
var spaces = regexp.MustCompile(`[ \t\n\r\f]+`)

// inline reads a node inside a paragraph.
func (c *htmlReader) inline(n *html.Node, depth int) string {
	switch {
	case n.Type == html.TextNode:
		return escapeText(spaces.ReplaceAllString(n.Data, " "))
	case n.Type != html.ElementNode || htmlDropped[n.DataAtom]:
		return ""
	case depth > maxHTMLDepth:
		return " " + escapeText(textOf(n)) + " "
	}
	switch n.DataAtom {
	case atom.Br:
		if c.inTable {
			return " "
		}
		return lineBreak
	case atom.Strong, atom.B:
		return emphasis(c.inlines(n, depth), "**")
	case atom.Em, atom.I, atom.Cite, atom.Dfn, atom.Var:
		return emphasis(c.inlines(n, depth), "*")
	case atom.Del, atom.S, atom.Strike:
		return emphasis(c.inlines(n, depth), "~~")
	case atom.Code, atom.Kbd, atom.Samp, atom.Tt:
		return c.codeSpan(textOf(n))
	case atom.A:
		return c.link(n, depth)
	case atom.Img:
		return c.picture(n)
	}
	if isBlockElement(n) {
		return " " + c.inlines(n, depth) + " "
	}
	return c.inlines(n, depth)
}

// emphasis wraps text in a mark, the spaces at its edges outside, as Markdown wants.
func emphasis(text, mark string) string {
	edge := " " + lineBreak
	inner := strings.Trim(text, edge)
	if inner == "" {
		return text
	}
	lead := text[:len(text)-len(strings.TrimLeft(text, edge))]
	trail := text[len(strings.TrimRight(text, edge)):]
	return lead + mark + inner + mark + trail
}

// codeSpan is code inside a paragraph, between more backticks than it holds in a row.
func (c *htmlReader) codeSpan(text string) string {
	if text == "" {
		return ""
	}
	if c.inTable {
		text = strings.ReplaceAll(text, "|", `\|`)
	}
	ticks := strings.Repeat("`", longestRun(text, '`')+1)
	if strings.HasPrefix(text, "`") || strings.HasSuffix(text, "`") {
		text = " " + text + " "
	}
	return ticks + text + ticks
}

func longestRun(s string, ch byte) int {
	longest, run := 0, 0
	for i := 0; i < len(s); i++ {
		if s[i] == ch {
			run++
			longest = max(longest, run)
		} else {
			run = 0
		}
	}
	return longest
}

// embedInCode is a line that would embed another page even inside code (db.EmbedLine reads lines, not Markdown).
var embedInCode = regexp.MustCompile(`(?m)^([ \t]*:):(embed\{)`)

// fenced is preformatted text as fenced code: a fence longer than any run of backticks in it, and no language, so it
// never becomes a data table. A line that would embed another page gets a word joiner, so it stays text.
func fenced(text string) string {
	text = strings.TrimPrefix(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	text = strings.TrimRight(text, "\n \t")
	if strings.TrimSpace(text) == "" {
		return ""
	}
	text = embedInCode.ReplaceAllString(text, "$1\u2060:$2")
	fence := strings.Repeat("`", max(3, longestRun(text, '`')+1))
	return fence + "\n" + text + "\n" + fence
}

// schemeOf is the scheme of an address in lower case, "" for a relative one.
var schemeOf = regexp.MustCompile(`^([a-zA-Z][a-zA-Z0-9+.\-]*):`)

// cleanAddress is an address as a browser reads it: without tabs and line ends anywhere, nor control characters and
// spaces at its edges, so that "java\tscript:" is seen for what it is.
func cleanAddress(address string) string {
	address = strings.Map(func(r rune) rune {
		if r == '\t' || r == '\n' || r == '\r' {
			return -1
		}
		return r
	}, address)
	return strings.TrimFunc(address, func(r rune) bool { return r <= ' ' })
}

// addressKind is the scheme of a clean address, "" for a relative one.
func addressKind(address string) string {
	if m := schemeOf.FindStringSubmatch(address); m != nil {
		return strings.ToLower(m[1])
	}
	return ""
}

// destination writes an address so that Markdown takes it whole: what would end it or break it is percent-encoded.
func destination(address string) string {
	var b strings.Builder
	for _, r := range address {
		switch {
		case r < ' ' || r == 0x7f || r == ' ' || r == '(' || r == ')' || r == '<' || r == '>' || r == '\\' || r == '"' ||
			r == '`':
			for _, x := range []byte(string(r)) {
				fmt.Fprintf(&b, "%%%02X", x)
			}
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// link reads <a>: a link where its address is of a kind the renderer shows (the web, mail, a telephone, a relative
// address or a heading), else only its text.
func (c *htmlReader) link(n *html.Node, depth int) string {
	c.inLink = true
	text := strings.TrimSpace(strings.ReplaceAll(c.inlines(n, depth), lineBreak, " "))
	c.inLink = false
	address := cleanAddress(attr(n, "href"))
	if address == "" {
		return text
	}
	switch kind := addressKind(address); kind {
	case "http", "https", "mailto", "tel", "":
	default:
		c.warn(fmt.Sprintf("links to %s: addresses were left out, their text was kept", kind))
		return text
	}
	if text == "" {
		text = escapeText(address)
	}
	return "[" + text + "](" + destination(address) + ")"
}

// picture reads <img>: a picture of the zip by a relative address, a link to one of another site, which is never
// loaded; a picture inside the file (data:) or of another kind gives only its text.
func (c *htmlReader) picture(n *html.Node) string {
	alt := escapeText(strings.Join(strings.Fields(attr(n, "alt")), " "))
	address := cleanAddress(attr(n, "src"))
	if address == "" {
		return alt
	}
	kind := addressKind(address)
	switch {
	case kind == "http" || kind == "https" || (kind == "" && strings.HasPrefix(address, "//")):
		c.warn("pictures of other sites became links to them, nothing was loaded")
		if c.inLink {
			return alt
		}
		if alt == "" {
			alt = escapeText(address)
		}
		return "[" + alt + "](" + destination(address) + ")"
	case kind == "data":
		c.warn("pictures inside the file (data: addresses) were left out, their text was kept")
		return alt
	case kind != "":
		c.warn(fmt.Sprintf("pictures with %s: addresses were left out, their text was kept", kind))
		return alt
	case c.single:
		c.warn("pictures beside the file cannot come with it alone, their text was kept; import a zip with them")
		return alt
	}
	return "![" + alt + "](" + destination(address) + ")"
}

// list reads <ul> or <ol>: an item per line, what an item holds below it indented.
func (c *htmlReader) list(n *html.Node, depth int) string {
	ordered := n.DataAtom == atom.Ol
	number := 1
	if start, err := strconv.Atoi(strings.TrimSpace(attr(n, "start"))); ordered && err == nil && start >= 0 && start < 1e9 {
		number = start
	}
	var items []string
	for k := n.FirstChild; k != nil; k = k.NextSibling {
		var parts []string
		switch {
		case k.Type == html.ElementNode && k.DataAtom == atom.Li:
			parts = c.blocks(k, depth+1)
		case k.Type == html.ElementNode && (k.DataAtom == atom.Ul || k.DataAtom == atom.Ol) && len(items) > 0:
			// A list right inside a list, as old pages write it, belongs to the item before.
			if sub := c.list(k, depth+1); sub != "" {
				items[len(items)-1] += "\n" + indent(sub, 2)
			}
			continue
		case k.Type == html.TextNode && strings.TrimSpace(k.Data) == "":
			continue
		case k.Type != html.ElementNode && k.Type != html.TextNode, htmlDropped[k.DataAtom] && k.Type == html.ElementNode:
			continue
		case isBlockElement(k):
			// Anything else right inside a list is an item of its own.
			if parts = c.block(k, depth+1); len(parts) == 0 {
				continue
			}
		default:
			p := paragraph(c.inline(k, depth+1))
			if p == "" {
				continue
			}
			parts = []string{p}
		}
		marker := "- "
		if ordered {
			marker = strconv.Itoa(number) + ". "
			number++
		}
		body := strings.Join(parts, "\n")
		items = append(items, strings.TrimRight(marker+indent(body, len(marker)), " "))
	}
	return strings.Join(items, "\n")
}

// indent indents every line but the first by width spaces; blank lines stay blank.
func indent(text string, width int) string {
	lines := strings.Split(text, "\n")
	for i := 1; i < len(lines); i++ {
		if lines[i] != "" {
			lines[i] = strings.Repeat(" ", width) + lines[i]
		}
	}
	return strings.Join(lines, "\n")
}

// maxColumns bounds the columns of a table, as colspan may ask for many.
const maxColumns = 100

// table reads <table> as a table of Markdown, its first row the head; a caption comes before it as a paragraph.
func (c *htmlReader) table(n *html.Node, depth int) []string {
	var out []string
	var rows [][]string
	var walk func(x *html.Node, depth int)
	walk = func(x *html.Node, depth int) {
		if depth > maxHTMLDepth {
			return
		}
		for k := x.FirstChild; k != nil; k = k.NextSibling {
			if k.Type != html.ElementNode {
				continue
			}
			switch k.DataAtom {
			case atom.Caption:
				out = append(out, c.blocks(k, depth+1)...)
			case atom.Thead, atom.Tbody, atom.Tfoot:
				walk(k, depth+1)
			case atom.Tr:
				rows = append(rows, c.row(k, depth+1))
			}
		}
	}
	walk(n, depth)
	columns := 0
	for _, r := range rows {
		columns = max(columns, len(r))
	}
	if columns == 0 {
		return out
	}
	line := func(cells []string) string {
		for len(cells) < columns {
			cells = append(cells, "")
		}
		for i, cell := range cells {
			if cell == "" {
				cells[i] = " "
			}
		}
		return "| " + strings.Join(cells, " | ") + " |"
	}
	lines := []string{line(rows[0]), "|" + strings.Repeat(" --- |", columns)}
	for _, r := range rows[1:] {
		lines = append(lines, line(r))
	}
	return append(out, strings.Join(lines, "\n"))
}

// row reads the cells of <tr> on one line each; a cell over several columns is followed by empty ones.
func (c *htmlReader) row(tr *html.Node, depth int) []string {
	var cells []string
	for k := tr.FirstChild; k != nil && len(cells) < maxColumns; k = k.NextSibling {
		if k.Type != html.ElementNode || (k.DataAtom != atom.Td && k.DataAtom != atom.Th) {
			continue
		}
		c.inTable = true
		text := c.inlines(k, depth)
		c.inTable = false
		cells = append(cells, strings.Join(strings.Fields(strings.ReplaceAll(text, lineBreak, " ")), " "))
		if span, err := strconv.Atoi(strings.TrimSpace(attr(k, "colspan"))); err == nil {
			for i := 1; i < span && len(cells) < maxColumns; i++ {
				cells = append(cells, "")
			}
		}
	}
	return cells
}

// escapeText writes text so that Markdown shows it as it is: nothing of it becomes a mark, a link, a picture, a tag,
// an embedding, a password or a marker of a block. < and > are written as entities, as the readers of pictures in raw
// HTML (zip.go) look for a literal <img.
func escapeText(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '<':
			b.WriteString("&lt;")
		case '>':
			b.WriteString("&gt;")
		case '&':
			b.WriteString("&amp;")
		case '\\', '`', '*', '_', '[', ']', '(', ')', '{', '}', '|', '~', '!', '#', '$':
			b.WriteByte('\\')
			b.WriteRune(r)
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// lineStart is what opens a block of Markdown at the start of a line: a list, a heading by a line below, a numbered item.
var lineStart = regexp.MustCompile(`^([-+=]|[0-9]{1,9}[.)])`)

// paragraph puts together the text of a paragraph: its spaces as HTML shows them, a line per <br>, and nothing at the
// start of a line that would open another block.
func paragraph(text string) string {
	lines := strings.Split(strings.Trim(text, " "+lineBreak), lineBreak)
	var out []string
	for _, l := range lines {
		// A line left empty between two breaks would end the paragraph: it goes.
		if l = strings.Join(strings.Fields(l), " "); l == "" {
			continue
		}
		if m := lineStart.FindStringIndex(l); m != nil {
			l = l[:m[1]-1] + `\` + l[m[1]-1:]
		}
		out = append(out, l)
	}
	return strings.Join(out, "\\\n")
}
