package repository

import (
	"context"
	"database/sql/driver"
	"errors"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPChargeBanklogPlanRetainsTextAndOriginalLiteralConversion(t *testing.T) {
	for _, c := range []struct {
		name, site, user string
		remark, money    legacy.Text
	}{
		{"normal", "1000", "7", legacy.TextFromString("\u67e5\u770b\u5185\u5bb9(\u6807\u8bc6:CLASS0)\u6263\u5e01:1(\u539f:20,\u4f59:19)"), legacy.TextFromString("-1")},
		{"raw-negative-price", "1000", "7", legacy.TextFromString("raw negative"), legacy.TextFromString("--1")},
		{"raw-leading-zero", "+0001000", " 007\x00", legacy.TextFromString("\uff21\u4e2d\x00x''y"), legacy.TextFromString("-00")},
		{"raw-surrogates", "1000", "7", legacy.Text{0xD800, 0xD83D, 0xDE00}, legacy.Text{0xDC00}},
	} {
		t.Run(c.name, func(t *testing.T) {
			source := legacy.TextFromString("insert into wap_banklog(siteid,userid,remark,money)values(" + c.site + "," + c.user + ",'")
			source = append(source, c.remark...)
			source = append(source, legacy.TextFromString("','")...)
			source = append(source, c.money...)
			source = append(source, legacy.TextFromString("')")...)
			plan, err := planWAPVisitWrite(source)
			if err != nil || plan.table != "wap_banklog" || !plan.insert || len(plan.args) != 4 {
				t.Fatal("original banklog INSERT shape was changed", plan, err)
			}
			remark, err := legacy.ClassSQLText(c.remark.Replace("''", "'"), 500)
			if err != nil {
				t.Fatal(err)
			}
			money, err := legacy.ClassSQLText(c.money.Replace("''", "'"), 50)
			if err != nil || plan.args[2] != remark || plan.args[3] != money {
				t.Fatal("non-N CP936/quote/NUL/text money was changed", plan.args, remark, money, err)
			}
			if !strings.Contains(plan.query, "`addtime`") || !strings.Contains(plan.query, visitDateTimeClockSQL("CURRENT_TIMESTAMP(6)")) || strings.Contains(plan.query, "HangBiaoShi") {
				t.Fatal("original DATETIME/default NULL column boundary was replaced", plan.query)
			}
		})
	}
}

func TestWAPChargeBanklogPlanLengthAndUnprovedDomains(t *testing.T) {
	base := "insert into wap_banklog(siteid,userid,remark,money)values(1000,7,'remark','-1')"
	for _, source := range []string{
		strings.Replace(base, "'remark'", "'"+strings.Repeat("x", 501)+"'", 1),
		strings.Replace(base, "'-1'", "'"+strings.Repeat("x", 51)+"'", 1),
		strings.Replace(base, "(1000,7,", "(NULL,7,", 1),
		strings.Replace(base, "(1000,7,", "(1000,NULL,", 1),
		strings.Replace(base, "(1000,7,", "(9223372036854775808,7,", 1),
		strings.Replace(base, "(1000,7,", "(1000.0,7,", 1),
		strings.Replace(base, "(1000,7,", "(1000,7\x001,", 1),
		strings.Replace(base, "'remark'", "N'remark'", 1),
		strings.Replace(base, "'remark'", "'r'x'", 1),
		strings.Replace(base, "'remark'", "'"+strings.Repeat("x", 500)+strings.Repeat(" ", 9000)+"'", 1),
		base + ";SELECT 1",
	} {
		if _, err := planWAPVisitWrite(legacy.TextFromString(source)); !errors.Is(err, auth.ErrWAPUserVisitDALPending) || errors.Is(err, legacy.ErrCLROverflow) || errors.Is(err, legacy.ErrCLRFormat) {
			t.Fatal("unproved SQL/failed identity domain fabricated a business outcome", err)
		}
	}
	tail := strings.Replace(base, "'remark'", "'"+strings.Repeat("x", 500)+" '", 1)
	plan, err := planWAPVisitWrite(legacy.TextFromString(tail))
	if err != nil || plan.args[2] != strings.Repeat("x", 500) {
		t.Fatal("excess U+0020 tail was not assigned at original NVARCHAR limit", err)
	}
}

func expectChargeBanklogGuard(t *testing.T, mock sqlmock.Sqlmock, clock string) {
	t.Helper()
	mock.ExpectQuery(regexp.QuoteMeta(userVisitWriteGuardSessionSQL)).WillReturnRows(
		sqlmock.NewRows([]string{"mode", "zone", "auto", "clock", "client", "connection", "results", "catalog", "role"}).AddRow("STRICT_TRANS_TABLES", "+08:00", 1, clock, "utf8mb4", "utf8mb4", "utf8mb4", "kelin", "NONE"))
	mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `wap_banklog`")).WillReturnRows(
		sqlmock.NewRows([]string{"name", "ddl"}).AddRow("wap_banklog", strings.Replace(wapChargeBanklogMappedDDL, "AUTO_INCREMENT=0", "AUTO_INCREMENT=17", 1)))
	mock.ExpectQuery(regexp.QuoteMeta("SHOW GRANTS")).WillReturnRows(sqlmock.NewRows([]string{"grant"}).AddRow("GRANT ALL PRIVILEGES ON *.* TO `root`@`localhost`"))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='wap_banklog'")).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
}

