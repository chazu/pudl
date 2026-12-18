package cmd

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/chazu/pudl/internal/graphexport"
)

// requireGCPHierarchyEdges checks the GCP pack fixtures' resource hierarchy
// in the exported graph: folders placed in their folder or organization,
// the hierarchical firewall policy enforced on its associated folder, and
// organization policies set on their organization, folder or project.
// Organizations and folders have admin roles.
func requireGCPHierarchyEdges(t *testing.T, g graphexport.Graph, l graphLookup) {
	t.Helper()
	const (
		org        = "organizations/222222222222"
		production = "folders/111111111111"
		payments   = "folders/111111111112"
	)
	require.Equal(t, []string{payments + " -> " + production}, l.edges("in_folder"))
	require.Equal(t, []string{production + " -> " + org}, l.edges("in_organization"))
	require.Equal(t, []string{
		"https://www.googleapis.com/compute/v1/locations/global/firewallPolicies/444444444444 -> " + production,
	}, l.edges("enforced_on"))
	require.ElementsMatch(t, []string{
		org + "/policies/compute.requireOsLogin -> " + org,
		production + "/policies/iam.allowedPolicyMemberDomains -> " + production,
		payments + "/policies/compute.requireOsLogin -> " + payments,
		"projects/123456789012/policies/storage.publicAccessPrevention -> ref:projects/123456789012",
	}, l.edges("set_on"), "a project is named by number, which no record resolves")

	admin := map[string][]string{}
	for _, rt := range g.Vocabulary.ResourceTypes {
		if rt.Admin != nil {
			admin[rt.Type] = rt.Admin.Parent
		}
	}
	require.Contains(t, admin, "gcp.organization")
	require.Empty(t, admin["gcp.organization"], "the top of the hierarchy")
	require.Equal(t, []string{"in_folder", "in_organization"}, admin["gcp.folder"])
	require.ElementsMatch(t, []string{org, production, payments}, overviewNatives(g),
		"projects are not collected, so the overview holds the organization and its folders")
}

// overviewNatives returns the native IDs of the graph's administrative
// overview.
func overviewNatives(g graphexport.Graph) []string {
	byID := map[string]string{}
	for _, r := range g.Resources {
		byID[r.ID] = r.NativeID
	}
	var out []string
	for _, id := range graphexport.OverviewIDs(&g) {
		out = append(out, byID[id])
	}
	return out
}
