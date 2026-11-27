package repository

import (
	"context"
	"database/sql/driver"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/legacy"
)

func nativeOnlineRepoMock(t *testing.T) (NativeMemberOnlineVisitRepository, sqlmock.Sqlmock) {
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
	return NativeMemberOnlineVisitRepository{DB: db, Timeout: time.Second, Binding: NativeMemberOnlineVisitBinding{"server", "owned", "actor@host"}}, mock
}

func nativeOnlineInput() NativeMemberOnlineVisitInput {
	return NativeMemberOnlineVisitInput{SiteID: 1000, UserID: 1001, ClassID: 7, IP: legacy.TextFromString("127.0.0.1"),
		Owner: legacy.TextFromString("owner"), Nickname: legacy.TextFromString("nick'quoted"), Action: legacy.TextFromString("\u8fdb\u5165\u7f51\u7ad9\u3002"),
		LevelRegular: legacy.TextFromString("0|0|0|0|0|0|0|0|0|0|2"), CloseLogInfo: legacy.TextFromString("0")}
}

func nativeOnlineBinding(mock sqlmock.Sqlmock, server string) {
	mock.ExpectQuery(nativeMemberOnlineBindingSQL).WillReturnRows(sqlmock.NewRows([]string{"server", "catalog", "actor", "auto", "client", "connection", "results", "zone", "roles", "mode"}).
		AddRow(server, "owned", "actor@host", 1, "utf8mb4", "utf8mb4", "utf8mb4", "+08:00", "NONE", "STRICT_TRANS_TABLES"))
}

func nativeOnlineTable(t *testing.T, mock sqlmock.Sqlmock, table string) {
	t.Helper()
	file := map[string]string{"user": "admin_site_settings_runtime_user_ddl.txt", "fcount": "online_visit_fcount_20261107.sql", "wap_log": "online_visit_wap_log_20261107.sql"}[table]
	raw, err := os.ReadFile(filepath.Join("testdata", file))
	if err != nil {
		t.Fatal(err)
	}
	ddl := strings.TrimRight(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n")
	if !onlineVisitDDLProven(table, ddl) {
		t.Fatalf("test witness no longer approved: %s", table)
	}
	mock.ExpectQuery("SHOW CREATE TABLE `" + table + "`").WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow(table, ddl))
	mock.ExpectQuery("SHOW GRANTS").WillReturnRows(sqlmock.NewRows([]string{"grant"}).AddRow("GRANT ALL PRIVILEGES ON *.* TO `actor`@`host`"))
	mock.ExpectQuery("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='" + table + "'").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
}

func nativeOnlineGuard(t *testing.T, mock sqlmock.Sqlmock) {
	t.Helper()
	nativeOnlineBinding(mock, "server")
	nativeOnlineTable(t, mock, "user")
	nativeOnlineTable(t, mock, "fcount")
	mock.ExpectQuery(nativeLogoutUniqueUserSQL).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	mock.ExpectQuery(nativeMemberOnlineForeignKeySQL).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
}

func nativeOnlineRows(cells ...[]driver.Value) *sqlmock.Rows {
	columns := strings.Split("fid,fyear,fmonth,fweek,fday,fhour,fip,fwindows,fsystem,furl,ftime,fweeknum,fuserid,fuser,userid,nickname,classid,classname,SubMoneyFlag,HangBiaoShi", ",")
	rows := sqlmock.NewRows(columns)
	for _, row := range cells {
		rows.AddRow(row...)
	}
	return rows
}

func nativeOnlineExisting() []driver.Value {
	cells := make([]driver.Value, 20)
	for n, value := range map[int]string{0: "9", 6: "127.0.0.1", 10: "2026-11-15 11:59:00", 12: "1000", 13: "owner", 14: "1001", 15: "old", 16: "0", 17: "old action", 18: "KEEP,"} {
		cells[n] = value
	}
	return cells
}

func nativeOnlineClock(mock sqlmock.Sqlmock) {
	mock.ExpectQuery(nativeMemberOnlineClockSQL).WillReturnRows(sqlmock.NewRows([]string{"clock"}).AddRow("2026-11-15 12:00:00"))
}

