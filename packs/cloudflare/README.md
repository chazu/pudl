# Cloudflare content pack

An installable set of CUE files for cataloging Cloudflare with PUDL: draft
schemas, live collectors that read the Cloudflare API with GET requests
only, posture checks, graph edges and offline fixture collectors. It
contains no vendor-specific Go.

```bash
pudl init
pudl pack install cloudflare
pudl check cloudflare-fixture-accounts cloudflare-fixture-zones \
  cloudflare-fixture-dns-records cloudflare-fixture-zone-settings \
  cloudflare-fixture-rulesets cloudflare-fixture-tunnels \
  cloudflare-fixture-access-apps cloudflare-fixture-r2-buckets \
  cloudflare-fixture-tunnel-routes cloudflare-fixture-r2-domains \
  cloudflare-fixture-posture-checks        # fixtures; no Cloudflare access
```

The fixtures hold noncompliant resources on purpose, so the check fails.

Installed files, under `.pudl/`:

| Path | Contents |
| --- | --- |
| `schema/cloudflare/zone.cue` | `cloudflare.#Account`, `#Zone`, `#ZoneSettings` (draft) |
| `schema/cloudflare/dns.cue` | `cloudflare.#DNSRecord` (draft) |
| `schema/cloudflare/waf.cue` | `cloudflare.#Ruleset` (draft) |
| `schema/cloudflare/zerotrust.cue` | `cloudflare.#Tunnel`, `#AccessApp` (draft) |
| `schema/cloudflare/tunnel_route.cue` | `cloudflare.#TunnelRoute` (draft) |
| `schema/cloudflare/r2.cue` | `cloudflare.#R2Bucket`, `#R2BucketDomain` (draft) |
| `schema/cloudflare/owners.cue` | `_cloudflareZoneOwners`, `_cloudflareAccountOwners` |
| `schema/models/cloudflare_settings.cue` | `_cloudflareAPI`, `_cloudflareTokenVerify` |
| `schema/models/cloudflare_pack.cue` | The token guard and the live collectors |
| `schema/models/cloudflare_shape.cue` | The transforms: one allow list per type |
| `schema/models/cloudflare_fixtures.cue` | The fixture collectors |
| `schema/models/cloudflare_pack_checks.cue` | The posture check families |
| `schema/pudl/rules/cloudflare_graph.cue` | Graph edges and vocabulary |
| `schema/pudl/rules/cloudflare_posture.cue` | The posture relations |
| `populators/cloudflare/*.json` | Fixtures: API objects of one account and two zones |

The types are drafts. The collectors ran against a live account once, which
does not exercise every type, field and page. Review each type against
your own data, then set `review: {status: "validated", ...}`.

## The live collectors

| Collector | Reads | One scope per |
| --- | --- | --- |
| `cloudflare-accounts` | `GET /accounts` | token (`cloudflare/accounts`) |
| `cloudflare-zones` | `GET /zones?account.id=<account>` | account |
| `cloudflare-dns-records` | `GET /zones/<zone>/dns_records` | zone |
| `cloudflare-zone-settings` | `GET /zones/<zone>/settings` | zone |
| `cloudflare-rulesets` | `GET /zones/<zone>/rulesets/phases/<phase>/entrypoint`, three phases | zone |
| `cloudflare-tunnels` | `GET /accounts/<account>/cfd_tunnel?is_deleted=false` | account |
| `cloudflare-access-apps` | `GET /accounts/<account>/access/apps` | account |
| `cloudflare-r2-buckets` | `GET /accounts/<account>/r2/buckets` | account |
| `cloudflare-tunnel-routes` | the tunnels as above, then `GET /accounts/<account>/cfd_tunnel/<tunnel>/configurations` per tunnel | account |
| `cloudflare-r2-domains` | the buckets as above, then `GET /accounts/<account>/r2/buckets/<bucket>/domains/managed` and `.../domains/custom` per bucket | account |

All use the `#HTTPObserve` populate source: GET requests only, to
`https://api.cloudflare.com` only, with the token from
`PUDL_CLOUDFLARE_TOKEN`. pudl never reads `CLOUDFLARE_API_TOKEN`,
`CLOUDFLARE_API_KEY` or a wrangler configuration.

