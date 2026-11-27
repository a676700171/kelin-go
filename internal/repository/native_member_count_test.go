package repository

import (
	"context"
	"database/sql/driver"
	"errors"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/legacy"
)

func nativeCountTestRepository(t *testing.T) (NativeMemberCountRepository, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		_ = db.Close()
	})
	return NativeMemberCountRepository{DB: db, Timeout: time.Second, Binding: NativeMemberCountBinding{"server", "owned", "actor@host"}}, mock
}

func nativeCountTestDDL(t *testing.T, table string) string {
	t.Helper()
	file := map[string]string{"wap_vcount_everydate": "native_count_everydate_20261115.sql", "wap_vcount_detail": "native_count_detail_20261115.sql", "vcount": "online_visit_vcount_20261107.sql"}[table]
	raw, err := os.ReadFile(filepath.Join("testdata", file))
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(strings.ReplaceAll(string(raw), "\r\n", "\n"))
}

func nativeCountExpectTable(t *testing.T, mock sqlmock.Sqlmock, table string) {
	t.Helper()
	mock.ExpectQuery("SHOW CREATE TABLE `" + table + "`").WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow(table, nativeCountTestDDL(t, table)))
	mock.ExpectQuery("SHOW GRANTS").WillReturnRows(sqlmock.NewRows([]string{"grant"}).AddRow("GRANT ALL PRIVILEGES ON *.* TO `actor`@`host`"))
	if table == "vcount" {
		mock.ExpectQuery("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='vcount'").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	} else {
		mock.ExpectQuery("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE=?").WithArgs(table).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	}
}

func nativeCountExpectOpen(t *testing.T, mock sqlmock.Sqlmock) {
	t.Helper()
	nativeOnlineBinding(mock, "server")
	nativeCountExpectTable(t, mock, "wap_vcount_everydate")
	nativeCountExpectTable(t, mock, "vcount")
	mock.ExpectQuery("SELECT COUNT(*) FROM information_schema.REFERENTIAL_CONSTRAINTS WHERE (CONSTRAINT_SCHEMA=DATABASE() AND TABLE_NAME IN ('wap_vcount_everydate','vcount')) OR (UNIQUE_CONSTRAINT_SCHEMA=DATABASE() AND REFERENCED_TABLE_NAME IN ('wap_vcount_everydate','vcount'))").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
}

func nativeCountTestDaily(id int64) []driver.Value {
	cells := make([]driver.Value, 30)
	for n := range cells {
		cells[n] = int64(0)
	}
	cells[0], cells[1], cells[3], cells[4], cells[29] = id, int64(1000), "2026-11-15 21:00:00.000000", int64(10), nil
	return cells
}

func nativeCountRows(columns []string, records ...[]driver.Value) *sqlmock.Rows {
	rows := sqlmock.NewRows(columns)
	for _, record := range records {
		rows.AddRow(record...)
	}
	return rows
}

func nativeCountIdentity(mock sqlmock.Sqlmock) {
	mock.ExpectQuery("SELECT @@session.auto_increment_increment,@@session.auto_increment_offset").WillReturnRows(sqlmock.NewRows([]string{"inc", "offset"}).AddRow(1, 1))
}

func nativeCountOpenTest(t *testing.T, r NativeMemberCountRepository, mock sqlmock.Sqlmock) NativeMemberCountOperation {
	t.Helper()
	nativeCountExpectOpen(t, mock)
	op, err := r.OpenNativeMemberCount(context.Background(), r.Binding)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := op.Close(); err != nil {
			t.Error(err)
		}
	})
	return op
}