func nativeOnlineExistingUpdate(mock sqlmock.Sqlmock, input NativeMemberOnlineVisitInput) {
	before := nativeOnlineExisting()
	before[14] = strconv.FormatInt(input.UserID, 10)
	mock.ExpectQuery(nativeMemberOnlineReadSQL).WithArgs(input.SiteID, input.UserID).WillReturnRows(nativeOnlineRows(before))
	nativeOnlineClock(mock)
	mock.ExpectExec(nativeMemberOnlineUpdateSQL).WithArgs(input.UserID, input.Nickname.String(), input.ClassID, input.Action.Replace("'", "\u2019").String(),
		"2026-11-15 12:00:00", "9", input.SiteID, input.UserID, "127.0.0.1").WillReturnResult(sqlmock.NewResult(0, 1))
	fresh := slices.Clone(before)
	fresh[10], fresh[15], fresh[16], fresh[17] = "2026-11-15 12:00:00", input.Nickname.String(), "7", input.Action.Replace("'", "\u2019").String()
	mock.ExpectQuery(nativeMemberOnlineReadSQL).WithArgs(input.SiteID, input.UserID).WillReturnRows(nativeOnlineRows(fresh))
}

func nativeOnlineUserRows(logins, experience int64, minutes driver.Value, clock, ip string) *sqlmock.Rows {
	return sqlmock.NewRows([]string{"userid", "siteid", "last_login", "login_times", "experience", "last_ip", "minutes"}).
		AddRow(1001, 1000, clock, logins, experience, ip, minutes)
}

func TestNativeMemberOnlineVisitExistingRewardsOrderAndReadback(t *testing.T) {
	r, mock := nativeOnlineRepoMock(t)
	input := nativeOnlineInput()
	nativeOnlineGuard(t, mock)
	nativeOnlineExistingUpdate(mock, input)
	mock.ExpectQuery(nativeMemberOnlineUserSQL).WithArgs(input.UserID).WillReturnRows(nativeOnlineUserRows(3, 2, 10, "2026-11-15 11:50:00", "old-ip"))
	nativeOnlineClock(mock)
	mock.ExpectExec(nativeMemberOnlineRewardSQL).WithArgs("2026-11-15 12:00:00", int64(600), int64(20), input.UserID, input.SiteID,
		int64(3), int64(2), "2026-11-15 11:50:00").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery(nativeMemberOnlineUserSQL).WithArgs(input.UserID).WillReturnRows(nativeOnlineUserRows(603, 22, 0, "2026-11-15 12:00:00", "old-ip"))
	result, err := r.Record(context.Background(), input)
	if err != nil || !result.Online || result.FailureStage != "" || result.RetryForbidden || len(result.Receipts) != 2 ||
		!result.Receipts[0].Confirmed || !result.Receipts[1].Confirmed {
		t.Fatalf("result=%#v err=%v", result, err)
	}
}

func TestNativeMemberOnlineVisitDurationBoundariesNoReward(t *testing.T) {
	for _, minutes := range []driver.Value{int64(-1), int64(0), int64(31), nil} {
		r, mock := nativeOnlineRepoMock(t)
		input := nativeOnlineInput()
		nativeOnlineGuard(t, mock)
		nativeOnlineExistingUpdate(mock, input)
		mock.ExpectQuery(nativeMemberOnlineUserSQL).WithArgs(input.UserID).WillReturnRows(nativeOnlineUserRows(3, 2, minutes, "2026-11-15 11:50:00", "old-ip"))
		result, err := r.Record(context.Background(), input)
		if err != nil || len(result.Receipts) != 1 || !result.Receipts[0].Confirmed {
			t.Fatalf("minutes=%v result=%#v err=%v", minutes, result, err)
		}
	}
}

func nativeOnlineNewInsert(mock sqlmock.Sqlmock, input NativeMemberOnlineVisitInput) {
	mock.ExpectQuery(nativeMemberOnlineReadSQL).WithArgs(input.SiteID, input.UserID).WillReturnRows(nativeOnlineRows())
	mock.ExpectQuery("SELECT @@session.auto_increment_increment,@@session.auto_increment_offset").WillReturnRows(sqlmock.NewRows([]string{"increment", "offset"}).AddRow(1, 1))
	mock.ExpectExec(nativeMemberOnlineInsertSQL).WithArgs(input.Owner.String(), input.IP.String(), input.UserID, input.Nickname.String(), input.Action.Replace("'", "\u2019").String(), input.SiteID, input.ClassID).
		WillReturnResult(sqlmock.NewResult(11, 1))
	cells := make([]driver.Value, 20)
	for n, value := range map[int]driver.Value{0: int64(11), 6: input.IP.String(), 12: input.SiteID, 13: input.Owner.String(), 14: input.UserID,
		15: input.Nickname.String(), 16: input.ClassID, 17: input.Action.Replace("'", "\u2019").String()} {
		cells[n] = value
	}
	mock.ExpectQuery(nativeMemberOnlineReadSQL).WithArgs(input.SiteID, input.UserID).WillReturnRows(nativeOnlineRows(cells))
}

