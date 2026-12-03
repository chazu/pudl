package exports

import (
	"regexp"
	"strings"
)

// The Cloudflare entries of the import map (pulumi_import_map.cue), for
// provider version 6. See docs/design/2026-12-02-iac-import-plan.md,
// section 7. Each type token and each import ID format was accepted by a
// real `pulumi import`. A type that was not run has no entry.
//
//	in   id:        the resource's own ID, from the row's key
//	     parent:    the ID of its zone or account (iac_import_detail)
//	     label, qualifier: the parts of a readable name
//
// The state ID of every one of these types is the bare ID. The import ID
// is not: it starts with the zone or the account. So an entry needs its
// detail row (needsDetail), except a zone, whose import ID is its own ID.

// _pulumiCloudflareName makes a resource name from a label and a
// qualifier: test.example.com and TXT give test-example-com-txt. A
// wildcard record keeps a word for its "*". With no label, the name is the
// ID.
_pulumiCloudflareName: {
	in: _
	let base = [if in.label != "" {strings.Replace(in.label, "*", "wildcard", -1)}, in.id][0]
	let full = [if in.qualifier != "" {"\(base)-\(strings.ToLower(in.qualifier))"}, base][0]
	out: strings.Trim(regexp.ReplaceAll("[^A-Za-z0-9]+", full, "-"), "-")
}

_pulumiImport: {
	"cloudflare.#Zone": {
		in: _
		out: {
			type: "cloudflare:index/zone:Zone"
			id:   in.id
			name: (_pulumiCloudflareName & {"in": in}).out
		}
	}
	"cloudflare.#DNSRecord": {
		needsDetail: true
		in:          _
		out: {
			type: "cloudflare:index/dnsRecord:DnsRecord"
			id:   "\(in.parent)/\(in.id)"
			name: (_pulumiCloudflareName & {"in": in}).out
		}
	}
	"cloudflare.#Ruleset": {
		needsDetail: true
		in:          _
		out: {
			type: "cloudflare:index/ruleset:Ruleset"
			id:   "zones/\(in.parent)/\(in.id)"
			name: (_pulumiCloudflareName & {"in": in}).out
		}
	}
	"cloudflare.#Tunnel": {
		needsDetail: true
		in:          _
		out: {
			type: "cloudflare:index/zeroTrustTunnelCloudflared:ZeroTrustTunnelCloudflared"
			id:   "\(in.parent)/\(in.id)"
			name: (_pulumiCloudflareName & {"in": in}).out
		}
	}
	"cloudflare.#AccessApp": {
		needsDetail: true
		in:          _
		out: {
			type: "cloudflare:index/zeroTrustAccessApplication:ZeroTrustAccessApplication"
			id:   "accounts/\(in.parent)/\(in.id)"
			name: (_pulumiCloudflareName & {"in": in}).out
		}
	}
}
