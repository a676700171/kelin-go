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
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func bbsAdminListInput() WAPBBSPageQuery {
	return WAPBBSPageQuery{
		Fields: legacy.TextFromString("*"), OrderField: legacy.TextFromString("id"),
		Where:      legacy.TextFromString(" userid=1000 and   book_classid=23 "),
		TotalCount: 23, PageSize: 10, PageIndex: 3, OrderType: 1,
	}
}

func bbsAdminListTestColumns() []string {
	return strings.Split("id,userid,book_classid,book_title,book_author,book_pub,book_content,book_good,book_top,book_re,book_click,book_date,topic,sysid,islock,ischeck,redate,hangbiaoshi,isvote,isdown,sendmoney,classname,freemoney,freeleftmoney,freerule,__title_source_classid,__title_missing_classname,_bbs_tie_count", ",")
}

func bbsAdminListTestRow(id int64) []driver.Value {
	return []driver.Value{
		id, int64(1000), int64(23), "title", "author", "pub", "content",
		int64(3), int64(4), int64(5), int64(6), "2026-01-02 03:04:00",
		int64(7), int64(8), int64(9), int64(10), "2026-01-03 04:05:06.003",
		int64(11), int64(12), int64(13), int64(14), "class", int64(15), int64(16), "rule",
		int64(23), int64(0), int64(1),
	}
}

func bbsAdminListMock(t *testing.T) (*WAPBLLConnection, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		db.Close()
	})
	return &WAPBLLConnection{CommandDB: db}, mock
}

func bbsAdminListExpectQuery(t *testing.T, mock sqlmock.Sqlmock, input WAPBBSPageQuery) *sqlmock.ExpectedQuery {
	t.Helper()
	plan, err := planWAPBBSAdminListPage(input)
	if err != nil {
		t.Fatal(err)
	}
	args := make([]driver.Value, len(plan.args))
	for i, arg := range plan.args {
		args[i] = arg
	}
	return mock.ExpectQuery(plan.query).WithArgs(args...)
}

func TestWAPBBSAdminListPlanFullViewAndRawStar(t *testing.T) {
	input := bbsAdminListInput()
	before := slices.Clone(input.Fields)
	plan, err := planWAPBBSAdminListPage(input)
	if err != nil || !plan.view || !plan.tie || plan.dateClock || len(plan.columns) != 25 || !slices.Equal(plan.columns, bbsAdminListTestColumns()[:25]) {
		t.Fatal("full recovered view was not retained", plan, err)
	}
	if !slices.Equal(input.Fields, before) || input.Fields.String() != "*" || len(wapBBSAdminListColumns) != 228 {
		t.Fatal("raw parameter was replaced by expanded projection", input.Fields)
	}
	for _, part := range []string{
		"`book_content` AS `book_content`", "`freeleftmoney` AS `freeleftmoney`", "`freerule` AS `freerule`",
		"IFNULL(a.`topic`,0)", "IFNULL(a.`islock`,0)", "IFNULL(a.`isCheck`,0)",
		"IFNULL(a.`isVote`,0)", "IFNULL(a.`isdown`,0)", "IFNULL(a.`sendMoney`,0)",
		"IFNULL(b.`classname`,CONCAT('\u5df2\u5220\u9664ID=',CAST(a.`book_classid` AS CHAR)))",
		"LEFT JOIN `class` b ON a.`book_classid`=b.`classid`",
		"`__title_source_classid`,`__title_missing_classname`",
		"COUNT(*) OVER (PARTITION BY `id`,`hangbiaoshi`) AS `_bbs_tie_count`",
		"WHERE `userid`=CAST(? AS DECIMAL(38,0)) AND `book_classid`=CAST(? AS DECIMAL(38,0))",
		"ORDER BY `id` DESC,`hangbiaoshi` ASC LIMIT ?) AS `_bbs_first` ORDER BY `id` ASC,`hangbiaoshi` DESC LIMIT ?",
	} {
		if !strings.Contains(plan.query, part) {
			t.Errorf("missing original view/procedure component %q", part)
		}
	}
	if strings.Contains(plan.query, "OFFSET") || strings.Contains(plan.query, "b.`userid`") || strings.Contains(plan.query, "`whylock`") || !strings.HasSuffix(plan.query, "ORDER BY `id` DESC,`hangbiaoshi` ASC") || !reflect.DeepEqual(plan.args, []any{"1000", "23", int32(30), int32(3)}) {
		t.Fatal("paging total, projection or class join was repaired", plan)
	}
}

