package cmd

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/chazu/pudl/internal/populate"
	"github.com/chazu/pudl/internal/systemmodel"
)

const (
	cloudflareFixtureAccount = "000000000000000000000000000000a1"
	cloudflareFixtureZoneCom = "000000000000000000000000000000c1"
	cloudflareFixtureZoneNet = "000000000000000000000000000000c2"
	cloudflareFixtureTunnel  = "00000000-0000-4000-8000-0000000000e1"
	// cloudflareFixtureTunnelLocal is configured in its connector's file.
	cloudflareFixtureTunnelLocal = "00000000-0000-4000-8000-0000000000e2"
)

// cloudflareFixtureCollectors are the pack's fixture collectors.
var cloudflareFixtureCollectors = []string{
	"cloudflare-fixture-accounts", "cloudflare-fixture-zones", "cloudflare-fixture-dns-records",
	"cloudflare-fixture-zone-settings", "cloudflare-fixture-rulesets", "cloudflare-fixture-tunnels",
	"cloudflare-fixture-access-apps", "cloudflare-fixture-r2-buckets",
	"cloudflare-fixture-tunnel-routes", "cloudflare-fixture-r2-domains",
}

// cloudflareWorkspace installs the Cloudflare and GCP packs and runs the
// Cloudflare fixture collectors and the GCP fixture forwarding rules and
// addresses.
func cloudflareWorkspace(t *testing.T) string {
	t.Helper()
	pudlDir := cliWorkspace(t)
	r := runCLI(t, "pack", "install", "cloudflare", "gcp")
	require.NoError(t, r.Err, r.Stdout+r.Stderr)
	require.Contains(t, r.Stdout, "Installed cloudflare")
	r = runCLI(t, append(append([]string{"check"}, cloudflareFixtureCollectors...), "gcp-fixture-forwarding-rules", "gcp-fixture-addresses", "--json")...)
	require.NoError(t, r.Err, r.Stdout+r.Stderr)
	return pudlDir
}

// byField keys stored records by one string field.
func byField(records []map[string]any, field string) map[string]map[string]any {
	out := map[string]map[string]any{}
	for _, rec := range records {
		out[rec[field].(string)] = rec
	}
	return out
}

