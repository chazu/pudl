package cloudflare

// A DNS record, from GET /zones/<zone>/dns_records, with the zone's ID
// added (the API prints none). The transform keeps only these fields; it
// drops data, meta and settings. Records are what the zone publishes, so
// content is kept as it is, also for TXT records.
#DNSRecord: {
	_pudl: {
		schema_type:   "base"
		resource_type: "cloudflare.dns.record"
		identity_fields: ["id"]
		// The IaC state resource of this record has the same ID.
		same_resource: [{kind: "cloudflare.resource", key: id: "id"}]
		review: status: "draft"
		owner: map: {path: "zone_id", owners: _cloudflareZoneOwners}
		// Published values that look like secrets: DKIM keys, site
		// verification strings.
		secret_scan_ignore: ["content"]
		graph: name: "name"
		graph: display: {code: "DNS", label: "DNS record", class: "edge"}
		graph: network: via: ["in_zone"]
		graph: inventory: collapsed: true
		facts: {
			cloudflare_dns_record: args: {
				id:      "id"
				zone:    "zone_id"
				name:    "name"
				type:    "type"
				content: "content"
				proxied: {path: "proxied", default: false}
			}
			// A CNAME to <tunnel id>.cfargotunnel.com: a tunnel's public
			// hostname.
			cloudflare_dns_record_tunnel: args: tunnel: "tunnel_id"
		}
	}
	id:         _cloudflareID
	zone_id:    _cloudflareID
	// The full name, e.g. www.example.com.
	name:    string
	type:    string
	content: string
	// true: Cloudflare answers with its own addresses and proxies the
	// traffic (WAF, cache). false: the content is published as it is.
	proxied?:   bool
	proxiable?: bool
	// 1 means automatic.
	ttl?:      number
	priority?: number
	comment?:  string
	tags?: [...string]
	created_on?:  string
	modified_on?: string
	// Set by the transform for a CNAME to a tunnel.
	tunnel_id?: _cloudflareUUID
}
