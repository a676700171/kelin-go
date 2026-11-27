package repository

import (
	"context"
	"errors"
	"math"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func bbsSearchFalseTestPage(where string) WAPBBSPageQuery {
	return WAPBBSPageQuery{
		Fields:     legacy.TextFromString("id,book_pub,book_title,book_date,hangbiaoshi"),
		OrderField: legacy.TextFromString("id"),
		Where:      legacy.TextFromString(where),
		TotalCount: 11,
		PageSize:   3,
		PageIndex:  1,
		OrderType:  1,
	}
}

func TestBBSSearchFalseCountAndPageRetainNativePlans(t *testing.T) {
	const prefix = "ischeck=0 and userid=1000"
	const predicate = "`ischeck`=CAST(? AS DECIMAL(38,0)) AND `userid`=CAST(? AS DECIMAL(38,0))"
	count, err := planWAPBBSListCount(legacy.TextFromString("select count(id) FROM wap_bbs where " + prefix + " and 1=2"))
	if err != nil || count.query != "SELECT COUNT(`id`) FROM `wap_bbs` WHERE "+predicate+" AND 1=2" || !reflect.DeepEqual(count.args, []any{"0", "1000"}) || count.view {
		t.Fatal("false Count must still read the original base table", count, err)
	}
	for _, tc := range []struct {
		name               string
		total, size, index int64
		first, last        int32
	}{
		{"actual-zero-total", 0, 10, 1, 10, 0},
		{"caller-total-not-repaired", 23, 10, 3, 30, 3},
		{"zero-index-retains-window", 0, 10, 0, 0, 10},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := bbsSearchFalseTestPage(prefix)
			input.TotalCount, input.PageSize, input.PageIndex = tc.total, tc.size, tc.index
			baseline, err := planWAPBBSListPage(input)
			if err != nil {
				t.Fatal("existing numeric plan", err)
			}
			input.Where = legacy.TextFromString(prefix + " and 1=2")
			plan, err := planWAPBBSListPage(input)
			wantQuery := strings.Replace(baseline.query, " WHERE "+predicate, " WHERE "+predicate+" AND 1=2", 1)
			wantArgs := []any{"0", "1000", tc.first, tc.last}
			if err != nil || plan.query != wantQuery || !reflect.DeepEqual(plan.args, wantArgs) || !reflect.DeepEqual(plan.columns, baseline.columns) || !plan.view || !plan.tie {
				t.Fatal("false Page must retain the view, projection, tie witness and caller windows", plan, wantQuery, wantArgs, err)
			}
			if !strings.HasPrefix(plan.query, "SELECT * FROM (SELECT * FROM (SELECT ") || strings.Count(plan.query, "LIMIT ?") != 2 || strings.Count(plan.query, "ORDER BY") != 3 || !strings.Contains(plan.query, "COUNT(*) OVER (PARTITION BY `id`,`hangbiaoshi`)") || strings.Contains(plan.query, "OFFSET") {
				t.Fatal("false Page lost the actual three-layer SQL", plan.query)
			}
		})
	}
}

func TestBBSSearchFalsePreservesBooleanPrecedenceAndParentheses(t *testing.T) {
	for _, tc := range []struct {
		source, predicate string
		args              []any
	}{
		{"1=2", "1=2", nil},
		{" 1 = 2 \r\n", "1=2", nil},
		{"((1=2))", "((1=2))", nil},
		{"userid=1000 and 1=2 or userid=2000", "`userid`=CAST(? AS DECIMAL(38,0)) AND 1=2 OR `userid`=CAST(? AS DECIMAL(38,0))", []any{"1000", "2000"}},
		{"userid=1000 or 1=2 and ischeck=0", "`userid`=CAST(? AS DECIMAL(38,0)) OR 1=2 AND `ischeck`=CAST(? AS DECIMAL(38,0))", []any{"1000", "0"}},
		{"(userid=1000 or 1=2) and ischeck=0", "(`userid`=CAST(? AS DECIMAL(38,0)) OR 1=2) AND `ischeck`=CAST(? AS DECIMAL(38,0))", []any{"1000", "0"}},
		{"1=2 or (userid=1000 and (ischeck=0 or 1=2))", "1=2 OR (`userid`=CAST(? AS DECIMAL(38,0)) AND (`ischeck`=CAST(? AS DECIMAL(38,0)) OR 1=2))", []any{"1000", "0"}},
		{"userid is null and 1=2 or userid is not null", "`userid` IS NULL AND 1=2 OR `userid` IS NOT NULL", nil},
	} {
		t.Run(tc.source, func(t *testing.T) {
			where, args, err := bbsListWhere(legacy.TextFromString(tc.source))
			if err != nil || where != " WHERE "+tc.predicate || !reflect.DeepEqual(args, tc.args) {
				t.Fatal(where, args, err)
			}
			count, err := planWAPBBSListCount(legacy.TextFromString("select count(id) from wap_bbs where " + tc.source))
			if err != nil || count.query != "SELECT COUNT(`id`) FROM `wap_bbs` WHERE "+tc.predicate || !reflect.DeepEqual(count.args, tc.args) {
				t.Fatal("Count changed boolean structure", count, err)
			}
			page, err := planWAPBBSListPage(bbsSearchFalseTestPage(tc.source))
			wantArgs := append(append([]any(nil), tc.args...), int32(3), int32(3))
			if err != nil || !strings.Contains(page.query, " WHERE "+tc.predicate+" ORDER BY ") || !reflect.DeepEqual(page.args, wantArgs) {
				t.Fatal("Page changed boolean structure or parameter order", page, wantArgs, err)
			}
		})
	}
}