// TestCloudflarePackFixtureRecords runs every fixture collector: each record
// holds only the fields its transform keeps, and nothing the fixtures plant
// in a dropped field is stored.
func TestCloudflarePackFixtureRecords(t *testing.T) {
	pudlDir := cloudflareWorkspace(t)

	for schema, want := range map[string]int{
		"cloudflare.#Account": 1, "cloudflare.#Zone": 2, "cloudflare.#DNSRecord": 9, "cloudflare.#ZoneSettings": 2,
		"cloudflare.#Ruleset": 3, "cloudflare.#Tunnel": 2, "cloudflare.#AccessApp": 5, "cloudflare.#R2Bucket": 2,
	} {
		require.Len(t, storedRecords(t, schema), want, schema)
	}

	require.Equal(t, map[string]any{
		"id": cloudflareFixtureAccount, "name": "Example Org", "type": "standard",
		"created_on": "2024-01-10T09:00:00Z", "enforceTwofactor": false,
	}, storedRecords(t, "cloudflare.#Account")[0])

	zones := byField(storedRecords(t, "cloudflare.#Zone"), "name")
	require.Equal(t, map[string]any{
		"id": cloudflareFixtureZoneCom, "name": "example.com", "account_id": cloudflareFixtureAccount,
		"status": "active", "type": "full", "paused": false, "plan": "Pro Website",
		"name_servers": []any{"ada.ns.cloudflare.com", "bob.ns.cloudflare.com"},
		"created_on":   "2024-01-10T09:05:00Z", "modified_on": "2026-10-01T12:00:00Z", "activated_on": "2024-01-10T10:00:00Z",
	}, zones["example.com"])

	records := byField(storedRecords(t, "cloudflare.#DNSRecord"), "name")
	require.Equal(t, map[string]any{
		"id": "0000000000000000000000000000d001", "zone_id": cloudflareFixtureZoneCom, "name": "www.example.com",
		"type": "A", "content": "203.0.113.10", "proxied": true, "proxiable": true, "ttl": 1.0,
		"comment": "shop load balancer", "tags": []any{"team:web"},
		"created_on": "2024-02-01T08:00:00Z", "modified_on": "2026-09-15T08:00:00Z",
	}, records["www.example.com"])
	require.Equal(t, cloudflareFixtureTunnel, records["app.example.com"]["tunnel_id"], "a CNAME to a tunnel names it")
	require.NotContains(t, records["origin.example.com"], "tunnel_id")
	require.Equal(t, cloudflareFixtureZoneNet, records["example.net"]["zone_id"])

	settings := byField(storedRecords(t, "cloudflare.#ZoneSettings"), "zone_id")
	require.Equal(t, map[string]any{
		"zone_id": cloudflareFixtureZoneCom, "hsts": true,
		"settings": map[string]any{
			"ssl": "strict", "always_use_https": "on", "min_tls_version": "1.2", "tls_1_3": "on",
			"security_level": "medium", "automatic_https_rewrites": "on", "browser_check": "on",
		},
	}, settings[cloudflareFixtureZoneCom], "only settings with a string value, and HSTS")

	rulesets := byField(storedRecords(t, "cloudflare.#Ruleset"), "phase")
	custom := rulesets["http_request_firewall_custom"]
	require.Equal(t, cloudflareFixtureZoneCom, custom["zone_id"])
	require.Equal(t, map[string]any{
		"id": "0000000000000000000000000000b001", "action": "block", "enabled": true,
		"description": "Block requests without the origin header", "ref": "0000000000000000000000000000b001",
		"version": "3", "last_updated": "2026-09-01T00:00:00Z",
	}, custom["rules"].([]any)[0], "no expression and no action parameters")
	require.Equal(t, map[string]any{"period": 60.0, "requests_per_period": 20.0, "mitigation_timeout": 600.0},
		rulesets["http_ratelimit"]["rules"].([]any)[0].(map[string]any)["ratelimit"])
	require.Equal(t, "efb7b8c949ac4650a09736fc376e9aee",
		rulesets["http_request_firewall_managed"]["rules"].([]any)[0].(map[string]any)["managed_ruleset"])

	tunnels := byField(storedRecords(t, "cloudflare.#Tunnel"), "name")
	require.Equal(t, map[string]any{
		"id": cloudflareFixtureTunnel, "account_id": cloudflareFixtureAccount, "name": "shop-prod", "status": "healthy",
		"tun_type": "cfd_tunnel", "config_src": "cloudflare", "connections": 4.0,
		"created_at": "2025-03-01T00:00:00Z", "conns_active_at": "2026-11-01T00:00:00Z",
	}, tunnels["shop-prod"], "the connection count, not the connections")

	apps := byField(storedRecords(t, "cloudflare.#AccessApp"), "name")
	require.Equal(t, map[string]any{
		"id": "00000000-0000-4000-8000-000000000042", "account_id": cloudflareFixtureAccount, "name": "Admin console",
		"type": "self_hosted", "domain": "admin.example.com/console", "hostname": "admin.example.com",
		"self_hosted_domains": []any{"admin.example.com/console"}, "session_duration": "24h",
		"auto_redirect_to_identity": false, "app_launcher_visible": true, "allowed_idp_count": 1.0,
		"created_at": "2025-03-02T00:00:00Z", "updated_at": "2026-01-02T00:00:00Z", "policy_count": 2.0,
		"policies": []any{
			map[string]any{"id": "00000000-0000-4000-8000-000000000053", "name": "Health check", "decision": "bypass",
				"precedence": 1.0, "include": []any{"everyone"}, "exclude": []any{}, "require": []any{}, "everyone": true},
			map[string]any{"id": "00000000-0000-4000-8000-000000000054", "name": "Everyone but contractors", "decision": "allow",
				"precedence": 2.0, "include": []any{"everyone"}, "exclude": []any{"email_domain"}, "require": []any{}, "everyone": false},
		},
	}, apps["Admin console"])
	staff := apps["Shop app"]["policies"].([]any)[0].(map[string]any)
	require.Equal(t, []any{"email", "email_domain"}, staff["include"], "selector kinds, sorted, not who they select")
	require.Equal(t, []any{"group"}, staff["require"])
	require.NotContains(t, apps["Ticketing"], "saas_app")

	buckets := byField(storedRecords(t, "cloudflare.#R2Bucket"), "name")
	require.Equal(t, map[string]any{
		"account_id": cloudflareFixtureAccount, "name": "shop-logs", "jurisdiction": "default",
		"location": "weur", "storage_class": "InfrequentAccess", "creation_date": "2025-04-02T00:00:00Z",
	}, buckets["shop-logs"], "a bucket without a jurisdiction is in the default one")

	requireNoPlanted(t, pudlDir, "FAKE-CF")

	r := runCLI(t, "doctor")
	require.NoError(t, r.Err, r.Stdout+r.Stderr)
	require.Contains(t, r.Stdout, "Graph vocabulary is complete")
	require.Contains(t, r.Stdout, "Secrets: no likely secrets", "published DNS content is not reported")
}

