package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func bbsReTestInput() WAPBBSPageQuery {
	return WAPBBSPageQuery{
		Fields: legacy.TextFromString(WAPBBSReColumns), OrderField: legacy.TextFromString("book_re"),
		Where: legacy.TextFromString(" ischeck=0 and userid=1000"), TotalCount: 4, PageSize: 2, PageIndex: 2, OrderType: 1,
	}
}

func TestBBSReSourcePredicatesKeepScopeAndOldParser(t *testing.T) {
	for _, test := range []struct {
		source string
		args   []any
	}{
		{" ischeck=0 and userid=1000", []any{"1000"}},
		{"  ischeck=0 and userid=1000 and   book_classid in (select classid from [class] where childid=879 union select 879) ", []any{"1000", "879", "879"}},
		{"ischeck=0 and userid=+001000 and book_classid in (select classid from [class] where childid=-2 union select -2)", []any{"1000", "-2", "-2"}},
	} {
		where, args, err := bbsReWhere(legacy.TextFromString(test.source))
		if err != nil || !reflect.DeepEqual(args, test.args) || !strings.HasPrefix(where, " WHERE `ischeck`=0 AND `userid`=CAST(? AS DECIMAL(38,0))") || strings.Contains(where, "book_re") {
			t.Fatal(where, args, err)
		}
		if len(args) == 3 && !strings.HasSuffix(where, " AND `book_classid` IN (SELECT `classid` FROM `class` WHERE `childid`=CAST(? AS DECIMAL(38,0)) UNION SELECT CAST(? AS DECIMAL(38,0)))") {
			t.Fatal("child scope must not gain a site predicate", where)
		}
	}
	for _, source := range []string{
		"", "ischeck=1 and userid=1000", "ischeck=0 and userid=1000 and book_re>0",
		"ischeck=0 and userid=1000 or userid=2000", "ischeck=0 and userid=1000; delete from wap_bbs",
		"ischeck=0 and userid=1000 and book_classid in (select classid from [class] where childid=1 union select '1')",
	} {
		if _, _, err := bbsReWhere(legacy.TextFromString(source)); !errors.Is(err, ErrWAPBBSListStoragePending) {
			t.Fatal("unmapped reply-list predicate admitted", source, err)
		}
	}
	if _, _, err := bbsListWhere(legacy.TextFromString("book_classid in (select classid from [class] where childid=1 union select 1)")); !errors.Is(err, ErrWAPBBSListStoragePending) {
		t.Fatal("original quoted UNION domain was expanded", err)
	}
	if _, _, err := bbsListColumns(legacy.TextFromString(WAPBBSReColumns)); !errors.Is(err, ErrWAPBBSListStoragePending) {
		t.Fatal("original projection domain was expanded", err)
	}
}

func TestBBSReSourcePlanUsesReplyRankAndNativeWindow(t *testing.T) {
	for _, direction := range []int32{0, 1, 2, -7} {
		input := bbsReTestInput()
		input.OrderType = direction
		plan, err := planWAPBBSRePage(input)
		if err != nil || len(plan.columns) != 24 || !plan.view || plan.tie || plan.cell == nil || plan.pub != nil || plan.dateClock || plan.classPage == nil || plan.classPage.first != 4 || plan.classPage.last != 2 || !reflect.DeepEqual(plan.args, []any{"1000", int32(4)}) {
			t.Fatal(plan, err)
		}
		order := "ASC"
		if direction != 0 {
			order = "DESC"
		}
		for _, fragment := range []string{
			"LEFT JOIN `class` b ON a.`book_classid`=b.`classid`",
			"IFNULL(a.`ischeck`,0) AS `ischeck`", "a.`suport`", "a.`oppose`", "a.`book_img`", "a.`marksixbetid`", "a.`marksixwin`",
			"CAST(a.`book_classid` AS CHAR)", "`__title_source_classid`", "`__title_missing_classname`",
		} {
			if !strings.Contains(plan.query, fragment) {
				t.Fatal("missing source expression or cast witness", fragment, plan.query)
			}
		}
		if strings.Contains(plan.query, "OFFSET") || strings.Contains(plan.query, "_bbs_tie_count") || strings.Contains(plan.query, "`id` DESC") || strings.Count(plan.query, "ORDER BY") != 1 || !strings.HasSuffix(plan.query, "ORDER BY `book_re` "+order+",`hangbiaoshi` ASC LIMIT ?") {
			t.Fatal("reply rank changed", plan.query)
		}
	}
}

