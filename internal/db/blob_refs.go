// SPDX-License-Identifier: MIT

package db

import "strings"

// blobRefs names every column of the database that keeps a blob of the store, with the query that reads the hashes in
// it: a column of hashes, or a value they lie inside. Neither CollectBlobs nor SweepStore takes a blob one of them names
// (B-18: the files of web tools went with the daily sweep). A table that keeps blobs belongs here;
// TestEveryColumnThatMayNameABlobIsSorted fails until a new one is here or is said not to keep any.
var blobRefs = []struct{ column, query string }{
	{"file_versions.blob", `SELECT blob FROM file_versions`},
	{"attachments.blob", `SELECT blob FROM attachments`},
	{"web_tool_versions.files", `SELECT f->>'blob' FROM web_tool_versions CROSS JOIN LATERAL jsonb_array_elements(files) f`},
	// A file an agent proposed in a reviewed place, while it waits (T-124).
	{"proposals.blob", `SELECT blob FROM proposals`},
}

// keptBlobs is the query of the hashes the database names, as the column sha256.
func keptBlobs() string {
	queries := make([]string, len(blobRefs))
	for i, ref := range blobRefs {
		queries[i] = ref.query
	}
	return "SELECT kept.sha256 FROM (" + strings.Join(queries, " UNION ALL ") + ") AS kept (sha256) WHERE kept.sha256 IS NOT NULL"
}
