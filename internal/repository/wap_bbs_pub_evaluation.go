package repository

import (
	"fmt"
	"strings"

	"kelin-go/internal/legacy"
	"kelin-go/tools/sql80resources"
)

const bbsPubScalarBundleSHA256 = sql80resources.OriginalBundleSHA256

type bbsPubResourceSource struct {
	bundle *sql80resources.Bundle
	load   func() (*sql80resources.Bundle, error)
}

type bbsPubEvaluationNode struct {
	kind    bbsPredicateKind
	index   int
	literal *bbsPubLiteral
	terms   []*bbsPubEvaluationNode
}

// This candidate evaluates the complete tree, not the WHERE-only withoutPub
// projection. Query executors must filter before COUNT, TOP or pagination.
type bbsPubEvaluationPlan struct {
	root        *bbsPubEvaluationNode
	bundle      *sql80resources.Bundle
	hasPub      bool
	projections []string
	args        []any
}

func prepareBBSPubEvaluation(root *bbsPredicateNode, bundle *sql80resources.Bundle) (*bbsPubEvaluationPlan, error) {
	return prepareBBSPubEvaluationResource(root, bbsPubResourceSource{bundle: bundle})
}

func prepareBBSPubEvaluationResource(root *bbsPredicateNode, source bbsPubResourceSource) (*bbsPubEvaluationPlan, error) {
	if root == nil {
		return nil, bbsListPending("nil pub evaluation tree")
	}
	plan := &bbsPubEvaluationPlan{bundle: source.bundle}
	hasPub := false
	var clone func(*bbsPredicateNode, int) (*bbsPubEvaluationNode, error)
	clone = func(node *bbsPredicateNode, depth int) (*bbsPubEvaluationNode, error) {
		if node == nil || depth > 64 {
			return nil, bbsListPending("pub evaluation tree extent")
		}
		result := &bbsPubEvaluationNode{kind: node.kind, index: -1}
		if node.kind == bbsPredicateLeaf {
			if len(node.terms) != 0 {
				return nil, bbsListPending("pub evaluation leaf shape")
			}
			if node.pubLiteral != nil {
				if !node.pub || node.sql != "" || len(node.args) != 0 {
					return nil, bbsListPending("pub literal evaluation shape")
				}
				result.literal = &bbsPubLiteral{raw: node.pubLiteral.rawValue(), nonN: node.pubLiteral.sqlValue(), bytes: node.pubLiteral.wireValue()}
				hasPub = true
			} else {
				if node.pub || node.sql == "" || strings.Count(node.sql, "?") != len(node.args) {
					return nil, bbsListPending("ordinary pub evaluation leaf")
				}
				result.index = len(plan.projections)
				plan.projections = append(plan.projections, fmt.Sprintf("(%s) AS `_bbs_predicate_%d`", node.sql, result.index))
				plan.args = append(plan.args, node.args...)
			}
			return result, nil
		}
		if node.pub || node.pubLiteral != nil || node.sql != "" || len(node.args) != 0 ||
			(node.kind == bbsPredicateGroup && len(node.terms) != 1) ||
			((node.kind == bbsPredicateAnd || node.kind == bbsPredicateOr) && len(node.terms) < 2) ||
			(node.kind != bbsPredicateGroup && node.kind != bbsPredicateAnd && node.kind != bbsPredicateOr) {
			return nil, bbsListPending("pub evaluation conjunction shape")
		}
		for _, child := range node.terms {
			term, err := clone(child, depth+1)
			if err != nil {
				return nil, err
			}
			result.terms = append(result.terms, term)
		}
		return result, nil
	}
	var err error
	plan.root, err = clone(root, 0)
	if err != nil {
		return nil, err
	}
	if hasPub {
		if source.load != nil {
			plan.bundle, err = source.load()
			if err != nil {
				return nil, fmt.Errorf("%w: load original pub resource: %w", ErrWAPBBSListStoragePending, err)
			}
		}
		profile := plan.bundle.Profile()
		if !strings.EqualFold(plan.bundle.Digest(), bbsPubScalarBundleSHA256) || profile.CID != 0xD024 ||
			profile.LCID != 0x804 || profile.Flags != 0x08030001 || profile.Version != 0 {
			return nil, bbsListPending("explicit saved SQL80 pub resource/profile")
		}
	}
	plan.hasPub = hasPub
	return plan, nil
}

func (p *bbsPubEvaluationPlan) evaluate(stored legacy.Text, ordinary []sql80resources.SQLTruth) (sql80resources.SQLTruth, error) {
	if p == nil || p.root == nil || len(ordinary) != len(p.projections) {
		return sql80resources.SQLFalse, bbsListPending("complete pub evaluation row")
	}
	for _, value := range ordinary {
		if value > sql80resources.SQLUnknown {
			return sql80resources.SQLFalse, bbsListPending("ordinary SQL truth domain")
		}
	}
	var evaluate func(*bbsPubEvaluationNode) (sql80resources.SQLTruth, error)
	evaluate = func(node *bbsPubEvaluationNode) (sql80resources.SQLTruth, error) {
		if node.kind == bbsPredicateLeaf {
			if node.literal == nil {
				return ordinary[node.index], nil
			}
			value, err := p.bundle.Equal(sql80resources.SQLText{Null: stored == nil, Units: stored}, sql80resources.SQLText{Units: node.literal.sqlValue()})
			if err != nil {
				return sql80resources.SQLFalse, fmt.Errorf("%w: original pub evaluation: %w", ErrWAPBBSListStoragePending, err)
			}
			return value, nil
		}
		if node.kind == bbsPredicateGroup {
			return evaluate(node.terms[0])
		}
		result := sql80resources.SQLTrue
		if node.kind == bbsPredicateOr {
			result = sql80resources.SQLFalse
		}
		for _, term := range node.terms {
			value, err := evaluate(term)
			if err != nil {
				return sql80resources.SQLFalse, err
			}
			if node.kind == bbsPredicateAnd {
				if result == sql80resources.SQLFalse || value == sql80resources.SQLFalse {
					result = sql80resources.SQLFalse
				} else if result == sql80resources.SQLUnknown || value == sql80resources.SQLUnknown {
					result = sql80resources.SQLUnknown
				}
			} else {
				if result == sql80resources.SQLTrue || value == sql80resources.SQLTrue {
					result = sql80resources.SQLTrue
				} else if result == sql80resources.SQLUnknown || value == sql80resources.SQLUnknown {
					result = sql80resources.SQLUnknown
				}
			}
		}
		return result, nil
	}
	return evaluate(p.root)
}
