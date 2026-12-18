# GCP graph: load balancing chain edges (pudl-q4v.22)

Batch (b) of `pudl-q4v.7` added the GCP load balancing types with path-form
reference facts and no graph edges. This change adds the edges.

## Edges

Rules in `packs/gcp/schema/pudl/rules/gcp_graph.cue`:

| Rule | Edge | From → to | Fact |
|---|---|---|---|
| `gcp_graph_forwarding_rule_target` | `forwards_to` | forwarding rule → target proxy | `gcp_forwarding_rule_target` |
| `gcp_graph_forwarding_rule_backend` | `forwards_to` | forwarding rule → backend service | `gcp_forwarding_rule_backend` |
| `gcp_graph_forwarding_rule_network` | `in_network` | forwarding rule → network | `gcp_forwarding_rule_network` |
| `gcp_graph_target_proxy_url_map` | `uses_url_map` | target proxy → URL map | `gcp_target_proxy_url_map` |
| `gcp_graph_target_proxy_certificate` | `presents_certificate` | HTTPS proxy → SSL certificate | `gcp_target_proxy_certificate` |
| `gcp_graph_target_proxy_ssl_policy` | `uses_ssl_policy` | HTTPS proxy → SSL policy | `gcp_target_proxy_ssl_policy` |
| `gcp_graph_url_map_default_service` | `maps_to` | URL map → backend service | `gcp_url_map_default_service` |
| `gcp_graph_url_map_service` | `maps_to` | URL map → backend service | `gcp_url_map_service` |
| `gcp_graph_backend_service_backend` | `routes_to` | backend service → instance group or NEG | `gcp_backend_service_backend` |
| `gcp_graph_backend_service_health_check` | `uses_health_check` | backend service → health check | `gcp_backend_service_health_check` |
| `gcp_graph_backend_service_security_policy` | `filtered_by` | backend service → Cloud Armor policy | `gcp_backend_service_security_policy` |
| `gcp_graph_neg_run_service` | `routes_to` | serverless NEG → Cloud Run service | `gcp_neg_run_service` joined with `gcp_run_service` |

`in_network` and `routes_to` are pudl built-ins. The pack declares seven
new `graph_edge_type` facts. `forwards_to`, `uses_url_map`, `maps_to` and
`uses_health_check` are in category `dependency`. `filtered_by`,
`presents_certificate` and `uses_ssl_policy` are in category `security`.
The built-in `health_checks` points from a load balancer to the target it
probes, so the edge to a health check resource is a new type.

## Schema changes

- `gcp.#NetworkEndpointGroup` has a new fact `gcp_neg_run_service`
  (`project`, `region`, `service`). `region` is the last segment of the
  regional URL, and `service` is `cloudRun.service`. Both use a rewrite,
  so a zonal NEG or a NEG with no Cloud Run service yields no fact.
- `gcp.#RunService` has a new fact `gcp_run_service` (`project`, `region`,
  `name`). The join needs the region: the fixtures hold an `orders-api`
  service in two regions.

## Tests

`cmd/gcp_pack_lb_graph_test.go` adds `requireGCPLoadBalancingEdges`,
called from `TestGraphExportGCPPack`. It checks every new edge against the
pack fixtures, including that the serverless NEG matches only the Cloud Run
service in its region.

The Pulumi pack tests over both packs' fixtures changed too. The fixture
forwarding rule `internal-api-fr` is unmanaged and now `in_network`
prod-vpc. So it gets the prod stack hint and the component hint, as every
resource in that network does. `cmd/pulumi_pack_import_test.go`,
`cmd/pulumi_pack_import_components_test.go` and
`cmd/pulumi_pack_import_instances_test.go` count it.

The AWS pack declares `protected_by`. Packs share the `rules` package, so
the Cloud Armor edge is `filtered_by`, not `protected_by`.

## Checks

- `make test`: pass.
- `make lint`: one errcheck error in `internal/populate/http.go:222`, which
  this change does not touch. No other issues.
