package repository

import (
	"context"
	"errors"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/go-sql-driver/mysql"

	"kelin-go/internal/auth"
)

func nativeMessageSchemaUnitPool(t *testing.T) (NativeAdminDirectPool, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, e := sqlmock.New()
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { db.Close() })
	binding := NativeMemberCommonEffectsBinding{ServerUUID: "schema-unit-server", Schema: "kelin", Actor: "fixture@localhost"}
	mock.ExpectQuery(regexp.QuoteMeta(nativeMemberOnlineBindingSQL)).WillReturnRows(sqlmock.NewRows([]string{"server", "schema", "actor", "auto", "client", "connection", "results", "zone", "roles", "mode"}).AddRow(binding.ServerUUID, binding.Schema, binding.Actor, int64(1), "utf8mb4", "utf8mb4", "utf8mb4", "+08:00", "NONE", "STRICT_TRANS_TABLES"))
	return NativeAdminDirectPool{ReadDB: db, CommandDB: db, Timeout: time.Second, Binding: binding}, mock
}

func nativeMessageSchemaUnitCore(mock sqlmock.Sqlmock) {
	for _, name := range nativeMessageTables {
		ddl := "CREATE TABLE `" + name + "` (\n  `unit_metadata_only` int DEFAULT NULL\n) ENGINE=InnoDB"
		if name == "wap_message" {
			ddl = wapBookReplyMessageMappedDDL
		}
		if name == "wap_banklog" {
			ddl = nativeBankLogDDL
		}
		mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `kelin`.`" + name + "`")).WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow(name, ddl))
	}
}

func TestNativeMessageSchemaCaptureUsesActualOptionalNamesAndPreservesAbsence(t *testing.T) {
	for _, scenario := range []string{"source-case", "lower-after-missing", "absent", "denied"} {
		t.Run(scenario, func(t *testing.T) {
			pool, mock := nativeMessageSchemaUnitPool(t)
			nativeMessageSchemaUnitCore(mock)
			codeName := "wap3_ModelFunc"
			if scenario == "lower-after-missing" {
				codeName = "wap3_modelfunc"
				mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `kelin`.`wap3_ModelFunc`")).WillReturnError(&mysql.MySQLError{Number: 1146, Message: "missing original case"})
			}
			codeDDL := "CREATE TABLE `" + codeName + "` (\n  `id` bigint,\n  `siteid` bigint,\n  `htmlcontent` longtext\n) ENGINE=InnoDB"
			if scenario == "absent" {
				for _, name := range []string{"wap3_ModelFunc", "wap3_modelfunc"} {
					mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `kelin`.`" + name + "`")).WillReturnError(&mysql.MySQLError{Number: 1146, Message: "actual missing optional table"})
				}
			} else if scenario == "denied" {
				mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `kelin`.`wap3_ModelFunc`")).WillReturnError(&mysql.MySQLError{Number: 1142, Message: "actual metadata permission denied"})
			} else {
				mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `kelin`.`" + codeName + "`")).WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow(codeName, codeDDL))
			}
			uaDDL := "CREATE TABLE `wap2_mobile_ua` (\n  `id` bigint,\n  `namecn` longtext,\n  `nameen` longtext,\n  `mode` longtext,\n  `remark` longtext\n) ENGINE=InnoDB"
			if scenario == "absent" {
				mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `kelin`.`wap2_mobile_ua`")).WillReturnError(&mysql.MySQLError{Number: 1146, Message: "actual missing UA table"})
			} else {
				mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `kelin`.`wap2_mobile_ua`")).WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow("wap2_mobile_ua", uaDDL))
			}
			store, optional, e := CaptureNativeMemberMessageRepository(context.Background(), pool)
			if e != nil || !store.MessageStorageReady() {
				t.Fatalf("%+v %v", optional, e)
			}
			if scenario == "absent" {
				if optional.CodeReady || optional.UAReady || !nativeMessageSchemaMissing(optional.CodeError) || !nativeMessageSchemaMissing(optional.UAError) || store.CodeTable != "" {
					t.Fatalf("%+v", optional)
				}
			} else if scenario == "denied" {
				var sqlError *mysql.MySQLError
				if optional.CodeReady || !optional.UAReady || !errors.As(optional.CodeError, &sqlError) || sqlError.Number != 1142 {
					t.Fatalf("%+v", optional)
				}
			} else if !optional.CodeReady || !optional.UAReady || optional.CodeTable != codeName || store.CodeTable != codeName || store.Schema[codeName] != codeDDL || store.Schema["wap2_mobile_ua"] != uaDDL {
				t.Fatalf("%+v %+v", store, optional)
			}
			if e := mock.ExpectationsWereMet(); e != nil {
				t.Fatal(e)
			}
		})
	}
}

func TestNativeMessageSchemaCaptureRejectsCoreMismatchBeforeOptionalBinding(t *testing.T) {
	pool, mock := nativeMessageSchemaUnitPool(t)
	mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `kelin`.`wap_message`")).WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow("wap_message", "CREATE TABLE `wap_message` (\n  `id` int\n) ENGINE=InnoDB"))
	_, optional, e := CaptureNativeMemberMessageRepository(context.Background(), pool)
	if !errors.Is(e, auth.ErrNativeMemberMessage) || optional.CodeReady || optional.UAReady {
		t.Fatalf("%+v %v", optional, e)
	}
	if e := mock.ExpectationsWereMet(); e != nil {
		t.Fatal(e)
	}
}
