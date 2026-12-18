# Pulumi content pack

An installable set of CUE files for cataloging Pulumi Cloud stacks with PUDL:
a draft schema, a live collector that reads Pulumi Cloud with GET requests
only, and an offline fixture collector. It contains no vendor-specific Go.

```bash
pudl init
pudl pack install pulumi
pudl check pulumi-fixture-stacks pulumi-fixture-resources   # fixtures; no Pulumi Cloud access
```

Installed files, under `.pudl/`:

| Path | Contents |
| --- | --- |
| `schema/pulumi/stack.cue` | `pulumi.#Stack`: a stack and its latest update (draft) |
| `schema/pulumi/resource.cue` | `pulumi.#Resource`: one resource of a stack's state (draft) |
| `schema/models/pulumi_pack.cue` | Settings, the transforms, the live and fixture collectors |
| `schema/models/pulumi_guard.cue` | The token guard and its read-scope allow list |
| `schema/pudl/rules/pulumi_pack.cue` | `pulumi_managed` and `pulumi_ancestor` |
| `schema/pudl/rules/pulumi_iac.cue` | IaC coverage: `iac_managed`, `iac_unmanaged` and the relations they read |
| `schema/models/pulumi_iac.cue` | The `iac-unmanaged` check, off by default |
| `schema/pudl/rules/pulumi_import.cue` | `iac_stack_hint`, `iac_component_hint` and `pulumi_import_row`, the rows of the import file |
| `schema/pudl/exports/pulumi_import.cue` | The `pulumi-import` export: flat entries |
| `schema/pudl/exports/pulumi_import_into_components.cue` | The `pulumi-import-into-components` export: entries with a parent |
| `schema/pudl/rules/pulumi_component.cue` | `pulumi_component_shape` and the relations it reads |
| `schema/pudl/exports/pulumi_import_new_components.cue` | The `pulumi-import-new-components` export: entries under new component instances |
| `schema/pudl/exports/pulumi_import_match.cue` | `_pulumiComponentMatch`: fits unmanaged resources to component shapes |
| `schema/pudl/exports/pulumi_import_map.cue` | `_pulumiImport`, the import map |
| `schema/pudl/exports/pulumi_import_map_cloudflare.cue` | The Cloudflare entries of the import map |
| `schema/pudl/exports/pulumi_import_rows.cue` | `_pulumiImportRows`: the entries and summary lines that the exports share |
| `populators/pulumi/*.json` | Fixtures: guard responses, a stack list in two pages, update histories, states |

## The live collectors

`pulumi-stacks` reads every stack of the organization and the latest update
of each. `pulumi-resources` reads the state of every stack (`GET
/api/stacks/<org>/<project>/<stack>/export`). Both use the `#HTTPObserve` populate source: GET requests only, to
`https://api.pulumi.com` only, with the token from `PUDL_PULUMI_TOKEN`.
pudl never uses the `pulumi` CLI, `PULUMI_ACCESS_TOKEN` or
`~/.pulumi/credentials.json`.

### 1. Make a read-only org access token

Pulumi state holds secrets, and some values in it are not marked secret. A
token with `stack:decrypt` or a write scope is not acceptable.

1. In Pulumi Cloud, create a custom role with read scopes only. It needs
   `stack:read` and `stack:export`. Do not use a role built on the built-in
   "Stack Read" permission set: that set includes `stack:decrypt`.
2. Create an **organization access token** with that role. Personal and team
   tokens are refused.
3. Export the token as `PUDL_PULUMI_TOKEN` in the shell that runs pudl.

### 2. Set the organization and the token name

Add them to `.pudl/schema/settings.cue`. `pudl init` and `pudl pack install`
write that file (package `models`) when it is missing. CUE adds a
`package models` file in an ancestor directory of `schema/models` to that
package, so one file holds every pack's settings. Another file of package
`models` of your own, such as `.pudl/schema/models/pulumi_settings.cue`,
still works, but do not set one field in both files:

```cue
package models

_pulumiOrg:       "my-org"
_pulumiTokenName: "pudl-reader"
```

