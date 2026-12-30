# Changelog

All notable changes to this project are documented in this file. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the project uses
[Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Fixed
- **An own name of several words stays whole in the self-disclosure (T-148).** Behind a place where an identifier stands (`person Anna Berg (…)`) it was masked in part; of a longer name that begins with it, the first word is masked as before.
- **A link with an anchor into the open document goes to the place (T-155).** A block of the page on screen, a page of the PDF or a range of the spreadsheet already open; a link to a page not loaded yet and a sent address land on their block too. The anchor stays in the address; back and forward go to the place an address with an anchor names (back to the address without one does not scroll).
- **A reload on an entry of the News opens that entry (T-146).** Its address was a 404. An ID with slashes is one segment of the address now, and entries in other tabs come back with it. A module answers for its own IDs through `resolve` in the register.
- **The browser test's click fails loudly when the target is out of view (T-145)**, outside the window or cut off by a scrolling box, instead of clicking into the void.
- **The ZIP import takes pictures in reference and HTML notation (T-144).** `![a][1]`, `![a][]`, `![a]` and `<img>` come in as inline pictures, so a definition under another heading works and the picture shows.

### Added
- **German pages for the concept, sources, bookmarks, news, tenants and sign-in (T-143, T-147, T-160).** `docs/concept.md`, `docs/connectors.md` (with the targets of sources and feeds), `docs/bookmarks.md`, `docs/news.md`, `docs/tenants.md` and `docs/sign-in.md` have a German translation under `i18n/docs/`; the German pages that linked the English ones lead there, and the hygiene check keeps their structure the same.
- **Files and attachments as sources of an AI answer (T-139, ADR-44, [docs/ai.md](docs/ai.md#asking)).** A hit in the text of a file of the view Files or of an attachment of a page is a passage of its own, from the page of its text the hit points to on, with the best text of the content (what it says itself before OCR): the question is searched a second time over the texts of files alone, since the search keeps one hit per object and an attachment hid behind its page. `db.AIFiles` reads them again in one query as the agent of the person: a file by its own rights and only its current version (T-67), an attachment by the rights of its page and its name, never a file a block merely shows. A source of an attachment carries `attachment`, `name` and `page` and opens its page; over MCP it is addressed as `read_file_page` reads it. A hidden attachment changes neither the answer nor the log; text in an attachment that tells the model to quote what the person may not read gets nothing of it. `TestAnAnswerFromAnAttachmentLinksIt`, `TestAHiddenAttachmentNeverShows`, `TestAnAttachmentWithTheContentOfALockedFile`, `TestPromptInjectionInAnAttachment`, `TestAnAnswerFromAnAttachmentThroughTheSearchService`, `TestAPlantedTextOfAnAttachmentLeaksNothing` (a text a reader set on the same bytes elsewhere, review N7), `TestALaterReaderOfAFileGetsOnlyItsCurrentVersion` (a reader of a file from after its second version); 9 mutations turn them red. The search names its sources *From these sources*, made from pages, files and attachments. The check of the search and the reading again of `db.AIPages` each hold alone: only both switched off let a page with no agents reach an agent's answer (T-138).
- **Agents ask the AI over MCP (T-138, ADR-44, [docs/ai.md](docs/ai.md#for-agents-over-mcp)).** The tool `ask_ai`, offered while the module AI is on, answers a question as the agent of its person through the same way as `POST /api/ai/answer`: the search of the person read again as their agent, the cleaning, the limits and the log of ADR-39, so *No agents*, the limits a person sets for their agents and every deny hold, and the use is logged as an agent's. The answer stands inside the border of B-7 with lines that fake UnderDoc's escaped, the sources below it by number and address; every source sent counts as read for the next write (T-38), so a write to where more may read after asking about what fewer may read is marked. ADR-39 no longer keeps the MCP server without an AI tool. `TestAskAIIsAToolOfTheModuleOnly`, `TestAnAgentAsksTheAIOnlyOverWhatItMayRead`, `TestAnAIAnswerCountsAsReadForTheNextWrite`, `TestAnAIAnswerOverMCPStaysInsideTheBorder`; 3 mutations turn them red.
- **MCP tools for lists (T-153, [docs/mcp.md](docs/mcp.md#tools)).** With the module Lists on, `read_list` reads a list with the IDs of its fields and rows, the versions and the hints of AI, and `change_list` adds and changes fields and rows against the version read; every change carries the hint of AI, and one written after reading narrower content its mark. A list in a reviewed place is refused, with no proposal (T-124); deleting and reordering stay with a person. A person who checks a marked change of a row or field that her own agent wrote ends the window of what that agent read, as with a block.
- **Lists with changes of agents are found by the filter "AI changes to check" (T-152, [docs/lists.md](docs/lists.md#changes-by-agents)).** The filter `check=ai` of the search and the overview of the MCP server counted only pages with open hints; a list whose row or field an agent changed and nobody checked was not found. Now they are, for whoever reads the list, while the module Lists is on; a checked list leaves the filter.
- **The backup carries the hints of AI of lists (T-151, [docs/lists.md](docs/lists.md#export-and-backup)).** `underdoc export --backup` wrote the rows of a list with their history but without which version an agent wrote, nor the open changes of agents of rows and fields, so a restore lost the hints and marked nothing. The backup now carries `agent` per version, `open` per row and `open_fields`; a restore keeps them so a person still checks or takes them back, and a version before that the backup does not hold keeps the hint on the row as it stands, named. The export without the backup carries none of it.
- **The fields of a list change in the grid (T-140, [docs/lists.md](docs/lists.md#in-the-workspace)).** Whoever may change a list renames a field (and the choices of a choice field), moves it left or right and deletes it from the head of its column; deleting asks in place first and says that its values go from every row and every version. `POST /api/lists/{id}/fields/{field}/move` `{"after": "<field>"}` puts a field after another, first with `""`; an agent moves no field, since no hint of AI could show or take back an order. Whoever only reads finds none of it.
- **One list in two windows keeps its own filters (T-142, [docs/modules.md](docs/modules.md)).** The grid kept its order, filters and rows per list, so the same list in two columns shared them; it now keeps them per tab, which the workspace names to the hooks `body` and `mounted` of a module as the view after `H`. A change in one view reads the rows of every view of the list again.
- **Signed mode: UnderDoc believes the gate's headers only with the gate's signature (T-117).** `UNDERDOC_GATE_MODE=signed` uses TinySesam's signed header mode (0.40.0, ADR-21): a Remote header counts only together with the identity token the gate signs for every request it lets through (session, API key, OAuth agent, app password), for UnderDoc's host, and only where every header says what the token says; a header without a token or changed beside one is refused (403), a token of another host, an expired or a forged one gets nobody in (401). With many tenants each host checks the issuer of its tenant (`UNDERDOC_GATE_TENANT_ISSUER` with `{tenant}`, `UNDERDOC_GATE_HOSTER_ISSUER`) and the host as the audience. The built-in gate runs so: `identity_token_enabled` in `deploy/gate/tinysesam.toml`, Caddy strips the browser's `X-TinySesam-Identity` and passes the gate's on, and TinySesam's client, server and Caddy are pinned at v0.40.0 with digests. `scripts/check-gate.sh` starts UnderDoc once without Caddy's address and sends tokens signed with the gate's own identity key straight at it (`scripts/gate/mint_identity.py`, `TestSignedIdentityOfTheBuiltInGate`); the stack of many tenants runs in signed mode too. Signed mode is the default (see Security).
- **The start refuses a role of the allowlist that makes administrators (T-131).** With `UNDERDOC_GATE_PERMISSIONS=on` UnderDoc asks the gate's role API (`GET /auth/api/apps/underdoc/permissions`, TinySesam 0.40.0) and does not start when a role of `UNDERDOC_ACCOUNTS_ROLES` carries `underdoc.administer` or `underdoc.accounts` (or `underdoc.audit`, see Security), or when the role API does not answer as it should (an older gate, an error, another app's mapping, a sign-in page: `TestTheStartFailsClosedOnTheRoleAPI`); `scripts/check-gate.sh` grants the permission to `underdoc-user` in the real gate and sees the start refused.
- **Proposals of files in reviewed places (T-124, migration 123, [docs/page-kinds.md](docs/page-kinds.md#proposals-of-files)).** What an agent uploads into a reviewed place (a new file, a new version, also through MCP's one-time link `upload_link`), the notes it writes on a file there and the attachment it adds to human documentation there wait as proposals, where they were refused since T-35. The proposed bytes lie in the existing content store under their hash and are held by the proposal (`proposals.blob`, in `blobRefs`, so the cleaning of the store keeps them), counted in the storage of the tenant by the trigger of migration 088; whoever may decide reads them through `GET /api/proposals/<id>/content` in the browser, never an agent, and accepts them as themselves: the file is theirs, made in one transaction with the bytes. Every proposal now remembers what it changes as it stood (`proposals.was`): accepting a title, tags, a description, fields, a move, a version or notes another person changed meanwhile is refused as stale (409). The inbox lists the new kinds and opens the proposals of a file or folder directly. UnderDoc's own backup names and leaves out the proposals of files. Browser test `TestAProposedFileThroughTheInbox`.
- **The class audit is a hash chain (T-134, ADR-41, [docs/rights.md](docs/rights.md#the-chain-of-the-audit)).** Migration 120 links each entry of the class audit to the one before, per tenant, in the database when its transaction commits, whoever writes it, and chains the entries there are; the chain is the last lock of a commit, so no transaction waits on it or deadlocks. The retention deletes through the chain, so a deleted entry leaves its place, time and a hash and nothing of what it said; `underdoc log [--tenant <id>] check` walks it at one moment and finds a changed entry, one deleted outside the retention (a gap, or a place left younger than 30 days), an end cut off and an entry written past the chain, and names the head to keep outside. An entry older than 30 days deleted within the retention set with its place left as the retention would stays unseen. 20 mutations turn the tests red.
- **The log profile as an attachment for a works agreement (T-135, [docs/rights.md](docs/rights.md#the-log)).** `GET /api/log/profile?lang=en|de`, linked in the tab Rights → Log, writes every class of the log, what it holds, who reads it and how long it stays, from the live settings, with whether reads are logged and in which case they were confirmed; a test fails for a class without its text.
- **Reads go on in one of four cases (T-136, [docs/rights.md](docs/rights.md#the-log)).** Switching the logging of reads on asks for the case, Germany or Austria, with or without a works council, and names what the administrator confirms for it; without a known case nothing goes on, and the log names the case confirmed. No case with a works council confirms only that the people were informed.
- **Proposals of files in reviewed places (T-124, migration 123, [docs/page-kinds.md](docs/page-kinds.md#proposals-of-files)).** What an agent uploads into a reviewed place (a new file, a new version, also through MCP's one-time link `upload_link`), the notes it writes on a file there and the attachment it adds to human documentation there wait as proposals, where they were refused since T-35. The proposed bytes lie in the existing content store under their hash and are held by the proposal (`proposals.blob`, in `blobRefs`, so the cleaning of the store keeps them), counted in the storage of the tenant by the trigger of migration 088; whoever may decide reads them through `GET /api/proposals/<id>/content` in the browser, never an agent, and accepts them as themselves: the file is theirs, made in one transaction with the bytes. Every proposal now remembers what it changes as it stood (`proposals.was`): accepting a title, tags, a description, fields, a move, a version or notes another person changed meanwhile is refused as stale (409). The inbox lists the new kinds and opens the proposals of a file or folder directly. UnderDoc's own backup names and leaves out the proposals of files. Browser test `TestAProposedFileThroughTheInbox`. A move of an agent across the border of a reviewed place (a page of human documentation into it, a folder holding some into or out of it) and the move of a block or a section between pages of which one is human documentation there wait as proposals too ([docs/page-kinds.md](docs/page-kinds.md#proposals-of-moves)): a move into the place is stale once anything of what moves changed since it was proposed, checked again inside the move with it locked, a block move once a block it takes changed; whoever accepts needs the rights of the move. So do bringing back from the trash what holds human documentation into a reviewed place (a proposal of the place, shown and counted in the inbox only for who may bring it back themselves, stale once it is back, gone or deleted again), bringing back into such a page what was deleted everywhere, keeping a copy of it there, and search terms set alone (`set_front_matter` with `search_terms` only). Every way of an agent to change human documentation of a reviewed place now waits as a proposal or is refused. Over the Samba share nothing is proposed: a service account's move across the border is refused and put back on disk, as T-125 decided.
- The layout of the windows is in the address (T-95, M-15): `?w=` lists the windows with their tabs by the IDs of the server and the active tab of each, `&f=` the active window, and the path follows the document of the active tab; a reload and a sent link open the same windows, leaving out what the reader may not see. Browser test `TestFourWindowsSideBySide`, the acceptance of M-15 with real pointer input: four windows, one document twice, tabs sorted by dragging, a general tab dragged into another window, scrolling per window (T-96).
- Workspace variant A of T-5 (T-104, ADR-16): a closed entry in nav3 shows how many children wait inside, its title naming the rule when the rule closed it; a hint below the stacked collections says up to how many children lists open by themselves; whoever may not change a document tries another width in its gear, marked "Trying …, stored: …", which writes nothing and ends with the next load. Browser test `TestTheWorkspaceOfVariantA`.
- The phone in variant A of T-10 (T-105, ADR-16): below 48rem the workspace wears C22's phone form. nav2, each collection and the document are screens, Back goes one level up; nav1 is a bar at the bottom with Workspace, Files, Search, Open n (a sheet of the open documents, one window, no tab row) and More (the other views, greyed out as in nav1); the head holds Back, the title and ⋯ (width, find, source, comments, metadata, copy path, edit), and the path, sections and tags scroll with the page. A long press opens the right-click menu as a sheet with Move to … and Sort this list; a round plus opens New with a note field that has the focus, landing in Quick notes or a chosen collection. Addresses and `?w=` mean what they mean on the desktop. Browser tests `TestTheBarAtTheBottomOfAPhone`, `TestTheScreensOfAPhone`, `TestTheHeadOfADocumentOnAPhone`, `TestMovingAndSortingOnAPhone`, `TestThePlusOnAPhone` at 390×844 and 360×740; `TestNothingIsCutOffOnAPhone` also fails on a row below 48px.

- **Bookmarks and News in the workspace (T-118, T-121, [docs/bookmarks.md](docs/bookmarks.md#in-the-workspace), [docs/news.md](docs/news.md#in-the-workspace)).** The scripts of the two modules (`internal/web/modassets/bookmarks/`, `…/news/`) draw through the register of modules: a bookmark opens in a tab with its link to the site (a new tab, no referrer), its description as text and a form for both; the gear of a place exports and imports the file of a browser. The view News lists the feeds with their unread counts in nav1 and nav2, the entries in nav3; an entry opens as text and counts as read, and can be unread again; Subscribe to a feed says why an address is refused. Browser tests run three times in a row.
- **The log class `feeds` (T-120, ADR-40 point 10, [docs/rights.md](docs/rights.md#the-log)).** What the server fetched for a tenant in a round of the module News, host and count, is a class of its own beside the audit, kept a year by default within 30 to 3650 days and set in the section Log of the tab Rights (`PUT /api/log/settings` takes `feeds`; a client that sends none keeps it). Migration 115 adds the line to `log_class` and `log_settings.feeds_days`.
- **A fresh volume of the content store is writable (T-132).** `scripts/check-gate.sh` uploads a file through Caddy into the fresh volume at `/var/lib/underdoc` of the built-in gate and reads it back (`TestTheBuiltInGateKeepsAFileInAFreshVolume`), so a folder of the image that UnderDoc's user does not own turns the check red.
- **Agents edit lists, with the hint of AI (T-129, [docs/lists.md](docs/lists.md#changes-by-agents)).** An agent adds and changes rows and fields of a list where its person may write; each carries *Added by AI* or *Changed by AI, not checked* with for whom and when, in words in the grid, a changed row what it held before, until a person who may change the list marks it **Checked** or takes it back in the browser (`POST /api/lists/{id}/rows/{row}/check|takeback`, the same for fields, naming the version seen): a row gets its values back as a new version of the person, a row the agent added goes, a field its name and choices, a field the agent added goes while it holds no value; nothing older than the horizon comes back. A person's own change ends the hint. An agent deletes no row or field, and changes no list in a reviewed place (T-35), refused also at commit for a list copied in. Copies keep the hints, and a copy by an agent marks every row and field (T-128). The history of a row says which versions an agent wrote. Migration 117. `TestAgentsEditListsWithTheHint`, `TestTakingBackAListRowKeepsTheHorizon`, `TestNoAgentChangesAListInAReviewedPlace`, `TestCopiesOfListsCarryTheHint`, `TestListsThroughTheAPI`, browser test `TestAnAgentsChangeOfAListIsMarked`.
- **Bookmarks as a module (M-25, T-118, T-119, [docs/bookmarks.md](docs/bookmarks.md)).** The module Bookmarks (off by default) adds the kind bookmark to the documents: an object of the tree with its address and description in a table of its own (migration 113), shared, tagged, moved and deleted as any object, nothing loaded from the linked site. An address is a plain web link, also for the table itself. `POST /api/objects/{id}/import-bookmarks` takes the Netscape file every browser exports into one folder under the place, checked as every import into a place is (`MayImportInto`; no agent, no app password, no visitor of a share link), leaving out what the person reads already, scripts and tags that are none here; `GET /api/objects/{id}/bookmarks` writes such a file of the bookmarks below an object, sent to be saved only (`Content-Security-Policy: sandbox`), and an exported file comes back the same. UnderDoc's own backup carries the addresses in `.underdoc-bookmarks.json` of each collection and private notes, also where a restore gives new IDs; the command line now knows the kinds of the built-in modules, as the web does. Switched off, bookmarks are gone from the tree and their doors and come back untouched. 29 mutations (with the doors of News) turn the tests red.
- **The doors of News and its schedule (T-120, ADR-40, [docs/news.md](docs/news.md)).** The module News (off by default) answers `GET`/`POST /api/feeds`, `DELETE /api/feeds/{feed}`, `GET /api/feeds/{feed}/entries` and `POST /api/feeds/{feed}/read`, each person's own; an address the list of feed targets does not allow is refused when someone subscribes (`feeds.Allowed`), and an agent subscribes to nothing. The server reads `UNDERDOC_FEED_TARGETS` and fetches, where the module is allowed and the list is not empty, in each tenant that has it on.
- **The subscriptions of the module News go through UnderDoc's own backup (T-120, ADR-40 addendum, [docs/export.md](docs/export.md#layout)).** `underdoc export` writes `.underdoc-feeds.json` at the top: each subscription by the login of its person, its address and title, what the feed said of itself, and its entries as text with whether that person read them. `underdoc import --backup` brings them back in the transaction of the restore (`db.ImportSet.Feeds`) to the account of each login, found as every other person of the backup, due at once; one of a person not here is left out and named by its address without the query, an address or link that is no plain web link stays out. The zip of the web carries none. 7 mutations turn the tests red.
- **Search terms of a page (T-63, [docs/search.md](docs/search.md#search-terms-of-a-page)).** An agent that writes a page names other spellings and abbreviations with `set_front_matter` (`search_terms`), and each search service and the title search find the page by them; whoever may change the page sees and removes them in its settings. They are a field of the page (at most 20 of 80 characters), so backup and Markdown export carry them; in a reviewed place an agent cannot set them on their own. The search indexes are filled again after the update. The front matter of MCP `read` now shows the fields of a page, the terms among them, so an agent sees what it replaces.
- **Samba in reviewed places (T-125, [docs/page-kinds.md](docs/page-kinds.md#reviewed-folders)).** Files saved over the share come in as the person who saved them, so a reviewed folder takes them at once; a service account writes as an agent wherever it writes, so in a reviewed place its save, new file, rename, move or deletion over SMB is refused and put back on disk.
- **Samba in reviewed places (T-125, [docs/page-kinds.md](docs/page-kinds.md#reviewed-folders)).** Files saved over the share come in as the person who saved them, so a reviewed folder takes them at once; a service account writes as an agent wherever it writes, so in a reviewed place its changes over SMB are refused: a save, a rename, a move and a deletion go back on disk, a new file or folder stays there without becoming an object.
- **The inbox (T-97, closes T-36, [docs/page-kinds.md](docs/page-kinds.md#the-inbox)).** A view of nav1 with its count lists what waits for the person: the proposals of agents in reviewed places they may decide, the AI changes to check on pages they may change, and their notices, of pages they still see, marked read when opened. Each entry opens its page, where it is decided as before. `GET /api/inbox` and `POST /api/inbox/notices/<id>/read` answer only a person in the browser, never an agent, a key or an app password; another tenant, a reader and someone who sees nothing get none of it.
- **The address of the database and the key from files (T-130, [docs/secrets.md](docs/secrets.md), [docs/sign-in.md](docs/sign-in.md#the-built-in-gate)).** `UNDERDOC_DATABASE_URL_FILE`, `UNDERDOC_SECRET_KEY_FILE` and `UNDERDOC_SECRET_KEY_OLD_FILE` name files that hold the value and nothing else, for the server, its commands and `underdoc rekey`; a value set both ways stops the start, an empty variable counts as not set, and an error names the file, never its content. The built-in gate reads every secret of UnderDoc and PostgreSQL from files below `deploy/gate/secrets/` (`POSTGRES_PASSWORD_FILE`); `UNDERDOC_DB_PASSWORD` and `UNDERDOC_SECRET_KEY` are gone from its `.env`, and `scripts/check-gate.sh` runs with files only.
- **Many tenants against the real gate (T-116, [docs/tenants.md](docs/tenants.md#with-the-built-in-gate)).** `scripts/check-gate.sh` starts the built-in gate a second time from fresh volumes, with the table `[tenants]` of TinySesam's template, two tenants of the gate (acme and globex, one person each, the same lasting ID) and `UNDERDOC_TENANTS=many` (`scripts/gate/seed_tenants.py`, `TestTenantsOfTheBuiltInGate…`). Each person works in the own workspace through every door and finds no place, search hit or count of the other; the session, the automation key and the password of one never reach UnderDoc on the hosts of the other. A host the gate gives to acme and UnderDoc to another tenant is refused at every door (403), also with a `Remote-Tenant` the browser sends; a host the gate knows and UnderDoc does not answers 404 from UnderDoc, one neither knows 404 from the gate. Caddy's two host names take more than one site address for that, without a change to the Caddyfile. The tenant IDs `main` and `hoster` are reserved: `underdoc tenant add` and the hoster page refuse them (`db.ErrReserved`), and `main.<domain>` leads to Main (review of T-45).

- **Feeds are kept and fetched on a schedule (T-120, ADR-40).** Migration 114 holds the feeds of the module News: a subscription belongs to its person alone (no one else lists, reads, marks or ends it), each address is fetched once for the tenant for all who subscribe, a source nobody subscribes to any longer goes with its entries, at most 200 subscriptions a person and the newest 500 entries a source, what was read per subscription. The job of `internal/feeds` fetches what is due only where the module is on: each feed at most every 30 minutes, after a failure an hour doubling to a day, `Retry-After` honoured, 4 at once and one per host; a feed that is down keeps its entries and shows only that it cannot be reached; every round writes the audit entry `feeds` per host with the count, no address and no content. Not yet switched on. 15 mutations turn the tests red.
- **The grid of a list (T-108, [docs/lists.md](docs/lists.md#in-the-workspace)).** The window of a list shows its rows in a grid: fields and rows are added, a row is edited in a form and deleted after asking in place, a column head sorts and inputs below filter, on the server. Whoever only reads the list is offered no way to change it. A check box never ticked now counts as not ticked in the filter and the order. Browser test `TestTheGridOfAList`.
- **Native lists, model and API (T-107, ADR-27, [docs/lists.md](docs/lists.md)).** The module Lists (`lists`, off by default) brings the kind of object `list`: typed fields (text, number, date, checkbox, rating, select, multiselect, person), rows as JSONB keyed by field (migration 111), every version of a row, deletion with its history, and the API below `/api/lists/`. The rights are those of the object; agents read them (and change them with the hint of AI since T-129); rows count in the storage of the tenant. The backup of the command line carries lists with the history of their rows (`.underdoc-list.json`); the zip of the web leaves them out and names them. Rows are sorted and filtered by their fields in the request (the first part of T-108). `TestListFilterAndSort`, `TestLists`, `TestListRights`, `TestEveryDoorOfListsChecksTheRights`, `TestBackupCarriesLists`.
- **Built-in modules bring their script through the register of modules, with hooks after the draw ([docs/modules.md](docs/modules.md#the-script-of-a-module), ADR-38).** A built-in module puts its `script.js` into `internal/web/modassets/<id>/`: served, guarded and named in the page exactly as the script of a plugin, only while the module is on and not hidden, 404 under every method where the instance does not allow it, and a folder for no module stops the start. `UDModules.register` takes `mounted(el, d, H)`, run after every draw for each window body of a kind of the module, and `badge(view, H)`, a count at its view in nav1; a part of the core registers with `core: true` and brings its own views; a script may bring kinds for what is no object (an entry of a feed), drawn by its body and not offered by New; `H.open(id)` opens an object by its ID. In the real app News shows in nav1 only as the view of its module, no longer as a greyed entry of the mockup, and a view a module on brings is never greyed as not built, and shows the sections and lists of its module, not the made-up ones of the mockup. `TestEveryClassExistsInTheStylesheet` checks the scripts in `modassets` too. Tests `TestTheFilesOfABuiltInModule`, browser test `TestModuleHooksAfterTheDraw`.
- **No mock content in the real app (T-106).** The made-up collections, the made-up groups of Resources and the content of the views not built yet (News, Mail, To-do, Calendar, Notes) show only under `/dev/ui`; the real app lists only its own collections, greys out those views and the kinds of objects it cannot make yet in New (only pages, folders and the kinds of modules remain), opens an empty window where there is no collection, and shows Files only while its module is on. Browser tests `TestNoMockContentInTheRealApp`, `TestTheMockupKeepsItsViews`; the tests of nav2 that used the made-up collections make their own.
- **One small interface for modules (T-94, ADR-38, [docs/modules.md](docs/modules.md#a-new-module)).** A module brings its kinds of objects, its views in nav1 and its sections in the gear in `module.Module`, its routes and its script in a `web.Plugin`, and plugs in with one line in `cmd/underdoc/plugins.go`, without an edit of the core: migration 093 replaces the list in `objects_kind_check` with a check of the form of a kind, the database learns the kinds of the binary at start (`db.AddKinds`) and refuses any other on insert and import, `POST /api/objects` makes an object of a kind of a module in a collection where the person may create, and the register of the browser (`modules.js`, `UDModules.register`) draws its view, its list, its window and its facts from data. `web.Host` gives a module the objects only through the check of the rights, never the database. A module the instance does not allow registers no route and no file; one that is off answers 404 on its routes, its files and every route of the core on its objects, which leave every list, the tree, the search (`search.Filters.NotTypes`, in the engine) and the page; its script loads only while it is on and not hidden. Objects of a kind of a module hold nothing and are moved, copied and put in the trash like others. The backup carries them with their kind, also while the module is off, and the import stops on a kind the binary does not know; the zip of the web names them in `.left-out.txt`, the export into a wiki in its warnings. A GET of an address of the API that nobody registered answers 404 in JSON, and the paths of a module the instance does not allow answer 404 under every method, as while it is off (`TestAModuleNotAllowedAnswers404ToEveryMethod`). Tests with a module made for them: `TestAModuleAddsAKindAndAView`, `TestAModuleReadsOnlyThroughTheRights`, `TestTheBackupCarriesObjectsOfModules`, browser test `TestAModuleOfItsOwnWithTheMouse`.
- **Import a zip of Markdown folders (T-111, [docs/export.md](docs/export.md#a-zip-of-markdown-folders)).** "Import a zip of Markdown files…", `POST /api/objects/{id}/import-zip` or `underdoc import --into <object>` makes a folder of pages with their pictures and links below a place one may create in, with the rights of that place; nothing in the zip sets a right, an owner or an ID. A password typed as text stops it, and a zip that is too large, too deep, leads outside its folder or lies about its sizes is refused whole.
- **Many tenants, with the tenant from the gate (T-45, [docs/tenants.md](docs/tenants.md#the-tenant-comes-from-the-gate), ADR-35 addendum).** `UNDERDOC_TENANTS=many` starts again: UnderDoc finds the tenant by the host, and the gate's Go client takes a request only where the gate names exactly that tenant for exactly that host (`Remote-Tenant`, TinySesam's ADR-20); without it, with another tenant or a tenant for another host it is refused (403) through every door, the web, its API, search, the export and MCP, and a tenant the gate names for an unknown host is nothing here, never made. The same lasting ID in two tenants is two people (`TestTenantsComeFromTheGate`). The hoster administrators are the gate's, on the hoster host with `Remote-Tenant: hoster`. `UNDERDOC_TENANT_DOMAIN` and `UNDERDOC_HOSTER_HOST` are read again. The start refuses with many tenants what acts in one tenant of the gate alone: its account API and approvals, service accounts by lasting ID, and the gate token.
- **The two levels of administration from the gate's permissions (T-98, [docs/sign-in.md](docs/sign-in.md#the-levels-from-the-gates-permissions)).** With `UNDERDOC_GATE_PERMISSIONS=on`, TinySesam's permissions of the app make an administrator (`underdoc.administer`) and a delegated administrator (`underdoc.accounts`) instead of the two roles, compared exactly, from `Remote-Permissions` or the signed `ts_perms`; the operator assigns them to roles in the gate's panel, and `deploy/gate/tinysesam.toml` declares them. A service account and an agent hold neither. Whether another account is an administrator's, for a delegate managing it, the gate's permission API says now (`permissions:read`, the start refuses without it), and what the gate made an account at its last sign-in is kept as a hint (migration 100, `accounts.gate_privileged`), so a delegate cannot lock an administrator while the gate is away. The role of an auditor, who reads the audit log (T-44), comes from the gate the same way: `UNDERDOC_AUDIT_ROLE` (`underdoc-audit`), or the permission `underdoc.audit`; an administrator does not hold it for being one (`account.PermAudit`). Off by default: an outside gate without permissions works with the roles as before, and a `Remote-Permissions` a proxy older than the permissions passes on makes nothing.
- **The search leaves out what belongs to Documents or Files while off (T-94, [docs/modules.md](docs/modules.md#what-off-means)).** Until now the search still found the files of the view Files, by name and by their text, with Files off for the workspace. Hits and counts of a built-in module that is off, or hidden by the person who searches, now drop, with a search service and without one; the attachments of pages belong to Documents. Without a search service the title search now finds the objects of the kinds of modules too, while their module is on. Tests `TestSearchOfAModuleThatIsOff`, `TestSearchThroughTheServiceOfAModuleThatIsOff`, `TestSearchKeepsTheObjectsOfModulesWithoutTheDocuments`, `TestTheTitleSearchFindsObjectsOfModulesWhileTheyAreOn`.
- **AI suggests other searches for a search without hits (T-64, [docs/ai.md](docs/ai.md#suggestions-for-a-search-without-hits)).** `POST /api/ai/suggest` sends the model only the search, cleaned of passwords, never a word of a page, and gives back up to three of its suggestions, only those that find something with the rights of the person, without a count. Logged as the purpose `suggest` in the class `ai`, under the same limits. 9 mutations turn the tests red. The browser shows them with the answer box (T-113).
- **An AI gateway and answers with their sources (T-112, T-113 server side, ADR-39, [docs/ai.md](docs/ai.md)).** The module AI (`ai`, off by default) asks one model per tenant that speaks the chat API of OpenAI (hosted, Mistral or in the own network), set up by an administrator in the browser at Administration › AI (`/admin/ai`), its key sealed in the vault and never shown again. Without a model nothing leaves the server; with one only through the allowlist of the operator (`UNDERDOC_SOURCE_TARGETS`, no redirect, at most 1 MiB). `POST /api/ai/answer` answers a question from what the person and their agents may read: the hits of the search are read again in one query as an agent of the person, so a page denied to the person, a space with no agents, the trash and another tenant never reach the model, not as text, title, source or count, even from a stale index; nothing readable is always the same answer, without a number, and asks no model. Every password the rule of passwords typed as text finds is replaced before anything is cut to size, inside code too, as are `::secret{…}`, keys in JSON or YAML, options, addresses and bearer tokens. The server names the sources; a number the model makes up is dropped. Every use is logged before it is sent in the new log class `ai` (365 days, 30 to 3650), never the text, a title or an ID; the limits per person and hour and per workspace and day count these entries under a lock per tenant. Migration 106. Tests against a test model of their own (`internal/ai/aitest`), no real API. A proposal of an agent in a reviewed folder (T-35) is never a source. 23 mutations turn the tests red. Not yet: the answer in the search of the workspace.
- **The AI in the search (T-113, [docs/ai.md](docs/ai.md#in-the-search)).** With the module AI on and a model set up, the results page of the search asks the AI only on a button, shows the answer as text with its sources, each opening its page, and, for a search without hits, offers other searches that find something. The script is a built-in module script (`internal/web/modassets/ai/script.js`), in the page only while the module is on and not hidden. Browser tests `TestAIAnswersInTheSearch`, `TestAIWithoutAModelShowsNothing`, `TestAISuggestsOtherSearches`; 4 mutations turn them red.
- **AI suggests other searches for a search without hits (T-64, [docs/ai.md](docs/ai.md#suggestions-for-a-search-without-hits)).** `POST /api/ai/suggest` sends the model only the search, cleaned of passwords, never a word of a page, and gives back up to three of its suggestions, only those that find something with the rights of the person, without a count. Logged as the purpose `suggest` in the class `ai`, under the same limits. 9 mutations turn the tests red. The browser shows them in the search (T-113).
- **An AI gateway and answers with their sources (T-112, T-113 server side, ADR-39, [docs/ai.md](docs/ai.md)).** The module AI (`ai`, off by default) asks one model per tenant that speaks the chat API of OpenAI (hosted, Mistral or in the own network), set up by an administrator in the browser at Administration › AI (`/admin/ai`), its key sealed in the vault and never shown again. Without a model nothing leaves the server; with one only through the allowlist of the operator (`UNDERDOC_SOURCE_TARGETS`, no redirect, at most 1 MiB). `POST /api/ai/answer` answers a question from what the person and their agents may read: the hits of the search are read again in one query as an agent of the person, so a page denied to the person, a space with no agents, the trash and another tenant never reach the model, not as text, title, source or count, even from a stale index; nothing readable is always the same answer, without a number, and asks no model. Every password the rule of passwords typed as text finds is replaced before anything is cut to size, inside code too, as are `::secret{…}`, keys in JSON or YAML, options, addresses and bearer tokens. The server names the sources; a number the model makes up is dropped. Every use is logged before it is sent in the new log class `ai` (365 days, 30 to 3650), never the text, a title or an ID; the limits per person and hour and per workspace and day count these entries under a lock per tenant. Migration 106. Tests against a test model of their own (`internal/ai/aitest`), no real API. A proposal of an agent in a reviewed folder (T-35) is never a source. 23 mutations turn the tests red.
- **Groundwork for bookmarks and news (T-119, T-120, ADR-40, [docs/connectors.md](docs/connectors.md#feeds-have-a-list-of-their-own)).** The package `internal/bookmarks` reads and writes the bookmark file every browser exports (the Netscape format) with its folders, descriptions, tags and dates, keeps only plain `http` and `https` links (no `javascript:`, `place:`, `data:`, `file:` or password in the address, each named as skipped) and refuses a file over 20 MiB, 5000 entries or 16 folders deep as a whole. The package `internal/feeds` reads RSS 2.0, RSS 1.0 and Atom 1.0 as text only (markup, scripts and pictures dropped, links checked), refuses a feed with a document type, reads UTF-8, UTF-16, ISO-8859-1 and Windows-1252, keeps at most 200 entries, and fetches with a conditional request, at most 2 MiB, 15 s and 5 redirects, telling a person only that a feed cannot be reached. `UNDERDOC_FEED_TARGETS` is the list of what feeds may reach, in the form of `UNDERDOC_SOURCE_TARGETS` plus `public` (any name at public addresses only, on ports 443 and 80); tests cover DNS rebinding from a public to a private address and redirects to private addresses. Not yet switched on: the modules, their tables and the views follow. 16 mutations turn the tests red.
- **Export a folder as a Markdown zip (T-102, [docs/export.md](docs/export.md#a-folder-as-plain-markdown)).** "Export as Markdown" or `GET /api/objects/{id}/export?format=markdown` writes the pages its reader may read as plain Markdown with their pictures; embedded parts and frozen data are written out and named, passwords read `(password)`.
- **Tags on files (T-101, [docs/files.md](docs/files.md#tags)).** Whoever may edit a file sets its tags in its window, with `PUT /api/files/{id}/tags` or through MCP (`set_front_matter`, tags alone); `list_files` names them. The search finds files by their tags, and the search without a search service now finds files by name too, each only for its readers.
- **UnderDoc brings its own gate (T-39, [docs/sign-in.md](docs/sign-in.md#the-built-in-gate), ADR-32 addendum).** `deploy/gate/compose.yml` runs TinySesam's server and its Caddy in front of UnderDoc, with PostgreSQL: the published images of the gate v0.39.1, pinned by tag and digest and moved together by Dependabot, configured by one file, `deploy/gate/tinysesam.toml`. An installation works on its own with local accounts (password and TOTP, invitations, no registration), with an OpenID Connect provider beside them on one sign-in page (a block of the file to switch on, groups of the provider mapped to the roles of the app), or with the provider alone; the roles `underdoc-admin`, `underdoc-delegate`, `underdoc-spaces` and `underdoc-user`, the account API with its allowlist and approver role and the two types of approvals stand in `[apps.underdoc]`. UnderDoc has no port of its own and takes the headers from Caddy's address only; share links and the assets stay open, with every Remote header removed; the session stays on the gate's host and UnderDoc's host gets a connection of its own (TinySesam's code exchange). A gate in front of several applications stays possible: the file is left out. `scripts/check-gate.sh`, in `scripts/check-services.sh`, starts the file as it is and plays the browser through Caddy over TLS (`TestTheBuiltInGate…`, tag `gate`): the three ways of the file load, nobody gets past the gate with forged headers, a local account signs in with its password and a person of a made-up provider through it, and UnderDoc takes the person and the role from the gate alone; the contract test of the account API and the approvals now runs against this gate at its own address instead of TinySesam as a library (`scripts/gate/gate.py` is gone).
- **Web tools: download, copy with their place, read by agents (T-89, [docs/web-tools.md](docs/web-tools.md#download-copy-agents-t-89)).** A tool and each of its versions download as a ZIP (`GET /api/tools/{id}/export`); the copy of a collection or folder has its tools, newest version only, a tool counting as an object against the limit, and a copy by an agent has none; MCP gains `list_web_tools` and `read_web_tool`, read only. `TestCopyCarriesTheWebTools`, `TestWebToolsExportAndMCP`, the downloads in `TestWebToolRunsInASandbox`.
- **Downloads below embedded tables of spreadsheet files (T-90, [docs/export.md](docs/export.md#tables-in-and-out-a-page-as-pdf)).** CSV, XLSX and ODS of the table as it stands in the current version of the file, by its ID (`GET /api/files/{id}/tables/{table}/export`), for whoever reads the file; a table that no longer shows says why instead.
- **Notes and summaries of files are found by the search (T-87, [docs/search.md](docs/search.md#what-is-found)).** A file is found by the words of its summary and notes too, a hit names which and opens the file; whoever reads the file finds them, nobody else. Every change of them, also by a copy or an import, puts the file into the queue (migration 075), and the index is built once more (source version 9). Fields kept out by an import are never indexed. `TestFileNotesAreRecordsOfTheSearch`, `TestFileNotesAreFoundThroughTheService` (Meilisearch and OpenSearch).
- **The revision and the schema version show at start and in `/healthz` (T-93).** The start line and the health endpoint name the commit the binary was built from (`-modified` where the tree held changes, `unknown` where none is recorded) and the last migration of the database, so an old binary or a database not migrated shows from outside. The first line of `/healthz` stays `ok` or `not ready`. Neither is a secret or a path. The image build takes the commit as the build argument `REVISION`, since its context holds no repository.
- **The Git history of a wiki comes along as versions (T-109).** `underdoc import --wiki` reads the history of each repository from its `.git` with go-git (pure Go, no git in the image; `HEAD` along the first parents, renames as git detects them and moves of `.umzuege`, at most the newest 500 states of a page, a shallow clone named) and maps every state of a page onto today's blocks by the longest common subsequence over text, heading and edits; blocks of the past get numbers after the highest. Migration 076 adds `block_versions.origin_author`: the versions belong to whoever imports and show the author in Git as "Name (imported)", so the history gives no right to anyone and an agent is told the text is by others; a commit time after the import becomes the time of the import, readers by the wiki's rights at the import read the whole history and later readers follow T-67. UnderDoc's own backup of the command line now carries the versions of every page (`.underdoc-history.json`) together with the horizons of the accounts (`.underdoc-readers.json`); `import --backup` restores both or refuses the backup, relinks the versions to renamed objects and adds no version of its own. The web zip carries neither. `TestHistoryThroughBackup` compares the versions each account reads before the backup and after the restore. An account the backup did not know reads the restored pages from the restore on, a version whose writer is not here keeps their login as its author, a rename needs half of the text kept (git's own threshold; go-git's zero would hand the history of a deleted page to an unrelated new one), and what of a repository cannot be read is left out and named instead of stopping the import. Docs: [docs/export.md](docs/export.md#a-git-markdown-wiki). 43 mutations turn the tests red.
- **The operator names what sources may reach (T-99, [docs/connectors.md](docs/connectors.md#allowed-targets)).** `UNDERDOC_SOURCE_TARGETS` lists host names, addresses and networks; without it a source of the kind `remote` reaches nothing. A listed name reaches public addresses only, private and loopback addresses need their network, the address is checked at each connection after the name is resolved, no redirect or proxy of the environment leads around it, and a source outside the list is refused at setup. An entry without a port allows ports 443 and 80 only; another port stands in the entry (`host:port`, `network:port`), and is checked at every connection, redirects included. A refused target is named as refused, never as a service that did not answer.
- **The operator names what sources may reach (T-99, [docs/connectors.md](docs/connectors.md#allowed-targets)).** `UNDERDOC_SOURCE_TARGETS` lists host names, addresses and networks; without it a source of the kind `remote` reaches nothing. A listed name reaches public addresses only, private and loopback addresses need their network, the address is checked at each connection after the name is resolved, no redirect or proxy of the environment leads around it, and a source outside the list is refused at setup. An entry without a port allows ports 443 and 80 only; another port stands in the entry (`host:port`, `network:port`), and is checked at every connection, redirects included.
- **Versions of agents stay marked through the backup (T-109).** `.underdoc-history.json` carries whether an agent wrote a version, and `import --backup` keeps the mark, so the history after a restore still shows which changes agents made (ADR-33) and the text stays its writer's. Migration 077 lets whoever writes a version mark it, never unmark it: the trigger takes the mark given or the one of the request, so an agent still writes nothing unmarked. `TestHistoryThroughBackup` compares the marks before and after; 6 mutations turn it red.
- **The Git history of a wiki stops at a border of the rules of paths (review of T-109).** A page git moved out from under `only: [AN]` to where everyone reads it showed bob the secret in its old versions. A move from under one rule of `paths:` to another, or to none, now ends the history of the page there, and the import names the commit and the old path; a move within the same rule keeps it. `TestHistoryStopsAtTheBorderOfPathRules`; 5 mutations turn it red.
- **Reviewed places and the proposals of agents go through the export (T-122, review of T-35).** A restore lost the reviewed mode, so an agent made pages at once afterwards, and the waiting proposals vanished without a word. Every export now writes `reviewed: true` into the `.underdoc.yaml` of a reviewed collection or folder (and of a folder of files), also the top of a subtree that lies in a reviewed place, and an import switches it on once everything is in. The command line carries the proposals in `.underdoc-proposals.json`, each on the version it was made on, which the restore turns into the one it is there: stale where it was, accepted it writes its text; one whose version is missing comes back stale and is named. The zip of the web and the export of a wiki name the proposals they leave out, and a wiki export names a reviewed place. `TestRestoreKeepsReviewedPlacesAndProposals`, `TestReviewedThroughEveryExport`, the review test as a regression; 27 mutations turn them red.
- **The own backup keeps the open changes of agents and the marks on files (T-122).** A change of agents nobody checked yet rides on the version that is its head in `.underdoc-history.json`, and the restore gives base and head the numbers the versions get there: the check shows the same text before and now, taking it back brings the person's text, whom the agent worked for comes back (named as imported where the account is not here). A head that cannot come back, or a base that is no older version of the block, keeps the hint on the newest text and is named, so no hint is lost. The marks of agents' writes on the notes and summaries of files (T-88), on versions and attachments (T-40) go through the backup of the files. `TestOpenChangesThroughBackup`, `TestFileMarksThroughBackup`; 30 mutations turn them red.
- **The authors of the Git history get the names of the wiki (T-109).** `underdoc-rights.yaml` takes `authors:`, the mail address of an author in Git (in any case) mapped to the code of a person, so a version shows "Anna Berg (imported)" instead of the name in the commit: `name` in people, else the login of the account the lasting ID binds. A mail mapped to two codes or to a code people do not hold names nobody and is named. The map only names: the versions stay those of whoever imports, so a mail address, which anyone writes into a commit, gives no right and an agent is still told the text is by others. `export --wiki` writes the map back under the codes it gives. `TestWikiAuthors`; 9 mutations turn it red.
- **The operator names what sources may reach (T-99, [docs/connectors.md](docs/connectors.md#allowed-targets)).** `UNDERDOC_SOURCE_TARGETS` lists host names, addresses and networks; without it a source of the kind `remote` reaches nothing. A listed name reaches public addresses only, private and loopback addresses need their network, the address is checked at each connection after the name is resolved, no redirect or proxy of the environment leads around it, and a source outside the list is refused at setup.
- **A dry run of the wiki import, and IDs with umlauts (T-22a, closes T-22).** `underdoc import --wiki --dry-run` runs the whole import with every check and rolls it back: it names the spaces it would make, the links and embeddings that would break, the entries of rights and groups it would leave out and the other warnings, and counts objects, groups, files and locks; nothing changes and no file goes into the content store. The `id` of a page of the folder source may hold lowercase letters of any language (`geräte-übersicht`, `straße`) besides ASCII letters, digits, dot, dash and underscore; a slash, a hash, a space, an uppercase letter outside ASCII and a combining mark stay out. A link of an imported wiki or folder to the heading that became the title of a page (`plan.md#plan`, `[[plan#Plan]]`) now links the page instead of being named as broken. Docs: [docs/export.md](docs/export.md#a-git-markdown-wiki), README. 27 mutations turn the tests red.
- **Self-disclosure and the operator's page on the log (T-44, parts 4 and 5, [docs/log-and-co-determination.md](docs/log-and-co-determination.md), German [i18n/docs/log-and-co-determination.de.md](i18n/docs/log-and-co-determination.de.md)).** `GET /api/log/mine?format=json|csv` and two links in the tab Rights, section Log: a person exports what the log holds about them, their own entries and those of others in known forms with the others blacked out, the reason of a reading of their log left out, with the retention of each class; formulas are defused in the CSV; the export is logged before the answer (`log export`), an agent takes none. The new page: what UnderDoc offers, a checklist, a table Germany and Austria (co-determination, legal basis, impact assessment), retention, points for a works agreement, the access process and notice templates in English, German and an Austrian variant, marked as not legal advice.
- **The auditor (T-44, part 3, [docs/rights.md](docs/rights.md#the-log)).** Whom the gate makes an auditor (`UNDERDOC_AUDIT_ROLE` or `underdoc.audit`, T-98) reads the whole log, read only; their reading of the log of others is logged like an administrator's, by person only with a reason. A sign-in in a session that brings the role or drops it writes an entry `audit role` of the account, in the same transaction as the role it keeps (migration 116, `accounts.auditor`): no administrator gives it to themselves unseen. An agent is no auditor, a service account holds no role. `/api/state` tells `user.auditor`.
- **Reading the log of others is logged (T-44, part 2, [docs/rights.md](docs/rights.md#the-log)).** Each reading of the
  log by an administrator is an entry `log read` (class `audit`) with its filter and object; a query by another person
  (`GET /api/log?actor=`) needs `reason=`, at most 200 characters, which the entry keeps. Reading one's own entries is
  not logged.
- **The rights dialog keeps a no on the history for later readers (T-91, [docs/rights.md](docs/rights.md)).** Beside
  the entry for everyone that reads and beside each link it shows the choice kept for whoever begins to read through it
  later, in three states: as the tenant sets it (with what that is), old versions (only for who sees all of the
  history), no old versions. `"history": null` on `PUT /api/objects/<id>/grants` takes a kept choice back, and
  `PUT /api/links/<id>/history` changes it on a link: yes and taking it back from who manages the object (taking it
  back also from an administrator), no from anyone who may change the link; the change is logged (`link history`).
  The entry of the tenant and each link show the kept choice as `history`, the rights the setting of the tenant as
  `laterReaders`.
- **A mark on the notes of a file an agent wrote after reading narrower content (T-88, [docs/files.md](docs/files.md#notes-and-a-summary)).** `set_file_notes` marks the field it wrote, as writes to pages do (T-38), when more may read the file than read what the agent read in its window: the file window and `file_notes` say *after reading what fewer may read*. Later changes by agents keep it, a person's change of the field or **Checked** (browser only, whoever may edit, about the state seen: `POST /api/files/<id>/notes/check`, 409 if it changed) ends it; copies keep it. Migration 073. The backup of files does not carry it, as it carries none of the other marks. 17 mutations turn the tests red.
- **UnderDoc's own backup carries the groups and the owners (T-75).** `underdoc export` writes `owner: <login>` into the `.underdoc.yaml` of each collection and into each folder or page whose owner is not the owner of what holds it, and `.underdoc-groups.yaml` at the top: every local group with its description, the groups it lies in, its admins and members by login and the time of its archive, and the groups of the sign-in that lie in a local group. An entry of rights for a group of the sign-in says `synced: true`. The zip of the web writes neither. `underdoc import --backup --owner <login> <dir>` brings the whole export back: groups, collections for their owners and private notes in one transaction, then the files; what belongs to an account that is not here goes to `--owner` and is named, private notes of such an account are left out, and a backup with files is refused before anything changes when there is no store. Groups come back exactly: in every group they lay in, admins without membership, archived only after the entries of rights so their denies keep holding (before, an import dropped the entries of an archived group), and an entry of a group of the sign-in never lands on a local group of the same name. `TestBackupCarriesGroupsAndOwners` compares every action of every account on every object, every owner and the groups before the backup and after the restore into an empty database. Docs: [docs/export.md](docs/export.md#a-whole-backup). 23 mutations turn the tests red.
- **Mind maps (T-100, [docs/parts.md](docs/parts.md#mind-maps)).** A Mermaid block that starts with `mindmap` draws a mind map under the same strict policy as the other diagrams, with the values embedded in its nodes.
- **Links of a Git wiki find their headings (T-57).** A link to a heading by the anchor GitHub gives it (`x.md#switches--cables`, `[[x#switches--cables]]`, `(#last-words)` within the page) gets the anchor of that heading in UnderDoc (`#h-switches-cables`) when a team wiki or a folder of Markdown files is imported: GitHub's slug (punctuation left out, each space a hyphen, letters of all languages, digits, `_` and `-` kept, the same slug numbered `-1`, `-2` over the whole file, the heading of the title included) is worked out for every heading of the target page and mapped to the anchor UnderDoc renders for it, also where the anchor is escaped or in other case. An anchor of UnderDoc stays; one that names no heading stays as written and the wiki import names it; a page of UnderDoc's own export keeps its links within the page. The export of a wiki writes each such link back as it was written, and where the page or its target moved, or the link was made in UnderDoc, an anchor of a heading goes out as GitHub's slug of that heading (`TestWikiAfterChanges`). 22 mutations turn the tests red. Docs: [docs/export.md](docs/export.md#import).
- **A number with a format stays a number in ODS (T-82, ADR-37 addendum, [gridport, Writing](https://github.com/Ollornog/gridport#writing)).** The downloads as ODS write each number format as a number style of OpenDocument in the reader's language (numbers, percentages, scientific numbers, fractions, dates and times, the sections of a format joined as LibreOffice joins them), so LibreOffice opens a formatted number as that number with its value, no longer as text; a format OpenDocument cannot hold as UnderDoc shows it (a condition, `?` or literals among the digits, a date before 1 March 1900) is still written as the text it shows. Booleans carry a boolean style, so LibreOffice shows TRUE or WAHR instead of 1. **Accepted with real LibreOffice (T-83, LibreOffice part):** `gridport/tools/libreoffice/run.sh accept` has LibreOffice open the XLSX and the ODS gridport writes of the fixture and of some fifty formats, in English and German, and `TestWrittenFilesAcceptedByLibreOffice` holds every cell to its text, its type and its value; the differences that remain are listed with their reason (gridport keeps to Excel there). The LibreOffice tools of gridport build their own image (`gridport/tools/libreoffice/Dockerfile`); `scripts/sheets-libreoffice.sh` is gone, `gridport/tools/libreoffice/run.sh fixtures` replaces it. 13 mutations turn the tests red (among them the boolean style, the raw mimetype, AM/PM in German and the escaping of literals).
- **Reviewed folders: changes by agents to human documentation wait as a proposal (T-35, M-20, [docs/page-kinds.md](docs/page-kinds.md#reviewed-folders)).** Who manages a collection, space or folder switches it to reviewed in its settings, in the browser; it holds for everything below. There a change of an agent (OAuth, key, app password, MCP) to a how-to, explanation, tutorial or a page without a kind is not saved but kept as a proposal, through every door: blocks, `write` and `replace`, title, tags, kind, description, fields, move, trash and new pages, which make no object until accepted. Readers, search, exports and versions see the page as it was. Whoever may change the page sees "n proposals by agents wait" under its title, opens them as diffs and accepts each ("Checked") or takes it back; accepting writes the change as that person, with their rights, and refuses a view of a block that changed meanwhile (409). Agents, keys and app passwords never switch the mode, accept or drop. The agent side and structure pages change at once (ADR-33). Files are refused, not proposed: an agent uploads no file, replaces none, writes no file notes and attaches nothing to human documentation there. Moves across the border, block moves between pages, copies into the place and bringing something back from the trash are refused as well. Constraint triggers in the database (`UD035`) refuse at commit what a door would let past. API: `GET/PUT /api/objects/<id>/reviewed`, `GET /api/objects/<id>/proposals`, `POST /api/proposals/<id>/accept` and `/drop`; a write that waits answers 202 with the proposals. The files a reviewed space names hold its mode too, and an agent cannot unlink them (migration 087). Proposals count in the storage of the tenant, so they cannot pass the limit of the hoster (migration 088). A proposal from before the horizon of a viewer (T-67) shows them no text and cannot be accepted by them. A proposed kind is accepted only for the text as it stood, accepting another change takes the proposal first and puts it back if the change fails, an agent no longer keeps a range table of a reviewed file, and the one-time upload link of an agent is checked against the mode inside its transaction.
- **Web tools, a kind of object of their own (T-60, [docs/web-tools.md](docs/web-tools.md)).** A collection or folder of the documents holds small HTML tools, each with its own files (at most 200, 10 MiB a file, 25 MiB in all) and its last five versions, listed in a gallery under its overview (start, versions, add, delete) and with the rights of their place: whoever reads it starts them, whoever writes there adds and changes them, whoever deletes there deletes them; agents list and read them but never make, change or delete one; an archived space keeps them read only, a place in the trash hides them. A tool runs at `/tools/<id>/<version>/<path>` only in a sandbox: every file comes with a policy of its own (CSP `sandbox` without `allow-same-origin`, `connect-src 'none'`, no source but the page and data, no top navigation, no popups), the frame of the gallery has the same sandbox, and the files a page names by a relative `src` or `href` come into it as data. Tests try every way out from inside a tool: a request to the API, the cookie, the storage, the document of the workspace, a move of the window, and the tools of a place one may not read. **A team wiki brings its tools along** (`tools/<name>/` of the store of a space, with `tools/.meta/<name>.json` and the earlier versions in `tools/.archiv/<name>/<time>/`): each becomes a web tool of the collection of its space with all its versions, and the export writes them back byte for byte where nothing changed; one that cannot be a web tool stays files of the store and is named. UnderDoc's own backup carries the tools with every version in `files/.underdoc-files.yaml` and brings them back into their places. Migration 067. Not yet: the export of a tool as an attachment, MCP and a copy of a place with its tools. 37 mutations of the core of web tools, counted again on the merged state: 36 turn the tests red (an agent is now also refused before a version that is not there is looked up); the one left, the row lock of a tool when a version is made, is equivalent, as the update of the tool's row in the same transaction takes the same lock before the number is drawn.
- **UnderDoc's own backup carries where its objects came from (T-56).** `underdoc export` writes `.underdoc-sources.json` at the root of each collection (the records of `import_sources` by object ID, as the database keeps them) and `.underdoc-files.yaml` gets `source:` per file, `space:` per root and `inherit: false` where a file or folder breaks the inheritance; `underdoc import` reads them back, and an import of the files links each root to its space again (`db.FileNode.Space`). A team wiki backed up and restored into an empty database comes back out of `underdoc export --wiki` byte for byte, private space, store and rules on files included (`TestWikiAfterBackup`). The zip of the web carries no records. Docs: [docs/export.md](docs/export.md#a-git-markdown-wiki), [docs/files.md](docs/files.md#backup).
- **The rights of a team wiki go back out with it (T-58).** `underdoc export --wiki` writes `underdoc-rights.yaml` again in format 1, so that an import of the export holds the same rights: people by the code the wiki gave them (kept with the import in the record of each space, else made of the login), local groups with their parent, leaders, members and the day of their archive (which the import now keeps, `db.ImportedGroup.ArchivedOn`), per space the owner, the persons and groups with their preset and everyone, and a rule for each folder, page and file whose rights differ from what it would inherit; the export reads each rule back with the reader of the import, so it says exactly what the object holds. What the form cannot say (a deny per action, Comment and Manage, a person given access on a path, Agents, share links, owners of single objects, groups of the sign-in) goes out narrower, never wider, and is named. `db.RightsOut` reads what the export needs: everything for whoever runs the server, for a person only the spaces they manage in full with the groups they administer, nothing for an agent. `TestWikiRightsRoundTrip` imports a synthetic wiki with groups inside groups, subteams, everyone, rules with `only`, `readonly`, `write` and `"*"`, a rule on a file, a private and an archived space, exports it and imports it again: every action of every account on every place, the groups, locks and owners are the same, and a second export writes the same file. Docs: [docs/export.md](docs/export.md#the-rights-on-the-way-out).
- **Tables of ideas and projects on overviews (T-66, [docs/network-plans.md](docs/network-plans.md#tables-of-ideas-and-projects)).** A page of the kind overview or register lists below its text the pages with fields below its folder, one automatic section per folder named by it, with the columns that hold a value (page, category, by, description, plus, status), computed for the reader (`db.FieldPages`): a page the reader may not read is in no table, a folder the reader may not read gives no name, each folder decided once. The start page of an imported team wiki lists its ideas and projects, the overview of a folder its own. MCP counts the tables and shows them with `automatic: true`, at most 20 rows each; the line of counts no longer cuts a name that starts with a letter beyond ASCII.
- **Network plans from YAML, actual against target, and the fields of a page (T-65, [docs/network-plans.md](docs/network-plans.md)).** A page holds fields: `category`, `by`, `plus`, `status`, and the YAML files of a network plan, `netplan` and `netplan_target`, by their address (migration 066, `db.SetPageFields`), set in the settings of the page, through `PUT /api/pages/<id>/fields` and through MCP `set_front_matter`; category, by, plus and status show under the title, the export of UnderDoc writes them as `fields:`. A page with a plan shows the automatic section Network plan: the form of the team wiki read strictly (package `internal/netplan`: an unknown key is an error with its line; short forms for devices, `ports` and `portforwarding`), a target that holds only changes laid over its base (matched by site id and the names of WANs, networks, devices and tunnels, `entfaellt` takes out), tables of sites, networks, devices, boxes, cables, VPN tunnels, WANs, forwardings and accesses with each row of the target marked in words (`+ added`, `− removed`, `~ changed` with the old value struck through), and a Mermaid diagram drawn in the sandboxed frame, with new and removed said in the labels and by the line. A file the reader may not read reads as one that is not there. MCP counts the section and shows its tables with `automatic: true`. The import of a team wiki makes `kategorie`, `von`, `plus`, `status`, `netzplan` and `netzplan_soll` the fields, a plan by the file of the store, and an `übersicht.md` or `start.md` without a kind an overview; the export writes back only the keys whose field changed. FortiManager exports (`fmg`) are named, not read.
- **Data exchange, part 1: tables out as CSV, XLSX and ODS, a page as PDF, a foreign table in as a page (T-14, ADR-37, [docs/export.md](docs/export.md#tables-in-and-out-a-page-as-pdf)).** The API first, the workspace follows. `GET /api/pages/{id}/blocks/{block}/table` downloads a data table with the rows its reader may read, or a Markdown table of a block, its cells as text, a password as `(password)`, an embedded part as the text its reader may read; `GET /api/files/{id}/sheets/export` downloads a range of a sheet as a workbook of its visible cells with their number formats; `GET /api/pages/{id}/pdf` sends the page as its reader sees it, one HTML document without scripts, frames, styles or pictures from an address and with a Content Security Policy that forbids loading anything, through Gotenberg's Chromium (404 without the Office module); `POST /api/objects/{id}/import-table` makes a new page of Markdown tables from a CSV, TSV, XLSX, XLSM or ODS file under a place the person may create in, every mark of Markdown in a cell escaped, the rights inherited from the place, cells that look like passwords typed as text stopping it until `plain=1`. Values only go out, no right, comment, hidden cell or formula; nothing of a file sets a right. gridport writes the files (`WriteXLSX`, `WriteODS`, `FromRows`, `Workbook.Extract`; a text is never a formula there). `scripts/check-services.sh` also prints a page through a real Gotenberg.
- **Data exchange, part 2: in the workspace (T-14, ADR-37, [docs/export.md](docs/export.md#tables-in-and-out-a-page-as-pdf)).** Below each table of a page stand its downloads as CSV, XLSX and ODS, the n-th table of a block by its place; a table of an embedded part or block has none there. The table view of a spreadsheet downloads the marked range, or the sheet, as XLSX and ODS next to CSV, in a row of its own so the grid does not move while a range is marked. **Import a table…** in the menu of a collection, folder or page (greyed out where the person only reads) asks for a file and a title, opens the new page, and asks about cells that look like passwords as the editor does, by sheet, row and column, never by value: **Keep it as a password** (`keep=1`) makes each value a password of the new page in the same transaction as the page (`db.CreatePageWithSecrets`), so no version of its text holds it and the rest of the cell stays text; without the secret key it answers 503 and imports nothing; **It is not a password** takes them as text. **Save as PDF** is in the menu of a page only where the Office module prints (`state.pdf`). Browser tests `TestTablesInAndOut`, `TestSaveAPageAsPDF`, `TestSpreadsheetInTheWorkspace`; `TestAnImportKeepsPasswordsAsPasswords`. Mutations: 24 of 25 turn the tests red; the row of its own for the downloads of a sheet is shown only by a drag that a wrapped bar moved, which happened on one run and not on the next.
- **Notes and a summary of a file, shown and changed (T-59, [docs/files.md](docs/files.md#notes-and-a-summary)).** The window of a file shows its summary and notes, who changed them last, the mark **Written by AI** and, once the file has a newer version than the summary was written for, **For an older version**; whoever may edit the file changes them (`GET`/`PUT /api/files/<id>/notes`, MCP `file_notes` and `set_file_notes`). An agent's summary carries the AI mark whatever it sends; a change by a person drops it and makes the summary one of the current version. Every change meets the rule of passwords typed as text on the server, the browser too, named by field and line: agents name values that are none in `plain`, a person answers in the browser. The import of a team wiki brings them from `meta.json` into UnderDoc; a field that looks like a password stays in the record of the store, never shown, until someone writes it anew; the export writes changes back into `meta.json`, and the backup carries them in `.underdoc-files.yaml`. Migration 064. Browser test `TestFileNotesByHand`. Mutations: 20 of 21 turn the tests red (database, API, MCP, import, export, backup, browser); one is equivalent unless a new version comes between the check and the lock (the version the answer compares with).
- **Sources in the browser (T-61, [docs/connectors.md](docs/connectors.md#in-the-browser)).** With the module Sources on, administrators set up, change and remove sources in the profile (Administration › Sources) and give or remove the credential for everyone; a person sees the sources they may use in their account, ready or waiting, and gives or removes their own credential there; the results page of the search lists the hits of the sources and opens a record in place. A credential goes in through a password field that is emptied once sent and never comes back. Off, nothing of it shows (and no route answers, as before). The words stand in one place (`sources.js`, `TEXT`) for the translation. What an outside system says (titles, excerpts, records) goes into the page as text, never as HTML; a name the server refuses stays open to be corrected, and what was typed stays when the people to choose from arrive late, also the persons of a source changed before they came. `connector.Setting` answers with the JSON names of the API (`name`, `description`, `required`). Browser tests `TestSourcesByHand`, `TestSourcesOffShowNothing`, `TestSourceKindsForTheForm`. Mutations: 13 of 14 turn the tests red; one is equivalent (the credential field is emptied before the answer, and the view drawn anew after it replaces the field anyway).
- **The log in classes, minimal by default (T-44, part 1, [docs/rights.md](docs/rights.md#the-log)).** Every entry belongs to a class the database derives from its action (migration 058): `versions` (who changed what, 365 days), `audit` (rights, accounts, invitations, locks, settings, links, refusals, secrets, and everything an agent did for a person, 365 days) and `access` (who read what, 90 days). Reads of people are no longer logged unless administrators switch the class `access` on, and only with the confirmation that a works agreement or the information of the people is in place; the log names who confirmed it. An agent's action shows the person and that an agent did it (`"agent": true`) and is audit; an agent's read is never an entry, only the state of what it read (T-38). Each class has its own retention within its bounds (`GET`/`PUT /api/log/settings`, replacing `/api/log/keep`), the job of the trash deletes class by class and logs what it deleted (`log expired`). The section Log of the tab Rights sets it. Upgrading keeps reads logged before for 90 days, then they go. The confirmation stays while reads are on. Browser test `TestTheLogSettings` (as an administrator). Mutations: 19 of 19 turn the tests red (database, API, the form), among them the expiry keeping its own last entry and leaving its entries out of the count of their class.
- **Data pages read the fields of outside systems (T-31, part 2).** A column `<system>:<field>` of a data block takes the field of the record whose key stands in the column `key` (the first column without it), from the source of that name, for the reader: only the records the system names them for, once per column and only for the rows that show (`datapage.BuildWith`); a source the reader may not use and one that is not there leave the column empty with the same sentence. Off, the table says the system is not connected, as before.
- **Sources of outside systems (module Sources, T-31, [docs/connectors.md](docs/connectors.md)).** Administrators set up sources of a kind of connector under a name that is the scheme of their addresses (`crm:4711`); searching and reading go one way for every source with one check of rights: a source is only for whom it is set up (everyone, persons, groups of the gate or local, agents unless kept out), and each record only for whom the outside system names it, checked by UnderDoc again in search, read and fields. Credentials are shared or per person, sealed by the vault (ADR-7), never answered or logged, given only by a person in the browser, and removed with their source. Every call is logged (action `source`), each with the source's timeout (1 to 60 s); what a failing connector says stays inside. Two kinds come along: `records` (records in its setting, no outside system) and `remote` (a service of one's own over HTTPS, the documented protocol: the extension point for a private connector without a build); a Go package registers further kinds (`connector.Register`), and only the sources set up are made, per call. A kind may bring actions that act in its system. MCP: `source_search`, `source_read` and `act_<source>_<action>`, only where the module is on and the person may use a source; the API has the same (`/api/sources…`). Migration 048.
- **A team wiki kept as Markdown in Git moves in and out without a difference (T-28, part 1).** `underdoc import --wiki` reads one repository as a space, or the spaces `underdoc-wiki.yaml` names, in one transaction (`db.ImportMany`), visible to their owner only; `underdoc export --wiki` writes them back. Each object keeps where it came from in the new table `import_sources` (migration 046): front matter exactly as written (read line by line, as the wiki does), the title heading, the line `Tags:`, blank lines between blocks, CRLF, a byte order mark, Latin-1, and every link as written. Relative links, links to folders (their `übersicht.md`), links across spaces (`team:…`, `abt:<code>:…`), `[[…]]` and the moves of `.umzuege` become links to objects; embeddings by `id:` become embeddings of the object and of the part (`#tN` → `#bN.tN`). Sections whose heading ends on ` (automatisch)` are left out and never written. `type`/`art` give the kind and come back from it (`pagekind.ToTeamWiki`), `geprüft:` marks the blocks checked. Files of the repository that are not pages are kept and written back; a moved page gets a line in `.umzuege`. The import writes every page back as the export would and names each that would not come back byte for byte. A synthetic wiki of three spaces covers the round trip byte for byte (`internal/transfer/wiki_test.go`), 28 mutations turn the tests red. Docs: [docs/export.md](docs/export.md#a-git-markdown-wiki).
- **The tables of a team wiki become data blocks and come back as front matter (T-28, part 4, with T-30).** `daten` to `daten9` with `_titel`, `_filter` and `_spalten`, and `daten_zusammen` with `daten_zusammen_titel`, become data blocks at the end of the page, one per table or one for the join, each value as written, a file of the store by its ID, else `file:<name>`. The front matter keeps its lines; the export never writes these blocks into the text, keeps the front matter as it came while they are unchanged, and writes its keys of tables anew, as the wiki writes them (`setFrontRaw`), where they changed or went; a table that now holds what the front matter cannot (`key` of T-31) stays a block in the text. A description changed in UnderDoc (`db.SetDescription`, #267) changes its line in the front matter, now covered by the round trip of changes. 13 mutations turn the tests red. Docs: [docs/export.md](docs/export.md#a-git-markdown-wiki).
- **The file store of a team wiki moves in and out with it (T-28, part 3).** `spaces/<dir>/store/` becomes a collection of the view Files linked as the files of its space, with the rights of the space and the rules on `ablage/<folder>/<name>`, in the one transaction of the import (`db.ImportAll`, which now runs `importFilesIn`; contents go to the content store first, checked against their hash). Archived versions with their sidecars become earlier versions of their file; descriptions and tags come from `meta.json`, notes, summaries and the other fields stay in the record of the file. Notes and summaries go through the rule of the editor for a password typed as text, ported to Go. `datei:` links become links to the file (images its content) and are written back as they were. The export writes `meta.json` as it came where nothing changed, else with Go's `encoding/json` as the wiki does (fields in its order, one space, no line end, sorted by bytes); a file without an entry, an entry without a file, an archive without a sidecar are named and kept. A version made in UnderDoc goes to `.archiv` under its time in Berlin and makes its author the one of the entry. 18 mutations turn the tests red; one more (the generic writing of links to files) is equivalent to the record and left out. `db.AllSpaceFiles` reads the links of spaces to their files for the export. Docs: [docs/export.md](docs/export.md#the-file-store-of-a-wiki).
- **The rights of a team wiki move in with it, never wider (T-28, part 2).** The move lies in `spaces/<dir>/repo/` beside `underdoc-wiki.yaml` (spaces with title, description, tab, created, the day of the archive, private) and `underdoc-rights.yaml`, the form the team server writes: people by code, bound by the Remote-Id alone; groups nested and archived, leaders as admins; per space the owner, moderators (Members), write (Edit), read (Read), groups with or without subteams, and everyone. A rule on a path stands alone: the import breaks the inheritance there and writes the rights in full from the roles of the space (`only` narrows to persons with a role, `readonly` takes create, write and delete, `write` lifts Read to Edit, `"*"` is everyone there, `readonly` beats `write`). A private space belongs to its owner and stays out without one; an archived space keeps its owner only. Locked people are locked in the same transaction (`db.ImportAll`), administrators are named for `underdoc admin grant`, never made; the database refuses an import in the request of an agent. 25 mutations turn the tests red. Docs: [docs/export.md](docs/export.md#rights-of-a-wiki).
- **Data pages and automatic sections (T-30, [docs/data-pages.md](docs/data-pages.md)).** A block that is a fenced code block of the language `data` names a CSV file or spreadsheet of the files (`source`), a `title`, a `filter` (`|` or, `&` and, `=`, `!=`, `~`, `!Column`, `Column`, values with `|` and `&` in quotes) and `columns` (names, fixed texts in quotes, `<system>:<field>` for connectors later), or joins several files under columns of its own; the table is computed when the page shows, for its reader (at most 500 rows, 20 through MCP), never stored. The block keeps its keys and values word for word, unknown keys too, so an import writes back what it read (`internal/datapage`, for T-28). A file the reader may not read shows no row and the same words as a file that is not there. Pages show automatic sections below their text: records that link here, links here, embedded in, embedded content, and on an overview the pages of its folder it does not lead to and the pages per tag (`page_links` kept by a trigger, migration 046, which also finds the links of the blocks there were). MCP `read` counts them and shows them with `automatic: true`; the rows read count as read (T-38). An export from outside replaces the CSV in place as a service account allowed only that file, the old version kept (test only, the mechanism existed). 24 mutations turn the tests red.
- **Navigation for people (T-29, [docs/data-pages.md](docs/data-pages.md#finding-the-way-t-29)).** The path above a page links each place above it; a folder or collection shows its overview page (kind `overview`, now named in the tree) on top, read only with its description and a link; the contents beside a page indent sub sections and mark the section the reader is in, also in the menu of sections and through a redraw; a file lists the pages that link to it or read it as a data table. Browser test `TestNavigationForPeople` (3× green); 9 mutations turn the tests red.
- **Data pages and automatic sections (T-30, [docs/data-pages.md](docs/data-pages.md)).** A block that is a fenced code block of the language `data` names a CSV file or spreadsheet of the files (`source`), a `title`, a `filter` (`|` or, `&` and, `=`, `!=`, `~`, `!Column`, `Column`, values with `|` and `&` in quotes) and `columns` (names, fixed texts in quotes, `<system>:<field>` for connectors later), or joins several files under columns of its own; the table is computed when the page shows, for its reader (at most 500 rows, 20 through MCP), never stored. The block keeps its keys and values word for word, unknown keys too, so an import writes back what it read (`internal/datapage`, for T-28). A file the reader may not read shows no row and the same words as a file that is not there. Pages show automatic sections below their text: records that link here, links here, embedded in, embedded content, and on an overview the pages of its folder it does not lead to and the pages per tag (`page_links` kept by a trigger, migration 049, which also finds the links of the blocks there were). MCP `read` counts them and shows them with `automatic: true`; the rows read count as read (T-38). An export from outside replaces the CSV in place as a service account allowed only that file, the old version kept (test only, the mechanism existed). 24 mutations turn the tests red.
- **The gaps of the browser that MCP showed are closed (T-37, part 3).** The gear of a page sets its description, one line of at most 120 characters (`PUT /api/objects/<id>/description`, `db.SetDescription`, whoever may change the object), and `set_front_matter` takes it too. A hit of the search in a page of a PDF, or a link `/o/<file>#page=31`, opens the preview at that page, also beyond the 30 pages drawn by default. Browser tests `TestDescriptionOfAPage`, `TestPDFOpensAtThePageOfAHit` (3× green); 11 mutations turn the tests red.
- **A page of a scanned PDF as a picture through MCP (T-37, part 2).** `read_file_page` with `image: true` answers the JPEG a scanner stored for that page, at most 1,600 pixels on its longer edge, for a file or an attachment of a page (`files.PDFPageImage`, Go alone: the page's `DCTDecode` image is found in the file by width, height and length; ambiguous streams are refused). A page of text, a file that is no PDF, a PDF above 64 MB and a third picture at once are refused with a word. `internal/files/pdftest` writes the scanned PDFs of the tests. 9 mutations turn the tests red.
- **MCP tools, second round (T-37, part 1, [docs/mcp.md](docs/mcp.md)).** A write that hits a newer version answers the diff of the blocks between the version read and now, inside the border, with the version to write against; only whoever may change the page gets it (`db.BlocksAt`). `move` takes a whole section (`#b3.section`) into another page in one transaction, each block with its redirect, and an agent publishes nothing by it (`db.MoveSectionTo`, B-5). `search` starts with `Search for: <words>`, refuses a search without words and without a filter (it listed the newest pages, which agents took for hits), filters by `kind` (the pages of that kind the person sees, `db.PagesOfKind`), `author` and `changed_days`, pages with `offset` and ends with what the filters could narrow it by, from the counts of what the person finds. `read_file_page` reads the text of attachments of pages (`underdoc:<page>#a3`, which `list_files` and the search now name), and long texts and uploads say to read the start, middle and end. Lists are taken as a JSON list, a string of words or a JSON list in a string, the words of a search also as `q`, `text`, `suche`, `begriff`. The instructions say never to guess basic terms, and their length is measured as a client gets them. 25 mutations turn the new tests red.
- **The indexer notices an index lost while UnderDoc runs and fills it again (T-23).** Before, only `serve` looked whether the index was there; a search service that lost its data, was restored from an older state, or had the index emptied or dropped kept getting only what changed since, and the docs said to restart UnderDoc. The indexer now gives each index it builds a mark, a record without readers that no query finds (`search.MarkDoc`), keeps the same mark in the database, and reads it back every ten seconds and before each try while the service fails. A missing or other mark logs `search index lost or reset, building it again`, prepares the index with its settings, queues every key and sets the next mark, which follows from the one before so that several instances agree. Both engines implement `SetMark` and `Mark` and pass the new suite tests `mark` and `lost while running` (the index dropped under a running indexer is full again; an older state with a page missing too). Mutation: nine changes (no check while running, a lost mark ignored, a random next mark, the mark readable by everyone, a missing record or index as an error, a check that never acts, no new mark after a rebuild) each turn a test red.
- **Search learns synonyms and related searches from use (T-25), as the module Search learning (`search-learning`, off by default).** A search that opened nothing followed within three minutes by another whose hit was opened is a proposed synonym; queries of one session are related; searches without hits are listed. Only what three different people did is learned, and only that is shown, to anyone. A learned synonym is in effect at once ("learned, not checked"): the results page also searches it, for the whole query or one word, with the reader's rights and filters, and names it only when one of its hits is shown; "Others also searched" offers a related search only when it finds something the reader may read, so nothing learned is an oracle. The browser reports a search that stood two seconds and that a hit of it was opened, never which (`POST /api/search/seen`); agents, service accounts and whoever hid the module are never learned from. Searches are kept 15 minutes under a keyed hash of the account (key per tenant, 90 days), hashes go once something is learned, expiry runs every five minutes whether the module is on or not. Administrators confirm, discard, delete or forget it all at `/admin/search`. Codes stay exact (ADR-24), exact words use no synonym. Migration 047. Tests: database (several people, not every pair, expiry, parallel transactions, tenants), service, web with a page only a group reads (no oracle, agents, hidden, off, administrators), browser. Mutation: 26 changes each turn a test red. Not yet: AI proposals for searches without hits (M-13), agents adding spellings when they write (ADR-33, ADR-34).
- **The licence notices of the Go modules ship with the binary.** `cmd/golicenses` asks `go list -deps` which modules the program links (EightPerDay and TinySesam among them) and writes their licence, copying and notice files with module and version into `internal/web/assets/app/go/LICENSES.txt`. The Dockerfile runs it before `go build`, so the binary embeds the file and serves it at `/assets/app/go/LICENSES.txt` next to the notices of the JavaScript bundles; the file is generated, never committed, and follows every Dependabot bump by itself. A module without any licence file stops the build. `scripts/check-image.sh` asks the running image for the file and requires every direct module of `go.mod`; `scripts/check.sh` runs the generator. Mutation: four corruptions of the generator (no error for a missing notice, versionless main module kept, PATENTS ignored, CRLF kept) turn `cmd/golicenses` tests red.
- **`tests/test_acceptance.py` guards the acceptances behind the auto-merge of `docker` and `docker_compose`** (checked by `scripts/check.sh`, 20 mutations): the steps `Container image` and `Services` of `ci.yml` run their scripts and are never skipped, `check-image.sh` keeps the baseline (process 65532 only, Berlin zone data, CA bundle, closed without the gate) and the Go licences, every service of `deploy/compose.yml` is run by `check-services.sh` (OpenSearch by `search-engines.sh`), both ecosystems stay in `auto_ecosystems` and in `dependabot.yml`. The audit found the wiring complete; only the guard was missing.

### Changed
- C22 vendored at `84714e1` (C22 #191, #192): the phone form of the workspace (`data-form="phone"`, C22 T-30) is new and opt-in; everything C22 changed since `6d8a2ae` comes with it (`c22.js`, `components.css`, theming T-26).

- **Renovate raises the tag of the shared preset together with its copy (T-114).** A new release of repokit-workflows moves the tag in `.github/renovate.json` (manager `renovate-config`) and, by two post-upgrade commands that `renovate.yml` allows and nothing else, replaces the vendored copy in `tests/renovate/`, in one pull request. `tests/test_renovate.py` reads the tag from `extends` instead of a second constant and fails for a missing or stale copy.
- **The scripts run their cleanup in the Debian base of the Dockerfiles (T-115).** `scripts/check-samba.sh` and `scripts/t1-libreoffice.sh` pinned it a second time by digest, which no tool moved. They now read it from the Dockerfile Dependabot moves, and `tests/test_repo.py` fails for an image digest that neither Dependabot nor Renovate reads.
- **gridport is a public repository of its own (T-103, [Ollornog/gridport](https://github.com/Ollornog/gridport), maintainer decision 2026-12-29).** The spreadsheet library moved out of `gridport/` with its history and its LibreOffice tools; UnderDoc requires `github.com/Ollornog/gridport` v0.1.0 by its version, without a `replace`, and Dependabot raises it with the other Go modules. No import changed. Gone with the folder: `scripts/check-gridport.sh` and its step in `scripts/check.sh`, `COPY gridport` in the `Dockerfile`, the `!gridport` lines of `.dockerignore` and the two Dependabot entries for `/gridport`; gridport's own CI checks it now. The tests that read the LibreOffice workbook read a copy in `internal/sheet/testdata/budget.xlsx`.
- The READMEs build the image with `--build-arg REVISION=$(git rev-parse HEAD)`, so `/healthz` of a self-built image names its revision.
- **A large import brings the statistics of the database up to date (T-80, G8 from T-68,
  [docs/export.md](docs/export.md)).** After the commit of an import of at least 500 objects, `db.Analyze` runs `ANALYZE`
  as the role of the database URL, on a connection of its own: the role the pool steps down to (`underdoc_app`) may not
  analyze, and PostgreSQL skipped its `ANALYZE` with only a warning, so the measuring tests (`moves_wait`,
  `decide_cost`, `measure_*`) measured without statistics; they analyze as the owner now. A failed `ANALYZE` leaves the
  import as it is, and `underdoc import` names it as a warning (`db.ErrNotAnalyzed`).
- **The editor, the API and an import read a table alike for passwords typed as text (T-84, G13 from T-14,
  [docs/secrets.md](docs/secrets.md)).** The editor and the API (`internal/plain`, `web/editor/src/plain.js`) find a
  value under a head such as Password too, and `label: value` within a cell; the import of a table finds a value after
  a cell such as Password too. Both use one rule for a cell (`plain.Cell`); the row of heads names columns, so a head
  after the head Password is no longer taken for a value.
- The CI takes its Node version from the `node` image of the `Dockerfile` instead of a pin of its own.
- Renovate takes the shared settings from `renovate/base.json` of repokit-workflows 1.5.1 (`extends`, pinned by tag); the Debian package pins still do not wait for a release date.
- Dependencies: TinySesam client 0.38.1, goldmark 1.8.8, `golang.org/x/crypto` 0.62.0 and `@codemirror/view` 6.44.3.
- Dependencies: the base images move (Node 26.15.1, the Debian trixie-slim digest) and the services of `deploy/compose.yml` (Meilisearch 1.60.2, Gotenberg 9.16.0, Mailpit 1.35.1, a rebuilt OpenSearch 3.10.1 image).
- CI: the shared workflows of repokit-workflows move from 1.0.0 to 1.5.1 and `actions/create-github-app-token` from 3.4.0 to 3.5.0.
- **The CI runs the suite once per pull request.** `ci.yml` no longer has the step "Second run, repeatability": `nightly-repeat.yml` calls the workflow twice and compares, and with both runs the job outgrew its 40 minutes.
- **Opening up an action is decided for the tree at once (T-81, G9 from T-68).** Whether a change of entries opens up an action the actor does not hold on the object or below it, where the inheritance goes (T-34, trash included, B-7), was asked of `object_may` object by object; it now takes `object_tree_denied` once per action: on a space of 5,000 pages all seven actions took 9.6 s and take 0.6 s. `TestOpeningUpIsDecidedAsForEachObject` holds it to the old check on the random trees of `TestTreeIsDecidedAsForEachObject` (now built by `randomTree`) for every account, single action and all seven, as a person and as an agent, with every answer occurring; 4 mutations red.
- **`source_search` takes its arguments as agents send them (T-62).** As `search` does since T-37: the words also as `q`, `text`, `suche` or `begriff`, and `sources` as a JSON list, a string of names apart by spaces or commas, or a JSON list inside a string, empty names dropped (input schema: a list or a string). A source the person may not use stays refused in every form. `TestSourceSearchTakesArgumentsAsAgentsSend`; 6 mutations turn the tests red.
- **Deleting or moving a large tree checks its rights once for the whole tree (T-68).** `mayTakeAll` called `object_may` for each object below: the check alone took 0.4 s at 2,000 objects, 2.1 s at 10,000 and 11 s at 50,000 (with the statistics of the tables; without them, as in the measurement of T-54, 1.0 s, 13 s and 59 s). The new function `object_tree_denied` (migration 056) walks down from the top once for one account and action and carries what decides from level to level by the rules of `object_decide`; only an object where a link the account took could decide is still decided by `object_may` (a link lends only what its maker may do on that object). The check now takes 5 ms at 2,000 objects, 13 ms at 10,000 and 0.1 s at 50,000; a deletion of 10,000 objects takes 0.5 s, of 50,000 objects 2 s. `TestTreeIsDecidedAsForEachObject` holds it to `object_may` for every account, action, agent or person and with or without the trash over random trees; 20 mutations turn the tests red. The locks of B-13 and T-54 are unchanged.
- **OpenSearch in `deploy/compose.yml` no longer carries a memlock ulimit that locked nothing (T-74).** OpenSearch locks its memory only with `bootstrap.memory_lock=true`; the ulimit alone looked like a lock and was none. Setting both was measured and not taken: about 4 GB stayed locked (`VmLck`), and on a host under load and memory pressure the suite tests of OpenSearch got slower (median 17.5 s against 7.8 s), since the pressure moved to everything else. The file is meant for small hosts next to PostgreSQL and UnderDoc, so the memory stays unlocked; [docs/services.md](docs/services.md#memory-of-opensearch) says why and how to lock it on a host of its own. `tests/test_acceptance.py` refuses the one without the other (1 new mutation).
- **A failed browser test names both sides of every request that failed, took long or is still open (T-73).** Under load, Chrome sometimes did not answer `Page.navigate` for 30 s while a stylesheet of the page took 32 s, and the trail could not tell whether Chrome or the test server held it. The trail now says what Chrome reported of each such request (sent, answer read, ended or failed with its error, and the time by Chrome's own clock, so a stuck pipe shows against a wait inside Chrome) and when the test server began and ended each answer it was slow with or still writes (`internal/browsertest/netlog_test.go`). It writes this before it asks the page anything, so a page that does not answer leaves it too. A call Chrome does not answer says when it was sent. `TestTheTrailNamesBothSidesOfARequest` holds the reports, with 4 mutations that turn it red.
- **The search engines of the tests start right before the tests that need them, each package with its own (T-72).** `scripts/check.sh` started one Meilisearch and one OpenSearch before gofmt, vet, staticcheck, govulncheck and the race build; they rested there for minutes, a busy host swapped 200 to 500 MB of OpenSearch out, and `internal/web` and `internal/search/opensearch` asked the same engine at once. One run under heavy load met the 30 s timeout of the production client, which stays as it is. Now `go test` runs every test binary through `scripts/_with_engines.sh` (`GOFLAGS=-exec=…`), which starts the engines of that package from its directory (`scripts/search-engines.sh start meilisearch|opensearch` starts only those named), and removes them when it ends, also on SIGQUIT, SIGTERM and an interrupt, which it passes on; the browser test runs each part through it with a Meilisearch of its own. Engines named in the environment are used as before. `tests/test_acceptance.py` holds the wiring and the engines of each package against what its tests ask for (8 new mutations). The wait for an engine follows its container instead of a clock: it waits while the container runs, fails at once with the end of its log when the container ends, and stops after 300 s as a brake (two minutes were too short for OpenSearch starting on a host under load); Docker is asked once per run whether it needs `sg`, and a cleanup that cannot list or remove the containers of a run says so instead of leaving them quietly. `tests/test_search_engines.py` holds both (6 cases, 5 mutations).
- **The spreadsheet reader is its own Go library, gridport (T-13, [gridport](https://github.com/Ollornog/gridport)).** Reading `.xlsx`, `.xlsm`, `.ods`, CSV and TSV, the model of a workbook, number formats, the grid, CSV with defused fields and the count of a zip directory (`ZipParts`, before in `internal/files`) moved from `internal/sheet` into the module `github.com/Ollornog/gridport` in the folder `gridport/`, which `go.mod` replaces with that folder; it imports nothing but the standard library (`TestOnlyTheStandardLibrary`), carries its own README in English and German, licence, changelog, tests with the attack cases (zip bombs, a lying zip directory, entities, shared strings in every cell, huge merges, a lone cell far out) and the LibreOffice fixtures with their maker. UnderDoc keeps the cache, the HTML of a grid, the anchors and the search text in `internal/sheet` and reads through gridport's API; what is kept beside a blob (`-sheet-3`) stays valid, its JSON is the same. `scripts/check-gridport.sh` gives the module tidy, vet, staticcheck, govulncheck and `go test -race` (`scripts/check.sh` runs it), the image builds it from `gridport/`, and its licence ships with the binary (`cmd/golicenses`). Not published yet: a repository of its own is the maintainer's decision; the steps of the move are in its README.
- **Whether a later reader gets the old versions is a setting of the tenant (T-67, part 2, [docs/rights.md](docs/rights.md#known-limits)).** Whoever begins to read through an entry for the whole tenant or a link with nobody asked at that moment (a new account, an unlock, a service account turned into a person, a link taken) gets the history as an administrator sets it at `/admin/history` (off by default); a choice kept on the entry or the link (`grants.history`, `share_links.history`, `"history": true|false` on the grants and links of the API) holds instead, yes only from who manages the object, on a link only while its maker still does. Both are resolved when the account begins to read and written into `read_since`; a later change gives nothing back. The setting is a deliberate exception (an administrator decides for objects they may not manage) and every change goes into the log with what it was before. Migration 053.
- **The horizon is per account (T-67, [docs/rights.md](docs/rights.md#known-limits)).** Each account sees the old versions of a page or a file from the moment it began to read it without a break; who read before keeps what they saw when more come, so the first sign-in of a new colleague in a large group no longer hides the history of everything the group reads from everyone else (T-40 kept one horizon per object). The moment is written once, at the change that made the reader, as a row of the new table `read_since (account, object, since)` at the level of that change, NULL for the whole history; the nearest row on the object or above it, up to the first level that does not inherit, holds (`read_since_of`). Every change that may make readers is settled set-based, by comparing who reads before and after it (`object_readers`, B-14): entries, the agents' ceiling, the inheritance restored or broken, moves (the moment travels with the object), the ownership given on, links taken, joins and leaves of persons and groups, a group back from the archive, sign-ins with other groups, new accounts, unlocks, a service account turned into a person, and a restore from the trash into another place. The history is given along only by the owner or a manager of the level (the rights dialog offers it to them alone, T-51). Migration 052 drops the horizons per object (`objects.horizon`, `object_horizon`): there is no instance with horizons in use. The main test is a reference model over random sequences of changes of rights (`TestReadSinceFollowsAModel`).
- **`scripts/check.sh` runs the services and a real gate locally, as the CI does (T-55).** A contract error of B-8 (the field IDs of `underdoc.trash.empty`) showed only in the CI, because `scripts/check-services.sh`, which runs the services of `deploy/compose.yml` and a real TinySesam against UnderDoc's clients, was only a step of `ci.yml`. `check.sh` now runs it after the browser test (outside the CI, where the step Services runs it); it needs Docker. `tests/test_acceptance.py` holds it, with a mutation.
- **The Go toolchain moves by itself (Renovate group `go-toolchain`).** Dependabot never raises the `toolchain` line of `go.mod` (dependabot-core #13520), so GO-2026-7052 stayed red until #255 raised it by hand. `.github/renovate.json` now holds the three kit rules (gomod and dockerfile off, then `toolchain` and the `golang` image on, one PR, 3 days minimum age, Renovate merges) and `enabledManagers` names gomod and dockerfile; the Dependabot `docker` entries of `/` and `/deploy/samba` ignore `golang`; `renovate.yml` also starts after `audit` and sets `RENOVATE_DOCKER_MAX_PAGES=10`. `tests/test_renovate.py` expects the new manager list.
- Contact address is now mail@ollornog.de.

### Fixed
- **The title search without a search service limits after its filters (T-137, [docs/search.md](docs/search.md#what-is-found)).** It cut to its limit first and then left out the archived spaces, the files of a module that is off and what a filter of the database did not name, so a search could show too few hits or none while matches existed. The database now applies these before the limit, against the real top of a tree, also where the reader may not see it.
- **Moves and new masters carry the hint of AI (T-149, [docs/mcp.md](docs/mcp.md#who-reads-what-an-agent-writes)).** A block an agent moved into another page, a new master an agent made (ADR-22) and the rest of a section it took out of the old page were written without the hint of changes by agents; they now carry it as any block the agent writes. Moving is no check: when a person moves a block or makes a new master, an open hint of what moves goes along, for whom and when, with the mark of narrower reading. Taking back a block that came in by a move is refused (409, it would delete its only text): it is checked or moved back.
- **A copy in every use carries the open hint of the source block (T-150, [docs/parts.md](docs/parts.md)).** When a person deleted a block in use with a copy in every use, what an agent wrote in it and nobody checked became unmarked text in the uses; the block of each use now carries the hint, for whom and when, with the embedding as the text before.
- **A request broken off while a proposal is accepted keeps the proposal (review round 8 of T-124, N11).** Accept takes a proposal in a transaction of its own and makes the change through its door; where the door failed because the browser broke the request off, putting the proposal back ran with the same cancelled context and failed too, so the proposal was gone and nothing made. It is put back, and the window of a change made is ended, without the cancellation, within 30 s. Test `TestABrokenOffAcceptKeepsTheProposal`; 1 mutation red.
- **Accepting a file into a folder in the trash, and new table IDs from an agent in a reviewed place (review round 8 of T-124, N9, N10).** Accepting a file, a version or an attachment now checks in its transaction, under the lock of the folder, file or page, that it is still out of the trash; one put there since it was read leaves the proposal waiting, stale (`TestAProposedFileComesIntoNoFolderInTheTrash`). `ChooseTable` gave an agent a new ID of a table of a file in a reviewed place, which `KeepTable` already refused; a new one is refused now (`ErrReviewed`), one a person gave reads as anywhere (`TestAnAgentGivesNoNewTableIDInAReviewedPlace`). 2 mutations red. Not done: N8 (the check of title, tags, description, fields and terms against what the agent saw runs before the transaction of the door, a window of milliseconds).
- A file opened from the list of the view Files puts its path `/o/<id>` into the address, as a page does: a reload or a sent link opened the page shown before it, since the window of a file is no document of the server and the address skipped it (T-154). Back and forward step between them.
- The browser tests of a new version of a file (`TestCheckedOnMarkedVersionsAndAttachments`, `TestFilesByHand`, `TestFileNotesByHand`) wait for the upload to finish before they wait for the window: the upload is three requests, and the window reloads the folder and the file only after them, so one wait over the whole chain ran out on a loaded host with the table of the versions drawn right after.
- **The log of others to whoever only manages, and the mask of the self-disclosure (review round 5 of T-44, [docs/rights.md](docs/rights.md#the-log)).** Without `actor=` whoever only manages objects reads the entries of others on them without actor and detail (`masked`), on every page and by object; who did it is a reading by person, with a reason and an entry `log read`. The self-disclosure masks e-mail addresses and names in any case, and whatever stands where the log writes an account unless it is the person's own: an invited person who never signed in, the account in the gate, an account gone since. In the Log of the tab Rights such an entry is by "another person" (browser test `TestAManagerReadsWhatHappenedNotWhoInTheTabRights`). 18 mutations turn the tests red.
- Browser tests that checked the server after a fixed pause read it until it is as expected, within the patience of the other waits (`readUntil`): the saves of the editor while typing, an embedded address and the table tools, a block moved by a finger and a long block dragged down, a folder turned into a collection and back. Before a reload that reads what a drop or a setting left at the server, the tests wait until no request is on its way (`settled`), and an entry dropped into a collection of nav2 is waited for in nav3. Checks that something does not happen keep their pause.
- The browser test `TestTheHandleInTheEditor` reads the page from the server until the save of the editor reached it, within the patience of the other waits: the editor saves a second after a change, and a fixed pause of 1.5 s read the page before the save on a loaded host.
- An address of a file with the anchor of a hit (`/o/<id>#page=31` of a PDF, `#<sheet>!<range>` of a spreadsheet) opens the file at its page or sheet again: since the layout went into the address (T-95), the first draw of the workspace put the document of the active tab into the path before the file was in the window, and the anchor was lost on the way. The address now waits until the file is open, and keeps its anchor; the browser tests of both check the address as well.
- The menu of the kinds (/) in the editor fits in the part of the window that scrolls, not in the whole screen: on a phone it ran under the bar at the bottom and the status line. `TestNothingIsCutOffOnAPhone` at 360×740 checks it.
- The icon of the hint below the stacked collections in nav3 (T-104) had no size and took the width of the column; it is as high as its line of text now. `TestTheWorkspaceOfVariantA` checks it.
- The browser tests of many tenants (`TestTheHosterWithTheMouse`, `TestTimeTrackingInTheWorkspace`) run again since T-45: `setupWith` puts a stand-in of the gate of many tenants in front of the server, which names the tenant of each host in `Remote-Tenant` as the gate's proxy does (Chrome's extra headers are the same on every host), and the two tests take a gate's client that checks it.
- **The rights lock is held per tenant (T-126, [docs/rights.md](docs/rights.md)).** The lock of the database was per tenant already, but the turn within one instance was one for the whole process: a long change of rights in one tenant made taking a link (`UseLink`), unlocking an account (`SetLocked`) or any change of rights in another wait and fail after 30 s as busy. The turn is per tenant now; at most half the pool holds changes of rights of all tenants at once, so they still find connections for their reads. `TestTheRightsLockIsHeldPerTenant`, `TestChangesOfRightsOfManyTenantsShareTheRoom`.
- **Copies made by agents carry the hint of AI (T-128, [docs/mcp.md](docs/mcp.md#who-reads-what-an-agent-writes)).** A copy an agent made through the API, a copy in every use (ADR-22) an agent chose and **Keep a copy here** by an agent wrote content without the hint of changes by agents. Now every block of a copied page of human documentation is marked as a block the agent made, which **Take back** removes from the copy, and the block of a use carries the hint with the embedding as the text before; after reading narrower content (T-38) the mark goes along on every kind of page. A hint the original had keeps for whom and when (T-110); a person's copy adds none and ends none. `TestACopyByAnAgentCarriesTheHint`, `TestACopyInEveryUseByAnAgentCarriesTheHint`; 5 mutations turn them red.
- **Moving an attachment to the files keeps its mark (T-127, [docs/files.md](docs/files.md#attachments-of-pages)).** `db.MoveAttachment` left out the mark of an agent's upload (T-40), so an attachment an agent uploaded after reading what fewer may read lost it when it became a file; the version it becomes carries it now. `TestMovingAnAttachmentKeepsItsMark`, 1 mutation turns it red.
- The browser test `TestSwitchingModulesWithTheMouse` scrolls to the link to the page of the modules before it clicks: with Bookmarks and News the list of the modules grew, and the link stood below the view, where the click hit nothing.
- A middle click on an entry of nav3 loads the document of the tab it opens, which before stayed empty until it was opened another way (T-96).
- A redraw keeps the drawer of the settings where it was scrolled: an answer of the server or a toast drew it anew at its top, so the field about to be clicked moved away under the pointer and what was typed went elsewhere (the flake of `TestNetworkPlanSection` under load). Browser test `TestARedrawKeepsTheDrawerWhereItStood`.

- **The log and co-determination after a legal review (review of T-44, [docs/log-and-co-determination.md](docs/log-and-co-determination.md)).** The self-disclosure always gives time, action and object ID, and masks in the person's own entries too the identifiers of others, the reason of a reading and the details of objects the person may not read now (`"masked": true`, a note says the controller gives them on request and that the export is not the full answer under Art. 15). Whoever manages an object reads the log by person only with a reason, logged as `log read` like an administrator. The confirmation for logging reads says that information alone never replaces co-determination. The operator's page, in English and German, corrects the retention of the version history, § 26 BDSG, the impact assessment and the auditor in Austria, portability and the right to object in the notice, the Austrian legal basis, and adds the purposes, retention outside UnderDoc and of backups, Art. 35 (9), the month for an answer and that the export is not the full answer.
- **The statistics after a large import are a warning, and at most every 10 minutes (review of T-80, [docs/export.md](docs/export.md)).** Where they cannot be brought up to date the import holds: the web answers 201 with a warning instead of 500, a restore and the command line report it as a warning instead of a failure, and the cause is not named. An import analyzes at most once in 10 minutes per database (`analyzeEvery`), so no one with a zip of 500 pages can keep the database analyzing; one within that time says so.
- **A password in the heads of a table of two columns is found again (review of T-84, [docs/secrets.md](docs/secrets.md)).** `| Password | hunter2 |` over a delimiter was read as heads only since T-84 and let the value through. In a table of two columns whose first head names a password, the second head counts as a value (plain.PairHead), and the first still heads its column, in the editor, the API and an import alike; with more columns the heads name columns as before.
- **A header of the gate with a name of its own is named at the start (T-98 review).** With `UNDERDOC_GATE_HEADER_*` UnderDoc reads another name than `Remote-*`, which the proxy's `-Remote-*` lines do not strip; the start warns with the names the proxy must remove itself, and [docs/sign-in.md](docs/sign-in.md) says so (`TestTheStartNamesRenamedHeaders`). Without the account API, whether an account is an administrator's comes from its last sign-in alone; [docs/accounts.md](docs/accounts.md) says so now.
- **UnderDoc behind its own gate believes Caddy's fixed address alone, not its network (T-39 review).** `deploy/gate/compose.yml` took the Remote headers from the whole network UnderDoc shares with Caddy, and the gate X-Forwarded-For from the whole network it shares with Caddy: the gateway of a Docker network is the host, so any process on it reached UnderDoc through the bridge with the headers of an administrator and was one. Caddy has a fixed address in each network again (`UNDERDOC_GATE_CADDY_IP`, `UNDERDOC_EDGE_CADDY_IP`, required, without a default), both believe it with `/32` alone, and the other containers get theirs from the lower half. `scripts/check-gate.sh` sends an administrator's headers to UnderDoc beside Caddy (`TestTheBuiltInGateBelievesCaddyAlone`).
- **What the gate says of a person holds from the next request on (T-39 review).** UnderDoc kept the account it bound to a lasting ID for five minutes, and with it the groups of the last sign-in: a group the gate took away still read for up to five minutes. It binds again as soon as the gate says something else of the person than when it was bound, the groups and levels of a session, the login, name, email or kind (`TestTheGatesGroupsHoldAtOnce`).
- **The gate's client secret of a provider is a file, not a variable (T-39 review).** `deploy/gate/tinysesam.toml` reads it with `oidc_client_secret_file` from `secrets/gate/`, mounted into the gate alone; UnderDoc's key and CA moved to `secrets/underdoc/`, mounted into UnderDoc alone. The database password, `UNDERDOC_SECRET_KEY` and Caddy's DNS token stay variables in `.env`: UnderDoc and Caddy read them only so ([docs/sign-in.md](docs/sign-in.md#the-built-in-gate)).
- **The files of web tools count against the storage quota.** Neither the limit of the hoster nor that of the instance saw them; every kept version counts now (migration 110 adds what there is), and an upload or a copy of a place past the limit is refused. `TestWebToolsCountAgainstTheQuota`.
- **The description field of a page keeps what is typed when the workspace draws anew**, as the fields of a page do since T-76 and the tag field since T-101 (`data-keep`). Browser test `TestTagAndDescriptionKeepWhatIsTyped`.
- **IDs that look alike are one, or refused (review of T-22a).** A stable `id` and the `id:` of a page of a team wiki are read by NFKC, so a letter in full width, a mathematical letter, a ligature or a letter with a combining mark is the letter it looks like, for the `id` and for the links and embeddings to it; an `id` that mixes Latin with Cyrillic or Greek letters is refused and named in the import's problems. `golang.org/x/text` becomes a direct dependency. 10 mutations turn the tests red.
- **A web tool that leads its frame away before it has loaded is stopped too (T-92).** The gallery counted the loads of the frame and missed a tool that navigated before its first page was there. A small script in front of every page of a tool now says that it loaded, before any code of the tool runs. `TestAToolThatLeavesBeforeItIsShownStops`, `TestTheWatchStandsBeforeEveryScriptOfATool`.
- **A restore and a wiki import put no group inside one that is here, and a login finds one account (review of T-75).** A group goes only inside a group the same import made; inside a local group that was here already (also where the backup names it, also as the `parent` of a group of a wiki) it goes nowhere, and Skipped names it for an administrator, since its members would read what that group reads. One function (`resolveLogins`) finds the accounts of a backup for owners, groups, private notes, versions and horizons: the backup now names every account with its lasting ID of the gate (`.underdoc-accounts.json`), which finds it first and must carry the same login here; a login two accounts share, here or in the backup, names neither and is named, and `--owner` must name exactly one account. A directory at the top that the order does not name is named instead of left out silently.
- **The verifier of the gate's confirmations fetches the gate's keys the way the account API reaches the gate** (T-39): with its HTTP client, so a gate behind a CA of its own or an address set up for the client is reached there too, not by a default client of its own. Found by the contract test against the built-in gate.
- **A sign-in no longer waits for a change of rights that makes its account a reader (review of T-85).** `signInReads`
  read the account `FOR UPDATE`, which waits for the `FOR KEY SHARE` of every row a change writes for it (`read_since`,
  `group_members`); it reads it `FOR NO KEY UPDATE` now. Test `TestASignInDoesNotWaitForAChangeOfRightsThatMakesItAReader`
  (from the review); turning it back to `FOR UPDATE` makes it red. Where the lock of the rights is taken, a sign-in no
  longer settles what it sees, which waited at the key of `read_since` for the change: it only marks the account, and
  the sign-in that settles goes from the marked state (`TestASignInWithANewGroupDoesNotWaitForAChangeOfRights`).
- **A change of rights while a sign-in is unsettled gives no whole history (review of T-85).** `settleReads` read the
  rows of `read_since` alone, so a page moved into a place a marked account reads kept the whole history for it where it
  had no row. It asks `read_held` now, the function `read_since_of` holds such accounts back by (migration 070): no row
  is the moment of the change; a row from before the mark stays (`TestAChangeOfRightsWhileUnsettledGivesNoHistory`).
- **A test holds that two sign-ins of one account go one after the other (review of T-85).**
  `TestTwoSignInsOfOneAccountGoOneAfterTheOther`: without the lock of the row, the second read the mark before the first
  took it away and marked the account again.
- **A service account turned into a person beside a change of rights keeps its groups in the mark (review of T-85).**
  The mark kept no groups, so the settling took a folder a group of it denied as read before, and gave it the moment of
  the space above instead of the moment of settling (`TestAServiceAccountTurnedIntoAPersonKeepsItsGroupsInTheMark`).
- **The hourly settling of sign-ins goes on past one that fails (review of T-85).** Each account is settled in a
  transaction of its own and each job of a tenant runs on its own; a failure is told and tried again next time
  (`TestTheHourlyJobSettlesTheOthersWhenOneFails`).
- **The files of web tools stay in the content store (B-18).** The daily sweep removed every file of a web tool a day after its upload, since only files and attachments counted as users of a blob; a file of the same content being deleted took it as well. The cleaning now reads every column that names blobs from one list (`blob_refs.go`), and a test fails for a new column of a blob, a hash or JSON that is not sorted. Files lost before come back only from a backup.
- **What is typed into the fields of a page stays while its settings are open (T-76).** When an answer of the server drew the workspace anew, as the versions do a moment after the settings open, the fields of the page were built again from what is kept, and what was typed and not saved yet was gone. They keep their value and the focus now, also the number field `plus`. The tests no longer need their wait for the versions after opening the settings (`openSettings`, obsolete since B-9 for clicks).
- **The browser tests' Chrome talks to nothing of the desktop it runs on (T-73, T-77).** On a loaded desktop `Page.navigate` now and then got no answer for 30 s while the test server never saw the request: a headless Chrome asks the session bus for the desktop portal, the keyring and more and holds its requests until they answer (a mute portal alone holds a navigation for more than 30 s); it connects to the system bus, the accessibility bus and the display as well, and stops when one of them does not answer. Chrome was the one that hung, not the test server. The tests now start it without them; with each of them silent, a test fails after 30 s without the fix and passes with it.
- **Copies keep the marks of agent writes (T-110).** A copy dropped the marks *after reading what fewer may read* of attachments and of file versions, and the hints of changes by agents of a page, so copying took them away. They go with the copy now; the hint of a copied block names for whom the agent worked and when it did (migration 074), the block being new there. `TestCopyKeepsTheMarksOfAgents` and `TestCopyKeepsTheMarkOfAFileVersion`; 8 mutations turn them red.
- **Copies of a file carry its notes and summary (T-86).** `db.Copy` made copies of files without them, on their own and within a copied folder; the copy now has notes, summary, AI mark and the version the summary was written for, changed by who copied. A field an import keeps in its record is not copied. `TestCopyCarriesTheNotesOfFiles`, red without the change; 4 more mutations turn it red.
- **Copying a page carries its fields (T-79).** `db.Copy` kept category, by, plus, status and the network plan files of no copy; the copy of a page and of the pages below it now holds them, the plan naming the same files. `TestCopyCarriesThePageFields`, red without the change.
- **The Samba companion and the T-1 image build again: Samba 4.25.4, LibreOffice 26.8.4.** Debian trixie-backports keeps only the newest version of a package and dropped 4.25.3 and 26.8.3.1, so the pins of `deploy/samba/Dockerfile` and `scripts/t1/Dockerfile.libreoffice` no longer installed.
- **LibreOffice opens the ODS downloads (T-83).** Every ODS gridport wrote was refused by LibreOffice ("general input/output error"): its `mimetype` entry had a data descriptor and an extra field, as Go's `zip.Writer.CreateHeader` writes a stored entry. It is now written raw with its sizes in the local header (ODF 1.3, part 2, 3.3), held by `TestODSMimetypeFirstAndPlain`. A fraction format shows a whole number of zero as `0` and drops the minus of what rounds to zero (`# ?/?`: `0`, not `0 0/1` or `-0 0/1`), as Excel and LibreOffice show it.
- **The folder page no longer drops its connection without a database (web tools, T-60).** The gallery of web tools asked `GET /api/places/<id>/tools` for every collection and folder, also for a folder of the folder source, and that handler and `GET /api/tools/<id>` called the database without asking whether there is one: on the folder source alone the server panicked and the browser saw `ERR_EMPTY_RESPONSE` (`TestEveryPageIsClean`, folder). Both now answer 501 without a database, as the rest of the API does, and the gallery asks only for places of the database. `TestEveryRouteWithoutTheDatabase` asks every route registered, with an ID of the database and one of the folder source, as a signed-in administrator without a database: no panic and no error of the server; it found these two and no other. **The answer of the gallery no longer draws the whole workspace anew:** it came at any time after the overview was drawn, and the redraw took the focus and what was being typed (the new name in the settings of the overview; `TestSettingsInTheOverview` failed 2 of 10 times, 0 of 10 with the fix); it now fills only the slot of the gallery (`TestTheGalleryKeepsWhatIsTyped`).
- **Only a link that lends reading gives its history when its maker reads more (review by the team server, N25).** The way of M8 asked, for whoever took links of the maker on an object, the choice of the first of them, also of one that had expired or only shows (read): with an expired link that gave the whole history and a live one that says no, the taker got the whole history. It now asks only live links to comment or edit, as the query above it and `object_decide` do. `TestOnlyTheLinkThatLendsGivesHistoryWhenItsMakerReadsMore` (expired, read) is red without the fix; 2 mutations turn it red. [docs/web-tools.md](docs/web-tools.md) says that a tool is one page: the stop when its frame loads a second page hits a second HTML page of the tool itself too, since the address of a frame without an origin of its own cannot be read.
- **`TestSearchLearningIsNoOracle` no longer finds an account in the version of an asset (B-16).** It looked for the id `1003` anywhere in the administrator's page, and the hash of the release in `?v=` of the asset links held those digits (`1c2651003392`: red in 8 of 8 runs). The page is now checked without the versions of its assets, everything else of it as before; `TestWithoutAssetVersionsKeepsWhatNamesSomeone` shows that an id elsewhere (text, attribute, another link, after the version) stays. With the release hash forced to `1c2651003392` the test is green, without the fix red; 3 mutations of the filter turn the tests red.
- **Moves and copies by agents stay fast at 10,000 accounts (T-71).** Their checks compared two lists of readers with `<@`, which for arrays compares every entry of the one with the entries of the other: at 10,000 accounts one comparison of two full lists took about 0.3 s, and an agent's copy of a folder with 20 pages carrying entries of their own 9.4 s (0.33 s at 2,000). A new function `readers_within` compares them by a set difference (migration 057): the same copy takes 0.4 to 0.8 s, a copy without own entries 49 to 69 ms instead of 357 ms. `TestReadersWithinIsContainment` holds it to `<@` for 300 random lists; 5 mutations (the function and each of the three checks) turn the tests red. `TestMeasureAgentCopies` measures the copy with own entries too.
- **The readers an agent is told name those in nested groups by their group (T-69).** `ReadersOf` counted for a group with an entry of read only its direct members, so whoever read through a group inside it showed as "N more persons". Where the entry holds for subgroups, the members of the groups inside it at any depth, those taken over from the sign-in included, now count for it, each once; not through an archived group and not where the entry holds for the group itself only, as `object_readers` decides. `TestReadersOfNamesNestedReadersByTheirGroup`; 5 mutations turn it red.
- **A test PostgreSQL holds nothing of the run that started it (T-70).** The throwaway server of the database tests (`internal/db/pgtest`) got every descriptor the test binary had inherited without close-on-exec, such as the lock of a suite run under `flock 9>lock`. When a test binary was killed, its server lived on until the next start swept it away, and with it the lock: once for 35 minutes. Inherited descriptors are now marked close-on-exec before the server starts, so pg_ctl and the server get only standard input, output and error; a test kills a binary that started a server under a lock and takes the lock again.
- **Escape and other keys draw at once again while or right after the mouse is pressed (follow-up of B-9).** The hold of B-9 held back every redraw not asked for by the pointer until a timer started at the release of the mouse had run. A key is pressed on purpose, but its redraw waited too: Escape while dragging an entry left it where it was dragged (`TestDragOpensAGapAndNests`, now and then), Escape right after a click with Shift left the selection on screen (`TestSelectSeveralAndMove`, every time); the timer came about 10 ms after a click the browser test sends. A redraw asked for by a key now draws at once, and the hold ends with the click of the mouse itself (`detail` counts the clicks; one from a key or a script ends none), so an answer of the server right after a click draws at once too. A redraw held back still draws through the timer after the click is handled. `TestARedrawAfterTheClickOrByAKeyDrawsAtOnce` sends the events in the page and asks for the redraw in the same task (3 mutations); the 38 browser tests of navigation, dragging and clicks ran green.
- **A redraw in the background no longer swallows a click (B-9).** The workspace draws itself anew by replacing its elements; an answer of the server, a timer or a field losing the focus that drew between the press and the release of the mouse took the pressed button away, and the browser sent no click (for example right after opening the settings, while the versions load). While a button is held, such a redraw now waits until the click is handled and then draws once with the state of then; one the pointer asks for itself (dragging a grip or a tab, the click) draws at once. `TestABackgroundRedrawKeepsTheClick` forces the redraw between press and release, `TestARedrawHeldBackByAPressComes` holds that the held redraw comes and a drag still draws.
- **A move meanwhile is told by its code, not its words (review of B-15 by the team server).** The 409 of a move or reordering of something moved elsewhere meanwhile carries `"code": "moved_elsewhere"`, and the browser reads it instead of matching the English text. `TestAReorderFromAStaleViewThroughTheAPIAndMCP`, browser `TestAReorderFromAStaleViewIsNoMoveBack` (3× green); 3 mutations red.
- **The browser test holds on a loaded host (two findings of 2026-12-14).** (1) The drag of the browser tests waited a fixed 150 ms for the entries to slide 140 ms, after the lift and before its check; on a loaded host the slide ended later, and `TestPrivateListsSortWithAGap` saw the next list still over the gap (and `TestDividersInNav2`, `TestSelectSeveralAndMove` aimed at an entry still on its way). It now waits until the page has no running slide (`slid`). `UNDERDOC_BROWSERTEST_ANIMATION_SLOWDOWN` plays the animations of the page slower, as a starved renderer does, to try it. (2) The browser test ran as one package of 430 to 540 s against the 10 minutes of `go test`; `scripts/browser-test.sh` builds it once and runs it in parts of at most 40 tests, one after the other, each with its own limit of 10 minutes, so a new test adds a part instead of eating the margin.
- **The answer to `from` tells a reader nothing, and the browser tells each 409 as it is (follow-up of B-15, N15–N17 of the team server).** A move whose `from` did not match answered 409 before the right to move was checked, so a reader of the page learned whether it lay in a place they may not read; now only whoever may reorder it (write) hears 409, anyone else is refused as for any move, through the API and MCP. The browser shows *Someone moved it meanwhile* only for that answer and the server's words for any other 409 (try again, a file open over Samba). MCP `move` takes `from: "top"` for the top of the workspace. Mutations: 409 before the right (database, API, MCP), every 409 told as a move, `top` refused: each turns a test red.
- **A password typed as text is refused on the API and MCP too (T-49).** The editor's rule moved into a shared package (`internal/plain`, the port of `plain.js` with all its cases; the import of a team wiki uses it as well). A block written with a key, an app password or OAuth (`POST /api/pages/<id>/blocks`, `PUT …/blocks/<block>`) and MCP `write`, `replace` and `create_page` refuse a value that looks like a password and is new in its block (422 in the API), naming block and line, never the value; `plain` names values that are none, as the editor's "It is not a password" does. A person in the browser is asked by the editor, as before. Docs: [docs/secrets.md](docs/secrets.md), [docs/mcp.md](docs/mcp.md). Mutations (13): no check in the API (add, edit), in MCP (write, replace, create_page), stored values asked again, `plain` ignored, a person in the browser checked too, comments, placeholders, tables and inline code of the rule, the import's use of it: each turns a test red.
- **A reordering from a stale view no longer moves a page back (B-15).** If a page was moved elsewhere before a reordering from a browser that still showed it in the old place arrived, the request counted as a move back. `POST /api/objects/<id>/move` takes `from`, where the caller saw it (`db.MoveSeen`), and answers 409 (`ErrMovedElsewhere`) when it lies elsewhere; the browser sends it with every drop and sort and says the entry was moved meanwhile, MCP `move` takes `from` too. Without `from` the API moves as before, so existing clients keep working ([docs/rights.md](docs/rights.md#known-limits)). Mutations: the database, the API, MCP, the sort and the drop of the browser without `from`: each turns a test red (browser test 3× green).
- **Checking an action no longer grows with the tenant (found by T-54).** `mayDo` read the decision in a subquery that the planner pulled up, so the title of where it was found called `object_decide` again for each object of the tenant: with 4,000 objects every check took 2.4 s, a move 4.8 s (now 14 ms), a deletion of 10,000 objects 29 s (now 13 s). A fence (`OFFSET 0`) keeps the decision to one call. `TestCheckingAnActionDoesNotGrowWithTheTenant` compares it with `object_may` of the same object; without the fence it is red.
- **Moves wait only for the spaces they touch (T-54).** A deletion held the lock of moves of the whole tenant through all its rounds: while a space of 10,000 objects was deleted, every move of the tenant waited 13 s. A move now takes the lock of the space of what moves and of the space it goes into, in the order of their IDs, a deletion the lock of its space, each with the lock of the tenant shared; repairing the trash takes the tenant's alone. One whose object went into another space meanwhile takes that space and decides again. Measured: moves in another space during the deletion of 10,000 objects 48 ms at most, of 50,000 objects 242 ms. Docs: [docs/rights.md](docs/rights.md#known-limits). Tests with held parallel transactions (`internal/db/space_locks_test.go`): a move elsewhere does not wait, a move into and out of the space does, opposite moves do not deadlock, a move and a deletion follow their object into another space, a repair waits; 9 mutations turn them red.
- **Something alive in the trash is a warning, told once (T-53).** The trash emptying itself logged the same objects every hour as `emptying the trash failed`. It now logs a warning of its own (`WARN`, with the tenant, the objects and the way to repair them) once per tenant and set of objects, again only when the set changes or comes back after a repair; other failures stay errors (`db.KeepTrash`, `AliveInTrash.Tenant`). Mutations: telling every run, not forgetting a repaired tenant, the warning as an error: each turns a test red.
- **What deletions before B-13 left alive in the trash is repaired (T-52).** An administrator sees it at `/admin/trash` (linked from Profile, Storage and backup) and puts it into the trash with one button; `underdoc trash [--tenant <id>] repair [--dry-run]` does the same on the command line (`db.Orphans`, `db.RepairOrphans`). Each object goes with everything alive below it, as deleted by whoever deleted its place and *now*, not at its place's moment, whose 30 days would be over before its owner saw it; the log keeps each (`into the trash after its place`). The repair takes the lock of moves, holds the place `FOR SHARE` (a restore of it at the same moment comes first) and the tree round by round, as a deletion does. Not done in a migration: one implementation, under the locks of a deletion, with the person in the log. Docs: [docs/rights.md](docs/rights.md). Mutations: the place's moment instead of now, the owner instead of the deleter, no `FOR SHARE` on the place, no rounds, no log: each turns a test red.
- **The readers of an object are decided for every account at once (B-14).** `object_readers` asked `object_decide` once per account: 0.5 s per object at 2000 accounts and 2.3 s at 10 000, so an agent's search with 20 hits took 10 s to keep its reads, 31 s at 5000 and 47 s at 10 000. It now walks up from the object once and decides for all accounts in one query by the rules of the one check (migration 051), each link that lends reading once for its maker however many took it (review by the team server, N14), without the JIT compiler (which spent 0.8 s per call at 10 000 accounts); the checks of moves and copies by agents compare these sets instead of deciding per account, and whether every person reads an object and which groups read it are counted without comparing every account with every reader. Measured with EXPLAIN ANALYZE (`go test -tags measure`): one object 3 ms at 2000, 6 ms at 5000, 9 ms at 10 000 accounts; the reads of a search with 20 hits 35 ms, 84 ms and 0.29 s; an agent's copy of 20 pages at 2000 accounts 0.4 s instead of 1.8 s. Nothing is cached, so no change of rights meets an old answer. `TestReadersAreDecidedAsForEachAccount` holds the new function to `object_decide` for every account and object of 24 randomly built trees, `TestReadersInTheCorners` where they rarely go, `TestReadersOfCountsTheMembersWhoRead` the groups an agent is told; 45 mutations turn them or the tests of agents red.
- **A deletion takes what comes in below it at the same moment (follow-up of B-12).** A deletion read the tree below its object as its statement began and locked only the object: a page made below at that moment, or moved into the tree, stayed alive below something in the trash, unseen by any tree and never checked whether the deleter may delete it. Since the parent is `ON DELETE RESTRICT`, the trash of the whole tenant then never emptied itself again (`23503` every hour), and deleting the folder for good took the living page with it, unseen. Now a deletion takes the lock of moves, as a move does, and locks everything alive below from the top down, round by round (`holdTree`), before it checks; making something holds its place `FOR SHARE` and finds it deleted (404). The trash emptying itself takes everything else and logs the objects alive there with the tenant (`db.AliveInTrash`); deleting for good and emptying the trash leave them (409 in the API). A deletion that meets a deadlock answers 409 *try again*. Docs: [docs/rights.md](docs/rights.md#known-limits). Tests with real parallel transactions (`internal/db/delete_race_test.go`); mutations: no `FOR SHARE` (or only `FOR KEY SHARE`) on the place, no rounds, no lock of moves, the rounds by ID instead of top down, the trash not leaving what holds, deleting for good not looking for anything alive, the API not mapping it: each turns a test red.
- **MCP says "try again" and "moved elsewhere meanwhile" (follow-up of B-12).** A move or reordering that met another change answered the agent "Internal error" and logged an error; now the agent reads what happened and how to go on, and nothing is logged. Mutation: without the case the new test is red.
- **A move decides on where it goes as that place lies when the move is made (B-12).** `db.Move` decided create where it goes, whether that is something private, and whether an agent widens the readers (B-5) on the way up from there as read before its transaction, and only read the parent of the moved object again. A page moved into a folder that went into its owner's private notes at the same moment landed there with its grants and links and without the check for something of someone else below; an agent moving a private page into a folder that left the private notes for a space at that moment published it. The move now reads the way up from where it goes again under the lock of moves and decides again when it changed (at most three rounds, then `409` try again), and a place deleted meanwhile is gone (`404`) instead of taking the object into the trash with nothing to show it. A reordering that finds its object moved away answers `409` (`db.ErrMovedElsewhere`) instead of moving it back: done again it was a move back nobody asked for, which undid the other move where the person may write in both places. [docs/rights.md](docs/rights.md#known-limits) now says that the mark of a re-upload by an agent (T-40) is a help against exact copies, not a lock, and counts the version of the last read only. Tests in `internal/db/review_b12_test.go` with held parallel transactions, both directions; 4 mutations turn them red.
- **The browser test of the editor no longer reads the live preview before the page is parsed.** CodeMirror parses a first slice of 20 ms when the editor opens and the rest in the background; on a loaded host a code block or a table further down stays plain lines for a moment, and `TestTheEditorRoundTripChangesNothing` read the marker line inside a code block as a marker shown as text (3 of 40 runs red on two loaded cores). The editor now tells whether the whole page is parsed (`parsed`, from `syntaxTreeAvailable`), and `openEditing` waits for it, so every editor test starts from a fully drawn preview. Under the same load 0 of 88 runs are red; with `parsed` always true, 1 of 48 is red again, and a marker left unhidden still turns the test red.
- **A collection of Files nobody shared no longer comes back open to the whole tenant after a backup (B-11).** The export of the files wrote no `access` for a root that grants the tenant nothing, and the import reads a root without a level as an export from before ADR-29 (edit, docs/rights.md), so `underdoc export` and `underdoc import --files` opened such a collection to everyone. `db.AllFiles` now writes `access: none` there, as the export of the documents does for its collections; old exports keep their meaning. `TestBackupOfTheFiles` asks for `none` and checks that bob does not read the collection after the import; without the fix both fail.
- **`scripts/check.sh` is green again after B-10 part 1 (#270):** impacket of the test stage of the Samba companion was installed without a pin, which `tests/test_renovate.py` refuses (nothing would watch it). It is pinned now as `ARG IMPACKET_VERSION` (trixie itself), read by a Renovate manager of its own (`debian_13/python3-impacket`); the test checks that manager and pin, with four more mutations.
- **The sprint lane no longer runs the search tests without engines.** The pre-push hook of a sprint PR runs `go test` of the changed packages before `scripts/check.sh` has started Meilisearch and OpenSearch, so `internal/search/...` and `internal/web` failed with "is not set". `scripts/check.sh` now names them in `GO_PRUEF_OHNE_TEST` (kit 0.98.0): the hook only compiles their tests and says loudly that they were not run; the full suite in the closing PR runs them with the engines. Takes effect with the next kit sync.
- **A transfer of ownership reads the owner under the lock of the rights (B-10).** `TransferOwner` checked the owner before it waited for the lock, so two transfers at once by the owner both went through, and an administrator's transfer gave edit to the owner of before the one that had just finished. The owner is read again under the lock (`FOR UPDATE`): the second transfer is refused, and the former owner who keeps edit is the one who owned the object then (`TestTwoTransfersOfOwnershipAtOnce`, real parallel transactions).
- **A change of rights waits 30 seconds at most (B-10).** The mutex of the process and the lock of the database (T-15) waited without end and without the request's context. Both now give up when the context ends or after 30 seconds (`lock_timeout` for the lock of the database only); the change is refused as busy, the web answers `503` with `Retry-After` and nothing of it is made (`TestAChangeOfRightsWaitsOnlySoLong`, `TestABusyChangeOfRightsSaysSo`).
- **The Samba companion builds again: Samba 4.25.2.** Debian moved trixie-backports from 4.24.8 to 4.25.2 on 2026-12-08 and dropped 4.24.8, so `apt-get install samba=2:4.24.8…` failed and every full CI run was red (`scripts/check-samba.sh`). `ARG SAMBA_VERSION` is now `2:4.25.2+dfsg-1~bpo13+1` in all three stages; the docs name 4.25. Renovate had not raised it yet: its daily run on 2026-12-08 found no newer version (repology lagged behind the archive); a dry run today proposes exactly this update.

- **A nightly-repeat pass no longer displaces the push run of `ci.yml` on main.** nightly-repeat calls `ci.yml` as a reusable workflow, where `github.ref` is the caller's ref too, so both shared the group `ci-refs/heads/main`. GitHub keeps one pending run per group even with `cancel-in-progress: false`, and the second pass replaced the waiting push run, which ended `cancelled` without a job (UnderDoc, 2026-11-26). The group now starts with `github.workflow`, so the nightly passes and the push run wait in separate groups. The repokit check (`wiederholung.warnungen`) no longer warns; with the old group it warns again.

- The LibreOffice pin of the T-1 measurement image no longer ages: a second Renovate regex manager (`.github/renovate.json`) raises `ARG LO_VERSION` of `scripts/t1/Dockerfile.libreoffice` daily (repology `debian_13_backports/libreoffice`, versioning deb), the same way as the Samba pin, because Debian backports drop the old version the day a new one lands and the nightly T-1 acceptance would break. `scripts/check-t1-image.sh` in the PR CI accepts the update. `tests/test_renovate.py` covers the pattern and the file, 5 more mutations turn it red; a Renovate dry run on an old pin proposes the current version.

### Security

- **The text a browser reads of a file belongs to that file (review round 8, M14).** Every text of a file was kept by its bytes (`file_texts`), and `PUT /api/files/<id>/text` checked the right to change the file it named only: whoever only read a file, or an agent kept out of a reviewed place (directly it got `ErrReviewed`), uploaded the same bytes where they may write, gave that copy a text, and the other file showed it at once, in its texts, in the search, through MCP and for the AI, with no proposal. The browser's text is now kept by the file and the bytes of its version (`file_browser_texts`, migration 134): a version brought back with those bytes shows it again, a copy of the file takes it along, the digest of a move into a reviewed place counts it, and it goes with the file or its last version with those bytes. Attachments have the server's texts alone. What the server reads (server, OCR, AI) stays kept by the bytes, since it comes from them; a person can no longer give one (`SaveFileText` takes the browser's source alone). Every reader goes through one function (`file_texts_of`, `file_text_best` for the sources of AI answers). The migration keeps a browser text where exactly one file holds its bytes and its author uploaded that version; the others are dropped, which the next browser reading the file gives again. Tests `TestTheTextOfAReviewedFileIsNotSetThroughACopy` (agent and reader), `TestAnAgentSetsNoTextOfAReviewedFileOverREST`, `TestAnAttachmentHasNoBrowserTextOfAFile`, `TestTheBrowserTextGoesWithItsFile`, `TestAMoveIntoAReviewedPlaceSeesTheTextOfAFile`, `TestMigration134KeepsTheBrowserTextOfItsUploader` (two tenants); 11 mutations red.
- **A file an agent proposes takes room while it waits (review round 8 of T-124, M13).** An upload into a reviewed folder became a proposal and left `uploads`, and the quota of the root and the quota of the whole tenant (`UNDERDOC_FILES_QUOTA`, `Limits.Tenant`) counted proposals nowhere: each next upload fit again, so an agent, one steered by a prompt too, filled the disk past both, bounded only by the storage the hoster set. The bytes of waiting proposals of files, versions and attachments now count in both (`used`, `tenantUsed`), in one statement with the uploads, so an upload turning into a proposal is never on neither side; taking one back frees its room, and accepting does not count it twice. The view Files and Samba show the room with it. Tests `TestAWaitingProposalTakesRoom` (quota of the root and of the tenant), `TestTheRoomOfARootCountsWaitingProposals`; 2 mutations red.
- **The roles of an invitation are asked of the gate before each invitation, not only at the start (T-158, review round 6, N3).** Where the levels follow the gate's permissions (`UNDERDOC_GATE_PERMISSIONS=on`), UnderDoc asks the gate's role API right before it has the gate make an account whether a role of `UNDERDOC_ACCOUNTS_ROLES` carries `underdoc.administer`, `underdoc.accounts` or `underdoc.audit`. A permission the operator gave such a role after the start refuses the invitation (409, naming the role and the permission), a role API that does not answer refuses it as well (502, fail closed); neither reaches the gate's account API, and each is a warning in the server's log and an entry `invitation refused` in the audit log. Before, every invitation until the next start made administrators or auditors. No cache: an invitation is rare and a write to the gate anyway, a cache would only keep the window open. The start and the invitation call the same check (`web.CheckInviteRoles`). Test `TestTheRolesAreAskedBeforeEachInvitation`; 3 mutations red (no check before the invitation, its error ignored, the auditor's permission left out).
- **One cache of the gate's key set for all tenants (T-159, review round 6, N4).** In signed mode with many tenants each host's client of the gate fetched the identity key set on its own: N fetches per freshness window, and up to N for each token with an unknown kid. They now fetch through one cache of `UNDERDOC_GATE_JWKS_URL`, while each host keeps its own issuer, audience and `ts_tenant`. A host that asks again with the newest set in hand met an unknown kid and goes to the gate, so a rotated key counts at the next fetch the client allows (about ten seconds at most); a dropped key can count up to a minute longer, since the client keeps a set at least 60 s; a stale set is fetched again, and a failed fetch is passed on, never answered with the old set. Tests `TestOneKeySetForAllTenants` (twenty tenants at once, one fetch; tokens of acme and of main refused at globex's host by issuer, audience and tenant with the cache warm), `TestTheKeyShareFollowsTheGate`; 5 mutations red (no shared transport, always from the cache, the old set past its freshness, one client for all hosts, one issuer for all tenants).
- **Signed mode is the default, and header mode starts only with the proxy's addresses (T-117, review round 6).** Without `UNDERDOC_GATE_MODE` UnderDoc believes the gate's Remote headers only with the identity token the gate signed for them, and the start stops with the settings named where `UNDERDOC_GATE_ISSUER`, `UNDERDOC_GATE_AUDIENCE` (one tenant) or `UNDERDOC_GATE_JWKS_URL`/`UNDERDOC_GATE_KEYS` are missing, also for `account.NewGate` with no mode. `UNDERDOC_GATE_MODE=header` is there by name alone, and without `UNDERDOC_GATE_PROXIES` the start stops instead of warning: anybody reaching UnderDoc beside the proxy would have been whoever their headers named. Signed mode without the proxy's addresses warns where UnderDoc listens beyond loopback, since a token copied from a request could be replayed until it expires. [docs/sign-in.md](docs/sign-in.md#signed-mode) now says how long a token lives (the gate's `identity_token_ttl_sec`, 60 s by default, at most 300 s) instead of "at most a minute", and how long the client keeps the identity keys. `scripts/check-image.sh` sees the image refuse to start without the gate's keys, and runs the rest in header mode behind the bridge's gateway; the README's way to try it names header mode on loopback. Tests `TestGateSignedByDefault`, `TestTheStartTakesSignedModeByDefault`, `TestTheStartWarnsOfReplayBeyondLoopback`.
- **No invitation makes an auditor (T-131, T-44, review round 6).** The auditor's role (`UNDERDOC_AUDIT_ROLE`) on `UNDERDOC_ACCOUNTS_ROLES`, or a role there that carries `underdoc.audit` in the gate (`UNDERDOC_GATE_PERMISSIONS=on`), stops the start as the roles of administrators do: an auditor reads the audit log of every person, so the role is given to each auditor in the gate, never through the allowlist ([docs/accounts.md](docs/accounts.md)).
- **The chain of the audit keeps a time of its own (M12, migration 126).** The trigger stamps each entry of the class audit when it joins the chain (`chained_at`, the clock of the database at the commit, never before the place before, also when the clock goes back), and the hash covers it. The retention of the class and the walk count the age from it instead of from the time of the entry, which whoever writes it sets: an entry dated back can no longer stand in for young entries deleted and folded behind it, also one that was there before the head was kept (the limit the head alone left), and an imported entry dated back no longer ages away at once but stays for the days of the class from when it joined. The walk names a time of the chain that goes back. Migration 126 gives what is in the chain the newest own time up to each place and makes every hash anew. Tests `TestAnEntryDatedBackBeforeTheHeadKeptHidesNothing` (turned round from the limit), `TestAnEntryDatedBackAgesFromItsTimeOfTheChain`, `TestTheTimeOfTheChainNeverGoesBackWhenTheClockDoes`, `TestTheChainBeforeItsTimeIsMadeAnew`, the fold attacks now found by the walk alone, and the load test with the retention of the seeded chain; 7 mutations red (retention by own time, age of the anchor and of a place left by own time, no check of going back, the trigger following the clock back, the hash without the time of the chain, no word of a missing time).
- **A head kept outside shows a chain of the audit folded over young entries (review round 7 of T-134, M12; N6).** With the rights of the application, every entry of the class audit, those younger than any retention too, could be deleted and folded into the anchor with one place dated back after them (written dated back, or a fresh entry set back with the head matched), and `underdoc log check` found nothing: the anchor keeps only the time of its last place. `underdoc log [--tenant <id>] check --head <seq>:<hash>` now takes the head an earlier check named (printed as `head <seq>:<hash>`): that place must still be there with that hash, alive, left by the retention or as the anchor itself; past the head of the chain it was cut off or the chain written anew, folded into the anchor it was deleted outside the retention (a head is compared within 30 days). docs/rights.md and the operator page ask to compare at least every 30 days and to keep each new head only after a green check. Taking the rights away from the pool does not hold: a pool stepped down from a superuser leaves `underdoc_app` with `RESET ROLE` or `set_config('role', …)`, and the recommended owner of the tables is the pool itself (ADR-41, known limit). A tenant that does not exist is now an error (`log --tenant <typo> check` exited 0). Tests `TestAHeadKeptOutsideShowsAFoldThatHidesYoungDeletions` (both ways and the head kept after the fresh entry), `TestAHeadKeptOutside` (eight breaks, five heads that hold), `TestParseChainHead`, `TestARestoreHoldsTheHeadKeptBeforeIt` (pg_dump and pg_restore), `TestTwoRetentionsAtOnceKeepTheChainWhole` (K19: red without the lock on the row of the chain), `TestTheChainUnderLoadHoldsTheHeadsKept`, `TestLogCheck`; 11 mutations red.
- **A sign-in beside a change of rights is settled (T-85, G14 from T-67).** A sign-in takes the lock of the rights only where it is free, so a change of rights holding it and the sign-in did not see each other: an entry given at that very moment to a group the sign-in names newly, to the whole tenant at a first sign-in, or a deny of a group it no longer names taken back, made a reader nobody settled, who read the whole history. Such a sign-in now still never waits, but marks its account unsettled with what it was before (migration 069): while marked, the account and whoever took one of its links see no versions from before now (owners and managers all, as ever); the next sign-in that finds the lock free, or the hourly job of the trash, settles it from that state to what holds then, with the moment of settling, and the door binds an unsettled account again at its next request. `TestASignInBesideAChangeOfRightsIsSettled` (a real change of rights held at its commit beside a real sign-in: a group joined, a first sign-in, a denying group left, a service account turned into a person), `TestAnUnsettledAccountIsHeldBack`, `TestAnUnsettledAccountIsBoundAgain`; 11 mutations red; one more (settling without the flag of a service account turned into a person) stays green, since the levels of the entries for the tenant cover what it adds. Found beside it and closed the same way: **taking a link and an unlock** settled without the lock of the rights, so a change of rights in another instance at the same moment was missed (they wait for it now), and **Remove from my groups** (the lock of a group admin) settled nothing at all, so leaving a group that denies opened its whole history (it settles as a leave now). `TestChangesOfAnAccountBesideAChangeOfRights`, `TestALockByAGroupAdminSettlesWhatItOpens`; 4 mutations red. A move and a restore from the trash beside a change of entries or a join wait for it through the way up they hold (`TestAMoveBesideAChangeOfRights`, `TestAMoveBesideAJoin`, `TestARestoreBesideAJoin`).
- **Whoever took a link begins anew when its maker reads more (review of sprint "Gross" by the team server, M8).** A link lends what its maker may read and share, but a change of the maker's own account (a group left that denied a page below the object of the link, a sign-in without such a group, an unlock, a service account turned into a person) settled the horizon of the maker alone: the page had no row of its own, the lookup found the row of the space from when the link was taken, and whoever took it saw the versions written in between. Every such change now also settles, set-based like any change of readers, whoever took a living link of the account, below the objects of its links down to where the inheritance is broken, with what the link gives a later reader. The model of the horizon (`TestReadSinceFollowsAModel`) now lets links be made by the accounts whose rights its steps change, and those steps pick the makers of links half of the time; it found the gap at seed 6, 41 and 44. Tests `TestWhoTookALinkBeginsAnewWhenItsMakerReadsMore` (four ways) and `TestWhoTookALinkGetsItsHistoryWhenItsMakerReadsMore`; 2 mutations red.
- **A no kept on a link holds without its maker managing (review by the team server, N21).** Whether a later reader gets the history through a link asked whether its maker still manages the object for yes and no alike; a no only narrows, so it now always holds, and the setting of the tenant no longer gives the history where the maker said no. Test `TestANoOnALinkHoldsWithoutManaging`; 1 mutation red.
- **The export of the rights no longer makes a group admin a member (review of sprint "Gross" by the team server, M9).** An admin of a local group need not be in it, but the export wrote every admin as a leader, and the import makes a leader admin and member: whoever only administered a group read everything of it after a round trip. Only admins who are in the group are leaders now; the others are named (*administers it without being in it, which the file cannot say; left out*). Case in `TestWikiRightsNarrower`; 1 mutation red.
- **Web tools: no dialogs of the browser, an honest word on what a tool can send, and a tool that leaves its page stops (review of sprint "Gross" by the team server, N23).** The sandbox keeps a tool from the session, but not from leading its own frame elsewhere with data in the address, nor from WebRTC; docs/web-tools.md and the hint of the gallery promised that it loads nothing from anywhere. They now say what holds: a tool reads nothing of your session, but what you type into it can leave it. `allow-modals` is gone from the policy and the frame, so a tool cannot ask for a password in a prompt that looks like the browser's (no tool of UnderDoc used one). When the frame of a running tool loads a second page, the gallery stops it and says so; one that leaves before its first page has loaded is not caught, which the docs say. Browser tests `TestWebToolRunsInASandbox` (a prompt gets null) and `TestAToolThatLeavesItsFrameStops` (holds the limit: the request with what was typed goes out), each 3× green; 3 mutations red.
- **Earlier versions of a web tool hold to the horizon (review by the team server, N24).** Every reader of a place got all versions of its tools; an earlier one may hold what was taken out before the place was opened to them. Like the versions of a page or a file, they now see those made since they began to read the place, the newest always; owner and managers all. Test `TestWebToolVersionsHoldToTheHorizon`; 1 mutation red.
- **A sign-in that loses a deadlock is made again (review of T-48 by the team server, N19).** Since a sign-in with new groups widens, it updates objects and could lose a deadlock (40P01) to a large deletion or a move at the same moment, and the sign-in failed. `BindGate` and `SeeAccount` now make it again, up to three times; a fourth is told. `TestASignInLosingADeadlockIsMadeAgain` (a trigger fails the update as PostgreSQL does); 5 mutations red.
- **The group dialog says where the old versions go along (review of T-48 by the team server, N18).** The box reads *Give the old versions along, where you manage them*: the wish holds per object only where the person sees its whole history. Browser test `TestTheTabRights` (3× green); 1 mutation red.
- **Groups of the sign-in move the horizon (review of T-48 by the team server).** With single sign-on, a group the gate names is the most common way to more readers, also at the first sign-in of a new account, and it set no horizon. `BindGate` and `SeeAccount` now compare the groups a sign-in names with those before: a group named newly widens what it allows reading (not for a service account), one no longer named widens what it denied, without the history. A sign-in naming the same groups does nothing more; the lock of the rights is taken only where it is free (`pg_try_advisory_xact_lock`), so a sign-in never waits or fails as busy and widens all the same. `TestGroupsOfTheSignInMoveTheHorizon`, `TestASignInWidensWhileTheRightsAreLocked`; 8 mutations red. `docs/rights.md` no longer says a new account is never a horizon: that holds for an entry of the whole tenant only.
- **Leaving a group that denies reading moves the horizon (review of T-48 by the team server, M7).** A person taken out of a group whose deny kept them from a space everyone else reads read every old version of it, as a group taken out of such a group did for its persons: `SetMember` and `SetSubgroup` taking out only deleted the row. They now widen the objects with a deny of reading of the group (or of a group it is inside, for subgroups) under the lock of the rights, in the transaction of the change; leaving a group that only allows moves nothing. `TestLeavingAGroupThatDeniesMovesTheHorizon`; 5 mutations red.
- **The marks of re-uploaded versions and attachments are covered in the browser (T-50, T-47).** The mark of an attachment an agent uploaded with the content of something it read was shown in the page facts since the review of T-40 (N7), but no browser test pressed *Checked* on it or on a marked version of a file. `TestCheckedOnMarkedVersionsAndAttachments` (3× green) presses both, as a hand would, and checks that the mark leaves the page and the database; *Checked* of an attachment now keeps its focus through a redraw (`data-keep`), as *Move to the files* does. 8 mutations of `demo.js` turn it red.
- **The rights dialog asks for the history only who can give it along (T-51).** Since the review of T-40 UnderDoc takes the wish to give the old versions along only from who sees the whole history of the object (its owner, whoever manages it, or anyone where nothing ever widened it); the dialog still offered the box to an administrator who changes the rights of an object they do not manage, and ignored the tick. The rights of an object now say `"history"`, and the dialog shows the box only where it is true. `TestTheHistoryIsOfferedToWhoCanGiveIt`, browser test `TestTheRightsDialog` (3× green); 3 mutations red.
- **Joining a group moves the horizon of what the group reads (T-48).** Since T-40 old versions are held back from new readers, but a person joining a group, the most common way to more readers, set no horizon and read every old version of what the group reads. Now a person put into a local group or invited into it, a group put inside it (the entries that hold for subgroups) and a group back from the archive move the horizon of every object with an entry that allows reading to it or to a group it is inside, before the change and under the lock of the rights, so a join waits for a change of rights running beside it and widens what holds when it is made. The group dialog asks *Give the old versions along* (`"history": true` on `PUT /api/groups/<id>/members/<account>` and `/groups/<group>`), default no, taken per object only from who sees its whole history. Restoring a group now takes the lock of the rights before the one of the groups, as a group put inside another does. Tests with parallel transactions (a join waiting for a change of rights, eight joins over the same objects at once); `docs/rights.md`.
- **The veto list of a passage on Samba belongs to the session, not to the connection (B-10).** The folders someone only passes through on the way to a share of their own were hidden per user through `include = …/%U.conf`, which smbd reads once per sign-in for the whole connection. Where several sessions share one connection (a terminal server), the user signed in last decided what another saw: Bob told a name in HR that exists from one that does not again, and Anna lost HR. The helper now writes each user's list into the share as `veto files : S-1-22-1-<uid> = …`, which smbd decides per session from its token, without a lookup of a name. Case, the 8.3 name and a decomposed umlaut do not pass the list (asked by the review, tested, no gap). Tests against real Samba: `TestSambaPassageHoldsForEverySessionOfAConnection` (impacket in the test image signs in twice on one connection; red with the include), `TestSambaPassageHoldsForEverySpelling`, `TestSambaDomainPassageTellsNoGuessedNames`.
- **Agents and widened readers (T-40).** **Old versions:** every change that may widen who reads an object (an entry that allows reading, the inheritance restored, a move, a link) moves its horizon (`objects.horizon`, `widened`, migration 050); versions of pages and files from before it are for the owner and the managers, unless the person who widens gives the history along (checkbox in the rights dialog, `"history": true` on grants, inherit, move and links; default no). **Restore from the trash:** only where it lay; what was deleted on its own before its place went to the trash comes back to its owner narrow, into their private notes, entries and links ended; an agent restores nothing where the place widened since the deletion. **Download and upload again:** an agent's upload (key, OAuth, app password or its one-time link) with the content of a file it read in its window, to where more may read it, marks the file version or attachment (`wider`), checked off by a person (`POST /api/files/<id>/versions/<n>/check`); nothing is refused, no other file is compared. **Approvals (B-7 finding 13):** the gate's confirmation is checked outside any transaction and its jti spent in the deletion's transaction, so a failed deletion spends nothing. A test covers the data part of migration 039. 36 mutations, all red; not provable by one: the pre-check `ReadBlob` (it only spares deciding the readers when the agent read no file with that content).
- **Review of B-7 (B-8).** Medium: **moves** to another place go one after the other per tenant (`pg_advisory_xact_lock`), so two moves with disjoint row locks (A into C, D into something below A) no longer close a loop. A **reset of access** is, like a new sign-in link, only for administrators, delegates and the inviter, and picking its link up checks that again; a group admin manages a person only when they **belong nowhere else** (no other local group, no group they administer, no group of the gate that gives something, no entry of their own on a space or a collection). **Reads of agents** keep whether every person read them, how many accounts did and the hash of the list; lists are kept once per tenant (`reader_sets`, migration 045, data moved over) and compared by a set difference: at 2000 accounts a compare takes 1.3 ms instead of 0.9 s and 100 reads keep 147 KB instead of 942 KB (EXPLAIN ANALYZE, `go test -tags measure`; deciding the readers of a read, about 0.4 s at 2000 accounts, is unchanged). The **check of an agent's copies** counts only the readers of where they go and decides only the originals that could shut someone out; an agent copies at most 100 objects: 20 pages at 2000 accounts in 1.8 s instead of 24 s. A **refused key of the gate** (401, after new keys in the gate, TinySesam T-111/T-72) is told apart from a gate that does not answer, in the users (`key`), the refusals (502 with what to do) and the log; [accounts.md](docs/accounts.md#a-new-key-of-the-gate) says what the operator does. Low: the gate's approver role is an administrator's hint, and an account the gate does not show has unknown roles (delegates only lock it without a hint); deleting a space locks it `FOR NO KEY UPDATE` (deadlock 40P01 with a write; taking a tree into private notes stays `FOR UPDATE`, see rights.md); *Remove from my groups* leaves archived groups alone; accounts that came in or were unlocked after a read (`accounts.unlocked`) and every person on both sides widen nothing; checking a marked change ends only the window of its author and needs the person's own browser session; escaping lines of UnderDoc's own in MCP is lossless for lines that begin with backslashes; emptying the trash also signs the hash of the IDs (`ids`; the gate's type needs the field); a refusal to open up for a deny in the trash says so; reads go after their window (hourly). 50 mutations, all red.
- **Review of B-8 by the team server.** A **move** decides on the place its object lies in when its row is locked: one that finds it moved meanwhile decides again from there, so a reordering in the old place is no unchecked move back (no lock of moves, no check for a loop, no delete where it lies). A move refused in a **deadlock** with a write below answers 409 *try again* (`ErrTryAgain`) instead of 500. **Who invited a person** manages them only while the person belongs nowhere else, gives a new sign-in link only before the first sign-in and never resets their access; a reset is for administrators and delegates. **Belonging elsewhere** counts an entry of their own on any object and a share link they took. A read **every person** read keeps its list where a **service account** read it too, and a target a service account reads that did not read it is wider. **Checking** a marked change ends the window of whoever's agent wrote a version of it, also when another person's agent changed the block after. The hourly upkeep gives way to a read kept while it deletes lists (23503) instead of failing.
- **Review of T-40 by the team server.** The **horizon travels with an object**: a widening keeps on it at least the latest horizon on it or above it, so a move with `"history": true` no longer shows versions a place above held back; and only who sees the whole history (owner, manager, or anyone where nothing ever widened it) gives it along, from anyone else the wish is ignored (grants, inherit, moves, links). The **diff of an open change** says that the text before is older than the horizon instead of showing it, and only the owner or a manager takes such a change back. **Uploading again** compares with what the agent read: the version of a file current when it read it (no comparison with hidden older versions) and the attachments of a page it read. The mark of an **attachment** shows in its page and is checked off like a version of a file (`POST /api/pages/<id>/attachments/<attachment>/check`). The **diff of a conflict** (`BlocksAt`, T-37) leaves out blocks whose version then is older than the horizon. A **restore** locks its place `FOR NO KEY UPDATE`. Documented: whoever is given Manage later sees the whole history.
- Go toolchain 1.27.4 → 1.27.5 (`go.mod`, `audit/go.mod`, build image `golang:1.27.5-alpine3.24` by digest): fixes GO-2026-7052 in `net/http/internal/http2`, which govulncheck reports as reachable from the web server.
- Samba companion pin 4.25.2 → 4.25.3 (`deploy/samba/Dockerfile`): the old backports version is gone, the companion image did not build, and Renovate's own PR could not go through while the audit on main was red.
- **A UID outside 0..2^32-2 gets no ACL entry** (CodeQL `go/incorrect-integer-conversion`, #4). `samba.ACL` narrowed an `int` to `uint32` without a range check, so a UID such as 2^32+1000 would have wrapped onto another user. Out-of-range UIDs are skipped; a test with the borders covers it.

- **A `data-href` opens only on the page's own origin** (CodeQL `js/xss-through-dom`, C22 #160). The vendored `c22.js` takes over C22's `safeHref` guard for the double click on an explorer row or merged cell: a `javascript:` or `data:` target, another site or a protocol-relative `//host` opens nothing. Only that part of C22 is taken over, not a full re-vendor.

### Changed

- **A failed browser test leaves a trail.** `internal/browsertest` logs, once a test has failed, the address of the page, the start of the workspace's text and markup, the last console errors and warnings and uncaught errors of the page (kept by a script in every page, `window.trail`) and the requests on their way; with `BROWSER_FAILURES=<folder>` it adds a picture of the page. The CI sets that folder and keeps it as an artifact when `check.sh` fails. Two failures (`TestBlocksAreAligned` 2026-11-19, `TestTheWaysOfAPartInUse/desktop` 2026-11-22) never came again and left only their one line; a load test of 30 runs each under CPU throttling, latency, jitter and busy loops stayed green (2026-12-05). `TestAFailedTestLeavesATrail` fails a test on purpose in a process of its own and checks the trail; 5 mutations turn it red.

- The LibreOffice image of the T-1 measurement (`scripts/t1/Dockerfile.libreoffice`) has an acceptance, so its Dependabot entry stays and the auto-merge may take base updates: `scripts/check-t1-image.sh` (step "LibreOffice image (T-1)" of `ci.yml`, in the one job `Tests and hygiene`, so no path-filtered required check) builds the image and runs LibreOffice in it (version, python3-uno, `mount.cifs`, a table to xlsx, a text to docx). The step decides itself: a pull request or push that leaves `scripts/t1` untouched ends green at once without building; nightly and by hand it always builds. `tests/test_t1_image.py` guards the wiring (entry, step, script, `docker` in `AUTO_OEKO`); 11 mutations turn it red, and an image with a wrong package, a dropped pin or without python3-uno turns the script red.

- `scripts/check-image.sh` accepts the base image of the running container: the process runs as 65532 only, `Europe/Berlin` zone data and the CA bundle are present (the program loads the zone from the system). With that check `docker` joins `AUTO_OEKO`, so Dependabot updates of base images merge on a green CI (the Samba companion is accepted by `check-samba.sh`). Mutation: an image without zone data, without CA certificates or running as root turns the check red.

- The search engines of the tests are pinned once, in `deploy/compose.yml`. `scripts/search/Dockerfile.*` and the `services:` of `ci.yml` are gone: `scripts/search-engines.sh` (also started by `scripts/check.sh` in the CI) reads the pins from the Compose file, which Dependabot reads in full, so one pull request moves them. Before, Dependabot moved only the Dockerfile and its pull request stayed red on the pin check. `tests/test_repo.py` now holds the single place. Meilisearch 1.58.0, OpenSearch 3.10.1; the Meilisearch upgrade test starts from 1.57.0.

- Test kit synced to 0.81.0. Since kit 0.78 the Go tool module lives in `audit/` instead of `.github/audit/` (GitHub rejects Dependabot gomod updates below `.github/`): `dependabot.yml`, `audit.yml` (`go -C audit …`) and `tests/test_repo.py` follow.

### Fixed

- `scripts/check-samba.sh` no longer goes red at random (main red 2026-12-02: "the second companion joined again", although `joined=before` stood in the log of the healthy companion). The cause was `docker logs … | grep -q` under `pipefail`: grep ends at the first hit, `docker logs` is still writing, gets SIGPIPE, and the pipeline reports 141 although the line is there (about 2 of 100 reads on a quiet host, 4 of 200 under CPU load). The same toss made the check "the password stands in no log / no process" blind on a hit. The script now reads the output first and searches a copy (`has`), and a failing command is loud. `tests/test_scripts.py` forbids `| grep -q` behind a pipe in every script that sets `pipefail`; 5 mutations turn it red (`check.sh` runs it).

- The LibreOffice pin of the T-1 image moves to 4:26.8.3.1-3~bpo13+1: Debian backports had dropped 4:26.8.2.2, so the image no longer built (found by the new acceptance on its first run).
- The Samba pin of the companion no longer ages: Renovate (`.github/workflows/renovate.yml`, daily, `.github/renovate.json`) raises `ARG SAMBA_VERSION` of `deploy/samba/Dockerfile` (datasource repology `debian_13_backports/samba`, versioning deb), because Debian backports keep only the newest version and Dependabot cannot read apt pins. `tests/test_renovate.py` proves the pattern hits every pin and the workflow is daily; 15 mutations turn it red. Before, the pin broke the nightly-repeat twice (2026-11-30, 2026-12-01).

- The UID range check of `samba.ACL` is written as a plain bound on the `int` (`math.MaxUint32`), which CodeQL `go/incorrect-integer-conversion` (#4) recognises; the behaviour is the one of the first fix.
- The Samba companion builds again: the pinned `samba`/`winbind` 4.24.7 left trixie-backports, the pin moves to 4.24.8 (`deploy/samba/Dockerfile`).
- A password typed as text on the line where an HTML comment ends (`--> password: x`) is found by the editor's plain-secret check again; before, the whole closing line of a multi-line comment was skipped. Tests pin multi-line comments (CodeQL `js/bad-tag-filter` flagged the single-line pattern; the comment state across lines was already right, so that alert is a false positive).
- **A copy while reading carries its origin from the first moment** (T-41). The reading view took the clipboard format
  of the origin from the editor, which loads only when the page is idle; a copy before that carried no origin. The
  workspace knows the format itself now. The browser tests also wait for a save of the editor to be done, closed editors
  included (`UnderDocEditor.busy()`): a save is several requests one after another, and a test that waited only for no
  request on its way read the version before (the flaky `TestAPastedTextNotesWhereItCameFrom`). Under load, 16 runs in
  parallel with 80 ms jitter: before 3 of 96 red, now 0 of 256; three mutations red.
- **No compiled program in the repository.** The binary `underdoc-samba` came in with T-43 (built in the root of a
  working tree without `-o`); it is removed and ignored, and the hygiene refuses any tracked ELF, Mach-O or PE file and
  any program under `cmd/` whose binary the root does not ignore.
- **The passage above a share of one's own tells no guessed names** (T-43, ADR-30, [docs/samba.md](docs/samba.md#limits)).
  Someone who passes through a folder on the way to a share of their own could tell over the share of the library
  whether a guessed name existed there. Those folders are hidden from them in that share now (`veto files`, a list per
  user and share read through `include = …/%U.conf`, the share hiding all of them until the user's list is read), so
  both answer the same. Where the user reads something of the same name in the library, that one folder is not hidden
  and the log says so. The known-limit test is turned into one that holds the guess closed; 8 mutations, all red.
- **Follow-ups of the permission work** (T-15, [docs/rights.md](docs/rights.md#known-limits),
  [docs/export.md](docs/export.md)). Changes of rights in a tenant now go one after the other, and each decides again
  under the lock whether its actor manages the object: breaking the inheritance deep down while a deny was given above
  copied what held before that deny and lost it. Export and import carry the entries of persons (by login), groups (by
  name), the tenant beyond its preset and the denies on Agents as `rights`, for documents and files; an import leaves out
  and names each entry whose holder is not there, an allow for Agents and anything on something private. A tenant
  whose entries are no preset no longer goes out as `access: custom`, which an import refused. A test holds that a deny
  of read takes the passwords of a page away. 14 mutations, 13 red, one equivalent.
- **Spreadsheets, the leftovers of the attack round** (B-2, [docs/tables.md](docs/tables.md)). The cache of read
  workbooks is bounded by what they take, about 256 MiB, not only by their count, so eight files at the limits no
  longer keep about a gigabyte. Rows a sheet hides by default (`zeroHeight`, ECMA-376 Part 1, 18.3.1.81) and rows of no
  height are read as hidden. The text of a merged area whose first cell is hidden stands in its first visible cell for
  the grid, the search and a CSV alike. A CSV puts the apostrophe before the full-width `＝ ＋ － ＠` and before white space
  ahead of `= + - @` too. What was read is kept anew (`-sheet-3`) and the search source is at version 8, so both are
  built again once. 11 mutations, all red.

- **Order kept as shown, three flaky tests** (nightly-repeat on 5d7de57). A second sort, a line or a copy started while
  the moves of a sort were still on their way mixed with them, so the database kept another order than the one shown:
  everything that places entries in a collection now waits for what was placed before it. The browser tests open the
  settings of a page and wait until the versions they load are drawn, as a click into the drawer whose press and release
  that redraw fell between lost its button, and the passwords dialog never opened; the sort test waits until every request
  is answered instead of a fixed pause. The test of `dfree command` answers from a disk of its own, as the free space of
  the real one moved with whatever else ran on the host. New knob `UNDERDOC_BROWSERTEST_JITTER_MS` holds each answer back
  by a random time, as a loaded host does.
- **Review of B-6, T-33 and T-38, part 2** (B-7, migration 043, [docs/mcp.md](docs/mcp.md#who-reads-what-an-agent-writes)).
  The read window compared only the last 50 reads, search hits among them, so a narrow read was out after a few
  searches, and reads vanished with the trash: every read of the window counts now in one query, each read keeps who
  read its object at that moment, and reads stay through the trash and deleting for good. The window is one working day
  per person (12 hours unless they set 1 to 168 in *My agents*), and checking a marked change in the browser ends it for
  whoever checks. `read_file_page` counts as a read, and `set_front_matter` names the readers before it writes. What
  people wrote stands between two lines with a border drawn at random for each answer, lines that look like UnderDoc's
  are escaped, and a write takes both back out, so page text can no longer fake "readers: only you" or the end of the
  rules page. A rules page taken over from the tag is none for agents until an administrator confirms it. Emptying the
  trash takes its cutoff from the database's clock and takes nothing when more would go than the confirmation names.
  "written by others" names everyone who wrote any version of a block. Opening up an action counts what lies in the
  trash below, and restoring the inheritance decides under the lock of the object. The contract test runs against
  TinySesam 0.30.0 (image by digest), and the gate's Go client is `clients/go` v0.30.0. Documented: the mark covers MCP
  only and fails open. Attack round as tests in `internal/db/review_b7b_test.go` and `internal/web/review_b7b_test.go`;
  21 mutations, all red.
- **Review of B-6, T-33 and T-38, part 1** (B-7, migration 042, [docs/accounts.md](docs/accounts.md#group-admins),
  [docs/rights.md](docs/rights.md#known-limits)). An agent's copy kept the tenant's role of its original but lost its
  denies for persons and groups, so a page denied to someone became readable for them in a collection of another group:
  every copy is compared with its own original inside the copy's transaction now, and the copy is undone if anyone may
  read it who may not read the original. The admin of one group could put any account into the group, then make a new
  sign-in link for it or lock it everywhere: group admins manage only the persons in none but their groups or whom they
  invited (kept with the account), only the inviter gives a new sign-in link, and a group admin's lock takes the person
  out of their groups and locks nothing. Whether an account is an administrator's or a delegate's also comes from the
  gate's roles now, not only from the last sign-in; a gate that does not answer lets only administrators act, except a
  lock. A lock is set in UnderDoc first, then in the gate. The delegate's role may not be the role to create spaces.
  Writes by agents, taking back, moves (where it lies and where it goes), deletions and new names hold their space, so
  nothing lands in a space archived meanwhile; the space is held `FOR KEY SHARE` and archiving locks it for update, so a
  write in a page directly in a space no longer deadlocks with a move into it, and two uploads into the same folder no
  longer deadlock over the storage counter (the finishing one locks the folder `FOR NO KEY UPDATE`). A move finds a loop
  made while it waited.
  A dead link of any mode but upload counts for an agent's move. Attack round as tests in
  `internal/db/review_b7_test.go`, `internal/web/review_b7_test.go` and the browser test of accounts; 29 mutations, all
  red.
- **Review of T-34 and B-5** (B-6, migration 039, [docs/rights.md](docs/rights.md#known-limits),
  [docs/mcp.md](docs/mcp.md#the-rules-page)). An agent's copy of a folder with a page that broke its inheritance made
  that page readable for everyone around the copy: every object a copy makes is checked now, not only its top. A link to
  comment or edit lent an action where its maker held it on the object of the link but not on the page asked for: the
  one check asks the maker's rights on the object asked for. A live link that shows its object counts as readers without
  limit for an agent's move, copy or block move, and so does a dead link of what an agent moves that would come alive at
  the target. Emptying the trash checks and locks first, asks for one approval bound to a cutoff and takes only what was
  deleted at or before it; deleting one object for good locks it before its check. Whoever opens up an action must hold
  it on every object below that inherits, and the entries are read under a lock in the transaction that changes them.
  Writes of content hold their space, so nothing lands in a space archived while it was being written. Moving a block
  rewrites no reference on the rules page or in an archived space. The rules page is no private page and none in an
  archived space; one taken over from the tag waits for an administrator to confirm it, and `context` gives its text as
  written without following its embeds. The trash of an archived space waits while it is archived. An empty page sends
  its blocks as `[]`, so the workspace offers its kind. Known limits documented. Attack round as tests in
  `internal/db/review_b6_test.go` and `internal/web/review_b6_test.go`; 24 mutations, all red.

### Added

- **Samba joins a domain, optionally** (T-42, ADR-30, [docs/samba.md](docs/samba.md#a-domain-optional)). The companion of
  a tenant can be a member of an Active Directory domain instead of keeping app passwords: people sign in with their
  domain account, by Kerberos or NTLMv2, and turn SMB on in their profile under the name of that account (their login or
  the gate's Remote-Id, `UNDERDOC_SAMBA_DOMAIN_NAMES`). One mode per tenant, chosen at setup and never mixed: UnderDoc
  refuses to start while a tenant holds Samba users of the other mode, the companion refuses a state of the other one,
  and `underdoc samba-users --tenant <id> remove` is the migration. The companion joins with a password read from a file
  only, checks the join before smbd starts, keeps the secret of the machine account on a volume, and maps a domain
  account to the UID of its Samba user by name (`idmap_nss`, no `libnss-winbind`); accounts without one, the users of the
  system and the administrator of the domain are turned away, and winbindd's caches are emptied whenever the users
  change, so a UID that passes to another account is never reached by the one before. Tests against a domain controller
  of Samba in a container (`scripts/check-samba.sh`, the CI): sign-in, turned away, never mixed, the UID changing hands,
  the join with and without the password file, the password in no log and no process; 13 mutations, all red.

- **Mermaid diagrams under the strict policy** (T-3, [docs/parts.md](docs/parts.md#diagrams)). A ```` ```mermaid ```` block
  draws as a diagram, with the values and parts embedded in it as their text. Mermaid 12.3.0 is bundled from the
  lockfile in `web/mermaid` and draws in a sandboxed frame without an origin of its own, which may use inline styles but
  no inline script and no connection; the workspace shows the SVG as an image and keeps its policy without
  `unsafe-inline`. The ELK layout (elkjs, EPL-2.0 or GPL-3.0) is left out, dagre lays out instead. A diagram Mermaid
  cannot read says why. Browser tests for a diagram with a value and a hostile label, and for a broken one; 6 mutations,
  all red.
- **Where a pasted text came from** (T-41, [docs/parts.md](docs/parts.md#where-a-copy-came-from)). A text copied from a
  page, while reading, in the editor or with Copy of the marking bar, carries its page and blocks on the clipboard;
  pasted into a page, the version of the block it lands in notes `copy of <page>#b3, version 4`. The copy stays a copy.
  The server names only blocks the writer sees and that are there; text from anywhere else notes nothing. The versions
  link the pages the reader sees and say "a page you do not see" for the others, for every origin with addresses. Tests
  in the browser, the API and the editor; 9 mutations, all red.
- **Who reads what an agent writes** (T-38, attack round, [docs/mcp.md](docs/mcp.md#who-reads-what-an-agent-writes),
  migration 041). Every write through MCP (`write`, `replace`, `create_page`, `move`, dry runs) ends with one short line
  about the readers of the target, such as `readers: Sales (14), 1 more person, 1 public link`, when it says something new;
  `context` names the readers of each space. What agents read is kept two hours per person, and a write to where more
  people read than read what an agent read is marked *after reading what fewer may read* beside the hint of changes by
  agents, on every kind of page and among the changes to check, until a person checks it; on by default where more than
  one person uses the instance, switchable per space in its rights dialog. `read` and the search label the text of
  others as content, never an instruction; the instructions and the new built-in template *Rules for agents* explain who
  reads what. Agents make no page from a template fewer may read and offer no page as a template. Tests for the paths
  embeds, titles, rights changes, rename and move, and search; versions, restoring from the trash and re-uploaded files
  are documented as limits for the maintainer to decide. 18 mutations, all red.

- **Accounts through the gate's account API, two levels of administration, approvals for deleting for good** (T-33,
  ADR-35, [docs/accounts.md](docs/accounts.md), migration 040). Optional: with `UNDERDOC_GATE_URL`,
  `UNDERDOC_GATE_SERVICE_KEY_FILE` (a file with the automation key of UnderDoc's service account, never the key itself)
  and `UNDERDOC_ACCOUNTS_ROLES`, a group admin invites a colleague from the group's page in the tab Rights: the gate makes
  the account with roles of UnderDoc's allowlist and a one-time sign-in link, shown once; UnderDoc binds a profile to the
  new lasting ID at once and puts it into the group. A new sign-in link before the first sign-in, locking and unlocking in
  the gate and in UnderDoc, and for administrators the reset of an account's access as the gate's approval
  `tinysesam.account.reset_access`, confirmed in the gate. UnderDoc checks itself who may do it (administrators, the new
  **delegated administrator** `UNDERDOC_DELEGATE_ROLE`, group admins for the persons in their groups), only in a browser
  session, never for an agent, a key, MCP or a service account, and names the person to the gate (`TinySesam-On-Behalf-Of`).
  The **lock of UnderDoc** holds on its own: a locked account comes in through no way, the one check refuses it every
  action, its share links answer nothing, and the share takes its Samba user off. The delegated administrator manages the
  accounts of every group and archives groups, nothing else; the permissions sit in one place (`account.User.Has`). With
  `UNDERDOC_APPROVALS=on` deleting for good and emptying the trash wait for a signed one-time approval of the gate,
  checked with the gate's `VerifyApproval` after every other check, bound to the browser, once (table `approval_jti`),
  emptying bound to its cutoff. `underdoc account add <remote-id> <login> <name>` and `underdoc account adopt` bind
  accounts of the gate by their lasting ID before the first sign-in. The start checks the key against the gate
  (`GET /auth/api/provisioning`). Every step is in the log with its On-Behalf-Of, never a link. The gate's Go client is
  `v0.29.1`. Contract test against a real TinySesam (the published image, pinned by digest, as a library with
  `scripts/gate/gate.py`) in `scripts/check-services.sh`; attack round in `internal/web/accounts_test.go`,
  `internal/web/approvals_test.go`, `internal/db/accounts_t33_test.go`, the client and start tests and the browser tests;
  34 mutations on the guards, all red.

- **An archive for spaces, and the preset Members** (T-34, ADR-36 part 3, [docs/rights.md](docs/rights.md#archived-spaces),
  migration 037). A space (a collection at the top of the documents or of Files) is archived by its owner or an
  administrator in the browser, never by an agent, a service account, a key or an app password, and restored by the same
  people (`PUT /api/objects/<id>/archive`, buttons in the overview of the space and at the root in Files). It keeps
  everything without a limit, is hidden from the tree, the search and the MCP tools `context` and `search` until asked
  for (*Show the archive*, the filter *Also in the archive*, `archive=1`, `archived`), and is read only for everyone,
  its owner included: one rule of the one check refuses comment, create, write, delete and share inside it, so the API,
  MCP and its upload links, Samba, uploads in the browser and share links hold it alike. Manage stays, so who may read it
  can still be set. An export marks an archived space and an import brings it back archived; `underdoc import --archived`
  archives what it makes, and `db.ImportGroup` makes archived groups for the import of T-28. The preset **Members** is
  every action but delete: it manages members and rights, but deletes and archives nothing. Attack round with tests:
  archiving and restoring by an agent, a key, an app password, a service account with the administrators' role, an
  editor, a holder of Members and another site; writing into the archive through the API, MCP, an upload link made
  before, an upload started before, the share and a share link; the search, its counts and the tree of MCP telling of
  the archive unasked or to someone who may not read it; Members giving edit, manage or delete, to the tenant, by taking
  a deny back or by restoring the inheritance. 44 mutations, all red.

- **UnderDoc as an MCP server, part 2: writing, structure and files** (T-21, ADR-34, [docs/mcp.md](docs/mcp.md#writing),
  migration 036): `write` (a page, or the section a block opens, as Markdown with its block markers, against the version
  read; `<!-- block -->` starts a new block; a page changed since is refused with "page changed since you read it"),
  `replace` (one passage), both with `dry_run` (the whole write in a transaction that is undone), `set_front_matter`
  (title, tags, kind), `create_page`, `move` (addresses stay, a moved block redirects), `trash` (restorable, nothing
  deleted for good), `list_files`, `read_file_page` (the text of a PDF page by page) and `upload_link` (a one-time link
  below `/s/u/`, open at the gate like share links: once, 15 minutes, the exact size, only its hash kept, the rights
  checked again as an agent when the file is made). Every answer carries the diff and the check; versions are an
  agent's, so human documentation shows "written by AI, not checked". New warnings of the check, in every door:
  `LINK` (link to nowhere), `UNLINKED-FILE` (file nobody links to), `PAGE-SIZE` (above 25 KB). Attack round with tests:
  writing what the person may only read, in a space with no agents, beyond the person's limit for agents, without or
  against an old base, a made-up block ID, a section's neighbours, a request above 2 MB; an upload link used twice,
  from another site, with another size, after the person narrowed their agents, into another person's folder.

- **UnderDoc as an MCP server, part 1** (T-21, ADR-34, [docs/mcp.md](docs/mcp.md)): agents reach `/mcp` over streamable
  HTTP, stateless, built on the official Go SDK (`github.com/modelcontextprotocol/go-sdk` v1.8.0). Signed in through the
  gate with OAuth (the gate serves the metadata of the protected resource and checks the token), so UnderDoc carries no
  OAuth code; the operator lists `https://<host>/mcp` as an OAuth resource of the gate. Every call is an agent's
  (`account.User.MCP`), also a browser session sent there: no managing rights, share links, deleting for good or
  passwords, no administration, no space at the top, closed spaces with "no agents"; a cross-site browser request is
  refused. Tools: `context` (tree to a depth, the rules page, the person and open hints), `read` (one to five pages with
  front matter, markers and the version to write against, or one section; a page above 100 KB as its outline),
  `used_in`, and `search` (sections of pages and pages of PDFs ranked together, one line per hit, at most 20, the total
  at the end). Addresses `underdoc:<id>[#b3[.t2]]`, `underdoc:<id>#page=2`, `underdoc:folder/<id>`. The rules page is
  the page of the kind agent-notes tagged `rules`. Short instructions (below 4 KB). Attack round with tests: a session
  through MCP, a space with no agents, another person's space and private notes, a missing `Remote-Kind`, cross-site
  requests, path and scheme tricks in addresses, oversized answers.
- **The pages of a PDF are records of their own in the search** (ADR-34): the text of a PDF keeps its pages apart with a
  form feed, on the server and in the browser, so a hit names its page (`#page=3`); version 7 of the source fills the
  index again.

- **Changes by agents stay visible until a person checks them** (T-20 part 2, ADR-33,
  [docs/page-kinds.md](docs/page-kinds.md#changes-by-agents), migration 034): every version records whether an agent
  wrote it, taken by a trigger from the checked sign-in of the request, never from the client. On human documentation
  every block an agent changed carries "Written by AI, not checked" for every reader, what agents took out is listed
  under the page, and whoever may change the page opens the change as a diff and sets Checked or takes it back (the text
  before, a made block gone, a deleted block back where it stood); the page shows "Checked by … on …". A check names the
  change it saw, one at a time. A person's own edit ends the hint. The agent side says once "Maintained by AI". Search
  filter **AI changes to check** (`check=ai`). `db.MarkPageChecked` and `pagekind.ParseChecked` are ready for the
  import's `geprüft:` (T-28). Attack round with tests: an agent never checks or takes back, directly or through the API,
  nor hides its hints by changing the kind of a page people wrote; what a client sends never makes a version an agent's
  or a person's; a reader neither reads the diff nor checks; an older change or that of another block is refused.
  Browser test. Follow-ups: T-35 (folder mode reviewed), T-36 (inbox list).

- **Page kinds with writing rules** (T-20, ADR-33, [docs/page-kinds.md](docs/page-kinds.md), migration 033): a page
  names its kind (overview, register, record, plan, source; reference, agent notes; how-to, explanation, tutorial), and
  the kind sets its audience; a page without one counts as human documentation. The kind is chosen in the settings of a
  page, given to a new page or taken from its template, kept by a copy, and written as `kind:` in the front matter of an
  export, read back by an import in English and German (`pagekind.FromTeamWiki` maps the two axes of a team wiki for
  T-28). Every write of a block is checked in one place: front matter in a block and a part ID used twice are refused
  with their fix; warnings (no kind, no opening sentence, no numbered steps, a value copied from a reference or record
  with "embed instead of copying" and its source, an image only linked, an error table, a reference without stable
  headings, an embedding that finds nothing, too long a description) come back with every write and show folded above
  the page for whoever may change it. The list of problems names the pages and folders that break their rules, folders
  without an overview and with more than 25 pages included. People see the kind and side under the title; agents read
  the raw page with its front matter at `GET /api/pages/<id>/raw`. Browser test.

- **The emergency access and the binding of accounts made before** on the command line (ADR-32, T-27 part 2):
  `underdoc admin grant|revoke <remote-id>` marks the account of a lasting ID of the gate as an administrator, also before
  its first sign-in; `underdoc account list` shows every account with its lasting ID, source and mark; `underdoc account
  bind <key|login> <remote-id>` binds an account made before ADR-32 to its person in the gate. The web only takes a mark
  back. A link to comment or edit is taken behind the gate at `/link/<token>`. Attack round of part 2 with tests: no
  page of the old sign-in answers, an old session cookie signs nobody in, the Samba app password is no web sign-in, the
  mark belongs to its lasting ID alone and makes no agent an administrator.
- **Sign-in through the gate, checked by its Go client** (ADR-32, T-27 part 1, [docs/sign-in.md](docs/sign-in.md#the-gate),
  migration 031): TinySesam's Go client (`clients/go`, pinned by commit `4bb607f`, 0.29.0) checks every request of the
  gate, in header mode (the Remote headers of its proxy, from the addresses in `UNDERDOC_GATE_PROXIES`) or in token mode
  (the signed gate token; `UNDERDOC_GATE_MODE=token`). A person is bound by `Remote-Id`, never by the login: a request
  without it is not signed in, a new login keeps the account, and accounts of the gate keyed by their ID before are bound
  to it. `Remote-Auth` and `Remote-Kind` come only from the checked result; a gate token without `ts_auth` is an agent.
  `Remote-Kind` is kept with the account but decides only with `UNDERDOC_GATE_KIND=required`, since a proxy of the gate
  may still pass on what a browser sent. Administrators hold the role of the app, `UNDERDOC_ADMIN_ROLE`
  (`underdoc-admin`; `UNDERDOC_ADMIN_GROUP` is still read), never the gate's own `admin`. A request that is no session no
  longer changes the groups of its account. The attack round of ADR-32 (forged headers without a token, headers past the
  gate, `Remote-Auth: session` with an agent's token, an agent with the role of the app) with tests that fail without
  their barrier.

- **The rights of ADR-36 in the workspace** (T-26, [docs/rights.md](docs/rights.md#in-the-workspace)): the rights dialog
  shows the presets first and, under **Actions**, the seven actions of a holder, each inherit, allow or deny, with the
  box **with subgroups** for a group; a changed preset shows as Custom with what it allows and denies; **No agents here**
  denies read to Agents, and a deny on Agents from above is named. The tab Rights shows each group with the groups it
  is in and those inside it, its admins and the forms to put a group inside, make a group admin or a new group inside,
  for whoever manages it; **My agents** narrows what one's own agents may do; the access check answers, also for an
  agent, each action with ✅ or ❌, the deciding entry and the object it is on. Browser tests for both.

### Changed

- **Repokit kit 0.75.0; base image updates no longer merge themselves.** `scripts/check-image.sh` stays green with `FROM scratch`
  and with a base of the wrong architecture, so it does not vet the base image: `docker` leaves the auto-merge ecosystems
  and Dependabot PRs for the Dockerfile wait for a human. The weekly rebuild check may read pull requests.

- **Nobody opens up what they do not hold** (T-34, ADR-36 part 3): whoever manages an object allows an action, or takes a
  deny of it back, only where they hold that action themselves, also for the whole tenant and through the level of the
  workspace; restoring the inheritance needs all seven actions. Taking back and denying stay open. Administrators are not
  bound. A link to comment or edit lends only the actions its maker still holds.
- **Transferring the ownership** needs a browser session (T-34): never an agent, a service account, a key or an app
  password.
- **Review of B-4 and the MCP core** (B-5, migration 038): the **rules page** for agents is named by an administrator
  (`PUT /api/rules-page`, a button in the settings of a page of agent notes), no longer the oldest page tagged `rules`;
  agents only read it and set or take away the tag nowhere. **Groups** are archived and restored by administrators only.
  **Agents publish nothing**: no move or copy of a page, folder or block to where more people may read it, no space and
  no space to the trash. The counts beside the hits come from the index again, from the checked hits only for a reader
  whose tokens drop out; the check is one query; the MCP total says "100 or more" whenever the limit was reached. A
  redirect names only a place the caller sees; `move` takes a bare block as `after`; the `curl` line of `upload_link`
  quotes the link and names the local file by a placeholder; `create_page` with text is one transaction; an unchanged
  write back with CRLF or blank lines changes nothing; a dry run finds its own new blocks; long texts without page
  breaks come in pages of about 20 KB; the tree of `context` stops at 50 entries; purge checks before it asks the gate
  for an approval, emptying the trash asks once.

- **A word takes a typing error from four letters on** (T-24, [docs/search.md](docs/search.md)), in Meilisearch
  (`oneTypo: 4`) and OpenSearch (`AUTO:4,9`): measured with eight new questions of the kind `typo-short` in the German
  corpus (MRR 0.000 → 1.000 in Meilisearch, 0.823 → 1.000 in OpenSearch), with the first hits of short words as written
  unchanged and every code exact; the floor 0.95 holds it.

- **Review of rights and sign-in: deleting for good and service accounts** (B-3, migration 035, ADR-32 part 3, ADR-36
  part 2, [docs/rights.md](docs/rights.md#archived-groups), [docs/sign-in.md](docs/sign-in.md#the-gate)):
  - **Groups are archived, never deleted.** `DELETE /api/groups/<id>` archives, `POST /api/groups/<id>/restore` brings
    the group back with its members, groups, admins and entries. Only an administrator or the admin of a group it is
    inside does, never its own admins, and only while every group inside it is archived. Archived, its allow entries
    hold for nobody and nothing passes up through it; its deny entries keep holding, so archiving never gives anyone
    more. The tab Rights shows Archive and Restore.
  - **Deleting for good** from the trash is for the owner or an administrator, in a browser session only (never an
    agent, a key or an app password), with the name typed in and checked by the server; emptying the trash needs
    `Trash` typed in. Whoever only deleted something no longer deletes it for good. `db.SetApprover` is ready for the
    gate's signed approvals (T-33). The trash page asks for the name in place.
  - **Spaces:** a collection at the top, made, made among Files, copied or moved there, needs an administrator or the
    new role `UNDERDOC_SPACES_ROLE` (`underdoc-spaces`); the workspace offers it only then (`canSpaces`).
  - **Service accounts** come in only with an ID in the new `UNDERDOC_SERVICE_ACCOUNTS`, any other is refused (403).
    An allowed one is always an agent and never belongs to everyone signed in or to a role of the gate, through every
    door: the one check, the search, the export, the folder source and the share.
  - **`Remote-Kind` is required:** a request without it or with an unknown value is refused (403, "Refused") now that
    the gate's proxies set it; `UNDERDOC_GATE_KIND=legacy` is the explicit way back, with a warning. A malformed Remote
    header or claim is 403 instead of 401.
  - Attack round with tests (group admin archives their own group or the one above, a group with a group inside, a
    deny that would vanish, purge as an agent, with a key, without or with a wrong name, as an editor with delete, a
    space without the role, a service account nobody allowed, an allowed one reading what everyone reads through the
    tree, a page, the export and the search, a missing, unknown or forged `Remote-Kind`); each guard proven by a
    mutation. Browser tests for the typed name and for restoring an archived group.
  - The gate's Go client is pinned by its release tag `clients/go/v0.29.0` (the same commit `4bb607f` as before).

- Repokit 0.66.0 (with 0.64.0 and 0.65.0): a test that lacks a prerequisite ends with exit 77 and the fast pre-push
  shows it as not checked; shell scripts are checked with `shellcheck -x`; a red job notes the load of its runner; the
  auto-merge also sees a pull request marked ready for review. UnderDoc's own `.githooks/pre-push.zusatz` builds the
  JavaScript bundles when the hook checks a temporary worktree without them, so `internal/web` is no longer red there
  for that reason alone.

- Repokit 0.63.0 (with 0.61.0 and 0.62.0): the fast pre-push vets Go packages with the build tags of
  `scripts/check.sh` (`GO_PRUEF_TAGS`), so a change of a browser test no longer stops a push; hygiene and the affected
  tests choose the same Python; test scripts without a guard run in the hook; the nightly repeat run has English names.

- **Rights per action with allow and deny, nested groups and the group Agents** (ADR-36, T-26,
  [docs/rights.md](docs/rights.md), migration 030). A right is now one of the actions read, comment, create, write,
  delete, share and manage, each inherit, allow or deny per person, group, the tenant or Agents; the roles of ADR-29 stay
  as presets, and entries that are none show as custom. For each action the nearest object with an entry for the account
  or one of its groups decides, deny beats allow on the same level, and without an entry the action is denied; the owner
  keeps every action on their own object, administrators manage rights whatever a deny says, private stays private.
  Local groups contain persons, groups and roles of the gate, cycles are refused by the database, a grant holds for the
  subgroups unless it says otherwise, and group admins manage their group and those inside it. Every request that did
  not sign in as a session belongs to the built-in group Agents (`Remote-Auth` of the gate, fail closed; a session of the
  sign-in pages is a session; `account.User.AuthKind` for T-27): a deny on Agents is a ceiling after the evaluation, for
  the owner too; agents never manage, share, delete for good or read passwords; a space can be set to no agents, and
  every person limits their own agents. A deny holds in the tree, the API, embedding ("not to be found"), the export and
  the search: the index keeps the levels of entries on read and the denies on Agents (search source 6, Meilisearch and
  OpenSearch settings 2, so every index is filled again once), and each hit is checked once more. Moving to another place
  needs delete where the object is and create where it goes, and never makes the mover someone who may share or manage
  it. In a library shared over Samba a deny on a single file is refused, like breaking its inheritance. The access check
  and the log (`refused`) name the deciding entry and where it comes from. Existing grants become allow entries of their
  preset, broken inheritance stays broken. API: `PUT /api/objects/<id>/grants` takes `actions` and `subgroups`, `GET
  /api/rights/check` answers each action (`&agent=1` for an agent), new `GET /api/groups/<id>`, `PUT
  /api/groups/<id>/groups/<group>`, `PUT /api/groups/<id>/admins/<account>`, `GET`/`PUT /api/me/agents`.

- Repokit 0.59.1 (with 0.58.0): `fc-pin` keeps one rolling pin PR `pin/underdoc` in the deployment repository and closes the old
  per-commit ones. Dependabot's updates of `deploy/compose.yml` (Mailpit, Gotenberg) now merge by themselves:
  `docker_compose` joined the ecosystems of the auto-merge, because the required check runs `scripts/check-services.sh`. New `nightly-repeat.yml` runs `ci.yml` (now with
  `workflow_call`) twice a night on `main`; a result that differs between the runs is red (flaky). The fast pre-push
  replaces "check.sh twice green" before each push.

### Added

- Acceptance test for Mailpit in `scripts/check-services.sh` ([docs/services.md](docs/services.md)): a mail sent over
  SMTP has to come out of `GET /api/v1/messages` with subject, recipient and text (`internal/mailpit`, tag `mailpit`).
  Until M-22 sends real mail it tests the service itself; with it Dependabot's updates of Mailpit merge by themselves
  like those of Meilisearch and Gotenberg. Mailpit 1.34.0.

- The table view of a spreadsheet in the workspace (ADR-31, [docs/tables.md](docs/tables.md#in-the-workspace)): the
  visible sheets as buttons, a head and row numbers that stay while scrolling, pages of 500 rows, a range marked with
  the mouse or the keyboard, Embed (the line to paste goes to the clipboard) and Download CSV for the range or the sheet,
  the names and Excel tables of the file with Embed, and what became of each embedded table in words. The PDF preview
  stays below; the facts panel names the pages that use the file; a hit of the search opens its sheet and rows.
- Search over tables (ADR-31, M-2, [docs/tables.md](docs/tables.md#search)): the cells of the visible sheets of a
  spreadsheet go to the search service, Meilisearch and OpenSearch alike, a record for each run of rows headed by its
  sheet; a hit opens `<sheet>!<range>`. Hidden sheets, rows and columns are not found, cell addresses are kept out of the
  text so they never match a code, and only readers of the file find it. The search source moves to version 5, so every
  index is filled again once. One cache of spreadsheets serves the web and the search.
- Tables of spreadsheets in pages (ADR-31, M-3, [docs/tables.md](docs/tables.md#tables-in-pages), migration 029): a
  sheet, a range, a defined name or an Excel table gets an ID local to its file when it is chosen (`POST
  /api/files/{id}/tables`), and `::embed{ref="<file>#x3"}` shows it live in a page, a name of one cell inside a paragraph
  as a value (`:embed{ref=…}`). A new version of the file is followed: names and tables by their name, a sheet renamed in
  Excel by its number, a range by its first row; a range whose first row changed shows a notice and is a problem until
  kept, and what is gone says so with the version, never quietly wrong. Who may not read the file sees neither cells nor
  its name; a read link shows a table only if its file was released and its maker still reads it. The file lists where
  its tables are used, the facts of a page name them, the list of problems names those that do not show, and the export
  of the files keeps their IDs.
- Spreadsheets as tables (ADR-31, [docs/tables.md](docs/tables.md)): UnderDoc reads `.xlsx`, `.xlsm`, `.ods` and `.csv`
  itself (`internal/sheet`, no new dependency) and answers the visible sheets, defined names and Excel tables of a file
  (`GET /api/files/{id}/sheets`), any range as it shows in the reader's language (`…/sheets/grid`, 500 rows a page) and
  as CSV without formula injection (`…/sheets/csv`). The stored results of formulas, number formats rendered from their
  codes (German or English by the browser's first language, held against what LibreOffice displays), merged cells,
  hidden sheets, rows and columns left out. Limits against zip bombs, entities, huge sheets and time; a file past them
  answers its reason (422); a page of a grid is at most 256 columns wide and a CSV at most a million cells, so a lone
  cell at XFD1048576 costs nothing. `.xlsm` is now recognised and previewed through the Office module like `.xlsx`.
- How spreadsheets become tables ([ADR-31](backlog/ADR-31-spreadsheets-as-tables.md)), before its code: a reader of
  UnderDoc's own for `.xlsx`/`.xlsm`, `.ods` and `.csv`; a sheet, a range, a defined name or an Excel table embedded by
  an ID local to its file (`<file>#x3`) and followed through new versions, with a notice where it cannot be followed;
  cached values, number formats in the reader's language, hidden stays hidden; rights, read links, export and search as
  for the file; limits against zip bombs, entities and huge sheets, and CSV without formula injection. Read only.
- The quota reaches the client of Samba (ADR-30, [docs/samba.md](docs/samba.md)): after each pass the companion gets the
  room of each shared library that a quota, the limit of the tenant or the storage of the hoster binds (the new request
  `room`), and smbd tells it through `dfree command`, so Windows shows it on the drive and Explorer refuses a copy that
  does not fit. A save over SMB that a quota or the largest size turns away is told to whoever saved it: once in their
  log, when the workspace opens, and in the profile under SMB share. **The companion changed:** its image must be built
  again; a companion from before keeps working without the room.
- A password typed as text (ADR-7, [docs/secrets.md](docs/secrets.md)): a line such as `Router password: hunter2`, or a
  row of a table with such a label, holds the page back in the editor before anything is sent, and the editor asks below
  the line: Keep it as a password makes a secret from the value and writes its reference in its place, It is not a
  password saves it as typed. Code, comments, placeholders and values already stored never ask; the first letters of a
  value being typed are not saved either.
- A link to read a page shows the images pasted into it and into the pages it released (ADR-29): they come through the
  address of the link (`/s/<token>/p/<page>/attachments/<id>`), only those the frozen page shows, and only while the
  maker of the link sees their page. A link of the page into the workspace becomes plain text, since whoever holds the
  link has no way in there; a link to a heading of the page itself stays.

- Passwords in the text (ADR-7, M-5, [docs/secrets.md](docs/secrets.md), migration 028): the text holds only
  `::secret{id="…"}`; the value is sealed by the vault (`UNDERDOC_SECRET_KEY`), each version on its own, and comes from
  the server on a click only (`POST /api/secrets/<id>/reveal`, same origin, `no-store`, 20 a minute per account), logged
  before it is answered. Whoever reads the page reveals and copies, or fewer that its managers name; a role lent by a
  share link does not count. A reference shows only on the page of its secret (embedded too), elsewhere "not available
  here", so copies, templates and imports take no values; moving a block takes its secrets along if the mover may reveal
  them. Never in the search, exports, the versions of a page, frozen links, the share or the logs.
- The editor makes passwords from the slash menu and the bar and shows them as masks with Reveal, Copy and Change; the
  page shows masks with Reveal and Copy; the settings of a page list its passwords with versions, readers and deletion.
- `underdoc rekey` with `UNDERDOC_SECRET_KEY_OLD`: every sealed value of every tenant (passwords of pages, TOTP, the
  client secret of OIDC, Samba hashes) sealed again under a new key; while the old key is set, both open.

- T-1, the part of LibreOffice ([backlog/T-1](backlog/T-1-measure-office-saving.md), `scripts/t1-libreoffice.sh`):
  LibreOffice 26.8 headless saves `.xlsx`, `.ods`, `.docx` and `.odt` over a real Samba share while smbd's audit records
  every operation. It saves into `lu<random>.tmp` and renames it over the file, so a right on a single file does not
  survive a save (rights stay per folder) and a file without read access stays hidden. The recordings are fixtures in
  `internal/share/testdata/t1`, replayed by `TestRecordedSaves` in every run.

- Samba (ADR-30, M-2, M-5, [docs/samba.md](docs/samba.md), migration 027): the folder of the tenant, each account's own
  folder and collections switched on by their managers appear as SMB shares, served by a companion container
  (`deploy/samba/Dockerfile`, Samba 4.24, an example in `deploy/samba/compose.yml`) that UnderDoc steers over a Unix socket
  without root (`UNDERDOC_SAMBA`, `UNDERDOC_SHARE_DIR`, `UNDERDOC_SAMBA_SERVER`). The working copy on disk carries each ID
  as `user.underdoc.id`; inotify and full passes take saves as versions by whoever saved (the save of Office through a
  temporary file and a rename included), new files and folders, renames and moves, and deletions into the trash; the web
  writes to disk and changes nothing while a file is open over SMB (`409`, and the facts panel says who has it). Roles
  become POSIX ACLs per folder; a folder someone may read without the folder above becomes a share of its own for them.
- App passwords for SMB in the profile (`/api/samba`): shown once, only the NT hash kept, sealed by the vault; a new one
  ends the old sessions. Administrators list and remove Samba users; managers switch the share of a collection in its
  rights dialog, which also says that Samba knows rights per folder only.
- `scripts/check-samba.sh` in the required check: the working copy against two real companions (two tenants) with
  `smbclient`.

- How Samba is built ([ADR-30](backlog/ADR-30-samba-share.md)), before its code: a companion container per tenant with
  smbd and a helper on a Unix socket, so UnderDoc never runs as root; an app password per account; a working copy on
  disk for shared libraries with the ID as an extended attribute and inotify; POSIX ACLs per folder from the roles.

- The log keeps an entry 365 days (ADR-29, [docs/rights.md](docs/rights.md), migration 026): per tenant, set by its
  administrators from 30 to 3650 days in the section Log of the tab Rights (`GET|PUT /api/log/keep`), the change logged.
  The job that empties the trash deletes older entries of every tenant.
- Administrators transfer what an account left behind: "what may they do" in the tab Rights lists what it owns by title,
  each with Transfer; the administrator sees nothing of the content, and the log keeps the transfer.

- The log of access and changes (ADR-29, M-5, [docs/rights.md](docs/rights.md), migration 024): opening and changing
  objects once per account, object and hour; roles, inheritance, owners, groups, members, administrators and links each
  time; share links opened, used, a wrong password and uploads through them. Nothing private is logged. Administrators read
  all of it in the tab Rights and in the administration of the profile, everyone else what they did and what happened to
  what they manage (`GET /api/log`).

- The rights in the workspace (ADR-29, M-5, [docs/rights.md](docs/rights.md)): the rights dialog of pages and
  collections (owner and transfer, inheritance, roles for everyone, groups and persons, share links with the embedded
  pages to release), owner and who sees a page in its facts panel, and the tab Rights in nav1 with groups, users, share
  links and the access check ("what may someone do", "who sees something"); Users and groups in the administration of the
  profile. Commenting without editing is a role of its own, on the whole page and on one block.
- Taking back an administrator: an administrator makes a local account an administrator or takes that back, never their
  own; whoever stops administering the tenant stops administering its organization in the time tracking where UnderDoc
  made them do so.

- Share links (ADR-29, M-5, [docs/rights.md](docs/rights.md)): whoever manages an object makes a link with a mode (read,
  upload only, comment, edit), an optional expiry and an optional password; only the hash of the token is kept. A page
  is shown frozen as it was when the link was made or renewed, with only the embedded pages its maker released; a file or
  a folder of the files shows its current files; upload only takes files under new names and shows nothing; a link to
  comment or edit gives its role to the accounts that open it while signed in. Links are listed with maker, expiry and
  users, and revoked (migration 023).

- Roles for persons, groups and the tenant (ADR-29, M-5, [docs/rights.md](docs/rights.md)): owner, manage, edit,
  comment and read on every object of the documents and of Files, inherited down the tree, narrowed by breaking the
  inheritance (which copies what held from above), ownership transferred with the former owner keeping edit. Local
  groups made by administrators, and groups taken over from OIDC and the gate. One function of the database decides the
  role, and every query that lists, finds or opens objects asks it, embeddings and search included; the index keeps
  readers as persons, groups and the tenant and is filled again once. Administrators manage rights, not content; private
  notes stay private. API under `/api/objects/<id>/rights|grants|inherit|owner`, `/api/groups` and `/api/people`.

- The decision on rights (ADR-29, M-5): roles owner, manage, edit, comment and read for persons, groups (local, or
  taken over from OIDC and the gate), the whole tenant and links; only allowing, narrower by breaking the inheritance;
  administrators manage rights, not content; the tree an object lives in decides, and shared folders set a limit (T-9).

- The module **Time tracking** (ADR-25, M-24, off by default, [docs/time-tracking.md](docs/time-tracking.md)):
  EightPerDay, embedded at a pinned version, runs below `/time/` with UnderDoc's sign-in and in the tenant of the
  request. Its tables come with the prefix `time_` from its own migrations in UnderDoc's flow and are held to the
  guard of ADR-23; the door "time tracking" is part of the separation test of the web. The tenant is an organization
  there, accounts are persons, and administrators of the tenant administer the organization; what a person tracks
  privately only they see. Time and Vacation of the private area open its pages in a window of the workspace, in a
  frame that a redraw of the workspace leaves as it was. `GET /api/time/absences` lists the user's absences for the
  calendar of M-18.

- The hoster renames a tenant, and deletes an archived one for good with its ID typed: its rows in every table, its
  addresses, its files and its search index ([docs/tenants.md](docs/tenants.md)).

- The Resources tab is real for values and snippets (M-3, [docs/parts.md](docs/parts.md)): `GET /api/snippets` and a
  count of uses on `GET /api/values`, both counted in pages the reader sees; databases and external sources say "(demo)".
- The facts panel of a page names what it embeds: values by name, parts, sections, blocks and pages (`embeds`).
- **Move to page** in the menu of a block, while reading and while editing.

- Files are found by their text (M-2, ADR-24, [docs/search.md](docs/search.md)): the text of the current version of a
  file, and of the attachments of a page, goes to the search service with where it came from, read by who may see the
  file. Triggers of the database (migration 020) queue the file or page when a text, a version or an attachment comes;
  a source that finds more raises its version, and every index is filled again once.
- The text of images in the browser (ADR-24, [docs/files.md](docs/files.md)): Tesseract.js with the language data `deu`
  and `eng`, built from the lockfile in `web/tesseract` and served by UnderDoc itself; only its worker may compile
  WebAssembly.
- `deploy/compose.yml` with the services next to UnderDoc ([docs/services.md](docs/services.md)): Meilisearch and
  Mailpit, OpenSearch and Gotenberg as profiles, every port on loopback, the key from `.env`, pinned by digest and moved
  by Dependabot; `scripts/check.sh` checks the file.
- `UNDERDOC_SEARCH_KEY`: the key of the search service from the environment, for a container that gets it from a `.env`
  file; with `UNDERDOC_SEARCH_KEY_FILE` as well, UnderDoc refuses to start.

- Modules (ADR-25, [docs/modules.md](docs/modules.md)): `UNDERDOC_MODULES` allows modules and sets their defaults, the
  hoster narrows them per tenant, the administrator of a tenant switches them (`/admin/modules`), and each user hides
  what is on (`/account/modules`). Off means no route, no entry and no job, and never deletes data. Documents and Files
  are the first modules; `module.All` is the registry the later ones join.
- The hoster administration (ADR-23, [docs/tenants.md](docs/tenants.md)) on `UNDERDOC_HOSTER_HOST`: make tenants with
  the invitation of their first administrator, lock, archive and restore them, set limits on users and storage (pages and
  files together), the modules they may use and domains of their own. It sees counts, never content. Limits hold for
  every way an account, a block or a file comes in.

### Changed

- OpenSearch 3.10.0 in the tests, the CI and `deploy/compose.yml` (replaces Dependabot's pull request, which only moved the
  Dockerfile). The shared search tests and the German corpus give the same numbers as on 3.9.0, so the table in
  [docs/search.md](docs/search.md) only changes its version. The release notes list no change that touches the index
  (removed: the experimental Views, the macOS x64 archives).
- Meilisearch 1.57.0 in the tests, the CI and `deploy/compose.yml`. The Compose file sets `MEILI_UPGRADE_DB`, so a new
  image takes over the database of the old one instead of refusing to start; the upgrade is not atomic, so
  [docs/services.md](docs/services.md#updating-meilisearch) says how to take a snapshot first. The search engines of
  `deploy/compose.yml` now follow the pins of `scripts/search` like the services of the CI (`tests/test_repo.py`), and
  Dependabot moves them only there, so one update changes every place. `scripts/check-services.sh`, a new step of the
  CI, starts the services from the Compose file: Meilisearch has to take over a filled database of the version before,
  and Gotenberg has to convert a real spreadsheet through the client of the preview (tag `office`). A test proves that
  an index the search service lost is filled again although the database records it as built.
- C22 vendored at `6d8a2ae` (C22 #155), the last two bridges gone
  ([T-12](backlog/T-12-workspace-from-c22-building-blocks.md), [docs/editor.md](docs/editor.md#built-from-c22)): a
  heading in the editor has the room it has when read from C22, `editor.css` keeps no bridge; the list of the share
  combobox (rights dialog, new collection) leaves a section that scrolls (`data-popover-fixed`, upwards when there is no
  room below), so the steps of a new collection scroll within the dialog again; the drawn table in the editor stands in
  the box and frame it has when read; typing into the combobox no longer leaves the lines of empty groups.
- C22 vendored at `a023d57`, its old app workspace removed there (C22 T-20), and the last bridges of the switch gone
  ([T-12](backlog/T-12-workspace-from-c22-building-blocks.md), done, [docs/editor.md](docs/editor.md#built-from-c22)):
  the live preview of the editor says what a line, a mark or a widget is by C22's `data-md` and takes its look from C22,
  so `editor.css` keeps no look of its own, only what CodeMirror's parts need to sit in `.editor` (each rule says why);
  headings in the editor now have the sizes of the page when read (the pack's `--editor-h1`…`-h4`), a quote stands in
  with a bar and is italic as when read, inline code and a code block look as when read, and a Markdown sign left
  visible on the cursor's line is muted by C22; until C22 has it, a bridge in `editor.css` keeps the room above and below
  a heading as when read. The syntax colouring of CodeMirror (`@lezer/highlight`) went with it: no
  rule used it. Choosing whom to share with, in the rights dialog and when making a collection, is C22's grouped
  combobox, filtered by typing, each entry with the icon of its kind: the workspace loads Basecoat's core and its
  combobox alone, which take over nothing the workspace draws (a test proves it). The row of a spreadsheet a hit named
  is C22's current row (`aria-current`), no longer drawn as a selected one.
- Dialogs, the pages outside the workspace and the table view of a spreadsheet from C22's building blocks, and the root
  class of C22's old app workspace is gone ([T-12](backlog/T-12-workspace-from-c22-building-blocks.md), steps 5 and 6,
  [docs/editor.md](docs/editor.md#dialogs-and-pages-outside-the-workspace)): UnderDoc emits no class of the old block any
  more, and the class check finds every class the server writes as well (an embedding, a mask, a table) and fails on a
  class of the old block. The rights dialog shows owner and inheritance as entries with their action, each grant with the
  icon of its kind and a cross to take it back, and a role from above as a split badge (origin, role); a new collection is
  made in two steps, its name and then Share with (Enter in the name still makes it at once, shared with nobody); the
  passwords of a page are entries; the log in the tab Rights is a timeline; a dialog scrolls within the height of the
  screen instead of 420px. The table view shows the sheets as tabs and the sheet as C22's grid: a marked range shows on
  the letters and numbers of its columns and rows too, the cell it began at is framed, and numbers stand at the end of
  their cells (they never did: the script read the kind of a cell as a letter, while it comes as a number). Tables in
  pages mark numbers the same way, and the page behind a share link is C22's public page (its frozen page typeset, its
  files in a table that wraps). The workspace loads `c22.js` for the steps of the dialog; `data-behaviour="app"` keeps it
  out of the workspace, which a new test proves with a spy on every change c22.js makes. The values of a saved search are
  disabled until they can be changed (M-8), so c22.js does not toggle them. Without the root class, what the old block
  set for everything below it is gone: a link in a page is underlined and a table head plain as C22 typesets them, and
  the quiet lines of nav3 take the size of its hints. Choosing whom to share with stays a `select`
  with groups: C22's grouped combobox needs Basecoat's script, which the workspace does not load.
- C22 vendored at `bad252a` ([T-12](backlog/T-12-workspace-from-c22-building-blocks.md), after step 4): the looks the
  menus and views lacked come from C22 now, so their bridges are gone. The current hit of Find on the page is C22's
  `mark[aria-current]` (framed and bold), the element whose comments are open `.comment-anchor[data-comment-focus]` (for
  a table its wrapper, which is the anchor of its bubble), the icon in the head of a drawer has its size from the drawer,
  context menus have the pack's 13px rows, the drawer begins below the head of the window, and a module that is off says
  `✗ Off` beside the one that is on.
- Menus, drawers, panels and the other views of the workspace from C22's building blocks
  ([T-12](backlog/T-12-workspace-from-c22-building-blocks.md), step 4, C22 at `ec39f36`,
  [docs/editor.md](docs/editor.md#the-workspace-around-it)): right-click menus and the menus of the tab row are C22's
  `.context-menu`, More a `.dropdown-menu`, New in nav2 and in a collection a `.command`, New of the top row the popover of
  its button, the quick search a `.command`, a message `.toaster > .toast`; the gear, the comments and the assistant are the
  window's `aside[data-drawer]` (settings as `.button-group`, facts as `dl`, comments as `ol.timeline`, the assistant's
  bubbles in a log); profile, settings, administration and the tab Rights are a `.card` in nav3 with `.item` lists; mail
  and news are `.item` entries, to-dos `label.item` with a checkbox (ticked on change), the month `table.month-sheet`, a
  board `.board`, a saved search a `.filter-bar` with hits as `.item`s; content without blocks uses `.alert`,
  `table.table`, `code`, `.empty[data-dropzone]` and `figure.card`, so the class `doc` is gone. Every menu and popup hangs
  inside the `.workspace`. What shows differently: menus are the pack's (16px icons, a heading line), the drawer lies over
  the head of the window as C22's does, the clock-in is an outline button that stays pressed, the general tab no longer
  vanishes from the tab row while it is dragged, and a toast does not slide in again with every redraw. Two looks C22 does
  not have yet are bridged with its utilities (`bridge until C22` in the code): the current hit of Find on the page and the
  element whose comments are open.
- The editor and its parts from C22's building blocks ([T-12](backlog/T-12-workspace-from-c22-building-blocks.md), step
  3, C22 at `ec39f36`, [docs/editor.md](docs/editor.md#built-from-c22)): the page in the editor is C22's `.editor`, each
  block while reading a `div[data-block]` in the typeset flow with its handle `.editor-handle` (the class `doc` of the
  old block stays only on content without blocks), the slash menu `.command`, questions in place `.item`, a block used
  elsewhere `[data-used]`, a part `[data-part]` with its frame and name, an embedding `figure.editor-embed` (in the
  editor a badge), what happens where something in use goes a card over the workspace, quick notes a grid of cards,
  comment bubbles `.comment-anchor`, the source view `pre.code-block` with line numbers. What shows differently: the
  menu of a handle is the pack's menu (a little wider rows, 16px icons), the name of a part stands above it, a block
  used elsewhere has one frame round its lines while the cursor is in it, a value that looks like a password is
  underlined in waves by C22's utilities, a line or a space between entries is C22's `hr`, a collection kept open shows
  the pack's thick line instead of a pin, and a card of the quick notes has no speech bubble beside it (its handle has
  Comment with the count). What C22 lacked for the editor it got along the way (C22 #144, #145), so UnderDoc keeps no
  look of its own for it. A page frozen for a link before keeps its old markup, and its tables are still taken out when
  its maker no longer reads the file.
- The frame of the workspace from C22's building blocks ([T-12](backlog/T-12-workspace-from-c22-building-blocks.md),
  step 2): the top row, nav1 to nav3 with their lists, the windows with their tabs, the head of a window (path, tags,
  what others may do, tools, title, the button for reading or editing), the document column and the status line are
  C22's `.workspace` and its parts, the look the pack `underdoc` (C22 at `4bc20af`). What shows differently: the path
  separates its parts with a chevron, the tags are square chips, the sections of a page open as a menu under a small
  button, the find on a page is one field with its buttons, the entry open in the window says "open" in the list, a tab
  being dragged leaves a framed place and the window shows where it lands ("New column", "Move here", "Open here"), a
  collection kept open carries a pin, and a single window without tabs has no tab row (on a phone the row stays for
  the button "Window and tabs", which sits beside New elsewhere). The phone form starts below 48rem (was 760px), where
  nav2 and nav3 open over the window; there the tools of a window are the small size, and the status line shows the
  words and the format. Menus,
  drawers, the editor and the other views keep their old form until the next steps; drawers now lie over the whole
  window, its head too, as C22's do.
- Every page takes C22's layout pack `underdoc` (`c22-underdoc.css`, C22 at `6cff0e0`) instead of `vega`: UnderDoc's own
  look on C22's building blocks, the first step of moving the workspace off C22's old app workspace
  ([T-12](backlog/T-12-workspace-from-c22-building-blocks.md)). Corners are a notch tighter and prose leads a little
  closer on the sign-in, share and message pages; the workspace itself does not change yet. The class check now also
  reads every class the scripts of the workspace and the editor write.
- A file or folder of the view Files is made and renamed only with a name a file system takes (not `.` or `..`, no `/`,
  `\` or control characters), as an upload already required; one from before stays off the share. In a library shared over Samba a single file no longer breaks the inheritance (ADR-29).

- **A new collection at the top belongs to its maker alone** until they share it (ADR-29, decided on 2026-11-19,
  [docs/rights.md](docs/rights.md)): it grants nobody a role, not even the whole tenant, and is still not private. Its
  dialog asks for the name and has the step "Share with" (everyone, groups, persons, each with a role; by default
  nobody), granted through the API of the rights dialog. The same for a new collection of Files and a copy made at the
  top. Collections made before keep what they granted. The level "" at the top (`/access`) now means nobody instead of
  edit, and the overview of a collection at the top offers "Nobody".

- The time tracking runs EightPerDay `50e5120` (was `f388147`, EightPerDay T-17 and T-18): notes, projects, the
  details of a day and its incomes in an approved week change only through a change request with a reason, a note of a
  managed employer says who sees it, and the core refuses to write the details or incomes of a locked day
  (`core.ErrLocked`), so UnderDoc's store refuses them too and the page tells why
  ([docs/time-tracking.md](docs/time-tracking.md)). No migration; the records carry new JSON fields.
- The time tracking runs EightPerDay `f388147` (was `de9f1ea`, EightPerDay M-6): the start page is one sheet in three
  views (table, journal, a grid per week) with a level of detail, each field saving itself, and the view kept per person.
  Its list and every week are gone, so the list of Time in nav3 names the sheet instead
  ([docs/time-tracking.md](docs/time-tracking.md)). No migration of its own changed; the embedding stays as it was.
- The time tracking runs EightPerDay `de9f1ea` (was `338593b`): hours of half a day (`4v`, `4n`) and half a day of
  leave next to work, pay for half days, and standby with its pay and as working time
  ([docs/time-tracking.md](docs/time-tracking.md)). The embedding stays as it was.
- The access log names the address of a share link or an invitation without its token.

- The level for all others of ADR-20 is now the role of the whole tenant (migration 022): a narrower level below breaks
  the inheritance; the writers of the folder of the tenant are a group with the role edit. The owner of an object now
  manages what lies below it. The export writes `inherit: false` and `access: none` where they apply.

- The pages of signing in and of the administration use the building blocks of C22 0508dbf: the sign-in is C22's
  card (the card is the form of the password, other ways above it set apart by "or", registration as its action), a
  link that works once sits in C22's field with a button to copy it, the hoster sees what a tenant uses against its
  limits as a bar (`progress.progress`, ⚠ nearly full and ✗ full also in words), and the log of sign-ins marks its
  results as badges.
- The storage a tenant uses is a counter that triggers keep (migration 021), no longer summed over every block and file
  on each write; what each tenant used before is counted once by the migration.
- The CI runs Meilisearch and OpenSearch as services of its job (also started by ci-local); the hygiene test holds their
  images to the pins of `scripts/search/Dockerfile.*`.
- C22 vendored from 0508dbf (C22 #126, #127), which takes over the rules UnderDoc had kept
  "until C22 has them" (ADR-22): the question before something in use goes (`.wayspop`, `.wayitem`, `.wayrow`,
  `.waysame`), a part in running text and its boundary while reading and in the editor (`.partedge`, `.partlabel`,
  `.cm-ud-part`), and the note where something embedded was removed, with its chips. They are gone from the editor's
  stylesheet. The preview of a file sits in C22's frame (`figure.preview`), an upload shows C22's bar
  (`progress.progress`), and the place a search jumped to is C22's current mark (`mark.cur`). The class check now also
  covers these classes, which the script and the editor draw.

### Fixed

- `TestDropOntoAndAcross` failed on a starved host: the app reads how long the pointer waited on the middle of an entry on
  the page's clock, and the test checked "not yet onto it" after a fixed pause, which a stall of 300 ms or more outran.
  The test now holds the page's clock (`freezeClock`) and lets the wait pass on demand (`advanceClock`).
  `UNDERDOC_BROWSERTEST_STALL_MS` stalls the test between pointer events to try this (400 fails the old test).
  `TestActionsInTheRightsDialog` read `/api/me/agents` once right after sending the form, before a loaded host had
  answered; it now asks until the server keeps the change (fails with `UNDERDOC_BROWSERTEST_LATENCY_MS=400` before).

- Browser tests that failed on a loaded host and passed alone: `TestEveryPageIsClean` read `document.fonts.check` once
  after the page was drawn, but a font loads when the first text needs it, so it now waits for it; the drag tests waited
  a fixed 500 ms before reloading and expected the order or the access level already stored, so they now wait for the
  requests of the page to be answered (`settled`) and for the order to show. `UNDERDOC_BROWSERTEST_LATENCY_MS` and
  `UNDERDOC_BROWSERTEST_CPU_SLOWDOWN` slow the browser down to try this; with a latency of 250 ms the old tests failed and
  the new ones pass. `TestTheWaysOfAPartInUse` could not be made to fail again, so its failure message now carries the
  status history of the editor.
- A password typed as text whose value is emphasis to Markdown (`pw-_x_`): the editor hid the marks inside the value
  while it asked about it, so the question showed `pw-x` in italics while Keep it as a password seals `pw-_x_`. A value
  the editor asks about now shows as typed; Markdown that reaches into it is neither hidden nor drawn. This, not a lost
  key or a redrawn workspace, was the flaky `TestAPasswordTypedAsText` in CI ("the value is not marked", 18 of 20
  characters): one random value in 64 started with `_`. The test now types that shape every time and checks that
  nothing of the value stays behind its reference.
- A password typed as text: once the start of a value was long enough, the editor asked about it, and letters typed
  after it did not end the question until the next save. Meanwhile only the start was underlined, and Keep it as a
  password would have made a secret of the start and left the rest as text in the page. A question now goes as soon as
  its value is no longer the whole value of its line, and the next save asks about the whole value. Seen as a flaky
  browser test in CI (`TestAPasswordTypedAsText`, all but the last two letters marked); the test now pauses before the
  last letters and checks that the question about the start goes at once.
- The scripts that run test containers (`scripts/search-engines.sh`, `check-image.sh`, `check-samba.sh`,
  `t1-libreoffice.sh`) removed them without their anonymous volumes, so every run left some behind. They are removed
  with `-v` now, and `tests/test_repo.py` holds every removal in `scripts/` to it.
- The OpenSearch of the tests (`scripts/search-engines.sh`, the service in CI) no longer depends on how full the disk of
  the host is: above 90 % its disk watermark blocked creating an index and the search tests failed with
  `index_create_block_exception`. It runs with `cluster.routing.allocation.disk.threshold_enabled=false`;
  `deploy/compose.yml` keeps the protection, and `tests/test_repo.py` holds both.
- A test run that was killed (a timeout, an aborted suite) left its PostgreSQL running and its folder behind
  (`internal/db/pgtest`), for days and gigabytes. Every folder now names its test binary, and the next start stops the
  server of a folder whose binary is gone and removes it; only its own folders, never a running run's or another
  program's.
- The browser tests of the search waited for a change to reach the index only as long as for the workspace to draw (five
  seconds), though it passes the queue, the indexer, the engine and a search; a stall of the engine under load made
  `TestQuickSearchJumpsToTheSection` fail. They now wait up to 30 seconds for the search to find it, and say what it
  answered last.
- A password typed as text that ended in `_` or `*` (`hunter2_`) lost that character: the editor took it for the close of
  an emphasis, made a secret without it and left it in the page. Marks of emphasis are now dropped only when they are
  Markdown: a pair around the value, the end of a bold label, or the close of a bold opened before the label (ADR-7).
- A save over SMB that a quota turned away was written over by the database's content in the same pass, so it was lost
  instead of staying on disk without a version as ADR-30 says; now it stays, and each pass takes it up again (ADR-30).
- Taking a folder into something private now waits for whatever is being made or handed over at any depth below it, not
  only directly in it, so a page of someone else made at that moment deep inside never goes private with it (ADR-29).
- The form to transfer what someone left behind chooses nobody until the administrator does, and does not offer the
  account whose things they are; before, it chose the first account of the list, and sending it as it was gave the
  object to that account.
- The table of building blocks in the concept still named TipTap as the editor; it is CodeMirror 6 (ADR-21).
- The limit of 20 reveals of passwords a minute per account is counted in the log of the database, under a lock per
  account, so several instances behind one address no longer multiply it and a restart no longer resets it (ADR-7).
- A page that went into the trash while one of its parts got a new master brought the part back a second time when it
  was restored: the part now leaves the page in the trash, and the version says where it went.
- A block held at the edge of a page scrolled it by the frames the browser drew, so a busy browser scrolled less in the
  same time and the block landed short: it now scrolls by the time held.

### Security

- **Review of B-3** (B-4, found by the team wiki): an allowed service account no longer takes the administrator's role
  or the role to create spaces from the gate, and the checks of the administration and of spaces refuse it on their own
  as well (`administers`, `maySpace`); the admin of a group no longer archives it by putting it inside a group they
  administer too; the counts beside the hits of a search come from the checked hits, so they never tell of a page the
  reader may not find; "what may X do" leaves out an allow through an archived group, and for a service account one of
  the tenant or a role of the gate; an archived group becomes no new reader of a password. Documented: in the way back
  (`UNDERDOC_GATE_KIND=legacy`) a service account nobody allowed is refused only where the proxy sends its kind, with a
  warning at the start; a service account gets the allow of the local groups its group is inside (ADR-36). Tests of the
  attack round, also deleting for good with a wrong name (400) and without or with another origin (403).

- Spreadsheets as tables, attack round (ADR-31, [docs/tables.md](docs/tables.md#limits)): small files could exhaust
  memory or CPU after reading, in the reader, the table view, embeddings, CSV downloads and the search indexer. The text
  of the cells of a workbook now counts as often as it stands (100 MiB; a shared string or a repeated cell of a few
  bytes could become gigabytes once written out); a format shows a cell's text at most 32 767 characters long; hidden
  rows and columns are kept once and only up to the content (2 097 152 in a workbook); a page of a grid cuts merged areas
  at its edges and stops at 8 MiB of text; finding the first row of a range, writing a CSV and building the search text
  go through the cells once; the directory of a zip is counted before Go's reader loads it (for Office text too). The
  one sheet of a CSV is named after its own file when another file has the same bytes. What was read is kept as
  `-sheet-2`, so every workbook is read once more.
- Spreadsheets as tables, attack round (ADR-31, [docs/tables.md](docs/tables.md#csv-without-formulas)): a CSV download
  quotes every field, since German Excel and LibreOffice split at the semicolon and a text such as `x;=1+1` written bare
  became a formula there. A file keeps at most 10 000 tables with an ID and an anchor at most 256 texts of 256
  characters, so a reader who chooses tables cannot fill the database. An OpenDocument sheet hidden by a common style of
  `styles.xml` stays hidden.

- Samba, known limit ([docs/samba.md](docs/samba.md), ADR-30): a user who reaches a folder only through passage on the
  way to their own share can confirm a guessed name there, not list it or read it. Not fixed on purpose (it would need
  `CAP_SYS_ADMIN` in the companion); the test holds that listing and reading stay closed.
- Samba after an attack round (ADR-30, [docs/samba.md](docs/samba.md)): a change on the share whose writer neither the
  audit nor a Samba user owning the file names is no longer taken as the owner of the object but put back (something new
  stays on disk untaken), and the log says so; the audit keeps only operations that change something, numbered, so a
  flood of listings pushes nothing out and a gap is logged. Hard links made over SMB2 end at the next pass instead of
  handing an object's ID to a second name. A file moved to another folder or saved through a rename gets the ACL of its
  folder. Sharing a collection that holds a file breaking the inheritance, or moving one into a shared library, is
  refused naming the files, and one that is there anyway stays off the disk. A library that stops being shared (or the
  folder of a user whose app password went) gets a last pass first and stays on disk while something there is not taken.
  A Samba user may not take the name of a share. Folders named like temporary files (`*.tmp`, `._*`, `~$*`) are ordinary
  folders, and no share path holds `%`. The companion changed (`cmd/underdoc-samba`): its image must be built again.
- Passwords in the text (ADR-7, [docs/secrets.md](docs/secrets.md)): a block moved with its secret is logged on the page
  the secret leaves too, so a move into private notes leaves a trace.
- The rights of ADR-29 after an attack round ([docs/rights.md](docs/rights.md)): moving an object to another place
  needs manage on it (reordering within its parent stays with edit), so whoever only edits no longer becomes its manager
  by moving it into a collection of their own; only what is wholly one's own goes into something private, and its grants
  and links end there, logged; deleting and purging refuse when something below breaks the inheritance and shuts the
  deleter out; versions of pages and files are for edit; a link to read a folder shows only what its maker sees now,
  object by object; an upload through a link takes its name when the file is made and never becomes a version; search
  paths show "…" for levels not every reader sees (the index is filled again once); "what may X do" names nothing
  private; taking back administrators is decided under a lock in the database, so two at once never leave a tenant
  without one. Migration 025 gives the group of writers edit again in the narrower folders of the folder of the tenant,
  as under ADR-20.

### Added

- Sign-in built in (ADR-23, [docs/sign-in.md](docs/sign-in.md)), chosen per tenant: local accounts with a passkey
  (WebAuthn, the default), with a password and a TOTP code, or with a password alone; OIDC with any provider (PKCE,
  state, nonce; the account named by `preferred_username`, groups from a claim); and the gate in front. Registration is
  off by default; administrators invite with a link that works once, also from `underdoc invite`. Passwords as Argon2id,
  a limit against guessing, sessions as `__Host-` cookies (`HttpOnly`, `Secure`, `SameSite=Lax`) whose hash the database
  keeps, every sign-in logged. Pages: sign in, invitation, register, "Sign-in and security" of an account, and
  "Sign-in" of the administration.
- `UNDERDOC_GATE` decides whether the headers of a gate may count: an instance that ran behind a gate keeps it, unchanged,
  a new one starts with passkeys, and only whoever runs the instance lets tenants switch a gate on.
- A vault for secrets of other systems (package `vault`): AES-256-GCM under `UNDERDOC_SECRET_KEY`, bound to tenant and
  name, written and used but never shown or logged. It holds TOTP secrets and the client secret of OIDC.

### Added

- Parts and sections (ADR-22, M-3, [docs/parts.md](docs/parts.md)): a few words inside a paragraph are a part, marked by
  two point markers in the Markdown (`<!-- part t2 -->…<!-- /part t2 -->`, with `name="…"` a value) and addressed as
  `<page>#<block>.<part>`; a block that opens with a heading opens a section (`<page>#<block>.section`) up to the next
  heading of its level, and it grows with the original. Both are embedded with `::embed{ref=…}`, and a part also inside a
  paragraph with `:embed{ref=…}`. A part may cut through formatting: it is cut out of the parsed paragraph, with formatting
  open at its edges closed and opened again (table test and fuzz test). Marking (`POST …/blocks/{block}/parts`) snaps to
  atomic elements and stays in its paragraph; a copy (`POST …/blocks/{block}/excerpt`) is plain Markdown without markers;
  `GET /api/objects/{id}/uses?ref=` names every place of use. The list of problems names parts and sections that are gone,
  the export keeps the markers, and an import relinks inline embeddings too.
- Deleting something in use asks for its way (ADR-22, [docs/parts.md](docs/parts.md)): a block, the text of a part or a
  page of which something is embedded elsewhere. A dialog of the workspace names each thing with every place of use, with
  nothing chosen in advance: delete everywhere (each use shows who removed it and when, and Restore brings every use
  back), a copy in every use the viewer may change (others keep a placeholder, their owners a notice and "Keep a copy
  here"), or a new master among the uses, into which the content moves while every other reference is rewritten in the
  same transaction and the old address redirects. The server refuses such a change without a way (409). Moving a block
  into another page (`POST …/move {"page"}`) rewrites references and redirects the same way. New tables
  `removed`, `redirects` and `notices` with their tenant and row-level security; a version says where a copy came from.
- A part embedded inside a paragraph reads as the text around it, with a faint dotted line under it.
- Parts in the editor and while reading (ADR-22): with text marked, the bar copies it as plain text, makes it a part and
  copies its address, or makes it a value with a name; the address of a part pasted into a paragraph embeds it there.
  The markers of parts are hidden and atomic and never go on their own; the cursor in a part, the pointer over it while
  reading, or a finger on it shows its boundary and "Used in N places". `GET /api/values` lists the values.
- Tenants (ADR-23, [docs/tenants.md](docs/tenants.md)): every table carries its tenant, and PostgreSQL row-level
  security keeps tenants apart; a query without a tenant sees nothing. `UNDERDOC_TENANTS=one` (the default) keeps
  everything in the tenant Main, where the existing data moves; `many` finds the tenant by the host name, a subdomain of
  `UNDERDOC_TENANT_DOMAIN` or a domain of its own. A locked tenant answers 403, an unknown host 404. The folder source
  belongs to Main. `underdoc tenant add`, and `--tenant` for export and import. A connection as superuser steps down to
  the role `underdoc_app`; one with `BYPASSRLS` stops the start. The trash empties itself per tenant.
- A guard test fails for any table, also a later one, without tenant column, forced row-level security, a tenant-only
  policy, the tenant in its key and in every reference; a separation test goes through every door of the web.

### Changed

- C22 vendored from 572a276 (C22 #123), which takes over the looks M-8 had kept for itself: the outline and label of a
  block used elsewhere (`.cm-ud-used*`), the table tools as a group of the bar (`.btool .bgroup`, which wraps on a phone
  instead of scrolling), and the templates with what each is for, under its name in New at a collection and as cards in
  New in the top bar (`.tplcards`). The editor bundle drops its own rules for them.

- Every image published from main now also opens the pin PR in the fleet repo (job `fc-pin` in `image.yml`, kit script
  `scripts/_release_automatik.py`, target from the variable `PIN_REPO`): the new `main-<sha>` with its digest replaces the
  pin there; the fleet repo's start probe and auto-merge take it from there.
- Dependabot updates of `docker/setup-buildx-action`, `docker/login-action` and `docker/build-push-action` merge by
  themselves: they run only in `image.yml` on `main`, which now accepts them after the merge
  (`NACH_MERGE_ABGENOMMEN`). If that run fails, no new image is published. #50 had been waiting for a manual merge.

### Added

- Images pasted or dropped into the editor become attachments of the page (ADR-28): uploaded in chunks, shown on a line
  of their own in the editor and in reading, listed in the facts of the page, where "Move to the files" makes one a file
  in the files of the space or the user's own folder, and the page shows the file from then on. Blocks show images of
  the content store by their addresses (`/api/pages/<id>/attachments/<a>`, `/api/files/<id>/content`).
- The text of files for the search (ADR-24, docs/files.md), three ways, each allowed by the hoster
  (`UNDERDOC_TEXT_WAYS`) and switched by the tenant and each user: the uploader's browser reads PDF with pdf.js, a queue
  on the server reads PDF, Office and text files in Go (zip bombs refused before unpacking, limits on size, time and
  tries) and images with Tesseract where it is installed (`UNDERDOC_TESSERACT`), and a model for OCR of scans plugs in
  with M-13, with a quota of pages per user and tenant. Every text is kept with where it came from.
- Previews of files (ADR-28, docs/files.md): images get a small picture made on the server with Go alone (no decoding of
  images with more than 50 million pixels), PDF shows in the window through pdf.js, built from its lockfile in
  `web/pdfjs` and served by UnderDoc itself (Apache-2.0, licences beside it), and Office files show the same way when the
  optional Office module, a Gotenberg service at `UNDERDOC_OFFICE_URL`, converts them to PDF.
- Files of M-2 without Samba (ADR-28, docs/files.md): a content store keeps every version of a file and every attachment
  of a page as a blob named by its SHA-256, once per content and apart per tenant (`UNDERDOC_STORE_DIR`). The view Files
  shows its roots in nav2, the folder of the company, the user's own folder and collections (addendum to ADR-28), and one
  folder at a time in nav3, where files are uploaded by a button or by dropping them from the desktop; a file opens in
  the window with a preview of images and video, its versions with download and restore, and the trash. Uploads come in
  chunks of 8 MiB and resume after a break; their declared size counts against the quota of the user's folder, the
  collection and the tenant from the start. A file uploaded again under its name becomes a new version, and versions are
  thinned after 30 days to one a day and after 90 days to one a week (configurable). The type of a file comes from its
  content; only raster images, text, sound and video show in the browser, everything else is downloaded, and nothing
  served from the store runs. Pasted images are attachments of their page and can be moved to the files; a collection of
  the documents can name the files of its space. `underdoc export` writes the files with every version next to the
  documents, and `underdoc import --files` brings them back, each content checked against its hash.
- Quick notes are a document type (ADR-16, M-8): a board of small cards in the private notes, newest first, with a field
  on top to add one; each card is a block of the board. New with Quick notes chosen puts a card there without choosing a
  place first, New with a collection makes a page there, and the last choice stays with the account. See docs/editor.md.
- Templates start new pages (M-8): New at a collection and New in the top bar offer UnderDoc's own (Meeting notes, How-to,
  Runbook, Decision) and every page offered as a template from its gear; the page starts with the template's blocks and
  opens in the editor. A template of one's own stays where it was written, with its owner and access. See docs/editor.md.
- Blocks of a page are aligned left, center or right from the menu of their handle, in reading and in the editor (ADR-16,
  M-8). The alignment is kept with the block, not in its Markdown (`PUT /api/pages/{id}/blocks/{block}/align`), makes no
  version, goes along with a copy, and the export writes it into the block's marker (`<!-- block b3 align=center -->`),
  which an import reads back.
- The gear of a document of the database keeps its width (slim, wide, full) and where its contents show (marker, side,
  hidden) for everyone who opens it (ADR-16, M-8): `PUT /api/objects/{id}/view`, kept in the database, carried to the
  workspace with the tree, kept by a copy and written into the front matter of the export (`width`, `contents`), which
  an import reads back. The contents of such a page are its blocks that start with a heading. Who may only read or
  comment sees the choices greyed.
- A block used elsewhere shows its boundary and "Used in N places" while the cursor is in it in the editor (ADR-22), so
  whoever writes there knows that other pages change too.
- Table tools in the bar of the editor (M-8): while the cursor stands in a table, rows and columns go in above, below,
  left or right of it, a row or a column goes, and a column is aligned left, center or right. Each tool writes the table
  again as plain Markdown, and the cursor goes to the cell it names. See docs/editor.md.
- OpenSearch 3.9.0 as the second search engine (ADR-24), chosen with `UNDERDOC_SEARCH_ENGINE=opensearch`, with basic
  authentication (`UNDERDOC_SEARCH_USER`, the password in `UNDERDOC_SEARCH_KEY_FILE`). It passes the same tests as
  Meilisearch: all 104 code questions first, MRR 0.964 against 0.951 of Meilisearch; better with word forms and typing
  errors (German stemmer), weaker with compounds. Meilisearch stays the default. The comparison and the variants measured
  are in docs/search.md; the tests start both engines in throwaway containers.
- Proper search, M-12 part one (ADR-24): through a search service, Meilisearch v1.56.2 by default, behind one interface
  for engines (`internal/search`). Error codes such as `E-1042`, `0x80070005`, `ORA-00942`, `HTTP 503` or `KB5034441`
  go into fields of their own and are looked up exactly, never through a typing error, and come first; then the full
  text ranks title before headings before text, exact words before typing errors, newer only on a tie. German compounds
  are split, and title and heading stand a second time unsplit, so typing errors in whole words are still found. Pages
  are indexed in sections (ADR-22): a hit opens at its block or heading, scrolled there, the matching words marked.
  Readers are a filter in the index, every tenant has an index of its own (ADR-23), and passwords (ADR-7) never reach
  it. The index is fed from a queue in the database, filled by triggers on objects, blocks and accounts, so a lost index
  is built again from the queue (`underdoc reindex [--tenant <id>]`). Queue and index are per tenant, with row-level
  security like every table, and one indexer runs for each tenant. Without a search service, or while it does not answer, titles are
  searched and the answer says so. Settings: `UNDERDOC_SEARCH_ENGINE`, `UNDERDOC_SEARCH_URL`,
  `UNDERDOC_SEARCH_KEY_FILE`, `UNDERDOC_SEARCH_INDEX` (docs/search.md).
- Ctrl+K opens a quick search anywhere but in the editor: pages and folders by title at once, hits of the full text as
  you type with place, section and a marked snippet. The results page has filters by type, collection, author, the time
  of the last change and tags, and the strategy *exact words*.
- A German test corpus of 201 pages and 179 questions measures the search (hit@1, hit@5, MRR); every code being the
  first hit is a hard gate. Meilisearch: all codes first, hit@1 93 %, MRR 0.951 (table in docs/search.md). The search
  tests run against real engines in throwaway containers (`scripts/search-engines.sh`, images pinned by digest in
  `scripts/search/`, moved by Dependabot); `scripts/check.sh` fails without Docker instead of skipping them.

- Every state on `main` is published as a container image, `ghcr.io/ollornog/underdoc:main-<commit>`, for amd64 and
  arm64 (`.github/workflows/image.yml`; after a Dependabot auto-merge the merge job starts it, too). The same check as in the CI (`scripts/check-image.sh`) runs first; a manual run
  on another branch builds both platforms and pushes nothing. The build stage of the `Dockerfile` cross-compiles
  (`--platform=$BUILDPLATFORM`, `GOARCH=$TARGETARCH`), so arm64 needs no emulation. The JavaScript stage runs on the
  build platform, too.
- The web editor of M-8, part one (ADR-21): a page of the database is written in one editor, CodeMirror 6 with a live
  preview of UnderDoc's own. Markdown looks rendered away from the cursor and shows on the lines being written; headings,
  emphasis, code, lists, to-dos, quotes, links, rules and tables convert as they are typed, and an embedding shows as a
  box that names what it embeds, with a link. The blocks are joined with hidden marker lines, the same as in the export;
  each block shows its handle there, whose menu copies the address, comments, moves the block and deletes it. A bar above
  the page turns lines into another kind and formats the selection (also Ctrl+B, Ctrl+I, Ctrl+K); `/` at the start of an
  empty line opens the kinds. Pasting an address alone on an empty line embeds it. See docs/editor.md.
- Autosave about a second after typing stops and when the editor is left: changed blocks are written, a paragraph written
  before or after a block becomes a block of its own with its ID and marker, a block whose marker is gone is deleted, one
  used elsewhere only after a question in place, and a changed order is moved. Opening and leaving a page without typing
  writes nothing. A page changed elsewhere meanwhile is never overwritten: it is loaded again with a notice.
- The JavaScript part in the pipeline: `web/editor` is built with esbuild from its lockfile (exact versions, all MIT),
  with the licence texts shipped next to the bundle. The bundles are not committed: `scripts/build-js.sh`, in
  `scripts/check.sh` and the CI, and a stage of the Dockerfile install from the lockfile, run the tests of the editor's
  plan of saving with Node and build them. Dependabot watches `web/editor`, and its updates merge by themselves when the
  checks are green, as Go modules now do too (the auto-merge named the ecosystem `gomod` instead of `go_modules`).
- The editor is loaded when it is needed, not with every page, and the browser keeps assets of a release for a year.
- The look of the editor's bar, the handle on a block's marker line, the question before a used block goes, the box of an
  embedding and the slash menu comes from C22; the editor bundle keeps only what is its own.
- A block is moved by dragging its handle, in reading and in the editor, with the mouse or a finger: the block lifts, a
  gap opens between the blocks where it would land, the drop moves it (reading through the move API, editing in the text,
  which saving moves on the server: same ID, same text, no new version), and Escape gives up. A click still opens the
  menu of the handle, whose Move up and Move down stay the way with the keyboard. Only who may change the page drags.
- In blocks of the database a single newline is a line break, as in Obsidian or Notion: two quote lines, or two lines of
  a paragraph, no longer run together when read. The Markdown does not change; pages of the folder source keep standard
  Markdown.
- The bar of the editor is a row of the window while a page is written, between the head and the page, full width and
  flat, and stays in place while the page scrolls.

### Removed

- **The sign-in of UnderDoc's own** (ADR-32, T-27 part 2, [docs/sign-in.md](docs/sign-in.md), migration 032): passkeys,
  passwords with or without TOTP, OIDC, registration, invitations, sessions and their pages (`/sign-in`, `/register`,
  `/invite/…`, `/account/security`, `/admin/sign-in`), the choice of the ways in per tenant and `UNDERDOC_GATE`
  (`off` now stops the start). Everyone signs in through the gate; a request without it gets "Not signed in". The
  profile signs out at the gate. `underdoc invite` is gone. The app passwords of Samba and share links stay.
- Many tenants do not start for now (`UNDERDOC_TENANTS=many`): the gate does not name a tenant yet (TinySesam's T-73).
  The code and its tests stay; `UNDERDOC_TENANT_DOMAIN` and `UNDERDOC_HOSTER_HOST` are no longer read until then. The
  hoster makes tenants without an invitation of their first administrator.

- The editor trial of M-8 (`/dev/editor-trial`, `web/editor-trial`: Milkdown, TipTap and CodeMirror side by side): ADR-21
  kept it until M-8 closes. Its packages leave the build, the image and the licences with it, among them the KaTeX of
  Milkdown that Dependabot reported. It lives on in the history of the repository, last in commit `d9b5bdb`.
- The block editing of M-28, one Markdown field per block with a bar floating above it and a plus beside it: the editor
  carries all of it (ADR-21). Reading, the handles, their menus and comments stay.

### Fixed

- A name being typed for a new folder or a new collection of files kept neither its text nor the focus when the
  workspace drew anew meanwhile (a toast going, an upload ending): the field showed "New folder" again, and what was typed
  next went nowhere. The field now keeps both, and "Move to the files" of an attachment keeps the focus for the keyboard.
  Found by `TestFilesByHand` in CI, whose toast of a restore went just after the test had started typing.
- `TestShiftAfterAPlainClick` clicked again right after a plain click, while the page it opened was still loading; when
  the page came between the press and the release of the next click, its redraw swallowed that click. The test now
  waits for the page first.
- The browser tests of the files waited only for the uploads and the folders; they now also wait until no request of the
  view is under way (`FS.busy`) and no toast waits to go, since each of them draws the workspace anew and can swallow a
  click whose press and release it falls between.
- A test holds the browser-test helper `rect` to putting the mark of a probe back in the step that measures: it redraws a
  button every two milliseconds and measures it fifty times (TestFilesByHand had failed in the CI when a redraw came
  between finding and measuring, 2026-11-17).
- On a touch screen, a finger on a table in the editor puts the cursor into the cell it touched, so the table tools show;
  before, the caret stayed outside the drawn table.
- Browser tests measured an element found by its text in a second step; when the workspace drew anew in between, the
  mark was gone and the test failed (`TestFilesByHand` under load). Measuring now puts the mark back in the same step.
- The browser test of dividers and moving in nav3 reloaded the page before the drop was written; on a busy machine it
  failed. It waits for the order on the server first.
- The editor knew it had the focus again only from a focus event: after the workspace drew anew around it, a click into
  the text left the boundary of a used block hidden. A press or a selection now tells it.
- The browser tests no longer fail under load: the workspace draws itself in the background, and tests that reached for an
  element at once got `null` ("Uncaught") when the machine was busy. `eval` now tries again, within the same 5 s as
  `waitFor`, while the only problem is an element that is not there yet; `rect`, `clickOn`, `probe` and `rowNamed` wait for
  their element, and tests that reload the page after a change of the settings wait until the settings reached the
  account (`settingsSent`) instead of racing the 600 ms save.
- Go toolchain 1.27.3 → 1.27.4 (`go.mod`, `.github/audit/go.mod`, build image `golang:1.27.4-alpine3.24` by digest):
  `net/http` in 1.27.3 carries GO-2026-6859, so the scheduled `audit` on `main` was red since 2026-11-11.
- Dragging a block works on real pages (2026-11-10): the browser no longer takes the pointer away when text is selected
  over the handle (it started its own drag of the selection and cancelled the pointer), a held block shows in its gap
  with its first lines only, so the places around a long block (a whole section of an imported file) are in reach, and
  the page scrolls by itself while a block is held at the top or bottom edge, so it goes to places out of view.
- The menu of a block's handle is as compact as the right-click menus and looks like them; in the editor it no longer
  shows blank lines between its items, and near the bottom of the window it opens above the handle.
- The editor keeps the rhythm of the page as it is read: a blank line between paragraphs or blocks, away from the
  cursor, is as high as the space after a paragraph (two paragraphs stood 48 px apart, now 34.4 px, as when read), and
  its lines are as high as when read.
- At phone width nothing is cut off and everything can be reached, before the phone has a layout of its own (M-28):
  nav3 had no width when nav2 and nav3 lay over the window, so its lists, the search and the profile were out of reach;
  the handle and the plus beside a block and its speech bubble stood outside the window and showed only to a hovering
  pointer; the menu of a block started off the screen; the windows of commented pages scrolled sideways; and the label
  Administration in nav2 was cut off. A touch screen now shows the handle, the plus and the bubble faintly (C22 block
  `.c22-app-workspace`, vendored from its main, 9f331aa).
- A long press on a touch screen is the right click (ADR-17): it opens the same menu, so the trash, the problems and the
  menus of entries and tabs are in reach on a phone; where the browser opens a menu of its own, only one opens, and the
  lifting finger clicks nothing. Browser tests at 390×844 and 360×740 walk the main states with real touch input and fail
  for anything cut off, covered, hidden behind hover or making the page scroll sideways.

- A link in a block of the database to another object of the database, `/o/<id>`, showed as broken, since only the folder
  source was asked. It now stays a link, and the list of problems checks it against the database.
- A new page made in a collection of the folder source or of the demo was a mock-up that could not be written. New, the
  right click ("New page below it") and New in the head now make pages only in collections of the database and say why
  elsewhere.
- An entry could not be dropped onto an empty collection inside another: while the pointer waited on its middle, the held
  entry slid it away from under the pointer, and the waiting began anew. It now stays where it is while waiting.

### Changed

- Pages of the folder source take no comments: they are files and read only, and comments there were never kept. Their
  speech bubble is greyed and says so; comments are kept on pages of the database. The actions of a comment (reply,
  resolve, edit, delete) have icons.
- Reading and editing: a square button, icon only, at the left of the head of a document, as tall as path and title,
  turns the document between reading (book) and editing (pencil, filled); where a page cannot be edited it shows a lock
  and says why (folder source, demo, only read or comment). The pencil in the head is gone. New in the head of a
  collection in nav3 is gone where one may not add anything there (folder source, only read or comment). A setting under Profile, Documents, opens documents for editing (it follows the account).
- Editing a block as Docmost shows it (the idea only, no code): a bar floats above the block being written, to turn it
  into another kind (text, headings, lists, to-do, quote, code), make the selection bold, italic, struck through, code or a
  link (Ctrl+B, Ctrl+I, Ctrl+K), move the block up or down, duplicate it, copy its address or delete it. A "+" at its left
  adds a block below and opens the list of kinds, which typing "/" in an empty block opens too, filtered while typing:
  text, headings, lists, quote, code, divider, table, embed; image and file are greyed until there is a store for files.
  A block is saved when it is left. New API: `POST /api/pages/{id}/blocks/{block}/move`.
- The browser tests say why Chrome does not answer: whether it still runs, and the end of what it wrote to stderr. Once,
  on the CI, Chrome gave no answer to its first tab, and the test could not say more.
- Moments go out of the API in UTC as RFC 3339 (`…Z`) and show in the time zone of the device: when a page changed and was
  made, its versions, the trash. Before, the server wrote them in its own time, which showed UTC on the test system.
- Private notes stay at the top: they no longer move into another collection, and dragging offers them no place there.
- Dragging entries of nav2 and nav3 now comes from C22 (`app-workspace-drag.js`), as the maintainer approved it; UnderDoc
  only decides what may go where and what a drop does. A test now carries an entry somewhere else before Escape, to prove
  that Escape puts it back.
- The settings of a collection are part of its overview in the window, for the owner and whoever may edit; "Settings and
  name" opens it ready to rename, and nav3 keeps its tree instead of giving way to a settings panel.
- A right click menu stays inside the window: at the edge it moves in, and a long one scrolls. The menu of a tab and New do
  the same; before, a moved place could be overwritten right after it was set.
- The gear of the settings is Lucide's, as the drawn one read as a sun; its licence ships in `assets/app/licenses`.
- While dragging, nothing lights up under the pointer; waiting to put an entry below another takes 0.3 s instead of 0.5 s.
- Each open collection in nav3 begins with a band of its own, set apart from the one before. New keeps its scrollbar.
- ADR-16 settles what sets a folder apart from a collection: a collection can hold collections, which can be shown in nav2,
  a folder shows only in nav3; either turns into the other.
- A dragged entry moves through the list as it looks when held, instead of a picture floating over the rest. Up and down it
  always goes between entries; waiting a moment on the middle of an entry puts it below that entry, moving to the right does
  at once. An entry dropped on a collection of nav2 goes into that collection.
- A plain click is where a range starts: Shift and click right after it takes the range, Ctrl and click adds to it.
- Everything opens in the general tab, and while a single window holds nothing else, neither window nor tabs are drawn; a
  window button beside New holds what the tab offers. A second tab or window brings the tabs back.
- New in a collection puts what is needed most first: a page, then tables, databases, records, boards and lists.
- The name of an open collection in nav3 is larger; the line of a collection kept open in nav2 is slimmer, still thicker
  than one open for now; the filter of New has no box of its own.
- Ctrl and click selects entries of nav2 and nav3, Shift and click a range; dragging one moves all of them in their order, and
  dropped on a window they open there as tabs. Keeping a collection open is now a double click or the right click, and a
  middle click opens an entry as a tab of its own (both were also Ctrl and click before).
- Dragging in nav3: the middle third of an entry puts the dragged one below it, framed, while nothing moves; above and below
  that it lands before or after, and the left edge of the ghost picks the depth: level with the entry above, beside it;
  further right, below it; further left, out towards the top.
- Lifting an entry no longer makes the list jump.
- In nav2 an entry open for now draws a thin line on the left, one kept open a thick one.
- New in a collection lists the types in blocks (write, data, media, organize), each sorted by name.
- Dragging in nav2 and nav3 pulls the entry out of its list, and the others move apart where it would land, live, instead of
  a line on one edge or the other of each entry. Up and down picks the place; in nav3 moving it to the right puts it below
  the entry above it. Where one may only read, no gap opens. The private lists of nav2 sort the same way.
- New in nav2 and in the head of a collection is one menu in groups, and typing filters it; arrows and Enter pick. In nav2 it
  offers a collection, a line and a space; Import and Link come later. A new collection is made at once as
  "New collection (n)" with the first free number, and its name is written in place, in nav2 or nav3.

- nav2 tells kept open from open for now: only a collection kept open draws the line on the left, which replaces the pin.
  The favorite star is gone; nav2 keeps the order it is dragged into, with its lines and spaces. While dragging in nav2, a
  line shows where the entry lands. At the step Text, New in the head of nav2 is no longer cut off, and the first
  collection in nav3 has no line above it.

- The interface is now the approved mockup itself, with its sizes, spacing, clicks and made-up content where nothing real
  exists yet (sprint 2026-11-08). It draws itself in the browser and reads its data from a small JSON API; its look is the C22
  block `.c22-app-workspace`. Real so far: the account, the collections of the database and of the folder source with their
  trees, pages loaded when opened, full-text search on the server, making and renaming collections, and links between pages.
  The made-up collections of the mockup are marked “(demo)”. The browser keeps widths, favorites, pinned collections and the
  theme until the account stores them.
- `/dev/ui` shows the workspace with only the content of the mockup.
- The interface is the workspace of ADR-16, first part (M-28): a top row with name, search and New, nav1 with the views, nav2
  with the collections, nav3 with the open collection, and the window with its head. What is not built yet stays in sight,
  greyed out. A click in nav3 opens the object in the window without reloading the list, and a double click or the arrow shows
  or hides what is in it. The right edges of the columns can be dragged, nav1 and nav2 snap to four steps, and the browser keeps
  the widths and the theme.
- The look follows the approved mockup: compact headings and spacing in pages, tables framed with a shaded head, the way
  above the title starting at the collection, small tags, a larger title, all tools of the window (those not built yet greyed
  out), a status line with words, characters and reading time, the list of tabs at the end of the tab row, and the entries
  of a collection or folder as framed rows with their kind.
- The workspace is now the C22 building block (C22 T-13): the structure, the column steps, the lists, the drawer, the menus
  and the right-click menu of an entry come from C22, and UnderDoc keeps only its own sizes from the mockup. The stored
  column widths start over once.
- The profile is a view like the others: its sections in nav2, the chosen one in nav3, and the administration set apart for
  administrators. A click in nav1 or nav2 changes only the columns, the window keeps what it shows (ADR-16).
- Every object opens at `/o/<id>` (ADR-18). Links to `/d/<id>` move there.
- The title stands in the head of the window with the breadcrumbs, the tags and the description, not in the content.
- The CSP allows requests to the own origin (`connect-src 'self'`), so the window can be swapped in.
- `scripts/vendor-c22.sh` takes the licence text of the Inter font from C22 instead of keeping its own copy current by hand.

### Added

- Tags on pages, folders and collections of the database (migration 008): added in the gear and taken off with the x of a
  tag by whoever may change the object, shown in the head and found by the tag filter of the search, also for objects
  never opened. Lower case, each once, letters, digits, - _ and ., at most 40 characters and 50 per object
  (`PUT /api/objects/{id}/tags`). Copies keep them; import reads them from the front matter or `.underdoc.yaml`, as a list
  or a line with commas, and export writes them.
- Deleting something that is embedded elsewhere names those pages in the question, also for what lies below it, and
  counts the pages the viewer may not see without naming them (`GET /api/objects/{id}/uses`).
- The list of problems (M-3), from the right click on the free part of nav2: embeddings and links in the pages one sees
  that point at a page or block that is gone, never there or not to be seen, links of the Markdown that find nothing, and
  what the folder source ran into, each with a way to its page (`GET /api/problems`).
- Import keeps the links between the pages: relative links to Markdown files and `[[page]]` by ID, path, file name or title
  become links to the pages they became, with their anchors; links and embeddings of objects that got a new ID follow.
- In reading, every block of a page has a handle at its left, shown on hover (as Docmost has one, the idea only). Its menu
  copies the address to embed the block, opens the block for editing, comments on it and says where it is used. It
  replaces the address chip on tables of such pages.
- Comments on pages of the database (ADR-18, ADR-20), on the whole page or on one block through its ID, with replies one
  level deep (migration 007, table `comments`). The drawer of the head opens on the whole page; the speech bubble beside
  a block in reading mode, the comment button in the bar of a block while editing, and `commentOn(docKey, blockId)` open
  it on that block. A thread is resolved and opened again by its author or by whoever may edit the page; each author
  changes and deletes their own comments, and a comment others have replied to stays (resolve it instead). The head and
  each block count the open comments. Read only shows the comments without a field; the owner may always comment. A
  deleted block keeps its comments, listed as "a block that is gone", still to be answered. The text is plain, at most
  10000 characters. The made-up documents keep their made-up comments. New API: `GET` and `POST
  /api/pages/{id}/comments`, `PATCH` and `DELETE /api/comments/{id}`; `/api/doc` carries `comments` and `canComment`, each
  block its `comments`.
- Embedding by ID (ADR-18): a block line `::embed{ref="<page id>#<block id>"}`, or without `#<block id>` for a whole
  page, shows that source live, framed, with a link back. "Copy address" in the bar of a block puts its address on the
  clipboard; pasted alone into an empty block, it becomes the embedding and is saved. The database keeps every reference
  (migration 006, table `refs`), so a page lists where it and its blocks are used, and a block in editing shows "Used in n".
  A block in use asks before it is deleted, also when empty. What cannot be shown says why: a missing page or block, a page
  the reader may not see, a loop, or embedding deeper than five levels. Copies of a page embed what the original did.
- Export and import (ADR-13, ADR-19, [docs/export.md](docs/export.md)): `underdoc export <dir>` writes every collection as
  normal files, collections and folders as directories with a small `.underdoc.yaml` for ID, kind, title, access and the
  order with lines and spaces, pages as Markdown with front matter and an HTML comment `<!-- block bN -->` before each
  block, so the block IDs come back without showing in any viewer; private notes of every account go to
  `private/<login>/`. `underdoc import --owner <login> <dir> <title>` reads such a tree, or any folder of Markdown files,
  into a new collection: IDs are kept where valid and free, nothing that exists is changed, and a page without markers is
  split at its headings. Export and import into an empty database give the same files again. The right click menu of a
  collection offers "Export as files", a zip of what the viewer sees (`GET /api/objects/{id}/export`).
- The trash empties as a whole ("Empty the trash", asking in place; `DELETE /api/trash`), and what lies there longer than
  30 days goes for good by itself, checked at start and every hour.
- What others may do is kept in the database (`POST /api/objects/{id}/access`, part of the tree in `/api/state`): the owner
  sets it in the overview of a collection or the settings of a document, below the top also "as above"; others see it
  greyed out. Before, it lasted only until a reload, and the lock of a collection of the database never showed.
- The settings of the workspace belong to the account (`accounts.settings`, migration 004, `PUT /api/settings`, part of
  `/api/state`): the order of nav2 with its lines, spaces and shown collections, what is kept open, widths, zoom and theme
  follow it from browser to browser. A change goes to the server a moment later; the browser keeps a copy, and without the
  database only that. At most 64 KiB, one JSON object.
- Deleting with a trash: the right click on an entry of nav3 or a collection of nav2 ends with Delete, which asks in place
  ("Delete? Yes") before it acts. What lies in the database goes into the trash with everything below it (migration
  `005_trash.sql`, `DELETE /api/objects/{id}`), leaves every list, and windows showing it let go of it; made-up content is
  deleted in the browser only. Whoever may change an object may delete it, a collection at the top only its owner, and
  private notes are never deleted. Lines and spaces still go for good.
- The trash, from the right click on the free part of nav2: a page in the window listing what one deleted or owns, newest
  first, with where it lay, when and by whom (`GET /api/trash`). Restore puts it back where it lay, at the end, with what
  was deleted with it (`POST /api/trash/{id}/restore`); what lay in something that is in the trash too waits until that is
  restored. Delete for good asks in place as well and takes blocks and versions with it (`DELETE /api/trash/{id}`).
- Folders in the database: New in a collection makes one, named in place (`POST /api/folders`), and the right click turns
  a collection into a folder or back (`POST /api/objects/{id}/kind`). A folder shows only in nav3; a collection at the top
  stays one. Collections of the database now have the icon of a collection, not of a folder.
- A collection inside another can be shown in nav2 as well, by the right click ("Show in nav2"); the entry only points at it,
  opens it in nav3 as a heading of its own, and goes with "Remove from nav2". The browser keeps it with the order of nav2.
  This replaces a trial of the same day that showed the children of a collection in nav2 inside its box.
- Duplicating: the right click copies an entry with everything below it, right after it, and Ctrl held at a drop copies
  instead of moving (`POST /api/objects/{id}/copy`, at most 500 objects at once). The copies belong to whoever copies, pages
  keep their blocks and block IDs, and each copy starts its own history.
- Sorting: the right click on anything holding two or more entries sorts its children A to Z or Z to A; lines and spaces
  stay where they are.
- Every entry of a right click menu carries an icon.
- Lines and spaces set entries apart, in nav2 and in nav3: right click on an entry (Line below it, Space below it), on a
  collection head in nav3 (at the top of it) or on the free part of nav2. In nav2 they are the user's own and the browser
  keeps them with the order; in a collection of the database they are objects, shared with everyone who sees it
  (`POST /api/dividers`, `DELETE /api/objects/<id>` for now only for them).
- Dragging an object of the database in nav3 moves it for good (`POST /api/objects/<id>/move`): only where one may edit,
  nothing into itself or below itself, only a collection at the top, and only its owner takes an object into a private
  collection. If the server says no, the list goes back.
- Backlog M-29: recipes as a document type.
- Pages in the database, edited block by block (ADR-19, M-28): New in a collection, or New page below it, makes a page that
  opens with its first block ready to write. Edit in the window turns every block into a plain Markdown field, saved when it
  loses the focus or on Ctrl+Enter; Escape takes a change back. A block gets its ID when it is made (`b1`, `b2` …, never
  given out twice in a page), and a table shows the ID of its block. Every change is kept as a version with who and when,
  listed in the gear. Deleting a block with text asks first, in place. Others may change a page only where they may edit
  (ADR-20). API: `POST /api/pages`, `POST /api/pages/<id>/blocks`, `PUT` and `DELETE /api/pages/<id>/blocks/<block>`,
  `GET /api/pages/<id>/versions`. The look of the fields comes from C22 (`.bedit`, `.bbar`).
- A JSON API for the workspace: `/api/state` (account and collections with their trees), `/api/doc/<id>`, `/api/search`,
  `POST /api/collections` and `PATCH /api/objects/<id>` (rename, for the owner or where others may edit, ADR-20). Changes are
  taken only from this application's own pages.
- PostgreSQL, optional through `UNDERDOC_DATABASE_URL` (ADR-19): accounts from the gate, each with a private collection My
  notes, and collections made with New in nav2 or inside another one from its heading in nav3, with IDs of ADR-18. A
  collection opens its page with owner, what others may do and who sees it. Changes are taken only from this
  application's own pages. The tests start a throwaway PostgreSQL and fail without one.
- The user comes from the headers of the sign-in gate, and without them nothing but the health endpoint answers. A profile
  shows the account, signing out, the theme and, to administrators, the administration still to come.
- `description` and `tags` in the front matter. A click on a tag lists everything that carries it.
- Project skeleton: concept, backlog with milestones and decisions, CI, repository hygiene.
- Plan for versions and audit (ADR-11).
- Logo and favicon.
- Plans for search (M-12) and AI (M-13).
- Plans for the workspace with tabs and windows, favorites and inbox, import and export, calendar, forms, reviews through Git
  and a site builder (M-14 to M-21), and an order of work: one topic at a time, built as modules (ADR-14).
- Plan for a workspace of typed documents with three views: workspace, files and resources (ADR-15).
- How the workspace looks and works: icon column, favorite collections, tabs, windows that come and go, a gear per document, tags and
  search strategies (ADR-16).
- Plans for more document types (to-do list, kanban board, video, PowerPoint, quick notes), settings with modules an administrator
  switches on and off, mail (M-22), IP addresses and devices (M-23), and a private area (M-24).
- Plans for bookmarks (M-25), news from feeds (M-26) and more file sources (M-27). Every window gets its own general tab with a
  history, tabs behave as in code editors, New lands in a chosen collection or in Quick notes, one rule for clicks holds in every
  view, settings move into the profile, and an AI drawer sits at the right edge. The tabs share the top row, the heading moves out
  of the content, and saved searches become a document type (ADR-16).
- Guiding principles for every feature (ADR-17) and a proposal for object IDs and addresses (ADR-18). Every collection sits in nav2,
  a collection is an object that can sit inside another and can be kept open, Ctrl with a click adds without replacing, and the document head keeps the
  title below the breadcrumbs (ADR-16). A draft for the first build with sign-in, account, collections and documents as objects
  (M-28), and mockups for the phone layout (T-10).
- Pages live in the database as blocks with IDs, and Markdown is the way in and out (ADR-19). Who sees and changes what before
  roles arrive: an owner per object, and edit, comment or read for all others (ADR-20). The scope of the first build is settled
  (M-28): PostgreSQL now, comments, tables embedded by their ID, New collection in nav2 and from a right click on free space, and
  private lists that open like collections (ADR-16).
- A click in a list opens the object, also a collection with its page, and a double click or the arrow opens its children. New
  collection sits at the top of nav2, the plus moves to the right of the search field, bookmarks become a document type instead of
  a view, and comments belong to an element of a page (ADR-16, ADR-17, ADR-20, M-25).

### Removed

- The pages rendered on the server, among them `/search` and `/problems`, and their scripts: one interface instead of two
  (ADR-17). The number of problems is in `/api/state`; the list of them comes back in the workspace.

### Security

- A collection could be made inside another one where others may only comment or read. Now that needs the right to edit
  there, as everything else does (ADR-20).
- The Markdown of a block stays text in its field, and its view drops raw HTML like every page; a browser test proves both.
- Names, descriptions, tags and paths from files and from people are shown as text everywhere in the workspace; a browser
  test proves it with names full of markup.

### Added

- A folder of Markdown files appears as a wiki: tree, pages, `[[wiki links]]`, backlinks, table of contents, images next to a
  page, full-text search, recent changes and a list of everything broken (M-1).
- Pages with an `id:` in their front matter keep their address and their links when the file moves.
- Changes on disk appear within seconds, without a restart.
- One binary or one container, read-only access to the folder, a strict CSP and a health endpoint.

### Fixed

- A link to a folder opens that folder instead of counting as broken (B-1).

### Changed

- Documents have their own identity and roles, separate from the folder tree (ADR-13, replaces ADR-3).
- The first milestone is now a Markdown wiki only. Excel, Samba and versions moved to M-2 (ADR-12).
