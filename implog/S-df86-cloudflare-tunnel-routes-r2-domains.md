# Cloudflare pack: tunnel routes and R2 public domains

**Date**: 2026-12-18
**Type**: Feature (tracker task pudl-2nnb)
**Status**: Complete

## Summary

The Cloudflare pack now collects the ingress rules (routes) of each
Cloudflare Tunnel and the public domains of each R2 bucket. Both need one
request per tunnel or bucket under each account, so `#HTTPObserve` got a
second level of enumeration, `each.sub`.

### `each.sub` in `#HTTPObserve`

`each.sub` has `get` (which must use `{{item}}`), `list`, `item`, `page`,
`empty_status` and `empty_check`. For every input, pudl lists its
sub-inputs, then sends every run once per sub-input, with `{{sub}}`
replaced in `get` and in `set`. A run must use `{{sub}}` exactly when
there is an `each.sub`. The input stays the unit of a per-input scope:
its records are those of all its sub-inputs. A sub listing counts as one
run. If its status is in `empty_status` (and its body passes
`empty_check`), it is an empty input. Any other failure is a failed input
of the input, so that input's observation is incomplete. With
`fail_fast`, it fails the populate.

### Cloudflare pack

- `cloudflare-tunnel-routes`: lists each account's tunnels, then
  `GET /accounts/<account>/cfd_tunnel/<tunnel>/configurations`. One
  `cloudflare.#TunnelRoute` per ingress rule: `hostname`, `path`,
  `service`, its `index`, and a display `name`. `originRequest` and
  `warp-routing` are dropped.
- `cloudflare-r2-domains`: lists each account's buckets (an account
  without R2 is an empty input), then `.../domains/managed` and
  `.../domains/custom` per bucket. One `cloudflare.#R2BucketDomain` per
  domain, `kind` `managed` or `custom`, with `enabled`. `bucketId` and
  `ciphers` are dropped.
- Fixture collectors `cloudflare-fixture-tunnel-routes` and
  `cloudflare-fixture-r2-domains`, with fixture files per tunnel and per
  bucket.
- Facts `cloudflare_tunnel_route` and `cloudflare_r2_domain`.
- Graph edges: route `in_tunnel` tunnel, route `serves` the DNS record of
  its hostname, bucket `public_at` each enabled domain. The three edge
  types are pack vocabulary.

The field names come from Cloudflare's API docs, cited in the schemas and
models. They were not checked against a live account.

## Public API

- CUE: `#HTTPSubEnumeration`, `#HTTPObserve.each.sub`.
- Go (`internal/systemmodel`): `SubPlaceholder`, `HTTPSubEnumeration`
  (`ForItem`), `HTTPEnumeration.Sub`, `HTTPRun.ForSub`.
- Pack: `cloudflare.#TunnelRoute`, `cloudflare.#R2BucketDomain`, the
  models above.

## Tests

- `internal/systemmodel`: `TestLoadModelReadsHTTPSubEnumeration`,
  `TestLoadModelRejectsBadHTTPSubEnumerations`.
- `internal/populate`: `TestHTTPRunEnumeratesSubInputs` (records per
  input, empty and failed listings), `TestHTTPRunSubListingFailsFast`.
- `cmd`: `TestCloudflarePackTunnelRoutesAndR2Domains` (fixture records,
  redaction, edges). `TestCloudflarePackLive` covers both live collectors
  against the fake API, including an account without R2.

## Checks

`make test` passes. `make lint` reports only the earlier errcheck issue
(`defer resp.Body.Close()` in `internal/populate/http.go`). The `pack`
help text changed, so `cmd/testdata/help.golden.json` and
`docs/cli-reference.md` were regenerated.
