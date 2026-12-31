// SPDX-License-Identifier: MIT

// Native lists (T-108, docs/lists.md): the grid in the window of a list. Its rows come a page at a time from
// /api/lists/{id}, sorted and filtered by the server. A row is added and edited in a form in a dialog, which lies outside
// the workspace, so a redraw of it loses nothing typed. Whoever may not change the list (canWrite of the answer) gets no
// way to. A row or field an agent added or changed shows the hint of AI in words, and whoever may check (canCheck) marks
// it Checked or takes it back, one at a time (T-129). Whoever may change the list renames, deletes (after a question) and
// moves its fields from the head of their column (T-140). Each view of a list (a tab, H's view) keeps its own order,
// filters and rows, so one list open in two windows is filtered in each on its own (T-142); after a change every view of
// the list reads its rows again. It reaches the shell only through the register (ADR-38). Every word it shows stands in T.
(() => {
  'use strict';

  const T = UDI18n.table('lists', {
    loading: 'Loading…',
    addRow: 'Add a row',
    editRow: 'Edit the row',
    addField: 'Add a field',
    refresh: 'Refresh',
    clear: 'Clear the filters',
    more: 'Show more rows',
    edit: 'Edit',
    del: 'Delete',
    reallyDel: 'Really delete?',
    save: 'Save',
    cancel: 'Cancel',
    yes: 'Yes',
    no: 'No',
    any: 'Any',
    choose: 'None',
    name: 'Name',
    type: 'Type',
    choices: 'Choices',
    choicesHint: 'For a choice field: the choices, separated by commas.',
    noFields: 'This list has no fields yet.',
    noRows: 'No rows.',
    count: (shown, total) => `${shown} of ${total} rows`,
    filter: (name) => `Filter ${name}`,
    sortBy: (name) => `Sort by ${name}`,
    changed: 'Someone changed this row meanwhile. Close this form and open the row again.',
    gone: 'This is not there any more.',
    notAllowed: 'You may not change this list.',
    failed: 'This did not work.',
    aiHint: 'Changed by AI, not checked',
    aiAdded: 'Added by AI, not checked',
    aiWider: 'after reading what fewer may read: check who reads it here',
    aiBy: (by, at) => `For ${by}, ${at}`,
    aiBefore: (text) => `Before: ${text}`,
    aiField: (name) => `Before: ${name}`,
    check: 'Checked',
    takeBack: 'Take back',
    marked: (n) => `${n} ${n === 1 ? 'row' : 'rows'} changed by AI, not checked`,
    stale: 'This changed meanwhile. It was read again: look at it once more.',
    rename: 'Rename',
    renameField: (name) => `Rename the field ${name}`,
    delField: (name) => `Delete the field ${name}`,
    reallyDelField: 'Really delete? It goes to the trash of the list',
    left: (name) => `Move ${name} to the left`,
    right: (name) => `Move ${name} to the right`,
    trash: (n) => (n ? `Trash (${n})` : 'Trash'),
    aiDeleted: 'Deleted by AI, not checked',
    trashByAI: (n) => `${n} deleted by AI, not checked`,
    closeTrash: 'Close the trash',
    trashTitle: 'Trash of this list',
    trashKept: (days) => `Deleted rows and fields are gone for good after ${days} ${days === 1 ? 'day' : 'days'}.`,
    trashEmpty: 'The trash is empty.',
    trashedWhat: 'Deleted',
    trashedBy: 'By',
    trashedAt: 'When',
    trashedField: (name, type) => `Field ${name} (${type})`,
    trashedRow: 'Empty row',
    restore: 'Restore',
    emptyTrash: 'Empty the trash',
    reallyEmpty: 'Really delete for good?',
    moreTrash: 'Show more deleted rows',
    // The types of a field, in the order the form offers them.
    types: { text: 'Text', number: 'Number', date: 'Date', checkbox: 'Check box', rating: 'Rating 0 to 10', select: 'One choice', multiselect: 'Several choices', person: 'Person' },
  });
  const TYPES = Object.entries(T.types);
  const PAGE = 500;

  const views = {}; // by the view of a tab, or the ID of the list where the shell names none
  let people = null; // by account ID; null: not asked
  let H = null;

  /* state is what a view of a list holds: its list (id), order, filters, rows, and the row or field it asks about. A
     view that shows another list now starts anew. */
  const fresh = (id) => ({ id, sort: '', desc: false, filters: {}, want: PAGE, data: null, seq: 0, error: '', asking: '', askingField: '',
    showTrash: false, trash: null, trashWant: PAGE, askingEmpty: false });
  const state = (view, id) => {
    if (!views[view] || (id && views[view].id !== id)) views[view] = fresh(id || view);
    return views[view];
  };
  const viewsOf = (id) => Object.keys(views).filter((v) => views[v].id === id);
  /* reload reads the rows of every view of a list again, after a change in one of them. */
  const reload = (id) => viewsOf(id).forEach(load);
  const attr = (v) => H.esc(String(v));
  const personName = (id) => (people && people[id]) || id;

  async function loadPeople() {
    people = {};
    try {
      const r = await H.api('/api/people');
      if (!r.ok) return;
      for (const p of (await r.json()).people) people[p.id] = p.name || p.login;
      H.render();
    } catch (e) { /* a person then shows by its ID */ }
  }

  /* load reads the rows a view wants, page by page. Only the answers of the newest request count, so a slow one never
     overwrites a newer order or filter. */
  async function load(view) {
    const s = state(view);
    const id = s.id;
    // A question to delete ends with the next order, filter or refresh.
    s.asking = '';
    s.askingField = '';
    s.askingEmpty = false;
    const seq = ++s.seq;
    const query = new URLSearchParams();
    if (s.sort) query.set('sort', s.sort);
    if (s.sort && s.desc) query.set('desc', '1');
    for (const [field, value] of Object.entries(s.filters)) if (value !== '') query.append('filter', `${field}:${value}`);
    let data = null;
    try {
      do {
        query.set('offset', String(data ? data.rows.length : 0));
        query.set('limit', String(PAGE));
        const r = await H.api(`/api/lists/${encodeURIComponent(id)}?${query}`);
        if (seq !== s.seq) return;
        if (!r.ok) throw new Error(await problem(r));
        const page = await r.json();
        if (seq !== s.seq) return;
        if (data) data.rows = data.rows.concat(page.rows);
        else data = page;
        if (!page.rows.length) break;
      } while (data.rows.length < Math.min(s.want, data.total));
      let trash = null;
      if (s.showTrash && (data.canWrite || data.canCheck)) {
        do {
          const r = await H.api(`/api/lists/${encodeURIComponent(id)}/trash?offset=${trash ? trash.rows.length : 0}`);
          if (seq !== s.seq) return;
          if (!r.ok) throw new Error(await problem(r));
          const page = await r.json();
          if (seq !== s.seq) return;
          if (trash) trash.rows = trash.rows.concat(page.rows);
          else trash = page;
          if (!page.rows.length) break;
        } while (trash.rows.length < Math.min(s.trashWant, trash.rowCount));
      }
      s.data = data;
      s.trash = trash;
      s.error = '';
    } catch (e) {
      if (seq !== s.seq) return;
      s.error = e.message || T.failed;
    }
    H.render();
  }

  /* problem is what a refusal says to a person. */
  async function problem(r, review) {
    if (r.status === 409 && review) return T.stale;
    if (r.status === 409) return T.changed;
    if (r.status === 404) return T.gone;
    if (r.status === 403) return T.notAllowed;
    try { const j = await r.json(); return r.status === 400 && j.error ? UDI18n.said(j.error) : T.failed; } catch (e) { return T.failed; }
  }

  const button = (view, name, label, arg, more, size) =>
    `<button type="button" class="btn" data-size="${size || 'sm'}"${more || ''} data-act="modact" data-id="lists" data-name="${name}" data-arg="${attr(arg === undefined ? view : arg)}">${H.esc(label)}</button>`;

  /* shown is the text of a value in a cell. */
  function shown(field, value) {
    if (field.type === 'checkbox') return value === true ? T.yes : T.no;
    if (value === undefined || value === null) return '';
    if (field.type === 'person') return personName(value);
    if (field.type === 'multiselect') return value.join(', ');
    if (field.type === 'rating') return `${value}/10`;
    return String(value);
  }

  const options = (list, chosen) => list.map(([v, label]) => `<option value="${attr(v)}"${v === chosen ? ' selected' : ''}>${H.esc(label)}</option>`).join('');
  const peopleOptions = () => Object.entries(people || {}).sort((a, b) => a[1].localeCompare(b[1]));

  function filterInput(view, s, field) {
    const value = s.filters[field.id] || '';
    // The key keeps what is typed through a draw, for this view only (T-142).
    const common = `data-filter="${attr(field.id)}" data-keep="list-filter-${attr(view)}-${attr(field.id)}" aria-label="${attr(T.filter(field.name))}"`;
    let choices = null;
    if (field.type === 'checkbox') choices = [['true', T.yes], ['false', T.no]];
    if (field.type === 'select' || field.type === 'multiselect') choices = (field.choices || []).map((c) => [c, c]);
    if (field.type === 'person') choices = peopleOptions();
    if (choices) return `<select class="select" data-size="sm" ${common}>${options([['', T.any], ...choices], value)}</select>`;
    const type = field.type === 'number' || field.type === 'rating' ? 'number' : field.type === 'date' ? 'date' : 'text';
    return `<input class="input" data-size="sm" type="${type}"${type === 'number' ? ' step="any"' : ''} value="${attr(value)}" ${common}>`;
  }

  const moment = (iso) => (iso ? new Date(iso).toLocaleString(UDI18n.locale) : '');

  /* hint is the hint of AI on a row or a field, in words and not only by its look, with Checked and Take back for whoever
     may check. what is "row" or "field", arg names it for the actions. */
  function hint(id, s, a, what, arg, before) {
    if (!a) return '';
    const acts = s.data.canCheck ? button(id, `check${what}`, T.check, `${arg}/${a.version}`, ' data-variant="outline"') +
      button(id, `takeBack${what}`, T.takeBack, `${arg}/${a.version}`, ' data-variant="ghost"') : '';
    return `<div class="flex flex-wrap items-center gap-1 text-xs text-muted-foreground" data-ai-mark="${attr(arg)}"${before ? ` title="${attr(before)}"` : ''}>` +
      `<span class="badge" data-variant="outline">✦ ${H.esc(a.added ? T.aiAdded : T.aiHint)}</span>` +
      (a.wider ? `<span class="badge" data-variant="outline" data-ai-wider>⚠ ${H.esc(T.aiWider)}</span>` : '') +
      `<span>${H.esc(T.aiBy(a.by, moment(a.at)))}</span>${before ? `<span data-ai-before>${H.esc(before)}</span>` : ''}${acts}</div>`;
  }

  /* beforeOf is what a row held before the change of agents, as text, for the fields of the list. */
  function beforeOf(fields, a) {
    if (!a || !a.before) return '';
    const parts = fields.filter((f) => a.before[f.id] !== undefined).map((f) => `${f.name}: ${shown(f, a.before[f.id])}`);
    return parts.length ? T.aiBefore(parts.join('; ')) : '';
  }

  /* rowHint is the hint of AI on a row. */
  const rowHint = (view, s, fields, r) => hint(view, s, r.ai, 'Row', `${view}/${r.id}`, beforeOf(fields, r.ai));

  /* fieldTools are the ways to change a field from the head of its column (T-140), for whoever may change the list:
     rename, move left or right, and delete, which asks in place first. */
  function fieldTools(view, s, fields, f, at) {
    const ask = s.askingField === f.id;
    const tool = (name, label, arg, aria, variant) => button(view, name, label, arg, ` data-variant="${variant || 'ghost'}" aria-label="${attr(aria)}" title="${attr(aria)}"`, 'xs');
    return `<div class="flex flex-wrap gap-1" data-field-tools="${attr(f.id)}">` +
      tool('renameField', T.rename, `${view}/${f.id}`, T.renameField(f.name)) +
      (at > 0 ? tool('moveField', '←', `${view}/${f.id}/${at > 1 ? fields[at - 2].id : ''}`, T.left(f.name)) : '') +
      (at < fields.length - 1 ? tool('moveField', '→', `${view}/${f.id}/${fields[at + 1].id}`, T.right(f.name)) : '') +
      button(view, 'deleteField', ask ? T.reallyDelField : T.del, `${view}/${f.id}`, ` data-variant="${ask ? 'destructive' : 'ghost'}" aria-label="${attr(ask ? T.reallyDelField : T.delField(f.name))}"`, 'xs') +
      '</div>';
  }

  function table(view, s) {
    const id = s.id;
    const { fields, rows, canWrite } = s.data;
    const markCol = canWrite || rows.some((r) => r.ai);
    const arrow = (f) => (s.sort !== f.id ? '' : s.desc ? ' ▼' : ' ▲');
    const head = fields.map((f, at) => `<th aria-sort="${s.sort !== f.id ? 'none' : s.desc ? 'descending' : 'ascending'}" data-head="${attr(f.id)}">` +
      `<button type="button" class="btn" data-variant="ghost" data-size="xs" title="${attr(T.sortBy(f.name))}" data-act="modact" data-id="lists" data-name="sort" data-arg="${attr(`${view}/${f.id}`)}">${H.esc(f.name + arrow(f))}</button>` +
      (canWrite ? fieldTools(view, s, fields, f, at) : '') +
      hint(view, s, f.ai, 'Field', `${view}/${f.id}`, f.ai && !f.ai.added && f.ai.name !== f.name ? T.aiField(f.ai.name) : '') + '</th>').join('');
    const filters = fields.map((f) => `<th>${filterInput(view, s, f)}</th>`).join('');
    const body = rows.map((row) => `<tr class="align-middle" data-row="${attr(row.id)}">${fields.map((f) => `<td class="align-middle" data-field="${attr(f.id)}">${H.esc(shown(f, row.values[f.id]))}</td>`).join('')}` +
      (markCol ? `<td><div class="grid gap-1">${canWrite ? `<div class="flex gap-1">${button(view, 'editRow', T.edit, `${view}/${row.id}`, ' data-variant="ghost"')}` +
        `${button(view, 'deleteRow', s.asking === row.id ? T.reallyDel : T.del, `${view}/${row.id}`, ` data-variant="${s.asking === row.id ? 'destructive' : 'ghost'}"`)}</div>` : ''}` +
        `${rowHint(view, s, fields, row)}</div></td>` : '') +
      '</tr>').join('');
    return `<div class="table-container"><table class="table"><thead><tr>${head}${markCol ? '<th></th>' : ''}</tr>` +
      `<tr>${filters}${markCol ? '<th></th>' : ''}</tr></thead><tbody>${body}</tbody></table></div>`;
  }

  /* trashed is a row in the trash in words: the values of its fields. */
  const trashed = (fields, r) => fields.filter((f) => r.values[f.id] !== undefined).map((f) => `${f.name}: ${shown(f, r.values[f.id])}`).join('; ') || T.trashedRow;

  /* trashView draws the trash of a list (T-184): what was deleted, by whom and when, each to restore, and emptying for
     whoever may delete the list, after a question. What an agent deleted says so in words (T-185), with Checked and Take
     back, which restores it; where only agents write, a person sees only those two (T-187). */
  function trashView(view, s) {
    const t = s.trash;
    if (!t) return `<p class="text-muted-foreground text-sm" role="status">${H.esc(T.loading)}</p>`;
    const mark = (e) => (e.marked ? ` <span class="badge" data-variant="outline">✦ ${H.esc(T.aiHint)}</span>` : '') +
      (e.byAI ? ` <span class="badge" data-variant="outline" data-trashed-ai>✦ ${H.esc(T.aiDeleted)}</span>` : '');
    const tools = (e, restore, check) => (e.byAI && s.data.canCheck ? button(view, check, T.check, `${view}/${e.id}`, ' data-variant="ghost"') +
      button(view, restore, T.takeBack, `${view}/${e.id}`, ' data-variant="ghost"') :
      s.data.canWrite ? button(view, restore, T.restore, `${view}/${e.id}`, ' data-variant="ghost"') : '');
    const line = (key, what, e, restore, check) => `<tr data-trashed="${attr(key)}"><td>${H.esc(what)}${mark(e)}</td><td>${H.esc(e.deletedBy)}</td>` +
      `<td>${H.esc(moment(e.deletedAt))}</td><td><div class="flex gap-1">${tools(e, restore, check)}</div></td></tr>`;
    const lines = t.fields.map((f) => line(f.id, T.trashedField(f.name, T.types[f.type] || f.type), f, 'restoreField', 'checkTrashField'))
      .concat(t.rows.map((r) => line(r.id, trashed(s.data.fields, r), r, 'restoreRow', 'checkTrashRow'))).join('');
    const empty = !lines ? `<p class="text-muted-foreground text-sm">${H.esc(T.trashEmpty)}</p>` :
      `<div class="table-container"><table class="table"><thead><tr><th>${H.esc(T.trashedWhat)}</th><th>${H.esc(T.trashedBy)}</th><th>${H.esc(T.trashedAt)}</th><th></th></tr></thead>` +
      `<tbody>${lines}</tbody></table></div>`;
    return `<section class="grid gap-2" data-list-trash aria-label="${attr(T.trashTitle)}"><h3 class="font-medium">${H.esc(T.trashTitle)}</h3>` +
      `<p class="text-muted-foreground text-sm">${H.esc(T.trashKept(t.days))}</p>${empty}` +
      `<div class="flex flex-wrap gap-2">` +
      (t.rows.length < t.rowCount ? button(view, 'moreTrash', T.moreTrash, undefined, ' data-variant="outline"') : '') +
      (t.canEmpty && lines ? button(view, 'emptyTrash', s.askingEmpty ? T.reallyEmpty : T.emptyTrash, undefined, ` data-variant="${s.askingEmpty ? 'destructive' : 'outline'}"`) : '') +
      '</div></section>';
  }

  /* body draws a view of a list: view is the view of the tab (T-142), else the ID of the list stands for it. */
  function body(d, helpers, view) {
    H = helpers;
    const id = d.sid;
    view = view || id;
    const s = state(view, id);
    const error = s.error ? `<p class="text-destructive text-sm" role="status" data-list-error>${H.esc(s.error)}</p>` : '';
    const at = `data-list="${attr(id)}" data-list-view="${attr(view)}"`;
    if (!s.data) return `<div ${at}>${error || `<p class="text-muted-foreground text-sm" role="status">${H.esc(T.loading)}</p>`}${s.error ? button(view, 'refresh', T.refresh, undefined, ' data-variant="outline"') : ''}</div>`;
    const { fields, rows, total, canWrite, canCheck } = s.data;
    const filtered = Object.values(s.filters).some((v) => v !== '');
    const bar = `<div class="flex flex-wrap items-center gap-2">` +
      (canWrite && fields.length ? button(view, 'addRow', T.addRow) : '') +
      (canWrite ? button(view, 'addField', T.addField, undefined, ' data-variant="outline"') : '') +
      button(view, 'refresh', T.refresh, undefined, ' data-variant="ghost"') +
      // The trash shows for whoever may change the list and has something in it, or has it open (T-184), and for whoever
      // checks what agents deleted (T-185).
      ((canWrite || canCheck) && (s.showTrash || s.data.trash) ? button(view, 'toggleTrash', s.showTrash ? T.closeTrash : T.trash(s.data.trash), undefined, ' data-variant="ghost"') : '') +
      (filtered ? button(view, 'clear', T.clear, undefined, ' data-variant="ghost"') : '') +
      `<span class="text-muted-foreground text-sm" data-list-count>${H.esc(T.count(rows.length, total))}</span>` +
      (s.data.marked ? `<span class="badge" data-variant="outline" data-list-marked>✦ ${H.esc(T.marked(s.data.marked))}</span>` : '') +
      (s.data.trashByAI ? `<span class="badge" data-variant="outline" data-list-trash-ai>✦ ${H.esc(T.trashByAI(s.data.trashByAI))}</span>` : '') + '</div>';
    const empty = !fields.length ? T.noFields : !rows.length ? T.noRows : '';
    return `<div class="grid gap-2" ${at}>${bar}${error}${fields.length ? table(view, s) : ''}` +
      (empty ? `<p class="text-muted-foreground text-sm">${H.esc(empty)}</p>` : '') +
      (rows.length < total ? button(view, 'more', T.more, undefined, ' data-variant="outline"') : '') +
      (s.showTrash ? trashView(view, s) : '') + '</div>';
  }

  /* restore brings a row or a field back from the trash of its list and reads every view of it again. */
  const restore = (what) => async (arg, helpers) => {
    H = helpers;
    const [view, item] = split(arg);
    const { id } = state(view);
    let error = '';
    try {
      const r = await H.api(`/api/lists/${encodeURIComponent(id)}/trash/${what}/${encodeURIComponent(item)}/restore`, { method: 'POST' });
      // A field of the same name made meanwhile is told in words by the server.
      if (!r.ok) error = await problem(r);
    } catch (e) { error = T.failed; }
    await Promise.all(viewsOf(id).map(load));
    if (error) { state(view).error = error; H.render(); }
  };

  /* checkTrash marks the deletion of a row or a field by an agent as checked: it stays in the trash, the hint goes. */
  const checkTrash = (what) => async (arg, helpers) => {
    H = helpers;
    const [view, item] = split(arg);
    const { id } = state(view);
    let error = '';
    try {
      const r = await H.api(`/api/lists/${encodeURIComponent(id)}/trash/${what}/${encodeURIComponent(item)}/check`, { method: 'POST' });
      if (!r.ok) error = await problem(r);
    } catch (e) { error = T.failed; }
    await Promise.all(viewsOf(id).map(load));
    if (error) { state(view).error = error; H.render(); }
  };

  /* mounted asks for the rows of a view once and wires its filters: every draw brings new elements. */
  function mounted(el, d, helpers, view) {
    H = helpers;
    const id = d.sid;
    view = view || id;
    const s = state(view, id);
    if (people === null) loadPeople();
    if (!s.data && !s.error && !s.seq) load(view);
    el.querySelectorAll('[data-filter]').forEach((input) => {
      const apply = () => {
        if ((s.filters[input.dataset.filter] || '') === input.value) return;
        s.filters[input.dataset.filter] = input.value;
        s.want = PAGE;
        load(view);
      };
      input.addEventListener('change', apply);
      input.addEventListener('keydown', (e) => { if (e.key === 'Enter') apply(); });
    });
  }

  // The dialog of the forms.
  function dialog() {
    let d = document.getElementById('udlists');
    if (!d) {
      d = document.createElement('dialog');
      d.id = 'udlists';
      d.className = 'dialog';
      d.setAttribute('aria-labelledby', 'udlists-title');
      d.addEventListener('close', () => { d.innerHTML = ''; });
      document.body.appendChild(d);
    }
    return d;
  }

  /* openForm shows a form in the dialog of a view; send answers with the response of the server, or null when nothing is
     to be sent. After a change the rows of every view of the list are read again: the row may no longer fit the order or
     the filters, and another view would hold an old version. */
  function openForm(view, title, content, send) {
    const id = state(view).id;
    const d = dialog();
    d.innerHTML = `<form><header><h2 id="udlists-title">${H.esc(title)}</h2></header><section class="scrollbar -mx-4 grid max-h-96 gap-3 overflow-y-auto px-4">${content}</section>` +
      `<p class="text-destructive text-sm" role="status" data-form-error></p>` +
      `<footer><button type="button" class="btn" data-variant="outline" data-form-cancel>${H.esc(T.cancel)}</button><button type="submit" class="btn">${H.esc(T.save)}</button></footer></form>`;
    const form = d.querySelector('form');
    const submit = form.querySelector('[type="submit"]');
    form.querySelector('[data-form-cancel]').addEventListener('click', () => d.close());
    form.addEventListener('submit', async (e) => {
      e.preventDefault();
      submit.disabled = true;
      try {
        const r = await send(form);
        if (r && !r.ok) {
          form.querySelector('[data-form-error]').textContent = await problem(r);
          if (r.status === 409) reload(id);
          else submit.disabled = false;
          return;
        }
        d.close();
        if (r) reload(id);
      } catch (err) {
        form.querySelector('[data-form-error]').textContent = T.failed;
        submit.disabled = false;
      }
    });
    if (!d.open) d.showModal();
  }

  /* control is the input of a field in the form of a row, holding value. A value the choices do not offer any more, or a
     person not listed, stays an option, so saving the form does not take it out. */
  function control(field, value, n) {
    const key = `id="udlists-${n}" data-value-of="${attr(field.id)}"`;
    const label = `<label class="label" for="udlists-${n}">${H.esc(field.name)}</label>`;
    const wrap = (input) => `<div class="field">${label}${input}</div>`;
    const has = value !== undefined && value !== null;
    switch (field.type) {
      case 'checkbox':
        return wrap(`<input class="input" type="checkbox" ${key}${value === true ? ' checked' : ''}>`);
      case 'select': {
        const all = [...(field.choices || [])];
        if (has && !all.includes(value)) all.push(value);
        return wrap(`<select class="select" ${key}>${options([['', T.choose], ...all.map((c) => [c, c])], has ? value : '')}</select>`);
      }
      case 'person': {
        const all = peopleOptions();
        if (has && !all.some(([v]) => v === value)) all.push([value, value]);
        return wrap(`<select class="select" ${key}>${options([['', T.choose], ...all], has ? value : '')}</select>`);
      }
      case 'multiselect': {
        const all = [...(field.choices || [])];
        for (const v of value || []) if (!all.includes(v)) all.push(v);
        const boxes = all.map((c) => `<label class="label"><input class="input" type="checkbox" value="${attr(c)}"${(value || []).includes(c) ? ' checked' : ''}> ${H.esc(c)}</label>`).join('');
        return `<fieldset class="field" data-value-of="${attr(field.id)}"><legend class="label">${H.esc(field.name)}</legend>${boxes}</fieldset>`;
      }
      case 'number':
        return wrap(`<input class="input" type="number" step="any" ${key} value="${has ? attr(value) : ''}">`);
      case 'rating':
        return wrap(`<input class="input" type="number" min="0" max="10" step="1" ${key} value="${has ? attr(value) : ''}">`);
      case 'date':
        return wrap(`<input class="input" type="date" ${key} value="${has ? attr(value) : ''}">`);
      default:
        // The parser drops one line end right after the tag, so a text that begins with one keeps it.
        return wrap(`<textarea class="textarea" rows="2" maxlength="10000" ${key}>\n${has ? H.esc(value) : ''}</textarea>`);
    }
  }

  /* entered is the value the form holds for a field; null for none. */
  function entered(field, el) {
    if (field.type === 'checkbox') return el.checked;
    if (field.type === 'multiselect') {
      const chosen = [...el.querySelectorAll('input:checked')].map((b) => b.value);
      return chosen.length ? chosen : null;
    }
    if (el.value === '') return null;
    return field.type === 'number' || field.type === 'rating' ? Number(el.value) : el.value;
  }

  /* same compares a value of the row with what the form holds. A text area knows only one kind of line end, and several
     choices have no order. */
  function same(field, before, after) {
    if (field.type === 'checkbox') return (before === true) === after;
    if (before === undefined || before === null) return after === null;
    if (after === null) return false;
    if (field.type === 'multiselect') return JSON.stringify([...before].sort()) === JSON.stringify([...after].sort());
    if (field.type === 'text') return String(before).replace(/\r\n?/g, '\n') === after;
    return before === after;
  }

  function rowForm(view, row) {
    const { id, data: { fields } } = state(view);
    const content = fields.map((f, n) => control(f, row ? row.values[f.id] : undefined, n)).join('');
    openForm(view, row ? T.editRow : T.addRow, content, (form) => {
      const values = {};
      for (const f of fields) {
        const after = entered(f, form.querySelector(`[data-value-of="${CSS.escape(f.id)}"]`));
        if (row ? !same(f, row.values[f.id], after) : after !== null && after !== false) values[f.id] = after;
      }
      if (!row) return H.api(`/api/lists/${encodeURIComponent(id)}/rows`, { method: 'POST', body: JSON.stringify({ values }) });
      if (!Object.keys(values).length) return null;
      return H.api(`/api/lists/${encodeURIComponent(id)}/rows/${encodeURIComponent(row.id)}`, { method: 'PATCH', body: JSON.stringify({ version: row.version, values }) });
    });
  }

  const choicesOf = (form) => form.querySelector('[data-field-choices]').value.split(',').map((c) => c.trim()).filter(Boolean);
  const choicesInput = (value) => `<div class="field"><label class="label" for="udlists-choices">${H.esc(T.choices)}</label><input class="input" id="udlists-choices" data-field-choices value="${attr(value)}"><p class="text-muted-foreground text-sm">${H.esc(T.choicesHint)}</p></div>`;
  const nameInput = (value) => `<div class="field"><label class="label" for="udlists-name">${H.esc(T.name)}</label><input class="input" id="udlists-name" data-field-name required maxlength="100" value="${attr(value)}"></div>`;

  function fieldForm(view) {
    const { id } = state(view);
    const content = nameInput('') +
      `<div class="field"><label class="label" for="udlists-type">${H.esc(T.type)}</label><select class="select" id="udlists-type" data-field-type>${options(TYPES, 'text')}</select></div>` +
      choicesInput('');
    openForm(view, T.addField, content, (form) => {
      const type = form.querySelector('[data-field-type]').value;
      const field = { name: form.querySelector('[data-field-name]').value.trim(), type };
      if (type === 'select' || type === 'multiselect') field.choices = choicesOf(form);
      return H.api(`/api/lists/${encodeURIComponent(id)}/fields`, { method: 'POST', body: JSON.stringify(field) });
    });
  }

  /* renameForm gives a field a new name, and a choice field its choices (T-140); its type stays. Nothing changed, nothing
     is sent. */
  function renameForm(view, field) {
    const { id } = state(view);
    const choosing = field.type === 'select' || field.type === 'multiselect';
    openForm(view, T.renameField(field.name), nameInput(field.name) + (choosing ? choicesInput((field.choices || []).join(', ')) : ''), (form) => {
      const change = {};
      const name = form.querySelector('[data-field-name]').value.trim();
      if (name !== field.name) change.name = name;
      if (choosing) {
        const choices = choicesOf(form);
        if (JSON.stringify(choices) !== JSON.stringify(field.choices || [])) change.choices = choices;
      }
      if (!Object.keys(change).length) return null;
      return H.api(`/api/lists/${encodeURIComponent(id)}/fields/${encodeURIComponent(field.id)}`, { method: 'PATCH', body: JSON.stringify(change) });
    });
  }

  const split = (arg) => { const at = String(arg).lastIndexOf('/'); return [arg.slice(0, at), arg.slice(at + 1)]; };

  /* review sends a check or a taking back of the change of agents a person saw ({"version": n}); the list is read again
     either way, so a change that went on meanwhile shows anew. */
  const review = (what, kind) => async (arg, helpers) => {
    H = helpers;
    const [rest, version] = split(arg);
    const [view, item] = split(rest);
    const { id } = state(view);
    let error = '';
    try {
      const r = await H.api(`/api/lists/${encodeURIComponent(id)}/${what}/${encodeURIComponent(item)}/${kind}`, { method: 'POST', body: JSON.stringify({ version: Number(version) }) });
      if (!r.ok) error = await problem(r, true);
    } catch (e) { error = T.failed; }
    // The inbox may have listed the list for this hint (T-169).
    if (window.UDInbox) window.UDInbox.load();
    await Promise.all(viewsOf(id).map(load));
    if (error) { state(view).error = error; H.render(); }
  };
  const rowOf = (view, rowID) => state(view).data.rows.find((r) => r.id === rowID);
  const fieldOf = (view, fieldID) => state(view).data.fields.find((f) => f.id === fieldID);

  const actions = {
    refresh: (view, helpers) => { H = helpers; load(view); },
    more: (view, helpers) => { H = helpers; state(view).want += PAGE; load(view); },
    clear: (view, helpers) => {
      H = helpers;
      const s = state(view);
      // The workspace keeps what stands in an input through a draw, so the inputs of this view are emptied first.
      document.querySelectorAll(`[data-list-view="${CSS.escape(view)}"] [data-filter]`).forEach((input) => { input.value = ''; });
      s.filters = {};
      s.want = PAGE;
      load(view);
    },
    sort: (arg, helpers) => {
      H = helpers;
      const [view, field] = split(arg);
      const s = state(view);
      // Up, then down, then the order of the list itself.
      if (s.sort !== field) { s.sort = field; s.desc = false; } else if (!s.desc) s.desc = true;
      else { s.sort = ''; s.desc = false; }
      load(view);
    },
    addRow: (view, helpers) => { H = helpers; rowForm(view, null); },
    checkRow: review('rows', 'check'),
    takeBackRow: review('rows', 'takeback'),
    checkField: review('fields', 'check'),
    takeBackField: review('fields', 'takeback'),
    addField: (view, helpers) => { H = helpers; fieldForm(view); },
    toggleTrash: (view, helpers) => {
      H = helpers;
      const s = state(view);
      s.showTrash = !s.showTrash;
      s.trash = null;
      s.trashWant = PAGE;
      H.render();
      load(view);
    },
    moreTrash: (view, helpers) => { H = helpers; state(view).trashWant += PAGE; load(view); },
    restoreRow: restore('rows'),
    restoreField: restore('fields'),
    checkTrashRow: checkTrash('rows'),
    checkTrashField: checkTrash('fields'),
    /* Emptying asks in place, and takes what the view showed: the moment of its reading goes with it. */
    emptyTrash: async (view, helpers) => {
      H = helpers;
      const s = state(view);
      if (!s.trash) return;
      if (!s.askingEmpty) { s.askingEmpty = true; H.render(); return; }
      s.askingEmpty = false;
      let error = '';
      try {
        const r = await H.api(`/api/lists/${encodeURIComponent(s.id)}/trash/empty`, { method: 'POST', body: JSON.stringify({ before: s.trash.now }) });
        if (!r.ok) error = await problem(r);
      } catch (e) { error = T.failed; }
      await Promise.all(viewsOf(s.id).map(load));
      if (error) { s.error = error; H.render(); }
    },
    editRow: (arg, helpers) => {
      H = helpers;
      const [view, rowID] = split(arg);
      const row = rowOf(view, rowID);
      if (row) rowForm(view, row);
    },
    /* Delete asks in place: the first click turns it into the question, the second deletes. */
    deleteRow: async (arg, helpers) => {
      H = helpers;
      const [view, rowID] = split(arg);
      const s = state(view);
      if (s.asking !== rowID) { s.asking = rowID; H.render(); return; }
      s.asking = '';
      try {
        const r = await H.api(`/api/lists/${encodeURIComponent(s.id)}/rows/${encodeURIComponent(rowID)}`, { method: 'DELETE' });
        if (!r.ok) { s.error = await problem(r); H.render(); }
        if (r.ok || r.status === 404) reload(s.id);
      } catch (e) { s.error = T.failed; H.render(); }
    },
    renameField: (arg, helpers) => {
      H = helpers;
      const [view, fieldID] = split(arg);
      const field = fieldOf(view, fieldID);
      if (field) renameForm(view, field);
    },
    /* A field moves after another, or first where none is named (T-140). */
    moveField: async (arg, helpers) => {
      H = helpers;
      const [view, fieldID, after] = String(arg).split('/');
      const s = state(view);
      try {
        const r = await H.api(`/api/lists/${encodeURIComponent(s.id)}/fields/${encodeURIComponent(fieldID)}/move`, { method: 'POST', body: JSON.stringify({ after: after || '' }) });
        if (!r.ok) { s.error = await problem(r); H.render(); }
      } catch (e) { s.error = T.failed; H.render(); }
      reload(s.id);
    },
    /* Deleting a field asks in place, as a row does: its values go from every row and every version. A view that
       sorted or filtered by it does so no more. */
    deleteField: async (arg, helpers) => {
      H = helpers;
      const [view, fieldID] = split(arg);
      const s = state(view);
      if (s.askingField !== fieldID) { s.askingField = fieldID; H.render(); return; }
      s.askingField = '';
      try {
        const r = await H.api(`/api/lists/${encodeURIComponent(s.id)}/fields/${encodeURIComponent(fieldID)}`, { method: 'DELETE' });
        if (!r.ok && r.status !== 404) { s.error = await problem(r); H.render(); return; }
      } catch (e) { s.error = T.failed; H.render(); return; }
      for (const v of viewsOf(s.id)) {
        const other = views[v];
        delete other.filters[fieldID];
        if (other.sort === fieldID) { other.sort = ''; other.desc = false; }
      }
      reload(s.id);
    },
  };

  UDModules.register({ id: 'lists', body, mounted, actions });
})();