func TestBBSRePlanParameterFailuresAndStaleTotals(t *testing.T) {
	for _, name := range []string{"@TotalCount", "@PageSize", "@PageIndex"} {
		input := bbsReTestInput()
		input.Fields = nil
		switch name {
		case "@TotalCount":
			input.TotalCount = math.MaxInt32 + 1
		case "@PageSize":
			input.PageSize = math.MinInt32 - 1
		case "@PageIndex":
			input.PageIndex = math.MaxInt32 + 1
		}
		_, err := planWAPBBSRePage(input)
		var parameter *WAPBBSListParameterError
		if !errors.As(err, &parameter) || parameter.Parameter != name || !errors.Is(err, legacy.ErrCLROverflow) {
			t.Fatal("parameter conversion must precede projection", name, err)
		}
	}
	for _, test := range []struct{ total, size, page, first, last, limit int32 }{
		{0, 10, 0, 0, 10, 0}, {23, 10, 3, 30, 3, 30}, {40, 10, 3, 30, 10, 30}, {20, 10, 3, 30, 0, 0},
	} {
		input := bbsReTestInput()
		input.TotalCount, input.PageSize, input.PageIndex = int64(test.total), int64(test.size), int64(test.page)
		plan, err := planWAPBBSRePage(input)
		if err != nil || plan.classPage.first != test.first || plan.classPage.last != test.last || plan.args[1] != test.limit {
			t.Fatal("caller total was repaired or window changed", test, plan, err)
		}
	}
	input := bbsReTestInput()
	input.OrderField = legacy.TextFromString("book_click")
	if _, err := planWAPBBSRePage(input); !errors.Is(err, ErrWAPBBSListStoragePending) {
		t.Fatal("re must not silently become hot", err)
	}
}

func TestBBSReCellKeepsRestoredColumnWidths(t *testing.T) {
	for _, column := range []string{"book_img", "marksixbetid", "marksixwin"} {
		value, err := bbsReCell(column, sql.NullString{})
		if _, ok := value.(*auth.WAPCountDBNull); !ok || err != nil {
			t.Fatal("NULL was replaced", column, value, err)
		}
	}
	v, err := bbsReCell("book_img", sql.NullString{String: "bbs/a.jpg", Valid: true})
	if s, ok := v.(*auth.WAPCountString); !ok || err != nil || s.Value.String() != "bbs/a.jpg" {
		t.Fatal(v, err)
	}
	v, err = bbsReCell("marksixwin", sql.NullString{String: "2147483647", Valid: true})
	if n, ok := v.(*auth.WAPCounterInt32); !ok || err != nil || n.Value != math.MaxInt32 {
		t.Fatal(v, err)
	}
	for _, value := range []string{"2147483648", "-2147483649", "01"} {
		if _, err := bbsReCell("marksixwin", sql.NullString{String: value, Valid: true}); !errors.Is(err, ErrWAPBBSListStoragePending) {
			t.Fatal(value, err)
		}
	}
	if _, err := bbsListCell("book_img", sql.NullString{String: "bbs/a.jpg", Valid: true}); !errors.Is(err, ErrWAPBBSListStoragePending) {
		t.Fatal("default mapper unexpectedly admits new image projection", err)
	}
}

func bbsReTestRows(plan wapBBSListPlan, tie int64, classID int64) *sqlmock.Rows {
	names := append(slices.Clone(plan.columns), "__title_source_classid", "__title_missing_classname")
	if plan.tie {
		names = append(names, "_bbs_tie_count")
	}
	rows := sqlmock.NewRows(names)
	for i := int64(1); i <= 4; i++ {
		values := make([]driver.Value, len(names))
		for j, name := range names {
			values[j] = int64(0)
			switch name {
			case "id":
				values[j] = i
			case "book_title":
				values[j] = "[img]face/a.gif[/img]"
			case "classname", "book_author":
				values[j] = "test"
			case "book_pub":
				values[j] = " "
			case "book_img":
				values[j] = "bbs/a.jpg"
			case "book_date":
				values[j] = "2026-11-08 10:20:00"
			case "__title_source_classid":
				values[j] = classID
			case "_bbs_tie_count":
				values[j] = tie
			}
		}
		rows.AddRow(values...)
	}
	return rows
}

