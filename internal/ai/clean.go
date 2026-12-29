// SPDX-License-Identifier: MIT

package ai

import (
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/Ollornog/UnderDoc/internal/plain"
)

// Removed stands where a password was.
const Removed = "[password removed]"

var (
	secretRef = regexp.MustCompile(`::secret\{[^}\n]*\}`)
	// labelled is a label anywhere in a line, not only at its start as the editor reads it ("… My password: x").
	labelled = regexp.MustCompile(`(?i)(\b(?:[a-z0-9_-]*(?:passw[a-z]*|passwort|kennwort)|passphrase|pwd?|pin|secret|geheimnis|token|api[ _-]?key)\s*[:=]\s*)([^\s\[][^\s]{0,199})`)
	// stands is what stands in for a value instead of being one, after a label in the middle of a line.
	stands = regexp.MustCompile(`(?i)^(?:see|ask|siehe|frag|none|keins?|n/?a|-+|\*+|•+|…+|\.{2,}|x{3,}|<[^>]*>|\{\{.*\}\}|::secret\{.*)$`)
	// The forms of code the rule of the editor does not read: a key in quotes (JSON, YAML), an option with a space, a
	// password in an address, and a bearer token.
	quotedKey = regexp.MustCompile(`(?i)(["'][^"'\n]*(?:passw|kennwort|passphrase|secret|geheimnis|token|api[_-]?key|pwd)[^"'\n]*["']\s*[:=]\s*)(["']?)([^"'\s,;}]{1,200})`)
	option    = regexp.MustCompile(`(?i)(--?(?:password|passwd|passphrase|pass|pwd|token|secret|api-?key)[ \t]+)([^\s-][^\s]{0,199})`)
	inAddress = regexp.MustCompile(`(://[^/\s:@]+:)([^@\s/]+)(@)`)
	bearer    = regexp.MustCompile(`(?i)(bearer\s+)([A-Za-z0-9._~+/=-]{8,})`)
)

// Clean takes out of a text what must never reach a model (ADR-39): every reference to a password of a page, and every
// value that looks like a password typed as text. It reads every line by the rule of the editor (ADR-7, package plain),
// code, indented code and comments included, which the editor leaves alone so as not to ask without need: here a false
// alarm costs a word and a miss a password. A text is cleaned whole, before it is cut to size.
func Clean(text string) string {
	text = secretRef.ReplaceAllString(text, "")
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		lines[i] = cleanLine(line)
	}
	text = strings.Join(lines, "\n")
	text = quotedKey.ReplaceAllString(text, "${1}${2}"+Removed)
	text = labelled.ReplaceAllStringFunc(text, func(m string) string {
		parts := labelled.FindStringSubmatch(m)
		if stands.MatchString(strings.TrimRight(parts[2], ".,;:)")) {
			return m
		}
		return parts[1] + Removed
	})
	text = option.ReplaceAllString(text, "${1}"+Removed)
	text = inAddress.ReplaceAllString(text, "${1}"+Removed+"${3}")
	return bearer.ReplaceAllString(text, "${1}"+Removed)
}

// cleanLine reads one line as if it stood alone outside of code: without its indent, with the marks of code and of
// comments as spaces, so that the rule of the editor reads it, and puts Removed where it finds a value.
func cleanLine(line string) string {
	runes := []rune(line)
	seen := slices.Clone(runes)
	tildeFence := strings.HasPrefix(strings.TrimSpace(line), "~~~")
	for k, r := range seen {
		if r == '`' || (r == '~' && tildeFence) {
			seen[k] = ' '
		}
	}
	if read := []rune(strings.NewReplacer("<!--", "    ", "-->", "   ").Replace(string(seen))); len(read) == len(seen) {
		seen = read
	}
	indent := 0
	for indent < len(seen) && unicode.IsSpace(seen[indent]) {
		indent++
	}
	found := plain.Find(string(seen[indent:]))
	if len(found) == 0 {
		return line
	}
	var b strings.Builder
	at := 0
	for _, v := range found {
		from, to := indent+v.From, indent+v.To
		if from < at || to > len(runes) {
			continue
		}
		b.WriteString(string(runes[at:from]))
		b.WriteString(Removed)
		at = to
	}
	b.WriteString(string(runes[at:]))
	return b.String()
}
