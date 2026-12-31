/* SPDX-License-Identifier: MIT */
/* Sources of outside systems in the browser (module Sources, T-61, docs/connectors.md). Three places, each a placeholder
   the workspace (demo.js, search.js) draws and this script fills with its own DOM, as sheets.js does:

   - <section data-sources-admin>: administrators set up sources, change and remove them, and give or remove the
     credential for everyone (the profile, Administration › Sources);
   - <section data-sources-mine>: the sources a person may use, and their own credential where a source takes one per
     person (the profile, Account);
   - <section data-source-hits="<query>">: the hits of the sources for a search, each opening its record in place.

   A credential goes in through a password field and never comes back: the server answers only whether one is set.
   Every text from the server goes in through textContent, never as HTML. Nothing shows while the module is off, and
   the routes are not there then either. All words stand in TEXT, for the translation (T-32). */
(function () {
  'use strict';

  const TEXT = UDI18n.table('sources', {
    title: 'Sources',
    loading: 'Loading the sources…',
    failed: 'The sources could not be loaded.',
    noVault: 'Sources need the secret key of this instance (UNDERDOC_SECRET_KEY), which seals their credentials.',
    adminHint: 'Outside systems searched and read in one way, also by agents. Each shows only what the person may see there. A credential goes in and never comes out.',
    none: 'No source is set up yet.',
    add: 'Set up a source',
    edit: 'Change',
    remove: 'Remove',
    removeAsk: name => `Remove the source ${name} with every credential of it? Data pages and agents lose it at once.`,
    save: 'Save',
    cancel: 'Cancel',
    saved: 'Saved.',
    removed: 'Removed.',
    name: 'Name',
    nameHint: 'The scheme of its addresses, such as crm for crm:4711: 2 to 31 lower case letters, digits and -.',
    kind: 'Kind',
    titleField: 'Title',
    timeout: 'Timeout in seconds',
    credential: 'Credential',
    credentials: { none: 'None', shared: 'One for everyone', person: 'One per person' },
    who: 'Who may use it',
    everyone: 'Everyone of the workspace',
    people: 'People',
    groups: 'Groups',
    moreGroups: 'Further groups of the gate, by name, apart by commas',
    noAgents: 'Keep agents out',
    required: 'required',
    shared: 'Credential for everyone',
    sharedSet: 'Set',
    sharedMissing: 'Not set',
    secretField: 'New credential',
    secretHint: 'One line. It is sealed and never shown again.',
    secretSave: 'Keep the credential',
    secretRemove: 'Remove the credential',
    mineTitle: 'Your access to sources',
    mineNone: 'No source is set up for you.',
    ready: 'Ready',
    waiting: 'Waiting for your credential',
    yours: 'Your credential',
    searchLabel: 'Outside systems',
    searching: 'Searching the sources…',
    noHits: 'Nothing found in the sources.',
    problem: p => `Not answered: ${p}`,
    open: 'Open',
    close: 'Close',
    reading: 'Reading…',
  });

  /* The module is on for this person: the workspace knows its modules once it has started. */
  const on = () => typeof S !== 'undefined' && S.real && (S.modules || []).some(m => m.id === 'sources' && m.on && !m.hidden);

  const el = (tag, cls, text) => {
    const n = document.createElement(tag);
    if (cls) n.className = cls;
    if (text !== undefined) n.textContent = text;
    return n;
  };
  const button = (text, data, variant) => {
    const b = el('button', 'btn', text);
    b.type = 'button';
    b.dataset.size = 'sm';
    if (variant) b.dataset.variant = variant;
    Object.assign(b.dataset, data);
    return b;
  };
  const badge = (text, variant) => { const b = el('span', 'badge', text); b.dataset.variant = variant; return b; };
  const quiet = text => el('p', 'text-muted-foreground text-sm', text);
  const say = text => { if (window.UDToast) window.UDToast(text); };
  const enc = encodeURIComponent;

  async function api(method, url, body) {
    const init = { method, credentials: 'same-origin', headers: { Accept: 'application/json' } };
    if (body !== undefined) { init.headers['Content-Type'] = 'application/json'; init.body = JSON.stringify(body); }
    const r = await fetch(url, init);
    const a = r.status === 204 ? {} : await r.json().catch(() => ({}));
    // why() also says a sentence that follows the name of a source.
    if (!r.ok) throw Object.assign(new Error(UDI18n.why(a.error) || String(r.status)), { status: r.status });
    return a;
  }

  /* One field of a form: C22's field with its label, the control and a hint. */
  function field(label, control, hint) {
    const box = el('div', 'field');
    const l = el('label', 'label', label);
    control.id = control.id || 'udsrc-' + Math.random().toString(36).slice(2);
    l.htmlFor = control.id;
    box.append(l, control);
    if (hint) box.append(el('p', 'text-muted-foreground text-xs', hint));
    return box;
  }
  const input = (name, value, type) => { const i = el('input', 'input'); i.name = name; i.type = type || 'text'; i.value = value == null ? '' : value; i.dataset.size = 'sm'; return i; };
  function check(name, label, checked, value) {
    const l = el('label', 'flex items-center gap-2 text-sm');
    const c = el('input', 'input');
    c.type = 'checkbox';
    c.name = name;
    if (value !== undefined) c.value = value;
    c.checked = !!checked;
    l.append(c, document.createTextNode(label));
    return l;
  }

  /* ---- The state: what /api/sources answered, the people to choose from, and what is open. */
  const HITS = {};
  const ST = { data: null, failed: '', people: null, form: null, root: { admin: null, mine: null } };

  async function load() {
    ST.failed = '';
    // A credential given or taken changes what a search finds: the hits are asked anew.
    Object.keys(HITS).forEach(q => delete HITS[q]);
    try {
      ST.data = await api('GET', '/api/sources');
    } catch (e) {
      ST.data = null;
      ST.failed = e.status === 501 ? TEXT.noVault : TEXT.failed;
    }
    draw();
  }
  async function loadPeople() {
    try { ST.people = await api('GET', '/api/people'); } catch (e) { ST.people = { people: [], groups: [] }; }
    draw();
  }

  function draw() {
    // An open form keeps what the hand typed when it is drawn anew, as when the people to choose from arrive.
    const open = ST.root.admin && ST.root.admin.querySelector('form[data-src-form]');
    if (open && ST.form) ST.form.source = Object.assign({}, ST.form.source || {}, readForm(open));
    if (ST.root.admin) ST.root.admin.replaceChildren(...admin());
    if (ST.root.mine) ST.root.mine.replaceChildren(...mine());
  }

  /* ---- Administration: the list of sources, each with its setup, and the form to set one up or change it. */
  function admin() {
    const out = [el('h3', '', TEXT.title), quiet(TEXT.adminHint)];
    if (ST.failed) return [...out, quiet(ST.failed)];
    if (!ST.data) return [...out, quiet(TEXT.loading)];
    const setup = ST.data.setup || [];
    if (ST.form) return [...out, form()];
    const list = el('div', 'item-group');
    list.setAttribute('role', 'list');
    setup.forEach(s => list.append(adminItem(s)));
    out.push(setup.length ? list : quiet(TEXT.none));
    const row = el('div', 'flex flex-wrap gap-1.5');
    row.append(button(TEXT.add, { srcAct: 'add' }, 'outline'));
    out.push(row);
    return out;
  }

  function who(s) {
    const parts = [];
    if (s.everyone) parts.push(TEXT.everyone);
    const names = (ST.people && ST.people.people) || [];
    (s.persons || []).forEach(id => { const p = names.find(x => x.id === id); parts.push(p ? p.name : id); });
    (s.groups || []).forEach(g => parts.push(g));
    return parts.join(', ') || '—';
  }

  function adminItem(s) {
    const item = el('div', 'item');
    item.dataset.size = 'sm';
    item.setAttribute('role', 'listitem');
    item.dataset.sourceSetup = s.name;
    const sec = el('section');
    const h = el('h4', '', `${s.title || s.name} (${s.name}:)`);
    sec.append(h, el('p', 'text-muted-foreground text-xs', `${s.kind} · ${TEXT.credentials[s.credential] || s.credential} · ${who(s)}${s.no_agents ? ' · ' + TEXT.noAgents : ''}`));
    const marks = el('div', 'flex flex-wrap gap-1');
    if (s.credential === 'shared') {
      const b = badge(`${TEXT.shared}: ${s.secret ? '✓ ' + TEXT.sharedSet : '✗ ' + TEXT.sharedMissing}`, s.secret ? 'secondary' : 'outline');
      b.dataset.sourceSecret = s.secret ? 'set' : 'missing';
      marks.append(b);
    }
    sec.append(marks);
    const tools = el('div', 'flex flex-wrap gap-1.5');
    tools.append(button(TEXT.edit, { srcAct: 'edit', name: s.name }, 'outline'), button(TEXT.remove, { srcAct: 'remove', name: s.name }, 'outline'));
    sec.append(tools);
    if (s.credential === 'shared') sec.append(secretForm(s.name, 'shared', s.secret));
    item.append(sec);
    return item;
  }

  /* A form for a credential: a password field that is emptied once sent; the value is never put back. */
  function secretForm(name, way, set) {
    const f = el('form', 'flex flex-wrap items-end gap-1.5');
    f.dataset.srcSecret = name;
    f.dataset.way = way;
    const i = input('value', '', 'password');
    i.autocomplete = 'off';
    i.maxLength = 8192;
    i.required = true;
    f.append(field(way === 'shared' ? TEXT.secretField : TEXT.yours, i, TEXT.secretHint));
    const save = el('button', 'btn', TEXT.secretSave);
    save.type = 'submit';
    save.dataset.size = 'sm';
    save.dataset.variant = 'outline';
    f.append(save);
    if (set) f.append(button(TEXT.secretRemove, { srcAct: 'secret-remove', name, way }, 'ghost'));
    return f;
  }

  function form() {
    const kinds = ST.data.kinds || [];
    const s = ST.form.source || { name: '', kind: (kinds[0] || {}).id || '', title: '', settings: {}, timeout_s: 10, credential: 'none', everyone: true, persons: [], groups: [], no_agents: false };
    const kind = kinds.find(k => k.id === (ST.form.kind || s.kind)) || kinds[0] || { settings: [], credentials: ['none'] };
    const f = el('form', 'grid gap-3');
    // A new source keeps its name open until it is saved, also when the server refused it or another kind was chosen.
    f.dataset.srcForm = ST.form.fresh ? '' : s.name;
    const name = input('name', s.name);
    name.required = true;
    name.pattern = '[a-z][a-z0-9-]{1,30}';
    if (!ST.form.fresh) name.readOnly = true;
    f.append(field(TEXT.name, name, TEXT.nameHint));
    const kindSel = el('select', 'select');
    kindSel.name = 'kind';
    kindSel.dataset.size = 'sm';
    kindSel.dataset.srcKind = '';
    // The server names its kinds and their settings in English, for programs.
    kinds.forEach(k => { const o = el('option', '', UDI18n.said(k.name) || k.id); o.value = k.id; o.selected = k.id === kind.id; kindSel.append(o); });
    f.append(field(TEXT.kind, kindSel, UDI18n.said(kind.description)));
    f.append(field(TEXT.titleField, input('title', s.title)));
    (kind.settings || []).forEach(set => {
      const value = (s.settings || {})[set.name];
      const control = set.name === 'records' ? el('textarea', 'textarea') : input('', value);
      control.name = 'setting:' + set.name;
      if (control.tagName === 'TEXTAREA') { control.rows = 6; control.value = value || ''; }
      control.required = !!set.required;
      f.append(field(set.name + (set.required ? ` (${TEXT.required})` : ''), control, UDI18n.said(set.description)));
    });
    const timeout = input('timeout_s', s.timeout_s || 10, 'number');
    timeout.min = 1;
    timeout.max = 60;
    f.append(field(TEXT.timeout, timeout));
    const cred = el('select', 'select');
    cred.name = 'credential';
    cred.dataset.size = 'sm';
    (kind.credentials || ['none']).forEach(c => { const o = el('option', '', TEXT.credentials[c] || c); o.value = c; o.selected = c === s.credential; cred.append(o); });
    f.append(field(TEXT.credential, cred));
    const whoBox = el('fieldset', 'grid gap-1.5');
    whoBox.append(el('legend', 'label', TEXT.who), check('everyone', TEXT.everyone, s.everyone));
    const people = (ST.people && ST.people.people) || [];
    const groups = (ST.people && ST.people.groups) || [];
    if (people.length) {
      whoBox.append(el('p', 'text-muted-foreground text-xs', TEXT.people));
      people.forEach(p => whoBox.append(check('persons', `${p.name} (${p.login})`, (s.persons || []).includes(p.id), p.id)));
    }
    if (groups.length) {
      whoBox.append(el('p', 'text-muted-foreground text-xs', TEXT.groups));
      groups.forEach(g => whoBox.append(check('groups', g.name, (s.groups || []).includes(g.name), g.name)));
    }
    const known = new Set(groups.map(g => g.name));
    whoBox.append(field(TEXT.moreGroups, input('moregroups', (s.groups || []).filter(g => !known.has(g)).join(', '))));
    whoBox.append(check('no_agents', TEXT.noAgents, s.no_agents));
    f.append(whoBox);
    if (ST.form.error) {
      const a = el('div', 'alert');
      a.dataset.variant = 'destructive';
      a.setAttribute('role', 'alert');
      a.dataset.srcError = '';
      a.append(el('section', '', ST.form.error));
      f.append(a);
    }
    const row = el('div', 'flex flex-wrap gap-1.5');
    const save = el('button', 'btn', TEXT.save);
    save.type = 'submit';
    save.dataset.size = 'sm';
    row.append(save, button(TEXT.cancel, { srcAct: 'cancel' }, 'outline'));
    f.append(row);
    return f;
  }

  /* The setup as the form says it. */
  function readForm(f) {
    const settings = {};
    [...f.elements].forEach(e => { if (e.name && e.name.startsWith('setting:') && e.value !== '') settings[e.name.slice(8)] = e.value; });
    const ticked = name => [...f.querySelectorAll(`input[name="${name}"]:checked`)].map(e => e.value);
    const more = f.elements.moregroups.value.split(',').map(x => x.trim()).filter(Boolean);
    return {
      name: f.elements.name.value.trim(), kind: f.elements.kind.value, title: f.elements.title.value.trim(), settings,
      timeout_s: Number(f.elements.timeout_s.value) || 10, credential: f.elements.credential.value,
      // Before the people to choose from have come, the persons of the source stay as they were.
      everyone: f.elements.everyone.checked,
      persons: f.querySelector('input[name="persons"]') ? ticked('persons') : ((ST.form && ST.form.source && ST.form.source.persons) || []),
      groups: [...new Set([...ticked('groups'), ...more])],
      no_agents: f.elements.no_agents.checked,
    };
  }

  /* ---- The profile: the sources the person may use, and their own credential where one is per person. */
  function mine() {
    const out = [el('h3', '', TEXT.mineTitle)];
    if (ST.failed) return [...out, quiet(ST.failed)];
    if (!ST.data) return [...out, quiet(TEXT.loading)];
    const list = ST.data.sources || [];
    if (!list.length) return [...out, quiet(TEXT.mineNone)];
    const group = el('div', 'item-group');
    group.setAttribute('role', 'list');
    list.forEach(s => {
      const item = el('div', 'item');
      item.dataset.size = 'sm';
      item.setAttribute('role', 'listitem');
      item.dataset.sourceMine = s.name;
      const sec = el('section');
      sec.append(el('h4', '', `${s.title || s.name} (${s.name}:)`));
      const b = badge(s.ready ? '✓ ' + TEXT.ready : '✗ ' + TEXT.waiting, s.ready ? 'secondary' : 'outline');
      b.dataset.sourceState = s.ready ? 'ready' : 'waiting';
      sec.append(b);
      if (s.credential === 'person') sec.append(secretForm(s.name, 'person', s.ready));
      item.append(sec);
      group.append(item);
    });
    out.push(group);
    return out;
  }

  /* ---- The hits of a search: one view per query, its hits as C22's entries, a record opened in place. */
  function hitsView(q) {
    if (HITS[q]) return HITS[q];
    // The last few queries are kept, so that a redraw does not ask again; older ones go.
    const keys = Object.keys(HITS);
    if (keys.length >= 10) delete HITS[keys[0]];
    const v = HITS[q] = { q, root: el('div', 'grid gap-2') };
    v.root.dataset.sourceHitsView = q;
    v.root.append(el('span', 'workspace-label', TEXT.searchLabel), quiet(TEXT.searching));
    api('GET', '/api/sources/search?q=' + enc(q)).then(a => drawHits(v, a), () => { v.root.replaceChildren(); });
    return v;
  }
  function drawHits(v, a) {
    const out = [el('span', 'workspace-label', TEXT.searchLabel)];
    (a.problems || []).forEach(p => out.push(el('p', 'text-muted-foreground text-xs', TEXT.problem(UDI18n.why(p)))));
    if (!a.hits.length) out.push(quiet(TEXT.noHits));
    else {
      const group = el('div', 'item-group');
      group.setAttribute('role', 'list');
      a.hits.forEach(h => {
        const item = el('div', 'item');
        item.dataset.size = 'sm';
        item.setAttribute('role', 'listitem');
        item.dataset.sourceHit = h.uri;
        const sec = el('section');
        sec.append(el('h4', '', h.title || h.uri), el('p', 'text-muted-foreground text-xs', h.uri));
        if (h.excerpt) sec.append(el('p', 'text-sm', h.excerpt));
        const box = el('div', 'grid gap-1');
        box.dataset.sourceRecord = h.uri;
        sec.append(box);
        const b = button(TEXT.open, { srcAct: 'read', uri: h.uri, q: v.q }, 'ghost');
        sec.append(b);
        item.append(sec);
        group.append(item);
      });
      out.push(group);
    }
    v.root.replaceChildren(...out);
  }
  async function readRecord(v, uri, btn) {
    const box = v.root.querySelector(`[data-source-record="${CSS.escape(uri)}"]`);
    if (!box) return;
    if (box.childNodes.length) { box.replaceChildren(); btn.textContent = TEXT.open; return; }
    box.replaceChildren(quiet(TEXT.reading));
    try {
      const r = await api('GET', '/api/sources/read?uri=' + enc(uri));
      const text = el('div', 'text-sm break-words');
      r.text.split('\n').forEach((line, i) => { if (i) text.append(el('br')); text.append(document.createTextNode(line)); });
      box.replaceChildren(text);
      btn.textContent = TEXT.close;
    } catch (e) {
      box.replaceChildren(quiet(e.message));
    }
  }

  /* ---- What the hand does. */
  document.addEventListener('click', async e => {
    const b = e.target.closest('[data-src-act]');
    if (!b) return;
    const act = b.dataset.srcAct, name = b.dataset.name;
    if (act === 'add') { ST.form = { source: null, fresh: true }; if (!ST.people) loadPeople(); draw(); }
    if (act === 'edit') { ST.form = { source: (ST.data.setup || []).find(s => s.name === name) }; if (!ST.people) loadPeople(); draw(); }
    if (act === 'cancel') { ST.form = null; draw(); }
    if (act === 'remove' && window.confirm(TEXT.removeAsk(name))) {
      try { await api('DELETE', '/api/sources/' + enc(name)); say(TEXT.removed); } catch (err) { say(err.message); }
      load();
    }
    if (act === 'secret-remove') {
      try { await api('DELETE', `/api/sources/${enc(name)}/${b.dataset.way === 'shared' ? 'secret' : 'my-secret'}`); say(TEXT.removed); } catch (err) { say(err.message); }
      load();
    }
    if (act === 'read') { const v = HITS[b.dataset.q]; if (v) readRecord(v, b.dataset.uri, b); }
  });
  document.addEventListener('change', e => {
    if (!e.target.matches('[data-src-kind]') || !ST.form) return;
    ST.form.source = Object.assign({}, ST.form.source || {}, readForm(e.target.form));
    ST.form.kind = e.target.value;
    draw();
  });
  document.addEventListener('submit', async e => {
    const f = e.target;
    if (f.matches('form[data-src-form]')) {
      e.preventDefault();
      const s = readForm(f);
      try {
        await api('PUT', '/api/sources/' + enc(s.name), s);
      } catch (err) {
        ST.form = { source: s, kind: s.kind, error: err.message, fresh: !!(ST.form && ST.form.fresh) };
        draw();
        return;
      }
      ST.form = null;
      say(TEXT.saved);
      load();
    }
    if (f.matches('form[data-src-secret]')) {
      e.preventDefault();
      const value = f.elements.value.value;
      f.elements.value.value = '';
      try {
        await api('PUT', `/api/sources/${enc(f.dataset.srcSecret)}/${f.dataset.way === 'shared' ? 'secret' : 'my-secret'}`, { value });
        say(TEXT.saved);
      } catch (err) { say(err.message); }
      load();
    }
  });

  function mount() {
    if (!on()) return;
    [['admin', '[data-sources-admin]'], ['mine', '[data-sources-mine]']].forEach(([k, sel]) => {
      const slot = document.querySelector(sel);
      if (!slot) return;
      if (!ST.root[k]) { ST.root[k] = el('div', 'grid gap-3'); ST.root[k].dataset.sourcesView = k; }
      if (slot.firstChild !== ST.root[k]) {
        slot.replaceChildren(ST.root[k]);
        if (!ST.data && !ST.loading) { ST.loading = true; load().finally(() => { ST.loading = false; }); if (k === 'admin') loadPeople(); } else draw();
      }
    });
    document.querySelectorAll('[data-source-hits]').forEach(slot => {
      const q = slot.dataset.sourceHits.trim();
      if (!q) return;
      const v = hitsView(q);
      if (slot.firstChild !== v.root) slot.replaceChildren(v.root);
    });
  }
  new MutationObserver(() => { if (document.querySelector('[data-sources-admin],[data-sources-mine],[data-source-hits]')) mount(); })
    .observe(document.documentElement, { childList: true, subtree: true });

  window.UDSources = { on, TEXT };
})();
