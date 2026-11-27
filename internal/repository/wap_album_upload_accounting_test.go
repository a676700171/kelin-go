package repository

import (
	"context"
	"errors"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func uploadAccountingLog() auth.WAPAlbumUploadLog {
	x := legacy.TextFromString
	return auth.WAPAlbumUploadLog{SiteID: x("1000"), UserID: x("42"), ClassID: x("1"), Title: x("????"), Extension: x("..z.i.p"), Size: x("0"), Path: x("album/upload/file.zip"), IsCheck: x("0")}
}

func expectUploadAccountingUser(t *testing.T, mock sqlmock.Sqlmock) {
	t.Helper()
	ddl, err := os.ReadFile("testdata/registration_native_user_show_create_20261108.sql")
	if err != nil {
		t.Fatal(err)
	}
	expectAlbumReTestSession(mock, albumReTestSession())
	mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `user`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow("user", string(ddl)))
	mock.ExpectQuery("SHOW GRANTS").WillReturnRows(sqlmock.NewRows([]string{"Grants"}).AddRow("GRANT TRIGGER ON `kelin`.`user` TO `fixture`@`localhost`"))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='user'")).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
}

func expectUploadAccountingLog(mock sqlmock.Sqlmock) {
	query := bbsUpdateSessionSQL + ",DATE_FORMAT(CURRENT_TIMESTAMP(6),'%Y-%m-%d %H:%i:%s.%f')"
	mock.ExpectQuery(regexp.QuoteMeta(query)).WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "auto", "client", "connection", "results", "catalog", "roles", "packet", "clock"}).AddRow("STRICT_TRANS_TABLES", "+08:00", 1, "utf8mb4", "utf8mb4", "utf8mb4", "kelin", "NONE", 65536, "2026-11-11 12:00:00.000000"))
	mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `sys_wap_files`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow("sys_wap_files", albumUploadLogDDL))
	mock.ExpectQuery("SHOW GRANTS").WillReturnRows(sqlmock.NewRows([]string{"Grants"}).AddRow("GRANT TRIGGER ON `kelin`.`sys_wap_files` TO `fixture`@`localhost`"))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='sys_wap_files'")).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
}

func TestWAPAlbumUploadAccountingSpaceFPlanner(t *testing.T) {
	for _, raw := range []string{"update [user] set myspace=51 where userid=1000", "UPDATE user SET myspace=-1 WHERE userid=-2"} {
		plan, err := planAlbumUploadSpace(legacy.TextFromString(raw))
		if err != nil || plan.args != nil || plan.packetBytes != 4096 || strings.Contains(plan.query, "`siteid`") {
			t.Fatal(plan, err)
		}
	}
	for _, raw := range []string{"update [user] set myspace=1 where userid=001000", "update [user] set myspace=1.0 where userid=1000", "update [user] set myspace=1 where userid=1000;delete from user", "update [user] set myspace=1 where siteid=1000", "update [user] set myspace=9223372036854775808 where userid=1000"} {
		_, err := planAlbumUploadSpace(legacy.TextFromString(raw))
		if !errors.Is(err, auth.ErrWAPAlbumUploadPending) || errors.Is(err, legacy.ErrCLRFormat) || errors.Is(err, legacy.ErrCLROverflow) {
			t.Fatal(raw, err)
		}
	}
}

