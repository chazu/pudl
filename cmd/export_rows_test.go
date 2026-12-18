package cmd

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const exportRowsDecl = `package exports

import "strings"

exports: "addresses": {
	query: "host_address"
	shape: {
		in: _
		out: {
			hosts: [for r in in {name: strings.ToUpper(r.host), ip: r.ip}]
			count: len(in)
		}
		summary: ["\(len(in)) host(s)", "Next: review {out}"]
	}
	format: "json"
}
exports: "summarybad": {
	query: "host_address"
	shape: {
		in: _
		out: [for r in in {r.host}]
		summary: in[0].missing
	}
	format: "json"
}
exports: "zoned": {
	query: "host_address"
	with: zones: "zone_owner"
	shape: {
		in: _
		with: zones: _
		let ownerOf = {for z in with.zones {(z.zone): z.owner}}
		out: [for r in in {host: r.host, owner: ownerOf[r.zone]}]
	}
	format: "json"
}
exports: "leaky": {
	query: "host_credential"
	shape: {in: _, out: {keys: [for r in in {r.key}]}}
	format: "json"
}
`

// exportRowsWorkspace makes a workspace with facts and two declared exports.
func exportRowsWorkspace(t *testing.T) string {
	t.Helper()
	pudlDir := cliWorkspace(t)
	for _, args := range []string{
		`{"host":"web","ip":"10.0.0.2","zone":"internal"}`,
		`{"host":"api","ip":"10.0.0.1","zone":"internal"}`,
		`{"host":"edge","ip":"192.0.2.7","zone":"public"}`,
	} {
		require.NoError(t, runCLI(t, "facts", "add", "--relation", "host_address", "--args", args).Err)
	}
	dir := filepath.Join(pudlDir, "schema", "pudl", "exports")
	require.NoError(t, os.MkdirAll(dir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "addresses.cue"), []byte(exportRowsDecl), 0o644))
	return pudlDir
}

func TestExportRowsGolden(t *testing.T) {
	golden, err := filepath.Abs(filepath.Join("testdata", "export_rows.golden.json"))
	require.NoError(t, err)
	exportRowsWorkspace(t)
	out := filepath.Join(t.TempDir(), "addresses.json")

	r := runCLI(t, "export", "rows", "addresses", "--out", out)
	require.NoError(t, r.Err, r.Stderr)
	got, err := os.ReadFile(out)
	require.NoError(t, err)
	want, err := os.ReadFile(golden)
	require.NoError(t, err)
	assert.Equal(t, string(want), string(got))
	assert.Contains(t, r.Stdout, "Wrote 3 row(s) of host_address to ")
	// {out} in a summary line is the written path.
	assert.Regexp(t, `3 host\(s\)\nNext: review \S+addresses\.json\n`, r.Stdout)
	assert.NotContains(t, r.Stdout, "{out}")

	info, err := os.Stat(out)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm(), "an export is operational data")
}

func TestExportRowsConstraintsFilterAsInQuery(t *testing.T) {
	exportRowsWorkspace(t)
	out := filepath.Join(t.TempDir(), "public.json")

	r := runCLI(t, "export", "rows", "addresses", "zone=public", "--out", out, "--json")
	require.NoError(t, r.Err, r.Stderr)
	got, err := os.ReadFile(out)
	require.NoError(t, err)
	assert.JSONEq(t, `{"hosts":[{"name":"EDGE","ip":"192.0.2.7"}],"count":1}`, string(got))
	assert.Contains(t, r.Stdout, `"rows": 1`)
	assert.Contains(t, r.Stdout, `"1 host(s)"`)
}

