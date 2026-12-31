---
type: Bug
title: The browser test of the rights dialog expects no Who writes here
status: erledigt
id: B-24
milestone: M-31
points: 1
sprint: SA
created: '2026-12-31'
---
# B-24 — The browser test of the rights dialog expects no Who writes here

Since T-187 the rights dialog shows the part **Who writes here** where it showed **Agents**; `TestTheRightsDialog`
(internal/browsertest/rights_test.go) still named the old part and failed on the sprint branch. Done when: the test
names the new part, sets people only on the collection and checks that the page shows *People only from Team* with the
choice of the mode set to the one from above; green 3 times; the browser tests of rights, lists and trash pass.
