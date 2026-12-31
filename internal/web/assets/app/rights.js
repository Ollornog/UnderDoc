// SPDX-License-Identifier: MIT
// Rights (ADR-29, ADR-36, docs/rights.md): the tab Rights of nav1 and the rights dialog of a document, folder or file. The server
// decides who may do what; this script only shows it and sends what a person changes. The workspace (demo.js) draws the
// tab through UDRights.nav3 and opens the dialog through UDRights.open; this script keeps what it loaded and asks the
// workspace to draw again when something arrives.
window.UDRights = (() => {
  // Members (T-34) manages members and rights like Manage, but deletes nothing and archives nothing.
  const ROLES = [["read", "Read"], ["comment", "Comment"], ["edit", "Edit"], ["members", "Members"], ["manage", "Manage"]];
  const ROLEWORD = { read: "read", comment: "comment", edit: "edit", members: "members", manage: "manage", owner: "owner", custom: "custom" };
  const ACTIONS = ["read", "comment", "create", "write", "delete", "share", "manage"];
  const ACTIONWORD = { read: "Read", comment: "Comment", create: "Create", write: "Write", delete: "Delete", share: "Share", manage: "Manage" };
  const MODES = [["read", "Read"], ["comment", "Comment"], ["edit", "Edit"], ["upload", "Upload only"]];
  const VALUES = [["", "Inherit"], ["allow", "Allow"], ["deny", "Deny"]];
  const VIA = { owner: "owns it", "owner above": "owns what lies above", person: "as a person", group: "through a group", tenant: "as everyone", link: "through a link" };
  const st = { logCase: "", people: null, groups: null, links: null, users: null, log: null, keep: null, agents: null, held: null, heldFor: "", check: null, who: null, members: {}, open: {}, error: "", busy: false,
    // Accounts through the gate (T-33): what each account is in the gate, a sign-in link shown once, a reset under way.
    acct: {}, signin: null, reset: null };
  let redraw = () => {};
  let me = { id: "", admin: false };

  const esc = (s) => String(s ?? "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[c]);
  const when = (s) => (s ? new Date(s).toLocaleString(UDI18n.locale) : "");
  const day = (s) => (s ? new Date(s).toLocaleDateString(UDI18n.locale) : "never");

  async function api(method, url, body) {
    const init = { method, credentials: "same-origin", headers: { Accept: "application/json" } };
    if (body !== undefined) {
      init.headers["Content-Type"] = "application/json";
      init.body = JSON.stringify(body);
    }
    const r = await fetch(url, init);
    if (!r.ok) {
      let message = String(r.status);
      try {
        message = (await r.json()).error || message;
      } catch (e) {
        /* no JSON */
      }
      throw new Error(message);
    }
    return r.status === 204 ? null : r.json();
  }

  // load fetches what a section shows, once, and draws again when it is there.
  async function load(key, url, after) {
    if (st[key] !== null || st.open[key]) return;
    st.open[key] = true;
    try {
      st[key] = await api("GET", url);
      if (after) after();
    } catch (e) {
      st.error = e.message;
    }
    st.open[key] = false;
    redraw();
  }
  const reload = (...keys) => {
    keys.forEach((k) => {
      st[k] = null;
    });
    redraw();
  };

  // The icons of the three kinds a role goes to (lucide, as in C22's rights block): the icon and the words tell the kind,
  // never a colour alone.
  const svg = (name, paths) =>
    `<svg data-icon-lu="${name}" class="size-4 text-muted-foreground" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${paths}</svg>`;
  const KIND_ICON = {
    tenant: svg("globe", '<circle cx="12" cy="12" r="10"/><path d="M12 2a14.5 14.5 0 0 0 0 20 14.5 14.5 0 0 0 0-20"/><path d="M2 12h20"/>'),
    group: svg("users", '<path d="M16 21v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2"/><circle cx="9" cy="7" r="4"/><path d="M22 21v-2a4 4 0 0 0-3-3.87"/><path d="M16 3.13a4 4 0 0 1 0 7.75"/>'),
    person: svg("user", '<path d="M19 21v-2a4 4 0 0 0-4-4H9a4 4 0 0 0-4 4v2"/><circle cx="12" cy="7" r="4"/>'),
  };
  const X_ICON = '<svg data-icon-lu="x" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M18 6 6 18"/><path d="m6 6 12 12"/></svg>';

  // roleSelect picks a preset (ADR-36): the roles of ADR-29 as sets of actions. Entries that are no preset show as Custom,
  // which cannot be picked: it comes from the single actions.
  const roleSelect = (name, current, disabled) =>
    `<select class="select" name="${name}" data-rsel="${name}"${disabled ? " disabled" : ""} aria-label="Role">${current === "custom" ? '<option value="custom" selected disabled>Custom</option>' : ""}${ROLES.map((r) => `<option value="${r[0]}"${r[0] === current ? " selected" : ""}>${r[1]}</option>`).join("")}</select>`;
  // summary says entries in words: what is allowed and what is denied.
  const summary = (actions) => {
    const a = ACTIONS.filter((x) => (actions || {})[x] === "allow").map((x) => ACTIONWORD[x]);
    const d = ACTIONS.filter((x) => (actions || {})[x] === "deny").map((x) => ACTIONWORD[x]);
    return [a.length ? `✅ ${a.join(", ")}` : "", d.length ? `❌ ${d.join(", ")}` : ""].filter(Boolean).join(" · ");
  };
  // actionsForm sets each action of one holder to inherit, allow or deny, with the box "with subgroups" for a group.
  const actionsForm = (g) =>
    `<form class="grid gap-2" data-rform="actions" data-kind="${esc(g.kind)}" data-who="${esc(g.who)}"><div class="grid grid-cols-2 gap-2">${ACTIONS.map(
      (a) =>
        `<label class="label" for="udact-${esc(g.kind)}-${esc(g.who)}-${a}">${ACTIONWORD[a]}</label><select class="select" id="udact-${esc(g.kind)}-${esc(g.who)}-${a}" name="${a}" data-action="${a}">${VALUES.filter((v) => g.kind !== "agents" || v[0] !== "allow")
          .map((v) => `<option value="${v[0]}"${((g.actions || {})[a] || "") === v[0] ? " selected" : ""}>${v[1]}</option>`)
          .join("")}</select>`,
    ).join("")}</div>${g.kind === "group" ? `<label class="label"><input class="input" type="checkbox" name="subgroups"${g.subgroups === false ? "" : " checked"}> With subgroups</label>` : ""}<div><button class="btn" data-variant="outline" data-size="sm" type="submit">Save the actions</button></div></form>`;
  // whoSelect picks everyone, a group or a person in one combobox, grouped, an icon per kind (C22's rights block). Its
  // behaviour is Basecoat's core and combobox alone, which take over nothing but .combobox, so the menus the workspace
  // draws stay the app's. The choice is the hidden input named name; everyone is chosen until someone else is, as the
  // first entry of a select would be. It stands in a section of a dialog that scrolls: data-popover-fixed lets C22 place
  // its list fixed, so it is not cut off there (upwards when there is no room below).
  const WHO_CHEVRON = '<svg data-icon-lu="chevron-down" class="combobox-trigger-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m6 9 6 6 6-6"/></svg>';
  const whoOption = (value, label, filter, icon, sub) =>
    `<div role="option" data-value="${esc(value)}" data-label="${esc(label)}" data-filter="${esc(filter)}"${value === "tenant:" ? ' aria-selected="true"' : ""}>${icon}${sub ? `<span class="flex flex-col"><span>${esc(label)}</span><span class="text-muted-foreground text-xs">${esc(sub)}</span></span>` : `<span>${esc(label)}</span>`}</div>`;
  const whoSelect = (name, withTenant) => {
    const p = st.people || { people: [], groups: [] };
    const id = `udwho-${name}`;
    const groups = p.groups.length
      ? `<hr role="separator"><div role="group" aria-labelledby="${id}-groups"><div role="heading" id="${id}-groups">Groups</div>${p.groups.map((g) => whoOption(`group:${g.id}`, `Group ${g.name}`, `${g.name} group`, KIND_ICON.group, g.source === "synced" ? "from the sign-in" : "local")).join("")}</div>`
      : "";
    const people = `<hr role="separator"><div role="group" aria-labelledby="${id}-people"><div role="heading" id="${id}-people">People</div>${p.people.map((x) => whoOption(`person:${x.id}`, x.name, `${x.name} ${x.login}`, KIND_ICON.person, x.login)).join("")}</div>`;
    const tenant = withTenant ? whoOption("tenant:", "Everyone in this workspace", "everyone workspace", KIND_ICON.tenant, "") : "";
    return `<div class="combobox w-full max-w-xs" id="${id}" data-who-pick data-popover-fixed><input type="text" class="input" id="${id}-input" role="combobox" autocomplete="off" spellcheck="false" aria-autocomplete="list" aria-expanded="false" aria-controls="${id}-listbox" placeholder="Search a person or group …" aria-label="Who">${WHO_CHEVRON}<div id="${id}-popover" data-popover aria-hidden="true"><div role="listbox" id="${id}-listbox" aria-orientation="vertical" aria-labelledby="${id}-input" data-empty="Nobody found.">${(tenant + groups + people).replace(/^<hr role="separator">/, "")}</div></div><input type="hidden" name="${name}" value="${withTenant ? "tenant:" : ""}"></div>`;
  };
  // personSelect chooses an account. With choose, nobody is chosen until someone is, and without is left out: a form that
  // gives something away must not have a default that sends it somewhere by itself.
  const personSelect = (name, current, choose, without) => {
    const p = st.people || { people: [] };
    const first = choose ? '<option value="" selected disabled>Choose someone</option>' : "";
    return `<select class="select" name="${name}" aria-label="Person"${choose ? " required" : ""}>${first}${p.people.filter((x) => x.id !== without).map((x) => `<option value="${esc(x.id)}"${x.id === current ? " selected" : ""}>${esc(x.name)} (${esc(x.login)})</option>`).join("")}</select>`;
  };
  // small is a small outline button of C22: xs in the panel of the workspace, sm in the dialog.
  const small = (attrs, label, inDialog) => `<button class="btn" data-variant="outline" data-size="${inDialog ? "sm" : "xs"}" type="button" ${attrs}>${label}</button>`;
  // In the dialog, from C22's rights block: a fact with its action at the end is an .item, taking a role back the small
  // ghost button with the cross, named for whom.
  const fact = (attrs, name, sub, side) =>
    `<article class="item" data-variant="outline" data-size="sm" role="listitem" ${attrs}><section><h4 class="font-medium">${name}</h4>${sub ? `<p class="text-muted-foreground text-sm">${sub}</p>` : ""}</section>${side ? `<aside class="flex flex-wrap items-center gap-2">${side}</aside>` : ""}</article>`;
  const takeBack = (attrs, whom) => `<button class="btn" data-variant="ghost" data-size="icon-sm" type="button" ${attrs} aria-label="Take back: ${whom}" title="Take back">${X_ICON}</button>`;
  const submit = (label) => `<button class="btn" data-variant="outline" data-size="xs" type="submit">${label}</button>`;
  const problem = () => (st.error ? `<p class="text-sm" role="alert" data-rights-error>✗ ${esc(st.error)}</p>` : "");
  // The parts of the panel in nav3, from C22: a heading, a quiet hint, entries of a list (an .item with a quiet line and
  // its buttons at the end).
  const head = (t) => `<h3 class="font-semibold">${t}</h3>`;
  const hint = (t, attrs = "") => `<p class="text-muted-foreground text-xs"${attrs}>${t}</p>`;
  const entry = (attrs, name, sub, side) =>
    `<div class="item" data-variant="outline" data-size="sm" role="listitem" ${attrs}><section><h4>${name}</h4>${sub ? `<p class="text-muted-foreground text-xs">${sub}</p>` : ""}</section>${side ? `<aside class="flex flex-wrap gap-1">${side}</aside>` : ""}</div>`;
  const entries = (attrs, inner) => `<div class="item-group" role="list" ${attrs}>${inner}</div>`;

  // --- The tab Rights

  const SECTIONS = [["groups", "Groups", "user"], ["users", "Users", "user"], ["links", "Share links", "link"], ["check", "Access check", "search"], ["agents", "My agents", "ai"], ["log", "Log", "list"]];

  function nav3(sec, user) {
    me = user || me;
    load("people", "/api/people");
    let body = "";
    if (sec === "groups") body = groupsHtml();
    else if (sec === "users") body = usersHtml();
    else if (sec === "links") body = linksHtml();
    else if (sec === "log") body = logHtml();
    else if (sec === "agents") body = agentsHtml();
    else body = checkHtml();
    return `<div><aside class="card gap-3 px-4 py-4" data-rights="${esc(sec)}">${problem()}${body}</aside></div>`;
  }

  // --- Accounts through the gate (T-33, docs/accounts.md): only where the instance has the gate's account API, only for a
  // person in the browser. The server decides who may do what; these only show it.
  const GATE = { active: "active in the gate", disabled: "locked in the gate", disabled_operator: "locked by the gate's operator", deleting: "being deleted in the gate",
    unmanaged: "managed by the gate's operator, not by UnderDoc", unbound: "bound to no account of the gate", unknown: "the gate did not answer",
    key: "the gate refuses UnderDoc's key: its operator gives UnderDoc a new one" };
  // accountButton opens what can be done with an account in the gate.
  const accountButton = (id) => (me.accounts ? small(`data-ract="account" data-id="${esc(id)}" aria-expanded="${!!st.acct[id]}"`, "Account") : "");
  // accountDetail is the state of an account in UnderDoc and the gate, with its buttons, below its entry.
  function accountDetail(id) {
    const a = st.acct[id];
    if (!a) return "";
    if (a.error) return `<div class="ps-4" data-account="${esc(id)}">${hint("✗ " + esc(a.error))}</div>`;
    const words = `${a.locked ? "❌ locked in UnderDoc" : "✅ not locked in UnderDoc"} · ${esc(GATE[a.gate] || a.gate)}${a.gate === "active" || a.gate === "disabled" ? (a.signedIn ? " · has signed in" : " · has not signed in yet") : ""}`;
    const buttons = [
      a.lock ? small(`data-ract="lock" data-id="${esc(id)}" data-on="${a.locked ? "0" : "1"}" data-name="${esc(a.name)}"`, a.locked ? "Unlock" : "Lock") : "",
      a.remove ? small(`data-ract="removeacct" data-id="${esc(id)}" data-name="${esc(a.name)}"`, "Remove from my groups") : "",
      a.link ? small(`data-ract="signinlink" data-id="${esc(id)}"`, "New sign-in link") : "",
      a.reset ? small(`data-ract="reset" data-id="${esc(id)}" data-name="${esc(a.name)}"`, "Reset access") : "",
    ].join("");
    return `<div class="flex flex-col gap-1 ps-4" data-account="${esc(id)}">${hint(words, " data-account-state")}${buttons ? `<div class="flex flex-wrap gap-1">${buttons}</div>` : ""}${signinFor(id)}${resetFor(id)}</div>`;
  }
  // signinBox shows a sign-in link once, to hand over: UnderDoc keeps it nowhere.
  const signinBox = (l) =>
    `<div class="flex flex-col gap-1" data-signin-link>${hint(`Hand this sign-in link over yourself; it is shown once and works until ${esc(new Date(l.expires * 1000).toLocaleString(UDI18n.locale))}.${l.warning ? " " + esc(l.warning) : ""}`)}<div class="flex items-center gap-2"><input class="input" readonly value="${esc(l.link)}" aria-label="Sign-in link">${small('data-ract="copy"', "Copy")}</div></div>`;
  const signinFor = (key) => (st.signin && st.signin.for === key ? signinBox(st.signin) : "");
  function resetFor(id) {
    const r = st.reset;
    if (!r || r.account !== id) return "";
    if (r.state === "pending")
      return `<div class="flex flex-col gap-1" data-reset>${hint(`Confirm the reset in the gate, with the code ${esc(r.matchCode)}: `)}<a class="text-sm underline" href="${esc(r.approveUrl)}" target="_blank" rel="noopener noreferrer">Open the confirmation in the gate</a>${hint("Waiting for the gate …")}</div>`;
    if (r.state === "ok") return signinBox(r);
    return hint(`✗ The access was not reset (${esc(r.state)}).`, " data-reset");
  }
  async function waitReset(id, approval) {
    while (st.reset && st.reset.approval === approval) {
      let r;
      try {
        r = await api("POST", `/api/approvals/${encodeURIComponent(approval)}/wait`);
      } catch (e) {
        st.reset.state = e.message;
        redraw();
        return;
      }
      if (!st.reset || st.reset.approval !== approval) return;
      if (r.state !== "pending") {
        Object.assign(st.reset, r);
        delete st.acct[id];
        redraw();
        return;
      }
    }
  }
  async function loadAccount(id) {
    try {
      st.acct[id] = await api("GET", `/api/accounts/${encodeURIComponent(id)}`);
    } catch (e) {
      st.acct[id] = { error: e.message };
    }
    redraw();
  }
  // inviteForm invites a colleague into a local group: the gate makes the account, UnderDoc puts them into the group.
  const inviteForm = (g) =>
    `<form class="flex flex-wrap items-center gap-2" data-rform="invite" data-g="${esc(g.id)}"><input class="input" name="login" data-keep="inv-login:${esc(g.id)}" maxlength="200" required placeholder="Login" aria-label="Login of the colleague to invite"><input class="input" name="name" data-keep="inv-name:${esc(g.id)}" maxlength="200" placeholder="Name" aria-label="Name of the colleague"><input class="input" type="email" name="email" data-keep="inv-mail:${esc(g.id)}"maxlength="320" placeholder="Mail (optional)" aria-label="Mail of the colleague">${submit("Invite")}</form>${signinFor("group:" + g.id)}`;

  // groupHistory asks whoever adds to a group whether the old versions of what it reads go along to the new readers
  // (T-48), as the rights dialog does; default no, and only taken where they manage what the group reads, which it says
  // (N18).
  const groupHistory = `<label class="label" title="Only where you manage what the group reads"><input class="input" type="checkbox" name="history" data-group-history> Give the old versions along, where you manage them</label>`;

  // groupsHtml lists the groups (ADR-36): local ones contain persons, groups and groups from the sign-in; whoever manages a
  // group (administrators, its group admins and those of a group above it) changes its members, groups and admins and
  // makes groups inside it.
  function groupsHtml() {
    load("groups", "/api/groups");
    if (st.groups === null) return hint("Loading…");
    const names = Object.fromEntries((st.people ? st.people.groups : st.groups).map((g) => [g.id, g.name]));
    const rows = st.groups.map((g) => {
      const open = st.members[g.id];
      const local = g.source === "local";
      const may = g.admin && local && !g.archived;
      let detail = "";
      if (open) {
        const people = open.members.map((m) => entry("", esc(m.name), esc(m.login), (may ? small(`data-ract="unmember" data-g="${esc(g.id)}" data-id="${esc(m.id)}"`, "Take out") : "") + (m.id !== me.id ? accountButton(m.id) : "")) + accountDetail(m.id)).join("");
        const inner = open.groups.map((x) => entry(`data-subgroup="${esc(x.name)}"`, `${KIND_ICON.group} ${esc(x.name)}`, x.source === "local" ? "group inside" : "from the sign-in, inside", may ? small(`data-ract="ungroup" data-g="${esc(g.id)}" data-id="${esc(x.id)}"`, "Take out") : "")).join("");
        const admins = open.admins.map((m) => entry("", esc(m.name), "group admin", may ? small(`data-ract="unadmin" data-g="${esc(g.id)}" data-id="${esc(m.id)}"`, "Take back") : "")).join("");
        const others = (st.people ? st.people.groups : []).filter((x) => x.id !== g.id && !open.groups.some((y) => y.id === x.id));
        const forms = may
          ? `<form class="flex flex-wrap items-center gap-2" data-rform="member" data-g="${esc(g.id)}">${personSelect("account", "")}${groupHistory}${submit("Add")}</form>
            <form class="flex flex-wrap items-center gap-2" data-rform="subgroup" data-g="${esc(g.id)}"><select class="select" name="group" aria-label="Group to put inside">${others.map((x) => `<option value="${esc(x.id)}">${esc(x.name)}${x.source === "local" ? "" : " (from the sign-in)"}</option>`).join("")}</select>${groupHistory}${submit("Put inside")}</form>
            <form class="flex flex-wrap items-center gap-2" data-rform="groupadmin" data-g="${esc(g.id)}">${personSelect("account", "")}${submit("Make group admin")}</form>
            <form class="flex flex-wrap items-center gap-2" data-rform="group" data-parent="${esc(g.id)}"><input class="input" name="name" data-keep="grp-name:${esc(g.id)}" maxlength="200" required placeholder="New group inside" aria-label="Name of the new group inside"><input type="hidden" name="description" value="">${submit("Make")}</form>`
          : "";
        const invite = me.accounts && local && !g.archived && (may || me.delegate) ? inviteForm(g) : "";
        detail = `<div class="flex flex-col gap-2 ps-4" data-group-detail="${esc(g.name)}">${people ? entries("", people) : hint("No person directly.")}${inner ? entries("data-subgroups", inner) : ""}${admins ? entries("data-admins", admins) : hint("No group admin.")}${forms}${invite}</div>`;
      }
      const inside = (g.parents || []).map((id) => names[id] || id);
      const sub = `${g.members} ${g.members === 1 ? "person" : "persons"}${g.groups ? ` · ${g.groups} ${g.groups === 1 ? "group" : "groups"} inside` : ""} · ${local ? "local" : "from the sign-in, read only"}${inside.length ? " · inside " + inside.map(esc).join(", ") : ""}${may ? " · ✓ you manage it" : ""}${g.archived ? " · archived: what is allowed to it holds for nobody" : ""}${g.description ? " · " + esc(g.description) : ""}`;
      const archive = !g.archive ? "" : g.archived
        ? small(`data-ract="restoregroup" data-g="${esc(g.id)}"`, "Restore")
        : small(`data-ract="archivegroup" data-g="${esc(g.id)}" data-name="${esc(g.name)}"`, "Archive");
      return entry(`data-group="${esc(g.name)}"`, esc(g.name), sub,
        small(`data-ract="members" data-g="${esc(g.id)}" aria-expanded="${!!open}"`, "Members") + archive) + detail;
    });
    const make = me.admin
      ? `<form class="grid gap-2" data-rform="group">${head("New group")}<input class="input" name="name" data-keep="grp-name:" maxlength="200" required placeholder="Name" aria-label="Name of the group"><input class="input" name="description" data-keep="grp-desc"maxlength="1000" placeholder="What it is for (optional)" aria-label="Description"><div>${submit("Make the group")}</div></form>`
      : "";
    return `${head("Groups")}${hint(me.admin ? "Every group of this workspace. A group holds persons and other groups, and what is granted to it holds for the groups inside it. Groups from the sign-in come with it and can only be read here." : "The groups you belong to, and those you manage as a group admin.")}${rows.length ? entries("", rows.join("")) : hint("No group yet.")}${make}`;
  }

  // agentsHtml says what one's own agents may do (ADR-36): every sign-in that is not a session, such as an assistant with
  // a token. Agents never manage rights, share, delete for good or read passwords; here each person narrows the rest.
  function agentsHtml() {
    load("agents", "/api/me/agents");
    if (st.agents === null) return hint("Loading…");
    return `${head("My agents")}${hint("Agents act for you without a session of yours, such as an assistant signed in with a token. They never manage rights, share, delete for good or read passwords. Narrow here what else they may do.")}<form class="grid gap-2" data-rform="agents">${st.agents.possible
      .map((a) => `<label class="label"><input class="input" type="checkbox" name="act" data-keep="agent-act:${esc(a)}" value="${esc(a)}"${st.agents.actions.includes(a) ? " checked" : ""}> ${esc(ACTIONWORD[a] || a)}</label>`)
      .join("")}<div>${submit("Save")}</div></form>${hint("What your agents read counts for their next write for this long: a write to where more people read than read it is marked for you to check. Checking such a mark starts it anew.")}<form class="flex items-center gap-2" data-rform="readhours"><input class="input" type="number" name="hours" data-keep="agent-hours" min="1" max="168" value="${esc(String(st.agents.readHours || 12))}" aria-label="Hours the reads of my agents count"> hours ${submit("Save")}</form>`;
  }

  function usersHtml() {
    // A delegated administrator manages the accounts of every group, so sees the users with their accounts (T-33).
    if (!me.admin && me.delegate && me.accounts) {
      load("users", "/api/users");
      if (st.users === null) return hint("Loading…");
      return `${head("Users")}${hint("As a delegated administrator you invite, lock and give new sign-in links to the accounts of every group, but not to administrators.")}${entries("", st.users.map((u) => entry(`data-user="${esc(u.login)}"`, esc(u.name), `${esc(u.login)}${u.locked ? " · ❌ locked" : ""}`, u.id !== me.id ? accountButton(u.id) : "") + accountDetail(u.id)).join(""))}`;
    }
    if (!me.admin) {
      const p = st.people;
      if (p === null) return hint("Loading…");
      return `${head("Users")}${hint("Who works in this workspace. Administrators manage their rights.")}${entries("", p.people.map((x) => entry("", esc(x.name), esc(x.login), "")).join(""))}`;
    }
    load("users", "/api/users");
    if (st.users === null) return hint("Loading…");
    return `${head("Users")}${hint("Administrators manage rights, not content. They hold the role of the app at the sign-in gate; an account marked on the command line in an emergency shows ✓ marked, and the mark can be taken back here.")}${entries("", st.users
      .map((u) => {
        const act = u.admin ? small(`data-ract="admin" data-id="${esc(u.id)}" data-on="0"`, "Take back the mark") : "";
        return entry(`data-user="${esc(u.login)}"`, esc(u.name), `${esc(u.login)}${u.bound ? "" : " · not bound to the gate yet"}${u.admin ? " · ✓ marked administrator" : ""}${u.locked ? " · ❌ locked" : ""}${u.groups.length ? " · " + u.groups.map(esc).join(", ") : ""}`, act + small(`data-ract="heldby" data-id="${esc(u.id)}"`, "What may they do") + (u.id !== me.id ? accountButton(u.id) : "")) + accountDetail(u.id) + (st.heldFor === u.id ? heldHtml() : "");
      })
      .join(""))}`;
  }

  function linksHtml() {
    load("links", "/api/links");
    if (st.links === null) return hint("Loading…");
    return `${head("Share links")}${hint(`${me.admin ? "Every link of this workspace." : "The links you made, and those on what you manage."} A link is made in the rights of a document, folder or file.`)}${linkRows(st.links, true)}`;
  }

  const MODEWORD = { read: "read", comment: "comment", edit: "edit", upload: "upload only" };
  function linkRows(links, withTitle, inDialog) {
    if (!links.length) return inDialog ? '<p class="text-sm text-muted-foreground">No link.</p>' : hint("No link.");
    return `<div class="table-container"><table class="table" data-links><thead><tr>${withTitle ? "<th>Of</th>" : ""}<th>Mode</th><th>Made by</th><th>Ends</th><th></th></tr></thead><tbody>${links
      .map(
        (l) =>
          `<tr data-link="${esc(l.id)}">${withTitle ? `<td>${esc(l.title)}</td>` : ""}<td>${MODEWORD[l.mode] || esc(l.mode)}${l.password ? " · 🔒 password" : ""}${l.users ? ` · ${l.users} opened` : ""}</td><td>${esc(l.creator)}<br><small>${when(l.created)}</small></td><td>${day(l.expires)}${inDialog ? `<div data-later-link>${laterSelect(`data-link-history data-id="${esc(l.id)}"`, l.history, "Old versions for whoever takes the link later")}</div>` : ""}</td><td>${small(`data-ract="revoke" data-id="${esc(l.id)}"`, "Revoke", inDialog)}</td></tr>`,
      )
      .join("")}</tbody></table></div>`;
  }

  const ACTION = { open: "opened", change: "changed", grant: "role", inherit: "inheritance", owner: "owner", group: "group", member: "member", admin: "administrator",
    "link made": "link made", "link revoked": "link revoked", "link renewed": "link renewed", "link history": "old versions of a link", "link opened": "link opened", "link used": "link used",
    "link wrong password": "✗ wrong password of a link", "link upload": "upload through a link", "log kept": "log kept", "log expired": "log expired", "log read": "log read",
    "audit role": "auditor", "log export": "self-disclosure export" };
  // named turns the IDs of accounts and groups in a line of the log into their names, where they are known.
  function named(text) {
    const p = st.people || { people: [], groups: [] };
    let out = esc(text);
    p.people.forEach((x) => (out = out.split(esc(x.id)).join(esc(x.name))));
    p.groups.forEach((g) => (out = out.split(esc(g.id)).join(esc(g.name))));
    return out;
  }
  // Who writes here (T-187, docs/rights.md#who-writes-here).
  const W = UDI18n.table('writing', {
    title: 'Who writes here',
    above: 'As above',
    mode: { none: 'No agents', people: 'People only', together: 'Together', agents: 'Agents only' },
    from: (from) => `from ${from}`,
    nobody: 'Agents may not write here either, so nobody writes here.',
  });

  // keepHtml says how long each class of the log keeps an entry and whether reads are logged; administrators change it
  // (ADR-29, T-44). Reads go on only with the confirmation that their requirements are met (docs/rights.md#the-log):
  // information alone never replaces co-determination.
  const K = UDI18n.table('logkeep', {
    classes: { versions: "Changes", audit: "Audit", access: "Reads", ai: "AI", feeds: "Feeds fetched" },
    days: (name, days) => `${name} ${days} days`,
    daysOf: (name) => `Days the log keeps ${name}`,
    unit: "days",
    readsOn: "Reads are logged.",
    readsOff: "Reads are not logged.",
    logReads: "Log who read what",
    confirmedBy: (who) => `Reads confirmed by ${who}.`,
    save: "Save",
    whichCase: "Where, and with a works council?",
    caseLabel: "Case",
    chooseFirst: "Choose the case first.",
    neverReplaces: "Information alone never replaces co-determination.",
    // The server names each case and what it confirms in English; another language has its own words here, by the key.
    cases: {},
  });
  const caseWords = (c) => K.cases[c.key] || c;
  const CLASSWORD = K.classes;
  function keepHtml() {
    load("keep", "/api/log/settings");
    if (st.keep === null) return "";
    const k = st.keep;
    const reads = k.accessOn ? K.readsOn : K.readsOff;
    if (!me.admin) return hint(`${k.classes.map((c) => K.days(CLASSWORD[c.name] || esc(c.name), c.days)).join(" · ")}. ${reads}`, " data-keep");
    // A number with its unit is C22's input group.
    const day = (c) =>
      `<label class="text-sm" for="udkeep-${esc(c.name)}">${CLASSWORD[c.name] || esc(c.name)}</label><div class="input-group w-28"><input class="input" id="udkeep-${esc(c.name)}" type="number" name="${esc(c.name)}" data-keep min="${c.min}" max="${c.max}" value="${c.days}" required aria-label="${K.daysOf(CLASSWORD[c.name] || esc(c.name))}"><span data-align="inline-end">${K.unit}</span></div>`;
    return `<form class="flex flex-col gap-2" data-rform="keep" data-keep><div class="flex flex-wrap items-center gap-2">${k.classes.map(day).join("")}</div><label class="label"><input class="input" type="checkbox" name="accessOn" data-keep="keep-accessOn"${k.accessOn ? " checked" : ""}> ${K.logReads}</label>${k.accessOn ? "" : caseHtml(k)}${k.accessOn && k.accessConfirmed ? hint(K.confirmedBy(named(k.accessConfirmed))) : ""}<div>${submit(K.save)}</div></form>`;
  }

  // caseHtml asks in which case reads go on (T-136), Germany or Austria, with or without a works council, and names what
  // the administrator confirms for it; nothing is confirmed before a case is chosen.
  function caseHtml(k) {
    const c = k.cases.find((x) => x.key === st.logCase);
    const options = `<option value="">${K.whichCase}</option>${k.cases.map((x) => `<option value="${esc(x.key)}"${x.key === st.logCase ? " selected" : ""}>${esc(caseWords(x).where)}</option>`).join("")}`;
    return `<label class="text-sm" for="udkeep-case">${K.caseLabel}</label><select class="select" id="udkeep-case" name="case" data-log-case>${options}</select><label class="label"><input class="input" type="checkbox" name="confirm" data-keep="keep-confirm:${esc(st.logCase || "")}"${c ? "" : " disabled"}> <span data-confirm-text>${c ? esc(caseWords(c).confirm) : K.chooseFirst}</span></label>${hint(K.neverReplaces, " data-confirm-hint")}`;
  }

  function logHtml() {
    load("log", "/api/log?limit=200");
    if (st.log === null) return hint("Loading…");
    const all = me.admin || me.auditor;
    const reader = me.auditor && !me.admin ? " You read it as an auditor, and change nothing here." : "";
    const logged = all ? " Each reading of the log of others is logged, by person only with a reason." : " Reading it by another person needs a reason and is logged.";
    const mine = `<p class="text-sm" data-mine>Your own entries for a self-disclosure: <a href="/api/log/mine?format=csv" download>CSV</a> · <a href="/api/log/mine?format=json" download>JSON</a>. The export is logged.</p><p class="text-sm" data-profile>The log profile, an attachment for a works agreement: <a href="/api/log/profile?lang=en" download>English</a> · <a href="/api/log/profile?lang=de" download>Deutsch</a>.</p>`;
    return `${head("Log")}${hint(`${all ? "Everything of this workspace." : "What you did, and what happened to what you manage."}${reader} Opening and changing count once an hour.${logged}`)}${me.agent ? "" : mine}${keepHtml()}${
      st.log.length
        ? `<ol class="timeline" data-size="sm" data-log>${st.log.map(logEntry).join("")}</ol><div>${small('data-ract="reloadlog"', "Newer entries")}</div>`
        : hint("Nothing logged yet.")
    }`;
  }

  // logEntry is one entry of the log as C22's timeline draws it (admin-panel block): what, as a badge in words (a refused
  // password says so with ✗), who and when in the head; the object and the detail below.
  function logEntry(e) {
    const what = ACTION[e.action] || esc(e.action);
    const badge = `<span class="badge" data-variant="${e.action === "link wrong password" ? "destructive" : "outline"}">${what}</span>`;
    const detail = `${e.objectTitle ? esc(e.objectTitle) : ""}${e.objectTitle && e.detail ? " · " : ""}${e.detail ? named(e.detail) : ""}`;
    const who = e.masked ? "another person" + (e.agent ? " (agent)" : "") : e.actor ? esc(e.actorName) + (e.agent ? " (agent)" : "") : e.action === "log expired" ? "UnderDoc" : "someone with a link";
    return `<li data-entry="${esc(e.action)}" data-class="${esc(e.class || "")}"><header>${badge}<span>${who}</span><time datetime="${esc(e.at)}">${when(e.at)}</time></header>${detail ? `<p>${detail}</p>` : ""}</li>`;
  }

  // heldHtml lists where the account asked for holds a role of its own; administrators transfer in place what it owns,
  // such as what someone left behind (ADR-29, 2026-11-19).
  function heldHtml() {
    return st.held
      ? st.held.length
        ? `${entries("data-held", st.held.map((x) => entry(`data-held-row="${esc(x.object)}"`, esc(x.title), `${ROLEWORD[x.role] || esc(x.role)} · ${VIA[x.via] || esc(x.via)}${x.name ? " " + esc(x.name) : ""}`, me.admin && x.via === "owner" && st.heldFor !== me.id ? `<form class="flex items-center gap-2" data-rform="transfer" data-id="${esc(x.object)}">${personSelect("to", "", true, st.heldFor)}${submit("Transfer")}</form>` : "")).join(""))}${me.admin && st.held.some((x) => x.via === "owner") && st.heldFor !== me.id ? hint("Whoever left owns what is listed with Transfer. Give it to someone else: you see its title and its rights, not its content.") : ""}`
        : hint("Nothing of their own: what they see comes from everyone.")
      : "";
  }

  function checkHtml() {
    const forWhom = me.admin ? `<form class="flex items-center gap-2" data-rform="held">${personSelect("account", st.heldFor || me.id)}${submit("Show")}</form>` : "";
    const held = heldHtml();
    const who = st.who
      ? `<div class="flex flex-col gap-2" data-who>${st.who.private ? hint(`Private: only ${esc(st.who.ownerName)} sees it.`) : `${hint(`Owner: ${esc(st.who.ownerName)}${st.who.inherit ? "" : " · takes no roles from above"}`)}${grantList(st.who.own, false)}${st.who.inherited.length ? `<h4 class="text-sm font-medium">From above</h4>${grantList(st.who.inherited, true)}` : ""}`}</div>`
      : "";
    const check = st.check ? `<p class="text-muted-foreground text-xs" data-check>${st.check.agent ? "As an agent · " : ""}${st.check.role ? `Role: ${ROLEWORD[st.check.role] || esc(st.check.role)}` : "No role: sees nothing of it"}</p>${decisions(st.check.actions)}` : "";
    return `${head("What may someone do")}${forWhom}${held}
      ${head("Who sees something")}<form class="grid gap-2" data-rform="who"><input class="input" name="object" data-keep="who-object" required placeholder="Address or ID, such as /o/7k2m9q4x1c" aria-label="Address of the object">${me.admin ? personSelect("account", me.id) : ""}<label class="label"><input class="input" type="checkbox" name="agent" data-keep="who-agent"> As their agent</label><div>${submit("Check")}</div></form>${who}${check}`;
  }

  // decisions shows, for each action, whether it is allowed and what decided it, with where that comes from (ADR-36), so
  // a deny is never a riddle. ✅ and ❌ say it, never a colour alone.
  const DECIDED = { owner: "owns it", "owner above": "owns what lies above", link: "through a link", private: "private", none: "no entry up to the top",
    agents: "denied to agents", "agents default": "agents never do this", "agents own": "the person does not let their agents do this", unknown: "nobody known" };
  const holderName = (d) => (d.kind === "tenant" ? "everyone" : d.kind === "group" ? `group ${esc(d.name)}` : d.kind === "agents" ? "Agents" : esc(d.name));
  const decided = (d) => (d.via === "entry" ? `${d.value} for ${holderName(d)}` : DECIDED[d.via] || esc(d.via)) + (d.title ? ` · on ${esc(d.title)}` : "");
  const decisions = (list) =>
    list && list.length
      ? `<div class="table-container"><table class="table" data-decisions><thead><tr><th>Action</th><th></th><th>Decided by</th></tr></thead><tbody>${list.map((d) => `<tr data-decision="${esc(d.action)}"><td>${esc(ACTIONWORD[d.action] || d.action)}</td><td>${d.allowed ? "✅ allowed" : "❌ denied"}</td><td>${decided(d)}</td></tr>`).join("")}</tbody></table></div>`
      : "";

  const grantName = (g) => (g.kind === "tenant" ? "Everyone" : g.kind === "group" ? `Group ${esc(g.name)}` : g.kind === "agents" ? "Agents" : esc(g.name));
  // grantList lists roles as entries; a role from above names where it comes from and the role as one split badge.
  const grantList = (list, from) =>
    list.length
      ? entries("", list.map((g) => (from ? entry("", kindName(g), g.role === "custom" ? summary(g.actions) : "", fromAbove(g)) : entry("", kindName(g), g.role === "custom" ? summary(g.actions) : ROLEWORD[g.role] || esc(g.role), ""))).join(""))
      : hint("Nothing granted here.");
  const kindName = (g) => `<span class="inline-flex items-center gap-2">${KIND_ICON[g.kind] || ""}${g.name === undefined ? shareName(g) : grantName(g)}</span>`;
  const fromAbove = (g) => `<span class="badge-split"><span>from above</span><span>${ROLEWORD[g.role] || esc(g.role)}</span></span>${g.role === "custom" ? ` <span class="text-muted-foreground text-xs">${summary(g.actions)}</span>` : ""}`;

  // --- The rights dialog

  const dlg = { mode: "rights", id: "", title: "", rights: null, links: null, shareables: null, made: "", actions: {}, history: false };
  // Whoever opens something up to more readers is asked whether its old versions go along (T-40): by default they stay
  // with the owner and the managers. The answer goes with every change of this dialog that may add readers.
  const historyToggle = () =>
    `<label class="label"><input class="input" type="checkbox" data-history${dlg.history ? " checked" : ""}> Give the old versions along to whoever reads it newly</label>`;
  /* Unticked, no choice is sent: the entry or link keeps none, and later readers through it get what the tenant sets (T-67). */
  const withHist = (body) => (dlg.history ? { ...body, history: true } : body);
  // laterSelect is the choice kept on an entry of the tenant or on a link for whoever begins to read through it later,
  // with nobody asked then (T-67, T-91): as the tenant sets it (named, so one sees what that is), the old versions, or
  // none. Yes only where the viewer sees all of the history (r.history); a no any manager keeps.
  function laterSelect(attrs, kept, label) {
    const r = dlg.rights;
    const now = kept === true ? "yes" : kept === false ? "no" : "tenant";
    const opts = [
      ["tenant", `Old versions as the tenant sets it (${r.laterReaders ? "yes" : "no"})`],
      ["yes", "Old versions for later readers", !r.history && now !== "yes"],
      ["no", "No old versions for later readers"],
    ];
    return `<select class="select" data-size="sm" ${attrs} aria-label="${esc(label)}">${opts.map(([v, w, off]) => `<option value="${v}"${now === v ? " selected" : ""}${off ? " disabled" : ""}>${esc(w)}</option>`).join("")}</select>`;
  }
  const LATER = { tenant: null, yes: true, no: false };
  // nw is the dialog that makes a collection at the top: its name, and with whom it is shared from the start. It is its
  // maker's alone unless they add someone here (ADR-29, 2026-11-19).
  const nw = { title: "", url: "", onMade: null, shares: [], busy: false, done: null };

  function dialogEl() {
    let d = document.getElementById("udrights");
    if (!d) {
      d = document.createElement("dialog");
      d.id = "udrights";
      d.className = "dialog";
      d.setAttribute("aria-labelledby", "udrights-title");
      document.body.appendChild(d);
    }
    return d;
  }

  async function open(objectId, title) {
    // The workspace keeps names escaped once; the dialog escapes what it shows itself.
    const plain = document.createElement("textarea");
    plain.innerHTML = title;
    dlg.mode = "rights";
    dlg.id = objectId;
    dlg.title = plain.value;
    dlg.rights = dlg.links = dlg.shareables = null;
    dlg.made = "";
    dlg.actions = {};
    dlg.history = false;
    st.error = "";
    const d = dialogEl();
    drawDialog();
    if (!d.open) d.showModal();
    await refreshDialog();
  }

  async function refreshDialog() {
    if (dlg.mode === "new") {
      drawDialog();
      return;
    }
    try {
      if (st.people === null) st.people = await api("GET", "/api/people");
      dlg.rights = await api("GET", `/api/objects/${encodeURIComponent(dlg.id)}/rights`);
      if (dlg.rights.manage && !dlg.rights.private) {
        dlg.links = await api("GET", `/api/links?object=${encodeURIComponent(dlg.id)}`);
        dlg.shareables = await api("GET", `/api/objects/${encodeURIComponent(dlg.id)}/shareables`);
      }
    } catch (e) {
      st.error = e.message;
    }
    drawDialog();
  }

  function drawDialog() {
    if (dlg.mode === "new") {
      drawNew();
      return;
    }
    const d = dialogEl();
    const r = dlg.rights;
    let body = '<p class="text-sm text-muted-foreground">Loading…</p>';
    if (r && r.private) body = `<p class="text-sm text-muted-foreground">Private: only ${esc(r.ownerName)} sees it. Nothing private is shared, also not with administrators.</p>`;
    else if (r) {
      const may = r.manage;
      const owner = fact("", "Owner", `<span data-owner>${esc(r.ownerName)}</span>`, r.role === "owner" || me.admin ? `<form class="flex items-center gap-2" data-rform="owner">${personSelect("to", r.owner)}<button class="btn" data-variant="outline" data-size="sm" type="submit">Transfer</button></form>` : "");
      // A file in a library shared over Samba keeps the rights of its folder on the share (ADR-29, ADR-30): it cannot
      // break the inheritance, and what is granted on it holds in the web only.
      const sm = r.samba || null;
      const perFolder = sm && sm.shared && sm.file;
      const mayBreak = may && !(perFolder && r.inherit);
      const inherit = fact("", r.inherit ? "Takes the roles from above" : "Takes no roles from above", "", mayBreak ? small(`data-ract="inherit" data-on="${r.inherit ? "0" : "1"}"`, r.inherit ? "Break the inheritance" : "Take from above again", true) : "");
      const samba = sm
        ? `${perFolder ? '<p class="text-sm text-muted-foreground" data-samba-per-folder>Samba knows rights per folder only: roles granted on this file hold in the web only, and the share shows it as its folder does.</p>' : ""}${sm.path ? `<p class="text-sm" data-samba-path>On the share: <code>${esc(sm.path)}</code></p>` : ""}`
        : "";
      const sambaRoot = sm && sm.root !== undefined && sm.root !== null ? fact("data-samba-root", sm.root ? "Shared over Samba" : "Not shared over Samba", "", may ? small(`data-ract="samba" data-on="${sm.root ? "0" : "1"}"`, sm.root ? "Stop sharing over Samba" : "Share over Samba", true) : "") : "";
      // Each holder shows its preset; Actions opens its seven actions, each inherit, allow or deny (ADR-36).
      const holders = r.own.filter((g) => g.kind !== "agents");
      const own = holders.length
        ? `<div class="table-container"><table class="table" data-grants><tbody>${holders
            .map((g) => {
              const key = `${g.kind}:${g.who}`;
              const open = !!dlg.actions[key];
              const row = `<tr data-grant="${esc(key)}"><td>${kindName(g)}${g.role === "custom" ? `<p class="text-muted-foreground text-xs" data-summary>${summary(g.actions)}</p>` : ""}${g.kind === "group" && g.subgroups === false ? '<p class="text-muted-foreground text-xs">without subgroups</p>' : ""}${may && g.kind === "tenant" && g.actions.read === "allow" ? `<div data-later-tenant>${laterSelect("data-tenant-history", g.history, "Old versions for whoever reads it later through everyone")}</div>` : ""}</td><td class="w-40">${may ? `<form data-rform="role" data-kind="${esc(g.kind)}" data-who="${esc(g.who)}">${roleSelect("role", g.role)}</form>` : ROLEWORD[g.role] || esc(g.role)}</td><td class="w-28 text-end">${may ? small(`data-ract="actions" data-key="${esc(key)}" aria-expanded="${open}"`, "Actions", true) : ""}${may ? takeBack(`data-ract="ungrant" data-kind="${esc(g.kind)}" data-who="${esc(g.who)}"`, grantName(g)) : ""}</td></tr>`;
              return row + (open && may ? `<tr data-actions-of="${esc(key)}"><td colspan="3">${actionsForm(g)}</td></tr>` : "");
            })
            .join("")}</tbody></table></div>`
        : '<p class="text-sm text-muted-foreground">Nothing granted here.</p>';
      // Agents (ADR-36): every sign-in that is not a session. No agents is a deny on read for them here; a deny above
      // holds as a ceiling whatever breaks the inheritance.
      const agentsHere = r.own.find((g) => g.kind === "agents");
      const noAgents = !!(agentsHere && agentsHere.actions.read === "deny");
      const agentsAbove = (r.agents || []).filter((g) => g.actions.read === "deny");
      const agentsSub = agentsAbove.length ? "No agents from above" : agentsHere ? `Denied here: ${summary(agentsHere.actions)}` : "As their persons may, but never manage, share, delete for good or read passwords";
      // Who writes here (T-187): No agents (the deny on read above) and the mode of the place, one choice where it can
      // be set; elsewhere the switch of No agents and the mode that holds.
      const wr = r.writing || null;
      const held = wr ? W.mode[wr.mode] || wr.mode : W.mode.together;
      const heldFrom = wr && !wr.here && wr.fromTitle ? ` ${W.from(wr.fromTitle)}` : "";
      const writeSub = `${noAgents || agentsAbove.length ? W.mode.none : held}${noAgents || agentsAbove.length ? "" : heldFrom}. ${agentsSub}${wr && wr.mode === "agents" && [...(r.agents || []), agentsHere || { actions: {} }].some((g) => g.actions.write === "deny" || g.actions.read === "deny") ? ` ${W.nobody}` : ""}`;
      const current = noAgents ? "none" : wr ? wr.here : "";
      const agents =
        wr && wr.maySet
          ? fact("data-agents", W.title, writeSub, `<select class="select" data-size="sm" data-writing aria-label="${esc(W.title)}">${["", "none", "people", "together", "agents"].map((v) => `<option value="${v}"${current === v ? " selected" : ""}>${esc(v === "" ? W.above : W.mode[v])}</option>`).join("")}</select>`)
          : fact("data-agents", noAgents ? "No agents here" : W.title, writeSub, may ? small(`data-ract="noagents" data-on="${noAgents ? "0" : "1"}"`, noAgents ? "Let agents in" : "No agents here", true) : "");
      // The mark of agents' writes after reading narrower content, for a space (T-38).
      const m = r.agentMark;
      const MARKWORD = { on: "On", off: "Off", default: `Default (${m && m.default ? "on" : "off"})` };
      const agentMark = m
        ? fact("data-agent-mark", "Mark agents' writes", `${m.on ? "✅" : "❌"} A write of an agent after reading what fewer may read is marked for a person to check`,
            may ? `<select class="select" data-size="sm" data-agentmark aria-label="Mark agents' writes">${["default", "on", "off"].map((v) => `<option value="${v}"${m.set === v ? " selected" : ""}>${esc(MARKWORD[v])}</option>`).join("")}</select>` : "")
        : "";
      const add = may ? `<form class="flex flex-wrap items-center gap-2" data-rform="grant">${whoSelect("who", true)}${roleSelect("role", "read")}<button class="btn" data-size="sm" type="submit">Grant</button></form>` : "";
      const inherited = r.inherited.length
        ? `<div class="grid gap-2"><h3 class="text-sm font-medium">From above</h3><ul class="grid gap-2 text-sm" data-inherited>${r.inherited.map((g) => `<li class="flex flex-wrap items-center justify-between gap-2">${kindName(g)}${fromAbove(g)}</li>`).join("")}</ul></div>`
        : "";
      // The note after breaking stays out of the entry: an entry cuts its line short.
      const broken = r.inherit ? "" : '<p class="text-muted-foreground text-sm">Breaking copied what held from above, the nearest entry of each, allow or deny; take back here what shall not hold, and check the access check.</p>';
      body = `<div class="item-group" role="list">${owner}${inherit}${agents}${agentMark}${sambaRoot}</div>${broken}${samba}<div class="grid gap-2"><h3 class="text-sm font-medium">Rights here</h3>${may && r.history ? historyToggle() : ""}${own}${add}</div>${inherited}${may ? linksPart() : ""}`;
    }
    // The section scrolls within the height C22 gives a dialog (the viewport less a margin), not one of its own.
    d.innerHTML = `<div><header><h2 id="udrights-title">Rights: ${esc(dlg.title)}</h2><p>Presets for people, groups and everyone, single actions on request, inherited by what lies below. The nearest entry wins, and on one level deny beats allow.</p></header><section class="scrollbar -mx-4 grid min-h-0 gap-4 overflow-y-auto px-4">${problem()}${body}</section><footer><button class="btn" data-variant="outline" data-ract="close">Close</button></footer></div>`;
  }

  // --- A new collection, and with whom it is shared from the start

  // create opens the dialog that makes a collection at the top through url (POST {title}). With whom it is shared is
  // granted afterwards through the same API as the rights dialog; whatever is not granted stays its maker's alone.
  // onMade gets what the server answered for the collection.
  async function create(opts) {
    dlg.mode = "new";
    nw.title = opts.title || "";
    nw.url = opts.url;
    nw.onMade = opts.onMade || null;
    nw.shares = [];
    nw.busy = false;
    nw.done = null;
    st.error = "";
    const d = dialogEl();
    // A new dialog starts drawn from scratch, at the first step, not from the form of the last one.
    d.replaceChildren();
    drawNew();
    if (!d.open) d.showModal();
    const field = d.querySelector("[data-new-title]");
    if (field) {
      field.focus();
      field.select();
    }
    if (st.people === null) {
      try {
        st.people = await api("GET", "/api/people");
      } catch (e) {
        st.error = e.message;
      }
      drawNew();
    }
  }

  // keepFocus draws the dialog again while the name keeps its focus, its selection and what was typed: the people come
  // later than the dialog opens, and redrawing it took the focus away while someone typed (CI of #92, 2026-11-19).
  function keepFocus(draw) {
    const was = document.activeElement;
    const focused = was && was.matches && was.matches("[data-new-title]") ? [was.selectionStart, was.selectionEnd] : null;
    draw();
    if (!focused) return;
    const field = document.querySelector("#udrights [data-new-title]");
    if (field) {
      field.focus();
      field.setSelectionRange(focused[0], focused[1]);
    }
  }

  // shareName is the name of whom a share goes to; grantName and kindName take it as the name of a grant.
  const shareName = (x) => {
    const p = st.people || { people: [], groups: [] };
    if (x.kind === "tenant") return "Everyone";
    if (x.kind === "group") return `Group ${esc((p.groups.find((g) => g.id === x.who) || { name: x.who }).name)}`;
    return esc((p.people.find((q) => q.id === x.who) || { name: x.who }).name);
  };

  function drawNew() {
    keepFocus(paintNew);
  }

  // The dialog is C22's form in steps (form[data-steps], steps-dialog block): first the name, then with whom it is shared.
  // c22.js shows one step at a time; once the form is there, only what changes is drawn again (the list, the choice of
  // whom, whether it is busy, a problem), since drawing the form anew would put the steps back to the first. Enter in the
  // name still makes the collection at once, its maker's alone (keydown below): the quick way of ADR-29.
  function paintNew() {
    const d = dialogEl();
    const form = d.querySelector("form#udnew");
    if (form && !nw.done) {
      form.querySelector("[data-new-list]").innerHTML = shareList();
      form.querySelector("[data-new-who]").innerHTML = shareChoice();
      form.querySelectorAll("[data-step] :is(input, select, button), [data-step-done]").forEach((el) => {
        el.disabled = nw.busy;
      });
      const said = form.querySelector("[data-new-problem]");
      said.innerHTML = problem();
      said.hidden = !st.error;
      return;
    }
    const body = nw.done
      ? `<header><h2 id="udrights-title">New collection</h2></header><section><p class="text-sm" data-new-done>${esc(nw.done)}</p></section><footer><button class="btn" data-variant="outline" data-ract="close" type="button">Close</button></footer>`
      : `<form id="udnew" data-rform="new" data-steps><header><h2 id="udrights-title">New collection</h2><p>It is yours alone, not private: share it with everyone, groups or people now or later. Each holds the role given and passes it to what lies inside.</p><ol class="steps" aria-label="Steps"><li aria-current="step">Name</li><li>Share with</li></ol></header>
        <section class="scrollbar -mx-4 grid min-h-0 gap-4 overflow-y-auto px-4"><div data-new-problem${st.error ? "" : " hidden"}>${problem()}</div>
        <fieldset class="grid gap-2" data-step><legend class="sr-only">Name</legend><div class="field"><label class="label" for="udnew-title">Name</label><input class="input" id="udnew-title" name="title" data-new-title required maxlength="200" autocomplete="off" value="${esc(nw.title)}"${nw.busy ? " disabled" : ""}></div></fieldset>
        <fieldset class="grid gap-3" data-step data-share-step><legend class="text-sm font-medium">Share with</legend><div data-new-list>${shareList()}</div><div class="flex flex-wrap items-center gap-2" data-new-who>${shareChoice()}</div></fieldset></section>
        <footer><button class="btn" data-variant="outline" data-ract="close" type="button">Cancel</button><button class="btn" data-variant="outline" type="button" data-step-back hidden>Back</button><button class="btn" type="button" data-step-next hidden>Next</button><button class="btn" type="submit" data-step-done${nw.busy ? " disabled" : ""}>Make</button></footer></form>`;
    d.innerHTML = nw.done ? `<div>${body}</div>` : body;
    if (window.C22 && window.C22.init) window.C22.init(d);
  }

  const shareChoice = () => `${whoSelect("who", true)}${roleSelect("role", "read", nw.busy)}${small('data-ract="newshare"' + (nw.busy ? " disabled" : ""), "Add", true)}`;

  function shareList() {
    return nw.shares.length
      ? `<div class="table-container"><table class="table" data-new-shares><tbody>${nw.shares
          .map(
            (x, i) =>
              `<tr data-new-share="${esc(x.kind)}:${esc(x.who)}"><td>${kindName(x)}</td><td class="w-40">${roleSelect("nrole" + i, x.role, nw.busy).replace("data-rsel=", `data-nshare="${i}" data-rsel=`)}</td><td class="w-10 text-end">${takeBack(`data-ract="newunshare" data-i="${i}"${nw.busy ? " disabled" : ""}`, shareName(x))}</td></tr>`,
          )
          .join("")}</tbody></table></div>`
      : '<p class="text-sm text-muted-foreground" data-only-me>Only you. Nobody else sees it until you share it, here or later in its rights.</p>';
  }

  // make sends the new collection, then grants each share; a share that fails leaves the collection less shared, never
  // more, and says so.
  async function make() {
    nw.busy = true;
    st.error = "";
    drawNew();
    let made;
    try {
      made = await api("POST", nw.url, { title: nw.title.trim() });
    } catch (e) {
      st.error = e.message;
      nw.busy = false;
      drawNew();
      return;
    }
    const failed = [];
    for (const x of nw.shares) {
      try {
        await api("PUT", `/api/objects/${encodeURIComponent(made.id)}/grants`, { kind: x.kind, who: x.who, role: x.role });
      } catch (e) {
        failed.push(`${shareName(x)}: ${e.message}`);
      }
    }
    nw.busy = false;
    st.log = null;
    if (nw.onMade) nw.onMade(made);
    if (failed.length) {
      nw.done = `Made, but not shared with ${failed.join(", ")}. Its rights share it.`;
      drawNew();
      return;
    }
    dialogEl().close();
    redraw();
  }

  function linksPart() {
    if (dlg.links === null) return "";
    const made = dlg.made
      ? `<div class="input-group" data-made-link><input class="input" readonly value="${esc(dlg.made)}" aria-label="The address of the new link"><button class="btn" data-variant="outline" data-ract="copy" type="button">Copy</button></div><p class="text-sm text-muted-foreground">Shown this once: only its hash is kept.</p>`
      : "";
    const release = dlg.shareables && dlg.shareables.length
      ? `<fieldset class="grid gap-2"><legend class="text-sm">Embedded here, shared only if released</legend>${dlg.shareables.map((s) => `<label class="label"><input class="input" type="checkbox" name="release" value="${esc(s.id)}"> ${esc(s.title)}</label>`).join("")}</fieldset>`
      : "";
    return `<div class="grid gap-2"><h3 class="text-sm font-medium">Share links</h3>${linkRows(dlg.links, false, true)}${made}
      <form class="grid gap-2" data-rform="link"><div class="grid grid-cols-2 gap-2"><select class="select" name="mode" aria-label="Mode">${MODES.map((m) => `<option value="${m[0]}">${m[1]}</option>`).join("")}</select>
      <input class="input" type="date" name="expires" aria-label="Ends on"></div><input class="input" type="password" name="password" autocomplete="new-password" placeholder="Password (optional)" aria-label="Password of the link">${release}<div><button class="btn" data-size="sm" type="submit">Make a link</button></div></form></div>`;
  }

  // --- What a person does

  async function act(fn, ...keys) {
    st.error = "";
    try {
      await fn();
    } catch (e) {
      st.error = e.message;
    }
    st.log = null;
    if (keys.length) reload(...keys);
    else redraw();
    if (dialogEl().open) await refreshDialog();
  }

  const objectPath = (suffix) => `/api/objects/${encodeURIComponent(dlg.id)}${suffix}`;
  const idOf = (address) => {
    const m = String(address).trim().match(/([0-9a-hjkmnp-tv-z]{10})/);
    return m ? m[1] : "";
  };

  document.addEventListener("click", (e) => {
    const b = e.target.closest("[data-ract]");
    if (!b) return;
    const a = b.dataset;
    switch (a.ract) {
      case "close":
        dialogEl().close();
        redraw();
        return;
      case "copy": {
        const input = b.parentElement.querySelector("input");
        (navigator.clipboard ? navigator.clipboard.writeText(input.value) : Promise.reject()).catch(() => input.select());
        return;
      }
      case "members":
        if (st.members[a.g]) {
          delete st.members[a.g];
          redraw();
          return;
        }
        api("GET", `/api/groups/${encodeURIComponent(a.g)}`).then(
          (m) => {
            st.members[a.g] = m;
            redraw();
          },
          (err) => {
            st.error = err.message;
            redraw();
          },
        );
        return;
      case "unmember":
        act(() => api("PUT", `/api/groups/${encodeURIComponent(a.g)}/members/${encodeURIComponent(a.id)}`, { member: false }), "groups").then(() => b.dataset.g && refreshMembers(a.g));
        return;
      case "archivegroup":
        if (!window.confirm(`Archive the group ${a.name}? What is allowed to it holds for nobody until it is restored; what is denied to it still holds.`)) return;
        act(() => api("DELETE", `/api/groups/${encodeURIComponent(a.g)}`), "groups", "people");
        return;
      case "restoregroup":
        act(() => api("POST", `/api/groups/${encodeURIComponent(a.g)}/restore`), "groups", "people");
        return;
      case "admin":
        act(() => api("PUT", `/api/users/${encodeURIComponent(a.id)}/admin`, { admin: a.on === "1" }), "users");
        return;
      case "account":
        if (st.acct[a.id]) {
          delete st.acct[a.id];
          redraw();
          return;
        }
        loadAccount(a.id);
        return;
      case "lock": {
        const on = a.on === "1";
        if (on && !window.confirm(`Lock the account of ${a.name}? They come into UnderDoc no more, by no way, until it is unlocked; nothing of theirs is lost.`)) return;
        act(async () => {
          await api("PUT", `/api/accounts/${encodeURIComponent(a.id)}/lock`, { locked: on });
          await loadAccount(a.id);
        }, "users");
        return;
      }
      case "removeacct":
        // A group admin locks nobody: they take the person out of the groups they administer (B-7).
        if (!window.confirm(`Take ${a.name} out of every group you administer? Their account stays as it is.`)) return;
        act(async () => {
          await api("PUT", `/api/accounts/${encodeURIComponent(a.id)}/lock`, { locked: true });
          delete st.acct[a.id];
          for (const g of Object.keys(st.members)) await refreshMembers(g);
        }, "groups");
        return;
      case "signinlink":
        act(async () => {
          const l = await api("POST", `/api/accounts/${encodeURIComponent(a.id)}/signin-link`);
          st.signin = { for: a.id, link: l.link, expires: l.expires };
        });
        return;
      case "reset":
        if (!window.confirm(`Reset the access of ${a.name}? Their password, factors and keys go, and a new sign-in link is the way back in. You confirm it in the gate.`)) return;
        act(async () => {
          const r = await api("POST", `/api/accounts/${encodeURIComponent(a.id)}/reset`);
          st.reset = { account: a.id, approval: r.approval, approveUrl: r.approveUrl, matchCode: r.matchCode, state: "pending" };
          waitReset(a.id, r.approval);
        });
        return;
      case "heldby":
        st.heldFor = a.id;
        act(async () => {
          st.held = await api("GET", `/api/rights/held?account=${encodeURIComponent(a.id)}`);
        });
        return;
      case "reloadlog":
        reload("log");
        return;
      case "newshare": {
        const f = b.closest("[data-share-step]");
        const picked = f.querySelector("input[name=who]").value;
        if (!picked) return;
        const [kind, who] = picked.split(/:(.*)/s);
        const role = f.querySelector("select[name=role]").value;
        const at = nw.shares.findIndex((x) => x.kind === kind && x.who === who);
        if (at >= 0) nw.shares[at].role = role;
        else nw.shares.push({ kind, who, role });
        drawNew();
        return;
      }
      case "newunshare":
        nw.shares.splice(Number(a.i), 1);
        drawNew();
        return;

      case "revoke":
        if (!window.confirm("Revoke this link? It leads nowhere from then on.")) return;
        act(() => api("DELETE", `/api/links/${encodeURIComponent(a.id)}`), "links");
        return;
      case "inherit":
        act(() => api("PUT", objectPath("/inherit"), withHist({ inherit: a.on === "1" })));
        return;
      case "samba":
        act(() => api("PUT", `/api/files/roots/${encodeURIComponent(dlg.id)}/samba`, { on: a.on === "1" }));
        return;
      case "ungrant":
        act(() => api("PUT", objectPath("/grants"), { kind: a.kind, who: a.who, role: "" }));
        return;
      case "actions":
        if (dlg.actions[a.key]) delete dlg.actions[a.key];
        else dlg.actions[a.key] = true;
        drawDialog();
        return;
      case "noagents": {
        const here = (dlg.rights.own.find((g) => g.kind === "agents") || { actions: {} }).actions;
        const next = { ...here };
        if (a.on === "1") next.read = "deny";
        else delete next.read;
        act(() => api("PUT", objectPath("/grants"), { kind: "agents", who: "", actions: next }));
        return;
      }
      case "ungroup":
        act(() => api("PUT", `/api/groups/${encodeURIComponent(a.g)}/groups/${encodeURIComponent(a.id)}`, { member: false }), "groups").then(() => refreshMembers(a.g));
        return;
      case "unadmin":
        act(() => api("PUT", `/api/groups/${encodeURIComponent(a.g)}/admins/${encodeURIComponent(a.id)}`, { admin: false }), "groups").then(() => refreshMembers(a.g));
        return;
    }
  });

  async function refreshMembers(groupID) {
    try {
      st.members[groupID] = await api("GET", `/api/groups/${encodeURIComponent(groupID)}`);
    } catch (e) {
      st.error = e.message;
    }
    redraw();
  }

  // Enter in the name makes the new collection, Escape closes the dialog without making anything.
  document.addEventListener("keydown", (e) => {
    const d = document.getElementById("udrights");
    if (!d || !d.open || dlg.mode !== "new" || nw.done) return;
    if (e.key === "Enter" && e.target.matches && e.target.matches("[data-new-title]")) {
      // Made at once, past the step Share with (c22.js would go on to it): the quick way, its maker's alone.
      e.preventDefault();
      nw.title = e.target.value;
      if (!nw.title.trim()) e.target.reportValidity();
      else if (!nw.busy) make();
    } else if (e.key === "Escape") {
      e.preventDefault();
      d.close();
      redraw();
    }
  });

  document.addEventListener("input", (e) => {
    if (e.target.matches && e.target.matches("[data-new-title]")) nw.title = e.target.value;
  });

  document.addEventListener("change", (e) => {
    const share = e.target.closest("[data-nshare]");
    if (share) {
      nw.shares[Number(share.dataset.nshare)].role = share.value;
      return;
    }
    const hist = e.target.closest("input[data-history]");
    if (hist) {
      dlg.history = hist.checked;
      return;
    }
    // The case of reads names what is confirmed for it (T-136), and the confirmation goes with the case.
    const logCase = e.target.closest("select[data-log-case]");
    if (logCase) {
      st.logCase = logCase.value;
      const c = (st.keep?.cases || []).find((x) => x.key === st.logCase);
      const form = logCase.form;
      form.querySelector("[data-confirm-text]").textContent = c ? caseWords(c).confirm : K.chooseFirst;
      form.elements.confirm.checked = false;
      form.elements.confirm.disabled = !c;
      return;
    }
    // A choice for later readers changes only what is kept for them (T-91): whoever reads already keeps what they got.
    const tenantLater = e.target.closest("select[data-tenant-history]");
    if (tenantLater) {
      const g = dlg.rights.own.find((x) => x.kind === "tenant");
      act(() => api("PUT", objectPath("/grants"), { kind: "tenant", who: "", actions: g.actions, history: LATER[tenantLater.value] }));
      return;
    }
    const linkLater = e.target.closest("select[data-link-history]");
    if (linkLater) {
      act(() => api("PUT", `/api/links/${encodeURIComponent(linkLater.dataset.id)}/history`, { history: LATER[linkLater.value] }));
      return;
    }
    const mark = e.target.closest("select[data-agentmark]");
    if (mark) {
      act(() => api("PUT", objectPath("/agent-mark"), { mark: mark.value }));
      return;
    }
    const writing = e.target.closest("select[data-writing]");
    if (writing) {
      // What is shown of the places below changes too: their heads and whether a page may be edited load again.
      act(() => api("PUT", objectPath("/writing"), { mode: writing.value })).then(() => {
        if (window.UDKinds && window.UDKinds.forget) window.UDKinds.forget();
        if (window.UDReloadDocs) window.UDReloadDocs();
      });
      return;
    }
    const sel = e.target.closest("[data-rform=role] select");
    if (!sel) return;
    const f = sel.form;
    act(() => api("PUT", objectPath("/grants"), withHist({ kind: f.dataset.kind, who: f.dataset.who, role: sel.value })));
  });

  // sent empties the fields of a form that was taken, on the page as it stands now: a redraw keeps what stands in a field
  // (data-keep, T-180).
  const sent = (f) => {
    const like = [...document.querySelectorAll(`form[data-rform="${f.dataset.rform}"]`)].find(
      (x) => x.dataset.g === f.dataset.g && x.dataset.parent === f.dataset.parent,
    );
    if (like) like.reset();
  };

  document.addEventListener("submit", (e) => {
    const f = e.target.closest("form[data-rform]");
    if (!f) return;
    // c22.js's steps took this submit to go on to the next step (form[data-steps]): nothing is sent yet.
    const stepped = e.defaultPrevented;
    e.preventDefault();
    const v = (n) => (f.elements[n] ? f.elements[n].value : "");
    switch (f.dataset.rform) {
      case "keep":
        act(
          () =>
            api("PUT", "/api/log/settings", {
              versions: Number(v("versions")),
              audit: Number(v("audit")),
              access: Number(v("access")),
              ai: Number(v("ai")),
              feeds: Number(v("feeds")),
              accessOn: f.elements.accessOn.checked,
              confirm: !!f.elements.confirm?.checked,
              case: v("case"),
            }),
          "keep",
        );
        return;
      case "new":
        if (stepped) return;
        nw.title = v("title");
        if (!nw.busy && nw.title.trim()) make();
        return;
      case "transfer":
        if (!v("to")) return;
        if (!window.confirm("Give this to someone else? Whoever had it keeps the role edit. You see nothing of it unless you hold a role.")) return;
        act(async () => {
          await api("PUT", `/api/objects/${encodeURIComponent(f.dataset.id)}/owner`, { to: v("to") });
          st.held = await api("GET", `/api/rights/held?account=${encodeURIComponent(st.heldFor)}`);
        });
        return;
      case "group":
        act(() => api("POST", "/api/groups", { name: v("name"), description: v("description"), parent: f.dataset.parent || "" }).then(() => sent(f)), "groups", "people").then(() => f.dataset.parent && refreshMembers(f.dataset.parent));
        return;
      case "subgroup":
        if (!v("group")) return;
        act(() => api("PUT", `/api/groups/${encodeURIComponent(f.dataset.g)}/groups/${encodeURIComponent(v("group"))}`, { member: true, history: f.elements.history.checked }), "groups").then(() => refreshMembers(f.dataset.g));
        return;
      case "groupadmin":
        act(() => api("PUT", `/api/groups/${encodeURIComponent(f.dataset.g)}/admins/${encodeURIComponent(v("account"))}`, { admin: true }), "groups").then(() => refreshMembers(f.dataset.g));
        return;
      case "agents": {
        const actions = [...f.querySelectorAll("input[name=act]:checked")].map((x) => x.value);
        act(() => api("PUT", "/api/me/agents", { actions }), "agents");
        return;
      }
      case "readhours":
        act(() => api("PUT", "/api/me/agent-reads", { hours: Number(v("hours")) }), "agents");
        return;
      case "actions": {
        const actions = {};
        f.querySelectorAll("select[data-action]").forEach((x) => {
          if (x.value) actions[x.dataset.action] = x.value;
        });
        const subgroups = f.elements.subgroups ? f.elements.subgroups.checked : true;
        act(() => api("PUT", objectPath("/grants"), withHist({ kind: f.dataset.kind, who: f.dataset.who, actions, subgroups })));
        return;
      }
      case "invite":
        act(async () => {
          const r = await api("POST", `/api/groups/${encodeURIComponent(f.dataset.g)}/invite`, { login: v("login"), name: v("name"), email: v("email") });
          st.signin = { for: "group:" + f.dataset.g, link: r.link, expires: r.expires, warning: r.warning || "" };
          sent(f);
        }, "people").then(() => refreshMembers(f.dataset.g));
        return;
      case "member":
        act(() => api("PUT", `/api/groups/${encodeURIComponent(f.dataset.g)}/members/${encodeURIComponent(v("account"))}`, { member: true, history: f.elements.history.checked }), "groups").then(() => refreshMembers(f.dataset.g));
        return;
      case "held":
        st.heldFor = v("account");
        act(async () => {
          st.held = await api("GET", `/api/rights/held?account=${encodeURIComponent(v("account"))}`);
        });
        return;
      case "who": {
        const objectId = idOf(v("object"));
        act(async () => {
          st.who = await api("GET", `/api/objects/${encodeURIComponent(objectId)}/rights`);
          st.check = await api("GET", `/api/rights/check?object=${encodeURIComponent(objectId)}&account=${encodeURIComponent(v("account") || me.id)}${f.elements.agent && f.elements.agent.checked ? "&agent=1" : ""}`);
        });
        return;
      }
      case "owner":
        if (!window.confirm("Give this to someone else? You keep the role edit.")) return;
        act(() => api("PUT", objectPath("/owner"), { to: v("to") }));
        return;
      case "grant": {
        if (!v("who")) return;
        const [kind, who] = v("who").split(/:(.*)/s);
        act(() => api("PUT", objectPath("/grants"), withHist({ kind, who, role: v("role") })));
        return;
      }
      case "link": {
        const released = [...f.querySelectorAll("input[name=release]:checked")].map((x) => x.value);
        act(async () => {
          const made = await api("POST", objectPath("/links"), withHist({ mode: v("mode"), expires: v("expires"), password: v("password"), released }));
          dlg.made = made.url;
        });
        return;
      }
    }
  });

  return {
    SECTIONS,
    nav3,
    open,
    create,
    setup(render, user) {
      redraw = render;
      me = user || me;
    },
  };
})();
