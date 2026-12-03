package rules

// Cloudflare posture relations, read by the check families in
// schema/models/cloudflare_pack_checks.cue. Each relation is one finding per
// tuple; its arguments are the finding's witness.

// A zone that accepts TLS 1.0 or 1.1 from visitors.
for version in ["1.0", "1.1"] {
	"cloudflare_zone_weak_tls_\(version)": {
		head: {rel: "cloudflare_zone_weak_tls", args: {zone: "$Z", name: "$N", min_tls_version: version}}
		body: [
			{rel: "cloudflare_zone_settings", args: {zone: "$Z", min_tls_version: version}},
			{rel: "cloudflare_zone", args: {id: "$Z", name: "$N"}},
		]
	}
}

// A zone whose traffic to the origin is not encrypted (off, flexible) —
// visitors see HTTPS, the origin gets plain HTTP.
for mode in ["off", "flexible"] {
	"cloudflare_zone_plain_origin_\(mode)": {
		head: {rel: "cloudflare_zone_plain_origin", args: {zone: "$Z", name: "$N", ssl: mode}}
		body: [
			{rel: "cloudflare_zone_settings", args: {zone: "$Z", ssl: mode}},
			{rel: "cloudflare_zone", args: {id: "$Z", name: "$N"}},
		]
	}
}

// A zone that does not redirect HTTP to HTTPS.
cloudflare_zone_no_https_redirect: {
	head: {rel: "cloudflare_zone_no_https_redirect", args: {zone: "$Z", name: "$N"}}
	body: [
		{rel: "cloudflare_zone_settings", args: {zone: "$Z", always_use_https: "off"}},
		{rel: "cloudflare_zone", args: {id: "$Z", name: "$N"}},
	]
}

// A paused zone: Cloudflare answers DNS but applies no proxy, WAF or cache.
cloudflare_zone_paused: {
	head: {rel: "cloudflare_zone_paused", args: {zone: "$Z", name: "$N"}}
	body: [{rel: "cloudflare_zone", args: {id: "$Z", name: "$N", paused: true}}]
}

// A rule of a WAF or rate-limit ruleset that is turned off.
cloudflare_waf_rule_disabled: {
	head: {rel: "cloudflare_waf_rule_disabled", args: {zone: "$Z", phase: "$P", rule: "$R"}}
	body: [
		{rel: "cloudflare_ruleset_rule", args: {entry_id: "$E", rule: "$R", enabled: false}},
		{rel: "cloudflare_ruleset", args: {entry_id: "$E", zone: "$Z", phase: "$P"}},
	]
}

// An Access application that everyone reaches: a policy that allows or
// bypasses the everyone selector, with no exclude or require.
for d in ["allow", "bypass"] {
	"cloudflare_access_app_open_\(d)": {
		head: {rel: "cloudflare_access_app_open", args: {app: "$A", name: "$N", policy: "$P", decision: d}}
		body: [
			{rel: "cloudflare_access_policy", args: {entry_id: "$E", policy: "$P", decision: d, everyone: true}},
			{rel: "cloudflare_access_app", args: {entry_id: "$E", id: "$A", name: "$N"}},
		]
	}
}

// An Access application with no policy: Access denies every request.
cloudflare_access_app_without_policy: {
	head: {rel: "cloudflare_access_app_without_policy", args: {app: "$A", name: "$N"}}
	body: [{rel: "cloudflare_access_app", args: {id: "$A", name: "$N", policies: 0}}]
}

// A tunnel whose connectors are all disconnected: its hostnames fail.
cloudflare_tunnel_down: {
	head: {rel: "cloudflare_tunnel_down", args: {tunnel: "$T", name: "$N"}}
	body: [{rel: "cloudflare_tunnel", args: {id: "$T", name: "$N", status: "down"}}]
}

// An account that does not require two-factor authentication of its
// members.
cloudflare_account_without_2fa: {
	head: {rel: "cloudflare_account_without_2fa", args: {account: "$A", name: "$N"}}
	body: [{rel: "cloudflare_account", args: {id: "$A", name: "$N", enforce_twofactor: false}}]
}
