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
// stand in it as \0; the literals inside them are yielded too.
function literals(source) {
  const out = [];
  let i = 0;
  let last = '';
  const code = (end) => {
    let depth = 0;
    while (i < source.length) {
      const c = source[i];
      if (c === end && depth === 0) return;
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
  return out;
}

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

const rawTexts = (source) => literals(source.replace(TABLE, "UDI18n.table('$1', {})")).flatMap(readable);

test('every English table has its German words, and no German word is left over', () => {
  const en = tables();
  const de = german();
  assert.ok(Object.keys(en).length >= 9, `only ${Object.keys(en).length} tables found`);
  assert.deepEqual(differences(en, de, 'table'), []);
});

test('German is chosen by the person only, and what has no German word stays English', () => {
  const load = (stored) => {
    const window = { UD_DE: { x: { a: 'A-de', nested: { b: 'B-de' } } } };
    vm.runInNewContext(readFileSync(join(app, 'i18n.js'), 'utf8'), {
      window,
      document: { documentElement: {} },
      localStorage: { getItem: () => stored },
      navigator: { language: 'de-DE' },
    });
    return window.UDI18n.table('x', { a: 'A', c: 'C', nested: { b: 'B', d: 'D' } });
  };
  assert.deepEqual({ ...load(null) }, { a: 'A', c: 'C', nested: { b: 'B', d: 'D' } });
  const de = load('de');
  assert.deepEqual([de.a, de.c, de.nested.b, de.nested.d], ['A-de', 'C', 'B-de', 'D']);
});

test('text outside the tables only gets less', () => {
  const actual = Object.fromEntries(scripts.map((f) => [relative(root, f), rawTexts(readFileSync(f, 'utf8')).length]).filter(([, n]) => n > 0));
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
    assert.ok(now <= max, `${file}: ${now} texts outside a table, ${max} listed. Put new text into the table of the script (UDI18n.table) and its German into i18n/de.js:\n${rawTexts(readFileSync(join(root, file), 'utf8')).join('\n').slice(0, 1500)}`);
    assert.equal(now, max, `${file}: only ${now} texts are left, lower its number in tests/i18n-pending.json (I18N_UPDATE=1)`);
  }
});
