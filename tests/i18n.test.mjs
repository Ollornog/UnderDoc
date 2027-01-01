// SPDX-License-Identifier: MIT

// The interface in German (T-32). Two rules:
//  1. Every English table of a script (UDI18n.table) has its German words in i18n/de.js, key for key, and de.js has no
//     word without an English source.
//  2. Text of the interface outside such a table is not translated. The files that still have some are listed with
//     their number in i18n-pending.json. A new one turns this red, and so does a number that is higher than what is left:
//     the list only shrinks. After translating, `I18N_UPDATE=1 node --test tests/i18n.test.mjs` lowers the numbers.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readdirSync, readFileSync, writeFileSync, existsSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { join, relative } from 'node:path';
import vm from 'node:vm';

const root = fileURLToPath(new URL('..', import.meta.url));
const app = join(root, 'internal/web/assets/app');
const pendingFile = join(root, 'tests/i18n-pending.json');

const scripts = [
  ...readdirSync(app).filter((n) => n.endsWith('.js') && n !== 'i18n.js').map((n) => join(app, n)),
  ...readdirSync(join(root, 'internal/web/modassets')).map((m) => join(root, 'internal/web/modassets', m, 'script.js')).filter(existsSync),
  ...readdirSync(join(root, 'web/editor/src')).filter((n) => n.endsWith('.js')).map((n) => join(root, 'web/editor/src', n)),
].sort();

const TABLE = /UDI18n\.table\('([a-z]+)', (\{[\s\S]*?\n(?:  )?\})\)/g;

function tables() {
  const out = {};
  for (const file of scripts) {
    for (const [, name, literal] of readFileSync(file, 'utf8').matchAll(TABLE)) {
      assert.ok(!(name in out), `two tables are named ${name}`);
      out[name] = vm.runInNewContext(`(${literal})`, {});
    }
  }
  return out;
}

function german() {
  const window = {};
  vm.runInNewContext(readFileSync(join(app, 'i18n/de.js'), 'utf8'), { window });
  return window.UD_DE;
}

const kind = (v) => (Array.isArray(v) ? 'array' : typeof v);

// What differs in shape between the English table and the German words.
function differences(en, de, path, out = []) {
  // An empty English map is filled by key in German only: the server sends the English words.
  if (kind(en) === 'object' && kind(de) === 'object' && Object.keys(en).length === 0) return out;
  if (de === undefined) out.push(`${path}: no German entry`);
  else if (en === undefined) out.push(`${path}: German entry without an English source`);
  else if (kind(en) !== kind(de)) out.push(`${path}: ${kind(en)} in English, ${kind(de)} in German`);
  else if (kind(en) === 'function' && en.length !== de.length) out.push(`${path}: takes ${en.length} values in English, ${de.length} in German`);
  else if (kind(en) === 'array' && en.length !== de.length) out.push(`${path}: ${en.length} entries in English, ${de.length} in German`);
  else if (kind(en) === 'array' || kind(en) === 'object') {
    for (const k of new Set([...Object.keys(en), ...Object.keys(de)])) differences(en[k], de[k], `${path}.${k}`, out);
  }
  return out;
}

// The string and template literals of a script, comments and regular expressions left out. The values of a template
// stand in it as \0; the literals inside them are yielded too. With statement, only the one statement that begins at
// start is read; stop is where it ends.
function literals(source, start = 0, statement = false) {
  const out = [];
  let i = start;
  let last = '';
  const code = (end) => {
    let depth = 0;
    let open = 0;
    while (i < source.length) {
      const c = source[i];
      if (c === end && depth === 0) return;
      if (statement && end === '') {
        if (c === ';' && open === 0) { i++; return; }
        if ('([{'.includes(c)) open++;
        if (')]}'.includes(c)) open--;
        if (c === '}' && open === 0 && source[i + 1] === '\n') { i++; return; }
      }
      if (c === '/' && source[i + 1] === '/') { while (i < source.length && source[i] !== '\n') i++; continue; }
      if (c === '/' && source[i + 1] === '*') { i = source.indexOf('*/', i + 2) + 2; continue; }
      if (c === '/' && (last === '' || '(,=:[!&|?{};+-*%<>~^'.includes(last) || /\breturn\s*$/.test(source.slice(i - 8, i)))) {
        let inClass = false;
        for (i++; i < source.length && source[i] !== '\n'; i++) {
          if (source[i] === '\\') i++;
          else if (source[i] === '[') inClass = true;
          else if (source[i] === ']') inClass = false;
          else if (source[i] === '/' && !inClass) break;
        }
        i++;
        last = 'a';
        continue;
      }
      if (c === '\'' || c === '"') { quoted(c); last = 'a'; continue; }
      if (c === '`') { template(); last = 'a'; continue; }
      if (c === '{') depth++;
      if (c === '}') depth--;
      if (!/\s/.test(c)) last = c;
      i++;
    }
  };
  const quoted = (q) => {
    let s = '';
    for (i++; i < source.length && source[i] !== q && source[i] !== '\n'; i++) s += source[i] === '\\' ? source[++i] : source[i];
    i++;
    out.push(s);
  };
  const template = () => {
    let s = '';
    for (i++; i < source.length && source[i] !== '`'; i++) {
      if (source[i] === '\\') s += source[++i];
      else if (source[i] === '$' && source[i + 1] === '{') {
        i += 2;
        last = '{';
        code('}');
        s += '\0';
      } else s += source[i];
    }
    i++;
    out.push(s);
  };
  code('');
  out.stop = i;
  return out;
}

