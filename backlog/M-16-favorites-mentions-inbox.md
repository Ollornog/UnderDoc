---
id: M-16
type: Milestone
title: Favorites, mentions and inbox
status: erledigt
sprint: S7
rest_points: 0
rank: 11
blocked_by: [M-5]
tags: [ui, people]
created: 2026-11-06
---

What concerns one person is in one place. This needs known users and comments from M-5.

**Done when this is true:**

- Favorites and recently viewed documents per user, each with its own view in nav1.
- Favorite collections move from the browser (M-14) to the account.
- `@name` in a comment or page mentions a person.
- An inbox tab lists mentions and replies, with read and unread.
- A mention grants nothing: if the person cannot read the document, the author is told, and the inbox reveals no content.
- Mail notifications are optional per user.
- The owner of a page that uses something deleted, moved or given a new master gets a notice with the choice of ADR-22,
  when the one deleting may not edit that page.

**Closed on 2027-01-02:** built; the notice on delete, move and new master is met by T-223.

Waits for the maintainer: mail notifications.
