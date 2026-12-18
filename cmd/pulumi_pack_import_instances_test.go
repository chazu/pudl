package cmd

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	pulumiNewComponents = "pulumi-import-new-components"
	pulumiSubnetType    = "gcp:compute/subnetwork:Subnetwork"
	pulumiRouterType    = "gcp:compute/router:Router"
	pulumiSiteType      = "example:index:Site"
	pulumiSiteShape     = "urn:pulumi:prod::example-network::example:index:Site::east"
)

// newComponentEntries decodes a document and returns its component entries
// (type by name) and the parent of each resource that has one. A component
// entry holds no id, no parent and no remote. A parent is a component entry
// that comes before its child.
func newComponentEntries(t *testing.T, doc []byte) (components, parents map[string]string, resources int) {
	t.Helper()
	file := decodePulumiImportFile(t, doc)
	require.Nil(t, file.NameTable, "a new instance needs no nameTable")
	components, parents = map[string]string{}, map[string]string{}
	for _, r := range file.Resources {
		require.Nil(t, r.Remote, "state does not show a provider component")
		if r.Component != nil {
			require.True(t, *r.Component)
			require.Empty(t, r.ID, "a component has no id")
			require.Nil(t, r.Parent)
			components[r.Name] = r.Type
			continue
		}
		resources++
		require.NotEmpty(t, r.ID)
		if r.Parent != nil {
			require.Contains(t, components, *r.Parent)
			parents[r.Name] = *r.Parent
		}
	}
	return components, parents, resources
}

// TestPulumiComponentShapes reads the shapes of the fixture state: two
// instances of one shape, an instance with another child set, a shape with
// one instance, and the instances that give no shape.
func TestPulumiComponentShapes(t *testing.T) {
	iacWorkspace(t)
	const prod = "example-org/example-network/prod"
	const root = "urn:pulumi:prod::example-network::pulumi:pulumi:Stack::example-network-prod"

	// Four components in the prod stack, one in the dev stack. The root
	// resource of a stack is no component.
	requireQuery(t, 5, "pulumi_component", `"name":"east"`)
	// core holds a child component and a child named prod-vpc. core-subnets
	// holds core-a. The dev stack's app holds checkout.
	requireQuery(t, 4, "pulumi_component_no_pattern", `"reason":"child-component","urn":"urn:pulumi:prod::example-network::example:index:Network::core"`)
	requireQuery(t, 3, "pulumi_component_no_pattern", "", "reason=child-name")

	// east and west hold the same children: one shape, named by east.
	requireQuery(t, 2, "pulumi_component_shape_of", "", "shape="+pulumiSiteShape)
	requireQuery(t, 2, "pulumi_component_shape", `"child_type":"`+pulumiRouterType+`","confidence":"seen","instances":2,"shape":"`+pulumiSiteShape+`","stack":"`+prod+`","suffix":"-router","type":"`+pulumiSiteType+`"`)
	requireQuery(t, 1, "pulumi_component_shape", "", "child_type="+pulumiSubnetType, "suffix=-subnet")

	// A third Site with a subnet only is a shape of its own, seen once. So
	// is the one instance of another component type.
	site := "urn:pulumi:prod::example-network::example:index:Site::"
	importRecords(t, "state.json", "pulumi.#Resource", `[
		{"urn": "`+site+`south", "stack": "`+prod+`", "type": "`+pulumiSiteType+`", "name": "south",
		 "depth": 1, "custom": false, "external": false, "parent": "`+root+`"},
		{"urn": "urn:pulumi:prod::example-network::example:index:Site$`+pulumiSubnetType+`::south-subnet", "stack": "`+prod+`",
		 "type": "`+pulumiSubnetType+`", "name": "south-subnet", "nameSuffix": "-subnet",
		 "depth": 2, "custom": true, "external": false, "parent": "`+site+`south"},
		{"urn": "urn:pulumi:prod::example-network::example:index:Gateway::lone", "stack": "`+prod+`", "type": "example:index:Gateway",
		 "name": "lone", "depth": 1, "custom": false, "external": false, "parent": "`+root+`"},
		{"urn": "urn:pulumi:prod::example-network::example:index:Gateway$gcp:compute/address:Address::lone-ip", "stack": "`+prod+`",
		 "type": "gcp:compute/address:Address", "name": "lone-ip", "nameSuffix": "-ip",
		 "depth": 2, "custom": true, "external": false, "parent": "urn:pulumi:prod::example-network::example:index:Gateway::lone"}]`)
	requireQuery(t, 4, "pulumi_component_shape", "")
	requireQuery(t, 2, "pulumi_component_shape", `"shape":"`+site+`south"`, "confidence=low", "instances=1")
	requireQuery(t, 2, "pulumi_component_shape", "", "confidence=seen", "instances=2")
	requireQuery(t, 1, "pulumi_component_shape", `"suffix":"-ip","type":"example:index:Gateway"`, "confidence=low", "child_type=gcp:compute/address:Address")
}

