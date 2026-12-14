// SPDX-License-Identifier: MIT

package markdown

import (
	"bytes"
	"strings"

	"github.com/yuin/goldmark/ast"
	east "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// PasswordCell is what a password of a page (ADR-7) becomes in the text of a table that leaves UnderDoc (ADR-37): never
// the password, never its reference.
const PasswordCell = "(password)"

// Tables returns the tables of a text, in their order, each as rows of cells of plain text, the head first (ADR-37):
// marks of emphasis and links give their text, a password gives PasswordCell, an inline embedding what part(ref)
// answers for it (the part as its reader may read it, or a word for it), raw HTML nothing.
func Tables(source string, part func(ref string) string) [][][]string {
	src := []byte(source)
	root := engine.Parser().Parse(text.NewReader(src))
	var out [][][]string
	_ = ast.Walk(root, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		table, ok := n.(*east.Table)
		if !entering || !ok {
			return ast.WalkContinue, nil
		}
		var rows [][]string
		for row := table.FirstChild(); row != nil; row = row.NextSibling() {
			var cells []string
			for cell := row.FirstChild(); cell != nil; cell = cell.NextSibling() {
				var b strings.Builder
				cellText(cell, src, &b, part)
				cells = append(cells, strings.TrimSpace(b.String()))
			}
			rows = append(rows, cells)
		}
		out = append(out, rows)
		return ast.WalkSkipChildren, nil
	})
	return out
}

func cellText(n ast.Node, source []byte, b *strings.Builder, part func(string) string) {
	switch v := n.(type) {
	case *ast.Text:
		value := v.Value(source)
		if _, code := v.Parent().(*ast.CodeSpan); code {
			// In a table, \| stands for a bar inside code too (GFM); nothing else is escaped in code.
			value = bytes.ReplaceAll(value, []byte(`\|`), []byte("|"))
		} else {
			value = util.ResolveEntityNames(util.ResolveNumericReferences(util.UnescapePunctuations(value)))
		}
		b.Write(value)
		if v.SoftLineBreak() || v.HardLineBreak() {
			b.WriteByte(' ')
		}
	case *ast.String:
		b.Write(v.Value)
	case *ast.AutoLink:
		b.Write(v.Label(source))
	case *WikiLink:
		b.WriteString(v.label())
	case *secretNode:
		b.WriteString(PasswordCell)
		return
	case *inlineEmbed:
		if part != nil {
			b.WriteString(part(v.ref))
		}
		return
	case *ast.RawHTML:
		return
	}
	for child := n.FirstChild(); child != nil; child = child.NextSibling() {
		cellText(child, source, b, part)
	}
}
