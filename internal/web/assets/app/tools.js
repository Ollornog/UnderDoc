// SPDX-License-Identifier: MIT

// Web tools (T-60, docs/web-tools.md): the gallery of the HTML tools of a collection or folder, under its overview. A
// tool starts in a dialog, in a frame sandboxed without an origin of its own (the server gives its files a policy that
// says the same), so it reads no cookie, reaches no API of the session and cannot move this window. It can lead its own
// frame elsewhere, though (review by the team server, N23): the gallery then stops it and says so. Whoever may write
// in the place adds a tool or a new version from files, renames, deletes, and makes an earlier version the newest again.
// It uses the helpers of demo.js (toast, esc, hint), which loads after it and calls it while drawing; the answer of a
// gallery fills only its slot, never the whole workspace. Every word it shows stands in T, so a translation (T-32) finds them in one place.
window.UDTools = (() => {
  'use strict';

  const T = UDI18n.table('tools', {
    gallery: 'Web tools',
    none: 'No web tools here yet.',
    hint: 'HTML tools of this place. Each runs in a sandbox: it reads nothing of your session, but what you type into a tool can leave it.',
    left: 'The tool left its own page and was stopped: what it would show now could come from anywhere.',
    start: 'Start',
    versions: 'Versions',
    del: 'Delete',
    download: 'Download',
    add: 'Add a tool',
    addHint: 'Choose the files of the tool; it starts with index.html, or name another HTML file. A tool of the same name gets a new version.',
    name: 'Name',
    title: 'Title',
    startFile: 'Starts with',
    files: 'Files',
    upload: 'Upload',
    close: 'Close',
    restore: 'Make it the newest',
    version: (n) => `Version ${n}`,
    meta: (v, size) => `Version ${v} · ${Math.max(1, Math.round(size / 1024))} KB`,
    versionLine: (v) => `${v.author}, ${new Date(v.at).toLocaleString(UDI18n.locale)} · ${v.files} files`,
    confirmDelete: (t) => `Delete the web tool ${t} with all its versions?`,
    added: 'Tool kept.',
    deleted: 'Tool deleted.',
    restored: 'Version made the newest.',
    invalid: 'A tool has a name of letters, digits, . _ and -, an HTML file to start with, at most 200 files, 10 MiB a file and 25 MiB in all.',
    notAllowed: 'Only who may write here changes its web tools.',
    failed: 'This did not work.',
    loading: 'Loading…',
  });

  // The gallery per place, by its ID in the database: undefined not asked, null asked, else the answer.
  const G = {};
  const json = { 'Content-Type': 'application/json', Accept: 'application/json' };

  // The download of a version of a tool as a ZIP of its files (T-89); without a version, the newest.
  const download = (id, version, size) => `<a class="btn" data-variant="ghost" data-size="${size}" data-tool-export="${esc(id)}" download href="/api/tools/${encodeURIComponent(id)}/export${version ? `?version=${Number(version)}` : ''}">${esc(T.download)}</a>`;

  async function load(sid) {
    G[sid] = null;
    try {
      const r = await fetch(`/api/places/${encodeURIComponent(sid)}/tools`, { credentials: 'same-origin', headers: { Accept: 'application/json' } });
      G[sid] = r.ok ? await r.json() : { tools: [], canEdit: false, failed: true };
    } catch (e) {
      G[sid] = { tools: [], canEdit: false, failed: true };
    }
    // Only the gallery is drawn anew, in its slot, never the whole workspace: the answer comes at any time, and a redraw
    // then would take the focus and what is being typed, as the new name in the settings of the overview.
    document.querySelectorAll('[data-tools-slot]').forEach((n) => {
      if (n.dataset.toolsSlot !== sid) return;
      n.innerHTML = innerHtml(sid);
      n.hidden = !n.innerHTML;
    });
  }

  /** galleryHtml is the gallery under the overview of a collection or folder of the database. A folder of the folder
   * source holds no tools and is not asked: without the database nothing could answer. */
  function galleryHtml(d) {
    if (!d || !d.real || !d.db || !d.sid || (d.t !== 'folder' && d.t !== 'coll')) return '';
    if (G[d.sid] === undefined) load(d.sid);
    const inner = innerHtml(d.sid);
    return `<div data-tools-slot="${esc(d.sid)}"${inner ? '' : ' hidden'}>${inner}</div>`;
  }

  /** innerHtml is the gallery of a place as far as its answer is there: nothing while it is asked. */
  function innerHtml(sid) {
    const g = G[sid];
    if (!g || (!g.tools.length && !g.canEdit)) return '';
    const cards = g.tools
      .map(
        (t) =>
          `<article class="card" data-size="sm" data-tool="${esc(t.id)}"><header><h3>${esc(t.title)}</h3><p>${esc(t.description || T.meta(t.version, t.size))}</p></header>` +
          `<footer class="flex flex-wrap gap-2"><button type="button" class="btn" data-size="sm" data-tool-start="${esc(t.id)}">${esc(T.start)}</button>` +
          `<button type="button" class="btn" data-variant="outline" data-size="sm" data-tool-versions="${esc(t.id)}">${esc(T.versions)}</button>` +
          download(t.id, 0, 'sm') +
          (g.canEdit ? `<button type="button" class="btn" data-variant="ghost" data-size="sm" data-tool-delete="${esc(t.id)}">${esc(T.del)}</button>` : '') +
          `</footer></article>`,
      )
      .join('');
    const add = g.canEdit ? `<button type="button" class="btn" data-variant="outline" data-size="sm" data-tool-add="${esc(sid)}">${esc(T.add)}</button>` : '';
    return `<section data-tools="${esc(sid)}" class="grid gap-2"><h2>${esc(T.gallery)}</h2>${hint(esc(T.hint))}${
      cards ? `<div class="grid grid-cols-2 gap-2 md:grid-cols-3">${cards}</div>` : `<p class="text-sm text-muted-foreground">${esc(T.none)}</p>`
    }<div>${add}</div></section><hr class="my-4">`;
  }

  function find(id) {
    for (const sid of Object.keys(G)) {
      const t = G[sid] && G[sid].tools.find((x) => x.id === id);
      if (t) return { sid, tool: t, sandbox: G[sid].sandbox };
    }
    return null;
  }

  function dialog() {
    let d = document.getElementById('udtools');
    if (!d) {
      d = document.createElement('dialog');
      d.id = 'udtools';
      d.className = 'dialog';
      d.setAttribute('aria-labelledby', 'udtools-title');
      d.addEventListener('close', () => {
        // A tool stops when its dialog closes.
        d.innerHTML = '';
      });
      document.body.appendChild(d);
    }
    return d;
  }

  // A function, not a constant: esc comes from demo.js, which loads after this file.
  const closeButton = () => `<button type="button" class="btn" data-variant="outline" data-tool-close>${esc(T.close)}</button>`;

  /** start opens a tool in a sandboxed frame: scripts only, no origin of its own, no way out of the frame. */
  function start(id, run) {
    const f = find(id);
    if (!f) return;
    const d = dialog();
    d.innerHTML = `<div><header><h2 id="udtools-title">${esc(f.tool.title)}</h2></header><section><iframe class="h-96 w-full" data-tool-frame title="${esc(f.tool.title)}"></iframe></section><footer>${closeButton()}</footer></div>`;
    const frame = d.querySelector('iframe');
    frame.setAttribute('sandbox', f.sandbox || 'allow-scripts');
    frame.setAttribute('referrerpolicy', 'no-referrer');
    // The first load is the tool; a second one is its frame led elsewhere, which the sandbox cannot forbid: what shows
    // there next could pose as UnderDoc, so the tool stops.
    const stop = () => {
      const p = document.createElement('p');
      p.setAttribute('role', 'alert');
      p.dataset.toolLeft = '';
      p.textContent = T.left;
      frame.replaceWith(p);
    };
    // A tool that leaves before its first page has loaded gives one load only. So that page says itself that it loaded
    // (T-92), over a port it hands over before any code of the tool runs: only the first message of the frame counts.
    let loads = 0;
    let port = null;
    let there = false;
    const hear = (e) => {
      if (!frame.isConnected) removeEventListener('message', hear);
      if (e.source !== frame.contentWindow || port !== null) return;
      port = e.ports[0] || false;
      if (port) port.onmessage = () => { there = true; };
    };
    addEventListener('message', hear);
    frame.addEventListener('load', () => {
      loads += 1;
      if (loads > 1) stop();
      // The message of the page may arrive just after the load of its frame.
      else setTimeout(() => { if (!there) stop(); }, 3000);
    });
    frame.src = run || f.tool.run;
    if (!d.open) d.showModal();
  }

  async function versions(id) {
    const d = dialog();
    d.innerHTML = `<div><header><h2 id="udtools-title">${esc(T.versions)}</h2></header><section><p class="text-sm text-muted-foreground">${esc(T.loading)}</p></section><footer>${closeButton()}</footer></div>`;
    if (!d.open) d.showModal();
    const f = find(id);
    try {
      const r = await fetch(`/api/tools/${encodeURIComponent(id)}`, { credentials: 'same-origin', headers: { Accept: 'application/json' } });
      if (!r.ok) throw new Error(String(r.status));
      const a = await r.json();
      const may = f && G[f.sid] && G[f.sid].canEdit;
      const rows = (a.versions || [])
        .map(
          (v, i) =>
            `<article class="item" data-variant="outline" data-size="sm" data-tool-version="${v.number}"><div><h3>${esc(T.version(v.number))}</h3><p>${esc(T.versionLine(v))}</p></div>` +
            `<aside class="flex flex-wrap items-center gap-2"><button type="button" class="btn" data-variant="outline" data-size="xs" data-tool-start="${esc(id)}" data-run="${esc(v.run)}">${esc(T.start)}</button>` +
            download(id, v.number, 'xs') +
            (may && i > 0 ? `<button type="button" class="btn" data-variant="ghost" data-size="xs" data-tool-restore="${esc(id)}" data-n="${v.number}">${esc(T.restore)}</button>` : '') +
            `</aside></article>`,
        )
        .join('');
      d.innerHTML = `<div><header><h2 id="udtools-title">${esc(T.versions)}: ${esc(a.title)}</h2></header><section class="scrollbar -mx-4 grid min-h-0 gap-2 overflow-y-auto px-4"><div class="item-group" role="list">${rows}</div></section><footer>${closeButton()}</footer></div>`;
    } catch (e) {
      d.close();
      toast(T.failed);
    }
  }

  function addForm(sid) {
    const d = dialog();
    d.innerHTML = `<form data-tool-form="${esc(sid)}"><header><h2 id="udtools-title">${esc(T.add)}</h2><p>${esc(T.addHint)}</p></header><section class="grid gap-2">` +
      `<div class="field"><label class="label" for="udtool-name">${esc(T.name)}</label><input class="input" id="udtool-name" data-tool-in="name" required maxlength="121"></div>` +
      `<div class="field"><label class="label" for="udtool-title">${esc(T.title)}</label><input class="input" id="udtool-title" data-tool-in="title" maxlength="200"></div>` +
      `<div class="field"><label class="label" for="udtool-start">${esc(T.startFile)}</label><input class="input" id="udtool-start" data-tool-in="start" value="index.html" maxlength="300"></div>` +
      `<div class="field"><label class="label" for="udtool-files">${esc(T.files)}</label><input class="input" id="udtool-files" type="file" multiple data-tool-in="files" required></div>` +
      `</section><footer>${closeButton()}<button type="submit" class="btn">${esc(T.upload)}</button></footer></form>`;
    if (!d.open) d.showModal();
  }

  const b64 = (buf) => {
    let s = '';
    const bytes = new Uint8Array(buf);
    for (let i = 0; i < bytes.length; i += 0x8000) s += String.fromCharCode.apply(null, bytes.subarray(i, i + 0x8000));
    return btoa(s);
  };

  async function upload(form) {
    const sid = form.dataset.toolForm;
    const val = (k) => form.querySelector(`[data-tool-in="${k}"]`).value.trim();
    const picked = [...form.querySelector('[data-tool-in="files"]').files];
    // Files chosen from a folder keep their path below it; single files their name.
    const files = await Promise.all(
      picked.map(async (f) => ({ path: (f.webkitRelativePath || f.name).split('/').slice(f.webkitRelativePath ? 1 : 0).join('/'), content: b64(await f.arrayBuffer()) })),
    );
    try {
      const r = await fetch(`/api/places/${encodeURIComponent(sid)}/tools`, {
        method: 'POST',
        credentials: 'same-origin',
        headers: json,
        body: JSON.stringify({ name: val('name'), title: val('title'), start: val('start') || 'index.html', files }),
      });
      if (r.status === 400) return toast(T.invalid);
      if (!r.ok) throw new Error(String(r.status));
      dialog().close();
      toast(T.added);
      load(sid);
    } catch (e) {
      toast(e.message === '403' ? T.notAllowed : T.failed);
    }
  }

  async function act(method, url, done, sid) {
    try {
      const r = await fetch(url, { method, credentials: 'same-origin', headers: json });
      if (!r.ok) throw new Error(String(r.status));
      toast(done);
      if (sid) load(sid);
    } catch (e) {
      toast(e.message === '403' ? T.notAllowed : T.failed);
    }
  }

  document.addEventListener('click', (e) => {
    const t = e.target && e.target.closest && e.target.closest('[data-tool-start],[data-tool-versions],[data-tool-add],[data-tool-delete],[data-tool-restore],[data-tool-close]');
    if (!t) return;
    if (t.dataset.toolClose !== undefined) return dialog().close();
    if (t.dataset.toolStart) return start(t.dataset.toolStart, t.dataset.run);
    if (t.dataset.toolVersions) return versions(t.dataset.toolVersions);
    if (t.dataset.toolAdd) return addForm(t.dataset.toolAdd);
    const f = find(t.dataset.toolDelete || t.dataset.toolRestore);
    if (!f) return;
    if (t.dataset.toolDelete) {
      if (window.confirm(T.confirmDelete(f.tool.title))) act('DELETE', `/api/tools/${encodeURIComponent(f.tool.id)}`, T.deleted, f.sid);
      return;
    }
    dialog().close();
    act('POST', `/api/tools/${encodeURIComponent(f.tool.id)}/versions/${encodeURIComponent(t.dataset.n)}/restore`, T.restored, f.sid);
  });

  document.addEventListener('submit', (e) => {
    const form = e.target && e.target.closest && e.target.closest('[data-tool-form]');
    if (!form) return;
    e.preventDefault();
    upload(form);
  });

  return { T, galleryHtml, reload: load };
})();
