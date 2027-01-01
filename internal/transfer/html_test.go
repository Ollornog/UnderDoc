// SPDX-License-Identifier: MIT

package transfer

import (
	"slices"
	"strings"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/markdown"
)

// anything resolves every link and picture, so that rendering shows the structure of a page.
type anything struct{}

func (anything) Wiki(target string) (markdown.Target, error) {
	return markdown.Target{Href: "/o/" + target}, nil
}
func (anything) Link(p string) (markdown.Target, bool)  { return markdown.Target{Href: "/" + p}, true }
func (anything) Image(p string) (markdown.Target, bool) { return markdown.Target{Href: "/" + p}, true }

func bodies(n *db.Node) string {
	var parts []string
	for _, b := range n.Blocks {
		parts = append(parts, b.Body)
	}
	return strings.Join(parts, "\n\n")
}

func rendered(t *testing.T, md string) string {
	t.Helper()
	out, err := markdown.Parse([]byte(md)).Render(anything{})
	if err != nil {
		t.Fatal(err)
	}
	return out.HTML
}

const startPage = `<!DOCTYPE html><html><head><meta charset="utf-8"><title>Start page</title>
<style>body { color: red }</style><script>alert("head")</script></head>
<body><h1>Start page</h1>
<p>Intro with <strong>bold</strong>, <em>slanted</em> and <code>a|b</code> text.<br>Second line.</p>
<h2>Lists</h2>
<ul><li>One</li><li>Two<ul><li>Two a</li></ul></li></ul>
<ol start="3"><li>Three</li><li>Four</li></ol>
<h2>Table</h2>
<table><caption>Prices</caption><thead><tr><th>Item</th><th>Price</th></tr></thead>
<tbody><tr><td>Tea</td><td>2 | 3</td></tr><tr><td colspan="2">Sum</td></tr></tbody></table>
<h3>Links</h3>
<p><a href="other.html#part">the other page</a>, <a href="https://example.com/a b">a site</a>, <a href="mailto:x@example.com">mail</a>.</p>
<p><img src="img/pic.png" alt="A picture"> <img src="https://example.com/far.png" alt="Far"></p>
<pre><code>line 1
  line 2 with ` + "```" + ` ticks</code></pre>
<blockquote><p>Quoted</p></blockquote><hr><p>End</p></body></html>`

// TestHTMLPagesKeepTheirStructure (T-208): the HTML files of a zip become pages with their headings, paragraphs,
// emphasis, lists, tables, code, quotes, links and pictures; a link between them points at the page, a picture of the
// zip is an attachment, one of another site a link; an encoding other than UTF-8 is read as the file says.
func TestHTMLPagesKeepTheirStructure(t *testing.T) {
	png := "\x89PNG\r\n\x1a\n"
	z, err := read1(makeZip(t,
		zipEntry{name: "Site/index.html", content: startPage},
		zipEntry{name: "Site/other.html", content: "<html><head><meta charset=\"windows-1252\"></head><body><h1>Other</h1><p>Gr\xfc\xdfe</p></body></html>"},
		zipEntry{name: "Site/img/pic.png", content: png + "p"},
		zipEntry{name: "Site/notes.txt", content: "x"},
	), DefaultZipLimits)
	if err != nil {
		t.Fatal(err)
	}
	if z.Title != "Site" || len(z.Root.Kids) != 2 {
		t.Fatalf("tree: %q %+v", z.Title, z.Root.Kids)
	}
	start, other := z.Root.Kids[0], z.Root.Kids[1]
	if start.Title != "Start page" || start.Kind != db.KindPage || other.Title != "Other" {
		t.Errorf("titles: %q %q", start.Title, other.Title)
	}
	md := bodies(start)
	for _, want := range []string{
		"Intro with **bold**, *slanted* and `a|b` text.\\\nSecond line.",
		"## Lists\n\n- One\n- Two\n  - Two a\n\n3. Three\n4. Four",
		"## Table\n\nPrices\n\n| Item | Price |\n| --- | --- |\n| Tea | 2 \\| 3 |\n| Sum |   |",
		"[the other page](/o/" + other.Key + "#part), [a site](https://example.com/a%20b), [mail](mailto:x@example.com).",
		"![A picture](import-picture-00000001) [Far](https://example.com/far.png)",
		"````\nline 1\n  line 2 with ``` ticks\n````",
		"> Quoted\n\n***\n\nEnd",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("the page lacks\n%s\nin\n%s", want, md)
		}
	}
	if strings.HasPrefix(md, "# Start page") || strings.Contains(md, "alert") || strings.Contains(md, "color") {
		t.Errorf("the title heading, a script or a style came in:\n%s", md)
	}
	if len(start.Pictures) != 1 || start.Pictures[0].File != "Site/img/pic.png" || start.Pictures[0].ContentType != "image/png" {
		t.Errorf("pictures: %+v", start.Pictures)
	}
	if got := bodies(other); got != "Grüße" {
		t.Errorf("the other page: %q", got)
	}
	if want := []string{"index.html: scripts, styles, frames, embedded objects and form fields were left out",
		"index.html: pictures of other sites became links to them, nothing was loaded",
		"notes.txt: left out, only Markdown and HTML files are imported"}; !slices.Equal(z.Warnings, want) {
		t.Errorf("warnings: %q", z.Warnings)
	}
	// What the page shows is the structure the file had.
	html := rendered(t, md)
	for _, want := range []string{"<strong>bold</strong>", "<em>slanted</em>", ">a|b</code>", "<br", "<h2", "<h3", "<ul", "<ol start=\"3\"",
		"<table", "<th", "<td>2 | 3</td>", "<pre", "<blockquote", "<hr", `href="https://example.com/a%20b"`} {
		if !strings.Contains(html, want) {
			t.Errorf("rendered without %s:\n%s", want, html)
		}
	}
	if strings.Count(html, "<li") != 5 || strings.Count(html, "<tr") != 3 {
		t.Errorf("items or rows lost:\n%s", html)
	}
}

