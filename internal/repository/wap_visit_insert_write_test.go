package repository

import (
	"context"
	"database/sql/driver"
	"errors"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

const visitInsertFcountOriginal = "insert into fcount (fuser,fyear,fmonth,fday,fweek,fweeknum,fhour,fsystem,fwindows,furl,fip,userid,nickname,classname,fuserid,classid) values('wap','2026','10','31','7','44','12','Chrome','Windows','','127.0.0.1',0,'guest','home',1000,0)"
const visitInsertLogOriginal = "insert into wap_log(siteid,oper_userid,oper_nickname,oper_type,log_info,oper_ip)values(1000,0,'guest',1,'action','127.0.0.1')"

var visitInsertTestTextWidths = map[string]map[string]int{
	"fcount":  {"fuser": 50, "fyear": 50, "fmonth": 50, "fday": 50, "fweek": 50, "fweeknum": 50, "fhour": 50, "fsystem": 50, "fwindows": 50, "furl": 250, "fip": 200, "nickname": 50, "classname": 0},
	"wap_log": {"oper_nickname": 50, "log_info": 0, "oper_ip": 50},
}

func TestWAPVisitInsertOriginalFixtureLiteralEncoding(t *testing.T) {
	checked := 0
	for _, c := range readVisitInsertOriginalCases(t) {
		if c.Exception != nil {
			continue
		}
		t.Run(c.ID, func(t *testing.T) {
			if len(c.After.Tables) != 1 || len(c.InsertedIDs) != 1 {
				t.Fatal("original INSERT successful full-row witness absent")
			}
			var row []counterSQLCell
			for _, r := range c.After.Tables[0].Rows {
				if r[0].Number == c.InsertedIDs[0] {
					row = r
					break
				}
			}
			if row == nil {
				t.Fatal("original INSERT new identity row absent")
			}
			for _, input := range c.Input {
				if !input.Quoted {
					continue
				}
				width, known := visitInsertTestTextWidths[c.Table][input.Column]
				if !known {
					t.Fatal("unwitnessed INSERT text column", c.Table, input.Column)
				}
				// This checks the original fixture's raw UTF16 non-N boundary,
				// independently of the new statement planner's admission policy.
				raw := append(legacy.Text{}, input.Raw...).Replace("''", "'")
				value, err := legacy.ClassSQLText(raw, width)
				if err != nil {
					t.Fatal("successful original literal did not fit its original column", input.Column, err)
				}
				found := false
				for i, column := range c.After.Tables[0].Columns {
					if column.Name == input.Column {
						found = true
						if row[i].Kind != "System.String" || !slices.Equal(legacy.TextFromString(value), row[i].Text) {
							t.Fatal("raw non-N CP936/quote/length transform differs from original stored cell", input.Column, value, row[i])
						}
						break
					}
				}
				if !found {
					t.Fatal("original full INSERT result column absent", input.Column)
				}
				checked++
			}
		})
	}
	if checked == 0 {
		t.Fatal("original INSERT literal boundary checks disappeared")
	}
	t.Logf("original successful INSERT raw UTF16 non-N literal encoding/quote/column-length boundary: %d text cells", checked)
}

func TestWAPVisitInsertOriginalFailureIdentityEvidence(t *testing.T) {
	dataFailures, syntaxFailures := 0, 0
	for _, c := range readVisitInsertOriginalCases(t) {
		if c.Exception == nil {
			continue
		}
		if c.Exception.SQLNumber == nil || !reflect.DeepEqual(c.Before, c.After) || c.IdentityBefore.RowCount != c.IdentityAfter.RowCount || !reflect.DeepEqual(c.IdentityBefore.MaxID, c.IdentityAfter.MaxID) {
			t.Fatal("original INSERT failure full-row/identity witness changed", c.ID)
		}
		switch *c.Exception.SQLNumber {
		case 8152, 8115, 515:
			if c.IdentityBefore.LastValue == nil || c.IdentityAfter.LastValue == nil {
				t.Fatal("original data-error allocator witness absent", c.ID)
			}
			before, e1 := strconv.ParseInt(*c.IdentityBefore.LastValue, 10, 64)
			after, e2 := strconv.ParseInt(*c.IdentityAfter.LastValue, 10, 64)
			if e1 != nil || e2 != nil || after != before+1 {
				t.Fatal("original failing INSERT no longer consumes exactly one IDENTITY", c.ID)
			}
			dataFailures++
		case 102:
			if !reflect.DeepEqual(c.IdentityBefore, c.IdentityAfter) {
				t.Fatal("original syntax error unexpectedly consumed IDENTITY", c.ID)
			}
			syntaxFailures++
		default:
			t.Fatal("new original INSERT error domain requires explicit review", c.ID, *c.Exception.SQLNumber)
		}
	}
	if dataFailures != 14 || syntaxFailures != 2 {
		t.Fatal("original INSERT failure corpus changed", dataFailures, syntaxFailures)
	}
	t.Logf("original evidence only: %d data failures burn one IDENTITY without row mutation; %d syntax failures do not burn; this is not native allocator equivalence", dataFailures, syntaxFailures)
}

func visitInsertLogDDLWitness(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile("testdata/mysql_wap_log_visit_write_ddl.txt")
	if err != nil {
		t.Fatal(err)
	}
	ddl := strings.TrimRight(string(raw), "\r\n")
	if !wapLogVisitWriteDDLProven(ddl) {
		t.Fatal("corrected complete log DDL does not match production witness")
	}
	return ddl
}

func expectVisitInsertLogGuard(t *testing.T, mock sqlmock.Sqlmock) {
	t.Helper()
	expectFcountVisitWriteSession(mock, "STRICT_TRANS_TABLES", "+08:00", 1, "2026-10-31 12:00:00.123456", "NONE")
	mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `wap_log`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow("wap_log", visitInsertLogDDLWitness(t)))
	expectFcountVisitWriteGrant(mock, "GRANT TRIGGER ON `kelin`.`wap_log` TO `fixture`@`localhost`")
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='wap_log'")).WillReturnRows(sqlmock.NewRows([]string{"COUNT(*)"}).AddRow(0))
}

