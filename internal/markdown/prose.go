// SPDX-License-Identifier: MIT

package markdown

import (
	"bytes"
	"regexp"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// proseParser reads like engine, but makes no links of bare addresses: a mail address after @ is a name there, and
// bareAddress takes the web addresses out.
var proseParser = goldmark.New(
	goldmark.WithParser(parser.NewParser(parser.WithBlockParsers(blockParsers()...),
		parser.WithInlineParsers(parser.DefaultInlineParsers()...),
		parser.WithParagraphTransformers(parser.DefaultParagraphTransformers()...))),
	goldmark.WithExtensions(extension.Table, extension.Strikethrough, extension.TaskList, extension.Footnote),
	goldmark.WithParserOptions(
		parser.WithInlineParsers(util.Prioritized(wikiParser{}, 199)),
		parser.WithInlineParsers(util.Prioritized(embedParser{}, 198)),
		parser.WithInlineParsers(util.Prioritized(secretParser{}, 197)),
	),
).Parser()

var bareAddress = regexp.MustCompile(`(?i)(?:\b(?:https?|ftp)://|\bwww\.)[^\s<>\x00]+`)

// Prose returns source with everything blanked that is not running text: code with its info line, HTML with its
// comments and what stands between <code> or <pre> tags, the addresses of links, and formulas ($…$, $$…$$). It keeps the
// length and the line ends; a blanked byte is NUL. Names are looked for in it (T-217).
func Prose(source string) string {
	src := []byte(source)
	out := bytes.Repeat([]byte{0}, len(src))
	for i, c := range src {
		if c == '\n' {
			out[i] = '\n'
		}
	}
	// depth counts the <code> and <pre> tags open in the block of text at hand.
	depth := 0
	_ = ast.Walk(proseParser.Parse(text.NewReader(src)), func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		if n.Type() == ast.TypeBlock {
			depth = 0
		}
		switch node := n.(type) {
		case *ast.CodeSpan:
			return ast.WalkSkipChildren, nil
		case *ast.RawHTML:
			if node.Segments.Len() > 0 {
				first := node.Segments.At(0)
				depth = max(depth+codeTag(string(first.Value(src))), 0)
			}
		case *ast.Text:
			if depth == 0 {
				copy(out[node.Segment.Start:node.Segment.Stop], src[node.Segment.Start:node.Segment.Stop])
			}
		}
		return ast.WalkContinue, nil
	})
	for _, at := range bareAddress.FindAllIndex(out, -1) {
		clear(out[at[0]:at[1]])
	}
	blankFormulas(src, out)
	return string(out)
}

// codeTag says how an HTML tag changes the depth of code: 1 for one that opens, -1 for one that closes, else 0.
func codeTag(tag string) int {
	tag = strings.ToLower(tag)
	by := 1
	if strings.HasPrefix(tag, "</") {
		by, tag = -1, tag[2:]
	} else {
		tag = strings.TrimPrefix(tag, "<")
	}
	for _, name := range []string{"code", "pre"} {
		if rest, ok := strings.CutPrefix(tag, name); ok && rest != "" && strings.ContainsRune(" \t\r\n/>", rune(rest[0])) {
			return by
		}
	}
	return 0
}

// blankFormulas blanks in out what stands between the dollars of a formula. A dollar counts where out kept it (not in
// code) and no backslash stands before it. $$ pairs with the next $$; $ with the next $ of its line that no space
// precedes and no digit follows, and only when no space follows the opening one, so that prices stay text.
func blankFormulas(src, out []byte) {
	dollar := func(i int) bool { return out[i] == '$' && (i == 0 || src[i-1] != '\\') }
	space := func(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' }
	blank := func(from, to int) {
		for i := from; i < to; i++ {
			if out[i] != '\n' {
				out[i] = 0
			}
		}
	}
	// Whether a dollar closes does not depend on the one that opened, so after a search that found none, no later opener
	// searches the same stretch again: one pass, however many dollars a text holds.
	noDouble, noSingle := false, 0
	for i := 0; i+1 < len(out); i++ {
		if !dollar(i) {
			continue
		}
		if out[i+1] == '$' {
			found := false
			for j := i + 2; !noDouble && j+1 < len(out); j++ {
				if dollar(j) && out[j+1] == '$' {
					blank(i, j+2)
					i, found = j, true
					break
				}
			}
			noDouble = noDouble || !found
			i++
			continue
		}
		if i < noSingle || space(src[i+1]) {
			continue
		}
		j := i + 1
		for ; j < len(out) && src[j] != '\n'; j++ {
			if dollar(j) && !space(src[j-1]) && (j+1 == len(src) || src[j+1] < '0' || src[j+1] > '9') {
				blank(i, j+1)
				i = j
				break
			}
		}
		if j == len(out) || src[j] == '\n' {
			noSingle = j
		}
	}
}
