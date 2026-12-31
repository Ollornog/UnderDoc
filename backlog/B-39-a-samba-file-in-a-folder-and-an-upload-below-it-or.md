---
type: Bug
title: A Samba file in a folder and an upload below it or an agent's proposal deadlock (second path of
  B-32)
status: erledigt
id: B-39
milestone: M-30
points: 2
created: '2026-12-31'
---
# B-39 — A Samba file in a folder and an upload below it or an agent's proposal deadlock (second path of B-32)

Found by the second review of wave 1. ShareNewFile locked its folder FOR UPDATE and then took the counter of the tenant's storage. An upload ending below a library root (a new file in a subfolder, a new version) takes the counter and then holds the space for key share (holdSpace), and an agent's upload into a reviewed folder takes the counter and then the folder for key share (the foreign key of proposals); FOR UPDATE lets no key share through, a deadlock (40P01). Accepting a proposed file into a subfolder meets the same. Done when: ShareNewFile locks its folder FOR NO KEY UPDATE, as B-7 does for uploads; the tests of the three paths pass; a rename or move of the folder still waits for the file over Samba; mutation red.
