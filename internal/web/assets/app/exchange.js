/* SPDX-License-Identifier: MIT */
/* Data exchange in the workspace (ADR-37, T-14, docs/export.md#tables-in-and-out-a-page-as-pdf):

   - below each table of a page, its downloads as CSV, XLSX and ODS (GET /api/pages/{id}/blocks/{block}/table), with
     what its reader may read: blockHtml adds them to the HTML of a block as the workspace (demo.js) draws it. Below an
     embedded table of a spreadsheet file the same, from its file (GET /api/files/{id}/tables/{table}/export);
   - Import a table, in the menus of collections, folders and pages: a CSV, TSV, XLSX, XLSM or ODS file becomes a new
     page below (POST /api/objects/{id}/import-table). Cells that look like passwords typed as text are asked about as
     the editor asks: Keep it as a password (keep=1, each value a password of the new page) or It is not a password
     (plain=1). Nothing is imported before the answer;
   - Import a zip of Markdown files, in the same menus (T-111): a zip of folders of Markdown files with their pictures
     becomes a folder of pages below (POST /api/objects/{id}/import-zip). Files with values that look like passwords
     typed as text are named first, and nothing is imported before the answer (plain=1). What was left out is listed.
     The same dialog takes HTML (T-208): HTML files in the zip are pages too, and one HTML file alone becomes one page
     below (POST /api/objects/{id}/import-html), chosen by the name of the file;

   Save as PDF is an entry of the menu of a page that demo.js shows only when the server says it can print (state.pdf,
   the Office module); without it the browser prints. Every text from the server or a file goes in through textContent,
   never as HTML. All words stand in TEXT, for the translation (T-32). */
