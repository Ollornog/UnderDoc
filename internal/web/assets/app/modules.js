/* SPDX-License-Identifier: MIT */
/* The register of modules in the browser (ADR-38). It is loaded before every other script of the workspace; the script
   of a module (/assets/m/<id>/script.js, named by the page only while the module is on and not hidden for the person)
   registers what it brings, and the shell (demo.js) reads the register at its few fixed places:

     UDModules.register({
       id: 'cards',                                   // the ID of its module.Module
       sections(view, H)  -> [{id, name, icon, act}]  // nav2 of one of its views; act: an entry that acts (import, new)
       list(view, sec, H) -> [{node} | {act, arg, name, icon}]  // nav3: objects as nodes of /api/state, or actions
       body(d, H)         -> HTML                     // the window of an object of one of its kinds
       facts(d, H)        -> HTML                     // its sections in the drawer of the gear
       actions: {name(arg, H)}                        // what data-act="modact" data-id="<module>" data-name="…" runs
     });

   Views and kinds come from the server (/api/state names them for the modules on and not hidden), never from the script:
   a script without its module answers nothing. Views, sections and entries are data, which the shell draws, so a layout
   such as the phone draws the same register its own way. H holds the helpers of the shell: esc, icon, render, open,
   addNode, api. Every text from the server goes through H.esc. */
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
  const kinds = () => on.flatMap(m => (m.kinds || []).map(k => ({ id: k.id, name: k.name, icon: k.icon || 'page', module: m.id })));
  const views = () => on.flatMap(m => (m.views || []).map(v => ({ id: v.id, name: v.name, icon: v.icon || 'list', module: m.id })));
  const kind = id => kinds().find(k => k.id === id) || null;
  const view = id => views().find(v => v.id === id) || null;

  /* A hook of the module of a view or kind, with a fallback when the script is not there or throws: a module never
     breaks the shell. */
  function call(moduleID, name, fallback, ...args) {
    const s = spec(moduleID);
    if (!s || typeof s[name] !== 'function') return fallback;
    try {
      const out = s[name](...args, H);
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

  function body(d) {
    const k = kind(d.t);
    return k ? call(k.module, 'body', '', d) : '';
  }

  /* The sections of the gear: those of the module of the object first, then those of the other modules on. */
  function facts(d) {
    return on.map(m => call(m.id, 'facts', '', d)).join('');
  }

  function act(moduleID, name, arg) {
    const s = spec(moduleID);
    if (!s || !s.actions || typeof s.actions[name] !== 'function') return false;
    try { s.actions[name](arg, H); } catch (e) { if (window.console) console.error('module ' + moduleID + ': ' + name, e); }
    return true;
  }

  window.UDModules = { register, setup, kinds, views, kind, view, sections, list, body, facts, act };
})();
