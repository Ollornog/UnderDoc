/* SPDX-License-Identifier: MIT */
/* The register of modules in the browser (ADR-38). It is loaded before every other script of the workspace; the script
   of a module (/assets/m/<id>/script.js, named by the page only while the module is on and not hidden for the person)
   registers what it brings, and the shell (demo.js) reads the register at its few fixed places:

     UDModules.register({
       id: 'cards',                                   // the ID of its module.Module
       kinds: [{id, name, icon}]                      // only for what is no object (an entry of a feed): drawn by
                                                      // body, opened by H.addNode + H.open, not offered by New
       sections(view, H)  -> [{id, name, icon, act}]  // nav2 of one of its views; act: an entry that acts (import, new)
       list(view, sec, H) -> [{node} | {act, arg, name, icon}]  // nav3: objects as nodes of /api/state, or actions
       resources(group, H) -> [{node} | {act, arg, name, icon}]  // the entries of one of its groups in Resources, as
                                                      // list; it runs with every draw of Resources, so it answers
                                                      // from memory: it fetches once and calls H.render()
       body(d, H, view)   -> HTML                     // the window of an object of one of its kinds; view is a key
                                                      // of the tab it is drawn in, so one object open in two windows
                                                      // can keep two states (T-142)
       facts(d, H)        -> HTML                     // its sections in the drawer of the gear
       mounted(el, d, H, view)                        // after every draw, for each window body of one of its kinds:
                                                      // el is that body, d the object, view as for body; wire
                                                      // listeners or charts here
       resolve(sid, H)    -> Promise<{node, view, sec} | null>   // an ID of the module's own (not of /api/state) after
                                                      // a reload: its node, and the view and section it lies in
       badge(view, H)     -> number                   // the count at its entry of nav1 (0: none); from memory, never
                                                      // a fetch, as it runs with every draw
       actions: {name(arg, H)}                        // what data-act="modact" data-id="<module>" data-name="…" runs
     });

   Views and kinds come from the server (/api/state names them for the modules on and not hidden), never from the script:
   a script without its module answers nothing. Scripts of the built-in modules lie in internal/web/modassets/<id>/
   and are loaded the same way as those of plugins, only while the module is on and not hidden. A part of the core that
   draws through the register (such as the inbox) registers with core: true and brings its views itself:
   {id: 'inbox', core: true, views: [{id, name, icon}], ...}; its script is named by the page of the workspace. Views, sections and entries are data, which the shell draws, so a layout
   such as the phone draws the same register its own way. H holds the helpers of the shell: esc, icon, render,
   open(id) (an object by its ID or a key of the workspace; one not loaded yet is opened by its address), addNode(node)
   (a node of /api/state, or of the module itself with an ID of its own such as 'news:<feed>/<entry>', which then opens
   in a tab with its body and is never fetched from /api/doc), api(url, options) (fetch with the headers of the page).
   Every text from the server goes through H.esc. */
