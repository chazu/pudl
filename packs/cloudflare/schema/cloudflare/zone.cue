package cloudflare

// An account the token can read, from GET /accounts. The collector's
// transform keeps only these fields.
#Account: {
	_pudl: {
		schema_type:   "base"
		resource_type: "cloudflare.account"
		identity_fields: ["id"]
		review: status: "draft"
		owner: map: {path: "id", owners: _cloudflareAccountOwners}
		graph: {name: "name", account: "id"}
		graph: display: {code: "CF", label: "Cloudflare account", class: "admin"}
		graph: admin: {}
		facts: cloudflare_account: args: {
			id:                "id"
			name:              "name"
			enforce_twofactor: {path: "enforceTwofactor", default: false}
		}
	}

	id:         _cloudflareID
	name:       string
	type?:      string
	created_on?: string
	// settings.enforce_twofactor: every member must use two-factor
	// authentication.
	enforceTwofactor?: bool
}

// A zone (a domain), from GET /zones?account.id=<account>. The transform
// keeps only these fields; it drops the verification key, the owner, the
// tenant, the plan's price and the token's permissions on the zone.
#Zone: {
	_pudl: {
		schema_type:   "base"
		resource_type: "cloudflare.zone"
		identity_fields: ["id"]
		review: status: "draft"
		owner: map: {path: "id", owners: _cloudflareZoneOwners}
		// The zone's settings record is the same graph node. The second
		// key links the zone to the IaC state resource with the same ID.
		same_resource: [
			{kind: "cloudflare.zone", key: id: "id"},
			{kind: "cloudflare.resource", key: id: "id"},
		]
		graph: {name: "name", account: "account_id"}
		graph: display: {code: "ZONE", label: "Zone", class: "edge"}
		graph: network: {group: true, via: ["in_account"]}
		facts: cloudflare_zone: args: {
			id:      "id"
			name:    "name"
			account: "account_id"
			status:  "status"
			type:    "type"
			paused:  {path: "paused", default: false}
			plan:    {path: "plan", default: ""}
		}
	}
	id:         _cloudflareID
	name:       string
	account_id: _cloudflareID
	// initializing, pending, active or moved. Only an active zone serves
	// its records from Cloudflare.
	status: string
	// full (Cloudflare is the authoritative DNS), partial (CNAME setup),
	// secondary or internal.
	type: string
	// A paused zone answers DNS but applies no proxy, WAF or cache.
	paused?: bool
	// The plan's name.
	plan?: string
	name_servers?: [...string]
	created_on?:   string
	modified_on?:  string
	activated_on?: string
}

// A zone's security settings, from GET /zones/<zone>/settings: the settings
// whose value is one string, by ID, and whether HSTS is on. One record per
// zone. It draws no node: it shows on its zone.
#ZoneSettings: {
	_pudl: {
		schema_type:   "base"
		resource_type: "cloudflare.zone_settings"
		identity_fields: ["zone_id"]
		review: status: "draft"
		owner: map: {path: "zone_id", owners: _cloudflareZoneOwners}
		same_resource: [{kind: "cloudflare.zone", key: id: "zone_id"}]
		graph: member_only: true
		graph: display: {code: "ZSET", label: "Zone settings", class: "security"}
		facts: cloudflare_zone_settings: args: {
			zone:             "zone_id"
			ssl:              {path: "settings.ssl", default: ""}
			always_use_https: {path: "settings.always_use_https", default: ""}
			min_tls_version:  {path: "settings.min_tls_version", default: ""}
			tls_1_3:          {path: "settings.tls_1_3", default: ""}
			security_level:   {path: "settings.security_level", default: ""}
			hsts:             {path: "hsts", default: false}
		}
	}
	zone_id:    _cloudflareID
	// ssl is off, flexible, full, strict or origin_pull; min_tls_version
	// is 1.0 to 1.3; most others are on or off.
	settings: {[string]: string}
	// security_header.strict_transport_security.enabled.
	hsts?: bool
}
