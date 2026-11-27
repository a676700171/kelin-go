package repository

import (
	"context"
	"database/sql"
	"errors"
	"reflect"
	"strconv"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func allCountTestDecimal(value string) sql.NullString {
	return sql.NullString{String: value, Valid: true}
}

// These are adapter proof obligations, not a real MySQL/SqlClient comparison.
// Cross-provider execution must independently supply the same-query witnesses.
func TestWAPAllCountAggregateInt64SafetyAndDBNull(t *testing.T) {
	d := allCountTestDecimal
	for _, c := range []struct {
		name                      string
		total, positive, negative sql.NullString
		want                      *int64
		pending, overflow         bool
	}{
		{name: "empty-source"},
		{name: "all-null", positive: d("0"), negative: d("0")},
		{name: "zero", total: d("0"), positive: d("0"), negative: d("0"), want: allCountTestInt64(0)},
		{name: "current-value", total: d("748"), positive: d("748"), negative: d("0"), want: allCountTestInt64(748)},
		{name: "max", total: d("9223372036854775807"), positive: d("9223372036854775807"), negative: d("0"), want: allCountTestInt64(9223372036854775807)},
		{name: "min", total: d("-9223372036854775808"), positive: d("0"), negative: d("-9223372036854775808"), want: allCountTestInt64(-9223372036854775808)},
		{name: "safe-mixed-extremes", total: d("-1"), positive: d("9223372036854775807"), negative: d("-9223372036854775808"), want: allCountTestInt64(-1)},
		{name: "positive-overflow", total: d("9223372036854775808"), positive: d("9223372036854775808"), negative: d("0"), overflow: true},
		{name: "negative-overflow", total: d("-9223372036854775809"), positive: d("0"), negative: d("-9223372036854775809"), overflow: true},
		{name: "positive-intermediate-overflow-final-in-range", total: d("9223372036854775807"), positive: d("9223372036854775808"), negative: d("-1"), pending: true},
		{name: "negative-intermediate-overflow-final-in-range", total: d("-9223372036854775808"), positive: d("1"), negative: d("-9223372036854775809"), pending: true},
		{name: "mixed-final-outside-range-still-unresolved", total: d("9223372036854775808"), positive: d("9223372036854775809"), negative: d("-1"), pending: true},
		{name: "null-witness-mismatch", positive: d("0"), pending: true},
		{name: "null-total-nonzero-witness", positive: d("1"), negative: d("-1"), pending: true},
		{name: "missing-witness", total: d("0"), positive: d("0"), pending: true},
		{name: "wrong-positive-sign", total: d("-2"), positive: d("-1"), negative: d("-1"), pending: true},
		{name: "wrong-negative-sign", total: d("2"), positive: d("1"), negative: d("1"), pending: true},
		{name: "sum-mismatch", total: d("3"), positive: d("4"), negative: d("-2"), pending: true},
		{name: "fractional-decimal-not-int64", total: d("1.0"), positive: d("1"), negative: d("0"), pending: true},
		{name: "scientific-not-integral-driver-value", total: d("1e2"), positive: d("100"), negative: d("0"), pending: true},
		{name: "empty-not-dbnull", total: d(""), positive: d("0"), negative: d("0"), pending: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			data, err := TranslateWAPAllCountAggregate(c.total, c.positive, c.negative)
			if c.pending {
				if data != nil || !errors.Is(err, auth.ErrWAPAllCountPending) {
					t.Fatal("unproved aggregation became success", data, err)
				}
				return
			}
			if c.overflow {
				var overflow *WAPAllCountSQLError
				if data != nil || !errors.As(err, &overflow) || overflow.Number != 8115 || overflow.State != 2 || overflow.Severity != 16 || overflow.CLRType() != "System.Data.SqlClient.SqlException" {
					t.Fatal("monotone BIGINT overflow was widened/swallowed", data, err)
				}
				return
			}
			if err != nil || data == nil || data.Tables == nil || len(data.Tables.Values) != 1 || len(data.Tables.Values[0].Rows.Values) != 1 {
				t.Fatal("SUM shape was changed", data, err)
			}
			cell := data.Tables.Values[0].Rows.Values[0].MM
			if c.want == nil {
				if _, ok := cell.(*auth.WAPAllCountDBNull); !ok {
					t.Fatal("SQL NULL was coalesced into a value", cell)
				}
			} else if box, ok := cell.(*auth.WAPAllCountInt64); !ok || box.Value != *c.want {
				t.Fatal("DECIMAL was not restored to boxed Int64", cell, c.want)
			}
		})
	}
}