func TestBBSSearchFalseDoesNotBypassParameterConversionOrder(t *testing.T) {
	for _, tc := range []struct {
		name               string
		total, size, index int64
		parameter          string
	}{
		{"total-overflow", math.MaxInt32 + 1, 3, 1, "@TotalCount"},
		{"total-underflow", math.MinInt32 - 1, 3, 1, "@TotalCount"},
		{"size-overflow", 0, math.MaxInt32 + 1, 1, "@PageSize"},
		{"size-underflow", 0, math.MinInt32 - 1, 1, "@PageSize"},
		{"index-overflow", 0, 3, math.MaxInt32 + 1, "@PageIndex"},
		{"index-underflow", 0, 3, math.MinInt32 - 1, "@PageIndex"},
		{"total-first", math.MaxInt32 + 1, math.MaxInt32 + 1, math.MaxInt32 + 1, "@TotalCount"},
		{"size-before-index", 0, math.MaxInt32 + 1, math.MaxInt32 + 1, "@PageSize"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, invalidLaterStage := range []bool{false, true} {
				input := bbsSearchFalseTestPage("1=2")
				input.TotalCount, input.PageSize, input.PageIndex = tc.total, tc.size, tc.index
				if invalidLaterStage {
					input.Fields, input.OrderField = nil, nil
					input.Where = legacy.TextFromString("1=2 and book_pub='unproved'")
				}
				_, err := planWAPBBSListPage(input)
				var parameter *WAPBBSListParameterError
				if !errors.As(err, &parameter) || parameter.Parameter != tc.parameter || !errors.Is(err, legacy.ErrCLROverflow) {
					t.Fatal("false predicate must not precede SqlClient parameter conversion", invalidLaterStage, err)
				}
			}
		})
	}
}

func TestBBSSearchFalseDoesNotBypassSQLPageArithmetic(t *testing.T) {
	for _, tc := range []struct {
		name               string
		total, size, index int64
		number             int
	}{
		{"first-product-overflow", 1, math.MaxInt32, 2, 8115},
		{"first-minus-total-overflow", math.MinInt32, 1, 1, 8115},
		{"difference-before-negative-top", math.MaxInt32, -2, 1, 8115},
		{"last-window-overflow", -1, math.MinInt32, 0, 8115},
		{"negative-first", 0, -1, 1, 102},
		{"negative-last", -1, 0, 1, 102},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, invalidLaterStage := range []bool{false, true} {
				input := bbsSearchFalseTestPage("1=2")
				input.TotalCount, input.PageSize, input.PageIndex = tc.total, tc.size, tc.index
				if invalidLaterStage {
					input.Fields, input.OrderField = nil, nil
					input.Where = legacy.TextFromString("1=2 and")
				}
				_, err := planWAPBBSListPage(input)
				var native *WAPBBSListSQLError
				if !errors.As(err, &native) || native.Number != tc.number {
					t.Fatal("false predicate must not suppress original checked Int/TOP failure", invalidLaterStage, err)
				}
			}
		})
	}
}

