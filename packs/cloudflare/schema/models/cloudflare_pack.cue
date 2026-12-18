package models

import (
	"strings"

	sm "pudl.schemas/pudl/systemmodel@v0"
)

// Cloudflare content pack models (README: packs/cloudflare/README.md in the
// PUDL source). Every live collector reads the Cloudflare API with GET
// requests, with the token in PUDL_CLOUDFLARE_TOKEN, after the token guard
// passes. It lists its accounts or zones at run time (and the tunnels or
// buckets of each account, with each.sub) and observes one scope per
// account or zone, complete: a run marks gone only what that account
// or zone no longer has.
//
//   cloudflare-accounts        the accounts the token can read;
//   cloudflare-zones           the zones of each account;
//   cloudflare-dns-records     the DNS records of each zone;
//   cloudflare-zone-settings   the security settings of each zone;
//   cloudflare-rulesets        the custom WAF, rate-limit and managed WAF
//                              entry-point rulesets of each zone;
//   cloudflare-tunnels         the tunnels of each account;
//   cloudflare-access-apps     the Access applications of each account;
//   cloudflare-r2-buckets      the R2 buckets of each account;
//   cloudflare-tunnel-routes   the routes of each tunnel of each account;
//   cloudflare-r2-domains      the public domains of each R2 bucket of
//                              each account;
//   cloudflare-fixture-*       read the bundled fixtures in
//                              .pudl/populators/cloudflare.
//
// The settings are in cloudflare_settings.cue, the transforms in
// cloudflare_shape.cue, the fixture collectors in cloudflare_fixtures.cue.

// The token must be an active API token. pudl sends GET requests only; the
// guard cannot read the token's permissions, so create it with read
// permissions only (README).
_cloudflareGuard: {
	get: _cloudflareTokenVerify
	check: {
		in:     _
		ok:     (*in.result.status | "") == "active"
		reason: "PUDL_CLOUDFLARE_TOKEN is not an active Cloudflare API token"
	}
}

// What every live collector shares.
_cloudflareSource: {
	base: _cloudflareAPI
	auth: env: "PUDL_CLOUDFLARE_TOKEN"
	guard: _cloudflareGuard
}

// Every account the token can read, and every zone, by ID.
_cloudflareAccountsEach: {
	get:  "/client/v4/accounts?per_page=50"
	list: "result"
	item: {in: _, out: in.id}
	page: param: "page"
}
_cloudflareZonesEach: {
	get:  "/client/v4/zones?per_page=50"
	list: "result"
	item: {in: _, out: in.id}
	page: {param: "page", total: "result_info.total_pages"}
}

#CloudflareAccounts: sm.#SystemModel & {
	name: "cloudflare-accounts"
	// What one token can read: use one token, or one workspace per token.
	observation: {scope: "cloudflare/accounts", complete: true}
	populate: sm.#HTTPObserve & _cloudflareSource & {
		schema: "cloudflare.#Account"
		runs: [{
			get:       "/client/v4/accounts?per_page=50"
			records:   "result"
			page: param: "page"
			transform: _cloudflareAccountTransform
		}]
	}
}

#CloudflareZones: sm.#SystemModel & {
	name: "cloudflare-zones"
	observation: {scope: "cloudflare/account/{{item}}/zones", complete: true}
	populate: sm.#HTTPObserve & _cloudflareSource & {
		schema: "cloudflare.#Zone"
		each:   _cloudflareAccountsEach
		runs: [{
			get:     "/client/v4/zones?account.id={{item}}&per_page=50"
			records: "result"
			page: {param: "page", total: "result_info.total_pages"}
			transform: _cloudflareZoneTransform
		}]
	}
}

#CloudflareDNSRecords: sm.#SystemModel & {
	name: "cloudflare-dns-records"
	observation: {scope: "cloudflare/zone/{{item}}/dns-records", complete: true}
	populate: sm.#HTTPObserve & _cloudflareSource & {
		schema: "cloudflare.#DNSRecord"
		each:   _cloudflareZonesEach
		runs: [{
			get:     "/client/v4/zones/{{item}}/dns_records?per_page=5000"
			records: "result"
			page: {param: "page", total: "result_info.total_pages"}
			set: zone_id: "{{item}}"
			transform: _cloudflareDNSRecordTransform
		}]
	}
}

#CloudflareZoneSettings: sm.#SystemModel & {
	name: "cloudflare-zone-settings"
	observation: {scope: "cloudflare/zone/{{item}}/settings", complete: true}
	populate: sm.#HTTPObserve & _cloudflareSource & {
		schema: "cloudflare.#ZoneSettings"
		each:   _cloudflareZonesEach
		runs: [{
			// One record per response: the transform reads result.
			get: "/client/v4/zones/{{item}}/settings"
			set: zone_id: "{{item}}"
			transform: _cloudflareZoneSettingsTransform
		}]
	}
}

// The phases whose entry-point ruleset the pack reads.
_cloudflareRulesetPhases: ["http_request_firewall_custom", "http_ratelimit", "http_request_firewall_managed"]

#CloudflareRulesets: sm.#SystemModel & {
	name: "cloudflare-rulesets"
	observation: {scope: "cloudflare/zone/{{item}}/rulesets", complete: true}
	populate: sm.#HTTPObserve & _cloudflareSource & {
		schema: "cloudflare.#Ruleset"
		each:   _cloudflareZonesEach
		runs: [for phase in _cloudflareRulesetPhases {
			get: "/client/v4/zones/{{item}}/rulesets/phases/\(phase)/entrypoint"
			// A phase the zone never configured has no entry point.
			empty_status: [404]
			set: zone_id: "{{item}}"
			transform: _cloudflareRulesetTransform
		}]
	}
}

