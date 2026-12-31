/* SPDX-License-Identifier: MIT */
/* The module News in the workspace (M-26, T-121, docs/news.md): the view News lists the person's feeds in nav2 and the
   entries of one in nav3; an entry opens in a tab as text, with a link to its site that opens in a new tab, and counts
   as read once opened. Nothing of a feed's site is loaded here: the server fetched the feed, the page shows its text. */
(function () {
  'use strict';

  const T = UDI18n.table('news', {
    subscribeFeed: 'Subscribe to a feed',
    untitled: 'Untitled',
    entry: 'Entry',
    markAll: 'Mark all as read',
    unsubscribe: 'Unsubscribe',
    unsubscribeAgain: 'Click again to unsubscribe, with its entries',
    address: 'Address of the feed',
    titleField: 'Title (optional)',
    subscribe: 'Subscribe',
    gone: 'This entry is no longer there.',
    openSite: 'Open on its site',
    unread: 'Mark as unread',
    subscribed: 'Subscribed. The server fetches it within a minute.',
    failed: 'It could not be subscribed.',
  });

  let subs = null, asked = false;
  const entries = {};      // the entries of each feed by its ID, as GET /api/feeds/{feed}/entries gave them
  const loading = {};
  let said = '';
  const leaving = {};      // feeds whose Unsubscribe was clicked once: the second click ends them (no confirm(), as in C22)
  const web = u => typeof u === 'string' && /^https?:\/\//i.test(u);
  const FORM = 'news:subscribe';

  function loadFeeds(H) {
    asked = true;
    H.api('/api/feeds').then(r => r.ok ? r.json() : []).then(x => { subs = Array.isArray(x) ? x : []; H.render(); });
  }

  function loadEntries(feed, H) {
    if (loading[feed]) return;
    loading[feed] = true;
    H.api('/api/feeds/' + encodeURIComponent(feed) + '/entries').then(r => r.ok ? r.json() : [])
      .then(x => { entries[feed] = Array.isArray(x) ? x : []; H.render(); })
      .finally(() => { loading[feed] = false; });
  }

  /* The key of an entry in the workspace, news:<feed>/<entry>: the feed has no slash, the entry may. */
  const keyOf = (feed, entry) => 'news:' + feed + '/' + entry;
  function parse(sid) {
    if (typeof sid !== 'string' || !sid.startsWith('news:')) return null;
    const rest = sid.slice(5), i = rest.indexOf('/');
    return i < 0 ? null : {feed: rest.slice(0, i), entry: rest.slice(i + 1)};
  }
  const find = p => p && (entries[p.feed] || []).find(e => e.id === p.entry);

  function sections(view, H) {
    if (!asked) loadFeeds(H);
    return (subs || []).map(s => ({id: s.id, name: s.title + (s.unread ? ' (' + s.unread + ')' : ''), icon: s.problem ? 'info' : 'list'}))
      .concat([{id: 'subscribe', name: T.subscribeFeed, icon: 'plus', act: 1}]);
  }

  function list(view, sec, H) {
    if (sec === 'subscribe' || !sec) return [{act: 'subscribe', name: T.subscribeFeed, icon: 'plus'}];
    const s = (subs || []).find(x => x.id === sec);
    if (!s) return [];
    if (!entries[sec]) { loadEntries(sec, H); return []; }
    const rows = entries[sec].map(e => ({node: {id: keyOf(sec, e.id), t: 'feedentry', n: (e.read ? '' : '• ') + (e.title || e.link || T.untitled)}}));
    return rows.concat([
      {act: 'allread', arg: sec, name: T.markAll, icon: 'list'},
      {act: 'unsubscribe', arg: sec, name: leaving[sec] ? T.unsubscribeAgain : T.unsubscribe, icon: 'x'},
    ]);
  }

  function body(d, H) {
    if (d.t === 'feedform') {
      return '<form data-feed-form><label>' + H.esc(T.address) + ' <input type="url" name="url" required maxlength="4096" data-keep id="feed-url"></label>' +
        '<label>' + H.esc(T.titleField) + ' <input type="text" name="title" maxlength="200" data-keep id="feed-title"></label>' +
        '<button type="submit" class="btn" data-variant="primary">' + H.esc(T.subscribe) + '</button>' +
        (said ? '<p role="status" data-feed-said>' + H.esc(said) + '</p>' : '') + '</form>';
    }
    if (d.t !== 'feedentry') return '';
    const e = find(parse(d.sid));
    if (!e) return '<p data-feed-gone>' + H.esc(T.gone) + '</p>';
    const when = e.published ? new Date(e.published) : null;
    return '<article data-feed-entry><p><time datetime="' + H.esc(e.published || '') + '">' + H.esc(when && !isNaN(when) ? when.toLocaleString(UDI18n.locale) : '') + '</time></p>' +
      (e.summary ? '<p data-feed-summary>' + H.esc(e.summary) + '</p>' : '') +
      (web(e.link) ? '<p><a data-feed-link href="' + H.esc(e.link) + '" target="_blank" rel="noopener noreferrer nofollow" referrerpolicy="no-referrer">' + H.esc(T.openSite) + '</a></p>' : '') +
      '<p><button type="button" class="btn" data-variant="secondary" data-feed-unread>' + H.esc(T.unread) + '</button></p></article>';
  }

  /* The key of an entry or of the form after a reload (T-146). The most entries the server keeps of a feed, not only
     the newest hundred, so an older one is found too. */
  function resolve(sid, H) {
    if (sid === FORM) return Promise.resolve({node: {id: FORM, t: 'feedform', n: T.subscribeFeed}, view: 'news', sec: 'subscribe'});
    const p = parse(sid);
    if (!p) return null;
    return H.api('/api/feeds/' + encodeURIComponent(p.feed) + '/entries?limit=100000').then(r => r.ok ? r.json() : null).then(x => {
      if (!Array.isArray(x)) return null;
      entries[p.feed] = x;
      const e = find(p);
      return e ? {node: {id: sid, t: 'feedentry', n: e.title || e.link || T.untitled}, view: 'news', sec: p.feed} : null;
    });
  }

  function mark(feed, ids, all, read, H) {
    return H.api('/api/feeds/' + encodeURIComponent(feed) + '/read', {method: 'POST', body: JSON.stringify({entries: ids, all, read})})
      .then(r => {
        if (!r.ok) return;
        (entries[feed] || []).forEach(e => { if (all || ids.includes(e.id)) e.read = read; });
        const s = (subs || []).find(x => x.id === feed);
        if (s) s.unread = (entries[feed] || []).filter(e => !e.read).length;
        H.render();
      });
  }

  function mounted(el, d, H) {
    if (d.t === 'feedform') {
      const form = el.querySelector('[data-feed-form]');
      if (form) form.addEventListener('submit', e => {
        e.preventDefault();
        const data = new FormData(form);
        H.api('/api/feeds', {method: 'POST', body: JSON.stringify({url: String(data.get('url') || ''), title: String(data.get('title') || '')})})
          .then(r => r.json().then(x => ({ok: r.ok, x})))
          .then(({ok, x}) => {
            said = ok ? T.subscribed : (x && x.error ? UDI18n.said(x.error) : T.failed);
            if (ok) form.reset();
            loadFeeds(H);
          });
      });
      return;
    }
    if (d.t !== 'feedentry') return;
    const p = parse(d.sid), e = find(p);
    if (!e) return;
    if (!e.read && !e.opened) { e.opened = true; mark(p.feed, [e.id], false, true, H); }
    const again = el.querySelector('[data-feed-unread]');
    if (again) again.addEventListener('click', () => mark(p.feed, [e.id], false, false, H));
  }

  UDModules.register({
    id: 'news',
    kinds: [{id: 'feedentry', name: T.entry, icon: 'list'}, {id: 'feedform', name: T.subscribeFeed, icon: 'plus'}],
    sections,
    list,
    body,
    mounted,
    resolve,
    badge: () => (subs || []).reduce((n, s) => n + (s.unread || 0), 0),
    actions: {
      subscribe: (arg, H) => { said = ''; H.open(H.addNode({id: FORM, t: 'feedform', n: T.subscribeFeed})); },
      allread: (feed, H) => { if (entries[feed]) mark(feed, [], true, true, H); },
      unsubscribe: (feed, H) => {
        if (!leaving[feed]) { leaving[feed] = true; H.render(); return; }
        delete leaving[feed];
        H.api('/api/feeds/' + encodeURIComponent(feed), {method: 'DELETE'}).then(r => { if (r.ok) { delete entries[feed]; loadFeeds(H); } });
      },
    },
  });
})();
