package rules

// Rows for the pulumi-import export (schema/pudl/exports/pulumi_import.cue).
// See docs/design/2026-12-02-iac-import-plan.md, sections 5 and 6.

// iac_stack_hint — a stack to propose as the owner of a resource: the stack
// that manages the resource's container. A live pack derives
// iac_container(resource_id, container, via) from its graph edges, and via
// names the edge type. A resource has zero, one or several hints. pudl does
// not decide which stack must own a resource.
iac_stack_hint_pulumi: {
	head: {rel: "iac_stack_hint", args: {resource_id: "$R", stack: "$S", via: "$V"}}
	body: [
		{rel: "iac_container", args: {resource_id: "$R", container: "$C", via: "$V"}},
		{rel: "iac_managed", args: {resource_id: "$C", tool: "pulumi", stack: "$S"}},
	]
}

// pulumi_import_row — one iac_unmanaged row for each stack hint and each
// stack that reads the resource. stack and via are "" for a resource with no
// hint. read_by is "" for a resource that no stack reads. So the constraint
// stack=<name> selects the resources with that hint, and stack= selects the
// resources with no hint. The four rules cover hint or no hint, and read or
// not read.
pulumi_import_row_hint_read: {
	head: {rel: "pulumi_import_row", args: {resource_id: "$R", schema: "$S", kind: "$K", key: "$V", stack: "$H", via: "$Via", read_by: "$B"}}
	body: [
		{rel: "iac_unmanaged", args: {resource_id: "$R", schema: "$S", kind: "$K", key: "$V"}},
		{rel: "iac_stack_hint", args: {resource_id: "$R", stack: "$H", via: "$Via"}},
		{rel: "iac_read_by", args: {resource_id: "$R", tool: "pulumi", stack: "$B"}},
	]
}

pulumi_import_row_hint: {
	head: {rel: "pulumi_import_row", args: {resource_id: "$R", schema: "$S", kind: "$K", key: "$V", stack: "$H", via: "$Via", read_by: ""}}
	body: [
		{rel: "iac_unmanaged", args: {resource_id: "$R", schema: "$S", kind: "$K", key: "$V"}},
		{rel: "iac_stack_hint", args: {resource_id: "$R", stack: "$H", via: "$Via"}},
		{not: {rel: "iac_read_by", args: {resource_id: "$R"}}},
	]
}

pulumi_import_row_read: {
	head: {rel: "pulumi_import_row", args: {resource_id: "$R", schema: "$S", kind: "$K", key: "$V", stack: "", via: "", read_by: "$B"}}
	body: [
		{rel: "iac_unmanaged", args: {resource_id: "$R", schema: "$S", kind: "$K", key: "$V"}},
		{not: {rel: "iac_stack_hint", args: {resource_id: "$R"}}},
		{rel: "iac_read_by", args: {resource_id: "$R", tool: "pulumi", stack: "$B"}},
	]
}

pulumi_import_row_plain: {
	head: {rel: "pulumi_import_row", args: {resource_id: "$R", schema: "$S", kind: "$K", key: "$V", stack: "", via: "", read_by: ""}}
	body: [
		{rel: "iac_unmanaged", args: {resource_id: "$R", schema: "$S", kind: "$K", key: "$V"}},
		{not: {rel: "iac_stack_hint", args: {resource_id: "$R"}}},
		{not: {rel: "iac_read_by", args: {resource_id: "$R"}}},
	]
}