Until both are set, the live collectors fail before it sends a request, with
`invalid interpolation: non-concrete value` at `observation.scope`.
`_pulumiAPI` changes the API origin, for a self-hosted Pulumi Cloud only.

### 3. Run it

```bash
pudl check pulumi-stacks pulumi-resources
```

### The token guard

Before any other request, pudl sends four GET requests: `/api/user`, and the
role, policy and permission-set lists of `/api/orgs/<org>/roles`. The
populate stops, and pudl sends nothing else, unless all of these are true:

1. The token is the org access token `_pulumiTokenName` of `_pulumiOrg`.
2. The token has exactly one role.
3. Every descriptor in the role's tree, and in the policies and sets that
   it names, has a known type. Every ID resolves, and the tree is at most
   four levels deep and three references long.
4. Every scope that the role reaches is in `_pulumiReadScopes`. That list
   holds Pulumi's read, list and view scopes and `stack:export`. It holds
   no decrypt, encrypt, open, write, create, update or delete scope.

The error names the condition that failed. If Pulumi adds a read scope
and your role includes it, the guard refuses the token until the scope is
added to `_pulumiReadScopes` in this pack.

## `pulumi.#Stack`

One record per stack that has at least one update. Identity: `stack`
(`<org>/<project>/<stack>`).

| Field | From the latest update |
| --- | --- |
| `version`, `kind`, `result`, `startTime`, `endTime`, `resourceCount` | The same fields |
| `pulumiVersion` | `environment["pulumi.version"]` |
| `source.repo` | `vcs.owner` + `/` + `vcs.repo` |
| `source.vcs`, `source.root` | `vcs.kind`, `vcs.root` |
| `source.commit`, `source.branch` | `git.head`, `git.headName` |
| `source.dirty` | `git.dirty == "true"`: the commit is approximate |

The transform keeps only these fields. It drops the update's `message`,
`config`, `deployment` and `resourceChanges`, and all other environment
keys, for example `git.author*`, `git.committer*`, `pulumi.env.*` and
`pulumi.flag.*`.

The observation scope is `pulumi/<org>/stacks`. A run for one organization
does not mark the stacks of another organization as gone. A stack that
fails to read is a failed input, and then nothing is marked gone.

## `pulumi.#Resource`

One record per resource in a stack's state, components included. Identity:
`urn`.

