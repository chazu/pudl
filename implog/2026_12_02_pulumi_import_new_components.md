# New component instances in the import file (pudl-19oc.8)

Date: 2026-12-02

The import file can now place unmanaged resources under a new instance of
a component that a stack already uses. See the
[import plan design](../docs/design/2026-12-02-iac-import-plan.md),
section 6. The file form follows the spike result (`pudl-19oc.7`): one
entry `{type, name, component: true}` with no `id`, and children that set
`parent` to its `name`.

## What changed

- Pulumi pack rules (`packs/pulumi/schema/pudl/rules/pulumi_component.cue`):
  `pulumi_component_shape` and the relations it reads.
- Pulumi pack exports (`packs/pulumi/schema/pudl/exports/`): the export
  `pulumi-import-new-components` and `_pulumiComponentMatch`
  (`pulumi_import_match.cue`).
- Pulumi pack schema and transform: `pulumi.#Resource` has `nameSuffix`,
  and `pulumi_resource` has `name_suffix` and `has_name_suffix`.
- Fixture `resources-prod.json`: two instances of `example:index:Site`,
  each with a subnet and a router.
- Docs: `packs/pulumi/README.md`, and the design's delivery table and
  "As built" notes.
- Core did not change.

## Public API

Command:

```bash
pudl export rows pulumi-import-new-components [stack=...] [schema=...] --out FILE [--allow-stale]
```

Relations:

| Relation | Arguments |
|---|---|
| `pulumi_component` | `urn`, `stack`, `type`, `name` |
| `pulumi_component_no_pattern` | `urn`, `reason` (`child-name`, `child-component`) |
| `pulumi_component_child` | `component`, `stack`, `type`, `child_type`, `suffix` |
| `pulumi_component_differs` | `a`, `b`: `a` holds a child that `b` does not |
| `pulumi_component_same_shape` | `a`, `b` |
| `pulumi_component_shape_of` | `component`, `shape` |
| `pulumi_component_shape_instances` | `shape`, `instances` |
| `pulumi_component_shape` | `shape`, `stack`, `type`, `child_type`, `suffix`, `instances`, `confidence` (`seen`, `low`) |

Record field: `pulumi.#Resource.nameSuffix`, the name after the parent's
name. It is absent when the name does not start with the parent's name,
or is equal to it.

Export helper: `_pulumiComponentMatch: {rows, entries, sameName,
containers, shapes}` gives `used`, `notUsed`, `partial`, `mismatch` and
`parentOf`.

## The file

- `{"resources": [...]}`: each new instance first, then every resource.
- A new instance: `{type, name, component: true}`. No `id`, no `remote`.
- A child of a new instance: `{type, name, id, parent}`.
- Every other resource is flat, as in `pulumi-import`. No `nameTable`.

## Decisions the design left open

1. The name pattern is read in the collector's transform, because a rule
   cannot cut a string. The transform writes `nameSuffix` from the URN and
   the parent URN. The rules then compare suffixes.
2. A shape is the set of `(child type, suffix)` pairs of an instance. Two
   instances have one shape when neither holds a child that the other
   does not (`pulumi_component_differs`, two negations). The shape's name
   is the least URN of its instances.
3. A shape belongs to one stack. The new instance goes into a stack that
   already uses the component, so the export matches a resource to the
   shapes of its stack hints only.
4. A low-confidence shape makes no entry. Its full matches are in the
   summary under "Full matches that the file does not use". One instance
   does not show which part of a name is fixed, so an entry would be a
   guess.
5. A full match makes an entry only when nothing competes with it. A
   resource in two full matches keeps both out of the file. So does an
   instance name or a child name that would be in the file twice.
6. A match is one shape, one instance name and one container. Two
   containers that hold the same resources give one match. A partial
   match whose resources are all in a used match is not listed.
7. The export is a third export name. The file is the `pulumi-import`
   file plus the new entries, so one run covers every selected resource.
8. The summary's import line holds `--generate-code=false`, as the spike
   ran.
9. `remote: true` is never set. See the limits.

## Limits

- No live `pulumi` run is done for this export. The file form follows the
  spike on a scratch stack. Nobody has yet seen `pulumi import` accept a
  file from this export.
- `remote: true` is never set. State does not show whether a component
  type comes from a provider package. The record is the same in both
  cases. A provider resource of the type's package in the same stack does
  not prove it: some provider SDKs build components in the program, with
  a type token of the provider's package. The spike did not confirm
  `remote: true` with a real provider component either.
- One name pattern only: `<component name><suffix>` with a suffix that is
  not empty. An instance with a managed child of another name gives no
  shape. A child with the component's own name is such a child: the file
  would hold the name twice, and the spike did not test `logicalName`.
- An instance with a child component gives no shape. So nested components
  are not covered.
- A child that the stack only reads (`external: true`) is not part of a
  shape.
- A provider resource that is a child of a component is part of the shape.
  No unmanaged resource has that type, so such a shape never has a full
  match.
- The child's name in the file comes from the live name through the
  import map. A component that names its children in another way does not
  match.
- A resource with no stack hint is never matched. Stack hints follow
  containers only (`iac_container`).
- A resource that fits two full matches, for example two shapes of one
  component type where one set of children holds the other, keeps both
  out of the file.
- Records collected before this change have no `nameSuffix`. Until the
  Pulumi collectors run again, no instance has a pattern.
- pudl writes no program code. The user writes each component call by
  hand.

## Tests

- `cmd/pulumi_pack_import_instances_test.go`:
  `TestPulumiComponentShapes` reads the relations over the fixtures: two
  instances of one shape, instances with no pattern, an instance with
  another child set, and a shape with one instance.
  `TestPulumiImportNewComponentsOverFixtures` runs the command: one full
  match, one partial match, names that do not fit, and a flat file for
  `stack=`. `TestPulumiImportNewComponentsNeverGuesses` renders hand-made
  rows: a low-confidence shape, a child with two resources, two instances
  with one name, an instance name that a resource has, and a resource
  that fits two shapes.
- `cmd/pulumi_pack_resources_test.go` and `cmd/pulumi_pack_links_test.go`:
  the fixture counts, and `nameSuffix` in a stored record.
- `CGO_ENABLED=0 go test ./...` passes.
