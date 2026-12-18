# Argo CD pack: destination by name through cluster Secrets (2026-12-18)

Builds `pudl-avqx.9`, from `docs/design/2026-11-13-argocd-pack.md`
section 6. An Application whose `spec.destination.name` names a cluster now
has a target host and a `deploys_to` edge. This covers the Applications an
ApplicationSet's clusters generator writes with `name: '{{name}}'`.

## Allow list

Argo CD keeps each cluster in a Secret labelled
`argocd.argoproj.io/secret-type: cluster`. Its `config` key holds the
credentials. The collector keeps `data.name` and `data.server` only:

1. kubectl prints the Secrets through a go-template. The template writes
   the namespace, the secret-type label and the two base64 values, and
   nothing else. The credentials never reach pudl's run output file.
2. The CUE transform keeps cluster Secrets in `_argocdNamespaces` only. It
   decodes the two values, drops any userinfo from the server, and writes
   one record. A Secret without a decodable name or server is dropped.

The fixture collector reads full Secret Lists with `cat`, so the same
transform is also tested against Secrets that carry `config` and other
keys.

## Public surface

| Item | What |
| --- | --- |
| `argocd.#Cluster` (`schema/argocd/cluster.cue`) | `cluster` (where Argo CD runs; set by the run), `name`, `server`, `serverHost` (absent for the in-cluster server). Identity `cluster`, `name`. `graph: member_only: true`: no node |
| `argocd-clusters` | Live collector: `kubectl get secrets -n <ns> -l argocd.argoproj.io/secret-type=cluster -o go-template=...` per namespace in `_argocdNamespaces` (`-A` when empty), on the current context's cluster |
| `argocd-fixture-clusters` | Reads `populators/argocd/clusters.json` and `clusters-hostile.json` |
| `argocd_cluster_secret(resource_id, cluster, name, server)` | Fact of each cluster record |
| `argocd_cluster_secret_host(resource_id, host)` | The server's host, unless it is the in-cluster server |
| `argocd_named_cluster(cluster, name, host)` | Rule: the host a name means to the Argo CD in `cluster`; the in-cluster server means `cluster` |
| `argocd_app_target_host_name` | Third rule of `argocd_app_target_host`: the Application's `cluster` and destination name joined on `argocd_named_cluster` |

The shared test `fakeKubectl` answers `get secrets` from the file that
`ARGOCD_SECRETS` names.

## Tests

`cmd/argocd_pack_cluster_test.go`:

- `TestArgoCDPackFixtureClusters`: the records and `argocd_named_cluster`,
  with a repository Secret, an unlabelled Secret, an undecodable name and
  another namespace dropped.
- `TestArgoCDPackClusterSecretsKeepNameAndServer`: each record has only
  `cluster`, `name`, `server` and `serverHost`. No other data value, base64
  or decoded, and no planted value is stored under the workspace.
- `TestArgoCDPackDestinationByName`: `edge-proxy` deploys to
  `prod-private` by name.
- `TestArgoCDPackLiveClusters`: the live argv, and the go-template rendered
  over the fixtures with Go's text/template (as kubectl does). The output
  is valid JSON without credentials, and gives the same records.

## Limits

- Argo CD's built-in `in-cluster` name has no Secret by default, so a
  destination named `in-cluster` resolves only when a Secret names it.
- A cluster Secret without `data.name` is dropped.
