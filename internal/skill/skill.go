// SPDX-License-Identifier: MIT

// Package skill reads the skill an operator puts beside an instance for its agents (T-188, docs/mcp.md): a SKILL.md with
// its pages, and a block for the user's CLAUDE.md. The MCP server names its version and hands out its files.
//
// The folder is read once, at the start, into memory: nothing a request names ever reaches the disk. Only regular files
// ending in .md are read, never a link, so nothing outside the folder comes into it; hidden files are passed over.
package skill

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"go.yaml.in/yaml/v4"
)

const (
	// MainFile is the file that names the skill: its front matter carries name and version.
	MainFile = "SKILL.md"
	// BlockFile is the block for the user's CLAUDE.md. It is not a file of the skill.
	BlockFile = "claude-block.md"

	// MaxFile is the most one file of a skill holds: an answer of one file stays below what clients keep in their
	// context (Claude Code puts a result above 50,000 characters into a file).
	MaxFile = 48_000
	// MaxBlock is the most the block for CLAUDE.md holds; it goes into every session of the user.
	MaxBlock = 16_000
	// MaxFiles is the most files a skill has, MaxTotal the most they hold together.
	MaxFiles = 32
	MaxTotal = 256 << 10
	// maxDepth is how deep its folders go, the file included.
	maxDepth = 4
)

// Skill is a skill as read at the start.
type Skill struct {
	// Name is the folder the client keeps it in, Version what its instructions name: a local copy is current only with
	// exactly this version.
	Name, Version string
	// Files are the files by their paths, MainFile last: a client that writes them in this order and breaks off keeps
	// the old version and tries again.
	Files []File
	// Block is the block for the user's CLAUDE.md, nil without one.
	Block *Block
}

// File is one file of a skill, its path apart by slashes.
type File struct{ Path, Text string }

// Block is a block for CLAUDE.md, from its first line, Start, to its last, End: a client replaces what stands between
// them, both included.
type Block struct{ Text, Start, End string }

// File returns the file of exactly this path.
func (s *Skill) File(p string) (File, bool) {
	for _, f := range s.Files {
		if f.Path == p {
			return f, true
		}
	}
	return File{}, false
}

var (
	nameForm    = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)
	versionForm = regexp.MustCompile(`^[0-9A-Za-z][0-9A-Za-z._+-]{0,31}$`)
	// segmentForm is a name of a file or folder that a client can safely write on any system.
	segmentForm = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]{0,99}$`)
)

// Load reads the skill in dir.
func Load(dir string) (*Skill, error) {
	// The root holds every open below dir, also against a link swapped in meanwhile.
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	s := &Skill{}
	total := 0
	err = fs.WalkDir(root.FS(), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p == "." {
			return nil
		}
		if strings.HasPrefix(d.Name(), ".") {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if !segmentForm.MatchString(d.Name()) {
			return fmt.Errorf("%q: a name of letters, digits, dots, dashes and underscores is expected", p)
		}
		if strings.Count(p, "/") >= maxDepth {
			return fmt.Errorf("%s: more than %d folders deep", p, maxDepth)
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("%s: not a regular file: links and devices are not read", p)
		}
		if path.Ext(p) != ".md" {
			return fmt.Errorf("%s: a skill holds only files ending in .md", p)
		}
		limit := MaxFile
		if p == BlockFile {
			limit = MaxBlock
		}
		text, err := read(root, p, limit)
		if err != nil {
			return err
		}
		if p == BlockFile {
			s.Block, err = parseBlock(text)
			return err
		}
		if total += len(text); total > MaxTotal {
			return fmt.Errorf("the files hold more than %d bytes together", MaxTotal)
		}
		if len(s.Files) == MaxFiles {
			return fmt.Errorf("more than %d files", MaxFiles)
		}
		s.Files = append(s.Files, File{Path: p, Text: text})
		return nil
	})
	if err != nil {
		return nil, err
	}
	main, ok := s.File(MainFile)
	if !ok {
		return nil, errors.New("there is no " + MainFile)
	}
	if s.Name, s.Version, err = frontMatter(main.Text); err != nil {
		return nil, fmt.Errorf("%s: %w", MainFile, err)
	}
	slices.SortFunc(s.Files, func(a, b File) int {
		if (a.Path == MainFile) != (b.Path == MainFile) {
			if a.Path == MainFile {
				return 1
			}
			return -1
		}
		return strings.Compare(a.Path, b.Path)
	})
	return s, nil
}

// read reads a text file of at most limit bytes, its line ends as LF and ending in one.
func read(root *os.Root, p string, limit int) (string, error) {
	f, err := root.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, int64(limit)+1))
	if err != nil {
		return "", fmt.Errorf("%s: %w", p, err)
	}
	if len(data) > limit {
		return "", fmt.Errorf("%s: more than %d bytes", p, limit)
	}
	text := strings.ReplaceAll(strings.TrimPrefix(string(data), "\ufeff"), "\r\n", "\n")
	if !utf8.ValidString(text) || strings.ContainsRune(text, 0) {
		return "", fmt.Errorf("%s: not text in UTF-8", p)
	}
	if strings.TrimSpace(text) == "" {
		return "", fmt.Errorf("%s: empty", p)
	}
	if !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	return text, nil
}

// frontMatter reads name and version from the front matter of the main file.
func frontMatter(text string) (string, string, error) {
	rest, ok := strings.CutPrefix(text, "---\n")
	head, _, found := strings.Cut(rest, "\n---\n")
	if !ok || !found {
		return "", "", errors.New("front matter with name and version between two lines --- is expected at the start")
	}
	var front struct {
		Name    string `yaml:"name"`
		Version string `yaml:"version"`
	}
	if err := yaml.Unmarshal([]byte(head), &front); err != nil {
		return "", "", fmt.Errorf("front matter: %w", err)
	}
	if !nameForm.MatchString(front.Name) {
		return "", "", errors.New("name: small letters, digits and dashes, 1 to 64")
	}
	if !versionForm.MatchString(front.Version) {
		return "", "", errors.New("version: letters, digits and . _ + -, 1 to 32")
	}
	return front.Name, front.Version, nil
}

// parseBlock takes the first and last line of a block as its markers: comments of one line each, different from one
// another and standing there once, so that a client finds exactly the old block.
func parseBlock(text string) (*Block, error) {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	start, end := lines[0], lines[len(lines)-1]
	marker := func(line string) bool {
		return strings.HasPrefix(line, "<!--") && strings.HasSuffix(line, "-->") && strings.Count(line, "<!--") == 1 &&
			strings.Count(line, "-->") == 1 && !strings.Contains(line, "`")
	}
	count := func(line string) int {
		n := 0
		for _, l := range lines {
			if l == line {
				n++
			}
		}
		return n
	}
	if len(lines) < 2 || !marker(start) || !marker(end) || start == end || count(start) != 1 || count(end) != 1 {
		return nil, fmt.Errorf("%s: its first and last line are expected to be two different comments <!-- … -->, each "+
			"standing there once: the markers around the block", BlockFile)
	}
	return &Block{Text: strings.Join(lines, "\n") + "\n", Start: start, End: end}, nil
}
