---
type: Task
title: Start the search engines right before the Go tests, and give the web tests their own
status: erledigt
sprint: S1
id: T-72
milestone: M-30
points: 3
created: '2026-12-14'
---
# T-72 — Start the search engines right before the Go tests, and give the web tests their own

From the load test of 2026-12-14: OpenSearch rests for minutes between start and the tests (vet, staticcheck, race build), the host swaps 200 to 500 MB of it out, and internal/web shares the same engine in parallel; one run under heavy host load hit the 30 s client timeout (not reproduced under allowed load). Start the engines right before go test and give internal/web an engine of its own; prove it in the nightly repeat.
