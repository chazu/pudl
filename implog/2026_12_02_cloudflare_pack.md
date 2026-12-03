# Cloudflare content pack; paged HTTP runs (2026-12-02)

Epic `pudl-vs88` (`.1` to `.5`). README: `packs/cloudflare/README.md`.

## #HTTPObserve: pages and empty statuses

- `#HTTPPage` is `{param, next?, total?}`. With `next` it follows a
  continuation token, as before. Without `next` it counts pages: `param`
  is 1, 2, ... until a page lists nothing, or until the page count at the
  field path `total`. `next` with `total` is a load error.
- `page` is allowed on a run (it needs `records`), as well as on `each`.
  A run's records are those of every page.
- A list is never read as complete by accident: a declared `total` that a
  response lacks, a page that lists what the page before it listed (the
  API ignored the page number), a repeated token and more than 1000 pages
  are errors. A run that fails on a later page keeps none of its pages.
- `runs[].empty_status: [404]` makes a first response with that status an
  empty input (`populate.empty_inputs`, with `request`, pattern
  `HTTP 404`): no records, the observation stays complete. The status on a
  later page is a failed input.

Go API (internal): `systemmodel.HTTPPage{Next, Param, Total}` and
`Numbered()`; `systemmodel.HTTPRun.Page`, `.EmptyStatus`;
`populate.EmptyInput.Request`. Paging is in `internal/populate/http_pages.go`
(`httpSource.pages`), shared by the enumeration and the runs.

## The pack

`pudl pack install cloudflare`. Eight draft types in package `cloudflare`:
`#Account`, `#Zone`, `#ZoneSettings`, `#DNSRecord`, `#Ruleset`, `#Tunnel`,
`#AccessApp`, `#R2Bucket`. Eight live collectors (`cloudflare-accounts`,
`-zones`, `-dns-records`, `-zone-settings`, `-rulesets`, `-tunnels`,
`-access-apps`, `-r2-buckets`) with a fixture twin each
(`cloudflare-fixture-*`), and the check families `cloudflare-posture-checks`
and `cloudflare-fixture-posture-checks` (nine checks).

- Live collectors use `#HTTPObserve` with the token in
  `PUDL_CLOUDFLARE_TOKEN`, after a guard (`/user/tokens/verify`, status
  `active`). They list accounts or zones at run time and observe one scope
  per account or zone. The guard cannot prove that a token is read-only.
- Every transform is an allow list. Dropped: rule expressions and action
  parameters, tunnel connections and metadata, what an Access selector
  selects, SaaS and SCIM configuration, a zone's verification key. Kept:
  DNS content (published; in `secret_scan_ignore`) and record comments.
- Relations: `cloudflare_account`, `cloudflare_zone`,
  `cloudflare_zone_settings`, `cloudflare_dns_record`,
  `cloudflare_dns_record_tunnel`, `cloudflare_ruleset`,
  `cloudflare_ruleset_rule`, `cloudflare_tunnel`, `cloudflare_access_app`,
  `cloudflare_access_policy`, `cloudflare_r2_bucket`; posture relations
  `cloudflare_zone_plain_origin`, `cloudflare_zone_weak_tls`,
  `cloudflare_zone_no_https_redirect`, `cloudflare_zone_paused`,
  `cloudflare_waf_rule_disabled`, `cloudflare_access_app_open`,
  `cloudflare_access_app_without_policy`, `cloudflare_tunnel_down`,
  `cloudflare_account_without_2fa`.
- Graph: provider `cloudflare`, account type `cloudflare.account`, edge
  type `in_zone`, `same_resource` kind `cloudflare.zone` (a zone and its
  settings). Edges `in_account`, `in_zone`, `applies_to`, and `routes_to`
  from a CNAME to its tunnel and from an A record to the external GCP
  forwarding rule with that address.

## First live run (2026-12-02)

The collectors ran against a live account. Two changes came from it:

- `runs[].empty_check: {in: _, ok}` narrows `empty_status`: the run is an
  empty input only if the error response's body passes the check. The body
  is decoded in memory (at most 64 KiB), never stored and never in a
  message. Go: `systemmodel.HTTPRun.EmptyCheck` (a `*Predicate`). An
  account that never enabled Access or R2 answers 403, as a token without
  the permission does; `cloudflare-access-apps` and `cloudflare-r2-buckets`
  read the error (message prefix `access.api.error.not_enabled`, code
  10042) to tell them apart.
- `gcp_address` (GCP pack) gains `ip` and `type`, and an A record has a
  `routes_to` edge to the reserved external GCP address with its IP.

One live run does not exercise every type, field and page, so the types
stay drafts. The token permission names in the README are unconfirmed.

## Not done

Tunnel routes (ingress configuration), R2 public domains and other
jurisdictions, account-level rulesets, a check for a zone without a
managed WAF ruleset (needs negation).

## Tests

`internal/populate/http_pages_test.go`, `internal/systemmodel/http_spec_test.go`
(`TestLoadModelReadsHTTPPagesAndEmptyStatus`), `cmd/cloudflare_pack_test.go`
(records, planted values, graph, posture, live against a fake API).
