// SPDX-License-Identifier: MIT

// A password typed as text (ADR-7, 2026-11-20): what the editor asks about before it saves, and what it leaves alone.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { findPlain, isLabel } from '../src/plain.js';

const values = (md) => findPlain(md).filter((f) => !f.partial).map((f) => f.value);

test('a label, a colon or an equals sign, and one word', () => {
  for (const [md, want] of [
    ['Router password: hunter2', 'hunter2'],
    ['**Password:** hunter2!', 'hunter2!'],
    ['- WLAN-Passwort = Sommer2026', 'Sommer2026'],
    ['> Kennwort: Tür#42a', 'Tür#42a'],
    ['PIN: 4711', '4711'],
    ['API key: sk_live_abcdef', 'sk_live_abcdef'],
    ['Adminpasswort: x9!kLm', 'x9!kLm'],
    ['Password: `Q8z!r2`', 'Q8z!r2'],
    ['Token = **abcd1234**', 'abcd1234'],
    ['Password: _ab12_', 'ab12'],
    ['**Password: hunter2**', 'hunter2'],
    ['**Password:** **hunter2**', 'hunter2'],
  ]) {
    assert.deepEqual(values(md), [want], md);
  }
});

test('a * or _ at the edge of a value is part of it', () => {
  for (const [md, want] of [
    ['Router password: pw-Xy7_', 'pw-Xy7_'],
    ['Password: hunt2__', 'hunt2__'],
    ['Password: hunt2*', 'hunt2*'],
    ['Password: _abc12', '_abc12'],
    ['**Password:** hunter2_', 'hunter2_'],
    ['| Password | hunter2_ |', 'hunter2_'],
  ]) {
    assert.deepEqual(values(md), [want], md);
  }
});

test('the positions name the value in the text', () => {
  const md = 'Intro\n\nRouter password: hunter2\nend';
  const [f] = findPlain(md);
  assert.equal(md.slice(f.from, f.to), 'hunter2');
});

test('a row of a table', () => {
  const md = '| Device | Password |\n|---|---|\n| Router | x |\n\n| Password | hunter2 |\n| User | anna |';
  assert.deepEqual(values(md), ['hunter2']);
});

// T-84: a column headed by a label, as an import reads a table (plain.Cell in Go), and a label and its value within a
// cell. The row of heads names columns: a head after a head with a label is no value.
test('a column of a table', () => {
  for (const [md, want] of [
    ['| Device | Password |\n|---|---|\n| Router | hunter2 |\n| Switch | `Q8z!r2` |', ['hunter2', 'Q8z!r2']],
    ['| Password | Notes | Owner |\n| :--- | ---: | --- |\n| hunter2 | the router | anna |', ['hunter2']],
    ['| Device | Password |\n| Router | hunter2 |', []],
    ['| Device | Password |\n|---|---|\n| Router | x |\n\n| Switch | hunter2 |', []],
    ['| Device | Password |\n|---|---|\n| Router | *** |\n| Switch | n/a |', []],
    ['| Device | Password |\n|---|---|\ntext\n| Switch | hunter2 |', []],
    ['| Router | pw: hunter2 |', ['hunter2']],
    ['| Device | Note |\n|---|---|\n| Router | Kennwort = Tür#42a |', ['Tür#42a']],
    ['| Device | Password |\n|---|---|\n| Router | see the vault |', []],
    ['| Device | Password |\n|---|---|\n| Router | pw: hunter2 |', ['hunter2']],
    ['| Key | Value |\n|---|---|\n| Password | hunter2 |\n| User | anna |', ['hunter2']],
  ]) {
    assert.deepEqual(values(md), want, md);
  }
});

