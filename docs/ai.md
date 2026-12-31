# AI

<p><b>English</b> · <a href="../i18n/docs/ai.de.md">Deutsch</a></p>

The module **AI** answers a question from the documents a person may read, with the pages it took the answer from
([ADR-39](../backlog/ADR-39-ai-models-through-one-gateway.md), T-112, T-113, migration 106). It is off by default
([docs/modules.md](modules.md)), and on it does nothing until an administrator sets a model up: without that, nothing
leaves the server.

## The model

One model per tenant, in the administration of the profile under **AI** (`/admin/ai`), set by an administrator signed in
in the browser, never by an agent, a key or a job. Any endpoint that speaks the chat API of OpenAI works: a hosted one,
Mistral, or one running in the own network (Ollama, vLLM, LocalAI).

| | |
|---|---|
| Address | the base of the API, `https://…/v1`; UnderDoc posts to `<address>/chat/completions` and nowhere else; no user, query or fragment |
| Model | the name the endpoint knows it by |
| Key | optional; sealed in the vault as the secret `ai:key` ([docs/secrets.md](secrets.md)), sent as `Authorization: Bearer`, never shown again, not in the page, the API or the log; needs `UNDERDOC_SECRET_KEY` |
| Timeout | 5 to 120 seconds, 60 by default |
| Answer length | 100 to 4000 tokens, 800 by default |
| Per person | 1 to 1000 uses an hour, 30 by default |
| Per workspace | 1 to 100000 uses a day, 1000 by default |

