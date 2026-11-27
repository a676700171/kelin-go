package repository

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func bookViewAddLockGuardPool(t *testing.T) (NativeAdminDirectPool, sqlmock.Sqlmock) {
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
	return NativeAdminDirectPool{ReadDB: db, CommandDB: db, Timeout: time.Second,
		Binding: NativeMemberCommonEffectsBinding{ServerUUID: "post-lock-server", Schema: "kelin", Actor: "fixture@localhost"}}, mock
}

func bookViewAddLockGuardBinding(mock sqlmock.Sqlmock, pool NativeAdminDirectPool, server string) {
	mock.ExpectQuery(nativeMemberOnlineBindingSQL).WillReturnRows(sqlmock.NewRows([]string{"server", "schema", "actor", "auto", "client", "connection", "results", "zone", "roles", "mode"}).
		AddRow(server, pool.Binding.Schema, pool.Binding.Actor, 1, "utf8mb4", "utf8mb4", "utf8mb4", "+08:00", "NONE", "STRICT_TRANS_TABLES"))
}

func bookViewAddLockGuardDDL(mock sqlmock.Sqlmock, name, ddl string) {
	mock.ExpectQuery("SHOW CREATE TABLE `user_lock`").WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow(name, ddl))
}

func bookViewAddLockGuardTriggers(mock sqlmock.Sqlmock, count int) {
	mock.ExpectQuery("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE=?").WithArgs("user_lock").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(count))
}

func bookViewAddLockGuardMetadata(mock sqlmock.Sqlmock, ddl string) {
	bookViewAddLockGuardDDL(mock, "user_lock", ddl)
	mock.ExpectQuery("SHOW GRANTS").WillReturnRows(sqlmock.NewRows([]string{"grant"}).AddRow("GRANT SELECT, TRIGGER ON `kelin`.`user_lock` TO 'fixture'@'localhost'"))
	bookViewAddLockGuardTriggers(mock, 0)
}

func bookViewAddLockGuardSource() legacy.Text {
	return legacy.TextFromString(replyGuardLockPrefix + "1000 and (classid=12 or classid=0) and lockuserid=42")
}

func bookViewAddLockGuardRows() *sqlmock.Rows {
	return sqlmock.NewRowsWithColumnDefinition(
		sqlmock.NewColumn("lockdate").OfType("BIGINT", int64(0)).Nullable(false),
		sqlmock.NewColumn("operdate").OfType("DATETIME", "").Nullable(false),
		sqlmock.NewColumn("today").OfType("DATE", "").Nullable(true),
	)
}

func TestNativeBookViewAddLockGuardAdmitsFullWitnessAndOriginalReadChain(t *testing.T) {
	for _, mode := range []string{"one", "empty", "allocator", "crlf"} {
		t.Run(mode, func(t *testing.T) {
			pool, mock := bookViewAddLockGuardPool(t)
			ddl := nativeRelationsLockDDL
			if mode == "allocator" {
				ddl = strings.Replace(ddl, "AUTO_INCREMENT=2", "AUTO_INCREMENT=91", 1)
			} else if mode == "crlf" {
				ddl = strings.ReplaceAll(ddl, "\n", "\r\n")
			}
			bookViewAddLockGuardBinding(mock, pool, pool.Binding.ServerUUID)
			bookViewAddLockGuardMetadata(mock, ddl)
			rows := bookViewAddLockGuardRows()
			if mode != "empty" {
				rows.AddRow(int64(3), "2026-11-16 00:00:00.000", "2026-11-18")
			}
			plan, err := planWAPReplyGuard(bookViewAddLockGuardSource())
			if err != nil || plan.kind != "lock" {
				t.Fatal("original lock plan changed", plan, err)
			}
			query, _ := replyGuardReadSQL(plan, "CURRENT_TIMESTAMP(6)")
			mock.ExpectQuery(query).WithArgs(int64(1000), int64(12), int64(42)).WillReturnRows(rows).RowsWillBeClosed()
			data, err := (NativeBookViewAddCacheConnection{Store: NativeBookViewAddRepository{Pool: pool}}).QueryWAPReplyGuard(context.Background(), 1, bookViewAddLockGuardSource())
			if err != nil || data == nil || data.Tables == nil || len(data.Tables.Values) != 1 || data.Tables.Values[0].Rows == nil {
				t.Fatal("proven original lock read rejected", data, err)
			}
			got := data.Tables.Values[0].Rows.Values
			if mode == "empty" {
				if len(got) != 0 {
					t.Fatal("empty lock read fabricated rows")
				}
				return
			}
			if len(got) != 1 {
				t.Fatal("lock row count changed")
			}
			lock, lockOK := got[0].Cells["lockdate"].(*auth.WAPCountInt64)
			dd, ddOK := got[0].Cells["dd"].(*auth.WAPCounterInt32)
			if !lockOK || !ddOK || lock.Value != 3 || dd.Value != 1 {
				t.Fatal("original date arithmetic/boxed values changed", got[0].Cells)
			}
		})
	}
}

