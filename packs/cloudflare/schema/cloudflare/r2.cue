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