// edgeNames lists the graph edges of one type as "<source> -> <target>",
// each end named by names (resource_id to name).
func edgeNames(t *testing.T, edgeType string, names map[string]string) []string {
	t.Helper()
	var out []string
	for _, args := range argsWhere(queryArgs(t, "graph_edge"), "type", edgeType) {
		source, target := names[args["source"].(string)], names[args["target"].(string)]
		if source != "" && target != "" {
			out = append(out, source+" -> "+target)
		}
	}
	return out
}

// TestCloudflarePackGraph checks the pack's edges: containment in the
// account and zone, a ruleset and an Access application on what they
// protect, and a DNS record to the tunnel or the GCP forwarding rule that
// serves it.
func TestCloudflarePackGraph(t *testing.T) {
	cloudflareWorkspace(t)

	names := map[string]string{}
	for relation, arg := range map[string]string{
		"cloudflare_account": "name", "cloudflare_zone": "name", "cloudflare_tunnel": "name",
		"cloudflare_access_app": "name", "cloudflare_r2_bucket": "name", "cloudflare_ruleset": "phase",
		"gcp_forwarding_rule": "name",
	} {
		for _, args := range queryArgs(t, relation) {
			names[args["resource_id"].(string)] = args[arg].(string)
		}
	}
	// Two records are named example.com (MX, CAA): name records by type too.
	for _, args := range queryArgs(t, "cloudflare_dns_record") {
		names[args["resource_id"].(string)] = args["type"].(string) + " " + args["name"].(string)
	}

	require.ElementsMatch(t, []string{
		"example.com -> Example Org", "example.net -> Example Org",
		"shop-prod -> Example Org", "old-lab -> Example Org",
		"Shop app -> Example Org", "Admin console -> Example Org", "Wiki -> Example Org",
		"Unused -> Example Org", "Ticketing -> Example Org",
		"shop-assets -> Example Org", "shop-logs -> Example Org",
	}, edgeNames(t, "in_account", names))

	inZone := edgeNames(t, "in_zone", names)
	require.Len(t, inZone, 9)
	require.Contains(t, inZone, "A www.example.com -> example.com")
	require.Contains(t, inZone, "CNAME old.example.net -> example.net")

	require.ElementsMatch(t, []string{
		"http_request_firewall_custom -> example.com", "http_ratelimit -> example.com",
		"http_request_firewall_managed -> example.com",
		"Shop app -> CNAME app.example.com", "Admin console -> CNAME admin.example.com",
	}, edgeNames(t, "applies_to", names), "an application applies to the record of its hostname, without the path")

	routes := edgeNames(t, "routes_to", names)
	require.Contains(t, routes, "CNAME app.example.com -> shop-prod")
	require.Contains(t, routes, "CNAME admin.example.com -> shop-prod")
	require.Contains(t, routes, "CNAME old.example.net -> old-lab")
	var toGCP []string
	for _, edge := range routes {
		if strings.HasPrefix(edge, "A www.example.com -> ") {
			toGCP = append(toGCP, edge)
		}
	}
	require.NotEmpty(t, toGCP, "an A record routes to the external GCP forwarding rule with its address")
	addresses := map[string]bool{}
	for _, args := range queryArgs(t, "gcp_address") {
		if args["ip"] == "203.0.113.10" {
			require.Equal(t, "EXTERNAL", args["type"])
			addresses[args["resource_id"].(string)] = true
		}
	}
	require.Len(t, addresses, 1)
	var toAddress int
	for _, args := range argsWhere(queryArgs(t, "graph_edge"), "type", "routes_to") {
		if addresses[args["target"].(string)] {
			toAddress++
			require.Equal(t, "A www.example.com", names[args["source"].(string)])
		}
	}
	require.Equal(t, 1, toAddress, "and to the reserved external GCP address")
	require.Len(t, routes, 3+len(toGCP), "no other record routes anywhere")

	r := runCLI(t, "graph", "vocab")
	require.NoError(t, r.Err, r.Stdout+r.Stderr)
	require.Contains(t, r.Stdout, "cloudflare  Cloudflare")
	require.NotContains(t, r.Stdout, "Problems")
}

