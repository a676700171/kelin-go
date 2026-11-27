package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/tools/sql80resources"
)

func referenceBookListDataInput() WAPBBSPageQuery {
	return WAPBBSPageQuery{
		Fields:     legacy.TextFromString("book_classid,classname,id,book_title,book_click,book_date,book_re,book_author,book_pub,book_top,book_good,topic,islock,ischeck,isVote,sendMoney,isdown,freeMoney,hangbiaoshi,redate"),
		OrderField: legacy.TextFromString("redate"), Where: legacy.TextFromString("userid=1000 and book_classid=7 and ischeck=0 and book_top=0"),
		TotalCount: 1, PageSize: 10, PageIndex: 1, OrderType: 1,
	}
}

func referenceBookListDataColumns(plan wapBBSListPlan) []string {
	columns := slices.Clone(plan.columns)
	if plan.view && slices.Contains(columns, "classname") {
		columns = append(columns, "__title_source_classid", "__title_missing_classname")
	}
	if plan.tie {
		columns = append(columns, "_bbs_tie_count")
	}
	return columns
}

func referenceBookListDataRow(plan wapBBSListPlan, id int64, win driver.Value) []driver.Value {
	var values []driver.Value
	for _, column := range referenceBookListDataColumns(plan) {
		var value driver.Value = "0"
		switch column {
		case "id":
			value = strconv.FormatInt(id, 10)
		case "book_classid", "__title_source_classid":
			value = "7"
		case "classname":
			value = "Board"
		case "book_title":
			value = "raw"
		case "book_date", "redate":
			value = "2001-01-02 03:04:00"
		case "book_click":
			value = "99"
		case "book_re":
			value = "5"
		case "book_author":
			value = "author"
		case "book_pub":
			value = "42"
		case "freerule":
			value = ""
		case "book_img":
			value = "bbs/upload/pic.jpg"
		case "marksixbetid":
			value = "9"
		case "marksixwin":
			value = win
		case "_bbs_tie_count":
			value = "1"
		}
		values = append(values, value)
	}
	return values
}

func referenceBookListDataQuery(mock sqlmock.Sqlmock, plan wapBBSListPlan) *sqlmock.ExpectedQuery {
	args := make([]driver.Value, len(plan.args))
	for i, value := range plan.args {
		args[i] = value
	}
	return mock.ExpectQuery(plan.query).WithArgs(args...)
}

func TestWAPReferenceBookListDataProjectionDoesNotExpandOldView(t *testing.T) {
	oldSource, _, err := titleTableSource("wap_bbs_view")
	if err != nil {
		t.Fatal(err)
	}
	newSource, err := referenceBookListViewSource()
	if err != nil {
		t.Fatal(err)
	}
	withoutExtra := strings.Replace(newSource, ",a.`book_img`,a.`MarkSixBetID`,a.`MarkSixWin`", "", 1)
	if withoutExtra != oldSource || strings.Contains(oldSource, "MarkSixWin") || strings.Contains(titleViewFields["wap_bbs_view"], "MarkSixWin") {
		t.Fatal("reference view changed old join/default/CAST fields", oldSource, newSource)
	}
	fields := legacy.TextFromString("id,hangbiaoshi")
	columns, projection, err := referenceBookListColumns(fields)
	if err != nil || !slices.Equal(columns, []string{"id", "hangbiaoshi", "book_img", "marksixbetid", "marksixwin"}) ||
		projection != "`id` AS `id`,`hangbiaoshi` AS `hangbiaoshi`,`book_img` AS `book_img`,`marksixbetid` AS `marksixbetid`,`marksixwin` AS `marksixwin`" {
		t.Fatal("reference extra projection order changed", columns, projection, err)
	}
	if _, _, err := bbsListColumns(legacy.TextFromString("id,MarkSixWin")); !errors.Is(err, ErrWAPBBSListStoragePending) {
		t.Fatal("old projection domain broadened", err)
	}
}

