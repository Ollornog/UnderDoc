---
type: Decision
title: A page names other pages by reference fields
status: erledigt
id: ADR-48
tags: [fields, data-pages, rights, import]
created: '2026-12-31'
---
# ADR-48 — A page names other pages by reference fields

## Context

A team wiki that moves in names, on the page of a case, its customer by the key of the customer's page, and shows on
each customer page the cases that name it, plus one list of all cases (T-195). A region is a folder of customers: a
case of `north/alpha-pool` shows on the page of `north` too. The wiki computes these lists when it shows a page; the
import leaves such sections out. Nothing of it is about customers in particular: other wikis name a site, a contract, a
supplier the same way. What a reader may not read must never show, not as a row, a count, a title or a missing page.

## Options

- **A reference field in the fields of the page** (`refs` in `objects.fields`, a list of key, page and name), found by
  a GIN index on `fields -> 'refs'`: no new table, set and kept with the other fields, carried by every export.
- **A table of its own** (like `page_links`): easier to index, but a second place that must follow every write, move,
  trash and import of the fields.
- **Only data blocks** (`filter: customer=underdoc:<self>`) the import writes into every customer page: no new field,
  but a block per customer that the export must leave out, no check of a customer without a page, and the customer by
  its ID in a filter.

## Decision

- **Model:** `refs` in the fields: `key` (lower case letters, digits, `_`; no column a query of pages has of its own),
  `to` (the page by its ID, or none), `name` (as the page wrote it). At most 50. A list not named keeps the stored one,
  as the search terms. Who sets them names anew only pages they read; what was there stays for whoever changes another
  field. No name is ever taken from a title: a reader of the case who may not read the customer would read it there.
- **The page named** shows one automatic section per key, *Pages that name this as customer*: the pages whose refs
  name it, decided with `object_may` for the reader before the limit (200 per key), as the page query (ADR-47).
- **Order:** by the place in the tree, the last first, not by `changed`: a wiki files its cases by year and number, so
  the last place is the newest case, and a change of an old case does not move it up. The column `place` of a query of
  pages gives the same order to a data block (`sort: -place`).
- **All cases** are a data block of pages with the field as its filter; a column of a reference field shows the title
  of the page it names where the reader reads it, else the name the case wrote. A field no page holds yet is an empty
  column, so a block does not change its words with what the reader may read.
- **The check** `REF` names a reference that finds no page at all (a name alone, or a page gone even from the trash).
  A page the reader may not read is no finding: else the missing finding would tell that it exists.
- **The import** takes the keys from the manifest (`refs`: key, field, folder, prefix, pages, list), not from code: which
  key names what is the wiki's. It resolves each value to the page below the folder as the wiki does, names in the
  warnings what finds nothing, counts only the pages that match `pages` (a large case by its overview, not the pages below
  it), and adds the table of all to the page `list` names, which the export leaves out while it is unchanged.

## Consequences

The customer pages of a wiki that moves in list their cases at once, each reader what they may read, and the overview of
the cases lists them all. A reference changed in UnderDoc is not written back into the key of the front matter yet; the
front matter goes out as it came. Pages that name a person (an owner by code or link) are not part of this decision.
