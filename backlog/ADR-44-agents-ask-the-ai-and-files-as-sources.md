---
type: Decision
title: Agents ask the AI over MCP, and files are sources of an answer
status: erledigt
id: ADR-44
tags: [ai, mcp, security, rights]
created: '2026-12-29'
---
# ADR-44 — Agents ask the AI over MCP, and files are sources of an answer

## Context

ADR-39 gave the MCP server no AI tool: an MCP client brings its own model. With T-113 built, agents still could not
reach the answer of the workspace's model, which reads the whole search of the person at once and keeps to the limits
of the tenant; an agent had to search, read and summarise itself, page by page, in its own context. T-138 asks for a
tool that answers as the agent of its person, with the same reading control and sources as the search.

## Decision

**One way to an answer.** The tool `ask_ai` of the MCP server and `POST /api/ai/answer` call the same function
(`aiAnswer` in `internal/web/ai.go`): the search of the person, the database reading the hits again as an agent of the
person (`object_decide(…, agent => true)`), the gateway of ADR-39 with its cleaning, its limits and its log. There is no
second path that could forget a check. Over MCP the person is always an agent (ADR-34, ADR-36), so the search, the
check of each hit and the log see an agent: *No agents*, the limits a person sets for their own agents and every deny
hold, and the use is logged as an agent's.

**The answer is content.** What the model answers is made from what people wrote, so a page could make the model say a
line that looks like UnderDoc's (`readers: only you`) or try to close the border. The answer stands inside the border of
B-7, drawn at random for each answer, with such lines escaped; the sources below it are UnderDoc's own lines, made from
the passages sent, never from what the model names.

**What the AI was given counts as read.** Every passage that went to the model reached the agent through the answer,
cited or not. So each source counts as a read of the agent for its next write (T-38): a write to where more may read
after asking about what fewer may read names its readers and is marked for a person to check, as after a `read`.

**Files and attachments are sources** (T-139). A hit in the text of a file of the view Files or of an attachment of a
page is a passage of its own: the search keeps one hit per object, so the question is searched a second time over the
texts of files alone and the hits are taken turn about, which costs one more query to the index and keeps to what the
search of the person finds (modules off, archive, filters). The database reads them again in one query beside the pages
(`db.AIFiles`), as the agent of the person: a file by its own rights and only its current version, which every reader
reads (T-67); an attachment by the rights of its page, found by the page and its name, never a file a block merely shows.
The text is the best text of the content (ADR-24), from the page the hit points to on, in whole pages, so the cleaning of
passwords sees each page whole before the gateway cuts. Chosen over sending every attachment of every page found (that
would pass by the search's own filters and its ranking) and over a new field in the index for the ID of an attachment
(the name the index shows is enough, and two attachments of one name are both sent). An attachment kept after the block
that showed it is gone stays a source, as it stays in the attachments of its page for every reader. The text is
untrusted: it hangs on the bytes, so whoever uploads the same bytes elsewhere may set it (review N7, fixed apart); that
can only steer the model, never widen what it is given, since every passage is read for the asking person.

**The tool is there only with the module.** `ask_ai` is offered only while the module AI is on for the tenant; without
a model it refuses and sends nothing, as the web does.

## Consequences

- An agent's question costs the person's hour and the tenant's day, like the person's own.
- The MCP client's own model still reads what the agent reads; `ask_ai` is a shortcut over the search, not a new right.
- **Files and attachments, 2026-12-29** (T-139, [docs/ai.md](../docs/ai.md#asking)): `db.AIFiles`, the second search in
  `aiPassages`, sources with `attachment`, `name` and `page`; tests `TestAnAnswerFromAnAttachmentLinksIt`,
  `TestAHiddenAttachmentNeverShows`, `TestAnAttachmentWithTheContentOfALockedFile`, `TestPromptInjectionInAnAttachment`,
  `TestAnAnswerFromAnAttachmentThroughTheSearchService`, `TestAPlantedTextOfAnAttachmentLeaksNothing`.
- **Summary and notes of files, 2026-12-31** (T-163): `db.AIFiles` reads them in the same query and check as the text; a
  hit in one of the two fields (no anchor, headed *Summary* or *Notes*) gives that field as the passage, titled
  `<file> › Notes`; tests `TestAnAnswerFromTheNotesOfAFile`, `TestHiddenNotesNeverShow`.
- **Built on 2026-12-29** (T-138, [docs/ai.md](../docs/ai.md#for-agents-over-mcp), [docs/mcp.md](../docs/mcp.md#tools)):
  `internal/web/mcp_ai.go`, tests `TestAskAIIsAToolOfTheModuleOnly`, `TestAnAgentAsksTheAIOnlyOverWhatItMayRead`,
  `TestAnAIAnswerCountsAsReadForTheNextWrite`, `TestAnAIAnswerOverMCPStaysInsideTheBorder`.
