package repository

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func TestBBSPredicateWiringThreePlansKeepPlainSQLAndBindings(t *testing.T) {
	cases := []struct {
		name, source, sql string
		args              []any
		clock             bool
	}{
		{"signed", "id=+001", "`id`=CAST(? AS DECIMAL(38,0))", []any{"1"}, false},
		{"nested", "id=-1 AND (userid=2 OR book_top IS NULL)", "`id`=CAST(? AS DECIMAL(38,0)) AND (`userid`=CAST(? AS DECIMAL(38,0)) OR `book_top` IS NULL)", []any{"-1", "2"}, false},
		{"nested-in", "((id=1)) or (book_classid in (2,3) and book_good is not null)", "((`id`=CAST(? AS DECIMAL(38,0)))) OR (`book_classid` IN (CAST(? AS DECIMAL(38,0)),CAST(? AS DECIMAL(38,0))) AND `book_good` IS NOT NULL)", []any{"1", "2", "3"}, false},
		{"child-union", "book_classid in (select classid from [class] where childid=3 union select '4')", "`book_classid` IN (SELECT `classid` FROM `class` WHERE `childid`=CAST(? AS DECIMAL(38,0)) UNION SELECT CAST(? AS DECIMAL(38,0)))", []any{"3", "4"}, false},
		{"adjacent-false", "1=2AND userid=1000", "1=2 AND `userid`=CAST(? AS DECIMAL(38,0))", []any{"1000"}, false},
		{"no-bindings", "id is null and (userid is not null or book_top is null)", "`id` IS NULL AND (`userid` IS NOT NULL OR `book_top` IS NULL)", nil, false},
		{"days", "userid=1000 and (DATEDIFF(dd,book_date,GETDATE()) < 1)", "`userid`=CAST(? AS DECIMAL(38,0)) AND (DATEDIFF(" + visitDateTimeClockSQL("CURRENT_TIMESTAMP(6)") + ",`book_date`) < CAST(? AS DECIMAL(38,0)))", []any{"1000", "1"}, true},
	}
	pageInput := WAPBBSPageQuery{Fields: legacy.TextFromString("id,hangbiaoshi"), OrderField: legacy.TextFromString("id"), Where: legacy.TextFromString(""), TotalCount: 23, PageSize: 10, PageIndex: 3, OrderType: 1}
	pageBase, err := planWAPBBSListPage(pageInput)
	if err != nil {
		t.Fatal(err)
	}
	topBase, err := planWAPBBSListTop(legacy.TextFromString("select " + wapBBSListTopColumns + " from wap_bbs where 1=2 order by book_top desc"))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			count, err := planWAPBBSListCount(legacy.TextFromString("select count(id) from wap_bbs where " + c.source))
			if err != nil || count.query != "SELECT COUNT(`id`) FROM `wap_bbs` WHERE "+c.sql || !reflect.DeepEqual(count.args, c.args) || count.dateClock != c.clock {
				t.Fatal("Count AST SQL/renderer bindings/clock differ", count, err)
			}
			top, err := planWAPBBSListTop(legacy.TextFromString("select " + wapBBSListTopColumns + " from wap_bbs where " + c.source + " order by book_top desc"))
			wantTop := strings.Replace(topBase.query, " WHERE 1=2 ORDER BY ", " WHERE "+c.sql+" ORDER BY ", 1)
			if err != nil || top.query != wantTop || !reflect.DeepEqual(top.args, c.args) || top.dateClock != c.clock || !reflect.DeepEqual(top.columns, topBase.columns) || !top.tie {
				t.Fatal("Top AST SQL/renderer bindings/clock differ", top, err)
			}
			input := pageInput
			input.Where = legacy.TextFromString(c.source)
			page, err := planWAPBBSListPage(input)
			wantPage := strings.Replace(pageBase.query, " ORDER BY ", " WHERE "+c.sql+" ORDER BY ", 1)
			wantArgs := append(append([]any(nil), c.args...), pageBase.args...)
			if err != nil || page.query != wantPage || !reflect.DeepEqual(page.args, wantArgs) || page.dateClock != c.clock || !reflect.DeepEqual(page.columns, pageBase.columns) || !page.tie || !page.view {
				t.Fatal("Page AST SQL/renderer bindings/window/clock differ", page, err)
			}
		})
	}
}

