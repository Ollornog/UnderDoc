---
type: Decision
title: 'Places for AI: who writes a collection, folder or page'
status: erledigt
id: ADR-45
tags: [ai, rights, agents, review]
created: '2026-12-31'
---
# ADR-45 — Places for AI: who writes a collection, folder or page

## Context

ADR-33 lets people and agents write the same pages; changes of agents stay visible until a person checks them, and a
reviewed place (T-35) makes agents propose instead of write. ADR-36 gives the group Agents a ceiling: a deny on Agents
(*No agents* is a deny on read) holds for every agent, and nothing below lifts it. What a team cannot say yet is *who
writes here*: a policy that only people write, or a corner the agents keep (generated reference, imported notes) that
people read and check but do not edit by hand, so it stays what the agents can keep current.

The maintainer decided on 2026-12-31 (T-187): every collection, folder and page has a **writing mode**, inherited
downwards:

- **people only:** agents read at most;
- **together:** as today, every change of an agent with the hint of AI;
- **agents only:** people read, mark changes checked and take them back, but write nothing themselves.

Whoever has manage on the place sets it. An agent acts for its person (ADR-36): a deny on the person would shut out
their agent too, so the mode cannot be an entry of the person. It is decided after the rights, by the kind of sign-in of
the request (`Remote-Auth`, `account.User.Agent()`).

## Options

- **Entries only:** *people only* as denies on Agents. It reuses the ceiling, but a ceiling cannot be lifted below, so a
  corner of agents inside a space of people would be impossible, and *agents only* has no entry at all (it would be a
  deny on every person, which shuts out their agents).
- **A second switch beside *No agents* and reviewed**, checked by the doors that write: every door has to remember it,
  and the rights dialog would show three switches that say almost the same.
- **A mode in the one check:** a column of the object, read by `object_decide` after the rights and the ceilings, for
  the kind of request it is asked for. Every door that checks a right holds it at once; the few checks that mean "may
  this person review" ask for the rights without the mode.

## Decision

The last option.

**Data.** `objects.writing` (migration 148): `''` (inherit, the default), `people`, `together` or `agents`. It can be
set on a collection, a space, a folder and a page, not in private notes or the folders of users (nobody but their owner
works there, and their agents act for them). Lists, files and boards of notes take it from their place.

**Inheritance: the nearest set mode wins.** The check walks up from the object to the top and takes the first mode it
finds; with none, it is *together*. It follows the parent whether or not the object breaks the inheritance of rights
(the mode is no right), and the files a space names (`space_files`) take the mode of the space, as they take reviewed.
So a space of people can hold a folder of agents and the other way round.

**Who sets it.** A person in the browser (`Remote-Auth: session`) who manages the place, never an agent, a key or an
app password (`PUT /api/objects/<id>/writing`). Setting a mode that differs from the one it would inherit also needs
manage where that mode is set (F1, decided by the maintainer on 2026-12-31): the owner of a page manages it, so without
this an owner could evade a rule of the area by setting another mode on their own page. Setting it back to inherit, or
to the inherited value, needs manage on the place only. The same holds for a **move**: a page or folder that carries a
mode of its own, or has one below it, goes into a place whose mode differs only by the hand of who manages where that
mode is set (`ErrWritingAbove`, `403`); else the owner set *together* where nothing is set and moved the page into a
place of people only. A **copy** carries no mode and takes the one of where it lands. A mode set below *before* one is
set above stays, since the nearest wins; who sets the mode above sees it in the dialog of the place below. An import
sets a mode only under the same rule, else it warns. Switching is logged (`writing mode`).

**What it decides.** After the entries, the owner, the archive, the rules page and the ceilings of Agents decided an
action *allowed*:

| Mode | Agents (`agent` true) | People (`agent` false) |
|---|---|---|
| people only | read only: comment, create, write and delete are refused (`people only`) | as the rights say |
| together | as the rights say | as the rights say |
| agents only | as the rights say | comment, share and manage as the rights say; create, write and delete are refused (`agents only`) |

- Read is never touched, so readers, the search, the horizon and `object_readers` stay as they are.
- A refusal by the mode is a decision like any other, with `via` `people only` or `agents only` and the place it holds
  from as its object, so the access check names it.
- `object_tree_denied` (deleting and moving whole trees) carries the mode down the same way.
- The rules page and what lies below it count as *people only* for agents anyway (B-5); *agents only* does not hold
  there for people, else nobody could write the rules.
