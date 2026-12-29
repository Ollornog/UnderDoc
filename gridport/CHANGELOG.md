# Changelog

All notable changes to gridport are documented in this file. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the project uses
[Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added

- Number styles of OpenDocument (UnderDoc T-82): `WriteODS` writes a number with a format as a number with the data style
  of its format code in the language given, numbers, percentages, scientific numbers, fractions, dates and times, the
  sections joined by `style:map` as LibreOffice joins them, and booleans with a boolean style. What OpenDocument cannot
  hold as gridport shows it is written as its text, as before (README, Writing).
- The acceptance by LibreOffice (UnderDoc T-83): `testdata/libreoffice/written` holds the XLSX and ODS gridport writes of
  the fixture and of some fifty formats and what LibreOffice shows of each cell; `TestWrittenFilesAcceptedByLibreOffice`
  holds the writer and the display to them, `tools/libreoffice/run.sh accept` makes them anew, with an image of its own
  (`tools/libreoffice/Dockerfile`).

- Writing (UnderDoc T-14, ADR-37): `WriteXLSX`, `WriteODS`, `FromRows` and `Workbook.Extract`. A text is always written
  as text, never as a formula; sheet names are mended to what Excel takes; the written files read back as they came.

- gridport, extracted from the spreadsheet reader of UnderDoc (`internal/sheet`, task T-13): reading `.xlsx`, `.xlsm`,
  `.ods`, CSV and TSV within their limits, number formats in English and German, the grid of a rectangle, CSV written
  with every field quoted and defused, the count of a zip directory before it is read (`ZipParts`). Nothing but the
  standard library; `TestOnlyTheStandardLibrary` holds it.

### Fixed

- LibreOffice refused every ODS gridport wrote: the `mimetype` entry had a data descriptor and an extra field. It is
  written raw now, with its sizes in the local header.
- A fraction shows a whole number of zero as `0`, and what rounds to zero without a minus (`# ?/?`).