func TestNativeMemberOnlineVisitNewSevenColumnsAndGuest(t *testing.T) {
	for _, guest := range []bool{false, true} {
		r, mock := nativeOnlineRepoMock(t)
		input := nativeOnlineInput()
		if guest {
			input.UserID = 0
		}
		nativeOnlineGuard(t, mock)
		nativeOnlineNewInsert(mock, input)
		if !guest {
			mock.ExpectQuery(nativeMemberOnlineUserSQL).WithArgs(input.UserID).WillReturnRows(nativeOnlineUserRows(3, 2, 31, "2026-11-15 11:00:00", "old-ip"))
			nativeOnlineClock(mock)
			mock.ExpectExec(nativeMemberOnlineNewUserSQL).WithArgs(input.IP.String(), "2026-11-15 12:00:00", input.UserID, input.SiteID, int64(3), int64(2), "2026-11-15 11:00:00").WillReturnResult(sqlmock.NewResult(0, 1))
			mock.ExpectQuery(nativeMemberOnlineUserSQL).WithArgs(input.UserID).WillReturnRows(nativeOnlineUserRows(103, 2, 0, "2026-11-15 12:00:00", input.IP.String()))
		}
		result, err := r.Record(context.Background(), input)
		want := 2
		if guest {
			want = 1
		}
		if err != nil || result.Online || len(result.Receipts) != want {
			t.Fatalf("guest=%v result=%#v err=%v", guest, result, err)
		}
		for _, receipt := range result.Receipts {
			if !receipt.Confirmed {
				t.Fatal("unconfirmed successful stage")
			}
		}
	}
}

func TestNativeMemberOnlineVisitActionLogAndParameterQuotes(t *testing.T) {
	r, mock := nativeOnlineRepoMock(t)
	input := nativeOnlineInput()
	input.Action = legacy.TextFromString("do'work")
	nativeOnlineGuard(t, mock)
	nativeOnlineExistingUpdate(mock, input)
	mock.ExpectQuery(nativeMemberOnlineUserSQL).WithArgs(input.UserID).WillReturnRows(nativeOnlineUserRows(3, 2, 31, "2026-11-15 11:00:00", "old-ip"))
	nativeOnlineTable(t, mock, "wap_log")
	mock.ExpectQuery("SELECT @@session.auto_increment_increment,@@session.auto_increment_offset").WillReturnRows(sqlmock.NewRows([]string{"increment", "offset"}).AddRow(1, 1))
	nativeOnlineClock(mock)
	mock.ExpectExec(nativeMemberOnlineLogSQL).WithArgs(input.SiteID, input.UserID, input.Nickname.String(), "do\u2019work", input.IP.String(), "2026-11-15 12:00:00").WillReturnResult(sqlmock.NewResult(20, 1))
	mock.ExpectQuery(nativeMemberOnlineLogReadSQL).WithArgs(int64(20)).WillReturnRows(sqlmock.NewRows([]string{"id", "siteid", "oper_userid", "oper_nickname", "oper_type", "log_info", "oper_ip", "oper_time", "HangBiaoShi"}).
		AddRow(20, 1000, 1001, input.Nickname.String(), 1, "do\u2019work", input.IP.String(), "2026-11-15 12:00:00", nil))
	result, err := r.Record(context.Background(), input)
	if err != nil || len(result.Receipts) != 2 || result.Receipts[1].Stage != "action log insert" || !result.Receipts[1].Confirmed {
		t.Fatalf("log=%#v err=%v", result, err)
	}
}

func TestNativeMemberOnlineVisitExistingGuestWithoutUserRow(t *testing.T) {
	r, mock := nativeOnlineRepoMock(t)
	input := nativeOnlineInput()
	input.UserID = 0
	nativeOnlineGuard(t, mock)
	nativeOnlineExistingUpdate(mock, input)
	mock.ExpectQuery(nativeMemberOnlineUserSQL).WithArgs(int64(0)).WillReturnRows(sqlmock.NewRows([]string{"userid", "siteid", "last_login", "login_times", "experience", "last_ip", "minutes"}))
	result, err := r.Record(context.Background(), input)
	if err != nil || !result.Online || len(result.Receipts) != 1 || !result.Receipts[0].Confirmed || result.RetryForbidden {
		t.Fatalf("guest=%#v err=%v", result, err)
	}
}

