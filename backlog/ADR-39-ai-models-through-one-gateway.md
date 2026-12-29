---
type: Decision
title: AI models through one gateway, reading only what the person may read
status: erledigt
id: ADR-39
tags: [ai, security, rights]
created: '2026-12-29'
---
# ADR-39 — AI models through one gateway, reading only what the person may read

## Context

M-13 wants questions over the documents of a tenant, answered by a language model with their sources, an AI drawer and
search by similar meaning. It settled on 2026-11-16 an OpenAI-compatible interface, proven against a test model. A model
is a service outside UnderDoc: whatever UnderDoc sends it has left the server. So before the first call, this decision
fixes what may leave, to where, for whom, what is kept of it, and what it may cost.

The parts that already exist and that this builds on:

- the allowlist of targets of the operator (T-99, `UNDERDOC_SOURCE_TARGETS`): the one way UnderDoc reaches outside
  systems, checked at every connection, after name resolution and redirects;
- the vault (ADR-7, ADR-23), which seals credentials per tenant and rotates with `underdoc rekey`;
- the one check of rights (ADR-36) with the built-in group Agents as a ceiling, "no agents" on spaces and the limits a
  person sets for their own agents;
- the log in classes (T-44): versions, audit, access;
- the rule that finds passwords typed as text (ADR-7, `internal/plain`);
- the modules (ADR-25, ADR-38).

## Options

- **Each feature calls its model itself** (answer, drawer, OCR, similar meaning): quick, but each would check rights,
  passwords, limits and the log in its own way.
- **A model only through the gate or a proxy of the operator:** keeps UnderDoc simple, but the rights of a page are
  UnderDoc's, so only UnderDoc can decide what a model may read.
- **One gateway in UnderDoc:** every call to a model goes through one package that takes only text already checked and
  cleaned, logs before it sends, and keeps to the limits. Features build their prompt from what the gateway hands them.

## Decision

The third option.

**A module, off by default.** AI is the module `ai` (ADR-25). Whoever runs the instance allows it in `UNDERDOC_MODULES`;
the administrators of a tenant switch it on. Off, nothing of it shows and no route answers but 404; on without a model
set up, only the page where administrators set one up and the state `ready: false` answer, a question is refused (409),
and no request leaves the server: no button, no job. The module registers in the list of modules like every built-in
one (ADR-25, ADR-38), behind the same guard, with no switch of its own.

**The model (per tenant).** An administrator of the tenant, as a person in the browser (never an agent, a key or an app
password), sets up one model at Profile › Administration › AI:

| Setting | Meaning |
|---|---|
| Address | The base of an OpenAI-compatible API, `https://…/v1` (or `http://` inside your network), without user, query or fragment |
| Model | The name of the model, as the API knows it |
| Key | Optional. Sealed by the vault as `ai:key` of the tenant, never shown again, only "set" or "not set"; rotated with `underdoc rekey` |
| Timeout | 5 to 120 seconds a call, 60 by default |
| Answer length | At most this many tokens per answer, 100 to 4000, 800 by default |
| Per person | Uses per person and hour, 1 to 1000, 30 by default |
| Per workspace | Uses of the whole tenant per day, 1 to 100000, 1000 by default |

A self-hosted model (an Ollama, a vLLM) is the same interface at an address of your network.

**The way out is the allowlist of T-99, no second way.** The gateway reaches its model only through
`connector.HTTPClient()`, so the model's host has to be in `UNDERDOC_SOURCE_TARGETS` (a private address by its network
or address). It follows no redirect: a 3xx answer is a failure, so a prompt is never sent on to a second target. No proxy
of the environment. A model whose address the list does not reach is refused when it is set up. UnderDoc posts only to
`<address>/chat/completions` and reads at most 1 MiB of an answer.

**What reaches the model.** Only text the asking person may read at the moment of the question, and only what their
agents may read too: **the model reads as an agent of the person.** UnderDoc decides each piece with the one check of
ADR-36 as for an agent of that person (`object_decide(…, agent => true)`), so the Agents ceiling, a space with "no
agents" and the limits a person set for their own agents keep text from the model as they keep it from an agent. The
check is one query over the set of pieces (B-14), and the text comes from the stored blocks, never from an index or an
excerpt, which may lag behind a change of rights.

- Pages and boards of notes only, in v1; the text of files, records of outside sources (T-31) and secrets of pages never.
- Nothing from the trash (checked again with the rights), nothing from an archived space (left out by the search).
- Never a proposal of an agent waiting for review (T-35), only the text a person has taken.
- No names of accounts, no IDs beyond a number per passage.

**Passwords never reach a model.** Before anything is sent, each block, the question and every title are cleaned whole,
before they are cut to size:

- every `::secret{…}` reference is removed (it holds no value, but no ID leaves either);
- every value the rule of ADR-7 finds is replaced by `[password removed]`, **also inside code**, which the editor leaves
  alone so as not to ask without need: sending, a false alarm costs a word, a miss costs a password.

