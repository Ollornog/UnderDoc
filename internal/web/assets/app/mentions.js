// SPDX-License-Identifier: MIT

// @login in comments and pages (T-217, docs/page-kinds.md#mentions). Typing @ in a comment field, or in the editor
// (web/editor/src/mention-menu.js, through window.UDMentions), offers the people who may read the object; a name typed
// by hand of someone who may not is said so. The server decides both (/api/objects/{id}/mentionable and …/mentions) and
// makes the notices where the text is saved; this script only helps to write. The fields are those of the comment drawer
// of the workspace, found by their data attributes, so the workspace draws them without knowing of it. Every word it
// shows stands in T, so a translation finds them in one place.
(function () {
  'use strict';

  const T = UDI18n.table('mentions', {
    people: 'Mention a person',
    mentioned: (names) => `Mentioned: ${names}.`,
    cannot: (names) => `${names} cannot read this and will not be told.`,
    more: 'More than 50 names: the others are not told.',
  });

  // How many names of one text the server tells (internal/db/mention_notices.go).
  const most = 50;
  const crowded = (text) => text.split('@').length - 1 > most;

  const json = { Accept: 'application/json' };
  const url = (object, rest) => `/api/objects/${encodeURIComponent(object)}/${rest}`;

  // The @ and what is typed after it, right before the cursor: not inside a word, an address or a path.
  const typing = /(?:^|[^\p{L}\p{N}_.\-+/\\@=&])@([\p{L}\p{N}_.+-]{0,60})$/u;
  // A name just finished: @login and the sign after it.
  const finished = /(?:^|[^\p{L}\p{N}_.\-+/\\@=&])(@(?:"[^"\n]+"|[\p{L}\p{N}_](?:[\p{L}\p{N}_.+@-]*[\p{L}\p{N}_])?))[\s,;:!?)\]]$/u;

  function query(before) {
    const m = typing.exec(before);
    return m ? { from: before.length - m[1].length - 1, query: m[1] } : null;
  }

  async function people(object, q) {
    try {
      const r = await fetch(url(object, `mentionable?q=${encodeURIComponent(q)}`), { credentials: 'same-origin', headers: json });
      return r.ok ? await r.json() : [];
    } catch (e) {
      return [];
    }
  }

  async function check(object, text) {
    try {
      const r = await fetch(url(object, 'mentions'), {
        method: 'POST',
        credentials: 'same-origin',
        headers: { ...json, 'Content-Type': 'application/json' },
        body: JSON.stringify({ text }),
      });
      return r.ok ? await r.json() : null;
    } catch (e) {
      return null;
    }
  }

  const names = (list) => list.map((p) => p.name).join(', ');

  // Says whom a text mentions: who cannot read, with told also who is told (a comment sent, a name typed into a page;
  // while a comment is being typed that waits for the sending), and that there are more names than are told. With
  // block, text is one name just typed into it: the server reads the whole block, which alone says whether the name
  // there mentions anybody (not in a formula, not past the names that are told), and only that name is said.
  async function report(object, text, told, block) {
    if (!text.includes('@')) return;
    const got = await check(object, block ?? text);
    if (!got || typeof toast !== 'function') return;
    const login = text.slice(1).replaceAll('"', '').toLowerCase();
    const asked = (list) => (block == null ? list : list.filter((p) => p.login.toLowerCase() === login));
    const mentioned = asked(got.mentioned);
    const cannot = asked(got.cannotRead);
    const said = [];
    if (told && mentioned.length) said.push(T.mentioned(names(mentioned)));
    if (cannot.length) said.push(T.cannot(names(cannot)));
    if (told && got.more) said.push(T.more);
    if (said.length) toast(said.join(' '));
  }

  // After a name was taken from the list into block: only that there are more names than are told.
  async function crowd(object, block) {
    if (!crowded(block)) return;
    const got = await check(object, block);
    if (got && got.more && typeof toast === 'function') toast(T.more);
  }

  // The list of people, drawn the same for a comment field and for the editor: C22's .command, the one the arrows chose
  // data-selected.
  function list(items, cur, pick) {
    const dom = document.createElement('div');
    dom.className = 'command w-64 border shadow-md';
    dom.setAttribute('aria-label', T.people);
    dom.dataset.mentions = '';
    const menu = document.createElement('div');
    menu.setAttribute('role', 'menu');
    menu.setAttribute('aria-orientation', 'vertical');
    items.forEach((p, n) => {
      const b = document.createElement('button');
      b.type = 'button';
      b.setAttribute('role', 'menuitem');
      if (n === cur) b.dataset.selected = 'true';
      b.innerHTML = '<span></span><span class="ms-auto text-xs text-muted-foreground"></span>';
      b.children[0].textContent = p.name;
      b.children[1].textContent = '@' + p.login;
      b.addEventListener('click', () => pick(n));
      menu.append(b);
    });
    // The press must not take the focus from the text.
    dom.addEventListener('mousedown', (e) => e.preventDefault());
    dom.append(menu);
    return dom;
  }

  // ---- The fields of the comment drawer.
  const fields = '[data-addcmt],[data-replycmt],[data-editcmt]';
  let open = null; // {field, from, items, cur, dom}
  let asked = 0;

  // The object whose comments a field writes: the document of the window the field belongs to.
  function objectOf(field) {
    const ds = field.dataset;
    try {
      const d = D[at(+(ds.addcmt ?? ds.replycmt ?? ds.editcmt)).d];
      return d && d.blocks && d.sid ? d.sid : '';
    } catch (e) {
      return '';
    }
  }

  function close() {
    asked++;
    if (open && open.dom) open.dom.remove();
    open = null;
  }

  function draw() {
    if (open.dom) open.dom.remove();
    const dom = list(open.items, open.cur, pick);
    dom.style.position = 'fixed';
    dom.style.zIndex = '60';
    document.body.append(dom);
    // Below the field, or above it where the window ends.
    const r = open.field.getBoundingClientRect();
    const below = r.bottom + 4;
    dom.style.left = `${Math.max(8, Math.min(r.left, innerWidth - dom.offsetWidth - 8))}px`;
    dom.style.top = `${below + dom.offsetHeight > innerHeight ? Math.max(8, r.top - dom.offsetHeight - 4) : below}px`;
    open.dom = dom;
  }

  async function update(field) {
    const object = objectOf(field);
    const at_ = field.selectionStart;
    const found = object && at_ === field.selectionEnd ? query(field.value.slice(0, at_)) : null;
    if (!found) {
      close();
      const done = object && finished.exec(field.value.slice(0, at_));
      if (done) report(object, done[1], false, field.value);
      return;
    }
    const n = ++asked;
    const items = await people(object, found.query);
    // A redraw while the server answered may have put a new field in its place.
    const now = document.activeElement;
    if (n !== asked || !same(field, now)) return;
    if (!items.length) {
      close();
      return;
    }
    if (open && open.dom) open.dom.remove();
    open = { field: now, from: found.from, items, cur: 0 };
    draw();
  }

  // Whether b is the field a, or the one a redraw of the workspace put in its place (data-keep keeps its text and focus).
  const same = (a, b) => a === b || (!!b && !!b.dataset && !!a.dataset.keep && a.dataset.keep === b.dataset.keep && a.value === b.value);

  function pick(n) {
    if (!open) return;
    const { field, from, items } = open;
    const to = field.selectionStart;
    close();
    field.setRangeText(items[n].insert + ' ', from, to, 'end');
    field.dispatchEvent(new Event('input', { bubbles: true }));
    field.focus();
  }

  const isField = (e) => !!(e.target && e.target.matches && e.target.matches(fields));

  document.addEventListener('input', (e) => {
    if (isField(e)) update(e.target);
  });
  // Left for good, the list goes; a redraw only swaps the field under it, which has the focus again a moment later.
  document.addEventListener('focusout', (e) => {
    if (!open || e.target !== open.field) return;
    setTimeout(() => {
      if (!open) return;
      if (!same(open.field, document.activeElement)) return close();
      open.field = document.activeElement;
      draw();
    }, 0);
  });
  addEventListener('resize', close);
  document.addEventListener('scroll', () => open && draw(), true);
  // Before the workspace, which sends a comment on Enter and leaves a field on Escape.
  addEventListener(
    'keydown',
    (e) => {
      if (!isField(e) || e.isComposing) return;
      if (open && same(open.field, e.target)) {
        open.field = e.target;
        const step = e.key === 'ArrowDown' ? 1 : e.key === 'ArrowUp' ? -1 : 0;
        if (step) {
          open.cur = (open.cur + step + open.items.length) % open.items.length;
          draw();
        } else if (e.key === 'Enter' || e.key === 'Tab') pick(open.cur);
        else if (e.key === 'Escape') close();
        else return;
        e.preventDefault();
        e.stopImmediatePropagation();
        return;
      }
      // Enter sends: say whom it mentions.
      if (e.key === 'Enter' && e.target.value.trim()) {
        const object = objectOf(e.target);
        if (object) report(object, e.target.value, true);
      }
    },
    true,
  );

  window.UDMentions = { T, query, finished, people, report, crowd, list };
})();
