// Package rowexport reads named exports and renders query rows through them.
//
// A pack or a workspace declares an export in a CUE file under
// schema/pudl/exports/:
//
//	exports: "<name>": {
//		query:  "<relation>"
//		shape:  {in: _, out: {...}, summary?: [...string]}
//		format: "json"
//		with?: {<name>: "<relation>"}
//		freshness?: {schemas: [...], max_lag?: "24h"}
//	}
//
// shape is the same `{in, out}` mechanism as a run's transform, but in is the
// list of all rows and out is the whole document. The optional summary is a
// list of lines for the command to print. The optional with names more
// relations: the shape gets every row of each one at with.<name>. The
// optional freshness is a guard against stale data (freshness.go). The .cue
// files of one directory are one CUE package, so they share hidden fields.
// The package runs no query and writes no file. It has no database access.
package rowexport

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/ast"
	"cuelang.org/go/cue/build"
	"cuelang.org/go/cue/cuecontext"
	"cuelang.org/go/cue/parser"

	"github.com/chazu/pudl/internal/systemmodel"
)

// FormatJSON is the one output format.
const FormatJSON = "json"

// Export is one declared export.
type Export struct {
	Name   string
	Query  string // the relation to query
	Format string
	Source string // the file that declares it
	// With maps a name to a relation. The shape gets that relation's rows
	// at with.<name>.
	With map[string]string
	// Freshness is nil when the export declares no guard.
	Freshness *Freshness
	shape     *systemmodel.Transform
}

// Load reads the exports declared in the .cue files of each directory. The
// files of one directory are one CUE package. A later directory shadows an
// earlier one by export name, as rule paths do. A directory that does not
// exist declares nothing.
func Load(dirs ...string) (map[string]Export, error) {
	ctx := cuecontext.New()
	exports := map[string]Export{}
	for _, dir := range dirs {
		found, err := loadDir(ctx, dir)
		if err != nil {
			return nil, err
		}
		for _, e := range found {
			exports[e.Name] = e
		}
	}
	return exports, nil
}

// Names lists the export names in order.
func Names(exports map[string]Export) []string {
	names := make([]string, 0, len(exports))
	for name := range exports {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// loadDir reads the `exports` field of the package that the .cue files of one
// directory make. An export name must be in one file only.
func loadDir(ctx *cue.Context, dir string) ([]Export, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) || errors.Is(err, syscall.ENOTDIR) {
			return nil, nil
		}
		return nil, err
	}
	inst := build.NewContext().NewInstance(dir, nil)
	source := map[string]string{}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".cue") {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		file, err := parser.ParseFile(path, data, parser.ParseComments)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		for _, name := range declaredNames(file) {
			if other, dup := source[name]; dup && other != path {
				return nil, fmt.Errorf("export %q is declared in %s and in %s", name, other, path)
			}
			source[name] = path
		}
		if err := inst.AddSyntax(file); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
	}
	if len(inst.Files) == 0 {
		return nil, nil
	}
	v := ctx.BuildInstance(inst)
	if err := v.Err(); err != nil {
		return nil, fmt.Errorf("%s: %w", dir, err)
	}
	decls := v.LookupPath(cue.ParsePath("exports"))
	if !decls.Exists() {
		return nil, nil
	}
	iter, err := decls.Fields()
	if err != nil {
		return nil, fmt.Errorf("%s: exports: %w", dir, err)
	}
	var out []Export
	for iter.Next() {
		name := iter.Selector().Unquoted()
		where := dir
		if path, ok := source[name]; ok {
			where = path
		}
		e, err := decode(name, iter.Value())
		if err != nil {
			return nil, fmt.Errorf("%s: exports.%q: %w", where, name, err)
		}
		e.Source = where
		out = append(out, e)
	}
	return out, nil
}

// declaredNames lists the export names that one file declares: the fields
// of each top-level `exports` struct.
func declaredNames(file *ast.File) []string {
	var names []string
	for _, decl := range file.Decls {
		field, ok := decl.(*ast.Field)
		if !ok {
			continue
		}
		if label, _, err := ast.LabelName(field.Label); err != nil || label != "exports" {
			continue
		}
		lit, ok := field.Value.(*ast.StructLit)
		if !ok {
			continue
		}
		for _, elt := range lit.Elts {
			if f, ok := elt.(*ast.Field); ok {
				if name, _, err := ast.LabelName(f.Label); err == nil {
					names = append(names, name)
				}
			}
		}
	}
	return names
}

// decode checks one declaration: query, shape and format are all required,
// with and freshness are optional, and no other field is accepted.
func decode(name string, v cue.Value) (Export, error) {
	e := Export{Name: name}
	iter, err := v.Fields(cue.Optional(true))
	if err != nil {
		return e, err
	}
	for iter.Next() {
		switch label := iter.Selector().Unquoted(); label {
		case "query", "shape", "format", "with", "freshness":
		default:
			return e, fmt.Errorf("unknown field %q (allowed: query, shape, format, with, freshness)", label)
		}
	}
	if e.Query, err = requiredString(v, "query"); err != nil {
		return e, err
	}
	if e.Format, err = requiredString(v, "format"); err != nil {
		return e, err
	}
	if e.Format != FormatJSON {
		return e, fmt.Errorf("format %q is not supported (allowed: %s)", e.Format, FormatJSON)
	}
	shape := v.LookupPath(cue.ParsePath("shape"))
	if !shape.Exists() {
		return e, fmt.Errorf("shape is required")
	}
	if e.shape, err = systemmodel.NewTransform(shape); err != nil {
		return e, fmt.Errorf("shape: %w", err)
	}
	if e.With, err = decodeWith(v.LookupPath(cue.ParsePath("with"))); err != nil {
		return e, fmt.Errorf("with: %w", err)
	}
	if e.Freshness, err = decodeFreshness(v.LookupPath(cue.ParsePath("freshness"))); err != nil {
		return e, fmt.Errorf("freshness: %w", err)
	}
	return e, nil
}

func requiredString(v cue.Value, field string) (string, error) {
	f := v.LookupPath(cue.ParsePath(field))
	if !f.Exists() {
		return "", fmt.Errorf("%s is required", field)
	}
	s, err := f.String()
	if err != nil {
		return "", fmt.Errorf("%s: %w", field, err)
	}
	if strings.TrimSpace(s) == "" {
		return "", fmt.Errorf("%s must not be blank", field)
	}
	return s, nil
}

// decodeWith reads the optional with field: a name for each more relation.
func decodeWith(v cue.Value) (map[string]string, error) {
	if !v.Exists() {
		return nil, nil
	}
	with := map[string]string{}
	if err := v.Decode(&with); err != nil {
		return nil, fmt.Errorf("must map a name to a relation: %w", err)
	}
	for name, relation := range with {
		if strings.TrimSpace(relation) == "" {
			return nil, fmt.Errorf("%s must not be blank", name)
		}
	}
	return with, nil
}
