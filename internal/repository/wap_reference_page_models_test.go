package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var referencePageModelTestColumns = []string{
	"id", "siteid", "typeid", "pageName", "HTMLCode", "part", "ver", "keyclassid", "keyfunction",
	"rank", "ishidden", "images", "makeid", "addtime", "issystem", "hangbiaoshi",
}

func referencePageModelTestValues() []driver.Value {
	return []driver.Value{int64(7), int64(1000), int64(8), "/bbs/book_view.aspx", "  /custom.aspx?x=[id]\r\n", "[part]", "3", "00_7", "f_1",
		int64(-5), int64(1), "head.png", int64(9), "2006-01-02 15:04:05", int64(0), int64(11)}
}

func referencePageModelTestRows(overrides ...map[string]driver.Value) *sqlmock.Rows {
	rows := sqlmock.NewRows(referencePageModelTestColumns)
	for _, changes := range overrides {
		values := referencePageModelTestValues()
		for i, name := range referencePageModelTestColumns {
			if v, ok := changes[name]; ok {
				values[i] = v
			}
		}
		rows.AddRow(values...)
	}
	return rows
}

func referencePageModelTestBLL(t *testing.T) (*WAPReferencePageModelBLL, Users, sqlmock.Sqlmock) {
	t.Helper()
	commands, mock := testRepo(t)
	r := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) {
		return &WAPBLLConnection{CommandDB: commands.DB}, nil
	}}
	b, err := r.NewReferencePageModelBLL(legacy.TextFromString("saved"))
	if err != nil {
		t.Fatal(err)
	}
	return b, commands, mock
}

func referencePageModelTestDataset(t *testing.T) *auth.WAPCounterDataset {
	t.Helper()
	row := &auth.WAPCounterRow{Cells: map[string]any{}}
	for i, value := range referencePageModelTestValues() {
		name := referencePageModelTestColumns[i]
		var boxed any
		var err error
		switch v := value.(type) {
		case int64:
			boxed = &auth.WAPCountInt64{Value: v}
		case string:
			boxed, err = referencePageModelCell(strings.ToLower(name), sql.NullString{String: v, Valid: true})
		default:
			t.Fatalf("unsupported fixture %T", value)
		}
		if err != nil {
			t.Fatal(err)
		}
		row.Cells[name] = boxed
	}
	return auth.NewWAPCounterDataset([]*auth.WAPCounterRow{row})
}

func TestWAPReferencePageModelsConstructorKeepsIndependentSavedProvider(t *testing.T) {
	if (*WAPBLLRuntime)(nil).LastReferencePageModelInstance().String() != "" {
		t.Fatal("nil runtime static default changed")
	}
	if b, err := (*WAPBLLRuntime)(nil).NewReferencePageModelBLL(nil); b != nil || !errors.Is(err, auth.ErrWAPBootstrapPending) {
		t.Fatal("nil runtime constructed provider", b, err)
	}
	commands, _ := testRepo(t)
	stop := errors.New("provider failure")
	calls := 0
	r := &WAPBLLRuntime{}
	r.Resolve = func(instance legacy.Text) (*WAPBLLConnection, error) {
		calls++
		if !reflect.DeepEqual(r.LastReferencePageModelInstance(), instance) || r.LastInstance().String() != "" || r.LastBBSListInstance().String() != "" {
			t.Fatal("static assignment not before provider or affected unrelated static")
		}
		if instance.String() == "fail" {
			return nil, stop
		}
		return &WAPBLLConnection{CommandDB: commands.DB}, nil
	}
	b, err := r.NewReferencePageModelBLL(legacy.TextFromString("saved"))
	if err != nil || b.connection.CommandDB != commands.DB {
		t.Fatal("constructor did not retain provider", err)
	}
	if failed, err := r.NewReferencePageModelBLL(legacy.TextFromString("fail")); failed != nil || !errors.Is(err, stop) || r.LastReferencePageModelInstance().String() != "fail" || b.connection.CommandDB != commands.DB || calls != 2 {
		t.Fatal("failed constructor changed saved provider/static", failed, err, calls)
	}
	r.Resolve = nil
	if failed, err := r.NewReferencePageModelBLL(nil); failed != nil || !errors.Is(err, auth.ErrWAPBootstrapPending) || r.LastReferencePageModelInstance() != nil {
		t.Fatal("missing provider or nil static changed", failed, err)
	}
}

