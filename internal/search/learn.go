// SPDX-License-Identifier: MIT

package search

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// What search learns from use (T-25): the queries it keeps are made alike, so that "Kasse " and "kasse" count as one,
// and only short queries of words are learned from. Codes stay exact (ADR-24): a query with a code never becomes or
// gets a synonym.
const (
	maxLearnRunes = 80
	maxLearnWords = 5
	// MaxAlso is how many learned synonyms one search also searches.
	MaxAlso = 2
)

// LearnQuery makes a query the way search learns it: lower case, single spaces, at most maxLearnRunes. Empty means
// there is nothing to keep.
func LearnQuery(text string) string {
	text = strings.ToLower(strings.Join(strings.Fields(text), " "))
	if utf8.RuneCountInString(text) > maxLearnRunes || utf8.RuneCountInString(text) < 2 {
		return ""
	}
	return text
}

// Learnable tells whether synonyms and related searches may be learned from a query, and given to it: a few words, no
// code, at least one letter.
func Learnable(query string) bool {
	if query == "" || len(FindCodes(query)) > 0 || len(strings.Fields(query)) > maxLearnWords {
		return false
	}
	return strings.ContainsFunc(query, unicode.IsLetter)
}

// Refines tells whether one query only goes on from the other, as while typing ("druck", "drucker") or by adding a word
// ("drucker", "drucker treiber"): that says more, not the same in other words.
func Refines(a, b string) bool {
	return strings.HasPrefix(a, b) || strings.HasPrefix(b, a)
}

// Also returns what a query also searches, given the learned synonyms of it and of its words (from, to): the query
// with the synonym of the whole query, or of one word put in. At most MaxAlso, in the order given, none twice and none
// the query itself; from names the synonym each came from.
func Also(query string, synonyms [][2]string) (out []string, from []int) {
	if !Learnable(query) {
		return nil, nil
	}
	words := strings.Fields(query)
	for i, s := range synonyms {
		if len(out) >= MaxAlso {
			break
		}
		a, b := s[0], s[1]
		alt := ""
		switch {
		case a == query:
			alt = b
		case len(strings.Fields(a)) == 1 && len(strings.Fields(b)) == 1 && slices.Contains(words, a):
			replaced := slices.Clone(words)
			for j, w := range replaced {
				if w == a {
					replaced[j] = b
				}
			}
			alt = strings.Join(replaced, " ")
		}
		if alt != "" && alt != query && Learnable(alt) && !slices.Contains(out, alt) {
			out, from = append(out, alt), append(from, i)
		}
	}
	return out, from
}

// LearnKeys returns what the learned synonyms of a query are looked up by: the query and each of its words.
func LearnKeys(query string) []string {
	if !Learnable(query) {
		return nil
	}
	keys := []string{query}
	for _, w := range strings.Fields(query) {
		if !slices.Contains(keys, w) {
			keys = append(keys, w)
		}
	}
	return keys
}
