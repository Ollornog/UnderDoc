// SPDX-License-Identifier: MIT

// Native lists (T-108, docs/lists.md): the grid in the window of a list. Its rows come a page at a time from
// /api/lists/{id}, sorted and filtered by the server. A row is added and edited in a form in a dialog, which lies outside
// the workspace, so a redraw of it loses nothing typed. Whoever may not change the list (canWrite of the answer) gets no
// way to. A row or field an agent added or changed shows the hint of AI in words, and whoever may check (canCheck) marks
// it Checked or takes it back, one at a time (T-129). It reaches the shell only through the register (ADR-38). Every
// word it shows stands in T.
(() => {
  'use strict';

  const T = {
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
  };
  const TYPES = [['text', 'Text'], ['number', 'Number'], ['date', 'Date'], ['checkbox', 'Check box'], ['rating', 'Rating 0 to 10'],
    ['select', 'One choice'], ['multiselect', 'Several choices'], ['person', 'Person']];
  const PAGE = 500;

  const lists = {}; // by the ID of the object
  let people = null; // by account ID; null: not asked
  let H = null;

  const state = (id) => (lists[id] = lists[id] || { sort: '', desc: false, filters: {}, want: PAGE, data: null, seq: 0, error: '', asking: '' });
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

  /* load reads the rows the state wants, page by page. Only the answers of the newest request count, so a slow one never
     overwrites a newer order or filter. */
  async function load(id) {
    const s = state(id);
    // A question to delete ends with the next order, filter or refresh.
    s.asking = '';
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
      s.data = data;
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
    try { const j = await r.json(); return r.status === 400 && j.error ? j.error : T.failed; } catch (e) { return T.failed; }
  }

  const button = (id, name, label, arg, more) =>
    `<button type="button" class="btn" data-size="sm"${more || ''} data-act="modact" data-id="lists" data-name="${name}" data-arg="${attr(arg === undefined ? id : arg)}">${H.esc(label)}</button>`;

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

  function filterInput(id, s, field) {
    const value = s.filters[field.id] || '';
    const common = `data-filter="${attr(field.id)}" data-keep="list-filter-${attr(id)}-${attr(field.id)}" aria-label="${attr(T.filter(field.name))}"`;
    let choices = null;
    if (field.type === 'checkbox') choices = [['true', T.yes], ['false', T.no]];
    if (field.type === 'select' || field.type === 'multiselect') choices = (field.choices || []).map((c) => [c, c]);
    if (field.type === 'person') choices = peopleOptions();
    if (choices) return `<select class="select" data-size="sm" ${common}>${options([['', T.any], ...choices], value)}</select>`;
    const type = field.type === 'number' || field.type === 'rating' ? 'number' : field.type === 'date' ? 'date' : 'text';
    return `<input class="input" data-size="sm" type="${type}"${type === 'number' ? ' step="any"' : ''} value="${attr(value)}" ${common}>`;
  }

  const moment = (iso) => (iso ? new Date(iso).toLocaleString() : '');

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
  const rowHint = (id, s, fields, r) => hint(id, s, r.ai, 'Row', `${id}/${r.id}`, beforeOf(fields, r.ai));

  function table(id, s) {
    const { fields, rows, canWrite } = s.data;
    const markCol = canWrite || rows.some((r) => r.ai);
    const arrow = (f) => (s.sort !== f.id ? '' : s.desc ? ' ▼' : ' ▲');
    const head = fields.map((f) => `<th aria-sort="${s.sort !== f.id ? 'none' : s.desc ? 'descending' : 'ascending'}">` +
      `<button type="button" class="btn" data-variant="ghost" data-size="xs" title="${attr(T.sortBy(f.name))}" data-act="modact" data-id="lists" data-name="sort" data-arg="${attr(`${id}/${f.id}`)}">${H.esc(f.name + arrow(f))}</button>` +
      hint(id, s, f.ai, 'Field', `${id}/${f.id}`, f.ai && !f.ai.added && f.ai.name !== f.name ? T.aiField(f.ai.name) : '') + '</th>').join('');
    const filters = fields.map((f) => `<th>${filterInput(id, s, f)}</th>`).join('');
    const body = rows.map((row) => `<tr class="align-middle" data-row="${attr(row.id)}">${fields.map((f) => `<td class="align-middle" data-field="${attr(f.id)}">${H.esc(shown(f, row.values[f.id]))}</td>`).join('')}` +
      (markCol ? `<td><div class="grid gap-1">${canWrite ? `<div class="flex gap-1">${button(id, 'editRow', T.edit, `${id}/${row.id}`, ' data-variant="ghost"')}` +
        `${button(id, 'deleteRow', s.asking === row.id ? T.reallyDel : T.del, `${id}/${row.id}`, ` data-variant="${s.asking === row.id ? 'destructive' : 'ghost'}"`)}</div>` : ''}` +
        `${rowHint(id, s, fields, row)}</div></td>` : '') +
      '</tr>').join('');
    return `<div class="table-container"><table class="table"><thead><tr>${head}${markCol ? '<th></th>' : ''}</tr>` +
      `<tr>${filters}${markCol ? '<th></th>' : ''}</tr></thead><tbody>${body}</tbody></table></div>`;
  }

  function body(d, helpers) {
    H = helpers;
    const id = d.sid;
    const s = state(id);
    const error = s.error ? `<p class="text-destructive text-sm" role="status" data-list-error>${H.esc(s.error)}</p>` : '';
    if (!s.data) return `<div data-list="${attr(id)}">${error || `<p class="text-muted-foreground text-sm" role="status">${H.esc(T.loading)}</p>`}${s.error ? button(id, 'refresh', T.refresh, undefined, ' data-variant="outline"') : ''}</div>`;
    const { fields, rows, total, canWrite } = s.data;
    const filtered = Object.values(s.filters).some((v) => v !== '');
    const bar = `<div class="flex flex-wrap items-center gap-2">` +
      (canWrite && fields.length ? button(id, 'addRow', T.addRow) : '') +
      (canWrite ? button(id, 'addField', T.addField, undefined, ' data-variant="outline"') : '') +
      button(id, 'refresh', T.refresh, undefined, ' data-variant="ghost"') +
      (filtered ? button(id, 'clear', T.clear, undefined, ' data-variant="ghost"') : '') +
      `<span class="text-muted-foreground text-sm" data-list-count>${H.esc(T.count(rows.length, total))}</span>` +
      (s.data.marked ? `<span class="badge" data-variant="outline" data-list-marked>✦ ${H.esc(T.marked(s.data.marked))}</span>` : '') + '</div>';
    const empty = !fields.length ? T.noFields : !rows.length ? T.noRows : '';
    return `<div class="grid gap-2" data-list="${attr(id)}">${bar}${error}${fields.length ? table(id, s) : ''}` +
      (empty ? `<p class="text-muted-foreground text-sm">${H.esc(empty)}</p>` : '') +
      (rows.length < total ? button(id, 'more', T.more, undefined, ' data-variant="outline"') : '') + '</div>';
  }

  /* mounted asks for the rows once and wires the filters: every draw brings new elements. */
  function mounted(el, d, helpers) {
    H = helpers;
    const id = d.sid;
    const s = state(id);
    if (people === null) loadPeople();
    if (!s.data && !s.error && !s.seq) load(id);
    el.querySelectorAll('[data-filter]').forEach((input) => {
      const apply = () => {
        if ((s.filters[input.dataset.filter] || '') === input.value) return;
        s.filters[input.dataset.filter] = input.value;
        s.want = PAGE;
        load(id);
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

  /* openForm shows a form in the dialog; send answers with the response of the server, or null when nothing is to be
     sent. After a change the rows are read again: the row may no longer fit the order or the filters. */
  function openForm(id, title, content, send) {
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
          if (r.status === 409) load(id);
          else submit.disabled = false;
          return;
        }
        d.close();
        if (r) load(id);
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

  function rowForm(id, row) {
    const { fields } = state(id).data;
    const content = fields.map((f, n) => control(f, row ? row.values[f.id] : undefined, n)).join('');
    openForm(id, row ? T.editRow : T.addRow, content, (form) => {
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

  function fieldForm(id) {
    const content = `<div class="field"><label class="label" for="udlists-name">${H.esc(T.name)}</label><input class="input" id="udlists-name" data-field-name required maxlength="100"></div>` +
      `<div class="field"><label class="label" for="udlists-type">${H.esc(T.type)}</label><select class="select" id="udlists-type" data-field-type>${options(TYPES, 'text')}</select></div>` +
      `<div class="field"><label class="label" for="udlists-choices">${H.esc(T.choices)}</label><input class="input" id="udlists-choices" data-field-choices><p class="text-muted-foreground text-sm">${H.esc(T.choicesHint)}</p></div>`;
    openForm(id, T.addField, content, (form) => {
      const type = form.querySelector('[data-field-type]').value;
      const field = { name: form.querySelector('[data-field-name]').value.trim(), type };
      if (type === 'select' || type === 'multiselect') field.choices = form.querySelector('[data-field-choices]').value.split(',').map((c) => c.trim()).filter(Boolean);
      return H.api(`/api/lists/${encodeURIComponent(id)}/fields`, { method: 'POST', body: JSON.stringify(field) });
    });
  }

  const split = (arg) => { const at = String(arg).lastIndexOf('/'); return [arg.slice(0, at), arg.slice(at + 1)]; };

  /* review sends a check or a taking back of the change of agents a person saw ({"version": n}); the list is read again
     either way, so a change that went on meanwhile shows anew. */
  const review = (what, kind) => async (arg, helpers) => {
    H = helpers;
    const [rest, version] = split(arg);
    const [id, item] = split(rest);
    let error = '';
    try {
      const r = await H.api(`/api/lists/${encodeURIComponent(id)}/${what}/${encodeURIComponent(item)}/${kind}`, { method: 'POST', body: JSON.stringify({ version: Number(version) }) });
      if (!r.ok) error = await problem(r, true);
    } catch (e) { error = T.failed; }
    await load(id);
    if (error) { state(id).error = error; H.render(); }
  };
  const rowOf = (id, rowID) => state(id).data.rows.find((r) => r.id === rowID);

  const actions = {
    refresh: (id, helpers) => { H = helpers; load(id); },
    more: (id, helpers) => { H = helpers; state(id).want += PAGE; load(id); },
    clear: (id, helpers) => {
      H = helpers;
      const s = state(id);
      // The workspace keeps what stands in an input through a draw, so the inputs are emptied first.
      document.querySelectorAll(`[data-list="${CSS.escape(id)}"] [data-filter]`).forEach((input) => { input.value = ''; });
      s.filters = {};
      s.want = PAGE;
      load(id);
    },
    sort: (arg, helpers) => {
      H = helpers;
      const [id, field] = split(arg);
      const s = state(id);
      // Up, then down, then the order of the list itself.
      if (s.sort !== field) { s.sort = field; s.desc = false; } else if (!s.desc) s.desc = true;
      else { s.sort = ''; s.desc = false; }
      load(id);
    },
    addRow: (id, helpers) => { H = helpers; rowForm(id, null); },
    checkRow: review('rows', 'check'),
    takeBackRow: review('rows', 'takeback'),
    checkField: review('fields', 'check'),
    takeBackField: review('fields', 'takeback'),
    addField: (id, helpers) => { H = helpers; fieldForm(id); },
    editRow: (arg, helpers) => {
      H = helpers;
      const [id, rowID] = split(arg);
      const row = rowOf(id, rowID);
      if (row) rowForm(id, row);
    },
    /* Delete asks in place: the first click turns it into the question, the second deletes. */
    deleteRow: async (arg, helpers) => {
      H = helpers;
      const [id, rowID] = split(arg);
      const s = state(id);
      if (s.asking !== rowID) { s.asking = rowID; H.render(); return; }
      s.asking = '';
      try {
        const r = await H.api(`/api/lists/${encodeURIComponent(id)}/rows/${encodeURIComponent(rowID)}`, { method: 'DELETE' });
        if (!r.ok) { s.error = await problem(r); H.render(); }
        if (r.ok || r.status === 404) load(id);
      } catch (e) { s.error = T.failed; H.render(); }
    },
  };

  UDModules.register({ id: 'lists', body, mounted, actions });
})();
