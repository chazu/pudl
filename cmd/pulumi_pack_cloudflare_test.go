package cmd

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	cloudflarepack "github.com/chazu/pudl/packs/cloudflare"
	pulumipack "github.com/chazu/pudl/packs/pulumi"
)

// iacCloudflareLinks maps each Cloudflare pack schema that declares a
// cloudflare.resource key to the Pulumi type (provider version 6) that is
// the same resource. The Pulumi pack must derive the key for every one.
var iacCloudflareLinks = map[string]string{
	"#Zone":      "cloudflare:index/zone:Zone",
	"#DNSRecord": "cloudflare:index/dnsRecord:DnsRecord",
	"#Ruleset":   "cloudflare:index/ruleset:Ruleset",
	"#Tunnel":    "cloudflare:index/zeroTrustTunnelCloudflared:ZeroTrustTunnelCloudflared",
	"#AccessApp": "cloudflare:index/zeroTrustAccessApplication:ZeroTrustAccessApplication",
}

// TestPulumiPackCloudflareLinkListsEqual holds the three lists of the
// cloudflare.resource link equal: the Cloudflare schemas that declare the
// key, the Pulumi types that get live.cloudflare.id, and the import map.
// If a schema declares the key and its Pulumi type is not listed, a managed
// resource of that type reads as unmanaged, and an import then gives the
// resource two owners.
func TestPulumiPackCloudflareLinkListsEqual(t *testing.T) {
	var live []string
	for _, def := range packTopLevel(t, cloudflarepack.Files, "schema/cloudflare") {
		for _, sr := range fieldsNamed(def.Value, "same_resource") {
			if len(stringLiterals(sr, regexp.MustCompile(`^cloudflare\.resource$`))) > 0 {
				live = append(live, fieldName(def))
			}
		}
	}
	var want, wantTypes []string
	for schema, token := range iacCloudflareLinks {
		want = append(want, schema)
		wantTypes = append(wantTypes, token)
	}
	sort.Strings(live)
	sort.Strings(want)
	sort.Strings(wantTypes)
	require.Equal(t, want, live, "a Cloudflare schema declares the cloudflare.resource key: add its Pulumi type to _pulumiCloudflareIDTypes and to iacCloudflareLinks")

	typeToken := regexp.MustCompile(`^cloudflare:index/[A-Za-z]+:[A-Za-z]+$`)
	var state []string
	for _, f := range packTopLevel(t, pulumipack.Files, "schema/models") {
		if fieldName(f) == "_pulumiCloudflareIDTypes" {
			state = stringLiterals(f.Value, typeToken)
		}
	}
	sort.Strings(state)
	require.Equal(t, wantTypes, state, "_pulumiCloudflareIDTypes and the Cloudflare pack's cloudflare.resource schemas must name the same types")

	// The import map: one entry per linked schema, with the linked type.
	var mapped []string
	for _, f := range packTopLevel(t, pulumipack.Files, pulumiImportExportDir) {
		if fieldName(f) != "_pulumiImport" {
			continue
		}
		for schema, token := range iacCloudflareLinks {
			for _, entry := range fieldsNamed(f.Value, "cloudflare."+schema) {
				mapped = append(mapped, schema)
				require.Equal(t, []string{token}, stringLiterals(entry.Value, typeToken), schema)
			}
		}
	}
	sort.Strings(mapped)
	require.Equal(t, want, mapped, "_pulumiImport needs one entry per linked Cloudflare schema")
}

