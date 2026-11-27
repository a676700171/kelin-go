package repository

import (
	"context"
	"database/sql/driver"
	"errors"
	"math"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

const fcountVisitWriteOriginal = "update fcount set userid=8,nickname='member',classid=11,classname='home',ftime=getdate() where fip='ABC::1   ' and fuserid=7 and userid=8"

func fcountVisitWriteWitness(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile("testdata/mysql_wap_fcount_write_ddl.txt")
	if err != nil {
		t.Fatal(err)
	}
	ddl := strings.TrimRight(string(raw), "\r\n")
	if !fcountVisitWriteDDLProven(ddl) {
		t.Fatal("captured complete fcount DDL does not match production witness")
	}
	return ddl
}

func expectFcountVisitWriteSession(mock sqlmock.Sqlmock, mode, zone string, auto int, clock, roles string) {
	mock.ExpectQuery(regexp.QuoteMeta(userVisitWriteGuardSessionSQL)).WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "auto", "clock", "client", "connection", "results", "catalog", "role"}).AddRow(mode, zone, auto, clock, "utf8mb4", "utf8mb4", "utf8mb4", "kelin", roles))
}

func expectFcountVisitWriteDDL(mock sqlmock.Sqlmock, ddl string) {
	mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `fcount`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow("fcount", ddl))
}

func expectFcountVisitWriteGrant(mock sqlmock.Sqlmock, grant string) {
	mock.ExpectQuery(regexp.QuoteMeta("SHOW GRANTS")).WillReturnRows(sqlmock.NewRows([]string{"Grants"}).AddRow(grant))
}

func expectFcountVisitWriteGuard(t *testing.T, mock sqlmock.Sqlmock) {
	t.Helper()
	expectFcountVisitWriteSession(mock, "STRICT_TRANS_TABLES", "+08:00", 1, "2026-10-31 12:00:00.123456", "NONE")
	expectFcountVisitWriteDDL(mock, fcountVisitWriteWitness(t))
	expectFcountVisitWriteGrant(mock, "GRANT TRIGGER ON `kelin`.`fcount` TO `fixture`@`localhost`")
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='fcount'")).WillReturnRows(sqlmock.NewRows([]string{"COUNT(*)"}).AddRow(0))
}

func TestWAPNativeFcountVisitWriteShapesRawUTF16AndSingleStatement(t *testing.T) {
	text := legacy.TextFromString
	plan, err := planFcountVisitWrite(text(fcountVisitWriteOriginal))
	if err != nil || plan.table != "fcount" || !reflect.DeepEqual(plan.args, []any{"8", "member", "11", "home", "7", "8", "abc::1"}) {
		t.Fatal("original fcount assignment/filter order or IP key changed", plan, err)
	}
	if !strings.HasPrefix(plan.query, "UPDATE `fcount` SET ") || strings.Contains(strings.ToUpper(plan.query), "SELECT ") || strings.Contains(plan.query, ";") || !strings.Contains(plan.query, "CASE WHEN") || !strings.Contains(plan.query, "JSON_EXTRACT") {
		t.Fatal("numeric-scope/error-bound comparison is not one original atomic UPDATE", plan.query)
	}
	for _, literal := range []legacy.Text{text("a''b"), {0xD800}, {0xD83D, 0xDE00}, text("\u4e2d\u6587\x00")} {
		source := append(text("update fcount set userid=8,nickname='"), literal...)
		source = append(source, text("',classid=11,classname='")...)
		source = append(source, literal...)
		source = append(source, text("',ftime=getdate() where fip='127.0.0.1' and fuserid=7 and userid=8")...)
		got, err := planFcountVisitWrite(source)
		if err != nil {
			t.Fatal(err)
		}
		decoded := literal
		if literal.String() == "a''b" {
			decoded = text("a'b")
		}
		want, err := legacy.ClassSQLText(decoded, 50)
		if err != nil || got.args[1] != want || got.args[3] != want {
			t.Fatal("raw non-N UTF16 literal was lossy/unescaped incorrectly", got.args, want, err)
		}
	}
	// Parser admission boundary only; these are not new original SQL fixtures.
	for _, literal := range []string{strings.Repeat("x", 8000), strings.Repeat("\u4e2d", 4000)} {
		source := strings.Replace(fcountVisitWriteOriginal, "classname='home'", "classname='"+literal+"'", 1)
		got, err := planFcountVisitWrite(text(source))
		if err != nil || got.args[3] != literal {
			t.Fatal("8000 CP936-byte literal was rejected/truncated using Go UTF8 length", err)
		}
	}
}

