package rowexport

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func writeDecl(t *testing.T, dir, name, source string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(dir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(source), 0o644))
}

func TestLoadShadowsByNameAndSkipsMissingDirs(t *testing.T) {
	pack, workspace := t.TempDir(), t.TempDir()
	writeDecl(t, pack, "a.cue", `exports: {
	one: {query: "r1", shape: {in: _, out: {from: "pack"}}, format: "json"}
	two: {query: "r2", shape: {in: _, out: [for r in in {r.id}]}, format: "json"}
}`)
	writeDecl(t, workspace, "b.cue", `exports: one: {query: "r1", shape: {in: _, out: {from: "workspace"}}, format: "json"}`)

	exports, err := Load(filepath.Join(pack, "missing"), pack, workspace)
	require.NoError(t, err)
	assert.Equal(t, []string{"one", "two"}, Names(exports))

	doc, err := exports["one"].Render(nil)
	require.NoError(t, err)
	assert.JSONEq(t, `{"from":"workspace"}`, string(doc.Bytes))
	assert.Empty(t, doc.Summary)

	// Rows reach the shape sorted, whatever order the query gave them.
	doc, err = exports["two"].Render([]map[string]any{{"id": "b"}, {"id": "a"}})
	require.NoError(t, err)
	assert.JSONEq(t, `["a","b"]`, string(doc.Bytes))
}

func TestLoadRejectsBadDeclarations(t *testing.T) {
	cases := map[string]struct{ source, want string }{
		"no query":      {`exports: x: {shape: {in: _, out: {}}, format: "json"}`, "query is required"},
		"no shape":      {`exports: x: {query: "r", format: "json"}`, "shape is required"},
		"no out":        {`exports: x: {query: "r", shape: {in: _}, format: "json"}`, "out is required"},
		"no format":     {`exports: x: {query: "r", shape: {in: _, out: {}}}`, "format is required"},
		"bad format":    {`exports: x: {query: "r", shape: {in: _, out: {}}, format: "xml"}`, `format "xml" is not supported`},
		"unknown field": {`exports: x: {query: "r", shape: {in: _, out: {}}, format: "json", run: "x"}`, `unknown field "run"`},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			writeDecl(t, dir, "x.cue", c.source)
			_, err := Load(dir)
			require.Error(t, err)
			assert.Contains(t, err.Error(), c.want)
		})
	}

	dir := t.TempDir()
	decl := `exports: x: {query: "r", shape: {in: _, out: {}}, format: "json"}`
	writeDecl(t, dir, "a.cue", decl)
	writeDecl(t, dir, "b.cue", decl)
	_, err := Load(dir)
	require.Error(t, err)
	assert.Contains(t, err.Error(), `export "x" is declared in`)
}

func TestRenderRejectsAnOutThatIsNotADocument(t *testing.T) {
	dir := t.TempDir()
	writeDecl(t, dir, "x.cue", `exports: {
	scalar:     {query: "r", shape: {in: _, out: len(in)}, format: "json"}
	incomplete: {query: "r", shape: {in: _, out: {name: string}}, format: "json"}
	summary:    {query: "r", shape: {in: _, out: {}, summary: [1]}, format: "json"}
}`)
	exports, err := Load(dir)
	require.NoError(t, err)
	for name, want := range map[string]string{
		"scalar": "not an object or a list", "incomplete": "shape: out", "summary": "list of strings",
	} {
		_, err := exports[name].Render(nil)
		require.Error(t, err, name)
		assert.Contains(t, err.Error(), want)
	}
}

// A summary that fails to evaluate does not stop the export: the document
// keeps every row and SummaryErr holds the CUE error.
func TestRenderKeepsTheDocumentWhenTheSummaryFails(t *testing.T) {
	dir := t.TempDir()
	writeDecl(t, dir, "x.cue", `exports: {
	missing: {query: "r", shape: {in: _, out: [for r in in {r.id}], summary: in[0].nope}, format: "json"}
	interp:  {query: "r", shape: {in: _, out: [for r in in {r.id}], summary: ["first \(in[0].nope)"]}, format: "json"}
	index:   {query: "r", shape: {in: _, out: [for r in in {r.id}], summary: ["\(in[5].id)"]}, format: "json"}
}`)
	exports, err := Load(dir)
	require.NoError(t, err)
	for name, want := range map[string]string{
		"missing": "exports.missing.shape.summary: undefined field: nope",
		"interp":  "exports.interp.shape.summary.0: invalid interpolation: undefined field: nope",
		"index":   "exports.index.shape.summary.0: invalid interpolation: index out of range [5] with length 2",
	} {
		doc, err := exports[name].Render([]map[string]any{{"id": "b"}, {"id": "a"}})
		require.NoError(t, err, name)
		assert.JSONEq(t, `["a","b"]`, string(doc.Bytes), name)
		assert.Empty(t, doc.Summary, name)
		require.Error(t, doc.SummaryErr, name)
		assert.Contains(t, doc.SummaryErr.Error(), want, name)
	}
}

