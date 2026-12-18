package populate

import (
	"errors"
	"fmt"
	"slices"

	"github.com/chazu/pudl/internal/systemmodel"
)

// listSubs lists the sub-inputs of one input (each.sub). The listing counts
// as one run of res. A listing whose first response has a status of the
// sub-enumeration's empty_status (and passes its empty_check) is an empty
// input; any other failed listing is a failed input of item, so its
// observation is incomplete. Either way the input has no sub-inputs. It
// fails only when the populate fails.
func (c *httpSource) listSubs(res *Result, failFast bool, sub systemmodel.HTTPSubEnumeration, item string) ([]string, error) {
	i := res.Runs
	res.Runs++
	get := sub.ForItem(item)
	subs, err := c.enumerate(get, sub.List, sub.Page, sub.Item)
	if err == nil {
		return subs, nil
	}
	if errors.Is(err, errHTTPPopulate) {
		return nil, fmt.Errorf("populate each.sub (GET %s): %w", get, err)
	}
	var status statusError
	if errors.As(err, &status) && len(subs) == 0 && slices.Contains(sub.EmptyStatus, status.code) && emptyBody(sub.EmptyCheck, status.body) {
		res.Empty = append(res.Empty, EmptyInput{Run: i, Item: item, Request: "GET " + get, ExitStatus: -1,
			Pattern: fmt.Sprintf("HTTP %d", status.code), Reason: status.Error()})
		return nil, nil
	}
	failure := FailedInput{Run: i, Item: item, Request: "GET " + get, ExitStatus: -1, Error: err.Error()}
	if failFast {
		return nil, failure.Err()
	}
	res.Failed = append(res.Failed, failure)
	return nil, nil
}

// forSubs repeats runs for every sub-input, in sub-input order.
func forSubs(runs []systemmodel.HTTPRun, subs []string) []systemmodel.HTTPRun {
	out := make([]systemmodel.HTTPRun, 0, len(runs)*len(subs))
	for _, sub := range subs {
		for _, run := range runs {
			out = append(out, run.ForSub(sub))
		}
	}
	return out
}
