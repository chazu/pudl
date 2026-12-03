package cloudflare

// The entry-point ruleset of one phase of a zone, from GET
// /zones/<zone>/rulesets/phases/<phase>/entrypoint: the custom WAF rules
// (http_request_firewall_custom), the rate limits (http_ratelimit) and the
// managed WAF rulesets the zone runs (http_request_firewall_managed). A
// phase with no entry point has no record.
//
// A rule's expression can hold a shared secret (a header value that the
// rule compares), so the transform drops every expression, and every
// action parameter except the ID of the managed ruleset an execute rule
// runs. It keeps the rate limit's numbers.
#Ruleset: {
	_pudl: {
		schema_type:   "base"
		resource_type: "cloudflare.ruleset"
		identity_fields: ["id"]
		// The IaC state resource of this ruleset has the same ID.
		same_resource: [{kind: "cloudflare.resource", key: id: "id"}]
		review: status: "draft"
		owner: map: {path: "zone_id", owners: _cloudflareZoneOwners}
		graph: name: {path: "phase", prepend: "Ruleset · "}
		graph: display: {code: "WAF", label: "Ruleset", class: "security"}
		graph: security: control: true
		facts: {
			cloudflare_ruleset: args: {
				id:    "id"
				zone:  "zone_id"
				phase: "phase"
				name:  "name"
			}
			// One fact per rule; join on entry_id.
			cloudflare_ruleset_rule: {
				each: "rules[*]"
				args: {
					rule:            "id"
					action:          "action"
					enabled:         {path: "enabled", default: true}
					managed_ruleset: {path: "managed_ruleset", default: ""}
				}
			}
		}
	}
	id:         _cloudflareID
	zone_id:    _cloudflareID
	name:       string
	phase:      string
	kind?:      string
	version?:   string
	last_updated?: string
	rules: [...{
		id: string
		// block, challenge, managed_challenge, js_challenge, log, skip,
		// execute, ...
		action:       string
		enabled?:     bool
		description?: string
		ref?:         string
		version?:     string
		last_updated?: string
		// action_parameters.id of an execute rule: the managed ruleset.
		managed_ruleset?: string
		ratelimit?: {
			period?:              int
			requests_per_period?: int
			mitigation_timeout?:  int
		}
	}]
}
