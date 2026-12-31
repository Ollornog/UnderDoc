---
type: Bug
title: A request for a release nobody decides goes with the retention
status: erledigt
id: B-34
milestone: M-30
points: 1
sprint: SA
created: '2026-12-31'
---
# B-34 — A request for a release nobody decides goes with the retention

Found by the review of wave 1 of T-133. `ExpireLog` deleted only releases withdrawn or decided: a request nobody decided
kept its reason and the account behind its pseudonym for good.

Done when: every release goes with the retention of the class audit, at least 30 days after it was asked, but one that
shows names now; the test of the retention in `TestTwoPeopleReleaseTheAuditView` covers a request never decided, one
asked lately and one running; mutation red.
