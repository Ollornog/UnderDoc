// SPDX-License-Identifier: MIT

package transfer

import (
	"archive/zip"
	"errors"
	"fmt"
	"html"
	"io"
	"io/fs"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/files"
	"github.com/Ollornog/UnderDoc/internal/markdown"
)

// A zip of folders of Markdown files with their pictures comes in through the importer of a directory (T-111,
// docs/export.md). A zip is a file of a stranger, so all of it is checked before anything of it is read.

// ZipLimits bound a zip that comes in: its entries, the bytes they unpack to, and how deep and how long a name goes.
type ZipLimits struct {
	Entries int
	Bytes   int64
	Depth   int
}

// DefaultZipLimits are the limits of an upload in the web and on the command line.
var DefaultZipLimits = ZipLimits{Entries: 5000, Bytes: 200 << 20, Depth: 16}

// maxZipName is the longest name of one file or directory in a zip.
const maxZipName = 255

// ErrZip is a zip that is not taken; its message says why.
var ErrZip = errors.New("zip not taken")

func badZip(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrZip}, args...)...)
}

// Zip is what a zip holds, ready for db.Import.
type Zip struct {
	Root *db.Node
	// Title is the name of the one folder of the zip that holds pages, "" where pages lie in more places.
	Title    string
	Warnings []string
	// Pages is the file of each page in the zip, to name it by.
	Pages map[*db.Node]string
	// Files reads the pictures the pages name (db.Picture.File).
	Files fs.FS
}

// checkZip checks every entry of a zip and unpacks each to nowhere, so that what it says about itself holds, and returns
// the names of its files.
func checkZip(z *zip.Reader, l ZipLimits) ([]string, error) {
	if len(z.File) > l.Entries {
		return nil, badZip("it holds more than %d entries", l.Entries)
	}
	var names []string
	seen := map[string]bool{}
	var total int64
	for _, f := range z.File {
		name := strings.TrimSuffix(f.Name, "/")
		if !fs.ValidPath(name) || name == "." || strings.ContainsAny(name, "\\\x00") || (len(name) > 1 && name[1] == ':') {
			return nil, badZip("the name %q leads out of its folder or is no name of a file", f.Name)
		}
		parts := strings.Split(name, "/")
		if len(parts) > l.Depth {
			return nil, badZip("%q lies deeper than %d folders", name, l.Depth)
		}
		if slices.ContainsFunc(parts, func(p string) bool { return len(p) > maxZipName }) {
			return nil, badZip("a name is longer than %d bytes", maxZipName)
		}
		if f.FileInfo().IsDir() {
			continue
		}
		if !f.Mode().IsRegular() {
			return nil, badZip("%q is no regular file", name)
		}
		if seen[name] {
			return nil, badZip("%q is there twice", name)
		}
		seen[name] = true
		if f.UncompressedSize64 > uint64(l.Bytes-total) {
			return nil, badZip("it unpacks to more than %d MiB", l.Bytes>>20)
		}
		total += int64(f.UncompressedSize64)
		r, err := f.Open()
		if err != nil {
			return nil, badZip("%q cannot be unpacked", name)
		}
		n, err := io.Copy(io.Discard, io.LimitReader(r, int64(f.UncompressedSize64)+1))
		_ = r.Close()
		if err != nil || n != int64(f.UncompressedSize64) {
			return nil, badZip("%q does not unpack to what the zip says", name)
		}
		names = append(names, name)
	}
	return names, nil
}

// pages shows of a file system only the directories that hold pages or records of an export, so that a directory of
// pictures becomes no empty folder.
type pages struct {
	fs.FS
	keep map[string]bool
}

func (p pages) ReadDir(name string) ([]fs.DirEntry, error) {
	entries, err := fs.ReadDir(p.FS, name)
	return slices.DeleteFunc(entries, func(e fs.DirEntry) bool {
		return e.IsDir() && !p.keep[path.Join(name, e.Name())] || e.Name() == "__MACOSX"
	}), err
}

// isPage tells whether a file of a zip is a page, Markdown or HTML (T-208), or the record of a folder.
func isPage(name string) bool { return isMarkdown(name) || isHTML(name) || path.Base(name) == MetaFile }

// topFolder is the one folder at the top of the zip that holds every page, "" where there is none.
func topFolder(names []string) string {
	top := ""
	for _, n := range names {
		if !isPage(n) {
			continue
		}
		first, _, below := strings.Cut(n, "/")
		if !below || (top != "" && first != top) {
			return ""
		}
		top = first
	}
	return top
}