func expectVisitInsertIdentityGuard(mock sqlmock.Sqlmock, increment, offset int64) {
	mock.ExpectQuery(regexp.QuoteMeta("SELECT @@session.auto_increment_increment,@@session.auto_increment_offset")).WillReturnRows(sqlmock.NewRows([]string{"increment", "offset"}).AddRow(increment, offset))
}

func TestWAPNativeVisitInsertShapesRawUTF16AndExplicitDefaults(t *testing.T) {
	for _, source := range []string{visitInsertFcountOriginal, visitInsertLogOriginal} {
		plan, err := planWAPVisitInsert(legacy.TextFromString(source))
		if err != nil || !plan.insert || !strings.HasPrefix(plan.query, "INSERT INTO `"+plan.table+"`") || strings.Contains(plan.query, ";") {
			t.Fatal("original single INSERT shape changed", plan, err)
		}
		if plan.table == "fcount" {
			if len(plan.args) != 16 || plan.args[11] != "0" || plan.args[14] != "1000" || !strings.Contains(plan.query, "`ftime`") || !strings.Contains(plan.query, visitSmallClockSQL("CURRENT_TIMESTAMP(6)")) {
				t.Fatal("original fcount INSERT order or SMALLDATETIME default changed", plan)
			}
		} else if plan.table == "wap_log" {
			if !reflect.DeepEqual(plan.args, []any{"1000", "0", "guest", "1", "action", "127.0.0.1"}) || !strings.Contains(plan.query, "`oper_time`") || !strings.Contains(plan.query, visitDateTimeClockSQL("CURRENT_TIMESTAMP(6)")) {
				t.Fatal("original log INSERT order or 1/300 second default changed", plan)
			}
		} else {
			t.Fatal("unwitnessed INSERT table admitted")
		}
	}
	for _, literal := range []legacy.Text{{0xD800}, {0xDC00}, {0xD83D, 0xDE00}, legacy.TextFromString("\u4e2d\x00x"), legacy.TextFromString("a''b")} {
		source := append(legacy.TextFromString("insert into wap_log(siteid,oper_userid,oper_nickname,oper_type,log_info,oper_ip)values(1000,0,'"), literal...)
		source = append(source, legacy.TextFromString("',1,'")...)
		source = append(source, literal...)
		source = append(source, legacy.TextFromString("','127.0.0.1')")...)
		plan, err := planWAPVisitInsert(source)
		decoded := literal.Replace("''", "'")
		want, e := legacy.ClassSQLText(decoded, 50)
		if err != nil || e != nil || plan.args[2] != want || plan.args[4] != want {
			t.Fatal("INSERT literal passed through lossy Go UTF8 or lost NUL/SQL quote", plan.args, want, err, e)
		}
	}
	for _, literal := range []string{strings.Repeat("x", 8000), strings.Repeat("\u4e2d", 4000)} {
		plan, err := planWAPVisitInsert(legacy.TextFromString(strings.Replace(visitInsertLogOriginal, "'action'", "'"+literal+"'", 1)))
		if err != nil || plan.args[4] != literal {
			t.Fatal("INSERT CP936 8000 byte admission was accidentally Go UTF8 length", err)
		}
	}
}

