// SPDX-License-Identifier: MIT

package bookmarks

import (
	"bufio"
	"html"
	"io"
	"strconv"
	"strings"
)

// Write writes nodes as the bookmark file every browser imports (the Netscape format), titled title. Every text is
// escaped, and a bookmark whose address does not pass CheckURL is left out, so the file holds no link a browser would
// run.
func Write(w io.Writer, title string, nodes []Node) error {
	b := bufio.NewWriter(w)
	e := html.EscapeString
	b.WriteString("<!DOCTYPE NETSCAPE-Bookmark-file-1>\n" +
		"<!-- This is an automatically generated file. It will be read and overwritten. DO NOT EDIT! -->\n" +
		`<META HTTP-EQUIV="Content-Type" CONTENT="text/html; charset=UTF-8">` + "\n" +
		"<TITLE>" + e(title) + "</TITLE>\n<H1>" + e(title) + "</H1>\n<DL><p>\n")
	writeNodes(b, nodes, 1)
	b.WriteString("</DL><p>\n")
	return b.Flush()
}

func writeNodes(b *bufio.Writer, nodes []Node, depth int) {
	e := html.EscapeString
	pad := strings.Repeat("    ", depth)
	for _, n := range nodes {
		added := ""
		if !n.Added.IsZero() {
			added = ` ADD_DATE="` + strconv.FormatInt(n.Added.Unix(), 10) + `"`
		}
		if n.IsFolder() {
			b.WriteString(pad + "<DT><H3" + added + ">" + e(n.Title) + "</H3>\n" + pad + "<DL><p>\n")
			writeNodes(b, n.Children, depth+1)
			b.WriteString(pad + "</DL><p>\n")
			continue
		}
		u, err := CheckURL(n.URL)
		if err != nil {
			continue
		}
		tags := ""
		if len(n.Tags) > 0 {
			tags = ` TAGS="` + e(strings.Join(n.Tags, ",")) + `"`
		}
		b.WriteString(pad + `<DT><A HREF="` + e(u) + `"` + added + tags + ">" + e(n.Title) + "</A>\n")
		if n.Description != "" {
			b.WriteString(pad + "<DD>" + e(n.Description) + "\n")
		}
	}
}