// TestCloudflarePackPosture checks each posture relation's findings over
// the fixtures, and that the check family reports them.
func TestCloudflarePackPosture(t *testing.T) {
	cloudflareWorkspace(t)

	witnesses := func(relation string, keys ...string) []string {
		var out []string
		for _, args := range queryArgs(t, relation) {
			parts := make([]string, len(keys))
			for i, k := range keys {
				parts[i], _ = args[k].(string)
			}
			out = append(out, strings.Join(parts, " "))
		}
		return out
	}
	require.Equal(t, []string{"example.net flexible"}, witnesses("cloudflare_zone_plain_origin", "name", "ssl"))
	require.Equal(t, []string{"example.net 1.0"}, witnesses("cloudflare_zone_weak_tls", "name", "min_tls_version"))
	require.Equal(t, []string{"example.net"}, witnesses("cloudflare_zone_no_https_redirect", "name"))
	require.Equal(t, []string{"example.net"}, witnesses("cloudflare_zone_paused", "name"))
	require.Equal(t, []string{"http_request_firewall_custom 0000000000000000000000000000b002"},
		witnesses("cloudflare_waf_rule_disabled", "phase", "rule"))
	require.ElementsMatch(t, []string{"Admin console bypass", "Wiki allow"},
		witnesses("cloudflare_access_app_open", "name", "decision"),
		"everyone with an exclude is not open")
	require.Equal(t, []string{"Unused"}, witnesses("cloudflare_access_app_without_policy", "name"))
	require.Equal(t, []string{"old-lab"}, witnesses("cloudflare_tunnel_down", "name"))
	require.Equal(t, []string{"Example Org"}, witnesses("cloudflare_account_without_2fa", "name"))

	r := runCLI(t, "check", "cloudflare-fixture-posture-checks")
	require.Error(t, r.Err, "the fixtures fail the fail-severity checks")
	for _, check := range []string{
		"plain-origin", "access-app-open", "weak-tls", "no-https-redirect", "zone-paused",
		"waf-rule-disabled", "access-app-without-policy", "tunnel-down", "account-without-2fa",
	} {
		require.Contains(t, r.Stdout, "✗ "+check, "every check has a finding in the fixtures")
	}
}

