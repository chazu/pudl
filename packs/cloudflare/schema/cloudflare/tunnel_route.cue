package cloudflare

// One ingress rule (route) of a Cloudflare Tunnel's configuration, from
// GET /accounts/<account>/cfd_tunnel/<tunnel>/configurations, with the
// account's and the tunnel's IDs added. Field names are from
// https://developers.cloudflare.com/api/resources/zero_trust/subresources/tunnels/subresources/cloudflared/subresources/configurations/methods/get/
// The transform keeps hostname, path and service of each rule, and its
// position; it drops originRequest (origin TLS and Access settings) and
// warp-routing. A tunnel configured in the connector's own file
// (config_src local) has no rules here.
#TunnelRoute: {
	_pudl: {
		schema_type:   "base"
		resource_type: "cloudflare.tunnel.route"
		identity_fields: ["tunnel_id", "index"]
		review: status: "draft"
		owner: map: {path: "account_id", owners: _cloudflareAccountOwners}
		graph: {name: "name", account: "account_id"}
		graph: display: {code: "RTE", label: "Tunnel route", class: "network"}
		graph: network: via: ["in_tunnel"]
		graph: inventory: collapsed: true
		facts: cloudflare_tunnel_route: args: {
			tunnel:   "tunnel_id"
			account:  "account_id"
			index:    "index"
			hostname: {path: "hostname", default: ""}
			path:     {path: "path", default: ""}
			service:  "service"
		}
	}
	account_id: _cloudflareID
	tunnel_id:  _cloudflareUUID
	// The rule's position: the connector uses the first rule that matches.
	index: int & >=0
	// The public hostname the rule matches, e.g. app.example.com or
	// *.example.com. The last rule has none: it takes every other request.
	hostname?: string
	// A regular expression the request path must match.
	path?: string
	// The origin service: a URL (http://localhost:8000), a socket
	// (unix:/path), or a built-in (http_status:404, hello_world).
	service: string
	// The hostname and path, or "catch-all", for the graph.
	name: string
}
