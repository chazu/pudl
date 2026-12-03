package cmd

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/chazu/pudl/internal/graphexport"
)

// iacFixtureModels are the fixture collectors of both packs that the IaC
// coverage tests read: the eight linkable GCP types, two types with no link
// key (firewalls, Kubernetes deployments) and the Pulumi states.
var iacFixtureModels = []string{
	"gcp-fixture-networks", "gcp-fixture-subnets", "gcp-fixture-addresses", "gcp-fixture-routers",
	"gcp-fixture-forwarding-rules", "gcp-fixture-gke-clusters", "gcp-fixture-buckets",
	"gcp-fixture-service-accounts", "gcp-fixture-k8s-deployments", "gcp-fixture-firewalls",
	"pulumi-fixture-resources", "pulumi-fixture-stacks",
}

// iacWorkspace installs the GCP and Pulumi packs and collects their fixtures.
func iacWorkspace(t *testing.T) string {
	t.Helper()
	pudlDir := cliWorkspace(t)
	require.NoError(t, runCLI(t, "pack", "install", "gcp").Err)
	require.NoError(t, runCLI(t, "pack", "install", "pulumi").Err)
	r := runCLI(t, append(append([]string{"check"}, iacFixtureModels...), "--json")...)
	require.NoError(t, r.Err, r.Stdout+r.Stderr)
	return pudlDir
}

// importRecords imports JSON records under one schema.
func importRecords(t *testing.T, name, schema, records string) {
	t.Helper()
	require.NoError(t, os.WriteFile(name, []byte(records), 0o644))
	r := runCLI(t, "import", "--path", name, "--schema", schema)
	require.NoError(t, r.Err, r.Stdout+r.Stderr)
}

const iacComputeAPI = "https://www.googleapis.com/compute/v1/"

// TestPulumiPackIaCStates holds one live resource in each coverage state
// and checks every surface: the relations, the check and the graph counts.
//
//	managed    the prod-vpc network: the prod stack manages it
//	unmanaged  the spare-ip address: no stack names it
//	unmanaged  the shared network: the prod stack only reads it
//	exempt     the default network: a provider default
//	unknown    firewalls and Kubernetes deployments: no listed link kind
func TestPulumiPackIaCStates(t *testing.T) {
	pudlDir := iacWorkspace(t)
	// The fixture state reads this network with a get function
	// (external: true). The GCP fixtures do not hold it.
	importRecords(t, "shared.json", "gcp.#Network", `[{"kind": "compute#network", "project": "example-project",
		"name": "shared", "selfLink": "`+iacComputeAPI+`projects/example-project/global/networks/shared"}]`)

	requireQuery(t, 2, "iac_link_kind", `"kind":"gcp.resource","tool":"pulumi"`)
	requireQuery(t, 1, "iac_link_kind", `"tool":"pulumi"`, "kind=cloudflare.resource")

	const prodStack = `"stack":"example-org/example-network/prod","tool":"pulumi"`
	requireQuery(t, 7, "iac_managed", prodStack+`,"urn":"urn:pulumi:prod::example-network::example:index:Network$gcp:compute/network:Network::prod-vpc"`)

	// Unmanaged: 16 fixture records and the shared network. No state
	// resource, no exempt record and no record without a link key is a row.
	requireQuery(t, 17, "iac_unmanaged", `addresses/spare-ip`)
	requireQuery(t, 1, "iac_unmanaged", `networks/shared`, "schema=gcp.#Network")
	requireQuery(t, 0, "iac_unmanaged", "", "schema=pulumi.#Resource")

	// A stack that only reads a resource does not manage it. The note
	// names the stack.
	const sharedURN = `"urn":"urn:pulumi:prod::example-network::gcp:compute/network:Network::shared"`
	requireQuery(t, 1, "iac_read_by", prodStack+","+sharedURN)
	requireQuery(t, 1, "iac_unmanaged_read_by", prodStack+","+sharedURN)

	requireQuery(t, 1, "iac_exempt", `"reason":"gcp-default-network"`)

	// Unknown: a type with no listed link key is in no relation. The
	// deployment links to a state resource by k8s.object, which is not listed.
	requireQuery(t, 0, "iac_linkable", "", "schema=gcp.#Firewall")
	requireQuery(t, 0, "iac_linkable", "", "schema=gcp.#K8sDeployment")
	requireQuery(t, 3, "iac_linkable", "", "schema=gcp.#Network")

	// pudl ui coverage: the same counts per graph resource.
	g := exportGraph(t)
	require.Equal(t, &graphexport.IaCCoverage{Managed: 7, Unmanaged: 17, Unknown: 8, Exempt: 1}, g.Meta.Coverage.IaC)
	require.Equal(t, g.Meta.Coverage.Resources, 7+17+8+1)

	// The check is off by default: the model does not exist.
	r := runCLI(t, "check", "pulumi-iac-coverage", "--json")
	require.Error(t, r.Err)
	settings := filepath.Join(pudlDir, "schema", "settings.cue")
	require.NoError(t, os.WriteFile(settings, []byte("package models\n\n_pulumiIaCUnmanagedCheck: true\n"), 0o644))
	r = runCLI(t, "check", "pulumi-iac-coverage", "--json")
	require.NoError(t, r.Err, r.Stdout+r.Stderr)
	report := checkedModel(t, r.Stdout)
	require.Len(t, report.Checks, 2)
	unmanaged, readBy := report.Checks[0], report.Checks[1]
	require.Equal(t, "iac-unmanaged", unmanaged.Name)
	require.Equal(t, "warn", unmanaged.Severity)
	require.Equal(t, 17, unmanaged.Count)
	require.False(t, unmanaged.Passed)
	require.Equal(t, "iac-unmanaged-read-by", readBy.Name)
	require.Equal(t, 1, readBy.Count)
}

