package cmd

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/chazu/pudl/internal/rowexport"
	pulumipack "github.com/chazu/pudl/packs/pulumi"
)

const pulumiImportExportDir = "schema/pudl/exports"

// pulumiImportFile is the documented format of `pulumi import --file`
// (https://www.pulumi.com/docs/iac/cli/commands/pulumi_import/): a
// resources list and an optional nameTable. A resource needs type, name and
// id. Every other field is optional. The decoder rejects an unknown field.
type pulumiImportFile struct {
	NameTable map[string]string `json:"nameTable"`
	Resources []struct {
		Type              string   `json:"type"`
		Name              string   `json:"name"`
		ID                string   `json:"id"`
		Parent            *string  `json:"parent"`
		Provider          *string  `json:"provider"`
		Version           *string  `json:"version"`
		PluginDownloadURL *string  `json:"pluginDownloadUrl"`
		LogicalName       *string  `json:"logicalName"`
		Properties        []string `json:"properties"`
		Component         *bool    `json:"component"`
		Remote            *bool    `json:"remote"`
	} `json:"resources"`
}

// decodePulumiImportFile checks a document against the format, and against
// what every pulumi-import export promises: unique names, no provider, never
// a version and no property values.
func decodePulumiImportFile(t *testing.T, doc []byte) pulumiImportFile {
	t.Helper()
	var file pulumiImportFile
	dec := json.NewDecoder(bytes.NewReader(doc))
	dec.DisallowUnknownFields()
	require.NoError(t, dec.Decode(&file), string(doc))
	typeToken := regexp.MustCompile(`^[a-z][A-Za-z0-9-]*:[A-Za-z0-9/]+:[A-Za-z0-9]+$`)
	seen := map[string]bool{}
	for _, r := range file.Resources {
		require.Regexp(t, typeToken, r.Type)
		require.Regexp(t, `^[A-Za-z0-9][A-Za-z0-9_-]*$`, r.Name)
		require.False(t, seen[r.Name], "name %q is in the file twice", r.Name)
		seen[r.Name] = true
		require.Nil(t, r.Provider)
		require.Nil(t, r.Version)
		require.Nil(t, r.PluginDownloadURL)
		require.Nil(t, r.LogicalName)
		require.Nil(t, r.Properties, "the file holds names and IDs, never property values")
	}
	return file
}

// requirePulumiImportFile checks a flat document: no nameTable, no parent
// and no component. It returns the resource names in file order.
func requirePulumiImportFile(t *testing.T, doc []byte) []string {
	t.Helper()
	file := decodePulumiImportFile(t, doc)
	require.Nil(t, file.NameTable, "a flat file needs no nameTable")
	var names []string
	for _, r := range file.Resources {
		require.NotEmpty(t, r.ID)
		require.Nil(t, r.Parent)
		require.Nil(t, r.Component)
		require.Nil(t, r.Remote)
		names = append(names, r.Name)
	}
	return names
}

// pulumiImportExport loads one export of the pack from its embedded files.
// The files of the exports directory are one CUE package.
func pulumiImportExport(t *testing.T, name string) rowexport.Export {
	t.Helper()
	dir := t.TempDir()
	entries, err := fs.ReadDir(pulumipack.Files, pulumiImportExportDir)
	require.NoError(t, err)
	for _, entry := range entries {
		src, err := fs.ReadFile(pulumipack.Files, pulumiImportExportDir+"/"+entry.Name())
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(filepath.Join(dir, entry.Name()), src, 0o644))
	}
	exports, err := rowexport.Load(dir)
	require.NoError(t, err)
	require.Contains(t, exports, name)
	return exports[name]
}

// TestPulumiImportMapCoversLinkedSchemas holds _pulumiImport equal to the
// link table: one entry per GCP schema that declares the gcp.resource key,
// and only Pulumi types that the pack links for that schema.
func TestPulumiImportMapCoversLinkedSchemas(t *testing.T) {
	typeToken := regexp.MustCompile(`^gcp:[A-Za-z]+/[A-Za-z]+:[A-Za-z]+$`)
	var got, want []string
	for schema := range iacGCPLinks {
		want = append(want, "gcp."+schema)
	}
	for _, f := range packTopLevel(t, pulumipack.Files, pulumiImportExportDir) {
		if fieldName(f) != "_pulumiImport" {
			continue
		}
		for schema, types := range iacGCPLinks {
			for _, entry := range fieldsNamed(f.Value, "gcp."+schema) {
				got = append(got, fieldName(entry))
				tokens := stringLiterals(entry.Value, typeToken)
				require.NotEmpty(t, tokens, schema)
				for _, token := range tokens {
					require.Contains(t, types, token, "%s maps to a type that the pack does not link", schema)
				}
			}
		}
	}
	sort.Strings(got)
	sort.Strings(want)
	require.Equal(t, want, got, "_pulumiImport needs one entry per linked GCP schema")
}