// TestPulumiImportNewComponentsOverFixtures runs the export over both packs'
// fixtures. The prod stack holds two instances of one shape: a subnet named
// <name>-subnet and a router named <name>-router. The network that the
// stack manages holds one full match, one partial match and one router with
// a name that does not fit.
func TestPulumiImportNewComponentsOverFixtures(t *testing.T) {
	iacWorkspace(t)
	const prod = "example-org/example-network/prod"
	const project = "projects/example-project/"
	const region = iacComputeAPI + project + "regions/us-central1"
	const network = iacComputeAPI + project + "global/networks/prod-vpc"
	subnet := func(name string) string {
		return `{"kind": "compute#subnetwork", "project": "example-project", "name": "` + name + `", "ipCidrRange": "10.90.0.0/24",
			"region": "` + region + `", "network": "` + network + `", "selfLink": "` + region + `/subnetworks/` + name + `"}`
	}
	router := func(name string) string {
		return `{"kind": "compute#router", "project": "example-project", "name": "` + name + `",
			"region": "` + region + `", "network": "` + network + `", "selfLink": "` + region + `/routers/` + name + `"}`
	}
	importRecords(t, "subnets.json", "gcp.#Subnetwork", "["+subnet("north-subnet")+","+subnet("south-subnet")+"]")
	importRecords(t, "routers.json", "gcp.#Router", "["+router("north-router")+","+router("edge-nat")+"]")

	out := filepath.Join(t.TempDir(), "instances.json")
	r := runCLI(t, "export", "rows", pulumiNewComponents, "stack="+prod, "--out", out)
	require.NoError(t, r.Err, r.Stderr)
	doc, err := os.ReadFile(out)
	require.NoError(t, err)
	components, parents, resources := newComponentEntries(t, doc)
	assert.Equal(t, map[string]string{"north": pulumiSiteType}, components)
	assert.Equal(t, map[string]string{"north-subnet": "north", "north-router": "north"}, parents)
	// Three fixture subnets, the fixture forwarding rule in prod-vpc and the
	// four records above.
	assert.Equal(t, 8, resources)

	assert.Contains(t, r.Stdout, "8 resource(s) in the file, and 1 new component instance(s) that hold 2 of them.")
	assert.Contains(t, r.Stdout, "New component instances (component type, then the children):\n"+
		"  north: "+pulumiSiteType+" (stack "+prod+", shape seen in 2 instances)\n"+
		"    north-router ("+pulumiRouterType+")\n    north-subnet ("+pulumiSubnetType+")\n")
	assert.Contains(t, r.Stdout, "Partial matches (the resources are flat):\n"+
		"  south: "+pulumiSiteType+" (shape seen in 2 instance(s)): found south-subnet\n"+
		"    no resource for "+pulumiRouterType+" south-router\n")
	assert.Contains(t, r.Stdout, "Names that fit no component child (the resources are flat):\n")
	assert.Contains(t, r.Stdout, "  edge-nat ("+pulumiRouterType+"): a child is "+pulumiSiteType+" <name>-router\n")
	assert.Contains(t, r.Stdout, "  app ("+pulumiSubnetType+"): a child is "+pulumiSiteType+" <name>-subnet\n")
	assert.NotContains(t, r.Stdout, "Full matches that the file does not use")
	assert.Contains(t, r.Stdout, "No entry sets remote")
	assert.Contains(t, r.Stdout, "write each component call in the program by hand")
	assert.Contains(t, r.Stdout, "--generate-code=false")

	// A resource with no stack hint fits no shape: the file is flat.
	out = filepath.Join(t.TempDir(), "flat.json")
	r = runCLI(t, "export", "rows", pulumiNewComponents, "stack=", "--out", out)
	require.NoError(t, r.Err, r.Stderr)
	doc, err = os.ReadFile(out)
	require.NoError(t, err)
	assert.Len(t, requirePulumiImportFile(t, doc), 12)
}

