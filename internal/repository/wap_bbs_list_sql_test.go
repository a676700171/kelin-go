package repository

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func TestBBSPageWindowRetainsCallerTotalAndThreeLayerWindows(t *testing.T) {
	for _, tc := range []struct {
		total, size, page, first, last int32
	}{
		{0, 10, 0, 0, 10}, {23, 10, 1, 10, 10}, {23, 10, 2, 20, 10}, {23, 10, 3, 30, 3},
		{25, 10, 3, 30, 5}, {9, 10, 1, 10, 9}, {1, 10, 0, 0, 10}, {0, 0, 0, 0, 0},
	} {
		first, last, err := bbsListPageWindow(tc.total, tc.size, tc.page)
		if err != nil || first != tc.first || last != tc.last {
			t.Fatal(tc, first, last, err)
		}
	}
}

func TestBBSPageWindowSQLIntOverflow(t *testing.T) {
	for _, tc := range [][3]int32{{1, 2147483647, 2}, {-2147483648, 1, 1}, {2147483647, -2, 1}} {
		_, _, err := bbsListPageWindow(tc[0], tc[1], tc[2])
		var sqlErr *WAPBBSListSQLError
		if !errors.As(err, &sqlErr) || sqlErr.Number != 8115 {
			t.Fatal(tc, err)
		}
	}
}

func TestBBSWherePreservesAndOrAndChildUnion(t *testing.T) {
	where, args, err := bbsListWhere(legacy.TextFromString("userid=1000 and book_classid=20 and ischeck=0 and book_top=1 or (userid=1000 and ischeck=0 and book_top=2)"))
	if err != nil || where != " WHERE `userid`=CAST(? AS DECIMAL(38,0)) AND `book_classid`=CAST(? AS DECIMAL(38,0)) AND `ischeck`=CAST(? AS DECIMAL(38,0)) AND `book_top`=CAST(? AS DECIMAL(38,0)) OR (`userid`=CAST(? AS DECIMAL(38,0)) AND `ischeck`=CAST(? AS DECIMAL(38,0)) AND `book_top`=CAST(? AS DECIMAL(38,0)))" || !reflect.DeepEqual(args, []any{"1000", "20", "0", "1", "1000", "0", "2"}) {
		t.Fatal(where, args, err)
	}
	where, args, err = bbsListWhere(legacy.TextFromString("userid=1000 and book_classid in (select classid from [class] where childid=20 union select '20')"))
	if err != nil || !strings.Contains(where, "SELECT `classid` FROM `class` WHERE `childid`=CAST(? AS DECIMAL(38,0)) UNION SELECT CAST(? AS DECIMAL(38,0))") || !reflect.DeepEqual(args, []any{"1000", "20", "20"}) {
		t.Fatal(where, args, err)
	}
}

func TestBBSPagePlanKeepsThreeOrdersAndNoOffset(t *testing.T) {
	for _, direction := range []int32{0, 1, -7, 2} {
		plan, err := planWAPBBSListPage(WAPBBSPageQuery{Fields: legacy.TextFromString("id,book_title,hangbiaoshi"), OrderField: legacy.TextFromString("id"), Where: legacy.TextFromString("ischeck=0 and userid=1000"), TotalCount: 23, PageSize: 10, PageIndex: 3, OrderType: direction})
		if err != nil || strings.Count(plan.query, "LIMIT ?") != 2 || strings.Count(plan.query, "ORDER BY") != 3 || strings.Contains(plan.query, "OFFSET") || !reflect.DeepEqual(plan.args, []any{"0", "1000", int32(30), int32(3)}) {
			t.Fatal(plan, err)
		}
		order := "`id` ASC,`hangbiaoshi` ASC"
		if direction != 0 {
			order = "`id` DESC,`hangbiaoshi` ASC"
		}
		if !strings.HasSuffix(plan.query, "ORDER BY "+order) {
			t.Fatal(plan.query)
		}
	}
}

