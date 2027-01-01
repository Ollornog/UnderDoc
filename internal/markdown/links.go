// SPDX-License-Identifier: MIT

package markdown

import (
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

// Destinations returns where the links of a Markdown text lead, as written and in the order of the text: links, and
// bare addresses the renderer turns into links. Code is no link, and neither is a picture. Wiki links are not named,
// Render resolves them.
func Destinations(source string) []string {
	src := []byte(source)
	var out []string
	_ = ast.Walk(engine.Parser().Parse(text.NewReader(src)), func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch v := n.(type) {
		case *ast.Link:
			out = append(out, string(v.Destination))
		case *ast.AutoLink:
			if v.AutoLinkType == ast.AutoLinkURL {
				out = append(out, string(v.URL(src)))
			}
		}
		return ast.WalkContinue, nil
	})
	return out
}
