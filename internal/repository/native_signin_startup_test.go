package repository

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
)

const nativeSigninStartupTestPacket = "SELECT @@session.max_allowed_packet,@@session.auto_increment_increment,@@session.auto_increment_offset"
const nativeSigninStartupTestTriggers = "SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE=?"
const nativeSigninStartupTestForeign = "SELECT COUNT(*) FROM information_schema.REFERENTIAL_CONSTRAINTS WHERE (CONSTRAINT_SCHEMA=DATABASE() AND TABLE_NAME=?) OR (UNIQUE_CONSTRAINT_SCHEMA=DATABASE() AND REFERENCED_TABLE_NAME=?)"
const nativeSigninStartupTestGrant = "GRANT SELECT, INSERT, UPDATE, DELETE, TRIGGER ON `kelin`.* TO `fixture`@`localhost`"

// Positive expectations reject any nonmetadata query even if a future test
// accidentally adds its expectation. There are deliberately no Exec/Begin/Ping
// expectations, and the production command pool below is already closed.
func nativeSigninStartupMetadataMatcher(expected, actual string) error {
	allowed := actual == nativeMemberOnlineBindingSQL || actual == nativeSigninStartupTestPacket || actual == nativeSigninStartupTestTriggers || actual == nativeSigninStartupTestForeign || actual == "SHOW GRANTS" || actual == "SELECT @@global.partial_revokes"
	for _, table := range []string{"wap_qiandao", "wap_qiandao_total", "wap_qiandao_config", "user", "wap_message", "wap_action", "wap_banklog"} {
		if actual == "SHOW CREATE TABLE `"+table+"`" {
			allowed = true
		}
	}
	if !allowed {
		return errors.New("signin startup attempted nonmetadata query: " + actual)
	}
	return sqlmock.QueryMatcherEqual.Match(expected, actual)
}
func nativeSigninStartupTestPool(t *testing.T) (NativeSigninRepository, sqlmock.Sqlmock) {
	t.Helper()
	read, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherFunc(nativeSigninStartupMetadataMatcher)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { read.Close() })
	cfg := config.MySQL{Host: "127.0.0.1", Port: 1, Database: "native_signin_no_connect", Username: "unit", PasswordEnv: "KELIN_NATIVE_SIGNIN_STARTUP_TEST_PASSWORD", TLS: "false", Charset: "utf8mb4", Collation: "utf8mb4_bin"}
	t.Setenv(cfg.PasswordEnv, "controlled-not-a-credential")
	command, err := database.OpenLegacyCommandPool(cfg)
	if err != nil {
		t.Fatal(err)
	}
	// Qualification is registered at lazy connector construction. Closing now
	// makes even an accidental command lease fail without ever using a socket.
	if err = command.Close(); err != nil {
		t.Fatal(err)
	}
	if !database.LegacyCommandUsesMatchedRows(command) {
		t.Fatal("test command connector is unqualified")
	}
	return NativeSigninRepository{Pool: NativeAdminDirectPool{ReadDB: read, CommandDB: command, Timeout: time.Second, Binding: nativeAdminDirectTestBinding()}, Schema: NativeMemberRelationsWitnessSchema()}, mock
}
func nativeSigninStartupTestDDL(t *testing.T, table string) string {
	t.Helper()
	if ddl, ok := signinWriteDDL[table]; ok {
		return ddl
	}
	switch table {
	case "user", "wap_message":
		return registrationProfileDDL20261108(t, table)
	case "wap_action":
		return NativeMemberRelationsWitnessSchema().ActionDDL
	case "wap_banklog":
		return nativeBankLogDDL
	}
	t.Fatal("unexpected startup metadata table", table)
	return ""
}
func nativeSigninStartupExpectDDL(mock sqlmock.Sqlmock, table, ddl string) {
	mock.ExpectQuery("SHOW CREATE TABLE `" + table + "`").WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow(table, ddl))
}
func nativeSigninStartupExpectGrant(mock sqlmock.Sqlmock, grant string) {
	mock.ExpectQuery("SHOW GRANTS").WillReturnRows(sqlmock.NewRows([]string{"Grants"}).AddRow(grant)).RowsWillBeClosed()
}
func nativeSigninStartupExpectWrite(mock sqlmock.Sqlmock, table, ddl string) {
	nativeSigninStartupExpectDDL(mock, table, ddl)
	mock.ExpectQuery(nativeSigninStartupTestPacket).WillReturnRows(sqlmock.NewRows([]string{"packet", "increment", "offset"}).AddRow(67108864, 1, 1))
	nativeSigninStartupExpectGrant(mock, nativeSigninStartupTestGrant)
	mock.ExpectQuery(nativeSigninStartupTestTriggers).WithArgs(table).WillReturnRows(sqlmock.NewRows([]string{"triggers"}).AddRow(0))
	mock.ExpectQuery(nativeSigninStartupTestForeign).WithArgs(table, table).WillReturnRows(sqlmock.NewRows([]string{"foreign"}).AddRow(0))
}
func nativeSigninStartupExpectTable(t *testing.T, mock sqlmock.Sqlmock, index int) {
	t.Helper()
	table := nativeSigninStartupTables[index]
	ddl := nativeSigninStartupTestDDL(t, table.Table)
	nativeSigninStartupExpectDDL(mock, table.Table, ddl)
	nativeSigninStartupExpectGrant(mock, nativeSigninStartupTestGrant)
	for range table.Writes {
		nativeSigninStartupExpectWrite(mock, table.Table, ddl)
	}
}
func nativeSigninStartupExpectBinding(mock sqlmock.Sqlmock) {
	mock.ExpectQuery(nativeMemberOnlineBindingSQL).WillReturnRows(sqlmock.NewRows([]string{"server", "schema", "actor", "auto", "client", "connection", "results", "zone", "roles", "mode"}).AddRow(nativeAdminDirectTestProfile()...))
}

