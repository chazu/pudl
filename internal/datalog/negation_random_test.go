package datalog

import (
	"fmt"
	"math/rand/v2"
	"sort"
	"strings"
	"testing"
)

// TestNegationAgainstReference checks negation on random data against sets
// computed in Go. The frozen oracle (oracle_test.go) cannot serve: it runs
// one fixpoint over the whole rule set, which is wrong for negation, and it
// shares the SQL compiler under test.
//
// Per seed: stored relations e(a, b) and f(a, b) over a small domain, and
// rules that negate a stored relation, a derived relation, and a recursive
// relation from above, plus a recursive relation that negates a stored one.
func TestNegationAgainstReference(t *testing.T) {
	seeds := 60
	if testing.Short() {
		seeds = 10
	}
	db := setupTestDB(t)
	const domain = 5

	for seed := 0; seed < seeds; seed++ {
		rng := rand.New(rand.NewPCG(uint64(seed), 7))
		p := fmt.Sprintf("s%d_", seed)
		e, f := map[[2]int]bool{}, map[[2]int]bool{}
		for a := 0; a < domain; a++ {
			for b := 0; b < domain; b++ {
				if rng.IntN(4) == 0 {
					e[[2]int{a, b}] = true
					addTestFact(t, db, p+"e", fmt.Sprintf(`{"a":"v%d","b":"v%d"}`, a, b))
				}
				if rng.IntN(3) == 0 {
					f[[2]int{a, b}] = true
					addTestFact(t, db, p+"f", fmt.Sprintf(`{"a":"v%d","b":"v%d"}`, a, b))
				}
			}
		}
		rules := mustParse(t, strings.ReplaceAll(`
only_e: {
	head: {rel: "P_only_e", args: {a: "$A", b: "$B"}}
	body: [{rel: "P_e", args: {a: "$A", b: "$B"}}, {not: {rel: "P_f", args: {a: "$A", b: "$B"}}}]
}
no_only_e: {
	head: {rel: "P_no_only_e", args: {a: "$A", b: "$B"}}
	body: [{rel: "P_e", args: {a: "$A", b: "$B"}}, {not: {rel: "P_only_e", args: {a: "$A"}}}]
}
reach_base: {
	head: {rel: "P_reach", args: {a: "$A", b: "$B"}}
	body: [{rel: "P_e", args: {a: "$A", b: "$B"}}, {not: {rel: "P_f", args: {a: "$B", b: "$B"}}}]
}
reach_step: {
	head: {rel: "P_reach", args: {a: "$A", b: "$C"}}
	body: [
		{rel: "P_reach", args: {a: "$A", b: "$B"}},
		{rel: "P_e", args: {a: "$B", b: "$C"}},
		{not: {rel: "P_f", args: {a: "$C", b: "$C"}}},
	]
}
far: {
	head: {rel: "P_far", args: {a: "$A", b: "$B"}}
	body: [{rel: "P_f", args: {a: "$A", b: "$B"}}, {not: {rel: "P_reach", args: {a: "$A", b: "$B"}}}]
}
`, "P_", p))

		// Reference sets.
		onlyE, onlyEFirst := map[[2]int]bool{}, map[int]bool{}
		for k := range e {
			if !f[k] {
				onlyE[k] = true
				onlyEFirst[k[0]] = true
			}
		}
		noOnlyE := map[[2]int]bool{}
		for k := range e {
			if !onlyEFirst[k[0]] {
				noOnlyE[k] = true
			}
		}
		reach := map[[2]int]bool{}
		for k := range e {
			if !f[[2]int{k[1], k[1]}] {
				reach[k] = true
			}
		}
		for changed := true; changed; {
			changed = false
			for r := range reach {
				for k := range e {
					step := [2]int{r[0], k[1]}
					if k[0] == r[1] && !f[[2]int{k[1], k[1]}] && !reach[step] {
						reach[step] = true
						changed = true
					}
				}
			}
		}
		far := map[[2]int]bool{}
		for k := range f {
			if !reach[k] {
				far[k] = true
			}
		}

		for rel, want := range map[string]map[[2]int]bool{"only_e": onlyE, "no_only_e": noOnlyE, "reach": reach, "far": far} {
			got, err := Evaluate(db, rules, p+rel, nil, TemporalScope{})
			if err != nil {
				t.Fatalf("seed %d %s: %v", seed, rel, err)
			}
			if g, w := pairList(got), refList(want); g != w {
				t.Fatalf("seed %d %s:\nwant %s\ngot  %s", seed, rel, w, g)
			}
		}
	}
}

func pairList(tuples []Tuple) string {
	out := make([]string, 0, len(tuples))
	for _, t := range tuples {
		out = append(out, fmt.Sprintf("%v-%v", t.Args["a"], t.Args["b"]))
	}
	sort.Strings(out)
	return strings.Join(out, " ")
}

func refList(set map[[2]int]bool) string {
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, fmt.Sprintf("v%d-v%d", k[0], k[1]))
	}
	sort.Strings(out)
	return strings.Join(out, " ")
}
