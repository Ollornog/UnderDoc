# Contributing

<b>English</b> · <a href="i18n/CONTRIBUTING.de.md">Deutsch</a>
<br /><br />

Thanks for taking the time. This is a small project, so the rules are short.

## Before you write code

**Open an issue first** for anything beyond a typo or an obvious bug. The reasoning behind the design lives in
[`backlog/`](backlog/) as decision records, so please read the relevant one before proposing to change it.

**Bring your own code.** UnderDoc shares goals with other wikis, not their code. Do not copy or port code, texts,
assets or translations from them, in particular not from projects under a source-available or enterprise license.

## Workflow

- Work on a **feature branch**, not on `main`.
- Run the full suite before you push: `scripts/check.sh`. It must be green (whether it is repeatable shows the nightly run `nightly-repeat`). It needs Go, Python,
  Node with npm (for the web editor, [docs/editor.md](docs/editor.md)), Chrome or Chromium, and Docker (the search
  engines, and the services with a real sign-in gate of `scripts/check-services.sh`, as the CI runs them).
- Documentation and `CHANGELOG.md` travel in the **same commit** as the change they describe.
- Code, comments, commits and docs are in English. German exists as a translation only.
- Text of the interface goes into the table of its script (`UDI18n.table`), its German words into
  `internal/web/assets/app/i18n/de.js`; `tests/i18n.test.mjs` checks both.
- Examples use `example.com` and made-up names, never real companies, hosts or data.

## What the suite checks

Besides the Go tests, the suite enforces repository hygiene: required files, pinned GitHub Actions, workflow
permissions, changelog structure, and that the German and English documents keep the same shape. If hygiene fails,
fix the cause instead of working around the check.

## Security-relevant changes

Anything touching permissions, sharing, sources or passwords needs a test that would have caught the problem it
fixes. If you found a vulnerability, please follow [SECURITY.md](SECURITY.md) instead of opening a pull request.

## Code of Conduct

By participating you agree to the [Code of Conduct](CODE_OF_CONDUCT.md).

<br /><br />
<p align="right"><img src="docs/logo.svg" alt="UnderDoc" width="60" height="60"></p>
