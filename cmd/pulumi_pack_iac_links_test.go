package cmd

import (
	"io/fs"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"cuelang.org/go/cue/ast"
	"cuelang.org/go/cue/parser"
	"github.com/stretchr/testify/require"

	gcppack "github.com/chazu/pudl/packs/gcp"
	pulumipack "github.com/chazu/pudl/packs/pulumi"
)

// iacGCPLinks maps each GCP pack schema that declares a gcp.resource key to
// the Pulumi types that are the same resource. The Pulumi pack must derive
// the key for every one of them.
var iacGCPLinks = map[string][]string{
	"#Network":        {"gcp:compute/network:Network"},
	"#Subnetwork":     {"gcp:compute/subnetwork:Subnetwork"},
	"#Address":        {"gcp:compute/address:Address", "gcp:compute/globalAddress:GlobalAddress"},
	"#ForwardingRule": {"gcp:compute/forwardingRule:ForwardingRule", "gcp:compute/globalForwardingRule:GlobalForwardingRule"},
	"#Router":         {"gcp:compute/router:Router"},
	// Both spellings occur across provider versions.
	"#ServiceAccount": {"gcp:serviceaccount/account:Account", "gcp:serviceAccount/account:Account"},
	"#GKECluster":     {"gcp:container/cluster:Cluster"},
	"#Bucket":         {"gcp:storage/bucket:Bucket"},
}

// TestPulumiPackIaCLinkListsEqual holds the two sides of the gcp.resource
// link equal. iac_link_kind lists a kind only when the Pulumi pack derives
// the key for the state resources of every type that carries it on the live
// side. If a live schema declares the key and its Pulumi type is missing
// from _pulumiGCPName, a managed resource of that type reads as unmanaged,
// and an import then gives the resource two owners.
func TestPulumiPackIaCLinkListsEqual(t *testing.T) {
	// Live side: the GCP pack schemas whose same_resource names gcp.resource.
	var live []string
	for _, def := range packTopLevel(t, gcppack.Files, "schema/gcp") {
		for _, sr := range fieldsNamed(def.Value, "same_resource") {
			if len(stringLiterals(sr, regexp.MustCompile(`^gcp\.resource$`))) > 0 {
				live = append(live, fieldName(def))
			}
		}
	}
	var want, wantTypes []string
	for schema, types := range iacGCPLinks {
		want = append(want, schema)
		wantTypes = append(wantTypes, types...)
	}
	sort.Strings(live)
	sort.Strings(want)
	require.Equal(t, want, live, "a GCP schema declares the gcp.resource key: add its Pulumi types to _pulumiGCPName and to iacGCPLinks")

	// State side: the Pulumi types that _pulumiGCPName gives a live.name.
	typeToken := regexp.MustCompile(`^gcp:[A-Za-z]+/[A-Za-z]+:[A-Za-z]+$`)
	var state []string
	for _, f := range packTopLevel(t, pulumipack.Files, "schema/models") {
		if name := fieldName(f); name == "_pulumiGCPNamed" || name == "_pulumiGCPName" {
			state = append(state, stringLiterals(f.Value, typeToken)...)
		}
	}
	sort.Strings(state)
	sort.Strings(wantTypes)
	require.Equal(t, wantTypes, state, "_pulumiGCPName and the GCP pack's gcp.resource schemas must name the same types")
}

// packTopLevel parses every CUE file of dir in a pack and returns the
// top-level fields.
func packTopLevel(t *testing.T, files fs.FS, dir string) []*ast.Field {
	t.Helper()
	entries, err := fs.ReadDir(files, dir)
	require.NoError(t, err)
	var out []*ast.Field
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".cue") {
			continue
		}
		src, err := fs.ReadFile(files, dir+"/"+e.Name())
		require.NoError(t, err)
		file, err := parser.ParseFile(e.Name(), src)
		require.NoError(t, err)
		for _, d := range file.Decls {
			if f, ok := d.(*ast.Field); ok {
				out = append(out, f)
			}
		}
	}
	return out
}

func fieldName(f *ast.Field) string {
	name, _, _ := ast.LabelName(f.Label)
	return name
}

// fieldsNamed returns every field called name below node. A path such as
// `a: b: c` is nested fields, so the walk finds it too.
func fieldsNamed(node ast.Node, name string) []*ast.Field {
	var out []*ast.Field
	ast.Walk(node, func(n ast.Node) bool {
		if f, ok := n.(*ast.Field); ok && fieldName(f) == name {
			out = append(out, f)
		}
		return true
	}, nil)
	return out
}

// stringLiterals returns the string literals below node that match re.
func stringLiterals(node ast.Node, re *regexp.Regexp) []string {
	var out []string
	ast.Walk(node, func(n ast.Node) bool {
		if lit, ok := n.(*ast.BasicLit); ok {
			if s, err := strconv.Unquote(lit.Value); err == nil && re.MatchString(s) {
				out = append(out, s)
			}
		}
		return true
	}, nil)
	return out
}