func TestWAPAlbumUploadAccountingSpaceOwners(t *testing.T) {
	t.Run("F-saved-owner-zero-result", func(t *testing.T) {
		connection, mock := userVisitWriteTestConnection(t)
		owner := &WAPUserBLL{dal: &wapUserDAL{connection: connection}}
		expectUploadAccountingUser(t, mock)
		mock.ExpectExec(regexp.QuoteMeta("UPDATE `user` SET `myspace`=51 WHERE `userid`=1000")).WillReturnResult(sqlmock.NewResult(0, 0))
		if err := owner.UpdateSQLAlbumUploadSpace(context.Background(), legacy.TextFromString("update [user] set myspace=51 where userid=1000")); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("S-re-resolves-each-call", func(t *testing.T) {
		calls := 0
		var connections []*WAPBLLConnection
		for i := 0; i < 2; i++ {
			connection, mock := userVisitReadTestConnection(t)
			connections = append(connections, connection)
			expectUploadAccountingUser(t, mock)
			mock.ExpectExec(regexp.QuoteMeta("UPDATE `user` SET `myspace`=? WHERE `userid`=?")).WithArgs(int64(51), int64(1000)).WillReturnResult(sqlmock.NewResult(0, 0))
		}
		runtime := &WAPBLLRuntime{Resolve: func(name legacy.Text) (*WAPBLLConnection, error) {
			if name.String() != "dynamic" {
				t.Fatal(name)
			}
			c := connections[calls]
			calls++
			return c, nil
		}}
		for i := 0; i < 2; i++ {
			if err := runtime.UpdateAlbumUploadSpace(context.Background(), legacy.TextFromString(" +001000 "), 51, func() (legacy.Text, error) { return legacy.TextFromString("dynamic"), nil }); err != nil {
				t.Fatal(err)
			}
		}
		if calls != 2 {
			t.Fatal(calls)
		}
	})
}

func TestWAPAlbumUploadAccountingSpaceParseBeforeResolve(t *testing.T) {
	called := false
	instance := func() (legacy.Text, error) { called = true; return nil, errors.New("instance") }
	if err := (*WAPBLLRuntime)(nil).UpdateAlbumUploadSpace(context.Background(), legacy.TextFromString("1.0"), 1, instance); !errors.Is(err, legacy.ErrCLRFormat) || called || errors.Is(err, auth.ErrWAPAlbumUploadPending) {
		t.Fatal(err, called)
	}
	if err := (*WAPBLLRuntime)(nil).UpdateAlbumUploadSpace(context.Background(), legacy.TextFromString("9223372036854775808"), 1, instance); !errors.Is(err, legacy.ErrCLROverflow) || called {
		t.Fatal(err, called)
	}
	if err := (*WAPBLLRuntime)(nil).UpdateAlbumUploadSpace(context.Background(), legacy.TextFromString("1"), 1, instance); err == nil || !called {
		t.Fatal(err, called)
	}
}

func TestWAPAlbumUploadAccountingLogSQLIntegerSuccessDomain(t *testing.T) {
	for _, tc := range []struct {
		raw  string
		want int64
	}{{"", 0}, {"   ", 0}, {"+0012", 12}, {"-00012", -12}, {"9223372036854775807", 9223372036854775807}, {"-9223372036854775808", -9223372036854775808}} {
		raw := tc.raw
		values := []legacy.Text{legacy.TextFromString(raw), nil, legacy.TextFromString("1"), nil, legacy.TextFromString("zip"), nil, nil, legacy.TextFromString("0")}
		original := append([]legacy.Text(nil), values...)
		args, _, err := albumUploadLogParameters(values)
		if err != nil || len(args) != 8 || !reflect.DeepEqual(values, original) {
			t.Fatal(args, err)
		}
		if args[0] != tc.want {
			t.Fatal(args, tc.want)
		}
	}
	for _, raw := range []string{"1.0", "1e2", "\t12", "12x", "+", "-", "9223372036854775808"} {
		values := []legacy.Text{legacy.TextFromString(raw), nil, legacy.TextFromString("1"), nil, nil, nil, nil, legacy.TextFromString("0")}
		if _, _, err := albumUploadLogParameters(values); !errors.Is(err, auth.ErrWAPAlbumUploadPending) || errors.Is(err, legacy.ErrCLROverflow) || errors.Is(err, legacy.ErrCLRFormat) {
			t.Fatal(raw, err)
		}
	}
}

func TestWAPAlbumUploadAccountingLogWritesIndependentClock(t *testing.T) {
	if strings.Count(albumUploadLogInsertSQL, "?") != 8 || !strings.Contains(albumUploadLogInsertSQL, "`book_date`") || !strings.Contains(albumUploadLogInsertSQL, visitDateTimeClockSQL("CURRENT_TIMESTAMP(6)")) {
		t.Fatal(albumUploadLogInsertSQL)
	}
	for _, size := range []string{"0", "00"} {
		connection, mock := userVisitReadTestConnection(t)
		expectUploadAccountingLog(mock)
		wantSize := size
		if size == "0" {
			wantSize = "1"
		}
		mock.ExpectExec(regexp.QuoteMeta(albumUploadLogInsertSQL)).WithArgs(int64(1000), "42", int64(1), "????", "zip", wantSize, "album/upload/file.zip", int64(0)).WillReturnResult(sqlmock.NewResult(999, 0))
		entry := uploadAccountingLog()
		entry.Size = legacy.TextFromString(size)
		if err := SaveAlbumUploadLog(context.Background(), entry, func() (*WAPBLLConnection, error) { return connection, nil }); err != nil || entry.Extension.String() != "..z.i.p" || entry.Size.String() != size {
			t.Fatal(err, entry)
		}
	}
}

func TestWAPAlbumUploadAccountingLogFailureBoundaries(t *testing.T) {
	entry := uploadAccountingLog()
	entry.Extension = nil
	called := false
	err := SaveAlbumUploadLog(context.Background(), entry, func() (*WAPBLLConnection, error) { called = true; return nil, nil })
	var wrapped *WAPAlbumUploadLogException
	if !errors.As(err, &wrapped) || !errors.Is(err, legacy.ErrCLRNullString) || called || wrapped.CLRType() != "System.Exception" || errors.Is(err, auth.ErrWAPAlbumUploadPending) {
		t.Fatal(err, called)
	}
	entry = uploadAccountingLog()
	entry.SiteID = legacy.TextFromString("not-numeric")
	if err := SaveAlbumUploadLog(context.Background(), entry, func() (*WAPBLLConnection, error) { return nil, nil }); !errors.Is(err, auth.ErrWAPReferenceUserInfoPending) {
		t.Fatal("Open before SQL coercion", err)
	}
	connection, mock := userVisitReadTestConnection(t)
	expectUploadAccountingLog(mock)
	failure := errors.New("injected INSERT failure")
	mock.ExpectExec(regexp.QuoteMeta(albumUploadLogInsertSQL)).WithArgs(int64(1000), "42", int64(1), "????", "zip", "1", "album/upload/file.zip", int64(0)).WillReturnError(failure)
	err = SaveAlbumUploadLog(context.Background(), uploadAccountingLog(), func() (*WAPBLLConnection, error) { return connection, nil })
	if !errors.As(err, &wrapped) || !errors.Is(err, failure) || errors.Is(err, auth.ErrWAPAlbumUploadPending) {
		t.Fatal(err)
	}
}

func TestWAPAlbumUploadAccountingLogDDLAdmission(t *testing.T) {
	if !albumUploadLogDDLProven(albumUploadLogDDL) || !albumUploadLogDDLProven(strings.Replace(albumUploadLogDDL, "ENGINE=InnoDB ", "ENGINE=InnoDB AUTO_INCREMENT=2811 ", 1)) {
		t.Fatal("current DDL refused")
	}
	for _, pair := range [][2]string{{"datetime(3)", "datetime"}, {"UNIQUE KEY `PK_id`", "PRIMARY KEY"}, {"varchar(200)", "varchar(201)"}, {"bigint NOT NULL", "bigint DEFAULT NULL"}, {"DEFAULT NULL", "DEFAULT '0'"}, {"utf8mb4_bin", "utf8mb4_general_ci"}} {
		if albumUploadLogDDLProven(strings.Replace(albumUploadLogDDL, pair[0], pair[1], 1)) {
			t.Fatal(pair)
		}
	}
}
