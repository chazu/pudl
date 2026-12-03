package cmd

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A rule file with a negated atom works end to end through `pudl query`, and
// a negated relation that nothing produces draws the lint warning.
func TestQueryRuleWithNegation(t *testing.T) {
	cliWorkspace(t)
	for _, args := range []string{`{"id":"a"}`, `{"id":"b"}`} {
		require.NoError(t, runCLI(t, "facts", "add", "--relation", "resource", "--args", args).Err)
	}
	require.NoError(t, runCLI(t, "facts", "add", "--relation", "managed", "--args", `{"id":"a"}`).Err)

	rules := filepath.Join(t.TempDir(), "negation.cue")
	require.NoError(t, os.WriteFile(rules, []byte(`package rules

unmanaged: {
	head: {rel: "unmanaged", args: {id: "$R"}}
	body: [
		{rel: "resource", args: {id: "$R"}},
		{not: {rel: "managed", args: {id: "$R"}}},
	]
}
unwaived: {
	head: {rel: "unwaived", args: {id: "$R"}}
	body: [
		{rel: "resource", args: {id: "$R"}},
		{not: {rel: "no_such_relation", args: {id: "$R"}}},
	]
}
self_negated: {
	head: {rel: "self_negated", args: {id: "$R"}}
	body: [
		{rel: "resource", args: {id: "$R"}},
		{not: {rel: "self_negated", args: {id: "$R"}}},
	]
}
`), 0o644))

	r := runCLI(t, "query", "-f", rules, "unmanaged", "--json")
	require.NoError(t, r.Err, r.Stderr)
	assert.Contains(t, r.Stdout, `"id": "b"`)
	assert.NotContains(t, r.Stdout, `"id": "a"`)

	r = runCLI(t, "query", "-f", rules, "unwaived", "--json")
	require.NoError(t, r.Err, r.Stderr)
	assert.Contains(t, r.Stdout, `"id": "a"`)
	assert.Contains(t, r.Stdout, `"id": "b"`)
	assert.Contains(t, r.Stderr, "so not no_such_relation always holds")

	r = runCLI(t, "query", "-f", rules, "self_negated")
	require.Error(t, r.Err)
	assert.Contains(t, r.Stderr+r.Err.Error(), "depends on its own negation")
}
