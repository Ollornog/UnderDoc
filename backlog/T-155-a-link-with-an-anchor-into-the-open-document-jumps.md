---
type: Task
title: A link with an anchor into the open document jumps to the place
status: erledigt
id: T-155
milestone: M-15
points: 2
sprint: S1
created: '2026-12-29'
---
# T-155 — A link with an anchor into the open document jumps to the place

Found with T-154 (ud-fix, older): /o/<file>#page=31 or /o/<page>#<block> on the document already open does nothing; there is no hashchange handler and the click handler for links in pages drops the anchor. Done when: browser test follows such a link and lands on the place; mutation red.