// cloudflareAPI serves the pack's fixtures as Cloudflare API responses, with
// the pages the collectors ask for, and records every request.
type cloudflareAPI struct {
	*httptest.Server
	mu       sync.Mutex
	routes   map[string]string
	requests []string
}

func newCloudflareAPI(t *testing.T, fixtures string) *cloudflareAPI {
	t.Helper()
	read := func(name string) []any {
		raw, err := os.ReadFile(filepath.Join(fixtures, name))
		require.NoError(t, err)
		var v any
		require.NoError(t, json.Unmarshal(raw, &v))
		if list, ok := v.([]any); ok {
			return list
		}
		return []any{v}
	}
	body := func(v any) string {
		raw, err := json.Marshal(v)
		require.NoError(t, err)
		return string(raw)
	}
	result := func(list []any, info map[string]any) string {
		return body(map[string]any{"success": true, "result": list, "result_info": info})
	}
	const v4, acct = "/client/v4", "/client/v4/accounts/" + cloudflareFixtureAccount
	zones, buckets := read("zones.json"), read("r2-buckets.json")
	a := &cloudflareAPI{routes: map[string]string{
		v4 + "/user/tokens/verify": `{"success": true, "result": {"id": "t", "status": "active"}}`,
		// No total_pages: the collector reads until an empty page.
		v4 + "/accounts?page=1&per_page=50": result(read("accounts.json"), map[string]any{"page": 1}),
		v4 + "/accounts?page=2&per_page=50": result([]any{}, map[string]any{"page": 2}),
		// Two pages of one zone each.
		v4 + "/zones?page=1&per_page=50":                                             result(zones[:1], map[string]any{"total_pages": 2}),
		v4 + "/zones?page=2&per_page=50":                                             result(zones[1:], map[string]any{"total_pages": 2}),
		v4 + "/zones?account.id=" + cloudflareFixtureAccount + "&page=1&per_page=50": result(zones, map[string]any{"total_pages": 1}),
		acct + "/cfd_tunnel?is_deleted=false&page=1&per_page=1000":                   result(read("tunnels.json"), map[string]any{"page": 1}),
		acct + "/cfd_tunnel?is_deleted=false&page=2&per_page=1000":                   result([]any{}, map[string]any{"page": 2}),
		acct + "/access/apps?page=1&per_page=1000":                                   result(read("access-apps.json"), map[string]any{"total_pages": 1}),
		// A cursor after the first bucket.
		acct + "/r2/buckets?per_page=1000":           body(map[string]any{"result": map[string]any{"buckets": buckets[:1]}, "result_info": map[string]any{"cursor": "c2"}}),
		acct + "/r2/buckets?cursor=c2&per_page=1000": body(map[string]any{"result": map[string]any{"buckets": buckets[1:]}, "result_info": map[string]any{}}),
	}}
	for file, zone := range map[string]string{"example-com": cloudflareFixtureZoneCom, "example-net": cloudflareFixtureZoneNet} {
		a.routes[v4+"/zones/"+zone+"/dns_records?page=1&per_page=5000"] = result(read("dns-records-"+file+".json"), map[string]any{"total_pages": 1})
		a.routes[v4+"/zones/"+zone+"/settings"] = body(read("settings-" + file + ".json")[0])
	}
	for file, tunnel := range map[string]string{"shop-prod": cloudflareFixtureTunnel, "old-lab": cloudflareFixtureTunnelLocal} {
		a.routes[acct+"/cfd_tunnel/"+tunnel+"/configurations"] = body(read("tunnel-routes-" + file + ".json")[0])
	}
	for _, bucket := range []string{"shop-assets", "shop-logs"} {
		for _, kind := range []string{"managed", "custom"} {
			a.routes[acct+"/r2/buckets/"+bucket+"/domains/"+kind] = body(read("r2-domains-" + kind + "-" + bucket + ".json")[0])
		}
	}
	// example.net has no entry point: its three requests are not found.
	for _, ruleset := range read("rulesets-example-com.json") {
		phase := ruleset.(map[string]any)["result"].(map[string]any)["phase"].(string)
		a.routes[v4+"/zones/"+cloudflareFixtureZoneCom+"/rulesets/phases/"+phase+"/entrypoint"] = body(ruleset)
	}
	a.Server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a.mu.Lock()
		defer a.mu.Unlock()
		a.requests = append(a.requests, r.Method+" "+r.URL.RequestURI()+" "+r.Header.Get("Authorization"))
		body, ok := a.routes[r.URL.RequestURI()]
		if !ok {
			http.NotFound(w, r)
			return
		}
		if strings.HasPrefix(body, "403:") {
			w.WriteHeader(http.StatusForbidden)
			body = strings.TrimPrefix(body, "403:")
		}
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(a.Close)
	return a
}