| Field | From the state resource |
| --- | --- |
| `urn`, `type`, `id`, `custom`, `external`, `protect`, `parent`, `dependencies`, `created`, `modified`, `sourcePosition` | The same fields (`external` is `false` when absent) |
| `name`, `depth` | From the URN: its last segment, and the length of its type chain (0 for the stack's root resource) |
| `nameSuffix` | The name after the parent's name (`-subnet` for `east-subnet` under `east`). Absent when the name does not start with the parent's name, or is equal to it |
| `provider` | The provider reference without its `::<id>` suffix |
| `live.metadata.uid`, `.name`, `.namespace` | `outputs.metadata` of `kubernetes:*` types, plain strings only |
| `live.name` | The relative resource name of a GCP resource, built from `id` for the types below |

Pulumi state holds secrets that Pulumi does not mark as secret: shell
commands and their environment, Secret and ConfigMap data, the
`last-applied-configuration` annotation, database passwords and provider
credentials. The transform keeps none of them. It drops `inputs`, every
output except the `live` values, `propertyDependencies`,
`additionalSecretOutputs` and `initErrors`. A secret envelope at a `live`
path is dropped, and `reject_keys` stops the populate if an envelope is
still in a record. An export with no `resources` array is a stack with no
records, not a failed input.

### Links to live records

A state resource is not a node of its own. It declares `_pudl.same_resource`
keys, so it groups with the record of the real resource that another pack
collected (one node in `pudl ui`, "Same resource as" in `pudl show`):

- Kind `k8s.object`, key `live.metadata.uid`: every `kubernetes:*` resource
  links to the same object from any Kubernetes source, such as the GCP
  pack's `gcp.#K8sDeployment`.
- Kind `gcp.resource`, key `live.name`: the relative resource name
  (`projects/P/global/networks/N`). The GCP pack's schemas for networks,
  subnetworks, addresses, forwarding rules, routers, GKE clusters, buckets
  and service accounts declare the same key from their `selfLink` or
  `name`.

`live.name` comes from the state resource's `id`:

| Pulumi type | `live.name` |
| --- | --- |
| `gcp:compute/network:Network`, `subnetwork:Subnetwork`, `address:Address`, `globalAddress:GlobalAddress`, `forwardingRule:ForwardingRule`, `globalForwardingRule:GlobalForwardingRule`, `router:Router`, `gcp:serviceaccount/account:Account` | `id` as is |
| `gcp:container/cluster:Cluster` | `id`, with `locations/Z` rewritten to `zones/Z` for a zonal cluster, as the cluster's `selfLink` names it |
| `gcp:storage/bucket:Bucket` | `b/<id>`, the Storage API's relative name |

Any other type gets no `live.name` and no link. The `id` formats were
checked against live exports (2026-11-12) for every type in the table
except a zonal GKE cluster, which no stack held. Not yet linked, with
their live `id` formats: projects (`projects/P`), Artifact Registry
repositories (`projects/P/locations/L/repositories/R`), DNS zones
(`projects/P/managedZones/Z`) and record sets
(`projects/P/managedZones/Z/rrsets/NAME/TYPE`).

- Kind `cloudflare.resource`, key `live.cloudflare.id`: the resource's own
  ID. The Cloudflare pack's schemas for zones, DNS records, rulesets,
  tunnels and Access applications declare the same key from their `id`.

`live.cloudflare.id` is the state resource's `id` as is, for these types
of provider version 6 (`_pulumiCloudflareIDTypes`):

| Pulumi type | Cloudflare pack schema |
| --- | --- |
| `cloudflare:index/zone:Zone` | `cloudflare.#Zone` |
| `cloudflare:index/dnsRecord:DnsRecord` | `cloudflare.#DNSRecord` |
| `cloudflare:index/ruleset:Ruleset` | `cloudflare.#Ruleset` |
| `cloudflare:index/zeroTrustTunnelCloudflared:ZeroTrustTunnelCloudflared` | `cloudflare.#Tunnel` |
| `cloudflare:index/zeroTrustAccessApplication:ZeroTrustAccessApplication` | `cloudflare.#AccessApp` |

Any other `cloudflare:*` type gets no key and no link. The `id` of each
type in the table was read from the state of a real import into a scratch
stack (2026-12-03). The types of provider version 5 have other names and
are not listed.

### In pudl ui

`pulumi.#Resource` and `pulumi.#Stack` set `_pudl.graph.member_only`, so
no Pulumi record is a node of its own. A state resource with a live partner
is one node with it; the node's inspector gets a "Pulumi" section from the
pack's `graph_detail` rules: `stack`, `type`, `repo`, `root` and `commit`
of the stack's latest update (with a `commit note` when the update ran
from a dirty working tree), and `component`, the path of components from
the stack's root resource. A state resource with no partner, and every
stack, is left out of the graph and counted under coverage as
`member-only`; `pudl list`, `pudl show` and `pudl query` still have them.

## Facts and rules

| Relation | Arguments |
| --- | --- |
| `pulumi_resource` (fact) | `urn`, `stack`, `type`, `name`, `depth`, `custom`, `external`, `parent`, `has_parent`, `name_suffix`, `has_name_suffix` |
| `pulumi_stack_source` (fact) | `stack`, `repo`, `root`, `commit`, `dirty` |
| `pulumi_managed` (rule) | `urn`, `stack`: `custom` and not `external`, providers included |
| `pulumi_ancestor` (rule) | `urn`, `ancestor`: every resource above `urn` in its parent chain |
| `graph_detail` (rules) | `resource_id`, `section: "Pulumi"`, `key`, `value`, `rank`: the inspector rows above |

`name` is the URN's last segment. `depth` counts the URN's type chain: the
stack's root resource is 0, a resource directly under it 1, one inside a
component 2.

A root resource has no `parent` argument. Rules that join on `parent` match
`has_parent: true` first, because a missing argument reads as `null`.