func TestWAPNativeVisitInsertUnknownDomainsRemainPending(t *testing.T) {
	for _, source := range []string{
		"insert into other values(1)", visitInsertLogOriginal + ";SELECT 1",
		strings.Replace(visitInsertLogOriginal, "insert", "[insert]", 1),
		strings.Replace(visitInsertLogOriginal, "'guest'", "N'guest'", 1),
		strings.Replace(visitInsertLogOriginal, "'guest'", "'"+strings.Repeat("x", 51)+"'", 1),
		strings.Replace(visitInsertLogOriginal, "'127.0.0.1'", "'"+strings.Repeat("x", 51)+"'", 1),
		strings.Replace(visitInsertLogOriginal, "'action'", "'"+strings.Repeat("x", 8001)+"'", 1),
		strings.Replace(visitInsertLogOriginal, "'action'", "'"+strings.Repeat("\u4e2d", 4001)+"'", 1),
		strings.Replace(visitInsertLogOriginal, "(1000,0,", "(1000,NULL,", 1),
		strings.Replace(visitInsertLogOriginal, "(1000,0,", "(NULL,0,", 1),
		strings.Replace(visitInsertLogOriginal, "'guest',1,", "'guest',2,", 1),
		strings.Replace(visitInsertLogOriginal, "(1000,0,", "(1000,9223372036854775808,", 1),
		strings.Replace(visitInsertLogOriginal, "siteid,oper_userid", "oper_userid,siteid", 1),
		strings.Replace(visitInsertFcountOriginal, "'wap'", "'"+strings.Repeat("x", 51)+"'", 1),
		strings.Replace(visitInsertFcountOriginal, "'Chrome'", "'"+strings.Repeat("x", 51)+"'", 1),
		strings.Replace(visitInsertFcountOriginal, "'127.0.0.1'", "'"+strings.Repeat("x", 201)+"'", 1),
	} {
		if _, err := planWAPVisitInsert(legacy.TextFromString(source)); !errors.Is(err, auth.ErrWAPUserVisitDALPending) || errors.Is(err, legacy.ErrCLRFormat) || errors.Is(err, legacy.ErrCLROverflow) {
			t.Fatal("unproved INSERT domain changed to original SQL/CLR error or success", source, err)
		}
	}
}

