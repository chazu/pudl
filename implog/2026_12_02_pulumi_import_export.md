# The pulumi-import export (pudl-19oc.4)

Date: 2026-12-02

Step 4 of the [import plan design](../docs/design/2026-12-02-iac-import-plan.md),
sections 4 to 6 and Safety. pudl can now write a `pulumi import --file`
document for the resources that no stack manages. It writes the file and
runs nothing.

## What changed

- Pulumi pack export (`packs/pulumi/schema/pudl/exports/pulumi_import.cue`):
  the import map `_pulumiImport` and the export `pulumi-import`.
- Pulumi pack rules (`packs/pulumi/schema/pudl/rules/pulumi_import.cue`):
  `iac_stack_hint` and `pulumi_import_row`.
- GCP pack rules (`packs/gcp/schema/pudl/rules/gcp_iac.cue`): two
  `iac_container` rules.
- Core, with no IaC tool named: an export declaration takes an optional
  `freshness` guard (`internal/rowexport/freshness.go`), `pudl export rows`
  takes `--allow-stale`, and `{out}` in a summary line becomes the output
  path (`cmd/export_rows.go`).
- Docs: `docs/datalog.md`, both pack READMEs, the generated
  `docs/cli-reference.md`, and the design's delivery table and "As built"
  notes.

## Public API

Command:

```bash
pudl export rows pulumi-import [stack=<org>/<project>/<stack>] [schema=...] --out FILE [--allow-stale]
```

Relations:

| Relation | Arguments | Source |
|---|---|---|
| `iac_container` | `resource_id`, `container`, `via` | GCP pack: the network or subnet record that an `in_network` or `in_subnet` edge names |
| `iac_stack_hint` | `resource_id`, `stack`, `via` | Pulumi pack: the stack that manages the resource's container |
| `pulumi_import_row` | `resource_id`, `schema`, `kind`, `key`, `stack`, `via`, `read_by` | Pulumi pack: one `iac_unmanaged` row for each hint and each reader. `""` stands for no hint and for no reader |

Import map: `_pulumiImport: "<schema>": {in, out: {type, id, name}}`, one
entry for each of the eight GCP schemas that declare the `gcp.resource`
key. They cover the ten linked Pulumi types. `in` is one row plus `name`,
the relative resource name from the row's key.

Export declaration (core):

```cue
exports: "<name>": {
	query, shape, format
	freshness?: {schemas: [...string], max_lag?: "24h"}
}
```

`internal/rowexport`:

- `Export.Freshness *Freshness` (nil with no guard)
- `Freshness{Schemas []string, MaxLag time.Duration}` and
  `(*Freshness).Check(observations []Observation) error`
- `Observation{Model, Schemas, At}`, `StaleError{Reason}`, `DefaultMaxLag`

## The file

- `{"resources": [{"type", "name", "id"}, ...]}` and nothing else.
- No `parent`, no `provider`, no `nameTable`, never a `version`.
- Names are unique in the file. A name holds letters, digits and single
  dashes. Resources that share a name get `_1`, `_2`. A name with no number
  holds no `_`, so a numbered name cannot collide with another name.
- A schema with no map entry is listed under "No import mapping" and is not
  in the file.

## Decisions the design left open

1. `iac_stack_hint` reads `iac_container`, not `graph_edge`. A graph edge
   target is a reference value (a Compute path) that only the graph
   exporter resolves. The live pack knows how to resolve it, so the GCP
   pack derives `iac_container` and the Pulumi rule stays tool-neutral.
   Only direct `in_network` and `in_subnet` edges count. Projects have no
   link key yet, so a bucket or a service account gets no hint.
2. `iac_stack_hint` holds every resource with a managed container, managed
   or not. The export joins it to `iac_unmanaged`.
3. The export queries `pulumi_import_row`. A shape gets the rows of one
   relation, and `stack=<name>` must be a constraint, so the hint and the
   reader are arguments of the row. Four rules cover hint or no hint and
   read or not read, because rules have no outer join.
4. The staleness guard is a `freshness` field on any export. It compares
   the newest snapshot of the named schemas with the newest snapshot of any
   other schema. The pack names `pulumi.#Resource` with `max_lag: "24h"`.
   No snapshot of the named schemas, while another snapshot exists, is also
   a refusal. A snapshot with no schema (a model registration) is ignored.
5. The override flag is `--allow-stale`. It prints the reason as a warning
   and runs.
6. `{out}` in a summary line is the output path. The shape cannot know the
   path, and the design asks for the `pulumi import --file` line.
7. The service account type is `gcp:serviceaccount/account:Account`, the
   spelling of current provider versions.
8. Names are made unique with a number, not with the region or the type.
   The user can rename a resource in the generated code.
9. The summary lists each resource by name under its hint. A long list is
   a reason to filter with `stack=` or `schema=`.

## Limits

- The manual run against a scratch stack is NOT done. It needs cloud
  credentials. The tests check the file against the documented
  `pulumi import --file` format, and the import IDs follow the provider's
  documented formats. Nobody has yet seen `pulumi import` accept a file
  from this export, or `pulumi preview` show no changes after it.
- The guard compares the newest snapshot of each side. One stack that
  failed to read while the others succeeded does not trip it.
- Records from `pudl import` have no snapshot, so the guard does not see
  them.
- Component hints (`parent`, `nameTable`) are `pudl-19oc.6`.

## Tests

- `internal/rowexport/freshness_test.go`: the guard's cases and the
  declaration's errors.
- `cmd/pulumi_pack_import_test.go`:
  `TestPulumiImportMapCoversLinkedSchemas` holds the map equal to the link
  table. `TestPulumiImportDocumentGolden` renders hand-made rows
  (`cmd/testdata/pulumi_import.golden.json`): every schema, both global
  types, a zonal cluster, a bucket, a name collision, two hints, a reader,
  two rows with no mapping, and the summary. It decodes the file with the
  documented fields only. `TestPulumiImportExportOverFixtures` runs the
  command over both packs' fixtures: hints, constraints, the stale refusal,
  `--allow-stale`, and no state snapshot.
- `cmd/export_rows_test.go`: `{out}` in a summary line.
- `CGO_ENABLED=0 go test ./...` passes.
