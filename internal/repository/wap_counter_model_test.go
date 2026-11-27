package repository

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"database/sql/driver"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type counterSQLCell struct {
	Kind, Number, Hex string
	Text              legacy.Text
	Ticks             int64
	ParsedTicks       int64       `json:"parsed_ticks"`
	DateKind          string      `json:"date_kind"`
	CLRText           legacy.Text `json:"clr_text"`
}

type counterSQLDataset struct {
	Tables []struct {
		Columns []struct {
			Name    string
			CLRType string `json:"clr_type"`
		}
		Rows [][]counterSQLCell
	}
}

type counterSQLFixture struct {
	Wire []struct {
		Input    legacy.Text
		Original struct {
			Dataset   counterSQLDataset
			Exception json.RawMessage
		}
	}
	Comparison []struct {
		Stored, Requested legacy.Text
		StoredType        string `json:"stored_type"`
		Matched           bool
	}
	Source []struct {
		Input           legacy.Text
		Top, Candidates counterSQLDataset
	}
	SourceBefore counterSQLDataset `json:"source_before"`
	SourceAfter  counterSQLDataset `json:"source_after"`
	SchemaBefore json.RawMessage   `json:"schema_before"`
	SchemaAfter  json.RawMessage   `json:"schema_after"`
}

func readCounterSQLFixture(t *testing.T, ascii bool) counterSQLFixture {
	t.Helper()
	name, hash := "sql_wap_counter_parameter.json", "9D998270EF19F58D4C5642B8248C2E5063DD59CF69EAC89EA9B084B8A124B57C"
	if ascii {
		name, hash = "sql_wap_counter_parameter_ascii.json", "AE40C37B319418B4661D9B3C8AF44472EE5386A5DFEFF214C754298BB39E3F10"
	}
	raw, err := os.ReadFile("../legacy/testdata/" + name)
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != hash {
		t.Fatal("original counter SQL evidence changed", err)
	}
	var f counterSQLFixture
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(f.SourceBefore, f.SourceAfter) || !slices.Equal(f.SchemaBefore, f.SchemaAfter) {
		t.Fatal("original capture changed source data/schema")
	}
	return f
}

func counterTestParameter(value legacy.Text) []*auth.WAPCounterParameter {
	return []*auth.WAPCounterParameter{{Name: legacy.TextFromString("@UserName"), Type: 22, Size: 50, Value: value}}
}

func TestOriginalWAPCounterParameterAndComparison(t *testing.T) {
	for _, ascii := range []bool{false, true} {
		f := readCounterSQLFixture(t, ascii)
		wantWire, wantAdmit, wantPending := 157, 352, 1017
		if ascii {
			wantWire, wantAdmit, wantPending = 93, 8370, 279
		}
		if len(f.Wire) != wantWire {
			t.Fatal("wire evidence incomplete")
		}
		for i, tc := range f.Wire {
			p := counterTestParameter(tc.Input)
			before := slices.Clone(tc.Input)
			got, err := counterUserParameter(p)
			if err != nil || !slices.Equal(before, p[0].Value) || (p[0].Value == nil) != (tc.Input == nil) {
				t.Fatal("raw parameter changed or coercion failed", i, err)
			}
			if string(tc.Original.Exception) != "null" || len(tc.Original.Dataset.Tables) != 1 || len(tc.Original.Dataset.Tables[0].Rows) != 1 {
				t.Fatal("original helper wire outcome changed", i)
			}
			row := tc.Original.Dataset.Tables[0].Rows[0]
			if tc.Input == nil {
				if got != nil || row[2].Kind != "System.DBNull" {
					t.Fatal("NULL became empty text")
				}
				continue
			}
			if got == nil || !slices.Equal(got, row[2].Text) {
				t.Fatal("original sent text differs", i)
			}
			wire, err := legacy.EncodeSQLVarCharCP936(tc.Input[:min(len(tc.Input), 50)])
			if err != nil || !strings.EqualFold(hex.EncodeToString(wire), row[0].Hex) {
				t.Fatal("Size50/CP936 wire differs", i, err)
			}
		}
		admit, pending := 0, 0
		for _, tc := range f.Comparison {
			if tc.StoredType != "nvarchar(max)" {
				continue
			}
			if tc.Stored != nil && len(tc.Stored) > 50 {
				pending++
				continue
			}
			requested, err := counterUserParameter(counterTestParameter(tc.Requested))
			if err != nil {
				t.Fatal(err)
			}
			left, le := counterComparisonKey(tc.Stored)
			right, re := counterComparisonKey(requested)
			if le != nil || re != nil {
				pending++
				continue
			}
			admit++
			matched := tc.Stored != nil && tc.Requested != nil && left == right
			if matched != tc.Matched {
				t.Fatal("original counter comparison differs")
			}
		}
		if admit != wantAdmit || pending != wantPending {
			t.Fatal("comparison admission changed", admit, pending)
		}
		t.Logf("original counter evidence ASCII=%t: %d wires exact; %d nvarchar comparisons exact, %d explicit pending", ascii, len(f.Wire), admit, pending)
	}
	for _, p := range [][]*auth.WAPCounterParameter{nil, {nil}, {{Name: legacy.TextFromString("@username"), Type: 22, Size: 50}}, {{Name: legacy.TextFromString("@UserName"), Type: 22, Size: 49}}} {
		if _, err := counterUserParameter(p); !errors.Is(err, auth.ErrWAPCounterMapperPending) {
			t.Fatal("invented parameter shape")
		}
	}
}

