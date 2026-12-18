package models

import (
	"encoding/base64"

	sm "pudl.schemas/pudl/systemmodel@v0"
)

// Cluster Secrets (docs/design/2026-11-13-argocd-pack.md, section 6, in the
// PUDL source). Argo CD keeps each cluster it deploys to in a Secret
// labelled argocd.argoproj.io/secret-type: cluster. Its data holds the
// cluster's name and server, and config with the credentials. The
// collectors keep data.name and data.server and nothing else, so a
// destination given by name resolves to a cluster.
//
//   argocd-clusters           records the cluster Secrets of the cluster of
//                             kubectl's current context;
//   argocd-fixture-clusters   reads the bundled fixtures in
//                             .pudl/populators/argocd.

// The label of Argo CD's cluster Secrets.
_argocdSecretTypeLabel: "argocd.argoproj.io/secret-type"

// _argocdClusterSecretTemplate is the kubectl go-template the live
// collector prints Secrets with: a List whose items have the namespace,
// the secret-type label and the base64 data.name and data.server. kubectl
// writes nothing else, so the credentials never reach pudl. Base64, label
// values and namespaces need no JSON escaping.
_argocdClusterSecretTemplate: """
	{"items":[{{range $i, $s := .items}}{{if $i}},{{end}}{"metadata":{"namespace":"{{$s.metadata.namespace}}","labels":{"\(_argocdSecretTypeLabel)":"{{with $s.metadata.labels}}{{index . "\(_argocdSecretTypeLabel)"}}{{end}}"}},"data":{"name":"{{with $s.data}}{{.name}}{{end}}","server":"{{with $s.data}}{{.server}}{{end}}"}}{{end}}]}
	"""

// _argocdClusterGet lists the cluster Secrets in one namespace, or in every
// namespace when _namespace is "", with _argocdClusterSecretTemplate.
_argocdClusterGet: {
	_namespace: string
	argv: [
		"kubectl", "get", "secrets",
		if _namespace == "" {"-A"},
		if _namespace != "" {"-n"},
		if _namespace != "" {_namespace},
		"-l", "\(_argocdSecretTypeLabel)=cluster",
		"-o", "go-template=\(_argocdClusterSecretTemplate)",
	]
}

// The namespaces the live collector reads: those _argocdNamespaces names
// (argocd_settings.cue), or every namespace when it is empty. Listing
// Secrets in Argo CD's namespace alone needs less access.
_argocdClusterNamespaces: [if len(_argocdNamespaces) == 0 {[""]}, _argocdNamespaces][0]

// _argocdSecretValue is the value of data key _key, base64-decoded, or ""
// when the key is absent or its value is not base64.
_argocdSecretValue: {
	_data: _
	_key:  string
	let raw = *_data[_key] | ""
	let decoded = base64.Decode(null, raw)
	out: [if decoded != _|_ {"\(decoded)"}, ""][0]
}

// _argocdClusterSecret is one argocd.#Cluster record from a Secret, or
// null when the Secret is not a cluster Secret or lacks a name or a
// server. cluster is set by the run.
_argocdClusterSecret: {
	_in: _
	let s = _in
	let data = *s.data | {}
	let label = *s.metadata.labels[_argocdSecretTypeLabel] | ""
	let name = (_argocdSecretValue & {_data: data, _key: "name"}).out
	let server = (_argocdRepoURL & {_url: (_argocdSecretValue & {_data: data, _key: "server"}).out}).out
	out: [
		if label == "cluster" && name != "" && server != "" {
			"name":   name
			"server": server
			if server != _argocdInClusterServer {serverHost: (_argocdHost & {_server: server}).out}
		},
		null,
	][0]
}

// _argocdClusterListTransform unwraps a List of Secrets and keeps one
// record per cluster Secret in a namespace _argocdKept keeps.
_argocdClusterListTransform: {
	in: _
	out: [
		for item in in.items
		if (_argocdKept & {_ns: item.metadata.namespace}).ok
		let c = (_argocdClusterSecret & {_in: item}).out
		if c != null {c},
	]
}

#ArgoCDClusters: sm.#SystemModel & {
	name: "argocd-clusters"
	observation: {scope: "argocd/clusters", complete: false}
	populate: sm.#CommandObserve & {
		schema: "argocd.#Cluster"
		each:   _k8sClusterEach
		runs: [for ns in _argocdClusterNamespaces {
			argv: (_argocdClusterGet & {_namespace: ns}).argv
			set: cluster: "{{item}}"
			transform: _argocdClusterListTransform
		}]
	}
}

#ArgoCDFixtureClusters: sm.#SystemModel & {
	name: "argocd-fixture-clusters"
	observation: {scope: "fixture/argocd/clusters", complete: true}
	populate: sm.#CommandObserve & {
		schema: "argocd.#Cluster"
		runs: [for f in ["clusters", "clusters-hostile"] {
			argv: ["cat", "../../populators/argocd/\(f).json"]
			set: cluster: _argocdFixtureCluster
			transform: _argocdClusterListTransform
		}]
	}
}
