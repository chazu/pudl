# Argo CD pack: API collectors on the same schemas (2026-12-18)

Builds `pudl-avqx.10`, from `docs/design/2026-11-13-argocd-pack.md`
section 1. Two `#HTTPObserve` collectors read Applications and
ApplicationSets from the Argo CD API. They use the kubectl collectors'
allow-list transforms and schemas, so a record from either source is the
same record.

## How it works

1. The guard sends GET `/api/v1/session/userinfo` and GET
   `/api/v1/account/can-i/applications/{update,delete,sync}/*/*`. It passes
   only when the account is `_argocdAPIAccount` and all three answers are
   `no`. The design names `*`. The collectors ask for `*/*`, because an
   Application object is `<project>/<name>`, and a policy for `*/*` does
   not match the object `*`.
2. Each collector sends one GET to the list endpoint. The transform reads
   `items` (missing or null means no items), adds the `apiVersion` and
   `kind` that the API omits, keeps the `_argocdNamespaces` filter, and
   shapes each item with `_argocdApplication` or `_argocdApplicationSet`.
3. The run sets `cluster` to `_argocdAPICluster`, so the identity
   `[cluster, metadata.namespace, metadata.name]` matches the kubectl
   record of the same object.

The token is read from `PUDL_ARGOCD_TOKEN` only. It is never a setting and
is never stored.

## Public surface

| Item | What |
| --- | --- |
| `argocd-api-applications` | `GET /api/v1/applications`, schema `argocd.#Application`, scope `argocd-api/applications`, `complete: false` |
| `argocd-api-applicationsets` | `GET /api/v1/applicationsets`, schema `argocd.#ApplicationSet`, scope `argocd-api/applicationsets`, `complete: false` |
| `_argocdAPI` | Setting, no default: the API server origin (`https://host[:port]`) |
| `_argocdAPIAccount` | Setting, no default: the local account of the token |
| `_argocdAPICluster` | Setting, no default: the API server host of the cluster Argo CD runs in |
| `_argocdAPIGuard`, `_argocdAPIListTransform` | `schema/models/argocd_api.cue` |

## Tests

`cmd/argocd_pack_api_test.go`:

- `TestArgoCDPackAPISameRecords` serves the kubectl fixtures (normal and
  hostile) as API list responses, without `apiVersion` and `kind`, from a
  fake TLS server. Each API collector gives the same records as the
  fixture collector of the same kind. Only the guard and list requests are
  sent. An empty list (no `items`, or null) gives no records.
- `TestArgoCDPackAPIGuard` refuses another account, a session that is not
  logged in, and an account that may update, delete or sync. Nothing is
  sent after the guard. Without the token, nothing is sent at all.
- `TestArgoCDPackAPINeedsSettings`: without the settings, the models do
  not load.