(function () {
  'use strict';

  const registered = {};
  let on = [];
  let H = null;

  /* A module script registers itself once; a second registration of the same ID replaces the first. */
  function register(spec) {
    if (!spec || typeof spec.id !== 'string') return;
    registered[spec.id] = spec;
  }

  /* The shell hands the modules of /api/state and its helpers, once the state is read. Only what the server lists as on
     and not hidden counts. */
  function setup(modules, helpers) {
    H = helpers;
    on = (modules || []).filter(m => m.on && !m.hidden);
  }

  const spec = id => registered[id] || null;
  /* The kinds of the objects of the modules on, from the server (stored: they are objects, made through New), then the
     kinds a script brings for what is no object, such as an entry of a feed (stored: false: drawn by body, never made
     through New and never fetched from /api/doc). */
  const live = s => s.core === true || on.some(m => m.id === s.id);
  const kinds = () => {
    const stored = on.flatMap(m => (m.kinds || []).map(k => ({ id: k.id, name: k.name, icon: k.icon || 'page', module: m.id, stored: true })));
    const own = Object.values(registered).filter(s => live(s) && Array.isArray(s.kinds)).flatMap(s => s.kinds
      .filter(k => !stored.some(x => x.id === k.id))
      .map(k => ({ id: String(k.id), name: String(k.name || k.id), icon: k.icon || 'page', module: s.id, stored: false })));
    return stored.concat(own);
  };
  /* The views of the modules on, then those parts of the core bring that register with core: true. */
  const core = () => Object.values(registered).filter(s => s.core === true && Array.isArray(s.views));
  const views = () => on.flatMap(m => (m.views || []).map(v => ({ id: v.id, name: v.name, icon: v.icon || 'list', module: m.id })))
    .concat(core().flatMap(s => s.views.map(v => ({ id: String(v.id), name: String(v.name), icon: v.icon || 'list', module: s.id }))));
  const kind = id => kinds().find(k => k.id === id) || null;
  const view = id => views().find(v => v.id === id) || null;

  /* A hook of the module of a view or kind, with a fallback when the script is not there or throws: a module never
     breaks the shell. after are arguments that come after the helpers. */
  function call(moduleID, name, fallback, ...args) {
    return callWith(moduleID, name, fallback, args, []);
  }
  function callWith(moduleID, name, fallback, args, after) {
    const s = spec(moduleID);
    if (!s || typeof s[name] !== 'function') return fallback;
    try {
      const out = s[name](...args, H, ...after);
      return out === undefined ? fallback : out;
    } catch (e) {
      if (window.console) console.error('module ' + moduleID + ': ' + name, e);
      return fallback;
    }
  }

  function sections(viewID) {
    const v = view(viewID);
    return v ? call(v.module, 'sections', [], viewID) : [];
  }

  function list(viewID, sec) {
    const v = view(viewID);
    return v ? call(v.module, 'list', [], viewID, sec) : [];
  }

  /* The groups modules add to Resources (M-14): those of the modules on that have an entry, as /api/state names them. */
  function groups() {
    return on.flatMap(m => (m.groups || []).map(g => ({ id: g.id, name: g.name, icon: g.icon || 'list', module: m.id, rows: call(m.id, 'resources', [], g.id) })))
      .filter(g => Array.isArray(g.rows) && g.rows.length);
  }

  function body(d, view) {
    const k = kind(d.t);
    return k ? callWith(k.module, 'body', '', [d], [view]) : '';
  }

  /* The sections of the gear: those of the module of the object first, then those of the other modules on. */
  function facts(d) {
    return on.map(m => call(m.id, 'facts', '', d)).join('');
  }

  /* An ID of a module's own, as a reload finds it in the address: the first module on that knows it answers; none, a
     failure or one that takes too long leave it unknown, and the workspace starts as without it. */
  async function resolve(sid) {
    for (const s of Object.values(registered).filter(live)) {
      const late = new Promise(done => setTimeout(done, 5000, null));
      const got = await Promise.race([Promise.resolve(call(s.id, 'resolve', null, sid)).catch(() => null), late]);
      if (got && got.node) return got;
    }
    return null;
  }

  /* The count at the entry of a view in nav1: a whole number above 0, or nothing. */
  function badge(viewID) {
    const v = view(viewID);
    const n = v ? call(v.module, 'badge', 0, viewID) : 0;
    return Number.isInteger(n) && n > 0 ? n : 0;
  }

  /* After a draw: every window body of an object of a kind of a module ([data-mod-body], which names the key of the
     object, and data-mod-view the view of its tab) goes to its module's mounted. */
  function mounted(root, lookup) {
    root.querySelectorAll('[data-mod-body]').forEach(el => {
      const d = lookup(el.dataset.modBody);
      const k = d && kind(d.t);
      if (k) callWith(k.module, 'mounted', undefined, [el, d], [el.dataset.modView]);
    });
  }

  function act(moduleID, name, arg) {
    const s = spec(moduleID);
    if (!s || !s.actions || typeof s.actions[name] !== 'function') return false;
    try { s.actions[name](arg, H); } catch (e) { if (window.console) console.error('module ' + moduleID + ': ' + name, e); }
    return true;
  }

  window.UDModules = { register, setup, kinds, views, kind, view, sections, list, groups, body, facts, resolve, badge, mounted, act };
})();