// The made-up content of the gallery /dev/ui (T-106) stays English. A mark covers the one statement that directly
// follows it, and that statement is data: it holds no button, message or labelled control of the interface.
const MOCK = '/* i18n:mock */';
const NOT_DATA = /<button|toast\(|aria-label=|placeholder=|title="/;

function mocked(source, file) {
  const spans = [];
  for (let at = source.indexOf(MOCK); at >= 0; at = source.indexOf(MOCK, at + 1)) {
    const from = at + MOCK.length;
    const to = literals(source, from, true).stop;
    const found = NOT_DATA.exec(source.slice(from, to));
    assert.equal(found, null, `${file}:${source.slice(0, at).split('\n').length}: a mock mark covers data only, not ${found?.[0]}`);
    spans.push([at, to]);
  }
  return spans;
}

function unmocked(source, file) {
  let out = '';
  let done = 0;
  for (const [from, to] of mocked(source, file)) {
    out += source.slice(done, from);
    done = Math.max(done, to);
  }
  return out + source.slice(done);
}

// Literals that read like text and are none: a value compared with, a name, the attributes of a link.
const NOT_TEXT = {
  // The product name, the names of the three navigations, the languages in their own words, a CSS class and the name the
  // browser gives dragged files.
  'internal/web/assets/app/demo.js': ['UnderDoc', 'Nav1', 'Nav2', 'Nav3', 'English', 'Deutsch', 'dropgap held', 'Files'],
  'internal/web/assets/app/kinds.js': ['an agent moved'],
  // The names of the languages in their own words, and four actions of the log the server names.
  'internal/web/assets/app/rights.js': ['English', 'Deutsch', 'link wrong password', 'log expired', 'invitation refused', 'history for later readers'],
  'internal/web/assets/app/phone.js': ['Nav1'],
  'internal/web/modassets/bookmarks/script.js': ['" target="_blank" rel="noopener noreferrer nofollow" referrerpolicy="no-referrer">'],
  'internal/web/modassets/lists/script.js': ['Row', 'Field'],
  'internal/web/modassets/news/script.js': ['" target="_blank" rel="noopener noreferrer nofollow" referrerpolicy="no-referrer">'],
  'web/editor/src/save.js': ['changed elsewhere'],
  // The names of the parts of a Markdown tree (lezer) and a CSS class.
  'web/editor/src/editor.js': ['dropgap held cm-ud-gap', 'Emphasis', 'Strikethrough', 'Link', 'Image', 'Blockquote', 'Task', 'Table'],
};

const TECHNICAL = new Set(['use strict', 'Accept','Enter', 'Escape', 'Tab', 'Backspace', 'Delete', 'Home', 'End', 'Shift', 'Control', 'Meta', 'Alt', 'Arrow', 'Object', 'Array', 'String', 'Number', 'Boolean']);

// The pieces of one literal a person would read: the words of the labelling attributes and the text between tags.
function readable(literal) {
  const found = [];
  for (const [, value] of literal.matchAll(/(?:aria-label|title|placeholder|alt)="([^"]*)"/g)) {
    if (/[A-Za-z]{2}/.test(value.replaceAll('\0', ''))) found.push(value);
  }
  for (const piece of literal.replace(/<[^<>]*>/g, '\n').split(/[\n\0]/)) {
    const s = piece.trim();
    const word = /^([A-Z][a-z]+)[.…:?!]?$/.exec(s);
    // A key or header name is one only as a whole literal; between tags the same word is a button.
    if (s === literal && TECHNICAL.has(s)) continue;
    if (word ||/(?:^|[\s“"(])[A-Za-z]{2,} [a-z]{2,}(?=$|[\s.…:?!,)”"])/.test(s)) found.push(s);
  }
  return found;
}

