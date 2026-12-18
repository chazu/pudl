# GCP graph: folder, organization and policy edges (pudl-q4v.21)

Batch (a) of `pudl-q4v.7` added `gcp.#Organization`, `gcp.#Folder`,
`gcp.#OrgPolicy` and `gcp.#FirewallPolicy` with no graph edges. This change
adds them.

## Edges

Rules in `packs/gcp/schema/pudl/rules/gcp_graph.cue`:

| Rule | Edge | From → to | Fact |
|---|---|---|---|
| `gcp_graph_folder_in_folder` | `in_folder` | folder → parent folder | `gcp_folder` with `parent_kind: "folders"` |
| `gcp_graph_folder_in_organization` | `in_organization` | folder → organization | `gcp_folder` with `parent_kind: "organizations"` |
| `gcp_graph_firewall_policy_association` | `enforced_on` | hierarchical firewall policy → organization or folder | `gcp_firewall_policy_association.target` |
| `gcp_graph_org_policy_resource` | `set_on` | organization policy → organization, folder or project | `gcp_org_policy.resource` |

`in_folder` and `in_organization` are pudl built-ins. The pack declares
two new `graph_edge_type` facts, both in category `security`:
`enforced_on` and `set_on`.

An organization policy names a project by number (`projects/N`). No record
resolves that, so the `set_on` target stays `ref:projects/N`. Projects are
the synthetic `gcp.project` type. They are not placed under folders, because
no collector records a project's ancestry.

## Schema changes

`packs/gcp/schema/gcp/hierarchy.cue`:

- `gcp_folder` has a new arg `parent_kind` (`"organizations"` or
  `"folders"`), rewritten from `parent`. The rules use it to pick the edge
  type.
- `#Organization` declares `graph: admin: {}` (top of the hierarchy).
- `#Folder` declares `graph: admin: parent: ["in_folder", "in_organization"]`.

Organizations and folders now appear in the administrative overview
(`graphexport.OverviewIDs`).

## Tests

`cmd/gcp_pack_hierarchy_graph_test.go` adds `requireGCPHierarchyEdges`,
called from `TestGraphExportGCPPack`. It checks every new edge against the
pack fixtures (one organization, two folders, four organization policies,
one hierarchical firewall policy), the admin roles in the vocabulary, and
the overview.

## Checks

- `make test`: pass.
- `make lint`: one errcheck error in `internal/populate/http.go:222`, which
  this change does not touch. No other issues.
