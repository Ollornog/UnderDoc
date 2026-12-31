---
type: Bug
title: A search test fails when OpenSearch is slow to create its index
status: erledigt
id: B-20
milestone: M-30
points: 1
sprint: SA
created: '2026-12-31'
---
# B-20 — A search test fails when OpenSearch is slow to create its index

TestSearchTermsOfAnAgent/opensearch failed in 2 of 4 runs under load: creating the index runs into the 30 s timeout of the client. The app repeats the step in its indexer; the test does not. Done when: the test waits for the index the way the app does (no longer timeout, no retry around the assertion), green 3 times in a row under load.
