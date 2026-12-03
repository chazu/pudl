package populate

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"

	"github.com/chazu/pudl/internal/fieldpath"
	"github.com/chazu/pudl/internal/systemmodel"
)

// maxPages bounds a list that never ends.
const maxPages = 1000

// pages sends GET get and, with page, the requests of the pages after it.
// visit reads each response and returns the elements it listed.
//
// A continuation token (page.Next) is followed until a response has none; a
// token that repeats is an error. Numbered pages start at 1 and end at the
// first page that lists nothing, or at the page count the response declares
// at page.Total; a declared count that is missing is an error, and so is a
// page that lists what the page before it listed (the API ignored the page
// number), so a list is never read as complete by accident.
func (c *httpSource) pages(get string, page *systemmodel.HTTPPage, visit func(body any) ([]any, error)) error {
	if page == nil {
		body, err := c.get(get)
		if err != nil {
			return err
		}
		_, err = visit(body)
		return err
	}
	var nextPath, totalPath fieldpath.Path
	var err error
	if page.Next != "" {
		if nextPath, err = fieldpath.Parse(page.Next); err != nil {
			return fmt.Errorf("page.next: %w", err)
		}
	}
	if page.Total != "" {
		if totalPath, err = fieldpath.Parse(page.Total); err != nil {
			return fmt.Errorf("page.total: %w", err)
		}
	}
	path := get
	if page.Numbered() {
		if path, err = withQuery(get, page.Param, "1"); err != nil {
			return err
		}
	}
	tokens := map[string]bool{}
	var previous []byte
	for n := 1; ; n++ {
		if n > maxPages {
			return fmt.Errorf("more than %d pages", maxPages)
		}
		body, err := c.get(path)
		if err != nil {
			return err
		}
		listed, err := visit(body)
		if err != nil {
			return err
		}
		obj, _ := body.(map[string]any)
		if !page.Numbered() {
			token, _ := lookupString(obj, nextPath)
			if token == "" {
				return nil
			}
			if tokens[token] {
				return errors.New("the continuation token repeats")
			}
			tokens[token] = true
			if path, err = withQuery(get, page.Param, token); err != nil {
				return err
			}
			continue
		}
		if len(listed) == 0 {
			return nil
		}
		if page.Total != "" {
			total, err := lookupCount(obj, totalPath)
			if err != nil {
				return err
			}
			if int64(n) >= total {
				return nil
			}
		}
		encoded, err := json.Marshal(listed)
		if err != nil {
			return err
		}
		if n > 1 && bytes.Equal(encoded, previous) {
			return fmt.Errorf("page %d lists what page %d listed", n, n-1)
		}
		previous = encoded
		if path, err = withQuery(get, page.Param, strconv.Itoa(n+1)); err != nil {
			return err
		}
	}
}

// lookupCount reads a whole number at p.
func lookupCount(obj map[string]any, p fieldpath.Path) (int64, error) {
	v, ok := p.Lookup(obj)
	if !ok {
		return 0, fmt.Errorf("response has no %s", p)
	}
	if n, ok := v.(json.Number); ok {
		if count, err := n.Int64(); err == nil {
			return count, nil
		}
	}
	return 0, fmt.Errorf("response %s is not a whole number", p)
}
