package rules

// Shared identity across schemas: records of different schemas that describe
// one real resource are linked, never merged. See
// docs/design/2026-11-05-shared-identity-across-schemas.md.
//
//	same_resource_kind(kind, label, meaning)  an identity kind (facts below; packs add their own)
//	same_resource_key(kind, key, resource_id) projected from a schema's _pudl.same_resource
//	same_resource(a, b, kind)                 a and b represent one resource of kind
//
// same_resource also has a = b rows (datalog has no variable inequality);
// consumers drop them. Packs may derive same_resource with their own rules
// when a key needs a join, for example objects linked through their linked
// clusters.

// Kinds that mean the same thing for every provider.
same_resource_kind_k8s_cluster: {
	head: {rel: "same_resource_kind", args: {kind: "k8s.cluster", label: "Kubernetes cluster",
		meaning: "A Kubernetes cluster, keyed by its API server host."}}
}

same_resource_kind_k8s_object: {
	head: {rel: "same_resource_kind", args: {kind: "k8s.object", label: "Kubernetes object",
		meaning: "A Kubernetes object, keyed by its linked cluster, namespace, group, kind and name."}}
}

// A git repository's key is its normalized URL, so records of one
// repository from different packs (an Argo CD source, an image's source
// label) are one node. See docs/design/2026-11-13-argocd-pack.md, decision 7.
same_resource_kind_git_repo: {
	head: {rel: "same_resource_kind", args: {kind: "git.repo", label: "Git repository",
		meaning: "A git repository, keyed by its normalized URL: no userinfo; ssh and scp forms as https without a port; lower-case host without a default port; no query, fragment, trailing slash or .git."}}
}

// A cloud VM: a Kubernetes Node names its VM in spec.providerID, so a node
// and its GCE instance or EC2 instance are one node. GCE keys are project,
// zone and name; EC2 keys are zone and instance_id, so the two never collide.
same_resource_kind_cloud_vm: {
	head: {rel: "same_resource_kind", args: {kind: "cloud.vm", label: "Cloud VM",
		meaning: "A cloud virtual machine, keyed by its GCE project, zone and name, or by its EC2 availability zone and instance ID."}}
}

// Resources holding an equal key of one kind are the same resource.
same_resource_by_key: {
	head: {rel: "same_resource", args: {a: "$A", b: "$B", kind: "$K"}}
	body: [
		{rel: "same_resource_key", args: {kind: "$K", key: "$V", resource_id: "$A"}},
		{rel: "same_resource_key", args: {kind: "$K", key: "$V", resource_id: "$B"}},
	]
}
