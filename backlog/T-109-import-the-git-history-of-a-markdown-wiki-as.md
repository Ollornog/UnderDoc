---
type: Task
title: Import the Git history of a Markdown wiki as versions
status: offen
id: T-109
milestone: M-17
points: 8
sprint: SA
created: '2026-12-29'
---
# T-109 — Import the Git history of a Markdown wiki as versions

Split from T-22. Read the history with go-git (pure Go, no git in the image); each version of a page from a commit is split into blocks and matched to today's block IDs by LCS over heading and text, renames by git's detection and .umzuege, at most 500 versions per page (older ones named, not imported). The author from Git goes into block_versions.origin_author (migration), author is the importing account, shown as Name (imported); an authors: mapping (mail to code) in underdoc-rights.yaml binds to accounts and never gives a right. Versions carry the commit time; readers at import time get since NULL, later readers follow the tenant setting of T-67; an export with history takes only versions within the horizon of whoever exports. Done when: a synthetic wiki with renames, deletions and authors without accounts round-trips its history, and no right follows from the history.
