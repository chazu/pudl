package cmd

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/chazu/pudl/internal/populate"
	"github.com/chazu/pudl/internal/systemmodel"
)

// The guard requests of the Argo CD API collectors, in the order pudl
// sends them (name order), with the test token.
var argocdAPIGuardRequests = []string{
	"GET /api/v1/account/can-i/applications/delete/*/* Bearer tok-argocd-test",
	"GET /api/v1/account/can-i/applications/sync/*/* Bearer tok-argocd-test",
	"GET /api/v1/account/can-i/applications/update/*/* Bearer tok-argocd-test",
	"GET /api/v1/session/userinfo Bearer tok-argocd-test",
}

const (
	argocdUserinfoPath = "/api/v1/session/userinfo"
	argocdUserinfo     = `{"loggedIn": true, "username": "pudl", "iss": "argocd"}`
)

// argocdAPI is a fake Argo CD API server. It serves the kubectl fixtures
// as the API serves the same objects, and records every request.
type argocdAPI struct {
	*httptest.Server
	mu       sync.Mutex
	routes   map[string]string
	requests []string
}

// argocdAPIList turns the kubectl Lists in files into one API list
// response: the items of all of them, without apiVersion and kind, which
// the API omits.
func argocdAPIList(t *testing.T, files ...string) string {
	t.Helper()
	items := []map[string]any{}
	for _, f := range files {
		raw, err := os.ReadFile(filepath.Join(argocdFixtures, f))
		require.NoError(t, err)
		var list struct{ Items []map[string]any }
		require.NoError(t, json.Unmarshal(raw, &list))
		for _, item := range list.Items {
			delete(item, "apiVersion")
			delete(item, "kind")
			items = append(items, item)
		}
	}
	out, err := json.Marshal(map[string]any{"metadata": map[string]any{"resourceVersion": "100300"}, "items": items})
	require.NoError(t, err)
	return string(out)
}

func newArgoCDAPI(t *testing.T) *argocdAPI {
	t.Helper()
	a := &argocdAPI{routes: map[string]string{
		argocdUserinfoPath: argocdUserinfo,
		"/api/v1/account/can-i/applications/update/*/*": `{"value": "no"}`,
		"/api/v1/account/can-i/applications/delete/*/*": `{"value": "no"}`,
		"/api/v1/account/can-i/applications/sync/*/*":   `{"value": "no"}`,
		"/api/v1/applications":                          argocdAPIList(t, "applications.json", "applications-hostile.json"),
		"/api/v1/applicationsets":                       argocdAPIList(t, "applicationsets.json", "applicationsets-hostile.json"),
	}}
	a.Server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a.mu.Lock()
		defer a.mu.Unlock()
		a.requests = append(a.requests, r.Method+" "+r.URL.RequestURI()+" "+r.Header.Get("Authorization"))
		body, ok := a.routes[r.URL.RequestURI()]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(a.Close)
	return a
}

// set replaces one response and clears the recorded requests.
func (a *argocdAPI) set(path, body string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.routes[path] = body
	a.requests = nil
}

func (a *argocdAPI) seen() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]string(nil), a.requests...)
}

// argocdAPIWorkspace installs the packs and points the API settings, in a
// top-level schema/settings.cue, at a fake Argo CD API in the fixture
// cluster.
func argocdAPIWorkspace(t *testing.T) (string, *argocdAPI) {
	t.Helper()
	pudlDir := argocdWorkspace(t, "argocd-fixture-applications")
	api := newArgoCDAPI(t)
	require.NoError(t, os.WriteFile(filepath.Join(pudlDir, "schema", "settings.cue"), []byte(
		"package models\n\n_argocdAPI: \""+api.URL+"\"\n_argocdAPIAccount: \"pudl\"\n_argocdAPICluster: \""+argocdFixtureCluster+"\"\n"), 0o600))
	return pudlDir, api
}

// argocdRun resolves a model and returns a function that runs its
// populate, HTTP requests to api with a test token.
func argocdRun(t *testing.T, pudlDir string, api *argocdAPI, name string) func() (populate.Result, error) {
	t.Helper()
	tmpl, err := systemmodel.ResolveTemplate([]string{filepath.Join(pudlDir, "schema")}, name)
	require.NoError(t, err)
	model, err := tmpl.Model()
	require.NoError(t, err)
	return func() (populate.Result, error) {
		return populate.Run(context.Background(), model.Populate, populate.Request{
			ModelDir:   filepath.Join(pudlDir, "schema", "models"),
			HTTPClient: api.Client(),
			Getenv: func(name string) string {
				if name == "PUDL_ARGOCD_TOKEN" {
					return "tok-argocd-test"
				}
				return ""
			},
		})
	}
}

// argocdRecordsByKey normalizes records through JSON, so numbers compare
// equal whatever source decoded them, and keys them by namespace/name.
func argocdRecordsByKey(t *testing.T, records []any) map[string]any {
	t.Helper()
	out := map[string]any{}
	for _, rec := range records {
		raw, err := json.Marshal(rec)
		require.NoError(t, err)
		var v map[string]any
		require.NoError(t, json.Unmarshal(raw, &v))
		meta := v["metadata"].(map[string]any)
		key := meta["namespace"].(string) + "/" + meta["name"].(string)
		require.NotContains(t, out, key)
		out[key] = v
	}
	return out
}