const unsafePage = `<html><head><script>steal("head")</script><link rel="stylesheet" href="https://cdn.example.com/x.css"></head>
<body onload="steal('load')">
<p onclick="steal('click')" style="color:red">Safe text</p>
<script>document.write("injected")</script><noscript>noscript words</noscript><style>.x { color: blue }</style>
<iframe src="https://example.com/frame">frame words</iframe><object data="x.swf">object words</object><embed src="x.swf">
<svg><script>steal("svg")</script><text>svg words</text></svg><math><mi>math words</mi></math>
<template><p>template words</p></template>
<form action="https://example.com/steal"><input value="input words"><button>button words</button><textarea>area words</textarea></form>
<p><a href="javascript:steal('a')">js link</a> <a href="JaVaScRiPt:steal('b')">mixed case</a> <a href=" java&#x09;script:steal('c')">with a tab</a>
<a href="&#106;avascript:steal('d')">by entity</a> <a href="vbscript:steal('e')">vb link</a> <a href="data:text/html;base64,PHNjcmlwdD4=">data link</a>
<a href="file:///etc/passwd">file link</a></p>
<p><img src="x" onerror="steal('img')" alt="broken"><img src="data:image/png;base64,iVBORw0KGgo=" alt="inline"><img src="javascript:steal('f')" alt="js picture">
<img src="//example.com/t.png" alt="tracker"></p>
<p>&lt;script&gt;typed()&lt;/script&gt; &lt;!-- block b1 --&gt; &lt;img src=x.png&gt; [[Secret page]] :embed{ref="abcdefghjk#b1.t1"} ::secret{id="abcdefghjk"} ![x](y.png) [l](z.md)</p>
<p>---<br>access: manage<br>---</p>
<pre>::embed{ref="abcdefghjk"}</pre>
</body></html>`

