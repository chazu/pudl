package datalog

import (
	"sort"
	"strings"
	"testing"

	"github.com/chazu/pudl/internal/database"
)

// idsOf returns one argument of every tuple, sorted.
func idsOf(tuples []Tuple, key string) []string {
	out := make([]string, 0, len(tuples))
	for _, t := range tuples {
		out = append(out, t.Args[key].(string))
	}
	sort.Strings(out)
	return out
}

func wantIDs(t *testing.T, db *database.CatalogDB, rules []Rule, rel string, scope TemporalScope, want ...string) {
	t.Helper()
	got, err := Evaluate(db, rules, rel, nil, scope)
	if err != nil {
		t.Fatalf("%s: %v", rel, err)
	}
	if ids := idsOf(got, "id"); !equalStrings(ids, want) {
		t.Fatalf("%s: want %v, got %v", rel, want, ids)
	}
}

func TestNegationOverStoredFacts(t *testing.T) {
	db := setupTestDB(t)
	for _, id := range []string{"a", "b", "c"} {
		addTestFact(t, db, "resource", `{"id":"`+id+`"}`)
	}
	addTestFact(t, db, "managed", `{"id":"a","stack":"s1"}`)
	addTestFact(t, db, "managed", `{"id":"c","stack":"s2"}`)

	rules := mustParse(t, `
unmanaged: {
	head: {rel: "unmanaged", args: {id: "$R"}}
	body: [
		{rel: "resource", args: {id: "$R"}},
		{not: {rel: "managed", args: {id: "$R"}}},
	]
}
// The negated atom is written first: the positive atom still binds $R.
unmanaged_reordered: {
	head: {rel: "unmanaged_reordered", args: {id: "$R"}}
	body: [
		{not: {rel: "managed", args: {id: "$R"}}},
		{rel: "resource", args: {id: "$R"}},
	]
}
// A constant in the negated atom narrows what must be absent.
not_in_s1: {
	head: {rel: "not_in_s1", args: {id: "$R"}}
	body: [
		{rel: "resource", args: {id: "$R"}},
		{not: {rel: "managed", args: {id: "$R", stack: "s1"}}},
	]
}
`)
	if !rules[0].Body[1].Negated || rules[0].Body[0].Negated {
		t.Fatalf("loader: want only the second atom negated, got %+v", rules[0].Body)
	}
	wantIDs(t, db, rules, "unmanaged", TemporalScope{}, "b")
	wantIDs(t, db, rules, "unmanaged_reordered", TemporalScope{}, "b")
	wantIDs(t, db, rules, "not_in_s1", TemporalScope{}, "b", "c")

	got, err := Evaluate(db, rules, "unmanaged", map[string]interface{}{"id": "a"}, TemporalScope{})
	if err != nil || len(got) != 0 {
		t.Fatalf("constraint on a managed id: want no rows, got %v, %v", got, err)
	}
}

func TestNegationWithComparisonAndAggregate(t *testing.T) {
	db := setupTestDB(t)
	addTestFact(t, db, "host", `{"id":"a","team":"x"}`)
	addTestFact(t, db, "host", `{"id":"b","team":"x"}`)
	addTestFact(t, db, "host", `{"id":"c","team":"y"}`)
	addTestFact(t, db, "patch", `{"id":"a","level":5}`)
	addTestFact(t, db, "patch", `{"id":"b","level":1}`)

	rules := mustParse(t, `
unpatched: {
	head: {rel: "unpatched", args: {id: "$H", team: "$T"}}
	body: [
		{rel: "host", args: {id: "$H", team: "$T"}},
		{not: {rel: "patch", args: {id: "$H", level: ">=3"}}},
	]
}
unpatched_per_team: {
	head: {rel: "unpatched_per_team", args: {team: "$T", n: "count($H)"}}
	body: [{rel: "unpatched", args: {id: "$H", team: "$T"}}]
}
`)
	wantIDs(t, db, rules, "unpatched", TemporalScope{}, "b", "c")
	got, err := Evaluate(db, rules, "unpatched_per_team", nil, TemporalScope{})
	if err != nil {
		t.Fatal(err)
	}
	counts := map[string]interface{}{}
	for _, tu := range got {
		counts[tu.Args["team"].(string)] = tu.Args["n"]
	}
	if len(counts) != 2 || counts["x"] != int64(1) || counts["y"] != int64(1) {
		t.Fatalf("want x=1, y=1, got %v", counts)
	}
}