**Answers and their sources.** The server, not the model, names the sources:

- The passages sent are numbered; the model is told to answer only from them and to cite their numbers.
- The answer lists the passages sent, each with its page and the place in it, marked whether the model cited it. A
  number the model makes up is dropped.
- With nothing readable to send, no model is asked: "Nothing you may read answers this." It is the same answer whether
  nothing matched or only what the person may not read, and it carries no count.
- The answer is shown as text: no HTML, no link and no image of the model is drawn, so an answer cannot load anything
  from outside or act in the page.

**Every use is logged, never the text.** Each call is an entry of a log class of its own, `ai` (T-44, kept 30 to 3650
days, 365 by default), as the person's, an agent's
marked as an agent's: the purpose (`answer`, `suggest`, …), the model, the number of passages and how many characters
left, and then its outcome (tokens in and out as the model counts them, or `failed: timeout`, `failed: status 503`,
`failed: unreadable answer`). No question, no prompt, no answer, no title and no ID of an object stands in the log or in
the log of the process, so nothing of a private page is logged either. **The entry is written before the call:** if it
cannot be written, nothing is sent.

**Costs and sizes.** Limits hold before a call:

- A question has at most 1000 characters; at most 6 passages of at most 6000 characters each and 24,000 in all go out;
  the answer has the length set.
- The uses per person and hour and per tenant and day are counted from the log, in the transaction that writes the
  entry, under a lock per tenant, so instances behind one address share the count and a start does not reset it. Over
  the limit, the answer says so and nothing is sent.

**When the model fails.** A timeout, an answer other than 200, or one that is not the JSON of the interface ends the
call with one sentence ("The AI did not answer in time", "The AI answered with an error (503)"), never with what the
model said. The search below still shows its hits; nothing retries on its own.

**Tenants.** The model, its key and its limits belong to one tenant (a table with row-level security, like the sources,
and the vault bound to the tenant). A tenant reads only its own documents and uses only its own model. A hoster allows
or forbids the module per tenant (ADR-25).

**Agents and MCP.** An agent may ask through the same routes; it is an agent asking for its person, so it reads only what
the check lets agents read, and its use is logged as an agent's. ~~The MCP server gets no AI tool: an MCP client brings its
own model (ADR-34), and the MCP server needs no model on the server.~~ Replaced on 2026-12-29 by
[ADR-44](ADR-44-agents-ask-the-ai-and-files-as-sources.md): the tool `ask_ai` asks through the same way as the web (T-138). Setting up the model and its key is for
administrators in the browser only.

**Public shares offer no AI.** The routes need a signed-in account; a visitor of a share link has none, and the frozen
pages of a share have no button.

**The test model.** The tests run a small server of their own that speaks the interface and records every request it
gets, so a test can hold that a hidden title, a hidden text or a password never reached it. No test calls a real API;
the test instance has no model until the maintainer names one.

## Consequences

- Every later feature of M-13 (the drawer, search by similar meaning, AI OCR of ADR-24) takes its text from the gateway
  and adds a purpose; none calls a model itself.
- A person's own model (ADR-24: "a user may also bring a model of their own") and a default model of the hoster are
  later steps; v1 has one model per tenant.
- The answer of a model is not stored: what a person wants to keep, they write into a page themselves.
- The model is an agent of its person: a space set to "no agents" keeps its text from the model too, even when a person
  asks who reads it.
- **Built on 2026-12-29** (T-112, T-113 server side, [docs/ai.md](../docs/ai.md), migration 106): package `internal/ai`
  (the gateway, `Clean`, `Answer`, the test model `internal/ai/aitest`), the table `ai_settings` with row-level security,
  the log class `ai` (`log_class`, `log_settings.ai_days`), `db.ReserveAI` with an advisory lock per tenant,
  `db.AIPages` reading the hits again in one query as an agent of the person, `GET /api/ai`, `POST /api/ai/answer` and
  the page `/admin/ai`. Tests hold that a page denied to the person, a space with no agents, the trash and a page of
  another tenant reach the model neither as text nor as title nor as source nor in a count, also from an index that
  finds them all, for a person, a member of a group and an agent; that no password reaches it, inside code neither; and
  that of eight questions at once only the limit goes out. A proposal of an agent in a reviewed folder (T-35) never reaches the model, for a person nor
  their agent (`TestAProposalIsNeverASource`).
- **In the search, 2026-12-29** (T-113): a button above the hits asks, the answer is drawn as text with its sources;
  the script is the built-in module script of `ai` (ADR-38), in the page only while the module is on.
- **Suggestions, 2026-12-29** (T-64): the purpose `suggest` sends the search alone; the server searches each suggestion
  with the rights of the person and keeps those that find something, without a count.
