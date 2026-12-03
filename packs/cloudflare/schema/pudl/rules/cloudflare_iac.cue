package rules

// IaC links for the Cloudflare pack. An IaC pack (the Pulumi pack) reads
// these relations to tell which Cloudflare resources a stack manages, and
// to write an import file for the others. See
// docs/design/2026-12-02-iac-import-plan.md, section 7.

// cloudflare.resource — a Cloudflare resource by its own ID. The schemas
// of zones, DNS records, rulesets, tunnels and Access applications declare
// the key. The Pulumi pack declares the same fact, so either pack alone
// passes doctor.
same_resource_kind_cloudflare_resource: {
	head: {rel: "same_resource_kind", args: {kind: "cloudflare.resource", label: "Cloudflare resource",
		meaning: "A Cloudflare zone, DNS record, ruleset, tunnel or Access application, keyed by its ID."}}
}

// iac_import_detail(resource_id, parent, name, qualifier) — what an import
// entry needs and the link key does not hold. parent is the ID of the zone
// or account that the resource is in: a provider's import ID starts with
// it. name and qualifier make a readable resource name: a DNS record is
// its name and its type, a ruleset is its zone's name and its phase.
// qualifier is "" for a type that needs none.
cloudflare_iac_detail_zone: {
	head: {rel: "iac_import_detail", args: {resource_id: "$R", parent: "$A", name: "$N", qualifier: ""}}
	body: [{rel: "cloudflare_zone", args: {resource_id: "$R", account: "$A", name: "$N"}}]
}

cloudflare_iac_detail_dns_record: {
	head: {rel: "iac_import_detail", args: {resource_id: "$R", parent: "$Z", name: "$N", qualifier: "$T"}}
	body: [{rel: "cloudflare_dns_record", args: {resource_id: "$R", zone: "$Z", name: "$N", type: "$T"}}]
}

cloudflare_iac_detail_ruleset: {
	head: {rel: "iac_import_detail", args: {resource_id: "$R", parent: "$Z", name: "$N", qualifier: "$P"}}
	body: [
		{rel: "cloudflare_ruleset", args: {resource_id: "$R", zone: "$Z", phase: "$P"}},
		{rel: "cloudflare_zone", args: {id: "$Z", name: "$N"}},
	]
}

cloudflare_iac_detail_tunnel: {
	head: {rel: "iac_import_detail", args: {resource_id: "$R", parent: "$A", name: "$N", qualifier: ""}}
	body: [{rel: "cloudflare_tunnel", args: {resource_id: "$R", account: "$A", name: "$N"}}]
}

cloudflare_iac_detail_access_app: {
	head: {rel: "iac_import_detail", args: {resource_id: "$R", parent: "$A", name: "$N", qualifier: ""}}
	body: [{rel: "cloudflare_access_app", args: {resource_id: "$R", account: "$A", name: "$N"}}]
}
