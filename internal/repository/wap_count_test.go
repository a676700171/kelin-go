package repository

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPCountLiteralShapeDoesNotTruncateOrRepairSQL(t *testing.T) {
	prefix := "select top 1 vtoday,vyestaday,vtotal,vmonth,vweek from vcount where vuser='"
	for _, name := range []string{"", "wap", "WAP", " wap", "wap ", "a.b@example-1", strings.Repeat("a", 500)} {
		got, err := parseWAPCountSQL(legacy.TextFromString(prefix + name + "'"))
		if err != nil || got != name {
			t.Fatal("original literal was truncated or changed", len(name), got, err)
		}
	}
	for _, name := range []string{"x'y", "x''y", "中文", "x\x00y", "x\\y", "a;--"} {
		_, err := parseWAPCountSQL(legacy.TextFromString(prefix + name + "'"))
		if !errors.Is(err, auth.ErrWAPCountPending) {
			t.Fatal("unproved original SQL/codepage/comparison became supported", name, err)
		}
	}
	if _, err := parseWAPCountSQL(legacy.TextFromString("select 1")); !errors.Is(err, auth.ErrWAPCountPending) {
		t.Fatal("different query shape became GetCount")
	}
}

func TestWAPCountOpenFailurePrecedesSQLTranslation(t *testing.T) {
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	db.Close()
	_, expected := db.Conn(context.Background())
	c := &WAPBLLConnection{Users: Users{DB: db, Timeout: time.Second}}
	data, err := c.QueryCount(context.Background(), 999, legacy.TextFromString("invalid SQL"))
	if data != nil || err == nil || expected == nil || err.Error() != expected.Error() {
		t.Fatal("GetCount translated SQL/command before opening saved owner", data, err, expected)
	}
}

// sqlmock checks wiring/type adaptation only; it is not original or MySQL proof.
func TestWAPCountOwnerProjectionAndNullableBoxes(t *testing.T) {
	for _, tc := range []struct {
		name    string
		rows    [][]any
		pending bool
	}{
		{name: "real-shape", rows: [][]any{{int64(2), int64(3), int64(748), "10", int64(2)}}},
		{name: "null", rows: [][]any{{nil, nil, nil, nil, nil}}},
		{name: "empty"},
		{name: "duplicate-witness", rows: [][]any{{int64(2), int64(3), int64(748), "10", int64(2)}, {int64(2), int64(3), int64(748), "10", int64(2)}}, pending: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			rows := sqlmock.NewRowsWithColumnDefinition(
				sqlmock.NewColumn("vuser").OfType("VARCHAR", ""),
				sqlmock.NewColumn("vtoday").OfType("BIGINT", int64(0)),
				sqlmock.NewColumn("vyestaday").OfType("BIGINT", int64(0)),
				sqlmock.NewColumn("vtotal").OfType("BIGINT", int64(0)),
				sqlmock.NewColumn("vmonth").OfType("VARCHAR", ""),
				sqlmock.NewColumn("vweek").OfType("BIGINT", int64(0)),
			)
			for _, row := range tc.rows {
				rows.AddRow("WAP ", row[0], row[1], row[2], row[3], row[4])
			}
			mock.ExpectQuery(wapCountSQL).WillReturnRows(rows)
			c := &WAPBLLConnection{Users: Users{DB: db, Timeout: time.Second}}
			data, err := c.QueryCount(context.Background(), 1, legacy.TextFromString("select top 1 vtoday,vyestaday,vtotal,vmonth,vweek from vcount where vuser='wap'"))
			if tc.pending {
				if data != nil || !errors.Is(err, auth.ErrWAPCountPending) {
					t.Fatal("multiple rows invented an original TOP winner", data, err)
				}
			} else {
				if err != nil || data == nil || data.Tables == nil || len(data.Tables.Values) != 1 || len(data.Tables.Values[0].Rows.Values) != len(tc.rows) {
					t.Fatal("provider dataset shape differs", data, err)
				}
				if len(tc.rows) != 0 {
					for n, name := range wapCountColumns {
						cell := data.Tables.Values[0].Rows.Values[0].Cells[name]
						switch value := tc.rows[0][n].(type) {
						case nil:
							if _, ok := cell.(*auth.WAPCountDBNull); !ok {
								t.Fatal("NULL became zero, string or nil", cell)
							}
						case int64:
							if !reflect.DeepEqual(cell, &auth.WAPCountInt64{Value: value}) {
								t.Fatal("BIGINT was preformatted or narrowed", cell)
							}
						case string:
							if !reflect.DeepEqual(cell, &auth.WAPCountString{Value: legacy.TextFromString(value)}) {
								t.Fatal("vmonth string was coerced to integer", cell)
							}
						}
					}
				}
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
