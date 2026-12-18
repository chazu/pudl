package cloudflare

// An R2 bucket, from GET /accounts/<account>/r2/buckets, with the account's
// ID added. The API lists the buckets of the default jurisdiction only.
// Bucket names are unique per account and jurisdiction.
#R2Bucket: {
	_pudl: {
		schema_type:   "base"
		resource_type: "cloudflare.r2.bucket"
		identity_fields: ["account_id", "jurisdiction", "name"]
		review: status: "draft"
		owner: map: {path: "account_id", owners: _cloudflareAccountOwners}
		graph: {name: "name", account: "account_id"}
		graph: display: {code: "R2", label: "R2 bucket", class: "data"}
		facts: cloudflare_r2_bucket: args: {
			account:       "account_id"
			name:          "name"
			jurisdiction:  "jurisdiction"
			location:      {path: "location", default: ""}
			storage_class: {path: "storage_class", default: ""}
		}
	}
	account_id:   _cloudflareID
	name:         string
	// default, eu or fedramp.
	jurisdiction: string
	// The location hint the bucket was created with (weur, enam, ...).
	location?:      string
	storage_class?: string
	creation_date?: string
}

// A public domain of an R2 bucket, with the account's ID and the bucket's
// name added. kind managed is the bucket's r2.dev domain, from GET
// /accounts/<account>/r2/buckets/<bucket>/domains/managed (one per bucket,
// enabled or not):
// https://developers.cloudflare.com/api/resources/r2/subresources/buckets/subresources/domains/subresources/managed/methods/list/
// kind custom is a domain of a zone, from GET .../domains/custom (one record
// per domain):
// https://developers.cloudflare.com/api/resources/r2/subresources/buckets/subresources/domains/subresources/custom/methods/list/
// The transforms keep only these fields; they drop the r2.dev bucketId and
// the custom domain's ciphers. Like #R2Bucket, the requests read the
// default jurisdiction only.
#R2BucketDomain: {
	_pudl: {
		schema_type:   "base"
		resource_type: "cloudflare.r2.domain"
		identity_fields: ["account_id", "bucket", "kind", "domain"]
		review: status: "draft"
		owner: map: {path: "account_id", owners: _cloudflareAccountOwners}
		graph: {name: "domain", account: "account_id"}
		graph: display: {code: "R2D", label: "R2 public domain", class: "edge"}
		facts: cloudflare_r2_domain: args: {
			account: "account_id"
			bucket:  "bucket"
			kind:    "kind"
			domain:  "domain"
			enabled: "enabled"
		}
	}
	account_id: _cloudflareID
	bucket:     string
	kind:       "managed" | "custom"
	// <hash>.r2.dev, or the custom hostname.
	domain: string
	// true: anyone can read the bucket's objects at this domain.
	enabled: bool
	// Custom domains only. ownership and ssl: pending, active, deactivated,
	// blocked (ownership only), initializing (ssl only), error or unknown.
	ownership_status?: string
	ssl_status?:       string
	// The minimum TLS version: 1.0, 1.1, 1.2 or 1.3.
	min_tls?:   string
	zone_id?:   string
	zone_name?: string
}
