// SPDX-License-Identifier: MIT

// A password typed as text (ADR-7, 2026-11-20): `Router password: hunter2` in a page instead of a password of the page.
// The editor asks before such a value is saved, so it never reaches a block, a version, the search or the log. Without
// CodeMirror, so `node --test` checks it.

// The last words of a label that names a password: password, passwort and kennwort also at the end of a word
// (adminpasswort), the others as words of their own.
const LABEL = /(?:password|passwort|kennwort|(?:^|[\s_-])(?:passphrase|pwd?|pin|secret|geheimnis|token|api[\s_-]?key))$/;

// What stands in for a value instead of being one.
const PLACEHOLDER = /^(?:\*+|•+|\.{2,}|…+|x{3,}|-+|_+|\?+|n\/?a|none|keine?s?|tbd|todo|redacted|hidden|changeme|<[^>]*>|\{\{.*\}\}|\[.*\]|\(.*\))$/i;

const FENCE = /^ {0,3}(`{3,}|~{3,})/;

// The row under the head of a table, `|---|:---:|`.
const DELIMITER = /^\s*\|?\s*:?-+:?\s*(?:\|\s*:?-+:?\s*)*\|?\s*$/;

/** blank keeps the length of a text and puts spaces in place of what is not to be looked at. */
const blank = (s) => s.replace(/[^\n]/g, ' ');

/**
 * label tells whether a key, as it stands before `:` or `=` or in a cell of a table, names a password: at most four
 * words and 40 characters, without the marks of Markdown around it.
 */
export function isLabel(key) {
  const k = key
    .replace(/^\s*(?:(?:[-*+]|\d+[.)])\s+|>\s*)*/, '')
    .replace(/[*_~]/g, '')
    .trim()
    .toLowerCase();
  if (!k || k.length > 40 || k.split(/\s+/).length > 4) return false;
  return LABEL.test(k);
}

/** count tells how often mark stands in text. */
const count = (text, mark) => text.split(mark).length - 1;

/**
 * valueAt finds the value that follows a label in text from start on: one word of 4 to 200 characters, maybe in bold or
 * in inline code. It answers [from, to, partial] within text, or null; partial is a word of 1 to 3 characters, which
 * may be the start of a value still being typed.
 *
 * The marks of emphasis (* and _) around the value are dropped only when they are Markdown: the end of a bold label
 * before a space (`**Password:** x`), a pair around the value (`**x**`), or the close of a bold that opened before
 * the label (`**Password: x**`). Any other * or _ belongs to the value: `hunter2_` keeps its last character.
 */
function valueAt(text, start, end) {
  let from = start;
  for (;;) {
    while (from < end && /\s/.test(text[from])) from++;
    const closing = /^[*_]+(?=\s)/.exec(text.slice(from, end));
    if (!closing) break;
    from += closing[0].length;
  }
  let to = end;
  while (to > from && /\s/.test(text[to - 1])) to--;
  while (to - from > 1 && /[*_]/.test(text[from]) && text[to - 1] === text[from]) {
    from++;
    to--;
  }
  const close = /[*_]+$/.exec(text.slice(from, to));
  if (close && !/[*_]/.test(text[from]) && count(text.slice(0, start), close[0]) % 2 === 1) to -= close[0].length;
  if (text[from] === '`') {
    const close = text.indexOf('`', from + 1);
    if (close < 0 || close + 1 !== to) return null;
    from++;
    to--;
  }
  const value = text.slice(from, to);
  if (!value || value.length > 200 || /\s|`/.test(value)) return null;
  if (PLACEHOLDER.test(value) || value.startsWith('::secret{') || value.includes('://') || value.startsWith('[')) return null;
  return [from, to, value.length < 4];
}

/**
 * inCell finds the value in a cell of a table, from start to end of text (T-84): the whole cell where the cell to its
 * left (left) or the head of its column (head) names a password, else a label and its value within the cell. code is
 * text with inline code and comments blanked, where labels are looked for.
 */
function inCell(text, code, start, end, left, head) {
  if (left || head) {
    const range = valueAt(text, start, end);
    if (range) return range;
  }
  for (let k = start; k < end; k++) {
    if (code[k] === ':' || code[k] === '=') {
      if (k === start || !isLabel(code.slice(start, k))) return null;
      return valueAt(text, k + 1, end);
    }
  }
  return null;
}

/**
 * findPlain lists the values in md that look like passwords typed as text: [{from, to, value, partial}], positions
 * within md; partial marks a value of 1 to 3 characters, too short to ask about, which the editor does not save while
 * it is being typed. Fenced and indented code and HTML comments are never looked at, nor a label in inline code; a
 * value in inline code after a label outside it counts.
 */
export function findPlain(md) {
  const out = [];
  let fence = null;
  let comment = false;
  let pos = 0;
  const lines = md.split('\n');
  // heads tells, in the rows of a table under its head, which columns are headed by a label; table whether the line
  // before was a row of a table.
  let heads = null;
  let table = false;
  for (let n = 0; n < lines.length; n++) {
    const line = lines[n];
    const at = pos;
    pos += line.length + 1;
    const before = table;
    table = false;
    if (!before) heads = null;
    const f = FENCE.exec(line);
    if (fence) {
      if (f && f[1][0] === fence[0] && f[1].length >= fence.length && !line.slice(f[0].length).trim()) fence = null;
      continue;
    }
    if (f) {
      fence = f[1];
      continue;
    }
    // The rest of a line after the end of a comment is read like any other text.
    let rest = line;
    if (comment) {
      const end = line.indexOf('-->');
      if (end < 0) continue;
      comment = false;
      rest = blank(line.slice(0, end + 3)) + line.slice(end + 3);
    } else if (/^(?: {4}|\t)/.test(line)) continue;
    // Comments and inline code keep their length but are not read: no label hides in them.
    let seen = rest;
    for (let open = seen.indexOf('<!--'); open >= 0; open = seen.indexOf('<!--')) {
      const end = seen.indexOf('-->', open + 4);
      if (end < 0) {
        // Still open at the end of the line: the next lines belong to the comment.
        comment = true;
        seen = seen.slice(0, open) + blank(seen.slice(open));
        break;
      }
      seen = seen.slice(0, open) + blank(seen.slice(open, end + 3)) + seen.slice(end + 3);
    }
    const code = seen.replace(/`[^`\n]*`/g, blank);
    const found = (range) => range && out.push({ from: at + range[0], to: at + range[1], value: line.slice(range[0], range[1]), partial: range[2] });
    if (/^\s*\|/.test(code)) {
      // A row of a table (T-84, as plain.Cell in Go): a cell after a cell with a label, a cell under a head with a
      // label, or a label and its value within a cell. The row of heads (the first, with the delimiter under it) is
      // read only for labels within its cells, as heads name columns, not values; but the second of two heads after
      // one with a label is a value as well, and the first heads its column all the same (review of T-84).
      table = true;
      if (DELIMITER.test(code)) continue;
      const cells = [];
      let start = code.indexOf('|') + 1;
      for (let k = start; k <= code.length; k++) {
        if (k === code.length || (code[k] === '|' && code[k - 1] !== '\\')) {
          cells.push([start, k]);
          start = k + 1;
        }
      }
      const head = !before && n + 1 < lines.length && DELIMITER.test(lines[n + 1]);
      const label = (c) => isLabel(code.slice(cells[c][0], cells[c][1]));
      // As plain.PairHead in Go: two heads, the first a label. The empty cell after a closing bar is none, and an empty
      // second head holds no value anyway.
      const texts = cells.map((cell) => code.slice(cell[0], cell[1])).filter((t, c) => c < cells.length - 1 || t.trim() !== '');
      const pair = head && texts.length === 2 && isLabel(texts[0]);
      cells.forEach((cell, c) => {
        const left = (!head || pair) && c > 0 && label(c - 1);
        const under = !head && heads !== null && c < heads.length && heads[c];
        found(inCell(seen, code, cell[0], cell[1], left, under));
      });
      if (head) heads = cells.map((_, c) => label(c));
      continue;
    }
    const sep = code.search(/[:=]/);
    if (sep <= 0 || !isLabel(code.slice(0, sep))) continue;
    found(valueAt(seen, sep + 1, seen.length));
  }
  return out;
}
