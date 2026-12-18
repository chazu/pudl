package cmd

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"text/template"

	"github.com/stretchr/testify/require"
)

// argocdFixtures is the directory of the Argo CD pack's fixtures, made
// absolute before a test changes into its workspace.
var argocdFixtures, _ = filepath.Abs("../packs/argocd/populators/argocd")

// argocdClusterRecords are the argocd.#Cluster records the cluster Secret
// fixtures yield: the Secrets in the argocd namespace that are cluster
// Secrets with a decodable name and server. The hostile Secret's server
// loses its userinfo.
var argocdClusterRecords = map[string]map[string]any{
	"prod-private": {
		"cluster": argocdFixtureCluster, "name": "prod-private",
		"server": "https://198.51.100.30", "serverHost": "198.51.100.30",
	},
	"local": {
		"cluster": argocdFixtureCluster, "name": "local", "server": "https://kubernetes.default.svc",
	},
	"hostile-cluster": {
		"cluster": argocdFixtureCluster, "name": "hostile-cluster",
		"server": "https://hostile.example.com:443/", "serverHost": "hostile.example.com",
	},
}

// clusterRecords keys the stored argocd.#Cluster records by name.
func clusterRecords(t *testing.T) map[string]map[string]any {
	t.Helper()
	out := map[string]map[string]any{}
	for _, rec := range storedRecords(t, "argocd.#Cluster") {
		out[rec["name"].(string)] = rec
	}
	return out
}

// secretMarkers lists, for every Secret in the cluster Secret fixtures,
// each data value the collector must not keep, both base64 and decoded:
// every key but name and server, and all keys of a Secret it drops.
func secretMarkers(t *testing.T) []string {
	t.Helper()
	var markers []string
	for _, f := range []string{"clusters.json", "clusters-hostile.json"} {
		raw, err := os.ReadFile(filepath.Join(argocdFixtures, f))
		require.NoError(t, err)
		var list struct {
			Items []struct {
				Metadata struct{ Name string }
				Data     map[string]string
			}
		}
		require.NoError(t, json.Unmarshal(raw, &list))
		for _, item := range list.Items {
			kept := item.Metadata.Name == "cluster-prod-private" || item.Metadata.Name == "cluster-local" ||
				item.Metadata.Name == "cluster-hostile"
			for k, v := range item.Data {
				if kept && (k == "name" || k == "server") {
					continue
				}
				markers = append(markers, v)
				if decoded, err := base64.StdEncoding.DecodeString(v); err == nil {
					markers = append(markers, string(decoded))
				}
			}
		}
	}
	require.NotEmpty(t, markers)
	return markers
}

// TestArgoCDPackFixtureClusters runs the cluster Secret fixture collector:
// one record per cluster Secret in the argocd namespace, with the decoded
// name and server only. The sandbox namespace is outside
// _argocdNamespaces; a repository Secret, an unlabelled Secret and one
// whose name is not base64 are dropped.
func TestArgoCDPackFixtureClusters(t *testing.T) {
	argocdWorkspace(t, "argocd-fixture-clusters")
	require.Equal(t, argocdClusterRecords, clusterRecords(t))

	named := map[string]string{}
	for _, args := range queryArgs(t, "argocd_named_cluster") {
		require.Equal(t, argocdFixtureCluster, args["cluster"])
		named[args["name"].(string)] = args["host"].(string)
	}
	require.Equal(t, map[string]string{
		"prod-private":    "198.51.100.30",
		"local":           argocdFixtureCluster,
		"hostile-cluster": "hostile.example.com",
	}, named, "a Secret for the in-cluster server names the cluster Argo CD runs in")
}

// TestArgoCDPackClusterSecretsKeepNameAndServer checks that the cluster
// Secret collector keeps data.name and data.server and nothing else: no
// config, no other data key, no metadata, in either form, anywhere under
// the workspace.
func TestArgoCDPackClusterSecretsKeepNameAndServer(t *testing.T) {
	pudlDir := argocdWorkspace(t, "argocd-fixture-clusters")
	for name, rec := range clusterRecords(t) {
		for k := range rec {
			require.Contains(t, []string{"cluster", "name", "server", "serverHost"}, k, "%s keeps %s", name, k)
		}
	}
	requireNoPlanted(t, pudlDir, append(secretMarkers(t), "FAKE-ARGO")...)
}