// TestPulumiImportDocumentGolden renders hand-made rows through the pack's
// export: every mapped schema, both global types, a zonal cluster, a bucket,
// two names that collide, a resource with two hints, a resource that a
// stack reads, and two rows with no import mapping.
func TestPulumiImportDocumentGolden(t *testing.T) {
	const prod, dev = "example-org/example-network/prod", "example-org/example-apps/dev"
	const project = "projects/example-project/"
	n := 0
	row := func(schema, name, stack, via, readBy string) map[string]any {
		n++
		key, err := json.Marshal(map[string]string{"name": name})
		require.NoError(t, err)
		return map[string]any{
			"resource_id": "resource-" + string(rune('a'+n)), "schema": schema, "kind": "gcp.resource",
			"key": string(key), "stack": stack, "via": via, "read_by": readBy,
		}
	}
	twoHints := row("gcp.#Subnetwork", project+"regions/us-east1/subnetworks/app", prod, "in_network", "")
	secondHint := map[string]any{}
	for k, v := range twoHints {
		secondHint[k] = v
	}
	secondHint["stack"], secondHint["via"] = dev, "in_subnet"
	rows := []map[string]any{
		row("gcp.#Network", project+"global/networks/shared", "", "", prod),
		row("gcp.#Subnetwork", project+"regions/us-central1/subnetworks/app", prod, "in_network", ""),
		twoHints, secondHint,
		row("gcp.#Address", project+"regions/us-central1/addresses/spare-ip", "", "", ""),
		row("gcp.#Address", project+"global/addresses/web-lb-ip", "", "", ""),
		row("gcp.#ForwardingRule", project+"regions/us-central1/forwardingRules/internal-api", prod, "in_network", ""),
		row("gcp.#ForwardingRule", project+"global/forwardingRules/web-http", "", "", ""),
		row("gcp.#Router", project+"regions/us-east1/routers/dev-nat", prod, "in_network", ""),
		row("gcp.#ServiceAccount", project+"serviceAccounts/orders-api@example-project.iam.gserviceaccount.com", "", "", ""),
		row("gcp.#GKECluster", project+"zones/us-central1-a/clusters/batch", prod, "in_subnet", ""),
		row("gcp.#GKECluster", project+"locations/us-central1/clusters/web", "", "", ""),
		row("gcp.#Bucket", "b/example_assets.v2", "", "", ""),
		row("gcp.#Instance", project+"zones/us-central1-a/instances/build-1", "", "", ""),
		{"resource_id": "resource-other", "schema": "other.#Zone", "kind": "other.resource",
			"key": `{"id":"0123"}`, "stack": "", "via": "", "read_by": ""},
	}

	doc, err := pulumiImportExport(t, "pulumi-import").Render(rows)
	require.NoError(t, err)
	found, err := doc.Secrets()
	require.NoError(t, err)
	require.Empty(t, found)

	golden := filepath.Join("testdata", "pulumi_import.golden.json")
	if *updateHelpGolden { // go test ./cmd -run TestPulumiImportDocumentGolden -update
		require.NoError(t, os.WriteFile(golden, doc.Bytes, 0o644))
	}
	want, err := os.ReadFile(golden)
	require.NoError(t, err)
	assert.Equal(t, string(want), string(doc.Bytes))
	names := requirePulumiImportFile(t, doc.Bytes)
	assert.Len(t, names, 12)
	assert.Subset(t, names, []string{"app_1", "app_2", "example-assets-v2", "orders-api"})

	assert.Equal(t, []string{
		"12 resource(s) in the file. Each entry is flat, at the stack root: no parent, no provider, no version.",
		"By type:",
		"  gcp:compute/address:Address: 1",
		"  gcp:compute/forwardingRule:ForwardingRule: 1",
		"  gcp:compute/globalAddress:GlobalAddress: 1",
		"  gcp:compute/globalForwardingRule:GlobalForwardingRule: 1",
		"  gcp:compute/network:Network: 1",
		"  gcp:compute/router:Router: 1",
		"  gcp:compute/subnetwork:Subnetwork: 2",
		"  gcp:container/cluster:Cluster: 2",
		"  gcp:serviceaccount/account:Account: 1",
		"  gcp:storage/bucket:Bucket: 1",
		"Stack hints (the stack manages the network or the subnet of the resource):",
		"  " + dev + ": 1",
		"    app_2 (in_subnet)",
		"  " + prod + ": 5",
		"    internal-api (in_network)",
		"    app_1 (in_network)",
		"    dev-nat (in_network)",
		"    app_2 (in_network)",
		"    batch (in_subnet)",
		"  no hint: 7",
		"    example-assets-v2",
		"    web-lb-ip",
		"    web-http",
		"    shared",
		"    web",
		"    spare-ip",
		"    orders-api",
		"Read by a stack. Before an import into that stack, change its get call into a declaration:",
		"  " + prod + ": shared",
		"No import mapping (2 resource(s), not in the file):",
		`  other.#Zone {"id":"0123"}`,
		`  gcp.#Instance {"name":"projects/example-project/zones/us-central1-a/instances/build-1"}`,
		"Before the import, run `pulumi preview` on the target stack and make sure it is clean. If another stack manages one of these resources, do not import it: it gets two owners.",
		"Next: pulumi import --file {out} --stack <stack>",
	}, doc.Summary)

	// No row gives an empty file and no next step.
	doc, err = pulumiImportExport(t, "pulumi-import").Render(nil)
	require.NoError(t, err)
	assert.JSONEq(t, `{"resources":[]}`, string(doc.Bytes))
	assert.Equal(t, []string{"0 resource(s) in the file. Each entry is flat, at the stack root: no parent, no provider, no version."}, doc.Summary)
}

