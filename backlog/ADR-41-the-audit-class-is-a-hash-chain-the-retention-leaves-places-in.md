---
type: Decision
title: The audit class is a hash chain the retention leaves places in
status: erledigt
id: ADR-41
tags: [log, audit, security, co-determination]
created: '2026-12-29'
---
# ADR-41 — The audit class is a hash chain the retention leaves places in

## Context

The class audit of the log (T-44, migration 058) is what an operator shows a works council or an auditor: rights,
groups, accounts, settings, refusals, everything an agent did. It is only worth showing if an entry deleted or changed
afterwards shows (T-134). The log already loses entries on purpose: the retention deletes what is older than the days of
its class (ExpireLog, ADR-29), and not always from the start, since an entry may be written with an older date (an
import). The chain must survive that deletion and still show any other.

## Options

- **What is chained:** (a) every class; (b) the class audit only. Reads (access) and changes (versions) are many and
  expire fast; their worth is their content, not their completeness before a council.
- **Who links:** (a) the code that writes an entry; (b) a trigger in the database. There are several writers (`writeLog`,
  places, history settings, secrets, orphans); a trigger misses none.
- **How the retention survives:** (a) delete only a prefix of the chain; (b) checkpoints per section, signed or noted;
  (c) a deleted entry leaves its place and hash behind, no word of it, and a run of such places from the start folds
  into an anchor. (a) keeps old entries past their days when one was written dated back; (b) needs a key or a second
  store to mean more than (c).
- **Where the truth outside lies:** a chain the database holds can be written anew by whoever can write the database.

## Decision

- Migration 120: `audit_log` gets `chain_seq` and `chain_hash`. A place hashes the hash before, the place, the time
  (microseconds) and the hash of the other fields (tenant, id, actor, via, action, object, detail, each with its length
  before it): `audit_link(prev, seq, at, audit_content(…))`. A deferred constraint trigger links each entry of the
  class audit when its transaction commits: it locks the row of its tenant in `audit_chain`, takes the next place and
  moves the head (`last_seq`, `last_hash`). What was there before joins the chain in the order of its ids.
- The retention deletes the class audit through `deleteAudit`: in one transaction, with the row of the chain locked,
  each entry deleted leaves its place, time and the hash of its fields in `audit_chain_gone`, nothing of what it said;
  the places from the anchor on fold into the anchor, which keeps what its hash was made of (`anchor_prev`,
  `anchor_at`, `anchor_content`). Other classes are deleted as before.
- `CheckLogChain` and `underdoc log [--tenant <id>] check` walk the chain at one moment (one read-only transaction,
  repeatable read) from the anchor: a gap is an entry deleted outside the retention, a hash that does not follow is a
  changed entry, a place left or an anchor younger than the shortest retention of the class (30 days) is a deletion
  outside the retention, a walk that ends before the head is an end cut off, an entry of the class without a place
  was written past the chain. It names the head (`head <seq>:<hash>`); an operator keeps it outside (a ticket, a mail
  to the council) and gives it to the next check.
- **Addendum 2026-12-29 (review round 7, M12):** `check --head <seq>:<hash>` compares a head kept outside in the same
  walk: the place must still be there with that hash, alive, left by the retention (its hash as the walk computes it)
  or as the anchor itself (whose age is checked as before). A place past the head of the chain is an end cut off or a
  chain written anew; a place folded into the anchor is a deletion outside the retention; a place after a gap cannot
  be confirmed; a place in none of these is gone without a trace. The walk cannot tell when the head was kept, so the
  rule "folded is a break" holds for a head kept less than the shortest retention (30 days) ago: the operator compares
  at least every 30 days and keeps each new head only after a green check. A tenant that does not exist is an error.
- **Rights instead (considered, M12, not built):** take UPDATE and DELETE on `audit_log`, `audit_chain` and
  `audit_chain_gone` from the pool and let the retention delete through a SECURITY DEFINER function of the owner, by a
  time the trigger sets. It does not hold in either setup of `docs/tenants.md`: a pool stepped down from a superuser
  leaves `underdoc_app` with `RESET ROLE`, or with a single `SELECT set_config('role', 'none', false)`, and is a
  superuser again; in the recommended setup the pool is the owner of the tables and grants itself back what was revoked,
  or switches the trigger off. It would only hold with a pool that logs in as a role of its own, apart from the owner
  that migrates (a second database URL); that is a decision of its own (follow-up for the product owner).
  **Built 2026-12-31 with T-157 (ADR-46, migration 140)**, once the pool logs in as a role of its own; see the known limit
  below.

## Consequences

- An entry deleted, changed or moved by someone with the rights of the application shows, and so does a trigger
  switched off; so does a place left behind as the retention would leave it, while the entry is younger than 30 days.
  Nothing is prevented: the pool role can still delete and change, the chain only tells.
