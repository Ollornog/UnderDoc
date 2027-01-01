/* SPDX-License-Identifier: MIT */
/* The module Saved searches in the workspace (T-207, ADR-16, ADR-50, docs/search.md). A saved search is an object of the
   tree: it opens in a tab with what it searches for and its hits, which the server finds anew each time with the rights
   of the one who opens it; only the query is kept. The results page of the search saves what is asked there under a
   name in a collection (window.UDSavedSearches.bar, drawn beside Filter), and a saved search opened in the search is
   saved back. Renaming, moving, sharing and deleting are those of every object. */
(function () {
  'use strict';

  const T = UDI18n.table('savedsearches', {
    searchFor: 'What it searches for',
    query: 'Query',
    anyText: 'any text',
    strategy: 'Strategy',
    filter: 'Filter',
    strategies: {exact: 'Exact words', full: 'Full text', meaning: 'Similar meaning'},
    aiCheck: 'AI changes to check',
    archive: 'Also in the archive',
    from: (d) => `from ${d}`,
    to: (d) => `until ${d}`,
    collection: 'a collection',
    author: 'an author',
    note: 'Runs again each time it opens, with your rights: only the query is kept, never a hit.',
    change: 'Change in the search',
    again: 'Run again',
    rename: 'Rename',
    searching: 'Searching…',
    none: 'Nothing found.',
    hits: (n) => `${n} ${n === 1 ? 'hit' : 'hits'}`,
    save: 'Save search',
    saveTo: (t) => `Save to “${t}”`,
    name: 'Name',
    where: 'Collection',
    nowhere: 'There is no collection you may save in.',
    saveNow: 'Save',
    cancel: 'Cancel',
    saved: 'Saved.',
    notSaved: 'It could not be saved.',
    nothingAsked: 'Type words or set a filter first.',
  });

  const searches = {};   // the saved searches by their ID, as GET /api/saved-searches/{id} gave them
  const found = {};      // their hits by their ID, as GET /api/saved-searches/{id}/hits gave them
  const ran = {};        // which view ran which saved search: each tab that opens one runs it again
  let form = null;       // the form of Save search on the results page: {said}, or null while closed
  let from = null;       // the saved search the results page came from: {id, title}
  let said = '';
  /* The helpers of the shell come with the first draw of an object (body, mounted). The results page may draw before
     any, so until then the same helpers stand in: escaping, a fetch with the headers of the page, and the redraw. */
  const escape = s => String(s == null ? '' : s).replace(/[&<>"']/g, c => ({'&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;'})[c]);
  let helpers = {
    esc: escape, icon: () => '',
    api: (url, options) => fetch(url, {credentials: 'same-origin', ...(options || {}), headers: {Accept: 'application/json', ...((options || {}).headers || {})}}),
    render: () => { if (typeof window.render === 'function') window.render(); },
  };

  const json = {'Content-Type': 'application/json'};
  const answer = r => r.json().catch(() => ({})).then(x => ({ok: r.ok, x}));

  function run(id, H) {
    delete found[id];
    Promise.all([
      H.api('/api/saved-searches/' + encodeURIComponent(id)).then(r => r.ok ? r.json() : null),
      H.api('/api/saved-searches/' + encodeURIComponent(id) + '/hits').then(r => r.ok ? r.json() : null),
    ]).then(([s, hits]) => {
      if (s) searches[id] = s;
      found[id] = hits && Array.isArray(hits.hits) ? hits : {hits: [], facets: {}};
      H.render();
    });
  }

  const label = (facets, field, value, fallback) => {
    const f = ((facets || {})[field] || []).find(x => x.value === value);
    return f ? f.label : fallback;
  };

  /* What it searches for is C22's filter bar, a part per section with its values pressed; they are shown, not changed
     here (Change in the search does), so they are disabled: c22.js would toggle a filter bar's buttons otherwise. */
  function bar(q, facets, H) {
    const part = (name, values) => '<section aria-label="' + name + '"><h3>' + name + '</h3><div>' +
      values.map(v => '<button type="button" aria-pressed="true" disabled><span>' + v + '</span></button>').join('') + '</div></section>';
    const filters = [
      ...(q.tags || []).map(t => '#' + H.esc(t)),
      ...(q.type ? [H.esc(q.type)] : []),
      ...(q.collection ? [H.esc(label(facets, 'collection', q.collection, T.collection))] : []),
      ...(q.author ? [H.esc(label(facets, 'author', q.author, T.author))] : []),
      ...(q.from ? [H.esc(T.from(q.from))] : []),
      ...(q.to ? [H.esc(T.to(q.to))] : []),
      ...(q.check ? [T.aiCheck] : []),
      ...(q.archive ? [T.archive] : []),
    ];
    return '<div class="filter-bar" role="group" aria-label="' + T.searchFor + '" data-saved-query>' +
      part(T.query, [q.q ? H.esc(q.q) : T.anyText]) + part(T.strategy, [T.strategies[q.strategy] || T.strategies.full]) +
      (filters.length ? part(T.filter, filters) : '') + '</div>';
  }

  function body(d, H) {
    if (d.t !== 'search') return '';
    const id = d.sid, s = searches[id], hits = found[id];
    if (!s) return '<p data-saved-loading>' + T.searching + '</p>';
    const list = !hits ? '<p class="text-muted-foreground text-sm">' + T.searching + '</p>'
      : hits.hits.length ? '<p class="text-muted-foreground mt-3 mb-1 text-xs" data-saved-count>' + T.hits(hits.hits.length) + '</p><div class="item-group" role="list" data-saved-hits>' +
        hits.hits.map(h => '<a href="#" class="item" data-size="sm" role="listitem" data-ssact="hit" data-hit="' + H.esc(h.id) + '" data-anchor="' + H.esc(h.anchor || '') +
          '" data-heading="' + H.esc(h.heading || '') + '" data-q="' + H.esc(s.query.q || '') + '"><figure>' + H.icon('page') + '</figure><section><h4>' + H.esc(h.n) +
          '</h4><p>' + [h.place, h.heading].filter(Boolean).map(H.esc).join(' › ') + '</p></section></a>').join('') + '</div>'
      : '<p class="text-muted-foreground text-sm" data-saved-none>' + T.none + '</p>';
    const notice = hits && hits.notice ? '<p class="text-muted-foreground text-xs" role="status">' + H.esc(UDI18n.said(hits.notice)) + '</p>' : '';
    return '<div data-saved-search="' + H.esc(id) + '">' + bar(s.query, hits && hits.facets, H) +
      '<p class="text-muted-foreground mt-3 mb-1 text-xs">' + T.note + '</p>' +
      '<div class="flex flex-wrap gap-1"><button type="button" class="btn" data-variant="outline" data-size="sm" data-ssact="change" data-id="' + H.esc(id) + '">' + H.icon('search') + T.change + '</button>' +
      '<button type="button" class="btn" data-variant="ghost" data-size="sm" data-ssact="again" data-id="' + H.esc(id) + '">' + T.again + '</button>' +
      '<button type="button" class="btn" data-variant="ghost" data-size="sm" data-ssact="rename" hidden>' + T.rename + '</button></div>' +
      notice + list + '</div>';
  }

  /* Each tab that opens a saved search runs it, and the same tab does again when it opens another one in between. */
  function mounted(el, d, H, view) {
    if (d.t !== 'search') return;
    // Rename is offered to who may change it only; the body does not know its key in the tree, its frame does.
    const rename = el.querySelector('[data-ssact="rename"]');
    if (rename && typeof udSearch !== 'undefined') rename.hidden = !udSearch.mayRename(el.dataset.modBody);
    const key = String(view);
    if (ran[key] === d.sid) return;
    ran[key] = d.sid;
    run(d.sid, H);
  }

  /* Beside Filter on the results page: Save search, with a name and a collection; Save to … where it came from a saved
     search. */
  function saveBar(asked) {
    const H = helpers;
    if (!H) return '';
    const some = asked.q || asked.type || asked.collection || asked.author || asked.from || asked.to || asked.tags.length || asked.check;
    const back = from && some ? '<button type="button" class="btn" data-variant="outline" data-size="xs" data-ssact="update">' + H.esc(T.saveTo((typeof udSearch !== 'undefined' && udSearch.titleOf(from.id)) || from.title)) + '</button>' : '';
    const status = said ? '<span class="text-muted-foreground text-xs" role="status" data-saved-said>' + H.esc(said) + '</span>' : '';
    if (!form) {
      return '<button type="button" class="btn" data-variant="outline" data-size="xs" data-ssact="open" aria-expanded="false"' + (some ? '' : ' disabled title="' + T.nothingAsked + '"') + '>' +
        H.icon('plus') + T.save + '</button>' + back + status;
    }
    const places = typeof udSearch !== 'undefined' ? udSearch.places() : [];
    if (!places.length) return '<span class="text-muted-foreground text-xs" role="status">' + T.nowhere + '</span>';
    return '<form class="flex flex-wrap items-center gap-1" data-saved-form>' +
      '<input class="input w-48" data-size="sm" name="title" id="saved-search-name" data-keep required maxlength="200" aria-label="' + T.name + '" placeholder="' + T.name + '" value="' + H.esc(form.title || '') + '">' +
      '<select class="select" data-size="sm" name="place" id="saved-search-place" data-keep aria-label="' + T.where + '">' +
      places.map(p => '<option value="' + H.esc(p.key) + '"' + (form.place === p.key ? ' selected' : '') + '>' + H.esc(p.name) + '</option>').join('') + '</select>' +
      '<button type="submit" class="btn" data-size="xs">' + T.saveNow + '</button>' +
      '<button type="button" class="btn" data-variant="ghost" data-size="xs" data-ssact="close">' + T.cancel + '</button>' + status + '</form>';
  }

  function save(f) {
    const H = helpers, asked = udSearch.current(), key = f.place.value, place = udSearch.places().find(p => p.key === key);
    if (!place) return;
    form.title = f.title.value;
    H.api('/api/saved-searches', {method: 'POST', headers: json, body: JSON.stringify({parent: place.id, title: f.title.value.trim(), query: asked})})
      .then(answer).then(({ok, x}) => {
        if (!ok) { said = x && x.error ? UDI18n.said(x.error) : T.notSaved; H.render(); return; }
        searches[x.id] = x;
        form = null; said = T.saved; from = {id: x.id, title: x.title};
        udSearch.placed({id: x.id, title: x.title, kind: 'search'}, key);
      });
  }

  function update() {
    const H = helpers, was = from;
    H.api('/api/saved-searches/' + encodeURIComponent(was.id), {method: 'PUT', headers: json, body: JSON.stringify({query: udSearch.current()})})
      .then(answer).then(({ok, x}) => {
        if (ok) { searches[was.id] = x; delete found[was.id]; Object.keys(ran).forEach(k => { if (ran[k] === was.id) delete ran[k]; }); said = T.saved; }
        else said = x && x.error ? UDI18n.said(x.error) : T.notSaved;
        H.render();
      });
  }

  document.addEventListener('click', e => {
    const a = e.target.closest && e.target.closest('[data-ssact]');
    if (!a || !helpers) return;
    e.preventDefault();
    e.stopPropagation();
    switch (a.dataset.ssact) {
      case 'open': form = {title: '', place: ''}; said = ''; helpers.render(); { const n = document.getElementById('saved-search-name'); if (n) n.focus(); } return;
      case 'close': form = null; said = ''; helpers.render(); return;
      case 'update': if (from) update(); return;
      case 'again': run(a.dataset.id, helpers); return;
      // The name is written in the tree, where every object is renamed (search.js renameAt, PATCH /api/objects).
      case 'rename': {
        const body = a.closest('[data-mod-body]');
        if (body && typeof udSearch !== 'undefined') udSearch.renameAt(body.dataset.modBody);
        return;
      }
      case 'change': {
        const s = searches[a.dataset.id];
        if (!s) return;
        from = {id: s.id, title: s.title}; form = null; said = '';
        udSearch.apply(s.query);
        return;
      }
      case 'hit': udSearch.openHit(a.dataset.hit, a.dataset.anchor, a.dataset.heading, '', a.dataset.q); return;
    }
  }, true);
  document.addEventListener('submit', e => {
    const f = e.target;
    if (!(f instanceof HTMLFormElement) || !f.matches('[data-saved-form]')) return;
    e.preventDefault();
    e.stopPropagation();
    save(f);
  }, true);
  document.addEventListener('change', e => {
    const x = e.target;
    if (form && x && x.id === 'saved-search-place') { form.place = x.value; e.stopPropagation(); }
  }, true);

  window.UDSavedSearches = {bar: saveBar};

  UDModules.register({
    id: 'saved-searches',
    body: (d, H) => { helpers = H; return body(d, H); },
    mounted: (el, d, H, view) => { helpers = H; mounted(el, d, H, view); },
    facts: (d, H) => { helpers = H; return ''; },
  });
})();
