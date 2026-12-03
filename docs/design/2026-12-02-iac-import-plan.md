# Import plan: bring live resources under Pulumi

Status: accepted 2026-12-02, with the owner's four decisions under
[open questions](#open-questions). Not built. No issues filed yet except
`pudl-7g8j.7`, which this design absorbs. Builds on
[shared identity across schemas](2026-11-05-shared-identity-across-schemas.md)
and the [Pulumi pack](2026-11-06-pulumi-pack.md).

## Problem

pudl collects live resources (GCP, Kubernetes, Cloudflare) and the state of
the Pulumi stacks that manage some of them. A state resource and its live
record already group as one resource through `_pudl.same_resource` keys. So
pudl holds both halves of the question "what runs that no IaC manages?", but
it cannot answer it, and it cannot help with the next step: bring those
resources under Pulumi.

Pulumi already has the second half of the mechanism. `pulumi import --file`
reads a JSON file of `{type, name, id}` entries, adopts each resource into a
stack's state and generates program code for it. What is missing is the
file: someone must find each resource, know its Pulumi type token and know
the ID format that the provider's import accepts.

## Goals

1. A check that lists live resources no stack manages, without false
   reports for types pudl cannot link yet.
2. A way to exempt resources that must stay outside IaC.
3. A command that writes a Pulumi bulk import file for a chosen set of
   unmanaged resources.

## Non-goals

- pudl does not run `pulumi import`, and does not write to a stack. The
  Pulumi pack's guard refuses a token with a write scope; that stays.
- pudl does not generate or edit program code. Pulumi does that.
- Terraform, or another IaC tool. The relations below are tool-neutral, so
  a later pack can join them, but only Pulumi is designed here.

## What exists

| Piece | State |
|---|---|
| `pulumi_resource`, `pulumi_managed` | Built. `pulumi_managed` holds real resources, not components and not `external` ones. |
| `same_resource` kind `gcp.resource` | Built for ten GCP types: key is the relative resource name. |
| `same_resource` kind `k8s.object` | Built: key is the object UID. |
| Link keys for Cloudflare types | Not built. |
| Negation in rules | Not built. The engine orders relations in strata for aggregates (`internal/datalog/strata.go`), but a body atom cannot be negated. |
| Output of query rows through a CUE shape | Built: `pudl export rows` (section 5). |

## Design

### 1. Stratified negation in the Datalog engine

"No stack manages this resource" is the absence of a row. Today the docs
tell rule authors to project a positive fact instead (`{exists: ...}`,
`resource_unowned`). That works inside one record. It does not work here:
the absence is across records and across packs.

Add a negated body atom:

```cue
body: [
	{rel: "iac_linkable", args: {resource_id: "$R"}},
	{not: {rel: "iac_managed", args: {resource_id: "$R"}}},
]
```

Rules:

- Every variable in a negated atom must be bound by a positive atom of the
  same body (safety). The rule check rejects anything else.
- A relation may not depend on its own negation, directly or through a
  cycle. The strata pass already finds cycles; it gains this error.
- The SQL compiler emits `NOT EXISTS (...)` for the atom. The fixpoint
  evaluator needs no change, because a negated relation is always complete
  in a lower stratum before its reader runs.
- Temporal modes apply to the negated atom exactly as to a positive one.
- The docs state how this differs from a comparison such as `"!=80"` in a
  body argument: that filters a value in a matched row; `not` tests that
  no row matches.

Alternative considered: compute "unmanaged" in Go inside
`internal/sameresource` and write it as a projected fact, as
`resource_unowned` does. It needs no engine change, but it puts one tool's
question into core, and the exemption step below needs negation again.
Negation is the general answer, and other checks ("workload with no
network policy", "zone with no WAF ruleset") wait on it too.

### 2. Three coverage states

A type with no link key must not read as unmanaged. The check needs three
states per live resource:

| State | Meaning |
|---|---|
| managed | Its `same_resource` group holds a `pulumi_managed` resource |
| unmanaged | Its type can link, and no managed resource is in its group |
| unknown | Its type cannot link yet; pudl makes no claim |

Relations (tool-neutral names; the Pulumi pack supplies the rules):

| Relation | Arguments | Source |
|---|---|---|
| `iac_linkable` | `resource_id`, `schema`, `kind`, `key` | Rule: the record has a `same_resource_key` of a kind listed in `iac_link_kind` |
| `iac_link_kind` | `kind`, `tool` | Facts in the Pulumi pack: `gcp.resource` only in the first version |
| `iac_managed` | `resource_id`, `tool`, `stack`, `urn` | Rule: `same_resource` joins the record to a `pulumi_managed` resource |
| `iac_exempt` | `resource_id`, `reason` | Rules in any pack, and in the workspace (section 3) |
| `iac_unmanaged` | `resource_id`, `schema`, `kind`, `key` | Rule: linkable, not managed, not exempt, and not a Pulumi record itself |

"Linkable" is decided by kind, not by type. A kind is listed only when the
Pulumi pack derives that key for the state resources of every type that
carries it on the live side. The pack's `live.name` table is the list for
`gcp.resource`; a live type whose Pulumi counterpart is missing from the
table must not declare the key until the table has it. A pack test holds
the two lists equal.

The check, in the Pulumi pack and off by default until exemptions are
tuned:

```cue
{name: "iac-unmanaged", query: "iac_unmanaged", expect: "empty", severity: "warn",
 message: "No Pulumi stack manages these resources"}
```

`pudl ui` coverage gains the same three counts. This closes `pudl-7g8j.7`.

A resource that a program reads with a get function is in the state with
`external: true`. It is not in `pulumi_managed`, so if no other stack
manages it, it is unmanaged: someone made it outside IaC and a program
depends on it. Such a row is kept, not hidden, and carries a note:

| Relation | Arguments | Source |
|---|---|---|
| `iac_read_by` | `resource_id`, `tool`, `stack`, `urn` | Rule: `same_resource` joins the record to a state resource with `external: true` |

The check's findings and the export's summary print the stacks from
`iac_read_by` beside the resource. An import into a stack that reads the
resource also needs a code change: the get call must become a normal
declaration, or the program declares the resource twice.

Kubernetes objects are out of the first version (owner's decision,
2026-12-02). `k8s.object` is not in `iac_link_kind`, so every Kubernetes
record reads as unknown: it is in no check result and in no import file.
The kind joins the list only after the exemptions for objects that another
tool deploys exist and are checked against live data.

### 3. Exemptions

Many resources are unmanaged on purpose. Without exemptions the check is
noise and nobody reads it.

| Source | Example | Where the rule lives |
|---|---|---|
| Provider defaults | A project's default network and default service accounts | The live pack (GCP) |
| Made by a managed parent | Firewall rules, addresses and node resources that a managed cluster makes | The live pack, by naming convention or label |
| Deployed by another tool (not in the first version) | A Kubernetes object that an Argo CD Application or a Helm release deploys | The Argo CD pack: `deployed_by` gives the row |
| Local decisions | A project or zone left outside IaC | Workspace rules, or a waiver on the finding |

Each is one rule with head `iac_exempt`. `reason` is a short constant, so a
report can group by it. Waivers stay the tool for single resources; rules
are for classes.

### 4. Import map

The Pulumi pack gains one table: for each linkable live schema, the Pulumi
type token and how to form the import ID and a resource name. It is the
reverse of the `live.name` table.

```cue
_pulumiImport: "gcp.#Network": {
	in:  _ // one iac_unmanaged row, with the record's facts
	out: {
		type: "gcp:compute/network:Network"
		id:   in.key                      // relative resource name, as is
		name: strings.Replace(in.name, "_", "-", -1)
	}
}
```

For most GCP types the import ID is the link key unchanged. Buckets and
zonal clusters reverse the rewrite the pack applies today. The entry is a
CUE `{in, out}` shape, the same mechanism as a run's `transform`, so no
string logic goes into Go.

A schema with no entry is linkable but not importable. The command lists it
under "no import mapping" and does not drop it silently.

### 5. `pudl export` for query rows

Core gains a general output path; nothing in it names Pulumi.

A pack or workspace declares a named export:

```cue
exports: "pulumi-import": {
	query: "iac_unmanaged"
	shape: {in: _, out: {resources: [...], nameTable: {...}}} // in: all rows
	format: "json"
}
```

```bash
pudl export rows pulumi-import schema=gcp.#Network project=<id> --out import.json
```

- Positional constraints filter the query, as in `pudl query`.
- `shape` gets every row in one `in` list and returns the whole document,
  because the import file is one object, not one object per row.
- `--out` is required and must be outside the workspace and outside any git
  work tree. The file names live resources, so it is operational data.
- The command prints a count per type, the rows with no import mapping, and
  the `pulumi import --file` line to run next. It runs nothing.

The Pulumi pack ships the `pulumi-import` export. Its shape applies
`_pulumiImport` per row, makes names unique within the file, and leaves
`parent` and `provider` unset (section 6). It never sets `version`: the
target stack's own provider decides, so an import cannot pull a second
provider version into a stack.

### 6. Target stack and components

pudl cannot decide which stack must own a resource. It can propose one:

- `iac_stack_hint(resource_id, stack, via)`: the stack that manages the
  resource's container (its project, network, cluster or zone), found
  through the existing graph edges. `via` names the edge. Zero or several
  hints are normal.
- The export groups its summary by hint, and takes `stack=<name>` as a
  constraint, so a user builds one file per target stack.

Components are the hard limit. A stack built from components expects a new
resource to be the child of a component, with the URN that the component's
code gives it. Bulk import generates flat code at the stack root. The
import file accepts a `parent` and a `nameTable`, but the adopted resource
keeps its place only if the program later declares it under the same
parent with the same name. So:

- The first version writes flat entries and says so in its summary.
- `iac_component_hint(resource_id, component_urn)` is a follow-up: the
  component whose existing children share the resource's container. The
  export would then fill `parent` and `nameTable`. The code move into the
  component stays manual in every case.

As built (step 4):

- The graph edges of a live pack hold the container as a reference value,
  which only the exporter resolves. So the live pack derives
  `iac_container(resource_id, container, via)` with the container as a
  `resource_id`, and the `iac_stack_hint` rule in the Pulumi pack joins it
  to `iac_managed`. The GCP pack has rules for `in_network` and
  `in_subnet`.
- The export queries `pulumi_import_row`, not `iac_unmanaged`. It is
  `iac_unmanaged` with three more arguments (`stack`, `via`, `read_by`), so
  the `stack=<name>` constraint works and the shape can group its summary.
- The staleness guard is a generic `freshness` field of an export
  declaration, with the flag `--allow-stale`. See
  [Export rows as one document](../datalog.md#export-rows-as-one-document).

As built (step 6, `pudl-19oc.6`):

- `iac_component_hint(resource_id, component_urn, stack)` has a third
  argument. A component belongs to one stack, and the export must not put
  a component of another stack into the file.
- The component form is a second export, `pulumi-import-into-components`.
  The default export stays flat. A hint counts only when its stack is a
  stack hint of the resource in the selected rows. One hint gives `parent`
  and a `nameTable` entry. Zero or several hints leave the entry flat, and
  the summary lists the resources with several.
- An export declaration takes `with: {<name>: "<relation>"}`. The shape
  gets every row of each relation at `with.<name>`. The export reads
  `iac_component_hint` this way, so `pulumi_import_row` did not change.
  The `.cue` files of one exports directory are one CUE package, so the
  exports share the import map. See
  [Export rows as one document](../datalog.md#export-rows-as-one-document).

As built (`pudl-19oc.8`, new component instances):

- `pulumi_component_shape(shape, stack, type, child_type, suffix,
  instances, confidence)` comes from stack state only. The one name
  pattern is `<component name><suffix>` with a suffix that is not empty.
  An instance with a child of another name, or with a child component,
  gives no shape. A shape seen in one instance has `confidence: "low"`.
- The export `pulumi-import-new-components` writes one `{type, name,
  component: true}` entry for each full match of a shape with two
  instances or more, and sets `parent` on its children. A partial match, a
  name that does not fit, a match of a low-confidence shape and a match
  that competes with another one go to lists in the summary.
- No entry sets `remote: true`. State does not show whether a component
  type comes from a provider package.

#### Spike result: components in the import file (2026-12-02, `pudl-19oc.7`)

Run on a scratch stack with a local file backend, Pulumi v3.268.0, a
Node.js program, one local component type and the `random` provider.
pudl generates no program code in any case. The import ran with
`--generate-code=false`.

| Case | Import file | Result |
|---|---|---|
| Child under an existing component | `nameTable: {<name>: <component URN>}`, and the entry sets `parent: <name>` | Imported. The URN carries the parent type: `...::<component type>$<child type>::<child name>`. After a hand edit that adds the child to the component, `pulumi preview` shows no changes. |
| New component instance | One entry `{type, name, component: true}` with no `id`. Children set `parent` to its `name`. No `nameTable` entry is needed. | Imported. State holds the component (`custom: false`) and the children under it. After a hand edit that adds the component call, `pulumi preview` shows no changes. |
| Child name that the component code does not give | As above, with another child name | Imported, but `pulumi preview` shows one create and one delete. The name must match the code. |
| `remote: true` on the component entry | As the new instance case, plus `remote: true` | The engine loads the provider plugin of the type's package. The import failed because the scratch package has no plugin. Not confirmed end to end with a real provider component. |

What this fixes for the follow-up work:

- The component hint (`pudl-19oc.6`) needs only `parent` and a
  `nameTable` entry with the component's URN from state.
- A new component instance (`pudl-19oc.8`) needs `component: true` and
  child names that fit the component's name pattern. A name that does
  not fit must go to the mismatch list, because the import succeeds and
  the next preview then replaces the resource.
- The component record in state is the same shape for a local and a
  provider component (a type, a URN, `custom: false`). `remote: true`
  adds a plugin lookup at import time. The export sets it only for a
  component whose type comes from a provider package, and this case
  still needs one run with a real provider component.

### 7. Cloudflare

Cloudflare types need link keys before any of this applies to them.

- New kind `cloudflare.resource`. Key: zone or account ID plus the
  resource's own ID, which is also what the provider's import ID is built
  from.
- The Pulumi pack derives the same key from a state resource's `id` for
  `cloudflare:*` types and lists the kind in `iac_link_kind`.
- Import map entries for zones, DNS records, rulesets, tunnels, Access
  applications and R2 buckets.

The state `id` formats must be read from a real export first, as was done
for GCP. No guess goes into the table.

As built (step 5, `pudl-19oc.5`):

- The formats come from a scratch stack. One resource of each type was
  imported with provider version 6, and the state and the import IDs
  were read from that run.
- The state `id` of a zone, a DNS record, a ruleset, a tunnel and an
  Access application is the resource's own ID, with no zone or account.
  So the key of `cloudflare.resource` is the ID alone. A key that also
  held the zone or account would need an output of the state resource, and
  a resource without that output would read as unmanaged.
- The import ID does start with the zone or account for four of the five
  types. The live pack gives it in `iac_import_detail(resource_id, parent,
  name, qualifier)`, with a readable name. The three exports read the
  relation through `with`. An entry that needs the row and has none is
  listed in the summary and stays out of the file.
- R2 buckets have no entry: no import of a bucket was run.
- The generated program code of a ruleset and of an Access application
  needs a hand edit, and the next preview then shows an update. See the
  Pulumi pack README.

## Safety

- Read-only stays read-only: no new credential, no new scope, no request
  to Pulumi Cloud beyond what the pack makes now.
- The import file holds names and IDs, never property values. The shape is
  an allow list like every transform; the secret scan runs over the output
  before it is written.
- A wrong "unmanaged" is the main risk: the user imports a resource that a
  stack already manages, and two stacks then own it. Guards: the unknown
  state, the pack test that holds the link lists equal, and a line in the
  summary that tells the user to run `pulumi preview` on the target stack
  before the import.
- Stale data is the second risk. The export refuses to run when the Pulumi
  collectors' latest snapshot is older than the live collectors' by more
  than a set limit (default one day), with a flag to override.

## Tests

- Engine: negation over the SQL and fixpoint paths; unsafe variables and
  negative cycles are rejected at load; temporal modes; the differential
  and oracle suites gain negated rules.
- Pack: fixture stacks and fixture live records give one resource in each
  state (managed, unmanaged, exempt, unknown), and the check reports only
  the unmanaged one.
- Export: golden file for the fixture import document; name collisions; a
  row with no mapping; `--out` inside a work tree is refused.
- One manual run against a scratch stack: `pulumi import --file` accepts
  the file and `pulumi preview` shows no changes afterwards.

## Delivery

| Step | Work | Size |
|---|---|---|
| 1 | Stratified negation: schema, rule check, strata, SQL compiler, docs, tests (built 2026-12-02, `pudl-19oc.1`) | about 2 days |
| 2 | `iac_*` relations, exemption rules for GCP defaults, the check, UI coverage counts (built 2026-12-02, `pudl-19oc.2`; supersedes `pudl-7g8j.7`) | about 1 day |
| 3 | Named exports over query rows: schema, command, `--out` rules, tests (built 2026-12-02, `pudl-19oc.3`) | about 1 day |
| 4 | Import map for the ten linked GCP types, the `pulumi-import` export, stack hints, the freshness guard (built 2026-12-02, `pudl-19oc.4`). The scratch-stack run is not done: it needs cloud credentials | about 1 day |
| 5 | Cloudflare link kind, state `id` formats, import map entries for five types (built 2026-12-03, `pudl-19oc.5`). A real `pulumi import` accepted each type and ID format. R2 buckets have no entry | about 1 day |
| 6 | Component hints (`parent`, `nameTable`): `iac_component_hint` and the `pulumi-import-into-components` export (built 2026-12-02, `pudl-19oc.6`). No run against a real stack yet | about 1 day |
| 7 | New component instances from known component shapes: `pulumi_component_shape` and the `pulumi-import-new-components` export (built 2026-12-02, `pudl-19oc.8`). No run against a real stack yet, and `remote: true` is never set | about 1 day |

Step 2 is useful alone: it gives the list of what is outside IaC. Steps 3
and 4 turn that list into a file. Step 5 can move ahead of step 4 if
Cloudflare is the first import target.

## Open questions

All four are answered.

1. Answered (2026-12-02): the wrapper `{not: {rel, args}}`. It follows the
   prefix form of Datalog systems (`not p(X)`, `!p(X)`, Datomic's
   `(not ...)`), and a loader that does not know it rejects the atom,
   where an ignored `negate: true` flag would turn the atom positive
   without an error.
2. Answered (2026-12-02): no. A resource that stacks only read
   (`external: true`) and that no stack manages stays unmanaged, with a
   note that names each stack that reads it; see section 2.
3. Answered (2026-12-02): Kubernetes objects are out of the first version.
   `k8s.object` stays out of `iac_link_kind`; see section 2. The owner
   wants a conservative first version.
4. Answered (2026-12-02): leave the provider version out of every entry.
   The target stack's own provider decides; see section 5.