func allCountTestInt64(value int64) *int64 { return &value }

func allCountMockRows() *sqlmock.Rows {
	return sqlmock.NewRowsWithColumnDefinition(
		sqlmock.NewColumn("mm").OfType("DECIMAL", "").Nullable(true),
		sqlmock.NewColumn("__all_count_positive").OfType("DECIMAL", "").Nullable(true),
		sqlmock.NewColumn("__all_count_negative").OfType("DECIMAL", "").Nullable(true),
	)
}

func TestWAPAllCountMySQLStatementTypedResultAndFillFailure(t *testing.T) {
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	connection := &WAPBLLConnection{Users: Users{DB: db, Timeout: time.Second}}
	source := legacy.TextFromString("select  sum(vtotal) as mm  from vcount")
	for _, c := range []struct {
		name string
		rows *sqlmock.Rows
		want legacy.Text
	}{
		{"value", allCountMockRows().AddRow([]byte("748"), []byte("748"), []byte("0")), legacy.TextFromString("748")},
		{"empty", allCountMockRows().AddRow(nil, nil, nil), legacy.Text{}},
		{"all-null", allCountMockRows().AddRow(nil, []byte("0"), []byte("0")), legacy.Text{}},
	} {
		t.Run(c.name, func(t *testing.T) {
			mock.ExpectQuery(wapAllCountAggregateSQL).WillReturnRows(c.rows)
			data, err := connection.QueryAllCount(context.Background(), 1, source)
			if err != nil || data == nil {
				t.Fatal(err)
			}
			formatCalls := 0
			p := auth.WAPAllCountDatasetSteps(func(value int64) (legacy.Text, error) {
				formatCalls++
				return legacy.TextFromString(strconv.FormatInt(value, 10)), nil
			})
			p.Connection = func() (any, error) { return connection, nil }
			p.ExecuteDataset = func(owner any, command int32, sql legacy.Text) (any, error) {
				if owner != connection || command != 1 || !reflect.DeepEqual(sql, source) || formatCalls != 0 {
					t.Fatal("query result was formatted early or owner changed")
				}
				return data, nil
			}
			result, err := auth.GetWAPAllCount(p)
			if err != nil || !reflect.DeepEqual(result, c.want) {
				t.Fatal("typed result did not reach original leaf", result, err)
			}
		})
	}
	failure := errors.New("aggregate query failed")
	mock.ExpectQuery(wapAllCountAggregateSQL).WillReturnError(failure)
	if data, err := connection.QueryAllCount(context.Background(), 1, source); data != nil || err != failure {
		t.Fatal("query error was swallowed/wrapped", data, err)
	}
	failure = errors.New("second-row Fill failed")
	mock.ExpectQuery(wapAllCountAggregateSQL).WillReturnRows(allCountMockRows().AddRow("748", "748", "0").AddRow("749", "749", "0").RowError(1, failure))
	if data, err := connection.QueryAllCount(context.Background(), 1, source); data != nil || err != failure {
		t.Fatal("partial DataSet Fill became success", data, err)
	}
	mock.ExpectQuery(wapAllCountAggregateSQL).WillReturnRows(allCountMockRows())
	if data, err := connection.QueryAllCount(context.Background(), 1, source); data != nil || !errors.Is(err, auth.ErrWAPAllCountPending) {
		t.Fatal("zero-row SUM was invented as zero", data, err)
	}
	mock.ExpectQuery(wapAllCountAggregateSQL).WillReturnRows(sqlmock.NewRows([]string{"mm", "__all_count_positive", "__all_count_negative"}).AddRow(int64(748), int64(748), int64(0)))
	if data, err := connection.QueryAllCount(context.Background(), 1, source); data != nil || !errors.Is(err, auth.ErrWAPAllCountPending) {
		t.Fatal("unproved driver column types were assumed compatible", data, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestWAPAllCountOpenFailurePrecedesSQLShape(t *testing.T) {
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	db.Close()
	connection := &WAPBLLConnection{Users: Users{DB: db, Timeout: time.Second}}
	_, openError := db.Conn(context.Background())
	_, err = connection.QueryAllCount(context.Background(), 0, nil)
	if openError == nil || err == nil || openError.Error() != err.Error() {
		t.Fatal("SQL/command check preceded original connection open", openError, err)
	}
}