// TestPulumiImportNewComponentsNeverGuesses renders hand-made rows: a full
// match, and each case that keeps a full match out of the file.
func TestPulumiImportNewComponentsNeverGuesses(t *testing.T) {
	const prod, dev = "example-org/example-network/prod", "example-org/example-apps/dev"
	const subnets, routers = "projects/example-project/regions/us-central1/subnetworks/", "projects/example-project/regions/us-central1/routers/"
	var rows, containers []map[string]any
	add := func(id, schema, name, stack, container string) {
		rows = append(rows, importRow(t, id, schema, name, stack, "in_network"))
		containers = append(containers, map[string]any{"resource_id": id, "container": container, "via": "in_network"})
	}
	pair := func(name, stack, container string) {
		add(name+"-s", "gcp.#Subnetwork", subnets+name+"-subnet", stack, container)
		add(name+"-r", "gcp.#Router", routers+name+"-router", stack, container)
	}
	pair("good", prod, "net-1")
	// The subnet is in a second container too: still one match.
	containers = append(containers, map[string]any{"resource_id": "good-s", "container": "subnet-1", "via": "in_subnet"})
	// Two subnets with one name: the child has more than one resource.
	pair("double", prod, "net-1")
	add("double-s2", "gcp.#Subnetwork", "projects/example-project/regions/us-east1/subnetworks/double-subnet", prod, "net-1")
	// The same two names in two networks: two instances named twin.
	pair("twin", prod, "net-1")
	add("twin-s2", "gcp.#Subnetwork", "projects/example-project/regions/us-east1/subnetworks/twin-subnet", prod, "net-2")
	add("twin-r2", "gcp.#Router", "projects/example-project/regions/us-east1/routers/twin-router", prod, "net-2")
	// A bucket has the name of the new instance.
	pair("taken", prod, "net-1")
	rows = append(rows, importRow(t, "taken-b", "gcp.#Bucket", "b/taken", "", ""))
	// The dev stack has seen its shape once.
	add("lone-a", "gcp.#Address", "projects/example-project/regions/us-central1/addresses/lone-ip", dev, "net-3")
	// The subnet also fits a second shape, alone.
	pair("amb", prod, "net-1")

	shape := func(id, stack, typ, child, suffix string, n int, confidence string) map[string]any {
		return map[string]any{"shape": id, "stack": stack, "type": typ, "child_type": child, "suffix": suffix, "instances": n, "confidence": confidence}
	}
	with := map[string][]map[string]any{"containers": containers, "shapes": {
		shape(pulumiSiteShape, prod, pulumiSiteType, pulumiSubnetType, "-subnet", 2, "seen"),
		shape(pulumiSiteShape, prod, pulumiSiteType, pulumiRouterType, "-router", 2, "seen"),
		shape("urn:gateway", dev, "example:index:Gateway", "gcp:compute/address:Address", "-ip", 1, "low"),
		shape("urn:edge", prod, "example:index:Edge", pulumiSubnetType, "b-subnet", 3, "seen"),
	}}

	doc, err := pulumiImportExport(t, pulumiNewComponents).RenderWith(rows, with)
	require.NoError(t, err)
	found, err := doc.Secrets()
	require.NoError(t, err)
	require.Empty(t, found)
	components, parents, resources := newComponentEntries(t, doc.Bytes)
	assert.Equal(t, map[string]string{"good": pulumiSiteType}, components)
	assert.Equal(t, map[string]string{"good-subnet": "good", "good-router": "good"}, parents)
	assert.Equal(t, len(rows), resources)

	summary := map[string]bool{}
	for _, line := range doc.Summary {
		summary[line] = true
	}
	for _, line := range []string{
		"15 resource(s) in the file, and 1 new component instance(s) that hold 2 of them. The other resources are flat, at the stack root. No provider, no version.",
		"  good: " + pulumiSiteType + " (stack " + prod + ", shape seen in 2 instances)",
		"Full matches that the file does not use (the resources are flat):",
		"  twin: " + pulumiSiteType + ": the name twin would be in the file twice",
		"  taken: " + pulumiSiteType + ": the name taken would be in the file twice",
		"  lone: example:index:Gateway: the shape is seen in one instance only",
		"  double: " + pulumiSiteType + " (shape seen in 2 instance(s)): found double-router, double-subnet_1, double-subnet_2",
		"    more than one resource for " + pulumiSubnetType + " double-subnet",
		"  amb: " + pulumiSiteType + ": amb-subnet fits more than one new instance",
		"  am: example:index:Edge: amb-subnet fits more than one new instance",
	} {
		assert.True(t, summary[line], "the summary needs the line %q:\n%v", line, doc.Summary)
	}

	// No shape gives the flat file.
	doc, err = pulumiImportExport(t, pulumiNewComponents).RenderWith(rows, map[string][]map[string]any{"containers": containers})
	require.NoError(t, err)
	assert.Len(t, requirePulumiImportFile(t, doc.Bytes), len(rows))
}