// TestGCPPackIaCExemptions checks each GCP exemption rule: the default
// network's subnets, the default service accounts, and a forwarding rule
// and an address that GKE made in a project with a managed cluster.
func TestGCPPackIaCExemptions(t *testing.T) {
	iacWorkspace(t)
	const project, other = "projects/example-project/", "projects/example-other/"
	importRecords(t, "subnets.json", "gcp.#Subnetwork", `[
		{"kind": "compute#subnetwork", "project": "example-project", "name": "default",
		 "ipCidrRange": "10.142.0.0/20", "region": "`+iacComputeAPI+project+`regions/us-east1",
		 "network": "`+iacComputeAPI+project+`global/networks/default",
		 "selfLink": "`+iacComputeAPI+project+`regions/us-east1/subnetworks/default"},
		{"kind": "compute#subnetwork", "project": "example-project", "name": "default",
		 "ipCidrRange": "10.142.0.0/20", "region": "`+iacComputeAPI+project+`regions/us-west1",
		 "network": "`+iacComputeAPI+project+`global/networks/prod-vpc",
		 "selfLink": "`+iacComputeAPI+project+`regions/us-west1/subnetworks/default"}]`)
	importRecords(t, "accounts.json", "gcp.#ServiceAccount", `[
		{"project": "example-project", "email": "100000000001-compute@developer.gserviceaccount.com",
		 "name": "`+project+`serviceAccounts/100000000001-compute@developer.gserviceaccount.com"},
		{"project": "example-project", "email": "example-project@appspot.gserviceaccount.com",
		 "name": "`+project+`serviceAccounts/example-project@appspot.gserviceaccount.com"}]`)
	// example-project holds a managed cluster (legacy-public).
	// example-other holds no cluster.
	importRecords(t, "rules.json", "gcp.#ForwardingRule", `[
		{"kind": "compute#forwardingRule", "project": "example-project", "name": "k8s2-fr-abcd1234-shop-web-efgh5678",
		 "selfLink": "`+iacComputeAPI+project+`global/forwardingRules/k8s2-fr-abcd1234-shop-web-efgh5678"},
		{"kind": "compute#forwardingRule", "project": "example-other", "name": "k8s2-fr-abcd1234-shop-web-efgh5678",
		 "selfLink": "`+iacComputeAPI+other+`global/forwardingRules/k8s2-fr-abcd1234-shop-web-efgh5678"}]`)
	importRecords(t, "addresses.json", "gcp.#Address", `[
		{"kind": "compute#address", "project": "example-project", "name": "a0123456789abcdef0123456789abcdef",
		 "address": "203.0.113.77", "status": "IN_USE",
		 "selfLink": "`+iacComputeAPI+project+`regions/us-central1/addresses/a0123456789abcdef0123456789abcdef"}]`)

	// The default network, and its subnet. A subnet named default in
	// another network is not exempt.
	requireQuery(t, 2, "iac_exempt", "", "reason=gcp-default-network")
	requireQuery(t, 1, "iac_unmanaged", `us-west1/subnetworks/default`, "schema=gcp.#Subnetwork", "key="+
		`{"name":"projects/example-project/regions/us-west1/subnetworks/default"}`)
	requireQuery(t, 2, "iac_exempt", "", "reason=gcp-default-service-account")
	requireQuery(t, 2, "gcp_service_account_default", "")
	// GKE-made: both names match, but only one project holds a managed cluster.
	requireQuery(t, 3, "gcp_gke_made", "")
	requireQuery(t, 2, "iac_exempt", "", "reason=gke-managed-cluster")
	requireQuery(t, 1, "iac_unmanaged", `example-other/global/forwardingRules/k8s2-fr`, "schema=gcp.#ForwardingRule", "key="+
		`{"name":"projects/example-other/global/forwardingRules/k8s2-fr-abcd1234-shop-web-efgh5678"}`)
	// 16 fixture records, the other network's subnet and the other
	// project's forwarding rule.
	requireQuery(t, 18, "iac_unmanaged", "")
}
