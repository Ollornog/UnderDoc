# Rights

<p><b>English</b> · <a href="../i18n/docs/rights.de.md">Deutsch</a></p>

Who sees and changes what, for documents and files alike ([ADR-29](../backlog/ADR-29-roles-on-groups-and-persons.md),
[ADR-36](../backlog/ADR-36-nested-groups-and-rights-per-action-with-allow-and.md)). It replaces the one level for all
others of ADR-20; the owner, the private collections and the rules for comments stay. Since ADR-36 a right is a single
action, set to inherit, allow or deny, and local groups nest.

## Actions

| Action | Allows |
|---|---|
| **read** | see and open, read comments, embed what it reads |
| **comment** | add comments and replies, on the whole page or on one block |
| **create** | make children: pages, folders, files, uploads, copies into it |
| **write** | change the content, title and tags, reorder, see the versions |
| **delete** | move to the trash and restore |
| **share** | make and revoke share links |
| **manage** | change the rights of the object, break and restore the inheritance |

On an object each action is set per person, group or the whole tenant to **inherit** (no entry, the default: take it
from above), **allow** or **deny**. **Moving** to another place needs delete where the object is and create where it
goes, and delete on everything below it as a deletion would; it is refused where it would give the mover there a right
to share or manage it that they do not hold here (they would own what is above it). Reordering within the parent needs
write.

### Presets

The roles of ADR-29 stay, as presets of actions. The rights dialog shows the presets first and the single actions on
request; entries that are no preset show as **custom**.

| Preset | Actions |
|---|---|
| **Read** | read |
| **Comment** | read, comment |
| **Edit** | read, comment, create, write, delete |
| **Members** | read, comment, create, write, share, manage: everything but delete (T-34) |
| **Manage** | all seven |
| **Owner** | all seven, and transferring the ownership and archiving a space; nobody takes it away |

**Members** manages who may do what (members and rights) and edits, but deletes nothing and archives nothing; **Manage**
keeps delete. The team wiki's *moderator* is Members ([T-28](../backlog/T-28-import-and-export-of-a-git-markdown-wiki-with-a-ro.md)).

**Nobody gives what they do not hold** (T-34): whoever manages an object only opens up the actions they hold there
themselves, that is allows one or takes back a deny of one, also for the whole tenant and through the level of the
workspace (`/access`). Narrowing is always allowed: taking an allow back, denying. So a holder of Members gives Read,
Comment and Members, takes any role back, but gives no Edit or Manage (`403`). An entry holds below the object too,
wherever the inheritance is not broken, so the actions it opens up must be held on each of those as well: a manager with
a deny of delete on a page inside gives nobody delete on the folder around it (B-6). The entries are read under a lock
of the object, in the transaction that changes them, so a deny set at the same moment is seen. **Restoring the inheritance** may open up
anything from above, so only whoever holds all seven actions there does it; breaking it copies what holds and is open to
every manager. A **link** to comment or edit lends only the actions its maker still holds on the object asked for, as
long as the maker may still share it there (B-6). Administrators manage rights whatever they hold.

**The owner** is one person per object, whoever made it. Entries go to

- **a person:** an account of the tenant;
- **a group:** a **local group**, or a **group taken over** from the gate (its roles in `Remote-Groups`):
  each name a sign-in brings is a group, and its members are the accounts whose last sign-in named it. A group taken over
  can only be read here (below);
- **the tenant:** every account of the tenant;
- **Agents:** the built-in group of agents, only ever denied (below).

## Which entry wins

1. For each action UnderDoc looks for the **nearest object** that has an entry, allow or deny, for the account, for one
   of its groups or for the tenant. It starts at the object itself and walks up while the object inherits.
2. On that object **deny beats allow.**
3. If no object up to the top has an entry, the action is **denied**.
4. **Breaking the inheritance** stays: nothing comes from above it.

Limits of a deny:

- **The owner** keeps every action on their own object; a deny for a group they belong to does not lock them out. The
  owner of something above holds every action there as an allow on that level, which a deny on the same level beats
  like any other, so it reaches the objects below only while nothing nearer decides.
- **Administrators** manage rights whatever a deny says, and read content only where the entries let them (below).
- **Private stays private**: nothing is allowed or denied there.
- **A share link** to comment or edit that an account opened counts as an allow of its preset on the link's object.

A grant to a group holds for the groups inside it by default (**with subgroups**, a box in the rights dialog); without
it, only for the persons and groups taken over that are directly in the group.

## Groups

- A **local group** contains persons, other local groups and groups taken over from the sign-in. A group taken over
  (a role of the gate) can be inside a local group, but contains nothing itself (ADR-35). Membership is passed down:
  whoever is in a group inside G is also in G. A group can never be inside itself, also not through others: the
  database refuses it under a lock, so two changes at once cannot close a cycle.
- A local group has **group admins**. They manage the group and every group inside it: members, groups inside it,
  admins, name, and making a new group inside it. Administrators of the tenant manage all groups.
- The interface says "group" for both kinds and marks where each comes from.

### Archived groups

A local group is **archived, never deleted** (B-3). It keeps its members, the groups inside it, its admins and every
entry granted to it, and **Restore** brings all of it back. Nothing in UnderDoc deletes a group for good.

- **Who:** administrators of the tenant and delegated administrators (B-5, T-33). Group admins never
  archive or restore a group, not even one inside theirs: through nesting (put a group inside, take oneself out as its
  admin, archive, restore, take oneself in again) any rule for them could be walked around. Agents never do.
- **When:** only while every group inside it is archived already (or taken out); otherwise `409`. A group comes back
  only while no group it is inside is archived.
- **What holds while it is archived:**
  - its **allow** entries hold for nobody, and nothing passes up through it: its members do not count as members of the
    groups it is inside;
  - its **deny** entries keep holding for whoever is in it, also through the groups it is inside. Archiving never gives
    anyone more: if a deny went with the group, the next entry above could allow what it denied. An allow that holds
    for nobody only lets the decision go on up, which never allows more than the allow did;
  - restricted passwords ([secrets.md](secrets.md)) are not revealed through it; its admins manage nothing through it;
  - it gets no new entry, member, admin or group inside, is put inside no group, becomes no new reader of a password,
  and is offered nowhere for a grant. Its entries can still be taken back, and a reader of a password it already is stays
  while the list is written anew (B-4).

## Archived spaces

A space is **archived** instead of left in the way or deleted (T-34). Only the space itself, a collection at the top of the
documents or of Files, is: a space has one owner who answers for it; what lies inside one is moved to a space of its own
first. The folder of the workspace and the folders of users among Files, and private notes, are never archived.

- **Who:** its **owner** or an **administrator**, in a **browser session** (`Remote-Auth: session`), never an agent, a
  service account, a key or an app password, as deleting for good. Neither Manage nor Members archives, nor do group
  admins. Restoring is for the same people. The workspace offers it in the overview of the space (`archive` in
  `/api/state`).
- **Kept:** everything inside it, its entries and its links, **without a limit**: the archive is not the trash, and nothing
  goes by itself. What already lay in the trash of the space waits while it is archived, since nothing of it can be
  restored then: its 30 days pause, and restoring the space gives them back (B-6).
- **Hidden:** the tree (`/api/state`, `/api/files`), the search and the tree of MCP leave archived spaces out, unless
  asked for (`archive=1`, the button *Show the archive* below the collections and below the roots of Files, the filter
  *Also in the archive* of the results page, `archived` of the MCP tools `context` and `search`), or unless the search
  names the space as its collection. An address still opens what lies inside, for whoever may read it.
- **Read only for everyone**, the owner and administrators included, until it is restored: the one check refuses
  comment, create, write, delete and share inside it (`archived` as the deciding entry of the access check). So every door
  holds it at once: the web, the API, MCP and its upload links (also one made before), Samba (read only for everyone),
  uploads in the browser (also one started before), share links (a link lends nothing and opens nothing while its maker
  may not share, which nobody may in the archive; restoring brings them back unless they expired), copying in, moving in
  or out, restoring from the trash into it, renaming it. A write that checked its rights before the space was archived
  does not land in it either: every write of content and of the tree (blocks, also written by an agent, taken back or
  checked; versions of files, attachments, new objects, a move where it lies and where it goes, a deletion, a new name)
  holds the space in its transaction after it locked what it changes, and archiving locks the space for update first, so it
  waits for such a write or the write finds the archive (`holdSpace`, B-6, B-7). The write holds the space `FOR KEY SHARE`
  and a new place in a parent takes `FOR NO KEY UPDATE`, so a write in a page directly in a space and a move into that
  space do not deadlock (B-7); a finishing upload locks its folder `FOR NO KEY UPDATE`, so it does not deadlock with an
  upload starting into the same folder over the storage counter (B-7), and an upload ending as an attachment locks its
  page before it counts, as every writer of the page does (B-25); an upload ending as a new file and an accepted
  attachment or new file lock their folder or page before they count too, as a file over Samba does, while a new version
  counts before it locks its file, as every writer of versions does (B-32). A file over Samba locks its folder
  `FOR NO KEY UPDATE` too, before it counts: an upload or an accepted file below it, which holds the space for key share
  after it counted, and a proposal of an agent, whose row refers to the folder, get through, while an upload of the same
  name, a rename or a move of the folder still waits for it (B-39). Read stays as
  the entries say, and so does **manage**: who may
  read the archive can still be set, opening up only read and manage (above). Copying out needs read here and create
  there. The owner and administrators still transfer it.
- **In the database** the columns `objects.archived` and `archived_by` (migration 037) mark a space; a check keeps them on
  a collection at the top that is not private. The log names archiving and restoring (`archive`).
