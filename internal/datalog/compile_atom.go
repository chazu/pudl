package datalog

import (
	"fmt"

	"github.com/chazu/pudl/internal/database"
)

// atomSQL is one compiled body atom: its table with an alias, the conditions
// that select its rows, and their parameters in the order the conditions use
// them.
type atomSQL struct {
	from   string
	where  []string
	params []interface{}
}

// compileAtom compiles the body atom at position i. A positive atom binds
// each variable it sees first in varExprs and equates every later occurrence
// with that binding. A negated atom binds nothing: each of its variables must
// already be bound by a positive atom, and its conditions are for the caller
// to wrap in NOT EXISTS.
func compileAtom(rule Rule, i int, atom Atom, scope TemporalScope, opts CompileOptions, tableName string, varExprs map[string]string) (atomSQL, error) {
	var out atomSQL
	alias := fmt.Sprintf("t%d", i)

	override, hasOverride := opts.TableOverrides[atom.Rel]
	if atomOverride, ok := opts.AtomTableOverrides[i]; ok {
		override, hasOverride = atomOverride, true
	}
	if hasOverride {
		out.from = fmt.Sprintf("%s %s", override, alias)
	} else {
		out.from = fmt.Sprintf("%s %s", tableName, alias)
		out.where = append(out.where, fmt.Sprintf("%s.relation = ?", alias))
		out.params = append(out.params, atom.Rel)
	}

	for _, key := range sortedArgKeys(atom.Args) {
		term := atom.Args[key]
		if term.IsAggregate() {
			return atomSQL{}, fmt.Errorf("rule %s: aggregate %s() not allowed in rule body", rule.Name, term.Agg)
		}
		var expr string
		if hasOverride {
			expr = fmt.Sprintf("%s.%s", alias, quoteIdent(key))
		} else {
			expr = fmt.Sprintf("pudl_query_value(%s.args -> %s)", alias, jsonKeyPath(key))
		}

		switch {
		case term.IsVariable():
			prev, seen := varExprs[term.Variable]
			switch {
			case seen:
				out.where = append(out.where, fmt.Sprintf("%s = %s", prev, expr))
			case atom.Negated:
				return atomSQL{}, fmt.Errorf("rule %s: variable %s in not %s is not bound by a positive body atom", rule.Name, term.Variable, atom.Rel)
			default:
				varExprs[term.Variable] = expr
			}
		case term.IsComparison() && term.Ago != nil:
			// A date against the evaluation time (time-travel's as-of,
			// else now). Only text compares: julianday reads a number as
			// a Julian day, and makes a string that is not a date NULL,
			// which matches nothing.
			out.where = append(out.where, fmt.Sprintf("(typeof(%s) = 'text' AND julianday(%s) %s julianday(?, 'unixepoch'))", expr, expr, term.Cmp))
			out.params = append(out.params, evaluationTime(scope)-*term.Ago)
		case term.IsComparison():
			// Numeric comparison constraint, e.g. decayed_worth > 0.25. The
			// operator is validated by cmpTermPattern, so it is safe to inline.
			value, err := database.QueryParameter(term.Value)
			if err != nil {
				return atomSQL{}, fmt.Errorf("rule %s argument %s: %w", rule.Name, key, err)
			}
			out.where = append(out.where, fmt.Sprintf("%s %s ?", expr, term.Cmp))
			out.params = append(out.params, value)
		default:
			value, err := database.QueryParameter(term.Value)
			if err != nil {
				return atomSQL{}, fmt.Errorf("rule %s argument %s: %w", rule.Name, key, err)
			}
			out.where = append(out.where, fmt.Sprintf("%s = ?", expr))
			out.params = append(out.params, value)
		}
	}

	if hasOverride {
		return out, nil
	}
	if scope.ValidAt != nil {
		out.where = append(out.where,
			fmt.Sprintf("%s.valid_start <= ?", alias),
			fmt.Sprintf("(%s.valid_end IS NULL OR %s.valid_end > ?)", alias, alias),
		)
		out.params = append(out.params, *scope.ValidAt, *scope.ValidAt)
	}
	if scope.TxAt != nil {
		out.where = append(out.where,
			fmt.Sprintf("%s.tx_start <= ?", alias),
			fmt.Sprintf("(%s.tx_end IS NULL OR %s.tx_end > ?)", alias, alias),
		)
		out.params = append(out.params, *scope.TxAt, *scope.TxAt)
	} else if scope.ValidAt != nil {
		out.where = append(out.where, fmt.Sprintf("%s.tx_end IS NULL", alias))
	}
	return out, nil
}
