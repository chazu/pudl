# Spike: components in a Pulumi bulk import file (pudl-19oc.7)

Date: 2026-12-02

## Question

What does `pulumi import --file` accept for components, and does a
hand-written program then give an empty `pulumi preview`?

## Method

A scratch project with a local file backend and its own `PULUMI_HOME`.
Pulumi v3.268.0, Node.js, one local component type with `random`
provider children. Each import ran with `--generate-code=false`. No
cloud resource and no shared backend was touched. No code in the pudl
repository changed.

## Results

1. A child under an existing component imports with `parent` and a
   `nameTable` entry that holds the component URN. The preview is empty
   after the program adds the child to the component.
2. A new component instance imports from one entry with
   `component: true` and no `id`. Children name it as `parent`. The
   preview is empty after the program adds the component call.
3. A child whose name differs from the name the component code gives
   imports without an error. The next preview shows one create and one
   delete.
4. `remote: true` makes the engine load the provider plugin of the
   type's package. The run failed because the scratch package has no
   plugin. This case is not confirmed with a real provider component.

## Effect on later work

- pudl-19oc.6 uses `parent` and `nameTable` as designed.
- pudl-19oc.8 uses `component: true`. It must list name mismatches
  separately. It sets `remote: true` only for a provider component, and
  that path needs one run with a real provider component.

The full table is in section 6 of
`docs/design/2026-12-02-iac-import-plan.md`.

## Public API

None. This task changed documents only.