- **An import** brings an archived space archived: an export marks it (`archived: true` in its `.underdoc.yaml`), and
  `underdoc import --archived` archives what it makes ([export.md](export.md)). Groups that arrive archived are made by
  `db.ImportGroup`, which only runs without a request, as the command line does ([T-28](../backlog/T-28-import-and-export-of-a-git-markdown-wiki-with-a-ro.md)).

```text
PUT /api/objects/<id>/archive    {"archived": true}   archives a space; false restores it: owner or administrator, session
GET /api/state?archive=1         the archived spaces of the documents too, after the others, each "archived": true
GET /api/files?archive=1         the archived collections of Files too
GET /api/search?…&archive=1      the archived spaces too
```

## Spaces

A **space** is a collection at the top, of the documents or of Files. Only **administrators** and the holders of the
role of the app to create spaces in the gate (`UNDERDOC_SPACES_ROLE`, `underdoc-spaces` unless configured,
[sign-in.md](sign-in.md#the-gate)) make one (ADR-35, B-3), also by copying a collection to the top or moving one up
there; anyone else gets `403`, and the workspace offers it nowhere (`canSpaces` in `/api/state`). No agent makes one,
also not with a key, an app password or OAuth of a holder of the role (B-5). Inside a space, the rights decide as everywhere. The command line (`underdoc import`) makes
collections at the top as whoever runs the instance.

## The group Agents

- **Who is in it:** every request whose sign-in is not an interactive session. The way comes from the gate's
  `Remote-Auth` (`session`, `oauth`, `apikey`, `app-password`), and a missing or unknown value counts as an agent (fail closed). The value comes only from the result
  the gate's Go client checked ([sign-in.md](sign-in.md#the-gate)), never raw from a header. In the code it is
  `account.User.AuthKind`, and `account.User.Agent()` decides.
- **Service accounts** are always in it (B-3, [below](#service-accounts)).
- **A deny on Agents is a ceiling** after the evaluation above: an action denied for Agents on the object or anywhere
  above it is refused, for the owner too, and breaking the inheritance below it does not lift it.
- **Agents never** manage rights or groups, share (links), delete for good (empty the trash) or read passwords
  (ADR-7). Read, create, write, comment and moving to the trash stay as their person may.
- **Agents never publish** (B-5): they move or copy nothing, a page, a folder or a block, to where someone may read it
  who may not read it where it is now (`403`); a person does that. A copy keeps of its original only the role it grants
  the whole tenant, none of its entries for persons or groups, its denies or a break of its inheritance, so every copy is
  compared with its own original, inside the transaction that makes it: if any account may read a copy but not its
  original, nothing of the copy is kept (B-6, B-7). Where no copy has an entry of its own, only the readers of where the
  copies go (and whoever took a link above it) count, each against those originals that could shut out a reader of the
  one above them: the top, and one with an entry, a break of the inheritance or a mark of private of its own, or below a
  deny; an agent copies at most 100 objects at once (B-8; 20 pages at 2000 accounts: 1.8 s instead of 24 s, since B-14
  0.4 s). A live link that shows its object (read, comment or edit, not upload)
  on the target or above it counts as readers without limit, and a link of any of these modes on what an agent moves that
  is dead where it lies, because its maker may not share it there, counts where its maker may share the target (B-6, B-7). They make no space and move no space to the trash,
  and the **rules page** ([mcp.md](mcp.md#the-rules-page)) they only read, whatever its entries say (deciding entry
  `rules page`).
- **What they write** where more people read than read what they read is marked for a person to check, and every write
  names the readers of its target ([mcp.md](mcp.md#who-reads-what-an-agent-writes), T-38). Agents offer no page as a
  template and make no page from a template fewer may read than the new page's readers.
- **No agents** on a space is a deny on read for Agents there, set like any entry (kind `agents`). The rights dialog
  offers it as one of the choices of [who writes here](#who-writes-here).
- **Every person limits their own agents** (`PUT /api/me/agents`), for example to read only; only the person in a
  session changes it, never an agent.

### Service accounts

A service account (`Remote-Kind: service`) comes in only with a lasting ID an administrator allowed
(`UNDERDOC_SERVICE_ACCOUNTS`, [sign-in.md](sign-in.md#the-gate)); any other is refused (B-3). Then:

- it is **always an agent**, whatever a request or a caller says: the one check (`object_decide`) takes every service
  account for an agent, so its ceilings hold in the web, the API, the search, the export and on the share;
- it **never belongs to everyone signed in**: an allow for the tenant never holds for it, and neither does an allow for a
  group taken over from the gate, since a role such as the one that lets people use UnderDoc means everyone too. It sees
  the folder source empty;
- it gets what is **granted to it**, and to a **local group** it is put in directly (not through a group taken over
  inside one), and to the local groups that group is inside, as for anyone (B-4);
- a **deny** for the tenant or for a group taken over still holds for it;
- it **administers nothing and makes no space**, whatever roles the gate gives it (B-4): the sign-in does not read the
  roles of the app for it, and the checks of the administration and of spaces refuse it as well.

## Who writes here

A collection, space, folder or page says who writes it (T-187, [ADR-45](../backlog/ADR-45-places-for-ai-who-writes-a-collection-folder-or-page.md),
migration 148). The rights dialog shows one choice, **Who writes here**:

| Choice | What it does |
|---|---|
| As above | Nothing set here: the mode of the nearest place above holds. |
| No agents | The deny on read for Agents ([above](#the-group-agents)). Below a place of agents only it sets people only as well, so someone still writes. |
| People only | People write as their rights allow. Agents read at most. |
| Together | People and agents write as their rights allow, as without a mode. |
| Agents only | Agents write as their persons may. People read, comment, check and take back, but write nothing. |

- **It is decided after the rights** and by the way of signing in (`account.User.Agent()`), in the one check
  (`object_decide`), never as a deny on a person. It only takes away: what the rights do not allow, no mode gives.
  The deciding entry is `people only` or `agents only`, and the place that sets it names where it comes from.
- **The actions it touches** are comment (people only), create, write and delete (move to the trash). Read, share and
  manage stay as the rights say. In people only an agent does not comment either. In agents only a person still
  comments.
- **The nearest mode wins**, on the way up from the object, independent of breaking the inheritance of roles. A root of
  the view Files takes the mode of the space that names it as its files, where it sets none itself. Private notes have
  no mode.
- **Every door holds it**, because every door asks the one check: the editor, the API and MCP, pages and folders, moving
  (both ends), copying in, the trash and restoring (where it lands), uploads, attachments, file notes, lists, page
  secrets, the share over Samba (a person's ACL reads a place of agents only, a service account is an agent) and the
  import in the browser. A tree going to the trash or moving is decided as a whole: what lies below in a place closed
  to the mover does not go with it. A guard in the database (`UD148`) refuses an agent's write to a place of people only
  past any door, and it decides again at the commit, so a switch that lands while an agent's write is open turns that
  write away.
- **Review stays with people.** Checking and taking back an agent's change, accepting and dropping proposals, seeing
  versions and the inbox, checking a file's version or notes and restoring an older version run as review, which a place
  of agents only does not refuse. They need the same rights as before: who may write there without the mode. The page
  answers `canReview` for the buttons where `canEdit` is false.
- **The page of rules** ([mcp.md](mcp.md#the-rules-page)) stays with people in a place of agents only: an agent never
  writes the rules it follows.
- **Reviewed places** ([page-kinds.md](page-kinds.md#reviewed-folders)) are a separate setting. In people only an
  agent's change is refused, not kept as a proposal. In agents only it waits as a proposal where the place is also
  reviewed, and a person accepts it.

### Setting it

- Only **who manages** the object sets it, in the browser (`PUT /api/objects/<id>/writing`,
  `{"mode": "people" | "together" | "agents" | "none" | ""}`). Never an agent, a key or an app password, and not in
  private notes. Each switch is in the log (`writing mode`; No agents also as `grant`).
- A mode **other than the one from above** also needs manage where that one is set (`403`). The owner of a page manages
  it, but does not leave a rule of the space on their own (F1 of ADR-45). The same holds when a page or a folder that
  carries a mode of its own is **moved** into a place whose mode differs. A **copy** carries no mode: it takes the one of
  where it lands. A mode set below **before** a mode is set above stays, since the nearest wins. Who sets the mode
  above sees it in the dialog of the place below.
- **A switch applies nothing.** The open hints of agents' changes and the proposals waiting there stay, and people
  check, take back, accept or drop them in every mode. An upload begun before the switch and finished after it is
  decided at its end.

### Who sees the mode, and where it comes from

- The **head of a page** shows `People only` or `Agents only` with the place it holds from, for everyone who reads it
  (`/api/objects/<id>/reviewed`, field `writing`). Together shows nothing.
- The **rights dialog** shows the mode that holds, the place it comes from (by title, only where the viewer may see
  that place), and to who manages the object the choice. It warns when agents may not write or read a place of agents
  only, because then nobody writes it.
- The **access check** of an administrator ([below](#administrators)) names the deciding entry `people only` or
  `agents only` and the place that sets it, as for any deny. The log names who switched it.
- An **export** carries `writing:` on each place that sets a mode, and on the top of an exported subtree the mode it
  holds from above. An import sets it again where the importer may (else a warning says it takes the mode from above).
  A wiki has no mode: its export warns.

## Inheritance

An object holds what is decided on it and on everything above it, up to the top or to an object that **breaks the
inheritance**. Breaking copies onto the object, for each holder and action, the nearest entry from above, allow or
deny, so nobody gains anything; where entries above overlap (an allow for someone nearer, a deny for a group of theirs
farther up) deny on the one level now wins, so check the access check after breaking. Then take back what shall not
hold. Restoring the inheritance takes from above again and keeps the object's own entries. Denies on Agents are not
copied: they hold as a ceiling anyway.

- **A new collection at the top belongs to its owner alone** until they share it (2026-11-19; before, it granted edit to
  the whole tenant): no role for anyone else, not even the tenant. It is not private, so it is shared like any other. The
  dialog that makes it has two steps, the name and then **Share with** (Enter in the name makes it at once, shared with
  nobody): everyone in the workspace, groups and persons, each with a role, by default nobody; it grants through `PUT /api/objects/<id>/grants`, as the rights dialog does. The same holds for a new
  collection of Files and for a copy made at the top; a collection inside another inherits. Collections made before keep
  what they granted.
- A move keeps the object's own entries and its owner; what it inherits changes with its new place. **Moving to another
  place needs delete** on the object and everything below it and create on where it goes, and never makes the mover
  someone who may share or manage it (until ADR-36: manage on the object and edit on where it goes); within its parent, write reorders it. The
  workspace opens no gap for a move one may not make.
- **Private stays private:** My notes, the folder of each user in Files and everything below them belong to their user
  alone. Nothing can be granted there, and administrators see nothing of it. Only its owner moves an object into
  something private, and only when everything below it is theirs too; otherwise the move is refused with a message,
  and nothing new comes in anywhere below while that is checked. Its
  grants and links end with the move, and the log keeps each for the owner.
- **Deleting takes nothing one may not delete:** deleting or purging needs delete on the object and everything below it. A
  page below that breaks the inheritance and shuts the deleter out refuses the deletion with a message; its owner moves
  it out first.
- **Deleting for good** from the trash (B-3, ADR-35) is for its **owner** or an **administrator** only, in a **browser
  session** (`Remote-Auth: session`, never an agent, a key or an app password), with its **name typed in**, which the
  server checks exactly; emptying the trash needs `Trash` typed in and takes only what the person may delete for good.
  Whoever only deleted it waits for its owner, or for the trash to empty itself after 30 days. Once the gate signs
  approvals for actions of an app, with `UNDERDOC_APPROVALS=on` it needs one as well (T-33,
[accounts.md](accounts.md#deleting-for-good-with-an-approval), `db.SetApprover`): what goes is locked and checked
  first, then the approval is asked for, then it goes, nothing in between, so an approval is used up only by what goes.
  Emptying the trash asks for one approval bound to a cutoff, and takes only what was deleted at or before it (B-6).
  Nothing alive goes for good: something alive below something in the trash (left by a deletion at the same moment as
  making or moving something into it, before that was closed) keeps what lies above it there; deleting that for good
  answers 409 and names it, emptying the trash leaves it, and the trash emptying itself after 30 days takes the rest and
  warns of the objects alive there, per tenant, for whoever runs the instance: a log line of level `WARN` with the tenant,
  the objects and the way to repair them, once per tenant and set of objects, again only when the set changes or comes
  back after a repair, and once more after a restart (T-53). Such objects are repaired by an administrator
  of the tenant at `/admin/trash` (Profile, Storage and backup, *Alive in the trash*) or on the command line with
  `underdoc trash [--tenant <id>] repair [--dry-run]` (T-52): each goes into the trash with everything alive below it, as
  deleted by whoever deleted its place and at the moment of the repair, not of its place, so its owner has the full 30
  days to restore it; it shows in the trash of both and comes back where it lay once its place is back. The log keeps
  each (action `into the trash after its place`). There is no migration that does it by itself: it is one way for the
  command, the page and the tests, under the same locks as a deletion, and the person who repaired shows in the log.
- **Versions are for write:** the history of a page or a file holds what was taken out, so whoever only reads gets the
  current state, not the versions.
- **Embedding bypasses nothing:** an embedded page or block shows "not to be found" to whoever may not read it, a deny
  included; an
  embedded table of a spreadsheet the same, without the name of its file ([tables.md](tables.md#tables-in-pages)).
- **Passwords in the text** ([secrets.md](secrets.md), ADR-7) are revealed by whoever reads their page, or narrower by
  whom its managers name; a role lent by a share link reveals none.

## Known limits

What the rights do not do, on purpose or not yet (B-6, B-7, B-8):

- **Moves to another place go one after the other** in the spaces they touch (B-8, T-54, a lock of the database per
  space), so two moves cannot close a loop between them: a move takes the space of what moves and the space it goes
  into, in the order of their IDs, so two moves between the same spaces in opposite directions wait for each other
  instead of a deadlock; one whose object went into another space meanwhile, with something above it, takes that space
  and decides again. Moves in other spaces go on (see the measurement below). A move decides on the place its object lies in when its row is locked: one that finds it moved
  meanwhile by someone else decides again from there. It decides as well on the way up from where it goes as that is
  under the lock (B-12): create there, something private above it, and what an agent may publish follow a folder that
  moved meanwhile, and nothing goes into a place deleted meanwhile. A reordering that finds its object moved away
  answers 409 and changes nothing; it never turns into a move back. Neither does one sent from a view that is stale
  already (B-15): `POST /api/objects/<id>/move` takes `from`, where the caller saw the object (`""` for the top), and
  answers 409 with `"code": "moved_elsewhere"` when it lies elsewhere (the browser reads the code, not the words), to
  whoever may reorder it (anyone else is refused as for any move, so the answer
  tells a reader nothing about a place they may not read); the browser and MCP send it. **Without `from`** the request names only where it
  goes, and the object moves there wherever it lies, as before B-15, so API clients that do not send it keep working; a
  reordering from their stale view is a move back. Moving a whole space into private notes while someone writes in it can end in a
  deadlock, which the database breaks by refusing one of the two: the move then answers 409 *try again* and changed
  nothing. The tree stays locked `FOR UPDATE` so that nothing made below it at that moment lands in private notes.
- **A deletion and what comes in below it go one after the other** (a follow-up of B-12). A deletion takes the lock of
  moves of its space, so a move into the tree commits before it or finds its place deleted, and a move inside the tree no longer ends
  in a deadlock with it. It then locks everything alive below, from the top down, round by round, before it checks
  anything; making something holds its place `FOR SHARE`, so a page made below at that moment is waited for and goes
  into the trash with the rest, one made after finds its place deleted (404). A deletion that still meets a deadlock
  answers 409 *try again* and changed nothing. Pages made side by side in one place do not wait for each other; making
  something waits for a change of its place itself.
- **Deleting a large space** holds the lock of moves of that space while it runs; repairing the trash (T-52) holds the
  lock of the whole tenant. Measured (T-54) with a space of folders of 200 pages each, deleted while a page of another
  space moves between two folders again and again (`TestMovesElsewhereWhileASpaceIsDeleted`,
  `UNDERDOC_MEASURE_OBJECTS=<n>`, one PostgreSQL 16 on a desktop): with the lock of the tenant, every move waited as long
  as the deletion, 13 s at 10,000 objects and 12 s at 50,000; with the lock per space the longest move took
  48 ms at 10,000 (639 moves meanwhile) and 242 ms at 50,000 (246 moves). Before that, checking an action read the
  decision once per object of the tenant (`mayDo`, fixed with T-54): a move took 4.8 s in a tenant of 4,000 objects, the
  deletion of 10,000 objects 29 s. Whether the viewer may delete everything below is decided for the whole tree at
  once (T-68, `object_tree_denied`, migration 056), by the rules of `object_decide`; only an object where a link the
  viewer took could decide is still decided on its own. Measured with the same space and the statistics of the
  tables: the check took 0.4 s, 2.1 s and 11 s at 2,000, 10,000 and 50,000 objects one object at a time, and takes 5 ms,
  13 ms and 0.1 s now; the whole deletion takes 0.5 s at 10,000 objects and 2 s at 50,000. Whether an entry opens up
  an action the actor does not hold below the object (T-34) is decided the same way, per action for the whole tree
  (T-81): on a space of 5,000 pages without fresh statistics, all seven actions took 9.6 s object by object and take
  0.6 s now; a test holds it to the old answer on random trees. These plans need the statistics of the tables (T-80):
  the role of the pool may not analyze, so the measuring tests analyze as the owner (`db.Analyze`), as an import of at
  least 500 objects does after its commit; without them the deletion of 10,000 objects took 9.7 s, with them 0.65 s
  (`UNDERDOC_MEASURE_OBJECTS=10000`, 2026-12-29).
- **A link is a link:** "agents never publish" and the mark compare whether a live link shows an object, not which link.
  A copy under another link reaches the holders of that link too (B-8, a note of the review).
- **Who invited a person** manages them as a group admin only while the person belongs nowhere else, as long as they
  administer any group, not only the one they invited into (B-8); they give a new sign-in link only before the person's
  first sign-in and never reset their access ([accounts.md](accounts.md#group-admins)). Invitations made before migration
  042 have no inviter.

- **Changes of rights go one after the other** in a tenant (T-15): entries, breaking or restoring the inheritance and
  transferring the ownership wait for each other (a lock of the database, and within one instance before they take a
  connection), and each decides again under that lock whether its actor manages the object. So breaking the inheritance
  deep down copies a deny given above at the same moment instead of losing it. A transfer of ownership reads the owner
  again under the lock: of two transfers at once by the same owner, the second is refused, and the former owner who
  keeps edit is the one who owned the object when the transfer was made (B-10). They are made by hand and few; whoever
  changes rights while another change runs waits for it, 30 seconds at most, then the change is refused as busy
  (`503`, nothing of it made) instead of holding the request without end (B-10). Tenants do not wait for each other
  (T-126): the lock of the database names the tenant, and so does the turn within one instance, so a long change of
  rights in one tenant never holds back taking a link or unlocking an account in another. At most half the connections
  of the pool hold changes of rights of all tenants at once, since each reads through the pool while it holds its own.
- **The search may trail a new deny** for a moment: its counts come from the index until the queue is drained; the hits
  themselves are checked every time.
- **Members on Samba:** a holder of Members writes in the browser, but the share knows rights per folder only and shows
  them read only there.
- **An import** (`underdoc import --archived`, the command line only) archives without the check of the fixed roots the
  web makes; the check of the database (a collection at the top that is not private) still holds.
- **Group admins pass on through membership** what they do not hold themselves: putting someone into a group gives them
  what the group holds. The rule "nobody gives what they do not hold" covers entries, not memberships.
- **A copy keeps the tags**, so an agent can make a page tagged `rules`; since B-5 the tag makes no rules page.
- **"Agents never publish"** covers moving, copying, moving blocks and templates. An agent that reads something and
  writes it anew elsewhere is not stopped, but such a write is marked ([T-38](../backlog/T-38-attack-round-an-agent-makes-something-readable-to.md));
  what a person told it in the chat no mark can see, which is why every write names its readers.
- **Versions and the horizon per account** (T-40, T-67): each account sees the versions of a page or a file from the
  moment it began to read it without a break; its owner and whoever manages it see all of them, and the current text
  and the current version of a file are every reader's. Who read an object before keeps what they saw when more come:
  a new colleague signing in for the first time no longer hides the history from everyone who read it for years (T-40
  had one horizon per object, which every new reader moved for all). The moment is written once, at the change that
  made the account a reader, as a row `read_since (account, object, since)` at the level of that change, `since` NULL
  for the whole history; the row that holds for an object is the nearest one on it or above it, up to the first level
  that does not inherit, and no row is the whole history. Nothing is derived from the time stamps of the tables of
  rights. The changes that make readers, each settled for whoever begins to read through it: an entry that opens up
  reading or sharing (sharing for the holders of a link of its maker), the agents' ceiling taken away, the inheritance
  restored or broken, a move to another place, the ownership given to another, a link to comment or edit taken (not
  made: whoever reads through a link without an account reads no versions), a person or a group put into a group that
  reads it, a group back from the archive, a person or a group taken out of a group that denies it (M7), a sign-in that
  names a group newly or no longer, the first sign-in of a new account, an account unlocked, and a service account
  turned into a person. Since a link lends what its maker may read and share, a change of the maker's own account among
  these (a group joined or left, a sign-in, an unlock, a service account turned into a person) is settled for whoever
  took one of its links as well, below the objects of the links down to where the inheritance is broken, and gives them
  what the link gives a later reader (review by the team server, M8). Each such change compares who reads before and after it, set-based like `object_readers`
  (B-14): an account that begins to read gets the moment of the change; one that read before keeps its moment, also
  where a row written above for the change would hide it (a row is written on that level with what it held), and also
  through a move, where the moment travels with the object; rows are written only where the nearest row would say
  something else, so a move inside a space writes none. Losing and gaining reading again is a new beginning, so what
  was taken out before a widening never reaches the new readers. The person who widens is asked whether the old
  versions go along (*Give the old versions along to whoever reads it newly* in the rights dialog, `"history": true` on
  `PUT /api/objects/<id>/grants`, `/inherit`, `POST /api/objects/<id>/move`, and in the group dialog *Give the old
  versions along, where you manage them* on `PUT /api/groups/<id>/members/<account>` and `/groups/<group>`); the default
  is no. The wish counts only from the owner or a manager of the level that makes the reader, the one that sees all of it
  (`"history": true` in the rights of the object, T-51); from anyone else, an administrator who does not manage it
  included, it is ignored. A group back from the archive, a sign-in that names a group and an invitation give no history:
  nobody was asked. **Later readers through an entry for the whole tenant or a link** (a new account, an account
  unlocked, a service account turned into a person, a link taken) get the history as the tenant sets it (decided by the
  maintainer, 2026-12-14): a choice kept on the entry or the link by whoever gave it holds instead, where there is one.
  The choice is kept where it is made (`"history": true` or `false` on `PUT /api/objects/<id>/grants`
  and `POST /api/objects/<id>/links`; without it nothing is kept); only the owner or a manager of the object keeps yes,
  and on a link yes holds only while its maker still manages the object when the link is taken; a no holds always, as it
  only narrows (review by the team server, N21). The rights dialog shows the kept choice beside the entry for everyone
  that reads and beside each link, in three states (T-91, 2026-12-29): *as the tenant sets it*, with what the tenant
  sets in brackets; *old versions for later readers*, offered only to who sees all of the history; *no old versions*.
  `"history": null` takes a kept choice back, on the entry or on a link (`PUT /api/links/<id>/history`, from who
  manages the object or an administrator, as it may widen to what the tenant sets; a no from anyone who may change the
  link). A change of the choice goes into the log (`grant`, `link history`). Both are resolved when
  the account begins to read and written into `read_since`: changing the setting or the choice later gives nothing back
  to whoever reads already and takes nothing away. **The setting of the tenant is a deliberate exception:** an
  administrator decides there for objects they may not manage, against the rule that only who sees the whole history
  gives it along. It is set at `/admin/history` (linked from the page of the modules), off by default; every change goes
  into the log with who made it and what it was before (action `history for later readers`). A sign-in takes the lock of the rights only where it is free and settles all the same: it
  never waits for a change of rights and never fails as busy. **A sign-in beside a change of rights** (T-85,
  2026-12-29): where the lock is taken, the change and the sign-in do not see each other,
  and an entry given at that very moment to a group the sign-in names newly, or to the whole tenant at a first sign-in,
  made a reader that neither of them settled, who read the whole history. Such a sign-in now settles nothing (it would
  write `read_since` beside the change and wait at its key for its commit; review of T-85) and only
  marks its account *unsettled*, keeping what the account was before it (its groups of the sign-in, a service account,
  new; the first such sign-in's, until it is settled; a service account turned into a person keeps its groups). While it is marked, the account sees the versions of nothing from
  before now, and so does whoever took one of its links; owners and managers see all of them, as ever. A change of
  rights meanwhile settles such an account the same way (one function, `read_held`): where it read an object with no
  row, it is given the moment of the change, not the whole history; a row it had before its mark stays. The next sign-in
  that finds the lock free settles it (the door binds an unsettled account again at its next request instead of keeping
  it for minutes), and so does the hourly job of the trash for one that does not come back (each account in a
  transaction of its own: one that fails is told and tried again next time, the others are settled all the same): from the state kept to what
  holds then, against every change of rights committed meanwhile, with the moment of settling. Chosen over letting the
  sign-in wait for the lock (it would block a sign-in for as long as a large change of rights runs, and hold a
  connection the change needs) and over a short wait first (the same, only shorter): marking only ever narrows, for a
  moment, and nothing waits. The row of the account is read `FOR NO KEY UPDATE`, so two sign-ins of one account go one
  after the other but none waits for a change that wrote a row naming it. One wait is left and accepted, as it is rare:
  a sign-in that names a synced group a change of rights creates at that very moment waits at the name of the group
  until that change commits. A sign-in that changes nothing writes
  nothing; one that loses a deadlock to a deletion, a move or a change of rights is made again, up to three times
  (review by the team server, N19). A join or a leave, a link taken, an unlock and **Remove from my groups** (which
  settles leaving a group that denies, as a leave does) wait for a change of rights running at the same moment, also in
  another instance (found beside T-85). A move to another place and a restore from the trash take no lock of the rights,
  but hold the way up to where they go, which a change of entries there and a join that widens it hold as well, so they
  wait for those and settle against them. The text
  before an open change of an agent is a version too: older than the horizon of the account, its diff says so instead
  of showing it, and only the owner or a manager takes the change back. **The attachments of a page** hold to the
  horizon too (found beside T-139, migration 136): one that only versions from before the account began to read showed
  is history, for the owner and the managers, in every way to it (the list, opening and downloading it, its text, the
  search, `list_files` and `read_file_page`, the AI, the findings of the page, a copy). A reader sees an attachment where
  a version of a block showed it that was the text when they came or came after, today's text included, or where it was
  added since; one no version ever showed (an upload not yet put into the text) is in no history and every reader's;
  never through the name or the content of another one. The reason (decided 2026-12-30): the horizon hides the past,
  not what stands now. An attachment that hangs at the page today and is not deleted belongs to what stands now, as the
  current version does; hidden is only what lives in the history before the horizon alone, an attachment whose block was
  taken out of the text, also while it still hangs at the page. The search holds the attachments of what stands now
  (shown today or never shown) and checks each hit in one against the reader; a copy takes along what stands now, as
  no versions go with it, in which an attachment only old versions showed would be in no history and every reader's of
  the copy; a link to read a page sends an attachment only where its maker sees it. A block moved to another page takes
  copies of the attachments it shows along, under new IDs of that page, and its text names them (T-175): who reads the
  page it went to sees them from then on. The attachments stay with the first page as its history, where its old
  versions show them. A copy shares the bytes and counts against the quota of the tenant as an upload does; without
  room the move is refused. Typing the address of an
  attachment one does not see into the page is refused as not found (`UD067`, checked at every version written), which
  tells a writer only that an attachment of that number is there, as the numbers are given in order anyway; a
  version a backup brings back with its own time is not checked again. One rule for all of it, `attachment_seen`, from
  the one horizon, `version_horizon`. Which versions show which attachment is kept as they are written
  (`attachment_shows`, migration 139: per attachment and block that ever showed it, when the block went on without
  it), so the rule is a lookup and reads no history, and the list, opening an attachment and the names the search
  checks find the horizon once per page: a list of 300 attachments of a page of 6,000 versions took a later reader
  seconds before (M15 of review round 11a).
  **Managers** are not held by the horizon:
  whoever is given Manage later sees the whole history, as a new owner does (a known limit). Measured with 10,000
  accounts on a loaded desktop (`TestMeasureReadSince`, build tag `measure`): the tenant given reading on a space of 220
  objects 3.2 s (10,003 rows, one per new reader), a page moved from that space into one a quarter reads 0.28 s (2,501
  rows: the moments the quarter keeps) and back 0.74 s (7,502 new readers), a page moved between two folders of the
  space 0.46 s (2 rows), a person put into a group 0.18 s, the first sign-in of a new person in a group of the sign-in
  0.17 s (7 rows), a sign-in with the same groups 0.6 ms, the horizon of 20 pages for one reader 29 ms.
- **Restoring from the trash** brings an object back only where it lay (T-40). What was deleted on its own before its
  place went into the trash comes back to its owner narrow, into their private notes, with its entries and links ended,
  if all of it is theirs; what went with its place, something in the view Files, or something with another's below it
  waits for the place. A person restores into a place whose readers grew since; an **agent** does not: where its place,
  or one above it, widened after the deletion, the restore is refused (`403`).
- **Files** an agent downloads and uploads again (T-40): nothing is refused, since a changed byte or another format would
  get around it and a refusal would tell that the content exists. An upload by an agent (a key, OAuth, an app password,
  or a one-time upload link it asked for) that holds the content of a file the agent read within its window, to where
  more may read it than read that file, marks the version or the attachment *after reading what fewer may read*
  (*Checked* takes it off, in the versions of the file and in the attachments of the page), where the space marks
  agents' writes. What the agent read counts and nothing else: the version of a file that was the current one when it
  read the file, and the attachments of a page it read (review by the team server); never an older version it did not
  read (that would tell whether a hidden version holds a content), never another file of the tenant; a changed byte is a
  new file, as before. A read is kept once per account and object, at the last time: an agent that read a file, uploaded a new
  version of it and read it again counts the new version only, and an upload of the old content elsewhere goes unmarked
  (B-12). The mark is **a help against exact copies, not a lock**: it shows the copies an agent makes as they are, and
  whoever wants to get around it does, with one changed byte.
- **The mark of agents' writes** (T-38) follows agents through MCP only, not a key through the REST API, WebDAV or Samba,
  and it fails open: when the readers or the reads cannot be told, the write goes without it (B-7,
  [mcp.md](mcp.md#who-reads-what-an-agent-writes)).
- **A lock** holds at once for the rights (the one check refuses the account everything), but the door of another
  instance of UnderDoc keeps what it learned of an account for up to 5 minutes, and a Samba session opened before the
  lock stays open until the share learns of it (B-7, [accounts.md](accounts.md#the-lock-of-underdoc)).

## On the Samba share

In a library shared over Samba ([samba.md](samba.md), ADR-30) the actions of each account become ACLs per folder: read
where it may read, write where it may read, create, write and delete. Each account is decided on its own, so a deny on a
folder holds on the share as in the web. Samba knows rights per folder only (T-1): an allow on a single file holds in the
web only, and the rights dialog says so; a deny on a single file, or breaking its inheritance, is refused there (`409`),
since the share would show what the web hides. A folder can do both. A folder in which someone may read without reading
the folder above is a share of its own for them.

## Administrators

Administrators of the tenant ([sign-in.md](sign-in.md)) **manage rights, not content.** They read and change the entries
of every object that is not private, whatever a deny says, break and restore its inheritance and transfer its ownership,
and they make local groups and manage them. They read the content of an object only where the entries let them, like
everyone else. Their agents manage nothing.

**Delegated administrators** (`UNDERDOC_DELEGATE_ROLE`, T-33) manage the accounts of every group through the gate,
see the users and the members of every group, and archive and restore groups; nothing else of an administrator, and never
the account of an administrator ([accounts.md](accounts.md#two-levels-of-administration)). **Group admins** manage only
the accounts of persons who belong nowhere else or whom they invited, and lock nobody: their lock takes the person out of
their groups that are not archived (B-7, B-8, [accounts.md](accounts.md#group-admins)).

**Transferring the ownership** is for the owner and administrators, in a browser session only (T-34): never an agent, a
service account, a key or an app password.

**Locked accounts** (T-33): an account UnderDoc locked comes in through no way and may do nothing, the one check refuses
it every action (deciding entry `locked`), and its links lend nothing until it is unlocked
([accounts.md](accounts.md#the-lock-of-underdoc)).

**What someone left behind:** the gate or the identity provider ends the sign-in, or UnderDoc locks the account. An
administrator asks "what may they do" for that account in the tab Rights, which lists what it owns by title, and
transfers each in place to another account, which the form leaves unchosen until the
administrator chooses. Transferring shows the administrator nothing of the content, unless they
give it to themselves; the log keeps every transfer (`owner`).

## In the workspace

- **Rights and sharing** in the settings of a page and in the overview of a collection opens the rights dialog: the
  owner and the transfer of ownership, whether it takes the roles from above, the roles granted here (to everyone, a group
  or a person, changed or taken back in place), what it inherits, and its share links with a form for a new one. Whoever
  only reads sees the same, without the means to change it. The entries of each holder show as a preset; **Actions**
  opens the seven actions, each inherit, allow or deny, with the box **with subgroups** for a group. **No agents**
  denies read to Agents there.
- **The facts panel** of a page names its owner and who sees it with which role ("Visible to").
- **The tab Rights** in nav1: **Groups** (administrators make local groups, group admins make groups inside theirs; both
  take members, groups and admins in and out; groups from the sign-in are marked and read only; everyone else sees the
  groups they belong to and those they manage), **My agents** (what one's own agents may do), **Users** (administrators see every
  account with how it signs in and its groups, make a local account an administrator or take that back, and ask what an
  account may do, with what it owns transferred in place), **Share links** (administrators all of them, everyone else theirs and those on what they manage, each
  revoked in place), and the **Access check** ("what may someone do": where an account holds entries of its own, through
  a group or as everyone; "who sees something": the entries of an object, and for an account, also as an agent, each
  action with ✅ or ❌, the deciding entry and the object it is on).
- **The administration in the profile** shows Users and groups the same way (ADR-16).
- **Administrators** hold the role of the app in the gate ([sign-in.md](sign-in.md#the-gate)). **Taking back** works
  for the mark the command line gives in an emergency, by another administrator, never one's own; the database decides it
  under a lock, and an administrator without the role must still be marked when it happens. The web marks nobody. Whoever stops administering the tenant
  stops administering its organization in the time tracking where UnderDoc made them do so
  ([time-tracking.md](time-tracking.md)).

```text
GET  /api/rights/check?object=<id>&account=<id>[&agent=1]   each action of an account (or its agent) on an object, with
                                                   the deciding entry: via, object, kind, who, value
GET  /api/rights/held[?account=<id>]               where an account holds entries of its own that hold for it: an allow
                                                   through an archived group, and for a service account one for the
                                                   tenant or a role of the gate, is left out, its denies stay (B-4)
GET  /api/me/agents                                what one's own agents may do: {"actions": [...], "possible": [...]}
PUT  /api/me/agents                                {"actions": ["read"]}   in a session only
GET  /api/users                                    administrators: every account with its source and administration
PUT  /api/users/<id>/admin                         {"admin": false}   administrators, local accounts, not oneself
```

## The log

Access and changes are logged ([ADR-29](../backlog/ADR-29-roles-on-groups-and-persons.md), migration 024, table
`audit_log`): opening an object and changing it (each change of the API that went through, an upload, making something;
not copying a stretch of a block or asking what a new text would take away, which change nothing, review of T-201)
once per account, object and hour; roles, the inheritance, owners, groups, members, administrators and links each time,
with what was done; a link opened, used, a wrong password of a link and an upload through a link, with an empty actor for
someone without an account; grants taken back and links revoked by a move into something private, visible to its owner;
an action a deny refused (`refused`), with the deciding entry, once per account, object and hour; a change of what
someone lets their agents do (`agents`); and each time a password of
the text is made, revealed, copied, changed, restored, restricted, moved or deleted ([secrets.md](secrets.md)), never its
value. Nothing that lies in something private is logged. An entry keeps the plain IDs, so it outlives
what it names.

**Classes** ([T-44](../backlog/T-44-log-classes-retention-audit-role-and-self-disclosu.md), migration 058): every entry belongs to one class, which the database derives from its action (`log_class`):

| Class | What | Kept by default | Bounds |
|---|---|---|---|
| `versions` | who changed which object when (`change`), the trail beside the versions of the content | 365 days | 30 to 3650 |
| `audit` | everything else: rights, groups, accounts, invitations, locks, settings, share links, refusals, secrets, and every action of an agent on behalf of a person | 365 days | 30 to 3650 |
| `access` | who read which object (`open`) | 90 days | 7 to 365 |
| `ai` | every use of the model of the module AI (`ai`, `ai result`): purpose, model, sizes, tokens, never the text ([ai.md](ai.md#the-log)); also an agent's | 365 days | 30 to 3650 |
| `feeds` | what the server fetched for the tenant in a round of the module News (`feeds`): the host and how many fetches, never an address or what a feed held ([news.md](news.md), ADR-40) | 365 days | 30 to 3650 |

**Minimal by default:** reads of people are not logged. Administrators switch the class `access` on only with the
confirmation that the requirements are met: with a works council a works agreement (Germany: or a ruling of the
conciliation board); without one the information of the people, and in Austria, where human dignity is touched, the
consent of each person. Information alone never replaces co-determination
([log-and-co-determination.md](log-and-co-determination.md)). The administrator chooses the case
([T-136](../backlog/T-136-switching-on-access-logging-names-the-four-cases.md), `case`: `de-council`, `de-none`,
`at-council`, `at-none`), and the form names what is confirmed for it (`GET /api/log/settings` → `cases`); without a
known case nothing goes on (400). The log names who confirmed it, when and in which case. The confirmation stays while reads are on, and switching them off drops it. Reads logged before stay until their class deletes them. An agent's
action is an entry of the person it acts for, marked as an agent's (`via = 'agent'`, `"agent": true`), and always
`audit` (a use of AI stays `ai`); an agent's read is never an entry, only the state of what it read (`agent_reads`, T-38).

Administrators and auditors read the whole log in the tab Rights (and under Audit log in the administration of the
profile), everyone else what they did and what happened to what they manage. **Who read what (the class `access`) only
the auditor reads** ([T-186](../backlog/T-186-only-the-auditor-reads-the-access-log-admins-see.md), the maintainer's
decision of 2026-12-30), and only within a release by two (T-201, below): administrators, delegated administrators and
whoever manages an object read the other classes and none of the reads of others, by object, by person and on every
page; everyone reads their own reads. `GET /api/log[?object=<id>&actor=<id>&before=<entry>&limit=<n>&reason=<text>]`
answers the newest entries first, each with its `class`. **Reading the log of others is logged** (T-44): each reading
of an administrator or an auditor is an entry `log read` of the class `audit`, with its filter (`all`, `actor <id>`, `before <entry>`)
and its object; a reading by another person (`actor=` someone else) needs `reason=` (at most 200 characters, else 400),
which the entry keeps, and is such an entry also of whoever only manages objects (review of T-44). Without `actor=`
they read the entries of others about what they manage without who made them: `actor` empty, `actorName` `someone`,
no `detail`, `"masked": true`, on every page (`before=`) and by object, without a reason and unlogged (review round 5
of T-44); their own entries stay whole. What someone reads of their own entries is not logged. The entry is written after the reading
(it is not in its own answer), and where it cannot be written there is no answer; administrators, auditors and who read
see it, the managers of the object whose log was read do not.

**The auditor** (T-44, [ADR-35](../backlog/ADR-35-what-the-gate-decides-and-what-the-app-decides.md)): a works council
or a data protection officer reads the whole log, the reads of others only within a release (T-201), and changes
nothing for it, not its settings, not a right. The gate
makes an auditor, by the role `UNDERDOC_AUDIT_ROLE` (`underdoc-audit`) or the permission `underdoc.audit`
([sign-in.md](sign-in.md)); an administrator is none for being one, and an agent is none, also of an auditor. UnderDoc
logs the role itself: a sign-in in a session that brings it, or no longer brings it, writes an entry `audit role`
(`given by the gate`, `taken by the gate`) of the account, in the same transaction as what the sign-in keeps of the
role (`accounts.auditor`, migration 116), so an administrator who gives themselves the role in the gate shows in the
audit at their next sign-in. A service account holds no role; an account that becomes one loses it with an entry. The
gate decides at each request: one who lost the role in the gate reads no more from then on, and the entry follows at
their next sign-in in a session. The entry `audit role` goes with the retention of the class `audit` like every other;
the role the account keeps (`accounts.auditor`) stays, so an auditor of long standing has no entry left once it
expired, and the next one is written when the gate changes the role again.

**Pseudonymised by default, released by two** ([T-133](../backlog/T-133-two-people-release-the-audit-view-pseudonymised-by.md),
migration 141). The auditor reads the entries of others under a pseudonym: `actor` and `actorName` are
`p-` and twelve hex digits, `"pseudonym"` says it, `"masked": true`, and the detail names nobody of the tenant but the
reader (as the self-disclosure masks it). An administrator who is an auditor too reads by name what an administrator
reads. **Who read what only within a release** ([T-201](../backlog/T-201-the-auditor-reads-the-access-class-only-within-a.md),
the maintainer's option C of 2026-12-31): the reads of others (the class `access`) the auditor, an administrator who is
an auditor too included, reads only within a release decided by a second person, by name; outside one not at all, not
under a pseudonym, by no filter and on no page (the database leaves them out before the limit, by `log_released()`).
A stable pseudonym of a read beside the versions of the same page, which show names, tied it to the person, and with it
every read of theirs. The entry of the expiry of the class `access` says that reads went, not how many (`access:
entries older than 90 days`; the entry as stored keeps its number, in the chain). Nothing is deleted for it: the reads
stay for the retention of their class, the chain, the expiry and the purge of a tenant are as before. The pseudonym is the SHA-256 of a salt of the tenant and the account:
the same in every reading, another in another tenant. The salt never leaves the database: the role of the pool has
no right on `log_salts`, and `log_pseudonym()`, with the rights of its owner and bound to the tenant of the
connection, gives the pseudonym and never the salt; it is in no answer of the API, no export and no log. `?actor=`
takes a pseudonym too, with a reason like any reading by person; for the auditor a name or an ID meets only the
entries they read by name, a pseudonym only those under it, so no filter tells whom a pseudonym stands for.
An entry under a pseudonym names its actor by none of their identifiers, wherever it stands in the detail, an ID of
digits too (B-29); who confirmed that reads are logged (`accessConfirmed` of `GET /api/log/settings`, the profile of
the log) is named to administrators only, everyone else, the auditor too, reads the moment and the case.
A release: the auditor asks with a reason, a time span and optionally an object (with everything below it both at
the request and at the decision: what is moved below it or made there in between stays outside, and so does what is
moved out in between, B-42; what is moved below it later stays outside, what is moved out later stays inside, B-30;
migration 174) and a
pseudonym (`POST /api/log/releases`); a second person, an administrator (not a delegated one) or another auditor,
releases or refuses it (`POST /api/log/releases/{id}/release|refuse`), never the one who asked and never an agent.
For 24 hours from the release, on the clock of the database and not to be set, the auditor who asked, and nobody
else, reads by name the entries in its time span, below its object and of its pseudonym, the reads of others among
them; an entry outside it stays under its pseudonym, a read of another outside it stays unseen. A request needs no
read to see: a reason and a time span are enough, an object and a pseudonym narrow it; a pseudonym comes from the
other classes, so an administrator who is an auditor too, who reads those by name, and whoever looks for a person
who only read narrow a release by its object and time span, not by the person. Who asked, or who may decide, withdraws it before (`…/withdraw`). Administrators and auditors
list the releases (`GET /api/log/releases`); the title of an object in something private only who may read it.
Each request, release, refusal and withdrawal is an entry of the class `audit`, read by name, as the list names who
asked and who decided: the same step under a pseudonym would tell whom it stands for. For the same reason a reading of
the log shows by name, with its detail masked (who asks or decides reads the log right before). Whoever manages the
object of a release reads none of its steps, by person neither, as no reading of the log. A reading by the pseudonym of
a person is in their self-disclosure as any reading of their entries. A release (refused, withdrawn,
run out, or never decided, B-34) goes with the retention of the class `audit`, at least 30 days after it was asked;
only one that shows names now stays until it runs out. Limits, by design: once a
pseudonym was released, the auditor knows whom it stands for, also in entries outside the release, as long as the salt
stays; where UnderDoc itself shows a person beside a moment (the versions of a page), the moment can tie a pseudonym
to them. Since T-201 both hold for the other classes only: no read of others shows under a pseudonym, so neither ties
the reads of a person to them; what a release showed of reads stays known to the auditor who asked. In a tenant whose
only person is administrator and auditor at once, nobody can release, and nobody reads the reads of others. The
numbers of the entries (`id`, the cursor of `before=`) run on through the whole log, so a gap between two entries one
reads tells how many entries lie between them one does not read, not whose or on which object: entries of others for
whoever only manages, of private objects for everyone, and reads outside a release for the auditor, as for
administrators since T-186. Whoever reads every other class, an administrator who is the auditor too, can so count the
reads of a time span roughly, never tie one to a person or an object. An administrator can reset the access of another
administrator or auditor (confirmed in the gate) and then holds both roles a release by two needs; the release by two
guards against one person, not against an administrator who takes over a second account. Its trace is `access reset`
in the log, by name for all administrators (decided 2027-01-01).

**Self-disclosure** (T-44): `GET /api/log/mine?format=json|csv` (in the tab Rights, section Log) gives whoever asks,
in a session, what the log holds about them: their own entries, also through their agents, and the entries of others
that name them in a known form (group, administrator, lock, role, owner, a reading of their log), with `by` `someone
else`, rewritten to what they say of the person and nothing of who did it or who else is named; the reason of a
reading is left out. Time, action and object ID always go out. In the person's own entries too, the identifiers of
other accounts (ID, login, name, e-mail address, the account in the gate, Samba users, each in any case; identifiers of
digits only where an identifier stands, a count stays) and whatever stands where the log writes an account (the gate,
on whose behalf, the person of a right, the actor of a reading, the new owner, the first value of an invitation, a
sign-in link, a group or a lock), unless it is the person's own, also of those no account has (any more), the reason of a reading and the detail of an entry on an object the person may not read now
(also one deleted) are masked (`someone`, `[reason withheld]`, `[withheld: …]`), and the entry says `"masked": true`
(CSV: column `masked`); the controller gives them on request. Titles of objects show only of what the person may read
now; JSON names how long each class keeps an entry and, in `note`, what is masked and that the export is not the full
answer under Art. 15. A text a spreadsheet program would run is defused in the CSV. The export is an entry `log export`,
written before the answer: without it there is none. It names the format, never how many entries went out: they hold
the person's own reads, and two counts told an administrator or the auditor how many pages the person opened in between
(review of T-201); an entry written before with a count shows it to its actor only. An agent takes none (403). What an operator checks, with notice
templates: [log-and-co-determination.md](log-and-co-determination.md).

**The log profile** ([T-135](../backlog/T-135-the-log-profile-as-an-attachment-for-the-works.md)): `GET /api/log/profile?lang=en|de`
(in the tab Rights, section Log) is a Markdown file generated from the live settings: every class, what it holds, who
reads it and how long it stays, whether reads are logged and who confirmed it in which case, and what always holds
(readings by person logged, the auditor, agents, what the retention does not cover). It is meant as an attachment to a
works agreement; everyone may take it, an agent not (403); another language is 400. A class without its text in the
profile fails its test.

**Retention:** each tenant keeps the entries of each class as long as the table says (with one tenant: the instance).
Administrators set the days in the section Log of the tab Rights; the change is logged (`log kept`, with the settings
before and after). The job that empties the trash deletes older entries of every tenant at start and then every hour,
class by class (the class `audit` by when an entry joined its chain, see below), and logs what it deleted (`log expired`: the class, how many, older than how many days; these entries
go with the class `audit`, the last one stays). Table `log_settings`, migrations 026, 058, 106 and 115.

### The chain of the audit

The class `audit` is a hash chain per tenant (T-134, [ADR-41](../backlog/ADR-41-the-audit-class-is-a-hash-chain-the-retention-leaves-places-in.md),
migration 120). The database links each entry of the class when its transaction commits, whoever writes it: the next
place (`chain_seq`) and a SHA-256 over the hash before, the place, the time and the hash of the tenant, ID, actor, via,
action, object and detail (`chain_hash`); the row of the tenant in `audit_chain` holds the head and is the last lock
of the commit. The retention deletes through the chain: an entry that goes leaves its place, its time and the hash of
its fields in `audit_chain_gone`, nothing of what it said, and the places from the start fold into the anchor.
`underdoc log [--tenant <id>] check [--head <seq>:<hash>]` walks the chain at one moment from the anchor and names each
break, exit 1 (and a tenant that does not exist):

```text
broken: the entry at place 3 was deleted outside the retention
broken: the entry at place 5 (id 812) was changed
broken: the entry at place 7 was deleted outside the retention, younger than any retention
broken: the entry at place 9 was deleted at the end of the chain
broken: 1 entries of the class audit are not in the chain
broken: the head kept outside, place 38, was folded into the start of the chain at place 40: entries were deleted outside the retention, unless the head was kept more than 30 days ago
41 entries of the class audit, 2 places left by the retention
head 43:9f2c…
```

It shows what whoever writes the tables can do, a trigger switched off included, and a place left as the retention
would leave it while the entry is younger than 30 days, the shortest retention of the class. What stays unseen: an entry older than 30 days but within the retention set, deleted with its place left as
the retention would, or the start moved over it. Whoever can write every table can write a whole new chain: only the
head kept outside, and compared at the next check, shows that.

**The head kept outside (M12).** The last line names the head as `--head` takes it. Keep it outside the database (a
ticket, a mail to the works council) and give it to the next check, **at least every 30 days**; keep the new head only
after a green check. With `--head` the place must still be there with that hash: alive, left by the retention, or the
anchor itself (whose age is checked as before). Past the head of the chain it was cut off or the chain written anew;
folded into the anchor, entries were deleted outside the retention, the young ones too, behind an entry dated back
after them; after a gap it cannot be confirmed; elsewhere it is gone without a
trace. Since the walk cannot tell when the head was kept, a head older than 30 days may be folded by the retention
itself; compare in time. `0:` is the head of a chain without a place. After a restore from a dump the chain is as it
was at the dump: a head kept before it holds, a later one is past its end, so keep the new head of the restored
database.

**The pool changes no entry (T-157, [ADR-46](../backlog/ADR-46-the-pool-logs-in-as-a-role-of-its-own.md), migration
140).** The pool logs in as a role of its own ([secrets.md](secrets.md#two-roles-of-the-database)) that reads the log
and adds entries with their content and their own time, never with a place, a hash or a time of the chain (T-199),
and has no UPDATE or DELETE on `audit_log` and no writing on `audit_chain` and `audit_chain_gone`;
it cannot switch the trigger off. The retention runs in functions of the owner (`audit_expire`, `log_expire`): only the
tenant of the connection, and nothing younger than the least retention of the class on the clock of the database (30
days for the audit, 7 for reads), whatever the settings or the caller say; a tenant's log goes with the tenant, 30
days after it was archived (`log_purge`, B-31): the moment of archiving is set by a trigger on the clock of the
database, and the pool may write neither the column `archived_at` nor a tenant with it. So the application, or whoever takes over its connection, can neither delete young
entries nor fold them nor set a time of the chain back. Whoever has the rights of the owner still can, and the process
of UnderDoc holds them for its migrations: the head kept outside shows what they did to the places up to it. What
stays unseen (ADR-41): the content of entries written after the head kept, made anew with every hash after it.

**The time of the chain (M12, migration 126).** Each entry is stamped when it joins the chain (`chained_at`, the clock of
the database at the commit, never before the place before it), and the hash covers that time too. The retention of the
class `audit` counts from it, not from the time of the entry: **an entry imported or written dated back does not age
away at once**, it stays for the days of the class from when it joined. The walk counts the age of a place left and of
the anchor from it and names a time that goes back (`broken: the time of the chain goes back at place 12`). So an
entry dated back can no longer stand in for young entries deleted and folded behind it, with or without a head kept.
Since the time of the chain never goes back, a clock that stood ahead once (a start before NTP synced, or `last_chained`
set ahead with the rights of the owner) hands its time on to every later entry, and the retention holds them that much too long.
The walk names a time of the chain, of a place, the anchor or the head, more than five minutes after the clock of the walk
(never the database's: it stamped the time, and while it stands ahead it would hide itself), once, at the first place: `broken: the time of the chain at place 12 is
2027-12-30T01:00:00Z, ahead of the clock: …`. Five minutes are far above the skew of two clocks kept by NTP and nothing
against the days of a retention; a step back of the clock within them is carried over without a break.

```text
GET  /api/log/settings   {"classes": [{"name": "versions", "days": 365, "default": 365, "min": 30, "max": 3650}, …],
                          "accessOn": false}
PUT  /api/log/settings   {"versions": 365, "audit": 730, "access": 90, "ai": 365, "feeds": 365, "accessOn": true, "confirm": true,
                          "case": "de-council"}   administrators
```

## One check

One function in the database, `object_decide`, decides an action of an account on an object (with `object_may` for the
account of the request), and every query that lists, finds or opens objects asks it: the tree, search, embeddings,
references, the trash, exports and the API. Whether the request is one of an agent reaches the database with each
connection the request takes (`underdoc.agent`, set from `account.User.Agent()`). `object_role` names the preset an
account holds for what the interface shows; it decides nothing.

The tree of the workspace (`/api/state`) asks them a level at a time (B-44): what lies in every object of one level
comes from one query with `object_may`, then the roles of all its objects, the names of their owners and who may
archive the spaces from one query each. The tree so takes the same twenty or so queries whatever the number of
objects; the walk object by object took four to six per object. Invented, a team wiki of 42 spaces with 115 folders and
578 pages, of which a person sees 15 spaces (274 objects), took 1639 queries and 0.89 s on a developer machine, and
then 22 and 0.72 s; what was left was `object_role`, which asks `object_decide` once for read and once for each of the
seven actions (630 ms of it). The roles of the tree now come from `object_roles` (T-211, migration 179), which gives for
each of many objects what `object_role` gives for it alone, in one pass: the groups and settings of the account once,
the way up of every object at once, and over those ways the rules of `object_decide` for all seven actions. An object
where a share link the viewer opened lies on its way is left to `object_role`, since a link lends only what its maker
holds on that object. It runs with the rights of the role of the pool, as `object_role` does. On a large generated tree
with nested groups and rules on paths the roles so stop being what the tree waits for
(`TestMeasureTheTreeOfALargeGeneratedTree`, build tag `measure`). `TestTheRolesInOnePassAreThoseOneByOne` holds `object_roles` to `object_role` over a generated tree with every way
`object_decide` decides by, for every kind of account and each way of asking (a person, an agent, a person reviewing);
a single object keeps asking `object_role`, which stays the one built on `object_decide`.
`TestTheTreeIsTheWalkObjectByObject` holds the tree to the walk object by object for an administrator, with the archive,
a reader with rules on paths, an agent and someone of another tenant; `TestTheTreeOfALargeImportTakesFewQueries` logs
the time and fails when the number of queries grows with the tree.

Who reads an object (`object_readers`: the readers an agent is told, what a read of an agent keeps, and the checks of
moves and copies by agents) is decided for every account in one query by the same rules, not by asking `object_decide`
once per account (B-14): at 2000 accounts 3 ms instead of 0.5 s per object, at 10 000 accounts 9 ms instead of 2.3 s. Two tests hold
both to the same answer, for every account and object of randomly built trees and in the corners such trees rarely
reach; nothing is cached, so no change of rights can meet an old answer. The checks of agents compare two such lists by
a set difference (`readers_within`, migration 057), not with `<@`, which compares every entry of the one with the
entries of the other: an agent's copy of 20 pages with entries of their own took 9.4 s at 10 000 accounts and takes 0.4
to 0.8 s (T-71).

The search index keeps who may read a record as levels (`object_access`, search source version 6): the owner, who always
finds it, then, from the record up, each object with entries on read and the tokens allowed and denied there (`all` for
the tenant, `account:<id>`, `group:<id>` for a group with its subgroups, `direct:<id>` for its direct members), and
whether no agent may find it. Meilisearch and OpenSearch filter by the same rule: the first level that names a token of
the reader decides, deny before allow. Levels that can never decide are pruned; a record with more than six levels left
is found by its owner alone. Each hit is checked once more against `object_may` before it shows, so a deny holds at once
even while the index catches up. A change of entries, of the inheritance or of the owner queues the object and everything
below it. The path of a record names only the levels above that every one of its readers sees, judged on the safe side
(a level that denies someone is always "…").

The tables `groups`, `group_members`, `group_groups`, `group_admins`, `agent_limits`, `grants`, `share_links`,
`share_link_users`, `share_link_passes`, `audit_log` and `log_settings` carry their tenant under row-level security like
all others ([tenants.md](tenants.md)). A row of `grants` is one action of one holder (`kind`, `who`) with `value` allow or
deny and `subgroups`. The column `objects.inherit` says whether an object takes anything from above.

## API

```text
GET    /api/objects/<id>/rights              owner, own entries, inherited entries, denies on Agents above, the viewer's role
                                             and actions; each holder with its "role" (preset or "custom"), "actions" and
                                             "subgroups"; "history": whether the viewer may give the old versions along
                                             (T-51)
PUT    /api/objects/<id>/grants              {"kind": "person|group|tenant", "who": "<id>", "role": "read|comment|edit|members|manage|"}
PUT    /api/objects/<id>/grants              {"kind": "person|group|tenant|agents", "who": "<id>",
                                              "actions": {"read": "allow", "write": "deny"}, "subgroups": true}
                                             both: "history": true|false gives the history along now and keeps the choice
                                             for whoever reads through the entry later (T-67); null takes a kept choice
                                             back (T-91); left out, the kept choice stays. The entry of the tenant shows
                                             it as "history" (absent: none kept), the rights as "laterReaders" what the
                                             tenant sets, for who manages
PUT    /api/objects/<id>/inherit             {"inherit": false}   break; true restores
PUT    /api/objects/<id>/owner               {"to": "<account id>"}   owner or administrator, in a browser session
PUT    /api/objects/<id>/archive             {"archived": true|false}   a space: owner or administrator, session (above)
POST   /api/objects/<id>/access              {"access": "edit|comment|read|"}   the level for the whole tenant (ADR-20)
GET    /api/people                           accounts and groups to grant roles to
GET    /api/groups                           administrators: all; everyone else: their own and those they manage
GET    /api/groups/<id>                      the group, its persons, groups inside it, groups it is in, its admins
POST   /api/groups                           {"name", "description", "parent"}   administrators; group admins inside theirs
PATCH  /api/groups/<id>                      {"name", "description"}   administrators and group admins, local groups
DELETE /api/groups/<id>                      archives a local group (B-3): administrators and the admins of a group it is
                                             inside, while every group inside it is archived; 409 otherwise
POST   /api/groups/<id>/restore              brings an archived group back, the same people
DELETE /api/trash/<id>                       {"confirm": "<its name>"}   deletes for good: owner or administrator, session
DELETE /api/trash                            {"confirm": "Trash"}   empties what the person may delete for good
GET    /api/groups/<id>/members              administrators, members and group admins
PUT    /api/groups/<id>/members/<account>    {"member": true, "history": false}   administrators and group admins, local groups
PUT    /api/groups/<id>/groups/<group>       {"member": true, "history": false}   a group inside a local group; a cycle answers 409
PUT    /api/groups/<id>/admins/<account>     {"admin": true}    administrators and group admins
```

An empty role, or no action, takes every entry of that holder back; an action left out of "actions" inherits. A preset
writes allow entries of its actions and nothing else. The level of ADR-20 (`/access`) stays for the settings of the workspace: a level narrower
than the one above breaks the inheritance and grants the tenant that level; an empty one takes the tenant's grant back and
restores the inheritance. At the top, where nothing is above, an empty one leaves the collection to its owner and who
holds a role of their own ("Nobody" in its overview, 2026-11-19; before, it meant edit).

## Share links

Whoever manages an object makes links to it ([ADR-29](../backlog/ADR-29-roles-on-groups-and-persons.md)), never on
something private. The address `/s/<token>` carries 32 random bytes; the database keeps only their SHA-256, so the address
is shown once, when the link is made. A link has an optional expiry and an optional password (Argon2id, with the limit
against guessing of the sign-in; a browser that gave it gets a cookie for that link alone, for a day). A link that expired,
was revoked, lies on something in the trash, or whose maker no longer manages its object answers like one that never was,
and lends nobody a role. The log names `/s/…` without the token. A link to comment or edit is taken behind the gate, at
`/link/<token>` ([sign-in.md](sign-in.md#share-links)).

| Mode | For | What it does |
|---|---|---|
| **read** | anyone with the link | a page **frozen**; a file, or a folder of the files with what is below it, as it is now, and only what the maker of the link sees now, checked for each folder and file |
| **upload** | anyone with the link | into a folder of the files: each file arrives under a name nothing there has when it is made, as a file of whoever made the link, never as a version of what is there; the visitor sees nothing of the folder |
| **comment**, **edit** | accounts of the tenant | whoever opens the link while signed in holds that role on the object and below it, as long as the link lives and only where its maker still holds each action, on the object asked for itself (a deny for the maker on a page below holds for the link too, B-6); without an account, the link asks to sign in |

- **Frozen:** a page is rendered when the link is made, as its maker sees it then, and the link shows exactly that until a
  manager renews it. Every page it embeds, directly or through what it embeds, is listed (`/shareables`) and shows only
  if it was released; the rest says "Not shared". A collection or folder of the documents gets no link to read.
- **Listed and revoked:** `/api/links` lists the links with who made them, when, until when and how many accounts opened
  them; administrators see every link, everyone else the links they made and those on what they manage. Whoever made a
  link, whoever manages its object and administrators revoke it.
- **Attachments and links of a frozen page** (2026-11-20): the images pasted into the page, and into the pages it
  released, come through the address of the link, `/s/<token>/p/<page>/attachments/<id>`: only those the frozen page
  shows, and only while the maker of the link sees their page. A link of the page into the workspace (`/o/…` and every
  other address of the application) becomes plain text, marked "Not part of this link", since whoever holds the link has
  no way in there; a link to a heading of the page itself stays. A file of Files shown in the page is not part of a
  link.

```text
GET    /api/objects/<id>/shareables          the pages a page embeds, to release one by one
POST   /api/objects/<id>/links               {"mode", "expires": "2026-12-31", "password", "released": ["<id>"], "history": true|false}
                                             → the link with its address; "history" is kept for whoever takes it (T-67)
GET    /api/links[?object=<id>]              the links the viewer may see
POST   /api/links/<id>/renew                 {"released": [...]}   freeze the page again
PUT    /api/links/<id>/history               {"history": true|false|null}   what the link keeps for whoever takes it
                                             later (T-91); a link shows it as "history", absent for none
DELETE /api/links/<id>                       revoke
GET    /s/<token>                            the link; POST /s/<token>/password, GET /s/<token>/f/<file>, POST /s/<token>/upload
GET    /s/<token>/p/<page>/attachments/<id>  an attachment the frozen page shows
```

## Export and import

The export holds what the exporter may read, a deny included, and writes the preset of the tenant on an object as
`access` (`none` on a shared collection at the top that grants the tenant nothing, among the documents and, since B-11,
among the files too: before, a collection of Files nobody shared came back open to the whole tenant) and `inherit: false` where an object
breaks the inheritance. ~~Entries of persons and groups, entries of the tenant that are no preset (custom) and denies are
not written yet~~ (until 2026-11-24): every other entry goes out as `rights` (T-15, [export.md](export.md)), persons by
login and groups by name, since IDs differ between instances; the tenant's entries that are no preset and the denies
on Agents as well. An import gives the tenant what `access` says (edit at the top of an export made before ADR-29) and
each entry to the holder of that name here; an entry whose holder is not here is left out and named, so nobody gets more
than the export says. A group is found as everywhere by its name: the local one, else the one taken over.

## From ADR-20

Migration 022 turns each level for all others into grants: a level at the top, or one wider than the level above it,
becomes a grant to the tenant; a narrower one breaks the inheritance and grants the tenant that level. The folder of the
tenant in Files grants read to the tenant and edit to its group of writers. Migration 025 adds what 022 left out: the
writers keep edit in the folders below that a narrower level made break the inheritance, as they had under ADR-20. Nobody
sees more or less than before, except that the owner of an object now manages what lies below it.

## From ADR-29

Migration 030 turns each grant of a role into allow entries of its preset, with who granted it and when; an object that
broke the inheritance still breaks it, and groups and their members stay. Nobody holds more or less than before. It also
makes the tables of nested groups, group admins and agent limits, and the search source moves to version 6, so every
index is filled again once.