func TestNativeBookViewAddLockGuardRejectsMetadataAndGrantDriftBeforeBusinessRead(t *testing.T) {
	for _, failure := range []string{"name", "type", "default", "order", "extra", "select", "trigger-grant", "foreign-scope", "revoke", "trigger", "query"} {
		t.Run(failure, func(t *testing.T) {
			pool, mock := bookViewAddLockGuardPool(t)
			bookViewAddLockGuardBinding(mock, pool, pool.Binding.ServerUUID)
			ddl := nativeRelationsLockDDL
			switch failure {
			case "query":
				mock.ExpectQuery("SHOW CREATE TABLE `user_lock`").WillReturnError(errors.New("metadata interrupted"))
			case "name":
				bookViewAddLockGuardDDL(mock, "foreign_table", ddl)
			case "type", "default", "order", "extra":
				switch failure {
				case "type":
					ddl = strings.Replace(ddl, "`lockdate` bigint", "`lockdate` int", 1)
				case "default":
					ddl = strings.Replace(ddl, "DEFAULT '0'", "DEFAULT '1'", 1)
				case "order":
					lines := strings.Split(ddl, "\n")
					lines[2], lines[3] = lines[3], lines[2]
					ddl = strings.Join(lines, "\n")
				case "extra":
					ddl = strings.Replace(ddl, "\n  PRIMARY KEY", "\n  `unproven` int,\n  PRIMARY KEY", 1)
				}
				bookViewAddLockGuardDDL(mock, "user_lock", ddl)
			default:
				bookViewAddLockGuardDDL(mock, "user_lock", ddl)
				grant := "GRANT SELECT, TRIGGER ON `kelin`.`user_lock` TO 'fixture'@'localhost'"
				switch failure {
				case "select":
					grant = "GRANT TRIGGER ON `kelin`.`user_lock` TO 'fixture'@'localhost'"
				case "trigger-grant":
					grant = "GRANT SELECT ON `kelin`.`user_lock` TO 'fixture'@'localhost'"
				case "foreign-scope":
					grant = "GRANT SELECT, TRIGGER ON `elsewhere`.`user_lock` TO 'fixture'@'localhost'"
				case "revoke":
					grant = "REVOKE SELECT ON `kelin`.`user_lock` FROM 'fixture'@'localhost'"
				}
				mock.ExpectQuery("SHOW GRANTS").WillReturnRows(sqlmock.NewRows([]string{"grant"}).AddRow(grant))
				if failure == "trigger" {
					bookViewAddLockGuardTriggers(mock, 1)
				}
			}
			data, err := (NativeBookViewAddCacheConnection{Store: NativeBookViewAddRepository{Pool: pool}}).QueryWAPReplyGuard(context.Background(), 1, bookViewAddLockGuardSource())
			if err == nil || data != nil {
				t.Fatal("metadata/grant drift admitted a business read", data, err)
			}
		})
	}
}

