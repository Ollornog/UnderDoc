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
  was written past the chain. It names the head; an operator keeps it outside (a ticket, a mail to the council) and
  compares it at the next check.

## Consequences

- An entry deleted, changed or moved by someone with the rights of the application shows, and so does a trigger
  switched off; so does a place left behind as the retention would leave it, while the entry is younger than 30 days.
  Nothing is prevented: the pool role can still delete and change, the chain only tells.
- What stays unseen: whoever writes the tables can delete an entry older than 30 days but still within the retention
  set, and leave its place as the retention would, or move the anchor over it; the head stays the same. The shortest
  retention is the bound because the setting may change; a longer bound would be a false alarm after a change.
- Whoever can write every table can write a whole new chain. Only a head kept outside shows that; the documentation
  says so.
- An entry joins the chain at commit, so the row of the chain is the last lock a transaction takes and is held only
  for its commit: a transaction that wrote an entry neither waits on nor deadlocks with another on the chain, and the
  order of the chain is that of the commits. Commits of entries of one tenant are one after the other.
- A place the retention left keeps only a time and a hash, nothing of the entry: the retention still removes the
  person data.
