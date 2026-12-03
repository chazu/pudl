package rowexport

import (
	"fmt"
	"strings"
	"time"

	"cuelang.org/go/cue"

	"github.com/chazu/pudl/internal/schemaname"
)

// DefaultMaxLag is the limit of a freshness guard that states none.
const DefaultMaxLag = 24 * time.Hour

// Freshness is an export's guard against stale data. An export whose rows
// are wrong when one collector is older than the others declares it:
//
//	freshness: {schemas: ["<schema>", ...], max_lag: "24h"}
//
// The newest snapshot that observed one of Schemas must not be older than
// the newest snapshot of any other schema by more than MaxLag.
type Freshness struct {
	Schemas []string
	MaxLag  time.Duration
}

// Observation is one snapshot: the schemas it observed and when.
type Observation struct {
	Model   string
	Schemas []string
	At      time.Time
}

// StaleError says why a freshness guard refused.
type StaleError struct{ Reason string }

func (e *StaleError) Error() string { return e.Reason }

// Check compares the newest observation of the guarded schemas with the
// newest observation of every other schema. It returns a *StaleError when
// the guarded side is older by more than MaxLag, or when it has no
// observation and the other side has one. An observation with no schema is
// not a collection, so it is on neither side.
func (f *Freshness) Check(observations []Observation) error {
	guarded := map[string]bool{}
	for _, s := range f.Schemas {
		guarded[s] = true
	}
	var subject, other *Observation
	for i := range observations {
		o := &observations[i]
		if len(o.Schemas) == 0 {
			continue
		}
		side := &other
		for _, s := range o.Schemas {
			if guarded[schemaname.Normalize(s)] {
				side = &subject
				break
			}
		}
		if *side == nil || o.At.After((*side).At) {
			*side = o
		}
	}
	names := strings.Join(f.Schemas, ", ")
	switch {
	case other == nil:
		return nil
	case subject == nil:
		return &StaleError{fmt.Sprintf("no snapshot of %s exists, but %s has a snapshot of %s",
			names, describeModel(other), other.At.Format(time.RFC3339))}
	}
	if lag := other.At.Sub(subject.At); lag > f.MaxLag {
		return &StaleError{fmt.Sprintf(
			"the newest snapshot of %s (%s, %s) is %s older than the newest other snapshot (%s, %s): the limit is %s",
			names, describeModel(subject), subject.At.Format(time.RFC3339), lag.Round(time.Second),
			describeModel(other), other.At.Format(time.RFC3339), f.MaxLag)}
	}
	return nil
}

func describeModel(o *Observation) string {
	if o.Model == "" {
		return "no model"
	}
	return "model " + o.Model
}

// decodeFreshness reads the optional freshness field of a declaration.
func decodeFreshness(v cue.Value) (*Freshness, error) {
	if !v.Exists() {
		return nil, nil
	}
	var decl struct {
		Schemas []string `json:"schemas"`
		MaxLag  *string  `json:"max_lag"`
	}
	iter, err := v.Fields(cue.Optional(true))
	if err != nil {
		return nil, err
	}
	for iter.Next() {
		if label := iter.Selector().Unquoted(); label != "schemas" && label != "max_lag" {
			return nil, fmt.Errorf("unknown field %q (allowed: schemas, max_lag)", label)
		}
	}
	if err := v.Decode(&decl); err != nil {
		return nil, err
	}
	if len(decl.Schemas) == 0 {
		return nil, fmt.Errorf("schemas must name at least one schema")
	}
	f := &Freshness{MaxLag: DefaultMaxLag}
	for _, s := range decl.Schemas {
		if strings.TrimSpace(s) == "" {
			return nil, fmt.Errorf("schemas must not hold a blank name")
		}
		f.Schemas = append(f.Schemas, schemaname.Normalize(s))
	}
	if decl.MaxLag != nil {
		if f.MaxLag, err = time.ParseDuration(*decl.MaxLag); err != nil {
			return nil, fmt.Errorf("max_lag: %w", err)
		}
		if f.MaxLag < 0 {
			return nil, fmt.Errorf("max_lag must not be negative")
		}
	}
	return f, nil
}
