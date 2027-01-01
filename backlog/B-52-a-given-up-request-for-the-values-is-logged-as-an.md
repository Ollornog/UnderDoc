---
type: Bug
title: A given-up request for the values is logged as an error
status: erledigt
id: B-52
milestone: M-14
points: 1
created: '2027-01-01'
---
# B-52 — A given-up request for the values is logged as an error

A request the client gives up while the values are listed logs ERROR "values failed: context canceled", as other requests do that go through the same handling. Done when: such a request logs no ERROR and its one line carries status 499, and a test checks it.
