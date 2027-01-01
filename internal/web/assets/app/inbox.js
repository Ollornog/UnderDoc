// SPDX-License-Identifier: MIT

// The inbox (T-97, T-36, docs/page-kinds.md#the-inbox): what waits for the person in one view of nav1, with its count. Three sections:
// the proposals of agents in reviewed places to decide (T-35), the changes of agents to human documentation nobody
// checked yet (T-36), and the notices about pages of theirs. Each entry opens its page, where the proposal or the change
// is decided as always; a notice is marked as read when it is opened. The lists come from /api/inbox, read when the
// workspace starts, every minute after, after a notice is opened, and when kinds.js has checked, taken back, accepted
// or dropped something (UDInbox.load); the count in nav1 answers from that memory. It is a
// part of the core and draws through the register of modules (docs/modules.md#the-script-of-a-module). Every word it
// shows stands in T, so a translation finds them in one place.
(function () {
  'use strict';

  const T = UDI18n.table('inbox', {
    view: 'Inbox',
    proposals: 'Proposals',
    toCheck: 'To check',
    notices: 'Notices',
    proposal: (title, by) => `${title}: proposed by ${by}`,
    newPage: (title, by) => `New page in ${title}, by ${by}`,
    newFile: (title, by) => `New file in ${title}, by ${by}`,
    restore: (title, by) => `Back from the trash into ${title}, by ${by}`,
    older: ' (older than what you may read)',
    stale: ' (the page changed since)',
    change: (title, by) => `${title}: changed by an agent for ${by}`,
    deleted: (title, by) => `${title}: a block deleted by an agent for ${by}`,
    agentFor: (name) => `an agent for ${name}`,
    reply: (title, who) => `${who} replied to your comment on ${title}`,
    mention: (title, who) => `${who} mentioned you on ${title}`,
    times: (n) => `${n} times`,
    master: (title, who, ref) => `${who} moved ${ref} into ${title}, which you own`,
    copy: (title, who, ref) => `${who} deleted ${ref}, which ${title} embeds; keep a copy there or remove the embedding`,
    copyUnnamed: (title) => `Something ${title} embeds was deleted`,
    removed: (title, who, ref) => `${who} deleted ${ref}, which ${title} embeds`,
    removedUnnamed: (title) => `Something ${title} embeds was deleted`,
    moved: (title, who, ref) => `${who} moved something ${title} embeds to ${ref}`,
    movedUnnamed: (title) => `Something ${title} embeds was moved`,
    unread: '● ',
  });

  // Reading the list again: once a minute, and right after the person acted (see above).
  const every = 60 * 1000;
  let box = { notices: [], toCheck: [], proposals: [], counts: { notices: 0, unread: 0, toCheck: 0, proposals: 0 } };
  let helpers = null;
  let started = false;

  // Only a person in the browser with the database has an inbox (/api/state: user.inbox); an agent, a key or the
  // mockup sees no entry and reads nothing. S is the state of the shell, there once it calls a hook.
  const mine = () => {
    try {
      return !!(S && S.real && S.user && S.user.inbox === true);
    } catch (e) {
      return false;
    }
  };

  async function load() {
    if (!helpers) return;
    try {
      const r = await helpers.api('/api/inbox', { headers: { Accept: 'application/json' } });
      if (!r.ok) return;
      const got = await r.json();
      if (!got || !got.counts || JSON.stringify(got) === JSON.stringify(box)) return;
      box = got;
      helpers.render();
    } catch (e) {
      // Offline or a server without the database: the inbox keeps what it had.
    }
  }

  // The first hook of the shell hands the helpers; the reading starts once, not with every draw.
  function start(H) {
    helpers = H;
    if (started || !mine()) return;
    started = true;
    setTimeout(load, 0);
    setInterval(load, every);
  }

  const count = (n, total) => (total > n.length ? `${n.length} of ${total}` : String(total));

  // A notice is said in the language of the workspace from its parts; a kind without words here would come as the server
  // says it. What the person could not read comes without an address (T-223).
  const noticeText = (n) => {
    if (!T[n.kind]) return n.text;
    const who = n.agent ? T.agentFor(n.by) : n.by;
    const unnamed = !n.ref && { copy: T.copyUnnamed, removed: T.removedUnnamed, moved: T.movedUnnamed }[n.kind];
    // What went or moved is named as an embedding shows it, "Errors · #b2", where its title came along.
    const hash = (n.ref || '').indexOf('#');
    const what = n.source ? [n.source, hash < 0 ? '' : n.ref.slice(hash)].filter(Boolean).join(' · ') : n.ref;
    const said = unnamed ? unnamed(n.title) : T[n.kind](n.title, who, what);
    // One unread notice stands for all that came since (T-217).
    return n.times > 1 ? `${said} (${T.times(n.times)})` : said;
  };

  UDModules.register({
    id: 'inbox',
    core: true,
    get views() {
      return mine() ? [{ id: 'inbox', name: T.view, icon: 'mail' }] : [];
    },
    badge(view, H) {
      start(H);
      return (box.counts.proposals || 0) + (box.counts.toCheck || 0) + (box.counts.unread || 0);
    },
    sections(view, H) {
      start(H);
      return [
        { id: 'proposals', name: `${T.proposals} (${count(box.proposals, box.counts.proposals)})`, icon: 'check' },
        { id: 'check', name: `${T.toCheck} (${count(box.toCheck, box.counts.toCheck)})`, icon: 'ai' },
        { id: 'notices', name: `${T.notices} (${box.counts.unread}/${box.counts.notices})`, icon: 'flag' },
      ];
    },
    list(view, sec, H) {
      start(H);
      if (sec === 'check') {
        return box.toCheck.map((c) => ({ act: 'open', arg: c.page, icon: 'ai', name: (c.deleted ? T.deleted : T.change)(c.title, c.by) }));
      }
      if (sec === 'notices') {
        return box.notices.map((n) => ({ act: 'notice', arg: `${n.id}/${n.page}`, icon: 'flag', name: (n.read ? '' : T.unread) + noticeText(n) }));
      }
      const label = { page: T.newPage, file: T.newFile, restore: T.restore };
      return box.proposals.map((p) => ({
        act: 'proposal',
        arg: `${p.op}/${p.object}`,
        icon: 'check',
        name: (label[p.op] || T.proposal)(p.title, p.by) + (p.older ? T.older : '') + (p.stale ? T.stale : ''),
      }));
    },
    actions: {
      open(id, H) {
        H.open(id);
      },
      // A proposal opens its page, where it waits. One of a file or of a folder of the view Files (T-124: a new file, a
      // version, notes) and a restore into a place open the proposals that wait on it at once (kinds.js), as such an
      // object has no page with a head.
      proposal(arg, H) {
        const [op, ...rest] = String(arg).split('/');
        const id = rest.join('/');
        if (['file', 'version', 'notes', 'restore'].includes(op) && window.UDKinds && UDKinds.openProposals) UDKinds.openProposals(id);
        else H.open(id);
      },
      async notice(arg, H) {
        const [id, ...page] = String(arg).split('/');
        try {
          await H.api(`/api/inbox/notices/${encodeURIComponent(id)}/read`, { method: 'POST', headers: { Accept: 'application/json' } });
        } catch (e) {
          // The page opens all the same; the notice stays unread.
        }
        await load();
        if (page.join('/')) H.open(page.join('/'));
      },
    },
  });

  window.UDInbox = { T, load };
})();