const rawTexts = (source, file) => literals(unmocked(source.replace(TABLE, "UDI18n.table('$1', {})"), file))
  .flatMap(readable).filter((s) => !NOT_TEXT[file]?.includes(s));
const textsOf = (file) => rawTexts(readFileSync(join(root, file), 'utf8'), file);

test('a mock mark covers the next statement and nothing with a control in it', () => {
  const marked = `${MOCK}\nconst d = { a: ['Old offer notes', \`x \${'Tower tasks'}\`] };\nsay('Still counted here');`;
  assert.deepEqual(rawTexts(marked, 'x.js'), ['Still counted here']);
  const fn = `${MOCK}\nfunction f() { return 'Old offer notes'; }\nsay('Still counted here');`;
  assert.deepEqual(rawTexts(fn, 'x.js'), ['Still counted here']);
  assert.throws(() => rawTexts(`${MOCK}\nconst d = '<button>Save</button>';`, 'x.js'), /data only/);
  assert.throws(() => rawTexts(`${MOCK}\nconst d = () => toast('Saved it');`, 'x.js'), /data only/);
});

test('every literal listed as no text is still there', () => {
  for (const [file, list] of Object.entries(NOT_TEXT)) {
    const all = literals(readFileSync(join(root, file), 'utf8')).flatMap(readable);
    for (const s of list) assert.ok(all.includes(s), `${file}: ${s} is gone, take it off NOT_TEXT`);
  }
});

test('every English table has its German words, and no German word is left over', () => {
  const en = tables();
  const de = german();
  assert.ok(Object.keys(en).length >= 9, `only ${Object.keys(en).length} tables found`);
  // said has no English table: its keys are the server's own messages, checked below.
  const { said, ...tabled } = de;
  assert.deepEqual(differences(en, tabled, 'table'), []);
});

// The kinds of notices are those of the last migration that sets the CHECK of notices (B-74): the inbox says each from its
// parts, in the language of the workspace, so a new kind needs its words in both tables.
test('every kind of notice is said in the inbox in German', () => {
  const dir = join(root, 'internal/db/migrations');
  const checks = readdirSync(dir).sort().flatMap((n) =>
    [...readFileSync(join(dir, n), 'utf8').matchAll(/notices_kind_check CHECK \(kind IN \(([^)]*)\)\)/g)].map((m) => m[1]));
  const kinds = [...checks.at(-1).matchAll(/'([a-z]+)'/g)].map((m) => m[1]);
  assert.ok(kinds.length >= 6, `only ${kinds.join(', ')} found`);
  const en = tables().inbox;
  const de = german().inbox;
  assert.deepEqual(kinds.filter((k) => typeof en[k] !== 'function' || typeof de[k] !== 'function'), []);
});

test('the language is the account\'s choice, then this browser\'s, then what the browser asks for; a word German lacks stays English', () => {
  const load = ({ account = '', stored = null, asks = 'en-US', signedIn = false } = {}) => {
    const window = { UD_DE: { x: { a: 'A-de', nested: { b: 'B-de' } } } };
    const sent = [];
    const dataset = { ...(account && { language: account }), ...(signedIn && { accountLanguage: '' }) };
    vm.runInNewContext(readFileSync(join(app, 'i18n.js'), 'utf8'), {
      window,
      document: { documentElement: { dataset } },
      localStorage: { getItem: () => stored },
      navigator: { language: asks, languages: [asks] },
      fetch: (url, o) => { sent.push([url, o.method, o.body]); return Promise.resolve(); },
    });
    return { t: window.UDI18n.table('x', { a: 'A', c: 'C', nested: { b: 'B', d: 'D' } }), lang: window.UDI18n.lang, sent };
  };
  assert.deepEqual({ ...load().t }, { a: 'A', c: 'C', nested: { b: 'B', d: 'D' } });
  const de = load({ asks: 'de-DE' }).t;
  assert.deepEqual([de.a, de.c, de.nested.b, de.nested.d], ['A-de', 'C', 'B-de', 'D']);
  assert.equal(load({ asks: 'fr-FR' }).lang, 'en');
  assert.equal(load({ stored: 'en', asks: 'de-DE' }).lang, 'en');
  assert.equal(load({ account: 'de', stored: 'en' }).lang, 'de');
  // A choice this browser kept before goes to the account that has none, and only then.
  assert.deepEqual(load({ stored: 'de', signedIn: true }).sent, [['/api/language', 'PUT', '{"language":"de"}']]);
  assert.deepEqual(load({ stored: 'de', account: 'en', signedIn: true }).sent, []);
  assert.deepEqual(load({ stored: 'de' }).sent, []);
});

