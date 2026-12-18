// Package graphspec parses and evaluates a schema's `_pudl.graph` block: how a
// record of the type is labelled in the resource graph (name, account,
// region, zone) and which values other records use to refer to it (refs).
//
// Each value is a field path, or {path, match?, trim_prefix?, last_segment?,
// prepend?}. match is a regular expression with one capture group: the
// value is the group's text, and a value that does not match yields
// nothing. Trimming applies after match, and prepend is added after trimming
// (e.g. "serviceAccount:" to match how IAM bindings name a service account):
//
//	graph: {
//		name:    "name"
//		account: "project"
//		region:  {path: "region", last_segment: true}
//		refs: [{path: "selfLink", trim_prefix: "https://www.googleapis.com/compute/v1/"}]
//		display: {code: "VPC", label: "VPC network", class: "network"}
//		network: {group: true, via: ["in_project"]}
//		member_only: false
//	}
//
// member_only hides a type's records from the graph unless they are grouped
// with a record of another schema (see Spec). display and the view roles (admin, network, port_of, security, inventory,
// application) tell pudl ui how to draw and place the type; see roles.go.
//
// Pure: no database or importer dependencies.
package graphspec

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/chazu/pudl/internal/fieldpath"
)

// Value reads one string from a record.
type Value struct {
	Path fieldpath.Path
	// Match, when set, keeps only the text of its one capture group.
	Match       *regexp.Regexp
	TrimPrefix  string
	LastSegment bool
	Prepend     string
}

// Spec is a decoded `_pudl.graph` block. Absent fields are nil.
type Spec struct {
	Name    *Value
	Account *Value
	Region  *Value
	Zone    *Value
	// Refs are the values other records use to name this resource, in
	// addition to its identity values.
	Refs []Value
	// Display is how pudl ui labels the type (nil when undeclared).
	Display *Display
	// Roles are the type's parts in pudl ui's views.
	Roles Roles
	// MemberOnly: a record draws no node of its own. It appears only as a
	// representation of a group (same_resource) with another member, and
	// stays in pudl list, show and query.
	MemberOnly bool
}

type rawSpec struct {
	Name       json.RawMessage   `json:"name"`
	Account    json.RawMessage   `json:"account"`
	Region     json.RawMessage   `json:"region"`
	Zone       json.RawMessage   `json:"zone"`
	Refs       []json.RawMessage `json:"refs"`
	Display    json.RawMessage   `json:"display"`
	MemberOnly bool              `json:"member_only"`
	rawRoles
}

type rawValue struct {
	Path        string `json:"path"`
	Match       string `json:"match"`
	TrimPrefix  string `json:"trim_prefix"`
	LastSegment bool   `json:"last_segment"`
	Prepend     string `json:"prepend"`
}

// Parse decodes a `_pudl.graph` block strictly: unknown keys, wildcards and
// malformed paths are errors, so a typo cannot silently drop a label.
func Parse(raw json.RawMessage) (*Spec, error) {
	var r rawSpec
	if err := decodeStrict(raw, &r); err != nil {
		return nil, err
	}
	spec := &Spec{}
	for _, f := range []struct {
		name string
		raw  json.RawMessage
		dst  **Value
	}{{"name", r.Name, &spec.Name}, {"account", r.Account, &spec.Account}, {"region", r.Region, &spec.Region}, {"zone", r.Zone, &spec.Zone}} {
		if f.raw == nil {
			continue
		}
		v, err := parseValue(f.raw)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", f.name, err)
		}
		*f.dst = &v
	}
	for i, ref := range r.Refs {
		v, err := parseValue(ref)
		if err != nil {
			return nil, fmt.Errorf("refs[%d]: %w", i, err)
		}
		spec.Refs = append(spec.Refs, v)
	}
	if r.Display != nil {
		d, err := parseDisplay(r.Display)
		if err != nil {
			return nil, err
		}
		spec.Display = d
	}
	roles, err := parseRoles(r.rawRoles)
	if err != nil {
		return nil, err
	}
	spec.Roles = roles
	spec.MemberOnly = r.MemberOnly
	return spec, nil
}

func parseValue(raw json.RawMessage) (Value, error) {
	return ParseValue(raw, false)
}

// ParseValue decodes one value: a field path, or {path, match?,
// trim_prefix?, last_segment?, prepend?}. wildcards permits a [*] in the path, for callers
// that fan out over it themselves (see Value.Apply).
func ParseValue(raw json.RawMessage, wildcards bool) (Value, error) {
	var rv rawValue
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		rv.Path = s
	} else if err := decodeStrict(raw, &rv); err != nil {
		return Value{}, fmt.Errorf("want a field path or {path, match?, trim_prefix?, last_segment?, prepend?}: %w", err)
	}
	if rv.Path == "" {
		return Value{}, fmt.Errorf("path is required")
	}
	p, err := fieldpath.Parse(rv.Path)
	if err != nil {
		return Value{}, err
	}
	if p.HasWildcard() && !wildcards {
		return Value{}, fmt.Errorf("path %q: wildcards are not allowed", rv.Path)
	}
	v := Value{Path: p, TrimPrefix: rv.TrimPrefix, LastSegment: rv.LastSegment, Prepend: rv.Prepend}
	if rv.Match != "" {
		re, err := regexp.Compile(rv.Match)
		if err != nil {
			return Value{}, fmt.Errorf("match: %w", err)
		}
		if re.NumSubexp() != 1 {
			return Value{}, fmt.Errorf("match %q: want one capture group, got %d", rv.Match, re.NumSubexp())
		}
		v.Match = re
	}
	return v, nil
}

func decodeStrict(raw json.RawMessage, v any) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

// Eval reads the value from a decoded record. Only scalars yield a value.
func (v Value) Eval(record any) (string, bool) {
	raw, ok := v.Path.Lookup(record)
	if !ok {
		return "", false
	}
	return v.Apply(raw)
}

// Apply turns a value already read from a record (one element, for a path
// with a wildcard) into the string the spec yields. Only scalars yield one.
func (v Value) Apply(raw any) (string, bool) {
	s, ok := Scalar(raw)
	if !ok {
		return "", false
	}
	if v.Match != nil {
		m := v.Match.FindStringSubmatch(s)
		if m == nil {
			return "", false
		}
		s = m[1]
	}
	s = strings.TrimPrefix(s, v.TrimPrefix)
	if v.LastSegment {
		s = s[strings.LastIndex(s, "/")+1:]
	}
	if s == "" {
		return "", false
	}
	return v.Prepend + s, true
}

// Eval reads an optional value; a nil spec yields nothing.
func Eval(v *Value, record any) string {
	if v == nil {
		return ""
	}
	s, _ := v.Eval(record)
	return s
}

// RefValues returns the record's declared reference values.
func (s *Spec) RefValues(record any) []string {
	if s == nil {
		return nil
	}
	var out []string
	for _, ref := range s.Refs {
		if v, ok := ref.Eval(record); ok {
			out = append(out, v)
		}
	}
	return out
}

// Scalar renders a JSON scalar as a string.
func Scalar(v any) (string, bool) {
	switch x := v.(type) {
	case string:
		return x, true
	case bool:
		return strconv.FormatBool(x), true
	case json.Number:
		return x.String(), true
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64), true
	case int:
		return strconv.Itoa(x), true
	case int64:
		return strconv.FormatInt(x, 10), true
	}
	return "", false
}
