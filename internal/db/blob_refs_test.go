// SPDX-License-Identifier: MIT

package db

import (
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"
)

// noBlobKept are the columns that look as if they could name a blob of the store and keep none there, with why.
var noBlobKept = map[string]string{
	"list_rows.data":           "the values of a list: texts, numbers, dates, choices and accounts; no field holds a file",
	"list_row_history.data":    "the earlier values of a list, as above",
	"list_rows.trashed":        "the values of fields in the trash of a list, as list_rows.data",
	"list_row_history.trashed": "as above, of the earlier versions",
	"blobs.sha256":             "the table of the store itself: the collection takes its rows",
	// Derived from a blob, and gone with it.
	"file_texts.blob": "the text of a blob, removed with its row in blobs",
	"text_jobs.blob":  "a text still to read, removed with its row in blobs",
	// The text a browser read of a file (M14): derived as well, and gone with its file or its blob.
	"file_browser_texts.blob": "the text of a file read in the browser, removed with its file or its row in blobs",
	// A hash that only remembers: nothing is read back from the store by it.
	"file_tables.found_blob": "the version a table was last found in",
	"share_files.sha256":     "the file of the working copy on disk",
	// Hashes of other things.
	"agent_reads.readers_hash": "a list of readers",
	"reader_sets.hash":         "a list of readers",
	"samba_accounts.nt_hash":   "a password",
	"uploads.link_hash":        "a one-time link",
	"time_access_log.hash":     "a chain of the log of time tracking",
	"audit_log.chain_hash":     "the chain of the class audit (T-134)",
	"audit_chain.last_hash":    "the head of the chain of the class audit",
	"audit_chain.anchor_hash":  "where the chain of the class audit begins after the retention",
	// JSON without files.
	"accounts.settings":        "settings of a person",
	"connectors.settings":      "settings of a connection",
	"gate_approvals.fields":    "what an approval at the gate is for",
	"objects.fields":           "fields of a page, which name files by address",
	"proposals.payload":        "a change an agent proposed: text, metadata and fields; the bytes of a proposed file are in proposals.blob",
	"proposals.was":            "what a proposal changes as it stood: text, metadata, numbers of versions",
	"removed.blocks":           "the text of blocks taken out",
	"removed.hints":            "who wrote blocks taken out and when",
	"saved_searches.query":     "the query of a saved search: words, a strategy and filters, never a hit (T-207)",
	"time_absences.doc":        "a record of time tracking",
	"time_access_log.doc":      "a record of time tracking",
	"time_entries.doc":         "a record of time tracking",
	"time_records.doc":         "a record of time tracking",
	"time_revisions.doc":       "a record of time tracking",
	"web_tools.source":         "the record a team wiki brought, for its export",
	"web_tool_versions.source": "the record a team wiki brought, for its export",
}

// TestEveryColumnThatMayNameABlobIsSorted (B-18): each column of the schema whose name speaks of a blob or a hash, and
// each column of JSON, is either one blobRefs reads, so the cleaning of the store keeps what it names, or one said here to
// keep none. A new table with such a column fails until someone has decided.
func TestEveryColumnThatMayNameABlobIsSorted(t *testing.T) {
	db, ctx := setup(t)
	rows, err := db.pool.Query(ctx, `SELECT c.table_name || '.' || c.column_name FROM information_schema.columns c
		JOIN information_schema.tables t USING (table_schema, table_name)
		WHERE c.table_schema = current_schema() AND t.table_type = 'BASE TABLE'
			AND (c.column_name ~ 'blob|sha|hash|digest' OR c.data_type IN ('json', 'jsonb'))
		ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	columns, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	sorted := map[string]bool{}
	for _, ref := range blobRefs {
		sorted[ref.column] = true
		if _, ok := noBlobKept[ref.column]; ok {
			t.Errorf("%s is read for blobs and said to keep none", ref.column)
		}
	}
	for column := range noBlobKept {
		sorted[column] = true
	}
	for _, column := range columns {
		if !sorted[column] {
			t.Errorf("%s may name blobs of the store: add it to blobRefs (blob_refs.go), or to noBlobKept with the reason", column)
		}
	}
	for column := range sorted {
		if !slices.Contains(columns, column) {
			t.Errorf("%s is sorted and is no column of the schema", column)
		}
	}
}