Each collector lists its accounts or zones at run time and reads every page
of every list. `cloudflare-tunnel-routes` and `cloudflare-r2-domains` also
list the tunnels or buckets of each account (`each.sub` of
`#HTTPObserve`) and send one or two requests per tunnel or bucket. A
tunnel or bucket listing that fails is a failed input of its account. A scope is complete: a run marks gone only what that account
or zone no longer has. An account or zone that fails to read is a failed
input, and then nothing of it is marked gone. `cloudflare-accounts` has one
scope for what the token can read, so use one token per workspace.

### 1. Make a read-only API token

In the Cloudflare dashboard, create a custom API token with these
permissions and no others, for the accounts and zones to collect:

| Scope | Permission | Collector |
| --- | --- | --- |
| Account | Account Settings: Read | every collector (lists the accounts) |
| Zone | Zone: Read | every zone collector (lists the zones) |
| Zone | DNS: Read | `cloudflare-dns-records` |
| Zone | Zone Settings: Read | `cloudflare-zone-settings` |
| Zone | Zone WAF: Read | `cloudflare-rulesets` |
| Account | Cloudflare Tunnel: Read | `cloudflare-tunnels`, `cloudflare-tunnel-routes` |
| Account | Access: Apps and Policies: Read | `cloudflare-access-apps` |
| Account | Workers R2 Storage: Read | `cloudflare-r2-buckets`, `cloudflare-r2-domains` |

Export the token as `PUDL_CLOUDFLARE_TOKEN` in the shell that runs pudl. A
collector whose permission the token lacks fails with `HTTP 403`; the
others run. The permission names above are not yet confirmed against
the dashboard.

### 2. Run it

```bash
pudl model validate cloudflare-zones
pudl check cloudflare-accounts cloudflare-zones cloudflare-dns-records \
  cloudflare-zone-settings cloudflare-rulesets cloudflare-tunnels \
  cloudflare-access-apps cloudflare-tunnel-routes cloudflare-r2-domains \
  cloudflare-posture-checks
```

### The token guard

Before any other request, pudl sends `GET /user/tokens/verify`. The populate
stops, and pudl sends nothing else, unless the token's status is `active`.

The guard does not prove that the token is read-only: Cloudflare shows a
token's permissions only to a token that can read API tokens. pudl sends
GET requests only, so a token with write permissions is not used to
change anything, but make the token read-only as above.

## Settings

Override a setting in any file of package `models`, e.g.
`.pudl/schema/settings.cue`.

| Setting | Default | Meaning |
| --- | --- | --- |
| `_cloudflareAPI` | `"https://api.cloudflare.com"` | The API origin. pudl sends the token there and nowhere else |
| `_cloudflareTokenVerify` | `"/client/v4/user/tokens/verify"` | The guard's request. For an account API token: `"/client/v4/accounts/<account id>/tokens/verify"` |

Name the team of each zone and account in a file of package `cloudflare`,
e.g. `.pudl/schema/cloudflare/settings.cue`:

```cue
package cloudflare

_cloudflareZoneOwners: {"<zone id>": "web"}
_cloudflareAccountOwners: {"<account id>": "platform"}
```

## Records and redaction

Every transform is an allow list: a field that is not named below is not
stored. The fixtures plant a `FAKE-CF-...` value in dropped fields, and the
pack's tests fail if one is stored.