func TestWAPChargeBanklogSavedProviderAndDatetimeGuardControlled(t *testing.T) {
	connection, mock := userVisitWriteTestConnection(t)
	bll := &WAPUserBLL{dal: &wapUserDAL{connection: connection}}
	source := legacy.TextFromString("insert into wap_banklog(siteid,userid,remark,money)values(1000,7,'remark','--1')")
	plan, err := planWAPVisitWrite(source)
	if err != nil || !reflect.DeepEqual(plan.args, []any{"1000", "7", "remark", "--1"}) {
		t.Fatal(plan, err)
	}
	expectChargeBanklogGuard(t, mock, "2100-01-01 12:00:00")
	mock.ExpectQuery(regexp.QuoteMeta("SELECT @@session.auto_increment_increment,@@session.auto_increment_offset")).WillReturnRows(sqlmock.NewRows([]string{"increment", "offset"}).AddRow(1, 1))
	mock.ExpectExec(regexp.QuoteMeta(plan.query)).WithArgs("1000", "7", "remark", "--1").WillReturnResult(driver.RowsAffected(1))
	if got, err := bll.UpdateSQL(context.Background(), source); got != 1 || err != nil {
		t.Fatal("banklog reused SMALLDATETIME range or discarded original Int32 result", got, err)
	}
}

func TestWAPChargeBanklogMissingMappedTableIsExplicitPending(t *testing.T) {
	connection, mock := userVisitWriteTestConnection(t)
	mock.ExpectQuery(regexp.QuoteMeta(userVisitWriteGuardSessionSQL)).WillReturnRows(
		sqlmock.NewRows([]string{"mode", "zone", "auto", "clock", "client", "connection", "results", "catalog", "role"}).AddRow("STRICT_TRANS_TABLES", "+08:00", 1, "2026-10-31 12:00:00", "utf8mb4", "utf8mb4", "utf8mb4", "kelin", "NONE"))
	cause := &mysql.MySQLError{Number: 1146, Message: "Table 'kelin.wap_banklog' doesn't exist"}
	mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `wap_banklog`")).WillReturnError(cause)
	if _, err := connection.ExecuteWAPUserVisitQuery(context.Background(), legacy.TextFromString("insert into wap_banklog(siteid,userid,remark,money)values(1000,7,'remark','-1')")); !errors.Is(err, auth.ErrWAPUserVisitDALPending) || !errors.Is(err, cause) {
		t.Fatal("missing migration table became a raw business SQL failure/success", err)
	}
}

func TestWAPChargeBanklogDDLRequiresAllOriginalMappedConstraints(t *testing.T) {
	if !wapChargeBanklogWriteDDLProven(wapChargeBanklogMappedDDL) {
		t.Fatal("controlled candidate mapped profile is internally inconsistent")
	}
	for _, bad := range []string{
		strings.Replace(wapChargeBanklogMappedDDL, "varchar(500)", "varchar(499)", 1),
		strings.Replace(wapChargeBanklogMappedDDL, "varchar(50)", "bigint", 1),
		strings.Replace(wapChargeBanklogMappedDDL, "`siteid` bigint NOT NULL", "`siteid` bigint NOT NULL DEFAULT '0'", 1),
		strings.Replace(wapChargeBanklogMappedDDL, "`userid` bigint NOT NULL", "`userid` bigint DEFAULT NULL", 1),
		strings.Replace(wapChargeBanklogMappedDDL, "datetime(3)", "datetime", 1),
		strings.Replace(wapChargeBanklogMappedDDL, "CURRENT_TIMESTAMP(3)", "CURRENT_TIMESTAMP", 1),
		strings.Replace(wapChargeBanklogMappedDDL, "PRIMARY KEY (`id`)", "KEY `PK_wap_bankLog` (`id`)", 1),
		strings.Replace(wapChargeBanklogMappedDDL, "DEFAULT NULL", "DEFAULT '0'", 1),
	} {
		if wapChargeBanklogWriteDDLProven(bad) {
			t.Fatal("unproved banklog storage/default/index profile was admitted")
		}
	}
}