// A negated derived relation is a finished CTE (acyclic plan) or a finished
// temp table (plan with a cycle) before its reader runs.
func TestNegationOverDerivedRelations(t *testing.T) {
	db := setupTestDB(t)
	for _, id := range []string{"a", "b", "c", "d"} {
		addTestFact(t, db, "node", `{"id":"`+id+`"}`)
	}
	addTestFact(t, db, "edge", `{"from":"a","to":"b"}`)
	addTestFact(t, db, "edge", `{"from":"b","to":"c"}`)
	addTestFact(t, db, "blocked", `{"id":"c"}`)

	rules := mustParse(t, `
has_out: {
	head: {rel: "has_out", args: {id: "$A"}}
	body: [{rel: "edge", args: {from: "$A", to: "$B"}}]
}
leaf: {
	head: {rel: "leaf", args: {id: "$N"}}
	body: [{rel: "node", args: {id: "$N"}}, {not: {rel: "has_out", args: {id: "$N"}}}]
}
// Two levels of negation: a node that is not a leaf.
inner: {
	head: {rel: "inner", args: {id: "$N"}}
	body: [{rel: "node", args: {id: "$N"}}, {not: {rel: "leaf", args: {id: "$N"}}}]
}
// A recursive relation whose rules negate a lower, stored relation.
reach_base: {
	head: {rel: "reach", args: {from: "$A", to: "$B"}}
	body: [{rel: "edge", args: {from: "$A", to: "$B"}}, {not: {rel: "blocked", args: {id: "$B"}}}]
}
reach_step: {
	head: {rel: "reach", args: {from: "$A", to: "$C"}}
	body: [
		{rel: "reach", args: {from: "$A", to: "$B"}},
		{rel: "edge", args: {from: "$B", to: "$C"}},
		{not: {rel: "blocked", args: {id: "$C"}}},
	]
}
// Negation above the cycle.
unreached_from_a: {
	head: {rel: "unreached_from_a", args: {id: "$N"}}
	body: [{rel: "node", args: {id: "$N"}}, {not: {rel: "reach", args: {from: "a", to: "$N"}}}]
}
`)
	wantIDs(t, db, rules, "leaf", TemporalScope{}, "c", "d")
	wantIDs(t, db, rules, "inner", TemporalScope{}, "a", "b")
	wantIDs(t, db, rules, "unreached_from_a", TemporalScope{}, "a", "c", "d")

	got, err := Evaluate(db, rules, "reach", nil, TemporalScope{})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Args["from"] != "a" || got[0].Args["to"] != "b" {
		t.Fatalf("want reach(a, b) only, got %+v", got)
	}
}

func TestNegationOverCatalogEntry(t *testing.T) {
	db := setupTestDB(t)
	addTestEntry(t, db, "e1", "prod")
	addTestFact(t, db, "note", `{"id":"n1","entry":"e1"}`)
	addTestFact(t, db, "note", `{"id":"n2","entry":"gone"}`)

	rules := mustParse(t, `
orphan_note: {
	head: {rel: "orphan_note", args: {id: "$N"}}
	body: [
		{rel: "note", args: {id: "$N", entry: "$E"}},
		{not: {rel: "catalog_entry", args: {id: "$E"}}},
	]
}
`)
	wantIDs(t, db, rules, "orphan_note", TemporalScope{}, "n2")
}

// A body of negated atoms only is legal when nothing in it is a variable: a
// fact that holds while a stored row is absent.
func TestNegationWithoutPositiveAtom(t *testing.T) {
	db := setupTestDB(t)
	rules := mustParse(t, `
no_freeze: {
	head: {rel: "no_freeze", args: {id: "ok"}}
	body: [{not: {rel: "freeze", args: {active: true}}}]
}
`)
	wantIDs(t, db, rules, "no_freeze", TemporalScope{}, "ok")
	addTestFact(t, db, "freeze", `{"active":true}`)
	wantIDs(t, db, rules, "no_freeze", TemporalScope{})
}

// A negated atom reads the same point in time as a positive one.
func TestNegationUnderTemporalScope(t *testing.T) {
	db := setupTestDB(t)
	addTestFact(t, db, "resource", `{"id":"a"}`)
	if _, err := db.AddFact(database.Fact{Relation: "managed", Args: `{"id":"a"}`, ValidStart: 100, TxStart: 1}); err != nil {
		t.Fatal(err)
	}
	rules := mustParse(t, `
unmanaged: {
	head: {rel: "unmanaged", args: {id: "$R"}}
	body: [{rel: "resource", args: {id: "$R"}}, {not: {rel: "managed", args: {id: "$R"}}}]
}
`)
	before, after := int64(50), int64(150)
	wantIDs(t, db, rules, "unmanaged", TemporalScope{ValidAt: &before}, "a")
	wantIDs(t, db, rules, "unmanaged", TemporalScope{ValidAt: &after})
	wantIDs(t, db, rules, "unmanaged", TemporalScope{ValidAt: &before, TxAt: &after}, "a")
}

