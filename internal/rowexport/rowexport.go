// Package rowexport reads named exports and renders query rows through them.
//
// A pack or a workspace declares an export in a CUE file under
// schema/pudl/exports/:
//
//	exports: "<name>": {
//		query:  "<relation>"
//		shape:  {in: _, out: {...}, summary?: [...string]}
//		format: "json"
//		freshness?: {schemas: [...], max_lag?: "24h"}
//	}
//
// shape is the same `{in, out}` mechanism as a run's transform, but in is the
// list of all rows and out is the whole document. The optional summary is a
// list of lines for the command to print. The optional freshness is a guard
// against stale data (freshness.go). The package runs no query and writes no
// file. It has no database access.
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
	"cuelang.org/go/cue/cuecontext"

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
	// Freshness is nil when the export declares no guard.
	Freshness *Freshness
	shape     *systemmodel.Transform
}

// Load reads the exports declared in the .cue files of each directory. A
// later directory shadows an earlier one by export name, as rule paths do. A
// directory that does not exist declares nothing.
func Load(dirs ...string) (map[string]Export, error) {
	ctx := cuecontext.New()
	exports := map[string]Export{}
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			if os.IsNotExist(err) || errors.Is(err, syscall.ENOTDIR) {
				continue
			}
			return nil, err
		}
		inDir := map[string]string{}
		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".cue") {
				continue
			}
			path := filepath.Join(dir, entry.Name())
			found, err := loadFile(ctx, path)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", path, err)
			}
			for _, e := range found {
				if other, dup := inDir[e.Name]; dup {
					return nil, fmt.Errorf("export %q is declared in %s and in %s", e.Name, other, path)
				}
				inDir[e.Name] = path
				exports[e.Name] = e
			}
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

// loadFile reads the `exports` field of one CUE file.
func loadFile(ctx *cue.Context, path string) ([]Export, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	v := ctx.CompileBytes(data, cue.Filename(path))
	if err := v.Err(); err != nil {
		return nil, err
	}
	decls := v.LookupPath(cue.ParsePath("exports"))
	if !decls.Exists() {
		return nil, nil
	}
	iter, err := decls.Fields()
	if err != nil {
		return nil, fmt.Errorf("exports: %w", err)
	}
	var out []Export
	for iter.Next() {
		name := iter.Selector().Unquoted()
		e, err := decode(name, iter.Value())
		if err != nil {
			return nil, fmt.Errorf("exports.%q: %w", name, err)
		}
		e.Source = path
		out = append(out, e)
	}
	return out, nil
}

// decode checks one declaration: query, shape and format are all required,
// freshness is optional, and no other field is accepted.
func decode(name string, v cue.Value) (Export, error) {
	e := Export{Name: name}
	iter, err := v.Fields(cue.Optional(true))
	if err != nil {
		return e, err
	}
	for iter.Next() {
		switch label := iter.Selector().Unquoted(); label {
		case "query", "shape", "format", "freshness":
		default:
			return e, fmt.Errorf("unknown field %q (allowed: query, shape, format, freshness)", label)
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
