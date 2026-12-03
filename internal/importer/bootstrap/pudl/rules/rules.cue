package rules

// Rule defines a Datalog inference rule with a head (derived fact)
// and body (conditions that must be satisfied). Variables use $-prefix
// convention ($X, $Y). The Go evaluator identifies variables by prefix;
// CUE validates the structure.
//
// A rule with no body (body absent or empty) is a fact: every head argument
// must then be a constant. pudl's graph vocabulary (graph_vocabulary.cue) is
// written this way.
//
// A body element is an atom, or a negated atom {not: {rel, args}}, which
// holds when no row matches. Every variable of a negated atom must also be
// in a positive atom of the same body, and a relation must not depend on
// its own negation.
#Rule: {
	name?: string
	head:  #Atom
	body?: [...#Atom | #Not]
}

// Not is a negated body atom.
#Not: {
	not: #Atom
}

// Atom is a single relation pattern with named arguments.
// Arguments are either ground values (strings, numbers, booleans)
// or variables ($-prefixed strings like "$X").
#Atom: {
	rel:  string
	args: {[string]: #Term}
}

// Term is a ground value or a $-prefixed variable reference.
#Term: string | number | bool