func TestWAPBBSAdminListPlanNumericDomain(t *testing.T) {
	for _, tc := range []struct {
		where string
		args  []any
	}{
		{" userid=1000", []any{"1000"}},
		{" userid=+001000 and   book_classid=-00023 ", []any{"1000", "-23"}},
		{"\tuserid = -9223372036854775808\r\nAND book_classid = +9223372036854775807\t", []any{"-9223372036854775808", "9223372036854775807"}},
		{"userid=0 and book_classid=-0", []any{"0", "0"}},
		{"userid=1000and book_classid=23", []any{"1000", "23"}},
	} {
		t.Run(tc.where, func(t *testing.T) {
			input := bbsAdminListInput()
			input.Where = legacy.TextFromString(tc.where)
			plan, err := planWAPBBSAdminListPage(input)
			if err != nil || !reflect.DeepEqual(plan.args, append(tc.args, int32(30), int32(3))) {
				t.Fatal("numeric spelling or class range was restricted", plan, err)
			}
		})
	}
}

func TestWAPBBSAdminListPlanUnverifiedDomainsStayPending(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(*WAPBBSPageQuery)
	}{
		{"null-fields", func(q *WAPBBSPageQuery) { q.Fields = nil }},
		{"reduced-fields", func(q *WAPBBSPageQuery) { q.Fields = legacy.TextFromString("id,classname") }},
		{"expanded-fields", func(q *WAPBBSPageQuery) { q.Fields = legacy.TextFromString(wapBBSAdminListColumns) }},
		{"oversized-fields", func(q *WAPBBSPageQuery) { q.Fields = legacy.TextFromString("*" + strings.Repeat(" ", 255)) }},
		{"other-order", func(q *WAPBBSPageQuery) { q.OrderField = legacy.TextFromString("book_click") }},
		{"null-order", func(q *WAPBBSPageQuery) { q.OrderField = nil }},
		{"ascending", func(q *WAPBBSPageQuery) { q.OrderType = 0 }},
		{"other-direction", func(q *WAPBBSPageQuery) { q.OrderType = 2 }},
		{"null-where", func(q *WAPBBSPageQuery) { q.Where = nil }},
		{"blank-where", func(q *WAPBBSPageQuery) { q.Where = legacy.TextFromString(" ") }},
		{"title-like", func(q *WAPBBSPageQuery) { q.Where = legacy.TextFromString("userid=1000 and book_title like '%x%'") }},
		{"extra-ischeck", func(q *WAPBBSPageQuery) { q.Where = legacy.TextFromString("userid=1000 and ischeck=0") }},
		{"or-expression", func(q *WAPBBSPageQuery) { q.Where = legacy.TextFromString("userid=1000 or userid=2") }},
		{"overflow-literal", func(q *WAPBBSPageQuery) { q.Where = legacy.TextFromString("userid=9223372036854775808") }},
		{"varchar-truncation", func(q *WAPBBSPageQuery) { q.Where = legacy.TextFromString("userid=1000" + strings.Repeat(" ", 990)) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := bbsAdminListInput()
			tc.edit(&input)
			if _, err := planWAPBBSAdminListPage(input); !errors.Is(err, ErrWAPBBSListStoragePending) {
				t.Fatal("unverified domain was accepted or invented an original error", err)
			}
		})
	}
	if _, _, err := bbsListColumns(legacy.TextFromString("*")); !errors.Is(err, ErrWAPBBSListStoragePending) {
		t.Fatal("shared projection parser was broadened", err)
	}
}

