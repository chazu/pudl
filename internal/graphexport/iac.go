package graphexport

import (
	"context"
	"fmt"

	"github.com/chazu/pudl/internal/datalog"
)

// The IaC coverage relations a pack derives (see
// docs/design/2026-12-02-iac-import-plan.md, section 2). The graph only
// counts their rows; it knows no IaC tool.
const (
	IaCLinkableRelation  = "iac_linkable"
	IaCManagedRelation   = "iac_managed"
	IaCUnmanagedRelation = "iac_unmanaged"
)

// IaCCoverage counts the graph's resources by IaC state. Managed,
// Unmanaged and Unknown are the three states. Exempt counts resources
// that can link, that no stack manages and that an iac_exempt rule
// covers. The four counts add up to Coverage.Resources.
type IaCCoverage struct {
	// Managed: an IaC stack manages the resource.
	Managed int `json:"managed"`
	// Unmanaged: the resource can link to IaC state, and no stack manages
	// it. These are the rows of iac_unmanaged.
	Unmanaged int `json:"unmanaged"`
	// Unknown: the resource's type cannot link yet; pudl makes no claim.
	Unknown int `json:"unknown"`
	// Exempt: outside IaC on purpose.
	Exempt int `json:"exempt"`
}

// iacCoverage counts resources by IaC state, or returns nil when no loaded
// rule derives iac_unmanaged (no IaC pack is installed). A grouped resource
// takes the state of its records: managed if any is managed, else unmanaged
// if any is, else exempt if any can link, else unknown.
func iacCoverage(ctx context.Context, in Input, resources []Resource, scope datalog.TemporalScope, warn func(string)) *IaCCoverage {
	if !derives(in.Rules, IaCUnmanagedRelation) {
		return nil
	}
	sets := map[string]map[string]bool{}
	for _, rel := range []string{IaCLinkableRelation, IaCManagedRelation, IaCUnmanagedRelation} {
		tuples, err := datalog.EvaluateContext(ctx, in.DB, in.Rules, rel, nil, scope, datalog.EvalOptions{})
		if err != nil {
			warn(fmt.Sprintf("IaC coverage unavailable: %s: %v", rel, err))
			return nil
		}
		ids := map[string]bool{}
		for _, t := range tuples {
			if id, ok := stringArg(t, "resource_id"); ok {
				ids[id] = true
			}
		}
		sets[rel] = ids
	}
	c := &IaCCoverage{}
	for _, r := range resources {
		ids := []string{r.ID}
		for _, rep := range r.Representations {
			ids = append(ids, rep.ID)
		}
		switch {
		case anyIn(sets[IaCManagedRelation], ids):
			c.Managed++
		case anyIn(sets[IaCUnmanagedRelation], ids):
			c.Unmanaged++
		case anyIn(sets[IaCLinkableRelation], ids):
			c.Exempt++
		default:
			c.Unknown++
		}
	}
	return c
}

// derives reports whether a valid rule has relation as its head.
func derives(rules []datalog.Rule, relation string) bool {
	for _, r := range rules {
		if r.Head.Rel == relation && r.Valid() {
			return true
		}
	}
	return false
}

func anyIn(set map[string]bool, ids []string) bool {
	for _, id := range ids {
		if set[id] {
			return true
		}
	}
	return false
}
