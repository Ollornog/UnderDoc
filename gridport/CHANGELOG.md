# Changelog

All notable changes to gridport are documented in this file. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the project uses
[Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added

- Writing (UnderDoc T-14, ADR-37): `WriteXLSX`, `WriteODS`, `FromRows` and `Workbook.Extract`. A text is always written
  as text, never as a formula; sheet names are mended to what Excel takes; the written files read back as they came.

- gridport, extracted from the spreadsheet reader of UnderDoc (`internal/sheet`, task T-13): reading `.xlsx`, `.xlsm`,
  `.ods`, CSV and TSV within their limits, number formats in English and German, the grid of a rectangle, CSV written
  with every field quoted and defused, the count of a zip directory before it is read (`ZipParts`). Nothing but the
  standard library; `TestOnlyTheStandardLibrary` holds it.
