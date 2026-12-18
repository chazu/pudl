# PUDL Development Plan

Living document tracking what is built and what comes next.

## What's Built

### Catalog payload paths relative to the workspace (2026-12-18)

Catalog rows store `stored_path` and `metadata_path` relative to the pudl
root. `CatalogDB` makes them relative on write and resolves them on read, so
a copied workspace reads its own payloads and its delete and prune clean its
own files. Migration 29 rewrites existing absolute rows. See
`implog/2026_12_18_relative_catalog_paths.md`. This is `pudl-s8x`.

### Argo CD pack: API collectors on the same schemas (2026-12-18)

`argocd-api-applications` and `argocd-api-applicationsets` read
Applications and ApplicationSets from the Argo CD API with GET requests
(`#HTTPObserve`), with the token from `PUDL_ARGOCD_TOKEN`. A guard checks
the token's account and that it may not update, delete or sync
Applications. The same transforms shape the items, so a record from the
API equals the kubectl record of the same object. See
`implog/2026_12_18_argocd_api_collectors.md`. This is `pudl-avqx.10`.

### One settings file for every pack: `schema/settings.cue` (2026-12-18)

`pudl init` and `pudl pack install` write `schema/settings.cue` (package
`models`, comments only, mode 0600) when it is missing, and never replace
it. CUE adds it to the `models` package, so every pack's models read it.
New `.gitignore` files leave it out of Git. Per-pack files such as
`models/gcp_settings.cue` still work. `pudl doctor` warns when one of them
and `settings.cue` set the same field. The gcp, aws and pulumi READMEs name
the new file. Tracker task pudl-bcm2.

### GCP graph: load balancing chain edges (2026-12-18)

`pudl-q4v.22`: the GCP pack's graph follows a load balancer from the
forwarding rule (`forwards_to`, `in_network`) to its proxy (`uses_url_map`,
`presents_certificate`, `uses_ssl_policy`), URL map (`maps_to`) and backend
service (`routes_to`, `uses_health_check`, `filtered_by`). A serverless NEG
`routes_to` its Cloud Run service in its own region. See
`implog/2026_12_18_gcp_lb_graph.md`.

### Cloudflare pack: tunnel routes and R2 public domains (2026-12-18)

`#HTTPObserve` has a second level of inputs: `each.sub` lists the
sub-inputs of each input, and runs use `{{sub}}`. Two new Cloudflare
collectors use it. `cloudflare-tunnel-routes` reads the ingress rules of
every tunnel (`cloudflare.#TunnelRoute`), and `cloudflare-r2-domains`
reads the r2.dev and custom domains of every R2 bucket
(`cloudflare.#R2BucketDomain`). New graph edges: `in_tunnel`, `serves`
and `public_at`. The field names come from Cloudflare's API docs and were
not checked against a live account. See
`implog/S-df86-cloudflare-tunnel-routes-r2-domains.md` (`pudl-2nnb`).

### Argo CD pack: destination by name through cluster Secrets (2026-12-18)

`argocd-clusters` and its fixture twin read Argo CD's cluster Secrets and
keep `data.name` and `data.server` only. kubectl prints them through a
go-template that writes nothing else, so the credentials never reach pudl.
`argocd.#Cluster` records (no graph node) feed `argocd_named_cluster`, and
an Application whose destination gives a name now has a target host and a
`deploys_to` edge, ApplicationSet clusters-generator Applications too. See
`implog/2026_12_18_argocd_destination_by_name.md`. This is `pudl-avqx.9`.

### Kubernetes Nodes linked to GCE and EC2 instances (2026-12-18)

A Kubernetes Node and the VM its `spec.providerID` names are one resource
(`same_resource` kind `cloud.vm`, built in). `k8s.#Node` reads GCE project,
zone and name from `gce://project/zone/name`, and zone and instance ID from
`aws:///zone/i-...`. `gcp.#ComputeInstance` and `aws.#EC2Instance` declare
the same keys. Other providers yield no key. Graph and key values take a
new `match` option: a regular expression whose one capture group is the
value. See `implog/S-a530-k8s-node-vm-link.md` (`pudl-0qh`).

### GCP graph: folder, organization and policy edges (2026-12-18)

`pudl-q4v.21`: the GCP pack's graph places a folder `in_folder` or
`in_organization` its parent, draws a hierarchical firewall policy
`enforced_on` each associated organization or folder, and an organization
policy `set_on` its organization, folder or project. A project stays a
reference, because the policy names it by number. Organizations and folders
have the admin role. Projects are not placed under folders. See
`implog/2026_12_18_gcp_hierarchy_graph.md`.

### Export rows: a summary that fails to evaluate warns (2026-12-18)

`pudl export rows` dropped a `shape.summary` that referred to a missing
field and printed nothing. Now every summary that fails to evaluate gives
a warning on stderr with the export name, its file and the CUE error. The
document is still written with every row. `rowexport.Document.SummaryErr`
holds the error. See `implog/S-7a47-export-summary-warning.md`
(`pudl-0ca9`).

### CUE library upgraded to v0.18.1 (2026-12-18)

pudl now builds against `cuelang.org/go v0.18.1` (was v0.16.0). From
language version v0.18.0 on, a struct that embeds a definition is closed
to that definition's fields. `#CommandObserve` embedded `#CommandSource`
and declared `schema` and `fallback` next to it, so a model compiled at
the current language version (as `CompileString` does) rejected them.
`#CommandObserve` now embeds the open `_commandSource`, and
`#CommandSource` is defined from it. Workspace `cue.mod/module.cue` files
stay at `language: version: "v0.16.0"`: a raise to v0.18.0 changes how
user and pack schemas close, and is a separate migration.

The deprecated `cue.Value.Context` (v0.17) is no longer used, and its lint
exclusion is gone. The schema loader records the context that built each
schema (`SchemaSet.Contexts`). Validation, inference and policies compile
record data in that context. `systemmodel.NewTemplate` takes the context
from its caller.

### Pulumi and Cloudflare packs: Cloudflare in IaC coverage and the import file (2026-12-03)

Zones, DNS records, rulesets, tunnels and Access applications of the
Cloudflare pack declare the `same_resource` kind `cloudflare.resource`,
keyed by the resource's own ID. The Pulumi pack derives the same key from
the state `id` of five `cloudflare:index/*` types of provider version 6
and lists the kind in `iac_link_kind`, so these resources are managed or
unmanaged. The import map has an entry for each of the five schemas. The
Cloudflare pack gives the zone or account ID and a readable name in
`iac_import_detail(resource_id, parent, name, qualifier)`, and the three
`pulumi-import` exports read it. Each type token, state `id` and import ID
format comes from a real import into a scratch stack. Not done: R2
buckets, and exemption rules for records that another system makes. See
`implog/2026_12_03_pulumi_import_cloudflare.md` (`pudl-19oc.5`).

### Pulumi pack: import as new component instances (2026-12-02)

The export `pulumi-import-new-components` places unmanaged resources
under a new instance of a component that a stack already uses. The
relation `pulumi_component_shape(shape, stack, type, child_type, suffix,
instances, confidence)` comes from collected stack state only. A child
name pattern is `<component name><suffix>`. A full match with a shape
that two or more instances share gives one `component: true` entry and
its children. Low-confidence matches, partial matches, competing
matches and names that fit no child go to summary lists, and the export
never guesses. `remote: true` is never set. The Pulumi collectors must
run again before any instance has a pattern, because the pattern needs
the new `nameSuffix` field. pudl generates no program code. Not done: a
live run. See `implog/2026_12_02_pulumi_import_new_components.md`
(`pudl-19oc.8`).

### Pulumi pack: import into existing components (2026-12-02)

The export `pulumi-import-into-components` writes the same entries as
`pulumi-import`, and it sets `parent` and a `nameTable` entry for each
resource with exactly one `iac_component_hint(resource_id,
component_urn, stack)`. The hint is the component that is the direct
parent of a managed child in the same container. A resource with no
hint or with several hints stays flat, and the summary lists it. Core
gained two generic features: an export declaration takes `with:
{<name>: "<relation>"}`, and the files of one exports directory are one
CUE package. pudl generates no program code. Not done: a live run. See
`implog/2026_12_02_pulumi_import_component_hints.md` (`pudl-19oc.6`).

### Pulumi pack: import map and the `pulumi-import` export (2026-12-02)

`pudl export rows pulumi-import [stack=<name>] --out FILE` writes a
Pulumi bulk import file for the resources that no stack manages. The
import map `_pulumiImport` gives the Pulumi type, import ID and name for
eight GCP schemas. A schema with no entry is listed under "No import
mapping". Entries are flat: no parent, no provider, never a version.
`iac_stack_hint(resource_id, stack, via)` proposes the stack that manages
the resource's network or subnet, through `iac_container` in the GCP
pack. An export declaration takes `freshness: {schemas, max_lag}`, and
the command refuses stale data unless `--allow-stale` is set. Not done:
a live run of `pulumi import --file` on a file from this export. See
`implog/2026_12_02_pulumi_import_export.md`. Step 4 of the import plan
design (`pudl-19oc.4`).

### Spike: components in a Pulumi bulk import file (2026-12-02)

A scratch-stack run confirmed that `pulumi import --file` accepts a child
under an existing component (`parent` plus `nameTable`) and a new
component instance (`component: true`), and that a matching program then
gives an empty preview. A child name that the code does not give imports
but is replaced on the next preview. `remote: true` is not confirmed with
a real provider component. Results are in section 6 of
`docs/design/2026-12-02-iac-import-plan.md` and in
`implog/2026_12_02_import_component_spike.md` (`pudl-19oc.7`).

### IaC coverage: `iac_*` relations and the `iac-unmanaged` check (2026-12-02)

The Pulumi pack derives `iac_link_kind`, `iac_linkable`, `iac_managed`,
`iac_read_by` and `iac_unmanaged`. A resource is managed, unmanaged or
unknown. A type with no link key is unknown. A resource that stacks only
read stays unmanaged, with a note from `iac_unmanaged_read_by`. The GCP
pack adds `iac_exempt` rules for provider defaults and for resources
that a managed cluster makes. The checks-only model
`pulumi-iac-coverage` is off until the workspace sets
`_pulumiIaCUnmanagedCheck: true`. `pudl ui` coverage shows the counts.
See `implog/2026_12_02_iac_unmanaged.md`. Step 2 of the import plan
design (`pudl-19oc.2`).

### Named exports over query rows: `pudl export rows` (2026-12-02)

A pack or workspace declares `exports: <name>: {query, shape: {in, out},
format}` in `schema/pudl/exports/`. `pudl export rows <name> --out FILE`
evaluates the query, passes all rows to the shape as one `in` list, and
writes `out` as the document. The command refuses an `--out` path inside
the workspace or any git work tree, and it refuses to write a document
in which the secret scan finds something. It runs no other command. See
[Export rows as one document](datalog.md) and
`implog/2026_12_02_named_row_exports.md`. Step 3 of the import plan
design (`pudl-19oc.3`).

### Datalog: stratified negation (2026-12-02)

