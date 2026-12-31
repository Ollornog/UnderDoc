---
type: Task
title: German for the rest of the interface
status: erledigt
id: T-179
milestone: M-14
points: 13
sprint: SA
created: '2026-12-30'
---
# T-179 — German for the rest of the interface

Rest of T-32 (lane ud-de). The mechanism (i18n.js, de.js, profile > Language, tests/i18n.test.mjs with a shrinking pending list) is in. Still English, by the counter: demo.js about 1100 real texts (1533 counted, a quarter is demo content), rights.js 302, editor.js 51, secrets.js 44, sheets.js 40. Not counted: the templates admin, ai, share and message; texts from Go (module and view names, server errors); texts from C22 scripts. Numbers in tables are formatted by the server after the browser language, not the profile; the language is kept by the browser, not the account. German follows the browser language only when the pending list is empty. Done when: the pending list is empty, the check covers templates and Go texts, numbers follow the choice, the choice is kept at the account.
