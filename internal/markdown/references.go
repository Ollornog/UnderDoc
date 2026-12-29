// SPDX-License-Identifier: MIT

package markdown

import (
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// References returns the link reference definitions of a source ([label]: address), by ReferenceLabel.
func References(source string) map[string]string {
	ctx := parser.NewContext()
	engine.Parser().Parse(text.NewReader([]byte(source)), parser.WithContext(ctx))
	out := map[string]string{}
	for _, r := range ctx.References() {
		out[ReferenceLabel(string(r.Label()))] = string(r.Destination())
	}
	return out
}

// ReferenceLabel is a label as two that name the same definition compare: case and runs of space do not count.
func ReferenceLabel(label string) string {
	return util.ToLinkReference([]byte(label))
}