- What stays unseen: whoever writes the tables can delete an entry older than 30 days but still within the retention
  set, and leave its place as the retention would, or move the anchor over it; the head stays the same. The shortest
  retention is the bound because the setting may change; a longer bound would be a false alarm after a change.
- Whoever can write every table can write a whole new chain. Only a head kept outside shows that; the documentation
  says so.
- **Known limit (M12):** whoever has the rights of the pool can today switch the trigger off, delete every entry of the
  class, also those younger than 30 days, and fold them into an anchor; only `--head` with a head kept outside, and a
  pool with a role of its own, help against a chain made anew. Since migration 126 (addendum below) the anchor keeps
  the time of the chain of its place, so a fold onto an entry dated back, written after the young ones or before the
  head was kept, shows in the walk alone; a chain made anew with its times set back shows only with `--head` (a head
  folded or an anchor with another hash). Still unseen: the content of entries written after the last head was kept,
  made anew with every hash after it (their times of the chain cannot go back before that of the head kept, so they
  cannot be aged away); a check that keeps the next head without comparing first takes such a chain as its start. A
  restore from a dump brings the chain back as it was: it holds a head kept before the dump, a head kept after it is
  past its end; the operator keeps a new head after a restore.
- **Known limit (M12) closed for the role of the pool, 2026-12-31 (T-157, ADR-46, migration 140).** The pool logs in
  as a role of its own without UPDATE and DELETE on `audit_log` and without any writing on `audit_chain` and
  `audit_chain_gone`; it can no longer switch the trigger off. The retention runs in functions of the owner
  (`audit_expire`, `log_expire`) that take only the tenant of the connection and nothing younger than the least
  retention of the class on the clock of the database (30 days for the audit), whatever days they are given; the
  deletion of a tenant takes its log only once it is archived (`log_purge`). So the pool cannot delete young entries,
  fold them, or set a time of the chain back. It is closed for that role, not for everyone: the process of UnderDoc
  holds the address of the owner as well (migrations, `ANALYZE`), and whoever takes the process over, or has the rights
  of the owner, can still do all the above; the head kept outside stays needed against them. A tenant archived by
  whoever writes `tenants` and then purged takes its chain with it; the head kept outside of that tenant shows it.
- **Addendum 2026-12-29 (M12, migration 126): a time of the chain.** The trigger stamps each entry when it joins the
  chain, `chained_at = greatest(clock_timestamp(), last_chained)`, so it never goes back, also when the clock does; the
  hash covers it (`audit_link(prev, seq, at, chained, content)`, and so do the places left and the anchor). The
  retention of the class audit deletes by `chained_at`, not by `at`, which whoever writes an entry sets: an entry
  dated back (an import) does not age away at once, it stays for the days of the class from when it joined. The walk
  counts the age of a place left and of the anchor from the time of the chain and names a time of the chain that goes
  back. Migration 126 gives what is there, as its time of the chain, the newest own time up to it in the order of the
  chain and makes every hash anew (120 came in the same release, so no older proof is lost); a place the old retention
  left behind a younger entry then shows as deleted too young, which only a test database of this release can hold.
  `TestAnEntryDatedBackBeforeTheHeadKeptHidesNothing` shows the limit the head alone left closed.
- **Addendum 2026-12-30 (N14 of review round 10): a time of the chain ahead.** Because it never goes back, a clock that
  stood ahead once, or `last_chained` set ahead through the pool, hands that time on to every later entry: the
  retention of the class holds them that much too long, personal data past the days set. The walk names a time of the
  chain (of a place, the anchor or the head) more than five minutes (`chainAhead`) after its own now, once, never by
  the clock of the database: that clock stamped the time, and while it still stands ahead it would hide itself (the
  walk's host is the independent clock). Five minutes are far above the skew of two clocks kept by NTP and nothing against
  the days of a retention. **Known limit:** the chain stays monotone, so the entries stamped ahead are kept until the
  clock reaches their time; what the walk gives is that the operator learns of it. Letting the time of the chain follow
  the clock again past a larger step (and the walk name the step back) would end the retention's standstill, at the
  price of a break named for every such step. Decided against for now (sprint of 2026-12-30): whoever can set the time
  ahead could then end the monotony on purpose, and the walk naming the time ahead is enough
  (`TestATimeOfTheChainAheadIsNamed`); the maintainer may revisit it.
- An entry joins the chain at commit, so the row of the chain is the last lock a transaction takes and is held only
  for its commit: a transaction that wrote an entry neither waits on nor deadlocks with another on the chain, and the
  order of the chain is that of the commits. Commits of entries of one tenant are one after the other.
- A place the retention left keeps only a time and a hash, nothing of the entry: the retention still removes the
  person data.
