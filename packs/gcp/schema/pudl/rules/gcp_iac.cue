package rules

// IaC exemptions: GCP resources that stay outside IaC on purpose. Each rule
// derives iac_exempt(resource_id, reason), which the Pulumi pack's
// iac_unmanaged rule reads. reason is a short constant, so a report can
// group by it. See docs/design/2026-12-02-iac-import-plan.md, section 3.
// For a local decision, add a workspace rule with the same head.

// ---- Provider defaults: GCP makes these with the project. ----

// The project's default network.
gcp_iac_exempt_default_network: {
	head: {rel: "iac_exempt", args: {resource_id: "$R", reason: "gcp-default-network"}}
	body: [{rel: "gcp_network", args: {resource_id: "$R", name: "default"}}]
}

// The default network's own subnets: one named default in each region.
gcp_iac_exempt_default_subnet: {
	head: {rel: "iac_exempt", args: {resource_id: "$R", reason: "gcp-default-network"}}
	body: [
		{rel: "gcp_subnet", args: {resource_id: "$R", name: "default", network: "$N"}},
		{rel: "gcp_network", args: {path: "$N", name: "default"}},
	]
}

// The Compute Engine and App Engine default service accounts.
gcp_iac_exempt_default_service_account: {
	head: {rel: "iac_exempt", args: {resource_id: "$R", reason: "gcp-default-service-account"}}
	body: [{rel: "gcp_service_account_default", args: {resource_id: "$R"}}]
}

// ---- Made by a managed parent. ----

// A forwarding rule or address that a GKE cluster's controllers made for a
// Service or an Ingress, by its name (gcp_gke_made), in a project that holds
// a cluster a stack manages. The name does not say which cluster made the
// resource, so one managed cluster exempts the GKE-made resources of its
// whole project.
gcp_iac_exempt_gke_made: {
	head: {rel: "iac_exempt", args: {resource_id: "$R", reason: "gke-managed-cluster"}}
	body: [
		{rel: "gcp_gke_made", args: {resource_id: "$R", project: "$P"}},
		{rel: "gcp_gke_cluster", args: {resource_id: "$C", project: "$P"}},
		{rel: "iac_managed", args: {resource_id: "$C"}},
	]
}

// ---- Containers: where an IaC pack looks for a stack to propose. ----

// iac_container(resource_id, container, via) — the network or subnet that a
// resource is in, as a resource_id. The graph edges (gcp_graph.cue) hold the
// container as a Compute path, so these rules resolve the path. via is the
// edge type. The Pulumi pack's iac_stack_hint rule reads this relation.
gcp_iac_container_network: {
	head: {rel: "iac_container", args: {resource_id: "$R", container: "$C", via: "in_network"}}
	body: [
		{rel: "graph_edge", args: {type: "in_network", source: "$R", target: "$N"}},
		{rel: "gcp_network", args: {resource_id: "$C", path: "$N"}},
	]
}

gcp_iac_container_subnet: {
	head: {rel: "iac_container", args: {resource_id: "$R", container: "$C", via: "in_subnet"}}
	body: [
		{rel: "graph_edge", args: {type: "in_subnet", source: "$R", target: "$S"}},
		{rel: "gcp_subnet", args: {resource_id: "$C", path: "$S"}},
	]
}
