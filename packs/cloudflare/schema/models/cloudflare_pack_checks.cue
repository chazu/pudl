package models

import (
	sm "pudl.schemas/pudl/systemmodel@v0"
)

// Cloudflare content pack check families. Each family is checks-only: it
// reads the latest observation of each collector it names (evidence
// "model:<name>"), which must be at most an hour old. The rules are in
// schema/pudl/rules/cloudflare_posture.cue.
//
//   cloudflare-posture-checks          over the live collectors;
//   cloudflare-fixture-posture-checks  over the fixture collectors.
//
// A live collector observes one scope per account or zone, so the verdict
// covers the accounts and zones its latest run read, and no other.

_#CloudflareCheck: {
	_prefix: string
	_reads: [...string]
	sm.#Check
	evidence: [for c in _reads {"model:\(_prefix)\(c)"}]
	max_age: "1h"
	expect:  "empty"
}

// The collectors the family reads.
_cloudflarePostureCollectors: ["accounts", "zones", "zone-settings", "rulesets", "tunnels", "access-apps"]

_#CloudflarePosture: {
	_prefix: string
	let P = _prefix
	sm.#SystemModel
	name: "\(_prefix)posture-checks"
	depends_on: [for c in _cloudflarePostureCollectors {"\(_prefix)\(c)"}]
	checks: [
		_#CloudflareCheck & {
			_prefix:  P
			_reads: ["zones", "zone-settings"]
			name:     "plain-origin"
			query:    "cloudflare_zone_plain_origin"
			severity: "fail"
			message:  "Set the zone's SSL/TLS mode to Full (strict); off and flexible send requests to the origin without encryption"
		},
		_#CloudflareCheck & {
			_prefix:  P
			_reads: ["access-apps"]
			name:     "access-app-open"
			query:    "cloudflare_access_app_open"
			severity: "fail"
			message:  "Narrow the policy's include, or add a require; a policy that allows or bypasses everyone lets any visitor reach the application"
		},
		_#CloudflareCheck & {
			_prefix:  P
			_reads: ["zones", "zone-settings"]
			name:     "weak-tls"
			query:    "cloudflare_zone_weak_tls"
			severity: "warn"
			message:  "Set the zone's minimum TLS version to 1.2 or higher"
		},
		_#CloudflareCheck & {
			_prefix:  P
			_reads: ["zones", "zone-settings"]
			name:     "no-https-redirect"
			query:    "cloudflare_zone_no_https_redirect"
			severity: "warn"
			message:  "Turn on Always Use HTTPS for the zone"
		},
		_#CloudflareCheck & {
			_prefix:  P
			_reads: ["zones"]
			name:     "zone-paused"
			query:    "cloudflare_zone_paused"
			severity: "warn"
			message:  "Resume the zone, or accept that Cloudflare applies no proxy, WAF or cache to it"
		},
		_#CloudflareCheck & {
			_prefix:  P
			_reads: ["rulesets"]
			name:     "waf-rule-disabled"
			query:    "cloudflare_waf_rule_disabled"
			severity: "warn"
			message:  "Turn the rule on or delete it"
		},
		_#CloudflareCheck & {
			_prefix:  P
			_reads: ["access-apps"]
			name:     "access-app-without-policy"
			query:    "cloudflare_access_app_without_policy"
			severity: "warn"
			message:  "Add a policy or delete the application; with no policy Access denies every request"
		},
		_#CloudflareCheck & {
			_prefix:  P
			_reads: ["tunnels"]
			name:     "tunnel-down"
			query:    "cloudflare_tunnel_down"
			severity: "warn"
			message:  "Start the tunnel's connector, or delete the tunnel and the DNS records that point to it"
		},
		_#CloudflareCheck & {
			_prefix:  P
			_reads: ["accounts"]
			name:     "account-without-2fa"
			query:    "cloudflare_account_without_2fa"
			severity: "warn"
			message:  "Require two-factor authentication for the account's members"
		},
	]
}

#CloudflarePostureChecks: _#CloudflarePosture & {_prefix: "cloudflare-"}
#CloudflareFixturePostureChecks: _#CloudflarePosture & {_prefix: "cloudflare-fixture-"}
