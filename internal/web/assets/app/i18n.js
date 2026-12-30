// SPDX-License-Identifier: MIT

// The language of the interface (T-32). English is the source and stands in the T tables of the scripts; the German
// words stand in i18n/de.js under the same names. A script asks for its table once, as UDI18n.table('name', {...}),
// and gets it in the language chosen in the profile. German is chosen by the person only, not by the browser, as long as
// parts of the interface are not translated yet (web/editor/test/i18n.test.mjs lists them). A change of the language
// loads the page again. It is loaded after i18n/de.js and before every other script of the workspace.
window.UDI18n = (() => {
  'use strict';

  let lang = 'en';
  try { if (localStorage.getItem('ud.lang') === 'de') lang = 'de'; } catch { /* private window */ }
  document.documentElement.lang = lang;

  const plain = (v) => v !== null && typeof v === 'object' && !Array.isArray(v);

  // The table of one script in the chosen language: what German has no words for stays English.
  function merge(source, words) {
    if (!words) return source;
    const out = { ...source };
    for (const [key, value] of Object.entries(words)) out[key] = plain(value) && plain(source[key]) ? merge(source[key], value) : value;
    return out;
  }

  return {
    lang,
    // For toLocaleString and its kin, so dates and numbers follow the chosen language, not the browser's.
    locale: lang === 'de' ? 'de-DE' : 'en-US',
    table: (name, source) => (lang === 'de' ? merge(source, window.UD_DE && window.UD_DE[name]) : source),
    set(value) {
      try { localStorage.setItem('ud.lang', value); } catch { return; }
      if (value !== lang) location.reload();
    },
  };
})();