func TestWAPReferenceBookListDataPlansRetainOriginalWindowsAndPredicates(t *testing.T) {
	for _, className := range []bool{false, true} {
		for _, direction := range []int32{0, 1, -7} {
			input := WAPBBSPageQuery{Fields: legacy.TextFromString("id,book_title,hangbiaoshi"),
				OrderField: legacy.TextFromString("id"), Where: legacy.TextFromString("userid=1000 and ischeck=0"),
				TotalCount: 23, PageSize: 10, PageIndex: 3, OrderType: direction}
			if className {
				input.Fields = legacy.TextFromString("id,book_title,classname,hangbiaoshi")
			}
			before := input
			old, err := planWAPBBSListPageWithPubResource(input, bbsPubResourceSource{})
			if err != nil {
				t.Fatal(err)
			}
			plan, err := planWAPReferenceBookListPageWithPubResource(input, bbsPubResourceSource{})
			if err != nil || !reflect.DeepEqual(input, before) || !reflect.DeepEqual(plan.args, old.args) ||
				!reflect.DeepEqual(plan.classPage, old.classPage) || plan.tie != old.tie || plan.dateClock != old.dateClock || plan.pub != nil {
				t.Fatal("reference plan repaired pagination, order or caller state", input, plan, old, err)
			}
			oldSource, _, _ := titleTableSource("wap_bbs_view")
			newSource, _ := referenceBookListViewSource()
			withoutExtra := strings.Replace(plan.query, newSource, oldSource, 1)
			withoutExtra = strings.Replace(withoutExtra, ",`book_img` AS `book_img`,`marksixbetid` AS `marksixbetid`,`marksixwin` AS `marksixwin`", "", 1)
			if withoutExtra != old.query || !slices.Equal(plan.columns[:len(old.columns)], old.columns) || strings.Contains(plan.query, "OFFSET") {
				t.Fatal("old WHERE/order/3-TOP/tie SQL changed", plan.query, old.query)
			}
		}
	}
	where := "userid=1000 and book_classid=7 and ischeck=0 and book_top=1 or (userid=1000 and ischeck=0 and book_top=2)"
	old, err := planWAPBBSListTopWithPubResource(legacy.TextFromString("select "+wapBBSListTopColumns+" from wap_bbs where "+where+" order by book_top desc"), bbsPubResourceSource{})
	if err != nil {
		t.Fatal(err)
	}
	plan, err := planWAPReferenceBookListTopWithPubResource(legacy.TextFromString("select "+wapReferenceBookListTopColumns+" from wap_bbs where "+where+" order by book_top desc"), bbsPubResourceSource{})
	if err != nil || !reflect.DeepEqual(plan.args, old.args) || plan.view || plan.pub != nil ||
		strings.Replace(plan.query, ",`book_img` AS `book_img`,`marksixbetid` AS `marksixbetid`,`marksixwin` AS `marksixwin`", "", 1) != old.query {
		t.Fatal("pinned OR predicate/order expanded beyond side fields", plan, old, err)
	}
}

func TestWAPReferenceBookListDataRetainsParameterFailureOrder(t *testing.T) {
	for _, boundary := range []string{"total", "size", "window", "fields", "order", "where"} {
		input := referenceBookListDataInput()
		switch boundary {
		case "total":
			input.TotalCount, input.Fields = math.MaxInt32+1, nil
		case "size":
			input.PageSize, input.Fields = math.MaxInt32+1, nil
		case "window":
			input.TotalCount, input.PageSize, input.PageIndex, input.Fields = 1, math.MaxInt32, 2, nil
		case "fields":
			input.Fields = nil
		case "order":
			input.OrderField = nil
		case "where":
			input.Where = nil
		}
		_, oldErr := planWAPBBSListPageWithPubResource(input, bbsPubResourceSource{})
		_, err := planWAPReferenceBookListPageWithPubResource(input, bbsPubResourceSource{})
		if oldErr == nil || err == nil || reflect.TypeOf(err) != reflect.TypeOf(oldErr) || err.Error() != oldErr.Error() {
			t.Fatal("reference parameter/procedure failure changed", boundary, err, oldErr)
		}
	}
}

func TestWAPReferenceBookListDataCellsPreserveProviderTypesAndDBNull(t *testing.T) {
	for _, column := range []string{"book_img", "MarkSixBetID", "MarkSixWin"} {
		value, err := referenceBookListCell(column, sql.NullString{})
		if _, ok := value.(*auth.WAPCountDBNull); err != nil || !ok {
			t.Fatal("NULL was replaced with a synthetic integer", column, value, err)
		}
	}
	for _, number := range []string{"1", "0", "-1", "2", "2147483647", "-2147483648"} {
		value, err := referenceBookListCell("MarkSixWin", sql.NullString{String: number, Valid: true})
		boxed, ok := value.(*auth.WAPCounterInt32)
		if err != nil || !ok || strconv.FormatInt(int64(boxed.Value), 10) != number {
			t.Fatal("MarkSixWin original INT boxing changed", value, err)
		}
	}
	for _, number := range []string{"2147483648", "-2147483649", "01", "+1", "bad", ""} {
		if _, err := referenceBookListCell("marksixwin", sql.NullString{String: number, Valid: true}); !errors.Is(err, ErrWAPBBSListStoragePending) {
			t.Fatal("unqualified original INT storage accepted", number, err)
		}
	}
	bet, err := referenceBookListCell("MarkSixBetID", sql.NullString{String: "9223372036854775807", Valid: true})
	if value, ok := bet.(*auth.WAPCountInt64); err != nil || !ok || value.Value != math.MaxInt64 {
		t.Fatal("bet id BIGINT mapping changed", bet, err)
	}
	image, err := referenceBookListCell("book_img", sql.NullString{String: "\U0001f600/raw&path", Valid: true})
	if value, ok := image.(*auth.WAPCountString); err != nil || !ok || value.Value.String() != "\U0001f600/raw&path" {
		t.Fatal("raw image UTF-16 changed", image, err)
	}
	if _, err := referenceBookListCell("book_img", sql.NullString{String: string([]byte{0xff}), Valid: true}); !errors.Is(err, ErrWAPBBSListStoragePending) {
		t.Fatal("invalid image storage admitted", err)
	}
}