A rule body takes `{not: {rel, args}}`, which holds when no row matches.
Every variable of a negated atom must be bound by a positive atom, and a
relation must not depend on its own negation; both are errors that name
the rule. The SQL compiler emits `NOT EXISTS`, on the acyclic and the
fixpoint paths, under time travel too. See
[Datalog: negation](datalog.md#negation) and
`implog/2026_12_02_datalog_stratified_negation.md`. Step 1 of the import
plan design (`pudl-19oc.1`).

### Design: import plan for resources outside IaC (2026-12-02)

An accepted design, not built: stratified negation in the Datalog
engine, `iac_*` relations with three coverage states (managed, unmanaged,
unknown), exemption rules, an import map in the Pulumi pack, and named
exports over query rows that write a Pulumi bulk import file. pudl writes
the file and runs nothing. Kubernetes objects are out of the first
version. See
`docs/design/2026-12-02-iac-import-plan.md` and
`implog/2026_12_02_iac_import_plan_design.md`. Absorbs `pudl-7g8j.7`.

### Pulumi pack: display info for both types (2026-12-02)

`pulumi.#Stack` and `pulumi.#Resource` declare `graph: display`, so
`pudl doctor` no longer reports them as types without display info. See
`implog/2026_12_02_pulumi_display_info.md`.

### Cloudflare pack; paged #HTTPObserve runs (2026-12-02)

`pudl pack install cloudflare`: accounts, zones, DNS records, zone
settings, WAF and rate-limit rulesets, tunnels, Access applications and R2
buckets, read with GET requests behind a token guard; allow-list
transforms; nine posture checks; edges from DNS records to tunnels and to
external GCP forwarding rules; fixture collectors. `#HTTPObserve` now
counts numbered pages (`page: {param, total?}`), pages a run's records,
and reads a declared status as an empty input (`empty_status`). The types
are drafts and are not yet checked against a live account. See
`implog/2026_12_02_cloudflare_pack.md`. Closes `pudl-vs88`.

### Kubernetes pack: Node conditions skip the secret scan (2026-11-17)

`k8s.#Node` lists `status.conditions[*].type` and `.reason` in
`_pudl.secret_scan_ignore`: condition names such as node-problem-detector's
are CamelCase constants, not secrets, and no longer raise a likely-secret
warning on every live `k8s-nodes` run. Messages stay scanned. See
`implog/2026_11_17_k8s_node_condition_secret_scan.md`.

### Per-input observation scope; complete Kubernetes collectors (2026-11-16)

An observation scope may contain `{{item}}`: with `each`, every enumerated
input is its own snapshot of its own scope, so completeness, gone marking,
retention and the previous-snapshot lookup are per input. `current` and
`model:` evidence select every input snapshot of the latest run. The
Kubernetes pack's 8 live collectors declare `k8s/{{item}}/<kind>`,
`complete: true`, so a context switch no longer risks marking another
cluster's objects gone and the live posture family reaches a verdict.
Design `docs/design/2026-11-16-per-input-scope.md`; see
`implog/2026_11_16_per_input_observation_scope.md`. This is `pudl-u29`.

### Kubernetes pack: container posture check family (2026-11-16)

`k8s-posture-checks` and `k8s-fixture-posture-checks` check every
container and init container of the Deployments, StatefulSets and
DaemonSets: `privileged-container` (fail), `unpinned-image` (`:latest` or
no tag and no digest; warn), `no-resource-limits` (states the missing
limits; warn) and `may-run-as-root` (container `securityContext` over the
pod's; warn). New facts `k8s_container`, `k8s_init_container`,
`k8s_pod_security` and rules in
`packs/k8s/schema/pudl/rules/k8s_posture.cue`; the workload fixtures pass
and fail each check. The live family was `unknown` until `pudl-u29`
made the collectors complete. See
`implog/2026_11_16_k8s_pack_posture_checks.md`. This is `pudl-5zh`.

### Kubernetes pack: graph display, in_cluster edges, cross-pack link test (2026-11-16)

Every Kubernetes type has a graph name and display info (`K8S`, `DEP`,
`STS`, `DS`, `SVC`, `ING`, `NS`, `NODE`). Pack rules
(`packs/k8s/schema/pudl/rules/k8s_graph.cue`) derive `in_cluster` from every
object to its `k8s.#Cluster` record by host, and `routes_to` from an
Ingress to the Services its paths name. `cmd/k8s_pack_graph_test.go` installs
the GCP and Kubernetes packs and checks that the GKE cluster and the kube
context's cluster are one node, the shared deployments are one node each,
every object has one `in_cluster` edge to that node, and doctor's rule check
passes. Namespace containment is not drawn (no built-in `in_namespace`).
See `implog/2026_11_16_k8s_pack_graph.md`. This is `pudl-3q5.4`.

### Kubernetes pack: Services, Ingresses, Namespaces, Nodes (2026-11-16)

`k8s.#Service` and `k8s.#Ingress` (keyed by cluster, namespace and name),
`k8s.#Namespace` and `k8s.#Node` (keyed by cluster and name), all linked by
UID (`k8s.object`). Live collectors `k8s-services`, `k8s-ingresses`,
`k8s-namespaces`, `k8s-nodes` (current context, `complete: false`;
`_k8sGet` leaves out `-A` for the cluster-scoped kinds) and fixture
collectors. System namespaces and their objects are skipped,
`managedFields` dropped, the last-applied annotation redacted; Service and
Ingress annotation values whose key names a credential are redacted and
URL values lose their userinfo; a Node keeps only addresses, nodeInfo,
conditions, capacity and allocatable of its status. Facts `k8s_service`,
`k8s_service_port`, `k8s_ingress`, `k8s_ingress_host`, `k8s_ingress_path`,
`k8s_namespace`, `k8s_node` (with `provider_id`) and the pack's first rule,
`k8s_ingress_backend`. See `implog/2026_11_16_k8s_pack_objects.md`. This is
`pudl-3q5.3`; next are graph display and `in_cluster` edges (`pudl-3q5.4`).

### Argo CD pack: repository records and sourced_from (2026-11-16)

A repository is a record: `argocd.#Repository`, one per repository the
Applications and ApplicationSets name (`argocd-repositories` and its
fixture twin), identified by the normalized repository URL, so the https,
ssh and scp forms of one repository are one node. A new built-in identity
kind, `git.repo`, keys git repositories, so another pack's record of the
same repository (`built_from` in `pudl-avqx.5`) is the same node. Rules
derive `sourced_from` from Applications and ApplicationSets (template
sources and git generators) to the repository records, with path, chart and
revision properties; no rule draws a node. The rejected option, a
rule-declared `graph_node`, is recorded in the design (decision 7). See
`implog/2026_11_16_argocd_repository_node.md`. This is `pudl-avqx.8`.

### Kubernetes pack: Deployments, StatefulSets, DaemonSets (2026-11-16)

`k8s.#Deployment`, `k8s.#StatefulSet` and `k8s.#DaemonSet`, keyed by
cluster, namespace and name and linked by UID (`k8s.object`) to the same
object another pack sees. Live collectors `k8s-deployments`,
`k8s-statefulsets`, `k8s-daemonsets` (current context, `complete: false`)
and fixture collectors, on the skeleton's run shapes. System namespaces are
skipped, `managedFields` dropped, env values, container `command` and
`args` elements, the last-applied annotation and pod template annotation
values redacted; hostile fixtures plant
nothing in the store. Facts `k8s_deployment`, `k8s_statefulset`,
`k8s_daemonset` give each object's cluster. See
`implog/2026_11_16_k8s_pack_workloads.md`. This is `pudl-3q5.2`; next are
Services, Ingresses, Namespaces and Nodes (`pudl-3q5.3`).

### Argo CD pack: annotation allow list (2026-11-16)

The Argo CD transforms keep only the annotations whose key starts with
`argocd.argoproj.io/` or `argocd-image-updater.argoproj.io/`, on
Application and ApplicationSet metadata and on the ApplicationSet
template, and drop every other one, last-applied configuration included.
A kept value that is a URL with a scheme loses its userinfo
(`_argocdRepoURL`). The last-applied redaction is removed. The hostile
fixtures plant values in annotations off the list and credentials in
Image Updater's git-repository; the tests find none stored. See
`implog/2026_11_16_argocd_annotation_allow_list.md`. Closes `pudl-4a4l`.

### Argo CD pack: credentials in repoURL redacted (2026-11-16)

The Argo CD transforms remove the userinfo of every `repoURL` they keep
(`_argocdRepoURL`): sources of Applications and ApplicationSet templates,
and git generators at the top level and inside a matrix or merge. An
`ssh://` URL keeps its user name; the scp form is kept. The hostile
fixtures plant repository credentials, and the tests find none stored. See
`implog/2026_11_16_argocd_repo_url_userinfo.md`. Closes `pudl-nap8`.

### Pulumi pack: rank on every graph_detail row (2026-11-16)

The Pulumi pack's one-value `graph_detail` rows carry `rank: 0`, so every
`graph_detail` rule has the same head keys as the Argo CD pack's rules, and
`pudl doctor` reports no rule error with the `pulumi`, `gcp`, `k8s` and
`argocd` packs installed. See `implog/2026_11_16_pulumi_graph_detail_rank.md`.
Closes `pudl-a7aa`.

### Argo CD pack: Applications, ApplicationSets and deploy edges (2026-11-16)

The `argocd` pack (`packs/argocd`): `argocd.#Application` and
`argocd.#ApplicationSet` shaped by allow-list transforms, with
`spec.source` and `spec.sources` as one `sources` list and Helm values,
`valuesObject`, file parameter paths and non-image parameter values
redacted; kubectl collectors on the Kubernetes pack's run shapes
(`argocd-applications`, `argocd-applicationsets`) and fixture collectors
with hostile fixtures that plant nothing in the store. Rules derive
`argocd_app_target_host` for in-cluster and server-URL destinations and the
`in_cluster`, `generated_by`, `deploys_to` and `deployed_by` edges;
`sourced_from` is declared. The GCP pack gains
`gcp_gke_cluster_endpoint(resource_id, host)` and the Argo CD
tracking-id annotation fact, which checks the `deployed_by` join with the
instance labels. `pudl pack install` takes several names. See
`implog/2026_11_16_argocd_pack.md`. This is `pudl-avqx.4`.

### Kubernetes pack skeleton: `k8s.#Cluster` and the List unwrap (2026-11-16)

The `k8s` pack (`packs/k8s`): `k8s.#Cluster`, the cluster of kubectl's
current context, keyed `k8s.cluster` by API server host so it is one group
with the GKE cluster the GCP pack sees; the live collector `k8s-cluster`
(helper `populators/k8s/cluster.sh`, read-only `config view` and
`version`) and `k8s-fixture-cluster`; and the run shapes the object
collectors and the Argo CD pack share (`_k8sClusterEach`, `_k8sGet`,
`_k8sListTransform`). A run's `transform` may now return a list, one record
per element, so `out: in.items` unwraps the List `kubectl get -o json`
prints without a helper or `jsonpath`. See
`implog/2026_11_13_k8s_pack_skeleton.md`. Closes `pudl-3q5.1`; next are
the workloads (`pudl-3q5.2`).

### Argo CD pack: design (2026-11-13)

Accepted (built 2026-11-16, see above) design for collecting Argo CD Applications and ApplicationSets
with kubectl from the cluster that runs Argo CD: allow-list record shapes,
a normalized `sources` list, Helm value and parameter redaction with an
image-parameter allow list for Image Updater write-back, the
`argocd_app_target_host` rule for the in-cluster destination, and the
`deployed_by`, `deploys_to` and `generated_by` edges. kubectl was chosen
over the Argo CD API; the comparison is recorded. See
`docs/design/2026-11-13-argocd-pack.md` and
`implog/2026_11_13_argocd_pack_design.md`. This is the deliverable for
`pudl-avqx.3`; the build is `pudl-avqx.4`.

### GCP pack: deployment images and Argo instance labels (2026-11-13)

`gcp.#K8sDeployment` projects one fact per container and init container
(name, image reference, registry host, tag, digest), the Artifact Registry
image each runs with `runs_image` edges to `gcp.#ContainerImage` (the name
rewrite now shared with Cloud Run), and the Argo CD instance labels
(`argocd.argoproj.io/instance`, `app.kubernetes.io/instance`) joined by
the rule `gcp_k8s_deployment_argo_app`. See
`implog/2026_11_13_gcp_k8s_deployment_images.md`. Closes `pudl-avqx.2`.

### pudl ui: member_only records and inspector details (2026-11-12)

`_pudl.graph.member_only` makes a schema's records draw only as a
representation of a `same_resource` group; alone they are left out of the
graph and counted as `member-only`. A new core relation, `graph_detail
(resource_id, section, key, value, rank?)`, lets rule files add inspector
sections to a node; a grouped member's ID resolves to its group. The Pulumi
pack uses both: no Pulumi node, and a "Pulumi" section with stack, type,
repo, root, commit (with a dirty note) and the component path. See
`implog/2026_11_12_pulumi_ui_member_only_details.md`. Closes `pudl-7g8j.6`.

### Pulumi pack: links to live GCP and Kubernetes records (2026-11-12)

`pulumi.#Resource` declares `_pudl.same_resource` keys: `k8s.object` by
`live.metadata.uid`, and the new kind `gcp.resource` by `live.name`, the
relative resource name the collector builds from a GCP resource's `id`
(networks, subnetworks, addresses, forwarding rules, routers, GKE clusters,
buckets, service accounts). The GCP pack's schemas for those types declare
the same key from `selfLink` or `name`, and both packs declare the kind.
With both packs installed, a state resource and the live record are one
node. See `implog/2026_11_12_pulumi_same_resource_links.md`. Closes
`pudl-7g8j.5`.

### Pulumi pack: pulumi.#Resource, facts and rules (2026-11-10)

`pulumi-resources` reads every stack's state with GET requests and keeps
one record per resource: URN, type, ID, parent chain and provider, plus the
Kubernetes UID, name and namespace. It keeps no inputs or other outputs. A
hostile fixture proves that no planted secret reaches any stored byte. The
facts `pulumi_resource` and `pulumi_stack_source` feed the rules
`pulumi_managed` and `pulumi_ancestor`. `#HTTPRun` gains
`records_optional`. See `implog/2026_11_10_pulumi_resources.md`. Closes
`pudl-7g8j.4`.

### Pulumi pack: settings, token guard, pulumi.#Stack (2026-11-10)

`pudl pack install pulumi` installs `pulumi-stacks`. It reads each Pulumi
Cloud stack and its latest update (repo, directory, commit, dirty) with GET
requests only. It runs only after a guard accepts the named org access token
with a read-only role. `pulumi-fixture-stacks` runs offline. See
`implog/2026_11_10_pulumi_pack_skeleton.md`. Closes `pudl-7g8j.3`.

### Live check: Pulumi org token with a read-only role (2026-11-10)

An org token with a custom read-only role can read its own role, list
policies, sets and stacks, and export state with ciphertext only, all with
GET requests. Response shapes are fixtures with placeholder values in
`packs/pulumi/populators/pulumi/`. See
`implog/2026_11_10_pulumi_live_token_check.md`. Closes `pudl-7g8j.10`.

### GCP pack: build and deploy types (2026-11-09)

Batch (d) of `pudl-q4v.7`: Cloud Build triggers, App Engine applications,
services and versions, Cloud Functions and Cloud Run domain mappings, on
Cloud Asset Inventory with gcloud fallbacks (live parity verified end to
end both ways), except App Engine services (CAI only). Environment and
substitution maps are redacted whole, with their names kept. See
`implog/2026_11_09_gcp_batch_d_build_deploy.md`. Batches (e)–(f) remain.

### #HTTPObserve: guard with several named requests (2026-11-06)

`guard.get` can name several paths; pudl sends them in name order and binds
each response as `check.in.<name>`, so one check can join a token's
identity, role and permission sets. See
`implog/2026_11_06_http_guard_named_requests.md`. Closes `pudl-7g8j.9`.

### #HTTPObserve: GET-only HTTP populate source (2026-11-06)

Collectors can read HTTPS APIs from CUE with no shell helpers: GET only, to
one origin, token from one environment variable, a guard request that must
pass first, paged enumeration, responses decoded in memory, and
`reject_keys` to fail closed. Errors name paths, never values. A ratchet
keeps outbound HTTP inside `internal/populate`. First step of the Pulumi
pack (`pudl-7g8j`); see `implog/2026_11_06_http_observe.md`. Closes
`pudl-7g8j.1`.

### Pre-push scan for operational details (2026-11-06)

A lefthook `pre-push` job (`.lefthook/pre-push/push-scan.sh`) blocks a push whose
outgoing commits match a term in a local term file outside the repo
(`~/.config/pudl/push-scan-terms`). `CLAUDE.md` makes a review of every
outgoing commit a hard rule before each push. See
`implog/2026_11_06_pre_push_scan.md`.

### Design: Pulumi pack (2026-11-06)

Accepted design for linking live GCP and Kubernetes resources to the Pulumi
stack, repo directory and commit that manage them. A new core source,
`#HTTPObserve`, sends GET requests from CUE collectors, with a token guard
and `reject_keys`. Only a read-only team token is accepted, and allow lists
keep state secrets out. See `docs/design/2026-11-06-pulumi-pack.md`,
`implog/2026_11_06_pulumi_pack_design.md`. Delivery is epic `pudl-7g8j`.

### pudl ui: usable on large inventories (2026-11-05)

Partial mode opens on an overview of organizations, folders, accounts and
projects. An owner's `⋯N` badge loads what it owns (`/api/graph?owner=`),
and large views open with owners collapsed. Search ranks exact matches
first, has keyboard navigation, and centres a pick at a readable zoom. Long
names are cut in the middle. Unresolved references are hidden by default,
and empty views explain themselves. The sidebar folds, the inspector hides
(`i`), and the toolbar's less-used options are in a menu. pudl-azvs; see
`implog/2026_11_05_ui_usability_large_inventories.md`.

### GCP pack: AlloyDB, Redis, Firestore and Cloud SQL backups (2026-11-05)

Batch (c) of `pudl-q4v.7`: AlloyDB clusters and instances, Redis instances
and Firestore databases on CAI with gcloud fallbacks (live parity verified
end to end); Cloud SQL backups and backup runs through gcloud helpers, the
newest `_gcpBackupHistory` (default 10) per instance. See
`implog/2026_11_05_gcp_batch_c_data_stores.md`. Batches (d)–(f) remain.

### populate.fail_when: warnings that hide a failure (2026-11-05)

A command source can declare `fail_when` (stderr regexes for runs that
exited 0); a match is a failed input and its records are dropped. The GCP
pack uses it for gcloud's aggregated lists, which warn and exit 0 when a
project refuses them, so such projects no longer read as empty and lose
their resources. See `implog/2026_11_05_populate_fail_when.md`. Closes
`pudl-zbj`.

### GCP pack: load balancing, Cloud Armor and DNS record sets (2026-11-05)

Batch (b) of `pudl-q4v.7`: forwarding rules, target proxies, URL maps,
backend services, health checks, NEGs, SSL certificates and policies and
Cloud Armor policies on CAI with gcloud fallbacks (live parity verified end
to end); DNS record sets through gcloud only (CAI has none of a project's
managed zones). LB header values redacted. See
`implog/2026_11_05_gcp_batch_b_load_balancing.md`. Follow-ups
`pudl-q4v.22` (edges) and `pudl-zbj` (P1: aggregated gcloud lists hide
permission errors).

### GCP pack: hierarchy, policies and enabled services (2026-11-05)

Batch (a) of `pudl-q4v.7`: organizations, folders, organization policies,
hierarchical firewall policies, Binary Authorization policies and enabled
services, each on CAI with a gcloud fallback. Types above projects search
per organization and carry no project; Binary Authorization searches per
project. Live: CAI counts match the census; gcloud parity verified for
organizations, folders and Binary Authorization. See
`implog/2026_11_05_gcp_batch_a_hierarchy.md`. Batches (b)–(f) remain
(`pudl-q4v.7` open); follow-ups `pudl-q4v.21`, `pudl-2ma`.

### Pub/Sub subscriptions on Cloud Asset Inventory (2026-11-05)

Live parity: CAI and gcloud agree except gcloud-only `state` and
`topicMessageRetentionDuration`, which the shape drops;
`gcp-pubsub-subscriptions` now searches CAI first. See
`implog/2026_11_05_pubsub_subscriptions_cai.md`. Closes `pudl-q4v.10`.

### Check reports grouped by project and owner (2026-11-05)

Findings record the cataloged resource one of their values identifies
(`resource_id`, `account`, `type`, `name`) and take its owner. The human
report counts each check's findings by project and owner and lists resources
several checks found once, grouped by project. See
`implog/2026_11_05_check_report_grouping.md`. Closes `pudl-f8l`.

### pudl ui: "only" next to each filter checkbox (2026-11-05)

Scope and resource-type checkboxes each have an "only" button that isolates
that item; clicked again ("all"), it shows everything. See
`implog/2026_11_05_ui_only_filters.md`.

### GCP pack: GKE cluster keys and Kubernetes deployments (2026-11-05)

GKE clusters declare `k8s.cluster` keys (public and DNS endpoints; private
endpoints repeat across VPCs). New CAI-only collector `gcp-k8s-deployments`
(`gcp.#K8sDeployment`, keyed `k8s.object` by `metadata.uid`, system
namespaces skipped, env values redacted) with `in_cluster` edges to the
cluster. Evidence views now accept `same_resource_key`. See
`implog/2026_11_05_gcp_k8s_same_resource.md`. Closes `pudl-h7s.4` and epic
`pudl-h7s`.

### pudl ui shows a node's records (2026-11-05)

The inspector lists each cataloged record of a resource that several schemas
describe (schema, origin, `pudl show` command). See
`implog/2026_11_05_ui_representations.md`. Closes `pudl-h7s.3`.

### Shared identity in graph export, show and doctor (2026-11-05)

Linked records are one node in `pudl graph export` / pudl ui (with
`representations`), and references to any member resolve to it. `pudl show`
lists the other records under "Same resource as" (`same_resource` in
`--json`). Doctor's "Shared Identity" check reports undeclared kinds and
conflicts. Docs: schema authoring, datalog, pudl-core skill. See
`implog/2026_11_05_shared_identity_consumers.md`. Closes `pudl-h7s.2`.

### Shared identity core (2026-11-05)

Schemas declare cross-schema keys in `_pudl.same_resource`; projection writes
`same_resource_key` facts; the built-in rule `same_resource_by_key` derives
`same_resource(a, b, kind)`; `internal/sameresource` groups links and
refuses components with two members of one identity namespace. Built-in
kinds `k8s.cluster`, `k8s.object`. See
`implog/2026_11_05_shared_identity_core.md`. Closes `pudl-h7s.1`.

### Design: shared identity across schemas (2026-11-05)

Accepted design for linking different schemas' records of one resource
without merging them: identity kinds, `_pudl.same_resource` keys, the
`same_resource` relation, one graph node per group. Kubernetes clusters
link by API server host, objects through the linked clusters. See
`docs/design/2026-11-05-shared-identity-across-schemas.md`,
`implog/2026_11_05_shared_identity_design.md`. Closes `pudl-q4v.9`; delivery
is epic `pudl-h7s` and `pudl-3q5` (Kubernetes pack).

### Ratchet: no fmt.Println outside cmd/ (2026-11-05)

AST ratchet `no-fmt-println-outside-cmd` (tests excluded). Budget 1: the
remaining call is `internal/ui/ui.go:14`. See
`implog/2026_11_05_ratchet_no_fmt_println.md`.

### Pre-commit hooks: gitleaks and ratchets (2026-11-05)

`lefthook.yml` runs two pre-commit jobs: `gitleaks git --pre-commit --staged`
(with `.gitleaks.toml` allowlisting known fixture false positives) and
`ratchets check` against the budgets in `ratchet-counts.toml`. Policy: each
antipattern we want to avoid or eliminate gets a ratchet rule. See
`implog/2026_11_05_precommit_gitleaks_ratchets.md`.

### pudl list --count-by; pudl show prints the record (2026-11-04)

`pudl list --count-by schema|origin|format` counts matching entries per
value (pudl's own record types listed last), with every list filter.
`pudl show ID` prints the stored record after its details (`--meta-only` for
the old view; `--json` now includes `raw`). See
`implog/2026_11_04_list_count_by.md`,
`implog/2026_11_04_show_record_default.md`. Closes `pudl-kdl`, `pudl-kii`.

### Every command uses the resolved workspace; identity moves version (2026-11-04)

`list`, `show`, `delete`, `import`, shell completions, `snapshot prune`,
`run`/`check` populate and `init --global` repair now read and write the
workspace pudl resolved (`config.DataDir`, `cmd/workspace_catalog.go`), not
`config.yaml`'s absolute paths. An unchanged entry that gains an identity
becomes its resource's next version. See
`implog/2026_11_04_catalog_commands_resolved_workspace.md`,
`implog/2026_11_04_observe_identity_version.md`. Closes `pudl-orb`,
`pudl-xr6`.

### Service account key checks; datalog "now" comparisons (2026-11-04)

Rule bodies can compare a date with the evaluation time (`"<now-90d"`,
`--as-of` aware). New GCP family `gcp-iam-hygiene-checks`: user-managed keys
older than 90 days (fail) and keys that never expire (warn). See
`implog/2026_11_04_sa_key_age_checks.md`. Closes `pudl-q4v.20`.

### Content packs leave examples/ (2026-11-04)

The AWS and GCP packs moved to `packs/` and install with `pudl pack install
<aws|gcp>` (`pudl pack list` shows their state); installs are recorded in
`.packs/`. `pudl example` keeps the two tutorials. Hard break: `pudl example
install gcp` no longer exists and old `.examples/` pack records are not read
(reinstall with `--overwrite`). Also: `pudl init --global` repairs an
existing workspace, installs reproject facts for existing records, and
doctor accepts `.examples` and `.packs`. See
`implog/2026_11_04_packs_leave_examples.md`,
`implog/2026_11_04_global_builtin_refresh.md`,
`implog/2026_11_04_install_reprojects_facts.md`,
`implog/2026_11_04_doctor_install_records.md`. Closes `pudl-8eh`,
`pudl-qaw`, `pudl-bpy`.

### Observed resources get new versions; finding owners; SIGTERM test (2026-11-04)

Observation ingest stores a changed resource as latest version + 1 (it
stored every entry as version 1); `pudl doctor --fix --only versions`
renumbers catalogs that already hold duplicates. Every check finding now
records its resource and owner, past the witness limit and when waived. The
SIGTERM cancellation test waits for the tool's readiness instead of racing
it. See `implog/2026_11_04_observe_versions.md`,
`implog/2026_11_04_finding_owners.md`,
`implog/2026_11_04_sigterm_test_race.md`. Closes `pudl-42w`, `pudl-upc`,
`pudl-o2u`.

### GCP graph: eight more edges on fact rewrites (2026-11-04)

Fact args take `rewrite: [{match, replace}]` (first matching RE2 rule
reshapes the value; no match, no fact). The GCP pack adds key → key ring,
GKE node pool → service account, route → next hop, push subscription →
Cloud Run, bucket/Cloud SQL → CMEK key, IAM policy → resource, SA key →
account and Cloud Run → image. See
`implog/2026_11_04_gcp_graph_edges_rewrite.md`. Closes `pudl-q4v.11` to
`.17` and `.19`.

### doctor checks the resolved workspace (2026-11-04)

`pudl doctor` reads the catalog and schemas of the workspace it runs in, not
the absolute paths in `config.yaml`. See
`implog/2026_11_04_doctor_resolved_workspace.md`. Closes `pudl-gvh`.

### Repository runs pudl globally (2026-11-04)

The repository's own `.pudl/` workspace is removed from Git and ignored;
pudl run inside the repository uses `~/.pudl`. See
`implog/2026_11_04_remove_repo_workspace.md`.

### GCP pack: container images with capped tag history (2026-11-04)

New `gcp-container-images`: one `gcp.#ContainerImage` per Docker image in
each project's Artifact Registry repositories (gcr.io repositories
included), with its newest `_gcpImageHistory` (default 10) tagged versions,
newest push first. gcloud only, through `populators/gcp/container-images.sh`;
30-minute run timeout. See `implog/2026_11_04_gcp_container_images.md`.
Closes `pudl-q4v.6`.

### GCP pack: IAM policies on every resource, custom roles, keys (2026-11-03)

`gcp-iam-policies` searches each project's IAM policies through Cloud Asset
Inventory, so buckets', service accounts', secrets' and topics' policies are
collected as well as the project's (`gcp.#IAMPolicy` replaces
`gcp.#ProjectIAMPolicy`). New `gcp-iam-roles` (project custom roles) and
`gcp-service-account-keys` (user-managed key metadata). New
`populate.fallback.partial`: a fallback that sees only part of the scope
leaves the observation incomplete. See
`implog/2026_11_03_gcp_iam_policies_roles_keys.md`. Closes `pudl-q4v.5`.

### GCP pack: eight more graph relationships (2026-11-03)

Network peerings, firewall rules targeting service accounts, what an
address is attached to, who may reach public Cloud SQL and GKE endpoints,
the account a Cloud Run service runs as, Pub/Sub topic encryption and
dead-letter topics. Built-in edge types only; the vocabulary reports no
problems. See `implog/2026_11_03_gcp_graph_relationships.md`.

### Seven more GCP types through Cloud Asset Inventory (2026-11-03)

GKE clusters, Cloud Run services, Pub/Sub topics, service accounts, DNS
zones and KMS key rings and keys search CAI first: 13 of the pack's 18
types. A live end-to-end run stores 0 new records when switching from CAI
to gcloud. SQL, buckets, project IAM policies and Pub/Sub subscriptions stay
on gcloud. See `implog/2026_11_03_gcp_cai_more_types.md`. Part 2 of
`pudl-q4v.4`.

### GCP network types through Cloud Asset Inventory (2026-11-03)

`gcp-networks`, `-subnets`, `-firewalls`, `-routes`, `-routers` and
`-addresses` search Cloud Asset Inventory once per organization (discovered
at run time) and fall back to per-project gcloud. Both sources are normalized
to one shape and store identical records, checked on live data first.
Compute instances stay on gcloud: CAI's instance metadata is a filtered
view. Settings `_gcpAssetScope` and `_gcpBillingProject`. See
`implog/2026_11_03_gcp_cai_network_types.md`. Part 1 of `pudl-q4v.4`.

### Populate fallback (2026-11-03)

`populate.fallback: {when, observe}` names a second way to observe the same
resources. It replaces the populate's runs when a run or `each` fails with
stderr matching `when`, or `each` lists nothing; the two sources are never
mixed, and the check report shows `populate.fallback` with the trigger. See
`implog/2026_11_03_populate_fallback.md`. Closes `pudl-q4v.3`; its GCP pack
settings moved to `pudl-q4v.4`.

### Per-run transforms in CUE (2026-11-03)

A `#CommandRun` can declare `transform: {in: _, out: ...}`: each printed
record is bound to `in`, `out` is stored (before `set` and routing), and
`out: null` drops the record. A failing transform is a failed input. Cost
measured at about 0.2 ms per 3 KB record with flat memory. See
`implog/2026_11_03_command_run_transforms.md`. Closes `pudl-q4v.2`.

### Redaction allowlists in `sensitive_fields` (2026-11-03)

A `sensitive_fields` entry can be a struct
(`{each, value, keep_when: {field, in}}`) that redacts a value in every
array element except the listed ones; it compiles to the new field-path
filter `[*!field=["a"]]`. `gcp.#ComputeInstance` now keeps the values of
`_gcpSafeMetadataKeys` (OS Login, serial port and similar settings) and
still redacts every other metadata value. See
`implog/2026_11_03_sensitive_allowlist.md`. Closes `pudl-q4v.1`.

### Built-in schemas refresh on every command, not only import (2026-11-03)

A workspace's built-ins were rewritten only by import, so `pudl graph vocab`,
doctor, ui, query and check read an older pudl's copies; the vocab blamed the
GCP pack's rules for built-in edge types missing from them. The CLI pre-run
now refreshes stale built-ins (`importer.RefreshBootstrapSchemas`). See
`implog/2026_11_03_builtin_refresh_on_every_command.md`.

### Graph vocabulary in CUE: no type knowledge in the UI (2026-11-02)

pudl ui now learns every resource type's code, label, class and view roles
from the schema's `_pudl: graph` block. It learns every edge type, category,
provider and account type from datalog facts: rules with no body, a new
engine feature. The graph export carries this as `vocabulary`, and the
views name no types. New tooling: `pudl graph vocab`, the doctor check
**Graph Vocabulary**, and a `graph` block scaffolded by `pudl schema new`.
Authoring guide: `docs/schema-authoring.md#make-a-type-appear-in-pudl-ui`.
See `implog/2026_11_02_graph_vocabulary_in_cue.md`. Closes pudl-mrw.

### GCP pack: instance metadata redacted; external-IP facts (2026-11-02)

`gcp.#ComputeInstance` now redacts `metadata.items[*].value` (startup
scripts, user-data, and GKE `kube-env` with its bootstrap credentials), and
it skips the Shielded VM Secure Boot certificates in the secret scan. It also
projects `gcp_instance_external_ip`. The implog describes how to move a
workspace from a hand-written `gcp.#Instance` to the pack. See
`implog/2026_11_02_gcp_instance_redaction.md`.
Follow-ups: `pudl-gvh`, `pudl-bpy`, `pudl-qaw`.

### Incremental layout: collapse, expand and refresh keep the picture (2026-11-02)

The default layout engine now lays out each group separately, splitting
cross-group edges through generated boundary ports, so ELK's interactive
layering and crossing minimisation can keep the previous order. Layouts are
cached by graph signature, so returning to a state reproduces it exactly.
Collapsing the largest group keeps far more sibling order (security 0.89 vs
0.39), and a refresh too (network 0.87 vs 0.54). See
`docs/frontend.md#layout-stability`. Closes pudl-nb3.

### Identity edges: GCP service accounts and project IAM; AWS instance profiles and egress (2026-11-02)

GCP: `gcp.#ServiceAccount` (so `runs_as` resolves) and
`gcp.#ProjectIAMPolicy` (member → project policy `iam_binding` edges with
role and conditional properties; `allUsers` and `allAuthenticatedUsers` become
external principals). AWS: `aws.#IAMInstanceProfile` (instance → profile →
role) and security-group egress (`allows_egress_to`). `_pudl.graph` values
gain `prepend`. See `implog/2026_11_02_identity_edges.md`.

### Sparse graphs explain themselves; GCE instances; pack upgrades (2026-11-02)

The export reports catalog coverage: how many entries are shown, and which
schemas are hidden and why (no identity, or pudl's own records). The UI shows
it next to a notice when no relationship rules are loaded. The GCP pack gains
`gcp.#ComputeInstance` (collector, fixture, subnet placement, service
account, and firewall `applies_to` by target tag or whole network). `pudl
example install` now upgrades a pack: an install manifest tells unedited
files from edits, and `--overwrite` replaces conflicts, keeping `.bak`
copies. See `implog/2026_11_02_coverage_gce_upgrades.md`.

### pudl ui pushes catalog changes (2026-11-02)

`/api/events` (Server-Sent Events) pushes the change stamp. The server checks
it every second, and the browser reloads about 0.3 s after a `pudl check`
finishes, with no client polling. Polling remains as a fallback.

### Security edges from real data: SG ingress, firewall sources, role trust (2026-11-02)

The AWS pack projects security-group ingress (from groups and IPv4/IPv6
ranges) and IAM role trust. The GCP pack projects firewall source ranges and
allowed ports. All become graph edges with protocol and port details. A new
projection option, `one_or_many`, reads AWS policy JSON's "single item or
list" shapes. Address ranges and `*` become external nodes rather than
"not in inventory". Unconnected leaves are grid-packed, so the security view
is compact.

### pudl ui loads large inventories as neighbourhoods on demand (2026-11-02)

Above 500 resources the explorer starts empty. Server-side search and
"⋯N not loaded" badges load neighbourhoods, plus their containment chain,
which merge into the view. Relationships to unloaded resources are counted,
never drawn as "not in inventory". See `docs/frontend.md#live-pudl-ui`.

### Graph time travel: pudl ui Time picker and graph export --as-of (2026-11-02)

The graph can be viewed as pudl had recorded it at any past time: each
resource's latest entry by then, snapshots by then, and facts as believed
then about then. `pudl ui` offers recent snapshots and custom times, keeping
the layout and view state. See `docs/frontend.md#live-pudl-ui`.

### pudl ui refreshes itself when the catalog changes (2026-11-02)

A cheap catalog change stamp (`CatalogDB.ChangeStamp` plus rule and schema
file fingerprints) backs `/api/version` and a per-stamp graph cache. The UI
polls it and reloads in place, so a `pudl check` in another terminal shows up
within seconds. Schema edits reset the server's CUE caches, so no restart is
needed. See `docs/frontend.md#live-pudl-ui`.

### pudl ui: graph explorer embedded in the binary, on the live catalog (2026-11-02)

`pudl ui` serves the explorer from the binary (a committed Vite bundle,
embedded with `go:embed`, so no Node is needed to build pudl) and reads the
catalog on every load. It is read-only, loopback-only by default, and
guarded against DNS rebinding. Reload keeps view state. See the
[delivery log](../implog/2026_11_02_pudl_ui.md).

### pudl graph export feeds the web explorer real data (2026-11-02)

`pudl graph export` writes the catalog's current resources and their
relationships in the explorer's JSON format. Relationships are Datalog rules
for `graph_edge`, which the AWS and GCP packs now ship. A new `_pudl.graph`
schema block names display fields and the references that resolve edges.
Unresolved references stay visible as "not in inventory". See the
[delivery log](../implog/2026_11_02_graph_export.md).

### Frontend graph explorer (2026-11-02)

`web/` is a TypeScript/React/Vite app that shows one canonical resource graph
through four projections: network topology, application architecture,
resource inventory and security relationships. It uses ELK layered layout
with nested groups, ports, orthogonal cross-hierarchy routing and
collapse/expand with boundary-port edge aggregation, plus an inspector that
explains how each relationship is shown. Filters are render-only, so the
layout stays stable. It runs on a bannered demo dataset or a JSON file; there
is no live backend yet. See [frontend.md](frontend.md) and the
[delivery log](../implog/2026_11_02_frontend_graph_explorer.md).

### Packs discover projects, accounts and regions at run time; global example install (2026-11-02)

No pack or tutorial names a project, account or region. GCP collectors list
projects with `gcloud projects list` when they run; AWS collectors list CLI
profiles, read each profile's account and enabled regions, and add
`AccountId`/`Region` themselves. Optional filters (`_gcpProjectFilter`,
`_awsProfileFilter`, `_awsRegionFilter`) narrow them. `pudl example install
--global` installs packs into `~/.pudl`. See the
[delivery log](../implog/2026_11_02_packs_runtime_discovery.md).

### Import fall-through made visible (2026-11-02)

The generic `pudl/infra.#Organization` and `#Service` are removed. Changed
built-ins now reach existing workspaces automatically (a digest stamp), and
doctor re-infers entries whose schema was removed. `pudl import --dry-run
--explain` prints each record's candidate trace, and the guide, skill and
prime tell users and agents to run it on every new source. See the
[delivery log](../implog/2026_11_02_import_fallthrough.md).

### Bootstrap cleanup: brick retired, observe schemas moved (2026-11-02)

`pudl/brick` (mu build targets) is removed, and unmodified copies of retired
built-in files are deleted from existing workspaces. Observation ingest's
`#ObserveResult` and `#ObserveSnapshot` moved from `pudl/mu` to `pudl/core`;
the old names still resolve. An audit of the other built-in packages found
nine with no users; they are listed in the
[delivery log](../implog/2026_11_02_bootstrap_cleanup.md).

### GCP records must carry a valid project ID (2026-11-02)

GCP pack types require `project` to be a project ID, not the project number
or display name, and claim their records by marking identifying body fields
with `@pudl(match)`. A record that claims a type but fails it is rejected
rather than stored under a generic schema, by import and by observe.
`tracked_fields` is removed. CLI errors now print their cause. See the
[delivery log](../implog/2026_11_02_gcp_project_required.md).

### Bugs from the docs rewrite fixed (2026-11-02)

Five bugs found while running the rewritten docs' examples are fixed. A JSON
array import no longer makes `pudl doctor` fail (`pudl-f7z`). Two collectors
reporting the same record share one entry (`pudl-dx4`). `facts search` accepts
punctuated terms such as `prod-nat` (`pudl-jfs`). GCP pack records imported
by hand with `--set project=` classify as their pack type (`pudl-8wr`).
`schema add` and `schema new` drop legacy metadata (`pudl-ltq`). See the
[delivery log](../implog/2026_11_02_bugfix_round.md).

### Guide and reference documentation rewritten (2026-11-02)

The schema-authoring, observation, evidence, projection, facts, Datalog,
dependencies, library API and GCP walkthrough docs and the CLI notes now
describe only current commands. A new [governance guide](governance.md)
gathers checks, findings, policies in checks, waivers, finding changes,
owners, failed inputs and CI exit codes. Schema authoring documents every
`_pudl` key. `cross-model-dependencies.md` shrank to dependencies and impact
queries. New CLI notes cover `policy`, `snapshot` and `model deps`. These files
went from 3,599 to 2,976 lines. See the
[delivery log](../implog/2026_11_02_guide_reference_docs.md).

### In-CLI guidance rewritten (2026-11-02)

`pudl guide` topics are now overview, observe, schemas, policies, checks,
query, doctor, packs and agents, one embedded text file each. `pudl prime` is
a short agent briefing whose loop matches the README tour, and the
`pudl-core` skill matches both. Every command, flag and offline example was
checked against `pudl help --json` and run in a temporary workspace. See the
[delivery log](../implog/2026_11_02_cli_guidance_rewrite.md), which also
lists four product issues the examples exposed.

### Front-door documentation rewritten (2026-11-02)

The README, getting-started, concepts, workspace, vision and docs index now
describe pudl as a tool that discovers, catalogs and governs infrastructure and
never changes it. The README has an offline five-minute tour on the GCP pack
fixtures. The tutorial adds a second part on policies, checks, owners and
waivers, and keeps the Git inventory walkthrough the smoke test runs.
`FEATURES.md` is folded into the README, and `docs/collections.md` into
concepts. The docs index separates current docs from internals and history.
See the [delivery log](../implog/2026_11_02_front_door_docs.md).

### Go 1.26.10 for GO-2026-6809 (2026-11-02)

Raised the Go toolchain pins from 1.26.9 to 1.26.10 for a `crypto/x509`
standard-library advisory found by the pre-merge vulnerability scan
(`pudl-pps`). `make vulncheck` reports no affecting vulnerabilities. See
[delivery log](../implog/2026_11_02_go_1_26_10.md).

### AWS content pack, relationship rules and impact queries (2026-11-02)

`pudl example install aws` installs a pack written in CUE (`pudl-xf5.2`):
draft schemas for VPCs, subnets, security groups, EC2 instances, EBS volumes,
S3 buckets, RDS instances, KMS keys and IAM users and roles, with identity,
ownership by account, redacted user data and fact projection; the VPC, subnet
and security group types specialize the built-in `pudl/aws` types. Live
(`aws-<type>`, aws CLI fanned out over accounts and regions) and fixture
(`aws-fixture-<type>`) collectors; eight best-practice policies (open
security groups, IMDSv2, EBS and RDS encryption, RDS public access and
backups, S3 public access block and versioning, KMS rotation, console users
without MFA, roles anyone can assume); and three checks-only families
(network exposure, data protection, identity posture). The AWS part of
`pudl-xf5.7` ships relationship rules (EC2 → subnet → VPC, EC2 → security
group, RDS → subnet group/VPC), checks that use them (internet-exposed
instance, instance in the default VPC, database on an unusable key) and impact
queries: `aws_depends_on_vpc` and the recursive `aws_depends_on` for AWS, and
`gcp_depends_on_network` for GCP. See the [pack README](../packs/aws/README.md)
and the [delivery log](../implog/2026_11_02_aws_content_pack.md).

### Ownership attribution (2026-11-02)

Schemas declare `_pudl.owner` (label or tag paths, a mapping table such as
project to team, a fallback), inherited along `base_schema` (`pudl-xf5.6`).
Ownership is projected as `resource_owner` and `resource_unowned`; check
findings and `pudl policy show` name each resource's owner, human check output
groups findings by owner, and `--owner TEAM` shows one owner's. The GCP pack
declares it on every type. See the
[delivery log](../implog/2026_11_02_ownership_attribution.md).

### Multi-project fan-out: failed inputs and enumeration (2026-11-02)

A failing `#CommandRun` is a failed input (`pudl-xf5.3`). The other runs'
records are ingested, and the snapshot is incomplete, so no scope is closed.
The report lists each failure under `populate.failed_inputs` (argv, exit
status, stderr tail). Checks over the observation are unknown, not passing,
and the model fails. If every run fails, nothing is ingested;
`populate.fail_fast: true` restores all-or-nothing. `populate.each` runs a
command whose JSON list supplies the inputs, and repeats every run per item
with `{{item}}` substituted. The report records the items as
`populate.inputs`. See the
[delivery log](../implog/2026_11_02_fanout_failed_inputs.md).

### GCP content pack (2026-11-02)

`pudl example install gcp` installs a pack written in CUE (`pudl-xf5.1`):
draft schemas for 15 GCP resource types with identity, sensitive fields and
fact projection; live (`gcp-<type>`, gcloud with project fan-out) and fixture
(`gcp-fixture-<type>`) collectors; best-practice policies for firewalls,
addresses, buckets, Cloud SQL, KMS keys and GKE; cross-resource rules; and
three checks-only families (network hygiene, data protection, GKE posture)
that fail on high-severity noncompliance. See the
[pack README](../packs/gcp/README.md) and the
[delivery log](../implog/2026_11_02_gcp_content_pack.md), which also records
five policy and doctor engine findings. Findings 1, 2 and 4 are fixed
(`pudl-opz`, `pudl-pob`) and the pack's workarounds for them removed; see
`implog/2026_11_02_policy_engine_pack_fixes.md`.

### Check and report orchestration moved out of `cmd/` (2026-11-01)

`cmd/` now parses flags, renders and maps exit codes (`pudl-4fx.4`). Check
execution lives in `internal/operation` (`Check` over an injected `Workspace`
and `Output`), the recorded report and its reading and rendering in
`internal/checkreport`, inventory drift and snapshot comparison in
`internal/inventory`, `#CommandObserve` execution in `internal/populate`, the
`model_depends_on` graph in `internal/modeldeps`, doctor's catalog checks in
`internal/doctor` and the repair pass in `internal/repair`. Their tests run
without the CLI. No behavior change: help, `--json` output and the golden
files are unchanged. `cmd/` production code went from 13,026 to 9,732 lines.
See the [delivery log](../implog/2026_11_01_orchestration_out_of_cmd.md).

### `pudl check MODEL...`: one command and one report (2026-11-01)

`pudl check MODEL...` replaces `pudl run` and `pudl run set` (`pudl-4fx.1`).
It observes and evaluates exactly the named models, producers first by
`depends_on` within the named set, and records one report (`report_version` 3)
for one model or many, embedding each model's full report under
`members[].report`. `pudl report [ID]` replaces `pudl run report` and still
reads stored run and run-set reports. `--detailed-exitcode`, `--from-catalog`,
`--check-upstream` and `--populate` carry over. Value bindings (`inputs`,
`bindings`, `@pudl(binding=...)`, `internal/wiring`) and `--max-observation-age`
were removed; nothing shipped used them. `pudl status` stays. See
[retired commands](retired-commands.md#run-and-run-set) and the
[delivery log](../implog/2026_11_01_pudl_check.md).

### Convergence and mu integration removed (2026-11-01)

PUDL discovers, catalogs and governs infrastructure; it no longer changes it
(`pudl-z87`, steps `.1`–`.5`). Removed: `run --converge` and its flags,
approvals (`run resume`/`reject`), mutating run sets, apply budgets, mutation
intents and receipts, sealed values, `#PluginObserve`, `#EweTarget`,
`plugins:`, differential drift, drift observations, `pudl mu
ingest-manifest`/`ingest-observe`, typed-envelope import, the mu schema cache,
the doctor mu check and schema-refs repair, `--mu-root`/`--mu-timeout`, `model
populator`, and `make test-kick-tires`. `#CommandObserve` is the only populate
arm and `pudl model new` scaffolds it by default; the observation ingest moved
to `internal/observe`. Models using retired fields fail to load with an error
naming the field. Old catalogs open unchanged: approval tables stay, `converging`
reads as `unknown`, legacy report fields render as JSON, and the `pudl/mu`
schemas are kept as legacy. The Git walkthrough observes with `pudl run` (now
`pudl check`). See
[retired commands](retired-commands.md#convergence-and-mu-integration) and the
[delivery log](../implog/2026_11_01_remove_convergence_and_mu.md).

### Fact-store writes demoted from everyday help (2026-11-01)

`pudl facts add/retract/invalidate` are now advanced commands (`pudl-4fx.3`).
They are hidden from `--help` and completion but still run. `help --json` flags
them as `"advanced": true`, and `docs/cli-reference.md` documents them under
"Advanced commands". The `facts list/show/search/stats` inspection commands stay
visible. `pudl prime` remains the agent entrypoint. `pkg/factstore` is unchanged.
See [delivery log](../implog/2026_11_01_demote_fact_writes.md).

### Repair commands folded into `pudl doctor --fix` (2026-11-01)

`pudl doctor` diagnoses schema-name normalization, inference drift, missing or
leaf-namespaced identities, and stale
projected facts, and names the repair for each. `pudl doctor --fix [--only
NAME]` applies them, `--fix --dry-run` previews them, and the JSON report is
versioned. `schema migrate`, `schema reinfer`, `migrate identity`,
`reclassify` and `facts reproject` are retired (`pudl-4fx.2`).
See [delivery log](../implog/2026_11_01_doctor_fix_repairs.md).

### Go and dependency vulnerabilities remediated (2026-10-10)

Updated Go to 1.26.9, x/net to v0.60.0, and x/text to v0.42.0, with the
required x/sys and x/sync updates. Local/CI pins, active documentation, and the
generated GitLab pipeline example use the patched toolchain. Govulncheck now
reports no vulnerabilities. Public API and CLI behavior are unchanged.
See [remediation log](../implog/2026_10_10_vulnerability_remediation.md).

### Scope reduction and evidence workflow qualified (2026-10-10)

All eight steps are implemented, with `list --fancy` retained. The full race
suite, lint, docs/skills synchronization, build, Git walkthrough, and real-Mu
matrix passed. Go/dependency advisories were subsequently remediated in `pudl-ew9`;
live GCP and human usability qualification remain separate.
See [completion audit](../implog/2026_10_10_scope_reduction_completion.md) and
[delivered plan](design/2026-10-10-scope-reduction-and-improvement-order.md).

### Native tool wrappers retired and fancy retained (2026-10-10)

Completed scope-reduction step 8: removed Git/editor/CUE command wrappers and
documented native equivalents. The interactive list and its dependencies remain.
See [delivery log](../implog/2026_10_10_native_tool_wrappers.md).

### Daily evidence investigation workflow (2026-10-10)

Completed scope-reduction step 7: bundled GCP fixture/live models, payload
inspection, saved checks, snapshot comparison, resource history and doctor repair
suggestions. See [walkthrough](gcp-network-hygiene.md) and
[delivery log](../implog/2026_10_10_investigation_workflow.md).

### Coherent reports and check service (2026-10-10)

Completed scope-reduction step 6: standalone and set summaries, structured early
errors, progress events, and a CLI-independent check-evaluation service.
See [delivery log](../implog/2026_10_10_report_contracts.md).

### Reproducible project definitions (2026-10-10)

Completed scope-reduction step 5: explicit vendored packages replace ambient
global fallback, with effective-path inspection and migration inventory.
See [delivery log](../implog/2026_10_10_workspace_dependencies.md).

### Strict explicit schemas (2026-10-10)

Completed scope-reduction step 4: explicit schemas validate every record before
publication, with matching preview/dedup behavior and explicit permissive mode.
See [delivery log](../implog/2026_10_10_strict_schemas.md).

### Explicit observation scope and completeness (2026-10-10)

Completed scope-reduction step 3: shared nested identity matching, recorded
population completeness, selected-snapshot checks, and freshness diagnostics.
See [guide](observation-scope.md) and
[delivery log](../implog/2026_10_10_observation_scope.md).

### Evidence verdicts and empty observations (2026-10-10)

Completed scope-reduction step 2: structured unknown/error checks, dependency-
scoped evidence diagnostics, and valid zero-record command snapshots.
See [delivery log](../implog/2026_10_10_evidence_verdicts.md).

### Scope reduction step 1 (2026-10-10)

Removed shell-profile management and guessed dependency derivation. Migration 24
preserves dependency history and other sources. `list --fancy` stays supported.
See [delivery log](../implog/2026_10_10_scope_reduction_step1.md).

### Scope reduction and improvement sequence documented (2026-10-10)

Recorded the project assessment as a proposal covering six removal candidates,
retained capabilities, reproduced CLI findings, and eight ordered improvement
steps with migration guidance and acceptance criteria. Documentation is complete;
the proposed removals and behavioral changes remain unimplemented.

See [proposal](design/2026-10-10-scope-reduction-and-improvement-order.md) and
[documentation log](../implog/2026_10_10_scope_reduction_proposal.md).

### Cataloging workflow simplified from the GCP findings (2026-10-08)

Implemented the verified proposals from `docs/gcp-cataloging-workflow-findings.md`
after two adversarial reviews: imported fields now reach Datalog and checks
through schema-declared fact projection (`_pudl.facts`, kept current per most
recent observation, synced after every catalog-changing command, with silent-miss
warnings and a rule lint); `_pudl.sensitive_fields` redaction that fails closed;
`pudl import` positional paths, `--set`, `--dry-run` and `--schema` reassignment
of already-cataloged records; quoted identity paths with unresolved-identity
reporting; anchored `--schema` filters; a `#CommandObserve` populate arm that
runs plain JSON-printing commands without mu; checks-only models; and model
scaffolds that run unedited.

See [implementation log](../implog/2026_10_08_gcp_cataloging_ux.md),
[design](design/2026-10-08-gcp-cataloging-ux.md) and [user guide](projection.md).

### Agent memory application removed (2026-09-30)

Completed `pudl-epk`: removed memory recall/reflection, harness hooks, scoped
recall, observation maturity and curation, decay scoring, reflection config,
and shipped observation/feedback schemas. Generic facts, historical assertions,
full-text search, transactions, Datalog, and model workflows remain supported.

Migration 18 removes the legacy scoring view without deleting facts. Bootstrap
repair retires only pristine shipped memory schemas. The CLI now has 25 explicit
root commands and 59 leaf paths. Current guidance is updated; older memory-related
entries below are historical records rather than supported features.

See [implementation log](../implog/2026_09_30_agent_memory_removal.md) and
[retirement guidance](retired-commands.md#agent-memory-application).

### Overlapping CLI commands consolidated (2026-09-30)

Completed `pudl-0ne`: schema metadata and model inspection now have one command
each, initialization selects local or global state explicitly, and doctor
combines health, validation, and inference checks. Exact sets use `run set` and
share report/resume/reject commands with standalone operations. Listing shows
the active catalog without an implicit origin filter. Schema/Git and module/CUE
helpers remain available; existing evidence and approval semantics are preserved.

The root command count is reduced from 33 to 28. Current guides and smoke
journeys use the new paths; the README provides a migration table. Broader scope
and workflow recommendations remain proposals.

See [implementation log](../implog/2026_09_30_command_consolidation.md) and
[design report](design/2026-09-30-ux-simplification-report.md).

### UX simplification assessment recorded (2026-09-30)

Completed the project history and UX review and saved a design report covering
product scope, command consolidation, aggregate results, machine output,
workspace behavior, and authoring. The report proposes phased delivery while
preserving evidence, execution scope, and exact-plan guarantees. Its
recommendations remain proposals; this entry records documentation only.

See [design report](design/2026-09-30-ux-simplification-report.md) and
[implementation log](../implog/2026_09_30_ux_simplification_report.md).

### Batcave operator feedback recorded (2026-09-10)

Documented the Mu/PUDL user experience from operating three BC-250 servers,
including effective workflows, integration friction and proposed improvements.
The recommendations remain proposals; this entry records documentation only.

See [operator feedback](mu-pudl-batcave-user-experience.md) and
[implementation log](../implog/2026_09_10_batcave_user_experience.md).

### Retrievable CLI schema references (2026-09-05)

Completed `pudl-sma`:

- `pudl model show` resolves desired resource-type tags through workspace schema
  metadata and prints full `package.#Definition` names. Ambiguous and missing
  mappings are explicit; desired counts are labeled as resources.
- Schema listing and authoring output uses full definition names, including
  nested packages, and distinguishes schema files from schema definitions.
- The getting-started tutorial inspects the Git repository data shape with
  `pudl schema show`. Its acceptance check follows the name printed by the model.

See [implementation log](../implog/2026_09_05_cli_schema_references.md).

### Go 1.26.2 toolchain (2026-09-05)

- The module requires Go 1.26.2. Project-local mise configuration and all Go CI
  jobs select that exact version.
- Installation and development documentation, plus the generated GitLab pipeline
  example, use Go 1.26.2.

See [implementation log](../implog/2026_09_05_go_1_26_2.md).

### Self-contained Git inventory walkthrough (2026-09-05)

Completed `pudl-sjk`:

- `pudl example install git-inventory` installs the embedded model, baseline and
  changed observations, and optional live observer into an initialized workspace.
  Identical files are preserved; conflicts fail before any writes.
- [Getting started](getting-started.md) starts from PUDL on `PATH` and a new Git
  repository. PUDL commands install the example, import saved observations, find
  `release` versus expected `main` through catalog replay, and inspect evidence.
  It requires no source checkout, scripts, mu, or Python.
- `make test-git-walkthrough` executes the guide with only PUDL and Git on `PATH`.
  CI checks installation, findings, historical report replay, typed evidence, and
  isolation. `make test-kick-tires` retains real-mu observation coverage.
- The workflow exposed and fixed desired-record decoding: quoted CUE labels
  retain their actual field names, and absent optional fields no longer become
  invented expectations.

See [`implog/2026_09_05_git_inventory_walkthrough.md`](../implog/2026_09_05_git_inventory_walkthrough.md)
and the [installed CLI follow-up](../implog/2026_09_05_installed_cli_getting_started.md).

### Numeric query values and equality (2026-09-05)

Completed `pudl-wby`, following the fact-identity repairs in `pudl-yrn`:

- Integral results stay `int64` through base queries, SQL projections,
  recursive temporary tables, and JSON output.
- Current and historical filters, rule constants, comparisons, and joins share
  a checked numeric domain. Equivalent decimal/exponent spellings normalize
  before SQLite conversion; unsupported values fail explicitly.
- CLI numeric constraints retain their digits; JSON-quoted operands select
  numeric-looking strings. CUE numeric terms retain `json.Number` until checked.
- Raw evidence and IDs remain intact, including values outside the query range.

See [numeric query compatibility](library-api.md#numeric-query-contract) and
[`implog/2026_09_05_numeric_query_contract.md`](../implog/2026_09_05_numeric_query_contract.md).

### Fact and query evidence correctness (2026-09-05)

Completed assessment item 1, tracked as `pudl-yrn`:

- Fact replay preserves stored lifecycle and provenance; current and historical
  query paths agree after retraction or invalidation, including transactional
  replay. Migration 17 repairs legacy current rows and search indexes atomically
  without changing historical facts or their IDs.
- Derived queries apply every constraint consistently.
- Fact identity uses exact decimal canonicalization. Adjacent large integers
  remain distinct, equivalent spellings deduplicate, and conflicting legacy IDs
  fail explicitly. Existing-ID compatibility and source recovery limits are
  documented in `docs/facts.md`.
- Nonlinear recursive rules combine new and accumulated tuples correctly,
  including cycles, historical queries, and inputs produced in different rounds.

Public-interface regressions cover all four defects. See
[`implog/2026_09_05_fact_query_correctness.md`](../implog/2026_09_05_fact_query_correctness.md).

### Repository-local run-set kick-the-tires (2026-08-05)

The in-repository `.pudl` fixture now exercises real mu observe, planning,
approval, provider, recovery, and concurrency boundaries while keeping every
fixture and runtime artifact local. Live execution confirmed plain
producer-to-consumer ordering, exact current-run snapshot binding, standalone
reuse, structured fail-fast reports, durable non-sealed approval/resume/reject,
stale-plan rejection, single-model sealed provider I/O, write-policy denial,
crash `needs-verification`, and concurrent catalog safety.

The sweep fixed four PUDL gaps: `model validate` now accepts structurally valid
bound templates, requested malformed models retain their actual validation
error instead of becoming “not found,” repo init/doctor own the supported
`populators/` directory, and single-run approval requests preserve `--mu-root`
across process resume. See
[`implog/2026_08_05_repository_kick_tires.md`](../implog/2026_08_05_repository_kick_tires.md).

The sealed exact-plan bridge is complete. Mu's version-2 JSON plan projects the
full execution identity, resolved plugin identities, and per-action sealed
ref/mode claims. PUDL keeps
converge-owned sealed declarations out of read-only observation, validates
strict routing during whole-set planning, persists a redacted exact-plan digest,
and automatically approval-gates sets that can write sealed outputs. The real
repository smoke drives producer output through provider storage into a
consumer after process-resume approval and proves that values, refs, and policy
paths do not enter process output or the catalog.

The operator matrix is now a checked-in smoke contract invoked by
`make test-kick-tires` and an every-push CI job. It builds and runs entirely
beneath `.pudl/data/`. Automating the formerly manual concurrency row exposed
and fixed two first-run races: catalog schema initialization is serialized
across processes, and PUDL serializes generated subprojects sharing one mu root
so mu cannot merge duplicate live targets or observe a removed workspace.

### Swamp parity utility/UX slices (2026-07-27)

Done — see [`docs/design/2026-07-27-swamp-parity-roadmap.md`](design/2026-07-27-swamp-parity-roadmap.md)
and [`implog/2026_07_27_swamp_parity_slices.md`](../implog/2026_07_27_swamp_parity_slices.md).
PUDL now has scaffold-first model/rule/populator commands, ad-hoc observe-only
plugin runs, machine-readable help/model descriptions, durable run reports,
request-level converge approvals with resume/reject, troubleshooting/memory
guides, and an advisory raw-infrastructure hook. Mu's Kubernetes plugin has an
explicit typed inventory observe mode. Observe ingestion now refuses dangling
schema refs and falls back safely to inference or the generic observe schema.
The convergence stocktake also closed the catalog-plugin reconcile path: desired
manifest sources are absolute within the mu project root, mu accepts those
contained absolute action inputs, and terminal convergence errors survive in
durable run reports. Typed projection/validation alignment is now closed for
the shipped path: schema loading preserves schema-root-relative package paths,
explicit plugin/bridge assignments validate against their assigned CUE schema,
and fixed-point inference is reserved for genuinely inferred imports. The
mixed 41-entry acceptance fixture now passes both `pudl validate --all` and
`pudl verify` with zero invalid entries or mismatches. Cross-model value wiring
now has an accepted design, including full v1 integration with mu's sealed-I/O
primitives and convention-over-configuration observation reuse. The retained
template seam, standalone plain-scalar resolver, exact `run-set` execution,
canonical non-sealed mutation approval, and fail-fast receipts are implemented.
Producer-first scheduling, current-run snapshot pinning, stale-plan rejection,
redacted sealed provenance, and linked durable reports cover the executable
orchestration slice. Strict sealed run-set planning, approval/resume, provider
I/O, action-routing rejection, and catalog redaction are verified through real
mu. Resolved values never enter process output or the catalog. Complete provider
destination refs appear only in the intentional human approval review; JSON
output and durable reports retain redacted fingerprints. Living docs and CLI
help describe that boundary; init/repair
derives its owned file set from every
embedded schema plus `#SystemModel`, and selected non-secret built-in resource
handles expose explicit plain-binding annotations. The populate/approval
contract is resolved: populate may consume sealed inputs for authenticated
observation, but sealed outputs are converge-only so no pre-approval observation
can perform a deferred write. Single-model and cross-model converge-phase sealed
production and consumption are executable through strict mu targets.
Bindings do not carry
freshness fields: orchestrated runs prefer current-run observations, standalone
runs use the latest successful scoped observation, and stricter age bounds
belong to run policy. See
[`docs/design/2026-07-28-cross-resource-value-wiring.md`](design/2026-07-28-cross-resource-value-wiring.md)
and [`implog/2026_07_29_cross_resource_wiring_mu_alignment.md`](../implog/2026_07_29_cross_resource_wiring_mu_alignment.md).

### Adversarial review closure (2026-07-14)

- `pudl run --converge --only` now validates exact resource selectors before
  side effects and includes declared resource dependencies.
- Inventory runs compare against the current observe snapshot; `--from-catalog`
  is the explicit replay override.
- Content hashing, collection import, observe snapshots, and typed envelopes use
  bounded or shared paths; collection membership is normalized and deletion is
  safe for shared items.
- Workspace schema resolution is local-first with global fallback. Repository
  catalogs and every mutable artifact are now rooted under `.pudl/`, while
  global mode remains isolated under `~/.pudl/`. The CI workflow runs build,
  test, vet, generated-skill, race, and optional smoke gates.
- Review tickets are tracked in Beads Rust under `.beads/`; all tickets from this
  review are closed.

The core pipeline is stable and tested. Execution-related features (models, methods, workflows, Glojure runtime, artifacts) were implemented in Phases 1-8, then extracted into **mu** as a separate tool. What remains in pudl is the knowledge layer. Residual execution CLI surface (`pudl data search/latest`, `drift check --method`, Glojure adapter) has been removed; some internal artifacts (database fields, CUE model schemas) remain for future cleanup.

### Data Lake
- Multi-format import (JSON, YAML, CSV, NDJSON) with automatic format detection
- Collection support for NDJSON plus typed envelope metadata
- SQLite catalog with query, filter, pagination, and provenance tracking
- Content-based identity (SHA256, proquint display) for deduplication
- Resource identity from schema identity fields with version tracking, namespaced
  by the inheritance-family root (stable under reinference and policy refinement;
  `pudl migrate identity --recompute` migrates existing entries)

### Schema System
- CUE-based schema inference using heuristics and CUE unification
- Schema generation from imported data (`pudl schema new`)
- Schema name normalization to canonical `<package>.#<Definition>` format
- Built-in schemas and rules, including core, AWS, Git, Kubernetes, Linux, mu,
  nous, convergence rules, and `pudl/systemmodel.#SystemModel`; init repair is
  derived from the embedded file set so newly shipped built-ins are included
- Git-backed schema repository with status/commit/log
- Pluggable type patterns (AWS, Kubernetes, GitLab)
- Component/schema boundary: `#`-definitions with no `_pudl` block are treated as
  reusable *components* (inert to inference, not phantom schemas); list-type
  collection schemas are exempt. See `implog/2026_06_15_component_schema_boundary.md`
  and `docs/issues/git-repository-decomposed-resources.md` (D1).
- Built-in git-repository schema family (`pudl/git`): base `#GitRepository`
  (identity `["name"]`, inline `#GitRemote`/`#GitBranch` components) plus
  `#GitHubRepository`/`#GitLabRepository` specializations. C1–C4 (fan-out/reconcile
  for separate child resources) deferred. See
  `implog/2026_06_15_git_repository_schema_family.md`.

### Validation and Verification
- CUE structural validation (`pudl validate`)
- Model validation (`pudl model validate`)
- Fixed-point verification (`pudl verify`) confirming schema assignment stability

### System Models
- `#SystemModel` loading and structural validation
- Desired-state drift detection, checks, reporting, and optional convergence
- Cross-model dependency facts and model/run commands

### Drift Detection
- JSON deep diff comparing desired vs observed state
- Inventory drift over the current observe snapshot, or explicit catalog replay
- Field-level diffing with added/removed/changed tracking and run reports

### Catalog Layer
- Bootstrap `catalog.cue` registering core types
- `pudl catalog` browsing registered schema types
- Extensible by user-defined entries

### Mu Bridge
- `pudl mu ingest-observe` records timestamped observe snapshots
- `pudl mu ingest-manifest` records per-action convergence results
- `pudl run --converge` renders desired state and delegates execution to mu
- Catalog-installed digest plugins synchronize package-owned `mu/...` schemas
  and validate PUDL mappings automatically; missing bundles report the exact
  `mu plugin install NAME[@VERSION]` repair command.

### ACUTE Feedback Loop
- `pudl mu ingest-observe` — ingest mu observe results as live state for drift detection
- `pudl mu ingest-manifest` — ingest mu build manifests, track per-action results
- `pudl status` — per-model/resource convergence status (unknown/drifted/converging/clean/failed); unknown also means an apply receipt needs verification
- Status column on catalog entries, updated through the full ACUTE cycle
- Architecture: [`docs/acute-loop-architecture.md`](acute-loop-architecture.md)

### Per-Repo Workspaces
- `pudl repo init` idempotently creates or repairs `.pudl/workspace.cue`, local
  config/data directories, a CUE module, every built-in schema, models, and
  definitions
- Workspace discovery walks up from cwd looking for `.pudl/workspace.cue`
- Repository commands use `.pudl/data/sqlite/catalog.db`; no mutable catalog,
  report, approval, snapshot, fact, raw-data, or metadata state leaks globally
- Catalog queries remain scoped by workspace origin (`--all-workspaces` bypasses
  the origin filter within the repository's catalog)
- Multi-path schema resolution with per-repo shadowing of global schemas
- Imports within a workspace auto-tagged with workspace name as origin

### Agent Integration
- `pudl prime` outputs a structured prompt teaching agents how to use pudl
- `pudl guide` provides topic-based reference guides for agents and humans
  (overview, import, schemas, facts, datalog, models, mu, agents,
  troubleshooting, memory)
- `pudl repo init` creates `.pudl/` with workspace.cue and installs Claude skills

### Documentation
- Reorganized docs: user-facing guides in `docs/`, active work in `docs/beads/`, research in `docs/research/`, completed plans in `docs/archive/`
- `docs/README.md` index covers all subdirectories

### Infrastructure
- `pudl doctor` with directory structure validation
- Database migrations (idempotent, run on every open)

---

## Public API Extraction (fact store + datalog)

Goal: let external Go applications interact with pudl data stores (global `~/.pudl`
and repo-scoped `.pudl/`) through `pkg/factstore` and `pkg/eval` **without importing
`pudl/internal/*`**. The `internal/` rule already blocks external import of internal
packages; the work is making the `pkg/` facade complete and non-leaky.

### Phase 1 — Extraction + dead-code nuke (done)

The live query path (partition → SQL → recursive fallback) is currently inline in
`cmd/query.go` and not reusable. `pkg/eval` only exposes the legacy in-memory
evaluator, which is dead code. Plan:

1. `internal/datalog/match.go` — move shared helpers (`matchConstraints`,
   `valuesEqual`, `toFloat64`) out of `eval.go` before deletion (`sql_eval.go` uses
   `matchConstraints`).
2. `internal/datalog/query.go` — `Evaluate(db, rules, relation, constraints, scope)`,
   the single orchestrator; `cmd/query.go` calls it (behavior unchanged).
3. Delete dead code: `eval.go`, `eval_test.go`, `edb.go`, `index.go`; trim
   `Binding`/`Apply` from `types.go` (keep `ParseTerm` — loader uses it).
4. `pkg/eval` — strip to rules + types: `Rule/Atom/Term/Tuple/Var/Val`,
   `LoadRulesFromPaths`, `ParseRulesFromSource`. Remove `EDB`/`NewEvaluator`/
   `New*EDB`.
5. `pkg/factstore` — drop leaky `DB()`; add `QueryOptions` + `Store.Query` (calls
   `datalog.Evaluate`); re-export `Rule`/`Tuple` so query-only callers need only
   `factstore`.
6. `pkg/factstore/resolve.go` — `GlobalDir()`, `DiscoverWorkspace(cwd)` →
   `{RepoDir, RulePaths}`, wrapping `internal/config` + `internal/workspace` (no
   internal types in signatures).
7. Tests (factstore query covering SQL + recursive, eval parse, resolve), full
   suite green, implog.

Decisions locked: `Query` lives on `factstore.Store`; Phase 1 ships before Phase 2.

Done 2026-06-07 — see `implog/2026_06_07_public_api_extraction.md`. Also fixed a
latent recursion-routing bug in the query path: relations with both a base and a
recursive rule previously returned only the base tuples.

### Phase 3 — Transactional check-and-write (done)

Done 2026-06-12 — see `implog/2026_06_12_fact_tx_and_dlktk_schema.md`.
`factstore.Store.Transact(fn func(*Tx) error)` runs reads and writes inside one
immediate-mode SQLite transaction (write lock held from BEGIN), closing the
TOCTOU race between an invariant check and its write for external consumers
(dlktk's multi-process move legality being the motivating case). The `Tx`
handle exposes `AddFact`/`RetractFact`/`InvalidateFact`/`QueryFacts`/
`FactHistory`; an error from the callback rolls everything back. The same
change registered `pudl/dlktk` as a built-in bootstrap schema package typing
the args of every `dlktk/*` relation.

### Phase 2 — Catalog-as-datalog bridge (done)

Done 2026-06-08 — see `implog/2026_06_08_catalog_datalog_bridge.md`. `catalog_entry`
is a built-in EDB relation (backed by the `catalog_entry_edb` view) usable as a rule
body atom; rules can join facts against catalog data through `Store.Query`. The
relation name is reserved at `AddFact`. Direct querying of `catalog_entry` (no rule)
returns an explicit join-only error rather than a silent empty result, and
`factstore.Store.ListCatalog` provides typed catalog access. Public API documented
in `docs/library-api.md`. Design notes below.



Let datalog query the catalog alongside facts via one `Store.Query` API: expose the
catalog as a `catalog_entry` relation usable as a rule body atom, so rules can join
facts against catalog data.

**Mechanism.** The compiler already handles native-column tables via
`CompileOptions.TableOverrides`: for an overridden relation it accesses
`alias."col"` directly (no `json_extract`), skips the `relation = ?` filter, and
skips temporal filters. So no JSON re-shaping is needed for column access — the
earlier "facts are JSON / catalog is columns → need a view" reasoning was wrong on
that point. The recursive path (`fixpointLoop`) already threads `TableOverrides` for
`_delta_` temp tables; the catalog override just merges in.

**Design decisions (locked):**

- **Q1 — Curated SQL view, not a raw table override.** Point `catalog_entry` at a
  view (e.g. `catalog_entry_edb`), not at `catalog_entries` directly. Reason is
  interface design, not column access: the physical columns are too internal/unstable
  (`item_id`, `stored_path`, `metadata_path`, `record_count`) to be the public
  datalog interface. The view renames (`item_id`→`resource_id`), hides internals, and
  pins the exposed/migrated column set explicitly.
- **Q2 — Rule-body-only first.** `catalog_entry` works as a body atom inside rules,
  not as a direct query target. A bare `Store.Query{Relation:"catalog_entry"}` with
  no rule hits `fallbackEDB` (facts table) and returns nothing; direct-query support
  (a `fallbackEDB` branch selecting from the view) is a later add if wanted.
- **Q3 — Built-in override map, hardcoded.** A package-level
  `builtinEDBTables = {"catalog_entry": "catalog_entry_edb"}` injected at the three
  compile sites: `sql_eval.Query` (switch `Compile` → `CompileWithOptions`),
  `recursive.seedBase`, and `recursive.fixpointLoop` (merge into the existing
  `_delta_` override map — no key conflict, since `catalog_entry` is never a derived
  relation).
- **Q4 — Reserve the relation name; owner `database`.** Keep the clean name
  `catalog_entry`; `database` owns a `builtinEDBRelations` set and `AddFact` rejects
  those relations with a clear error (prevents silent shadowing of user facts by the
  view). The datalog override map must reference the same names — a test asserts the
  two stay in sync.

**Implementation outline:**

1. `database`: add `catalog_entry_edb` view to the idempotent migrations (renaming
   `item_id`→`resource_id`, excluding internal columns); add `builtinEDBRelations`
   set + guard in `AddFact`.
2. `datalog`: `builtinEDBTables` map; inject at the three compile sites; sync test
   against `database.builtinEDBRelations`.
3. Tests: rule with a `catalog_entry` body atom joined against a fact relation;
   recursive rule referencing `catalog_entry`; temporal query with a catalog atom
   present (catalog atemporal, facts scoped); `AddFact` rejects reserved relation.

**Edge items to handle/doc:** nullable view columns bind to nil (joins on NULL never
match — expected); numeric constraints from the CLI are strings, rely on SQLite type
affinity for numeric view columns.

## Improvement Round — 2026-10-05 (done)

Twenty-one verified improvements from a whole-codebase review, delivered as
thirteen branches merged into main. Each has an implementation log in
`implog/2026_10_05_*.md`.

| Area | Delivered | Implog |
|------|-----------|--------|
| Import decoding | CDC streaming parser replaced by stdlib JSON/YAML/CSV decoders; compressed files decompressed through the pipeline; `go-cdc-chunkers` removed (closes `pudl-1ih`) | `import_pipeline` |
| Import schemas | `--schema` validated through `ValidateChain` on documents and collection items; stdin, envelope-origin and JSON-array-format fixes | `import_pipeline` |
| Collection numbers | Exact JSON numbers in stored items and content hashes, legacy-hash compatible | `collection_numbers` |
| Schema loading | Per-package load errors reported (import warning, doctor check); modules keyed by directory; base-schema cycles detected | `schema_load_errors` |
| Fact store | Append-only invalidation with supersession chains and `tx_seq`; catalog view rebuilt only when its definition changes | `factstore_bitemporal` |
| Datalog | Strict rule loading with positions; constant heads; set union; SCC-based goal-directed evaluation; aggregates over acyclic derived relations | `datalog_semantics` |
| Run loop | Explicit `runOptions`/`runDeps`; shared finalization so `run set --converge` runs checks and persists status; `--detailed-exitcode` | `run_core` |
| Drift | Fail-closed inventory diff (`unidentifiable`, `ambiguous`); structured per-field findings shared by human and JSON reports | `structured_drift` |
| Cancellation | Context-bound mu/cue subprocesses, `--mu-timeout`, workspace registry, cancelled conclusions, doctor mu version check | `mu_context` |
| Output contract | All command output through injectable streams; diagnostics on stderr; `--json` on the walkthrough commands; in-process JSON contract test | `output_contract` |
| Tests | Test helpers out of the release binary; HOME isolation; dead and always-skipped tests removed; timing flakes removed; seven fuzz targets (three bugs fixed) | `test_infra`, `fuzz_tests` |
| CI and docs | Go 1.26.9; golangci-lint and govulncheck jobs; generated `docs/cli-reference.md` with `-check`; `help --json` golden | `ci_hardening`, `cli_docs` |
| Hygiene | Stray files removed; implog directories merged; FEATURES/VISION corrected; `make clean-local` | `repo_hygiene` |

Previous-observation values, failed-check witnesses, and current report evidence
availability are delivered by the second evidence improvement round below.

## Evidence Improvement Round — 2026-10-05 (done)

Eleven retained recommendations implemented in one integrated delivery:

| Recommendation | Supported behavior |
|---|---|
| Exact observations | JSON digits survive Mu observation and Ewe output ingestion |
| Faithful export | Format-aware streaming, exact JSON, deterministic CSV, explicit partial failures, atomic file destinations |
| Atomic deletion | Catalog changes commit before coordinated orphan cleanup; protected/shared evidence survives |
| Atomic versions | Document dedup/version allocation commits under one writer lock; legacy duplicates remain inspectable |
| Retention owners | Independent manual/approval/report pins, 30-day default report evidence window, latest eligible snapshot protection |
| Previous findings | Frozen expected/current/previous values and explicit absent/unavailable/incompatible states |
| Check witnesses | Deterministic bounded gating/advisory evidence and combined human findings |
| Prepared ingestion | Private record preparation/spools before SQL, explicit byte limits, owned abort cleanup |
| Cancellation | Context-bound SQL/recursion/transactions/locks and query timeout, including SQLite contention |
| Classification explanations | Opt-in candidate/fallback/source traces, persisted original assignment reasons |
| Verified bundles | Consistent rowid-preserving SQLite backup, byte checksums, safe new-workspace restore, inert approvals and restored producer evidence |

Migrations 21 and 22 add retention ownership and restored-snapshot eligibility.
The generic facts/Datalog store, exact model-set scope, sealed provider boundaries,
and Mu execution ownership remain intact. See [evidence and recovery](evidence.md)
and the second-round implementation log for acceptance results and limitations.

## What's Next

### GCP collectors on Cloud Asset Inventory (proposed 2026-11-03)

The GCP pack's collectors read Cloud Asset Inventory search first, org-wide
or per project, and fall back to today's gcloud commands. Every real
resource type gets a typed schema, with a `gcp.#Asset` catch-all for the
rest. Needs three product features: a redaction allowlist in CUE, per-run
transforms in CUE, and a populate-level source fallback. See
[the design](design/2026-11-03-gcp-cloud-asset-collectors.md). Not started;
tracked by beads epic `pudl-q4v` (`pudl-q4v.1` to `pudl-q4v.9`).

### After the convergence and mu removal (decided 2026-11-01)

PUDL narrows to discovering, cataloging and governing infrastructure. The
convergence workflow and all mu integration were removed (see What's Built).
Observation is `#CommandObserve` only. See
[the removal design](design/2026-11-01-remove-convergence-and-mu.md). Open
follow-up: dropping the legacy approval tables and `pudl/mu` schemas after a
release. (Observe-only `run set` and value bindings were removed with
`pudl check`.)
Beads work:

- `pudl-z87`: removal, in steps `pudl-z87.1` to `pudl-z87.5` (done).
- `pudl-4fx`: simplify the everyday command surface (`pudl check` — done in
  `pudl-4fx.1`; `doctor --fix`, demoting fact-store writes; moving
  orchestration out of `cmd/` — done in `pudl-4fx.4`).
- `pudl-xf5`: governance for SRE cloud estates (GCP and AWS content packs,
  multi-project fan-out, waivers, finding changes over time, ownership,
  relationship rules).
  - Done: `pudl-xf5.1` GCP content pack (`pudl example install gcp`). See
    `implog/2026_11_02_gcp_content_pack.md`.
  - Done: `pudl-xf5.6` ownership attribution (`_pudl.owner`: label/tag paths,
    a mapping table, a fallback; inherited along `base_schema`; projected as
    `resource_owner`/`resource_unowned`; check findings and `policy show`
    carry `owner`; `pudl check --owner`, `pudl policy show --owner`; the GCP
    pack declares it on every type). See
    `implog/2026_11_02_ownership_attribution.md`.
  - Done: `pudl-xf5.3` multi-project fan-out (failed inputs ingest the rest
    as an incomplete observation with unknown checks; `populate.each`
    enumeration; `populate.fail_fast`). See
    `implog/2026_11_02_fanout_failed_inputs.md`.
  - Done: `pudl-xf5.4` check waivers: a `waivers` list on `#SystemModel`
    (check + witness selector, or policy + rule + resource; owner, reason,
    created and expires required, validated at load). Fully waived checks
    report outcome `waived`, stay visible with their waivers and do not fail
    `pudl check` or `--detailed-exitcode`; expired waivers stop applying and
    are flagged; unmatched waivers are reported stale. Marking waivers in
    `pudl policy show`/`pudl show` is deferred. See
    `implog/2026_11_02_check_waivers.md`.
  - Done: `pudl-opz` policy annotations survive comprehensions the bare
    policy cannot decide (an annotation that still cannot be read fails the
    load), and evaluation ignores closedness at every depth; `pudl-pob` the
    doctor identity_fields family check and fact projection skip policies.
    GCP pack workarounds removed. See
    `implog/2026_11_02_policy_engine_pack_fixes.md`.
  - Done: `pudl-xf5.5` finding changes over time: each check records its
    failing matches as findings with stable keys, classified new, persisting,
    resolved or unknown with first-seen times against the model's comparable
    stored reports (only a complete observation resolves); `pudl report ID
    --since ID2`; `pudl check --fail-on new` (composes with
    `--detailed-exitcode`). See `implog/2026_11_02_finding_changes.md`.
- `pudl-xf5.8`: compliance policies. Policy schemas are specializations of type
  schemas, evaluated per resource with named violations, through `pudl policy
  list`, `show` and `evaluate`. "Validated" becomes a review blessing on type
  schemas. See [the compliance policy design](design/2026-11-01-compliance-policies.md).
  - Done: `pudl-xf5.8.7` schema review status (`_pudl.review`, strict
    decode, shown by `pudl schema list`/`show`, generated schemas start as
    draft). See `implog/2026_11_01_schema_review_status.md`.
  - Done: `pudl-xf5.8.2` policy evaluation engine (`internal/policy`, pure:
    applicability, open evaluation, rule attribution, absent semantics,
    sensitive-path load errors, digests; not yet wired into ingest). Policies
    are written standalone and linked by `base_schema`. See
    `implog/2026_11_01_policy_evaluation_engine.md`.
  - Done: `pudl-xf5.8.1` policies leave classification (inference candidates
    and validation fallback skip policies; `--schema` or `populate.schema`
    naming a policy is an error naming its type; `pudl doctor --fix --only
    policy-leaves` moves existing policy-leaf entries to their type with
    identity kept). See `implog/2026_11_01_policies_leave_classification.md`.
  - Done: `pudl-xf5.8.3` policy results persisted as facts at every import and
    observation (`policy_status`, `policy_violation` under
    `policy:<policy>:<resource>`, reconciled like projection; reserved names;
    complete-scope exits closed), `pudl policy evaluate [POLICY...] [--dry-run]
    [--what-if FILE]`, the built-in `policy_noncompliant` rule, and stale
    detection as the `policy-results` doctor repair. See
    `implog/2026_11_02_policy_results_as_facts.md`.
  - Done: `pudl-xf5.8.4` `pudl policy list [--type T]` (type, extends, rule
    count, type review, last evaluated, compliant/noncompliant/unknown/stale
    counts), `pudl policy show POLICY [--limit N]` (chain, rules with severity,
    doc and declaring policy, failing counts per rule, resources failing most)
    and the compliance section of `pudl show ID`, all with `--json`, read from
    stored results. See `implog/2026_11_02_policy_list_show.md`.
  - Done: `pudl-4fx.6` simplification pass over the policy code, no behavior
    change: stored results filtered in SQL (violations joined on their policy
    source), current resource entries picked in SQL, one stored-resource loop
    for `evaluate` and `--what-if`, shared status counting and payload loader
    type, one-pass CUE error paths. `policy_state` is kept: fact provenance
    and `tx_start` do not track the latest evaluated entry and time. See
    `implog/2026_11_02_policy_simplification.md`.
  - Done: `pudl-xf5.8.9` policy documentation: the Compliance Policies
    section of `docs/schema-authoring.md` (standalone policies, rule
    attributes, absent/unknown semantics, review status, extension, sensitive
    paths, CUE gotchas, workflow commands, checks and doctor repairs), the
    `pudl-core` skill, and the design marked Implemented. The
    `gcp-network-hygiene` example's firewall rule is now a policy
    (`#FirewallNoInternetIngress`) and its check queries
    `policy_noncompliant`; `rules.cue` and the schema's projection metadata
    are gone. See `implog/2026_11_02_policy_docs.md`.
- `pudl-o5i` (done): model load rejects `desired` values at a schema's sensitive
  paths (and broken sensitive declarations), and a `populate.schema` naming a
  policy, before any command runs. See
  `implog/2026_11_02_model_load_schema_contracts.md`.
- `pudl-xcc` (done): a check report's `populate.records` counts the records
  observed in the snapshot (as `pudl snapshot show` does), and the new
  `populate.new_records` counts those stored as new catalog entries. A re-run
  over unchanged resources no longer reports `records: 0`. See
  `implog/2026_11_02_populate_new_records.md`.
- `pudl-c2r` (done): `populate.empty_when` lists regexes matched against the
  stderr of a run that exited non-zero. A match is an empty input (observed
  with 0 records, listed under `populate.empty_inputs`), not a failed input,
  so the snapshot stays complete, the model succeeds and dependents run. The
  GCP pack's live collectors and the live network-hygiene model set
  `empty_when: ["SERVICE_DISABLED"]`. See
  `implog/2026_11_02_populate_empty_when.md`.
- GCP pack fixes from a live run (done): the live collectors also match
  gcloud's "API has not been used in project P before or it is disabled"
  (container and kms print no SERVICE_DISABLED), and `gcp.#RunService` keeps
  `metadata.labels` open (Cloud Functions 2nd gen adds labels). The live setting
  `_gcpExtraEmptyWhen` adds operator-chosen empty patterns (e.g. billing
  disabled). See
  `implog/2026_11_02_gcp_pack_live_fixes.md`.
- `pudl-167` (done): the `name|path|id` inventory identity fallback is one
  function (`acute.IdentityFields`), and inventory drift and snapshot
  comparison report each schema that used it (`identity_fallbacks`). Not fail
  closed. See `implog/2026_11_02_identity_fallback_reported.md`.
- `pudl-udi`: likely-secret detection outside sensitive-field coverage.
  - Done: pure detector (`internal/secrets`), `_pudl.secret_scan_ignore`
    allowlist, import and `--dry-run` warnings (`secret_warnings` in `--json`),
    `pudl facts add` warning and opt-in `factstore.WithSecretRejection`. See
    `implog/2026_11_01_secret_pattern_detection.md`.
  - Done: `pudl doctor` scan of stored payloads and current (non-projection)
    facts, reported as warnings in text and the `secrets` section of the
    version 3 JSON report. See `implog/2026_11_01_doctor_secret_scan.md`.
  - Done: observe-ingest (`#CommandObserve`) warnings by record, path and
    kind, in the run's stderr and the populate report's `secret_warnings`.
    See `implog/2026_11_02_policy_results_as_facts.md`.
  - Done: `pudl-zxq` re-importing an already-cataloged document still scans
    it and reports `secret_warnings` (dedup used to skip before decoding).
    See `implog/2026_11_02_reimport_secret_scan.md`.
- `pudl-m10` (done): `pudl doctor` diagnoses plaintext stored before a schema
  declared the path in `_pudl.sensitive_fields`, and the opt-in repair
  `pudl doctor --fix --only sensitive-scrub` redacts payloads, collection
  files, `.meta`, legacy and snapshot files and stored reports, re-derives the
  IDs of rewritten entries (every reference rewritten, collisions merged, old
  IDs redirect), re-projects current facts and compacts SQLite. Fact history
  and exported bundles keep the plaintext. See
  [the design](design/2026-11-01-sensitive-data-scrub.md) and
  `implog/2026_11_02_sensitive_scrub.md`.
- `pudl-ww1` (done): a plain `pudl doctor --fix` no longer reclassifies
  entries imported with an explicit `--schema`. Explicitness is recorded in
  `.meta` (`intended_schema`) by every import path, including re-import
  moves. Doctor's scan and the `inference` repair both read it through
  `importer.ExplicitAssignment`. See
  `implog/2026_11_02_doctor_fix_keeps_explicit_schema.md`.
- `pudl-qhx` (done): a checks-only model's catalog instance is recorded
  without `populate`, so it satisfies `#SystemModel` and `pudl doctor` stays
  ok. Doctor validates instances older versions stored with `populate: {}`
  without that key. See `implog/2026_11_02_checks_only_instance_populate.md`.
- Done: `pudl-oa4` owner-only data. Raw payloads, metadata, collection items,
  observe snapshots, staging files and the SQLite catalog are written 0600
  under 0700 directories (`internal/artifacts/perms.go`); `pudl doctor --fix
  --only data-permissions` tightens older data. Schemas, rules, models and
  config keep their modes. See `implog/2026_11_01_owner_only_data.md`.

The convergence and value-wiring sections below are historical.

### Thirty-candidate follow-up review (2026-10-05)

Five demonstrated gaps retained after evaluating thirty candidates. See
[selection, plans, risks and confidence](design/2026-10-05-improvement-selection.md).

- Done: strict query request validation (idea 1).
- Done: directory-confined artifact cleanup (idea 2).
- Done: bounded SQLite backup staging (idea 3).
- Done: symmetric bundle manifest limits (idea 4).
- Done: query output failure propagation in every presentation mode (idea 5).

All five have separate implementation commits. Whole-project tests, changed-package
race tests, vet/build, lint/vulnerability checks, generated docs/skills, the Git
walkthrough and real-Mu smoke passed. The selection report records exact evidence
and exclusions.

Potential future work, roughly ordered by value.

### Maintained inventory workflow and reports

**`pudl-qrl`: Explainable human and JSON reports delivered.** The completed Git
walkthrough and report integration tests verify observed/expected/previous values,
failed-check witnesses, durable evidence references, and machine-output consistency. Its
prerequisite `pudl-sjk` is complete. The current walkthrough documents the
existing report semantics: `ok` records successful execution, and catalog replay
leaves `drift.verified` false while retaining its report and imported evidence.

### Cross-Resource Value Wiring — Implementation at the Populate/Approval Boundary

Status: Phase 0, Phase 1, mutating Phase 2, and converge-backed Phase 3 are
implemented and verified. Discovery retains incomplete
`ModelTemplate` values;
plain inputs resolve through exact successful, workspace-scoped snapshots;
schema-relative identity and RFC 6901 scalar projection are fail-closed; CUE
performs final type validation; `pudl run` accepts `--max-observation-age`; and
versioned member reports carry exact binding evidence. Structured run completion
now prevents failed, unfinished, registration-only, and legacy snapshots from
being reused. Observation ingest persists declared schema identity so selectors
do not rely on heuristics.

The new `pudl run-set <model>...` surface rejects incomplete exact sets,
duplicates, self-dependencies, and cycles before execution; orders producers
first with lexical tie-breaking; blocks transitive consumers after failure;
continues independent observe-only branches; and persists a versioned run-set
report linked to versioned member reports. `pudl run-set report [id]` retrieves
that orchestration record. Binding facts reconcile atomically under their own
provenance source, and dry-run binding reads use a non-migrating read-only
catalog connection.

Mutating run-sets now plan every member before applying, persist one immutable
redacted plan identity for executable non-sealed plans, reject stale resumes,
stop globally after the first mutation failure, and record completed receipts
or `needs-verification`. A durable write-ahead mutation intent now
marks every external apply uncertain until its manifest receipt commits, so a
process loss cannot silently invite an automatic retry. Generated mu targets
request strict action-level sealed claims, workspace-owned write policy, delayed
provider resolution, and metadata-only PUDL evidence. PUDL's coordination tests
cover synthetic sealed action claims, mu has a fake-provider execution fixture,
and the repository smoke covers their real JSON-plan bridge end to end.

The populate/approval boundary is now resolved: sealed outputs are
converge-only in v1. Populate may consume sealed inputs for authenticated
observation, but the CUE schema, Go projection, and generated mu populate
project expose no write path. Observe-only runs may inspect a model with a
dormant converge output without mutation. The accepted contract automatically
gates a mutating run that can execute the output; read-only preflight activates
a config without converge-owned sealed declarations, while exact planning and
apply activate the full strict projection. The working design is
[`docs/design/2026-07-28-cross-resource-value-wiring.md`](design/2026-07-28-cross-resource-value-wiring.md),
with mu secret-input/output compatibility recorded in
[`implog/2026_07_29_cross_resource_wiring_mu_alignment.md`](../implog/2026_07_29_cross_resource_wiring_mu_alignment.md).

The first implementation slice is intentionally limited to scalar leaves. A
consumer model binds an input slot to a typed scalar leaf from a producer's
observation, using an exact `(model, schema, identity, path)` selector. The
binding itself does not carry freshness or TTL configuration. By convention,
an orchestrated run prefers the producer's current successful observation;
standalone resolution uses the latest successful observation in the current
scope. Missing or invalid values fail closed, and stricter age bounds belong
to run/operator policy rather than the CUE binding API. Secret-valued wiring
uses a separate sealed-reference channel. Its single-model path reuses mu's
sealed-input, sealed-output, secret-provider, taint, and write-policy
primitives; cross-model exact planning and approval/resume now use mu's complete
version-2 plan projection. Secret values never become CUE inputs or catalog
values.

The following questions surfaced in the final adversarial review and are
resolved inline as the implementation contract.

#### Execution boundary

1. **What is the multi-model run surface?** `pudl run` currently resolves and
   executes one model. The wiring design assumes a producer and consumer can
   participate in one orchestrated run, with producer-first ordering. Define
   the run-set request (CLI and/or library), model selection, ordering,
   cycle handling, per-model run identity, snapshot ownership, and failure
   propagation. Also reconcile this with the existing dependency contract,
   where `depends_on` records ordering/impact facts and mu owns orchestration.

   **Resolved:** PUDL owns model-level coordination through a separate
   `pudl run-set <model> <model>...` surface backed by an exact `RunSetRequest`;
   mu continues to execute one elaborated model's internal graph at a time.
   Bindings require their producers in the explicit set, while `depends_on`
   targets outside it remain advisory. Binding and in-set `depends_on` edges
   determine producer-first order with lexical tie-breaking. Duplicate models,
   self-dependencies, and cycles fail preflight. The operation has one run-set
   ID plus per-model run and snapshot IDs. Observe-only failures block
   transitive consumers while independent branches continue. Mutating failures
   globally stop new mutations: dependents become `blocked`, unrelated
   unstarted members become `cancelled`, and any non-successful member makes
   the command fail.

2. **Which execution phases participate?** Decide whether value production is
   limited to observation/populate, or whether checks, desired-state
   evaluation, and convergence are part of the same dependency run. This
   determines when a producer is considered available and whether a later
   convergence failure invalidates an otherwise usable observation.

   **Resolved:** `pudl run-set` remains observe-only unless `--converge` is
   present. A producer becomes available only after its complete lifecycle for
   that mode succeeds. Mutating run-sets finish read-only observation,
   elaboration, policy validation, and planning before executing anything. Any
   converge-owned sealed output makes exact-plan approval mandatory during a
   mutating run regardless of `--require-approval`; ordinary convergence
   retains the explicit flag's existing policy. The approval digest commits to
   the complete model graph,
   pinned snapshots, resolved plain inputs, desired/config projections, plugin
   and action identities, sealed references and modes, writable-ref policy,
   and converge options, but never a resolved secret value. Approval/resume
   regenerates the plan; any difference invalidates approval with no mutation.
   Forbidden writes fail before an approval request. Successful external
   writes are not rolled back if a later member fails and must be reported as
   completed partial state. The first mutating failure stops every unstarted
   mutation, including independent branches; only read-only re-observation,
   verification, and reporting may continue. V1 has no
   `--continue-on-error` override.

#### Observation selection and reuse

3. **What does “successful observation” mean?** Observe snapshots currently
   record provenance and timestamps but do not record an explicit status. Define
   whether success means successful ingestion, successful populate, or a
   successful complete model run, then encode or query that definition
   consistently.

   **Resolved:** success means the owning model completed the full
   observe-only lifecycle defined above. `runs` gains a structured
   `running`/`succeeded`/`failed`/`blocked` completion status, separate from its
   drift verdict. A snapshot is eligible only by joining matching model/run
   provenance to a `succeeded` run and confirming it is a real typed
   observation. Registration and differential-drift artifacts, failed or
   unfinished runs, and legacy rows without provable structured success are
   ineligible. Failure to persist success blocks consumers.

4. **What is the scope of “latest”?** Snapshot selection must be scoped to the
   current workspace/origin as well as the producer model, schema, identity,
   and path. The selected immutable snapshot ID should be pinned before value
   lookup so a concurrent observation cannot change the consumer's inputs.

   **Resolved:** a run set uses the exact successful snapshot owned by its
   producer member. A standalone run selects the newest eligible snapshot for
   the exact producer model and current `EffectiveOrigin` workspace, with no
   cross-workspace or `global` fallback. Origin/source remain system provenance,
   not binding fields. PUDL pins the snapshot before resolving schema, identity,
   or path and uses one consistent catalog read view. Absence from that newest
   snapshot fails; resolution never searches older snapshots for a resource
   that may have been deleted.

5. **Who owns an optional age bound?** The existing `#SystemModel.freshness`
   field describes loop cadence, not observation age. If an age bound is
   retained, define it as a separate run/operator policy, its CLI/config API,
   report representation, and precedence. It may tighten the conventional
   selector, never loosen it. Otherwise defer age bounds until the selector
   contract is established.

   **Resolved:** retain an explicit `--max-observation-age <duration>` policy
   on `pudl run` and `pudl run-set`, backed by an optional library request
   field. The first release has no config-file default, binding field, or reuse
   of model `freshness`. Age is evaluated once at consumer elaboration against
   the pinned snapshot and applies to current-run and reused snapshots alike.
   Rejection never changes the selected snapshot or starts a producer. Reports
   include snapshot/evaluation times, age, bound, and status; future policy
   layers combine by taking the smallest bound.

6. **What happens when the current-run producer fails?** Specify that a failed
   producer cannot silently fall back to an older observation when the
   consumer is part of the same orchestrated run. Define the corresponding
   standalone behavior when there is no current-run producer.

   **Resolved:** a current-run producer that fails, is blocked, fails a
   fail-severity check, or produces no eligible snapshot blocks all dependent
   consumers with no historical fallback. A standalone consumer may reuse the
   newest eligible successful snapshot even if a newer producer attempt failed,
   subject to workspace and age policy, but its report must disclose both the
   reuse and the failed attempt. No eligible or sufficiently recent snapshot
   means failure before mu planning; PUDL never starts the producer implicitly.

#### Binding and CUE contract

7. **What is the scalar path grammar?** Define whether `path` is a CUE path,
   dot path, JSON pointer, or another grammar. Resolve nested fields, root
   scalars, hidden fields, aliases, list indexing, and the rule that the first
   slice rejects non-scalar and list-valued leaves.

   **Resolved:** `path` is an absolute RFC 6901 JSON Pointer into the concrete
   exported catalog resource. It traverses exact, case-sensitive object fields
   with standard escaping. The first slice rejects the empty root, arrays and
   list indexes, objects or arrays as final values, wildcards, filters, relative
   paths, and CUE-only aliases/definitions/optional/hidden structure. Concrete
   string, number, boolean, and explicit `null` leaves are allowed; missing and
   `null` remain distinct and CUE validates whether the input accepts `null`.

8. **What is the input completeness rule?** Decide whether every declared
   input must be bound, or only inputs referenced by `desired`, `checks`, or
   another phase. Define nested input-slot naming, duplicate bindings,
   unbound inputs, and the validation/error timing for incomplete models.

   **Resolved:** inputs are flat, visible top-level scalar slots, and every
   declared input has exactly one same-named binding; extra bindings, optional
   slots, and nested slots are rejected. Names are exact labels, not paths, and
   defaults do not make bindings optional. Keyed CUE declarations unify
   normally, with conflicts reported by CUE rather than AST duplicate checks.
   Static shape/completeness failures occur before any run-set member executes;
   resolved values undergo final concrete CUE validation before the consumer
   run or mu plan begins.

9. **How are raw CUE templates retained?** Model discovery currently validates
   and decodes a model, then discards the original `cue.Value`. Define a
   `ModelTemplate` or registry seam that retains the raw value, decoded
   metadata, module root, and compatible CUE context for later unification.

   **Resolved:** discovery returns an in-memory
   `systemmodel.ModelTemplate` containing the loaded template `cue.Value`,
   concrete/canonical identity, load directory, owning PUDL root, definition
   origin, and decoded bindings. It validates incomplete CUE and decodes only
   preflight metadata. `Elaborate` builds inputs in the same CUE context,
   immutably unifies and concretely validates a fresh value, then produces the
   existing runtime `SystemModel`. Neither template values nor resolved values
   are persisted or cached across runs.

10. **Where does binding metadata live?** Model instances are serialized into
    the catalog from the decoded system model. Decide whether `inputs` and
    `bindings` remain template-only, or whether catalog serialization uses an
    explicit redacted projection so authoring metadata does not leak into
    model-instance resources or mu inputs.

    **Resolved:** `inputs` and `bindings` are template-only and are absent from
    runtime `SystemModel`. Catalog model-instance serialization and mu rendering
    consume only that explicit runtime projection. Referenced non-secret values
    may appear naturally in executable desired/config/check fields, while
    binding provenance belongs in reports and dependency edges in their
    relation. Sentinel contract tests must prove authoring namespaces reach
    neither catalog model JSON nor mu input.

11. **How is the secret boundary enforced?**

    **Resolved contract:** plain and sealed bindings are distinct,
    non-coercible channels. `@pudl(binding=plain)` permits a schema field and
    consumer slot to participate in catalog-scalar CUE elaboration.
    `@pudl(binding=sealed)` identifies a phase-owned sealed input or a
    converge-owned output declaration. Unannotated fields fail closed; inherited annotations are
    honored; conflicting classifications are errors. Sealed bindings transport
    only a provider reference and execution metadata, never a value. The
    single-model path lowers fully
    to mu `sealed_inputs`, `sealed_input_modes`, `sealed_outputs`,
    `sealed_output_modes`, `resolve_secret`, `store_secret`, pith `secret/get`
    taint, and `secrets.writable_refs`; cross-model exact-plan validation uses
    mu's explicit action claims. PUDL never resolves or stores secret
    values. Provider references pass through generated mu configuration and
    mu's action key/provider calls as required; PUDL persists only their scheme
    and a fingerprint, and no resolved value enters CUE, catalog rows, reports,
    manifests, caches, or logs. Complete provider destinations are shown only
    in the intentional live human approval review.

    Sealed inputs live directly on the `populate` or `converge` arm that
    consumes them; sealed outputs are converge-only in v1. Their map key is the
    mu-visible name, with no generic port/attachment layer. An input declares
    exactly one direct `ref` or a cross-model `source: {model, output}`. A
    producer output exclusively owns its provider reference and store mode; a
    source-bound consumer owns only its local name and `env`/`file` delivery
    mode and cannot override the reference. A direct-ref consumer owns its
    reference. Workspace/run-set policy exclusively owns
    `secrets.writable_refs`.

    PUDL-generated mu targets use strict explicit sealed routing. Phase-level
    declarations make names available to plugin planning but never implicitly
    grant them to every action. Each consuming action explicitly claims its
    sealed inputs, and every sealed output has exactly one explicitly claiming
    producer action. Planning rejects implicit fan-out, unused declarations,
    undeclared claims, and ambiguous outputs. Mu's existing sealed execution
    and provider machinery remain authoritative; v1 adds the strict routing
    policy needed for least privilege.

#### Dependency graph and provenance

12. **What is the canonical edge direction?** The design diagram uses
    producer-to-consumer edges, while existing `model_depends_on` facts use
    consumer-to-producer semantics. Choose the persisted representation and
    document the conversion used for topological execution order.

    **Resolved:** consumer to producer remains canonical everywhere authored,
    reported, queried, or persisted: `model_depends_on(from: consumer, to:
    producer)`. Plain bindings and cross-model sealed sources share this
    meaning; direct provider refs create no model edge. The scheduler reverses
    canonical edges only to compute producer-first execution order. Diagrams
    may show execution flow but do not change relation semantics.

13. **Are binding edges persisted?** A binding implies a data dependency, but
    it is not yet clear whether that edge is emitted as a dependency fact,
    shown by `pudl model deps`, or kept as an execution-only edge. If persisted,
    define its provenance, reconciliation with explicit `depends_on`, and
    behavior when the binding changes or disappears.

    **Resolved:** persist authoritative binding-derived edges in the existing
    `model_depends_on(from, to)` relation under `binding:<consumer>`. Aggregate
    plain bindings and cross-model sealed sources by producer and atomically
    reconcile the consumer's complete wanted set after successful template
    validation. Direct provider refs create no edge. Declared, heuristic, and
    binding sources reconcile independently; coincident edges are coalesced for
    queries/display with combined provenance. Removing the last binding
    bitemporally invalidates only the binding-sourced fact. Per-input and
    per-run evidence stays in reports rather than generating fact churn.

14. **What provenance is reported?** Every resolved value should identify the
    pinned snapshot ID, workspace, producer run, observation age, and reuse
    decision (current-run versus prior observation). Define the durable report
    shape and error detail before implementing the selector.

    **Resolved:** add a versioned `RunSetReport` keyed by run-set ID for the
    plan digest, approval, graph, member ordering, and terminal member states;
    link versioned per-model `RunReport`s by run-set ID. Plain evidence records
    the exact authorized scalar/type/digest plus complete producer snapshot,
    workspace, selector, age, and reuse provenance. Sealed evidence records
    phases, names, modes, action routing, provider scheme/reference fingerprint,
    matched-policy fingerprint, producer provenance, and lifecycle status, but never a secret
    value or secret-value hash. Typed mutation receipts preserve completed
    partial state, and structured errors are redacted. Reports use explicit
    structs and a schema version rather than untyped maps.

#### Acceptance and compatibility

15. **What failure and race cases are contractual?** Acceptance coverage must
    include workspace isolation, no snapshot, current-run producer failure
    without fallback, pinned snapshot selection, invalid paths, list/non-leaf
    rejection, duplicate and unbound inputs, and producer/consumer cycles.

    **Transaction boundary accepted:** reserve run-set/member/snapshot IDs
    atomically; select reused snapshots and copy binding evidence in one short
    read transaction; commit each current-run observation as one atomic step;
    close every transaction before invoking mu. Persist plan/approval and each
    execution receipt in short write transactions. Approval reconstruction uses
    pinned evidence plus current model/plugin/policy fingerprints and rejects
    any digest change. Pending approvals retain their snapshots. Missing
    evidence becomes stale, and a crash after possible mutation but before its
    receipt becomes `needs-verification` with no automatic retry or resume.

    **Resolved release gate:** v1 requires deterministic coverage across CUE
    classification, plain selection, sealed declaration/provider/mode policy,
    strict mu action routing, graph ordering/reconciliation, exact approval,
    fail-fast and crash recovery, concurrency/retention, versioned reporting,
    and compatibility. The end-to-end path runs real mu planning/execution
    against a fake provider implementing `resolve_secret` and `store_secret`.
    Live credentialed providers are optional smokes; the fake-provider matrix
    and complete PUDL/mu gates are release-blocking.

16. **Which existing documents are superseded?**
    [`docs/cross-model-dependencies.md`](cross-model-dependencies.md) currently
    says value passing is deferred and that PUDL does not re-run downstream
    models. The wiring design should explicitly mark which statements remain
    true and which are replaced by the new bounded value-flow contract.

    **Resolved:** the dependency relation, rules, reconciliation, and explicit
    `depends_on` semantics remain authoritative. The older claims that all value
    passing and downstream orchestration are out of scope are superseded.
    Standalone runs still never start producers implicitly; explicit `run-set`
    coordinates exactly the named models while mu executes each member graph.
    The historical Swamp roadmap retains its original deferred boundary with a
    successor note. `VISION.md` now distinguishes PUDL coordination from mu
    execution. User guides, CLI reference, embedded skills, and generated help
    update with implementation rather than documenting unavailable commands as
    shipped.

These questions are a design checkpoint, not additional binding configuration.
The intended user-facing API remains convention-driven; the extra detail is
needed to make selection, failure, provenance, and orchestration deterministic
under the hood.

### Richer Catalog
- Schema coverage reports (what percentage of data matches specific schemas)
- Catalog-driven code generation and documentation
- Cross-source correlation (linking AWS resources to Kubernetes resources)
- Temporal tracking (same resource across imports via `resource_id` + `version`)

### Deeper Mu Integration
- Richer action types beyond field-level drift (create, delete, reconcile)

### More Type Patterns
- Azure, GCP, Terraform state files
- Docker Compose, Helm values, CI/CD pipeline configs
- User-defined pattern registration

### Analytics
- ~~`pudl summary` / `pudl stats` for aggregate views~~ → Done: `pudl facts stats --group-by`
- `pudl diff` to compare two versions of the same resource
- Basic outlier detection across instances of a schema
- DuckDB/Parquet integration for analytical queries on large datasets

### UI Improvements
- Dashboard/reporting for catalog and drift state
- Interactive TUI for browsing catalog entries and schemas

## Core Packages

| Package | Path | Responsibility |
|---------|------|----------------|
| `importer` | `internal/importer/` | Import pipeline, format detection, stdlib decoding, and NDJSON collections |
| `inference` | `internal/inference/` | Schema inference (heuristics + CUE unification) |
| `identity` | `internal/identity/` | Resource identity extraction and computation |
| `idgen` | `internal/idgen/` | Content IDs, SHA256, proquint encoding |
| `database` | `internal/database/` | SQLite catalog CRUD and queries |
| `validator` | `internal/validator/` | CUE validation |
| `policy` | `internal/policy/` | Compliance policy loading and per-resource evaluation |
| `systemmodel` | `internal/systemmodel/` | `#SystemModel` schema, model loading and resolution by name, ad-hoc `--populate` models |
| `mubridge` | `internal/mubridge/` | Typed envelope, manifest, and observe-snapshot ingestion |
| `workspace` | `internal/workspace/` | Per-repo workspace discovery, context resolution |
| `schemaname` | `internal/schemaname/` | Schema name normalization |
| `schemagen` | `internal/schemagen/` | Schema generation from data |
| `datalog` | `internal/datalog/` | Rule loading, SQL compilation, SCC-based evaluation |
| `graphspec` | `internal/graphspec/` | `_pudl.graph` decoding: labels, refs, display and view roles |
| `graphvocab` | `internal/graphvocab/` | Graph vocabulary from schemas and graph_* facts, with problems |
| `acute` | `internal/acute/` | Run plans, reports, drift comparison and findings |
| `operation` | `internal/operation/` | `pudl check` execution: model resolution, ordering, populate and ingest, inventory drift, checks, verdicts, one check report |
| `checkreport` | `internal/checkreport/` | A check's recorded report: model reports, summaries, rendering, reading stored reports back |
| `inventory` | `internal/inventory/` | Inventory drift against a snapshot, snapshot comparison, identity policy |
| `populate` | `internal/populate/` | `#CommandObserve` execution: run commands, spool and decode their JSON records |
| `modeldeps` | `internal/modeldeps/` | `model_depends_on` graph: declared edges, reconcile, upstream-freshness advisory |
| `checks` | `internal/checks/` | Model check evaluation over the catalog or selected evidence |
| `waiver` | `internal/waiver/` | Check waivers: validation, matching findings and policy violations, active/expired/stale outcomes |
| `observe` | `internal/observe/` | Observation ingest into catalog entries and snapshots |
| `proc` | `internal/proc/` | Context-bound subprocesses (mu, cue) with graceful cancellation |
| `clidocs` | `internal/clidocs/` | Generated CLI reference |
| `testenv` | `internal/testenv/` | Test isolation helpers (HOME guard) |
| `config` | `internal/config/` | YAML configuration |
| `init` | `internal/init/` | Workspace initialization |
| `git` | `internal/git/` | Git operations on schema repo |
| `lister` | `internal/lister/` | List/query with filters |
| `doctor` | `internal/doctor/` | Health checks, directory validation, catalog entry checks and secret scan |
| `repair` | `internal/repair/` | Catalog repairs diagnosed and applied by `pudl doctor --fix`, and the repair pass that runs them |
| `schema` | `internal/schema/` | Schema operations |
| `repo` | `internal/repo/` | Repo init, skill installation |
| `skills` | `internal/skills/` | Embedded Claude skill files |
| `ui` | `internal/ui/` | Output formatting |
| `errors` | `internal/errors/` | Typed error codes |
| `cmd` | `cmd/` | CLI command definitions (Cobra): flags, rendering, exit codes |
