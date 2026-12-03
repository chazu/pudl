package rules

// IaC coverage: which live resources a Pulumi stack manages. Each live
// record is in one of three states:
//
//	managed    its same_resource group holds a pulumi_managed resource
//	unmanaged  its kind can link, and no managed resource is in its group
//	unknown    its kind cannot link yet: pudl makes no claim, and the
//	           record is in none of the relations below
//
// The relation names are tool-neutral. This pack supplies the Pulumi rules.
// A live pack or the workspace adds iac_exempt rules. See
// docs/design/2026-12-02-iac-import-plan.md, sections 2 and 3.

// iac_link_kind — a same_resource kind whose key this pack derives for the
// state resources of every type that carries the key on the live side. For
// gcp.resource that list is _pulumiGCPName (models/pulumi_pack.cue). A pack
// test holds it equal to the GCP pack's schemas that declare the key.
// k8s.object is not listed, so every Kubernetes record is unknown. For
// cloudflare.resource the list is _pulumiCloudflareIDTypes, held equal to
// the Cloudflare pack's schemas by the same test.
iac_link_kind_gcp_resource: {
	head: {rel: "iac_link_kind", args: {kind: "gcp.resource", tool: "pulumi"}}
}

iac_link_kind_cloudflare_resource: {
	head: {rel: "iac_link_kind", args: {kind: "cloudflare.resource", tool: "pulumi"}}
}

// iac_linkable — a record that holds a key of a listed kind. State
// resources hold such keys too, so they are rows here.
iac_linkable: {
	head: {rel: "iac_linkable", args: {resource_id: "$R", schema: "$S", kind: "$K", key: "$V"}}
	body: [
		{rel: "iac_link_kind", args: {kind: "$K"}},
		{rel: "same_resource_key", args: {entry_id: "$E", resource_id: "$R", kind: "$K", key: "$V"}},
		{rel: "catalog_entry", args: {id: "$E", schema: "$S"}},
	]
}

// iac_managed — a live record that a stack manages: a pulumi_managed
// resource (custom and not external) shares its key of a listed kind.
// same_resource also has a = b rows, so the rule drops state resources.
iac_managed_pulumi: {
	head: {rel: "iac_managed", args: {resource_id: "$R", tool: "pulumi", stack: "$S", urn: "$U"}}
	body: [
		{rel: "iac_link_kind", args: {kind: "$K", tool: "pulumi"}},
		{rel: "same_resource", args: {a: "$R", b: "$P", kind: "$K"}},
		{rel: "pulumi_resource", args: {resource_id: "$P", urn: "$U", stack: "$S", custom: true, external: false}},
		{not: {rel: "pulumi_resource", args: {resource_id: "$R"}}},
	]
}

// iac_read_by — a live record that a stack reads with a get function
// (external: true) and does not manage. If no other stack manages the
// record, it stays unmanaged. An import into a stack that reads it also
// needs a code change: the get call must become a normal declaration.
iac_read_by_pulumi: {
	head: {rel: "iac_read_by", args: {resource_id: "$R", tool: "pulumi", stack: "$S", urn: "$U"}}
	body: [
		{rel: "iac_link_kind", args: {kind: "$K", tool: "pulumi"}},
		{rel: "same_resource", args: {a: "$R", b: "$P", kind: "$K"}},
		{rel: "pulumi_resource", args: {resource_id: "$P", urn: "$U", stack: "$S", external: true}},
		{not: {rel: "pulumi_resource", args: {resource_id: "$R"}}},
	]
}

// iac_unmanaged — a live record that can link, that no stack manages and
// that no iac_exempt rule covers. iac_exempt(resource_id, reason) rules
// live in the live packs and in the workspace.
iac_unmanaged: {
	head: {rel: "iac_unmanaged", args: {resource_id: "$R", schema: "$S", kind: "$K", key: "$V"}}
	body: [
		{rel: "iac_linkable", args: {resource_id: "$R", schema: "$S", kind: "$K", key: "$V"}},
		{not: {rel: "iac_managed", args: {resource_id: "$R"}}},
		{not: {rel: "iac_exempt", args: {resource_id: "$R"}}},
		{not: {rel: "pulumi_resource", args: {resource_id: "$R"}}},
	]
}

// iac_unmanaged_read_by — the note for an unmanaged record: each stack that
// reads it.
iac_unmanaged_read_by: {
	head: {rel: "iac_unmanaged_read_by", args: {resource_id: "$R", tool: "$T", stack: "$S", urn: "$U"}}
	body: [
		{rel: "iac_unmanaged", args: {resource_id: "$R"}},
		{rel: "iac_read_by", args: {resource_id: "$R", tool: "$T", stack: "$S", urn: "$U"}},
	]
}
