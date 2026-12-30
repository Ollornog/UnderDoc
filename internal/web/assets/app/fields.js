// SPDX-License-Identifier: MIT

// The fields of a page (T-65, T-66, docs/network-plans.md, docs/data-pages.md): category, by, plus and status, which the
// tables of ideas and projects on an overview list, the files of a network plan, which its automatic section shows, and
// the search terms, the spellings and abbreviations the page is also found by (T-63).
// This part draws them under the title of a page and lets whoever may change the page set them in its settings. It uses
// the state and helpers of demo.js (D, render, toast, esc, hint), which loads after it and calls it while drawing. Every
// word it shows stands in T, so a translation (T-32) finds them in one place.
window.UDFields = (() => {
  'use strict';

  const T = UDI18n.table('fields', {
    fields: 'Fields',
    hint: 'Short facts of the page: the tables of an overview list category, by, plus and status; the files of a network plan show as its plan. Name a file by its address, such as underdoc:<id>.',
    names: {
      category: 'Category',
      by: 'By',
      plus: 'Plus',
      status: 'Status',
      netplan: 'Network plan (actual)',
      netplan_target: 'Network plan (target)',
      search_terms: 'Search terms',
    },
    terms: 'Other spellings and abbreviations the search finds this page by, apart by commas.',
    save: 'Keep the fields',
    saved: 'Fields kept.',
    invalid: 'A field is one line: category, by and status at most 80 characters, plus a count from 0, a file by its address, at most 20 search terms of at most 80 characters.',
    notAllowed: 'Only who may change this page sets its fields.',
    failed: 'The fields could not be saved.',
  });

  // The fields in the order they show; the files of a plan show in its section, not under the title.
  const KEYS = ['category', 'by', 'plus', 'status', 'netplan', 'netplan_target', 'search_terms'];
  const SHOWN = ['category', 'by', 'plus', 'status'];

  /** head shows the fields of a page under its title, as outline badges with their names in words. */
  function head(d) {
    const f = d && d.db && d.fields;
    if (!f) return '';
    const items = SHOWN.filter((k) => f[k] !== undefined && f[k] !== '').map(
      (k) => `<span class="badge" data-variant="outline" data-field="${k}">${esc(T.names[k])}: ${esc(String(f[k]))}</span>`,
    );
    return items.length ? `<div class="flex flex-wrap gap-1" data-fields>${items.join('')}</div>` : '';
  }

  /** editor is the part of the settings of a page where whoever may change it sets its fields. */
  function editor(key, d, may) {
    if (!d || !d.db || !d.blocks || d.t === 'notes' || !may) return '';
    const f = d.fields || {};
    const inputs = KEYS.map((k) => {
      const v = f[k] === undefined ? '' : [].concat(f[k]).join(', ');
      const type = k === 'plus' ? ' type="number" min="0" step="1"' : ' type="text"';
      // The list of search terms is checked by the server, term by term.
      const max = k === 'plus' || k === 'search_terms' ? '' : ` maxlength="${k.startsWith('netplan') ? 300 : 80}"`;
      const id = `udfield-${k}`;
      const about = k === 'search_terms' ? hint(esc(T.terms)) : '';
      return `<div class="field"><label class="label" for="${id}">${esc(T.names[k])}</label><input class="input" id="${id}" data-size="sm"${type}${max} data-fieldin="${k}" data-keep="udfield:${esc(key)}:${k}" value="${esc(v)}">${about}</div>`;
    }).join('');
    return `<h3>${esc(T.fields)}</h3><div class="grid gap-2" data-fieldform="${esc(key)}">${inputs}<button type="button" class="btn" data-variant="outline" data-size="sm" data-fieldsave="${esc(key)}">${esc(T.save)}</button></div>${hint(esc(T.hint))}`;
  }

  async function save(key) {
    const d = D[key];
    const form = document.querySelector(`[data-fieldform="${CSS.escape(key)}"]`);
    if (!d || !form) return;
    const body = {};
    for (const k of KEYS) {
      const x = form.querySelector(`[data-fieldin="${k}"]`);
      const v = x ? x.value.trim() : '';
      // The list of search terms is always named: the server keeps one that is not, and an emptied input removes it.
      if (k === 'search_terms') {
        body[k] = v.split(',').map((t) => t.trim()).filter(Boolean);
        continue;
      }
      if (v === '') continue;
      body[k] = k === 'plus' ? Number(v) : v;
    }
    if (body.plus !== undefined && !(Number.isInteger(body.plus) && body.plus >= 0)) {
      toast(T.invalid);
      return;
    }
    try {
      const r = await fetch(`/api/pages/${encodeURIComponent(d.sid)}/fields`, {
        method: 'PUT',
        credentials: 'same-origin',
        headers: { 'Content-Type': 'application/json', Accept: 'application/json' },
        body: JSON.stringify(body),
      });
      if (r.status === 400) {
        toast(T.invalid);
        return;
      }
      if (!r.ok) throw new Error(String(r.status));
      const a = await r.json();
      d.fields = Object.keys(a).length ? a : null;
      toast(T.saved);
      // The section of a network plan follows the files: the page is read again.
      d.loaded = false;
      if (typeof loadDoc === 'function') loadDoc(key);
    } catch (e) {
      toast(e.message === '403' ? T.notAllowed : T.failed);
    }
    render();
  }

  document.addEventListener('click', (e) => {
    const b = e.target && e.target.closest && e.target.closest('[data-fieldsave]');
    if (b) save(b.dataset.fieldsave);
  });

  return { T, head, editor };
})();
