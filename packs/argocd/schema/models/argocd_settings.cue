package models

// Argo CD pack settings. Override them in another file of package models,
// e.g. .pudl/schema/settings.cue. The image parameter allow list is a
// schema setting: see .pudl/schema/argocd/redaction.cue.

// The namespaces whose Applications and ApplicationSets the collectors
// keep. The collectors list every namespace (Argo CD can watch
// Applications in any namespace); this filters what they store. An empty
// list keeps every namespace:
//
//	_argocdNamespaces: []
_argocdNamespaces: [...string] | *["argocd"]

// ---- API collector settings (argocd_api.cue). They have no default:
// argocd-api-applications and argocd-api-applicationsets refuse to run
// until you set all three, e.g. in .pudl/schema/settings.cue:
//
//	_argocdAPI:        "https://argocd.example.com"
//	_argocdAPIAccount: "pudl"
//	_argocdAPICluster: "203.0.113.10"
//
// The token is never a setting: pudl reads it from PUDL_ARGOCD_TOKEN.

// The Argo CD API server origin. pudl sends the token there and nowhere
// else.
_argocdAPI: =~"^https://[^/?#@]+$"

// The Argo CD local account whose API key is in PUDL_ARGOCD_TOKEN. The
// guard refuses a token of any other account.
_argocdAPIAccount: =~"^[A-Za-z0-9][A-Za-z0-9._-]*$"

// The cluster Argo CD runs in: its API server host, as the Kubernetes
// pack's cluster record names it. Every API record gets it as cluster, so
// a record unifies with the kubectl record of the same object.
_argocdAPICluster: string & !=""