func TestBBSPredicateWiringReturnsRendererArgsNotParserScratch(t *testing.T) {
	tokens, literals, err := bbsListTokens(legacy.TextFromString("userid=7 and (id=8 or book_top is null)"))
	if err != nil {
		t.Fatal(err)
	}
	p := bbsListPredicateParser{userVisitWriteParser: userVisitWriteParser{visitSQLParser: visitSQLParser{tokens: tokens}, literals: literals}, args: []any{"not-a-predicate-binding"}}
	sql, args, err := p.renderPredicate()
	if err != nil || p.pos != len(tokens) || sql != "`userid`=CAST(? AS DECIMAL(38,0)) AND (`id`=CAST(? AS DECIMAL(38,0)) OR `book_top` IS NULL)" || !reflect.DeepEqual(args, []any{"7", "8"}) || !reflect.DeepEqual(p.args, []any{"not-a-predicate-binding", "7", "8"}) {
		t.Fatal("production predicate helper returned parser scratch or changed parse bindings", sql, args, p.args, err)
	}
	args[0] = "mutated-render-output"
	if p.args[1] != "7" {
		t.Fatal("renderer arguments alias parser scratch")
	}
}

func TestBBSPredicateWiringRetainsEmptyAndPendingBoundaries(t *testing.T) {
	count, err := planWAPBBSListCount(legacy.TextFromString("select count(id) from wap_bbs"))
	if err != nil || count.query != "SELECT COUNT(`id`) FROM `wap_bbs`" || count.args != nil || count.dateClock {
		t.Fatal("Count without WHERE changed", count, err)
	}
	for _, source := range []string{"", "   "} {
		where, args, clock, err := bbsListWhereClock(legacy.TextFromString(source))
		if err != nil || where != "" || args != nil || clock {
			t.Fatal("original empty-space WHERE changed", source, where, args, clock, err)
		}
	}
	for _, source := range []string{"book_pub='01'", "book_title like '%x%'", "not id=1", "(id=1", "id=1 trailing"} {
		if _, err := planWAPBBSListCount(legacy.TextFromString("select count(id) from wap_bbs where " + source)); !errors.Is(err, ErrWAPBBSListStoragePending) {
			t.Fatal("Count enabled an unproved predicate", source, err)
		}
		if _, err := planWAPBBSListTop(legacy.TextFromString("select " + wapBBSListTopColumns + " from wap_bbs where " + source + " order by book_top desc")); !errors.Is(err, ErrWAPBBSListStoragePending) {
			t.Fatal("Top enabled an unproved predicate", source, err)
		}
		where, args, clock, err := bbsListWhereClock(legacy.TextFromString(source))
		if !errors.Is(err, ErrWAPBBSListStoragePending) || !strings.HasSuffix(err.Error(), ": complete forum predicate") || where != "" || args != nil || clock {
			t.Fatal("Page predicate pending stage changed", source, where, args, clock, err)
		}
	}
	if _, err := planWAPBBSListCount(legacy.TextFromString("select count(id) from wap_bbs where (id=1")); !errors.Is(err, ErrWAPBBSListStoragePending) || !strings.HasSuffix(err.Error(), ": predicate parentheses") {
		t.Fatal("Count nested predicate failure stage changed", err)
	}
	if _, err := planWAPBBSListTop(legacy.TextFromString("select " + wapBBSListTopColumns + " from wap_bbs where (id=1 order by book_top desc")); !errors.Is(err, ErrWAPBBSListStoragePending) || !strings.HasSuffix(err.Error(), ": predicate parentheses") {
		t.Fatal("Top nested predicate failure stage changed", err)
	}
	partial, err := planWAPBBSListCount(legacy.TextFromString("select count(id) from wap_bbs where id=1 trailing"))
	if !errors.Is(err, ErrWAPBBSListStoragePending) || !strings.HasSuffix(err.Error(), ": complete count command") || partial.query != "SELECT COUNT(`id`) FROM `wap_bbs` WHERE `id`=CAST(? AS DECIMAL(38,0))" || partial.args != nil || partial.dateClock {
		t.Fatal("failed Count partial-plan boundary changed", partial, err)
	}
}
