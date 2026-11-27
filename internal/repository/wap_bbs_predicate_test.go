package repository

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func TestBBSPredicateASTPlainSQLBytesAndArguments(t *testing.T) {
	cases := []struct {
		source, sql string
		args        []any
	}{
		{"id=+001", "`id`=CAST(? AS DECIMAL(38,0))", []any{"1"}},
		{"id=-1 AND (userid=2 OR book_top IS NULL)", "`id`=CAST(? AS DECIMAL(38,0)) AND (`userid`=CAST(? AS DECIMAL(38,0)) OR `book_top` IS NULL)", []any{"-1", "2"}},
		{"((id=1)) or (book_classid in (2,3) and book_good is not null)", "((`id`=CAST(? AS DECIMAL(38,0)))) OR (`book_classid` IN (CAST(? AS DECIMAL(38,0)),CAST(? AS DECIMAL(38,0))) AND `book_good` IS NOT NULL)", []any{"1", "2", "3"}},
		{"id=1 and 1=2", "`id`=CAST(? AS DECIMAL(38,0)) AND 1=2", []any{"1"}},
		{"book_classid in (select classid from class where childid=3 union select '4')", "`book_classid` IN (SELECT `classid` FROM `class` WHERE `childid`=CAST(? AS DECIMAL(38,0)) UNION SELECT CAST(? AS DECIMAL(38,0)))", []any{"3", "4"}},
	}
	for _, c := range cases {
		t.Run(c.source, func(t *testing.T) {
			tokens, literals, err := bbsListTokens(legacy.TextFromString(c.source))
			if err != nil {
				t.Fatal(err)
			}
			p := bbsListPredicateParser{userVisitWriteParser: userVisitWriteParser{visitSQLParser: visitSQLParser{tokens: tokens}, literals: literals}}
			root, err := bbsParsePredicate(&p, nil)
			if err != nil || p.pos != len(tokens) {
				t.Fatal("AST parse differs", p.pos, len(tokens), err)
			}
			sql, args, err := bbsRenderPredicate(root)
			if err != nil || sql != c.sql || !reflect.DeepEqual(args, c.args) || !reflect.DeepEqual(p.args, c.args) {
				t.Fatal("ordinary SQL bytes/argument order differ", sql, args, p.args, err)
			}
		})
	}
}