func TestWAPBBSAdminListPlanFailureOrderAndWindows(t *testing.T) {
	for _, tc := range []struct {
		name               string
		total, size, index int64
		parameter          string
		number             int
	}{
		{"total-before-size", 1 << 40, 1 << 40, 1 << 40, "@TotalCount", 0},
		{"size-before-index", 1, 1 << 40, 1 << 40, "@PageSize", 0},
		{"index", 1, 1, 1 << 40, "@PageIndex", 0},
		{"product-overflow", 1, math.MaxInt32, 2, "", 8115},
		{"difference-overflow", math.MinInt32, 1, 1, "", 8115},
		{"negative-top", 1, -1, 1, "", 102},
		{"negative-last", 0, 10, 2, "", 102},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := WAPBBSPageQuery{TotalCount: tc.total, PageSize: tc.size, PageIndex: tc.index}
			_, err := planWAPBBSAdminListPage(input)
			var parameter *WAPBBSListParameterError
			var native *WAPBBSListSQLError
			if tc.parameter != "" {
				if !errors.As(err, &parameter) || parameter.Parameter != tc.parameter || !errors.Is(err, legacy.ErrCLROverflow) {
					t.Fatal("projection error displaced parameter conversion", err)
				}
			} else if !errors.As(err, &native) || native.Number != tc.number {
				t.Fatal("projection error displaced proc arithmetic", err)
			}
		})
	}
	for _, tc := range []struct{ total, size, index, first, last int64 }{
		{23, 10, 3, 30, 3}, {999, 10, 3, 30, 10}, {0, 10, 1, 10, 0}, {0, 0, 1, 0, 0},
	} {
		input := bbsAdminListInput()
		input.TotalCount, input.PageSize, input.PageIndex = tc.total, tc.size, tc.index
		plan, err := planWAPBBSAdminListPage(input)
		if err != nil || !reflect.DeepEqual(plan.args[2:], []any{int32(tc.first), int32(tc.last)}) {
			t.Fatal("stale/zero caller total was repaired", plan, err)
		}
	}
	input := bbsAdminListInput()
	input.Fields, input.Where = nil, nil
	if _, err := planWAPBBSAdminListPage(input); err == nil || !strings.Contains(err.Error(), "star projection") {
		t.Fatal("predicate preceded projection", err)
	}
}

// sqlmock checks reader ownership, typed data and failure order, not SQL Server
// or MySQL execution parity. The candidate remains gated after these tests.
func TestWAPBBSAdminListCandidateFullDatasetAndOriginalMapper(t *testing.T) {
	connection, mock := bbsAdminListMock(t)
	input := bbsAdminListInput()
	rows := sqlmock.NewRows(bbsAdminListTestColumns()).AddRow(bbsAdminListTestRow(99)...).AddRow(bbsAdminListTestRow(98)...)
	bbsAdminListExpectQuery(t, mock, input).WillReturnRows(rows).RowsWillBeClosed()
	dataset, err := connection.QueryWAPBBSAdminListPageCandidate(context.Background(), input)
	if err != nil || dataset == nil || dataset.Tables == nil || len(dataset.Tables.Values) != 1 || len(dataset.Tables.Values[0].Rows.Values) != 2 {
		t.Fatal("whole dataset was not filled", dataset, err)
	}
	cells := dataset.Tables.Values[0].Rows.Values[0].Cells
	if len(cells) != 25 {
		t.Fatal("witnesses leaked or unused view fields disappeared", len(cells))
	}
	for i, column := range bbsAdminListTestColumns()[:25] {
		var expected any
		switch column {
		case "book_title", "book_author", "book_pub", "book_content", "classname", "freerule":
			expected = &auth.WAPCountString{Value: legacy.TextFromString(bbsAdminListTestRow(99)[i].(string))}
		case "book_good", "book_top", "hangbiaoshi", "isvote", "sendmoney":
			expected = &auth.WAPCounterInt32{Value: int32(bbsAdminListTestRow(99)[i].(int64))}
		case "islock", "ischeck", "isdown":
			expected = &auth.WAPBBSListInt16{Value: int16(bbsAdminListTestRow(99)[i].(int64))}
		case "book_date", "redate":
			d, parseErr := time.Parse("2006-01-02 15:04:05.999999", bbsAdminListTestRow(99)[i].(string))
			if parseErr != nil {
				t.Fatal(parseErr)
			}
			expected = &auth.WAPCounterDateTime{Value: legacy.CLRDateTimeValue{Ticks: (d.Unix()+62135596800)*10000000 + int64(d.Nanosecond()/100)}}
		default:
			expected = &auth.WAPCountInt64{Value: bbsAdminListTestRow(99)[i].(int64)}
		}
		if !reflect.DeepEqual(cells[column], expected) {
			t.Errorf("%s: got %#v, want %#v", column, cells[column], expected)
		}
	}
	models, err := auth.MapWAPBBSList(dataset)
	if err != nil || len(models) != 2 || models[0].ID != 99 || models[1].ID != 98 || models[0].BookClassID != 23 || models[0].BookTitle.String() != "title" || models[0].ClassName.String() != "class" || models[0].FreeMoney != 15 {
		t.Fatal("original list mapper result changed", models, err)
	}
	if models[0].UserID != 0 || models[0].BookContent != nil || models[0].SysID != 0 || models[0].HangBiaoShi != 0 || models[0].FreeLeftMoney != 0 || models[0].FreeRule != nil || models[0].ReDate.Ticks != 0 {
		t.Fatal("full dataset was mistaken for GetModel assignments", models[0])
	}
	bll := &WAPBBSListBLL{dal: &wapBBSListDAL{connection: connection}, ctx: context.Background()}
	bbsAdminListExpectQuery(t, mock, input).WillReturnRows(sqlmock.NewRows(bbsAdminListTestColumns()).AddRow(bbsAdminListTestRow(99)...).AddRow(bbsAdminListTestRow(98)...)).RowsWillBeClosed()
	fromBLL, err := bll.GetAdminListVoCandidate(input.PageSize, input.PageIndex, input.Where, input.Fields, input.OrderField, input.TotalCount, input.OrderType)
	if err != nil || !reflect.DeepEqual(fromBLL, models) {
		t.Fatal("candidate BLL did not use the retained full-list mapper", fromBLL, err)
	}
}

