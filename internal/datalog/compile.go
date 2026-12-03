package datalog

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/chazu/pudl/internal/database"
)

type TemporalScope struct {
	ValidAt *int64
	TxAt    *int64
}

type CompiledQuery struct {
	SQL    string
	Params []interface{}
	Head   Atom
	Vars   map[string]string // variable name → SQL expression (e.g. "json_extract(t0.args, '$.from')")
}

type CompileOptions struct {
	TableOverrides map[string]string
	// AtomTableOverrides takes precedence for a body position. Recursive
	// evaluation needs this to read one occurrence from delta and another
	// occurrence of the same relation from the accumulated result.
	AtomTableOverrides map[int]string
}

func Compile(rule Rule, scope TemporalScope) (*CompiledQuery, error) {
	return CompileWithOptions(rule, scope, CompileOptions{})
}

func CompileWithOptions(rule Rule, scope TemporalScope, opts CompileOptions) (*CompiledQuery, error) {
	// A rule with no body is a fact: its constant head is projected with no
	// FROM clause (checkRule rejects a fact with a variable head argument).
	tableName := "current_facts"
	if scope.ValidAt != nil || scope.TxAt != nil {
		tableName = "facts"
	}

	varExprs := make(map[string]string)

	var fromParts []string
	var whereParts []string
	var params []interface{}

	// Positive atoms first, whatever their place in the body: they are the
	// FROM clause and bind every variable. A negated atom only tests, so it
	// compiles afterwards against those bindings, as one NOT EXISTS.
	for i, atom := range rule.Body {
		if atom.Negated {
			continue
		}
		a, err := compileAtom(rule, i, atom, scope, opts, tableName, varExprs)
		if err != nil {
			return nil, err
		}
		fromParts = append(fromParts, a.from)
		whereParts = append(whereParts, a.where...)
		params = append(params, a.params...)
	}
	for i, atom := range rule.Body {
		if !atom.Negated {
			continue
		}
		a, err := compileAtom(rule, i, atom, scope, opts, tableName, varExprs)
		if err != nil {
			return nil, err
		}
		sub := "SELECT 1 FROM " + a.from
		if len(a.where) > 0 {
			sub += " WHERE " + strings.Join(a.where, " AND ")
		}
		whereParts = append(whereParts, "NOT EXISTS ("+sub+")")
		params = append(params, a.params...)
	}

	// Head columns are projected in sorted key order, which is the canonical
	// column order every rule of a relation shares (see headKeyProblems). A
	// constant head argument is projected as a bound parameter; its parameters
	// precede the body's because SELECT precedes FROM/WHERE in the SQL text.
	var selectParts []string
	var selectParams []interface{}
	var groupParts []string
	hasAgg := false
	headKeys := sortedArgKeys(rule.Head.Args)
	for _, key := range headKeys {
		term := rule.Head.Args[key]
		if !term.IsVariable() {
			value, err := database.QueryParameter(term.Value)
			if err != nil {
				return nil, fmt.Errorf("rule %s head argument %s: %w", rule.Name, key, err)
			}
			selectParts = append(selectParts, fmt.Sprintf("? AS %s", quoteIdent(key)))
			selectParams = append(selectParams, value)
			continue
		}
		expr, ok := varExprs[term.Variable]
		if !ok {
			return nil, fmt.Errorf("head variable %s not bound in body", term.Variable)
		}
		if term.IsAggregate() {
			hasAgg = true
			selectParts = append(selectParts, fmt.Sprintf("%s(%s) AS %s", strings.ToUpper(term.Agg), expr, quoteIdent(key)))
		} else {
			selectParts = append(selectParts, fmt.Sprintf("%s AS %s", expr, quoteIdent(key)))
			groupParts = append(groupParts, expr)
		}
	}

	if len(selectParts) == 0 {
		return nil, fmt.Errorf("rule %s head has no arguments", rule.Name)
	}
	params = append(selectParams, params...)

	// A body of a single override (derived/EDB) atom whose args are all
	// first-occurrence variables yields no WHERE conditions — e.g. a reverse
	// projection like impacted_by(changed,impacted) :- depends_transitive(from,to).
	// Emitting a bare "WHERE" is a SQL syntax error, so the clause is omitted when
	// there is nothing to filter (the FROM table itself bounds the rows).
	whereClause := ""
	if len(whereParts) > 0 {
		whereClause = "\nWHERE " + strings.Join(whereParts, "\n  AND ")
	}

	fromClause := ""
	if len(fromParts) > 0 {
		fromClause = "\nFROM " + strings.Join(fromParts, ", ")
	}

	var sql string
	if hasAgg {
		// Aggregated rule: non-aggregate head vars become GROUP BY keys; the
		// aggregate functions reduce within each group. No DISTINCT (the GROUP BY
		// already collapses rows). A head with only aggregates and no group keys
		// reduces over the whole relation (single row, no GROUP BY clause).
		sql = fmt.Sprintf("SELECT\n    %s%s%s",
			strings.Join(selectParts, ",\n    "),
			fromClause,
			whereClause,
		)
		if len(groupParts) > 0 {
			sql += "\nGROUP BY " + strings.Join(groupParts, ", ")
		}
	} else {
		sql = fmt.Sprintf("SELECT DISTINCT\n    %s%s%s",
			strings.Join(selectParts, ",\n    "),
			fromClause,
			whereClause,
		)
	}

	return &CompiledQuery{
		SQL:    sql,
		Params: params,
		Head:   rule.Head,
		Vars:   varExprs,
	}, nil
}

// quoteIdent renders s as a double-quoted SQL identifier, doubling embedded
// quotes. Head keys and relation-derived table names come from rule files, so
// they are never interpolated unquoted.
func quoteIdent(s string) string {
	return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
}

// jsonKeyPath renders the SQL string literal for a JSON path selecting the
// top-level key. The label is double-quoted so a key containing "." or "[" is
// one key, not a nested path. The loader rejects keys containing '"'.
func jsonKeyPath(key string) string {
	return "'" + strings.ReplaceAll(`$."`+key+`"`, "'", "''") + "'"
}

func sortedArgKeys(args map[string]Term) []string {
	keys := make([]string, 0, len(args))
	for k := range args {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// evaluationTime is the instant "now" means in a rule: the valid-time of a
// time-travel query, else the current time (Unix seconds).
func evaluationTime(scope TemporalScope) int64 {
	if scope.ValidAt != nil {
		return *scope.ValidAt
	}
	return time.Now().Unix()
}