func TestExportRowsRefusesOutInsideWorkspaceOrWorkTree(t *testing.T) {
	pudlDir := exportRowsWorkspace(t)
	root := filepath.Dir(pudlDir)

	r := runCLI(t, "export", "rows", "addresses")
	require.Error(t, r.Err)
	assert.Contains(t, r.Stderr+r.Err.Error(), "out")

	for _, out := range []string{
		filepath.Join(root, "addresses.json"),
		filepath.Join(pudlDir, "data", "addresses.json"),
		"addresses.json", // relative to the workspace, the working directory
	} {
		r = runCLI(t, "export", "rows", "addresses", "--out", out)
		require.Error(t, r.Err, out)
		assert.Contains(t, r.Stderr+r.Err.Error(), "inside the workspace")
		_, err := os.Stat(out)
		assert.True(t, os.IsNotExist(err), "%s must not be written", out)
	}

	tree := t.TempDir()
	sub := filepath.Join(tree, "nested", "dir")
	require.NoError(t, os.MkdirAll(sub, 0o755))
	require.NoError(t, os.Mkdir(filepath.Join(tree, ".git"), 0o755))
	out := filepath.Join(sub, "addresses.json")
	r = runCLI(t, "export", "rows", "addresses", "--out", out)
	require.Error(t, r.Err)
	assert.Contains(t, r.Stderr+r.Err.Error(), "inside a git work tree")
	_, err := os.Stat(out)
	assert.True(t, os.IsNotExist(err))
}

func TestExportRowsSecretScanStopsTheWrite(t *testing.T) {
	exportRowsWorkspace(t)
	// A well-known documentation key ID, not a credential. The fact write
	// only warns about it.
	require.NoError(t, runCLI(t, "facts", "add", "--relation", "host_credential",
		"--args", `{"key":"AKIAIOSFODNN7EXAMPLE"}`).Err)
	out := filepath.Join(t.TempDir(), "leaky.json")

	r := runCLI(t, "export", "rows", "leaky", "--out", out)
	require.Error(t, r.Err)
	msg := r.Stderr + r.Err.Error()
	assert.Contains(t, msg, "likely secrets")
	assert.Contains(t, msg, "aws_access_key_id")
	assert.NotContains(t, msg, "AKIAIOSFODNN7EXAMPLE")
	_, err := os.Stat(out)
	assert.True(t, os.IsNotExist(err), "nothing is written when the scan finds a secret")
}

func TestExportRowsUnknownExportListsDeclared(t *testing.T) {
	exportRowsWorkspace(t)
	r := runCLI(t, "export", "rows", "no-such", "--out", filepath.Join(t.TempDir(), "x.json"))
	require.Error(t, r.Err)
	assert.Contains(t, r.Stderr+r.Err.Error(), "declared: addresses, leaky")
}

// A with relation reaches the shape whole: the constraints filter the
// export's own query only.
func TestExportRowsWithRelation(t *testing.T) {
	exportRowsWorkspace(t)
	for _, args := range []string{`{"zone":"internal","owner":"platform"}`, `{"zone":"public","owner":"edge-team"}`} {
		require.NoError(t, runCLI(t, "facts", "add", "--relation", "zone_owner", "--args", args).Err)
	}
	out := filepath.Join(t.TempDir(), "zoned.json")
	r := runCLI(t, "export", "rows", "zoned", "host=edge", "--out", out)
	require.NoError(t, r.Err, r.Stderr)
	got, err := os.ReadFile(out)
	require.NoError(t, err)
	assert.JSONEq(t, `[{"host":"edge","owner":"edge-team"}]`, string(got))
}

// A summary that fails to evaluate is a warning on stderr: the document is
// still written with every row.
func TestExportRowsSummaryFailureWarns(t *testing.T) {
	exportRowsWorkspace(t)
	out := filepath.Join(t.TempDir(), "hosts.json")

	r := runCLI(t, "export", "rows", "summarybad", "--out", out)
	require.NoError(t, r.Err, r.Stderr)
	assert.Contains(t, r.Stderr, "Export summarybad (")
	assert.Contains(t, r.Stderr, "addresses.cue): the summary failed to evaluate")
	assert.Contains(t, r.Stderr, "exports.summarybad.shape.summary: undefined field: missing")
	got, err := os.ReadFile(out)
	require.NoError(t, err)
	assert.JSONEq(t, `["api","edge","web"]`, string(got))
	assert.Contains(t, r.Stdout, "Wrote 3 row(s) of host_address to ")
}
