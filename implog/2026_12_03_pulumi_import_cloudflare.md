# Cloudflare in IaC coverage and the import file (pudl-19oc.5)

Date: 2026-12-03

Step 5 of the [import plan design](../docs/design/2026-12-02-iac-import-plan.md),
section 7. Cloudflare resources now have the three coverage states, and
the `pulumi-import` exports write import entries for them.

## How the formats were found

The formats come from a scratch stack, not from the provider's documents.
One resource of each type was imported into a stack with a local backend,
provider version 6.24.0 and a read-only API token. The state and the
commands gave these facts:

| Pulumi type | Import ID | State `id` |
|---|---|---|
| `cloudflare:index/zone:Zone` | `<zone>` | zone ID |
| `cloudflare:index/dnsRecord:DnsRecord` | `<zone>/<record>` | record ID |
| `cloudflare:index/ruleset:Ruleset` | `zones/<zone>/<ruleset>` | ruleset ID |
| `cloudflare:index/zeroTrustTunnelCloudflared:ZeroTrustTunnelCloudflared` | `<account>/<tunnel>` | tunnel ID |
| `cloudflare:index/zeroTrustAccessApplication:ZeroTrustAccessApplication` | `accounts/<account>/<application>` | application ID |

The state `id` is the bare ID for every type. The import ID is not.

## What changed

- Cloudflare pack schemas: `#Zone`, `#DNSRecord`, `#Ruleset`, `#Tunnel` and
  `#AccessApp` declare `{kind: "cloudflare.resource", key: id: "id"}`.
  `#Zone` keeps its `cloudflare.zone` key.
- Cloudflare pack rules (`schema/pudl/rules/cloudflare_iac.cue`): the
  `same_resource_kind` fact and five `iac_import_detail` rules.
- Pulumi pack collector (`schema/models/pulumi_pack.cue`):
  `_pulumiCloudflareIDTypes`, and the transform sets `live.cloudflare.id`
  for those types.
- Pulumi pack schema: `pulumi.#Resource` has `live.cloudflare.id` and a
  third `same_resource` key.
- Pulumi pack rules: the `same_resource_kind` fact and
  `iac_link_kind(cloudflare.resource, pulumi)`.
- Pulumi pack exports: `pulumi_import_map_cloudflare.cue` with five map
  entries and `_pulumiCloudflareName`. `_pulumiImportRows` takes `details`.
  The three exports declare `with: details: "iac_import_detail"`.
- Fixtures: the Pulumi dev state holds a DNS record that the Cloudflare
  fixtures also hold, and a zone setting, which is not a listed type.
- Docs: both pack READMEs, the design's section 7 and delivery table.

## Public API

Relations:

| Relation | Arguments | Source |
|---|---|---|
| `iac_import_detail` | `resource_id`, `parent`, `name`, `qualifier` | A live pack. The Cloudflare pack has one rule per linked schema. `parent` is the zone or account ID. `qualifier` is `""` when the name needs none |
| `iac_link_kind` | `kind: "cloudflare.resource"`, `tool: "pulumi"` | Pulumi pack fact |
| `same_resource_kind` | `kind: "cloudflare.resource"` | Fact in both packs |

Import map entry (Pulumi pack):

```cue
_pulumiImport: "<schema>": {
	needsDetail?: bool // true: no entry in the file without a detail row
	in:  _             // the row, and name, id, parent, label, qualifier
	out: {type, id, name}
}
```

`in.id` is the `id` part of the row's key. `in.parent`, `in.label` and
`in.qualifier` come from the detail row, and are `""` without one.

Command:

```bash
pudl export rows pulumi-import kind=cloudflare.resource --out FILE
pudl export rows pulumi-import schema=cloudflare.#DNSRecord --out FILE
```

## Decisions

1. The key is the ID alone, not the zone or account plus the ID as the
   design proposed. The state `id` holds only the ID. A longer key would
   need an output of the state resource, and a resource without that
   output would read as unmanaged. An import then gives it two owners.
2. The zone or account comes from the live pack in a tool-neutral
   relation. The Pulumi pack names no Cloudflare relation. A relation with
   no rule gives no rows, so the exports work without the Cloudflare pack.
3. A resource name comes from the live record: `www-example-com-a`. An ID
   is not readable, and a file of DNS records needs review by a person.
4. An entry that needs a detail row and has none is not in the file. The
   summary lists it under "No import detail".
5. Only types that a real import accepted are in the two lists. R2 buckets
   have no key and no entry.

## Limits

- Provider version 5 has other type names. A stack on version 5 reads as
  not managing its Cloudflare resources. Do not import Cloudflare
  resources while such a stack exists.
- An Access application that a stack declares for a zone, and an account
  ruleset, are not tested.
- No exemption rules exist for Cloudflare. Records that another system
  makes, such as a tunnel's CNAME records, read as unmanaged. Add
  workspace `iac_exempt` rules before a large export.
- The generated program code of a ruleset and of an Access application
  needs a hand edit, and the next preview shows an update. The Pulumi pack
  README has the details.
- No stack hint exists for a Cloudflare resource: the rows have
  `stack: ""`.

## Tests

- `cmd/pulumi_pack_cloudflare_test.go`:
  `TestPulumiPackCloudflareLinkListsEqual` holds the Cloudflare schemas,
  `_pulumiCloudflareIDTypes` and the import map equal.
  `TestPulumiPackCloudflareCoverage` runs both packs' fixtures: one managed
  record, the unmanaged counts, the unknown types, and the import ID and
  name of each type in a written file.
  `TestPulumiImportCloudflareWithoutDetail` checks a zone and a record
  with no detail row, and a wildcard name.
- `cmd/pulumi_pack_resources_test.go`: `live.cloudflare.id` for a listed
  type, none for another type, and no input or output in the record.
- `CGO_ENABLED=0 go test ./...` passes.