func TestNativeMemberOnlineVisitPartialFailureForbidsRetry(t *testing.T) {
	r, mock := nativeOnlineRepoMock(t)
	input := nativeOnlineInput()
	nativeOnlineGuard(t, mock)
	nativeOnlineExistingUpdate(mock, input)
	mock.ExpectQuery(nativeMemberOnlineUserSQL).WithArgs(input.UserID).WillReturnRows(nativeOnlineUserRows(3, 2, 10, "2026-11-15 11:50:00", "old-ip"))
	nativeOnlineClock(mock)
	want := errors.New("controlled user update failure")
	mock.ExpectExec(nativeMemberOnlineRewardSQL).WithArgs("2026-11-15 12:00:00", int64(600), int64(20), input.UserID, input.SiteID, int64(3), int64(2), "2026-11-15 11:50:00").WillReturnError(want)
	result, err := r.Record(context.Background(), input)
	var failure *NativeMemberOnlineVisitError
	if !errors.Is(err, want) || !errors.As(err, &failure) || !failure.RetryForbidden || !result.RetryForbidden || len(result.Receipts) != 2 ||
		!result.Receipts[0].Confirmed || result.Receipts[1].Confirmed {
		t.Fatalf("partial=%#v err=%v", result, err)
	}
}

func TestNativeMemberOnlineVisitBindingUniqueAndDuplicateGuards(t *testing.T) {
	{
		r, mock := nativeOnlineRepoMock(t)
		nativeOnlineBinding(mock, "wrong-server")
		result, err := r.Record(context.Background(), nativeOnlineInput())
		if err == nil || len(result.Receipts) != 0 || result.RetryForbidden {
			t.Fatalf("bad binding=%#v %v", result, err)
		}
	}
	{
		r, mock := nativeOnlineRepoMock(t)
		nativeOnlineBinding(mock, "server")
		nativeOnlineTable(t, mock, "user")
		nativeOnlineTable(t, mock, "fcount")
		mock.ExpectQuery(nativeLogoutUniqueUserSQL).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
		if _, err := r.Record(context.Background(), nativeOnlineInput()); !errors.Is(err, ErrNativeMemberOnlineVisitUnavailable) {
			t.Fatalf("missing global userid uniqueness: %v", err)
		}
	}
	{
		r, mock := nativeOnlineRepoMock(t)
		input := nativeOnlineInput()
		nativeOnlineGuard(t, mock)
		mock.ExpectQuery(nativeMemberOnlineReadSQL).WithArgs(input.SiteID, input.UserID).WillReturnRows(nativeOnlineRows(nativeOnlineExisting(), nativeOnlineExisting()))
		result, err := r.Record(context.Background(), input)
		if err == nil || len(result.Receipts) != 0 || result.RetryForbidden {
			t.Fatalf("duplicate online=%#v %v", result, err)
		}
	}
}

func TestNativeMemberOnlineVisitReadbackMustRetainUntouchedFields(t *testing.T) {
	r, mock := nativeOnlineRepoMock(t)
	input := nativeOnlineInput()
	nativeOnlineGuard(t, mock)
	before := nativeOnlineExisting()
	mock.ExpectQuery(nativeMemberOnlineReadSQL).WithArgs(input.SiteID, input.UserID).WillReturnRows(nativeOnlineRows(before))
	nativeOnlineClock(mock)
	mock.ExpectExec(nativeMemberOnlineUpdateSQL).WithArgs(input.UserID, input.Nickname.String(), input.ClassID, input.Action.String(), "2026-11-15 12:00:00", "9", input.SiteID, input.UserID, "127.0.0.1").WillReturnResult(sqlmock.NewResult(0, 1))
	fresh := slices.Clone(before)
	fresh[10], fresh[15], fresh[16], fresh[17], fresh[18] = "2026-11-15 12:00:00", input.Nickname.String(), "7", input.Action.String(), "changed flag"
	mock.ExpectQuery(nativeMemberOnlineReadSQL).WithArgs(input.SiteID, input.UserID).WillReturnRows(nativeOnlineRows(fresh))
	result, err := r.Record(context.Background(), input)
	if !errors.Is(err, ErrNativeMemberOnlineVisitUnconfirmed) || !result.RetryForbidden || len(result.Receipts) != 1 || result.Receipts[0].Confirmed {
		t.Fatalf("unverified readback=%#v err=%v", result, err)
	}
}