```bash
pudl query pulumi_ancestor urn=<urn>
```

## IaC coverage: what no stack manages

Each live record is in one of three states:

| State | Meaning |
| --- | --- |
| managed | Its `same_resource` group holds a `pulumi_managed` resource |
| unmanaged | Its kind can link, and no managed resource is in its group |
| unknown | Its kind cannot link yet. pudl makes no claim, and the record is in none of the relations below |

"Can link" is decided by the `same_resource` kind. `gcp.resource` and
`cloudflare.resource` are listed, so the Pulumi types in the two tables
above and their live schemas can be managed or unmanaged. Every other
record is unknown, Kubernetes objects included.
`cmd/pulumi_pack_iac_links_test.go` and `cmd/pulumi_pack_cloudflare_test.go`
hold the lists of each kind equal: a live schema must not declare the key
before the pack derives it for the schema's Pulumi type.

| Relation | Arguments |
| --- | --- |
| `iac_link_kind` (facts) | `kind`, `tool`: `gcp.resource` and `cloudflare.resource`, each with `pulumi` |
| `iac_linkable` (rule) | `resource_id`, `schema`, `kind`, `key`: a record with a key of a listed kind, state resources included |
| `iac_managed` (rule) | `resource_id`, `tool`, `stack`, `urn`: a live record and the `pulumi_managed` resource with the same key |
| `iac_read_by` (rule) | `resource_id`, `tool`, `stack`, `urn`: a live record and a state resource with `external: true` that has the same key |
| `iac_exempt` (rules in other packs) | `resource_id`, `reason`: outside IaC on purpose. The GCP pack has rules for provider defaults and for resources a managed cluster makes. Add workspace rules for local decisions |
| `iac_unmanaged` (rule) | `resource_id`, `schema`, `kind`, `key`: linkable, not managed, not exempt, and not a state resource |
| `iac_unmanaged_read_by` (rule) | `resource_id`, `tool`, `stack`, `urn`: the `iac_read_by` rows of unmanaged records |

A resource that stacks only read with a get function is not managed. If no
other stack manages it, it is unmanaged, and `iac_unmanaged_read_by` names
each stack that reads it. An import into such a stack also needs a code
change: the get call must become a normal declaration.

```bash
pudl query iac_unmanaged schema=gcp.#Network
pudl query iac_exempt reason=gcp-default-network
```

`pudl ui` shows the counts under coverage: managed, unmanaged, unknown,
and exempt when there are any (`meta.coverage.iac` in `pudl graph export`).
The counts are per graph node, so they add up to the resources shown.

### The check

The check is off by default, because it reports too much until the
exemption rules fit your resources. To turn it on, add this to
`.pudl/schema/settings.cue`, next to `_pulumiOrg`:

```cue
_pulumiIaCUnmanagedCheck: true
```

Then run the live collectors, the Pulumi collectors and the check:

```bash
pudl check pulumi-iac-coverage
```

`pulumi-iac-coverage` is a checks-only model with two checks:

| Check | Severity | Finding |
| --- | --- | --- |
| `iac-unmanaged` | warn | Each row of `iac_unmanaged` |
| `iac-unmanaged-read-by` | info | Each row of `iac_unmanaged_read_by`: the stacks that read an unmanaged resource |

The checks read the latest known facts of every collector. Stale Pulumi
data makes a managed resource read as unmanaged, so collect both sides
before you trust a finding. Without a pack that has `iac_exempt` rules, a
query of `iac_unmanaged` warns that `iac_exempt` has no rule.

## Import file: bring unmanaged resources under a stack

`pulumi import --file` reads a JSON file of `{type, name, id}` entries and
adopts each resource into a stack. The `pulumi-import` export writes that
file from the unmanaged resources. pudl writes the file and runs nothing.

```bash
pudl check <live collectors> pulumi-stacks pulumi-resources
pudl export rows pulumi-import stack=<org>/<project>/<stack> --out ~/imports/network.json
```

1. Collect both sides first. The export refuses to run when the newest
   `pulumi.#Resource` snapshot is more than one day older than the newest
   snapshot of any other schema, or when there is none. Stale state makes
   a managed resource read as unmanaged. `--allow-stale` turns the refusal
   into a warning.
