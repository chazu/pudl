package models

import (
	sm "pudl.schemas/pudl/systemmodel@v0"
)

// The fixture collectors of the Cloudflare pack: each reads a bundled file
// of API objects (the result of the live collector's request) through the
// live collector's transform. No token, no network.

// The fixture account and its zones, by fixture file name.
_cloudflareFixtureAccount: "000000000000000000000000000000a1"
_cloudflareFixtureZones: {
	"example-com": "000000000000000000000000000000c1"
	"example-net": "000000000000000000000000000000c2"
}

// The zones with ruleset fixtures; example-net has no entry point.
_cloudflareFixtureRulesetZones: ["example-com"]

_#CloudflareFixture: {
	_kind:      string
	_schema:    string
	_transform: _
	_set: {...}
	sm.#SystemModel
	name: "cloudflare-fixture-\(_kind)"
	observation: {scope: "fixture/cloudflare/\(_kind)", complete: true}
	populate: sm.#CommandObserve & {
		schema: _schema
		runs: [{
			argv: ["cat", "../../populators/cloudflare/\(_kind).json"]
			set:       _set
			transform: _transform
		}]
	}
}

#CloudflareFixtureAccounts: _#CloudflareFixture & {
	_kind:      "accounts"
	_schema:    "cloudflare.#Account"
	_transform: _cloudflareAccountTransform
}

#CloudflareFixtureZones: _#CloudflareFixture & {
	_kind:      "zones"
	_schema:    "cloudflare.#Zone"
	_transform: _cloudflareZoneTransform
}

#CloudflareFixtureTunnels: _#CloudflareFixture & {
	_kind:      "tunnels"
	_schema:    "cloudflare.#Tunnel"
	_transform: _cloudflareTunnelTransform
	_set: account_id: _cloudflareFixtureAccount
}

#CloudflareFixtureAccessApps: _#CloudflareFixture & {
	_kind:      "access-apps"
	_schema:    "cloudflare.#AccessApp"
	_transform: _cloudflareAccessAppTransform
	_set: account_id: _cloudflareFixtureAccount
}

#CloudflareFixtureR2Buckets: _#CloudflareFixture & {
	_kind:      "r2-buckets"
	_schema:    "cloudflare.#R2Bucket"
	_transform: _cloudflareR2BucketTransform
	_set: account_id: _cloudflareFixtureAccount
}

// One file per zone: the result array of its dns_records response.
#CloudflareFixtureDNSRecords: sm.#SystemModel & {
	name: "cloudflare-fixture-dns-records"
	observation: {scope: "fixture/cloudflare/dns-records", complete: true}
	populate: sm.#CommandObserve & {
		schema: "cloudflare.#DNSRecord"
		runs: [for file, id in _cloudflareFixtureZones {
			argv: ["cat", "../../populators/cloudflare/dns-records-\(file).json"]
			set: zone_id: id
			transform: _cloudflareDNSRecordTransform
		}]
	}
}

// One file per zone: its settings response.
#CloudflareFixtureZoneSettings: sm.#SystemModel & {
	name: "cloudflare-fixture-zone-settings"
	observation: {scope: "fixture/cloudflare/zone-settings", complete: true}
	populate: sm.#CommandObserve & {
		schema: "cloudflare.#ZoneSettings"
		runs: [for file, id in _cloudflareFixtureZones {
			argv: ["cat", "../../populators/cloudflare/settings-\(file).json"]
			set: zone_id: id
			transform: _cloudflareZoneSettingsTransform
		}]
	}
}

// One file per zone: the entry-point responses of its phases, as a list.
#CloudflareFixtureRulesets: sm.#SystemModel & {
	name: "cloudflare-fixture-rulesets"
	observation: {scope: "fixture/cloudflare/rulesets", complete: true}
	populate: sm.#CommandObserve & {
		schema: "cloudflare.#Ruleset"
		runs: [for file in _cloudflareFixtureRulesetZones {
			argv: ["cat", "../../populators/cloudflare/rulesets-\(file).json"]
			set: zone_id: _cloudflareFixtureZones[file]
			transform: _cloudflareRulesetTransform
		}]
	}
}