func (a *cloudflareAPI) set(path, body string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.routes[path] = body
	a.requests = nil
}

func (a *cloudflareAPI) seen() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]string(nil), a.requests...)
}

// TestCloudflarePackLive runs every live collector against a fake
// Cloudflare API: the guard first, the accounts or zones listed over their
// pages, one scope input per account or zone, and the same records as the
// fixture collectors. Every request is a GET with the token.
func TestCloudflarePackLive(t *testing.T) {
	pudlDir := cliWorkspace(t)
	r := runCLI(t, "pack", "install", "cloudflare", "--json")
	require.NoError(t, r.Err, r.Stdout+r.Stderr)
	api := newCloudflareAPI(t, filepath.Join(pudlDir, "populators", "cloudflare"))
	require.NoError(t, os.WriteFile(filepath.Join(pudlDir, "schema", "settings.cue"),
		[]byte("package models\n\n_cloudflareAPI: \""+api.URL+"\"\n"), 0o600))

	run := func(name string) (populate.Result, error) {
		tmpl, err := systemmodel.ResolveTemplate([]string{filepath.Join(pudlDir, "schema")}, name)
		require.NoError(t, err)
		model, err := tmpl.Model()
		require.NoError(t, err)
		return populate.Run(context.Background(), model.Populate, populate.Request{
			HTTPClient: api.Client(),
			Getenv: func(name string) string {
				if name == "PUDL_CLOUDFLARE_TOKEN" {
					return "tok-cloudflare-test"
				}
				return ""
			},
		})
	}
	account := []string{cloudflareFixtureAccount}
	zones := []string{cloudflareFixtureZoneCom, cloudflareFixtureZoneNet}
	for _, tc := range []struct {
		model   string
		inputs  []string
		records int
		empty   int
	}{
		{"cloudflare-accounts", nil, 1, 0},
		{"cloudflare-zones", account, 2, 0},
		{"cloudflare-dns-records", zones, 9, 0},
		{"cloudflare-zone-settings", zones, 2, 0},
		{"cloudflare-rulesets", zones, 3, 3},
		{"cloudflare-tunnels", account, 2, 0},
		{"cloudflare-access-apps", account, 5, 0},
		{"cloudflare-r2-buckets", account, 2, 0},
		{"cloudflare-tunnel-routes", account, 3, 0},
		{"cloudflare-r2-domains", account, 4, 0},
	} {
		t.Run(tc.model, func(t *testing.T) {
			api.set("/unused", "")
			res, err := run(tc.model)
			require.NoError(t, err)
			require.Empty(t, res.Failed)
			require.Equal(t, tc.inputs, res.Inputs)
			require.Len(t, res.Records, tc.records)
			require.Len(t, res.Empty, tc.empty, "a phase without an entry point is an empty input")
			seen := api.seen()
			require.Equal(t, "GET /client/v4/user/tokens/verify Bearer tok-cloudflare-test", seen[0], "the guard is first")
			for _, request := range seen {
				require.True(t, strings.HasPrefix(request, "GET /client/v4/") && strings.HasSuffix(request, " Bearer tok-cloudflare-test"), request)
			}
			encoded, err := json.Marshal(res.Records)
			require.NoError(t, err)
			require.NotContains(t, string(encoded), "FAKE-CF")
		})
	}

	t.Run("records carry their zone or account", func(t *testing.T) {
		res, err := run("cloudflare-dns-records")
		require.NoError(t, err)
		require.Len(t, res.InputRecords[0], 7)
		require.Equal(t, cloudflareFixtureZoneCom, res.InputRecords[0][0].(map[string]any)["zone_id"])
		require.Equal(t, cloudflareFixtureZoneNet, res.InputRecords[1][0].(map[string]any)["zone_id"])
		res, err = run("cloudflare-r2-buckets")
		require.NoError(t, err)
		require.Equal(t, cloudflareFixtureAccount, res.Records[1].(map[string]any)["account_id"], "the bucket of the second page")

		// each.sub: one configuration request per tunnel, one input per account.
		res, err = run("cloudflare-tunnel-routes")
		require.NoError(t, err)
		require.Len(t, res.InputRecords[0], 3)
		require.Equal(t, cloudflareFixtureTunnel, res.InputRecords[0][0].(map[string]any)["tunnel_id"])
		require.Contains(t, api.seen(), "GET /client/v4/accounts/"+cloudflareFixtureAccount+"/cfd_tunnel/"+cloudflareFixtureTunnelLocal+"/configurations Bearer tok-cloudflare-test")
		res, err = run("cloudflare-r2-domains")
		require.NoError(t, err)
		require.Equal(t, 5, res.Runs, "one bucket listing, two requests for each of two buckets")
		require.Equal(t, "shop-logs", res.Records[3].(map[string]any)["bucket"], "the bucket of the second page")
	})

	// An account without the product answers 403 with an error that says
	// so: an empty input. A 403 for a missing permission is a failed input.
	t.Run("a product that is not enabled is an empty input", func(t *testing.T) {
		const acct = "/client/v4/accounts/" + cloudflareFixtureAccount
		for _, tc := range []struct{ model, path, notEnabled string }{
			{"cloudflare-access-apps", acct + "/access/apps?page=1&per_page=1000",
				`{"code": 9999, "message": "access.api.error.not_enabled: Access is not enabled."}`},
			{"cloudflare-r2-buckets", acct + "/r2/buckets?per_page=1000",
				`{"code": 10042, "message": "Please enable R2 through the Cloudflare Dashboard."}`},
			// The bucket listing of each.sub, too.
			{"cloudflare-r2-domains", acct + "/r2/buckets?per_page=1000",
				`{"code": 10042, "message": "Please enable R2 through the Cloudflare Dashboard."}`},
		} {
			original := api.routes[tc.path]
			api.set(tc.path, `403:{"success": false, "errors": [`+tc.notEnabled+`], "result": null}`)
			res, err := run(tc.model)
			require.NoError(t, err, tc.model)
			require.Len(t, res.Empty, 1, tc.model)
			require.Empty(t, res.Failed, tc.model)
			require.Empty(t, res.Records, tc.model)

			api.set(tc.path, `403:{"success": false, "errors": [{"code": 10000, "message": "Authentication error"}], "result": null}`)
			res, err = run(tc.model)
			require.NoError(t, err, tc.model)
			require.Empty(t, res.Empty, tc.model)
			require.Len(t, res.Failed, 1, tc.model+": a missing permission is not empty")
			api.set(tc.path, original)
		}
	})

	t.Run("a token that is not active is refused", func(t *testing.T) {
		api.set("/client/v4/user/tokens/verify", `{"success": true, "result": {"id": "t", "status": "disabled"}}`)
		_, err := run("cloudflare-zones")
		require.ErrorContains(t, err, "PUDL_CLOUDFLARE_TOKEN is not an active Cloudflare API token")
		require.Len(t, api.seen(), 1, "nothing is sent after the guard")
	})
}