2. Choose the rows with constraints, as in `pudl query`: `stack=<name>` for
   the resources with that stack hint, `stack=` for the resources with no
   hint, `schema=gcp.#Network` for one type.
3. `--out` must be outside the workspace and outside any git work tree.
4. Read the summary. Run `pulumi preview` on the target stack and make
   sure it is clean. Then run the `pulumi import --file` line that the
   summary prints.

The file holds a type, a name and an import ID for each resource, and
nothing else:

- No property values.
- No `parent` and no `provider`: each entry is flat, at the stack root. If
  the stack builds its resources inside components, move the generated code
  into the component by hand, or use the `pulumi-import-into-components`
  export (below).
- Never a `version`, so the target stack's own provider decides.
- Names are unique in the file. Resources that share a name get a number
  each (`app_1`, `app_2`).

### The import map

`_pulumiImport` has one `{in, out}` shape per live schema that can link. It
is the reverse of the `live.name` table above.

| Schema | Pulumi type | Import ID | Name |
| --- | --- | --- | --- |
| `gcp.#Network` | `gcp:compute/network:Network` | The key as is | Last segment |
| `gcp.#Subnetwork` | `gcp:compute/subnetwork:Subnetwork` | The key as is | Last segment |
| `gcp.#Address` | `gcp:compute/address:Address`, or `globalAddress:GlobalAddress` for a `/global/` key | The key as is | Last segment |
| `gcp.#ForwardingRule` | `gcp:compute/forwardingRule:ForwardingRule`, or `globalForwardingRule:GlobalForwardingRule` for a `/global/` key | The key as is | Last segment |
| `gcp.#Router` | `gcp:compute/router:Router` | The key as is | Last segment |
| `gcp.#ServiceAccount` | `gcp:serviceaccount/account:Account` | The key as is | The account ID: the email up to `@` |
| `gcp.#GKECluster` | `gcp:container/cluster:Cluster` | The key, with `zones/Z` rewritten to `locations/Z` | Last segment |
| `gcp.#Bucket` | `gcp:storage/bucket:Bucket` | The bucket name: the key without `b/` | The bucket name |

A name keeps letters and digits. Every other run of characters becomes one
dash. A schema with no entry can link but cannot be imported: the summary
lists its rows under "No import mapping", and they are not in the file.
`cmd/pulumi_pack_import_test.go` holds the map equal to the link table, and
checks a rendered file against the documented `pulumi import --file`
format. The GCP import IDs follow the provider's documented formats. No
run against a real stack has checked them yet.

The key of a Cloudflare resource holds only its own ID, and most import
IDs start with the ID of the zone or the account. A live pack gives that
ID, and a readable name, in `iac_import_detail(resource_id, parent, name,
qualifier)`. Every export reads the relation.

| Schema | Pulumi type | Import ID | Name |
| --- | --- | --- | --- |
| `cloudflare.#Zone` | `cloudflare:index/zone:Zone` | `<zone>` | The zone name |
| `cloudflare.#DNSRecord` | `cloudflare:index/dnsRecord:DnsRecord` | `<zone>/<record>` | The record name and type: `www-example-com-a` |
| `cloudflare.#Ruleset` | `cloudflare:index/ruleset:Ruleset` | `zones/<zone>/<ruleset>` | The zone name and the phase |
| `cloudflare.#Tunnel` | `cloudflare:index/zeroTrustTunnelCloudflared:ZeroTrustTunnelCloudflared` | `<account>/<tunnel>` | The tunnel name |
| `cloudflare.#AccessApp` | `cloudflare:index/zeroTrustAccessApplication:ZeroTrustAccessApplication` | `accounts/<account>/<application>` | The application name |

A real `pulumi import` accepted each type and each import ID format in
this table (2026-12-03, provider 6.24.0). A `*` in a record name becomes
`wildcard`. An entry that needs its detail row and has none is listed
under "No import detail" and is not in the file. Use `kind=cloudflare.resource`
or `schema=cloudflare.#DNSRecord` to select Cloudflare rows.

