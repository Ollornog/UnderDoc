// SPDX-License-Identifier: MIT

package transfer

import (
	"strconv"
	"strings"
	"time"

	"github.com/Ollornog/UnderDoc/internal/db"
)

// The Git history of a wiki becomes the versions of its pages (T-109). Each state of a page in a commit is split into
// blocks as the import splits the page today, and its blocks are matched back, state by state from today, to the blocks
// they became: the longest common subsequence over their text, and over their heading where the text changed. Today's
// blocks keep their IDs; a block of the past that is not there today gets a number after the highest. The versions
// carry the time of their commit, never later than the import, and the name of who wrote it in Git as the author of
// their origin; the account of the version is always whoever imports, so nothing in the history gives a right.

// MaxPageVersions is how many states of a page the history brings at most: the newest ones; the import names the
// older ones it left out.
const MaxPageVersions = 500

// historyState is one state of a page in its history: its blocks as the import splits them, who wrote it, when.
type historyState struct {
	blocks []string
	author string
	at     time.Time
}

// blockHistory gives the versions of the blocks of a page from its states, oldest first: the first state a version of
// each of its blocks, every later state a version of each block it changed and a deletion of each it took out. today
// are the blocks of the page as the import reads them (raw their text before links became links to objects), next the
// number of the next block. It returns the versions in the order they happened and the next block after them.
func blockHistory(today []db.Block, raw []string, states []historyState, next int, now time.Time) ([]db.BlockVersion, int) {
	if len(states) == 0 {
		return nil, next
	}
	ids := make([][]string, len(states))
	laterIDs := make([]string, len(today))
	for i, b := range today {
		laterIDs[i] = b.ID
	}
	later := raw
	for k := len(states) - 1; k >= 0; k-- {
		cur := states[k].blocks
		match := matchBlocks(cur, later)
		ids[k] = make([]string, len(cur))
		for i, j := range match {
			if j >= 0 {
				ids[k][i] = laterIDs[j]
			} else {
				ids[k][i] = "b" + strconv.Itoa(next)
				next++
			}
		}
		later, laterIDs = cur, ids[k]
	}
	var out []db.BlockVersion
	prev := map[string]string{}
	var order []string
	for k, s := range states {
		at := s.at
		if at.After(now) || at.IsZero() {
			// A commit dated later than the import would stay visible to a reader who comes later (T-67).
			at = now
		}
		cur := map[string]string{}
		for i, body := range s.blocks {
			id := ids[k][i]
			cur[id] = body
			if before, ok := prev[id]; !ok || before != body {
				out = append(out, db.BlockVersion{Block: id, Body: &s.blocks[i], OriginAuthor: s.author, At: at})
			}
		}
		for _, id := range order {
			if _, ok := cur[id]; !ok {
				out = append(out, db.BlockVersion{Block: id, OriginAuthor: s.author, At: at})
			}
		}
		prev, order = cur, ids[k]
	}
	// What the last state has and today not went out after the last commit: taken out at the import.
	kept := map[string]bool{}
	for _, b := range today {
		kept[b.ID] = true
	}
	for _, id := range order {
		if !kept[id] {
			out = append(out, db.BlockVersion{Block: id, At: now})
		}
	}
	return out, next
}

// matchBlocks pairs the blocks of an older state with those of the newer one, keeping their order: for each block of
// older the index of its block in newer, or -1. Equal text weighs most, then an equal heading, so a block whose text
// changed under the same heading is still the same block, then a text that kept at least half of itself at its start
// and end, an edit of a block without a heading or of its heading.
func matchBlocks(older, newer []string) []int {
	weight := func(a, b string) int {
		switch {
		case a == b:
			return 3
		case heading(a) != "" && heading(a) == heading(b):
			return 2
		case similar(a, b):
			return 1
		}
		return 0
	}
	n, m := len(older), len(newer)
	score := make([][]int, n+1)
	for i := range score {
		score[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			best := max(score[i+1][j], score[i][j+1])
			if w := weight(older[i], newer[j]); w > 0 {
				best = max(best, score[i+1][j+1]+w)
			}
			score[i][j] = best
		}
	}
	out := make([]int, n)
	for i := range out {
		out[i] = -1
	}
	for i, j := 0, 0; i < n && j < m; {
		if w := weight(older[i], newer[j]); w > 0 && score[i][j] == score[i+1][j+1]+w {
			out[i] = j
			i++
			j++
		} else if score[i+1][j] >= score[i][j+1] {
			i++
		} else {
			j++
		}
	}
	return out
}

// heading is the first line of a block where it is a heading, trimmed; else "".
func heading(body string) string {
	line, _, _ := strings.Cut(strings.TrimLeft(body, "\n"), "\n")
	line = strings.TrimSpace(line)
	if strings.HasPrefix(line, "#") {
		return line
	}
	return ""
}

// similar tells whether two texts share at least half of the longer one at their start and end together.
func similar(a, b string) bool {
	x, y := []rune(a), []rune(b)
	n := min(len(x), len(y))
	pre := 0
	for pre < n && x[pre] == y[pre] {
		pre++
	}
	suf := 0
	for suf < n-pre && x[len(x)-1-suf] == y[len(y)-1-suf] {
		suf++
	}
	return 2*(pre+suf) >= max(len(x), len(y)) && pre+suf > 0
}