// TestPulumiImportExportOverFixtures runs the export over both packs'
// fixtures: the stack hint, the stack constraint, and the freshness guard.
func TestPulumiImportExportOverFixtures(t *testing.T) {
	pudlDir := iacWorkspace(t)
	importRecords(t, "shared.json", "gcp.#Network", `[{"kind": "compute#network", "project": "example-project",
		"name": "shared", "selfLink": "`+iacComputeAPI+`projects/example-project/global/networks/shared"}]`)
	const prod = "example-org/example-network/prod"
	outDir := t.TempDir()
	export := func(name string, args ...string) (cliResult, []string) {
		t.Helper()
		out := filepath.Join(outDir, name)
		r := runCLI(t, append(append([]string{"export", "rows", "pulumi-import"}, args...), "--out", out)...)
		if r.Err != nil {
			_, err := os.Stat(out)
			require.True(t, os.IsNotExist(err), "a refused export writes nothing")
			return r, nil
		}
		doc, err := os.ReadFile(out)
		require.NoError(t, err)
		return r, requirePulumiImportFile(t, doc)
	}

	// Every resource in the network that the prod stack manages gets its
	// hint, managed or not. Three of them are unmanaged subnets, and one an
	// unmanaged forwarding rule.
	requireQuery(t, 11, "iac_stack_hint", `"stack":"`+prod+`","via":"in_network"`)
	requireQuery(t, 4, "pulumi_import_row", `"via":"in_network"`, "stack="+prod)

	r, names := export("all.json")
	require.NoError(t, r.Err, r.Stderr)
	assert.Len(t, names, 17)
	assert.Contains(t, r.Stdout, "17 resource(s) in the file.")
	assert.Contains(t, r.Stdout, "  "+prod+": 4\n    internal-api-fr (in_network)\n    app (in_network)\n    gke-nodes (in_network)\n    gke-secure (in_network)\n  no hint: 13\n")
	assert.Contains(t, r.Stdout, "change its get call into a declaration:\n  "+prod+": shared\n")
	assert.Contains(t, r.Stdout, "run `pulumi preview` on the target stack")
	assert.Regexp(t, `Next: pulumi import --file \S+all\.json --stack <stack>`, r.Stdout)
	assert.NotContains(t, r.Stdout, "No import mapping")

	r, names = export("prod.json", "stack="+prod)
	require.NoError(t, r.Err, r.Stderr)
	assert.Equal(t, []string{"internal-api-fr", "app", "gke-nodes", "gke-secure"}, names)
	r, names = export("no-hint.json", "stack=")
	require.NoError(t, r.Err, r.Stderr)
	assert.Len(t, names, 13)
	r, names = export("subnets.json", "schema=gcp.#Subnetwork")
	require.NoError(t, r.Err, r.Stderr)
	assert.Len(t, names, 3)

	// Stale: the state snapshots are two days older than the live ones.
	db, err := sql.Open("sqlite", filepath.Join(pudlDir, "data", "sqlite", "catalog.db"))
	require.NoError(t, err)
	defer db.Close()
	old := time.Now().Add(-48 * time.Hour).Format("2006-01-02 15:04:05.999999999-07:00")
	_, err = db.Exec(`UPDATE observe_snapshots SET created_at = ? WHERE model LIKE 'pulumi-%'`, old)
	require.NoError(t, err)

	r, _ = export("stale.json")
	require.Error(t, r.Err)
	msg := r.Stderr + r.Err.Error()
	assert.Contains(t, msg, "the newest snapshot of pulumi.#Resource (model pulumi-fixture-resources")
	assert.Contains(t, msg, "the limit is 24h0m0s")

	r, names = export("allowed.json", "--allow-stale")
	require.NoError(t, r.Err, r.Stderr)
	assert.Len(t, names, 17)
	assert.Contains(t, r.Stderr, "Stale data: the newest snapshot of pulumi.#Resource")

	// No state snapshot at all: every linked resource would read as unmanaged.
	_, err = db.Exec(`DELETE FROM observe_snapshots WHERE model LIKE 'pulumi-%'`)
	require.NoError(t, err)
	r, _ = export("never.json")
	require.Error(t, r.Err)
	assert.Contains(t, r.Stderr+r.Err.Error(), "no snapshot of pulumi.#Resource exists")
	assert.False(t, strings.Contains(r.Stdout, "Wrote"))
}
