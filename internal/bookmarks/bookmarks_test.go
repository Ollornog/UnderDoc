// SPDX-License-Identifier: MIT

package bookmarks

import (
	"bytes"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
)

// A file as browsers export it (made for the test, with the quirks of Firefox and Chrome): the list of the whole file,
// folders within folders, a description, tags, icons, an address that is a script and one of Firefox's own.
const sample = `<!DOCTYPE NETSCAPE-Bookmark-file-1>
<!-- This is an automatically generated file. -->
<META HTTP-EQUIV="Content-Type" CONTENT="text/html; charset=UTF-8">
<TITLE>Bookmarks</TITLE>
<H1>Bookmarks Menu</H1>
<DL><p>
    <DT><H3 ADD_DATE="1700000000" LAST_MODIFIED="1700000100" PERSONAL_TOOLBAR_FOLDER="true">Toolbar</H3>
    <DL><p>
        <DT><A HREF="https://Example.COM/docs?q=a&amp;b=c" ADD_DATE="1700000200" ICON="data:image/png;base64,AAAA" TAGS="work, go">Docs &amp; more</A>
        <DD>The manual &lt;b&gt;of everything&lt;/b&gt;
        <DT><A HREF="javascript:alert(1)">Bookmarklet</A>
        <DT><H3>Deeper</H3>
        <DL><p>
            <DT><A HREF="http://example.org/" ADD_DATE="1700000300000000">Example</A>
        </DL><p>
    </DL><p>
    <DT><A HREF="place:sort=8&maxResults=10">Recent</A>
    <DT><A HREF="https://user:secret@example.net/">With a password</A>
    <DT><a href='https://example.com/single'   icon_uri="https://example.com/favicon.ico">Lower case</a>
</DL><p>
`

func TestABrowserFileIsRead(t *testing.T) {
	nodes, skipped, err := Read(strings.NewReader(sample))
	if err != nil {
		t.Fatal(err)
	}
	want := []Node{
		{Title: "Toolbar", Added: time.Unix(1700000000, 0).UTC(), Children: []Node{
			{Title: "Docs & more", URL: "https://example.com/docs?q=a&b=c", Description: "The manual <b>of everything</b>",
				Tags: []string{"work", "go"}, Added: time.Unix(1700000200, 0).UTC()},
			{Title: "Deeper", Children: []Node{{Title: "Example", URL: "http://example.org/", Added: time.Unix(1700000300, 0).UTC()}}},
		}},
		{Title: "Lower case", URL: "https://example.com/single"},
	}
	if !reflect.DeepEqual(nodes, want) {
		t.Fatalf("read\n%#v\nwant\n%#v", nodes, want)
	}
	var reasons []string
	for _, s := range skipped {
		reasons = append(reasons, s.Title+": "+s.Reason)
	}
	wantSkipped := []string{"Bookmarklet: " + ErrScheme.Error(), "Recent: " + ErrScheme.Error(), "With a password: " + ErrUserInURL.Error()}
	if !reflect.DeepEqual(reasons, wantSkipped) {
		t.Fatalf("skipped %q, want %q", reasons, wantSkipped)
	}
}

func TestOnlyPlainLinksAreBookmarks(t *testing.T) {
	for in, want := range map[string]error{
		"https://example.com/a b":  ErrBadURL,
		"javascript:alert(1)":      ErrScheme,
		"JAVASCRIPT:alert(1)":      ErrScheme,
		"data:text/html,<script>":  ErrScheme,
		"data:text/html,x":         ErrScheme,
		"file:///etc/passwd":       ErrScheme,
		"vbscript:x":               ErrScheme,
		"//example.com/no-scheme":  ErrScheme,
		"https:no-host":            ErrBadURL,
		"https:///path":            ErrNoHost,
		"https://u:p@example.com/": ErrUserInURL,
		"https://u@example.com/":   ErrUserInURL,
		"https://example.com/\x00": ErrBadURL,
		"":                         ErrEmptyURL,
		"https://example.com/" + strings.Repeat("a", MaxURL): ErrLongURL,
	} {
		if _, err := CheckURL(in); !errors.Is(err, want) {
			t.Errorf("CheckURL(%q) = %v, want %v", in, err, want)
		}
	}
	for in, want := range map[string]string{
		" HTTPS://Example.com:8443/A?b#C ": "https://example.com:8443/A?b#C",
		"http://[2001:db8::1]/":            "http://[2001:db8::1]/",
		"https://xn--bcher-kva.example/":   "https://xn--bcher-kva.example/",
	} {
		if got, err := CheckURL(in); err != nil || got != want {
			t.Errorf("CheckURL(%q) = %q, %v, want %q", in, got, err, want)
		}
	}
	if !SameURL("https://example.com/a/", "https://example.com/a#top") || SameURL("https://example.com/a", "https://example.com/b") {
		t.Error("SameURL")
	}
}

