package populate

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/chazu/pudl/internal/systemmodel"
)

// subPopulate lists orgs, the repos of each org, and reads the hooks of each
// repo.
func subPopulate(t *testing.T, s *apiServer) systemmodel.Populate {
	return httpPopulate(s, systemmodel.HTTPObserve{
		Each: &systemmodel.HTTPEnumeration{Get: "/orgs", List: "orgs", Sub: &systemmodel.HTTPSubEnumeration{
			Get: "/orgs/{{item}}/repos", List: "repos", Item: cueTransform(t, `{in: _, out: in.name}`),
			EmptyStatus: []int{403}, EmptyCheck: cuePredicate(t, `{in: _, ok: in.code == 7}`),
		}},
		Runs: []systemmodel.HTTPRun{{Get: "/orgs/{{item}}/repos/{{sub}}/hooks", Records: "hooks",
			Set: map[string]any{"org": "{{item}}", "repo": "{{sub}}"}}},
	})
}

func TestHTTPRunEnumeratesSubInputs(t *testing.T) {
	s := newAPIServer(t, map[string]string{
		"/orgs":                   `{"orgs": ["o1", "o2", "o3", "o4"]}`,
		"/orgs/o1/repos":          `{"repos": [{"name": "r1"}, {"name": "r2"}]}`,
		"/orgs/o1/repos/r1/hooks": `{"hooks": [{"id": 1}]}`,
		"/orgs/o1/repos/r2/hooks": `{"hooks": [{"id": 2}, {"id": 3}]}`,
		// o2 has no repos; o3 has the product disabled; o4's listing fails.
		"/orgs/o2/repos": `{"repos": []}`,
		"/orgs/o3/repos": `status:403:{"code": 7}`,
		"/orgs/o4/repos": `status:403:{"code": 8}`,
	})
	res, err := Run(context.Background(), subPopulate(t, s), s.request())
	require.NoError(t, err)

	assert.Equal(t, []string{"o1", "o2", "o3", "o4"}, res.Inputs)
	assert.Len(t, res.Records, 3)
	assert.Len(t, res.InputRecords[0], 3, "an input's records are those of all its sub-inputs")
	assert.Equal(t, map[string]any{"id": json.Number("2"), "org": "o1", "repo": "r2"}, res.InputRecords[0][1])
	assert.Empty(t, res.InputRecords[1])
	assert.Equal(t, 6, res.Runs, "four listings and two runs")

	require.Len(t, res.Empty, 1)
	assert.Equal(t, "o3", res.Empty[0].Item)
	assert.Equal(t, "GET /orgs/o3/repos", res.Empty[0].Request)
	require.Len(t, res.Failed, 1)
	assert.Equal(t, "o4", res.Failed[0].Item, "a failed listing is a failed input of its input")
	assert.NotContains(t, res.Failed[0].Error, "code")
}

func TestHTTPRunSubListingFailsFast(t *testing.T) {
	s := newAPIServer(t, map[string]string{"/orgs": `{"orgs": ["o1"]}`})
	p := subPopulate(t, s)
	p.FailFast = true
	_, err := Run(context.Background(), p, s.request())
	require.ErrorContains(t, err, "GET /orgs/o1/repos")
}