func TestNativeMemberCountSchemaAndParameterShapes(t *testing.T) {
	for _, table := range []string{"wap_vcount_everydate", "wap_vcount_detail"} {
		ddl := nativeCountTestDDL(t, table)
		if !nativeMemberCountDDLProven(table, ddl) {
			t.Fatalf("independent metadata witness rejected: %s", table)
		}
		for _, changed := range []string{strings.Replace(ddl, "bigint NOT NULL", "bigint unsigned NOT NULL", 1), strings.Replace(ddl, "utf8mb4_bin", "utf8mb4_general_ci", 1), strings.Replace(ddl, "datetime(3)", "datetime", 1)} {
			if nativeMemberCountDDLProven(table, changed) {
				t.Fatal("changed storage domain accepted")
			}
		}
	}
	if strings.Count(nativeMemberCountInsertSQL, "?") != 29 || strings.Count(nativeMemberCountUpdateSQL, "?") != 59 || strings.Count(nativeMemberCountDetailInsertSQL, "?") != 21 || !strings.Contains(nativeMemberCountCleanupSQL, "`b`.`id`<`a`.`id`") {
		t.Fatal("complete model or duplicate-retention SQL changed")
	}
	for _, alias := range []string{"a", "b"} {
		if !strings.Contains(nativeMemberCountCleanupSQL, "`"+alias+"`.`everyDate`>=CURRENT_DATE()") ||
			!strings.Contains(nativeMemberCountCleanupSQL, "`"+alias+"`.`everyDate`<CURRENT_DATE()+INTERVAL 1 DAY") {
			t.Fatal("daily cleanup lost its same-day indexed range")
		}
	}
	if strings.Contains(nativeMemberCountCleanupSQL, "DATE(`") || strings.Contains(nativeMemberCountReadSQL, "DATE(`") {
		t.Fatal("daily operations wrap the indexed date column")
	}
	for _, tt := range []struct {
		ns   int
		want string
	}{{0, ".000"}, {1000000, ".000"}, {2000000, ".003"}, {6000000, ".007"}, {999000000, ".000"}} {
		got, err := nativeCountDateArgument(time.Date(2026, 11, 15, 21, 0, 0, tt.ns, legacy.Shanghai()))
		if err != nil || !strings.HasSuffix(got, tt.want) || tt.ns == 999000000 && !strings.Contains(got, "21:00:01") {
			t.Fatalf("SqlDateTime mapping: %s %v", got, err)
		}
	}
}

func TestNativeMemberCountExistingFullCASAndSiteTotals(t *testing.T) {
	r, mock := nativeCountTestRepository(t)
	op := nativeCountOpenTest(t, r, mock)
	cells := nativeCountTestDaily(7)
	mock.ExpectExec(nativeMemberCountCleanupSQL).WithArgs(int64(1000), int64(0)).WillReturnResult(sqlmock.NewResult(0, 2))
	mock.ExpectQuery(nativeMemberCountReadSQL).WithArgs(int64(1000), int64(0)).WillReturnRows(nativeCountRows(nativeMemberCountColumns, cells))
	before, receipt, err := op.ReadDaily(1000, 0)
	if err != nil || !receipt.Confirmed || receipt.Affected != 2 || before.Model.Marker != 0 {
		t.Fatalf("daily read: %#v %v", receipt, err)
	}
	row := before.Model
	row.Counters[0]++
	row.Date = time.Date(2026, 11, 15, 21, 1, 0, 0, legacy.Shanghai())
	values, expected, err := nativeCountDailyValues(row)
	if err != nil {
		t.Fatal(err)
	}
	args := append(values, nativeCountCellArgs(before.cells[:])...)
	driverArgs := make([]driver.Value, len(args))
	for n := range args {
		driverArgs[n] = args[n]
	}
	mock.ExpectExec(nativeMemberCountUpdateSQL).WithArgs(driverArgs...).WillReturnResult(sqlmock.NewResult(0, 1))
	expected[0] = before.cells[0]
	fresh := make([]driver.Value, 30)
	for n := range expected {
		fresh[n] = expected[n].String
	}
	mock.ExpectQuery(nativeMemberCountReadIDSQL).WithArgs(int64(7)).WillReturnRows(nativeCountRows(nativeMemberCountColumns, fresh))
	if id, receipt, err := op.SaveDaily(before, row); err != nil || id != 7 || !receipt.Confirmed {
		t.Fatalf("full CAS/readback: %#v %v", receipt, err)
	}
	totals := make([]driver.Value, 25)
	totals[1], totals[4], totals[7], totals[16] = int64(9), int64(100), nil, "owner"
	key, _ := wapVuserComparisonKey("owner")
	mock.ExpectQuery(nativeMemberCountTotalsReadSQL).WithArgs(key).WillReturnRows(nativeCountRows(nativeMemberCountTotalsColumns, totals))
	query := "UPDATE `vcount` SET `vtotal`=CAST(`vtotal` AS DECIMAL(38,0))+CAST(? AS DECIMAL(38,0)),`vtotal1`=CAST(`vtotal1` AS DECIMAL(38,0))+1 WHERE " + nativeCountCAS(nativeMemberCountTotalsColumns, map[string]bool{"vstarttime": true, "vdate": true, "vregtime": true})
	mock.ExpectExec(query).WillReturnResult(sqlmock.NewResult(0, 1))
	freshTotals := slices.Clone(totals)
	freshTotals[4] = int64(103)
	mock.ExpectQuery(nativeMemberCountTotalsReadSQL).WithArgs(key).WillReturnRows(nativeCountRows(nativeMemberCountTotalsColumns, freshTotals))
	if receipt, err := op.AddSiteTotals(legacy.TextFromString("owner"), 3, true); err != nil || !receipt.Confirmed {
		t.Fatalf("totals NULL/untouched fields: %#v %v", receipt, err)
	}
}

