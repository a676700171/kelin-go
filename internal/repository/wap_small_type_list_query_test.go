package repository

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type smallTypeNativeBox struct {
	Type, Value string
	UTF16       legacy.Text
}

type smallTypeNativeListCase struct {
	Name      string
	Arguments []smallTypeNativeBox
	Result    []map[string]smallTypeNativeBox
	Exception *struct{ Type string }
}

type smallTypeNativeListFixture struct {
	SourceHash string                           `json:"source_sha256"`
	NativeHash string                           `json:"native_receipt_sha256"`
	Rows       []map[string]*smallTypeNativeBox `json:"seed_rows"`
	Cases      []smallTypeNativeListCase
	Collation  []map[string]smallTypeNativeBox
}

func loadSmallTypeNativeList(t *testing.T) smallTypeNativeListFixture {
	t.Helper()
	raw, err := os.ReadFile("testdata/csharp_wap_small_type_native_list.json.gz")
	if err != nil {
		t.Fatal(err)
	}
	r, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	raw, err = io.ReadAll(r)
	closeErr := r.Close()
	if err != nil || closeErr != nil {
		t.Fatal(err, closeErr)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "DEA2B7BC04A4B9B7113A3BA527C6D970E229538884E8FE0AFC09CC44173F9F35" {
		t.Fatal("derived original native list receipt changed")
	}
	var f smallTypeNativeListFixture
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	if f.SourceHash != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || f.NativeHash != "9647CC153BA6B2FE39168A9750124897DD02DED178C64DD78336D7BD1A1F9A18" || len(f.Rows) != 131 || len(f.Cases) != 6 || len(f.Collation) != 20 {
		t.Fatal("native list fixture scope changed")
	}
	return f
}

func smallTypeNativeValue(t *testing.T, box *smallTypeNativeBox) driver.Value {
	t.Helper()
	if box == nil {
		return nil
	}
	if box.Type == "System.String" {
		return box.UTF16.String()
	}
	if box.Type == "System.Int64" || box.Type == "System.Int32" {
		n, err := strconv.ParseInt(box.Value, 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	t.Fatalf("unsupported original seed box: %#v", box)
	return nil
}

func smallTypeNativeSnapshot(m *auth.WAPSmallTypeModel) map[string]smallTypeNativeBox {
	out := map[string]smallTypeNativeBox{}
	for name, n := range map[string]int64{"id": m.ID, "siteid": m.SiteID, "maker": m.Maker, "rank": m.Rank} {
		out[name] = smallTypeNativeBox{Type: "System.Int64", Value: strconv.FormatInt(n, 10)}
	}
	out["subclassName"] = smallTypeNativeBox{Type: "System.String", UTF16: m.SubclassName}
	out["systype"] = smallTypeNativeBox{Type: "System.String", UTF16: m.SysType}
	return out
}

func smallTypeNativeRows(t *testing.T, f smallTypeNativeListFixture, empty bool) *sqlmock.Rows {
	t.Helper()
	columns := []*sqlmock.Column{}
	for i, name := range smallTypeListColumns {
		typ := []string{"BIGINT", "BIGINT", "VARCHAR", "BIGINT", "BIGINT", "VARCHAR", "DATETIME", "INT"}[i]
		columns = append(columns, sqlmock.NewColumn(name).OfType(typ, ""))
	}
	rows := sqlmock.NewRowsWithColumnDefinition(columns...)
	if !empty {
		for _, r := range f.Rows {
			values := []driver.Value{}
			for _, name := range smallTypeListColumns {
				values = append(values, smallTypeNativeValue(t, r[name]))
			}
			rows.AddRow(values...)
		}
	}
	return rows
}

func smallTypeCapturedDDL(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile("testdata/captured_wap_small_type_mysql_ddl.txt")
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "6EC3775107768C4A7F69E9556A52615E6337DA1DD2111161D3A79C37CE8A9270" {
		t.Fatal("captured full MySQL smallType DDL changed")
	}
	return string(raw)
}

func smallTypeExpectGuard(mock sqlmock.Sqlmock, ddl string) {
	mock.ExpectQuery(regexp.QuoteMeta(bbsUpdateSessionSQL)).WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "auto", "client", "connection", "results", "catalog", "roles", "packet"}).AddRow("STRICT_TRANS_TABLES", "+08:00", 1, "utf8mb4", "utf8mb4", "utf8mb4", "kelin", "NONE", int64(67108864)))
	mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `wap2_smalltype`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow("wap2_smalltype", ddl))
}

