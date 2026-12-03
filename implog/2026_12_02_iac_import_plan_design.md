# Import plan: design doc

Date: 2026-12-02

Wrote `docs/design/2026-12-02-iac-import-plan.md`, the design for a check
that lists live resources no Pulumi stack manages and for a command that
writes a Pulumi bulk import file for them. No code changed. Status:
accepted 2026-12-02.

## Decisions proposed

1. Stratified negation in the Datalog engine (`{not: {...}}` body atoms,
   compiled to `NOT EXISTS`), in place of a Go-side "unmanaged" fact.
2. Three coverage states per live resource: managed, unmanaged, unknown. A
   type with no link key is unknown, never unmanaged.
3. Exemptions as rules with head `iac_exempt`, in the packs and in the
   workspace; waivers for single resources.
4. An import map in the Pulumi pack: one CUE `{in, out}` shape per live
   schema that gives the Pulumi type, import ID and name.
5. Named exports over query rows in core (`pudl export rows <name>`), with
   an output file that must be outside the workspace and any git work tree.
6. pudl writes the file only. It does not run `pulumi import` and does not
   write to a stack.

## Decisions made by the owner

1. 2026-12-02: Kubernetes objects are out of the first version. `k8s.object`
   is not an IaC link kind, so Kubernetes records read as unknown.
2. 2026-12-02: negation syntax is the wrapper `{not: {rel, args}}`, not a
   `negate: true` field on the atom.
3. 2026-12-02: a resource that stacks only read (`external: true`) stays
   unmanaged, with a note from the new relation `iac_read_by` that names
   each stack that reads it.
4. 2026-12-02: the import file sets no provider version; the target
   stack's own provider decides.

## Public API (planned, not built)

Relations: `iac_linkable`, `iac_link_kind`, `iac_managed`, `iac_exempt`,
`iac_unmanaged`, `iac_read_by`, `iac_stack_hint`, later `iac_component_hint`. Check:
`iac-unmanaged`. Export: `pulumi-import`. Setting: `_pulumiImport`. Link
kind: `cloudflare.resource`.

## Follow-ups named in the doc

Component hints (`parent` and `nameTable` in the import file), Cloudflare
link keys, exemptions for objects that Argo CD or Helm deploys. The doc
absorbs `pudl-7g8j.7`; no other issues are filed yet.
