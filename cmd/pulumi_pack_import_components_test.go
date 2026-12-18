package cmd

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const pulumiIntoComponents = "pulumi-import-into-components"

// importRow makes one pulumi_import_row row for a GCP resource.
func importRow(t *testing.T, id, schema, name, stack, via string) map[string]any {
	t.Helper()
	key, err := json.Marshal(map[string]string{"name": name})
	require.NoError(t, err)
	return map[string]any{
		"resource_id": id, "schema": schema, "kind": "gcp.resource",
		"key": string(key), "stack": stack, "via": via, "read_by": "",
	}
}

// TestPulumiImportIntoComponentsDocument renders hand-made rows and hints:
// one hint gives a parent, and zero or several hints leave the entry flat.
func TestPulumiImportIntoComponentsDocument(t *testing.T) {
	const prod, dev = "example-org/example-network/prod", "example-org/example-apps/dev"
	const subnets = "projects/example-project/regions/us-central1/subnetworks/"
	const prodURN = "urn:pulumi:prod::example-network::example:index:Network$example:index:Subnets::"
	const devURN = "urn:pulumi:dev::example-apps::example:index:Subnets::"
	rows := []map[string]any{
		importRow(t, "r-one", "gcp.#Subnetwork", subnets+"one", prod, "in_network"),
		importRow(t, "r-two", "gcp.#Subnetwork", subnets+"two", prod, "in_network"),
		importRow(t, "r-several", "gcp.#Subnetwork", subnets+"several", prod, "in_network"),
		importRow(t, "r-none", "gcp.#Subnetwork", subnets+"none", prod, "in_network"),
		importRow(t, "r-other", "gcp.#Subnetwork", subnets+"other", prod, "in_network"),
		importRow(t, "r-dev", "gcp.#Subnetwork", subnets+"dev", dev, "in_network"),
		importRow(t, "r-plain", "gcp.#Bucket", "b/plain", "", ""),
	}
	hint := func(id, urn, stack string) map[string]any {
		return map[string]any{"resource_id": id, "component_urn": urn, "stack": stack}
	}
	with := map[string][]map[string]any{"hints": {
		hint("r-one", prodURN+"core", prod),
		hint("r-two", prodURN+"core", prod),
		hint("r-several", prodURN+"core", prod),
		hint("r-several", prodURN+"edge", prod),
		// The component is in a stack that is no stack hint of the resource.
		hint("r-other", devURN+"core", dev),
		// A second component named core, in another stack.
		hint("r-dev", devURN+"core", dev),
		// A hint for a resource that is not in the rows.
		hint("r-managed", prodURN+"core", prod),
	}}

	doc, err := pulumiImportExport(t, pulumiIntoComponents).RenderWith(rows, with)
	require.NoError(t, err)
	found, err := doc.Secrets()
	require.NoError(t, err)
	require.Empty(t, found)

	file := decodePulumiImportFile(t, doc.Bytes)
	assert.Equal(t, map[string]string{"core__parent_1": devURN + "core", "core__parent_2": prodURN + "core"}, file.NameTable)
	parents := map[string]string{}
	for _, r := range file.Resources {
		require.NotEmpty(t, r.ID)
		require.Nil(t, r.Component)
		require.Nil(t, r.Remote)
		require.NotContains(t, file.NameTable, r.Name, "a nameTable name must not be a resource name")
		if r.Parent != nil {
			require.Contains(t, file.NameTable, *r.Parent)
			parents[r.Name] = *r.Parent
		}
	}
	assert.Len(t, file.Resources, 7)
	assert.Equal(t, map[string]string{"one": "core__parent_2", "two": "core__parent_2", "dev": "core__parent_1"}, parents)

	assert.Equal(t, []string{
		"7 resource(s) in the file. 3 have a parent: a component that the stack holds. The others are flat, at the stack root. No provider, no version.",
		"By type:",
		"  gcp:compute/subnetwork:Subnetwork: 6",
		"  gcp:storage/bucket:Bucket: 1",
		"Parents (the nameTable holds the URN of each component):",
		"  core__parent_1: " + devURN + "core (stack " + dev + "): 1",
		"    dev",
		"  core__parent_2: " + prodURN + "core (stack " + prod + "): 2",
		"    one",
		"    two",
		"Several component hints (1 resource(s), flat: pudl does not choose a component):",
		"  several:",
		"    " + prodURN + "core",
		"    " + prodURN + "edge",
		"The parents are in 2 stacks (" + dev + ", " + prod + "). An import takes one stack: write one file for each stack with stack=<name>.",
		"Stack hints (the stack manages the network or the subnet of the resource):",
		"  " + dev + ": 1",
		"    dev (in_network)",
		"  " + prod + ": 5",
		"    none (in_network)",
		"    one (in_network)",
		"    other (in_network)",
		"    several (in_network)",
		"    two (in_network)",
		"  no hint: 1",
		"    plain",
		"Before the import, run `pulumi preview` on the target stack and make sure it is clean. If another stack manages one of these resources, do not import it: it gets two owners.",
		"After the import, declare each child inside its component by hand, with the name from this file. pudl writes no program code.",
		"Next: pulumi import --file {out} --stack <stack> --generate-code=false",
	}, doc.Summary)

	// No hint at all gives the flat file, with no nameTable.
	doc, err = pulumiImportExport(t, pulumiIntoComponents).RenderWith(rows, nil)
	require.NoError(t, err)
	assert.Len(t, requirePulumiImportFile(t, doc.Bytes), 7)
	assert.Contains(t, doc.Summary[0], "0 have a parent")
}

