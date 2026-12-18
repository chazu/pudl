package systemmodel

import (
	"fmt"
	"strings"

	"cuelang.org/go/cue"
)

// SubPlaceholder is replaced by each sub-input of an input in a run's get and
// in the string values of its set.
const SubPlaceholder = "{{sub}}"

// HTTPSubEnumeration is each.sub: a second level of enumeration. For every
// input, Get (with ItemPlaceholder replaced by the input) lists its
// sub-inputs, and the runs are repeated for each. The input stays the unit
// of the observation scope: its records are those of all its sub-inputs.
type HTTPSubEnumeration struct {
	Get  string    `json:"get"`
	List string    `json:"list"`
	Page *HTTPPage `json:"page,omitempty"`
	// EmptyStatus and EmptyCheck mean what they mean on a run: a listing
	// with such a response is an empty input, not a failed one.
	EmptyStatus []int      `json:"empty_status,omitempty"`
	EmptyCheck  *Predicate `json:"-"`
	// Item maps one listed element to its sub-input; nil when elements are
	// strings. Read from the CUE value; it is not recorded.
	Item *Transform `json:"-"`
}

// ForSub returns the run for one sub-input: the sub placeholder replaced in
// get and in set's string values. The receiver is not modified.
func (r HTTPRun) ForSub(sub string) HTTPRun {
	return r.with(SubPlaceholder, sub)
}

// ForItem returns the sub-enumeration's request path for one input.
func (s *HTTPSubEnumeration) ForItem(item string) string {
	return strings.ReplaceAll(s.Get, ItemPlaceholder, item)
}

// decode reads the item mapping and the empty_check of each.sub.
func (s *HTTPSubEnumeration) decode(v cue.Value) error {
	if item := v.LookupPath(cue.ParsePath("item")); item.Exists() {
		t, err := NewTransform(item)
		if err != nil {
			return fmt.Errorf("populate.each.sub.item: %w", err)
		}
		s.Item = t
	}
	if c := v.LookupPath(cue.ParsePath("empty_check")); c.Exists() {
		pred, err := NewPredicate(c)
		if err != nil {
			return fmt.Errorf("populate.each.sub.empty_check: %w", err)
		}
		s.EmptyCheck = pred
	}
	return nil
}

// validate requires the sub-enumeration to list per input, and every run to
// use the sub placeholder exactly when there is a sub-enumeration. s may be
// nil.
func (s *HTTPSubEnumeration) validate(runs []HTTPRun) error {
	if s != nil {
		if !strings.Contains(s.Get, ItemPlaceholder) {
			return fmt.Errorf("each.sub does not use %s, so it would list the same sub-inputs for every input", ItemPlaceholder)
		}
		if strings.Contains(s.Get, SubPlaceholder) {
			return fmt.Errorf("each.sub uses %s, which only a run can use", SubPlaceholder)
		}
		if s.EmptyCheck != nil && len(s.EmptyStatus) == 0 {
			return fmt.Errorf("each.sub has empty_check but no empty_status for it to narrow")
		}
	}
	for i, run := range runs {
		uses := run.uses(SubPlaceholder)
		switch {
		case s != nil && !uses:
			return fmt.Errorf("run %d does not use %s, so `each.sub` would repeat it identically", i, SubPlaceholder)
		case s == nil && uses:
			return fmt.Errorf("run %d uses %s but the populate declares no `each.sub`", i, SubPlaceholder)
		}
	}
	return nil
}
