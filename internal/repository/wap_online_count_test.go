package repository

import (
	"context"
	"database/sql"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPOnlineCountBoundedSQLTranslation(t *testing.T) {
	text := legacy.TextFromString
	for _, c := range []struct {
		kind, site string
		statement  string
		args       []any
	}{
		{"0", "1000", wapOnlineCountAllSQL, []any{int64(1000)}},
		{"", "0", wapOnlineCountAllSQL, []any{int64(0)}},
		{"1", "1000", wapOnlineCountAllSQL + " AND `classid` = ?", []any{int64(1000), int64(1)}},
		{"-1", "-1", wapOnlineCountAllSQL + " AND `classid` = ?", []any{int64(-1), int64(-1)}},
		{"2147483648", "1000", wapOnlineCountAllSQL + " AND `classid` = ?", []any{int64(1000), int64(2147483648)}},
		{"00", "0001000", wapOnlineCountAllSQL + " AND `classid` = ?", []any{int64(1000), int64(0)}},
		{"+01", "+01000", wapOnlineCountAllSQL + " AND `classid` = ?", []any{int64(1000), int64(1)}},
		{"0", "", wapOnlineCountAllSQL, []any{int64(0)}},
	} {
		statement, args, err := parseWAPOnlineCountSQL(auth.WAPOnlineCountSQL(text(c.kind), text(c.site)))
		if err != nil || statement != c.statement || !reflect.DeepEqual(args, c.args) {
			t.Fatal("COUNT(fid)/BIGINT predicate translation differs", statement, args, err)
		}
	}
	for _, c := range []struct{ kind, site legacy.Text }{
		{nil, text("1000")}, {text("+"), text("1000")}, {text("-"), text("1000")},
		{text("0"), text(" 1000 ")}, {text("0"), text(" bad ")},
		{text("0"), text("x' OR '1'='1")}, {text("1+1"), text("1000")}, {text("9223372036854775808"), text("1000")},
	} {
		if _, _, err := parseWAPOnlineCountSQL(auth.WAPOnlineCountSQL(c.kind, c.site)); !errors.Is(err, auth.ErrWAPOnlineCountPending) {
			t.Fatal("unproven SQL coercion/expression became different semantics", c, err)
		}
	}
	statement, args, err := parseWAPOnlineCountSQL(auth.WAPOnlineCountSQL(text("0"), nil))
	if err != nil || statement != wapOnlineCountAllSQL || !reflect.DeepEqual(args, []any{int64(0)}) {
		t.Fatal("null site concatenates an empty SQL string literal, not SQL NULL", statement, args, err)
	}
}

func TestWAPOnlineCountRestoresInt32WithoutFormatting(t *testing.T) {
	for _, value := range []string{"0", "3", "2147483647"} {
		data, err := TranslateWAPOnlineCountScalar(sql.NullString{String: value, Valid: true})
		if err != nil || data == nil {
			t.Fatal(data, err)
		}
		box, ok := data.Tables.Values[0].Rows.Values[0].Cells[0].(*auth.WAPOnlineCountInt32)
		if !ok {
			t.Fatal("COUNT was preformatted or left as widened BIGINT")
		}
		result, err := auth.FormatWAPOnlineCountInt32Nonnegative(box.Value)
		if err != nil || !reflect.DeepEqual(result, legacy.TextFromString(value)) {
			t.Fatal(result, err)
		}
	}
	for _, value := range []sql.NullString{{}, {String: "", Valid: true}, {String: "-1", Valid: true}, {String: "3.0", Valid: true}, {String: "2147483648", Valid: true}, {String: "18446744073709551615", Valid: true}} {
		if data, err := TranslateWAPOnlineCountScalar(value); data != nil || !errors.Is(err, auth.ErrWAPOnlineCountPending) {
			t.Fatal("NULL/overflow/coercion was coalesced, swallowed or wrapped to Int32", value, data, err)
		}
	}
}

// sqlmock validates only the statement, driver boundary and Fill/error order.
// It is not original SqlClient or real MySQL compatibility evidence.
func TestWAPOnlineCountDriverMappingAndFillErrors(t *testing.T) {
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	connection := &WAPBLLConnection{Users: Users{DB: db, Timeout: time.Second}}
	source := auth.WAPOnlineCountSQL(legacy.TextFromString("0"), legacy.TextFromString("1000"))
	for _, kind := range []string{"BIGINT", "UNSIGNED BIGINT"} {
		rows := sqlmock.NewRowsWithColumnDefinition(sqlmock.NewColumn("__online_count").OfType(kind, int64(0))).AddRow(int64(3))
		mock.ExpectQuery(wapOnlineCountAllSQL).WithArgs(int64(1000)).WillReturnRows(rows)
		data, err := connection.QueryOnlineCount(context.Background(), 1, source)
		if err != nil || data.Tables.Values[0].Rows.Values[0].Cells[0].(*auth.WAPOnlineCountInt32).Value != 3 {
			t.Fatal(data, err)
		}
	}
	failure := errors.New("COUNT query failed")
	mock.ExpectQuery(wapOnlineCountAllSQL).WithArgs(int64(1000)).WillReturnError(failure)
	if data, err := connection.QueryOnlineCount(context.Background(), 1, source); data != nil || err != failure {
		t.Fatal("query failure was swallowed/wrapped", data, err)
	}
	failure = errors.New("COUNT Fill failed after first row")
	mock.ExpectQuery(wapOnlineCountAllSQL).WithArgs(int64(1000)).WillReturnRows(sqlmock.NewRowsWithColumnDefinition(sqlmock.NewColumn("__online_count").OfType("BIGINT", int64(0))).AddRow(3).AddRow(4).RowError(1, failure))
	if data, err := connection.QueryOnlineCount(context.Background(), 1, source); data != nil || err != failure {
		t.Fatal("partial COUNT Fill leaked first row", data, err)
	}
	mock.ExpectQuery(wapOnlineCountAllSQL).WithArgs(int64(1000)).WillReturnRows(sqlmock.NewRowsWithColumnDefinition(sqlmock.NewColumn("__online_count").OfType("BIGINT", int64(0))))
	if data, err := connection.QueryOnlineCount(context.Background(), 1, source); data != nil || !errors.Is(err, auth.ErrWAPOnlineCountPending) {
		t.Fatal("zero-row COUNT fabricated a business result", data, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestWAPOnlineCountOpenFailurePrecedesSQLTranslation(t *testing.T) {
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	db.Close()
	connection := &WAPBLLConnection{Users: Users{DB: db, Timeout: time.Second}}
	_, originalOpen := db.Conn(context.Background())
	_, err = connection.QueryOnlineCount(context.Background(), 0, nil)
	if originalOpen == nil || err == nil || originalOpen.Error() != err.Error() {
		t.Fatal("SQL/command validation preceded original open boundary", originalOpen, err)
	}
}