func smallTypeParams(t *testing.T, total, size, index int64, direction int32, where string) []*auth.WAPSmallTypeParameter {
	t.Helper()
	var parameters []*auth.WAPSmallTypeParameter
	_, err := auth.WAPSmallTypeGetListVo(size, index, legacy.TextFromString(where), legacy.TextFromString("*"), legacy.TextFromString("id"), total, direction, auth.WAPSmallTypeDALListSteps{
		Connection: func() (any, error) { return nil, nil }, ExecuteDataset: func(_ any, _ int32, _ legacy.Text, p []*auth.WAPSmallTypeParameter) (*auth.WAPCounterDataset, error) {
			parameters = p
			return nil, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return parameters
}

func TestWAPSmallTypeListQueryOriginalNativeCases(t *testing.T) {
	f := loadSmallTypeNativeList(t)
	for _, c := range f.Cases {
		t.Run(c.Name, func(t *testing.T) {
			if c.Exception != nil {
				t.Fatal("native list case failed", c.Exception)
			}
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			smallTypeExpectGuard(mock, smallTypeCapturedDDL(t))
			mock.ExpectQuery(regexp.QuoteMeta(smallTypeListCandidatesSQL)).WillReturnRows(smallTypeNativeRows(t, f, c.Name == "empty-list")).RowsWillBeClosed()
			conn := &WAPBLLConnection{CommandDB: db}
			runtime := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) { return conn, nil }}
			b, err := runtime.NewSmallTypeBLL(context.Background(), legacy.TextFromString("saved-native-counterpart"))
			if err != nil {
				t.Fatal(err)
			}
			size, _ := strconv.ParseInt(c.Arguments[0].Value, 10, 64)
			index, _ := strconv.ParseInt(c.Arguments[1].Value, 10, 64)
			total, _ := strconv.ParseInt(c.Arguments[5].Value, 10, 64)
			direction, _ := strconv.ParseInt(c.Arguments[6].Value, 10, 32)
			list, err := b.GetListVo(size, index, c.Arguments[2].UTF16, c.Arguments[3].UTF16, c.Arguments[4].UTF16, total, int32(direction))
			if err != nil {
				t.Fatal(err)
			}
			var result []map[string]smallTypeNativeBox
			if list != nil {
				result = []map[string]smallTypeNativeBox{}
				for _, m := range list.Rows {
					result = append(result, smallTypeNativeSnapshot(m))
				}
			}
			if !reflect.DeepEqual(result, c.Result) {
				t.Fatalf("original native list output differs: got %#v want %#v", result, c.Result)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestWAPSmallTypeListQueryNativeCollationAndDDL(t *testing.T) {
	f := loadSmallTypeNativeList(t)
	for _, row := range f.Collation {
		got, err := smallTypeCardEqual(row["systype"].UTF16.String())
		if err != nil || got != (row["card_equal"].Value == "1") {
			t.Fatal("native systype comparison differs", row, got, err)
		}
	}
	ddl := smallTypeCapturedDDL(t)
	if !smallTypeListDDLProven(ddl) || !smallTypeListDDLProven(strings.Replace(ddl, "AUTO_INCREMENT=102", "AUTO_INCREMENT=2147483649", 1)) {
		t.Fatal("full DDL identity normalization failed")
	}
	explicitCharset := strings.ReplaceAll(ddl, " COLLATE utf8mb4_bin NOT NULL,", " CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,")
	if !smallTypeListDDLProven(explicitCharset) {
		t.Fatal("actual recreated table's explicit equivalent UTF8 charset rejected")
	}
	for _, edit := range [][2]string{{"CHARACTER SET utf8mb4", "CHARACTER SET utf8mb3"}, {"varchar(200)", "varchar(201)"}, {"COLLATE utf8mb4_bin NOT NULL", "COLLATE utf8mb4_general_ci NOT NULL"}, {"NOT NULL,", "DEFAULT '',"}} {
		if smallTypeListDDLProven(strings.Replace(explicitCharset, edit[0], edit[1], 1)) {
			t.Fatal("unexpected explicit charset DDL accepted", edit)
		}
	}
	for _, edit := range [][2]string{{"bigint NOT NULL", "bigint unsigned NOT NULL"}, {"varchar(200)", "varchar(201)"}, {"datetime(3)", "datetime"}, {"utf8mb4_bin", "utf8mb4_general_ci"}, {"DEFAULT '0'", "DEFAULT '1'"}, {"PRIMARY KEY (`id`)", "KEY (`id`)"}} {
		if smallTypeListDDLProven(strings.Replace(ddl, edit[0], edit[1], 1)) {
			t.Fatal("unexpected full DDL accepted", edit)
		}
	}
	if _, err := smallTypeCardEqual("card\u200b"); !errors.Is(err, auth.ErrWAPSmallTypeListPending) {
		t.Fatal("unproved Unicode comparison became binary false", err)
	}
}

func TestWAPSmallTypeListQueryPendingDomainAndOpenOrdering(t *testing.T) {
	for _, where := range []string{" siteid = 1000 and systype='card'", "siteid=+0001000 and systype='CARD'", "siteid=-1 and systype='card'"} {
		p := smallTypeParams(t, 100, 100, 1, 0, where)
		if plan, err := planSmallTypeList(1, legacy.TextFromString(auth.WAPSmallTypeListCommand), p); err != nil || plan.first != 100 || plan.last != 100 {
			t.Fatal(plan, err)
		}
	}
	for _, where := range []string{"siteid='1000' and systype='card'", "siteid=1.9 and systype='card'", "siteid=1000 and systype='card';delete from wap2_smalltype", "siteid=1000 or 1=1 and systype='card'"} {
		if _, err := planSmallTypeList(1, legacy.TextFromString(auth.WAPSmallTypeListCommand), smallTypeParams(t, 100, 100, 1, 0, where)); !errors.Is(err, auth.ErrWAPSmallTypeListPending) {
			t.Fatal("raw unproved grammar accepted", where, err)
		}
	}
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	db.Close()
	if _, err := (&WAPBLLConnection{CommandDB: db}).QueryWAPSmallTypeList(context.Background(), 0, nil, nil); err == nil || errors.Is(err, auth.ErrWAPSmallTypeListPending) {
		t.Fatal("Open must fail before malformed parameter plan", err)
	}
	for _, stage := range []string{"session", "ddl", "query"} {
		t.Run(stage, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			failure := errors.New(stage)
			if stage == "session" {
				mock.ExpectQuery(regexp.QuoteMeta(bbsUpdateSessionSQL)).WillReturnError(failure)
			} else {
				mock.ExpectQuery(regexp.QuoteMeta(bbsUpdateSessionSQL)).WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "auto", "client", "connection", "results", "catalog", "roles", "packet"}).AddRow("STRICT_TRANS_TABLES", "+08:00", 1, "utf8mb4", "utf8mb4", "utf8mb4", "kelin", "NONE", int64(67108864)))
				if stage == "ddl" {
					mock.ExpectQuery("SHOW CREATE TABLE").WillReturnError(failure)
				} else {
					mock.ExpectQuery("SHOW CREATE TABLE").WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow("wap2_smalltype", smallTypeCapturedDDL(t)))
					mock.ExpectQuery(regexp.QuoteMeta(smallTypeListCandidatesSQL)).WillReturnError(failure)
				}
			}
			if _, err := (&WAPBLLConnection{CommandDB: db}).QueryWAPSmallTypeList(context.Background(), 1, legacy.TextFromString(auth.WAPSmallTypeListCommand), smallTypeParams(t, 100, 100, 1, 0, "siteid=1000 and systype='card'")); err != failure {
				t.Fatal("actual read failure replaced", err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestWAPSmallTypeListQueryReadProfileAndStoredBoundaries(t *testing.T) {
	for _, field := range []string{"mode", "auto", "client", "connection", "results", "catalog", "roles", "ddl"} {
		t.Run(field, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			values := []driver.Value{"STRICT_TRANS_TABLES", "+08:00", 1, "utf8mb4", "utf8mb4", "utf8mb4", "kelin", "NONE", int64(67108864)}
			positions := map[string]int{"mode": 0, "auto": 2, "client": 3, "connection": 4, "results": 5, "catalog": 6, "roles": 7}
			if field != "ddl" {
				values[positions[field]] = ""
				if field == "auto" {
					values[2] = 0
				}
			}
			mock.ExpectQuery(regexp.QuoteMeta(bbsUpdateSessionSQL)).WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "auto", "client", "connection", "results", "catalog", "roles", "packet"}).AddRow(values...))
			if field == "ddl" {
				mock.ExpectQuery("SHOW CREATE TABLE").WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow("wap2_smalltype", strings.Replace(smallTypeCapturedDDL(t), "varchar(200)", "varchar(201)", 1)))
			}
			_, err = (&WAPBLLConnection{CommandDB: db}).QueryWAPSmallTypeList(context.Background(), 1, legacy.TextFromString(auth.WAPSmallTypeListCommand), smallTypeParams(t, 100, 100, 1, 0, "siteid=1000 and systype='card'"))
			if !errors.Is(err, auth.ErrWAPSmallTypeListPending) {
				t.Fatal("unproved read profile reached table SELECT", err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
	for _, stage := range []string{"projection", "unsigned-type", "driver-row-error", "duplicate-id", "descending-candidates", "invalid-number", "selected-wide-name", "unselected-wide-name", "unknown-comparison-before-TOP"} {
		t.Run(stage, func(t *testing.T) {
			f := loadSmallTypeNativeList(t)
			names := slices.Clone(smallTypeListColumns)
			types := []string{"BIGINT", "BIGINT", "VARCHAR", "BIGINT", "BIGINT", "VARCHAR", "DATETIME", "INT"}
			switch stage {
			case "projection":
				names[7] = "unexpected"
			case "unsigned-type":
				types[0] = "UNSIGNED BIGINT"
			case "duplicate-id":
				f.Rows[1]["id"] = f.Rows[0]["id"]
			case "descending-candidates":
				f.Rows[0], f.Rows[1] = f.Rows[1], f.Rows[0]
			case "selected-wide-name":
				f.Rows[0]["subclassName"] = &smallTypeNativeBox{Type: "System.String", UTF16: legacy.TextFromString(strings.Repeat("x", 201))}
			case "unselected-wide-name":
				f.Rows[100]["subclassName"] = &smallTypeNativeBox{Type: "System.String", UTF16: legacy.TextFromString(strings.Repeat("x", 201))}
			case "unknown-comparison-before-TOP":
				f.Rows[100]["siteid"] = &smallTypeNativeBox{Type: "System.Int64", Value: "1000"}
				f.Rows[100]["systype"] = &smallTypeNativeBox{Type: "System.String", UTF16: legacy.TextFromString("card\u200b")}
			}
			var columns []*sqlmock.Column
			for i, name := range names {
				columns = append(columns, sqlmock.NewColumn(name).OfType(types[i], ""))
			}
			rows := sqlmock.NewRowsWithColumnDefinition(columns...)
			for i, row := range f.Rows {
				var values []driver.Value
				for _, name := range smallTypeListColumns {
					values = append(values, smallTypeNativeValue(t, row[name]))
				}
				if stage == "invalid-number" && i == 0 {
					values[0] = "+100"
				}
				rows.AddRow(values...)
			}
			failure := errors.New("actual rows.Next driver failure")
			if stage == "driver-row-error" {
				rows.RowError(1, failure)
			}
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			smallTypeExpectGuard(mock, smallTypeCapturedDDL(t))
			mock.ExpectQuery(regexp.QuoteMeta(smallTypeListCandidatesSQL)).WillReturnRows(rows).RowsWillBeClosed()
			_, err = (&WAPBLLConnection{CommandDB: db}).QueryWAPSmallTypeList(context.Background(), 1, legacy.TextFromString(auth.WAPSmallTypeListCommand), smallTypeParams(t, 100, 100, 1, 0, "siteid=1000 and systype='card'"))
			switch stage {
			case "unselected-wide-name":
				if err != nil {
					t.Fatal("unselected model was mapped before TOP", err)
				}
			case "driver-row-error":
				if err != failure {
					t.Fatal("actual rows error replaced", err)
				}
			default:
				if !errors.Is(err, auth.ErrWAPSmallTypeListPending) {
					t.Fatal("unproved storage accepted", stage, err)
				}
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
