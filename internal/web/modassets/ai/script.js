/* SPDX-License-Identifier: MIT */
/* The module AI in the search (T-113, T-64, docs/ai.md). The shell names this script only while the module is on and not
   hidden for the person (docs/modules.md#the-script-of-a-module). search.js draws a placeholder
   <section data-ai-answer="<query>"> above the hits, with data-ai-none where the search found nothing; this script fills
   it with its own DOM, as sources.js does:

   - with hits, a button that asks the AI, then the answer and the pages, files and attachments it came from;
   - without hits, a button that asks the AI for other searches, then those of them that find something, each a button
     that searches it.

   Nothing is asked by itself: every use counts against the hour of the person, so it waits for the button. What the
   model says goes in through textContent, never as HTML, so it can load nothing and run nothing. The sources are those
   the server names, each opening its page as a hit does. Nothing shows until /api/ai says a model is set up. All words
   stand in TEXT, for the translation (T-32). */
(function () {
  'use strict';

  const TEXT = UDI18n.table('ai', {
    ask:q => `Ask the AI about “${q}”`,
    asking: 'The AI is reading what you may read…',
    sources: 'From these sources',
    cited: 'cited',
    hint: 'Made from what you may read: pages, files and attachments. Check what it says against its sources.',
    failed: 'The AI gave no answer.',
    again: 'Ask again',
    suggest: 'Ask the AI for other searches',
    suggesting: 'The AI is thinking of other searches…',
    suggested: 'Other searches that find something',
    noSuggestion: 'The AI found no other search that finds something.',
  });

  /* The module is on for this person: the workspace knows its modules once it has started. */
  const on = () => typeof S !== 'undefined' && S.real && (S.modules || []).some(m => m.id === 'ai' && m.on && !m.hidden);

  let ready = null; // null: not asked yet; a promise while asking; then true or false
  function checkReady() {
    if (ready === null) {
      ready = fetch('/api/ai', { headers: { Accept: 'application/json' } })
        .then(r => (r.ok ? r.json() : {}))
        .then(a => { ready = a.ready === true; mount(); })
        .catch(() => { ready = false; });
    }
    return ready === true;
  }

  const el = (tag, cls, text) => {
    const n = document.createElement(tag);
    if (cls) n.className = cls;
    if (text !== undefined) n.textContent = text;
    return n;
  };

  const say = (cls, text, role, mark) => {
    const p = el('p', cls, text);
    if (role) p.setAttribute('role', role);
    if (mark) p.dataset[mark] = '';
    return p;
  };

  /* One view per query and kind, kept while the results are drawn again, so an answer does not go with the next render. */
  const views = new Map();
  function view(q, none) {
    const key = (none ? 'suggest:' : 'answer:') + q;
    let v = views.get(key);
    if (v) return v;
    v = { root: el('div', 'grid gap-2'), state: 'idle', none };
    v.root.dataset.aiView = none ? 'suggest' : 'answer';
    views.set(key, v);
    if (views.size > 20) views.delete(views.keys().next().value);
    draw(v, q);
    return v;
  }

  function askButton(v, q, label) {
    const b = el('button', 'btn', label);
    b.type = 'button';
    b.dataset.variant = 'outline';
    b.dataset.size = 'sm';
    b.dataset.aiAsk = '';
    b.addEventListener('click', () => (v.none ? suggest(v, q) : ask(v, q)));
    return b;
  }

  function draw(v, q) {
    const parts = [];
    if (v.state === 'idle') parts.push(askButton(v, q, '✦ ' + (v.none ? TEXT.suggest : TEXT.ask(q))));
    if (v.state === 'asking') parts.push(say('text-muted-foreground text-sm', v.none ? TEXT.suggesting : TEXT.asking, 'status'));
    if (v.state === 'failed') parts.push(say('text-sm', v.error || TEXT.failed, 'alert', 'aiError'), askButton(v, q, TEXT.again));
    if (v.state === 'done' && v.none) parts.push(...suggestions(v.suggestions || []));
    if (v.state === 'done' && !v.none) parts.push(...answer(v.answer));
    v.root.replaceChildren(...parts);
  }

  function answer(a) {
    const parts = [];
    if (a.notice) {
      parts.push(say('text-muted-foreground text-sm', a.notice, 'status', 'aiNotice'));
    } else {
      /* One paragraph per paragraph of the answer, as text. */
      const text = el('div', 'grid gap-1 text-sm');
      text.dataset.aiText = '';
      String(a.answer || '').split(/\n\s*\n/).forEach(line => text.append(el('p', '', line.trim())));
      parts.push(text, el('p', 'text-muted-foreground text-xs', TEXT.hint));
    }
    if ((a.sources || []).length) {
      parts.push(el('p', 'text-muted-foreground text-xs font-medium', TEXT.sources));
      const list = el('ul', 'grid gap-1');
      list.dataset.aiSources = '';
      a.sources.forEach(s => {
        const b = el('button', 'btn', `[${s.n}] ${s.title}${s.cited ? ` · ${TEXT.cited}` : ''}`);
        b.type = 'button';
        b.dataset.variant = 'ghost';
        b.dataset.size = 'xs';
        /* Opens the page as a hit of the search does (search.js, data-sact="go"). */
        b.dataset.sact = 'go';
        b.dataset.sid = s.id;
        b.dataset.anchor = s.anchor || '';
        b.dataset.heading = '';
        const li = el('li');
        li.append(b);
        list.append(li);
      });
      parts.push(list);
    }
    return parts;
  }

  function suggestions(list) {
    if (!list.length) return [say('text-muted-foreground text-sm', TEXT.noSuggestion, 'status', 'aiNotice')];
    const row = el('div', 'flex flex-wrap items-center gap-1');
    row.dataset.aiSuggestions = '';
    row.append(el('span', 'text-muted-foreground text-xs', TEXT.suggested));
    list.forEach(s => {
      const b = el('button', 'btn', s);
      b.type = 'button';
      b.dataset.variant = 'outline';
      b.dataset.size = 'xs';
      /* Searches it as a related search does (search.js, data-sact="rel"). */
      b.dataset.sact = 'rel';
      b.dataset.q = s;
      row.append(b);
    });
    return [row];
  }

  async function post(url, body) {
    const r = await fetch(url, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', Accept: 'application/json' },
      body: JSON.stringify(body),
    });
    const a = await r.json().catch(() => ({}));
    const why = a.error && UDI18n.said(a.error);
      if (!r.ok) throw new Error(why ? why.charAt(0).toUpperCase() + why.slice(1) : TEXT.failed);
    return a;
  }

  async function run(v, q, work) {
    v.state = 'asking';
    draw(v, q);
    try {
      await work();
      v.state = 'done';
    } catch (err) {
      v.state = 'failed';
      v.error = err.message || TEXT.failed;
    }
    draw(v, q);
  }

  const ask = (v, q) => run(v, q, async () => { v.answer = await post('/api/ai/answer', { question: q }); });
  const suggest = (v, q) => run(v, q, async () => { v.suggestions = (await post('/api/ai/suggest', { q })).suggestions; });

  function mount() {
    if (!on() || !checkReady()) return;
    document.querySelectorAll('[data-ai-answer]').forEach(slot => {
      const q = slot.dataset.aiAnswer.trim();
      if (!q) return;
      const v = view(q, slot.hasAttribute('data-ai-none'));
      if (slot.firstChild !== v.root) slot.replaceChildren(v.root);
    });
  }
  new MutationObserver(() => { if (document.querySelector('[data-ai-answer]')) mount(); })
    .observe(document.documentElement, { childList: true, subtree: true });

  if (window.UDModules) UDModules.register({ id: 'ai' });
  window.UDAI = { on, TEXT };
})();
