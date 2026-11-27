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

func nativeOptionalCodePhysicalDDL(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile("testdata/native_optional_code_physical_captured.sql")
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSuffix(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
}

func nativeOptionalCodeExpectMissingUA(mock sqlmock.Sqlmock) {
	mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `kelin`.`wap2_mobile_ua`")).WillReturnError(&mysql.MySQLError{Number: 1146, Message: "unit optional UA absent"})
}

func nativeOptionalCodeUnitCapture(t *testing.T, returned, ddl string) (NativeMemberMessageRepository, NativeMemberMessageOptionalSchema, sqlmock.Sqlmock) {
	t.Helper()
	pool, mock := nativeMessageSchemaUnitPool(t)
	nativeMessageSchemaUnitCore(mock)
	mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `kelin`.`wap3_ModelFunc`")).WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow(returned, ddl))
	nativeOptionalCodeExpectMissingUA(mock)
	store, optional, err := CaptureNativeMemberMessageRepository(context.Background(), pool)
	if err != nil || !store.MessageStorageReady() {
		t.Fatal("optional identity changed the mandatory core result", err, optional)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
	return store, optional, mock
}

func TestNativeOptionalCodeCapturedAliasKeepsPhysicalIdentityAndReadLease(t *testing.T) {
	ddl := nativeOptionalCodePhysicalDDL(t)
	store, optional, mock := nativeOptionalCodeUnitCapture(t, "wap3_ModelFunc", ddl)
	if !optional.CodeReady || optional.CodeError != nil || optional.CodeTable != "wap3_modelfunc" || store.CodeTable != "wap3_modelfunc" || store.Schema["wap3_modelfunc"] != ddl || store.Schema["wap3_ModelFunc"] != "" || optional.UAReady || !nativeMessageSchemaMissing(optional.UAError) {
		t.Fatal("requested SHOW alias was retained instead of actual physical header", optional, store.Schema)
	}
	binding := store.Pool.Binding
	mock.ExpectQuery(regexp.QuoteMeta(nativeMemberOnlineBindingSQL)).WillReturnRows(sqlmock.NewRows([]string{"server", "schema", "actor", "auto", "client", "connection", "results", "zone", "roles", "mode"}).AddRow(binding.ServerUUID, binding.Schema, binding.Actor, int64(1), "utf8mb4", "utf8mb4", "utf8mb4", "+08:00", "NONE", "STRICT_TRANS_TABLES"))
	mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `kelin`.`wap3_modelfunc`")).WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow("wap3_modelfunc", ddl))
	conn, _, close, err := store.open(context.Background(), false, store.CodeTable)
	if err != nil || conn == nil {
		t.Fatal("canonical physical identity did not survive actual read-lease recapture", err)
	}
	if err := close(); err != nil {
		t.Fatal(err)
	}
	if store.Schema["wap3_modelfunc"] != ddl {
		t.Fatal("code read lease changed the complete captured DDL")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestNativeOptionalCodeIdentityRejectsForeignHeadersAndChangedEngine(t *testing.T) {
	physical := nativeOptionalCodePhysicalDDL(t)
	for _, scenario := range []struct{ returned, ddl string }{
		{"foreign_code", physical},
		{"WAP3_ModelFunc", physical},
		{"wap3_ModelFunc", strings.Replace(physical, "CREATE TABLE `wap3_modelfunc`", "CREATE TABLE `foreign_code`", 1)},
		{"wap3_ModelFunc", strings.Replace(physical, "CREATE TABLE", "CREATE VIEW", 1)},
		{"wap3_ModelFunc", strings.Replace(physical, "ENGINE=InnoDB", "ENGINE=MyISAM", 1)},
		{"wap3_modelfunc", strings.Replace(physical, "CREATE TABLE `wap3_modelfunc`", "CREATE TABLE `wap3_ModelFunc`", 1)},
	} {
		store, optional, _ := nativeOptionalCodeUnitCapture(t, scenario.returned, scenario.ddl)
		if optional.CodeReady || optional.CodeTable != "" || store.CodeTable != "" || !errors.Is(optional.CodeError, auth.ErrNativeMemberMessage) || store.Schema["wap3_modelfunc"] != "" || store.Schema["wap3_ModelFunc"] != "" {
			t.Fatal("unwitnessed alias/header became an available code provider", scenario.returned, optional, store.Schema)
		}
	}
}

func TestNativeOptionalCodeMissingAndDeniedKeepExactFallbackRules(t *testing.T) {
	for _, scenario := range []string{"lower-physical", "lower-returned-alias", "absent", "denied"} {
		pool, mock := nativeMessageSchemaUnitPool(t)
		nativeMessageSchemaUnitCore(mock)
		first := &mysql.MySQLError{Number: 1146, Message: "unit source case absent"}
		if scenario == "denied" {
			first = &mysql.MySQLError{Number: 1142, Message: "unit metadata denied"}
		}
		mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `kelin`.`wap3_ModelFunc`")).WillReturnError(first)
		physical := nativeOptionalCodePhysicalDDL(t)
		if scenario == "absent" {
			mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `kelin`.`wap3_modelfunc`")).WillReturnError(&mysql.MySQLError{Number: 1146, Message: "unit physical code absent"})
		} else if scenario != "denied" {
			returned := "wap3_modelfunc"
			if scenario == "lower-returned-alias" {
				returned = "wap3_ModelFunc"
			}
			mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `kelin`.`wap3_modelfunc`")).WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow(returned, physical))
		}
		nativeOptionalCodeExpectMissingUA(mock)
		store, optional, err := CaptureNativeMemberMessageRepository(context.Background(), pool)
		if err != nil || !store.MessageStorageReady() || optional.UAReady || !nativeMessageSchemaMissing(optional.UAError) {
			t.Fatal("optional code absence/alias became a core failure", scenario, err, optional)
		}
		if scenario == "lower-physical" || scenario == "lower-returned-alias" {
			if !optional.CodeReady || optional.CodeError != nil || optional.CodeTable != "wap3_modelfunc" || store.CodeTable != "wap3_modelfunc" || store.Schema["wap3_modelfunc"] != physical || store.Schema["wap3_ModelFunc"] != "" {
				t.Fatal("lower physical witness was not retained after only missing-table fallback", scenario, optional)
			}
		} else {
			var cause *mysql.MySQLError
			if optional.CodeReady || store.CodeTable != "" || !errors.As(optional.CodeError, &cause) || cause.Number != first.Number || store.Schema["wap3_modelfunc"] != "" || store.Schema["wap3_ModelFunc"] != "" {
				t.Fatal("missing/denied code produced invented availability or lost actual cause", scenario, optional)
			}
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestNativeOptionalCodeAliasDoesNotNormalizeCoreOrUAIdentity(t *testing.T) {
	pool, mock := nativeMessageSchemaUnitPool(t)
	mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `kelin`.`wap_message`")).WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow("WAP_MESSAGE", wapBookReplyMessageMappedDDL))
	_, optional, err := CaptureNativeMemberMessageRepository(context.Background(), pool)
	if !errors.Is(err, auth.ErrNativeMemberMessage) || optional.CodeReady || optional.UAReady {
		t.Fatal("known code alias rule normalized a foreign core identity", err, optional)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
	pool, mock = nativeMessageSchemaUnitPool(t)
	nativeMessageSchemaUnitCore(mock)
	physical := nativeOptionalCodePhysicalDDL(t)
	mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `kelin`.`wap3_ModelFunc`")).WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow("wap3_ModelFunc", physical))
	uaDDL := "CREATE TABLE `wap2_mobile_ua` (\n  `id` bigint\n) ENGINE=InnoDB"
	mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `kelin`.`wap2_mobile_ua`")).WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow("WAP2_MOBILE_UA", uaDDL))
	store, optional, err := CaptureNativeMemberMessageRepository(context.Background(), pool)
	if err != nil || !store.MessageStorageReady() || !optional.CodeReady || optional.CodeTable != "wap3_modelfunc" || optional.UAReady || !errors.Is(optional.UAError, auth.ErrNativeMemberMessage) || store.Schema["wap2_mobile_ua"] != "" {
		t.Fatal("code-only normalization leaked into optional UA identity", err, optional)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