func TestWAPReferenceBookListDataSavedBLLLoadsEachListInOneQuery(t *testing.T) {
	for _, top := range []bool{false, true} {
		for _, win := range []driver.Value{"1", nil, "-2"} {
			db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
			if err != nil {
				t.Fatal(err)
			}
			input := referenceBookListDataInput()
			var plan wapBBSListPlan
			where := legacy.TextFromString("userid=1000 and book_top=1")
			if top {
				plan, err = planWAPReferenceBookListTopWithPubResource(legacy.TextFromString("select "+wapReferenceBookListTopColumns+" from wap_bbs where "+where.String()+" order by book_top desc"), bbsPubResourceSource{})
			} else {
				plan, err = planWAPReferenceBookListPageWithPubResource(input, bbsPubResourceSource{})
			}
			if err != nil {
				t.Fatal(err)
			}
			referenceBookListDataQuery(mock, plan).WillReturnRows(sqlmock.NewRows(referenceBookListDataColumns(plan)).AddRow(referenceBookListDataRow(plan, 499, win)...)).RowsWillBeClosed()
			provider := &WAPBLLConnection{CommandDB: db}
			runtime := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) { return provider, nil }}
			b, err := runtime.NewBBSListBLL(context.Background(), legacy.TextFromString("saved"))
			if err != nil {
				t.Fatal(err)
			}
			runtime.Resolve = func(legacy.Text) (*WAPBLLConnection, error) { return &WAPBLLConnection{}, nil }
			if _, err := runtime.NewBBSListBLL(context.Background(), legacy.TextFromString("later")); err != nil {
				t.Fatal(err)
			}
			var list *auth.WAPBBSList
			if top {
				list, err = b.GetReferenceListVoTop(where)
			} else {
				list, err = b.GetReferenceListVo(input.PageSize, input.PageIndex, input.Where, input.Fields, input.OrderField, input.TotalCount, input.OrderType)
			}
			if err != nil || list == nil || len(list.Rows) != 1 || list.Rows[0].ID != 499 || list.Rows[0].BookPub.String() != "42" || list.Rows[0].BookRe != 5 {
				t.Fatal("reference list changed saved provider/core rows", top, err, list)
			}
			data, err := auth.ReadWAPReferenceBookListData(list, list.Rows[0])
			wantWin := int64(0)
			if win != nil {
				wantWin, _ = strconv.ParseInt(win.(string), 10, 64)
			}
			if err != nil || data == nil || data.BookImg.String() != "bbs/upload/pic.jpg" || data.MarkSixBetID != 9 || data.MarkSixWin != wantWin {
				t.Fatal("same-query sidecar missing or defaulted", top, data, err)
			}
			copy := *list.Rows[0]
			if _, err := auth.ReadWAPReferenceBookListData(list, &copy); !errors.Is(err, auth.ErrWAPBookListPending) {
				t.Fatal("sidecar matched id instead of exact row object", err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal("unexpected count/side queries", err)
			}
			mock.ExpectClose()
			if err := db.Close(); err != nil {
				t.Fatal(err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal("saved mock provider did not close", err)
			}
		}
	}
}

