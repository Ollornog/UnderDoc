// SPDX-License-Identifier: MIT

// The language of the interface (T-32, T-179). English is the source and stands in the T tables of the scripts; the
// German words stand in i18n/de.js under the same names. A script asks for its table once, as UDI18n.table('name',
// {...}), and gets it in the language chosen: in the profile, kept at the account (<html data-language>) and in this
// browser; else what the browser asks for. A change of the language loads the page again. It is loaded after
// i18n/de.js and before every other script of the workspace.
window.UDI18n = (() => {
  'use strict';

  const root = document.documentElement;
  const known = (l) => l === 'en' || l === 'de';
  let stored = '';
  try { stored = localStorage.getItem('ud.lang') || ''; } catch { /* private window */ }
  const chosen = (root.dataset && root.dataset.language) || '';
  const asks = String((navigator.languages && navigator.languages[0]) || navigator.language || '');
  let lang = [chosen, stored, asks.toLowerCase().split('-')[0]].find(known) || 'en';
  root.lang = lang;

  // What this browser chose before the account could keep it goes to the account once.
  const keep = (value) => (root.dataset && 'accountLanguage' in root.dataset
    ? fetch('/api/language', { method: 'PUT', credentials: 'same-origin', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ language: value }) }).catch(() => {})
    : Promise.resolve());
  if (!chosen && known(stored)) keep(stored);

  const plain = (v) => v !== null && typeof v === 'object' && !Array.isArray(v);

  // The table of one script in the chosen language: what German has no words for stays English.
  function merge(source, words) {
    if (!words) return source;
    const out = { ...source };
    for (const [key, value] of Object.entries(words)) out[key] = plain(value) && plain(source[key]) ? merge(source[key], value) : value;
    return out;
  }

  // What the server says when it refuses is English for programs; the person reads it in the chosen language.
  let patterns;
  function said(message) {
    const words = lang === 'de' && window.UD_DE && window.UD_DE.said;
    if (!words || typeof message !== 'string') return message;
    if (Object.hasOwn(words, message)) return words[message];
    if (!patterns) {
      patterns = Object.entries(words).filter(([en]) => /%[sdw]/.test(en))
        .map(([en, de]) => [new RegExp(`^${en.split(/%[sdw]/).map((s) => s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')).join('([\\s\\S]*?)')}$`), de]);
    }
    for (const [match, de] of patterns) if (match.test(message)) return message.replace(match, de);
    return message;
  }

  // Why something does not show, as the server says it: a sentence may follow the name of a file or a page
  // ("Report: ..."), it dates a version in English, and a file too large names what there is too much of.
  const BROKEN = 'embeds a table that does not show';
  function why(message) {
    if (lang !== 'de' || typeof message !== 'string' || !message) return message;
    if (message.startsWith(`${BROKEN}: `)) return `${said(BROKEN)}: ${why(message.slice(BROKEN.length + 2))}`;
    let out = said(message);
    const at = message.indexOf(': ');
    if (out === message && at > 0) return `${message.slice(0, at)}: ${why(message.slice(at + 2))}`;
    out = out.replace(/(mehr als \d+ )(.+)$/, (all, before, what) => before + said(what));
    out = out.replace(/(Buchstaben aus )(.+?)(, deshalb)/, (all, before, scripts, after) => before + said(scripts) + after);
    return out.replace(/(\d{1,2} [A-Z][a-z]{2} \d{4})\)$/, (all, day) => `${new Date(day).toLocaleDateString('de-DE', { day: '2-digit', month: '2-digit', year: 'numeric' })})`);
  }

  return {
    lang,
    said,
    why,
    // For toLocaleString and its kin, so dates and numbers follow the chosen language, not the browser's.
    locale: lang === 'de' ? 'de-DE' : 'en-US',
    table: (name, source) => (lang === 'de' ? merge(source, window.UD_DE && window.UD_DE[name]) : source),
    set(value) {
      if (!known(value)) return;
      try { localStorage.setItem('ud.lang', value); } catch { /* private window: the account keeps it */ }
      keep(value).then(() => { if (value !== lang) location.reload(); });
    },
  };
})();