func TestNativeMemberCountNewInsertAndDetailFullReadback(t *testing.T) {
	r, mock := nativeCountTestRepository(t)
	op := nativeCountOpenTest(t, r, mock)
	mock.ExpectExec(nativeMemberCountCleanupSQL).WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery(nativeMemberCountReadSQL).WillReturnRows(nativeCountRows(nativeMemberCountColumns))
	before, _, err := op.ReadDaily(1000, 0)
	if err != nil || before != nil {
		t.Fatal(err)
	}
	row := NativeMemberCountDaily{SiteID: 1000, Date: time.Date(2026, 11, 15, 21, 0, 0, 0, legacy.Shanghai())}
	row.Counters[0] = 1
	nativeCountIdentity(mock)
	mock.ExpectExec(nativeMemberCountInsertSQL).WillReturnResult(sqlmock.NewResult(11, 1))
	_, expected, _ := nativeCountDailyValues(row)
	expected[0].String, expected[0].Valid = "11", true
	cells := make([]driver.Value, 30)
	for n := range cells {
		cells[n] = expected[n].String
	}
	mock.ExpectQuery(nativeMemberCountReadIDSQL).WithArgs(int64(11)).WillReturnRows(nativeCountRows(nativeMemberCountColumns, cells))
	if id, receipt, err := op.SaveDaily(nil, row); err != nil || id != 11 || !receipt.Confirmed {
		t.Fatalf("new daily: %#v %v", receipt, err)
	}
	key, _ := wapVuserComparisonKey("owner")
	mock.ExpectQuery(nativeMemberCountTotalsReadSQL).WithArgs(key).WillReturnRows(nativeCountRows(nativeMemberCountTotalsColumns))
	mock.ExpectExec("UPDATE `vcount` SET `vtotal`=CAST(`vtotal` AS DECIMAL(38,0))+CAST(? AS DECIMAL(38,0)) WHERE "+vcountVisitStoredKeySQL("`vuser`")+"=CAST(? AS BINARY)").WithArgs(int64(1), key).WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery(nativeMemberCountTotalsReadSQL).WithArgs(key).WillReturnRows(nativeCountRows(nativeMemberCountTotalsColumns))
	if receipt, err := op.AddSiteTotals(legacy.TextFromString("owner"), 1, false); err != nil || !receipt.Confirmed {
		t.Fatal(err)
	}
	nativeCountExpectTable(t, mock, "wap_vcount_detail")
	nativeCountIdentity(mock)
	model := NativeMemberCountDetail{SiteID: 1000, BookID: 11, UserID: 1001, Date: row.Date, URL: legacy.TextFromString("/wapindex.html"), WelcomeURL: legacy.Text{}, From: legacy.TextFromString("direct"), Search: legacy.Text{}, SearchKey: legacy.Text{}, UA: legacy.TextFromString("UA"), Browser: legacy.TextFromString("safari"), IP: legacy.TextFromString("127.0.0.1"), City1: legacy.Text{}, City2: legacy.Text{}, Network: legacy.Text{}, Mobile: legacy.Text{}, GUID: legacy.TextFromString("0000000000000000"), ClassName: legacy.TextFromString("name"), Title: legacy.TextFromString("title")}
	// The detail caller discards the old Int32 return; the real row can use its
	// full BIGINT identity, including an ID which the source catch would ignore.
	id := int64(math.MaxInt32) + 1
	mock.ExpectExec(nativeMemberCountDetailInsertSQL).WillReturnResult(sqlmock.NewResult(id, 1))
	detail := []driver.Value{id, int64(1000), int64(0), int64(11), "/wapindex.html", "", "direct", "", "", "UA", "safari", "127.0.0.1", "", "", "", "2026-11-15 21:00:00.000000", int64(0), "", "0000000000000000", int64(1001), "name", "title"}
	mock.ExpectQuery(nativeMemberCountDetailReadSQL).WithArgs(id).WillReturnRows(nativeCountRows(nativeMemberCountDetailColumns, detail))
	if receipt, err := op.InsertDetail(model); err != nil || !receipt.Confirmed {
		t.Fatalf("detail full projection: %#v %v", receipt, err)
	}
}