**The way out is the allowlist of the operator.** The model is reached only through the same client as the sources
(`UNDERDOC_SOURCE_TARGETS`, [docs/connectors.md](connectors.md#allowed-targets)): an address outside it is refused when
it is set up and at every connection; a model in the own network needs its network in the list, and a port other than
443 or 80 its port (`192.0.2.7:11434` for an Ollama). UnderDoc follows no
redirect and reads at most 1 MiB of an answer. **Remove the model** deletes the model with its key.

## Asking

```text
GET  /api/ai           {"ready": true}; for administrators also "setup" (without the key, only whether one is set)
POST /api/ai/answer    {"question": "…"}  →  {"answer": "…", "sources": [{"n": 1, "id": "…", "anchor": "…", "title": "…", "cited": true}]}
                       a file or an attachment as a source also has "page" (of its text), an attachment "attachment" and "name"
```

A person signed in, or their agent, asks; a visitor of a share link does not. A question has at most 1000 characters.

**The model reads as the agent of the person.** UnderDoc searches the question with the rights of the person
(the search of [docs/search.md](search.md), archive and trash left out), then reads the hits again from the database
in one query, each with `object_decide(…, 'read', agent => true)`: what the person may not read, what their agents may
not read (*No agents*, [docs/rights.md](rights.md)), what lies in the trash and what belongs to another tenant never
reaches the model, even when the index of the search is behind. The text is the stored text of the page, from the block
the hit points to; at most six pages, 6000 characters each and 24000 in all. A proposal of an agent waiting in a
reviewed folder is not part of the page and never sent.

**Files and attachments are sources too** (T-139, [ADR-44](../backlog/ADR-44-agents-ask-the-ai-and-files-as-sources.md)).
The search keeps one hit per object, so the text of an attachment would hide behind its page; the question is searched
once more over the texts of files alone, and the hits of both are taken turn about. A hit in a file of the view Files
gives the text of its **current version**, which every reader of it reads, never an older one (the horizon of T-67); a
hit in an attachment of a page gives the text of that attachment, by the rights of its page and the horizon of the reader
on it (one only versions from before they came showed is not theirs, [rights.md](rights.md#known-limits)), found by the
page and the name the search shows, never a file a block of the page merely shows (`/api/files/<id>/content`): such a file is a
source only through a hit of its own, with its own rights. The text is the best one of the content, what it says itself
before what was recognised in pixels (OCR), from the page of the text the hit points to on, in whole pages. The same
check holds as for a page, in the same one query: a file or an attachment the person or their agents may not read, one in
the trash and one of another tenant never reaches the model, not as text, name, source or count, so a hidden attachment
changes neither the answer nor the entry of the log. An attachment with the same content as a file the person may not
read gives the text the server read of those bytes, but never the name or the address of that file, nor a text a browser
gave that file: that one is the file's own (review round 8, M14, [files.md](files.md#text-for-the-search)). Text in a
file is content like the text of a page, and untrusted: the server's comes from bytes anyone may have uploaded, a
browser's from whoever may change the file (review N7). Whatever it tells the model, the model is given nothing else, and a source it names that it was
not given is taken out. Pages, boards of notes, files and attachments for now.

**The summary and notes of a file are sources too** (T-163, [files.md](files.md#notes-and-a-summary)): whoever reads the
file reads them, and the model is given them by the same check. A hit in the summary or in the notes gives that field,
a hit in the text the text; the source is titled `<file> › Summary` or `<file> › Notes` and opens the file, whose window
shows them. So a file without a text of its own, such as a picture, can answer through them.

**Passwords never reach the model.** Before anything is cut to length, every reference to a password of the page
(`::secret{…}`) is taken out, and every password typed as text that the rule of [docs/secrets.md](secrets.md) finds is
replaced by `[password removed]`, inside code blocks too, as are keys in JSON or YAML, `--password` options, passwords in
addresses and bearer tokens. The question is cleaned the same way.

**The sources are the passages sent.** The model is told to cite by number; UnderDoc keeps only the numbers of passages
it sent, removes any other from the answer and lists the sources itself, `cited` for those the answer names. A source of
an attachment is titled `<page> › <name>` and opens its page, at the block that shows it where the hit names one; a source
of a file opens the file, at the page of a PDF the hit points to. The answer is
plain text, never HTML. Where nothing the person may read matches, the answer is always the same, `"notice": "Nothing
you may read answers this."` with no sources and no number, whether nothing was found or only what is hidden; no model is
asked then.

| Answer | When |
|---|---|
| 404 | the module is off, or nobody is signed in |
| 409 | no model is set up |
| 400 | an empty or too long question |
| 429 | the hour of the person or the day of the workspace is used up |
| 502 | the model failed, said in one sentence (*did not answer in time*, *answered with an error (503)*, *not allowed*) |

## For agents over MCP

An agent asks through the tool `ask_ai` of the MCP server ([docs/mcp.md](mcp.md#tools), T-138,
[ADR-44](../backlog/ADR-44-agents-ask-the-ai-and-files-as-sources.md)), offered only while the module is on. It is the
same way as `POST /api/ai/answer`: the search of the person, read again as their agent, the same cleaning, limits and
log, so *No agents*, the limits a person sets for their own agents (`PUT /api/me/agents`) and every deny hold; a person
who takes reading from their agents leaves them nothing to ask about. Its use is the person's, logged as an agent's.

- The answer stands inside the border of the MCP answers (B-7, [docs/mcp.md](mcp.md#who-reads-what-an-agent-writes)):
  it is made from what people wrote, so a line in it that looks like UnderDoc's is escaped.
- Below it, one line per source: its number, title, address (`underdoc:<id>#<block>`, an attachment as `read_file_page`
  reads it, `underdoc:<page>#a3#page=2`) and `· cited` where the answer names it.
- Every source sent counts as read for the next write of the agent, cited or not (T-38): a write to where more may read
  after asking about what fewer may read names its readers and is marked for a person to check.
- Without a model it refuses (*No AI model is set up in this workspace*), a question too long or a used-up hour as well;
  nothing readable is the same text as nothing found: `Nothing you may read answers this.`

## In the search

With the module on and a model set up, the results page of the search has a button above its hits, **Ask the AI about
“…”**: nothing is asked before it is pressed, since every use counts against the hour. The answer shows as text, with a
hint to check it, and its sources below it (pages, files and attachments), each opening its page or file where the hit pointed, marked *cited* where the answer
names it. A search without hits has **Ask the AI for other searches** instead, and each suggestion that finds something
is a button that searches it. The script of the module (`internal/web/modassets/ai/script.js`) is in the page only
while the module is on and not hidden for the person ([docs/modules.md](modules.md#the-script-of-a-module)).
Administrators reach the setup of the model at Administration › AI.

## Suggestions for a search without hits

```text
POST /api/ai/suggest   {"q": "…"}  →  {"suggestions": ["…", "…"]}
```

For a search that found nothing, the model suggests up to three other searches (T-64): other words, synonyms, a fixed
spelling. **Only the search goes out**, cleaned of passwords like a question and at most 200 characters, never a word of
a page: the model knows nothing of what is there. UnderDoc then searches each suggestion with the rights of the person
and gives back only those that find something, without a count, so a suggestion never tells of a page the person may
not read. The answers, the limits and the log are those of a question (purpose `suggest`).

## The log

Every use is an entry of the class `ai` ([docs/rights.md](rights.md)), written **before** anything is sent: if it
cannot be written, nothing is sent. The entry `ai` names the purpose, the model, how many passages and characters;
`ai result` the tokens used, or the failure. Never the question, a word of a page, a title or an ID. An agent's use is the
person's, marked as an agent's. The limits count these entries, under a lock per tenant, so several instances asking at
once never pass them. Administrators keep the class 30 to 3650 days, 365 by default (`"ai"` in `PUT /api/log/settings`).
Setting the model up, changing and removing it is logged in the class `audit`, the key only as *key set*.

## Not yet

Other kinds of objects as sources (lists, tables of data pages).