| Type | Identity | Kept | Dropped |
| --- | --- | --- | --- |
| `#Account` | `id` | `id`, `name`, `type`, `created_on`, `enforceTwofactor` | The abuse contact, legacy flags, `managed_by` |
| `#Zone` | `id` | `id`, `name`, `account_id`, `status`, `type`, `paused`, `plan` (its name), `name_servers`, the three dates | `verification_key`, `owner`, `tenant`, `permissions`, `meta`, the plan's price, the original registrar and name servers |
| `#ZoneSettings` | `zone_id` | `settings`: every setting whose value is one string, by ID; `hsts` | Settings whose value is a number or an object |
| `#DNSRecord` | `id` | `id`, `zone_id`, `name`, `type`, `content`, `proxied`, `proxiable`, `ttl`, `priority`, `comment`, `tags`, the two dates, `tunnel_id` | `data`, `meta`, `settings` |
| `#Ruleset` | `id` | `id`, `zone_id`, `name`, `phase`, `kind`, `version`, `last_updated`; of each rule `id`, `action`, `enabled`, `description`, `ref`, `version`, `last_updated`, `managed_ruleset`, the rate limit's `period`, `requests_per_period` and `mitigation_timeout` | Every `expression`, the counting expression, the rate limit's characteristics, every action parameter except an execute rule's ruleset ID, `logging` |
| `#Tunnel` | `id` | `id`, `account_id`, `name`, `status`, `tun_type`, `config_src`, `connections` (a count), the three dates | Each connection (connector ID, origin address), `metadata` |
| `#AccessApp` | `id` | `id`, `account_id`, `name`, `type`, `domain`, `hostname`, `self_hosted_domains`, `session_duration`, `auto_redirect_to_identity`, `app_launcher_visible`, `allowed_idp_count`, `policy_count`, the two dates; of each policy `id`, `name`, `decision`, `precedence`, the selector kinds of `include`, `exclude` and `require`, `everyone` | What a selector selects (emails, domains, groups, service tokens), `aud`, `saas_app`, `scim_config`, CORS headers, the deny message and URLs, the logo |
| `#R2Bucket` | `account_id`, `jurisdiction`, `name` | `name`, `jurisdiction`, `location`, `storage_class`, `creation_date` | Nothing |
| `#TunnelRoute` | `tunnel_id`, `index` | `account_id`, `tunnel_id`, `index`, `hostname`, `path`, `service`, `name` (hostname and path, or `catch-all`) | Each rule's `originRequest` (origin TLS, host header, Access team and audience tags), the tunnel-wide `originRequest`, `warp-routing` |
| `#R2BucketDomain` | `account_id`, `bucket`, `kind`, `domain` | `account_id`, `bucket`, `kind` (`managed` or `custom`), `domain`, `enabled`; of a custom domain `ownership_status`, `ssl_status`, `min_tls`, `zone_id`, `zone_name` | The r2.dev `bucketId`, a custom domain's `ciphers` |

Notes:

- **DNS content is kept as it is**, also for TXT records. Records are what
  the zone publishes. `content` is in `secret_scan_ignore`, because DKIM
  keys and verification strings look like secrets. `comment` is free text
  that only the account sees: do not put credentials in record comments.
- **Rule expressions are dropped.** An expression can hold a shared secret,
  for example a header value that the rule compares. A rule's
  `description` is kept.
- **Access policies keep kinds, not people.** `include: ["email_domain",
  "group"]` says how a policy selects, not whom. `everyone` is true when
  `include` has the `everyone` selector and the policy has no `exclude` and
  no `require`.
- `tunnel_id` is set for a CNAME to `<tunnel id>.cfargotunnel.com`, a
  tunnel's public hostname.
- A ruleset phase that the zone never configured has no entry point: the
  API answers 404, the run is an empty input, and there is no record.
- An account that never enabled Access or R2 answers 403 with an error
  that says so: an empty input (`empty_check` reads the error). A 403 for
  a permission the token lacks is a failed input.
- The field names of `#TunnelRoute` and `#R2BucketDomain` come from
  Cloudflare's API docs (cited in the schemas) and were not checked
  against a live account. The docs do not say what the configurations
  request answers for a tunnel configured in its connector's file; the
  fixture assumes `config: null`, which gives no routes.

## Limits

- **Tunnel routes** come from the remote configuration only. A tunnel
  whose routes are in its connector's file (`config_src: local`) has no
  route records; its public hostnames still show as DNS records.
- **R2**: the API lists the buckets of the default jurisdiction only, and
  the domain requests read that jurisdiction too.
- **Rulesets**: three zone phases (`http_request_firewall_custom`,
  `http_ratelimit`, `http_request_firewall_managed`). Account-level
  rulesets, and the deprecated firewall rules and rate limits, are not
  read. Add a phase to `_cloudflareRulesetPhases` to read it.
- IaC coverage: zones, DNS records, rulesets, tunnels and Access
  applications declare the `cloudflare.resource` key. Accounts, zone
  settings and R2 buckets declare none, so they read as unknown.
- There is no check for "no managed WAF ruleset": pudl's rules have no
  negation. `pudl query cloudflare_ruleset phase=http_request_firewall_managed`
  lists the zones that have one.

## Facts

