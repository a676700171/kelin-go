package repository

import (
	"context"
	"errors"
	"math"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/legacy"
)

func TestBBSSearchDaysCountPageSQL(t *testing.T) {
	for _, key := range []string{"0", "+1", "-1", "00001", "9223372036854775807", "-9223372036854775808"} {
		t.Run(key, func(t *testing.T) {
			condition := "ischeck=0 and userid=1000 and (DATEDIFF(dd,book_date,GETDATE()) < " + key + ")"
			input := bbsSearchFalseTestPage(condition)
			count, err := planWAPBBSListCount(legacy.TextFromString("select count(id) FROM wap_bbs  where " + condition))
			if err != nil || !count.dateClock {
				t.Fatal(count, err)
			}
			page, err := planWAPBBSListPage(input)
			if err != nil || !page.dateClock || !strings.Contains(page.query, strings.TrimPrefix(count.query, "SELECT COUNT(`id`) FROM `wap_bbs`")) {
				t.Fatal("Count/Page must retain the same date predicate", page, err)
			}
			if strings.Contains(count.query, "TIMESTAMPDIFF") || strings.Contains(count.query, "ABS(") || !strings.Contains(count.query, "DATEDIFF("+visitDateTimeClockSQL("CURRENT_TIMESTAMP(6)")+",`book_date`) < CAST(? AS DECIMAL(38,0))") {
				t.Fatal("days is calendar boundaries with SQL DATETIME carry and strict comparison", count.query)
			}
			if len(count.args) != 3 || !reflect.DeepEqual(page.args[:3], count.args) || !reflect.DeepEqual(page.args[3:], []any{int32(3), int32(3)}) {
				t.Fatal("date predicate changed original argument/window order", count.args, page.args)
			}
		})
	}
	where, _, clock, err := bbsListWhereClock(legacy.TextFromString("1=2 or (DATEDIFF(dd,book_date,GETDATE()) < 0 and userid=1000)"))
	if err != nil || !clock || !strings.Contains(where, "1=2 OR (DATEDIFF(") {
		t.Fatal("false must not suppress a date predicate or its clock requirements", where, clock, err)
	}
}

func TestBBSSearchDaysOnlyOriginalShape(t *testing.T) {
	for _, source := range []string{
		"DATEDIFF(dd,book_date,GETDATE()) <= 1", "DATEDIFF(dd,book_date,GETDATE()) = 1",
		"DATEDIFF(hh,book_date,GETDATE()) < 1", "DATEDIFF(dd,redate,GETDATE()) < 1",
		"DATEDIFF(dd,GETDATE(),book_date) < 1", "DATEDIFF(dd,book_date,NOW()) < 1",
		"DATEDIFF(dd,book_date,GETDATE()) < '1'", "DATEDIFF(dd,book_date,GETDATE()) < 1.5",
		"DATEDIFF(dd,book_date,GETDATE()) < 1e2", "DATEDIFF(dd,book_date,GETDATE()) < 1 and",
	} {
		if _, _, err := bbsListWhere(legacy.TextFromString(source)); !errors.Is(err, ErrWAPBBSListStoragePending) {
			t.Fatal("unwitnessed date expression silently broadened", source, err)
		}
	}
	if _, _, err := userVisitWriteTokens(legacy.TextFromString("userid < 1")); err == nil {
		t.Fatal("BBS date lexer must not change the old Visit write token domain")
	}
	for _, width := range []int{100, 101, 1101} {
		source := "DATEDIFF(dd,book_date,GETDATE()) < " + strings.Repeat("0", width-1) + "1"
		_, _, err := bbsListWhere(legacy.TextFromString(source))
		if width == 100 && err != nil || width > 100 && !errors.Is(err, ErrWAPBBSListStoragePending) {
			t.Fatal("do not normalize an overwidth original SQL literal into a successful query", width, err)
		}
	}
}

func TestBBSSearchDaysClockUsesEmbeddedZone(t *testing.T) {
	for _, tc := range []struct {
		zone, clock string
		offset      int
		valid       bool
	}{
		{"+08:00", "2026-11-01 01:02:03.123456", 28800, true},
		{"Asia/Shanghai", "2026-11-01 01:02:03", 28800, true},
		{"SYSTEM", "2026-11-01 01:02:03", 28800, false},
		{"+00:00", "2026-11-01 01:02:03", 0, false},
		{"+08:00", "2026-11-01 01:02:03", 0, false},
		{"+09:00", "1988-07-01 01:02:03", 32400, true},
		{"+08:00", "1988-07-01 01:02:03", 28800, false},
		{"+08:00", "not-a-SQL-clock", 28800, false},
	} {
		err := validateBBSSearchDaysClock(tc.zone, tc.clock, tc.offset)
		if tc.valid && err != nil || !tc.valid && !errors.Is(err, ErrWAPBBSListStoragePending) {
			t.Fatal(tc, err)
		}
	}
}

func TestBBSSearchDaysClockGuardAfterPlanBeforeQuery(t *testing.T) {
	for _, zone := range []string{"+08:00", "SYSTEM"} {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		provider := &WAPBLLConnection{CommandDB: db}
		source := legacy.TextFromString("select count(id) FROM wap_bbs  where (DATEDIFF(dd,book_date,GETDATE()) < 0)")
		plan, err := planWAPBBSListCount(source)
		if err != nil {
			t.Fatal(err)
		}
		mock.ExpectQuery(regexp.QuoteMeta(bbsSearchDaysClockProfileSQL)).WillReturnRows(sqlmock.NewRows([]string{"zone", "utc", "offset"}).AddRow(zone, "2026-11-01 01:02:03.123456", 28800))
		if zone == "+08:00" {
			mock.ExpectQuery(regexp.QuoteMeta(plan.query)).WithArgs("0").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(2))
		}
		count, err := provider.QueryWAPBBSListCount(context.Background(), source)
		if zone == "+08:00" && (err != nil || count != 2) || zone == "SYSTEM" && !errors.Is(err, ErrWAPBBSListStoragePending) {
			t.Fatal(zone, count, err)
		}
		input := bbsSearchFalseTestPage("DATEDIFF(dd,book_date,GETDATE()) < 1")
		input.TotalCount = math.MaxInt32 + 1
		if _, err := provider.QueryWAPBBSListPage(context.Background(), input); !errors.Is(err, legacy.ErrCLROverflow) {
			t.Fatal("parameter conversion must precede the new clock guard", err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
		_ = db.Close()
	}
}
