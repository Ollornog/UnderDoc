/* SPDX-License-Identifier: MIT */
/* The module Bookmarks in the workspace (M-25, T-118, T-119, docs/bookmarks.md). A bookmark opens in a tab with its
   address as a link that leaves for its site in a new tab, never loading anything of it here, and with its address and
   description to change. The gear of a collection, folder or page imports a file of a browser and exports one. */
(function () {
  'use strict';

  const T = UDI18n.table('bookmarks', {
    loading: 'Loading the bookmark…',
    noAddress: 'This bookmark has no address yet.',
    address: 'Address',
    description: 'Description',
    save: 'Save',
    saved: 'Saved.',
    notSaved: 'It could not be saved.',
    title: 'Bookmarks',
    exportAll: 'Export the bookmarks for a browser',
    importAll: 'Import bookmarks from a browser',
    notImported: 'Nothing was imported.',
  });

  const cache = {};       // the bookmarks by their ID, as GET /api/bookmarks/{id} gave them
  const asked = {};       // the IDs already asked for
  const said = {};        // what the last save or import said, by ID
  const web = u => typeof u === 'string' && /^https?:\/\//i.test(u);

  function load(id, H) {
    if (asked[id]) return;
    asked[id] = true;
    H.api('/api/bookmarks/' + encodeURIComponent(id)).then(r => r.ok ? r.json() : null).then(b => {
      if (b) { cache[id] = b; H.render(); }
    });
  }

  function body(d, H) {
    if (d.t !== 'bookmark') return '';
    const b = cache[d.sid];
    if (!b) return '<p data-bookmark-loading>' + T.loading + '</p>';
    const link = web(b.url)
      ? '<p><a data-bookmark-link href="' + H.esc(b.url) + '" target="_blank" rel="noopener noreferrer nofollow" referrerpolicy="no-referrer">' + H.esc(b.url) + '</a></p>'
      : '<p data-bookmark-none>' + T.noAddress + '</p>';
    const note = b.note ? '<p data-bookmark-note>' + H.esc(b.note) + '</p>' : '';
    const key = H.esc(d.sid);
    return '<div data-bookmark="' + key + '">' + link + note +
      '<form data-bookmark-form><label>' + T.address + ' <input type="url" name="url" required maxlength="4096" data-keep id="bm-url-' + key + '" value="' + H.esc(b.url || '') + '"></label>' +
      '<label>' + T.description + ' <textarea name="note" maxlength="4000" data-keep id="bm-note-' + key + '">' + H.esc(b.note || '') + '</textarea></label>' +
      '<button type="submit" class="btn" data-variant="secondary">' + T.save + '</button>' +
      (said[d.sid] ? '<p role="status" data-bookmark-said>' + H.esc(said[d.sid]) + '</p>' : '') + '</form></div>';
  }

  function mounted(el, d, H) {
    if (d.t !== 'bookmark') return;
    load(d.sid, H);
    const form = el.querySelector('[data-bookmark-form]');
    if (!form) return;
    form.addEventListener('submit', e => {
      e.preventDefault();
      const data = new FormData(form);
      H.api('/api/bookmarks/' + encodeURIComponent(d.sid), {method: 'PUT', headers: {'Content-Type': 'application/json'},
        body: JSON.stringify({url: String(data.get('url') || ''), note: String(data.get('note') || '')})})
        .then(r => r.json().then(x => ({ok: r.ok, x})))
        .then(({ok, x}) => {
          if (ok) { cache[d.sid] = x; said[d.sid] = T.saved; } else { said[d.sid] = x && x.error ? UDI18n.said(x.error) : T.notSaved; }
          H.render();
        });
    });
  }

  /* The gear of a place in the documents: export its bookmarks, import a file of a browser below it. */
  function facts(d, H) {
    if (!d.db || !d.sid || !['collection', 'coll', 'folder', 'page'].includes(d.t)) return '';
    const id = H.esc(d.sid);
    return '<section data-bookmarks-facts><h3>' + T.title + '</h3>' +
      '<p><a data-bookmarks-export href="/api/objects/' + encodeURIComponent(d.sid) + '/bookmarks" download="bookmarks.html">' + T.exportAll + '</a></p>' +
      '<label>' + T.importAll + ' <input type="file" accept=".html,.htm,text/html" data-bookmarks-import="' + id + '"></label>' +
      (said['import:' + d.sid] ? '<p role="status" data-bookmarks-said>' + H.esc(said['import:' + d.sid]) + '</p>' : '') + '</section>';
  }

  let helpers = null;
  document.addEventListener('change', e => {
    const input = e.target;
    if (!helpers || !(input instanceof HTMLInputElement) || !input.dataset.bookmarksImport || !input.files || !input.files[0]) return;
    const into = input.dataset.bookmarksImport;
    const form = new FormData();
    form.append('file', input.files[0]);
    helpers.api('/api/objects/' + encodeURIComponent(into) + '/import-bookmarks', {method: 'POST', body: form, headers: {Accept: 'application/json'}})
      .then(r => r.json().then(x => ({ok: r.ok, x})))
      .then(({ok, x}) => {
        if (!ok) { said['import:' + into] = x && x.error ? UDI18n.said(x.error) : T.notImported; helpers.render(); return; }
        // The folder the import made: its tree comes with the page that opens it.
        helpers.open(x.node.id);
      });
  });

  UDModules.register({
    id: 'bookmarks',
    body: (d, H) => { helpers = H; return body(d, H); },
    mounted: (el, d, H) => { helpers = H; mounted(el, d, H); },
    facts: (d, H) => { helpers = H; return facts(d, H); },
  });
})();
