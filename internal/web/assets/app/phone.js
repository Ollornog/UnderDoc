// SPDX-License-Identifier: MIT
/* The phone (T-105, variant A of T-10, ADR-16): below 48rem the workspace wears C22's phone form (data-form="phone"):
   screens instead of columns laid over the window, nav1 as a bar at the bottom, menus as sheets from the bottom and a
   round plus for New. Every object, address and action means what it does on the desktop (ADR-17): this file draws the
   head of the screen, the bar, the plus and the sheets, and maps Back and the screens onto the state of demo.js.
   - The screen: S.rail false is the window, else S.phl says nav2 or nav3; S.phc is the collection nav3 shows.
   - A sheet is a context menu (S.ctx) of a kind of its own (ph…), so a click elsewhere and Escape close it as any menu.
   - Sort this list (S.phSort, the container) puts arrows on the rows of that list; Done ends it. */
window.UDPhone = (() => {
  const T = UDI18n.table('phone', {
    empty: 'Empty',
    back: 'Back',
    backHint: 'Back: one level up',
    search: 'Search',
    done: 'Done',
    more: 'More',
    moreHint: 'Width, find, source, comments, metadata, edit',
    newLabel: 'New',
    newHint: 'New: type a note or pick a type',
    openHint: 'The open documents',
    open: (n) => `Open ${n}`,
    allViews: 'All views',
    openDocuments: 'Open documents',
    close: 'Close',
    closeDoc: (name) => `Close ${name}`,
    nothingOpen: 'Nothing is open.',
    openedBefore: 'Opened here before',
    oneWindow: 'A phone has one window. What the desktop keeps as tabs is this list.',
    width: 'Width',
    widths: { slim: 'slim', wide: 'wide', full: 'full' },
    trying: (tried, stored) => `trying ${tried}, stored: ${stored}`,
    metadata: (stored) => `metadata: ${stored}`,
    find: 'Find on this page',
    source: 'Source view',
    comments: 'Comments',
    settings: 'Metadata and settings',
    copyPath: 'Copy path',
    assistant: 'AI assistant',
    read: 'Read',
    edit: 'Edit',
    readOnly: 'Read only',
    noPlace: 'There is no other place it may go.',
    landsTop: 'It lands at the top there. Sort this list puts it in its place.',
    moveTitle: (name) => `Move ${name}`,
    moveTo: (name) => `Move “${name}” to`,
    quickNotes: 'Quick notes',
    note: 'Note',
    notePlaceholder: (where) => `Type a note. It lands in ${where}.`,
    into: 'In',
    where: 'Where it lands',
    save: 'Save',
    pickCollection: 'Pick a collection for the other types.',
    pageMarkdown: 'Page, Markdown',
    moveToItem: 'Move to …',
    sortList: 'Sort this list',
    moveUp: (name) => `Move ${name} up`,
    moveDown: (name) => `Move ${name} down`,
    movedTo: (name) => `Moved to ${name}.`,
    typeFirst: 'Type the note first.',
  });
  const btn =(attrs, ico) => `<button type="button" class="btn" data-variant="ghost" data-size="icon" ${attrs}>${icon(ico)}</button>`;
  const item = (attrs, ico, label) => `<button type="button" role="menuitem" ${attrs}>${icon(ico)}<span>${label}</span></button>`;
  /* Which screen shows. A view of its own starts at its top: nav2, or the field and hits for the search. */
  function screen() {
    if (S.phView !== S.view) { S.phView = S.view; S.phl = S.view === 'search' ? 'n3' : 'n2'; S.phSort = null; }
    if (!S.rail) S.phSort = null;
    return !S.rail ? 'window' : S.phl === 'n3' ? 'nav3' : 'nav2';
  }
  /* The views of nav1 as demo.js draws them (one place for what is switched on, built or greyed out): read from its
     markup, so the bar and the sheet More never disagree with nav1 on the desktop. */
  function views(strip) {
    const t = document.createElement('template'); t.innerHTML = strip;
    let group = '';
    return [...t.content.querySelectorAll('.workspace-label, [data-act="view"]')].flatMap(n => {
      if (n.matches('.workspace-label')) { group = n.textContent.trim(); return []; }
      if (!n.dataset.id) return [];
      const label = n.querySelector(':scope > span:not(.avatar)'), badge = n.querySelector('.badge');
      // What the markup held as text goes back into markup escaped again: a module's name is anybody's text.
      return [{ id: esc(n.dataset.id), name: esc(label ? label.childNodes[0].textContent.trim() : n.textContent.trim()), svg: n.querySelector('svg')?.outerHTML || icon('user'),
        badge: esc(badge ? badge.textContent.trim() : ''), off: n.disabled, title: esc(n.title), group: n.dataset.id === 'profile' ? 'profile' : esc(group) }];
    });
  }
  const BAR = ['workspace', 'files', 'search'];
  const openTabs = () => S.wins.flatMap((w, i) => w.tabs.map((x, k) => ({ x, i, k })).filter(o => o.x.d && D[o.x.d]));
  /* The head of the screen: Back where there is a level above, the title, and the menu of the document, the search or
     Done while a list is sorted. */
  function head(vs) {
    const sc = screen(), t = at(S.focus), doc = t && t.d && D[t.d];
    const name = (vs.find(v => v.id === S.view) || { name: 'UnderDoc' }).name;
    const title = sc === 'window' ? (doc ? doc.n : T.empty) : sc === 'nav3' && S.view === 'workspace' && D[S.phc] ? D[S.phc].n : name;
    const back = sc !== 'nav2' ? btn(`data-act="phback" aria-label="${T.back}" title="${T.backHint}"`, 'back') : '';
    const mid = sc === 'nav3' && S.view === 'search'
      ? `<form role="search"><input class="input" type="search" id="search" value="${esc(S.sq)}" placeholder="${T.search}" aria-label="${T.search}"></form>`
      : `<h2>${title}</h2>`;
    const end = S.phSort ? `<button type="button" class="btn" data-variant="outline" data-size="sm" data-act="phsortdone">${T.done}</button>`
      : sc === 'window' ? (doc ? btn(`data-act="phsheet" data-id="more" aria-haspopup="menu" aria-expanded="${S.ctx?.kind === 'phmore'}" aria-label="${T.more}" title="${T.moreHint}"`, 'more') : '')
      : S.view === 'search' ? '' : btn(`data-act="view" data-id="search" aria-label="${T.search}"`, 'search');
    return `<header class="workspace-top">${back}${mid}${end}</header>`;
  }
  /* The bar at the bottom: three views of nav1, the open documents and the rest of nav1; the plus above it. */
  let lastViews = [];
  function bottom(vs) {
    lastViews = vs;
    const tab = v => `<button type="button" data-act="view" data-id="${v.id}" title="${v.title}"${S.view === v.id && S.rail ? ' aria-current="page"' : ''}${v.off ? ' disabled aria-disabled="true"' : ''}>${v.svg}<span>${v.name}</span></button>`;
    const inBar = vs.filter(v => BAR.includes(v.id)), rest = vs.filter(v => !BAR.includes(v.id)), n = openTabs().length;
    const more = rest.some(v => v.id === S.view) && S.rail;
    const t = at(S.focus), hide = S.phSort || (!S.rail && t && editing(t));
    return `${hide ? '' : `<button type="button" class="btn" data-fab data-act="phsheet" data-id="new" aria-label="${T.newLabel}" title="${T.newHint}">${icon('plus')}</button>`}
      <nav class="tab-bar" aria-label="Nav1">${inBar.map(tab).join('')}<button type="button" data-act="phsheet" data-id="open" aria-haspopup="menu" aria-expanded="${S.ctx?.kind === 'phopen'}" title="${T.openHint}">${icon('win')}<span>${T.open(n)}</span></button><button type="button" data-act="phsheet" data-id="views" aria-haspopup="menu" aria-expanded="${S.ctx?.kind === 'phviews'}"${more ? ' aria-current="page"' : ''} title="${T.allViews}">${icon('more')}<span>${T.more}</span></button></nav>`;
  }
  /* The sheets. */
  function sheet(c) {
    const t = at(S.focus), d = t && t.d && D[t.d], i = S.focus;
    if (c.kind === 'phopen') {
      const open = openTabs(), w = S.wins[S.focus], older = olderOf(w);
      return ctxMenu(T.openDocuments, `<div role="heading">${T.openDocuments}</div>${open.map(o => `<div class="flex items-center">${item(`data-act="sel" data-w="${o.i}" data-t="${o.k}"${o.i === S.focus && o.k === S.wins[o.i].a ? ' aria-current="true"' : ''}`, TYPE[D[o.x.d].t][0], D[o.x.d].n)}${btn(`data-act="close" data-w="${o.i}" data-t="${o.k}" aria-label="${T.closeDoc(D[o.x.d].n)}" title="${T.close}"`, 'x')}</div>`).join('') || hint(T.nothingOpen)}
        ${older.length ? `<hr role="separator"><div role="heading">${T.openedBefore}</div>${older.map(x => item(`data-act="open" data-id="${x}"`, TYPE[D[x].t][0], D[x].n)).join('')}` : ''}
        <section>${hint(T.oneWindow)}</section>`, 0, 0);
    }
    if (c.kind === 'phviews') {
      const vs = lastViews, rest = vs.filter(v => !BAR.includes(v.id));
      let g = '', out = '';
      for (const v of rest) {
        if (v.group !== g) { out += '<hr role="separator">' + (v.group && v.group !== 'profile' ? `<div role="heading">${v.group}</div>` : ''); g = v.group; }
        out += `<button type="button" role="menuitem" data-act="view" data-id="${v.id}"${S.view === v.id ? ' aria-current="true"' : ''}${v.off ? ' disabled aria-disabled="true"' : ''} title="${v.title}">${v.svg}<span>${v.name}</span>${v.badge ? `<span class="badge" data-variant="secondary">${v.badge}</span>` : ''}</button>`;
      }
      return ctxMenu(T.allViews, `<div role="heading">${T.allViews}</div>${out.replace(/^<hr role="separator">/, '')}`, 0, 0);
    }
    if (c.kind === 'phmore' && d) {
      const tried = S.tryW[t.d], w = widthOf(t.d), stored = d.w || 'slim';
      const width = !d.view && !t.src ? `<section class="flex flex-col gap-2"><span class="text-sm">${T.width} <span class="text-muted-foreground text-xs">(${tried ? T.trying(T.widths[tried], T.widths[stored]) : T.metadata(T.widths[stored])})</span></span>${segs('setw', Object.entries(T.widths), w, `data-w="${i}"`, T.width)}</section><hr role="separator">` : '';
      const B = (act, ico, label, extra = '') => item(`data-act="${act}" data-w="${i}" ${extra}`, ico, label);
      return ctxMenu(d.n, `<div role="heading">${d.n}</div>${width}
        ${B('find', 'search', T.find, `aria-pressed="${!!t.find}"`)}
        ${d.doc ? B('src', 'code', T.source, `aria-pressed="${!!t.src}"`) : ''}
        ${cmtShown(t.d) ? B('cmt', 'chat', T.comments, `aria-pressed="${!!t.cmt}"`) : ''}
        ${B('gear', 'info', T.settings, `aria-pressed="${!!t.gear}"`)}
        ${S.favs && starId(t.d) ? B('fav', 'star', isFav(starId(t.d)) ? TX.fav.remove : TX.fav.add, `data-id="${t.d}"`) : ''}
        ${B('copypath', 'link', T.copyPath, `data-t="${S.wins[i].a}"`)}
        ${S.mods.ai ? B('aid', 'ai', T.assistant, `aria-pressed="${!!S.aid}"${off('tool', 'aid')}`) : ''}
        ${d.blocks && d.canEdit ? B('edit', editing(t) ? 'book' : 'pencil', editing(t) ? T.read : T.edit) : d.blocks || d.doc ? `<button type="button" role="menuitem" disabled title="${noEdit(t.d)}">${icon('lock')}<span>${T.readOnly}</span></button>` : ''}`, 0, 0);
    }
    if (c.kind === 'phmove') return moveSheet(c.id);
    if (c.kind === 'phnew') return newSheet();
    return '';
  }
  /* Move to …: where the entry may go, as a list (ADR-17: dragging stays for the desktop). */
  function targets(id) {
    const d = { kind: 'row', ids: [id], id }, out = [], here = contOf(id);
    const walk = (x, path, top) => {
      if (!D[x] || isDeco(x) || x === id || (D[x].t !== 'coll' && D[x].t !== 'folder')) return;
      if (x !== here && canPlace(x) && mayInto(d, x, top)) out.push([x, path ? path + ' › ' + D[x].n : D[x].n]);
      D[x].kids.forEach(k => walk(k, path ? path + ' › ' + D[x].n : D[x].n, false));
    };
    C.filter(c => !c.alias && !c.arch && !isDeco(c.id)).forEach(c => walk(c.id, '', true));
    return out;
  }
  function moveSheet(id) {
    const ts = targets(id);
    return ctxMenu(T.moveTitle(D[id].n), `<div role="heading">${T.moveTo(D[id].n)}</div>${ts.map(([x, label]) => item(`data-act="phmoveto" data-id="${id}" data-to="${x}"`, TYPE[D[x].t][0], label)).join('') || `<section>${hint(T.noPlace)}</section>`}
      <section>${hint(T.landsTop)}</section>`, 0, 0);
  }
  /* New: a note field that has the focus at once, where it lands (Quick notes by default), and the types below. */
  function newSheet() {
    const into = S.into, q = into === 'qn', where = q ? T.quickNotes : (C.find(c => c.id === into) || { n: T.quickNotes }).n;
    const opts = [['qn', T.quickNotes],...C.filter(c => !isDeco(c.id) && !c.alias && !c.arch).map(c => [c.id, c.n])];
    return `<div class="context-menu"><div data-cm-panel role="dialog" aria-label="${T.newLabel}"><div role="heading">${T.newLabel}</div>
      <section class="flex flex-col gap-2"><textarea class="textarea" rows="3" data-phnote data-keep="phnote" placeholder="${esc(T.notePlaceholder(plain(where)))}" aria-label="${T.note}">${esc(S.phNote || '')}</textarea>
      <div class="flex flex-wrap items-center justify-between gap-2"><label class="flex items-center gap-2 text-sm"><span class="text-muted-foreground">${T.into}</span><select class="select" data-size="sm" data-phinto aria-label="${T.where}">${opts.map(([v, n]) => `<option value="${v}"${v === into ? ' selected' : ''}${v === 'qn' && later('tool', 'qn') ? ' disabled' : ''}>${n}</option>`).join('')}</select></label>
      <button type="button" class="btn" data-size="sm" data-act="phsave">${icon('send')}${T.save}</button></div></section><hr role="separator">
      ${q ? `<section>${hint(T.pickCollection)}</section>` : ''}
      ${addTypes().map(k => { const l = q || later('add', k); return `<button type="button" role="menuitem" data-act="newdoc" data-id="${k}"${l ? ' disabled aria-disabled="true"' : ''}>${icon(TYPE[k][0])}<span>${k === 'page' ? T.pageMarkdown : TYPE[k][1]}</span></button>`; }).join('')}</div></div>`;
  }
  /* The menu of a long press gets the two ways that replace dragging. */
  function rowItems(id) {
    const cont = contOf(id), may = !!cont && canPlace(cont);
    return `<hr role="separator">${item(`data-act="phmove" data-id="${id}"${may && targets(id).length ? '' : ' disabled'}`, 'opennew', T.moveToItem)}${item(`data-act="phsort" data-id="${cont || ''}"${may && parentList(id).length > 1 ? '' : ' disabled'}`, 'sort', T.sortList)}`;
  }
  /* Arrows on a row of the list being sorted. */
  function arrows(id) {
    if (!S.phSort || contOf(id) !== S.phSort) return '';
    const L = parentList(id), k = L.indexOf(id);
    return `<span class="flex">${btn(`data-act="phup" data-id="${id}" aria-label="${T.moveUp(D[id].n)}"${k > 0 ? '' : ' disabled'}`, 'up')}${btn(`data-act="phdown" data-id="${id}" aria-label="${T.moveDown(D[id].n)}"${k < L.length - 1 ? '' : ' disabled'}`, 'down')}</span>`;
  }
  /* One step of the arrows: the entry goes before the one above it or after the one below it, the way a drop puts it. */
  function step(id, dir) {
    const L = parentList(id), k = L.indexOf(id), cont = contOf(id);
    if (k < 0 || k + dir < 0 || k + dir >= L.length) return;
    const after = dir < 0 ? (k >= 2 ? L[k - 2] : '') : L[k + 1];
    applyDrop({ kind: 'row', ids: [id], id }, { zone: { key: 'n3' }, p: cont, after });
  }
  /* What the phone does on a click; false lets demo.js handle it as on the desktop. */
  function act(act, a, b, e, ctx0) {
    const t = at(S.focus);
    switch (act) {
      case 'view': S.view = a.id; S.rail = true; S.phView = a.id; S.phl = a.id === 'search' ? 'n3' : 'n2'; S.phSort = null; S.treeTop = 0;
        render(); if (a.id === 'search') { const f = document.getElementById('search'); if (f) f.focus(); } return true;
      case 'coll': S.phc = a.id; S.phl = 'n3'; S.treeTop = 0; return false;
      case 'sec': S.phl = 'n3'; return false;
      case 'sel': S.rail = false; return false;
      case 'close': if (ctx0 && ctx0.kind === 'phopen') S.ctx = ctx0; return false;
      case 'setw': if (ctx0 && ctx0.kind === 'phmore') S.ctx = ctx0; return false;
      case 'phback': {
        const sc = screen();
        if (sc === 'nav3') S.phl = 'n2';
        else if (sc === 'window') {
          const id = t && t.d, top = id && C.some(c => c.id === id) ? id : id && COLL[id] ? COLL[id].id : null;
          if (top) { S.view = 'workspace'; S.phView = 'workspace'; S.phc = top; }
          S.rail = true; S.phl = top || S.view !== 'workspace' ? 'n3' : 'n2';
        }
        S.phSort = null; render(); return true;
      }
      case 'phsheet': S.ctx = { kind: 'ph' + a.id, x: 0, y: 0 }; render();
        if (a.id === 'new') { const f = document.querySelector('[data-phnote]'); if (f) { f.focus(); f.setSelectionRange(f.value.length, f.value.length); } }
        return true;
      case 'phmove': S.ctx = { kind: 'phmove', id: a.id, x: 0, y: 0 }; render(); return true;
      case 'phmoveto': { const to = a.to; applyDrop({ kind: 'row', ids: [a.id], id: a.id }, { zone: { key: 'n3' }, p: to, after: '' }); toast(T.movedTo(plain(D[to].n))); render(); return true; }
      case 'phsort': if (a.id) { S.phSort = a.id; S.rail = true; } render(); return true;
      case 'phsortdone': S.phSort = null; render(); return true;
      case 'phup': case 'phdown': step(a.id, act === 'phup' ? -1 : 1); render(); return true;
      case 'phsave': {
        const v = (S.phNote || '').trim();
        if (!v) { S.ctx = ctx0; render(); toast(T.typeFirst); return true; }
        S.phNote = ''; keepTyped(v); render(); return true;
      }
    }
    return false;
  }
  document.addEventListener('input', e => { if (e.target.matches && e.target.matches('[data-phnote]')) S.phNote = e.target.value; });
  document.addEventListener('change', e => {
    if (!e.target.matches || !e.target.matches('[data-phinto]')) return;
    S.into = e.target.value; S.ctx = { kind: 'phnew', x: 0, y: 0 }; render();
    const f = document.querySelector('[data-phnote]'); if (f) f.focus();
  });
  return { screen, views, head, bottom, sheet, rowItems, arrows, act };
})();