func TestNativeMemberCountPartialFailureNeverReplays(t *testing.T) {
	for _, stage := range []string{"cleanup", "read", "CAS", "id-overflow"} {
		t.Run(stage, func(t *testing.T) {
			r, mock := nativeCountTestRepository(t)
			op := nativeCountOpenTest(t, r, mock)
			failure := errors.New("controlled failure")
			if stage == "cleanup" {
				mock.ExpectExec(nativeMemberCountCleanupSQL).WillReturnError(failure)
			} else {
				mock.ExpectExec(nativeMemberCountCleanupSQL).WillReturnResult(sqlmock.NewResult(0, 1))
				if stage == "read" {
					mock.ExpectQuery(nativeMemberCountReadSQL).WillReturnError(failure)
				} else if stage == "CAS" {
					mock.ExpectQuery(nativeMemberCountReadSQL).WillReturnRows(nativeCountRows(nativeMemberCountColumns, nativeCountTestDaily(7)))
				} else {
					mock.ExpectQuery(nativeMemberCountReadSQL).WillReturnRows(nativeCountRows(nativeMemberCountColumns))
				}
			}
			before, receipt, err := op.ReadDaily(1000, 0)
			if stage == "cleanup" || stage == "read" {
				if err == nil || !receipt.Attempted {
					t.Fatal("cleanup partial lost")
				}
				if _, _, err := op.ReadDaily(1000, 0); err == nil {
					t.Fatal("replayed failed stage")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			row := NativeMemberCountDaily{SiteID: 1000, Date: time.Date(2026, 11, 15, 21, 0, 0, 0, legacy.Shanghai())}
			row.Counters[0] = 12
			if before != nil {
				row.ID = before.Model.ID
				mock.ExpectExec(nativeMemberCountUpdateSQL).WillReturnResult(sqlmock.NewResult(0, 0))
				mock.ExpectQuery(nativeMemberCountReadIDSQL).WillReturnRows(nativeCountRows(nativeMemberCountColumns, nativeCountTestDaily(7)))
			} else {
				nativeCountIdentity(mock)
				mock.ExpectExec(nativeMemberCountInsertSQL).WillReturnResult(sqlmock.NewResult(int64(math.MaxInt32)+1, 1))
			}
			if _, receipt, err := op.SaveDaily(before, row); err == nil || receipt.Confirmed || !receipt.Attempted {
				t.Fatalf("partial save confirmed: %#v %v", receipt, err)
			}
			if _, _, err := op.SaveDaily(before, row); err == nil {
				t.Fatal("replayed uncertain daily write")
			}
		})
	}
}

func TestNativeMemberCountBindingDuplicateAndClosedLease(t *testing.T) {
	r, mock := nativeCountTestRepository(t)
	wrong := r.Binding
	wrong.Actor = "wrong"
	if _, err := r.OpenNativeMemberCount(context.Background(), wrong); !errors.Is(err, ErrNativeMemberCountUnavailable) {
		t.Fatal("wrong actor accepted")
	}
	op := nativeCountOpenTest(t, r, mock)
	mock.ExpectExec(nativeMemberCountCleanupSQL).WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery(nativeMemberCountReadSQL).WillReturnRows(nativeCountRows(nativeMemberCountColumns, nativeCountTestDaily(1), nativeCountTestDaily(2)))
	if _, receipt, err := op.ReadDaily(1000, 0); err == nil || receipt.Confirmed {
		t.Fatal("external duplicate race accepted")
	}
	if err := op.Close(); err != nil {
		t.Fatal(err)
	}
	if _, _, err := op.ReadDaily(1000, 0); err == nil {
		t.Fatal("closed lease executed SQL")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := r.OpenNativeMemberCount(ctx, r.Binding); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled pool: %v", err)
	}
}