func TestWAPNativeFcountVisitWriteUnknownSQLStaysPending(t *testing.T) {
	for _, source := range []string{
		"update fcount set userid=8 where userid=8",
		fcountVisitWriteOriginal + ";SELECT 1",
		strings.Replace(fcountVisitWriteOriginal, "nickname='member'", "nickname=N'member'", 1),
		strings.Replace(fcountVisitWriteOriginal, "classname='home'", "classname='"+strings.Repeat("x", 8001)+"'", 1),
		strings.Replace(fcountVisitWriteOriginal, "classname='home'", "classname='"+strings.Repeat("\u4e2d", 4001)+"'", 1),
		strings.Replace(fcountVisitWriteOriginal, "where fip='ABC::1   '", "where fip='\u4e2d'", 1),
		strings.Replace(fcountVisitWriteOriginal, "where fip='ABC::1   '", "where fip='a/b'", 1),
		strings.Replace(fcountVisitWriteOriginal, "where fip='ABC::1   '", "where fip='a\t'", 1),
		strings.Replace(fcountVisitWriteOriginal, "userid=8", "userid=08", 1),
		strings.Replace(fcountVisitWriteOriginal, "userid=8", "userid=9223372036854775808", 1),
		strings.Replace(fcountVisitWriteOriginal, "classid=11", "classid=+11", 1),
		strings.Replace(fcountVisitWriteOriginal, "ftime=getdate()", "ftime=[getdate]()", 1),
		strings.Replace(fcountVisitWriteOriginal, "update", "[update]", 1),
		strings.Replace(fcountVisitWriteOriginal, "and fuserid=7 and userid=8", "and userid=8 and fuserid=7", 1),
		strings.Replace(fcountVisitWriteOriginal, "where fip=", "where fip LIKE ", 1),
	} {
		if _, err := planFcountVisitWrite(legacy.TextFromString(source)); !errors.Is(err, auth.ErrWAPUserVisitDALPending) || errors.Is(err, legacy.ErrCLRFormat) || errors.Is(err, legacy.ErrCLROverflow) {
			t.Fatal("unproved SQL became changed write/CLR parse exception", source, err)
		}
	}
}

