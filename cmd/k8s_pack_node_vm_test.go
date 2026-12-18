package cmd

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
)

// k8sNodeRecord is a kubectl Node with the given name, UID and providerID.
func k8sNodeRecord(name, uid, providerID string) string {
	return fmt.Sprintf(`{"apiVersion": "v1", "kind": "Node", "cluster": "34.1.2.3",
		"metadata": {"name": %q, "uid": %q}, "spec": {"providerID": %q}}`, name, uid, providerID)
}

// TestK8sNodesLinkToTheirVMs installs the GCP, AWS and Kubernetes packs,
// collects the GCE and EC2 instance fixtures and imports three Nodes: one
// on a GCE instance, one on an EC2 instance and one on another provider.
// Each of the first two is one graph node with its VM (kind cloud.vm); the
// third stays alone.
func TestK8sNodesLinkToTheirVMs(t *testing.T) {
	cliWorkspace(t)
	r := runCLI(t, "pack", "install", "gcp", "aws", "k8s")
	require.NoError(t, r.Err, r.Stdout+r.Stderr)
	r = runCLI(t, "check", "gcp-fixture-instances", "aws-fixture-instances", "--json")
	require.NoError(t, r.Err, r.Stdout+r.Stderr)

	records := t.TempDir()
	importLabRecord(t, records, "gce-node", "k8s.#Node",
		k8sNodeRecord("gce-node", "uid-gce", "gce://example-project/us-central1-c/batch-worker-1"))
	importLabRecord(t, records, "ec2-node", "k8s.#Node",
		k8sNodeRecord("ec2-node", "uid-ec2", "aws:///us-east-1a/i-0aa00000000000001"))
	importLabRecord(t, records, "other-node", "k8s.#Node",
		k8sNodeRecord("other-node", "uid-other", "azure:///subscriptions/s/resourceGroups/g/providers/Microsoft.Compute/virtualMachines/other-node"))

	g := exportGraph(t)
	require.Empty(t, g.Meta.Warnings)
	groups := map[string][]string{}
	var alone []string
	for _, res := range g.Resources {
		schemas := k8sNodeSchemas(res)
		hasNode := false
		for _, s := range schemas {
			hasNode = hasNode || s == "k8s.#Node"
		}
		switch {
		case !hasNode:
		case len(res.Representations) > 0:
			groups[res.Type+":"+res.Name] = schemas
		default:
			alone = append(alone, res.Name)
		}
	}
	require.Equal(t, map[string][]string{
		"gcp.compute.instance:batch-worker-1":  {"gcp.#ComputeInstance", "k8s.#Node"},
		"aws.ec2.instance:i-0aa00000000000001": {"aws.#EC2Instance", "k8s.#Node"},
	}, groups)
	require.Equal(t, []string{"other-node"}, alone, "a node on another provider links to no VM")
}
