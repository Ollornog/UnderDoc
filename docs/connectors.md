# Sources of outside systems

UnderDoc reaches outside systems, such as a CRM, a ticket system or a mailbox, as **sources** (module **Sources**,
[T-31](../backlog/T-31-connectors-to-outside-systems-through-an-extension.md), [ADR-34](../backlog/ADR-34-underdoc-as-an-mcp-server-for-its-documents-and-ot.md)).
Searching and reading go one way for every source, with one check of rights; a kind of connector may bring actions that
change something in its system, and the columns `<system>:<field>` of data pages read its fields ([data-pages.md](data-pages.md)). Agents use the same through MCP ([mcp.md](mcp.md)).

The module is off by default; whoever runs the instance allows it (`UNDERDOC_MODULES=…,sources`) and the administrators
of a tenant switch it on ([modules.md](modules.md)). Switched off, it leaves no route and no tool, and the sources set up
stay as they were. Sources need the vault (`UNDERDOC_SECRET_KEY`), which seals their credentials.

## Kinds and sources

A **kind** knows one sort of system. UnderDoc brings two:

| Kind | What | Credential |
|---|---|---|
| `records` | Records written into its setting as a JSON list; no outside system. For trying sources out, for a short list from elsewhere, and for tests. | none |
| `remote` | A service of your own that speaks the protocol below over HTTPS: the way to plug in a private connector without a build of UnderDoc. | none, shared or per person |

A **source** is a system an administrator sets up, of one kind, under a **name** that is the scheme of its addresses:
the source `crm` has records such as `crm:4711`. The name has 2 to 31 lower case letters, digits and `-`, starts with a
letter, and is none of `underdoc`, `http`, `https`, `mailto`, `file`, `data`, `javascript`, `blob`, `ftp`, `tel`, `urn`,
`about`, `folder`.

| Field | Meaning |
|---|---|
| `kind` | The kind |
| `title` | A title people see |
| `settings` | The settings of the kind, by name; only those it names (a credential is never a setting) |
| `timeout_s` | How long one call may take, 1 to 60 seconds, 10 by default |
| `credential` | `none`, `shared` (one for everyone, given by an administrator) or `person` (each gives their own) |
| `everyone`, `persons`, `groups` | Who may use it: everyone of the tenant, accounts by their ID, groups by their name (of the gate or local) |
| `no_agents` | Keeps agents out: the source is for people in the browser only |

## Rights

- **Who may use a source** is set at the source. Someone else learns nothing of it: it is missing from every list, and
  naming it answers like a source that does not exist.
- **Each record shows only to whom the outside system names it for.** A kind filters by the person as far as its system
  can, and tells the audience of each record (logins and groups); UnderDoc checks that audience again before anything
  leaves, in a search, a read and a field of a data page. A record that is not there and one the person may not see
  answer the same.
- **With a credential per person**, each call carries the person's own, so the outside system shows what it shows them.
  Until they give theirs, the source waits for it and says so.
- **Agents** use the sources a person may use, unless a source keeps them out; their calls are marked as an agent's.

## Credentials

A credential goes in and never comes out (ADR-7): it is sealed by the vault under `connector:<name>` (shared) or
`connector:<name>:<hash of the account>` (per person), every answer says only whether one is set, and it stands in no
log. Only a person in the browser gives one, never an agent, a key or an app password. Removing a source removes all its
credentials.

## Every call is logged

Each search, read, field and action is an entry of the log (action `source`) as the person's: `search crm: 3 hits`,
`read crm:4711`, `field crm.status: 12 keys`, `act desk.note`, or `… failed (did not answer within 10s)`. What a failing
connector said itself stays inside: an answer and the log name only a timeout, the status the outside system answered,
or that the source is not set up right.

## In the browser

Only while the module is on (T-61):

- **Profile › Administration › Sources:** administrators set up a source (name, kind, title, the settings of the kind,
  timeout, the way of its credential, who may use it, agents kept out), change and remove it, and give or remove the
  credential for everyone. A source says only whether that credential is set.
- **Profile › Account:** the sources the person may use, each **Ready** or **Waiting for your credential**, and a field for
  their own credential where a source takes one per person. The field is emptied once sent; the value never comes back.
- **Search:** the results page lists the hits of the sources below those of UnderDoc, under *Outside systems*, with a
  line for a source that did not answer; **Open** shows the text of a record in place.

## API

```text
GET    /api/sources                              the sources the viewer may use (ready or waiting for their credential);
                                                 administrators also get every setup and the kinds
PUT    /api/sources/<name>                       administrators: set up or change a source
DELETE /api/sources/<name>                       administrators: remove it with every credential
PUT    /api/sources/<name>/secret                administrators: {"value": "…"} the shared credential; DELETE removes it
PUT    /api/sources/<name>/my-secret             {"value": "…"} the viewer's own credential; DELETE removes it
GET    /api/sources/search?q=…[&source=crm]      at most 20 hits per source and the sources that did not answer
GET    /api/sources/read?uri=crm:4711            one record: title and text
POST   /api/sources/<name>/actions/<action>      {"input": {…}} runs an action of the source
```

## The protocol of `remote`

The setting `url` names the service, such as `https://crm-bridge.example.com/underdoc`. UnderDoc posts JSON to three
paths below it, with `Authorization: Bearer <credential>` where the source has one, follows no redirect and reads at most
4 MiB of an answer. `person` is who asks: their login, the names of their groups, and whether an agent asks.

```text
POST <url>/search  {"query": "pump", "limit": 20, "person": {"login": "anna", "groups": ["Sales"], "agent": false}}
               ->  {"hits": [{"ref": "4711", "title": "…", "excerpt": "…", "logins": [], "groups": ["Sales"]}]}
POST <url>/read    {"ref": "4711", "person": {…}}
               ->  {"ref": "4711", "title": "…", "text": "…", "logins": [], "groups": []}   or 404
POST <url>/field   {"field": "status", "keys": ["4711", "4712"], "person": {…}}
               ->  {"values": [{"value": "open", "logins": [], "groups": []}, {"value": ""}]}
```

`logins` and `groups` are the audience of a record; empty, it is for everyone who may use the source. Any answer but 200
(and 404 for a read) is told by its status alone.

## A kind of your own

A kind is a Go package that registers itself with `connector.Register` from its `init`: an ID, its settings, the ways of
the credential it takes, and `New`, which makes a source from its settings. It implements `Search` and `Read`, and
`Field` for data pages and `Actions` for tools that act, where it has them. A build of your own imports the package next
to `internal/connector/builtin` in `cmd/underdoc`; nothing else changes. Only the sources a tenant set up are made, per
call; a kind nobody uses does nothing.
