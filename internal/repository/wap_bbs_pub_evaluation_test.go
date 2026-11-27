package repository

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
	"kelin-go/tools/sql80resources"
)

func newPubEvaluationTree(t *testing.T, source legacy.Text) *bbsPredicateNode {
	t.Helper()
	tokens, literals, err := bbsListTokens(source)
	if err != nil {
		t.Fatal(err)
	}
	p := bbsListPredicateParser{userVisitWriteParser: userVisitWriteParser{visitSQLParser: visitSQLParser{tokens: tokens}, literals: literals}}
	root, err := bbsParsePredicate(&p, nil)
	if err != nil || p.pos != len(tokens) {
		t.Fatal("complete evaluation AST", p.pos, len(tokens), err)
	}
	return root
}

func TestBBSPubEvaluationCompleteThreeValuedTrees(t *testing.T) {
	f, tr, u := sql80resources.SQLFalse, sql80resources.SQLTrue, sql80resources.SQLUnknown
	wantAnd := [3][3]sql80resources.SQLTruth{{f, f, f}, {f, tr, u}, {f, u, u}}
	wantOr := [3][3]sql80resources.SQLTruth{{f, tr, u}, {tr, tr, tr}, {u, tr, u}}
	for _, tc := range []struct {
		source string
		want   [3][3]sql80resources.SQLTruth
	}{{"id=1 and userid=2", wantAnd}, {"id=1 or userid=2", wantOr}} {
		plan, err := prepareBBSPubEvaluation(newPubEvaluationTree(t, legacy.TextFromString(tc.source)), nil)
		if err != nil {
			t.Fatal(err)
		}
		for left := f; left <= u; left++ {
			for right := f; right <= u; right++ {
				got, err := plan.evaluate(nil, []sql80resources.SQLTruth{left, right})
				if err != nil || got != tc.want[left][right] {
					t.Fatal("complete SQL truth table differs", tc.source, left, right, got, err)
				}
			}
		}
	}
	root := newPubEvaluationTree(t, legacy.TextFromString("id=1 and (userid=2 or book_top=3)"))
	plan, err := prepareBBSPubEvaluation(root, nil)
	if err != nil || !reflect.DeepEqual(plan.args, []any{"1", "2", "3"}) || !reflect.DeepEqual(plan.projections, []string{
		"(`id`=CAST(? AS DECIMAL(38,0))) AS `_bbs_predicate_0`",
		"(`userid`=CAST(? AS DECIMAL(38,0))) AS `_bbs_predicate_1`",
		"(`book_top`=CAST(? AS DECIMAL(38,0))) AS `_bbs_predicate_2`",
	}) {
		t.Fatal("ordinary projection/argument occurrence order differs", plan, err)
	}
	root.terms[0].args[0] = "changed-source"
	root.terms[1].terms = nil
	for left := f; left <= u; left++ {
		for middle := f; middle <= u; middle++ {
			for right := f; right <= u; right++ {
				got, err := plan.evaluate(nil, []sql80resources.SQLTruth{left, middle, right})
				if err != nil || got != wantAnd[left][wantOr[middle][right]] || plan.args[0] != "1" {
					t.Fatal("nested AST/owned copy differs", left, middle, right, got, err)
				}
			}
		}
	}
	for _, values := range [][]sql80resources.SQLTruth{nil, {tr}, {tr, tr, tr, tr}, {tr, tr, 3}} {
		if _, err := plan.evaluate(nil, values); !errors.Is(err, ErrWAPBBSListStoragePending) {
			t.Fatal("incomplete/invalid ordinary result admitted", values, err)
		}
	}
}

func TestBBSPubEvaluationMissingResourceAndMalformedTree(t *testing.T) {
	pub := newPubEvaluationTree(t, legacy.TextFromString("id=1 and book_pub='001'"))
	if _, err := prepareBBSPubEvaluation(pub, nil); !errors.Is(err, ErrWAPBBSListStoragePending) {
		t.Fatal("missing resource admitted before candidate rows exist", err)
	}
	for _, root := range []*bbsPredicateNode{
		nil,
		{kind: 99},
		{kind: bbsPredicateGroup},
		{kind: bbsPredicateAnd, terms: []*bbsPredicateNode{bbsPredicateSQLLeaf("1=2", nil, false)}},
		{kind: bbsPredicateLeaf, sql: "id=?"},
		{kind: bbsPredicateLeaf, sql: "1=2", terms: []*bbsPredicateNode{{kind: bbsPredicateLeaf, sql: "1=2"}}},
	} {
		if _, err := prepareBBSPubEvaluation(root, nil); !errors.Is(err, ErrWAPBBSListStoragePending) {
			t.Fatal("malformed evaluation AST admitted", root, err)
		}
	}
	var plan *bbsPubEvaluationPlan
	if _, err := plan.evaluate(nil, nil); !errors.Is(err, ErrWAPBBSListStoragePending) {
		t.Fatal("nil candidate evaluation plan admitted", err)
	}
}

