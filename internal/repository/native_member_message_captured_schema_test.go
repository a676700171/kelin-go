package repository

import (
	"context"
	"errors"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/go-sql-driver/mysql"

	"kelin-go/internal/auth"
)

func nativeMessageStartupCapturedDDL(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile("testdata/native_member_message_startup_captured.sql")
	if err != nil {
		t.Fatal(err)
	}
	// Only the saved SQL file's line serialization is decoded, not runtime DDL.
	return strings.TrimSuffix(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
}

func nativeMessageStartupCapturedRepository(t *testing.T) (NativeMemberMessageRepository, sqlmock.Sqlmock, string) {
	t.Helper()
	pool, mock := nativeMessageSchemaUnitPool(t)
	captured := nativeMessageStartupCapturedDDL(t)
	for _, name := range nativeMessageTables {
		ddl := "CREATE TABLE `" + name + "` (\n  `unit_metadata_only` int DEFAULT NULL\n) ENGINE=InnoDB"
		if name == "wap_message" {
			ddl = captured
		}
		if name == "wap_banklog" {
			ddl = nativeBankLogDDL
		}
		mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `kelin`.`" + name + "`")).WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow(name, ddl))
	}
	for _, name := range []string{"wap3_ModelFunc", "wap3_modelfunc", "wap2_mobile_ua"} {
		mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `kelin`.`" + name + "`")).WillReturnError(&mysql.MySQLError{Number: 1146, Message: "unit optional table absent"})
	}
	store, optional, err := CaptureNativeMemberMessageRepository(context.Background(), pool)
	if err != nil || !store.MessageStorageReady() || store.Schema["wap_message"] != captured || optional.CodeReady || optional.UAReady || !nativeMessageSchemaMissing(optional.CodeError) || !nativeMessageSchemaMissing(optional.UAError) {
		t.Fatal("captured message form was not preserved by startup", err, optional, store.Schema)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
	return store, mock, captured
}

func nativeMessageStartupExpectReadBinding(mock sqlmock.Sqlmock, pool NativeAdminDirectPool) {
	binding := pool.Binding
	mock.ExpectQuery(regexp.QuoteMeta(nativeMemberOnlineBindingSQL)).WillReturnRows(sqlmock.NewRows([]string{"server", "schema", "actor", "auto", "client", "connection", "results", "zone", "roles", "mode"}).AddRow(binding.ServerUUID, binding.Schema, binding.Actor, int64(1), "utf8mb4", "utf8mb4", "utf8mb4", "+08:00", "NONE", "STRICT_TRANS_TABLES"))
}

func TestNativeMessageDDLProvenKeepsExactCapturedAndSharedLegacyContracts(t *testing.T) {
	captured := nativeMessageStartupCapturedDDL(t)
	for _, ddl := range []string{
		captured,
		strings.Replace(captured, "AUTO_INCREMENT=104", "AUTO_INCREMENT=999", 1),
		strings.Replace(captured, " AUTO_INCREMENT=104", "", 1),
		wapBookReplyMessageMappedDDL,
	} {
		if !nativeMessageDDLProven(ddl) {
			t.Fatal("exact complete message schema or legitimate identity variation rejected", ddl)
		}
	}
	if wapBookReplyMessageDDLProven(captured) || !wapBookReplyMessageDDLProven(wapBookReplyMessageMappedDDL) {
		t.Fatal("message-only schema qualification changed the shared book-reply contract")
	}
	for _, ddl := range []string{
		strings.Replace(captured, "varchar(50)", "varchar(51)", 1),
		strings.Replace(captured, "DEFAULT '1'", "DEFAULT '0'", 1),
		strings.Replace(captured, "`addtime` datetime DEFAULT NULL", "`addtime` datetime DEFAULT CURRENT_TIMESTAMP", 1),
		strings.Replace(captured, "`addtime` datetime DEFAULT NULL", "`addtime` datetime(3) DEFAULT NULL", 1),
		strings.Replace(captured, "`id` bigint NOT NULL", "`id` bigint", 1),
		strings.Replace(captured, "(`touserid`)", "(`userid`)", 1),
		strings.Replace(captured, "InnoDB", "MyISAM", 1),
		strings.Replace(captured, "COLLATE=utf8mb4_bin", "COLLATE=utf8mb4_general_ci", 1),
		strings.Replace(captured, " ROW_FORMAT=DYNAMIC", "", 1),
		strings.Replace(captured, "ROW_FORMAT=DYNAMIC", "ROW_FORMAT=COMPACT", 1),
		strings.Replace(captured, "AUTO_INCREMENT=104", "AUTO_INCREMENT=104 AUTO_INCREMENT=105", 1),
		captured + " COMMENT='unknown'",
		strings.Replace(captured, "  PRIMARY KEY", "  `extra` int,\n  PRIMARY KEY", 1),
	} {
		if nativeMessageDDLProven(ddl) {
			t.Fatal("unwitnessed hybrid or schema change became qualified", ddl)
		}
	}
}

func TestNativeMessageCapturedStartupAndReadLeaseKeepActualSchema(t *testing.T) {
	store, mock, captured := nativeMessageStartupCapturedRepository(t)
	nativeMessageStartupExpectReadBinding(mock, store.Pool)
	current := strings.Replace(captured, "AUTO_INCREMENT=104", "AUTO_INCREMENT=105", 1)
	mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `kelin`.`wap_message`")).WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow("wap_message", current))
	conn, _, close, err := store.open(context.Background(), false, "wap_message")
	if err != nil || conn == nil {
		t.Fatal("startup-qualified actual schema failed the repeated read lease", err)
	}
	if err := close(); err != nil {
		t.Fatal(err)
	}
	if store.Schema["wap_message"] != captured {
		t.Fatal("read lease rewrote the captured schema instead of retaining it")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestNativeMessageCapturedReadLeaseRejectsDriftBeforeBusinessQuery(t *testing.T) {
	for _, change := range []func(string) string{
		func(ddl string) string { return strings.Replace(ddl, "varchar(50)", "varchar(51)", 1) },
		func(ddl string) string { return strings.Replace(ddl, "DEFAULT '1'", "DEFAULT '0'", 1) },
		func(ddl string) string { return strings.Replace(ddl, "ROW_FORMAT=DYNAMIC", "ROW_FORMAT=COMPACT", 1) },
		func(string) string { return wapBookReplyMessageMappedDDL },
	} {
		store, mock, captured := nativeMessageStartupCapturedRepository(t)
		nativeMessageStartupExpectReadBinding(mock, store.Pool)
		actual := change(captured)
		mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `kelin`.`wap_message`")).WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow("wap_message", actual))
		conn, _, _, err := store.open(context.Background(), false, "wap_message")
		if conn != nil || !errors.Is(err, auth.ErrNativeMemberMessage) {
			t.Fatal("live metadata drift bypassed captured full equality", err, actual)
		}
		if store.Schema["wap_message"] != captured {
			t.Fatal("schema drift was adopted as a new qualification")
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestNativeMessageReadLeaseKeepsFullDDLGuardAfterCaptureEquality(t *testing.T) {
	store, mock, captured := nativeMessageStartupCapturedRepository(t)
	changed := strings.Replace(captured, "`addtime` datetime DEFAULT NULL", "`addtime` datetime DEFAULT CURRENT_TIMESTAMP", 1)
	// An arbitrary repository value is not startup proof, even if live DDL matches.
	store.Schema["wap_message"] = changed
	nativeMessageStartupExpectReadBinding(mock, store.Pool)
	mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `kelin`.`wap_message`")).WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow("wap_message", changed))
	conn, _, _, err := store.open(context.Background(), false, "wap_message")
	if conn != nil || !errors.Is(err, auth.ErrNativeMemberMessage) {
		t.Fatal("matching arbitrary schema bypassed the second complete DDL guard", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
