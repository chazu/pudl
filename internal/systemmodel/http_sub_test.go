package systemmodel

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const subHTTPModel = `
hooks: #SystemModel & {
	name: "hooks"
	populate: {
		base: "https://api.example.com"
		each: {
			get:  "/orgs"
			list: "orgs"
			item: {in: _, out: in.id}
			sub: {
				get:  "/orgs/{{item}}/repos"
				list: "repos"
				item: {in: _, out: in.name}
				page: {param: "page"}
				empty_status: [403]
				empty_check: {in: _, ok: in.code == 7}
			}
		}
		runs: [{get: "/orgs/{{item}}/repos/{{sub}}/hooks", set: repo: "{{sub}}"}]
	}
}
`

func TestLoadModelReadsHTTPSubEnumeration(t *testing.T) {
	m, err := loadModel([]byte(subHTTPModel), "hooks")
	require.NoError(t, err)
	sub := m.Populate.HTTP.Each.Sub
	require.NotNil(t, sub)
	assert.Equal(t, "/orgs/o1/repos", sub.ForItem("o1"))
	assert.Equal(t, &HTTPPage{Param: "page"}, sub.Page)
	assert.Equal(t, []int{403}, sub.EmptyStatus)
	item, err := sub.Item.String(map[string]any{"name": "r1"})
	require.NoError(t, err)
	assert.Equal(t, "r1", item)
	ok, _ := sub.EmptyCheck.Eval(map[string]any{"code": 7})
	assert.True(t, ok)

	run := m.Populate.HTTP.Runs[0].ForItem("o1").ForSub("r1")
	assert.Equal(t, "/orgs/o1/repos/r1/hooks", run.Get)
	assert.Equal(t, map[string]any{"repo": "r1"}, run.Set)
}

func TestLoadModelRejectsBadHTTPSubEnumerations(t *testing.T) {
	for name, tc := range map[string]struct{ populate, err string }{
		"sub placeholder without sub": {
			`each: {get: "/orgs", list: "orgs"}, runs: [{get: "/orgs/{{item}}/x/{{sub}}"}]`, "declares no `each.sub`",
		},
		"sub placeholder without each": {
			`runs: [{get: "/x/{{sub}}"}]`, "declares no `each.sub`",
		},
		"sub without sub placeholder": {
			`each: {get: "/orgs", list: "orgs", sub: {get: "/orgs/{{item}}/repos", list: "repos"}}, runs: [{get: "/orgs/{{item}}/x"}]`, "would repeat it identically",
		},
		"sub listing without item placeholder": {
			`each: {get: "/orgs", list: "orgs", sub: {get: "/repos", list: "repos"}}, runs: [{get: "/orgs/{{item}}/{{sub}}"}]`, "same sub-inputs for every input",
		},
		"sub listing with sub placeholder": {
			`each: {get: "/orgs", list: "orgs", sub: {get: "/orgs/{{item}}/{{sub}}", list: "repos"}}, runs: [{get: "/orgs/{{item}}/{{sub}}"}]`, "only a run can use",
		},
		"sub check without status": {
			`each: {get: "/orgs", list: "orgs", sub: {get: "/orgs/{{item}}/repos", list: "repos", empty_check: {in: _, ok: true}}}, runs: [{get: "/orgs/{{item}}/{{sub}}"}]`, "no empty_status",
		},
	} {
		t.Run(name, func(t *testing.T) {
			src := `m: #SystemModel & {name: "m", populate: {base: "https://api.example.com", ` + tc.populate + `}}`
			_, err := loadModel([]byte(src), "m")
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.err)
		})
	}
}
