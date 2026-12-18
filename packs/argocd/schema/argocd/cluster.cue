package argocd

// A cluster Argo CD deploys to, from one of its cluster Secrets (label
// argocd.argoproj.io/secret-type: cluster) in Argo CD's namespace. It maps
// the name an Application's destination can give (spec.destination.name)
// to the cluster's server URL (docs/design/2026-11-13-argocd-pack.md,
// section 6, in the PUDL source).
//
// The collector (schema/models/argocd_clusters.cue) keeps the Secret's
// data.name and data.server, base64-decoded, and nothing else: not the
// config key with the credentials, not the other data keys, not the
// metadata. server loses any userinfo. serverHost is the server URL's host
// (scheme, a :443 port and a trailing slash removed) unless it is the
// in-cluster server.
//
// cluster is the host of the cluster the record was collected from, where
// Argo CD runs. A name means a cluster only to the Argo CD that holds the
// Secret, so cluster and name are the identity.
//
// The record draws no graph node: it describes a cluster that the
// Kubernetes and GCP packs' records stand for.
#Cluster: {
	_pudl: {
		schema_type:   "base"
		resource_type: "argocd.cluster"
		identity_fields: ["cluster", "name"]
		review: status: "draft"
		graph: member_only: true
		facts: {
			argocd_cluster_secret: args: {
				cluster: "cluster"
				name:    "name"
				server:  "server"
			}
			// The server's host, when it is not the in-cluster server.
			argocd_cluster_secret_host: args: host: {path: "serverHost", rewrite: _argocdPresent}
		}
	}
	cluster:     string & !=""
	name:        string & !=""
	server:      string & !=""
	serverHost?: string & !=""
}
