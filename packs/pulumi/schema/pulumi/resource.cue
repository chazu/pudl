package pulumi

// One resource of a Pulumi stack's state, from GET
// /api/stacks/<org>/<project>/<stack>/export (deployment.resources). State
// holds secrets that Pulumi does not mark as secret, so the collector's
// transform keeps only these fields: no inputs, no outputs other than the
// identity values in live, no propertyDependencies and no initErrors.
// Components (custom: false) are kept for their place in the parent chain.
#Resource: {
	_pudl: {
		schema_type:   "base"
		resource_type: "pulumi.resource"
		identity_fields: ["urn"]
		review: status: "draft"
		// No node of its own: a state resource draws only as a
		// representation of the live resource it links to (below).
		graph: member_only: true
		graph: display: {code: "PUL", label: "Pulumi resource", class: "logical"}
		// The real resource this state resource stands for: a Kubernetes
		// object by its UID, a GCP resource by its relative name
		// (live.name, built from id for the types the collector knows), or
		// a Cloudflare resource by its ID (live.cloudflare.id).
		same_resource: [
			{kind: "k8s.object", key: uid: "live.metadata.uid"},
			{kind: "gcp.resource", key: name: "live.name"},
			{kind: "cloudflare.resource", key: id: "live.cloudflare.id"},
		]
		// A root resource has no parent: rules match has_parent: true
		// before they join on parent, which reads as null otherwise.
		facts: pulumi_resource: args: {
			urn:        "urn"
			stack:      "stack"
			type:       "type"
			name:       "name"
			depth:      "depth"
			custom:     "custom"
			external:   "external"
			parent:     "parent"
			has_parent: {exists: "parent"}
			// The component shape rules read the name pattern of a child.
			name_suffix:     "nameSuffix"
			has_name_suffix: {exists: "nameSuffix"}
		}
	}
	// urn:pulumi:<stack>::<project>::<type chain>::<name>
	urn: =~"^urn:pulumi:"
	// <org>/<project>/<stack>
	stack: =~"^[^/]+/[^/]+/[^/]+$"
	type:  string
	// The URN's last segment, and how many types its type chain holds: the
	// stack's root resource is 0, a resource directly under it 1, one
	// inside a component 2.
	name:  string
	depth: int & >=0
	// The provider's ID of the real resource; components have none.
	id?: string
	// false for a component, which only groups other resources.
	custom: bool
	// true for a resource Pulumi reads but does not manage (a `get`).
	external: bool
	protect?: bool
	parent?:  string
	// The name after the parent's name ("-subnet" for east-subnet under
	// east). Absent when the name does not start with the parent's name,
	// or is equal to it.
	nameSuffix?: !=""
	dependencies?: [...string]
	created?:        string
	modified?:       string
	sourcePosition?: string
	// The provider resource's URN, without its ID.
	provider?: string
	// Identity values of the real resource, kept only as plain strings.
	live?: {
		// kubernetes:* types.
		metadata?: {
			uid?:       string
			name?:      string
			namespace?: string
		}
		// gcp:* types: the relative resource name, projects/P/....
		name?: =~"^(projects|b)/"
		// cloudflare:* types the collector knows: the resource's own ID.
		cloudflare?: id?: !=""
	}
}