// The heads of a table of two columns may be a key and its value (review of T-84, as TestTheHeadsOfTwoColumnsAreAlsoAPair).
test('the heads of two columns are also a pair', () => {
  for (const [md, want] of [
    ['| Password | hunter2SECRET |\n|---|---|', ['hunter2SECRET']],
    ['| Password | hunter2SECRET |\n|---|---|\n| x7Kq9z | a |', ['hunter2SECRET', 'x7Kq9z']],
    ['| Password | Notes |\n|---|---|\n| hunter2 | the router |', ['Notes', 'hunter2']],
    ['| Password | hunter2SECRET |\n|---|---|\n| User | admin |', ['hunter2SECRET', 'User']],
    ['| Password | |\n|---|---|\n| hunter2 | |', ['hunter2']],
    ['| Password | hunter2SECRET | Note |\n|---|---|---|\n| x7Kq9z | a | b |', ['x7Kq9z']],
    ['| Device | Password |\n|---|---|\n| Router | hunter2 |', ['hunter2']],
    ['| Device | hunter2SECRET |\n|---|---|', []],
  ]) {
    assert.deepEqual(values(md), want, md);
  }
});

test('nothing in code or comments', () => {
  for (const md of [
    '```ini\npassword = hunter2\n```',
    '~~~\nPassword: hunter2\n~~~',
    '    password: hunter2',
    '\tpassword: hunter2',
    'Run `mysql --password=hunter2` once.',
    '`password: hunter2`',
    '<!-- password: hunter2 -->',
    '<!--\npassword: hunter2\n-->',
    '```\n```not closed\npassword: hunter2\n```',
  ]) {
    assert.deepEqual(values(md), [], md);
  }
});

test('comments over several lines: hidden inside, read again after the end', () => {
  // CodeQL js/bad-tag-filter flags the `<!--.*?-->` of findPlain: it does not match a comment with newlines. It is applied
  // to one line at a time, and the state of an open comment carries over to the next lines, so these cases pin that.
  for (const md of [
    '<!--\nline one\npassword: hunter2\nline three\n-->',
    'text <!-- open\npassword: hunter2\n-->',
    '<!-- a --> <!-- b\npassword: hunter2\n--> <!-- c -->',
    '<!--\n\tpassword: hunter2\n-->',
  ]) {
    assert.deepEqual(values(md), [], md);
  }
  assert.deepEqual(values('<!--\nnote\n--> password: hunter2'), ['hunter2']);
  assert.deepEqual(values('<!-- a\nb -->\npassword: hunter2'), ['hunter2']);
  assert.deepEqual(values('<!-- a --> password: hunter2 <!-- b -->'), ['hunter2']);
  // An unclosed comment hides everything after it, as in a renderer.
  assert.deepEqual(values('<!--\npassword: hunter2'), []);
});

test('placeholders, sentences, references and links are not values', () => {
  for (const md of [
    'Password: ***',
    'Password: …',
    'Password: xxxx',
    'Password: <password>',
    'Password: {{password}}',
    'Password: n/a',
    'Password: none',
    'Password: ask Bob',
    'Password: siehe unten',
    'Password: ::secret{id="7k2m9q4x1c"}',
    'Password: https://vault.example.org/item',
    'Password: [the vault](https://example.org)',
    'Password: abc',
    'Boarding pass: A1234',
    'Time: 12:30',
    'The password: of the router is long',
    'Passwords are kept in the vault: never here',
  ]) {
    assert.deepEqual(values(md), [], md);
  }
});

test('a value of 1 to 3 characters may still be typed', () => {
  assert.deepEqual(findPlain('Router password: hu').map((f) => [f.value, f.partial]), [['hu', true]]);
  assert.deepEqual(findPlain('Router password: ***'), []);
  assert.deepEqual(findPlain('Router password: hunter2').map((f) => f.partial), [false]);
});

test('labels', () => {
  assert.equal(isLabel('Router password'), true);
  assert.equal(isLabel('**Secret**'), true);
  assert.equal(isLabel('1. pwd'), true);
  assert.equal(isLabel('Topping'), false);
  assert.equal(isLabel('The long name of the password of the router'), false);
});