func TestBBSPredicateASTDeferredScopeAndRepeatedBindings(t *testing.T) {
	plain := func(sql, arg string) *bbsPredicateNode { return bbsPredicateSQLLeaf(sql, []any{arg}, false) }
	pub := func(sql, arg string) *bbsPredicateNode { return bbsPredicateSQLLeaf(sql, []any{arg}, true) }
	and := func(terms ...*bbsPredicateNode) *bbsPredicateNode { return bbsPredicateTerms(bbsPredicateAnd, terms) }
	or := func(terms ...*bbsPredicateNode) *bbsPredicateNode { return bbsPredicateTerms(bbsPredicateOr, terms) }
	group := func(term *bbsPredicateNode) *bbsPredicateNode {
		return &bbsPredicateNode{kind: bbsPredicateGroup, terms: []*bbsPredicateNode{term}}
	}
	cases := []struct {
		name string
		root *bbsPredicateNode
		sql  string
		args []any
	}{
		{"no AND scope", pub("P=?", "p"), "P=?", []any{"p"}},
		{"both sides complete", and(plain("A=?", "a"), pub("P=?", "p"), plain("B=?", "b")), "A=? AND CASE WHEN (A=?) AND (B=?) THEN (P=?) ELSE 0 END AND B=?", []any{"a", "a", "b", "p", "b"}},
		{"no OR sibling scope", or(plain("A=?", "a"), pub("P=?", "p")), "A=? OR P=?", []any{"a", "p"}},
		{"whole ordinary OR sibling", and(group(or(plain("A=?", "a"), plain("B=?", "b"))), pub("P=?", "p")), "(A=? OR B=?) AND CASE WHEN ((A=? OR B=?)) THEN (P=?) ELSE 0 END", []any{"a", "b", "a", "b", "p"}},
		{"ancestors cross OR but not its siblings", and(plain("A=?", "a"), group(or(and(plain("B=?", "b"), pub("P=?", "p")), and(plain("C=?", "c"), pub("Q=?", "q"))))), "A=? AND (B=? AND CASE WHEN (A=?) AND (B=?) THEN (P=?) ELSE 0 END OR C=? AND CASE WHEN (A=?) AND (C=?) THEN (Q=?) ELSE 0 END)", []any{"a", "b", "a", "b", "p", "c", "a", "c", "q"}},
		{"nested AND base also protects outer pub", and(pub("P=?", "p"), group(and(pub("Q=?", "q"), plain("A=?", "a")))), "CASE WHEN ((A=?)) THEN (P=?) ELSE 0 END AND (CASE WHEN (A=?) THEN (Q=?) ELSE 0 END AND A=?)", []any{"a", "p", "a", "q", "a"}},
		{"multiple pub ancestors retain external scope", and(plain("A=?", "a"), group(and(pub("P=?", "p"), group(and(pub("Q=?", "q"), plain("B=?", "b")))))), "A=? AND (CASE WHEN (A=?) AND ((B=?)) THEN (P=?) ELSE 0 END AND (CASE WHEN (A=?) AND (B=?) THEN (Q=?) ELSE 0 END AND B=?))", []any{"a", "a", "b", "p", "a", "b", "q", "b"}},
		{"outer AND projects complete OR, inner OR does not borrow", and(pub("P=?", "p"), group(or(group(and(pub("Q=?", "q"), plain("B=?", "b"))), plain("C=?", "c")))), "CASE WHEN (((B=?) OR C=?)) THEN (P=?) ELSE 0 END AND ((CASE WHEN (B=?) THEN (Q=?) ELSE 0 END AND B=?) OR C=?)", []any{"b", "c", "p", "b", "q", "b", "c"}},
		{"TRUE OR projection cannot narrow outer pub", and(pub("P=?", "p"), group(or(pub("Q=?", "q"), plain("B=?", "b")))), "P=? AND (Q=? OR B=?)", []any{"p", "q", "b"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			sql, args, err := bbsRenderPredicate(c.root)
			if err != nil || sql != c.sql || !reflect.DeepEqual(args, c.args) {
				t.Fatal("scope/placeholder order differs", sql, args, err)
			}
			if strings.Count(sql, "?") != len(args) {
				t.Fatal("repeated scope placeholders lost arguments", sql, args)
			}
			// Rendering again must not append repeated arguments into any leaf.
			againSQL, againArgs, err := bbsRenderPredicate(c.root)
			if err != nil || againSQL != sql || !reflect.DeepEqual(againArgs, args) {
				t.Fatal("render changed AST", againSQL, againArgs, err)
			}
		})
	}
}

func TestBBSPredicateASTCallbackRetainsRawPubArguments(t *testing.T) {
	tokens, literals, err := bbsListTokens(legacy.TextFromString("id=1 and (book_pub='01' or book_top=2)"))
	if err != nil {
		t.Fatal(err)
	}
	p := bbsListPredicateParser{userVisitWriteParser: userVisitWriteParser{visitSQLParser: visitSQLParser{tokens: tokens}, literals: literals}}
	raw := "CASE WHEN book_pub IS NULL THEN 0 WHEN REGEXP_LIKE(book_pub,?,'c') THEN CAST(book_pub AS BINARY)=CAST(? AS BINARY) ELSE JSON_EXTRACT('KELIN_BBS_PUB_PENDING','$') END"
	leaf := func() (*bbsPredicateNode, error) {
		if p.pos < len(tokens) && tokens[p.pos].kind == "identifier" && tokens[p.pos].text == "book_pub" {
			if p.ident() != "book_pub" || !p.take("=") || p.pos >= len(tokens) || tokens[p.pos].kind != "string" {
				return nil, bbsListPending("test pub leaf shape")
			}
			p.pos++
			return bbsPredicateSQLLeaf(raw, []any{"pattern", "01"}, true), nil
		}
		return bbsPredicatePlainAtom(&p)
	}
	root, err := bbsParsePredicate(&p, leaf)
	if err != nil || p.pos != len(tokens) {
		t.Fatal("deferred callback parse differs", p.pos, len(tokens), err)
	}
	sql, args, err := bbsRenderPredicate(root)
	want := "`id`=CAST(? AS DECIMAL(38,0)) AND (CASE WHEN (`id`=CAST(? AS DECIMAL(38,0))) THEN (" + raw + ") ELSE 0 END OR `book_top`=CAST(? AS DECIMAL(38,0)))"
	if err != nil || sql != want || !reflect.DeepEqual(args, []any{"1", "1", "pattern", "01", "2"}) || strings.Count(sql, "?") != len(args) {
		t.Fatal("raw pub pattern/key arguments or repeated base bind differ", sql, args, err)
	}
	if !reflect.DeepEqual(p.args, []any{"1", "2"}) {
		t.Fatal("render must not mutate parse-time ordinary arguments", p.args)
	}
}