// Controlled SQL transport covers the public BLL/query/mapper composition,
// not native SQL Server or live MySQL ordering equivalence.
func TestBBSReBLLPublicMappingAndFailureBoundaries(t *testing.T) {
	for _, scenario := range []string{"mapped", "tie", "cast"} {
		t.Run(scenario, func(t *testing.T) {
			db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			runtime := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) { return &WAPBLLConnection{CommandDB: db}, nil }}
			bll, err := runtime.NewBBSReBLL(context.Background(), legacy.TextFromString("saved"))
			if err != nil {
				t.Fatal(err)
			}
			input := bbsReTestInput()
			plan, err := planWAPBBSRePage(input)
			if err != nil {
				t.Fatal(err)
			}
			tie, cid := int64(1), int64(879)
			if scenario == "tie" {
				tie = 2
			}
			if scenario == "cast" {
				cid = 10000000000000000
			}
			mock.ExpectQuery(plan.query).WithArgs("1000", int32(4)).WillReturnRows(bbsReTestRows(plan, tie, cid)).RowsWillBeClosed()
			list, err := bll.GetListVo(input.PageSize, input.PageIndex, input.Where, input.Fields, input.OrderField, input.TotalCount, input.OrderType)
			switch scenario {
			case "mapped", "tie":
				if err != nil || len(list) != 2 || list[0].ID != 3 || list[1].ID != 4 || list[0].BookImg.String() != "bbs/a.jpg" || list[0].BookTitle.String() != "[img]/bbs/face/a.gif[/img]" || list[0].BookPub.String() != "0" {
					t.Fatal(list, err)
				}
			case "cast":
				var native *WAPBBSListSQLError
				if list != nil || !errors.As(err, &native) || native.Number != 8115 {
					t.Fatal(list, err)
				}
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestBBSReTieApprovalKeepsOriginalListGuard(t *testing.T) {
	input := bbsReTestInput()
	input.Fields = legacy.TextFromString("id,book_title,classname,book_click,hangbiaoshi")
	input.OrderField = legacy.TextFromString("book_click")
	plan, err := planWAPBBSListPage(input)
	if err != nil || !plan.tie || !strings.Contains(plan.query, "COUNT(*) OVER (PARTITION BY `book_click`,`hangbiaoshi`)") {
		t.Fatal("re approval expanded the original hot-list profile", plan, err)
	}
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectQuery(plan.query).WithArgs("0", "1000", int32(4)).WillReturnRows(bbsReTestRows(plan, 2, 879)).RowsWillBeClosed()
	c := &WAPBLLConnection{CommandDB: db}
	if rows, err := c.QueryWAPBBSListPage(context.Background(), input); rows != nil || !errors.Is(err, ErrWAPBBSListStoragePending) || !strings.Contains(err.Error(), "complete native ordering tie") {
		t.Fatal("original tie rejection was weakened", rows, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestBBSReCountBaseAndSavedOpenOrdering(t *testing.T) {
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	b := &WAPBBSReBLL{base: &WAPBBSListBLL{dal: &wapBBSListDAL{connection: &WAPBLLConnection{CommandDB: db}}, ctx: context.Background()}}
	where := legacy.TextFromString("ischeck=0 and userid=1000")
	mock.ExpectQuery("SELECT COUNT(`id`) FROM `wap_bbs` WHERE `ischeck`=0 AND `userid`=CAST(? AS DECIMAL(38,0))").WithArgs("1000").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(41)).RowsWillBeClosed()
	if count, err := b.GetListCount(where); err != nil || count != 41 {
		t.Fatal(count, err)
	}
	mock.ExpectClose()
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := b.GetListCount(nil); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("Trim must precede Open", err)
	}
	if _, err := b.GetListVo(1<<40, 1, nil, nil, nil, 1<<40, 1); err == nil || err.Error() != "sql: database is closed" {
		t.Fatal("Open must precede parameter binding", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
