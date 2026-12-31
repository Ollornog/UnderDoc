// SPDX-License-Identifier: MIT

// The fields of a page (T-65, T-66, T-194, docs/network-plans.md, docs/data-pages.md): category, by, plus and status,
// which the tables of ideas and projects on an overview list, owner, progress and next step, who does what, the files of
// a network plan, which its automatic section shows, and the search terms, the spellings and abbreviations the page is
// also found by (T-63).
// This part draws them under the title of a page and lets whoever may change the page set them in its settings. It uses
// the state and helpers of demo.js (D, render, toast, esc, hint), which loads after it and calls it while drawing. Every
// word it shows stands in T, so a translation (T-32) finds them in one place.
window.UDFields = (() => {
  'use strict';

  const T = UDI18n.table('fields', {
    fields: 'Fields',
    hint: 'Short facts of the page: the tables of an overview list category, by, plus and status; owner, progress and next step say who does what, for a data block of pages; the files of a network plan show as its plan. Name a file by its address, such as underdoc:<id>.',
    names: {
      category: 'Category',
      by: 'By',
      plus: 'Plus',
      status: 'Status',
      owner: 'Owner',
      progress: 'Progress',
      next_step: 'Next step',
      netplan: 'Network plan (actual)',
      netplan_target: 'Network plan (target)',
      lists: 'Tables of',
      lists_sort: 'Order of the tables',
      search_terms: 'Search terms',
    },
    people: 'The short names of the people who back the page, apart by commas; each counts once.',
    lists: 'here for the pages below the folder of this overview, or a folder by its address; empty shows no tables.',
    order: 'Columns apart by commas, the first deciding first: status=open puts those first, -plus most backed first, title.',
    terms: 'Other spellings and abbreviations the search finds this page by, apart by commas.',
    save: 'Keep the fields',
    saved: 'Fields kept.',
    invalid: 'A field is one line: category, by, status and owner at most 80 characters, progress at most 200, the next step at most 500, plus at most 500 names, a file or folder by its address, an order of at most 5 columns, at most 20 search terms of at most 80 characters.',
    notAllowed: 'Only who may change this page sets its fields.',
    failed: 'The fields could not be saved.',
  });

  // The fields in the order they show; the files of a plan show in its section, not under the title. Lists and its
  // order belong to an overview or a register, which shows the tables (B-19).
  // The next step shows as a line of its own under the badges: it may be a sentence.
  const KEYS = ['category', 'by', 'plus', 'status', 'owner', 'progress', 'next_step', 'netplan', 'netplan_target', 'lists', 'lists_sort', 'search_terms'];
  const SHOWN = ['category', 'by', 'plus', 'status', 'owner', 'progress'];
  const LONG = { progress: 200, next_step: 500 };
  const LISTS = ['lists', 'lists_sort'];
  // Lists of words, apart by commas; the server checks them word by word.
  const LISTED = ['plus', 'search_terms'];
  const ABOUT = { plus: 'people', lists: 'lists', lists_sort: 'order', search_terms: 'terms' };

  /** shown is the text of a field under the title: plus as how many back the page, and who. */
  function shown(k, v) {
    if (k === 'plus') return `${v.length} (${v.join(', ')})`;
    return String(v);
  }

  /** head shows the fields of a page under its title, as outline badges with their names in words. */
  function head(d) {
    const f = d && d.db && d.fields;
    if (!f) return '';
    const items = SHOWN.filter((k) => f[k] !== undefined && f[k] !== '' && !(Array.isArray(f[k]) && !f[k].length)).map(
      (k) => `<span class="badge" data-variant="outline" data-field="${k}">${esc(T.names[k])}: ${esc(shown(k, f[k]))}</span>`,
    );
    if (f.next_step) {
      items.push(`<p class="w-full text-sm" data-field="next_step">${esc(T.names.next_step)}: ${esc(f.next_step)}</p>`);
    }
    return items.length ? `<div class="flex flex-wrap gap-1" data-fields>${items.join('')}</div>` : '';
  }

  /** editor is the part of the settings of a page where whoever may change it sets its fields. */
  function editor(key, d, may) {
    if (!d || !d.db || !d.blocks || d.t === 'notes' || !may) return '';
    const f = d.fields || {};
    const tables = d.kind === 'overview' || d.kind === 'register';
    const inputs = KEYS.filter((k) => tables || !LISTS.includes(k) || f[k]).map((k) => {
      const v = f[k] === undefined ? '' : [].concat(f[k]).join(', ');
      const max = LISTED.includes(k) ? '' : ` maxlength="${LONG[k] || (k.startsWith('netplan') || LISTS.includes(k) ? 300 : 80)}"`;
      const id = `udfield-${k}`;
      const about = ABOUT[k] ? hint(esc(T[ABOUT[k]])) : '';
      const type = ' type="text"';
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
      // The people of plus as a team wiki writes them, in square brackets or not.
      body[k] = k === 'plus' ? v.replace(/^\[(.*)\]$/, '$1').split(',').map((t) => t.trim()).filter(Boolean) : v;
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
