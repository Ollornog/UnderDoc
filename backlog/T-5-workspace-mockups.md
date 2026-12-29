---
id: T-5
type: Task
title: Build workspace mockups in several variants and choose
status: erledigt
sprint: S3
points: 5
milestone: M-14
tags: [ui, mockup]
created: 2026-11-06
---

Pages that can be clicked through, with made-up content and C22 styling, in two or three variants per question. The current
navigation is the baseline. They are thrown away afterwards.

1. **Three views (ADR-15):** names and placement of the Workspace, Files and Resources tabs, and how an object in two views looks.
2. **Workspace tree:** collections, how far documents open by themselves, how slim the list gets, icons per document type.
3. **Folders:** how they look different from documents in the navigation: separators, extra spacing, icons.
4. **Windows:** how to split the content area and how a document gets into a window (M-15).
5. **Table of contents per window:** side panel, hidden, or a marker with a drop-down.
6. **Facts panel:** right rail, tab or drawer, and how it looks in a narrow window.
7. **Page widths:** slim, wide and full.

**Done when:** the choice for each question is recorded in a decision, and M-14 and M-15 are updated to match.

The choice is recorded in ADR-16, from a first round with variants and seven merged rounds. The eighth round settled the document
head and the clicks, and led to the principles of ADR-17. The ninth added new collections, private lists that open like
collections, access levels, comments and tables embedded by their ID. What is left is the maintainer's look at the ninth round.
The phone layout has a task of its own (T-10).

**Chosen on 2026-12-29:** variant A, stacked collections, without the filter field of variant B. Recorded in ADR-16,
M-14 and M-15; T-104 builds what was missing of it.