// The messages the workspace can get: the words the handlers write themselves and the database errors they pass on.
const goFiles = (dir) => readdirSync(join(root, dir)).filter((n) => n.endsWith('.go') && !n.endsWith('_test.go')).map((n) => readFileSync(join(root, dir, n), 'utf8'));

function serverMessages() {
  const web = goFiles('internal/web');
  const db = goFiles('internal/db').join('\n');
  const unquote = (s) => JSON.parse(`"${s}"`);
  const out = new Set();
  for (const source of web) for (const [, s] of source.matchAll(/"error": +"((?:[^"\\]|\\.)+)"/g)) out.add(unquote(s));
  const used = new Set(web.flatMap((source) => [...source.matchAll(/\bdb\.(Err\w+)/g)].map((m) => m[1])));
  for (const name of used) {
    const found = db.match(new RegExp(`(?:^|\\s)${name}\\s*=\\s*(?:errors\\.New|fmt\\.Errorf)\\(("(?:[^"\\\\]|\\\\.)*"(?:\\s*\\+\\s*"(?:[^"\\\\]|\\\\.)*")*)`, 'm'));
    if (found) out.add([...found[1].matchAll(/"((?:[^"\\]|\\.)*)"/g)].map((m) => unquote(m[1])).join(''));
  }
  return [...out];
}

