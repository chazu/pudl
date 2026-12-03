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

Add them to a file of package `models`, for example `.pudl/schema/settings.cue`.
CUE adds a `package models` file in an ancestor directory of
`schema/models` to that package, so one file can hold every pack's settings:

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
| `pulumi_resource` (fact) | `urn`, `stack`, `type`, `name`, `depth`, `custom`, `external`, `parent`, `has_parent` |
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

"Can link" is decided by the `same_resource` kind. Only `gcp.resource` is
listed, so the ten Pulumi types in the table above and their GCP pack
schemas can be managed or unmanaged. Every other record is unknown,
Kubernetes objects included. `cmd/pulumi_pack_iac_links_test.go` holds the
two lists equal: a GCP schema must not declare the key before
`_pulumiGCPName` has its Pulumi type.

| Relation | Arguments |
| --- | --- |
| `iac_link_kind` (fact) | `kind`, `tool`: `gcp.resource`, `pulumi` |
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
exemption rules fit your resources. To turn it on, add this to the file
that holds `_pulumiOrg`:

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
fixtures, so `cmd/pulumi_pack_links_test.go` can check the links with both
packs installed. Planted values (`FAKE-NOT-A-SECRET-*`) must never reach the
catalog. `cmd/pulumi_pack_test.go` and `cmd/pulumi_pack_resources_test.go`
search every stored file for them.
