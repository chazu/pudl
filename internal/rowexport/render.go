package rowexport

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"

	"cuelang.org/go/cue"

	"github.com/chazu/pudl/internal/secrets"
)

// Document is a rendered export: the bytes to write and the lines to print.
type Document struct {
	Bytes   []byte
	Summary []string
	// SummaryErr is the CUE error of a summary that failed to evaluate.
	// Summary is then empty, and the document is still good to write.
	SummaryErr error
}

var (
	outPath     = cue.ParsePath("out")
	summaryPath = cue.ParsePath("summary")
	withPath    = cue.ParsePath("with")
)

// Render is RenderWith for an export that declares no with relation.
func (e Export) Render(rows []map[string]any) (*Document, error) {
	return e.RenderWith(rows, nil)
}

// RenderWith passes every row to the shape as one `in` list and returns the
// document that `out` gives. with holds the rows of each relation that the
// export's with field names. The shape gets them at with.<name>, and an
// empty list for a name that with does not hold. All rows are sorted first,
// so the same rows give the same document. out must be a concrete object or
// list. A summary that fails to evaluate sets SummaryErr and does not stop
// the export. A summary that evaluates to something other than a list of
// strings is an error.
func (e Export) RenderWith(rows []map[string]any, with map[string][]map[string]any) (*Document, error) {
	sorted, err := sortRows(rows)
	if err != nil {
		return nil, err
	}
	filled, err := e.shape.Fill(sorted)
	if err != nil {
		return nil, fmt.Errorf("shape: rows: %w", err)
	}
	if len(e.With) > 0 {
		more := map[string][]map[string]any{}
		for name := range e.With {
			if more[name], err = sortRows(with[name]); err != nil {
				return nil, fmt.Errorf("with.%s: %w", name, err)
			}
		}
		filled = filled.FillPath(withPath, more)
		if err := filled.Err(); err != nil {
			return nil, fmt.Errorf("shape: with: %w", err)
		}
	}
	out := filled.LookupPath(outPath)
	if err := out.Validate(cue.Concrete(true)); err != nil {
		return nil, fmt.Errorf("shape: out: %w", err)
	}
	if k := out.Kind(); k != cue.StructKind && k != cue.ListKind {
		return nil, fmt.Errorf("shape: out is %v, not an object or a list", k)
	}
	raw, err := out.MarshalJSON()
	if err != nil {
		return nil, fmt.Errorf("shape: out: %w", err)
	}
	var doc bytes.Buffer
	if err := json.Indent(&doc, raw, "", "  "); err != nil {
		return nil, fmt.Errorf("shape: out: %w", err)
	}
	doc.WriteByte('\n')

	result := &Document{Bytes: doc.Bytes()}
	if summary := filled.LookupPath(summaryPath); summary.Exists() {
		// Decode gives an empty list, and no error, for a summary that
		// refers to a missing field, so validate first.
		if err := summary.Validate(cue.Concrete(true)); err != nil {
			result.SummaryErr = err
		} else if err := summary.Decode(&result.Summary); err != nil {
			return nil, fmt.Errorf("shape: summary must be a list of strings: %w", err)
		}
	}
	return result, nil
}

// Secrets returns the likely secrets in the document. A finding names a path
// and a kind, never a value.
func (d *Document) Secrets() ([]secrets.Finding, error) {
	return secrets.ScanJSON(d.Bytes, secrets.Options{})
}

// sortRows orders rows by their JSON encoding, which has sorted keys.
func sortRows(rows []map[string]any) ([]map[string]any, error) {
	type keyed struct {
		key string
		row map[string]any
	}
	all := make([]keyed, len(rows))
	for i, row := range rows {
		b, err := json.Marshal(row)
		if err != nil {
			return nil, fmt.Errorf("row %d: %w", i, err)
		}
		all[i] = keyed{string(b), row}
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].key < all[j].key })
	out := make([]map[string]any, len(all))
	for i, k := range all {
		out[i] = k.row
	}
	return out, nil
}