func TestBBSPubEvaluationBoundsTreeBeforeResourceInspection(t *testing.T) {
	root := bbsPredicateSQLLeaf("1=2", nil, false)
	for i := 0; i < 64; i++ {
		root = &bbsPredicateNode{kind: bbsPredicateGroup, terms: []*bbsPredicateNode{root}}
	}
	if _, err := prepareBBSPubEvaluation(root, nil); err != nil {
		t.Fatal("legal depth-64 ordinary tree rejected", err)
	}
	root = &bbsPredicateNode{kind: bbsPredicateGroup, terms: []*bbsPredicateNode{root}}
	cycle := &bbsPredicateNode{kind: bbsPredicateGroup}
	cycle.terms = []*bbsPredicateNode{cycle}
	for _, invalid := range []*bbsPredicateNode{root, cycle} {
		if _, err := prepareBBSPubEvaluation(invalid, nil); !errors.Is(err, ErrWAPBBSListStoragePending) || err.Error() != "original forum list storage adapter pending: pub evaluation tree extent" {
			t.Fatal("tree traversal exceeded guard before rejection", err)
		}
	}
}

func TestNewBBSPubEvaluationRawNonNLiteralNativeBridge(t *testing.T) {
	bundlePath := os.Getenv("KELIN_SQL80_AST_BUNDLE")
	if bundlePath == "" {
		t.Skip("explicit original scalar bundle not supplied for new AST integration")
	}
	if !filepath.IsAbs(bundlePath) {
		t.Fatal("explicit absolute bundle path required")
	}
	raw, err := os.ReadFile(bundlePath)
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := sql80resources.LoadBundle(raw, bbsPubScalarBundleSHA256)
	if err != nil {
		t.Fatal(err)
	}
	raw, err = os.ReadFile("testdata/sql_wap_bbs_search_pub_v1.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != bbsSearchPubOracleRawSHA256 {
		t.Fatal("saved original native matrix changed", err)
	}
	var fixture bbsSearchPubOriginalReceipt
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	selected := map[string]bool{"key-plus-leading-zeros": true, "key-trailing-nul": true, "key-fullwidth-one": true, "key-unmapped-emoji": true, "key-width-fifty-one": true}
	keys := make(map[string]legacy.Text)
	for _, key := range fixture.Keys {
		keys["key-"+key.Name] = key.EscapedUTF16
	}
	checked := 0
	for _, group := range fixture.Equality {
		if !selected[group.Name] {
			continue
		}
		delete(selected, group.Name)
		literal, ok := keys[group.Name]
		if !ok || literal == nil {
			t.Fatal("original raw key identity unavailable", group.Name)
		}
		source := append(legacy.TextFromString("userid=7 and (book_pub='"), literal...)
		source = append(source, legacy.TextFromString("' or id=99)")...)
		root := newPubEvaluationTree(t, source)
		plan, err := prepareBBSPubEvaluation(root, bundle)
		if err != nil || !reflect.DeepEqual(plan.args, []any{"7", "99"}) {
			t.Fatal("raw literal AST/projection bindings", group.Name, plan, err)
		}
		pub := root.terms[1].terms[0].terms[0]
		if !reflect.DeepEqual(plan.root.terms[1].terms[0].terms[0].literal.rawValue(), literal) {
			t.Fatal("prepared evaluator lost original raw UTF16 literal")
		}
		pub.pubLiteral.nonN = legacy.TextFromString("modified after prepare")
		for _, row := range group.Pairs {
			checked++
			t.Run(group.Name+"/"+row.Name, func(t *testing.T) {
				want := sql80resources.SQLUnknown
				if row.Equal != nil {
					want = sql80resources.SQLTruth(*row.Equal)
				}
				if !reflect.DeepEqual(plan.root.terms[1].terms[0].terms[0].literal.sqlValue(), row.Literal) {
					t.Fatal("raw CP936 encode/decode differs from native received UTF16", group.Name)
				}
				got, err := plan.evaluate(row.Stored, []sql80resources.SQLTruth{sql80resources.SQLTrue, sql80resources.SQLFalse})
				if err != nil || got != want {
					t.Fatal("raw non-N-to-scalar-to-complete-AST bridge differs", group.Name, row.Name, got, want, err)
				}
			})
		}
		if _, err := plan.evaluate(make(legacy.Text, 51), []sql80resources.SQLTruth{sql80resources.SQLFalse, sql80resources.SQLTrue}); !errors.Is(err, ErrWAPBBSListStoragePending) {
			t.Fatal("unproved scalar domain hidden by ordinary false/true branch", err)
		} else {
			var invocation *sql80resources.InvocationError
			if !errors.As(err, &invocation) || invocation.Stage != "input" {
				t.Fatal("original invocation failure cause lost", err)
			}
		}
	}
	if len(selected) != 0 || checked != 295 {
		t.Fatal("new AST native bridge membership differs", selected, checked)
	}
	t.Logf("new raw non-N literal/complete-AST bridge checked=%d; saved native expectations only; no DB/HTTP or old interface test execution", checked)
}
