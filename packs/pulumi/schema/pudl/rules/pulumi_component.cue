package rules

// Component shapes: what a component type holds, read from the instances in
// collected stack state. The pulumi-import-new-components export
// (schema/pudl/exports/pulumi_import_new_components.cue) places unmanaged
// resources under a new instance of a shape. See
// docs/design/2026-12-02-iac-import-plan.md, section 6.
//
// The name pattern of a child is <component name><suffix>, with a suffix
// that is not empty (pulumi_resource name_suffix). No other pattern is
// read: an instance with a child of another name has no pattern, and it
// gives no shape.

// pulumi_component — a component instance: custom: false, below the stack's
// root resource (depth 0).
pulumi_component: {
	head: {rel: "pulumi_component", args: {urn: "$U", stack: "$S", type: "$T", name: "$N"}}
	body: [{rel: "pulumi_resource", args: {urn: "$U", stack: "$S", type: "$T", name: "$N", custom: false, depth: ">0"}}]
}

// pulumi_component_no_pattern — an instance that gives no shape. Either a
// child that the stack manages has a name outside the pattern, or a child
// is a component itself. A child that the stack only reads (external) does
// not count: an import does not hold it.
pulumi_component_no_pattern_name: {
	head: {rel: "pulumi_component_no_pattern", args: {urn: "$C", reason: "child-name"}}
	body: [
		{rel: "pulumi_component", args: {urn: "$C"}},
		{rel: "pulumi_resource", args: {parent: "$C", has_parent: true, custom: true, external: false, has_name_suffix: false}},
	]
}

pulumi_component_no_pattern_nested: {
	head: {rel: "pulumi_component_no_pattern", args: {urn: "$C", reason: "child-component"}}
	body: [
		{rel: "pulumi_component", args: {urn: "$C"}},
		{rel: "pulumi_resource", args: {parent: "$C", has_parent: true, custom: false}},
	]
}

// pulumi_component_child — one child of an instance that has a pattern: the
// child's type and the suffix of its name. An instance with no child has no
// row.
pulumi_component_child: {
	head: {rel: "pulumi_component_child", args: {component: "$C", stack: "$S", type: "$T", child_type: "$CT", suffix: "$X"}}
	body: [
		{rel: "pulumi_component", args: {urn: "$C", stack: "$S", type: "$T"}},
		{rel: "pulumi_resource", args: {parent: "$C", has_parent: true, custom: true, external: false, type: "$CT", name_suffix: "$X"}},
		{not: {rel: "pulumi_component_no_pattern", args: {urn: "$C"}}},
	]
}

// pulumi_component_differs — instance a holds a child that instance b of the
// same type and stack does not hold.
pulumi_component_differs: {
	head: {rel: "pulumi_component_differs", args: {a: "$A", b: "$B"}}
	body: [
		{rel: "pulumi_component_child", args: {component: "$A", stack: "$S", type: "$T", child_type: "$CT", suffix: "$X"}},
		{rel: "pulumi_component_child", args: {component: "$B", stack: "$S", type: "$T"}},
		{not: {rel: "pulumi_component_child", args: {component: "$B", child_type: "$CT", suffix: "$X"}}},
	]
}

// pulumi_component_same_shape — two instances of one type and stack with
// the same set of children. Each instance is a row with itself.
pulumi_component_same_shape: {
	head: {rel: "pulumi_component_same_shape", args: {a: "$A", b: "$B"}}
	body: [
		{rel: "pulumi_component_child", args: {component: "$A", stack: "$S", type: "$T"}},
		{rel: "pulumi_component_child", args: {component: "$B", stack: "$S", type: "$T"}},
		{not: {rel: "pulumi_component_differs", args: {a: "$A", b: "$B"}}},
		{not: {rel: "pulumi_component_differs", args: {a: "$B", b: "$A"}}},
	]
}

// pulumi_component_shape_of — the shape of an instance. A shape is named by
// the least URN of its instances.
pulumi_component_shape_of: {
	head: {rel: "pulumi_component_shape_of", args: {component: "$A", shape: "min($B)"}}
	body: [{rel: "pulumi_component_same_shape", args: {a: "$A", b: "$B"}}]
}

pulumi_component_shape_instances: {
	head: {rel: "pulumi_component_shape_instances", args: {shape: "$S", instances: "count($A)"}}
	body: [{rel: "pulumi_component_shape_of", args: {component: "$A", shape: "$S"}}]
}

// pulumi_component_shape — one row per child of a shape: the component
// type, the child's type and the suffix of the child's name. Each distinct
// set of children seen in a stack is a shape of its own. instances counts
// the instances with that set. confidence is "low" for a shape seen in one
// instance only: one instance does not show which part of a name is fixed.
pulumi_component_shape_low: {
	head: {rel: "pulumi_component_shape", args: {shape: "$S", stack: "$K", type: "$T", child_type: "$CT", suffix: "$X", instances: 1, confidence: "low"}}
	body: [
		{rel: "pulumi_component_shape_instances", args: {shape: "$S", instances: 1}},
		{rel: "pulumi_component_child", args: {component: "$S", stack: "$K", type: "$T", child_type: "$CT", suffix: "$X"}},
	]
}

pulumi_component_shape_seen: {
	head: {rel: "pulumi_component_shape", args: {shape: "$S", stack: "$K", type: "$T", child_type: "$CT", suffix: "$X", instances: "$N", confidence: "seen"}}
	body: [
		{rel: "pulumi_component_shape_instances", args: {shape: "$S", instances: "$N"}},
		{rel: "pulumi_component_shape_instances", args: {shape: "$S", instances: ">1"}},
		{rel: "pulumi_component_child", args: {component: "$S", stack: "$K", type: "$T", child_type: "$CT", suffix: "$X"}},
	]
}