func TestBBSClassnamePageSeparatesInnerSQLAndReverseWindow(t *testing.T) {
	for _, direction := range []int32{0, 1, -7, 2} {
		plan, err := planWAPBBSListPage(WAPBBSPageQuery{Fields: legacy.TextFromString("id,book_title,classname,hangbiaoshi"), OrderField: legacy.TextFromString("id"), Where: legacy.TextFromString("ischeck=0 and userid=1000"), TotalCount: 23, PageSize: 10, PageIndex: 3, OrderType: direction})
		if err != nil || plan.classPage == nil || plan.classPage.first != 30 || plan.classPage.last != 3 || strings.Count(plan.query, "LIMIT ?") != 1 || strings.Count(plan.query, "ORDER BY") != 1 || strings.Contains(plan.query, "OFFSET") || !reflect.DeepEqual(plan.args, []any{"0", "1000", int32(30)}) {
			t.Fatal("inner SQL must not discard CAST rows before the client reverse window", plan, err)
		}
		order := "`id` ASC,`hangbiaoshi` ASC"
		if direction != 0 {
			order = "`id` DESC,`hangbiaoshi` ASC"
		}
		if !strings.HasSuffix(plan.query, "ORDER BY "+order+" LIMIT ?") || !strings.Contains(plan.query, "COUNT(*) OVER (PARTITION BY `id`,`hangbiaoshi`)") {
			t.Fatal("original order and complete pre-LIMIT tie census required", plan.query)
		}
	}
}

func TestBBSCountAndTopCommandShapes(t *testing.T) {
	plan, err := planWAPBBSListCount(legacy.TextFromString("select count(id) FROM wap_bbs where ischeck=0 and userid=1000"))
	if err != nil || plan.query != "SELECT COUNT(`id`) FROM `wap_bbs` WHERE `ischeck`=CAST(? AS DECIMAL(38,0)) AND `userid`=CAST(? AS DECIMAL(38,0))" {
		t.Fatal(plan, err)
	}
	plan, err = planWAPBBSListTop(legacy.TextFromString("select " + wapBBSListTopColumns + " from wap_bbs where userid=1000 and book_top=2 order by book_top desc"))
	if err != nil || strings.Contains(plan.query, "LIMIT") || strings.Contains(plan.query, "ORDER BY `book_top` DESC,") {
		t.Fatal(plan, err)
	}
}

func TestBBSUnprovedExpressionsRemainPending(t *testing.T) {
	for _, where := range []string{"book_title like '%中文%'", "userid=1000; delete from wap_bbs", "userid=1000 and 1=1", "\t\r\n"} {
		_, _, err := bbsListWhere(legacy.TextFromString(where))
		if !errors.Is(err, ErrWAPBBSListStoragePending) {
			t.Fatal(where, err)
		}
	}
}

func TestBBSNumericPredicatesDoNotRequireCLRFormattedLiterals(t *testing.T) {
	for _, source := range []string{"userid=001000", "userid=+1000"} {
		where, args, err := bbsListWhere(legacy.TextFromString(source))
		if err != nil || where != " WHERE `userid`=CAST(? AS DECIMAL(38,0))" || !reflect.DeepEqual(args, []any{"1000"}) {
			t.Fatal(source, where, args, err)
		}
	}
}

func TestBBSNullParametersRemainPendingAfterOriginalArithmetic(t *testing.T) {
	base := WAPBBSPageQuery{Fields: legacy.TextFromString("id,hangbiaoshi"), OrderField: legacy.TextFromString("id"), Where: legacy.TextFromString(""), TotalCount: 11, PageSize: 3, PageIndex: 1}
	for _, field := range []string{"fields", "order", "where"} {
		input := base
		switch field {
		case "fields":
			input.Fields = nil
		case "order":
			input.OrderField = nil
		case "where":
			input.Where = nil
		}
		if _, err := planWAPBBSListPage(input); !errors.Is(err, ErrWAPBBSListStoragePending) {
			t.Fatal(field, err)
		}
		input.TotalCount = 2147483648
		if _, err := planWAPBBSListPage(input); !errors.Is(err, legacy.ErrCLROverflow) {
			t.Fatal("parameter conversion must precede pending NULL", field, err)
		}
		input.TotalCount, input.PageSize, input.PageIndex = 1, 2147483647, 2
		_, err := planWAPBBSListPage(input)
		var sqlErr *WAPBBSListSQLError
		if !errors.As(err, &sqlErr) || sqlErr.Number != 8115 {
			t.Fatal("SQL arithmetic must precede pending NULL", field, err)
		}
	}
	if _, err := planWAPBBSListPage(base); err != nil {
		t.Fatal("empty string differs from NULL", err)
	}
}