func TestWrittenFilesReadBackAsTheyWere(t *testing.T) {
	nodes, _, err := Read(strings.NewReader(sample))
	if err != nil {
		t.Fatal(err)
	}
	nodes = append(nodes, Node{Title: `"Quotes" <and> 'marks'`, URL: `https://example.com/?a="b"&c=<d>`,
		Description: "Line & <tag>", Tags: []string{"a&b"}})
	var b bytes.Buffer
	if err := Write(&b, "Bookmarks of <me>", append(nodes, Node{Title: "Script", URL: "javascript:alert(1)"})); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(b.String(), "javascript:") || strings.Contains(b.String(), "<me>") {
		t.Fatalf("written file holds what it must not:\n%s", b.String())
	}
	again, skipped, err := Read(&b)
	if err != nil || len(skipped) != 0 {
		t.Fatal(err, skipped)
	}
	if !reflect.DeepEqual(again, nodes) {
		t.Fatalf("read back\n%#v\nwant\n%#v", again, nodes)
	}
}

func TestAFileBeyondTheLimitsIsRefused(t *testing.T) {
	head := "<!DOCTYPE NETSCAPE-Bookmark-file-1>\n<DL><p>\n"
	many := head + strings.Repeat(`<DT><A HREF="https://example.com/">x</A>`+"\n", MaxEntries+1)
	deep := head + strings.Repeat("<DT><H3>f</H3>\n<DL><p>\n", MaxDepth+1)
	tooBig := head + strings.Repeat("x", MaxFileBytes)
	longTag := head + "<DT><A HREF=\"" + strings.Repeat("a", 70<<10)
	for name, file := range map[string]string{"entries": many, "depth": deep, "size": tooBig, "tag": longTag} {
		var limit *LimitError
		if _, _, err := Read(strings.NewReader(file)); !errors.As(err, &limit) {
			t.Errorf("%s: %v, want a LimitError", name, err)
		}
	}
	exactly := head + strings.Repeat(`<DT><A HREF="https://example.com/">x</A>`+"\n", MaxEntries)
	if nodes, _, err := Read(strings.NewReader(exactly)); err != nil || len(nodes) != MaxEntries {
		t.Fatalf("%d entries: %d, %v", MaxEntries, len(nodes), err)
	}
	deepest := head + strings.Repeat("<DT><H3>f</H3>\n<DL><p>\n", MaxDepth-1)
	if _, _, err := Read(strings.NewReader(deepest)); err != nil {
		t.Fatalf("%d deep: %v", MaxDepth, err)
	}
}

func TestOtherFilesAreNotBookmarks(t *testing.T) {
	for _, f := range []string{"", "<html><body><a href='https://example.com'>x</a></body></html>", "\x00\x01\x02"} {
		if _, _, err := Read(strings.NewReader(f)); !errors.Is(err, ErrNotBookmarks) {
			t.Errorf("%q: %v", f, err)
		}
	}
}

func TestOddFilesStillRead(t *testing.T) {
	head := "<!DOCTYPE NETSCAPE-Bookmark-file-1>\n"
	// Latin-1, a list without a heading, lists left open, a <DD> without a bookmark, tags beyond the limits.
	file := head + "<DL><p><DT><H3>Caf\xe9</H3><DL><p><DD>orphan<DL><DT><A HREF=\"https://example.com/\" TAGS=\"" +
		strings.Repeat("t,", MaxTags+5) + strings.Repeat("x", MaxTag+1) + "\">" + strings.Repeat("é", MaxTitle+10) + "</A>"
	nodes, _, err := Read(strings.NewReader(file))
	if err != nil {
		t.Fatal(err)
	}
	if len(nodes) != 1 || nodes[0].Title != "Café" || len(nodes[0].Children) != 1 {
		t.Fatalf("%#v", nodes)
	}
	b := nodes[0].Children[0]
	if len([]rune(b.Title)) != MaxTitle || len(b.Tags) != MaxTags || b.Description != "" {
		t.Fatalf("title %d runes, %d tags, %q", len([]rune(b.Title)), len(b.Tags), b.Description)
	}
	// A bookmark without a title takes its address.
	nodes, _, _ = Read(strings.NewReader(head + `<DL><DT><A HREF="https://example.com/x"></A></DL>`))
	if len(nodes) != 1 || nodes[0].Title != "https://example.com/x" {
		t.Fatalf("%#v", nodes)
	}
}

func ExampleWrite() {
	var b bytes.Buffer
	_ = Write(&b, "Bookmarks", []Node{{Title: "Go", Children: []Node{{Title: "The site", URL: "https://example.com/"}}}})
	fmt.Print(b.String())
	// Output:
	// <!DOCTYPE NETSCAPE-Bookmark-file-1>
	// <!-- This is an automatically generated file. It will be read and overwritten. DO NOT EDIT! -->
	// <META HTTP-EQUIV="Content-Type" CONTENT="text/html; charset=UTF-8">
	// <TITLE>Bookmarks</TITLE>
	// <H1>Bookmarks</H1>
	// <DL><p>
	//     <DT><H3>Go</H3>
	//     <DL><p>
	//         <DT><A HREF="https://example.com/">The site</A>
	//     </DL><p>
	// </DL><p>
}
