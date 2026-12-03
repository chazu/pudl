package populate

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/chazu/pudl/internal/systemmodel"
)

// The enumeration counts pages up to the declared total; a run counts pages
// until one lists nothing; another run follows a continuation token.
func TestHTTPRunReadsNumberedAndTokenPages(t *testing.T) {
	s := newAPIServer(t, map[string]string{
		"/zones?page=1":               `{"result":[{"id":"z1"}],"result_info":{"total_pages":2}}`,
		"/zones?page=2":               `{"result":[{"id":"z2"}],"result_info":{"total_pages":2}}`,
		"/zones/z1/records?page=1":    `{"result":[{"id":"r1"},{"id":"r2"}]}`,
		"/zones/z1/records?page=2":    `{"result":[{"id":"r3"}]}`,
		"/zones/z1/records?page=3":    `{"result":[]}`,
		"/zones/z2/records?page=1":    `{"result":[]}`,
		"/zones/z1/buckets":           `{"result":{"buckets":[{"id":"b1"}]},"result_info":{"cursor":"c2"}}`,
		"/zones/z1/buckets?cursor=c2": `{"result":{"buckets":[{"id":"b2"}]},"result_info":{}}`,
		"/zones/z2/buckets":           `{"result":{"buckets":[]}}`,
	})
	p := httpPopulate(s, systemmodel.HTTPObserve{
		Each: &systemmodel.HTTPEnumeration{Get: "/zones", List: "result",
			Page: &systemmodel.HTTPPage{Param: "page", Total: "result_info.total_pages"},
			Item: cueTransform(t, `{in: _, out: in.id}`)},
		Runs: []systemmodel.HTTPRun{
			{Get: "/zones/{{item}}/records", Records: "result", Page: &systemmodel.HTTPPage{Param: "page"},
				Set: map[string]any{"zone": "{{item}}"}},
			{Get: "/zones/{{item}}/buckets", Records: "result.buckets",
				Page: &systemmodel.HTTPPage{Next: "result_info.cursor", Param: "cursor"}},
		},
	})
	res, err := Run(context.Background(), p, s.request())
	require.NoError(t, err)
	assert.Equal(t, []string{"z1", "z2"}, res.Inputs)
	assert.Empty(t, res.Failed)
	assert.JSONEq(t, `[{"id":"r1","zone":"z1"},{"id":"r2","zone":"z1"},{"id":"r3","zone":"z1"},{"id":"b1"},{"id":"b2"}]`,
		recordsJSON(t, res))
	assert.Len(t, res.InputRecords[0], 5)
	assert.Empty(t, res.InputRecords[1])
	seen := s.seen()
	assert.Len(t, seen, 9, "no request after the declared total, the empty page or the last token")
	assert.NotContains(t, seen, "GET /zones?page=3 auth=token "+testToken)
}

// A list that cannot be read to its end is never read as complete: a
// missing page count, and a page that repeats the one before it, fail.
func TestHTTPPagesFailWhenTheEndIsUnknown(t *testing.T) {
	s := newAPIServer(t, map[string]string{
		"/nototal?page=1": `{"result":[{"id":"a"}]}`,
		"/repeat?page=1":  `{"result":[{"id":"a"}]}`,
		"/repeat?page=2":  `{"result":[{"id":"a"}]}`,
		"/broken?page=1":  `{"result":[{"id":"a"}]}`,
	})
	for name, tc := range map[string]struct {
		run  systemmodel.HTTPRun
		want string
	}{
		"missing total": {systemmodel.HTTPRun{Get: "/nototal", Records: "result",
			Page: &systemmodel.HTTPPage{Param: "page", Total: "result_info.total_pages"}}, "response has no result_info.total_pages"},
		"repeated page": {systemmodel.HTTPRun{Get: "/repeat", Records: "result",
			Page: &systemmodel.HTTPPage{Param: "page"}}, "page 2 lists what page 1 listed"},
		"failed later page": {systemmodel.HTTPRun{Get: "/broken", Records: "result", EmptyStatus: []int{404},
			Page: &systemmodel.HTTPPage{Param: "page"}}, "HTTP 404"},
	} {
		t.Run(name, func(t *testing.T) {
			res, err := Run(context.Background(), httpPopulate(s, systemmodel.HTTPObserve{Runs: []systemmodel.HTTPRun{tc.run}}), s.request())
			require.NoError(t, err)
			require.Len(t, res.Failed, 1)
			assert.Contains(t, res.Failed[0].Error, tc.want)
			assert.Empty(t, res.Records, "the pages read before the failure are dropped")
			assert.Empty(t, res.Empty, "a status after the first page is not an empty input")
		})
	}
}