// ReadZip checks a zip and reads it as Read reads a directory. A zip whose pages all lie in one folder is that folder,
// so the zip of an export with its pictures beside it comes back as it was. A picture a page shows by a relative address
// in the zip is named in Node.Pictures and its address replaced by the picture's token.
func ReadZip(data io.ReaderAt, size int64, l ZipLimits) (*Zip, error) {
	z, err := zip.NewReader(data, size)
	if err != nil {
		return nil, badZip("it cannot be read")
	}
	names, err := checkZip(z, l)
	if err != nil {
		return nil, err
	}
	names = slices.DeleteFunc(names, func(n string) bool { return strings.HasPrefix(n, "__MACOSX/") })
	out := &Zip{Files: z, Pages: map[*db.Node]string{}}
	var tree fs.FS = z
	prefix := ""
	if top := topFolder(names); top != "" {
		if tree, err = fs.Sub(z, top); err != nil {
			return nil, err
		}
		out.Title, prefix = cleanTitle(top), top+"/"
	}
	keep := map[string]bool{}
	for _, n := range names {
		if rel, ok := strings.CutPrefix(n, prefix); ok && isPage(rel) {
			for dir := path.Dir(rel); dir != "."; dir = path.Dir(dir) {
				keep[dir] = true
			}
		}
	}
	r, root, err := read(pages{tree, keep}, true)
	if err != nil {
		return nil, err
	}
	out.Root = root
	taken := r.pictures(z, prefix, names)
	for _, p := range r.pages {
		out.Pages[p.node] = p.file
	}
	for _, w := range r.warnings {
		file, _, _ := strings.Cut(w, ": ")
		if !taken[prefix+file] {
			out.Warnings = append(out.Warnings, w)
		}
	}
	// The reader names what it leaves out of the folders it reads; a folder without pages and what lies beside the one
	// folder of pages it never sees.
	for _, n := range names {
		rel, inside := strings.CutPrefix(n, prefix)
		unseen := !inside || (path.Dir(rel) != "." && !keep[path.Dir(rel)])
		if unseen && !taken[n] && !strings.HasPrefix(path.Base(n), ".") {
			out.Warnings = append(out.Warnings, n+": left out, only Markdown and HTML files and the pictures they show are imported")
		}
	}
	return out, nil
}

// pictureRef is a picture of Markdown: the text before its address, and the address.
var pictureRef = regexp.MustCompile(`(!\[(?:[^\[\]]|\[[^\[\]]*\])*\]\(\s*)(<[^<>]*>|(?:[^()\s]|\([^()\s]*\))+)`)

// pictureUse is a picture in reference notation, ![text][label], ![label][] or ![label]; inline pictures match too and
// are told apart by the "(" that follows them.
var pictureUse = regexp.MustCompile(`!\[((?:[^\[\]]|\[[^\[\]]*\])*)\](?:\[([^\[\]]*)\])?`)

// pictureTag is an <img> of HTML, with its attributes.
var pictureTag = regexp.MustCompile(`(?i)<img\b(?:[^<>"']|"[^"]*"|'[^']*')*>`)

var (
	srcAttribute = regexp.MustCompile(`(?i)\ssrc\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'>]+))`)
	altAttribute = regexp.MustCompile(`(?i)\salt\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'>]+))`)
)

// attribute is the value of an attribute of a tag, "" where it has none.
func attribute(re *regexp.Regexp, tag string) string {
	m := re.FindStringSubmatch(tag)
	if m == nil {
		return ""
	}
	return html.UnescapeString(m[1] + m[2] + m[3])
}

// referencePictures writes every picture in reference notation, whose definition take accepts, in the inline notation.
func referencePictures(s string, references map[string]string, take func(address string) string) string {
	var out strings.Builder
	last := 0
	for _, m := range pictureUse.FindAllStringSubmatchIndex(s, -1) {
		if m[4] < 0 && strings.HasPrefix(s[m[1]:], "(") {
			continue
		}
		text := s[m[2]:m[3]]
		label := text
		if m[4] >= 0 && m[5] > m[4] {
			label = s[m[4]:m[5]]
		}
		address, ok := references[markdown.ReferenceLabel(label)]
		if !ok {
			continue
		}
		token := take(address)
		if token == "" {
			continue
		}
		out.WriteString(s[last:m[0]])
		out.WriteString("![" + text + "](" + token + ")")
		last = m[1]
	}
	return out.String() + s[last:]
}

// pictureTypes are the content types a picture comes in as.
var pictureTypes = []string{"image/png", "image/jpeg", "image/gif", "image/webp", "image/avif", "image/svg+xml"}