func TestWAPReferenceBookListDataQueryRejectsTieProjectionAndSQLFailure(t *testing.T) {
	for _, boundary := range []string{"tie", "projection", "cast", "missing-table", "query-error"} {
		conn, mock := pubCandidateTestMock(t)
		plan, err := planWAPReferenceBookListPageWithPubResource(referenceBookListDataInput(), bbsPubResourceSource{})
		if err != nil {
			t.Fatal(err)
		}
		names, values := referenceBookListDataColumns(plan), referenceBookListDataRow(plan, 499, "1")
		query := referenceBookListDataQuery(mock, plan)
		want := ErrWAPBBSListStoragePending
		switch boundary {
		case "tie":
			values[len(values)-1] = "2"
			query.WillReturnRows(sqlmock.NewRows(names).AddRow(values...)).RowsWillBeClosed()
		case "projection":
			names[len(plan.columns)-1] = "not_marksixwin"
			query.WillReturnRows(sqlmock.NewRows(names).AddRow(values...)).RowsWillBeClosed()
		case "cast":
			values[len(plan.columns)] = "10000000000000000"
			query.WillReturnRows(sqlmock.NewRows(names).AddRow(values...)).RowsWillBeClosed()
		case "missing-table":
			query.WillReturnError(&mysql.MySQLError{Number: 1146, Message: "fixture"})
		case "query-error":
			want = errors.New("saved query failed")
			query.WillReturnError(want)
		}
		data, err := queryWAPBBSListDataset(context.Background(), conn, plan)
		if boundary == "cast" {
			var originalSQL *WAPBBSListSQLError
			if data != nil || !errors.As(err, &originalSQL) || originalSQL.Number != 8115 {
				t.Fatal("reference changed original classname CAST16 SQL overflow", data, err)
			}
		} else if data != nil || !errors.Is(err, want) {
			t.Fatal("reference dataset repaired unqualified source", boundary, data, err)
		}
	}
}

func TestWAPReferenceBookListDataPubPathUsesSameTypedCellAdapter(t *testing.T) {
	bundle, err := sql80resources.OriginalBundle()
	if err != nil {
		t.Fatal("required embedded pub resource", err)
	}
	input := WAPBBSPageQuery{Fields: legacy.TextFromString("id,hangbiaoshi"), OrderField: legacy.TextFromString("id"),
		Where: legacy.TextFromString("book_pub='12'"), TotalCount: 2, PageSize: 2, PageIndex: 1}
	before := input
	plan, err := planWAPReferenceBookListPageWithPubResource(input, bbsPubResourceSource{bundle: bundle})
	if err != nil || plan.pub == nil || !reflect.DeepEqual(input, before) || plan.pub.first != 2 || plan.pub.last != 2 {
		t.Fatal("reference pub evaluation or original window changed", plan, err)
	}
	names, _, err := bbsPubCandidateNames(plan, false)
	if err != nil {
		t.Fatal(err)
	}
	conn, mock := pubCandidateTestMock(t)
	rows := sqlmock.NewRows(names).
		AddRow("1", "0", "image-1", "9", "1", "12", "1", "0").
		AddRow("2", "0", "image-2", "9", "2147483648", "13", "2", "0").
		AddRow("3", "0", "image-3", "-9", "-2", "12", "3", "0")
	referenceBookListDataQuery(mock, plan).WillReturnRows(rows).RowsWillBeClosed()
	data, err := queryWAPBBSListDataset(context.Background(), conn, plan)
	if err != nil || !slices.Equal(pubCandidateTestIDs(t, data), []int64{1, 3}) {
		t.Fatal("reference extras bypassed pub filter/window", data, err)
	}
	for i, row := range data.Tables.Values[0].Rows.Values {
		win, ok := row.Cells["marksixwin"].(*auth.WAPCounterInt32)
		wantWin := int32(1)
		if i == 1 {
			wantWin = -2
		}
		if !ok || win.Value != wantWin {
			t.Fatal("pub path ignored plan.cell INT32 boxing", row)
		}
		if image, ok := row.Cells["book_img"].(*auth.WAPCountString); !ok || image.Value.String() != "image-"+strconv.FormatInt([]int64{1, 3}[i], 10) {
			t.Fatal("pub path used old numeric image mapper", row)
		}
	}
}

func TestWAPReferenceBookListDataSavedOpenFailureStillPrecedesPlanning(t *testing.T) {
	db, err := sql.Open("mysql", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	b := &WAPBBSListBLL{ctx: context.Background(), dal: &wapBBSListDAL{connection: &WAPBLLConnection{CommandDB: db}}}
	for _, run := range []func() error{
		func() error { _, err := b.GetReferenceListVo(1<<40, 1, nil, nil, nil, 1<<40, 1); return err },
		func() error { _, err := b.GetReferenceListVoTop(nil); return err },
	} {
		if err := run(); err == nil || err.Error() != "sql: database is closed" {
			t.Fatal("reference planning preceded saved Open", err)
		}
	}
}