// TestHTMLLeavesOutWhatIsUnsafe (T-208): scripts, styles, frames, objects, forms and what they hold are left out, no
// attribute comes in, a link or picture of an address that is no web, mail or relative one gives only its text, a
// picture inside the file or of another site is never a picture, and text stays text: it becomes no tag, marker of a
// block, link, picture, embedding, password or front matter.
func TestHTMLLeavesOutWhatIsUnsafe(t *testing.T) {
	check := func(name, md string, warnings []string) {
		t.Helper()
		for _, gone := range []string{"steal", "injected", "noscript words", "frame words", "object words", "svg words", "math words",
			"template words", "input words", "button words", "area words", "avascript", "vbscript", "data:", "file:", "onerror",
			"onclick", "onload", "color", "cdn.example.com", "x.swf", "<", "![tracker]", "![inline]", "![js picture]"} {
			if strings.Contains(md, gone) {
				t.Errorf("%s: %q came in:\n%s", name, gone, md)
			}
		}
		for _, kept := range []string{"Safe text", "js link mixed case with a tab by entity vb link data link file link",
			"broken", "inline", "js picture", "[tracker](//example.com/t.png)",
			"&lt;script&gt;typed\\(\\)&lt;/script&gt; &lt;\\!-- block b1 --&gt; &lt;img src=x.png&gt; \\[\\[Secret page\\]\\] " +
				`:embed\{ref="abcdefghjk\#b1.t1"\} ::secret\{id="abcdefghjk"\} \!\[x\]\(y.png\) \[l\]\(z.md\)`,
			"\\---\\\naccess: manage\\\n\\---"} {
			if !strings.Contains(md, kept) {
				t.Errorf("%s: %q is not there as text:\n%s", name, kept, md)
			}
		}
		if db.EmbedLine.MatchString(md) || markdown.InlineEmbed.MatchString(md) || markdown.SecretRef.MatchString(md) || markerLine.MatchString(md) {
			t.Errorf("%s: an embedding, a password or a marker came in:\n%s", name, md)
		}
		for _, want := range []string{"scripts, styles, frames, embedded objects and form fields were left out",
			"links to javascript: addresses were left out, their text was kept", "links to vbscript: addresses were left out, their text was kept",
			"links to data: addresses were left out, their text was kept", "links to file: addresses were left out, their text was kept",
			"pictures inside the file (data: addresses) were left out, their text was kept",
			"pictures with javascript: addresses were left out, their text was kept",
			"pictures of other sites became links to them, nothing was loaded"} {
			if !strings.Contains(strings.Join(warnings, "\n"), want) {
				t.Errorf("%s: no warning %q in %q", name, want, warnings)
			}
		}
		// And rendered, nothing of it runs or loads.
		html := rendered(t, md)
		for _, gone := range []string{"<script", "<iframe", "<img", "<object", "<embed", "<style", "<!--", " on", "javascript:", "data:"} {
			if strings.Contains(html, gone) {
				t.Errorf("%s: rendered with %q:\n%s", name, gone, html)
			}
		}
	}
	single := ReadHTMLPage([]byte(unsafePage), "Unsafe.html")
	if single.Title != "Unsafe" {
		t.Errorf("title: %q", single.Title)
	}
	check("alone", strings.Join(func() (out []string) {
		for _, b := range single.Blocks {
			out = append(out, b.Body)
		}
		return
	}(), "\n\n"), single.Warnings)
	if !strings.Contains(strings.Join(single.Warnings, "\n"), "pictures beside the file cannot come with it alone") {
		t.Errorf("alone: %q", single.Warnings)
	}

	z, err := read1(makeZip(t, zipEntry{name: "Unsafe.html", content: unsafePage}, zipEntry{name: "x", content: "\x89PNG\r\n\x1a\nx"}), DefaultZipLimits)
	if err != nil {
		t.Fatal(err)
	}
	page := z.Root.Kids[0]
	var warnings []string
	for _, w := range z.Warnings {
		if rest, ok := strings.CutPrefix(w, "Unsafe.html: "); ok {
			warnings = append(warnings, rest)
		}
	}
	md := strings.Replace(bodies(page), "![broken](import-picture-00000001)", "broken", 1)
	check("in a zip", md, warnings)
	if len(page.Pictures) != 1 || page.Access != "" || page.Breaks || len(page.Entries) != 0 {
		t.Errorf("in a zip: %+v", page)
	}
}

// TestAPasswordTypedIntoHTMLIsFound: a value that looks like a password typed as text is found in an HTML page, as in
// a Markdown one, alone and in a zip.
func TestAPasswordTypedIntoHTMLIsFound(t *testing.T) {
	page := "<html><body><h1>Router</h1><p>Router password: <b>Sommer2026x</b></p></body></html>"
	if !ReadHTMLPage([]byte(page), "Router.html").Typed() {
		t.Error("alone: not found")
	}
	if ReadHTMLPage([]byte("<p>Nothing secret here</p>"), "Plain.html").Typed() {
		t.Error("alone: found where there is none")
	}
	z, err := read1(makeZip(t, zipEntry{name: "Net/Router.html", content: page}), DefaultZipLimits)
	if err != nil {
		t.Fatal(err)
	}
	if typed := z.Typed(); len(typed) != 1 || typed[0] != "Router.html" {
		t.Errorf("in a zip: %q", typed)
	}
}

// TestHTMLDeepAndOdd: a page nested deeper than it is followed keeps its text; one deeper than the parser reads comes in
// empty and says so; a page that is no HTML at all still comes in as its text.
func TestHTMLDeepAndOdd(t *testing.T) {
	deep := strings.Repeat("<div><span>", 100) + "deep words" + strings.Repeat("</span></div>", 100)
	if p := ReadHTMLPage([]byte(deep), "Deep.html"); len(p.Blocks) != 1 || !strings.Contains(p.Blocks[0].Body, "deep words") {
		t.Errorf("deep: %+v", p.Blocks)
	}
	deeper := strings.Repeat("<div>", 2000) + "deeper words"
	if p := ReadHTMLPage([]byte(deeper), "Deeper.html"); len(p.Blocks) != 0 || len(p.Warnings) != 1 || !strings.Contains(p.Warnings[0], "cannot be read as HTML") {
		t.Errorf("deeper: %+v", p)
	}
	if p := ReadHTMLPage([]byte("just words, no tags"), "Words.htm"); len(p.Blocks) != 1 || p.Blocks[0].Body != "just words, no tags" || p.Title != "Words" {
		t.Errorf("no tags: %+v", p)
	}
}
