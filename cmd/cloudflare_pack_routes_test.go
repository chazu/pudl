package cmd

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// TestCloudflarePackTunnelRoutesAndR2Domains checks the records of the
// tunnel route and R2 domain fixture collectors, and their graph edges: a
// route in its tunnel and serving the DNS record of its hostname, a bucket
// public at each enabled domain. The fixtures follow the field names of
// Cloudflare's API docs, not a live account.
func TestCloudflarePackTunnelRoutesAndR2Domains(t *testing.T) {
	pudlDir := cloudflareWorkspace(t)

	routes := byField(storedRecords(t, "cloudflare.#TunnelRoute"), "name")
	require.Len(t, routes, 3, "the locally configured tunnel has no routes")
	require.Equal(t, map[string]any{
		"account_id": cloudflareFixtureAccount, "tunnel_id": cloudflareFixtureTunnel, "index": 0.0,
		"hostname": "app.example.com", "service": "http://localhost:8080", "name": "app.example.com",
	}, routes["app.example.com"], "no originRequest")
	require.Equal(t, "^/console", routes["admin.example.com ^/console"]["path"])
	require.Equal(t, map[string]any{
		"account_id": cloudflareFixtureAccount, "tunnel_id": cloudflareFixtureTunnel, "index": 2.0,
		"service": "http_status:404", "name": "catch-all",
	}, routes["catch-all"])

	domains := byField(storedRecords(t, "cloudflare.#R2BucketDomain"), "domain")
	require.Len(t, domains, 4)
	require.Equal(t, map[string]any{
		"account_id": cloudflareFixtureAccount, "bucket": "shop-assets", "kind": "managed",
		"domain": "pub-00000000000000000000000000000001.r2.dev", "enabled": true,
	}, domains["pub-00000000000000000000000000000001.r2.dev"], "no bucketId")
	require.Equal(t, map[string]any{
		"account_id": cloudflareFixtureAccount, "bucket": "shop-assets", "kind": "custom",
		"domain": "assets.example.com", "enabled": true, "ownership_status": "active", "ssl_status": "active",
		"min_tls": "1.2", "zone_id": cloudflareFixtureZoneCom, "zone_name": "example.com",
	}, domains["assets.example.com"], "no ciphers")
	require.Equal(t, false, domains["pub-00000000000000000000000000000002.r2.dev"]["enabled"])
	requireNoPlanted(t, pudlDir, "FAKE-CF")

	names := map[string]string{}
	for relation, arg := range map[string]string{
		"cloudflare_tunnel": "name", "cloudflare_r2_bucket": "name", "cloudflare_r2_domain": "domain",
	} {
		for _, args := range queryArgs(t, relation) {
			names[args["resource_id"].(string)] = args[arg].(string)
		}
	}
	for _, args := range queryArgs(t, "cloudflare_tunnel_route") {
		names[args["resource_id"].(string)] = "route " + args["hostname"].(string)
	}
	for _, args := range queryArgs(t, "cloudflare_dns_record") {
		names[args["resource_id"].(string)] = args["type"].(string) + " " + args["name"].(string)
	}

	require.ElementsMatch(t, []string{
		"route app.example.com -> shop-prod", "route admin.example.com -> shop-prod", "route  -> shop-prod",
	}, edgeNames(t, "in_tunnel", names))
	require.ElementsMatch(t, []string{
		"route app.example.com -> CNAME app.example.com", "route admin.example.com -> CNAME admin.example.com",
	}, edgeNames(t, "serves", names))
	require.ElementsMatch(t, []string{
		"shop-assets -> pub-00000000000000000000000000000001.r2.dev", "shop-assets -> assets.example.com",
	}, edgeNames(t, "public_at", names), "only enabled domains")
}
