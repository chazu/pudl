# Datalog: stratified negation (pudl-19oc.1)

Date: 2026-12-02

Step 1 of the [import plan design](../docs/design/2026-12-02-iac-import-plan.md).
A rule body can now hold a negated atom, `{not: {rel, args}}`, which holds
when no row of the relation matches.

## What changed

- `Atom.Negated` (`internal/datalog/types.go`). A head atom is never
  negated.
- Loader (`loader.go`, `extractBodyAtom`): reads the wrapper. It rejects a
  field beside `not`, a nested `not`, a `not` that is not an atom, and
  `not` in a head. A loader that does not know the wrapper finds no `rel`
  and rejects the atom, so a negated atom is never read as positive.
- Rule check (`rule_check.go`): only positive atoms bind variables. A
  variable that only a negated atom names is a load error, in the head or
  in the negated atom.
- Plan (`strata.go`): a rule that negates a relation of its own cyclic
  component fails with "depends on its own negation". A negated relation
  is therefore always in a lower, finished component.
- SQL compiler (`compile.go`, new `compile_atom.go`): positive atoms
  compile first, whatever their place in the body; each negated atom
  becomes one `NOT EXISTS (SELECT 1 FROM ... WHERE ...)` over the same
  table, override and temporal conditions as a positive atom. Atom
  compilation moved to `compileAtom`, with no change for positive atoms.
- Fixpoint (`eval_stratified.go`): a negated atom is never a delta
  occurrence.
- `projection.Lint`: a negated relation that nothing produces warns "so
  not <rel> always holds".
- `pudl rule` output lists a negated body relation as `not <rel>`.
- The bootstrap rule schema (`#Rule`) accepts `#Not: {not: #Atom}`.

## Public API

- Rule files: `{not: {rel: "...", args: {...}}}` as a body element.
- `datalog.Atom.Negated bool`, visible through `pkg/eval.Atom` and
  `pkg/factstore`.
- No new command or flag.

## Semantics

- Stratified: no relation may depend on its own negation.
- Safe: every variable of a negated atom is bound by a positive atom.
- Constants and comparisons in a negated atom narrow what must be absent.
- A row with a missing or null argument does not match, as in a positive
  join, so `not` holds.
- Time travel applies to a negated atom as to a positive one.
- A body with negated atoms only is legal when it has no variables.

## Tests

- `internal/datalog/negation_test.go`: stored and derived relations, the
  acyclic and the fixpoint paths, `catalog_entry`, comparisons, aggregates
  above negation, time travel, seven load errors, negation in a cycle.
- `internal/datalog/negation_random_test.go`: random data against sets
  computed in Go. The frozen oracle is not extended: it runs one fixpoint
  over the whole rule set, which is wrong for negation, and it shares the
  compiler under test.
- `cmd/query_negation_test.go`: a rule file through `pudl query -f`, the
  lint warning and the cycle error.
- Checked by hand that the tests fail when `NOT EXISTS` is changed to
  `EXISTS`.

## Docs

`docs/datalog.md` (new "Negation" section, with the difference from a
`"!="` comparison), `docs/projection.md`, `docs/library-api.md`.