| Relation | From | Arguments |
| --- | --- | --- |
| `cloudflare_account` | `#Account` | `id`, `name`, `enforce_twofactor` |
| `cloudflare_zone` | `#Zone` | `id`, `name`, `account`, `status`, `type`, `paused`, `plan` |
| `cloudflare_zone_settings` | `#ZoneSettings` | `zone`, `ssl`, `always_use_https`, `min_tls_version`, `tls_1_3`, `security_level`, `hsts` |
| `cloudflare_dns_record` | `#DNSRecord` | `id`, `zone`, `name`, `type`, `content`, `proxied` |
| `cloudflare_dns_record_tunnel` | `#DNSRecord` | `tunnel` |
| `cloudflare_ruleset` | `#Ruleset` | `id`, `zone`, `phase`, `name` |
| `cloudflare_ruleset_rule` | each rule | `rule`, `action`, `enabled`, `managed_ruleset` |
| `cloudflare_tunnel` | `#Tunnel` | `id`, `account`, `name`, `status`, `connections` |
| `cloudflare_access_app` | `#AccessApp` | `id`, `account`, `name`, `type`, `hostname`, `policies` |
| `cloudflare_access_policy` | each policy | `policy`, `name`, `decision`, `everyone` |
| `cloudflare_r2_bucket` | `#R2Bucket` | `account`, `name`, `jurisdiction`, `location`, `storage_class` |
| `cloudflare_tunnel_route` | `#TunnelRoute` | `tunnel`, `account`, `index`, `hostname`, `path`, `service` |
| `cloudflare_r2_domain` | `#R2BucketDomain` | `account`, `bucket`, `kind`, `domain`, `enabled` |

Every fact also has `entry_id` and `resource_id`. Join a rule or a policy
to its ruleset or application on `entry_id`.

For an IaC pack (`schema/pudl/rules/cloudflare_iac.cue`), the pack derives
`iac_import_detail(resource_id, parent, name, qualifier)` for each zone,
DNS record, ruleset, tunnel and Access application. `parent` is the ID of
the resource's zone or account. `name` and `qualifier` make a readable
resource name: a record's name and type, a ruleset's zone name and phase.
The Pulumi pack reads the relation when it writes an import file. See
"Import file" in `packs/pulumi/README.md`.

```bash
pudl query cloudflare_dns_record type=A proxied=false   # addresses published as they are
pudl query cloudflare_zone_settings ssl=flexible
pudl query cloudflare_r2_domain enabled=true             # buckets anyone can read
```

## Checks

`cloudflare-posture-checks` reads the latest observation of the collectors
(at most an hour old). `cloudflare-fixture-posture-checks` reads the
fixture collectors.

| Check | Severity | Finding |
| --- | --- | --- |
| `plain-origin` | fail | A zone whose SSL/TLS mode is `off` or `flexible`: requests reach the origin without encryption |
| `access-app-open` | fail | An Access policy that allows or bypasses everyone, with no exclude or require |
| `weak-tls` | warn | A zone whose minimum TLS version is 1.0 or 1.1 |
| `no-https-redirect` | warn | A zone with Always Use HTTPS off |
| `zone-paused` | warn | A paused zone |
| `waf-rule-disabled` | warn | A rule of a collected ruleset that is turned off |
| `access-app-without-policy` | warn | An Access application with no policy |
| `tunnel-down` | warn | A tunnel with no connected connector |
| `account-without-2fa` | warn | An account that does not require two-factor authentication |

## Graph

| Edge | From | To |
| --- | --- | --- |
| `in_account` | zone, tunnel, Access application, R2 bucket | account |
| `in_zone` | DNS record | zone |
| `applies_to` | ruleset | zone |
| `applies_to` | Access application | the DNS record of its hostname |
| `routes_to` | CNAME record to a tunnel | tunnel |
| `in_tunnel` | tunnel route | tunnel |
| `serves` | tunnel route | the DNS record of its hostname |
| `public_at` | R2 bucket | each enabled domain of the bucket (r2.dev or custom) |
| `routes_to` | A record | the reserved external GCP address with that IP, and the external GCP forwarding rule with it (GCP pack) |

A zone and its settings record are one node (`same_resource` kind
`cloudflare.zone`). An edge needs both records, so run the collectors of
both ends.

## Fixtures

One account, `Example Org`, with two zones. `example.com` is configured
well. `example.net` is paused, with flexible SSL, TLS 1.0 and no HTTPS
redirect, and has no rulesets. The Access applications include one open to
everyone, one with a bypass for everyone and one with no policy; one
tunnel is down. `www.example.com` has the address of the GCP pack's
fixture load balancer. The `shop-prod` tunnel has three routes; `old-lab`
is configured locally and has none. `shop-assets` is public at its r2.dev
domain and at `assets.example.com`; `shop-logs` has no enabled domain.
