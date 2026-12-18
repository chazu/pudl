package cmd

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// requireGCPLoadBalancingEdges checks the GCP pack fixtures' load balancing
// chain in the exported graph: forwarding rules to their proxy or backend
// service, proxies to URL maps, certificates and SSL policies, URL maps to
// backend services, and backend services to their groups, health checks and
// Cloud Armor policy. A serverless NEG routes to its Cloud Run service in its
// own region.
func requireGCPLoadBalancingEdges(t *testing.T, l graphLookup) {
	t.Helper()
	const c = "https://www.googleapis.com/compute/v1/projects/example-project/"
	require.ElementsMatch(t, []string{
		c + "global/forwardingRules/web-https -> " + c + "global/targetHttpsProxies/web-https-proxy",
		c + "global/forwardingRules/web-http -> " + c + "global/targetHttpProxies/web-http-proxy",
		c + "regions/us-central1/forwardingRules/internal-api-fr -> " + c + "regions/us-central1/backendServices/internal-api",
	}, l.edges("forwards_to"))
	require.Contains(t, l.edges("in_network"),
		c+"regions/us-central1/forwardingRules/internal-api-fr -> "+c+"global/networks/prod-vpc")
	require.ElementsMatch(t, []string{
		c + "global/targetHttpsProxies/web-https-proxy -> " + c + "global/urlMaps/web-map",
		c + "global/targetHttpProxies/web-http-proxy -> " + c + "global/urlMaps/web-redirect",
	}, l.edges("uses_url_map"))
	require.ElementsMatch(t, []string{
		c + "global/targetHttpsProxies/web-https-proxy -> " + c + "global/sslCertificates/shop-cert",
		c + "global/targetHttpsProxies/web-https-proxy -> " + c + "global/sslCertificates/legacy-cert",
	}, l.edges("presents_certificate"))
	require.Equal(t, []string{
		c + "global/targetHttpsProxies/web-https-proxy -> " + c + "global/sslPolicies/modern-tls",
	}, l.edges("uses_ssl_policy"))
	require.Equal(t, []string{
		c + "global/urlMaps/web-map -> " + c + "global/backendServices/web-backend",
	}, l.edges("maps_to"), "the default and the path matcher's service are one edge; a redirect map has none")
	require.ElementsMatch(t, []string{
		c + "global/backendServices/web-backend -> " + c + "zones/us-central1-a/networkEndpointGroups/web-neg-a",
		c + "global/backendServices/orders-backend -> " + c + "regions/us-central1/networkEndpointGroups/orders-neg",
		c + "regions/us-central1/networkEndpointGroups/orders-neg -> us-central1/orders-api/123456789012",
	}, l.edges("routes_to"), "the serverless NEG matches the Cloud Run service in its region, not europe-west1")
	require.ElementsMatch(t, []string{
		c + "global/backendServices/web-backend -> " + c + "global/healthChecks/web-hc",
		c + "regions/us-central1/backendServices/internal-api -> " + c + "regions/us-central1/healthChecks/ilb-hc",
	}, l.edges("uses_health_check"))
	require.Equal(t, []string{
		c + "global/backendServices/web-backend -> " + c + "global/securityPolicies/edge-armor",
	}, l.edges("filtered_by"))
}