func TestWAPReferencePageModelsFullRowsOrderFieldsAndTypedSite(t *testing.T) {
	b, _, mock := referencePageModelTestBLL(t)
	mock.ExpectQuery(referencePageModelsSQL).WithArgs(int64(1000)).WillReturnRows(referencePageModelTestRows(
		map[string]driver.Value{}, map[string]driver.Value{"id": int64(3), "pageName": "/other.aspx"},
		map[string]driver.Value{"id": int64(7), "siteid": int64(-1), "ishidden": int64(0), "issystem": int64(1)},
	)).RowsWillBeClosed()
	got, err := b.GetListVo(context.Background(), 1000)
	date, dateErr := legacy.ParseCLRVisitGeneralDateZhCN(legacy.TextFromString("2006/1/2 15:04:05"))
	if err != nil || dateErr != nil || len(got) != 3 {
		t.Fatalf("full result changed: %#v %v %v", got, err, dateErr)
	}
	txt := legacy.TextFromString
	want := &auth.WAPReferencePageModel{ID: 7, SiteID: 1000, TypeID: 8, Rank: -5, IsHidden: 1, MakeID: 9, IsSystem: 0, HangBiaoShi: 11,
		PageName: txt("/bbs/book_view.aspx"), HTMLCode: txt("  /custom.aspx?x=[id]\r\n"), Part: txt("[part]"), Ver: txt("3"), KeyClassID: txt("00_7"), KeyFunction: txt("f_1"), Images: txt("head.png"), AddTime: date}
	if !reflect.DeepEqual(got[0], want) {
		t.Fatalf("complete sixteen fields changed: %#v %#v", got[0], want)
	}
	want.ID, want.PageName = 3, txt("/other.aspx")
	if !reflect.DeepEqual(got[1], want) {
		t.Fatal("non-BookView row was filtered or sorted", got[1])
	}
	want.ID, want.PageName, want.SiteID, want.IsHidden, want.IsSystem = 7, txt("/bbs/book_view.aspx"), -1, 0, 1
	if !reflect.DeepEqual(got[2], want) || got[0] == got[2] {
		t.Fatal("SQL result was deduplicated, re-filtered or aliased", got[2])
	}
	for _, site := range []int64{-9223372036854775808, 0, 9223372036854775807} {
		mock.ExpectQuery(referencePageModelsSQL).WithArgs(site).WillReturnRows(referencePageModelTestRows()).RowsWillBeClosed()
		if rows, err := b.GetListVo(context.Background(), site); rows != nil || err != nil {
			t.Fatal("typed Int64 site or zero-row nil changed", site, rows, err)
		}
	}
}