func TestDocumentSecrets(t *testing.T) {
	// A well-known documentation key ID, not a credential.
	doc := &Document{Bytes: []byte(`{"items":[{"key":"AKIAIOSFODNN7EXAMPLE"}]}`)}
	found, err := doc.Secrets()
	require.NoError(t, err)
	require.Len(t, found, 1)
	assert.Equal(t, "items[*].key", found[0].Path)

	found, err = (&Document{Bytes: []byte(`{"items":[{"name":"web"}]}`)}).Secrets()
	require.NoError(t, err)
	assert.Empty(t, found)
}

func TestCheckOutPath(t *testing.T) {
	outside := t.TempDir()
	got, err := CheckOutPath(filepath.Join(outside, "doc.json"))
	require.NoError(t, err)
	resolved, err := filepath.EvalSymlinks(outside)
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(resolved, "doc.json"), got)

	root := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(root, "sub"), 0o755))
	_, err = CheckOutPath(filepath.Join(root, "sub", "doc.json"), "", root)
	require.ErrorContains(t, err, "inside the workspace")

	// A link out of a clean directory does not hide the workspace.
	link := filepath.Join(outside, "link")
	require.NoError(t, os.Symlink(filepath.Join(root, "sub"), link))
	_, err = CheckOutPath(filepath.Join(link, "doc.json"), root)
	require.ErrorContains(t, err, "inside the workspace")

	// A linked work tree has a .git file, not a directory.
	tree := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(tree, "a", "b"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(tree, ".git"), []byte("gitdir: elsewhere\n"), 0o644))
	_, err = CheckOutPath(filepath.Join(tree, "a", "b", "doc.json"))
	require.ErrorContains(t, err, "inside a git work tree")

	_, err = CheckOutPath(filepath.Join(outside, "no-such-dir", "doc.json"))
	require.ErrorContains(t, err, "not usable")
	_, err = CheckOutPath(outside)
	require.ErrorContains(t, err, "is a directory")
}

// The files of one directory are one CUE package: a hidden field of one file
// serves an export of another. A with relation's rows reach the shape at
// with.<name>, sorted, and a name with no rows is an empty list.
func TestLoadSharesHiddenFieldsAndRendersWith(t *testing.T) {
	dir := t.TempDir()
	writeDecl(t, dir, "shared.cue", "package exports\n\n_mark: {from: string, out: \"<\\(from)>\"}\n")
	writeDecl(t, dir, "hosts.cue", `package exports

exports: hosts: {
	query: "host"
	with: {owners: "host_owner", notes: "host_note"}
	shape: {
		in: _
		with: {owners: _, notes: _}
		let ownerOf = {for o in with.owners {(o.host): o.owner}}
		out: {
			hosts: [for r in in {name: (_mark & {from: r.host}).out, owner: ownerOf[r.host]}]
			notes: len(with.notes)
		}
	}
	format: "json"
}
`)
	exports, err := Load(dir)
	require.NoError(t, err)
	export := exports["hosts"]
	assert.Equal(t, filepath.Join(dir, "hosts.cue"), export.Source)
	assert.Equal(t, map[string]string{"owners": "host_owner", "notes": "host_note"}, export.With)

	doc, err := export.RenderWith(
		[]map[string]any{{"host": "web"}, {"host": "api"}},
		map[string][]map[string]any{"owners": {{"host": "web", "owner": "ann"}, {"host": "api", "owner": "bo"}}})
	require.NoError(t, err)
	assert.JSONEq(t, `{"hosts":[{"name":"<api>","owner":"bo"},{"name":"<web>","owner":"ann"}],"notes":0}`, string(doc.Bytes))

	bad := t.TempDir()
	writeDecl(t, bad, "x.cue", `exports: x: {query: "r", with: {more: ""}, shape: {in: _, out: {}}, format: "json"}`)
	_, err = Load(bad)
	require.ErrorContains(t, err, "with: more must not be blank")
}