func TestWAPNativeFcountVisitWriteDDLCanonicalizationIsDeclarationScoped(t *testing.T) {
	witness := fcountVisitWriteWitness(t)
	columns := regexp.MustCompile("(?m)^(  `[^`]+` (?:varchar\\([0-9]+\\)|longtext)) COLLATE utf8mb4_bin")
	if len(columns.FindAllString(witness, -1)) != 14 {
		t.Fatal("witnessed text column count changed")
	}
	explicit := columns.ReplaceAllString(witness, "$1 CHARACTER SET utf8mb4 COLLATE utf8mb4_bin")
	for _, ddl := range []string{witness, explicit, strings.Replace(explicit, "CREATE TABLE ", "CREATE TEMPORARY TABLE ", 1), userVisitWriteAutoIncrement.ReplaceAllString(explicit, "AUTO_INCREMENT=999999")} {
		if !fcountVisitWriteDDLProven(ddl) {
			t.Fatal("observed equivalent full fcount DDL rejected")
		}
	}
	mutations := map[string]string{
		"wrong charset":            strings.Replace(explicit, "CHARACTER SET utf8mb4", "CHARACTER SET utf8mb3", 1),
		"wrong collation":          strings.Replace(explicit, "COLLATE utf8mb4_bin", "COLLATE utf8mb4_general_ci", 1),
		"collation token boundary": strings.Replace(explicit, "COLLATE utf8mb4_bin", "COLLATE utf8mb4_bin_extra", 1),
		"changed length":           strings.Replace(explicit, "`fip` varchar(200)", "`fip` varchar(201)", 1),
		"changed type":             strings.Replace(explicit, "`SubMoneyFlag` longtext", "`SubMoneyFlag` varchar(200)", 1),
		"renamed column":           strings.Replace(explicit, "`fyear`", "`otherYear`", 1),
		"changed default":          strings.Replace(explicit, "`fuserid` bigint DEFAULT '0'", "`fuserid` bigint DEFAULT '1'", 1),
		"changed clock default":    strings.Replace(explicit, "`ftime` datetime DEFAULT CURRENT_TIMESTAMP", "`ftime` datetime DEFAULT NULL", 1),
		"charset-looking default":  strings.Replace(explicit, "DEFAULT NULL", "DEFAULT ' CHARACTER SET utf8mb4 COLLATE utf8mb4_bin'", 1),
		"counter-looking default":  strings.Replace(explicit, "DEFAULT NULL", "DEFAULT 'AUTO_INCREMENT=1001'", 1),
		"changed compound index":   strings.Replace(explicit, "KEY `PL_S` (`fip`,`fuserid`,`userid`)", "KEY `PL_S` (`fip`,`userid`,`fuserid`)", 1),
		"changed unique index":     strings.Replace(explicit, "UNIQUE KEY `PK_fid`", "KEY `PK_fid`", 1),
		"changed nullability":      strings.Replace(explicit, "`userid` bigint DEFAULT", "`userid` bigint NOT NULL DEFAULT", 1),
		"changed engine":           strings.Replace(explicit, "ENGINE=InnoDB", "ENGINE=MyISAM", 1),
		"changed table collation":  strings.Replace(explicit, "DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin", "DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci", 1),
	}
	for name, ddl := range mutations {
		t.Run(name, func(t *testing.T) {
			if ddl == explicit || fcountVisitWriteDDLProven(ddl) {
				t.Fatal("changed full fcount DDL was not refused")
			}
		})
	}
}

