// SPDX-License-Identifier: MIT

// @ in the text of a page (T-217): the editor offers the people who may read the page, as the comment fields do. What it
// asks and how the list looks is the app's assets/app/mentions.js (window.UDMentions); this is only its place in
// CodeMirror. Code mentions nobody, so nothing is offered there.
import { StateEffect, StateField, Prec } from '@codemirror/state';
import { EditorView, ViewPlugin, showTooltip, keymap } from '@codemirror/view';
import { syntaxTree } from '@codemirror/language';
import { MARKER } from './blocks.js';

function inCode(state, pos) {
  for (let node = syntaxTree(state).resolveInner(pos, 1); node; node = node.parent) {
    if (/Code/.test(node.name)) return true;
  }
  return false;
}

// The text of the block a line stands in: what lies between the marker lines around it.
function blockAt(doc, number) {
  let first = number;
  let last = number;
  while (first > 1 && !MARKER.test(doc.line(first - 1).text)) first--;
  while (last < doc.lines && !MARKER.test(doc.line(last + 1).text)) last++;
  return doc.sliceString(doc.line(first).from, doc.line(last).to);
}

export function mentionMenu(object) {
  const app = () => window.UDMentions;
  if (!object || !app()) return [];
  const set = StateEffect.define();

  const pick = (view, n) => {
    const open = view.state.field(menu, false);
    if (!open) return false;
    const insert = open.items[n].insert + ' ';
    view.dispatch({
      changes: { from: open.from, to: view.state.selection.main.head, insert },
      selection: { anchor: open.from + insert.length },
      effects: set.of(null),
      userEvent: 'input.complete',
    });
    app().crowd(object, blockAt(view.state.doc, view.state.doc.lineAt(open.from).number));
    return true;
  };

  const menu = StateField.define({
    create: () => null,
    update(value, tr) {
      for (const e of tr.effects) if (e.is(set)) return e.value;
      if (!value) return value;
      // Writing or moving the cursor closes it until the next answer; what the editor writes itself (saving puts its
      // marker lines) only moves it along.
      if (tr.isUserEvent('input') || tr.isUserEvent('delete') || tr.isUserEvent('select')) return null;
      return tr.docChanged ? { ...value, from: tr.changes.mapPos(value.from, 1) } : value;
    },
    provide: (field) =>
      showTooltip.from(field, (value) =>
        value
          ? {
              pos: value.from,
              above: false,
              create: (view) => {
                const dom = document.createElement('div');
                const draw = () => {
                  const open = view.state.field(field);
                  if (open) dom.replaceChildren(app().list(open.items, open.cur, (n) => pick(view, n)));
                };
                draw();
                return { dom, update: draw };
              },
            }
          : null,
      ),
  });

  const asking = ViewPlugin.fromClass(
    class {
      constructor(view) {
        this.view = view;
        this.n = 0;
      }

      update(u) {
        if (!u.docChanged && !u.selectionSet) return;
        const n = ++this.n;
        if (!u.transactions.some((tr) => tr.isUserEvent('input.type') || tr.isUserEvent('delete'))) return;
        const { head, empty } = u.state.selection.main;
        if (!empty) return;
        const line = u.state.doc.lineAt(head);
        const before = line.text.slice(0, head - line.from);
        const found = app().query(before);
        if (!found) {
          // A name typed to its end by hand: say who is told, or that they cannot read the page. Enter ends one too.
          const end = head === line.from && line.number > 1 ? u.state.doc.line(line.number - 1).text + ' ' : before;
          const done = app().finished.exec(end);
          if (done && !inCode(u.state, Math.max(0, head - 2))) {
            const typed = head === line.from && line.number > 1 ? line.number - 1 : line.number;
            app().report(object, done[1], true, blockAt(u.state.doc, typed));
          }
          return;
        }
        const from = line.from + found.from;
        if (inCode(u.state, from)) return;
        app()
          .people(object, found.query)
          .then((items) => {
            if (n !== this.n || !items.length || !this.view.dom.isConnected) return;
            this.view.dispatch({ effects: set.of({ from, items, cur: 0 }) });
          });
      }

      destroy() {
        this.n++;
      }
    },
  );

  const step = (view, by) => {
    const open = view.state.field(menu, false);
    if (!open) return false;
    view.dispatch({ effects: set.of({ ...open, cur: (open.cur + by + open.items.length) % open.items.length }) });
    return true;
  };
  const take = (view) => {
    const open = view.state.field(menu, false);
    return !!open && pick(view, open.cur);
  };

  return [
    menu,
    asking,
    // Left for good, the list goes; a redraw of the workspace only takes the focus for a moment.
    EditorView.domEventHandlers({
      blur(_, view) {
        setTimeout(() => {
          if (view.dom.isConnected && !view.hasFocus && view.state.field(menu, false)) view.dispatch({ effects: set.of(null) });
        }, 0);
        return false;
      },
    }),
    Prec.highest(
      keymap.of([
        { key: 'ArrowDown', run: (view) => step(view, 1) },
        { key: 'ArrowUp', run: (view) => step(view, -1) },
        { key: 'Enter', run: take },
        { key: 'Tab', run: take },
        {
          key: 'Escape',
          run(view) {
            if (!view.state.field(menu, false)) return false;
            view.dispatch({ effects: set.of(null) });
            return true;
          },
        },
      ]),
    ),
  ];
}
