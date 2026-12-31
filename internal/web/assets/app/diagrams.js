// SPDX-License-Identifier: MIT
/* Mermaid diagrams (T-3). The server marks a ```mermaid block as figure[data-mermaid] and keeps its text, with the
   values it embeds already in it. Mermaid writes inline styles, which the policy of the workspace forbids, and it reads
   text anyone may have written; so it draws in a frame of its own (assets/app/mermaid/frame.html): sandboxed, without an
   origin of its own, with a policy that allows inline styles and nothing else. This side sends the text and shows the SVG
   it gets back as an image, where nothing in it can run. A diagram is drawn once per text and theme; each redraw of the
   window takes the same picture again. */
(() => {
  const DRAWN = new Map();
  const waiting = new Map();
  let frame = null, ready = null, next = 0;

  const T = UDI18n.table('diagrams', {
    nothing: 'Mermaid drew nothing.',
    frame: 'Diagrams',
    noAnswer: 'The frame of the diagrams does not answer.',
    tooLong: 'Mermaid took too long.',
    picture: 'Diagram',
    saveSVG: 'Save as SVG',
    savePNG: 'Save as PNG',
    failed: (why) => `This diagram cannot be drawn: ${why}`,
  });

  const version = () => (document.querySelector('script[src*="/assets/app/diagrams.js"]')?.src.split('?v=')[1]) || '';
  const theme = () => (document.documentElement.classList.contains('dark') ? 'dark' : 'default');

  window.addEventListener('message', (e) => {
    if (!frame || e.source !== frame.contentWindow) return;
    const d = e.data || {};
    if (d.ready) { ready.resolve(); return; }
    const w = waiting.get(d.id);
    if (!w) return;
    waiting.delete(d.id);
    if (typeof d.svg === 'string') w.ok(d.svg); else w.fail(new Error(String(d.error || T.nothing)));
  });

  function opened() {
    if (ready) return ready.promise;
    let resolve, reject;
    const promise = new Promise((ok, fail) => { resolve = ok; reject = fail; });
    ready = { promise, resolve };
    frame = document.createElement('iframe');
    frame.setAttribute('sandbox', 'allow-scripts');
    frame.setAttribute('aria-hidden', 'true');
    frame.tabIndex = -1;
    frame.title = T.frame;
    frame.dataset.diagrams = '';
    // Out of sight, but laid out: Mermaid measures its text.
    Object.assign(frame.style, { position: 'fixed', left: '-10000px', top: '0', width: '1200px', height: '800px', border: '0', visibility: 'hidden' });
    frame.src = '/assets/app/mermaid/frame.html?v=' + encodeURIComponent(version());
    document.body.append(frame);
    setTimeout(() => reject(new Error(T.noAnswer)), 20000);
    return promise;
  }

  async function draw(source, look) {
    await opened();
    const id = 'd' + (++next);
    return new Promise((ok, fail) => {
      waiting.set(id, { ok, fail });
      // The frame has no origin of its own, so the message cannot name one; it holds only the text of the diagram.
      frame.contentWindow.postMessage({ id, source, theme: look }, '*');
      setTimeout(() => { if (waiting.delete(id)) fail(new Error(T.tooLong)); }, 20000);
    });
  }

  // The views of a network plan of several sites (T-78): one panel at a time. The one picked stays through a redraw of
  // the page, by the files the plan came from.
  const PICKED = new Map();
  function views() {
    for (const box of document.querySelectorAll('[data-netviews]')) {
      const pick = PICKED.get(box.dataset.netviews) || '0';
      for (const b of box.querySelectorAll('[data-netpick]')) {
        const on = b.dataset.netpick === pick;
        if (b.getAttribute('aria-pressed') === String(on)) continue;
        b.setAttribute('aria-pressed', String(on));
        b.dataset.variant = on ? 'default' : 'outline';
      }
      for (const p of box.querySelectorAll('[data-netpanel]')) if (p.hidden === (p.dataset.netpanel === pick)) p.hidden = !p.hidden;
    }
  }
  document.addEventListener('click', (e) => {
    const b = e.target.closest('[data-netpick]');
    if (!b) return;
    PICKED.set(b.closest('[data-netviews]').dataset.netviews, b.dataset.netpick);
    views();
    mount();
  });

  // A diagram of a network plan is saved as the SVG Mermaid drew, or as a PNG of it at twice its size.
  function save(href, name) {
    const a = document.createElement('a');
    a.href = href;
    a.download = name;
    document.body.append(a);
    a.click();
    a.remove();
  }
  async function png(svg) {
    const img = new Image();
    img.src = 'data:image/svg+xml;charset=utf-8,' + encodeURIComponent(svg);
    await img.decode();
    // A canvas holds only so many pixels; a very large plan is drawn smaller.
    const scale = Math.min(2, 8000 / Math.max(img.naturalWidth, img.naturalHeight));
    const canvas = document.createElement('canvas');
    canvas.width = Math.ceil(img.naturalWidth * scale);
    canvas.height = Math.ceil(img.naturalHeight * scale);
    const ctx = canvas.getContext('2d');
    ctx.fillStyle = theme() === 'dark' ? '#000' : '#fff';
    ctx.fillRect(0, 0, canvas.width, canvas.height);
    ctx.drawImage(img, 0, 0, canvas.width, canvas.height);
    return new Promise((ok, fail) => canvas.toBlob((blob) => (blob ? ok(blob) : fail(new Error(T.nothing))), 'image/png'));
  }
  function downloads(fig, svg) {
    const row = document.createElement('div');
    row.className = 'flex flex-wrap gap-2';
    row.dataset.diagram = '';
    for (const [kind, label] of [['svg', T.saveSVG], ['png', T.savePNG]]) {
      const b = document.createElement('button');
      b.type = 'button';
      b.className = 'btn';
      b.dataset.variant = 'outline';
      b.dataset.size = 'sm';
      b.dataset.save = kind;
      b.textContent = label;
      b.addEventListener('click', async () => {
        const name = (fig.dataset.netdiagram || 'diagram').replace(/[^\p{L}\p{N}._-]+/gu, '_') + '.' + kind;
        if (kind === 'svg') { save('data:image/svg+xml;charset=utf-8,' + encodeURIComponent(svg), name); return; }
        try {
          const url = URL.createObjectURL(await png(svg));
          save(url, name);
          setTimeout(() => URL.revokeObjectURL(url), 60000);
        } catch (e) {
          b.textContent = T.failed(String(e.message || e));
        }
      });
      row.append(b);
    }
    return row;
  }

  function mount() {
    views();
    for (const fig of document.querySelectorAll('figure[data-mermaid]')) {
      const pre = fig.querySelector('pre'), code = pre && pre.querySelector('code');
      // A view that is not shown is drawn when it is picked.
      if (!code || fig.closest('[data-netpanel][hidden]')) continue;
      const look = theme(), source = code.textContent, key = look + '\n' + source;
      if (fig.dataset.drawn === key) continue;
      const d = DRAWN.get(key);
      if (!d) {
        DRAWN.set(key, { state: 'drawing' });
        draw(source, look).then((svg) => DRAWN.set(key, { state: 'done', svg }), (e) => DRAWN.set(key, { state: 'failed', error: String(e.message || e) })).then(mount);
        continue;
      }
      if (d.state === 'drawing') continue;
      fig.dataset.drawn = key;
      fig.querySelectorAll('[data-diagram]').forEach((n) => n.remove());
      if (d.state === 'done') {
        const img = document.createElement('img');
        img.className = 'max-w-full';
        img.dataset.diagram = '';
        img.alt = T.picture;
        img.src = 'data:image/svg+xml;charset=utf-8,' + encodeURIComponent(d.svg);
        pre.hidden = true;
        fig.prepend(img);
        if (fig.hasAttribute('data-netdiagram')) img.after(downloads(fig, d.svg));
      } else {
        const note = document.createElement('div');
        note.className = 'alert';
        note.dataset.diagram = '';
        note.setAttribute('role', 'status');
        const text = document.createElement('section');
        text.textContent = T.failed(d.error);
        note.append(text);
        pre.hidden = false;
        fig.prepend(note);
      }
    }
  }

  new MutationObserver(() => { if (document.querySelector('figure[data-mermaid]')) mount(); })
    .observe(document.documentElement, { childList: true, subtree: true });
  // A change of the theme draws the diagrams in its colours.
  new MutationObserver(() => mount()).observe(document.documentElement, { attributes: true, attributeFilter: ['class'] });
  window.UDDiagrams = { mount };
})();
