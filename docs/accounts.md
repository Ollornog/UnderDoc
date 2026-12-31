# Accounts

<p><b>English</b> · <a href="../i18n/docs/accounts.de.md">Deutsch</a></p>

People sign in through the gate in front of UnderDoc, TinySesam ([sign-in.md](sign-in.md),
[ADR-32](../backlog/ADR-32-sign-in-only-through-the-gate.md)). The gate keeps the accounts; UnderDoc keeps none of a
person's credentials. Since T-33 UnderDoc asks the gate itself, through the gate's **account API**, to invite a
colleague, to give a new sign-in link, to lock and unlock an account and to reset its access, and it has deleting for
good confirmed by the gate's **approvals** ([ADR-35](../backlog/ADR-35-what-the-gate-decides-and-what-the-app-decides.md)).

All of it is **optional**: without the settings below nothing is offered, the buttons are not there, and an instance
behind a gate that has no account API for it works as before. What holds without them as well: the lock of UnderDoc
(below), the delegated administrator, and `underdoc account add`.

- [Who may do what](#who-may-do-what)
- [Inviting](#inviting)
- [A new sign-in link, locking, resetting access](#a-new-sign-in-link-locking-resetting-access)
- [The lock of UnderDoc](#the-lock-of-underdoc)
- [Two levels of administration](#two-levels-of-administration)
- [Deleting for good with an approval](#deleting-for-good-with-an-approval)
- [Accounts that exist already](#accounts-that-exist-already)
- [Configuration](#configuration)
- [The log](#the-log)

## Who may do what

The gate takes the person UnderDoc names as the one it acts for on trust (`TinySesam-On-Behalf-Of`); it checks only
UnderDoc's service account, its scopes, its allowlist of roles and its limits. So **UnderDoc checks itself** who may do
what, before it calls the gate:

| Who | Invites | New link, lock, unlock | Resets access |
|---|---|---|---|
| An **administrator** (`UNDERDOC_ADMIN_ROLE`) | into every local group | every account but their own | every account, as the gate's approver |
| A **delegated administrator** (`UNDERDOC_DELEGATE_ROLE`) | into every local group | every account but an administrator's, another delegate's or their own | no |
| A **group admin** | into the groups they manage | the persons in none but their groups ([below](#group-admins-b-7)); a new link only for whom they invited, before the first sign-in | no |
| Anyone else | no | no | no |

- **Only a person in the browser**, signed in as a session (`Remote-Auth: session`): never an agent, a key, an app
  password, OAuth, MCP or a service account, whatever roles it holds (ADR-36, B-4). MCP has no tool for any of it.
- **Never a service account** as the account acted on, and never one's own account.
- **A group** taken over from the gate, or an archived group, takes no invitation.
- **Whether an account is an administrator's or a delegate's** comes from the mark of the command line, the roles of
  its last sign-in, and the roles the gate gives it now, where the gate lets UnderDoc see the account (B-7): an account
  made by `add` or `adopt`, or promoted in the gate since its last sign-in, counts as what the gate says. The gate's
  approver role among the roles of its last sign-in counts as a hint too (B-8). Where the gate does not answer, or does
  not let UnderDoc see the account, its roles there are unknown: only an administrator acts on it, except a lock, which
  works while the gate is away, and a delegate locks only an account without any of these hints. Without the account
  API (`UNDERDOC_GATE_URL` unset) UnderDoc cannot ask the gate: then the roles, or with `UNDERDOC_GATE_PERMISSIONS=on`
  the permissions, of the account's last sign-in in a session count alone, so an account made an administrator in the
  gate since then counts as none for a delegate until it signs in again (T-98 review; with the roles it was so before).
- **Roles:** an invitation gives only roles of UnderDoc's allowlist (`UNDERDOC_ACCOUNTS_ROLES`), never a role of an
  administrator, of the delegated administrator, of who creates spaces, of the auditor (`UNDERDOC_AUDIT_ROLE`), or the
  gate's approver role; the start refuses such a list. The gate holds its own allowlist and refuses anything off it as
  well. **Auditors** read the audit log of every person: give their role in the gate to each of them by name, never
  through the allowlist, so that no invitation makes one.

<a id="group-admins"></a>
### Group admins (B-7)

A group admin can put any account into their group, so being in it gives them nothing over the person. They manage:

- the persons who **belong nowhere else** (B-8): in no local group but theirs, admin of no other group, in no group of
  the gate that gives something in UnderDoc (an entry on an object, or a place inside a local group; a role that only
  lets them sign in does not count), without an entry of their own on any object and without a share link they took,
  and who are in one of their groups or **were invited by them**: UnderDoc keeps who invited an account
  (`accounts.invited_by`, migration 042).

Inviting someone gives no lasting hold on them (B-8, review by the team server): once the person belongs elsewhere (an
administrator puts them into another group, someone gives them an entry), whoever invited them manages them no more,
like any other group admin.

Of the persons they manage, a group admin gives a **new sign-in link** only to whom they invited, and only **before the
person signed in for the first time**; after it, nothing: a new link signs in as the person, so then only an
administrator or a delegate helps them back in. A group admin **never resets access**, not even of whom they invited and
not with the gate's approver role: a reset ends in a sign-in link as the person, after they signed in themselves. An
administrator and a delegated administrator give a link to anyone they manage. And a group admin **locks nobody**:
**Remove from my groups** (the lock of a group admin) takes the person out of every group they administer, and neither
the account in UnderDoc nor the one in the gate is locked; there is nothing to unlock, they put the person into the
group again.

## Inviting

A group admin opens a group in the tab **Rights**, **Members**, and invites a colleague with a login, a name and a mail
address if wanted. UnderDoc asks the gate to make the account (`POST /auth/api/users`, with UnderDoc's roles), and the gate
answers with its lasting ID and a one-time sign-in link. UnderDoc **binds a profile to that ID at once** and puts it into
the group, so whatever is shared with the group is there at the first sign-in. The link is shown **once**, to hand over;
UnderDoc keeps it nowhere and logs it nowhere. A profile is only ever bound by the lasting ID of the gate: an invitation
under the login of someone in UnderDoc makes another account, it never takes over theirs.

The person follows the link, sets up how they sign in on the gate's page, and comes into the profile prepared for them.

## A new sign-in link, locking, resetting access

**Account** beside a person in a group, and among the users for administrators and delegates, shows the account in
UnderDoc and in the gate, with what the viewer may do:

- **New sign-in link:** only before the first sign-in, and not while the account is locked; older links die. After the
  first sign-in a link would be a takeover, and the gate refuses it.
- **Lock** and **Unlock** (administrators and delegates): in the gate, where it lets UnderDoc (it manages only accounts
  UnderDoc made or was handed, [below](#accounts-that-exist-already)), and **always in UnderDoc** ([the lock of
  UnderDoc](#the-lock-of-underdoc)). A lock is set in UnderDoc first, then in the gate; an unlock goes to the gate first,
  then to UnderDoc, so a failure on the way leaves the account locked (B-7). An account the gate's operator locked is
  unlocked only by the operator. A group admin is offered **Remove from my groups** instead ([above](#group-admins-b-7)).
- **Reset access** (new phone, forgotten password), after the first sign-in: UnderDoc asks the gate for its approval
  `tinysesam.account.reset_access`, and the person who asked **confirms it in the gate** with the code shown and a step-up
  of their own. The gate lets only a holder of its approver role confirm it, which ADR-35 sets to UnderDoc's administrator
  role, so only its holders are offered it; that role is never on the allowlist. It ends in a new sign-in link as the
  person, so it is for administrators and delegates only, never for a group admin, not even for whom they invited
  (B-8).
  Then the password, the factors, the keys and the sessions of the account go, and UnderDoc picks the new sign-in link
  up **once** and shows it to whoever asked, after checking once more that it is still theirs to get.

## The lock of UnderDoc

A locked account comes in through **no way**: the workspace, the API, MCP and its upload links answer *Locked* (403), its
Samba user is taken off the share, and the one check of the rights refuses it every action (`locked` as the deciding
entry), so neither its own objects, nor entries, nor links it made or took give anything: a share link it made answers
like one that never was while it is locked. Nothing of it is lost; unlocking brings all of it back. The lock holds on its
own, also where the gate does not lock (an account the gate does not let UnderDoc manage, a gate that did not answer) and
until a gate token of the account expires. In the database: `accounts.locked`, `locked_by` (migration 040).

Limits (B-7): the rights hold at once, but another instance of UnderDoc in front of the same database keeps what it
learned of an account at its door for up to **5 minutes**, so a locked account may still open pages there for that long
(the one check refuses it every action all the same), and a **Samba session** opened before the lock stays open until the
share takes the user off.

## Two levels of administration

- The **administrator** holds the role of the app `UNDERDOC_ADMIN_ROLE` (`underdoc-admin`), or the mark of the command
  line ([sign-in.md](sign-in.md#the-emergency-access)). They do everything below and more.
- The **delegated administrator** holds the role of the app `UNDERDOC_DELEGATE_ROLE` (`underdoc-delegate`), its own,
  neither the administrator's nor the role to create spaces (the start refuses either, B-7):
  - manages the accounts of every group: invites into every local group, gives new sign-in links, locks and unlocks;
  - sees the users and the members of every group;
  - archives and restores groups (B-5).

  Not: modules, how long the log keeps entries, the rules page, the marks of administrators, the rights of objects
  beyond their own, the accounts of administrators and delegates, resetting access.
- A service account is neither, whatever roles the gate gives it, and an agent of either holds none of it (B-4).

The permissions are decided in one place (`account.User.Has` with `PermAccounts`, `PermArchiveGroups`,
`PermAdminister`). Who is on which level comes from the two roles, or with `UNDERDOC_GATE_PERMISSIONS=on` from the
gate's permissions of the app `underdoc.administer` and `underdoc.accounts` instead
([sign-in.md](sign-in.md#the-levels-from-the-gates-permissions), T-98), without the rest of UnderDoc changing.

## Deleting for good with an approval

With `UNDERDOC_APPROVALS=on`, deleting something for good from the trash and emptying the trash also need a **signed
one-time approval of the gate** (B-3): the gate's Go client checks it (`VerifyApproval`), its id (`jti`) is used once
(table `approval_jti`).

1. In the trash, **Delete for good** with the name typed in (or **Empty the trash** with `Trash`). UnderDoc checks
   everything first: owner or administrator, browser session, the name, everything below may go.
2. Only then UnderDoc asks the gate (`<app>.object.purge` with the object and its title, or `<app>.trash.empty` with the
   number of items and a **cutoff**) and sends the browser to the gate's page. The person compares the code and confirms
   with a step-up there.
3. The gate sends the browser back to `/approvals/return`. Only the browser that asked comes back (a cookie with the
   state, compared with the state the gate returns and the one UnderDoc kept), only the account that asked, once.
4. UnderDoc picks the confirmation up, checks the action, then checks the confirmation (this action, these fields, this
   person, this browser, not used yet) outside any transaction, since the gate's keys may have to be fetched (T-40); then
   it locks what goes, **checks again** and deletes, and uses the confirmation up in the same transaction: it is spent
   exactly when the deletion commits, and a deletion that fails spends nothing. A purge the check refuses on the way back uses no confirmation;
   emptying the trash takes only what was deleted at or before its cutoff, never what came after (B-6). The cutoff comes
   from the clock of the database, which also dates the deletions, and when more would go than the confirmation names,
   nothing goes (B-7). The confirmation also names the hash of the IDs that go (field `ids`, SHA-256 of the sorted IDs):
   when others would go, one restored and another deleted in the meantime, nothing goes either (B-8).

Without the setting, deleting for good stays as before: owner or administrator, in the browser, with the name typed in.

<a id="a-new-key-of-the-gate"></a>
## A new key of the gate

UnderDoc acts in the gate with the automation key of its service account. When the gate gets new keys (a new key of the
service account, or a break of the gate's keys, TinySesam T-111 and T-72), the old key of UnderDoc and every sign-in link
not used yet are void at once (B-8). Until UnderDoc has the new key, the gate answers it 401: the users show *the gate
refuses UnderDoc's key*, a new link, a lock in the gate, a reset and deleting for good with an approval answer the same
(502), and the log of UnderDoc says it as an error. This is not a gate that does not answer: trying again does not help.
What the gate's roles of an account are is unknown meanwhile, so delegates and group admins only lock (in UnderDoc).

1. The operator makes a new automation key of UnderDoc's service account in the gate.
2. They put it into the file of `UNDERDOC_GATE_SERVICE_KEY_FILE` (mode 0600, nothing else in it) and restart UnderDoc;
   the start checks it ([below](#configuration)).
3. Invitations and sign-in links handed out before and not used yet are void: give whoever has not signed in yet a new
   link (*New sign-in link*), or invite them again.

## Accounts that exist already

The gate's account API shows UnderDoc only the accounts it made itself. Accounts that exist before are handed to UnderDoc
by the **gate's operator** (`tinysesam accounts adopt --app underdoc …`, or *Take over for …* in the gate's panel). Then:

```bash
underdoc account [--tenant <id>] adopt [--dry-run]                # an account for each the gate shows UnderDoc, by its ID
underdoc account [--tenant <id>] add <remote-id> <login> <name>   # one account bound to a lasting ID, for an import
underdoc account [--tenant <id>] list                             # every account, its ID, its source, its mark
```

Both bind by the lasting ID alone and give no mark of an administrator; an ID bound already keeps its account. An account
made before ADR-32 is bound with `underdoc account bind` ([sign-in.md](sign-in.md#accounts-made-before)).

## Configuration

| Setting | Meaning | Default |
|---|---|---|
| `UNDERDOC_GATE_URL` | The gate's own address, its `base_url`: the calls go there directly, not through the proxy of UnderDoc. https, plain http only to the own machine | none |
| `UNDERDOC_GATE_SERVICE_KEY_FILE` | A file that holds the automation key of UnderDoc's service account in the gate, and nothing else (mode 0600). Never the key itself in the environment, and never in a log | none |
| `UNDERDOC_GATE_APP` | The id of UnderDoc in the gate's `apps` | `underdoc` |
| `UNDERDOC_ACCOUNTS_ROLES` | The roles UnderDoc gives a person it invites, separated by commas, a part of the gate's allowlist. Set, it turns the accounts on | none: off |
| `UNDERDOC_APPROVALS` | `on`: deleting for good waits for an approval of the gate | off |
| `UNDERDOC_DELEGATE_ROLE` | The role of the app that makes a delegated administrator ([sign-in.md](sign-in.md#the-gate)) | `underdoc-delegate` |

**At the start** UnderDoc asks the gate what its key may do (`GET /auth/api/provisioning`) and does not start when the
app is another, a scope is missing (`users:read`, `users:invite`, `users:disable`; `users:reset` turns the reset on), a
role of `UNDERDOC_ACCOUNTS_ROLES` is not on the gate's allowlist, or one of them is the approver role, a role of
administrators or the auditor's. Where the levels of administration follow the gate's permissions
(`UNDERDOC_GATE_PERMISSIONS=on`), it also asks the gate's role API what each role carries
(`GET /auth/api/apps/underdoc/permissions`, TinySesam 0.40.0, the scope `permissions:read`) and does not start when a
role of `UNDERDOC_ACCOUNTS_ROLES` carries `underdoc.administer`, `underdoc.accounts` or `underdoc.audit`, or when the role API
does not answer as it should (an older gate, an error, another app's mapping): a role meant for the people UnderDoc
invites never makes administrators or auditors (T-131). **Before each invitation** it asks the role API again
(T-158), with no cache: a permission the operator gave such a role since the start refuses the next invitation
(409, with the role and the permission), and so does a role API that does not answer (502, fail closed). Neither
reaches the gate's account API; each is a warning in the server's log and an entry `invitation refused` in the audit
log. Taken off the role again, invitations go on, without a new start. What is left is the moment between that read
and the gate making the account. The accounts and the approvals need the database.

**In the gate**, the operator configures the app as the gate's documentation says (*Accounts for applications: the
account API*, *Approvals for application actions*). The gate UnderDoc brings along
([sign-in.md](sign-in.md#the-built-in-gate)) has it in its configuration file,
[`deploy/gate/tinysesam.toml`](../deploy/gate/tinysesam.toml), section `[apps.underdoc]`: the service account
`svc-underdoc`, the allowlist `underdoc-user` (never a role of administrators), the scopes, the approver role
`underdoc-admin` (UnderDoc's administrators, ADR-35), the return address of approvals and the two types
`underdoc.object.purge` and `underdoc.trash.empty` with their fields. A gate in front of several applications gets the
same section in its own configuration.

UnderDoc itself speaks only HTTP to the gate and uses the gate's Go client, never TinySesam's Python API. The test of
this repository runs exactly that file in the published image of the gate (`scripts/check-gate.sh`, in
`scripts/check-services.sh`): the account API, the reset of access and the approvals at the gate's own address through
its proxy, over TLS, and the start of UnderDoc that checks its key there.

## The log

Every one of these is a line of the log (ADR-11), with the lasting ID UnderDoc named to the gate as the one it acted for:
`invited`, `sign-in link`, `locked`, `unlocked`, `access reset`, `account added` (the command line and adopt), and
`deleted for good` with *confirmed in the gate*. A sign-in link is never in it.