func TestBBSSearchFalseDoesNotBypassProjectionOrOrder(t *testing.T) {
	for _, tc := range []struct {
		fields, order string
	}{
		{"book_title,hangbiaoshi", "id"},
		{"id,book_title", "id"},
		{"id,book_title", "hangbiaoshi"},
	} {
		for _, where := range []string{"1=2", "1=2 and book_pub='unproved'"} {
			input := bbsSearchFalseTestPage(where)
			input.Fields, input.OrderField = legacy.TextFromString(tc.fields), legacy.TextFromString(tc.order)
			_, err := planWAPBBSListPage(input)
			var native *WAPBBSListSQLError
			if !errors.As(err, &native) || native.Number != 207 {
				t.Fatal("missing derived order column must precede false/unsupported WHERE", tc, where, err)
			}
		}
	}
	for _, stage := range []string{"null-fields", "unknown-projection", "null-order", "unknown-order"} {
		input := bbsSearchFalseTestPage("1=2")
		input.TotalCount = 0
		switch stage {
		case "null-fields":
			input.Fields = nil
		case "unknown-projection":
			input.Fields = legacy.TextFromString("unknown_field,id,hangbiaoshi")
		case "null-order":
			input.OrderField = nil
		case "unknown-order":
			input.OrderField = legacy.TextFromString("unknown_order")
		}
		if _, err := planWAPBBSListPage(input); !errors.Is(err, ErrWAPBBSListStoragePending) {
			t.Fatal("zero Count/false predicate must not turn an unsupported page into NULL", stage, err)
		}
	}
}

func TestBBSSearchFalseRequiresCompleteWhereAndDoesNotGeneralizeConstants(t *testing.T) {
	for _, source := range []string{
		"1=1", "2=1", "1=3", "01=2", "1=02", "+1=2", "-1=2", "1=+2", "1=-2",
		"[1]=2", "'1'='2'", "1=2+0", "(1+0)=2", "1=2=3",
		"1=2 and book_pub='1000'", "book_pub='1000' and 1=2",
		"1=2 and book_title like '%x%'", "1=2 and book_author like '%x%'",
		"1=2 and CONTAINS(book_title,'x')", "1=2 and DATEDIFF(dd,book_date,GETDATE())=0",
		"1=2 and userid=9223372036854775808", "1=2 and userid=1+0",
		"1=2 and unknown_column=0", "1=2 and", "1=2 or", "and 1=2",
		"userid=1000 and (1=2", "1=2)", "(1=2))", "1=2 userid=1000",
		"1=2; select count(id) from wap_bbs",
	} {
		t.Run(source, func(t *testing.T) {
			if _, _, err := bbsListWhere(legacy.TextFromString(source)); !errors.Is(err, ErrWAPBBSListStoragePending) {
				t.Fatal("only the witnessed constant is implemented, without boolean short-circuit", err)
			}
			if _, err := planWAPBBSListCount(legacy.TextFromString("select count(id) from wap_bbs where " + source)); !errors.Is(err, ErrWAPBBSListStoragePending) {
				t.Fatal("Count must parse the entire command despite false prefix", err)
			}
			if _, err := planWAPBBSListPage(bbsSearchFalseTestPage(source)); !errors.Is(err, ErrWAPBBSListStoragePending) {
				t.Fatal("Page must parse the entire WHERE despite false prefix", err)
			}
		})
	}
}

func TestBBSSearchFalseRetainsPageVarcharBoundary(t *testing.T) {
	input := bbsSearchFalseTestPage("1=2" + strings.Repeat(" ", 998))
	if _, err := planWAPBBSListPage(input); !errors.Is(err, ErrWAPBBSListStoragePending) {
		t.Fatal("false predicate must not bypass the unproved varchar(1000) truncation boundary", err)
	}
	count, err := planWAPBBSListCount(legacy.TextFromString("select count(id) from wap_bbs where " + input.Where.String()))
	if err != nil || count.query != "SELECT COUNT(`id`) FROM `wap_bbs` WHERE 1=2" || len(count.args) != 0 {
		t.Fatal("Count CommandText must not acquire the procedure's parameter width", count, err)
	}
}

func TestBBSSearchFalseDoesNotBypassOriginalConnectionOpen(t *testing.T) {
	var connection *WAPBLLConnection
	if _, err := connection.QueryWAPBBSListCount(context.Background(), legacy.TextFromString("select count(id) from wap_bbs where 1=2")); !errors.Is(err, ErrWAPBBSListStoragePending) || !strings.Contains(err.Error(), "saved forum DAL provider") {
		t.Fatal("false Count must not return zero before original Open", err)
	}
	input := bbsSearchFalseTestPage("1=2")
	input.TotalCount = math.MaxInt32 + 1
	if dataset, err := connection.QueryWAPBBSListPage(context.Background(), input); dataset != nil || !errors.Is(err, ErrWAPBBSListStoragePending) || !strings.Contains(err.Error(), "saved forum DAL provider") {
		t.Fatal("false Page must not return NULL or convert parameters before original Open", dataset, err)
	}
}
