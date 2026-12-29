// SPDX-License-Identifier: MIT

package transfer

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strconv"
	"strings"
	"testing"
)

type zipEntry struct {
	name, content string
	mode          fs.FileMode
}

func makeZip(t *testing.T, entries ...zipEntry) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for _, e := range entries {
		h := &zip.FileHeader{Name: e.name, Method: zip.Deflate}
		if e.mode != 0 {
			h.SetMode(e.mode)
		}
		w, err := z.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasSuffix(e.name, "/") {
			_, _ = io.WriteString(w, e.content)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func read1(data []byte, l ZipLimits) (*Zip, error) {
	return ReadZip(bytes.NewReader(data), int64(len(data)), l)
}

// TestZipAttacks (T-111): a zip that leads outside its folder, holds anything but regular files, is too large, too
// wide or too deep, or lies about its sizes is refused whole.
func TestZipAttacks(t *testing.T) {
	small := ZipLimits{Entries: 4, Bytes: 1000, Depth: 3}
	page := zipEntry{name: "A.md", content: "# A\n"}
	// lying has a central directory that says a file unpacks to 4 bytes where it holds 100.
	lying := makeZip(t, zipEntry{name: "L.md", content: strings.Repeat("x", 100)})
	at := bytes.Index(lying, []byte("PK\x01\x02"))
	binary.LittleEndian.PutUint32(lying[at+24:], 4)
	for name, c := range map[string]struct {
		data []byte
		want string
	}{
		"up":         {makeZip(t, page, zipEntry{name: "../evil.md"}), "leads out"},
		"up inside":  {makeZip(t, page, zipEntry{name: "a/../../evil.md"}), "leads out"},
		"rooted":     {makeZip(t, zipEntry{name: "/etc/evil.md"}), "leads out"},
		"backslash":  {makeZip(t, zipEntry{name: `..\evil.md`}), "leads out"},
		"drive":      {makeZip(t, zipEntry{name: "C:/evil.md"}), "leads out"},
		"link":       {makeZip(t, zipEntry{name: "l.md", content: "/etc/passwd", mode: fs.ModeSymlink | 0o777}), "no regular file"},
		"twice":      {makeZip(t, page, page), "twice"},
		"too many":   {makeZip(t, page, zipEntry{name: "B.md"}, zipEntry{name: "C.md"}, zipEntry{name: "D.md"}, zipEntry{name: "E.md"}), "more than 4 entries"},
		"too large":  {makeZip(t, zipEntry{name: "A.md", content: strings.Repeat("a", 600)}, zipEntry{name: "B.md", content: strings.Repeat("b", 600)}), "unpacks to more"},
		"one bomb":   {makeZip(t, zipEntry{name: "bomb.bin", content: strings.Repeat("\x00", 1<<20)}), "unpacks to more"},
		"too deep":   {makeZip(t, zipEntry{name: "a/b/c/d.md"}), "deeper than 3"},
		"long name":  {makeZip(t, zipEntry{name: strings.Repeat("n", 300) + ".md"}), "longer than"},
		"lying size": {lying, "does not unpack"},
		"no zip":     {[]byte("PK\x03\x04nonsense"), "cannot be read"},
	} {
		z, err := read1(c.data, small)
		if !errors.Is(err, ErrZip) || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v %+v", name, err, z)
		}
	}
	if _, err := read1(makeZip(t, page, zipEntry{name: "a/b/c.md", content: "# C\n"}), small); err != nil {
		t.Errorf("within the limits: %v", err)
	}
}

// TestZipTree (T-111): a zip of one folder is that folder; folders of pictures alone and the clutter of a Mac are no
// pages; a picture is taken only where it is one and the page shows it by an address inside the zip.
func TestZipTree(t *testing.T) {
	png := "\x89PNG\r\n\x1a\nx"
	z, err := read1(makeZip(t,
		zipEntry{name: "W/"},
		zipEntry{name: "W/P.md", content: "# P\n\n![a](pics/a%20b.png) ![web](https://example.org/x.png) ![up](../../x.png) ![no](pics/fake.png) ![gone](gone.png)\n\n`![c](pics/a%20b.png)`\n"},
		zipEntry{name: "W/pics/a b.png", content: png},
		zipEntry{name: "W/pics/fake.png", content: "<html><script>x</script>"},
		zipEntry{name: "__MACOSX/W/P.md", content: "junk"},
	), DefaultZipLimits)
	if err != nil {
		t.Fatal(err)
	}
	if z.Title != "W" || len(z.Root.Kids) != 1 || z.Root.Kids[0].Title != "P" {
		t.Fatalf("tree: %q %+v", z.Title, z.Root.Kids)
	}
	p := z.Root.Kids[0]
	if len(p.Pictures) != 1 || p.Pictures[0].File != "W/pics/a b.png" || p.Pictures[0].ContentType != "image/png" || !z.HasPictures() {
		t.Fatalf("pictures: %+v", p.Pictures)
	}
	body := p.Blocks[0].Body
	for _, want := range []string{"![a](" + p.Pictures[0].Token + ")", "(https://example.org/x.png)", "(../../x.png)", "(pics/fake.png)", "(gone.png)", "`![c](pics/a%20b.png)`"} {
		if !strings.Contains(body, want) {
			t.Errorf("lacks %q: %s", want, body)
		}
	}
	if len(z.Warnings) != 1 || !strings.Contains(z.Warnings[0], "pics/fake.png") {
		t.Errorf("warnings: %q", z.Warnings)
	}
}

// TestZipPictureTokens (T-111): every picture of every page has its own token, none the start of another; the zip of a
// Markdown export, its pages in one folder and the pictures beside it, is that folder.
func TestZipPictureTokens(t *testing.T) {
	png := "\x89PNG\r\n\x1a\n"
	entries := []zipEntry{{name: "Ops/A.md", content: "# A\n\n![a](../_pictures/a.png)\n\n![r](/own/r.png)\n"}, {name: "Ops/own/r.png", content: png + "r"}, {name: "_pictures/a.png", content: png + "a"}, {name: "notes.txt", content: "x"}}
	b := "# B\n\n"
	for i := range 25 {
		b += fmt.Sprintf("![%d](../_pictures/p(%d).png)\n\n", i, i)
		entries = append(entries, zipEntry{name: fmt.Sprintf("_pictures/p(%d).png", i), content: png + strconv.Itoa(i)})
	}
	z, err := read1(makeZip(t, append(entries, zipEntry{name: "Ops/B.md", content: b})...), DefaultZipLimits)
	if err != nil {
		t.Fatal(err)
	}
	if z.Title != "Ops" || len(z.Root.Kids) != 2 {
		t.Fatalf("tree: %q %+v", z.Title, z.Root.Kids)
	}
	if len(z.Warnings) != 1 || !strings.HasPrefix(z.Warnings[0], "notes.txt: ") {
		t.Errorf("warnings: %q", z.Warnings)
	}
	seen := []string{}
	for _, p := range z.Root.Kids {
		for _, picture := range p.Pictures {
			for _, other := range seen {
				if strings.HasPrefix(picture.Token, other) || strings.HasPrefix(other, picture.Token) {
					t.Errorf("the tokens %q and %q begin alike", picture.Token, other)
				}
			}
			seen = append(seen, picture.Token)
		}
	}
	// An address from the root starts where the pages do.
	if len(seen) != 27 {
		t.Errorf("%d pictures", len(seen))
	}
	// Pages in two folders make neither of them the top.
	z, err = read1(makeZip(t, zipEntry{name: "X/A.md", content: "# A\n"}, zipEntry{name: "Y/B.md", content: "# B\n"}), DefaultZipLimits)
	if err != nil {
		t.Fatal(err)
	}
	if z.Title != "" || len(z.Root.Kids) != 2 {
		t.Errorf("two folders: %q %+v", z.Title, z.Root.Kids)
	}
}

// TestZipPicturesInReferenceAndHTML: pictures in reference notation, also with the definition under another heading, and
// <img> of HTML are taken as inline pictures; code, other addresses and links stay (T-144).
func TestZipPicturesInReferenceAndHTML(t *testing.T) {
	png := "\x89PNG\r\n\x1a\n"
	page := "# A\n\n## One\n\n![full][Logo]\n\n![collapsed][]\n\n![shortcut]\n\n![far](https://example.com/x.png) ![away][web] ![none]\n\n" +
		"`![logo]` and [logo]\n\n```\n<img src=\"a.png\">\n```\n\n<img width=\"40\" alt='An [odd] &amp; alt' src=\"b.png\" />\n\n" +
		"<IMG SRC=c.png>\n\n<img data-src=\"d.png\" src=\"https://example.com/y.png\">\n\n## Two\n\n" +
		"[logo]: full.png \"A title\"\n[collapsed]: <collapsed.png>\n[shortcut]: shortcut.png\n[web]: https://example.com/z.png\n"
	entries := []zipEntry{{name: "Ops/A.md", content: page}}
	for i, n := range []string{"full", "collapsed", "shortcut", "a", "b", "c", "d"} {
		entries = append(entries, zipEntry{name: "Ops/" + n + ".png", content: png + strconv.Itoa(i)})
	}
	z, err := read1(makeZip(t, entries...), DefaultZipLimits)
	if err != nil {
		t.Fatal(err)
	}
	p := z.Root.Kids[0]
	token := map[string]string{}
	for _, picture := range p.Pictures {
		token[picture.Name] = picture.Token
	}
	if len(token) != 5 {
		t.Fatalf("pictures: %+v", p.Pictures)
	}
	var bodies []string
	for _, b := range p.Blocks {
		bodies = append(bodies, b.Body)
	}
	got := strings.Join(bodies, "\n\n")
	for _, want := range []string{
		"![full](" + token["full.png"] + ")", "![collapsed](" + token["collapsed.png"] + ")", "![shortcut](" + token["shortcut.png"] + ")",
		`![An \[odd\] & alt](` + token["b.png"] + ")", "![](" + token["c.png"] + ")",
		"![far](https://example.com/x.png) ![away][web] ![none]", "`![logo]` and [logo]", "<img src=\"a.png\">",
		`<img data-src="d.png" src="https://example.com/y.png">`, `[logo]: full.png "A title"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	for _, w := range z.Warnings {
		if !strings.HasPrefix(w, "Ops/a.png: ") && !strings.HasPrefix(w, "Ops/d.png: ") && !strings.HasPrefix(w, "a.png: ") && !strings.HasPrefix(w, "d.png: ") {
			t.Errorf("warning: %q", w)
		}
	}
}
