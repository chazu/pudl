package populate

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"sort"

	"github.com/chazu/pudl/internal/fieldpath"
	"github.com/chazu/pudl/internal/systemmodel"
)

// enumerate pages through a list (each's, or each.sub's) and returns its
// inputs, in order, without duplicates. On an error it also returns the
// inputs listed before it.
func (c *httpSource) enumerate(get, list string, page *systemmodel.HTTPPage, mapping *systemmodel.Transform) ([]string, error) {
	listPath, err := fieldpath.Parse(list)
	if err != nil {
		return nil, fmt.Errorf("list: %w", err)
	}
	items := make([]string, 0)
	seen := map[string]bool{}
	err = c.pages(get, page, func(body any) ([]any, error) {
		obj, ok := body.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("response is %s, not a JSON object", jsonKind(body))
		}
		listed, err := lookupArray(obj, listPath)
		if err != nil {
			return nil, err
		}
		for _, element := range listed {
			item, err := listedItem(mapping, element, len(items))
			if err != nil {
				return nil, err
			}
			if err := systemmodel.ValidateItem(item); err != nil {
				return nil, err
			}
			if !seen[item] {
				seen[item] = true
				items = append(items, item)
			}
		}
		return listed, nil
	})
	return items, err
}

// listedItem is one listed element's input: the item mapping's string, or the
// element itself when it is a string.
func listedItem(mapping *systemmodel.Transform, element any, index int) (string, error) {
	if mapping != nil {
		item, err := mapping.String(element)
		if err != nil {
			return "", fmt.Errorf("element %d: item could not be evaluated%s", index, systemmodel.ErrorPaths(err))
		}
		return item, nil
	}
	switch v := element.(type) {
	case string:
		return v, nil
	case json.Number:
		return v.String(), nil
	}
	return "", fmt.Errorf("element %d is %s, not a string (set item to map it)", index, jsonKind(element))
}

// observe sends one run's GET, and its further pages, and returns the
// records, transformed and with set applied. A failed request or a bad
// record is the run's failed input; a first response whose status the run
// declares empty is an empty input; a record that keeps a rejected key fails
// the populate.
func (c *httpSource) observe(run systemmodel.HTTPRun) ([]any, *FailedInput, *EmptyInput, error) {
	fail := func(err error) ([]any, *FailedInput, *EmptyInput, error) {
		return nil, &FailedInput{ExitStatus: -1, Error: err.Error()}, nil, nil
	}
	var listed []any
	err := c.pages(run.Get, run.Page, func(body any) ([]any, error) {
		page, err := runRecords(body, run.Records, run.RecordsOptional)
		listed = append(listed, page...)
		return page, err
	})
	if errors.Is(err, errHTTPPopulate) {
		return nil, nil, nil, err
	}
	var status statusError
	if errors.As(err, &status) && len(listed) == 0 && slices.Contains(run.EmptyStatus, status.code) && emptyBody(run.EmptyCheck, status.body) {
		return nil, nil, &EmptyInput{ExitStatus: -1, Pattern: fmt.Sprintf("HTTP %d", status.code), Reason: status.Error()}, nil
	}
	if err != nil {
		return fail(err)
	}
	assignments := flattenSet(nil, run.Set)
	records := make([]any, 0, len(listed))
	for i, v := range listed {
		obj, ok := v.(map[string]any)
		if !ok {
			return fail(fmt.Errorf("record %d is %s, not a JSON object", i, jsonKind(v)))
		}
		kept := []map[string]any{obj}
		if run.Transform != nil {
			outs, err := run.Transform.Records(obj)
			if err != nil {
				// CUE messages quote values, which may be secrets: name paths.
				return fail(fmt.Errorf("record %d: transform failed%s", i, systemmodel.ErrorPaths(err)))
			}
			kept = outs
		}
		for _, obj := range kept {
			for _, a := range assignments {
				if err := a.path.Set(obj, a.value); err != nil {
					return fail(fmt.Errorf("set: %w", err))
				}
			}
			if key, found := rejectedKey(obj, c.spec.RejectKeys); found {
				return nil, nil, nil, fmt.Errorf("record %d still has rejected key %q after the transform; nothing is ingested", i, key)
			}
			records = append(records, obj)
		}
	}
	return records, nil, nil, nil
}

// emptyBody reports whether an error response's body passes the run's
// empty_check; without a check every body does.
func emptyBody(check *systemmodel.Predicate, body any) bool {
	if check == nil {
		return true
	}
	ok, _ := check.Eval(body)
	return ok
}

// runRecords selects a response's records: the array at path, or without a
// path the response itself (one object, or an array). null at path is no
// records; a missing path is an error, so an API that changes its shape is
// not read as "nothing here", unless optional says the API omits it when
// empty.
func runRecords(body any, path string, optional bool) ([]any, error) {
	if path == "" {
		if list, ok := body.([]any); ok {
			return list, nil
		}
		return []any{body}, nil
	}
	p, err := fieldpath.Parse(path)
	if err != nil {
		return nil, fmt.Errorf("records: %w", err)
	}
	obj, ok := body.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("response is %s, not a JSON object", jsonKind(body))
	}
	if _, found := p.Lookup(obj); !found && optional {
		return nil, nil
	}
	return lookupArray(obj, p)
}

func lookupArray(obj map[string]any, p fieldpath.Path) ([]any, error) {
	v, ok := p.Lookup(obj)
	if !ok {
		return nil, fmt.Errorf("response has no %s", p)
	}
	if v == nil {
		return nil, nil
	}
	list, ok := v.([]any)
	if !ok {
		return nil, fmt.Errorf("response %s is %s, not an array", p, jsonKind(v))
	}
	return list, nil
}

func lookupString(obj map[string]any, p fieldpath.Path) (string, bool) {
	v, ok := p.Lookup(obj)
	if !ok {
		return "", false
	}
	s, ok := v.(string)
	return s, ok
}

// withQuery sets one query parameter on a request path.
func withQuery(path, param, value string) (string, error) {
	u, err := url.Parse(path)
	if err != nil {
		return "", err
	}
	q := u.Query()
	q.Set(param, value)
	u.RawQuery = q.Encode()
	return u.String(), nil
}

// rejectedKey finds a key of reject at any depth of v, sorted so the first
// found is stable.
func rejectedKey(v any, reject []string) (string, bool) {
	if len(reject) == 0 {
		return "", false
	}
	switch v := v.(type) {
	case map[string]any:
		keys := make([]string, 0, len(v))
		for k := range v {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			for _, r := range reject {
				if k == r {
					return k, true
				}
			}
			if key, found := rejectedKey(v[k], reject); found {
				return key, true
			}
		}
	case []any:
		for _, child := range v {
			if key, found := rejectedKey(child, reject); found {
				return key, true
			}
		}
	}
	return "", false
}

// jsonKind names a decoded JSON value's kind without its content.
func jsonKind(v any) string {
	switch v.(type) {
	case nil:
		return "null"
	case map[string]any:
		return "an object"
	case []any:
		return "an array"
	case string:
		return "a string"
	case json.Number:
		return "a number"
	case bool:
		return "a boolean"
	}
	return fmt.Sprintf("%T", v)
}
