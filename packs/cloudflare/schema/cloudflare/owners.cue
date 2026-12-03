package cloudflare

// Ownership. A record belongs to the team of its zone in
// _cloudflareZoneOwners (zones, DNS records, zone settings, rulesets) or of
// its account in _cloudflareAccountOwners (accounts, tunnels, Access
// applications, R2 buckets), else to nobody. Unowned resources are the
// resource_unowned relation (`pudl query resource_unowned`).
//
// Name the team of each zone and account you collect, by ID:
//
//	_cloudflareZoneOwners: {"<zone id>": "web"}
//	_cloudflareAccountOwners: {"<account id>": "platform"}
_cloudflareZoneOwners: {[string]: string}
_cloudflareAccountOwners: {[string]: string}

// _cloudflareID is an account, zone, record, ruleset or application ID.
_cloudflareID: =~"^[0-9a-f]{32}$"

// _cloudflareUUID is a tunnel or Access application ID.
_cloudflareUUID: =~"^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$"
