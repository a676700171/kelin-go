package repository

import "strings"

type bbsPredicateKind uint8

const (
	bbsPredicateLeaf bbsPredicateKind = iota
	bbsPredicateAnd
	bbsPredicateOr
	bbsPredicateGroup
)

// Arguments belong to leaves, not the parser, because a deferred pub guard
// repeats ancestor predicates and therefore repeats their placeholders.
type bbsPredicateNode struct {
	kind       bbsPredicateKind
	sql        string
	args       []any
	pub        bool
	pubLiteral *bbsPubLiteral
	terms      []*bbsPredicateNode
}

func bbsPredicateSQLLeaf(sql string, args []any, pub bool) *bbsPredicateNode {
	return &bbsPredicateNode{kind: bbsPredicateLeaf, sql: sql, args: append([]any(nil), args...), pub: pub}
}

func bbsPredicateTerms(kind bbsPredicateKind, terms []*bbsPredicateNode) *bbsPredicateNode {
	if len(terms) == 1 {
		return terms[0]
	}
	return &bbsPredicateNode{kind: kind, terms: terms}
}

// The existing atom remains the sole ordinary SQL translator. A future pub
// leaf callback can return its raw comparison with pub=true instead.
func bbsPredicatePlainAtom(p *bbsListPredicateParser) (*bbsPredicateNode, error) {
	start := len(p.args)
	sql, err := p.atom()
	if err != nil {
		return nil, err
	}
	return bbsPredicateSQLLeaf(sql, p.args[start:], false), nil
}

type bbsPredicateASTParser struct {
	parser *bbsListPredicateParser
	leaf   func() (*bbsPredicateNode, error)
}

// Parsing is deliberately separate from rendering: parentheses and OR must
// retain their trees until every deferred leaf's complete AND scope is known.
func bbsParsePredicate(p *bbsListPredicateParser, leaf func() (*bbsPredicateNode, error)) (*bbsPredicateNode, error) {
	if p == nil {
		return nil, bbsListPending("predicate AST parser")
	}
	if leaf == nil {
		leaf = func() (*bbsPredicateNode, error) { return bbsPredicateReadAtom(p) }
	}
	a := bbsPredicateASTParser{parser: p, leaf: leaf}
	return a.or()
}

func (a *bbsPredicateASTParser) atom() (*bbsPredicateNode, error) {
	if a.parser.take("(") {
		value, err := a.or()
		if err != nil || !a.parser.take(")") {
			return nil, bbsListPending("predicate parentheses")
		}
		return &bbsPredicateNode{kind: bbsPredicateGroup, terms: []*bbsPredicateNode{value}}, nil
	}
	return a.leaf()
}

func (a *bbsPredicateASTParser) and() (*bbsPredicateNode, error) {
	var terms []*bbsPredicateNode
	for {
		value, err := a.atom()
		if err != nil {
			return nil, err
		}
		terms = append(terms, value)
		if !a.parser.take("and") {
			return bbsPredicateTerms(bbsPredicateAnd, terms), nil
		}
	}
}

func (a *bbsPredicateASTParser) or() (*bbsPredicateNode, error) {
	var terms []*bbsPredicateNode
	for {
		value, err := a.and()
		if err != nil {
			return nil, err
		}
		terms = append(terms, value)
		if !a.parser.take("or") {
			return bbsPredicateTerms(bbsPredicateOr, terms), nil
		}
	}
}

func (n *bbsPredicateNode) hasPub() bool {
	if n == nil {
		return false
	}
	if n.pub {
		return true
	}
	for _, term := range n.terms {
		if term.hasPub() {
			return true
		}
	}
	return false
}

// nil represents TRUE in this necessary-condition projection. Replacing pub
// leaves with TRUE protects outer pub leaves from bases nested inside another
// AND, without borrowing a sibling from the current OR branch.
// NULL and FALSE are equivalent only for WHERE admission here; this is not a
// general three-valued expression rewrite, and NOT remains unsupported.
func (n *bbsPredicateNode) withoutPub() *bbsPredicateNode {
	if n == nil || !n.hasPub() {
		return n
	}
	switch n.kind {
	case bbsPredicateLeaf:
		return nil
	case bbsPredicateGroup:
		if len(n.terms) != 1 {
			return nil
		}
		base := n.terms[0].withoutPub()
		if base == nil {
			return nil
		}
		return &bbsPredicateNode{kind: bbsPredicateGroup, terms: []*bbsPredicateNode{base}}
	case bbsPredicateAnd, bbsPredicateOr:
		var terms []*bbsPredicateNode
		for _, term := range n.terms {
			base := term.withoutPub()
			if base == nil {
				if n.kind == bbsPredicateOr {
					return nil
				}
				continue
			}
			terms = append(terms, base)
		}
		if len(terms) == 0 {
			return nil
		}
		return bbsPredicateTerms(n.kind, terms)
	default:
		return nil
	}
}

func bbsRenderPredicate(n *bbsPredicateNode) (string, []any, error) {
	return n.render(nil)
}

func (n *bbsPredicateNode) render(scope []*bbsPredicateNode) (string, []any, error) {
	if n == nil {
		return "", nil, bbsListPending("nil predicate AST")
	}
	switch n.kind {
	case bbsPredicateLeaf:
		if n.pubLiteral != nil {
			return "", nil, bbsListPending("SQL80 pub sequence comparator")
		}
		if n.sql == "" || len(n.terms) != 0 {
			return "", nil, bbsListPending("predicate AST leaf")
		}
		if !n.pub || len(scope) == 0 {
			return n.sql, append([]any(nil), n.args...), nil
		}
		var parts []string
		var args []any
		for _, base := range scope {
			if base.hasPub() {
				return "", nil, bbsListPending("deferred predicate AST scope")
			}
			value, values, err := base.render(nil)
			if err != nil {
				return "", nil, err
			}
			parts = append(parts, "("+value+")")
			args = append(args, values...)
		}
		args = append(args, n.args...)
		return "CASE WHEN " + strings.Join(parts, " AND ") + " THEN (" + n.sql + ") ELSE 0 END", args, nil
	case bbsPredicateGroup:
		if n.pub || len(n.terms) != 1 {
			return "", nil, bbsListPending("predicate AST parentheses")
		}
		value, args, err := n.terms[0].render(scope)
		return "(" + value + ")", args, err
	case bbsPredicateAnd, bbsPredicateOr:
		if n.pub || len(n.terms) < 2 {
			return "", nil, bbsListPending("predicate AST conjunction")
		}
		var parts []string
		var args []any
		for i, term := range n.terms {
			childScope := scope
			if n.kind == bbsPredicateAnd {
				childScope = append([]*bbsPredicateNode(nil), scope...)
				for j, sibling := range n.terms {
					if i != j {
						if base := sibling.withoutPub(); base != nil {
							childScope = append(childScope, base)
						}
					}
				}
			}
			value, values, err := term.render(childScope)
			if err != nil {
				return "", nil, err
			}
			parts = append(parts, value)
			args = append(args, values...)
		}
		join := " AND "
		if n.kind == bbsPredicateOr {
			join = " OR "
		}
		return strings.Join(parts, join), args, nil
	default:
		return "", nil, bbsListPending("predicate AST node kind")
	}
}