What the same run showed about a Cloudflare import:

- Import with a read-only API token. `pulumi preview` sends a dry-run
  write request for a ruleset, and a read-only token makes the API refuse
  it.
- `pulumi import` writes program code only with `--out`. A resource that
  is in the state and not in the program shows as a delete in the next
  preview. Set `protect` on each import.
- The generated code of an Access application sets `selfHostedDomains`
  and `destinations`, and the provider accepts only one. Remove one by
  hand.
- The generated code of a ruleset drops each `false` value, such as
  `enabled: false` on a category override. Add the value by hand from the
  state.
- After those two edits the preview shows an update for the resource,
  because the inputs that the import recorded differ from the valid
  program. Read the diff: it must hold only the edit. A DNS record, a
  zone and a tunnel showed no change.

### Stack hints and the summary

pudl cannot decide which stack must own a resource. It proposes one:

| Relation | Arguments |
| --- | --- |
| `iac_stack_hint` (rule) | `resource_id`, `stack`, `via`: the stack that manages the resource's container. `via` is the graph edge type (`in_network`, `in_subnet`). A resource has zero, one or several hints |
| `iac_container` (rules in other packs) | `resource_id`, `container`, `via`: the GCP pack resolves its `in_network` and `in_subnet` edges to the network or subnet record |
| `pulumi_import_row` (rules) | `resource_id`, `schema`, `kind`, `key`, `stack`, `via`, `read_by`: one `iac_unmanaged` row for each hint and each stack that reads the resource. `stack` and `via` are `""` with no hint. `read_by` is `""` when no stack reads the resource |

The summary prints:

- The count of resources per Pulumi type.
- The resources under each stack hint, and the resources with no hint.
- Each stack that reads a resource with a get function. Before an import
  into that stack, change the get call into a normal declaration.
- The rows with no import mapping.
- The `pulumi preview` reminder and the `pulumi import --file` line.

Without a pack that has `iac_container` rules, a query warns that
`iac_container` has no rule, and no resource has a hint.

### Component hints: import under an existing component

A stack built from components expects a new resource to be the child of a
component. The `pulumi-import-into-components` export writes the same file
as `pulumi-import`, and also sets `parent` where one component fits:

```bash
pudl export rows pulumi-import-into-components stack=<org>/<project>/<stack> --out ~/imports/network.json
```

| Relation | Arguments |
| --- | --- |
| `iac_component_hint` (rule) | `resource_id`, `component_urn`, `stack`: a component of the stack with a direct child that the stack manages and that is in the same container as the resource. The stack's root resource is not a component. A resource has zero, one or several hints |

- A hint counts when its stack is a stack hint of the resource in the
  selected rows. With `stack=<name>`, only the components of that stack
  count.
- A resource with one such component gets `parent: <name>`. The file's
  `nameTable` maps `<name>` to the component's URN from state. `<name>` is
  the component's name and `__parent` (`core-subnets__parent`). No resource
  name holds `__`. Components that share a name get a number each.
- A resource with no hint, or with several, stays flat. The summary lists
  the resources with several hints and each component. pudl never chooses.
- The summary names each parent, its URN, its stack and its new children.
  It warns when the parents are in more than one stack, because an import
  takes one stack.
- The default export, `pulumi-import`, never sets `parent`.

pudl writes no program code. After the import, declare each child inside
its component by hand, with the name from the file. The summary prints the
import line with `--generate-code=false`.

