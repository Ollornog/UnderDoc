---
type: Task
title: Chrome under load sometimes does not answer a navigation for 30 s
status: erledigt
sprint: S1
id: T-73
milestone: M-30
points: 2
created: '2026-12-14'
---
# T-73 — Chrome under load sometimes does not answer a navigation for 30 s

Seen twice in load tests of 2026-12-14 (1 of 30, 1 of 7 runs): Page.navigate got no answer for 30 s, a stylesheet request hung 32 s in the trail. Find out whether Chrome or the test server hangs.

**Found (2026-12-29): Chrome hangs, not the test server.** A headless Chrome asks the session bus for the desktop portal and holds its requests until that answers, up to the 25 s reply timeout of D-Bus: with a mute portal `Page.navigate` gets no answer for 30 s and the server sees no request. A mute systemd of the session costs 25 s, a mute keyring 3 s; a session bus, system bus, accessibility bus or X server that takes a connection and never answers stops Chrome already at `Target.createTarget`. The tests now start Chrome without the four (`withoutDesktop`, `TestChromeAsksNothingOfTheDesktop`). The two hangs of 2026-12-14 carry the same signs; that the desktop answered slowly then is not proven, only that it hangs Chrome in exactly this way.