// sqlmock validates adapter ownership and typed projection, not MySQL behavior.
func counterMockRows() *sqlmock.Rows {
	columns := make([]*sqlmock.Column, 25)
	for i, name := range wapCounterStorageColumns {
		kind, _ := counterColumnKind(i)
		columns[i] = sqlmock.NewColumn(name).OfType(kind, "").Nullable(i != 1)
	}
	return sqlmock.NewRowsWithColumnDefinition(columns...)
}

func counterNullRow(user any) []driver.Value {
	values := make([]driver.Value, 25)
	values[1], values[16] = int64(207), user
	return values
}

func TestWAPCounterStorageOwnerProjectionAndFailures(t *testing.T) {
	for _, tc := range []struct {
		name    string
		input   legacy.Text
		rows    [][]driver.Value
		pending bool
	}{
		{"one", legacy.TextFromString("wap"), [][]driver.Value{counterNullRow("WAP ")}, false},
		{"empty", legacy.TextFromString("missing"), nil, false},
		{"null", nil, nil, false},
		{"null-stored", legacy.TextFromString(""), [][]driver.Value{counterNullRow(nil)}, false},
		{"duplicate", legacy.TextFromString("wap"), [][]driver.Value{counterNullRow("wap"), counterNullRow("WAP ")}, true},
		{"unknown-stored", legacy.TextFromString("wap"), [][]driver.Value{counterNullRow("\u4e2d")}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, m, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			rows := counterMockRows()
			for _, r := range tc.rows {
				rows.AddRow(r...)
			}
			var bound any
			if tc.input != nil {
				bound = tc.input.String()
			}
			m.ExpectQuery(wapCounterReadSQL).WithArgs(bound).WillReturnRows(rows).RowsWillBeClosed()
			owner := &WAPBLLConnection{CommandDB: db}
			got, err := auth.ReadWAPCounterModel2(context.Background(), owner, tc.input, auth.WAPCounterFormattingZhCN())
			if tc.pending {
				if got != nil || !errors.Is(err, auth.ErrWAPCounterMapperPending) {
					t.Fatal("unproved storage became model", err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			if tc.name == "one" {
				n, e := auth.WAPCounterModelNumber(got, "vid")
				if e != nil || n != 207 {
					t.Fatal("typed model missing")
				}
			}
			if err := m.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	db.Close()
	_, want := db.Conn(context.Background())
	_, err = (&WAPBLLConnection{CommandDB: db}).QueryWAPCounterModel2(context.Background(), 99, nil, nil)
	if err == nil || err.Error() != want.Error() {
		t.Fatal("command coercion ran before Open", err)
	}
	if _, err := (&WAPBLLConnection{Users: Users{DB: db}}).QueryWAPCounterModel2(context.Background(), 1, legacy.TextFromString(auth.WAPCounterModel2SQL), counterTestParameter(nil)); !errors.Is(err, auth.ErrWAPCounterMapperPending) {
		t.Fatal("counter used Users.DB instead of saved CommandDB")
	}
}

func TestWAPCounterStorageTypedBoundaries(t *testing.T) {
	values := make([]sql.NullString, 25)
	values[1] = sql.NullString{String: "207", Valid: true}
	for _, tc := range []struct {
		index   int
		value   string
		pending bool
	}{
		{0, "-9223372036854775808", false}, {0, "9223372036854775807", false}, {0, "9223372036854775808", true},
		{0, "+1", true}, {0, "01", true}, {0, "-0", true},
		{24, "-2147483648", false}, {24, "2147483647", false}, {24, "2147483648", true},
		{5, "1900-01-01 00:00:00", false}, {5, "2079-06-06 23:59:00", false},
		{5, "1899-12-31 23:59:00", true}, {5, "2079-06-07 00:00:00", true}, {5, "2012-01-01 00:00:01", true},
		{5, "2012-01-01 00:00:00.0", true}, {5, "2012-02-30 00:00:00", true},
		{8, strings.Repeat("\U0001F600", 50), false}, {8, strings.Repeat("\U0001F600", 51), true},
		{9, strings.Repeat("a", 11), true}, {17, string([]byte{255}), true},
	} {
		v := slices.Clone(values)
		v[tc.index] = sql.NullString{String: tc.value, Valid: true}
		row, err := translateWAPCounterRow(v)
		if tc.pending {
			if row != nil || !errors.Is(err, auth.ErrWAPCounterMapperPending) {
				t.Fatal("storage boundary silently normalized", tc.index, err)
			}
			continue
		}
		if err != nil || row == nil {
			t.Fatal("valid original storage refused", tc.index, err)
		}
		if tc.index == 24 {
			box, ok := row.Cells["HangBiaoShi"].(*auth.WAPCounterInt32)
			if !ok || strconv.FormatInt(int64(box.Value), 10) != tc.value {
				t.Fatal("INT32 lost")
			}
		}
	}
	values[1] = sql.NullString{}
	if _, err := translateWAPCounterRow(values); !errors.Is(err, auth.ErrWAPCounterMapperPending) {
		t.Fatal("nullable vid invented")
	}
}