func TestWAPNativeVisitInsertSavedProviderAndIdentityGuard(t *testing.T) {
	for _, source := range []string{visitInsertFcountOriginal, visitInsertLogOriginal} {
		connection, mock := userVisitWriteTestConnection(t)
		decoy, _ := userVisitReadTestConnection(t)
		connection.Users.DB = decoy.CommandDB
		bll := &WAPUserBLL{dal: &wapUserDAL{connection: connection}}
		plan, err := planWAPVisitInsert(legacy.TextFromString(source))
		if err != nil {
			t.Fatal(err)
		}
		guard := func() {
			if plan.table == "fcount" {
				expectFcountVisitWriteGuard(t, mock)
			} else {
				expectVisitInsertLogGuard(t, mock)
			}
		}
		args := make([]driver.Value, len(plan.args))
		for i := range args {
			args[i] = plan.args[i]
		}
		guard()
		expectVisitInsertIdentityGuard(mock, 1, 1)
		mock.ExpectExec(regexp.QuoteMeta(plan.query)).WithArgs(args...).WillReturnResult(driver.RowsAffected(1))
		if got, err := bll.UpdateSQL(context.Background(), legacy.TextFromString(source)); got != 1 || err != nil {
			t.Fatal("original INSERT saved command provider/Int32 widening changed", got, err)
		}
		for _, profile := range [][2]int64{{2, 1}, {1, 2}} {
			guard()
			expectVisitInsertIdentityGuard(mock, profile[0], profile[1])
			if got, err := bll.UpdateSQL(context.Background(), legacy.TextFromString(source)); got != 0 || !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
				t.Fatal("unwitnessed IDENTITY session profile allowed DML", profile, got, err)
			}
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestWAPNativeVisitInsertLogFullDDLBoundary(t *testing.T) {
	witness := visitInsertLogDDLWitness(t)
	columns := regexp.MustCompile("(?m)^(  `[^`]+` (?:varchar\\([0-9]+\\)|longtext)) COLLATE utf8mb4_bin")
	explicit := columns.ReplaceAllString(witness, "$1 CHARACTER SET utf8mb4 COLLATE utf8mb4_bin")
	for _, ddl := range []string{witness, explicit, strings.Replace(explicit, "CREATE TABLE ", "CREATE TEMPORARY TABLE ", 1), userVisitWriteAutoIncrement.ReplaceAllString(explicit, "AUTO_INCREMENT=9999"), strings.ReplaceAll(witness, " AUTO_INCREMENT=477", "")} {
		if !wapLogVisitWriteDDLProven(ddl) {
			t.Fatal("equivalent complete log DDL rendering rejected")
		}
	}
	for _, ddl := range []string{
		strings.Replace(witness, "datetime(3)", "datetime", 1), strings.Replace(witness, "datetime(3)", "datetime(6)", 1),
		strings.Replace(witness, "CURRENT_TIMESTAMP(3)", "CURRENT_TIMESTAMP", 1),
		strings.Replace(witness, "KEY `PK_id`", "PRIMARY KEY", 1),
		strings.Replace(witness, "KEY `PK_id`", "UNIQUE KEY `PK_id`", 1),
		strings.Replace(witness, "`oper_nickname` varchar(50)", "`oper_nickname` varchar(51)", 1),
		strings.Replace(witness, "`siteid` bigint NOT NULL DEFAULT '0'", "`siteid` bigint DEFAULT '0'", 1),
		strings.Replace(witness, "COLLATE utf8mb4_bin", "COLLATE utf8mb4_general_ci", 1),
		strings.Replace(explicit, "CHARACTER SET utf8mb4", "CHARACTER SET utf8mb3", 1),
		strings.Replace(witness, "KEY `PK_siteid` (`siteid`)", "KEY `PK_siteid` (`oper_userid`)", 1),
	} {
		if wapLogVisitWriteDDLProven(ddl) {
			t.Fatal("non-equivalent corrected log schema was admitted")
		}
	}
}