- In private notes the mode does not hold.

**Comments** (F2, decided by the maintainer on 2026-12-31) stay with people in a place of agents only: a remark is part
of checking. In a place of people only an agent does not comment.

**Review stays with people in every mode.** Checking and taking back a change of an agent, the diff of a change,
accepting and dropping a proposal, the versions, resolving the comments of others, the inbox, checking a file's version
or notes and restoring an older version of a file (how a person takes back an agent's upload: it brings back bytes the
file had and adds none) run as **review**: the door sets a mark on its context (`db.reviewing`), the connection carries
it as `underdoc.agent = 'review'`, and `object_decide` does not apply *agents only* to a person's request that reviews
(`request_review()`). They need the same right as before (write, as the rights say). Accepting a proposal runs as review
from its start, so the replay through the normal doors and every `object_may` inside them hold the rights and not the
mode. The mark is set by those doors only, never by a request, and an agent's request stays `on` whatever the context
says, so it never lifts *people only*. In a place of agents, people see what the agents changed and decide on it, but
they cannot write past them. The answers tell the browser with `canReview` beside `canEdit`.

**The checks that compare rights** ask for the rights without the mode: a link lends only what its maker holds
(`object_rights`, `right_allowed`), and nobody gives what they do not hold (T-34: `object_tree_denied` with the mode
off). The mode is applied once, to the request that acts, not to the maker of a link or the manager who grants.

**The ceiling of Agents stays as it is.** *No agents* (a deny on read for Agents), and every other deny on Agents, are
entries: they hold below whatever the mode says, and T-185 builds on them. The rights dialog shows the two as one
choice, **Who writes here**: *No agents*, *People only*, *Together*, *Agents only*, or *As above* (with where it holds
from). *No agents* sets the deny on read for Agents; each other choice takes it back here and sets the mode, in one
request. *No agents* below a place of agents only also sets *people only* here, else nobody could write it; who may not
set that mode there (F1) gets the refusal and nothing changes.

**Reviewed places.** Reviewed stays its own switch: it says *how* a change of an agent to human documentation lands
(as a proposal), the mode says *who* may write at all. Together they make:

- people only: an agent is refused before it could propose; reviewed changes nothing;
- together: as T-35;
- agents only: an agent's change to human documentation waits as a proposal, a person accepts or drops it (that is
  checking), and writes nothing else. The agent side and structure pages change at once, as in every reviewed place.

**Switching with open hints and proposals.** The switch applies nothing: open hints of AI changes and waiting proposals
stay, and people check, take back, accept and drop them in every mode. A switch to people only does not take back what
agents wrote; it only stops them from writing more.

**Every door.** The doors check rights through `mayDo`, `object_may`, `object_actions` and `object_tree_denied`, so the
editor, the API, MCP, moves, the trash and restoring, files and uploads (also through a share link or MCP's one-time
link), Samba, lists, the import in the browser and copies hold the mode. Samba gives a person read only in a place of
agents and a service account read only in a place of people, and the ACLs are drawn anew when a mode changes. The
command line (`underdoc import`, jobs) runs without a request and is no person: the mode does not hold for it.

**The guard of the database.** As for reviewed places (migration 086), constraint triggers refuse at commit what an
agent's connection changes in a place of people only (SQLSTATE `UD148`), so a door that forgets the check refuses as well.
Switching the mode takes the lock of the mode alone, the guard takes it shared at the commit, so an agent's write decided
before a switch to people only does not land after it: the switch does not wait for open writes, the guard decides them
again when they commit. No guard holds a person's write in a place of agents only: people review there, and the one
check refuses their writes at every door. A tree moving or going to the trash is decided as a whole: what lies below in
a place of people only does not go with an agent's move.

**Export and backup** carry the mode (`writing:` in `.underdoc.yaml` and in the front matter of a page; the top of an
exported subtree the mode it holds from above), and an import sets it once its contents are in, under F1. A wiki has
no mode: its export warns.

## Consequences

- The mode is one column and one place in the check; every door holds it without code of its own, and a test holds
  `object_tree_denied` to the same answer as `object_decide` for random modes.
- A person in a place of agents keeps manage: they can always switch it back. Agents never set it.
- A deny on Agents for write together with *agents only* leaves nobody to write; the dialog warns of it.
- What a person's agent may do stays bounded by what the person may do (ADR-36): *agents only* never lets an agent do
  what its person may not.