// A first response whose status the run declares empty is an empty input;
// the same status on a run that does not declare it is a failed input.
func TestHTTPRunEmptyStatus(t *testing.T) {
	s := newAPIServer(t, map[string]string{
		"/zones":             `{"result":["z1"]}`,
		"/zones/z1/settings": `{"result":{"id":"s1"}}`,
	})
	p := httpPopulate(s, systemmodel.HTTPObserve{
		Each: &systemmodel.HTTPEnumeration{Get: "/zones", List: "result"},
		Runs: []systemmodel.HTTPRun{
			{Get: "/zones/{{item}}/ruleset", EmptyStatus: []int{404}},
			{Get: "/zones/{{item}}/settings"},
			{Get: "/zones/{{item}}/other"},
		},
	})
	res, err := Run(context.Background(), p, s.request())
	require.NoError(t, err)
	require.Len(t, res.Empty, 1)
	assert.Equal(t, EmptyInput{Run: 0, Item: "z1", Request: "GET /zones/z1/ruleset", ExitStatus: -1,
		Pattern: "HTTP 404", Reason: "HTTP 404 Not Found"}, res.Empty[0])
	assert.Equal(t, "z1", res.Empty[0].Label())
	require.Len(t, res.Failed, 1)
	assert.Equal(t, "GET /zones/z1/other", res.Failed[0].Request)
	assert.Len(t, res.Records, 1)
}

// empty_check narrows empty_status: the same status is an empty input only
// when the response body passes the check. A body that fails it, or that is
// not JSON, is a failed input, and no body is in any message.
func TestHTTPRunEmptyCheck(t *testing.T) {
	s := newAPIServer(t, map[string]string{
		"/a/disabled/buckets": `status:403:{"errors":[{"code":10042,"message":"secret-body: enable the product"}]}`,
		"/a/denied/buckets":   `status:403:{"errors":[{"code":10000,"message":"secret-body: authentication error"}]}`,
		"/a/text/buckets":     `status:403:secret-body: forbidden`,
	})
	check := cuePredicate(t, `{in: _, ok: len([for e in in.errors if e.code == 10042 {e}]) > 0}`)
	run := func(account string) Result {
		p := httpPopulate(s, systemmodel.HTTPObserve{Runs: []systemmodel.HTTPRun{
			{Get: "/a/" + account + "/buckets", Records: "result", EmptyStatus: []int{403}, EmptyCheck: check},
		}})
		res, err := Run(context.Background(), p, s.request())
		require.NoError(t, err)
		return res
	}
	res := run("disabled")
	require.Len(t, res.Empty, 1)
	assert.Equal(t, "HTTP 403 Forbidden", res.Empty[0].Reason)
	assert.Empty(t, res.Failed)
	for _, account := range []string{"denied", "text"} {
		res := run(account)
		assert.Empty(t, res.Empty, account)
		require.Len(t, res.Failed, 1, account)
		assert.Equal(t, "HTTP 403 Forbidden", res.Failed[0].Error)
		assert.NotContains(t, recordsJSON(t, res)+res.Failed[0].Err().Error(), "secret-body")
	}
}
