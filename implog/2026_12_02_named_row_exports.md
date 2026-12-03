# Named exports over query rows (pudl-19oc.3)

Date: 2026-12-02

Step 3 of the [import plan design](../docs/design/2026-12-02-iac-import-plan.md),
section 5. A pack or a workspace declares a named export. `pudl export rows`
queries a relation, passes every row to the export's CUE shape, and writes
the document that the shape returns. Nothing in it names an IaC tool.

## What changed

- New package `internal/rowexport`: reads declarations, renders rows, checks
  the output path. It has no database access and writes no file.
- New command `pudl export rows <export> [field=value ...] --out FILE`
  (`cmd/export_rows.go`). It uses `datalog.EvaluateContext`, the same entry
  point as `pudl query`, with the same rule paths and constraint parser.
- `systemmodel.Transform.Fill`: returns the whole filled `{in, out}` value.
  The export shape reuses the transform mechanism through it.
- `pudl doctor`: the pudl/ namespace check accepts `pudl/exports`. It holds
  export declarations, not schemas.
- Docs: `docs/datalog.md` ("Export rows as one document"), the generated
  `docs/cli-reference.md`, and the design's status rows.

## Declaration

A CUE file under `schema/pudl/exports/`, beside `schema/pudl/rules/`:

```cue
exports: "<name>": {
	query:  "<relation>"
	shape:  {in: _, out: {...}, summary?: [...string]}
	format: "json"
}
```

- `query`, `shape` and `format` are required. Another field is an error.
- `in` is the list of all rows (each row is the tuple's args), sorted by
  JSON encoding. `out` is the whole document, a concrete object or list.
- `summary` is optional: lines that the command prints after the write.
- The search order follows the rule paths: dependencies first, then the
  workspace. A later directory shadows an earlier one by export name. Two
  declarations of one name in one directory are an error.

## Command behavior

1. `--out` is required.
2. The command refuses an `--out` inside the persistence root, inside the
   workspace repository, or inside any git work tree. It resolves symbolic
   links in the parent directory first. A git work tree is any directory at
   or above the target that holds a `.git` entry (directory or file).
3. Positional constraints filter the query, as in `pudl query`.
4. The secret scan (`secrets.ScanJSON`) runs over the rendered document. A
   finding stops the write. The error names each path and kind, never a
   value.
5. The write is atomic (`publishExport`). A new file has mode `0600`.
6. The command prints the row count, the path and the summary lines.
   `--json` prints `{export, query, rows, out, summary}`.
7. The command runs no other command.

## Public API

`internal/rowexport`:

- `Load(dirs ...string) (map[string]Export, error)`
- `Names(map[string]Export) []string`
- `Export{Name, Query, Format, Source}` and
  `(Export).Render(rows []map[string]any) (*Document, error)`
- `Document{Bytes, Summary}` and `(*Document).Secrets() ([]secrets.Finding, error)`
- `CheckOutPath(out string, roots ...string) (string, error)`
- `FormatJSON`

`internal/systemmodel`: `(*Transform).Fill(in any) (cue.Value, error)`.

## Tests

- `cmd/export_rows_test.go`: golden file (`cmd/testdata/export_rows.golden.json`),
  file mode, constraints, `--out` missing, `--out` inside the workspace and
  inside a git work tree, the secret scan, an unknown export name.
- `internal/rowexport/rowexport_test.go`: shadowing, bad declarations,
  an `out` that is not a document, the secret scan, the path check with a
  symbolic link and a linked work tree.

## Not in this step

- The `pulumi-import` export and the import map (`pudl-19oc.4`).
- The stale-snapshot refusal of the design's Safety section. It compares
  collector snapshots of one tool, so it belongs with that export.