func TestNegationLoadErrors(t *testing.T) {
	cases := []struct{ name, src, want string }{
		{"variable only in the negated atom", `
r: {
	head: {rel: "r", args: {id: "$A"}}
	body: [{rel: "p", args: {id: "$A"}}, {not: {rel: "q", args: {id: "$A", other: "$B"}}}]
}`, "variable $B is not bound by a positive body atom"},
		{"head variable bound only by negation", `
r: {
	head: {rel: "r", args: {id: "$A"}}
	body: [{rel: "p", args: {flag: true}}, {not: {rel: "q", args: {id: "$A"}}}]
}`, "variable $A is not bound by a positive body atom"},
		{"nested not", `
r: {
	head: {rel: "r", args: {id: "$A"}}
	body: [{rel: "p", args: {id: "$A"}}, {not: {not: {rel: "q", args: {id: "$A"}}}}]
}`, "not cannot be nested"},
		{"field beside not", `
r: {
	head: {rel: "r", args: {id: "$A"}}
	body: [{rel: "p", args: {id: "$A"}}, {not: {rel: "q", args: {id: "$A"}}, rel: "p"}]
}`, `found "rel" beside not`},
		{"not is not an atom", `
r: {
	head: {rel: "r", args: {id: "$A"}}
	body: [{rel: "p", args: {id: "$A"}}, {not: true}]
}`, "not must hold an atom"},
		{"negated head", `
r: {
	head: {not: {rel: "r", args: {id: "$A"}}}
	body: [{rel: "p", args: {id: "$A"}}]
}`, "not is only allowed in a rule body"},
		{"aggregate in a negated atom", `
r: {
	head: {rel: "r", args: {id: "$A"}}
	body: [{rel: "p", args: {id: "$A"}}, {not: {rel: "q", args: {id: "count($A)"}}}]
}`, "only allowed in a rule head"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rules, err := ParseRulesFromSource(c.src)
			if err != nil {
				t.Fatal(err)
			}
			if len(rules) != 1 || rules[0].LoadErr == nil || !strings.Contains(rules[0].LoadErr.Error(), c.want) {
				t.Fatalf("want a load error with %q, got %+v", c.want, rules)
			}
		})
	}
}

func TestNegationInsideCycleIsRejected(t *testing.T) {
	db := setupTestDB(t)
	addTestFact(t, db, "node", `{"id":"a"}`)
	cases := map[string]string{
		"a relation negates itself": `
win: {
	head: {rel: "win", args: {id: "$A"}}
	body: [{rel: "node", args: {id: "$A"}}, {not: {rel: "win", args: {id: "$A"}}}]
}`,
		"negation through a second relation": `
win: {
	head: {rel: "win", args: {id: "$A"}}
	body: [{rel: "node", args: {id: "$A"}}, {not: {rel: "lose", args: {id: "$A"}}}]
}
lose: {
	head: {rel: "lose", args: {id: "$A"}}
	body: [{rel: "win", args: {id: "$A"}}]
}`,
	}
	for name, src := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := Evaluate(db, mustParse(t, src), "win", nil, TemporalScope{})
			if err == nil || !strings.Contains(err.Error(), "depends on its own negation") {
				t.Fatalf("want a negation-in-cycle error, got %v", err)
			}
		})
	}

	// The same rules do not block a query that never reads them.
	rules := mustParse(t, cases["a relation negates itself"]+`
plain: {
	head: {rel: "plain", args: {id: "$A"}}
	body: [{rel: "node", args: {id: "$A"}}]
}`)
	wantIDs(t, db, rules, "plain", TemporalScope{}, "a")
}

// The compiler is the last guard when a rule is built in Go and never passes
// checkRule.
func TestCompileRejectsUnboundNegatedVariable(t *testing.T) {
	rule := Rule{
		Name: "r",
		Head: Atom{Rel: "r", Args: map[string]Term{"id": Var("A")}},
		Body: []Atom{
			{Rel: "p", Args: map[string]Term{"id": Var("A")}},
			{Rel: "q", Args: map[string]Term{"id": Var("B")}, Negated: true},
		},
	}
	if _, err := Compile(rule, TemporalScope{}); err == nil || !strings.Contains(err.Error(), "not bound by a positive body atom") {
		t.Fatalf("want an unbound-variable error, got %v", err)
	}
}
