/* SPDX-License-Identifier: MIT */
/* Notes and a summary of a file (T-59, docs/files.md#notes-and-a-summary). The workspace (demo.js) draws the window of a
   file as HTML text again and again; this script keeps one view per file as DOM and puts it back into the placeholder
   <section data-file-notes="<id>"> each time, as sheets.js does. Every text from the server goes in through
   textContent, never as HTML.

   The view: the summary with its marks (written by AI, for an older version), the notes, who changed them last, and
   for whoever may edit the file a form to change both. The server checks every change for passwords typed as text
   (internal/plain): a refusal names where the values stand, and the person may save as typed once they said none is a
   password. All words of the view stand in TEXT below, for the translation (T-32). */
(function () {
  'use strict';

  const TEXT = UDI18n.table('filenotes', {
    summary: 'Summary',
    notes: 'Notes',
    noSummary: 'No summary yet.',
    noNotes: 'No notes yet.',
    ai: 'Written by AI',
    stale: 'For an older version',
    wider: 'after reading what fewer may read',
    widerTitle: 'An agent wrote this after reading something fewer people may read than may read this file.',
    check: 'Checked',
    checked: 'Checked.',
    changedSince: 'The notes changed since you saw them: look at them again.',
    checkFailed: 'The check was not saved.',
    staleTitle: 'The summary was written before the file got its current version.',
    summaryKept: 'The summary that came with the import looked like a password and is not shown. Writing a new one replaces it.',
    notesKept: 'The notes that came with the import looked like a password and are not shown. Writing new ones replaces them.',
    changed: (who, when) => `Last changed by ${who}, ${when}.`,
    edit: 'Edit notes',
    save: 'Save',
    cancel: 'Cancel',
    saved: 'Saved.',
    plainAsk: 'It is no password, save as typed',
    loading: 'Loading the notes…',
    failed: 'The notes could not be loaded.',
    saveFailed: 'The notes could not be saved.',
    aiDrops: 'A summary changed by hand loses the mark of AI and counts for the current version.',
  });

  const VIEWS = {};
  const api = id => '/api/files/' + encodeURIComponent(id) + '/notes';
  const el = (tag, cls, text) => {
    const n = document.createElement(tag);
    if (cls) n.className = cls;
    if (text !== undefined) n.textContent = text;
    return n;
  };
  const say = text => { if (window.UDToast) window.UDToast(text); };
  const when = iso => { const d = new Date(iso); return isNaN(d) ? iso : d.toLocaleString(UDI18n.locale); };

  async function json(url, opts) {
    const r = await fetch(url, Object.assign({ credentials: 'same-origin', headers: { Accept: 'application/json', 'Content-Type': 'application/json' } }, opts || {}));
    const a = await r.json().catch(() => ({}));
    if (!r.ok) throw Object.assign(new Error(UDI18n.said(a.error) || String(r.status)), { status: r.status, plain: a.plain });
    return a;
  }

  /* A text as paragraphs: a blank line parts them, a line end stays a line end. */
  function paragraphs(text, data) {
    const box = el('div', 'grid gap-2');
    box.dataset[data] = '';
    text.split(/\n\s*\n/).forEach(part => {
      const p = el('p', 'text-sm break-words');
      part.split('\n').forEach((line, i) => { if (i) p.append(el('br')); p.append(document.createTextNode(line)); });
      box.append(p);
    });
    return box;
  }

  function view(id) {
    if (VIEWS[id]) return VIEWS[id];
    const v = VIEWS[id] = { id, data: null, editing: false, refusal: '', draft: null, root: el('div', 'grid gap-3') };
    v.root.dataset.fileNotesView = id;
    v.root.append(el('p', 'text-muted-foreground text-sm', TEXT.loading));
    load(v);
    return v;
  }

  async function load(v) {
    try {
      v.data = await json(api(v.id));
    } catch (e) {
      v.data = null;
      v.root.replaceChildren(el('p', 'text-muted-foreground text-sm', TEXT.failed));
      return;
    }
    draw(v);
  }

  function draw(v) {
    v.root.replaceChildren(...(v.editing ? form(v) : shown(v)));
  }

  /* The mark of an agent's write after reading what fewer may read (T-88), on the heading of its field. */
  function widerBadge(head) {
    const b = el('span', 'badge', TEXT.wider);
    b.dataset.variant = 'outline';
    b.dataset.notesWider = '';
    b.title = TEXT.widerTitle;
    head.append(b);
  }

  /* The notes as they are. */
  function shown(v) {
    const d = v.data, out = [];
    const head = el('div', 'flex flex-wrap items-center gap-2');
    head.append(el('h3', '', TEXT.summary));
    if (d.summary && d.summary_ai) {
      const b = el('span', 'badge', TEXT.ai);
      b.dataset.variant = 'secondary';
      b.dataset.notesAi = '';
      head.append(b);
    }
    if (d.summary && d.summary_stale) {
      const b = el('span', 'badge', TEXT.stale);
      b.dataset.variant = 'outline';
      b.dataset.notesStale = '';
      b.title = TEXT.staleTitle;
      head.append(b);
    }
    if (d.summary_wider) widerBadge(head);
    out.push(head);
    if (d.summary_kept) out.push(el('p', 'text-muted-foreground text-sm', TEXT.summaryKept));
    else out.push(d.summary ? paragraphs(d.summary, 'notesSummary') : el('p', 'text-muted-foreground text-sm', TEXT.noSummary));
    const notesHead = el('div', 'flex flex-wrap items-center gap-2');
    notesHead.append(el('h3', '', TEXT.notes));
    if (d.notes_wider) widerBadge(notesHead);
    out.push(notesHead);
    if (d.notes_kept) out.push(el('p', 'text-muted-foreground text-sm', TEXT.notesKept));
    else out.push(d.notes ? paragraphs(d.notes, 'notesText') : el('p', 'text-muted-foreground text-sm', TEXT.noNotes));
    if (d.by && d.at) out.push(el('p', 'text-muted-foreground text-xs', TEXT.changed(d.by, when(d.at))));
    // Checking is for whoever may change the notes, also where only agents write (canReview, T-187).
    if (d.canEdit || d.canReview) {
      const row = el('div', 'flex flex-wrap gap-1.5');
      if (d.canEdit) {
        const b = el('button', 'btn', TEXT.edit);
        b.type = 'button';
        b.dataset.variant = 'outline';
        b.dataset.size = 'sm';
        b.dataset.notesEdit = v.id;
        row.append(b);
      }
      if (d.summary_wider || d.notes_wider) {
        const c = el('button', 'btn', TEXT.check);
        c.type = 'button';
        c.dataset.variant = 'outline';
        c.dataset.size = 'sm';
        c.dataset.notesCheck = v.id;
        row.append(c);
      }
      out.push(row);
    }
    return out;
  }

  /* The form to change both, with the refusal of the server above it where there is one. */
  function form(v) {
    const d = v.data, draft = v.draft || { notes: d.notes, summary: d.summary };
    const f = el('form', 'grid gap-3');
    f.dataset.notesForm = v.id;
    const field = (name, label, value) => {
      const box = el('div', 'field');
      const l = el('label', 'label', label);
      l.htmlFor = `udnotes-${name}-${v.id}`;
      const t = el('textarea', 'textarea');
      t.id = l.htmlFor;
      t.name = name;
      t.rows = name === 'summary' ? 4 : 6;
      t.maxLength = 50000;
      t.value = value;
      box.append(l, t);
      return box;
    };
    if (v.refusal) {
      const a = el('div', 'alert');
      a.dataset.variant = 'destructive';
      a.dataset.notesRefusal = '';
      a.setAttribute('role', 'alert');
      const s = el('section');
      s.append(el('p', 'text-sm', v.refusal));
      const yes = el('button', 'btn', TEXT.plainAsk);
      yes.type = 'button';
      yes.dataset.variant = 'outline';
      yes.dataset.size = 'sm';
      yes.dataset.notesPlain = v.id;
      s.append(yes);
      a.append(s);
      f.append(a);
    }
    if (d.summary_kept) f.append(el('p', 'text-muted-foreground text-sm', TEXT.summaryKept));
    f.append(field('summary', TEXT.summary, draft.summary));
    if (d.summary_ai) f.append(el('p', 'text-muted-foreground text-xs', TEXT.aiDrops));
    if (d.notes_kept) f.append(el('p', 'text-muted-foreground text-sm', TEXT.notesKept));
    f.append(field('notes', TEXT.notes, draft.notes));
    const row = el('div', 'flex flex-wrap gap-1.5');
    const save = el('button', 'btn', TEXT.save);
    save.type = 'submit';
    save.dataset.size = 'sm';
    const cancel = el('button', 'btn', TEXT.cancel);
    cancel.type = 'button';
    cancel.dataset.variant = 'outline';
    cancel.dataset.size = 'sm';
    cancel.dataset.notesCancel = v.id;
    row.append(save, cancel);
    f.append(row);
    return [f];
  }

  /* The fields of the form as they are typed now, so that a redraw of the window keeps them. */
  function readDraft(v) {
    const f = v.root.querySelector('form[data-notes-form]');
    if (!f) return v.draft;
    return { notes: f.elements.notes.value, summary: f.elements.summary.value };
  }

  /* Takes the marks off, for the state that shows; one an agent changed meanwhile is loaded anew. */
  async function check(v) {
    try {
      const r = await fetch(api(v.id) + '/check', { method: 'POST', credentials: 'same-origin', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ state: v.data.state }) });
      if (r.status === 409) say(TEXT.changedSince);
      else if (!r.ok) say(TEXT.checkFailed);
      else say(TEXT.checked);
    } catch (e) {
      say(TEXT.checkFailed);
    }
    load(v);
  }

  /* Sends only what changed; plain says that the person answered that no value asked about is a password. */
  async function save(v, plain) {
    const draft = readDraft(v), body = {};
    if (draft.notes !== v.data.notes || v.data.notes_kept) body.notes = draft.notes;
    if (draft.summary !== v.data.summary || v.data.summary_kept) body.summary = draft.summary;
    if (plain) body.plain_confirmed = true;
    v.draft = draft;
    if (!('notes' in body) && !('summary' in body)) { v.editing = false; v.draft = null; draw(v); return; }
    try {
      v.data = await json(api(v.id), { method: 'PUT', body: JSON.stringify(body) });
    } catch (e) {
      v.refusal = e.status === 422 || e.status === 400 || e.status === 403 ? e.message : TEXT.saveFailed;
      draw(v);
      return;
    }
    v.editing = false;
    v.refusal = '';
    v.draft = null;
    draw(v);
    say(TEXT.saved);
  }

  document.addEventListener('click', e => {
    const edit = e.target.closest('[data-notes-edit]');
    if (edit) { const v = VIEWS[edit.dataset.notesEdit]; if (v && v.data) { v.editing = true; v.refusal = ''; v.draft = null; draw(v); } return; }
    const cancel = e.target.closest('[data-notes-cancel]');
    if (cancel) { const v = VIEWS[cancel.dataset.notesCancel]; if (v) { v.editing = false; v.refusal = ''; v.draft = null; draw(v); } return; }
    const checked = e.target.closest('[data-notes-check]');
    if (checked) { const v = VIEWS[checked.dataset.notesCheck]; if (v && v.data) check(v); return; }
    const plain = e.target.closest('[data-notes-plain]');
    if (plain) { const v = VIEWS[plain.dataset.notesPlain]; if (v) save(v, true); }
  });
  document.addEventListener('submit', e => {
    const f = e.target.closest('form[data-notes-form]');
    if (!f) return;
    e.preventDefault();
    const v = VIEWS[f.dataset.notesForm];
    if (v) save(v, false);
  });
  /* A redraw of the window puts the same form back (mount), so what is typed stays. The answer to a refusal is about the
     words it named: once they change, the question goes and the server asks again. */
  document.addEventListener('input', e => {
    const f = e.target.closest('form[data-notes-form]');
    const v = f && VIEWS[f.dataset.notesForm];
    if (!v || !v.refusal) return;
    v.refusal = '';
    const a = f.querySelector('[data-notes-refusal]');
    if (a) a.remove();
  });

  function mount() {
    document.querySelectorAll('[data-file-notes]').forEach(slot => {
      const v = view(slot.dataset.fileNotes);
      if (slot.firstChild !== v.root) slot.replaceChildren(v.root);
    });
  }
  new MutationObserver(() => { if (document.querySelector('[data-file-notes]')) mount(); }).observe(document.documentElement, { childList: true, subtree: true });

  window.UDFileNotes = {
    /* forget drops the view of a file, so that it is loaded anew when it shows again: after a new version. */
    forget(id) { delete VIEWS[id]; },
    TEXT,
  };
})();