The file form follows one run on a scratch stack (Pulumi v3.268.0, see the
design's spike result): the child got a URN under the component, and
`pulumi preview` showed no changes after the hand edit. No run has checked
a file from this export against a real stack yet.

### New component instances from known component shapes

The `pulumi-import-new-components` export places unmanaged resources under
a new instance of a component that the hinted stack already uses:

```bash
pudl check <live collectors> pulumi-stacks pulumi-resources
pudl query pulumi_component_shape stack=<org>/<project>/<stack>
pudl export rows pulumi-import-new-components stack=<org>/<project>/<stack> --out ~/imports/sites.json
```

pudl reads component shapes from collected stack state only. It reads no
provider schema and no program source. It covers components from provider
packages and components from your own programs alike, because both are
the same record in state.

| Relation | Arguments |
| --- | --- |
| `pulumi_component` (rule) | `urn`, `stack`, `type`, `name`: a resource with `custom: false` below the stack's root resource |
| `pulumi_component_no_pattern` (rules) | `urn`, `reason`: an instance that gives no shape. `child-name`: a managed child has a name outside the pattern. `child-component`: a child is a component |
| `pulumi_component_child` (rule) | `component`, `stack`, `type`, `child_type`, `suffix`: one managed child of an instance that has a pattern |
| `pulumi_component_shape_of` (rule) | `component`, `shape`: the shape of an instance. A shape is named by the least URN of its instances |
| `pulumi_component_shape` (rules) | `shape`, `stack`, `type`, `child_type`, `suffix`, `instances`, `confidence`: one row per child of a shape |

A shape is one set of children that instances of a component type hold in
one stack. Each distinct set is a shape of its own. `instances` counts the
instances with that set. `confidence` is `seen` for two instances or more,
and `low` for one instance, because one instance does not show which part
of a name is fixed.

The match, per stack hint of a resource:

1. A resource fits a child of a shape when the types are equal and the
   resource's name ends with the child's suffix. The rest of the name is
   the name of the new instance (`north` for `north-subnet`).
2. The fits of one shape, one instance name and one container
   (`iac_container`) are a match. A match is full when each child of the
   shape has one resource.
3. A full match of a `seen` shape gives one entry `{type, name,
   component: true}` with no `id`, and its children get `parent: <name>`.
   No `nameTable` entry is needed.

The export never guesses. These cases go to lists in the summary, and the
resources stay flat:

- A partial match: a child has no resource, or more than one.
- A name that fits no child, for a resource whose type is a child of a
  shape. A child with another name imports without an error, and the next
  preview replaces it.
- A full match of a `low` shape.
- A full match that shares a resource with another full match.
- A full match whose instance name or child name would be in the file
  twice.

The summary prints each new instance with its component type, its stack
and its children. pudl writes no program code: write each component call
by hand, with the instance name from the file.

Limits:

- The one name pattern is `<component name><suffix>`, with a suffix that
  is not empty. An instance with a managed child of another name gives no
  shape. That includes a child with the component's own name: the file
  would then hold that name twice.
- An instance with a child component gives no shape. An instance with no
  managed child gives no shape. A child that the stack only reads is not
  part of a shape.
- A shape belongs to one stack. A resource is matched to the shapes of its
  stack hints only, so a resource with no stack hint is never matched.
- The resource's name in the file comes from its live name (the import
  map). A component that gives its children other names does not match.
- No entry sets `remote: true`. State does not show whether a component
  type comes from a provider package: the record is the same in both
  cases, and a provider resource of the type's package in the stack does
  not prove it (some provider SDKs build components in the program). The
  design's spike did not confirm `remote: true` with a real provider
  component.
- Records collected before this version have no `nameSuffix`. Run the
  Pulumi collectors again, or no instance has a pattern.
- No run has checked a file from this export against a real stack yet.

## Fixtures

The response shapes come from a live check with a read-only org token
(2026-11-10). All values are placeholders. Each `updates-<name>.json` file
is the `updates` array of one stack's `/updates` response, and each
`resources-<name>.json` file is the `deployment.resources` array of one
export. `resources-dev.json` is hostile: it holds a kubeconfig provider, a
Secret with a last-applied annotation, a ConfigMap with a secret envelope
as its name, a `command:local:Command` with env values, a SQL user with
a plaintext password and a Deployment with an env value in its outputs.
`resources-prod.json` holds GCP resources whose ids match the GCP pack's
fixtures, and two instances of one component shape (`example:index:Site`),
so `cmd/pulumi_pack_links_test.go` can check the links with both
packs installed. Planted values (`FAKE-NOT-A-SECRET-*`) must never reach the
catalog. `cmd/pulumi_pack_test.go` and `cmd/pulumi_pack_resources_test.go`
search every stored file for them.
