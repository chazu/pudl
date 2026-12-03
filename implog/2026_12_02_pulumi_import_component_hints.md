# Component hints for the import file (pudl-19oc.6)

Date: 2026-12-02

Step 6 of the [import plan design](../docs/design/2026-12-02-iac-import-plan.md),
section 6. An import file entry can now name an existing component as its
parent. The file form follows the spike result (`pudl-19oc.7`): the entry
sets `parent: <name>`, and the file's `nameTable` maps `<name>` to the
component's URN from state.

## What changed

- Pulumi pack rule (`packs/pulumi/schema/pudl/rules/pulumi_import.cue`):
  `iac_component_hint`.
- Pulumi pack exports (`packs/pulumi/schema/pudl/exports/`): the new export
  `pulumi-import-into-components`. The import map moved to
  `pulumi_import_map.cue`. The entries and summary lines that the exports
  share moved to `pulumi_import_rows.cue` (`_pulumiImportRows`). The
  `pulumi-import` export gives the same file and summary as before.
- Core, with no IaC tool named (`internal/rowexport`, `cmd/export_rows.go`):
  an export declaration takes `with`, and the `.cue` files of one exports
  directory are one CUE package.
- Docs: `docs/datalog.md`, `packs/pulumi/README.md`, the generated
  `docs/cli-reference.md`, and the design's delivery table and "As built"
  notes.

## Public API

Commands:

```bash
pudl export rows pulumi-import                 [stack=...] [schema=...] --out FILE   # flat, as before
pudl export rows pulumi-import-into-components [stack=...] [schema=...] --out FILE   # sets parent
```

Relation:

| Relation | Arguments | Source |
|---|---|---|
| `iac_component_hint` | `resource_id`, `component_urn`, `stack` | Pulumi pack: a component of the stack with a direct child that the stack manages and that is in the same `iac_container` as the resource |

Export declaration (core):

```cue
exports: "<name>": {
	query, shape, format
	with?:      {<name>: "<relation>"}
	freshness?: {...}
}
```

`internal/rowexport`:

- `Export.With map[string]string`: name to relation.
- `(Export).RenderWith(rows, with map[string][]map[string]any)`. The shape
  gets each relation's rows at `with.<name>`, sorted. `Render(rows)` is
  `RenderWith(rows, nil)`.
- `Load` builds the `.cue` files of one directory as one CUE package. An
  export name in two files of one directory is still an error.

## The file

- `{"nameTable": {"<name>": "<component URN>"}, "resources": [...]}`.
  `nameTable` is in the file only when an entry has a parent.
- An entry with one component hint holds `type`, `name`, `id` and `parent`.
  Every other entry is flat, as in `pulumi-import`.
- A `nameTable` name is the component's name and `__parent`. No resource
  name holds `__`. Components that share a name get `_1`, `_2`.

## Decisions the design left open

1. The component form is a second export name. A row constraint cannot
   change the shape of the file, and a second name keeps the default
   export flat with no new flag in core.
2. `iac_component_hint` has a `stack` argument. A component URN belongs to
   one stack. The export uses a hint only when its stack is a stack hint
   of the resource in the selected rows. So `stack=<name>` gives a file
   that names components of that stack only.
3. One hint gives a parent. Zero hints give a flat entry. Several hints
   give a flat entry, and the summary lists the resource with each
   component. pudl never chooses a component.
4. The component is the direct parent of the managed child. A component
   above that parent is not a hint. The stack's root resource is not a
   component (`depth: ">0"`).
5. The export reads `iac_component_hint` through `with`, a new generic
   field of an export declaration. The alternative was a second row
   relation with one more argument and twice the rules. `with` relations
   are not filtered by the constraints, so the shape joins them to `in`.
6. The exports directory is one CUE package. Each file was compiled alone
   before, so a second export could not use the import map without a copy.
7. The summary's import line holds `--generate-code=false`. The spike ran
   that way, and generated code cannot place a child inside a component.

## Limits

- No live `pulumi` run is done for this export. The file form follows the
  spike on a scratch stack. Nobody has yet seen `pulumi import` accept a
  file from this export.
- The hint follows containers only (`iac_container`: the GCP pack's
  `in_network` and `in_subnet`). A resource with no container has no hint.
- A component whose children share a large container (one network) is a
  hint for every resource in that container, whatever its type. Several
  such components give several hints, and the entry stays flat.
- The hint needs the live record of a managed child. A child with no live
  record gives no hint.
- pudl writes no program code. The user declares each child inside its
  component by hand, with the name from the file.
- A shape whose `summary` fails to evaluate prints no summary and gives no
  error. That is the behavior of `internal/rowexport` before this change,
  and this change keeps it.

## Tests

- `internal/rowexport/rowexport_test.go`: a hidden field shared by two
  files, `with` rows in the shape, a blank `with` relation.
- `cmd/export_rows_test.go`: a `with` relation is not filtered by the
  constraints.
- `cmd/pulumi_pack_import_components_test.go`:
  `TestPulumiImportIntoComponentsDocument` renders hand-made rows and
  hints: one hint, several hints, no hint, a hint from a stack that is no
  stack hint, two components with one name in two stacks, and the summary.
  `TestPulumiImportIntoComponentsOverFixtures` runs the command over both
  packs' fixtures: the relation, the parent of three unmanaged subnets, a
  flat file for `stack=`, and the default export with no parent.
- `cmd/pulumi_pack_import_test.go`: unchanged cases. The golden file of
  the flat export did not change.
- `CGO_ENABLED=0 go test ./...` passes.