test('every message of the server has its German words', () => {
  const words = german().said;
  // A message the code goes on writing ends in a space or a bracket; the table has it with %s for the rest.
  const like = (key) => new RegExp(`^${key.split(/%[sdw]/).map((s) => s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')).join('[\\s\\S]*?')}$`);
  const has = (m) => Object.hasOwn(words, m) || Object.keys(words).some((k) => (/%[sdw]/.test(k) && like(k).test(m)) || (/[ (]$/.test(m) && k.startsWith(m)));
  const messages = serverMessages();
  assert.ok(messages.length > 100, `only ${messages.length} messages found: the search is broken`);
  assert.deepEqual(messages.filter((m) => !has(m)), []);
});

// What the workspace shows besides the handlers' own words and the database errors (T-202): errors of the other
// packages, sentences with values, and the names of what UnderDoc brings. Read from the Go sources, per group, so that a
// group whose source moved turns this red too.
function otherMessages() {
  const source = (file) => readFileSync(join(root, 'internal', file), 'utf8');
  // A literal may be joined of several, in either kind of quotes.
  const joined = (x) => [...x.matchAll(/"(?:[^"\\]|\\.)*"|`[^`]*`/g)].map(([s]) => (s[0] === '`' ? s.slice(1, -1) : JSON.parse(s))).join('');
  const all = (file, re) => [...source(file).matchAll(re)].map((m) => joined(m[1]));
  const LIT = '((?:"(?:[^"\\\\]|\\\\.)*"|`[^`]*`)(?:\\s*\\+\\s*(?:"(?:[^"\\\\]|\\\\.)*"|`[^`]*`))*)';
  const re = (before) => new RegExp(before + LIT, 'g');
  const sentinel = (file, names) => all(file, re(`\\b(?:${names})\\s*=\\s*(?:errors\\.New|fmt\\.Errorf)\\(`));
  const web = readdirSync(join(root, 'internal/web')).filter((n) => n.endsWith('.go') && !n.endsWith('_test.go')).map((n) => `web/${n}`);
  // Composed: the refusal of an invitation and the notes of the audit log around it, the history setting, and what Samba
  // adds to a sentence of the database.
  const roles = all('web/accounts.go', re('return fmt\\.Sprintf\\(')).filter((m) => m.includes(' carries '));
  const [operator] = all('web/accounts.go', re('"nobody is invited: " \\+ err\\.Error\\(\\) \\+\\s*'));
  const [behalf] = all('web/accounts.go', re('err\\.Error\\(\\)\\+'));
  const history = all('db/history_setting.go', re('\\b(?:false|true): '));
  const invitations = [...roles.map((m) => `nobody is invited: ${m}${operator}`), ...roles.map((m) => `${m}${behalf}%s`),
    ...all('web/accounts.go', re('db\\.LogInvited, "", fmt\\.Sprintf\\(')),
    ...all('web/accounts.go', re('db\\.LogInviteRefused, "", ')).map((m) => `${m}%s`)];
  assert.equal(invitations.length, 7, 'the sentences of an invitation were not all read');
  assert.equal(history.length, 2, 'the words of the history setting were not read');
  const samba = [['ErrSambaName', 1], ['ErrSambaMode', 2]].flatMap(([name, n]) => {
    const [base] = sentinel('db/samba.go', name);
    const added = all('web/samba.go', re(`db\\.${name}\\.Error\\(\\) \\+ `));
    assert.ok(added.length >= n, `what Samba adds to ${name} was not read`);
    return added.map((m) => base + m);
  });
  const kindErrors = ['connector/records/records.go', 'connector/remote/remote.go']
    .flatMap((f) => all(f, re('(?:errors\\.New|fmt\\.Errorf)\\('))).filter((m) => /^(url|records): /.test(m)).map((m) => `%w: ${m}`);
  // Why a source does not answer: the words of the service, and those of the remote protocol.
  const reasons = [...all('connector/service.go', re('return ')).filter((m) => /^(did |cancelled|the )/.test(m)),
    ...all('connector/remote/remote.go', re('Says: (?:fmt\\.Sprintf\\()?'))];
  const [bookmarkBase] = sentinel('db/bookmarks.go', 'ErrBookmarkURL');
  const [target] = sentinel('connector/targets.go', 'ErrTarget');
  return {
    'why a source does not answer': reasons,
    'bookmark address': all('bookmarks/url.go', re('Err\\w+\\s*= errors\\.New\\(')).map((m) => `${bookmarkBase}: ${m}`),
    'target of a source': [`%w: url: ${target}UNDERDOC_SOURCE_TARGETS)`],
    invitations,
    'history setting': [`${history[0]} → ${history[1]}`, `${history[1]} → ${history[0]}`],
    'samba composed': samba,
    'source setup': kindErrors,
    'accounts through the gate': [...sentinel('web/accounts.go', 'errAccount\\w+|errNotBound|errRoleAllowlist'),
      ...all('web/accounts.go', re('return http\\.Status\\w+, ')), ...all('web/accounts.go', re('"warning": ')),
      ...all('web/accounts.go', re('const keyRefused = '))],
    'AI': [...sentinel('ai/gateway.go', 'Err\\w+'), ...all('ai/ai.go', re('Says: (?:fmt\\.Sprintf\\()?'))],
    sources: [...sentinel('connector/connector.go', 'ErrNoCredential'),
      ...all('connector/source.go', re('fmt\\.Errorf\\(')).filter((m) => m !== '%w: %v')],
    'source kinds': ['connector/records/records.go', 'connector/remote/remote.go']
      .flatMap((f) => all(f, re('\\b(?:Name|Description):\\s+'))).filter((m) => m !== 'records' && m !== 'url'),
    templates: all('db/templates.go', re('\\b(?:Title|Description): ')),
    feeds: sentinel('feeds/fetch.go', 'ErrFeedURL|ErrNotAllowed'),
    bookmarks: [...sentinel('bookmarks/netscape.go', 'ErrNotBookmarks'), ...all('bookmarks/netscape.go', re('&LimitError\\{(?:fmt\\.Sprintf\\()?'))
      .map((m) => `the bookmark file holds ${m}`)].map((m) => `${m}: nothing was imported`),
    'zip import': all('transfer/zip.go', re('badZip\\(')).map((m) => `zip not taken: ${m}`),
    'export and import of files': [...sentinel('web/export_markdown.go', 'errExportTooLarge'),
      // Not the refusals no script shows: a table is downloaded by a plain link, and programs upload by a link.
      ...web.flatMap((f) => [...all(f, re('refuse\\(http\\.Status\\w+, ')), ...all(f, re('"error": +fmt\\.Sprintf\\('))])
        .filter((m) => m !== '%s' && m !== '%s: nothing was imported' && !/too large to download|^the link is for/.test(m)),
      ...all('web/exchange.go', re('return nil, nil, (?:fmt\\.Sprintf\\()?')).filter(Boolean)],
    samba: sentinel('samba/proto.go', 'ErrDomainName'),
    'data table filter and order': [...sentinel('datapage/filter.go', 'ErrFilter'), ...sentinel('datapage/sort.go', 'ErrSort')],
    'folder source': all('folder/folder.go', re('Message: (?:fmt\\.Sprintf\\()?')),
  };
}

test('every other message the workspace shows has its German words', () => {
  const words = german().said;
  const like = (key) => new RegExp(`^${key.split(/%[sdw]/).map((s) => s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')).join('[\\s\\S]*?')}$`);
  // A sentence the code goes on writing ends in a space.
  const has = (m) => Object.hasOwn(words, m) || Object.keys(words).some((k) => (/%[sdw]/.test(k) && like(k).test(m)) || (m.endsWith(' ') && k.startsWith(m)));
  // And as it arrives, with values in it: the script has to find the words, not only the table hold them.
  const window = { UD_DE: german() };
  vm.runInNewContext(readFileSync(join(app, 'i18n.js'), 'utf8'), { window, document: { documentElement: { dataset: { language: 'de' } } }, localStorage: { getItem: () => null }, navigator: { language: 'de-DE' } });
  const values = { w: 'not a valid source', s: 'x', d: '7', q: '"x"', v: 'y' };
  const arrives = (m) => m.replace(/%([wsdqv])/g, (_, verb) => values[verb]) + (m.endsWith(' ') ? 'x' : '');
  const missing = [];
  for (const [group, messages] of Object.entries(otherMessages())) {
    assert.ok(messages.length > 0, `${group}: no message found: the search is broken`);
    missing.push(...messages.filter((m) => !has(m) || (words[m] !== m && window.UDI18n.said(arrives(m)) === arrives(m))).map((m) => `${group}: ${m}`));
  }
  assert.deepEqual(missing, []);
});

// The sentences as they arrive, with their values: one of each group, in German and left alone in English (T-202).
test('the sentences of the other packages arrive in the chosen language', () => {
  const load = (language) => {
    const window = { UD_DE: german() };
    vm.runInNewContext(readFileSync(join(app, 'i18n.js'), 'utf8'), { window, document: { documentElement: { dataset: { language } } }, localStorage: { getItem: () => null }, navigator: { language: 'en-US' } });
    return window.UDI18n;
  };
  const de = load('de');
  const en = load('en');
  for (const [english, words] of [
    ['anna (gate 7) into group g-1 with read, write; on behalf of 3', 'anna (Gate 7) in die Gruppe g-1 mit read, write; im Auftrag von 3'],
    ['with the history → without the history', 'mit Verlauf → ohne Verlauf'],
    ['a service account is not managed here', 'ein Dienstkonto wird hier nicht verwaltet'],
    ['The AI answered with an error (503).', 'Die KI hat mit einem Fehler geantwortet (503).'],
    ['not a valid source: the setting url is required', 'ungültige Quelle: die Einstellung url ist erforderlich'],
    ['not a valid source: no kind "x"', 'ungültige Quelle: keine Art "x"'],
    ['Meeting notes', 'Besprechungsnotizen'],
    ['zip not taken: "a/b" is there twice', 'ZIP nicht angenommen: "a/b" ist zweimal darin'],
    ['the bookmark file holds more than 100000 entries: nothing was imported', 'die Lesezeichendatei hat mehr als 100000 Einträge: nichts wurde importiert'],
    ['the sheet "Plan" is too large for a page; keep the file and show it as a data table', 'das Blatt "Plan" ist für eine Seite zu groß; behalte die Datei und zeige es als Datentabelle'],
    ['cannot be read: open a.md: permission denied', 'kann nicht gelesen werden: open a.md: permission denied'],
    // The longer sentence wins over "nobody is invited: %s".
    ['nobody is invited: read carries a permission of administrators in the gate (a or b), which an invitation never gives; the gate\'s operator takes the permission off the role, or UnderDoc\'s operator the role off UNDERDOC_ACCOUNTS_ROLES',
      'niemand wird eingeladen: read trägt im Gate ein Recht von Administratoren (a oder b), das eine Einladung nie gibt; der Betreiber des Gates nimmt das Recht von der Rolle, oder der Betreiber von UnderDoc die Rolle aus UNDERDOC_ACCOUNTS_ROLES'],
    ['this instance fetches no feeds from this address', 'diese Instanz holt von dieser Adresse keine Feeds'],
    ['the share signs in the other way: app passwords and a domain are never mixed; here the share takes app passwords', 'die Freigabe meldet auf dem anderen Weg an: App-Passwörter und eine Domäne werden nie gemischt; hier nimmt die Freigabe App-Passwörter'],
    ['the export is too large: export a smaller folder', 'der Export ist zu groß: exportiere einen kleineren Ordner'],
    ['the order cannot be read: columns apart by commas, such as status=open, -plus, title; at most 5', 'die Sortierung ist nicht lesbar: Spalten durch Kommas getrennt, etwa status=open, -plus, title; höchstens 5'],
    ['a bookmark needs a plain http or https address: the address names no host', 'ein Lesezeichen braucht eine gewöhnliche http- oder https-Adresse: die Adresse nennt keinen Host'],
    ['not a valid source: url: the operator does not let sources reach this target (UNDERDOC_SOURCE_TARGETS)', 'ungültige Quelle: url: der Betreiber lässt Quellen dieses Ziel nicht erreichen (UNDERDOC_SOURCE_TARGETS)'],
  ]) {
    assert.equal(de.said(english), words);
    assert.equal(en.said(english), english);
  }
  // Why a source does not answer follows its name.
  assert.equal(de.why('crm: the service answered 503'), 'crm: der Dienst antwortete 503');
  assert.equal(de.why('crm: did not answer within 10s'), 'crm: hat nicht innerhalb von 10s geantwortet');
  assert.equal(de.why('crm: this source needs your credential first: give it in your profile under Sources'), 'crm: diese Quelle braucht zuerst deine Zugangsdaten: Hinterlege sie in deinem Profil unter Quellen');
  assert.equal(en.why('crm: the source failed'), 'crm: the source failed');
});

test('a message of the server is said in the chosen language, what changes in it kept', () => {
  const window = { UD_DE: { said: { 'count for 1 to %d hours': '1 bis $1 Stunden', 'no such page': 'keine solche Seite' } } };
  const run = (language) => {
    vm.runInNewContext(readFileSync(join(app, 'i18n.js'), 'utf8'), { window, document: { documentElement: { dataset: { language } } }, localStorage: { getItem: () => null }, navigator: { language: 'en-US' } });
    return window.UDI18n.said;
  };
  assert.equal(run('de')('no such page'), 'keine solche Seite');
  assert.equal(run('de')('count for 1 to 720 hours'), '1 bis 720 Stunden');
  assert.equal(run('de')('something new'), 'something new');
  assert.equal(run('en')('no such page'), 'no such page');
});

test('why a table of a spreadsheet does not show is said in German, the values kept', () => {
  const window = { UD_DE: german() };
  vm.runInNewContext(readFileSync(join(app, 'i18n.js'), 'utf8'), { window, document: { documentElement: { dataset: { language: 'de' } } }, localStorage: { getItem: () => null }, navigator: { language: 'de-DE' } });
  const { said, why } = window.UDI18n;
  // why(): the file's name in front, the date as German writes it, the word of a limit, and the list of problems.
  assert.equal(why('List.xlsx: this file is too large to show as tables: more than 256 sheets'), 'List.xlsx: diese Datei ist zu groß, um als Tabellen gezeigt zu werden: mehr als 256 Blätter');
  assert.equal(why('Sheet Plan is no longer in List.xlsx (version 2 of 3 Jan 2027)'), 'Blatt Plan ist nicht mehr in List.xlsx (Version 2 vom 03.01.2027)');
  assert.equal(why('embeds a table that does not show: List.xlsx is no longer a spreadsheet'), 'bettet eine Tabelle ein, die nicht angezeigt wird: List.xlsx ist keine Tabellendatei mehr');
  assert.equal(why('embeds block #ab, which is no longer in Home'), 'bettet den Block #ab ein, der nicht mehr in Home ist');
  assert.equal(said('Sheet Plan is no longer in List.xlsx (version 2 of 3 Jan 2027)'), 'Blatt Plan ist nicht mehr in List.xlsx (Version 2 vom 3 Jan 2027)');
  assert.equal(said('Sheet Plan is no longer in List.xlsx'), 'Blatt Plan ist nicht mehr in List.xlsx');
  assert.equal(said('Range A!B2:C3 is hidden in List.xlsx (version 4 of 3 Jan 2027)'), 'Bereich A!B2:C3 ist in List.xlsx ausgeblendet (Version 4 vom 3 Jan 2027)');
  assert.equal(said('this file is too large to show as tables: more than 256 sheets'), 'diese Datei ist zu groß, um als Tabellen gezeigt zu werden: mehr als 256 sheets');
  // The panel puts the word in by itself (sheets.js).
  assert.equal(said('sheets'), 'Blätter');
});

// The list of problems says in German what the writing rules and the folder source say in English (B-37). The sentences
// are read from the Go sources, so a new one without German words turns this red.
test('every writing rule and every message of the folder source has German words', () => {
  const window = { UD_DE: german() };
  vm.runInNewContext(readFileSync(join(app, 'i18n.js'), 'utf8'), { window, document: { documentElement: { dataset: { language: 'de' } } }, localStorage: { getItem: () => null }, navigator: { language: 'de-DE' } });
  const { said, why } = window.UDI18n;
  const source = (file) => readFileSync(join(root, 'internal', file), 'utf8');
  const fill = (s) => s.replace(/%[sq]/g, 'Plan').replace(/%d/g, '7');

  const rules = source('pagekind/rules.go').match(/var texts = map\[string\]\[2\]string\{\n([\s\S]*?)\n\}/)[1];
  // Two literals are no sentence by themselves: the list of kinds stands between them, and the detail of a reference is
  // one of two.
  const sentences = [...rules.matchAll(/"((?:[^"\\]|\\.)*)"/g)].map((m) => JSON.parse(m[0]))
    .filter((s) => !['Choose one of: ', ', ', ', or none.', 'The reference has %s.'].includes(s));
  assert.ok(sentences.length > 30, `only ${sentences.length} sentences of the rules were read`);
  sentences.push('Choose one of: how-to, overview, or none.', 'The reference has no headings.', 'The reference has the heading "Ports" twice.');
  const reports = [...source('library/library.go').matchAll(/lib\.report\([a-z.]+Source, (?:fmt\.Sprintf\()?("(?:[^"\\]|\\.)*")/g)]
    .map((m) => JSON.parse(m[1])).filter((s) => s !== 'broken.Reference');
  assert.ok(reports.length >= 5, `only ${reports.length} messages of the folder source were read`);
  const reasons = [...source('markdown/render.go').matchAll(/r\.fail\(destination, ("[^"]*")\)/g)].map((m) => JSON.parse(m[1]));
  assert.ok(reasons.length >= 4, 'the reasons of the renderer were not read');
  // The rules are said as kinds.js says them, the folder source as the list of problems does.
  for (const s of sentences) assert.notEqual(said(fill(s)), fill(s), `no German for ${s}`);
  for (const s of [...reports, ...reasons, 'no such page', 'ambiguous, fits a.md, b.md']) assert.notEqual(why(fill(s)), fill(s), `no German for ${s}`);
  assert.equal(said('"x" is not a kind of page.'), '"x" ist keine Seitenart.');
  assert.equal(said('The value 50 m is copied from Plan.'), 'Der Wert 50 m ist aus Plan kopiert.');
  assert.equal(why('id "x" is already used by a.md, so this page got a path as its ID'), 'die ID "x" ist schon von a.md belegt, deshalb hat diese Seite einen Pfad als ID bekommen');
  assert.equal(why('id "x" mixes letters of Latin and Cyrillic that look alike, so this page got a path as its ID'), 'die ID "x" mischt ähnlich aussehende Buchstaben aus Latein und Kyrillisch, deshalb hat diese Seite einen Pfad als ID bekommen');
  // A reason of a link follows the link itself.
  assert.equal(why('gone.png: no such image'), 'gone.png: kein solches Bild');
  assert.equal(why('[[Plan]]: ambiguous, fits a.md, b.md'), '[[Plan]]: mehrdeutig, passt auf a.md, b.md');
});

test('text outside the tables only gets less', () => {
  const actual = Object.fromEntries(scripts.map((f) => [relative(root, f), textsOf(relative(root, f)).length]).filter(([, n]) => n > 0));
  const listed = existsSync(pendingFile) ? JSON.parse(readFileSync(pendingFile, 'utf8')) : null;
  if (process.env.I18N_UPDATE) {
    // Lowers what is listed; only the first list is written as found.
    const next = listed === null ? actual : Object.fromEntries(Object.entries(listed).map(([f, n]) => [f, Math.min(n, actual[f] ?? 0)]).filter(([, n]) => n > 0));
    writeFileSync(pendingFile, `${JSON.stringify(next, null, 2)}\n`);
    return;
  }
  for (const file of new Set([...Object.keys(actual), ...Object.keys(listed)])) {
    const now = actual[file] ?? 0;
    const max = listed[file] ?? 0;
    assert.ok(now <= max, `${file}: ${now} texts outside a table, ${max} listed. Put new text into the table of the script (UDI18n.table) and its German into i18n/de.js:\n${textsOf(file).join('\n').slice(0, 1500)}`);
    assert.equal(now, max, `${file}: only ${now} texts are left, lower its number in tests/i18n-pending.json (I18N_UPDATE=1)`);
  }
});