(function () {
  'use strict';

  const TEXT = UDI18n.table('exchange', {
    download: 'Download',
    formats: { csv: 'CSV', xlsx: 'XLSX', ods: 'ODS' },
    formatTitle: (format, n) => `This table as ${format}${n ? ` (table ${n + 1} of the block)` : ''}, with what you may read`,
    importTitle: 'Import a table',
    importHint: 'A CSV, TSV, XLSX, XLSM or ODS file becomes a new page here: each visible sheet a table, its values as they show. Nothing of the file sets a right; the page has the rights of its place.',
    file: 'File',
    titleField: 'Title of the new page',
    titleHint: 'Empty: the name of the file.',
    importIt: 'Import',
    cancel: 'Cancel',
    importing: 'Importing…',
    asked: 'These cells look like passwords typed as text. Nothing is imported yet: is this a password?',
    cell: (sheet, row, column) => `Sheet ${sheet}, row ${row}, column ${column}`,
    keep: 'Keep it as a password',
    notPassword: 'It is not a password',
    keepHint: 'Keep it as a password: each value becomes a password of the new page, sealed; the table holds only its reference. It is not a password: the values come in as text.',
    made: title => `Imported as ${title}.`,
    failed: 'The table could not be imported.',
    zipTitle: 'Import Markdown or HTML',
    zipHint: 'A zip of folders of Markdown or HTML files with their pictures becomes a folder of pages here, one HTML file one page. Scripts and styles stay out, nothing is loaded from other sites. Nothing of the file sets a right; the pages have the rights of this place.',
    zipFile: 'Zip or HTML file',
    zipTitleField: 'Title of the new folder or page',
    zipTitleHint: 'Empty: the folder in the zip, the title of the HTML page, or the name of the file.',
    zipAsked: 'These files hold text that looks like a password. Nothing is imported yet. Take the values out of the zip, or import them as text only if none of them is a password.',
    zipPlain: 'None of these is a password',
    zipMade: (title, objects) => `Imported as ${title}: ${objects} entries.`,
    zipLeft: 'Imported. These were left out or changed:',
    zipFailed: 'The zip could not be imported.',
    close: 'Close',
  });

  const colName = c => { let s = ''; while (c > 0) { c--; s = String.fromCharCode(65 + c % 26) + s; c = Math.floor(c / 26); } return s; };
  const enc = encodeURIComponent;
  const say = text => { if (window.udToast) window.udToast(text); };

  /* ---- Downloads under the tables of a block. A table inside an embedded part or block belongs to another page, an
     automatic table (fields, network plans) to no block: those get none. The n-th own table is the n-th table the
     server finds in the text of the block, in the same order; a data block has one. */
  const SKIP = '.editor-embed, [data-embed-part], [data-fieldtable], [data-table-download]';
  // An embedded table of a spreadsheet file: <file>#x3. An embed that cannot be shown has a data-state and no downloads.
  const FILE_TABLE = /^([0-9a-hjkmnp-tv-z]{10})#(x[1-9][0-9]{0,8})$/;
  const DONE = new Map();

  function blockHtml(page, block) {
    const key = page + '\u0000' + block.id + '\u0000' + block.html;
    if (DONE.has(key)) return DONE.get(key);
    const t = document.createElement('template');
    t.innerHTML = block.html;
    let n = 0;
    t.content.querySelectorAll('table').forEach(table => {
      if (table.parentElement && table.parentElement.closest(SKIP)) return;
      const at = table.closest('.table-container') || table;
      at.after(links(`/api/pages/${enc(page)}/blocks/${enc(block.id)}/table`, n, { n: String(n) }));
      n++;
    });
    let changed = n > 0;
    // An embedded table of a spreadsheet file downloads from its file, where the table stands now (T-90).
    t.content.querySelectorAll('figure.editor-embed[data-ref]:not([data-state])').forEach(figure => {
      const ref = FILE_TABLE.exec(figure.dataset.ref);
      const table = ref && figure.querySelector('table');
      if (!table) return;
      (table.closest('.table-container') || table).after(links(`/api/files/${enc(ref[1])}/tables/${enc(ref[2])}/export`, 0, {}));
      changed = true;
    });
    const out = changed ? t.innerHTML : block.html;
    if (DONE.size > 500) DONE.clear();
    DONE.set(key, out);
    return out;
  }

  function links(url, n, query) {
    const p = document.createElement('p');
    p.className = 'flex flex-wrap items-center gap-1.5 text-xs';
    p.dataset.tableDownload = String(n);
    const label = document.createElement('span');
    label.className = 'text-muted-foreground';
    label.textContent = TEXT.download;
    p.append(label);
    Object.entries(TEXT.formats).forEach(([format, name]) => {
      const a = document.createElement('a');
      a.className = 'btn';
      a.dataset.variant = 'link';
      a.dataset.size = 'xs';
      a.dataset.tableFormat = format;
      a.href = url + '?' + new URLSearchParams(Object.assign({ format }, query));
      a.setAttribute('download', '');
      a.title = TEXT.formatTitle(name, n);
      a.textContent = name;
      p.append(a);
    });
    return p;
  }

  /* ---- Import a table. One dialog, C22's .dialog; the file stays in the browser until the answer to the question. */
  function dialog() {
    let d = document.getElementById('udexchange-import');
    if (!d) {
      d = document.createElement('dialog');
      d.id = 'udexchange-import';
      d.className = 'dialog';
      d.setAttribute('aria-labelledby', 'udexchange-import-title');
      document.body.appendChild(d);
    }
    return d;
  }

  function importAsk(key, place) {
    const d = dialog();
    d.innerHTML = `<form data-import-form><header><h2 id="udexchange-import-title"></h2><p data-import-hint></p></header>
      <section class="grid gap-3"><div class="field"><label class="label" for="udexchange-file"></label><input class="input" id="udexchange-file" type="file" name="file" required accept=".csv,.tsv,.xlsx,.xlsm,.ods,text/csv,text/tab-separated-values,application/vnd.openxmlformats-officedocument.spreadsheetml.sheet,application/vnd.ms-excel.sheet.macroEnabled.12,application/vnd.oasis.opendocument.spreadsheet"></div>
      <div class="field"><label class="label" for="udexchange-title"></label><input class="input" id="udexchange-title" name="title" maxlength="200"><p class="text-muted-foreground text-xs" data-import-titlehint></p></div>
      <div data-import-said aria-live="polite"></div></section>
      <footer><button class="btn" data-variant="outline" type="button" data-import-cancel></button><button class="btn" type="submit" data-import-go></button></footer></form>`;
    d.querySelector('#udexchange-import-title').textContent = TEXT.importTitle;
    d.querySelector('[data-import-hint]').textContent = TEXT.importHint;
    d.querySelector('label[for="udexchange-file"]').textContent = TEXT.file;
    d.querySelector('label[for="udexchange-title"]').textContent = TEXT.titleField;
    d.querySelector('[data-import-titlehint]').textContent = TEXT.titleHint;
    d.querySelector('[data-import-cancel]').textContent = TEXT.cancel;
    d.querySelector('[data-import-go]').textContent = TEXT.importIt;
    const form = d.querySelector('form');
    const said = d.querySelector('[data-import-said]');
    const close = () => { form.reset(); said.replaceChildren(); if (d.open) d.close(); };
    d.querySelector('[data-import-cancel]').addEventListener('click', close);
    d.addEventListener('cancel', close, { once: true });

    async function send(answer) {
      const body = new FormData();
      body.append('file', form.elements.file.files[0]);
      body.append('title', form.elements.title.value.trim());
      if (answer) body.append(answer, '1');
      said.replaceChildren(quiet(TEXT.importing));
      form.querySelectorAll('button').forEach(b => { b.disabled = true; });
      let r, a;
      try {
        r = await fetch(`/api/objects/${enc(place)}/import-table`, { method: 'POST', credentials: 'same-origin', headers: { Accept: 'application/json' }, body });
        a = await r.json().catch(() => ({}));
      } catch (e) {
        r = { ok: false, status: 0 };
        a = {};
      }
      form.querySelectorAll('button').forEach(b => { b.disabled = false; });
      if (r.ok) {
        close();
        say(TEXT.made(a.n || ''));
        if (typeof window.openMade === 'function') window.openMade(key, a);
        return;
      }
      if (r.status === 422 && Array.isArray(a.plain) && a.plain.length && !answer) {
        question(a.plain);
        return;
      }
      said.replaceChildren(failure(UDI18n.said(a.error) || TEXT.failed));
    }

    /* The question of the editor, once for the file: the cells by their place, never their values. */
    function question(hits) {
      const box = document.createElement('div');
      box.className = 'alert';
      box.setAttribute('role', 'alert');
      box.dataset.importAsk = '';
      const sec = document.createElement('section');
      sec.append(text('p', 'text-sm', TEXT.asked));
      const list = document.createElement('ul');
      list.className = 'text-sm';
      hits.slice(0, 20).forEach(h => list.append(text('li', '', TEXT.cell(h.sheet, h.row, colName(h.col)))));
      if (hits.length > 20) list.append(text('li', 'text-muted-foreground', `… ${hits.length - 20}`));
      sec.append(list, text('p', 'text-muted-foreground text-xs', TEXT.keepHint));
      const row = document.createElement('div');
      row.className = 'flex flex-wrap gap-1.5';
      [['keep', TEXT.keep], ['plain', TEXT.notPassword]].forEach(([answer, label]) => {
        const b = text('button', 'btn', label);
        b.type = 'button';
        b.dataset.variant = 'outline';
        b.dataset.size = 'sm';
        b.dataset.importAnswer = answer;
        b.addEventListener('click', () => send(answer));
        row.append(b);
      });
      sec.append(row);
      box.append(sec);
      said.replaceChildren(box);
    }

    form.addEventListener('submit', e => { e.preventDefault(); send(''); });
    if (!d.open) d.showModal();
    form.elements.file.focus();
  }

  /* ---- Import a zip of Markdown folders: the same dialog, a folder of pages instead of one page. */
  function importZip(key, place) {
    const d = dialog();
    d.innerHTML = `<form data-import-form><header><h2 id="udexchange-import-title"></h2><p data-import-hint></p></header>
      <section class="grid gap-3"><div class="field"><label class="label" for="udexchange-file"></label><input class="input" id="udexchange-file" type="file" name="file" required accept=".zip,application/zip,.html,.htm,text/html"></div>
      <div class="field"><label class="label" for="udexchange-title"></label><input class="input" id="udexchange-title" name="title" maxlength="200"><p class="text-muted-foreground text-xs" data-import-titlehint></p></div>
      <div data-import-said aria-live="polite"></div></section>
      <footer><button class="btn" data-variant="outline" type="button" data-import-cancel></button><button class="btn" type="submit" data-import-go></button></footer></form>`;
    d.querySelector('#udexchange-import-title').textContent = TEXT.zipTitle;
    d.querySelector('[data-import-hint]').textContent = TEXT.zipHint;
    d.querySelector('label[for="udexchange-file"]').textContent = TEXT.zipFile;
    d.querySelector('label[for="udexchange-title"]').textContent = TEXT.zipTitleField;
    d.querySelector('[data-import-titlehint]').textContent = TEXT.zipTitleHint;
    d.querySelector('[data-import-cancel]').textContent = TEXT.cancel;
    d.querySelector('[data-import-go]').textContent = TEXT.importIt;
    const form = d.querySelector('form');
    const said = d.querySelector('[data-import-said]');
    const close = () => { form.reset(); said.replaceChildren(); if (d.open) d.close(); };
    d.querySelector('[data-import-cancel]').addEventListener('click', close);
    d.addEventListener('cancel', close, { once: true });

    const list = (lines) => {
      const ul = document.createElement('ul');
      ul.className = 'text-sm';
      lines.slice(0, 20).forEach(l => ul.append(text('li', '', l)));
      if (lines.length > 20) ul.append(text('li', 'text-muted-foreground', `… ${lines.length - 20}`));
      return ul;
    };
    async function send(plain) {
      const body = new FormData();
      const file = form.elements.file.files[0];
      body.append('file', file);
      body.append('title', form.elements.title.value.trim());
      if (plain) body.append('plain', '1');
      said.replaceChildren(quiet(TEXT.importing));
      form.querySelectorAll('button').forEach(b => { b.disabled = true; });
      const way = /\.html?$/i.test(file && file.name || '') ? 'import-html' : 'import-zip';
      let r, a;
      try {
        r = await fetch(`/api/objects/${enc(place)}/${way}`,{ method: 'POST', credentials: 'same-origin', headers: { Accept: 'application/json' }, body });
        a = await r.json().catch(() => ({}));
      } catch (e) {
        r = { ok: false, status: 0 };
        a = {};
      }
      form.querySelectorAll('button').forEach(b => { b.disabled = false; });
      if (r.ok && a.node) {
        if (typeof window.openMadeTree === 'function') window.openMadeTree(key, a.node);
        say(TEXT.zipMade(a.node.n || '', a.objects));
        if (!a.warnings || !a.warnings.length) { close(); return; }
        const box = document.createElement('div');
        box.dataset.importLeft = '';
        box.append(text('p', 'text-sm', TEXT.zipLeft), list(a.warnings));
        said.replaceChildren(box);
        d.querySelector('[data-import-go]').hidden = true;
        d.querySelector('[data-import-cancel]').textContent = TEXT.close;
        return;
      }
      if (r.status === 422 && Array.isArray(a.plain) && a.plain.length && !plain) {
        const box = document.createElement('div');
        box.className = 'alert';
        box.setAttribute('role', 'alert');
        box.dataset.importAsk = '';
        const sec = document.createElement('section');
        const b = text('button', 'btn', TEXT.zipPlain);
        b.type = 'button';
        b.dataset.variant = 'outline';
        b.dataset.size = 'sm';
        b.dataset.importAnswer = 'plain';
        b.addEventListener('click', () => send(true));
        sec.append(text('p', 'text-sm', TEXT.zipAsked), list(a.plain), b);
        box.append(sec);
        said.replaceChildren(box);
        return;
      }
      said.replaceChildren(failure(UDI18n.said(a.error) || TEXT.zipFailed));
    }

    form.addEventListener('submit', e => { e.preventDefault(); send(false); });
    if (!d.open) d.showModal();
    form.elements.file.focus();
  }

  function text(tag, cls, value) {
    const n = document.createElement(tag);
    if (cls) n.className = cls;
    n.textContent = value;
    return n;
  }
  const quiet = value => text('p', 'text-muted-foreground text-sm', value);
  function failure(value) {
    const a = document.createElement('div');
    a.className = 'alert';
    a.dataset.variant = 'destructive';
    a.setAttribute('role', 'alert');
    a.dataset.importError = '';
    a.append(text('section', '', value));
    return a;
  }

  window.UDExchange = { blockHtml, importAsk, importZip, TEXT };
})();