func TestWAPNativeFcountVisitWriteSavedProviderCountsAndPendingJSON(t *testing.T) {
	connection, mock := userVisitWriteTestConnection(t)
	decoy, _ := userVisitReadTestConnection(t)
	connection.Users.DB = decoy.CommandDB
	bll := &WAPUserBLL{dal: &wapUserDAL{connection: connection}}
	plan, err := planFcountVisitWrite(legacy.TextFromString(fcountVisitWriteOriginal))
	if err != nil {
		t.Fatal(err)
	}
	args := make([]driver.Value, len(plan.args))
	for i := range args {
		args[i] = plan.args[i]
	}
	for _, count := range []int64{0, 1, 2, math.MaxInt32} {
		expectFcountVisitWriteGuard(t, mock)
		mock.ExpectExec(regexp.QuoteMeta(plan.query)).WithArgs(args...).WillReturnResult(driver.RowsAffected(count))
		if got, err := bll.UpdateSQL(context.Background(), legacy.TextFromString(fcountVisitWriteOriginal)); err != nil || got != count {
			t.Fatal("fcount count collapsed/provider refreshed", got, count, err)
		}
	}
	expectFcountVisitWriteGuard(t, mock)
	mock.ExpectExec(regexp.QuoteMeta(plan.query)).WithArgs(args...).WillReturnError(&mysql.MySQLError{Number: 3141, Message: "Invalid JSON text in argument 1 to function json_extract"})
	if got, err := bll.UpdateSQL(context.Background(), legacy.TextFromString(fcountVisitWriteOriginal)); got != 0 || !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
		t.Fatal("unproved IP comparison error was swallowed/mapped to business CLR failure", got, err)
	}
	other := errors.New("controlled command failure")
	expectFcountVisitWriteGuard(t, mock)
	mock.ExpectExec(regexp.QuoteMeta(plan.query)).WithArgs(args...).WillReturnError(other)
	if got, err := bll.UpdateSQL(context.Background(), legacy.TextFromString(fcountVisitWriteOriginal)); got != 0 || err != other {
		t.Fatal("ordinary command error changed", got, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestWAPNativeFcountVisitWriteConnectorFoundRowsProofRefusesDML(t *testing.T) {
	connection, mock := userVisitReadTestConnection(t)
	if _, err := connection.ExecuteWAPUserVisitQuery(context.Background(), legacy.TextFromString(fcountVisitWriteOriginal)); !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
		t.Fatal("unproved CLIENT_FOUND_ROWS connector allowed fcount write", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestWAPNativeFcountVisitWriteGuardRefusesDML(t *testing.T) {
	for _, profile := range []struct {
		name, mode, zone, clock, roles string
		auto                           int
	}{
		{"non-strict", "NO_ENGINE_SUBSTITUTION", "+08:00", "2026-10-31 12:00:00", "NONE", 1},
		{"wrong-zone", "STRICT_ALL_TABLES", "+00:00", "2026-10-31 12:00:00", "NONE", 1},
		{"transaction", "STRICT_ALL_TABLES", "+08:00", "2026-10-31 12:00:00", "NONE", 0},
		{"clock-underflow", "STRICT_ALL_TABLES", "+08:00", "1899-12-31 23:59:59", "NONE", 1},
		{"clock-overflow", "STRICT_ALL_TABLES", "+08:00", "2079-06-06 00:00:00", "NONE", 1},
		{"unproved-role", "STRICT_ALL_TABLES", "+08:00", "2026-10-31 12:00:00", "`reader`", 1},
	} {
		t.Run(profile.name, func(t *testing.T) {
			connection, mock := userVisitWriteTestConnection(t)
			expectFcountVisitWriteSession(mock, profile.mode, profile.zone, profile.auto, profile.clock, profile.roles)
			if _, err := connection.ExecuteWAPUserVisitQuery(context.Background(), legacy.TextFromString(fcountVisitWriteOriginal)); !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
				t.Fatal("unproved storage session allowed DML", err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
	for _, grant := range []string{"GRANT SELECT ON `kelin`.`fcount` TO `fixture`@`localhost`", "GRANT TRIGGER ON `kelin`.`user` TO `fixture`@`localhost`", "REVOKE TRIGGER ON `kelin`.`fcount` FROM `fixture`@`localhost`"} {
		connection, mock := userVisitWriteTestConnection(t)
		expectFcountVisitWriteSession(mock, "STRICT_ALL_TABLES", "+08:00", 1, "2026-10-31 12:00:00", "NONE")
		expectFcountVisitWriteDDL(mock, fcountVisitWriteWitness(t))
		expectFcountVisitWriteGrant(mock, grant)
		if _, err := connection.ExecuteWAPUserVisitQuery(context.Background(), legacy.TextFromString(fcountVisitWriteOriginal)); !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
			t.Fatal("unproved trigger visibility allowed DML", grant, err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	}
	connection, mock := userVisitWriteTestConnection(t)
	expectFcountVisitWriteSession(mock, "STRICT_ALL_TABLES", "+08:00", 1, "2026-10-31 12:00:00", "NONE")
	expectFcountVisitWriteDDL(mock, strings.Replace(fcountVisitWriteWitness(t), "`fip` varchar(200)", "`fip` varchar(201)", 1))
	if _, err := connection.ExecuteWAPUserVisitQuery(context.Background(), legacy.TextFromString(fcountVisitWriteOriginal)); !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
		t.Fatal("changed DDL allowed DML", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
	connection, mock = userVisitWriteTestConnection(t)
	expectFcountVisitWriteSession(mock, "STRICT_ALL_TABLES", "+08:00", 1, "2026-10-31 12:00:00", "NONE")
	expectFcountVisitWriteDDL(mock, fcountVisitWriteWitness(t))
	expectFcountVisitWriteGrant(mock, "GRANT TRIGGER ON `kelin`.* TO `fixture`@`localhost`")
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='fcount'")).WillReturnRows(sqlmock.NewRows([]string{"COUNT(*)"}).AddRow(1))
	if _, err := connection.ExecuteWAPUserVisitQuery(context.Background(), legacy.TextFromString(fcountVisitWriteOriginal)); !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
		t.Fatal("unproved trigger allowed DML", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