func TestNativeSigninStartupPositiveOnlyMetadataOnReadLease(t *testing.T) {
	repository, mock := nativeSigninStartupTestPool(t)
	nativeSigninStartupExpectBinding(mock)
	for i := range nativeSigninStartupTables {
		nativeSigninStartupExpectTable(t, mock, i)
	}
	if err := repository.ValidateStartup(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
func TestNativeSigninStartupEveryCompleteDDLDriftStopsBeforeLaterTables(t *testing.T) {
	for index, table := range nativeSigninStartupTables {
		t.Run(table.Table, func(t *testing.T) {
			repository, mock := nativeSigninStartupTestPool(t)
			nativeSigninStartupExpectBinding(mock)
			for i := 0; i < index; i++ {
				nativeSigninStartupExpectTable(t, mock, i)
			}
			ddl := nativeSigninStartupTestDDL(t, table.Table)
			drift := strings.Replace(ddl, "bigint", "int", 1)
			if drift == ddl {
				t.Fatal("fixture has no changed witness cell")
			}
			nativeSigninStartupExpectDDL(mock, table.Table, drift)
			var failure *NativeSigninStartupFailure
			err := repository.ValidateStartup(context.Background())
			if !errors.As(err, &failure) || failure.Table != table.Table || failure.Privilege != "DDL" {
				t.Fatal(failure, err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
func TestNativeSigninStartupMissingSelectAndWrongScopeFailClosed(t *testing.T) {
	for _, grant := range []string{"GRANT INSERT, UPDATE, DELETE, TRIGGER ON `kelin`.* TO `fixture`@`localhost`", "GRANT SELECT, INSERT, UPDATE, DELETE, TRIGGER ON `other`.* TO `fixture`@`localhost`", "GRANT SELECT, INSERT, UPDATE, DELETE ON `kelin`.* TO `fixture`@`localhost`"} {
		t.Run(grant, func(t *testing.T) {
			repository, mock := nativeSigninStartupTestPool(t)
			nativeSigninStartupExpectBinding(mock)
			nativeSigninStartupExpectDDL(mock, "wap_qiandao", signinWriteDDL["wap_qiandao"])
			nativeSigninStartupExpectGrant(mock, grant)
			var failure *NativeSigninStartupFailure
			err := repository.ValidateStartup(context.Background())
			if !errors.As(err, &failure) || failure.Privilege != "SELECT" {
				t.Fatal(failure, err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
func TestNativeSigninStartupMissingWritePermissionDoesNotExecuteDML(t *testing.T) {
	repository, mock := nativeSigninStartupTestPool(t)
	nativeSigninStartupExpectBinding(mock)
	ddl := signinWriteDDL["wap_qiandao"]
	nativeSigninStartupExpectDDL(mock, "wap_qiandao", ddl)
	nativeSigninStartupExpectGrant(mock, nativeSigninStartupTestGrant)
	nativeSigninStartupExpectDDL(mock, "wap_qiandao", ddl)
	mock.ExpectQuery(nativeSigninStartupTestPacket).WillReturnRows(sqlmock.NewRows([]string{"packet", "increment", "offset"}).AddRow(67108864, 1, 1))
	nativeSigninStartupExpectGrant(mock, "GRANT SELECT, TRIGGER ON `kelin`.* TO `fixture`@`localhost`")
	var failure *NativeSigninStartupFailure
	err := repository.ValidateStartup(context.Background())
	if !errors.As(err, &failure) || failure.Privilege != "INSERT" {
		t.Fatal(failure, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
func TestNativeSigninStartupPacketAllocatorTriggerAndForeignMetadataRejected(t *testing.T) {
	for _, scenario := range []string{"packet", "increment", "offset", "trigger", "foreign"} {
		t.Run(scenario, func(t *testing.T) {
			repository, mock := nativeSigninStartupTestPool(t)
			nativeSigninStartupExpectBinding(mock)
			ddl := signinWriteDDL["wap_qiandao"]
			nativeSigninStartupExpectDDL(mock, "wap_qiandao", ddl)
			nativeSigninStartupExpectGrant(mock, nativeSigninStartupTestGrant)
			nativeSigninStartupExpectDDL(mock, "wap_qiandao", ddl)
			packet, increment, offset := int64(67108864), int64(1), int64(1)
			if scenario == "packet" {
				packet = 4096
			}
			if scenario == "increment" {
				increment = 2
			}
			if scenario == "offset" {
				offset = 2
			}
			mock.ExpectQuery(nativeSigninStartupTestPacket).WillReturnRows(sqlmock.NewRows([]string{"packet", "increment", "offset"}).AddRow(packet, increment, offset))
			if scenario == "trigger" || scenario == "foreign" {
				nativeSigninStartupExpectGrant(mock, nativeSigninStartupTestGrant)
				triggers := 0
				if scenario == "trigger" {
					triggers = 1
				}
				mock.ExpectQuery(nativeSigninStartupTestTriggers).WithArgs("wap_qiandao").WillReturnRows(sqlmock.NewRows([]string{"triggers"}).AddRow(triggers))
				if scenario == "foreign" {
					mock.ExpectQuery(nativeSigninStartupTestForeign).WithArgs("wap_qiandao", "wap_qiandao").WillReturnRows(sqlmock.NewRows([]string{"foreign"}).AddRow(1))
				}
			}
			if err := repository.ValidateStartup(context.Background()); err == nil {
				t.Fatal("unsafe metadata admitted", scenario)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
func TestNativeSigninStartupCancellationAndUnqualifiedCommandBeforeRead(t *testing.T) {
	repository, mock := nativeSigninStartupTestPool(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := repository.ValidateStartup(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if err := repository.ValidateStartup(nil); err == nil {
		t.Fatal("nil context accepted")
	}
	unqualified, _, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer unqualified.Close()
	repository.Pool.CommandDB = unqualified
	if err := repository.ValidateStartup(context.Background()); !errors.Is(err, ErrNativeAdminDirectPool) {
		t.Fatal("unqualified command admitted", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
func TestNativeSigninStartupReadMetadataErrorAndRowsCloseErrorPreserved(t *testing.T) {
	for _, scenario := range []string{"query", "rows-close", "canceled-query"} {
		t.Run(scenario, func(t *testing.T) {
			repository, mock := nativeSigninStartupTestPool(t)
			nativeSigninStartupExpectBinding(mock)
			fault := errors.New("controlled metadata failure")
			if scenario == "canceled-query" {
				fault = context.Canceled
			}
			if scenario == "query" || scenario == "canceled-query" {
				mock.ExpectQuery("SHOW CREATE TABLE `wap_qiandao`").WillReturnError(fault)
			} else {
				nativeSigninStartupExpectDDL(mock, "wap_qiandao", signinWriteDDL["wap_qiandao"])
				mock.ExpectQuery("SHOW GRANTS").WillReturnRows(sqlmock.NewRows([]string{"Grants"}).AddRow(nativeSigninStartupTestGrant).CloseError(fault)).RowsWillBeClosed()
			}
			if err := repository.ValidateStartup(context.Background()); !errors.Is(err, fault) {
				t.Fatal("earlier metadata error replaced", err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
func TestNativeSigninStartupMatcherRejectsOnlineBusinessDMLAndListenerSQL(t *testing.T) {
	for _, query := range []string{"SELECT `sid` FROM `user`", "SELECT * FROM `wap_qiandao`", "SELECT * FROM `online`", "INSERT INTO `wap_qiandao_config` VALUES (1)", "UPDATE `user` SET `money`=0", "DELETE FROM `wap_qiandao`", "CREATE TABLE `x` (`id` int)", "SET @@session.autocommit=0"} {
		if err := nativeSigninStartupMetadataMatcher(query, query); err == nil {
			t.Fatal("nonmetadata SQL admitted", query)
		}
	}
}
