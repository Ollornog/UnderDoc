---
type: Bug
title: A key or an agent removes the app password of its person
status: erledigt
id: B-60
milestone: M-14
points: 1
created: '2027-01-01'
---
# B-60 — A key or an agent removes the app password of its person

Making an app password for the network share was refused to agents (a key, OAuth, an app password), removing it was not: a program with a person's key could end their access over the share. Found in the review of B-58.

**Done when:** removing is refused to an agent as making is, the person in the browser still removes it, with a test and docs (en and de).
