package models

import (
	"list"
	"regexp"
	"strings"
)

// The transforms of the Cloudflare collectors: each keeps an allow list of
// one API object's fields and drops everything else. The live and the
// fixture collectors share them.

// _cloudflareKeep copies the listed fields of _src that hold a string, a
// number or a boolean. A field that is absent, null, a list or an object is
// left out.
_cloudflareKeep: {
	_src: _
	_fields: [...string]
	let s = _src
	out: {
		for f in _fields if (s[f] & (string | number | bool)) != _|_ {(f): s[f]}
	}
}

// _cloudflareStrings is _src if it is a list of strings, else no list.
_cloudflareStrings: {
	_src: _
	out: [...string]
	if (_src & [...string]) != _|_ {out: _src}
}

_cloudflareAccountTransform: {
	in: _
	out: {
		(_cloudflareKeep & {_src: in, _fields: ["id", "name", "type", "created_on"]}).out
		if (in.settings.enforce_twofactor & bool) != _|_ {enforceTwofactor: in.settings.enforce_twofactor}
	}
}

_cloudflareZoneTransform: {
	in: _
	out: {
		(_cloudflareKeep & {_src: in, _fields: ["id", "name", "status", "type", "paused", "created_on", "modified_on", "activated_on"]}).out
		account_id: in.account.id
		if (in.plan.name & string) != _|_ {plan: in.plan.name}
		if (in.name_servers & [...string]) != _|_ {name_servers: in.name_servers}
	}
}

// A tunnel's public hostname is a CNAME to <tunnel id>.cfargotunnel.com.
_cloudflareTunnelTarget: "^([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})\\.cfargotunnel\\.com\\.?$"

// zone_id is set by the run.
_cloudflareDNSRecordTransform: {
	in: _
	out: {
		(_cloudflareKeep & {_src: in, _fields: ["id", "name", "type", "content", "proxied", "proxiable", "ttl", "priority", "comment", "created_on", "modified_on"]}).out
		if (in.tags & [...string]) != _|_ {tags: in.tags}
		if in.type == "CNAME" && in.content =~ _cloudflareTunnelTarget {
			tunnel_id: regexp.FindSubmatch(_cloudflareTunnelTarget, in.content)[1]
		}
	}
}

// in is the response of /zones/<zone>/settings: result lists every setting
// as {id, value}. zone_id is set by the run.
_cloudflareZoneSettingsTransform: {
	in: _
	out: {
		settings: {
			for s in in.result if (s.value & string) != _|_ {(s.id): s.value}
		}
		for s in in.result if s.id == "security_header" {
			if (s.value.strict_transport_security.enabled & bool) != _|_ {
				hsts: s.value.strict_transport_security.enabled
			}
		}
	}
}

// in is the response of a phase's entry point: result is the ruleset.
// zone_id is set by the run.
_cloudflareRulesetTransform: {
	in: _
	let r = in.result
	out: {
		(_cloudflareKeep & {_src: r, _fields: ["id", "name", "phase", "kind", "version", "last_updated"]}).out
		rules: [for x in *r.rules | [] {
			(_cloudflareKeep & {_src: x, _fields: ["id", "action", "enabled", "description", "ref", "version", "last_updated"]}).out
			if x.action == "execute" {
				if (x.action_parameters.id & string) != _|_ {managed_ruleset: x.action_parameters.id}
			}
			if x.ratelimit != _|_ {
				ratelimit: {
					for f in ["period", "requests_per_period", "mitigation_timeout"] if (x.ratelimit[f] & int) != _|_ {(f): x.ratelimit[f]}
				}
			}
		}]
	}
}

// account_id is set by the run.
_cloudflareTunnelTransform: {
	in: _
	out: {
		(_cloudflareKeep & {_src: in, _fields: ["id", "name", "status", "tun_type", "config_src", "created_at", "conns_active_at", "conns_inactive_at"]}).out
		connections: len(*in.connections | [])
	}
}

// _cloudflareSelectorKinds lists the kinds of an Access policy's selectors
// (the one key of each: email, email_domain, group, everyone, ...), sorted,
// without what they select.
_cloudflareSelectorKinds: {
	_src: _
	let selectors = *_src | []
	let kinds = {
		for sel in selectors for k, _ in sel {(k): true}
	}
	out: list.SortStrings([for k, _ in kinds {k}])
}

// account_id is set by the run.
_cloudflareAccessAppTransform: {
	in: _
	let all = *in.policies | []
	out: {
		(_cloudflareKeep & {_src: in, _fields: ["id", "name", "type", "domain", "session_duration", "auto_redirect_to_identity", "app_launcher_visible", "created_at", "updated_at"]}).out
		if (in.domain & string) != _|_ {hostname: strings.Split(in.domain, "/")[0]}
		if (in.self_hosted_domains & [...string]) != _|_ {self_hosted_domains: in.self_hosted_domains}
		allowed_idp_count: len(*in.allowed_idps | [])
		policy_count:      len(all)
		policies: [for p in all if (p.decision & string) != _|_ {
			(_cloudflareKeep & {_src: p, _fields: ["id", "name", "decision", "precedence"]}).out
			let inc = (_cloudflareSelectorKinds & {_src: p.include}).out
			let exc = (_cloudflareSelectorKinds & {_src: p.exclude}).out
			let req = (_cloudflareSelectorKinds & {_src: p.require}).out
			include:  inc
			exclude:  exc
			require:  req
			everyone: list.Contains(inc, "everyone") && len(exc) == 0 && len(req) == 0
		}]
	}
}

// account_id is set by the run.
_cloudflareR2BucketTransform: {
	in: _
	out: {
		(_cloudflareKeep & {_src: in, _fields: ["name", "creation_date", "location", "storage_class"]}).out
		jurisdiction: *in.jurisdiction | "default"
	}
}

// in is the response of /accounts/<account>/cfd_tunnel/<tunnel>/configurations:
// result.config.ingress lists the routes, in order. A tunnel without a
// remote configuration has none. account_id and tunnel_id are set by the
// run.
_cloudflareTunnelRouteTransform: {
	in: _
	out: [for i, r in *in.result.config.ingress | [] {
		(_cloudflareKeep & {_src: r, _fields: ["hostname", "path", "service"]}).out
		index: i
		let host = *(r.hostname & string) | ""
		let path = *(r.path & string) | ""
		if host == "" {name: "catch-all"}
		if host != "" && path == "" {name: host}
		if host != "" && path != "" {name: "\(host) \(path)"}
	}]
}

// in is the response of /accounts/<account>/r2/buckets/<bucket>/domains/managed:
// result is the r2.dev domain. account_id and bucket are set by the run.
_cloudflareR2ManagedDomainTransform: {
	in: _
	out: {
		(_cloudflareKeep & {_src: in.result, _fields: ["domain", "enabled"]}).out
		kind: "managed"
	}
}

// in is the response of .../domains/custom: result.domains lists the custom
// domains. account_id and bucket are set by the run.
_cloudflareR2CustomDomainTransform: {
	in: _
	out: [for d in *in.result.domains | [] {
		(_cloudflareKeep & {_src: d, _fields: ["domain", "enabled"]}).out
		kind: "custom"
		if (d.status.ownership & string) != _|_ {ownership_status: d.status.ownership}
		if (d.status.ssl & string) != _|_ {ssl_status: d.status.ssl}
		if (d.minTLS & string) != _|_ {min_tls: d.minTLS}
		if (d.zoneId & string) != _|_ {zone_id: d.zoneId}
		if (d.zoneName & string) != _|_ {zone_name: d.zoneName}
	}]
}