// TestArgoCDPackDestinationByName checks that a destination given by name
// resolves through the cluster Secrets: edge-proxy names prod-private, so
// with the Secrets' records it deploys there, and without them it has no
// target host.
func TestArgoCDPackDestinationByName(t *testing.T) {
	argocdWorkspace(t, append(append([]string{}, argocdGraphModels...), "argocd-fixture-clusters")...)
	names := appNames(t)
	hosts := map[string]string{}
	for _, args := range queryArgs(t, "argocd_app_target_host") {
		hosts[names[args["resource_id"].(string)]] = args["host"].(string)
	}
	require.Equal(t, "198.51.100.30", hosts["edge-proxy"])

	g := exportGraph(t)
	requireCompleteVocabulary(t, g)
	const prod = "gcp.container.cluster:prod-private"
	require.Contains(t, argocdEdges(g, "deploys_to"), "argocd.application:edge-proxy -> "+prod)
	for _, r := range g.Resources {
		require.NotEqual(t, "argocd.cluster", r.Type, "a cluster Secret's record draws no node")
	}
}

// TestArgoCDPackLiveClusters runs the live cluster collector against the
// fake kubectl. It lists the Secrets of the argocd namespace with the
// cluster label and a go-template. The test renders that template over
// the fixtures as kubectl would: the output holds no credential, and the
// records match the fixture collector's.
func TestArgoCDPackLiveClusters(t *testing.T) {
	log := useFakeKubectl(t)
	empty := filepath.Join(t.TempDir(), "empty.json")
	require.NoError(t, os.WriteFile(empty, []byte(`{"items":[]}`), 0o600))
	t.Setenv("ARGOCD_SECRETS", empty)
	cliWorkspace(t)
	r := runCLI(t, "pack", "install", "k8s", "argocd")
	require.NoError(t, r.Err, r.Stdout+r.Stderr)
	r = runCLI(t, "check", "argocd-clusters", "--json")
	require.NoError(t, r.Err, r.Stdout+r.Stderr)

	calls, err := os.ReadFile(log)
	require.NoError(t, err)
	const prefix = "get secrets -n argocd -l argocd.argoproj.io/secret-type=cluster -o go-template="
	var tmpl string
	for _, line := range strings.Split(string(calls), "\n") {
		if strings.HasPrefix(line, prefix) {
			tmpl = strings.TrimPrefix(line, prefix)
		}
	}
	require.NotEmpty(t, tmpl, "calls:\n%s", calls)

	// Render the template over both fixtures as one List.
	var items []any
	for _, f := range []string{"clusters.json", "clusters-hostile.json"} {
		raw, err := os.ReadFile(filepath.Join(argocdFixtures, f))
		require.NoError(t, err)
		var list map[string]any
		require.NoError(t, json.Unmarshal(raw, &list))
		items = append(items, list["items"].([]any)...)
	}
	var out bytes.Buffer
	require.NoError(t, template.Must(template.New("secrets").Parse(tmpl)).Execute(&out, map[string]any{"items": items}))
	require.True(t, json.Valid(out.Bytes()), out.String())
	for _, m := range []string{"config", "password", "project", "managedFields", "annotations"} {
		require.NotContains(t, out.String(), m)
	}
	rendered := filepath.Join(t.TempDir(), "secrets.json")
	require.NoError(t, os.WriteFile(rendered, out.Bytes(), 0o600))
	t.Setenv("ARGOCD_SECRETS", rendered)

	r = runCLI(t, "check", "argocd-clusters", "--json")
	require.NoError(t, r.Err, r.Stdout+r.Stderr)
	want := map[string]map[string]any{}
	for name, rec := range argocdClusterRecords {
		want[name] = map[string]any{}
		for k, v := range rec {
			want[name][k] = v
		}
		want[name]["cluster"] = k8sFixtureHost
	}
	require.Equal(t, want, clusterRecords(t))
}