func TestWAPBBSAdminListCandidateDBNullAndViewDefaults(t *testing.T) {
	connection, mock := bbsAdminListMock(t)
	input := bbsAdminListInput()
	values := bbsAdminListTestRow(99)
	for _, i := range []int{3, 4, 5, 6, 13, 16, 22, 23, 24} {
		values[i] = nil
	}
	for _, i := range []int{12, 14, 15, 18, 19, 20} {
		values[i] = int64(0)
	}
	values[21], values[26] = "\u5df2\u5220\u9664ID=23", int64(1)
	bbsAdminListExpectQuery(t, mock, input).WillReturnRows(sqlmock.NewRows(bbsAdminListTestColumns()).AddRow(values...)).RowsWillBeClosed()
	dataset, err := connection.QueryWAPBBSAdminListPageCandidate(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	cells := dataset.Tables.Values[0].Rows.Values[0].Cells
	for _, name := range []string{"book_title", "book_author", "book_pub", "book_content", "sysid", "redate", "freemoney", "freeleftmoney", "freerule"} {
		if _, ok := cells[name].(*auth.WAPCountDBNull); !ok {
			t.Error("SQL NULL did not preserve boxed DBNull", name, cells[name])
		}
	}
	models, err := auth.MapWAPBBSList(dataset)
	if err != nil || len(models) != 1 || models[0].ClassName.String() != "\u5df2\u5220\u9664ID=23" || models[0].BookTitle == nil || len(models[0].BookTitle) != 0 || models[0].Topic != 0 || models[0].IsLock != 0 || models[0].IsCheck != 0 || models[0].IsVote != 0 || models[0].IsDown != 0 || models[0].SendMoney != 0 || models[0].FreeMoney != 0 {
		t.Fatal("original DBNull/default mapper semantics changed", models, err)
	}
}

func TestWAPBBSAdminListCandidateSavedProviderEmptyAndNormalGate(t *testing.T) {
	first, firstMock := bbsAdminListMock(t)
	second, _ := bbsAdminListMock(t)
	selected := first
	runtime := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) { return selected, nil }}
	bll, err := runtime.NewBBSListBLL(context.Background(), legacy.TextFromString("first"))
	if err != nil {
		t.Fatal(err)
	}
	selected = second
	if _, err := runtime.NewBBSListBLL(context.Background(), legacy.TextFromString("second")); err != nil {
		t.Fatal(err)
	}
	input := bbsAdminListInput()
	input.TotalCount = 0
	input.PageIndex = 1
	if models, err := bll.GetAdminListVo(input.PageSize, input.PageIndex, input.Where, input.Fields, input.OrderField, input.TotalCount, input.OrderType); models != nil || !errors.Is(err, ErrWAPBBSListStoragePending) {
		t.Fatal("normal HTTP escaped candidate gate", models, err)
	}
	bbsAdminListExpectQuery(t, firstMock, input).WillReturnRows(sqlmock.NewRows(bbsAdminListTestColumns())).RowsWillBeClosed()
	models, err := bll.GetAdminListVoCandidate(input.PageSize, input.PageIndex, input.Where, input.Fields, input.OrderField, input.TotalCount, input.OrderType)
	if err != nil || models != nil {
		t.Fatal("empty result must query saved provider then map to original null list", models, err)
	}
	var absent *WAPBBSListBLL
	if _, err := absent.GetAdminListVo(0, 0, nil, nil, nil, 0, 0); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("normal gate bypassed original nil BLL", err)
	}
	if _, err := absent.GetAdminListVoCandidate(0, 0, nil, nil, nil, 0, 0); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("candidate bypassed original nil BLL", err)
	}
}