// TestArgoCDPackAPISameRecords runs each API collector against a fake
// Argo CD API that serves the fixture objects, and the fixture collector
// of the same kind over the same objects: both give the same records.
func TestArgoCDPackAPISameRecords(t *testing.T) {
	pudlDir, api := argocdAPIWorkspace(t)
	for _, tc := range []struct {
		api, fixture, kind string
		n                  int
	}{
		{"argocd-api-applications", "argocd-fixture-applications", "Application", 6},
		{"argocd-api-applicationsets", "argocd-fixture-applicationsets", "ApplicationSet", 4},
	} {
		t.Run(tc.api, func(t *testing.T) {
			res, err := argocdRun(t, pudlDir, api, tc.api)()
			require.NoError(t, err)
			require.Empty(t, res.Failed)
			fromAPI := argocdRecordsByKey(t, res.Records)
			require.Len(t, fromAPI, tc.n, "sandbox-demo is outside _argocdNamespaces")

			res, err = argocdRun(t, pudlDir, api, tc.fixture)()
			require.NoError(t, err)
			require.Empty(t, res.Failed)
			require.Equal(t, argocdRecordsByKey(t, res.Records), fromAPI)

			for _, rec := range fromAPI {
				r := rec.(map[string]any)
				require.Equal(t, "argoproj.io/v1alpha1", r["apiVersion"])
				require.Equal(t, tc.kind, r["kind"])
				require.Equal(t, argocdFixtureCluster, r["cluster"])
			}
		})
	}
	require.ElementsMatch(t, append(append(append([]string{}, argocdAPIGuardRequests...), argocdAPIGuardRequests...),
		"GET /api/v1/applications Bearer tok-argocd-test",
		"GET /api/v1/applicationsets Bearer tok-argocd-test",
	), api.seen(), "the guard twice, one list each, and nothing else")

	// An empty list: the API omits items or sends null.
	for _, body := range []string{`{"metadata": {}}`, `{"metadata": {}, "items": null}`} {
		api.set("/api/v1/applications", body)
		res, err := argocdRun(t, pudlDir, api, "argocd-api-applications")()
		require.NoError(t, err)
		require.Empty(t, res.Failed)
		require.Empty(t, res.Records)
	}
}

// TestArgoCDPackAPIGuard runs argocd-api-applications against a fake Argo
// CD API. Only a token of the configured account that may not update,
// delete or sync Applications passes the guard; any other is refused
// after the four guard requests.
func TestArgoCDPackAPIGuard(t *testing.T) {
	pudlDir, api := argocdAPIWorkspace(t)
	run := argocdRun(t, pudlDir, api, "argocd-api-applications")

	refused := []struct {
		name, path, body, reason string
	}{
		{"another account", argocdUserinfoPath, `{"loggedIn": true, "username": "admin"}`, "an API key of the Argo CD account pudl"},
		{"not logged in", argocdUserinfoPath, `{"loggedIn": false}`, "an API key of the Argo CD account pudl"},
		{"may update", "/api/v1/account/can-i/applications/update/*/*", `{"value": "yes"}`, "may update Applications"},
		{"may delete", "/api/v1/account/can-i/applications/delete/*/*", `{"value": "yes"}`, "may delete Applications"},
		{"may sync", "/api/v1/account/can-i/applications/sync/*/*", `{"value": "yes"}`, "may sync Applications"},
		{"no answer", "/api/v1/account/can-i/applications/sync/*/*", `{}`, "may sync Applications"},
	}
	for _, tc := range refused {
		t.Run(tc.name, func(t *testing.T) {
			original := api.routes[tc.path]
			api.set(tc.path, tc.body)
			defer api.set(tc.path, original)
			_, err := run()
			require.ErrorContains(t, err, tc.reason)
			require.Equal(t, argocdAPIGuardRequests, api.seen(), "nothing is sent after the guard")
		})
	}

	api.set(argocdUserinfoPath, argocdUserinfo)
	res, err := run()
	require.NoError(t, err)
	require.Len(t, res.Records, 6)

	// The token comes from the environment only; without it nothing is sent.
	tmpl, err := systemmodel.ResolveTemplate([]string{filepath.Join(pudlDir, "schema")}, "argocd-api-applications")
	require.NoError(t, err)
	model, err := tmpl.Model()
	require.NoError(t, err)
	api.set(argocdUserinfoPath, argocdUserinfo)
	_, err = populate.Run(context.Background(), model.Populate, populate.Request{
		HTTPClient: api.Client(), Getenv: func(string) string { return "" },
	})
	require.ErrorContains(t, err, "PUDL_ARGOCD_TOKEN is not set")
	require.Empty(t, api.seen())
}

// TestArgoCDPackAPINeedsSettings resolves the API collectors without the
// API settings: they have no default, so the models do not load.
func TestArgoCDPackAPINeedsSettings(t *testing.T) {
	pudlDir := argocdWorkspace(t, "argocd-fixture-applications")
	for _, name := range []string{"argocd-api-applications", "argocd-api-applicationsets"} {
		tmpl, err := systemmodel.ResolveTemplate([]string{filepath.Join(pudlDir, "schema")}, name)
		if err == nil {
			_, err = tmpl.Model()
		}
		require.Error(t, err, name)
	}
}
