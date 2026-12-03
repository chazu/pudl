# IaC coverage: managed, unmanaged, unknown (pudl-19oc.2)

Date: 2026-12-02

Step 2 of the [import plan design](../docs/design/2026-12-02-iac-import-plan.md),
sections 2 and 3. pudl can now list the live resources that no Pulumi stack
manages. Supersedes `pudl-7g8j.7`.

## What changed

- Pulumi pack rules (`packs/pulumi/schema/pudl/rules/pulumi_iac.cue`): the
  relations below. `iac_unmanaged` uses stratified negation.
- Pulumi pack model (`packs/pulumi/schema/models/pulumi_iac.cue`): the
  checks-only model `pulumi-iac-coverage`. It exists only when the
  workspace sets `_pulumiIaCUnmanagedCheck: true`, so the check is off by
  default.
- GCP pack rules (`packs/gcp/schema/pudl/rules/gcp_iac.cue`): four
  `iac_exempt` rules.
- GCP pack facts: `gcp_service_account_default` (`iam.cue`) and
  `gcp_gke_made` on forwarding rules and addresses (`loadbalancing.cue`,
  `network.cue`). Each projects a fact only when a rewrite pattern matches.
- Graph export (`internal/graphexport/iac.go`): `Coverage.IaC` counts the
  graph's resources by state. `pudl ui` shows the counts in the coverage
  panel (`web/src/ui/CoveragePanel.tsx`; bundle rebuilt).
- Docs: both pack READMEs. The design's delivery table marks step 2 built.

## Public API

Relations (query with `pudl query`, use in rules and checks):

| Relation | Arguments | Source |
|---|---|---|
| `iac_link_kind` | `kind`, `tool` | Fact in the Pulumi pack: `gcp.resource`, `pulumi` |
| `iac_linkable` | `resource_id`, `schema`, `kind`, `key` | A record with a `same_resource_key` of a listed kind |
| `iac_managed` | `resource_id`, `tool`, `stack`, `urn` | A live record whose key a `pulumi_managed` resource shares |
| `iac_read_by` | `resource_id`, `tool`, `stack`, `urn` | A live record whose key a state resource with `external: true` shares |
| `iac_exempt` | `resource_id`, `reason` | GCP pack rules; workspace rules for local decisions |
| `iac_unmanaged` | `resource_id`, `schema`, `kind`, `key` | Linkable, not managed, not exempt, not a state resource |
| `iac_unmanaged_read_by` | `resource_id`, `tool`, `stack`, `urn` | The `iac_read_by` rows of unmanaged records |

`iac_exempt` reasons in the GCP pack: `gcp-default-network` (the default
network and its `default` subnets), `gcp-default-service-account`,
`gke-managed-cluster` (a GKE-made forwarding rule or address in a project
that holds a managed cluster).

Model and checks: `pudl check pulumi-iac-coverage` runs `iac-unmanaged`
(warn, query `iac_unmanaged`) and `iac-unmanaged-read-by` (info, query
`iac_unmanaged_read_by`). Setting: `_pulumiIaCUnmanagedCheck` (default
`false`).

Go: `graphexport.IaCCoverage{Managed, Unmanaged, Unknown, Exempt}` and
`graphexport.Coverage.IaC` (JSON `meta.coverage.iac`). The field is absent
when no loaded rule derives `iac_unmanaged`. Constants
`graphexport.IaCLinkableRelation`, `IaCManagedRelation`,
`IaCUnmanagedRelation`.

## Decisions the design left open

1. `iac_managed` and `iac_read_by` join only through a listed kind. A
   Kubernetes object that a stack manages through `k8s.object` therefore
   reads as unknown, as section 2 requires for every Kubernetes record.
2. `iac_managed` and `iac_read_by` drop state resources. `same_resource`
   has a = b rows, which would make each state resource manage itself.
3. The note for a read-only resource is a relation and a second check
   (`iac_unmanaged_read_by`, `iac-unmanaged-read-by`). The check engine
   prints the rows of one relation, and `iac_unmanaged` keeps the four
   arguments of the design. No Go code names `iac_read_by`.
4. "Off by default" is a setting that removes the model. No pudl command
   runs every model, but a toggle states the intent in the workspace.
5. The UI shows a fourth count, exempt, when it is not zero. An exempt
   resource is in no check result, so it must not count as unmanaged, and
   it is not unknown. The counts are per graph node: a group takes the
   state of its records, managed first.
6. "Made by a managed parent" matches by name within a project. The name
   of a GKE-made resource does not identify the cluster, so one managed
   cluster exempts the GKE-made resources of its project. Firewall rules
   and node resources have no link key yet, so they are unknown and need
   no rule.
7. The link-list test reads the CUE source of both packs
   (`cmd/pulumi_pack_iac_links_test.go`) and compares both sides with one
   table of schema to Pulumi types.

## Limits

- With only one of the two packs installed, a query of the `iac_*`
  relations warns that `iac_exempt` (Pulumi alone) or `iac_managed` (GCP
  alone) has no rule. The results are still correct.
- The check takes no `evidence`, so it reads latest known facts and has no
  age limit. The export of step 4 owns the staleness guard.

## Tests

- `cmd/pulumi_pack_iac_test.go`: `TestPulumiPackIaCStates` holds one
  resource in each state over both packs' fixtures (managed, unmanaged,
  read-only, exempt, unknown), the graph counts, and the check off and on.
  `TestGCPPackIaCExemptions` covers each exemption rule and its negative
  case.
- `cmd/pulumi_pack_iac_links_test.go`: `TestPulumiPackIaCLinkListsEqual`.
- `CGO_ENABLED=0 go test ./...` passes.