// pictures finds the pictures the pages show out of the zip and returns the files taken. The pages were read below
// prefix, the files are named as in the zip.
func (r *reader) pictures(fsys fs.FS, prefix string, names []string) map[string]bool {
	there := map[string]bool{}
	for _, n := range names {
		there[n] = true
	}
	taken := map[string]bool{}
	number := 0
	for _, p := range r.pages {
		tokens := map[string]string{}
		// take is the token of the picture an address of the page leads to, "" where it leads to none of the zip. The
		// page names the picture from then on.
		take := func(address string) string {
			file := target(prefix, p.file, address)
			if !there[file] {
				return ""
			}
			if tokens[file] == "" {
				contentType := detect(fsys, file)
				if !slices.Contains(pictureTypes, contentType) {
					return ""
				}
				number++
				tokens[file] = fmt.Sprintf("import-picture-%08d", number)
				p.node.Pictures = append(p.node.Pictures, db.Picture{Token: tokens[file], File: file, Name: path.Base(file), ContentType: contentType})
				taken[file] = true
			}
			return tokens[file]
		}
		// A definition may stand in another block than the picture that names it, and each block is drawn on its own: so
		// a picture in reference notation becomes an inline one.
		bodies := make([]string, len(p.node.Blocks))
		for i, b := range p.node.Blocks {
			bodies[i] = b.Body
		}
		references := markdown.References(strings.Join(bodies, "\n\n"))
		for i, b := range p.node.Blocks {
			p.node.Blocks[i].Body = markdown.OutsideCode(b.Body, func(s string) string {
				s = pictureRef.ReplaceAllStringFunc(s, func(m string) string {
					parts := pictureRef.FindStringSubmatch(m)
					if token := take(parts[2]); token != "" {
						return parts[1] + token
					}
					return m
				})
				s = referencePictures(s, references, take)
				// Raw HTML is not shown (the renderer drops it), so a taken <img> becomes a picture of Markdown.
				return pictureTag.ReplaceAllStringFunc(s, func(tag string) string {
					token := take(attribute(srcAttribute, tag))
					if token == "" {
						return tag
					}
					alt := strings.NewReplacer("\\", "\\\\", "[", "\\[", "]", "\\]", "\n", " ").Replace(attribute(altAttribute, tag))
					return "![" + alt + "](" + token + ")"
				})
			})
		}
	}
	return taken
}

// target is the file of the zip a relative address in a page below prefix leads to, "" for any other address. An
// address from the root starts where the pages do.
func target(prefix, from, address string) string {
	address = strings.TrimSuffix(strings.TrimPrefix(address, "<"), ">")
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "" || u.Host != "" || u.Path == "" {
		return ""
	}
	if rooted, ok := strings.CutPrefix(u.Path, "/"); ok {
		return path.Join(prefix, rooted)
	}
	return path.Join(prefix, path.Dir(from), u.Path)
}

// detect is the content type of a file of a zip, "" where it cannot be read.
func detect(fsys fs.FS, name string) string {
	f, err := fsys.Open(name)
	if err != nil {
		return ""
	}
	defer func() { _ = f.Close() }()
	head := make([]byte, 512)
	n, err := io.ReadFull(f, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return ""
	}
	return files.Detect(path.Base(name), head[:n])
}

// Typed names the files of the pages with a value that looks like a password typed as text (T-49), by the rule of the
// editor; the values are never named.
func (z *Zip) Typed() []string {
	var out []string
	var walk func(n *db.Node)
	walk = func(n *db.Node) {
		texts := []string{n.Title, n.Description}
		for _, b := range n.Blocks {
			texts = append(texts, b.Body)
		}
		if slices.ContainsFunc(texts, looksLikePassword) {
			name := z.Pages[n]
			if name == "" {
				name = n.Title
			}
			out = append(out, name)
		}
		for _, k := range n.Kids {
			walk(k)
		}
	}
	walk(z.Root)
	return out
}

// HasPictures tells whether a page shows a picture of the zip.
func (z *Zip) HasPictures() bool {
	var has func(n *db.Node) bool
	has = func(n *db.Node) bool {
		return len(n.Pictures) > 0 || slices.ContainsFunc(n.Kids, has)
	}
	return has(z.Root)
}

// Store puts the pictures the pages show into the content store, through put.
func (z *Zip) Store(put func(r io.Reader) (string, int64, error)) error {
	var walk func(n *db.Node) error
	walk = func(n *db.Node) error {
		for i, p := range n.Pictures {
			f, err := z.Files.Open(p.File)
			if err != nil {
				return err
			}
			n.Pictures[i].Blob, n.Pictures[i].Size, err = put(f)
			_ = f.Close()
			if err != nil {
				return fmt.Errorf("the picture %s: %w", p.File, err)
			}
		}
		for _, k := range n.Kids {
			if err := walk(k); err != nil {
				return err
			}
		}
		return nil
	}
	return walk(z.Root)
}