func TestWAPBBSAdminListCandidateOpenBeforePlanner(t *testing.T) {
	db, err := sql.Open("mysql", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	bll := &WAPBBSListBLL{dal: &wapBBSListDAL{connection: &WAPBLLConnection{CommandDB: db}}, ctx: context.Background()}
	if models, err := bll.GetAdminListVoCandidate(1<<40, 1<<40, nil, nil, nil, 1<<40, 1); models != nil || err == nil || err.Error() != "sql: database is closed" {
		t.Fatal("Int conversion or projection preceded saved Open", models, err)
	}
}

func TestWAPBBSAdminListCandidateReaderFailures(t *testing.T) {
	stop := errors.New("controlled reader failure")
	for _, tc := range []struct {
		name    string
		setup   func(*sqlmock.ExpectedQuery)
		pending bool
	}{
		{"query", func(q *sqlmock.ExpectedQuery) { q.WillReturnError(stop) }, false},
		{"read-late", func(q *sqlmock.ExpectedQuery) {
			q.WillReturnRows(sqlmock.NewRows(bbsAdminListTestColumns()).AddRow(bbsAdminListTestRow(99)...).AddRow(bbsAdminListTestRow(98)...).RowError(1, stop)).RowsWillBeClosed()
		}, false},
		{"close", func(q *sqlmock.ExpectedQuery) {
			q.WillReturnRows(sqlmock.NewRows(bbsAdminListTestColumns()).CloseError(stop)).RowsWillBeClosed()
		}, false},
		{"projection", func(q *sqlmock.ExpectedQuery) {
			q.WillReturnRows(sqlmock.NewRows([]string{"id"})).RowsWillBeClosed()
		}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			connection, mock := bbsAdminListMock(t)
			input := bbsAdminListInput()
			tc.setup(bbsAdminListExpectQuery(t, mock, input))
			data, err := connection.QueryWAPBBSAdminListPageCandidate(context.Background(), input)
			if data != nil || tc.pending && !errors.Is(err, ErrWAPBBSListStoragePending) || !tc.pending && !errors.Is(err, stop) {
				t.Fatal("reader failure returned partial/fake dataset", data, err)
			}
		})
	}
	for _, tc := range []struct {
		name  string
		index int
		value driver.Value
	}{
		{"tie", 27, int64(2)}, {"null-tie", 27, nil},
		{"unused-bigint-overflow", 13, "9223372036854775808"},
		{"int32-overflow", 17, "2147483648"}, {"int16-overflow", 14, "32768"},
		{"unused-invalid-utf8", 24, []byte{0xff}},
		{"unused-bad-date", 16, "bad"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			connection, mock := bbsAdminListMock(t)
			input, values := bbsAdminListInput(), bbsAdminListTestRow(99)
			values[tc.index] = tc.value
			bbsAdminListExpectQuery(t, mock, input).WillReturnRows(sqlmock.NewRows(bbsAdminListTestColumns()).AddRow(values...)).RowsWillBeClosed()
			if data, err := connection.QueryWAPBBSAdminListPageCandidate(context.Background(), input); data != nil || !errors.Is(err, ErrWAPBBSListStoragePending) {
				t.Fatal("full view witness or unused boxed cell bypassed", data, err)
			}
		})
	}
	t.Run("deleted-class-cast", func(t *testing.T) {
		connection, mock := bbsAdminListMock(t)
		input, values := bbsAdminListInput(), bbsAdminListTestRow(99)
		values[25], values[26] = "10000000000000000", int64(1)
		bbsAdminListExpectQuery(t, mock, input).WillReturnRows(sqlmock.NewRows(bbsAdminListTestColumns()).AddRow(values...)).RowsWillBeClosed()
		if data, err := connection.QueryWAPBBSAdminListPageCandidate(context.Background(), input); data != nil || !errors.Is(err, ErrWAPBBSListStoragePending) {
			t.Fatal("original classname varchar(16) boundary was silently broadened", data, err)
		}
	})
}

func TestWAPBBSAdminListCandidateQueryErrorTranslation(t *testing.T) {
	for _, number := range []uint16{1054, 1146} {
		connection, mock := bbsAdminListMock(t)
		input := bbsAdminListInput()
		bbsAdminListExpectQuery(t, mock, input).WillReturnError(&mysql.MySQLError{Number: number})
		data, err := connection.QueryWAPBBSAdminListPageCandidate(context.Background(), input)
		var native *WAPBBSListSQLError
		if data != nil || number == 1054 && (!errors.As(err, &native) || native.Number != 207) || number == 1146 && !errors.Is(err, ErrWAPBBSListStoragePending) {
			t.Fatal("existing original query error translation changed", data, err)
		}
	}
}
