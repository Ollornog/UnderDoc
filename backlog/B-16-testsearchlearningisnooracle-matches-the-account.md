---
type: Bug
title: TestSearchLearningIsNoOracle matches the account id inside an asset hash
status: erledigt
id: B-16
milestone: M-12
points: 1
created: '2026-12-15'
---
# B-16 — TestSearchLearningIsNoOracle matches the account id inside an asset hash

Found on 2026-12-15: internal/web/search_learning_test.go looks for the id "1003" as a substring of the whole admin page. The release hash in the ?v= of the asset links can hold it (hash 1c2651003392: 8 of 8 runs red). Check the page without the versions of its assets, without weakening what the test says: the page names nobody.
