---
type: Decision
title: Pages are a source of a data block, decided for each reader on every showing
status: erledigt
id: ADR-47
tags: [data-pages, rights, mcp, fields]
created: '2026-12-31'
---
# ADR-47 — Pages are a source of a data block, decided for each reader on every showing

## Context

A team wiki that moves in keeps who does what in fields of its pages (owner, progress, next step, status, T-194) and
lists them on generated pages and through a tool for agents (T-196). UnderDoc already has data blocks (T-30, ADR-27): a
fenced block of the language `data` whose source is a CSV file or a spreadsheet, with a filter, columns and joined
sources, computed for the reader whenever the page shows. The pages of a place are another such source. What a reader
may not read must never show, not as a row, not as a count, not as a sum.

## Options

- **A block form of its own** (`pages` with keys of its own): a second parser, a second filter, a second set of words.
- **The source of the data block names a place** (a space, a folder or a page by its address, or `pages` for every
  space the reader reads): the same block, filter, columns, joined sources and ways out (page, MCP `read`, export as
  Markdown, download of the block) as a file.
- **A stored or cached result per block**, refreshed on changes: fast, but a cache per reader grows with rights times
  blocks, and one shared cache would have to be filtered by rights afterwards, where every count leaks.

## Decision

- **Form:** `source: underdoc:<id>` of a space, folder or page, or `source: pages`. The columns are the fields (`owner`,
  `progress`, `next_step`, `status`, `category`, `by`, `plus` as a count, `plus_names`) and `title` (a link to the
  page), `description`, `kind`, `folder`, `space`, `changed`. The filter is the one of every data block (`&` binds
  closer than `|`; `=`, `!=`, `~`, `Column`, `!Column`; case does not count). A new key `sort` orders the rows of any
  data block (`status=open, -plus, title`) before the limit of rows; the overviews of B-19 use the same order
  (`lists_sort`). A source that is a file stays a file. One the reader may not read, or that is not there, gives the
  same words as before, so a block never tells whether a place exists.
- **Rights:** one query of the database (`db.QueryPages`) decides every page with `object_may` for the reader of the
  request, before the limit and before any count. That holds for agents too: the connection carries whether the
  request is one of an agent, so a deny on Agents and what a person lets their agents do hold. Row level security keeps
  it within the tenant. The titles of folders and spaces show only where the reader reads them. The MCP tool
  `query_pages` is the same query through the same block, for the person or service account the agent acts for. A link
  (share) shows no list of pages, only a sentence: it would freeze the maker's rights for anyone with the link.
- **Limits:** a query looks at the first 2,000 pages by title that the reader reads, down to 20 levels below the place;
  more says so in a note that counts only what the reader reads. A page shows up to `dataRows` rows of a data block, MCP
  20 with an offset.
- **Cost and cache:** no cache. Each showing runs one query with one decision of rights per page below the place. At
  the limit of 2,000 pages it took about 1.8 s on a loaded test host (`TestQueryPagesMore`, 2026-12-31), far less for a
  folder of a few hundred. Should that grow too slow, the next step is the filter in the query, not a cache.
- **Read by agents:** the pages an agent gets listed count as read for its next write (T-38), as the rows of a file do.

## Consequences

"Who does what" is a page with a block such as `source: pages`, `columns: title, owner, progress, next_step`,
`filter: owner & status!=done`, `sort: owner, title`. A filter `status!=done` alone also passes pages without a status.
A page with many such blocks over every space costs one query each. Writing through the block is not part of it.
