package repository

import (
	"context"
	"database/sql/driver"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/legacy"
)

func openNativeLinkCountTest(t *testing.T, repo NativeMemberCountRepository, mock sqlmock.Sqlmock, link int64) NativeMemberCountOperation {
	t.Helper()
	nativeCountExpectOpen(t, mock)
	op, err := OpenNativeLinkCount(context.Background(), repo, repo.Binding, NativeLinkCountScope{SiteID: 1000, LinkID: link})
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

func nativeLinkCountValues(values []any) []driver.Value {
	out := make([]driver.Value, len(values))
	for i, v := range values {
		out[i] = v
	}
	return out
}

func expectNativeLinkCountEmptyTotals(mock sqlmock.Sqlmock) {
	key, _ := wapVuserComparisonKey("wap")
	mock.ExpectQuery(nativeMemberCountTotalsReadSQL).WithArgs(key).WillReturnRows(nativeCountRows(nativeMemberCountTotalsColumns))
	mock.ExpectExec("UPDATE `vcount` SET `vtotal`=CAST(`vtotal` AS DECIMAL(38,0))+CAST(? AS DECIMAL(38,0)) WHERE "+vcountVisitStoredKeySQL("`vuser`")+"=CAST(? AS BINARY)").WithArgs(int64(1), key).WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery(nativeMemberCountTotalsReadSQL).WithArgs(key).WillReturnRows(nativeCountRows(nativeMemberCountTotalsColumns))
}

func TestNativeLinkCountRepositoryExactCleanupReadCASAndScope(t *testing.T) {
	r, mock := nativeCountTestRepository(t)
	op := openNativeLinkCountTest(t, r, mock, 73)
	for _, scope := range [][2]int64{{1000, 0}, {2000, 73}, {1000, 74}} {
		if _, receipt, err := op.ReadDaily(scope[0], scope[1]); err == nil || receipt.Attempted {
			t.Fatal("cross type/site reached cleanup")
		}
	}
	cells := nativeCountTestDaily(7)
	cells[2] = int64(73)
	mock.ExpectExec(nativeMemberCountCleanupSQL).WithArgs(int64(1000), int64(73)).WillReturnResult(sqlmock.NewResult(0, 2))
	mock.ExpectQuery(nativeMemberCountReadSQL).WithArgs(int64(1000), int64(73)).WillReturnRows(nativeCountRows(nativeMemberCountColumns, cells))
	before, receipt, err := op.ReadDaily(1000, 73)
	if err != nil || !receipt.Confirmed || receipt.Affected != 2 || before.Model.Types != 73 {
		t.Fatal("typed cleanup/read mapping differs", err)
	}
	row := before.Model
	row.Counters[0]++
	row.Date = time.Date(2026, 11, 15, 21, 1, 0, 0, legacy.Shanghai())
	wrong := row
	wrong.Types = 0
	if _, receipt, err := op.SaveDaily(before, wrong); err == nil || receipt.Attempted {
		t.Fatal("member0 injected into typed link CAS")
	}
	values, expected, err := nativeCountDailyValues(row)
	if err != nil {
		t.Fatal(err)
	}
	args := append(values, nativeCountCellArgs(before.cells[:])...)
	mock.ExpectExec(nativeMemberCountUpdateSQL).WithArgs(nativeLinkCountValues(args)...).WillReturnResult(sqlmock.NewResult(0, 1))
	expected[0] = before.cells[0]
	fresh := make([]driver.Value, len(expected))
	for i := range expected {
		fresh[i] = expected[i].String
	}
	mock.ExpectQuery(nativeMemberCountReadIDSQL).WithArgs(int64(7)).WillReturnRows(nativeCountRows(nativeMemberCountColumns, fresh))
	if id, receipt, err := op.SaveDaily(before, row); err != nil || id != 7 || !receipt.Confirmed {
		t.Fatal("typed full CAS/readback failed", err)
	}
	if receipt, err := op.AddSiteTotals(legacy.TextFromString("other"), 1, false); err == nil || receipt.Attempted {
		t.Fatal("foreign site totals owner accepted")
	}
	expectNativeLinkCountEmptyTotals(mock)
	if receipt, err := op.AddSiteTotals(legacy.TextFromString("wap"), 1, false); err != nil || !receipt.Confirmed {
		t.Fatal("source totals execution missing", err)
	}
}

func TestNativeLinkCountRepositoryInsertAndFullTypedDetailReadback(t *testing.T) {
	r, mock := nativeCountTestRepository(t)
	op := openNativeLinkCountTest(t, r, mock, 73)
	mock.ExpectExec(nativeMemberCountCleanupSQL).WithArgs(int64(1000), int64(73)).WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery(nativeMemberCountReadSQL).WithArgs(int64(1000), int64(73)).WillReturnRows(nativeCountRows(nativeMemberCountColumns))
	before, _, err := op.ReadDaily(1000, 73)
	if err != nil || before != nil {
		t.Fatal(err)
	}
	row := NativeMemberCountDaily{SiteID: 1000, Types: 73, Date: time.Date(2026, 11, 15, 21, 0, 0, 0, legacy.Shanghai())}
	row.Counters[0] = 1
	values, expected, err := nativeCountDailyValues(row)
	if err != nil {
		t.Fatal(err)
	}
	nativeCountIdentity(mock)
	mock.ExpectExec(nativeMemberCountInsertSQL).WithArgs(nativeLinkCountValues(values)...).WillReturnResult(sqlmock.NewResult(11, 1))
	expected[0].String, expected[0].Valid = "11", true
	cells := make([]driver.Value, len(expected))
	for i := range cells {
		cells[i] = expected[i].String
	}
	mock.ExpectQuery(nativeMemberCountReadIDSQL).WithArgs(int64(11)).WillReturnRows(nativeCountRows(nativeMemberCountColumns, cells))
	if id, receipt, err := op.SaveDaily(nil, row); err != nil || id != 11 || !receipt.Confirmed {
		t.Fatal("new typed daily/readback missing", err)
	}
	expectNativeLinkCountEmptyTotals(mock)
	if _, err := op.AddSiteTotals(legacy.TextFromString("wap"), 1, false); err != nil {
		t.Fatal(err)
	}
	model := NativeMemberCountDetail{SiteID: 1000, Types: 73, BookID: 11, UserID: 0, Date: row.Date, URL: legacy.TextFromString("/link/gourl.html?id=1000_73"), WelcomeURL: legacy.Text{}, From: legacy.TextFromString("direct"), Search: legacy.Text{}, SearchKey: legacy.Text{}, UA: legacy.TextFromString("UA"), Browser: legacy.TextFromString("safari"), IP: legacy.TextFromString("127.0.0.1"), City1: legacy.Text{}, City2: legacy.Text{}, Network: legacy.Text{}, Mobile: legacy.Text{}, GUID: legacy.TextFromString("0000000000000000"), ClassName: legacy.TextFromString("8"), Title: legacy.TextFromString("title")}
	for _, mutate := range []func(*NativeMemberCountDetail){func(r *NativeMemberCountDetail) { r.Types = 0 }, func(r *NativeMemberCountDetail) { r.Types = 74 }, func(r *NativeMemberCountDetail) { r.SiteID = 2000 }, func(r *NativeMemberCountDetail) { r.UserID = 42 }} {
		wrong := model
		mutate(&wrong)
		if receipt, err := op.InsertDetail(wrong); err == nil || receipt.Attempted {
			t.Fatal("cross-domain detail reached SQL")
		}
	}
	nativeCountExpectTable(t, mock, "wap_vcount_detail")
	nativeCountIdentity(mock)
	args := []driver.Value{int64(1000), int64(73), int64(11), "/link/gourl.html?id=1000_73", "", "direct", "", "", "UA", "safari", "127.0.0.1", "", "", "", "2026-11-15 21:00:00.000", int64(0), "", "0000000000000000", int64(0), "8", "title"}
	mock.ExpectExec(nativeMemberCountDetailInsertSQL).WithArgs(args...).WillReturnResult(sqlmock.NewResult(99, 1))
	detail := append([]driver.Value{int64(99)}, slices.Clone(args)...)
	detail[15] = "2026-11-15 21:00:00.000000"
	mock.ExpectQuery(nativeMemberCountDetailReadSQL).WithArgs(int64(99)).WillReturnRows(nativeCountRows(nativeMemberCountDetailColumns, detail))
	if receipt, err := op.InsertDetail(model); err != nil || !receipt.Confirmed {
		t.Fatal("typed detail full readback missing", err)
	}
}

func TestNativeLinkCountRepositoryDetailedSQLFailureDoesNotRepairOrReplay(t *testing.T) {
	for _, message := range []string{"ordinary insert failure", "unknown classname column"} {
		t.Run(message, func(t *testing.T) {
			r, mock := nativeCountTestRepository(t)
			op := openNativeLinkCountTest(t, r, mock, 73)
			mock.ExpectExec(nativeMemberCountCleanupSQL).WithArgs(int64(1000), int64(73)).WillReturnResult(sqlmock.NewResult(0, 0))
			cells := nativeCountTestDaily(7)
			cells[2] = int64(73)
			mock.ExpectQuery(nativeMemberCountReadSQL).WithArgs(int64(1000), int64(73)).WillReturnRows(nativeCountRows(nativeMemberCountColumns, cells))
			before, _, err := op.ReadDaily(1000, 73)
			if err != nil {
				t.Fatal(err)
			}
			row := before.Model
			row.Counters[0]++
			values, expected, err := nativeCountDailyValues(row)
			if err != nil {
				t.Fatal(err)
			}
			mock.ExpectExec(nativeMemberCountUpdateSQL).WithArgs(nativeLinkCountValues(append(values, nativeCountCellArgs(before.cells[:])...))...).WillReturnResult(sqlmock.NewResult(0, 1))
			expected[0] = before.cells[0]
			fresh := make([]driver.Value, len(expected))
			for i := range fresh {
				fresh[i] = expected[i].String
			}
			mock.ExpectQuery(nativeMemberCountReadIDSQL).WithArgs(int64(7)).WillReturnRows(nativeCountRows(nativeMemberCountColumns, fresh))
			if _, _, err := op.SaveDaily(before, row); err != nil {
				t.Fatal(err)
			}
			expectNativeLinkCountEmptyTotals(mock)
			if _, err := op.AddSiteTotals(legacy.TextFromString("wap"), 1, false); err != nil {
				t.Fatal(err)
			}
			nativeCountExpectTable(t, mock, "wap_vcount_detail")
			nativeCountIdentity(mock)
			failure := errors.New(message)
			mock.ExpectExec(nativeMemberCountDetailInsertSQL).WillReturnError(failure)
			model := NativeMemberCountDetail{SiteID: 1000, Types: 73, BookID: 7, Date: time.Date(2026, 11, 15, 21, 0, 0, 0, legacy.Shanghai())}
			receipt, err := op.InsertDetail(model)
			var detailError *NativeMemberCountDetailError
			if !errors.As(err, &detailError) || !errors.Is(err, failure) || !receipt.Attempted || receipt.Confirmed || detailError.RepairRequired != (strings.Index(message, "classname") > 0) {
				t.Fatal("detail error/repair classification changed")
			}
			if receipt, err := op.InsertDetail(model); err == nil || receipt.Attempted {
				t.Fatal("uncertain detail SQL was replayed")
			}
		})
	}
}

func TestNativeLinkCountRepositoryRejectsInvalidBeforeOpen(t *testing.T) {
	r, _ := nativeCountTestRepository(t)
	for _, scope := range []NativeLinkCountScope{{}, {SiteID: 1000, LinkID: 0}, {SiteID: 0, LinkID: 73}, {SiteID: 1000, LinkID: -1}} {
		if _, err := OpenNativeLinkCount(context.Background(), r, r.Binding, scope); err == nil {
			t.Fatal("invalid link type scope opened storage")
		}
	}
	var absent *NativeMemberCountRepository
	if _, err := OpenNativeLinkCount(context.Background(), absent, r.Binding, NativeLinkCountScope{SiteID: 1000, LinkID: 73}); err == nil {
		t.Fatal("typed nil store admitted")
	}
}
