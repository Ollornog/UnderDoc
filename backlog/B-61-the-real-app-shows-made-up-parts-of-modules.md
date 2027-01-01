---
type: Bug
title: The real app shows made-up parts of modules
status: erledigt
id: B-61
milestone: M-14
points: 2
created: '2027-01-01'
---
# B-61 — The real app shows made-up parts of modules

The switches of the modules in the workspace were fixed to on and never set from the server: the real app showed the button and drawer of an AI that answered with made-up text, also with the module off, "Also ask AI" in the search, and a made-up bookmark type and import.

**Done when:** the switches come from the modules of the server, a module that is off shows nothing, the drawer of the mockup is not offered (the module AI answers in the search), the real app has no sample data, /dev/ui keeps the mockup, and a browser test covers the modules off and on.