func TestNativeBookViewAddLockGuardPreservesEscapedGrantAndPartialRevokeRules(t *testing.T) {
	for _, partial := range []int{0, 1} {
		t.Run(string(rune('0'+partial)), func(t *testing.T) {
			pool, mock := bookViewAddLockGuardPool(t)
			pool.Binding.Schema = "kelin_site"
			bookViewAddLockGuardBinding(mock, pool, pool.Binding.ServerUUID)
			bookViewAddLockGuardDDL(mock, "user_lock", nativeRelationsLockDDL)
			mock.ExpectQuery("SHOW GRANTS").WillReturnRows(sqlmock.NewRows([]string{"grant"}).AddRow("GRANT SELECT, TRIGGER ON `kelin\\_site`.* TO 'fixture'@'localhost'"))
			mock.ExpectQuery("SELECT @@global.partial_revokes").WillReturnRows(sqlmock.NewRows([]string{"partial"}).AddRow(partial))
			if partial == 0 {
				bookViewAddLockGuardTriggers(mock, 0)
				plan, err := planWAPReplyGuard(bookViewAddLockGuardSource())
				if err != nil {
					t.Fatal(err)
				}
				query, _ := replyGuardReadSQL(plan, "CURRENT_TIMESTAMP(6)")
				mock.ExpectQuery(query).WithArgs(int64(1000), int64(12), int64(42)).WillReturnRows(bookViewAddLockGuardRows())
			}
			data, err := (NativeBookViewAddCacheConnection{Store: NativeBookViewAddRepository{Pool: pool}}).QueryWAPReplyGuard(context.Background(), 1, bookViewAddLockGuardSource())
			if partial == 0 && (err != nil || data == nil) || partial == 1 && (err == nil || data != nil) {
				t.Fatal("escaped grant interpreted outside existing revoke contract", partial, data, err)
			}
		})
	}
}

func TestNativeBookViewAddLockGuardKeepsPoolAndOriginalPlanAdmission(t *testing.T) {
	for _, failure := range []string{"binding", "timeout", "command", "shape"} {
		t.Run(failure, func(t *testing.T) {
			pool, mock := bookViewAddLockGuardPool(t)
			command, source := int32(1), bookViewAddLockGuardSource()
			switch failure {
			case "binding":
				bookViewAddLockGuardBinding(mock, pool, "other-server")
			case "timeout":
				pool.Timeout = 0
			case "command":
				command = 2
			case "shape":
				source = legacy.TextFromString(bookViewAddLockGuardSource().String() + "; SELECT 1")
			}
			data, err := (NativeBookViewAddCacheConnection{Store: NativeBookViewAddRepository{Pool: pool}}).QueryWAPReplyGuard(context.Background(), command, source)
			if err == nil || data != nil {
				t.Fatal("unqualified pool/plan reached metadata", data, err)
			}
		})
	}
}

func TestNativeBookViewAddLockGuardDoesNotBypassDailyBBSTableProof(t *testing.T) {
	pool, mock := bookViewAddLockGuardPool(t)
	bookViewAddLockGuardBinding(mock, pool, pool.Binding.ServerUUID)
	mock.ExpectQuery("SHOW CREATE TABLE `wap_bbs`").WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow("wap_bbs", "CREATE TABLE `wap_bbs` (`id` bigint)"))
	source := legacy.TextFromString(replyGuardDailyBBSPrefix + "1000 and book_pub='42'" + replyGuardDailyBBSSuffix)
	data, err := (NativeBookViewAddCacheConnection{Store: NativeBookViewAddRepository{Pool: pool}}).QueryWAPReplyGuard(context.Background(), 1, source)
	if err == nil || data != nil {
		t.Fatal("daily-bbs shared full-DDL proof bypassed", data, err)
	}
}
