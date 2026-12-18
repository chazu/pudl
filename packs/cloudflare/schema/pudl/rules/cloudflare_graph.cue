package rules

// Cloudflare graph edges, read by `pudl graph export` and the web explorer.
// Targets are resource_ids of collected records, so an edge needs both
// records. basis is "observed": every edge is read from collected records.

// A zone, a tunnel, an Access application and an R2 bucket are in their
// account.
_cloudflareAccountRelations: ["cloudflare_zone", "cloudflare_tunnel", "cloudflare_access_app", "cloudflare_r2_bucket"]
for relation in _cloudflareAccountRelations {
	"cloudflare_graph_\(relation)_account": {
		head: {rel: "graph_edge", args: {type: "in_account", source: "$R", target: "$T", basis: "observed"}}
		body: [
			{rel: relation, args: {resource_id: "$R", account: "$A"}},
			{rel: "cloudflare_account", args: {resource_id: "$T", id: "$A"}},
		]
	}
}

// A DNS record is in its zone.
cloudflare_graph_dns_record_zone: {
	head: {rel: "graph_edge", args: {type: "in_zone", source: "$R", target: "$T", basis: "observed"}}
	body: [
		{rel: "cloudflare_dns_record", args: {resource_id: "$R", zone: "$Z"}},
		{rel: "cloudflare_zone", args: {resource_id: "$T", id: "$Z"}},
	]
}

// A ruleset applies to the requests of its zone.
cloudflare_graph_ruleset_zone: {
	head: {rel: "graph_edge", args: {type: "applies_to", source: "$R", target: "$T", basis: "observed"}}
	body: [
		{rel: "cloudflare_ruleset", args: {resource_id: "$R", zone: "$Z"}},
		{rel: "cloudflare_zone", args: {resource_id: "$T", id: "$Z"}},
	]
}

// A CNAME to <tunnel id>.cfargotunnel.com sends the hostname's requests
// through that tunnel.
cloudflare_graph_dns_record_tunnel: {
	head: {rel: "graph_edge", args: {type: "routes_to", source: "$R", target: "$T", basis: "observed"}}
	body: [
		{rel: "cloudflare_dns_record_tunnel", args: {resource_id: "$R", tunnel: "$I"}},
		{rel: "cloudflare_tunnel", args: {resource_id: "$T", id: "$I"}},
	]
}

// A tunnel route is an ingress rule of its tunnel.
cloudflare_graph_tunnel_route_tunnel: {
	head: {rel: "graph_edge", args: {type: "in_tunnel", source: "$R", target: "$T", basis: "observed"}}
	body: [
		{rel: "cloudflare_tunnel_route", args: {resource_id: "$R", tunnel: "$I"}},
		{rel: "cloudflare_tunnel", args: {resource_id: "$T", id: "$I"}},
	]
}

// A tunnel route serves the requests for the DNS record of its hostname.
// The catch-all route has no hostname, and a wildcard hostname matches
// only a wildcard record.
cloudflare_graph_tunnel_route_dns_record: {
	head: {rel: "graph_edge", args: {type: "serves", source: "$R", target: "$T", basis: "observed"}}
	body: [
		{rel: "cloudflare_tunnel_route", args: {resource_id: "$R", hostname: "$H"}},
		{rel: "cloudflare_dns_record", args: {resource_id: "$T", name: "$H"}},
	]
}

// An R2 bucket is public at each of its enabled domains (r2.dev or
// custom).
cloudflare_graph_r2_bucket_domain: {
	head: {rel: "graph_edge", args: {type: "public_at", source: "$R", target: "$T", basis: "observed"}}
	body: [
		{rel: "cloudflare_r2_bucket", args: {resource_id: "$R", account: "$A", name: "$B"}},
		{rel: "cloudflare_r2_domain", args: {resource_id: "$T", account: "$A", bucket: "$B", enabled: true}},
	]
}

// An Access application applies to the DNS record of its hostname.
cloudflare_graph_access_app_dns_record: {
	head: {rel: "graph_edge", args: {type: "applies_to", source: "$R", target: "$T", basis: "observed"}}
	body: [
		{rel: "cloudflare_access_app", args: {resource_id: "$R", hostname: "$H"}},
		{rel: "cloudflare_dns_record", args: {resource_id: "$T", name: "$H"}},
	]
}

// An A record whose content is the address of an external GCP forwarding
// rule (the GCP pack's gcp_forwarding_rule) routes to it. Internal rules
// are left out: private addresses repeat across networks.
for s in ["EXTERNAL", "EXTERNAL_MANAGED"] {
	"cloudflare_graph_dns_record_gcp_forwarding_rule_\(s)": {
		head: {rel: "graph_edge", args: {type: "routes_to", source: "$R", target: "$T", basis: "observed"}}
		body: [
			{rel: "cloudflare_dns_record", args: {resource_id: "$R", type: "A", content: "$IP"}},
			{rel: "gcp_forwarding_rule", args: {resource_id: "$T", ip: "$IP", scheme: s}},
		]
	}
}

// An A record whose content is a reserved external GCP address (the GCP
// pack's gcp_address) routes to it. The address's own edges show what
// uses it.
cloudflare_graph_dns_record_gcp_address: {
	head: {rel: "graph_edge", args: {type: "routes_to", source: "$R", target: "$T", basis: "observed"}}
	body: [
		{rel: "cloudflare_dns_record", args: {resource_id: "$R", type: "A", content: "$IP"}},
		{rel: "gcp_address", args: {resource_id: "$T", ip: "$IP", type: "EXTERNAL"}},
	]
}

// Graph vocabulary for this pack (facts: rules with no body). in_account,
// applies_to and routes_to are pudl built-ins.
graph_provider_cloudflare:     {head: {rel: "graph_provider", args: {provider: "cloudflare", label: "Cloudflare"}}}
graph_account_type_cloudflare: {head: {rel: "graph_account_type", args: {provider: "cloudflare", type: "cloudflare.account"}}}
graph_edge_type_in_zone: {head: {rel: "graph_edge_type", args: {type: "in_zone", category: "containment",
	label: "in zone", meaning: "A DNS record that this zone publishes."}}}
graph_edge_type_in_tunnel: {head: {rel: "graph_edge_type", args: {type: "in_tunnel", category: "containment",
	label: "in tunnel", meaning: "An ingress rule of this tunnel's configuration."}}}
graph_edge_type_serves: {head: {rel: "graph_edge_type", args: {type: "serves", category: "dependency",
	label: "serves", meaning: "A tunnel ingress rule sends the requests for this record's hostname to its origin service."}}}
graph_edge_type_public_at: {head: {rel: "graph_edge_type", args: {type: "public_at", category: "security",
	label: "public at", meaning: "Anyone can read the bucket's objects at this domain. Says nothing about which objects exist."}}}

// cloudflare.zone — a zone by its ID: the zone's record and its settings
// record are one node.
same_resource_kind_cloudflare_zone: {
	head: {rel: "same_resource_kind", args: {kind: "cloudflare.zone", label: "Cloudflare zone",
		meaning: "A Cloudflare zone, keyed by its ID."}}
}