func TestWAPReferencePageModelsNilDatasetAndDBNullDefaults(t *testing.T) {
	format := auth.WAPBBSListFormattingZhCN()
	for _, data := range []*auth.WAPCounterDataset{nil, {Tables: &auth.WAPCounterTables{}}, auth.NewWAPCounterDataset(nil), auth.NewWAPCounterDataset([]*auth.WAPCounterRow{})} {
		if got, err := mapReferencePageModelsDataset(data, format); got != nil || err != nil {
			t.Fatal("source no-data branch changed", got, err)
		}
	}
	for _, data := range []*auth.WAPCounterDataset{{}, {Tables: &auth.WAPCounterTables{Values: []*auth.WAPCounterTable{nil}}}, {Tables: &auth.WAPCounterTables{Values: []*auth.WAPCounterTable{{}}}}, auth.NewWAPCounterDataset([]*auth.WAPCounterRow{nil})} {
		if got, err := mapReferencePageModelsDataset(data, format); got != nil || !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal("malformed dataset invented models", got, err)
		}
	}
	b, _, mock := referencePageModelTestBLL(t)
	for _, null := range []bool{true, false} {
		overrides := map[string]driver.Value{}
		for _, name := range referencePageModelTestColumns {
			if null {
				overrides[name] = nil
			} else {
				overrides[name] = ""
			}
		}
		mock.ExpectQuery(referencePageModelsSQL).WithArgs(int64(1000)).WillReturnRows(referencePageModelTestRows(overrides)).RowsWillBeClosed()
		got, err := b.GetListVo(context.Background(), 1000)
		empty := legacy.Text{}
		want := &auth.WAPReferencePageModel{PageName: empty, HTMLCode: empty, Part: empty, Ver: empty, KeyClassID: empty, KeyFunction: empty, Images: empty}
		if err != nil || len(got) != 1 || !reflect.DeepEqual(got[0], want) {
			t.Fatal("DBNull/empty default values changed", null, got, err)
		}
	}
}

func TestWAPReferencePageModelsSourceParseOrderAndRepeatedToString(t *testing.T) {
	data := referencePageModelTestDataset(t)
	var calls []string
	format := auth.WAPBBSListFormattingZhCN()
	intText, dateText, parseInt, parseDate := format.Int64Text, format.DateText, format.ParseInt64, format.ParseDate
	format.Int64Text = func(n int64) (legacy.Text, error) {
		calls = append(calls, "to:"+strconv.FormatInt(n, 10))
		return intText(n)
	}
	format.DateText = func(d legacy.CLRDateTimeValue) (legacy.Text, error) {
		calls = append(calls, "to:date")
		return dateText(d)
	}
	format.ParseInt64 = func(s legacy.Text) (int64, error) { calls = append(calls, "parse:"+s.String()); return parseInt(s) }
	format.ParseDate = func(s legacy.Text) (legacy.CLRDateTimeValue, error) {
		calls = append(calls, "parse:date")
		return parseDate(s)
	}
	got, err := mapReferencePageModelsDataset(data, format)
	want := []string{"to:7", "to:7", "parse:7", "to:1000", "to:1000", "parse:1000", "to:8", "to:8", "parse:8",
		"to:-5", "to:-5", "parse:-5", "to:1", "to:1", "parse:1", "to:9", "to:9", "parse:9",
		"to:date", "to:date", "parse:date", "to:0", "to:0", "parse:0", "to:11", "to:11", "parse:11"}
	if err != nil || len(got) != 1 || !reflect.DeepEqual(calls, want) {
		t.Fatal("source optional parse order changed", calls, want, err)
	}
	stop := errors.New("later numeric failure")
	data = referencePageModelTestDataset(t)
	row := data.Tables.Values[0].Rows.Values[0]
	delete(row.Cells, "HTMLCode")
	row.Cells["id"] = &auth.WAPCountString{Value: legacy.TextFromString("invalid")}
	if got, err := mapReferencePageModelsDataset(data, auth.WAPBBSListFormattingZhCN()); got != nil || !errors.Is(err, legacy.ErrCLRFormat) {
		t.Fatal("later missing text column overrode first parse", got, err)
	}
	format = auth.WAPBBSListFormattingZhCN()
	format.ParseInt64 = func(legacy.Text) (int64, error) { return 0, stop }
	if got, err := mapReferencePageModelsDataset(referencePageModelTestDataset(t), format); got != nil || !errors.Is(err, stop) {
		t.Fatal("mapper swallowed reached parser failure", got, err)
	}
}