// TestPulumiImportIntoComponentsOverFixtures runs the export over both
// packs' fixtures. The prod stack holds a component whose child subnet is in
// the prod-vpc network, so each unmanaged subnet of that network gets it as
// its parent.
func TestPulumiImportIntoComponentsOverFixtures(t *testing.T) {
	iacWorkspace(t)
	const prod = "example-org/example-network/prod"
	const component = "urn:pulumi:prod::example-network::example:index:Network$example:index:Subnets::core-subnets"
	const project = "projects/example-project/"

	// No component child has a live record in the fixtures: no hint.
	requireQuery(t, 0, "iac_component_hint", "")
	// The live record of the subnet that the component holds.
	importRecords(t, "core-a.json", "gcp.#Subnetwork", `[{"kind": "compute#subnetwork", "project": "example-project",
		"name": "core-a", "ipCidrRange": "10.90.0.0/24", "region": "`+iacComputeAPI+project+`regions/us-central1",
		"network": "`+iacComputeAPI+project+`global/networks/prod-vpc",
		"selfLink": "`+iacComputeAPI+project+`regions/us-central1/subnetworks/core-a"}]`)

	// Every resource in the network has the hint, managed or not. The
	// stack's root resource is the parent of the other managed resources,
	// and it is no component.
	requireQuery(t, 12, "iac_component_hint", `"stack":"`+prod+`"`, "component_urn="+component)
	requireQuery(t, 12, "iac_component_hint", "")

	out := filepath.Join(t.TempDir(), "children.json")
	r := runCLI(t, "export", "rows", pulumiIntoComponents, "stack="+prod, "--out", out)
	require.NoError(t, r.Err, r.Stderr)
	doc, err := os.ReadFile(out)
	require.NoError(t, err)
	file := decodePulumiImportFile(t, doc)
	assert.Equal(t, map[string]string{"core-subnets__parent": component}, file.NameTable)
	require.Len(t, file.Resources, 4)
	for _, res := range file.Resources {
		require.NotNil(t, res.Parent, res.Name)
		assert.Equal(t, "core-subnets__parent", *res.Parent)
	}
	assert.Contains(t, r.Stdout, "4 resource(s) in the file. 4 have a parent")
	assert.Contains(t, r.Stdout, "  core-subnets__parent: "+component+" (stack "+prod+"): 4\n    internal-api-fr\n    app\n    gke-nodes\n    gke-secure\n")
	assert.Contains(t, r.Stdout, "--generate-code=false")

	// Resources with no stack hint have no component hint: the file is flat.
	out = filepath.Join(t.TempDir(), "flat.json")
	r = runCLI(t, "export", "rows", pulumiIntoComponents, "stack=", "--out", out)
	require.NoError(t, r.Err, r.Stderr)
	doc, err = os.ReadFile(out)
	require.NoError(t, err)
	assert.Len(t, requirePulumiImportFile(t, doc), 12)

	// The flat export sets no parent, whatever the hints are.
	out = filepath.Join(t.TempDir(), "default.json")
	r = runCLI(t, "export", "rows", "pulumi-import", "stack="+prod, "--out", out)
	require.NoError(t, r.Err, r.Stderr)
	doc, err = os.ReadFile(out)
	require.NoError(t, err)
	assert.Len(t, requirePulumiImportFile(t, doc), 4)
}
