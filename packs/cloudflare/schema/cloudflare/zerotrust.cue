package cloudflare

// A Cloudflare Tunnel, from GET /accounts/<account>/cfd_tunnel?is_deleted=false.
// The transform keeps only these fields: of the connections it keeps the
// count, not the connector's addresses, and it drops metadata.
#Tunnel: {
	_pudl: {
		schema_type:   "base"
		resource_type: "cloudflare.tunnel"
		identity_fields: ["id"]
		// The IaC state resource of this tunnel has the same ID.
		same_resource: [{kind: "cloudflare.resource", key: id: "id"}]
		review: status: "draft"
		owner: map: {path: "account_id", owners: _cloudflareAccountOwners}
		graph: {name: "name", account: "account_id"}
		graph: display: {code: "TUN", label: "Tunnel", class: "network"}
		graph: network: {}
		facts: cloudflare_tunnel: args: {
			id:          "id"
			account:     "account_id"
			name:        "name"
			status:      {path: "status", default: ""}
			connections: "connections"
		}
	}
	id:         _cloudflareUUID
	account_id: _cloudflareID
	name:       string
	// inactive (never run), degraded, healthy or down.
	status?: string
	// cfd_tunnel, warp_connector, ...
	tun_type?: string
	// cloudflare: the routes are set in the dashboard or API. local: in the
	// connector's own configuration file.
	config_src?: string
	// How many connections the connectors hold now.
	connections:        int & >=0
	created_at?:        string
	conns_active_at?:   string
	conns_inactive_at?: string
}

// An Access application, from GET /accounts/<account>/access/apps. The
// transform keeps only these fields. Of each policy it keeps the decision
// and which kinds of selector its include, exclude and require lists use
// (email, email_domain, group, everyone, ...), never the people, groups or
// tokens they name. It drops the SaaS and SCIM configuration, which hold
// client secrets and tokens.
#AccessApp: {
	_pudl: {
		schema_type:   "base"
		resource_type: "cloudflare.access.app"
		identity_fields: ["id"]
		// The IaC state resource of this application has the same ID.
		same_resource: [{kind: "cloudflare.resource", key: id: "id"}]
		review: status: "draft"
		owner: map: {path: "account_id", owners: _cloudflareAccountOwners}
		graph: {name: "name", account: "account_id"}
		graph: display: {code: "ACC", label: "Access application", class: "security"}
		graph: security: control: true
		facts: {
			cloudflare_access_app: args: {
				id:       "id"
				account:  "account_id"
				name:     "name"
				type:     {path: "type", default: ""}
				hostname: {path: "hostname", default: ""}
				policies: "policy_count"
			}
			// One fact per policy; join on entry_id.
			cloudflare_access_policy: {
				each: "policies[*]"
				args: {
					policy:   "id"
					name:     {path: "name", default: ""}
					decision: "decision"
					everyone: "everyone"
				}
			}
		}
	}
	id:         _cloudflareUUID
	account_id: _cloudflareID
	name:       string
	// self_hosted, saas, ssh, vnc, app_launcher, warp, bookmark, ...
	type?: string
	// The primary domain, with its path if any, and its host alone.
	domain?:   string
	hostname?: string
	self_hosted_domains?: [...string]
	session_duration?:          string
	auto_redirect_to_identity?: bool
	app_launcher_visible?:      bool
	// How many identity providers the application allows; 0 allows all.
	allowed_idp_count: int & >=0
	created_at?:       string
	updated_at?:       string
	policy_count:      int & >=0
	policies: [...{
		id:    string
		name?: string
		// allow, deny, non_identity (service auth) or bypass.
		decision:    string
		precedence?: int
		// The selector kinds of each list, sorted.
		include: [...string]
		exclude: [...string]
		require: [...string]
		// include has the everyone selector, and nothing narrows it.
		everyone: bool
	}]
}