#CloudflareTunnels: sm.#SystemModel & {
	name: "cloudflare-tunnels"
	observation: {scope: "cloudflare/account/{{item}}/tunnels", complete: true}
	populate: sm.#HTTPObserve & _cloudflareSource & {
		schema: "cloudflare.#Tunnel"
		each:   _cloudflareAccountsEach
		runs: [{
			get:     "/client/v4/accounts/{{item}}/cfd_tunnel?is_deleted=false&per_page=1000"
			records: "result"
			page: param: "page"
			set: account_id: "{{item}}"
			transform: _cloudflareTunnelTransform
		}]
	}
}

// An account that never enabled a product answers 403, as does a token
// without the permission. Only the first is "nothing here": these checks
// read the error the API names it with. Any other 403 is a failed input.
_cloudflareAccessNotEnabled: {
	in: _
	ok: len([for e in *in.errors | [] if strings.HasPrefix(*e.message | "", "access.api.error.not_enabled") {e}]) > 0
}
_cloudflareR2NotEnabled: {
	in: _
	ok: len([for e in *in.errors | [] if (*e.code | 0) == 10042 {e}]) > 0
}

#CloudflareAccessApps: sm.#SystemModel & {
	name: "cloudflare-access-apps"
	observation: {scope: "cloudflare/account/{{item}}/access-apps", complete: true}
	populate: sm.#HTTPObserve & _cloudflareSource & {
		schema: "cloudflare.#AccessApp"
		each:   _cloudflareAccountsEach
		runs: [{
			get:     "/client/v4/accounts/{{item}}/access/apps?per_page=1000"
			records: "result"
			page: {param: "page", total: "result_info.total_pages"}
			empty_status: [403]
			empty_check: _cloudflareAccessNotEnabled
			set: account_id: "{{item}}"
			transform: _cloudflareAccessAppTransform
		}]
	}
}

#CloudflareR2Buckets: sm.#SystemModel & {
	name: "cloudflare-r2-buckets"
	observation: {scope: "cloudflare/account/{{item}}/r2-buckets", complete: true}
	populate: sm.#HTTPObserve & _cloudflareSource & {
		schema: "cloudflare.#R2Bucket"
		each:   _cloudflareAccountsEach
		runs: [{
			get:     "/client/v4/accounts/{{item}}/r2/buckets?per_page=1000"
			records: "result.buckets"
			page: {next: "result_info.cursor", param: "cursor"}
			empty_status: [403]
			empty_check: _cloudflareR2NotEnabled
			set: account_id: "{{item}}"
			transform: _cloudflareR2BucketTransform
		}]
	}
}

// The routes of every tunnel of each account: each.sub lists the account's
// tunnels, and one request per tunnel reads its configuration (API doc:
// https://developers.cloudflare.com/api/resources/zero_trust/subresources/tunnels/subresources/cloudflared/subresources/configurations/methods/get/).
// The account is the scope, so a run marks gone a route that no tunnel of
// the account has now.
#CloudflareTunnelRoutes: sm.#SystemModel & {
	name: "cloudflare-tunnel-routes"
	observation: {scope: "cloudflare/account/{{item}}/tunnel-routes", complete: true}
	populate: sm.#HTTPObserve & _cloudflareSource & {
		schema: "cloudflare.#TunnelRoute"
		each: _cloudflareAccountsEach & {
			sub: {
				get:  "/client/v4/accounts/{{item}}/cfd_tunnel?is_deleted=false&per_page=1000"
				list: "result"
				item: {in: _, out: in.id}
				page: param: "page"
			}
		}
		runs: [{
			// One record per response: the transform lists its routes.
			get: "/client/v4/accounts/{{item}}/cfd_tunnel/{{sub}}/configurations"
			set: {account_id: "{{item}}", tunnel_id: "{{sub}}"}
			transform: _cloudflareTunnelRouteTransform
		}]
	}
}

// The public domains of every R2 bucket of each account: each.sub lists the
// account's buckets, and two requests per bucket read its r2.dev domain and
// its custom domains (API docs:
// https://developers.cloudflare.com/api/resources/r2/subresources/buckets/subresources/domains/subresources/managed/methods/list/
// https://developers.cloudflare.com/api/resources/r2/subresources/buckets/subresources/domains/subresources/custom/methods/list/).
// An account without R2 is an empty input, as for cloudflare-r2-buckets.
#CloudflareR2Domains: sm.#SystemModel & {
	name: "cloudflare-r2-domains"
	observation: {scope: "cloudflare/account/{{item}}/r2-domains", complete: true}
	populate: sm.#HTTPObserve & _cloudflareSource & {
		schema: "cloudflare.#R2BucketDomain"
		each: _cloudflareAccountsEach & {
			sub: {
				get:  "/client/v4/accounts/{{item}}/r2/buckets?per_page=1000"
				list: "result.buckets"
				item: {in: _, out: in.name}
				page: {next: "result_info.cursor", param: "cursor"}
				empty_status: [403]
				empty_check: _cloudflareR2NotEnabled
			}
		}
		runs: [{
			get: "/client/v4/accounts/{{item}}/r2/buckets/{{sub}}/domains/managed"
			set: {account_id: "{{item}}", bucket: "{{sub}}"}
			transform: _cloudflareR2ManagedDomainTransform
		}, {
			get: "/client/v4/accounts/{{item}}/r2/buckets/{{sub}}/domains/custom"
			set: {account_id: "{{item}}", bucket: "{{sub}}"}
			transform: _cloudflareR2CustomDomainTransform
		}]
	}
}