func TestWAPReferencePageModelsLateMappingFailuresDoNotReturnPartial(t *testing.T) {
	for _, c := range []struct {
		name, column string
		value        driver.Value
		want         error
	}{
		{"late-format", "hangbiaoshi", "invalid", legacy.ErrCLRFormat},
		{"late-overflow", "hangbiaoshi", "9223372036854775808", legacy.ErrCLROverflow},
		{"UTF8", "part", []byte{0xff}, auth.ErrWAPBootstrapPending},
		{"date-storage", "addtime", "not-a-date", ErrWAPBBSListStoragePending},
	} {
		t.Run(c.name, func(t *testing.T) {
			b, _, mock := referencePageModelTestBLL(t)
			mock.ExpectQuery(referencePageModelsSQL).WithArgs(int64(1000)).WillReturnRows(referencePageModelTestRows(map[string]driver.Value{}, map[string]driver.Value{c.column: c.value})).RowsWillBeClosed()
			if got, err := b.GetListVo(context.Background(), 1000); got != nil || !errors.Is(err, c.want) {
				t.Fatal("late failure returned partial rows or wrong error", got, err)
			}
		})
	}
	for _, name := range referencePageModelTestColumns {
		data := referencePageModelTestDataset(t)
		delete(data.Tables.Values[0].Rows.Values[0].Cells, name)
		got, err := mapReferencePageModelsDataset(data, auth.WAPBBSListFormattingZhCN())
		var column *auth.WAPCounterDataColumnError
		if got != nil || !errors.As(err, &column) || column.Name.String() != name {
			t.Fatal("missing source column was defaulted", name, got, err)
		}
	}
}

func TestWAPReferencePageModelsCompleteFillAndConnectionCloseBeforeMapper(t *testing.T) {
	for _, closeFailure := range []bool{false, true} {
		b, _, mock := referencePageModelTestBLL(t)
		stop := errors.New("fill/close must precede model parse")
		rows := referencePageModelTestRows(map[string]driver.Value{"id": "invalid"}, map[string]driver.Value{})
		if closeFailure {
			rows.CloseError(stop)
		} else {
			rows.RowError(1, stop)
		}
		mock.ExpectQuery(referencePageModelsSQL).WithArgs(int64(1000)).WillReturnRows(rows).RowsWillBeClosed()
		if got, err := b.GetListVo(context.Background(), 1000); got != nil || !errors.Is(err, stop) {
			t.Fatal("parse happened before complete fill/close", closeFailure, got, err)
		}
	}
	b, commands, mock := referencePageModelTestBLL(t)
	commands.DB.SetMaxOpenConns(1)
	mock.ExpectQuery(referencePageModelsSQL).WithArgs(int64(1000)).WillReturnRows(referencePageModelTestRows(map[string]driver.Value{})).RowsWillBeClosed()
	format := auth.WAPBBSListFormattingZhCN()
	parse, calls := format.ParseInt64, 0
	format.ParseInt64 = func(text legacy.Text) (int64, error) {
		calls++
		if commands.DB.Stats().InUse != 0 {
			t.Fatal("source connection retained during DAL mapping")
		}
		return parse(text)
	}
	if got, err := b.getListVo(context.Background(), 1000, format); err != nil || len(got) != 1 || calls != 8 {
		t.Fatal("mapping or connection-release boundary changed", got, err, calls)
	}
}

func TestWAPReferencePageModelsProviderAndDriverErrors(t *testing.T) {
	for _, b := range []*WAPReferencePageModelBLL{nil, {}, {connection: &WAPBLLConnection{}}} {
		got, err := b.GetListVo(context.Background(), 1000)
		if got != nil || err == nil {
			t.Fatal("invalid saved provider reached DB", got, err)
		}
	}
	b, commands, mock := referencePageModelTestBLL(t)
	commands.Timeout = time.Nanosecond
	stop := errors.New("query failed")
	mock.ExpectQuery(referencePageModelsSQL).WithArgs(int64(1000)).WillReturnError(stop)
	if got, err := b.GetListVo(context.Background(), 1000); got != nil || !errors.Is(err, stop) {
		t.Fatal("query error was replaced", got, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if got, err := b.GetListVo(ctx, 1000); got != nil || !errors.Is(err, context.Canceled) {
		t.Fatal("Open cancellation was replaced", got, err)
	}
}