func TestBBSPredicateASTRejectsIncompleteParentheses(t *testing.T) {
	tokens, literals, err := bbsListTokens(legacy.TextFromString("(id=1"))
	if err != nil {
		t.Fatal(err)
	}
	p := bbsListPredicateParser{userVisitWriteParser: userVisitWriteParser{visitSQLParser: visitSQLParser{tokens: tokens}, literals: literals}}
	if _, err := bbsParsePredicate(&p, nil); !errors.Is(err, ErrWAPBBSListStoragePending) {
		t.Fatal("incomplete parentheses admitted", err)
	}
}

func TestBBSPredicateASTDoesNotAdmitNOT(t *testing.T) {
	tokens, literals, err := bbsListTokens(legacy.TextFromString("not id=1"))
	if err != nil {
		t.Fatal(err)
	}
	p := bbsListPredicateParser{userVisitWriteParser: userVisitWriteParser{visitSQLParser: visitSQLParser{tokens: tokens}, literals: literals}}
	if _, err := bbsParsePredicate(&p, nil); !errors.Is(err, ErrWAPBBSListStoragePending) {
		t.Fatal("NOT expanded beyond WHERE-only projection", err)
	}
}

func TestBBSPredicateASTNULLScopePreservesWHEREAdmissionOnly(t *testing.T) {
	// -1 is SQL UNKNOWN, 0 is FALSE and 1 is TRUE. This checks WHERE
	// admission, not equality of the original and guarded expression values.
	and := func(left, right int) int {
		if left == 0 || right == 0 {
			return 0
		}
		if left == -1 || right == -1 {
			return -1
		}
		return 1
	}
	for _, base := range []int{-1, 0, 1} {
		for _, outerPub := range []int{-1, 0, 1} {
			for _, innerPub := range []int{-1, 0, 1} {
				original := and(outerPub, and(innerPub, base))
				guardedOuter, guardedInner := 0, 0
				if base == 1 {
					guardedOuter, guardedInner = outerPub, innerPub
				}
				guarded := and(guardedOuter, and(guardedInner, base))
				if (original == 1) != (guarded == 1) {
					t.Fatal("NULL scope changed WHERE admission", base, outerPub, innerPub, original, guarded)
				}
				if base == -1 && outerPub == 1 && innerPub == 1 && (original != -1 || guarded != 0) {
					t.Fatal("test must expose UNKNOWN-to-FALSE expression difference", original, guarded)
				}
			}
		}
	}
}

func TestBBSPredicateASTPlainDaysRetainsClockAndBindings(t *testing.T) {
	tokens, literals, err := bbsListTokens(legacy.TextFromString("userid=1000 and (DATEDIFF(dd,book_date,GETDATE()) < 1)"))
	if err != nil {
		t.Fatal(err)
	}
	p := bbsListPredicateParser{userVisitWriteParser: userVisitWriteParser{visitSQLParser: visitSQLParser{tokens: tokens}, literals: literals}}
	root, err := bbsParsePredicate(&p, nil)
	if err != nil || p.pos != len(tokens) {
		t.Fatal("days AST parse differs", p.pos, len(tokens), err)
	}
	sql, args, err := bbsRenderPredicate(root)
	want := "`userid`=CAST(? AS DECIMAL(38,0)) AND (DATEDIFF(" + visitDateTimeClockSQL("CURRENT_TIMESTAMP(6)") + ",`book_date`) < CAST(? AS DECIMAL(38,0)))"
	if err != nil || sql != want || !p.dateClock || !reflect.DeepEqual(args, []any{"1000", "1"}) {
		t.Fatal("days leaf SQL/clock/argument conversion changed", sql, args, p.dateClock, err)
	}
}
