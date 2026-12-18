# Export rows: a summary that fails to evaluate warns

**Date**: 2026-12-18
**Type**: Bug fix (tracker task pudl-0ca9)
**Status**: Complete

## Summary

`pudl export rows` dropped `shape.summary` with no message when the
summary referred to a missing field. CUE gives an incomplete value for
such a summary, and `Decode` returns an empty list with no error for it.
Other evaluation failures (an index out of range, for example) stopped
the export.

`RenderWith` now validates the summary as concrete before it decodes it.
If the validation fails, the document keeps every row and
`Document.SummaryErr` holds the CUE error. The command prints a warning on
stderr with the export name, its source file and the error, then writes
the document. A summary that evaluates but is not a list of strings is
still an error. The command has no strict flag, so there is no fail-fast
mode.

## Public API

Internal package only:

- `rowexport.Document.SummaryErr error`

## Tests

- `internal/rowexport`: `TestRenderKeepsTheDocumentWhenTheSummaryFails`
  (a missing field, an interpolation of a missing field, an index out of
  range).
- `cmd`: `TestExportRowsSummaryFailureWarns` checks the stderr warning
  and that the file holds every row.

## Checks

`make test` passes. `make lint` reports only the earlier errcheck issue in
`internal/populate/http.go:222`.
