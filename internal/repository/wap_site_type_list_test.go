package repository

import (
	"context"
	"database/sql/driver"
	"errors"
	"math"
	"reflect"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

const siteTypeStorageQuery = "SELECT * FROM `sitetype` ORDER BY `rank` ASC"

func TestWAPSiteTypeStorageIndependentStaticAndSavedConnections(t *testing.T) {
	first, firstMock := userVisitReadTestConnection(t)
	second, secondMock := userVisitReadTestConnection(t)
	other, _ := userVisitReadTestConnection(t)
	var r *WAPBLLRuntime
	var calls []string
	failure := errors.New("category resolve failed")
	r = &WAPBLLRuntime{Now: func() time.Time { t.Fatal("category added a clock"); return time.Time{} }, Resolve: func(instance legacy.Text) (*WAPBLLConnection, error) {
		calls = append(calls, instance.String())
		if !reflect.DeepEqual(instance, r.LastSiteTypeInstance()) {
			t.Fatal("static update occurred after Resolve")
		}
		switch instance.String() {
		case "first":
			return first, nil
		case "second":
			return second, nil
		default:
			return nil, failure
		}
	}}
	user, message, class := legacy.TextFromString("user"), legacy.TextFromString("message"), legacy.TextFromString("class")
	r.last.Store(&user)
	r.messageLast.Store(&message)
	r.classLast.Store(&class)
	a, err := r.NewSiteTypeBLL(context.Background(), legacy.TextFromString("first"))
	if err != nil {
		t.Fatal(err)
	}
	b, err := r.NewSiteTypeBLL(context.Background(), legacy.TextFromString("second"))
	if err != nil || a.connection != first || b.connection != second || r.LastSiteTypeInstance().String() != "second" {
		t.Fatal(a, b, err)
	}
	first.Users.DB, second.Users.DB = other.CommandDB, other.CommandDB
	firstMock.ExpectQuery(regexp.QuoteMeta(siteTypeStorageQuery)).WillReturnRows(sqlmock.NewRows([]string{"ID", "classname", "rank", "HangBiaoShi"}).AddRow(8, "first-name", 1, 9))
	secondMock.ExpectQuery(regexp.QuoteMeta(siteTypeStorageQuery)).WillReturnRows(sqlmock.NewRows([]string{"ID", "classname", "rank", "HangBiaoShi"}).AddRow(2, "second-name", 1, 9))
	la, err := a.GetListVoALL()
	if err != nil || la == nil || la.Values[0].ID != 8 || la.Values[0].ClassName.String() != "first-name" || la.Values[0].HangBiaoShi != 0 {
		t.Fatal("old BLL refreshed to latest static provider or mapped HangBiaoShi", la, err)
	}
	lb, err := b.GetListVoALL()
	if err != nil || lb == nil || lb.Values[0].ID != 2 {
		t.Fatal(lb, err)
	}
	if failed, err := r.NewSiteTypeBLL(context.Background(), nil); failed != nil || err != failure || r.LastSiteTypeInstance() != nil {
		t.Fatal("failed construction lost its static null assignment", failed, err)
	}
	if !reflect.DeepEqual(calls, []string{"first", "second", ""}) || r.LastInstance().String() != "user" || r.LastPrivateMessageInstance().String() != "message" || r.LastClassInstance().String() != "class" {
		t.Fatal("sitetype static contaminated other BLL owners", calls)
	}
	if _, err := (*WAPBLLRuntime)(nil).NewSiteTypeBLL(context.Background(), nil); !errors.Is(err, ErrWAPBaseSiteInfoStoragePending) {
		t.Fatal(err)
	}
	if _, err := (*WAPSiteTypeBLL)(nil).GetListVoALL(); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
}

func TestWAPSiteTypeStorageFourTypedColumnsDBNullAndRankOrder(t *testing.T) {
	c, mock := userVisitReadTestConnection(t)
	rows := sqlmock.NewRows([]string{"ID", "classname", "rank", "HangBiaoShi"}).AddRow(math.MaxInt32, " raw'\x00\U0001f600 ", math.MinInt32, math.MaxInt32).AddRow(nil, nil, nil, nil).AddRow(2, "second", 1, 9).AddRow(1, "first", 1, 8)
	mock.ExpectQuery(regexp.QuoteMeta(siteTypeStorageQuery)).WillReturnRows(rows)
	data, err := c.QueryWAPSiteTypeList(context.Background(), 1, legacy.TextFromString(auth.WAPSiteTypeListSQL))
	if err != nil || data == nil || len(data.Tables.Values[0].Rows.Values) != 4 {
		t.Fatal(data, err)
	}
	got := data.Tables.Values[0].Rows.Values
	want := []*auth.WAPCountRow{
		{Cells: map[string]any{"id": &auth.WAPCounterInt32{Value: math.MaxInt32}, "classname": &auth.WAPCountString{Value: legacy.TextFromString(" raw'\x00\U0001f600 ")}, "rank": &auth.WAPCounterInt32{Value: math.MinInt32}, "HangBiaoShi": &auth.WAPCounterInt32{Value: math.MaxInt32}}},
		{Cells: map[string]any{"id": &auth.WAPCountDBNull{}, "classname": &auth.WAPCountDBNull{}, "rank": &auth.WAPCountDBNull{}, "HangBiaoShi": &auth.WAPCountDBNull{}}},
		{Cells: map[string]any{"id": &auth.WAPCounterInt32{Value: 2}, "classname": &auth.WAPCountString{Value: legacy.TextFromString("second")}, "rank": &auth.WAPCounterInt32{Value: 1}, "HangBiaoShi": &auth.WAPCounterInt32{Value: 9}}},
		{Cells: map[string]any{"id": &auth.WAPCounterInt32{Value: 1}, "classname": &auth.WAPCountString{Value: legacy.TextFromString("first")}, "rank": &auth.WAPCounterInt32{Value: 1}, "HangBiaoShi": &auth.WAPCounterInt32{Value: 8}}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatal(got, want)
	}
	c, mock = userVisitReadTestConnection(t)
	mock.ExpectQuery(regexp.QuoteMeta(siteTypeStorageQuery)).WillReturnRows(sqlmock.NewRows([]string{"ID", "classname", "rank", "HangBiaoShi"}))
	list, err := (&WAPSiteTypeBLL{connection: c, ctx: context.Background()}).GetListVoALL()
	if err != nil || list != nil {
		t.Fatal("empty category dataset did not become original null list", list, err)
	}
	for _, nullColumn := range []int{0, 2} {
		c, mock = userVisitReadTestConnection(t)
		values := []driver.Value{int64(7), "name", int64(1), nil}
		values[nullColumn] = nil
		mock.ExpectQuery(regexp.QuoteMeta(siteTypeStorageQuery)).WillReturnRows(sqlmock.NewRows([]string{"ID", "classname", "rank", "HangBiaoShi"}).AddRow(values...))
		if list, err := (&WAPSiteTypeBLL{connection: c, ctx: context.Background()}).GetListVoALL(); list != nil || err == nil {
			t.Fatal("DBNull numeric projection silently became zero", nullColumn, list, err)
		}
	}
}

func TestWAPSiteTypeStorageOpenBeforeCommandAnd120Seconds(t *testing.T) {
	opens, queries := 0, 0
	failure := errors.New("controlled Open failure")
	pool := orderWriteProbePool(t, func(ctx context.Context) (driver.Conn, error) {
		opens++
		if _, found := ctx.Deadline(); found {
			t.Fatal("category timeout before Open")
		}
		return nil, failure
	})
	if _, err := (&WAPBLLConnection{CommandDB: pool}).QueryWAPSiteTypeList(context.Background(), 4, nil); err != failure || opens != 1 {
		t.Fatal("command checked before Open", err, opens)
	}
	pool = orderWriteProbePool(t, func(ctx context.Context) (driver.Conn, error) {
		opens++
		if _, found := ctx.Deadline(); found {
			t.Fatal("category timeout before Open")
		}
		return &replyCommandProbeConn{t: t, query: func(ctx context.Context, q string, args []driver.NamedValue) (driver.Rows, error) {
			queries++
			assertReplyCommandTimeout(t, ctx)
			if q != siteTypeStorageQuery || len(args) != 0 {
				t.Fatal("rank-only query widened", q, args)
			}
			return &replyCommandProbeRows{columns: []string{"ID", "classname", "rank", "HangBiaoShi"}}, nil
		}}, nil
	})
	c := &WAPBLLConnection{CommandDB: pool}
	if data, err := c.QueryWAPSiteTypeList(context.Background(), 1, legacy.TextFromString(auth.WAPSiteTypeListSQL)); err != nil || data == nil || opens != 2 || queries != 1 {
		t.Fatal(data, err, opens, queries)
	}
	if _, err := c.QueryWAPSiteTypeList(context.Background(), 4, nil); !errors.Is(err, ErrWAPBaseSiteInfoStoragePending) || opens != 3 || queries != 1 {
		t.Fatal("invalid command reached query", err, opens, queries)
	}
	for _, c := range []*WAPBLLConnection{nil, {}} {
		if _, err := c.QueryWAPSiteTypeList(context.Background(), 1, nil); !errors.Is(err, ErrWAPBaseSiteInfoStoragePending) {
			t.Fatal(err)
		}
	}
	c, _ = userVisitReadTestConnection(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := c.QueryWAPSiteTypeList(ctx, 4, nil); !errors.Is(err, context.Canceled) {
		t.Fatal("saved cancelled Open was replaced", err)
	}
}

func TestWAPSiteTypeStorageProjectionProviderAndInt32Failures(t *testing.T) {
	for _, scenario := range []string{"query", "column-case", "column-order", "column-count", "scan", "id-range", "rank-range", "hang-range", "row", "close"} {
		t.Run(scenario, func(t *testing.T) {
			c, mock := userVisitReadTestConnection(t)
			failure := errors.New("controlled category provider failure")
			expected := mock.ExpectQuery(regexp.QuoteMeta(siteTypeStorageQuery))
			columns := []string{"ID", "classname", "rank", "HangBiaoShi"}
			values := []driver.Value{int64(1), "name", int64(0), int64(0)}
			var want error
			switch scenario {
			case "query":
				expected.WillReturnError(failure)
				want = failure
			case "column-case":
				columns[0] = "id"
				want = ErrWAPBaseSiteInfoStoragePending
			case "column-order":
				columns[1], columns[2] = columns[2], columns[1]
				want = ErrWAPBaseSiteInfoStoragePending
			case "column-count":
				columns, values = columns[:3], values[:3]
				want = ErrWAPBaseSiteInfoStoragePending
			case "scan":
				values[0] = "not-int"
			case "id-range":
				values[0] = int64(math.MaxInt32) + 1
				want = ErrWAPBaseSiteInfoStoragePending
			case "rank-range":
				values[2] = int64(math.MinInt32) - 1
				want = ErrWAPBaseSiteInfoStoragePending
			case "hang-range":
				values[3] = int64(math.MaxInt32) + 1
				want = ErrWAPBaseSiteInfoStoragePending
			case "row", "close":
				want = failure
			}
			if scenario != "query" {
				rows := sqlmock.NewRows(columns).AddRow(values...)
				if scenario == "row" {
					rows.RowError(0, failure)
				}
				if scenario == "close" {
					rows = sqlmock.NewRows(columns).CloseError(failure)
				}
				expected.WillReturnRows(rows)
			}
			data, err := c.QueryWAPSiteTypeList(context.Background(), 1, legacy.TextFromString(auth.WAPSiteTypeListSQL))
			if data != nil || err == nil || want != nil && !errors.Is(err, want) {
				t.Fatal(scenario, data, err)
			}
		})
	}
}