// TestPulumiPackCloudflareCoverage collects the fixtures of the Cloudflare
// and Pulumi packs. The dev stack manages one DNS record. Every other zone,
// record, ruleset, tunnel and Access application is unmanaged, and the
// export writes an entry with the import ID of its type.
func TestPulumiPackCloudflareCoverage(t *testing.T) {
	cloudflareWorkspace(t)
	require.NoError(t, runCLI(t, "pack", "install", "pulumi").Err)
	r := runCLI(t, "check", "pulumi-fixture-resources", "pulumi-fixture-stacks", "--json")
	require.NoError(t, r.Err, r.Stdout+r.Stderr)

	const account, zone = "000000000000000000000000000000a1", "000000000000000000000000000000c1"
	// The workspace also holds GCP fixtures that the prod stack manages.
	requireQuery(t, 1, "iac_managed", `"urn":"urn:pulumi:dev::example-project::cloudflare:index/dnsRecord:DnsRecord::www"`,
		"stack=example-org/example-project/dev")
	requireQuery(t, 0, "iac_unmanaged", "", `key={"id":"0000000000000000000000000000d001"}`)
	requireQuery(t, 2, "iac_unmanaged", "", "schema=cloudflare.#Zone")
	requireQuery(t, 2, "iac_unmanaged", "", "schema=cloudflare.#Tunnel")
	requireQuery(t, 5, "iac_unmanaged", "", "schema=cloudflare.#AccessApp")
	// Unknown: types with no cloudflare.resource key are in no relation.
	for _, schema := range []string{"cloudflare.#ZoneSettings", "cloudflare.#Account", "cloudflare.#R2Bucket"} {
		requireQuery(t, 0, "iac_linkable", "", "schema="+schema)
	}
	requireQuery(t, 1, "iac_import_detail", `"name":"origin.example.com","parent":"`+zone+`","qualifier":"A"`,
		"name=origin.example.com")

	out := filepath.Join(t.TempDir(), "cloudflare.json")
	r = runCLI(t, "export", "rows", "pulumi-import", "kind=cloudflare.resource", "--out", out)
	require.NoError(t, r.Err, r.Stdout+r.Stderr)
	doc, err := os.ReadFile(out)
	require.NoError(t, err)
	file := decodePulumiImportFile(t, doc)
	type entry struct{ Type, ID string }
	byName := map[string]entry{}
	for _, res := range file.Resources {
		byName[res.Name] = entry{res.Type, res.ID}
		require.NotEqual(t, zone+"/0000000000000000000000000000d001", res.ID, "a managed record is not in the file")
	}
	require.Equal(t, entry{"cloudflare:index/zone:Zone", zone}, byName["example-com"])
	require.Equal(t, entry{"cloudflare:index/dnsRecord:DnsRecord", zone + "/0000000000000000000000000000d002"}, byName["origin-example-com-a"])
	require.Equal(t, entry{"cloudflare:index/zeroTrustTunnelCloudflared:ZeroTrustTunnelCloudflared",
		account + "/00000000-0000-4000-8000-0000000000e1"}, byName["shop-prod"])
	require.Equal(t, entry{"cloudflare:index/zeroTrustAccessApplication:ZeroTrustAccessApplication",
		"accounts/" + account + "/00000000-0000-4000-8000-000000000041"}, byName["Shop-app"])
	rulesets := 0
	for name, e := range byName {
		if e.Type == "cloudflare:index/ruleset:Ruleset" {
			rulesets++
			require.Regexp(t, `^zones/`+zone+`/[0-9a-f]{32}$`, e.ID)
			require.Regexp(t, `^example-com-http-`, name)
		}
	}
	require.Equal(t, 3, rulesets)
	assert.NotContains(t, r.Stdout, "No import mapping")
	assert.NotContains(t, r.Stdout, "No import detail")
	assert.Contains(t, r.Stdout, "  cloudflare:index/zone:Zone: 2\n")
}

// TestPulumiImportCloudflareWithoutDetail renders Cloudflare rows with no
// iac_import_detail row. A zone needs none: its import ID is its own ID. A
// DNS record does: it stays out of the file and the summary lists it.
func TestPulumiImportCloudflareWithoutDetail(t *testing.T) {
	row := func(id, schema, key string) map[string]any {
		return map[string]any{"resource_id": id, "schema": schema, "kind": "cloudflare.resource",
			"key": `{"id":"` + key + `"}`, "stack": "", "via": "", "read_by": ""}
	}
	rows := []map[string]any{
		row("r-zone", "cloudflare.#Zone", "000000000000000000000000000000c1"),
		row("r-record", "cloudflare.#DNSRecord", "0000000000000000000000000000d002"),
		row("r-wild", "cloudflare.#DNSRecord", "0000000000000000000000000000d009"),
	}
	details := []map[string]any{{"resource_id": "r-wild", "parent": "000000000000000000000000000000c1",
		"name": "*.apps.example.com", "qualifier": "CNAME"}}
	doc, err := pulumiImportExport(t, "pulumi-import").RenderWith(rows, map[string][]map[string]any{"details": details})
	require.NoError(t, err)
	var file pulumiImportFile
	require.NoError(t, json.Unmarshal(doc.Bytes, &file))
	require.Len(t, file.Resources, 2)
	names := requirePulumiImportFile(t, doc.Bytes)
	assert.ElementsMatch(t, []string{"000000000000000000000000000000c1", "wildcard-apps-example-com-cname"}, names)
	assert.Contains(t, doc.Summary, "No import detail (1 resource(s), not in the file). Install the pack of these schemas, so that its rules give the zone or account of each resource:")
	assert.Contains(t, doc.Summary, `  cloudflare.#DNSRecord {"id":"0000000000000000000000000000d002"}`)
}
