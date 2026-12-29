// SPDX-License-Identifier: MIT

package markdown

import (
	"slices"
	"strings"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

// OutsideCode rewrites what of a block's Markdown is no code: rewrite gets each stretch between code blocks and code
// spans and answers what stands there instead. Code stays as it is written.
func OutsideCode(source string, rewrite func(string) string) string {
	src := []byte(source)
	var code []text.Segment
	_ = ast.Walk(engine.Parser().Parse(text.NewReader(src)), func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch n.Kind() {
		case ast.KindFencedCodeBlock, ast.KindCodeBlock:
			for i := range n.Lines().Len() {
				code = append(code, n.Lines().At(i))
			}
		case ast.KindCodeSpan:
			for c := n.FirstChild(); c != nil; c = c.NextSibling() {
				if t, ok := c.(*ast.Text); ok {
					code = append(code, t.Segment)
				}
			}
		}
		return ast.WalkContinue, nil
	})
	slices.SortFunc(code, func(a, b text.Segment) int { return a.Start - b.Start })
	var out strings.Builder
	last := 0
	for _, s := range code {
		if s.Start > last {
			out.WriteString(rewrite(source[last:s.Start]))
		}
		if s.Stop > last {
			out.WriteString(source[max(s.Start, last):s.Stop])
			last = s.Stop
		}
	}
	out.WriteString(rewrite(source[last:]))
	return out.String()
}
